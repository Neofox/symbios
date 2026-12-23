package api_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

func (w *island) letter(body string, header ...string) (int, []byte) {
	w.t.Helper()
	req, err := http.NewRequestWithContext(w.t.Context(), http.MethodPost, w.srv.URL+"/v1/worlds/wld_island/letters", strings.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		w.t.Fatal(err)
	}
	return resp.StatusCode, raw
}

func (w *island) box() []contracts.Letter {
	w.t.Helper()
	status, raw := get(w.t, w.srv.URL+"/v1/worlds/wld_island/letters", "")
	page, err := contracts.Decode[contracts.LetterPage](raw)
	if status != http.StatusOK || err != nil {
		w.t.Fatalf("%d %s: %v", status, raw, err)
	}
	return page.Letters
}

// What a visitor writes lies in the box at once, and a crash does not lose it.
func TestAVisitorsLetter(t *testing.T) {
	w := newIsland(t)
	if l := w.box(); len(l) != 0 {
		t.Fatalf("the box opens with %+v", l)
	}
	w.ticks(7)
	status, raw := w.letter(`{"name":"Jo","words":"What do you need?"}`)
	posted, err := contracts.Decode[contracts.Letter](raw)
	if status != http.StatusCreated || err != nil || posted.ID != 1 || posted.From != contracts.LetterFromVisitor || posted.WrittenTick != 7 {
		t.Fatalf("%d %s: %v", status, raw, err)
	}
	w.ticks(4) // no checkpoint since: only the log knows
	w.crash()
	w.start()
	if l := w.box(); len(l) != 1 || l[0].Words != "What do you need?" || *l[0].Name != "Jo" || l[0].ReadTick != nil {
		t.Fatalf("after the crash the box holds %+v", l)
	}
	if status, raw := w.letter(`{"words":"And another thing."}`); status != http.StatusCreated || w.box()[1].ID != 2 {
		t.Fatalf("%d %s", status, raw)
	}
}

func TestLettersAreRefused(t *testing.T) {
	w := newIsland(t)
	const good = `{"words":"Hello"}`
	for name, tc := range map[string]struct {
		body   string
		header []string
		want   int
	}{
		"from another site":   {good, []string{"Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site"}, http.StatusForbidden},
		"from an old browser": {good, []string{"Origin", "https://evil.example"}, http.StatusForbidden},
		"as a form":           {good, []string{"Content-Type", "text/plain"}, http.StatusBadRequest},
		"without words":       {`{"name":"Jo"}`, nil, http.StatusBadRequest},
		"empty":               {`{"words":"   "}`, nil, http.StatusBadRequest},
		"too long":            {`{"words":"` + strings.Repeat("a", 601) + `"}`, nil, http.StatusBadRequest},
		"with an order":       {`{"words":"Hi","command":"dig"}`, nil, http.StatusBadRequest},
		"no JSON":             {`Hello`, nil, http.StatusBadRequest},
		"with a zero byte":    {`{"words":"a\u0000b"}`, nil, http.StatusBadRequest},
		"from an odd name":    {`{"name":"J\u0000","words":"Hi"}`, nil, http.StatusBadRequest},
	} {
		if status, raw := w.letter(tc.body, tc.header...); status != tc.want {
			t.Errorf("%s: %d %s, want %d", name, status, raw, tc.want)
		}
	}
	// A page that has pointed its own name at this computer.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, w.srv.URL+"/v1/worlds/wld_island/letters", strings.NewReader(good))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "evil.example:8080"
	for k, v := range map[string]string{"Content-Type": "application/json", "Origin": "http://evil.example:8080", "Sec-Fetch-Site": "same-origin"} {
		req.Header.Set(k, v)
	}
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("by a borrowed name: %v, %v", resp, err)
	}
	if l := w.box(); len(l) != 0 {
		t.Errorf("the box holds %+v", l)
	}
	// The owner may serve the viewer under a name. Then that one is no stranger.
	w.api.Hosts = []string{"viewer.example.ts.net"}
	for host, want := range map[string]int{"Viewer.example.ts.net:8446": http.StatusCreated, "evil.example:8446": http.StatusForbidden} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, w.srv.URL+"/v1/worlds/wld_island/letters", strings.NewReader(good))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "https://"+host)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != want {
			t.Errorf("at %s: %v, %v, want %d", host, resp, err, want)
		}
	}
	if status, _ := w.letter(good, "Sec-Fetch-Site", "same-origin"); status != http.StatusCreated {
		t.Errorf("from the viewer's own page: %d", status)
	}
	for range 18 {
		w.letter(good)
	}
	if status, raw := w.letter(good); status != http.StatusConflict || len(w.box()) != 20 {
		t.Errorf("into the full box: %d %s", status, raw)
	}

	w.api.AdminToken = strings.Repeat("t", 24)
	if status, _ := w.letter(good); status != http.StatusForbidden {
		t.Errorf("without the token: %d", status)
	}
	if status, _ := w.letter(good, "Authorization", "Bearer "+w.api.AdminToken); status != http.StatusConflict {
		t.Errorf("with the token: %d", status)
	}
}
