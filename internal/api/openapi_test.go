package api_test

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TestOpenAPIRoutesAreServed fails when observer.openapi.json documents a
// route the handler does not serve (planned routes are marked
// x-symbios-planned and skipped), or the handler drifts from the document.
func TestOpenAPIRoutesAreServed(t *testing.T) {
	raw, err := os.ReadFile("../../contracts/v1/openapi/observer.openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	srv, _ := setup(t)
	served := 0
	for path, item := range doc.Paths {
		if _, planned := item["x-symbios-planned"]; planned {
			continue
		}
		for method := range item {
			if strings.HasPrefix(method, "x-") || method == "parameters" {
				continue
			}
			url := srv.URL + strings.NewReplacer("{worldId}", "wld_island", "{creatureId}", "ent_000001").Replace(path)
			req := httptest.NewRequest(strings.ToUpper(method), url, nil)
			req.RequestURI = ""
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			// This world has no door, so its creature has no panel either. An
			// address that is not served at all says so.
			if resp.StatusCode == http.StatusNotFound && strings.Contains(string(body), "no such endpoint") {
				t.Errorf("%s %s is documented but not served", strings.ToUpper(method), path)
			}
			served++
		}
	}
	if served < 5 {
		t.Fatalf("only %d documented routes checked", served)
	}
}
