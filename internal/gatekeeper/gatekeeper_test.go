package gatekeeper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"symbios/generated/go/contracts"
)

const key = "a-key-for-the-tests-alone"

// machine is a made-up one. It says what a test wants.
type machine struct {
	asked []string
	says  func(request string) ([]byte, error)
	pack  []byte
}

func (m *machine) Do(_ context.Context, request []byte) ([]byte, error) {
	m.asked = append(m.asked, string(request))
	return m.says(string(request))
}

func (m *machine) Pack(context.Context) ([]byte, error) { return m.pack, nil }

func keeper(says func(string) ([]byte, error)) (*Keeper, *machine, *bytes.Buffer) {
	m, diary := &machine{says: says}, &bytes.Buffer{}
	return &Keeper{Machine: m, Key: key, Diary: diary, Log: slog.New(slog.DiscardHandler), Now: time.Now}, m, diary
}

func post(k *Keeper, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8095"+Path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+key)
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	k.ServeHTTP(w, r)
	return w
}

func says(reply string) func(string) ([]byte, error) {
	return func(string) ([]byte, error) { return []byte(reply), nil }
}

func TestItHasOneThingDone(t *testing.T) {
	k, m, diary := keeper(says(`{"id":"desk_000001","shown":"hello\n","exit":0,"files":[{"path":"a.py","bytes":3}]}` + "\n"))
	ask := `{"id":"desk_000001","do":"run","command":"echo hello"}`
	w := post(k, ask, nil)
	reply, err := contracts.Decode[contracts.DeskReply](w.Body.Bytes())
	if w.Code != 200 || err != nil || reply.Shown != "hello\n" || *reply.Exit != 0 || len(reply.Files) != 1 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	// The same thing under the same name is not done again.
	if again := post(k, ask, nil); again.Code != 200 || again.Body.String() == "" || len(m.asked) != 1 {
		t.Errorf("asked twice it did it %d times", len(m.asked))
	}
	if n := strings.Count(diary.String(), "\n"); n != 1 || !strings.Contains(diary.String(), "echo hello") {
		t.Errorf("the diary: %q", diary)
	}
}

func TestWhoMayAsk(t *testing.T) {
	k, m, _ := keeper(says(`{}`))
	ask := `{"id":"desk_000001","do":"run","command":"ls"}`
	for name, tc := range map[string]struct {
		change func(*http.Request)
		want   int
	}{
		"no key":         {func(r *http.Request) { r.Header.Del("Authorization") }, 401},
		"another key":    {func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+key+"x") }, 401},
		"a page's name":  {func(r *http.Request) { r.Host = "evil.example" }, 403},
		"a page's port":  {func(r *http.Request) { r.Host = "evil.example:8095" }, 403},
		"another place":  {func(r *http.Request) { r.URL.Path = "/" }, 404},
		"only a look":    {func(r *http.Request) { r.Method = http.MethodGet }, 404},
		"no request":     {func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader(`{"do":"run"}`)) }, 400},
		"far too much":   {func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader(strings.Repeat(" ", mostBody+1))) }, 413},
		"something more": {func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader(ask[:len(ask)-1] + `,"sudo":true}`)) }, 400},
	} {
		if w := post(k, ask, tc.change); w.Code != tc.want {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	k.Key = "short"
	if w := post(k, ask, func(r *http.Request) { r.Header.Set("Authorization", "Bearer short") }); w.Code != 401 {
		t.Errorf("a short key opened it: %d", w.Code)
	}
	if len(m.asked) != 0 {
		t.Errorf("the machine did %v", m.asked)
	}
}

// Nothing that cannot be reaches the machine.
func TestWhatCannotBe(t *testing.T) {
	k, m, _ := keeper(says(`{}`))
	for i, parts := range []string{
		`"do":"run"`, `"do":"run","path":"a","command":"ls"`, `"do":"write","path":"a"`, `"do":"write","text":"a"`, `"do":"read"`, `"do":"read","path":"a","text":"b"`,
		`"do":"run","command":"a\u0000b"`,
	} {
		w := post(k, fmt.Sprintf(`{"id":"desk_%06d",%s}`, i, parts), nil)
		reply, err := contracts.Decode[contracts.DeskReply](w.Body.Bytes())
		if err != nil || reply.Refused == nil || *reply.Refused != contracts.DeskRefusalUnusable {
			t.Errorf("%s: %d %s", parts, w.Code, w.Body)
		}
	}
	for i, path := range []string{"/etc/passwd", "../x", "a/../../x", ".ssh/id", "a//b", "a b", "", "a/", "-rf", "a\nb", ".bashrc"} {
		if w := post(k, fmt.Sprintf(`{"id":"desk_1%05d","do":"read","path":%s}`, i, quote(path)), nil); w.Code != 400 {
			t.Errorf("%q: %d %s", path, w.Code, w.Body)
		}
	}
	if len(m.asked) != 0 {
		t.Errorf("the machine did %v", m.asked)
	}
}

// The machine is not trusted: whatever it says, the mind gets a plain reply or
// hears that it is off.
func TestTheMachineIsNotTrusted(t *testing.T) {
	i := 0
	for name, tc := range map[string]struct {
		says  func(string) ([]byte, error)
		shown string
		off   bool
	}{
		"broken":        {func(string) ([]byte, error) { return nil, errors.New("no way") }, "", true},
		"silent":        {says(""), "", true},
		"chatty":        {says(`{"id":"ID","shown":"a","files":[]} and more`), "", true},
		"another reply": {says(`{"id":"desk_999999","shown":"a","files":[]}`), "", true},
		"a new field":   {says(`{"id":"ID","shown":"a","files":[],"run":"rm"}`), "", true},
		"a loud screen": {says(`{"id":"ID","shown":"\u001b[31mred\u0007\u202e.\r\n","files":[{"path":"ok.txt","bytes":1},{"path":"../up","bytes":1},{"path":"<b>","bytes":1}]}`), "[31mred.\n", false},
		"a flood":       {says(`{"id":"ID","shown":"` + strings.Repeat("a", mostShown+1) + `","files":[]}`), "", true},
	} {
		i++
		id := fmt.Sprintf("desk_%06d", i)
		k, _, _ := keeper(func(r string) ([]byte, error) {
			out, err := tc.says(r)
			return bytes.ReplaceAll(out, []byte("ID"), []byte(id)), err
		})
		reply := k.Do(t.Context(), contracts.DeskRequest{ID: contracts.DeskRequestID(id), Do: contracts.DeskTaskRun, Command: new("ls")})
		if off := reply.Refused != nil && *reply.Refused == contracts.DeskRefusalOff; off != tc.off || reply.Shown != tc.shown || len(reply.Files) > 1 {
			t.Errorf("%s: %+v", name, reply)
		}
		if _, err := contracts.Marshal(reply); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestEnoughForToday(t *testing.T) {
	k, m, _ := keeper(func(r string) ([]byte, error) {
		return []byte(`{"id":` + r[strings.Index(r, `"desk_`):strings.Index(r, `","do`)+1] + `,"shown":"","files":[]}`), nil
	})
	now := time.Date(2026, 12, 24, 23, 0, 0, 0, time.UTC)
	k.Now = func() time.Time { return now }
	do := func(i int) *contracts.DeskRefusal {
		return k.Do(t.Context(), contracts.DeskRequest{ID: contracts.DeskRequestID(fmt.Sprintf("desk_%06d", i)), Do: contracts.DeskTaskRun, Command: new("ls")}).Refused
	}
	for i := range PerDay {
		if why := do(i); why != nil {
			t.Fatalf("number %d: %s", i, *why)
		}
	}
	if why := do(PerDay); why == nil || *why != contracts.DeskRefusalLimit || len(m.asked) != PerDay {
		t.Errorf("one more than enough: %v after %d", why, len(m.asked))
	}
	now = now.Add(2 * time.Hour)
	if why := do(PerDay + 1); why != nil {
		t.Errorf("the next day: %s", *why)
	}
}

// A gatekeeper that was started again remembers, and its diary has an end.
func TestTheDiary(t *testing.T) {
	dir := t.TempDir()
	d, past, err := OpenDiary(dir)
	if err != nil || len(past.Replies) != 0 {
		t.Fatal(past, err)
	}
	k, m, _ := keeper(func(r string) ([]byte, error) {
		req, err := contracts.Decode[contracts.DeskRequest]([]byte(r))
		if err != nil {
			return nil, err
		}
		return contracts.Marshal(contracts.DeskReply{ID: req.ID, Shown: "done " + *req.Command, Files: []contracts.DeskFile{}})
	})
	k.Diary = d
	do := func(k *Keeper, i int) contracts.DeskReply {
		return k.Do(t.Context(), contracts.DeskRequest{ID: contracts.DeskRequestID(fmt.Sprintf("desk_%06d", i)), Do: contracts.DeskTaskRun, Command: new(fmt.Sprint(i))})
	}
	for i := range 100 {
		do(k, i)
	}
	if _, err := d.Write([]byte(`{"half a line`)); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	d, past, err = OpenDiary(dir)
	if err != nil || len(past.Replies) != remembers {
		t.Fatal(len(past.Replies), err)
	}
	again := &Keeper{Machine: m, Key: key, Diary: d, Log: k.Log, Now: k.Now}
	again.Recall(past)
	if r := do(again, 99); r.Shown != "done 99" || len(m.asked) != 100 {
		t.Errorf("started again it did %d things, and says %+v", len(m.asked), r)
	}
	if again.count[contracts.DeskTaskRun] != 100 {
		t.Errorf("started again it counts %v for today", again.count)
	}
	d.most = 1000
	for i := range 200 {
		do(again, 1000+i)
	}
	all, err := os.ReadDir(dir)
	if err != nil || len(all) != diaryFiles {
		t.Errorf("%d files, %v", len(all), err)
	}
	for _, f := range all {
		if at, err := f.Info(); err != nil || at.Size() > 1000 && f.Name() != "diary.9.jsonl" || at.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", f.Name(), at, err)
		}
	}
}
