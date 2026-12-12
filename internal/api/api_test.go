package api_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strconv"

	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/api"
	"symbios/internal/budget"
	"symbios/internal/runtime"
)

func setup(t testing.TB, token string) (*httptest.Server, *runtime.Runtime) {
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

const blockPath = "/v1/worlds/wld_island/blocks"

// Set Accept-Encoding explicitly so the transport preserves the wire bytes.
func blockResponse(t testing.TB, target string) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, data
}
func download(t *testing.T, target string) contracts.BlockWorld {
	t.Helper()
	code, h, compressed := blockResponse(t, target)
	if code != 200 || h.Get("Content-Type") != "application/json" || h.Get("Content-Encoding") != "gzip" {
		t.Fatalf("download status %d, headers %v", code, h)
	}
	g, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	data, err := io.ReadAll(g)
	if err != nil {
		t.Fatal(err)
	}
	w, err := contracts.Decode[contracts.BlockWorld](data)
	if err != nil {
		t.Fatal(err)
	}
	return w
}
func TestBlocksAtStartEqualsExport(t *testing.T) {
	srv, rt := setup(t, "")
	_, want := bt.Island(t)
	got := download(t, srv.URL+blockPath)
	epoch := rt.Epoch()
	want.Epoch = &epoch
	want.EventCursor = rt.Snapshot().EventCursor
	if !reflect.DeepEqual(got, want) {
		t.Fatal("download differs from the installed export or live epoch/cursor")
	}
}
func TestBlocksPartialListsExactlyRequested(t *testing.T) {
	srv, rt := setup(t, "")
	w := download(t, srv.URL+blockPath+"?chunks=5119,0,17")
	var ids []int64
	for _, ch := range w.Chunks {
		ids = append(ids, ch.I)
	}
	full := download(t, srv.URL+blockPath)
	if !reflect.DeepEqual(w.Props, full.Props) || !reflect.DeepEqual(w.Plants, full.Plants) {
		t.Fatal("partial omitted public projection")
	}
	if !slices.Equal(ids, []int64{0, 17, 5119}) || w.Fingerprint != rt.Snapshot().Blocks.Fingerprint {
		t.Fatal(ids, w.Fingerprint)
	}
}
func TestBlocksRejectsBadChunkLists(t *testing.T) {
	srv, _ := setup(t, "")
	entries := make([]string, 513)
	for i := range entries {
		entries[i] = strconv.Itoa(i)
	}
	queries := []string{"chunks=1&chunks=2", "chunks=1;chunks=2", "chunks=%zz"}
	for _, value := range []string{"", "a", "1,,2", "-1", "+1", "1 ,2", "5120", "1,1", "1,01", strings.Join(entries, ","), "99999999999999999999"} {
		queries = append(queries, "chunks="+url.QueryEscape(value))
	}
	for i, q := range queries {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			code, h, body := blockResponse(t, srv.URL+blockPath+"?"+q)
			e := mustContract[contracts.APIError](t, code, 400, body)
			if h.Get("Content-Encoding") != "" || e.Code != contracts.ErrorCodeBadRequest || !strings.HasPrefix(e.Message, "chunks: ") {
				t.Fatal(h, e)
			}
		})
	}
}
func TestBlocksUnknownWorld(t *testing.T) {
	srv, _ := setup(t, "")
	code, h, body := blockResponse(t, srv.URL+"/v1/worlds/wld_missing/blocks")
	e := mustContract[contracts.APIError](t, code, 404, body)
	if e.Code != contracts.ErrorCodeNotFound || h.Get("Content-Encoding") != "" {
		t.Fatal(e, h)
	}
}
func TestBlocksIsConsistentWhileTicking(t *testing.T) {
	srv, rt := setup(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- rt.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	initial := rt.Snapshot().EventCursor
	var latest contracts.EventCursor
	for i := range 20 {
		if i == 10 {
			if err := rt.SetPaused(ctx, true, "download test"); err != nil {
				t.Fatal(err)
			}
			if err := rt.SetPaused(ctx, false, "download test"); err != nil {
				t.Fatal(err)
			}
		}
		before := rt.Snapshot().EventCursor
		w := download(t, srv.URL+blockPath)
		if err := blocks.VerifyFingerprints(w); err != nil {
			t.Fatal(err)
		}
		latest = w.EventCursor
		if w.EventCursor < before || w.EventCursor > rt.Snapshot().EventCursor {
			t.Fatal("download cursor outside surrounding snapshots", w.EventCursor)
		}
	}
	if latest <= initial {
		t.Fatal("download cursor did not observe committed events")
	}
	if rt.Snapshot().Tick == 0 {
		t.Fatal("no concurrent ticks")
	}
}
func BenchmarkBlocksFullDownload(b *testing.B) {
	srv, _ := setup(b, "")
	for b.Loop() {
		code, _, data := blockResponse(b, srv.URL+blockPath)
		if code != http.StatusOK {
			b.Fatal(code)
		}
		b.ReportMetric(float64(len(data)), "gzip-B/op")
	}
}

// TestBlocksEndpointServesSceneryState clears a tall pine and downloads the
// world (E4, I14): the cleared prop carries cleared: true, no other prop gains
// scenery state, and gathersLeft stays absent. Scenery changes the fingerprint; the summary revision is the clear's seq.
func TestBlocksEndpointServesSceneryState(t *testing.T) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	// ent_000001 stands at the centre of feet cell (247, 18, 282), within
	// reach of scn_000003, the clearable prop nearest the spawn.
	const pine = contracts.SceneryID("scn_000003")
	data.Entities = slices.Clone(data.Entities)
	if data.Entities[0].ID != "ent_000001" {
		t.Fatalf("first seed entity %s", data.Entities[0].ID)
	}
	data.Entities[0].Transform.Position = contracts.Vec3{X: -4.25, Y: 1, Z: 13.25}
	log := runtime.NewMemoryEventLog()
	rt, err := runtime.New(runtime.Config{}, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer((&api.Server{Runtime: rt, Events: log}).Handler())
	t.Cleanup(srv.Close)
	start := download(t, srv.URL+blockPath)

	cmd := contracts.ActionCommand{CommandID: "cmd_clearpine01", WorldID: "wld_island", CreatureID: "ent_000001",
		Issuer: contracts.CommandIssuerTestScript, ExpiresAtTick: 10, IssuedAtUnixMillis: 1796637600000,
		Action: contracts.ActionParams{ClearParams: &contracts.ClearParams{SceneryID: pine}}}
	if o, err := rt.SubmitAction(t.Context(), cmd); err != nil || o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("clear: %+v %v", o, err)
	}
	for o, _ := rt.Outcome(cmd.CommandID); o.Status != contracts.ActionStatusCompleted; o, _ = rt.Outcome(cmd.CommandID) {
		if o.Status != contracts.ActionStatusAccepted && o.Status != contracts.ActionStatusRunning || rt.Snapshot().Tick > 200 {
			t.Fatalf("clear: %+v", o)
		}
		tick(t, rt, 1)
	}
	all, _, err := log.After(t.Context(), "wld_island", 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var clearSeq contracts.EventSeq
	for _, e := range all {
		if b := e.Payload.BlocksChangedEvent; b != nil {
			if clearSeq != 0 || b.Cause != contracts.BlockChangeCauseClear || len(b.Chunks) != 0 {
				t.Fatalf("unexpected blocks_changed %+v", b)
			}
			clearSeq = e.Seq
		}
	}

	w := download(t, srv.URL+blockPath)
	if len(w.Props) != len(start.Props) {
		t.Fatalf("%d props after the clear, %d before", len(w.Props), len(start.Props))
	}
	for i, p := range w.Props {
		if p.GathersLeft != nil {
			t.Fatalf("prop %s carries gathersLeft %d before any gather", p.ID, *p.GathersLeft)
		}
		if cleared := p.Cleared != nil; cleared != (p.ID == pine) || cleared && !*p.Cleared {
			t.Fatalf("prop %s cleared %v", p.ID, p.Cleared)
		}
		if p.ID != pine && !reflect.DeepEqual(p, start.Props[i]) {
			t.Fatalf("prop %s changed: %+v", p.ID, p)
		}
	}
	snap := rt.Snapshot()
	if clearSeq == 0 || w.Fingerprint == start.Fingerprint || snap.Blocks != (contracts.BlockSummary{Revision: contracts.EventCursor(clearSeq), Fingerprint: w.Fingerprint}) {
		t.Fatalf("clear seq %d; fingerprint %s, was %s; snapshot blocks %+v", clearSeq, w.Fingerprint, start.Fingerprint, snap.Blocks)
	}
	for _, ch := range w.Chunks {
		if ch.Revision != 0 {
			t.Fatalf("a clear stamped chunk %d with %d", ch.I, ch.Revision)
		}
	}
}
