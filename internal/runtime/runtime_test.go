package runtime_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

func newRuntime(t *testing.T) *runtime.Runtime {
	t.Helper()
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	r, err := runtime.New(runtime.Config{Now: func() time.Time { return now }}, data, nil, runtime.NewMemoryEventLog())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSnapshotProjectionIsAValidContract(t *testing.T) {
	r := newRuntime(t)
	for range 25 {
		if err := r.Tick(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	s := r.Snapshot()
	if s.Tick != 25 || s.Revision != 25 || s.EventCursor != 1 || s.Epoch != r.Epoch() {
		t.Fatalf("snapshot cursors: tick %d revision %d events %d", s.Tick, s.Revision, s.EventCursor)
	}
	if _, err := contracts.Encode(s); err != nil {
		t.Fatalf("snapshot violates the WorldSnapshot contract: %v", err)
	}
}

func TestSnapshotBeforeFirstTickIsValid(t *testing.T) {
	s := newRuntime(t).Snapshot()
	if s.Tick != 0 || s.Revision != 0 || s.EventCursor != 1 {
		t.Fatalf("initial cursors: tick %d revision %d events %d", s.Tick, s.Revision, s.EventCursor)
	}
	if _, err := contracts.Encode(s); err != nil {
		t.Fatalf("initial snapshot violates the WorldSnapshot contract: %v", err)
	}
}

func TestPauseStopsTicksAndIsDurable(t *testing.T) {
	ctx := context.Background()
	r := newRuntime(t)
	_ = r.Tick(ctx)
	if err := r.SetPaused(ctx, true, "admin"); err != nil {
		t.Fatal(err)
	}
	before := r.Snapshot()
	_ = r.Tick(ctx)
	after := r.Snapshot()
	if after.Tick != before.Tick || after.Status.Simulation != contracts.SimulationStatePaused {
		t.Fatalf("paused runtime advanced: %d -> %d", before.Tick, after.Tick)
	}
	if after.EventCursor != 2 {
		t.Fatalf("pause must record a durable event, cursor %d", after.EventCursor)
	}
}

func TestEpochsDifferPerProcess(t *testing.T) {
	if runtime.NewEpoch() == runtime.NewEpoch() {
		t.Fatal("epochs must be unique")
	}
}

func TestMindClientValidatesBothDirections(t *testing.T) {
	reqRaw, err := os.ReadFile("../../contracts/v1/fixtures/valid/DecisionRequest/rule-based-no-budget.json")
	if err != nil {
		t.Fatal(err)
	}
	req, err := contracts.Decode[contracts.DecisionRequest](reqRaw)
	if err != nil {
		t.Fatal(err)
	}
	req.DeadlineUnixMillis = contracts.UnixMillis(time.Now().Add(5 * time.Second).UnixMilli())
	resRaw, _ := os.ReadFile("../../contracts/v1/fixtures/valid/DecisionProposal/rule-based-wait.json")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, hr *http.Request) {
		if hr.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"code":"unauthorized","message":"bad token"}`))
			return
		}
		_, _ = w.Write(resRaw)
	}))
	defer srv.Close()

	c := &runtime.MindClient{BaseURL: srv.URL, Token: "secret"}
	res, err := c.Decide(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.DecisionProposal == nil || res.DecisionProposal.Provider != contracts.CognitionProviderRuleBased {
		t.Fatalf("unexpected result %+v", res)
	}
	// A complete proposal plus whitespace fills the limit exactly. A
	// trailing byte outside that prefix must not evade validation.
	payload := append(resRaw, bytes.Repeat([]byte(" "), (1<<20)-len(resRaw))...)
	large := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, hr *http.Request) {
		_, _ = w.Write(payload)
		_, _ = w.Write([]byte("!"))
	}))
	defer large.Close()
	oversized := &runtime.MindClient{BaseURL: large.URL, Token: "secret"}
	if _, err := oversized.Decide(t.Context(), req); !errors.Is(err, runtime.ErrMindUnavailable) {
		t.Errorf("oversized response: %v", err)
	}
	bad := &runtime.MindClient{BaseURL: srv.URL, Token: "wrong"}
	if _, err := bad.Decide(context.Background(), req); err == nil {
		t.Fatal("unauthorized must surface as an error")
	}
	other := req
	other.RequestID = "req_zzzzzzzzzz"
	if _, err := c.Decide(context.Background(), other); err == nil {
		t.Fatal("a result for another request must be rejected")
	}
}

func TestSnapshotCarriesBlockSummary(t *testing.T) {
	r := newRuntime(t)
	want := contracts.BlockSummary{Revision: 0, Fingerprint: "98ad73bf18b58032"}
	for tick := 0; tick <= 5; tick++ {
		s := r.Snapshot()
		if s.Blocks != want {
			t.Fatalf("tick %d block summary %+v", tick, s.Blocks)
		}
		if tick < 5 {
			if err := r.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
}
