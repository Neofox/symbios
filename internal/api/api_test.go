package api_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/api"
	"symbios/internal/budget"
	"symbios/internal/runtime"
)

func setup(t *testing.T, token string) (*httptest.Server, *runtime.Runtime) {
	t.Helper()
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	log := runtime.NewMemoryEventLog()
	rt, err := runtime.New(runtime.Config{}, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	ledger, err := budget.NewLedger(budget.NewMemoryStore(), budget.PriceTable{}, budget.DefaultPolicy(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer((&api.Server{Runtime: rt, Events: log, Budget: ledger, AdminToken: token}).Handler())
	t.Cleanup(srv.Close)
	return srv, rt
}

func get(t *testing.T, url, auth string) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("%s: baseline headers missing", url)
	}
	return resp.StatusCode, body
}

// mustContract asserts status and that the body validates as the contract.
func mustContract[T contracts.Contract](t *testing.T, status, want int, body []byte) T {
	t.Helper()
	if status != want {
		t.Fatalf("status %d (want %d): %s", status, want, body)
	}
	v, err := contracts.Decode[T](body)
	if err != nil {
		t.Fatalf("body is not a valid contract: %v\n%s", err, body)
	}
	return v
}

func TestHealthAndReadiness(t *testing.T) {
	srv, rt := setup(t, "")
	if code, _ := get(t, srv.URL+"/healthz", ""); code != 200 {
		t.Fatalf("healthz %d", code)
	}
	code, body := get(t, srv.URL+"/readyz", "")
	if e := mustContract[contracts.APIError](t, code, 503, body); e.Code != contracts.ErrorCodeUnavailable {
		t.Fatalf("readyz before loop: %+v", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- rt.Run(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for !rt.Running() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if code, _ := get(t, srv.URL+"/readyz", ""); code != 200 {
		t.Fatalf("readyz with loop: %d", code)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSnapshotAndEvents(t *testing.T) {
	srv, rt := setup(t, "")
	for range 3 {
		_ = rt.Tick(context.Background())
	}
	_ = rt.SetPaused(context.Background(), true, "test")
	_ = rt.SetPaused(context.Background(), false, "test")

	code, body := get(t, srv.URL+"/v1/worlds/wld_island/snapshot", "")
	snap := mustContract[contracts.WorldSnapshot](t, code, 200, body)
	if snap.EventCursor != 3 || snap.Tick != 3 || len(snap.Entities) == 0 {
		t.Fatalf("snapshot: cursor %d tick %d entities %d", snap.EventCursor, snap.Tick, len(snap.Entities))
	}

	code, body = get(t, srv.URL+"/v1/worlds/wld_island/events?after=1&limit=1", "")
	page := mustContract[contracts.EventPage](t, code, 200, body)
	if len(page.Events) != 1 || page.Events[0].Seq != 2 || page.Cursor != 2 || !page.HasMore {
		t.Fatalf("page 1: %+v", page)
	}
	code, body = get(t, srv.URL+"/v1/worlds/wld_island/events?after=2", "")
	page = mustContract[contracts.EventPage](t, code, 200, body)
	if len(page.Events) != 1 || page.Cursor != 3 || page.HasMore {
		t.Fatalf("page 2: %+v", page)
	}
	code, body = get(t, srv.URL+"/v1/worlds/wld_island/events?after=3", "")
	page = mustContract[contracts.EventPage](t, code, 200, body)
	if len(page.Events) != 0 || page.Cursor != 3 {
		t.Fatalf("empty page: %+v", page)
	}

	for url, want := range map[string]int{
		"/v1/worlds/wld_island/events?after=99":  409,
		"/v1/worlds/wld_island/events?after=-1":  400,
		"/v1/worlds/wld_island/events?limit=501": 400,
		"/v1/worlds/wld_island/events?after=abc": 400,
		"/v1/worlds/wld_other/snapshot":          404,
		"/nope":                                  404,
	} {
		code, body := get(t, srv.URL+url, "")
		mustContract[contracts.APIError](t, code, want, body)
	}
}

func TestAdminRequiresToken(t *testing.T) {
	srv, _ := setup(t, "s3cret-admin-token")
	code, body := get(t, srv.URL+"/v1/admin/budget", "")
	mustContract[contracts.APIError](t, code, 401, body)
	code, body = get(t, srv.URL+"/v1/admin/budget", "Bearer wrong")
	mustContract[contracts.APIError](t, code, 401, body)
	code, body = get(t, srv.URL+"/v1/admin/budget", "Bearer s3cret-admin-token")
	st := mustContract[contracts.BudgetStatus](t, code, 200, body)
	if st.PricingVerified || st.MonthlyAllowanceMicrodollars != 100_000_000 {
		t.Fatalf("budget status: %+v", st)
	}

	disabled, _ := setup(t, "")
	code, body = get(t, disabled.URL+"/v1/admin/budget", "Bearer anything")
	mustContract[contracts.APIError](t, code, 403, body)
}

func TestCheckBind(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:8080": true, "[::1]:8080": true, "localhost:8080": true,
		":8080": false, "0.0.0.0:8080": false, "192.168.1.10:8080": false,
	} {
		err := api.CheckBind(addr, "")
		if (err == nil) != ok {
			t.Errorf("CheckBind(%q, no token) = %v", addr, err)
		}
		if err := api.CheckBind(addr, "tok"); err != nil {
			t.Errorf("CheckBind(%q, token) = %v", addr, err)
		}
	}
	if err := api.CheckBind("nonsense", "tok"); err == nil || !strings.Contains(err.Error(), "bad listen") {
		t.Errorf("malformed address accepted: %v", err)
	}
}
