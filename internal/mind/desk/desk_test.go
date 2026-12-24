package desk

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"symbios/generated/go/contracts"
)

const key = "a-key-for-the-tests-alone"

func TestTheMachineAnswers(t *testing.T) {
	status, body := 200, `{"id":"desk_000001","shown":"hello\n","exit":0,"files":[]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if _, err := contracts.Decode[contracts.DeskRequest](raw); err != nil || r.URL.Path != "/v1/desk" || r.Header.Get("Authorization") != "Bearer "+key {
			t.Errorf("%s %s: %v", r.URL.Path, raw, err)
		}
		w.Header().Set("Location", "http://127.0.0.1:1/")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	c, err := New(srv.URL, key, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ask := func() contracts.DeskReply {
		return c.Do(t.Context(), contracts.DeskRequest{ID: "desk_000001", Do: contracts.DeskTaskRun, Command: new("echo hello")})
	}
	if r := ask(); r.Shown != "hello\n" || r.Refused != nil {
		t.Errorf("%+v", r)
	}
	for _, tc := range []struct {
		status int
		body   string
	}{{401, body}, {302, body}, {200, `{}`}, {200, `{"id":"desk_000002","shown":"","files":[]}`}, {200, ""}} {
		status, body = tc.status, tc.body
		if r := ask(); r.Refused == nil || *r.Refused != contracts.DeskRefusalOff || r.ID != "desk_000001" {
			t.Errorf("%d %q: %+v", tc.status, tc.body, r)
		}
	}
	srv.Close()
	if r := ask(); r.Refused == nil || *r.Refused != contracts.DeskRefusalOff {
		t.Errorf("without a gatekeeper: %+v", r)
	}
}

// Its key goes to this computer alone.
func TestOnlyOnThisComputer(t *testing.T) {
	for _, base := range []string{"", "http://example.com", "https://127.0.0.1:8095", "http://10.0.0.1:8095", "http://127.0.0.1:8095/x", "http://localhost.example:8095"} {
		if _, err := New(base, key, slog.New(slog.DiscardHandler)); err == nil {
			t.Errorf("%q is taken", base)
		}
	}
	if _, err := New("http://127.0.0.1:8095", "short", slog.New(slog.DiscardHandler)); err == nil {
		t.Error("a short key is taken")
	}
}
