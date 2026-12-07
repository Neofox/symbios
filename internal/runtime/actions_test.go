package runtime_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func movingRuntime(t *testing.T, log runtime.EventLog) *runtime.Runtime {
	t.Helper()
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	r, err := runtime.New(runtime.Config{}, data, []world.System{world.MovementSystem{}}, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return r
}

func moveCommand(id contracts.CommandID) contracts.ActionCommand {
	return contracts.ActionCommand{
		CommandID: id, WorldID: "wld_island", CreatureID: "ent_000001", Issuer: contracts.CommandIssuerTestScript,
		ExpiresAtTick: 100, IssuedAtUnixMillis: 1796637600000,
		Action: contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &contracts.Vec3{X: 1.5, Y: 1, Z: 2.5}}},
	}
}

func submit(t *testing.T, r *runtime.Runtime, cmd contracts.ActionCommand) contracts.ActionOutcome {
	t.Helper()
	out, err := r.SubmitAction(t.Context(), cmd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := contracts.Encode(out); err != nil {
		t.Fatalf("invalid outcome: %v", err)
	}
	return out
}

func TestRuntimeMovesAndLinksCommittedSequences(t *testing.T) {
	log := runtime.NewMemoryEventLog()
	r := movingRuntime(t, log)
	cmd := moveCommand("cmd_move0001")
	invalid := cmd
	invalid.CommandID = "invalid"
	if _, err := r.SubmitAction(t.Context(), invalid); err == nil || r.Snapshot().Revision != 0 || log.Cursor(r.WorldID()) != 1 {
		t.Fatal("invalid command changed world or log")
	}
	accepted := submit(t, r, cmd)
	if accepted.Status != contracts.ActionStatusAccepted || accepted.Replayed || !slices.Equal(accepted.EventSeqs, []contracts.EventSeq{2}) {
		t.Fatalf("accepted: %+v", accepted)
	}

	// Mutating inputs and responses cannot rewrite the live command or creature.
	accepted.EventSeqs[0] = 99
	cmd.Action.MoveToParams.Position.X = -100
	r.Snapshot().Entities[0].Inventory.Items[0].Quantity = 0
	if err := r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	mid := r.Snapshot()
	creature := mid.Entities[0]
	if creature.Activity == nil || creature.Activity.CommandID != cmd.CommandID || creature.Transform.Position.X <= 0.5 || creature.Inventory.Items[0].Quantity == 0 {
		t.Fatalf("unexpected moving creature at tick %d: %+v", mid.Tick, creature)
	}
	if _, err := contracts.Encode(mid); err != nil {
		t.Fatalf("moving snapshot: %v", err)
	}
	creature.Activity.Progress = 1
	if r.Snapshot().Entities[0].Activity.Progress == 1 {
		t.Fatal("snapshot exposes live activity")
	}
	for range 20 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	end := r.Snapshot()
	out := submit(t, r, cmd)
	if !out.Replayed || out.Status != contracts.ActionStatusCompleted || out.Progress != 1 || !slices.Equal(out.EventSeqs, []contracts.EventSeq{2, 3, 4}) {
		t.Fatalf("replayed completion: %+v", out)
	}
	if end.Entities[0].Activity != nil || end.Entities[0].Transform.Position.X != 1.5 || r.Snapshot().Revision != end.Revision {
		t.Fatalf("bad end pose or duplicate revision at tick %d: %+v", end.Tick, end.Entities[0])
	}
	events, _, err := log.After(t.Context(), r.WorldID(), 1, 10)
	if err != nil || len(events) != 3 || end.EventCursor != 4 {
		t.Fatalf("lifecycle events: %+v, %v", events, err)
	}
	for i, status := range []contracts.ActionStatus{contracts.ActionStatusAccepted, contracts.ActionStatusRunning, contracts.ActionStatusCompleted} {
		e := events[i]
		if e.Seq != out.EventSeqs[i] || e.Payload.ActionStatusChangedEvent == nil || e.Payload.ActionStatusChangedEvent.Status != status {
			t.Fatalf("event %d: %+v", i, e)
		}
		if _, err := contracts.Encode(e); err != nil {
			t.Fatalf("invalid event %d: %v", i, err)
		}
	}
}

func TestPausedAdmissionAndSupersessionLinkEachCommand(t *testing.T) {
	r := movingRuntime(t, runtime.NewMemoryEventLog())
	first := moveCommand("cmd_move0001")
	submit(t, r, first)
	if err := r.SetPaused(t.Context(), true, "operator"); err != nil {
		t.Fatal(err)
	}
	replacement := moveCommand("cmd_move0002")
	replacement.SupersedesCommandID = &first.CommandID
	rejected := submit(t, r, replacement)
	if rejected.ReasonCode == nil || *rejected.ReasonCode != contracts.ActionReasonCodeWorldPaused || !slices.Equal(rejected.EventSeqs, []contracts.EventSeq{4}) {
		t.Fatalf("paused rejection: %+v", rejected)
	}
	if err := r.Tick(t.Context()); err != nil || r.Snapshot().Tick != 0 {
		t.Fatalf("paused tick: %v", err)
	}
	if err := r.SetPaused(t.Context(), false, "operator"); err != nil {
		t.Fatal(err)
	}
	retry := submit(t, r, replacement)
	if !retry.Replayed || retry.Status != contracts.ActionStatusRejected || !slices.Equal(retry.EventSeqs, rejected.EventSeqs) {
		t.Fatalf("resumed replay: %+v", retry)
	}
	replacement.CommandID = "cmd_move0003"
	newer := submit(t, r, replacement)
	older := submit(t, r, first)
	if !older.Replayed || older.Status != contracts.ActionStatusCancelled || older.ReasonCode == nil || *older.ReasonCode != contracts.ActionReasonCodeSuperseded ||
		!slices.Equal(older.EventSeqs, []contracts.EventSeq{2, 6}) || !slices.Equal(newer.EventSeqs, []contracts.EventSeq{7}) {
		t.Fatalf("replacement sequence attribution: old %+v, new %+v", older, newer)
	}
}

type failingLog struct {
	*runtime.MemoryEventLog
	fail bool
}

func (log *failingLog) Append(ctx context.Context, id contracts.WorldID, tick contracts.Tick, sim contracts.SimMillis, wall time.Time, drafts []world.EventDraft) ([]contracts.WorldEvent, error) {
	if log.fail {
		return nil, errors.New("event append failed")
	}
	return log.MemoryEventLog.Append(ctx, id, tick, sim, wall, drafts)
}

func TestActionAndTickRetryAfterAppendFailure(t *testing.T) {
	log := &failingLog{MemoryEventLog: runtime.NewMemoryEventLog()}
	r := movingRuntime(t, log)
	cmd := moveCommand("cmd_move0001")
	log.fail = true
	if _, err := r.SubmitAction(t.Context(), cmd); err == nil {
		t.Fatal("failed append accepted the command")
	}
	if err := r.SetPaused(t.Context(), true, "operator"); err == nil {
		t.Fatal("failed pause append reported success")
	}
	if s := r.Snapshot(); s.Revision != 0 || s.EventCursor != 1 || s.Status.Simulation != contracts.SimulationStateRunning {
		t.Fatalf("failed append published state: %+v", s)
	}
	log.fail = false
	out := submit(t, r, cmd)
	if out.Replayed || !slices.Equal(out.EventSeqs, []contracts.EventSeq{2}) {
		t.Fatalf("failed admission was retained: %+v", out)
	}
	log.fail = true
	if err := r.Tick(t.Context()); err == nil {
		t.Fatal("tick append unexpectedly succeeded")
	}
	if s := r.Snapshot(); s.Tick != 0 || s.Revision != 1 || s.EventCursor != 2 || s.Entities[0].Transform.Position.X != 0.5 {
		t.Fatalf("failed tick published state: %+v", s)
	}
	log.fail = false
	if err := r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	out = submit(t, r, cmd)
	if out.Status != contracts.ActionStatusRunning || !slices.Equal(out.EventSeqs, []contracts.EventSeq{2, 3}) {
		t.Fatalf("tick retry lost a transition: %+v", out)
	}
}

func TestConcurrentDuplicateMovesAreAdmittedOnce(t *testing.T) {
	r := movingRuntime(t, runtime.NewMemoryEventLog())
	cmd := moveCommand("cmd_move0001")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			out, err := r.SubmitAction(t.Context(), cmd)
			if err != nil || !slices.Equal(out.EventSeqs, []contracts.EventSeq{2}) {
				t.Errorf("duplicate move: %+v, %v", out, err)
			}
		})
	}
	wg.Wait()
	if s := r.Snapshot(); s.Revision != 1 || s.EventCursor != 2 {
		t.Fatalf("duplicate changed revision or cursor: %d, %d", s.Revision, s.EventCursor)
	}
}
