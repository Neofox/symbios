package runtime_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

func movingRuntime(t *testing.T, log runtime.EventLog) *runtime.Runtime {
	t.Helper()
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	r, err := runtime.New(runtime.Config{}, data, nil, log)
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
		Action: contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &contracts.Vec3{X: 1.5, Y: 6.5, Z: 2.5}}},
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
	log := runtime.NewMemoryEventLog()
	r := movingRuntime(t, log)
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
	// The superseding admission's commit begins with the older command's
	// cancelled (seq 6), so its FirstSeq is 6, not its own accepted (7): replay
	// re-submits it before seq 6 (D1). The older row keeps its own FirstSeq.
	for id, want := range map[contracts.CommandID]contracts.EventSeq{first.CommandID: 2, replacement.CommandID: 6} {
		if row, ok, err := log.Command(t.Context(), id); err != nil || !ok || row.FirstSeq != want {
			t.Fatalf("%s: row %+v (%v, %v), want FirstSeq %d", id, row, ok, err, want)
		}
	}
}

// failingLog refuses commits while fail is set. With landed set too, the
// commit lands and its acknowledgement is lost: it reports the error after
// storing everything (review focus 1).
type failingLog struct {
	*runtime.MemoryEventLog
	fail, landed bool
}

func (log *failingLog) Commit(ctx context.Context, c runtime.Commit) error {
	if !log.fail {
		return log.MemoryEventLog.Commit(ctx, c)
	}
	if log.landed {
		if err := log.MemoryEventLog.Commit(ctx, c); err != nil {
			return err
		}
	}
	return errors.New("event commit failed")
}

// D3: a failed durable commit stops the runtime. The staged state is dropped,
// and every later Tick, SubmitAction and SetPaused returns ErrRuntimeFailed,
// even once the log works again: the commit may have landed with its
// acknowledgement lost, so retrying under the same seqs is never safe.
func TestDurableCommitFailureStopsTheRuntime(t *testing.T) {
	log := &failingLog{MemoryEventLog: runtime.NewMemoryEventLog()}
	r := movingRuntime(t, log)
	cmd := moveCommand("cmd_move0001")
	log.fail = true
	if _, err := r.SubmitAction(t.Context(), cmd); err == nil || errors.Is(err, runtime.ErrRuntimeFailed) || !strings.Contains(err.Error(), "runtime: tick 0: commit: event commit failed") {
		t.Fatalf("failed commit: %v", err)
	}
	log.fail = false
	if err := r.Tick(t.Context()); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("tick after a failed commit: %v", err)
	}
	if _, err := r.SubmitAction(t.Context(), cmd); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("submit after a failed commit: %v", err)
	}
	if err := r.SetPaused(t.Context(), true, "operator"); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("pause after a failed commit: %v", err)
	}
	if err := r.SetPaused(t.Context(), false, "operator"); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("a no-op resume after a failed commit: %v", err)
	}
	if s := r.Snapshot(); s.Tick != 0 || s.Revision != 0 || s.EventCursor != 1 || s.Status.Simulation != contracts.SimulationStateRunning {
		t.Fatalf("failed commit published state: %+v", s)
	}
	if _, ok := r.Outcome(cmd.CommandID); ok {
		t.Fatal("the failed admission was kept")
	}

	// A commit that landed but reported failure stops the runtime too: no
	// retry rewrites its seqs, and the restart replays it (Task 5). The
	// snapshot's cursor reads the log, so it is not checked here.
	log = &failingLog{MemoryEventLog: runtime.NewMemoryEventLog()}
	r = movingRuntime(t, log)
	log.fail, log.landed = true, true
	if _, err := r.SubmitAction(t.Context(), cmd); err == nil {
		t.Fatal("a lost acknowledgement reported success")
	}
	log.fail = false
	landed := log.Cursor(r.WorldID())
	if landed != 2 {
		t.Fatalf("the landed admission left cursor %d, want 2", landed)
	}
	if err := r.Tick(t.Context()); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("tick after a lost acknowledgement: %v", err)
	}
	if _, err := r.SubmitAction(t.Context(), cmd); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("retry after a lost acknowledgement: %v", err)
	}
	if c := log.Cursor(r.WorldID()); c != landed {
		t.Fatalf("the stopped runtime committed again: cursor %d, was %d", c, landed)
	}
}

// D3 on the tick path: Run returns the failed step commit, naming its tick,
// and the stopped runtime refuses the next tick.
func TestRunReturnsATickCommitFailure(t *testing.T) {
	log := &failingLog{MemoryEventLog: runtime.NewMemoryEventLog()}
	r := movingRuntime(t, log)
	submit(t, r, moveCommand("cmd_move0001"))
	log.fail = true
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err := r.Run(ctx)
	if err == nil || errors.Is(err, runtime.ErrRuntimeFailed) || !strings.Contains(err.Error(), "runtime: tick 1: commit: event commit failed") {
		t.Fatalf("Run after a failed tick commit: %v", err)
	}
	log.fail = false
	if err := r.Tick(t.Context()); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("tick after Run failed: %v", err)
	}
	if s := r.Snapshot(); s.Tick != 0 || s.EventCursor != 2 {
		t.Fatalf("the failed tick published tick %d, cursor %d", s.Tick, s.EventCursor)
	}
}

// cancellingLog cancels the caller's context inside Commit and refuses the
// commit if the context it was handed is then done (pre-flight M7), so the
// test fails unless the runtime commits under context.WithoutCancel.
type cancellingLog struct {
	*runtime.MemoryEventLog
	cancel func()
}

func (log *cancellingLog) Commit(ctx context.Context, c runtime.Commit) error {
	if log.cancel != nil {
		log.cancel()
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return log.MemoryEventLog.Commit(ctx, c)
}

// D3: a caller's cancelled context returns its error before staging and stops
// nothing; once a commit starts, cancelling the caller does not fail it.
func TestCallerCancelDoesNotStopTheRuntime(t *testing.T) {
	log := &cancellingLog{MemoryEventLog: runtime.NewMemoryEventLog()}
	r := movingRuntime(t, log)
	cmd := moveCommand("cmd_move0001")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.SubmitAction(ctx, cmd); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled submit: %v", err)
	}
	if c := log.Cursor(r.WorldID()); c != 1 {
		t.Fatalf("a cancelled submit committed: cursor %d", c)
	}
	if _, ok := r.Outcome(cmd.CommandID); ok {
		t.Fatal("a cancelled submit admitted its command")
	}
	if err := r.Tick(t.Context()); err != nil {
		t.Fatalf("tick after a cancelled submit: %v", err)
	}

	ctx, cancel = context.WithCancel(t.Context())
	log.cancel = cancel
	out, err := r.SubmitAction(ctx, cmd)
	log.cancel = nil
	if err != nil || out.Status != contracts.ActionStatusAccepted || !slices.Equal(out.EventSeqs, []contracts.EventSeq{2}) {
		t.Fatalf("submit cancelled mid-commit: %+v, %v", out, err)
	}
	if ctx.Err() == nil {
		t.Fatal("the log's hook did not cancel the caller")
	}
	if err := r.Tick(t.Context()); err != nil {
		t.Fatalf("tick after a mid-commit cancel: %v", err)
	}
	if o, _ := r.Outcome(cmd.CommandID); o.Status != contracts.ActionStatusRunning {
		t.Fatalf("outcome after the next tick: %+v", o)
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
