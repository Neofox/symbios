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
}

const (
	// Path is where the mind asks.
	Path = "/v1/desk"

	mostBody  = 128 << 10
	mostReply = 256 << 10
	mostShown = 6000
	remembers = 64 // the last replies, so that nothing is done twice
	patience  = 45 * time.Second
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

	mu    sync.Mutex
	day   string
	count int
	done  []contracts.DeskReply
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
		return contracts.DeskReply{ID: req.ID, Files: []contracts.DeskFile{}, Refused: &why}
	}
	began := k.Now()
	if day := began.Format(time.DateOnly); day != k.day {
		k.day, k.count = day, 0
	}
	if !whole(req) {
		return refused(contracts.DeskRefusalUnusable)
	}
	if k.count >= PerDay {
		return refused(contracts.DeskRefusalLimit)
	}
	k.count++
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	reply, err := k.ask(ctx, req)
	if err != nil {
		k.Log.Warn("gatekeeper: the machine did not answer", "do", req.Do, "err", err)
		reply = refused(contracts.DeskRefusalOff)
	}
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

// whole says whether a request has all that it needs, and nothing else.
func whole(r contracts.DeskRequest) bool {
	switch r.Do {
	case contracts.DeskTaskRun:
		return r.Command != nil && r.Path == nil && r.Text == nil && !strings.ContainsRune(*r.Command, 0)
	case contracts.DeskTaskWrite:
		return r.Command == nil && r.Path != nil && r.Text != nil
	case contracts.DeskTaskRead:
		return r.Command == nil && r.Path != nil && r.Text == nil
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
		if contracts.Validate("DeskRequest", []byte(`{"id":"desk_000000","do":"read","path":`+quote(f.Path)+`}`)) == nil {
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
