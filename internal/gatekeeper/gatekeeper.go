// Package gatekeeper stands between a creature's mind and the creature's own
// computer (ADR 0031). The mind asks for one thing at a time: run a command,
// write a file, read one. The gatekeeper checks it, counts it, writes it down,
// has it done on a machine that is connected to nothing, and hands back what
// the screen shows, as plain text. It takes no order from what stands there.
package gatekeeper

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"symbios/generated/go/contracts"
)

// Machine does what a DeskRequest asks and answers with a DeskReply, both as
// JSON. What it says is not to be trusted.
type Machine interface {
	Do(ctx context.Context, request []byte) ([]byte, error)
	// Pack returns the folder public of the creature's home, as a tar archive.
	Pack(ctx context.Context) ([]byte, error)
}

const (
	// Path is where the mind asks.
	Path = "/v1/desk"

	mostBody  = 128 << 10
	mostReply = 256 << 10
	mostShown = 6000
	remembers = 64 // the last replies, so that nothing is done twice
	patience  = 60 * time.Second
	// PerDay is how much it does in one day of ours. The mind stops far below:
	// this guards against a fault.
	PerDay = 1500
)

// Keeper answers a mind.
type Keeper struct {
	Machine Machine
	Key     string
	// Diary gets one line for each thing done, with all that was typed and shown.
	// It is a record like the mind's own, and no log.
	Diary io.Writer
	Log   *slog.Logger
	Now   func() time.Time
	// Library and Repository are the two narrow ways out. Nil is none.
	Library    *Library
	Repository *Repository

	mu    sync.Mutex
	day   string
	count map[contracts.DeskTask]int
	done  []contracts.DeskReply
}

// Recall gives it the replies from before it was started, so that it does none
// of those things again.
func (k *Keeper) Recall(last []contracts.DeskReply) { k.done = last }

// can is what else than typing it was given.
func (k *Keeper) can() []contracts.DeskTask {
	var out []contracts.DeskTask
	if k.Library != nil {
		out = append(out, contracts.DeskTaskOpen)
	}
	if k.Repository != nil {
		out = append(out, contracts.DeskTaskPublish)
	}
	return out
}

// entry is a line of the diary.
type entry struct {
	At      time.Time             `json:"at"`
	Request contracts.DeskRequest `json:"request"`
	Reply   contracts.DeskReply   `json:"reply"`
	Millis  int64                 `json:"millis"`
}

// ServeHTTP takes a DeskRequest from who has the key, and nobody else.
func (k *Keeper) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	fail := func(status int, code contracts.ErrorCode, why string) {
		raw, _ := contracts.Marshal(contracts.APIError{Code: code, Message: why})
		h.Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(raw)
	}
	given, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	a, b := sha256.Sum256([]byte(given)), sha256.Sum256([]byte(k.Key))
	switch {
	case !loopback(r.Host):
		fail(http.StatusForbidden, contracts.ErrorCodeForbidden, "only on this computer")
		return
	case len(k.Key) < 24 || subtle.ConstantTimeCompare(a[:], b[:]) != 1:
		fail(http.StatusUnauthorized, contracts.ErrorCodeUnauthorized, "the key does not fit")
		return
	case r.URL.Path != Path || r.Method != http.MethodPost:
		fail(http.StatusNotFound, contracts.ErrorCodeNotFound, "there is nothing here")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mostBody))
	if err != nil {
		fail(http.StatusRequestEntityTooLarge, contracts.ErrorCodeBadRequest, "too much at once")
		return
	}
	req, err := contracts.Decode[contracts.DeskRequest](raw)
	if err != nil {
		fail(http.StatusBadRequest, contracts.ErrorCodeBadRequest, "that is no request for the machine")
		return
	}
	// Whoever asked may be gone: what was begun is done to its end.
	reply := k.Do(context.WithoutCancel(r.Context()), req)
	out, err := contracts.Marshal(reply)
	if err != nil {
		k.Log.Error("gatekeeper: a reply was none", "err", err)
		fail(http.StatusInternalServerError, contracts.ErrorCodeInternal, "it went wrong here")
		return
	}
	h.Set("Content-Type", "application/json")
	_, _ = w.Write(out)
}

// loopback says whether a page or program addressed this very computer. A page
// of the web cannot reach the gatekeeper under a name of its own.
func loopback(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// Do has one thing done, one after the other.
func (k *Keeper) Do(ctx context.Context, req contracts.DeskRequest) contracts.DeskReply {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, was := range k.done {
		if was.ID == req.ID {
			return was
		}
	}
	refused := func(why contracts.DeskRefusal) contracts.DeskReply {
		return contracts.DeskReply{ID: req.ID, Files: []contracts.DeskFile{}, Can: k.can(), Refused: &why}
	}
	began := k.Now()
	if day := began.Format(time.DateOnly); day != k.day {
		k.day, k.count = day, map[contracts.DeskTask]int{}
	}
	if !whole(req) {
		return refused(contracts.DeskRefusalUnusable)
	}
	most := map[contracts.DeskTask]int{contracts.DeskTaskOpen: PagesPerDay, contracts.DeskTaskPublish: PublishesPerDay}[req.Do]
	if all := k.count[contracts.DeskTaskRun] + k.count[contracts.DeskTaskWrite] + k.count[contracts.DeskTaskRead]; most == 0 && all >= PerDay {
		return refused(contracts.DeskRefusalLimit)
	} else if most > 0 && k.count[req.Do] >= most {
		no := refused(contracts.DeskRefusalNotAllowed)
		no.Shown = fmt.Sprintf("That was enough of this for today: no more than %d a day.", most)
		return no
	}
	k.count[req.Do]++
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	reply, err := k.serve(ctx, req)
	var why told
	switch {
	case errors.As(err, &why):
		reply = refused(contracts.DeskRefusalNotAllowed)
		reply.Shown = plain(string(why))
	case err != nil && most > 0:
		// The way out did not work this time. The machine itself is well.
		k.Log.Warn("gatekeeper: a way out did not work", "do", req.Do, "err", err)
		reply = refused(contracts.DeskRefusalNotAllowed)
		reply.Shown = "It did not work this time. The line may be down."
	case err != nil:
		k.Log.Warn("gatekeeper: the machine did not answer", "do", req.Do, "err", err)
		reply = refused(contracts.DeskRefusalOff)
	}
	reply.Can = k.can()
	took := k.Now().Sub(began).Milliseconds()
	k.Log.Info("gatekeeper: done", "do", req.Do, "letters", len(reply.Shown), "refused", reply.Refused != nil, "millis", took)
	if k.Diary != nil {
		if raw, err := json.Marshal(entry{began, req, reply, took}); err == nil {
			_, err = k.Diary.Write(append(raw, '\n'))
			if err != nil {
				k.Log.Error("gatekeeper: its diary took no line", "err", err)
			}
		}
	}
	k.done = append(k.done, reply)
	k.done = k.done[max(0, len(k.done)-remembers):]
	return reply
}

// serve does what is asked: on the machine, or by one of the two ways out.
func (k *Keeper) serve(ctx context.Context, req contracts.DeskRequest) (contracts.DeskReply, error) {
	switch {
	case req.Do == contracts.DeskTaskOpen && k.Library == nil, req.Do == contracts.DeskTaskPublish && k.Repository == nil:
		return contracts.DeskReply{}, told("That is not possible here.")
	case req.Do == contracts.DeskTaskOpen:
		p, no, err := k.Library.Open(ctx, *req.Page)
		if err != nil {
			return contracts.DeskReply{}, err
		} else if no != "" {
			return contracts.DeskReply{}, told(no)
		}
		reply, err := k.ask(ctx, contracts.DeskRequest{ID: req.ID, Do: contracts.DeskTaskWrite, Path: new(contracts.DeskPath(p.Name)), Text: &p.Text})
		if err != nil {
			return contracts.DeskReply{}, err
		}
		all := []rune(p.Text)
		reply.Shown = plain(string(all[:min(len(all), firstText)]))
		if len(all) > firstText {
			reply.Shown += fmt.Sprintf("\n[…]\n(These are the first %d of %d letters. All of it is in the file %s.)", firstText, len(all), p.Name)
		}
		reply.Exit = nil
		return reply, nil
	case req.Do == contracts.DeskTaskPublish:
		archive, err := k.Machine.Pack(ctx)
		if err != nil {
			return contracts.DeskReply{}, err
		}
		said, err := k.Repository.Publish(ctx, archive, plain(*req.Note))
		if err != nil {
			return contracts.DeskReply{}, err
		}
		reply, err := k.ask(ctx, contracts.DeskRequest{ID: req.ID, Do: contracts.DeskTaskRun, Command: new("true")}) // for its files
		if err != nil {
			reply = contracts.DeskReply{ID: req.ID, Files: []contracts.DeskFile{}}
		}
		reply.Shown, reply.Exit = said, nil
		return reply, nil
	}
	return k.ask(ctx, req)
}

// whole says whether a request has all that it needs, and nothing else.
func whole(r contracts.DeskRequest) bool {
	has := [5]bool{r.Command != nil, r.Path != nil, r.Text != nil, r.Page != nil, r.Note != nil}
	switch r.Do {
	case contracts.DeskTaskRun:
		return has == [5]bool{true, false, false, false, false} && !strings.ContainsRune(*r.Command, 0)
	case contracts.DeskTaskWrite:
		return has == [5]bool{false, true, true, false, false}
	case contracts.DeskTaskRead:
		return has == [5]bool{false, true, false, false, false}
	case contracts.DeskTaskOpen:
		return has == [5]bool{false, false, false, true, false}
	case contracts.DeskTaskPublish:
		return has == [5]bool{false, false, false, false, true} && !strings.ContainsRune(*r.Note, 0)
	}
	return false
}

func (k *Keeper) ask(ctx context.Context, req contracts.DeskRequest) (contracts.DeskReply, error) {
	raw, err := contracts.Marshal(req)
	if err != nil {
		return contracts.DeskReply{}, err
	}
	out, err := k.Machine.Do(ctx, raw)
	if err != nil {
		return contracts.DeskReply{}, err
	}
	reply, err := contracts.Decode[contracts.DeskReply](bytes.TrimSpace(out))
	if err != nil {
		return contracts.DeskReply{}, errors.New("its answer was none") // and not what it said instead
	}
	if reply.ID != req.ID {
		return contracts.DeskReply{}, errors.New("it answered something else")
	}
	reply.Shown = plain(reply.Shown)
	files := []contracts.DeskFile{}
	for _, f := range reply.Files {
		if plainPath(f.Path) {
			files = append(files, f)
		}
	}
	reply.Files = files
	return reply, nil
}

func quote(s string) string {
	raw, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(raw)
}

// plain is a text without anything that steers a screen.
func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || unicode.IsPrint(r) {
			return r
		}
		return -1
	}, s)
	all := []rune(s)
	return string(all[:min(len(all), mostShown)])
}
