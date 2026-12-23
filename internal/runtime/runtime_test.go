package runtime_test

import (
	"context"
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

func TestSnapshotCarriesBlockSummary(t *testing.T) {
	r := newRuntime(t)
	want := contracts.BlockSummary{Revision: 0, Fingerprint: "0a934a588af3a329"}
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
