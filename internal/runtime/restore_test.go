package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
	"symbios/internal/world/ckpttest"
)

// stagedEnd is a tick past the end of the staged dig and build.
const stagedEnd = 300

// startStaged starts a runtime on log and the staged dig and build in a
// CommandScript pumped once, as cmd/runtime does after Start.
func startStaged(t *testing.T, cfg Config, data WorldData, log EventLog) (*Runtime, *CommandScript) {
	t.Helper()
	r, err := New(cfg, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	script := NewCommandScript(editCommands())
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	return r, script
}

// pumpUntil ticks r, pumping script after each tick, until tick until. When
// hashes is not nil it records the hash after each tick and its pump.
func pumpUntil(t *testing.T, r *Runtime, script *CommandScript, until contracts.Tick, hashes map[contracts.Tick]string) {
	t.Helper()
	for r.currentTick() < until {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if script != nil {
			if err := script.Pump(t.Context(), r); err != nil {
				t.Fatal(err)
			}
		}
		if hashes != nil {
			hashes[r.currentTick()] = stateHash(t, r.state)
		}
	}
}

// restoreStarted restores log and starts the restored runtime.
func restoreStarted(t *testing.T, cfg Config, data WorldData, log EventLog) *Runtime {
	t.Helper()
	r, err := Restore(t.Context(), cfg, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return r
}

// logState is everything a refused restart must leave unchanged.
type logState struct {
	events     []contracts.WorldEvent
	cursor     contracts.EventCursor
	checkpoint Checkpoint
	admissions []CommandRow
}

func readLog(t *testing.T, log *MemoryEventLog) logState {
	t.Helper()
	cp, _, err := log.LatestCheckpoint(t.Context(), "wld_island")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := log.Admissions(t.Context(), "wld_island", 0)
	if err != nil {
		t.Fatal(err)
	}
	return logState{events: committed(t, log), cursor: log.Cursor("wld_island"), checkpoint: cp, admissions: rows}
}

// isRestoredStart reports whether e is world_started{restored} at tick from,
// restored from it, in epoch.
func isRestoredStart(e contracts.WorldEvent, from contracts.Tick, epoch contracts.Epoch) bool {
	p := e.Payload.WorldStartedEvent
	return p != nil && p.Mode == contracts.WorldStartModeRestored && p.Epoch == epoch && e.Tick == from &&
		p.RestoredFromTick != nil && *p.RestoredFromTick == from
}

// withEpoch is e with a world_started's epoch replaced by epoch: two cold
// runs differ only there.
func withEpoch(e contracts.WorldEvent, epoch contracts.Epoch) contracts.WorldEvent {
	if p := e.Payload.WorldStartedEvent; p != nil {
		started := *p
		started.Epoch = epoch
		e.Payload.WorldStartedEvent = &started
	}
	return e
}

// J2: a run abandoned mid-dig, between checkpoints (pre-flight I7: tick 33),
// restores to the uninterrupted hash at its resume tick (the tick-30
// checkpoint). After it, its log is the uninterrupted log with one
// world_started{restored} inserted at the abandoned cursor + 1 and every
// later event equal but for seq + 1, and nothing is consumed twice.
func TestRestartMidDigResumesTheSameHash(t *testing.T) {
	data := editWorld(t)
	ctx := t.Context()

	whole, wholeScript := startStaged(t, stagedConfig(), data, NewMemoryEventLog())
	hashes := map[contracts.Tick]string{}
	pumpUntil(t, whole, wholeScript, stagedEnd, hashes)
	wholeLog := whole.events.(*MemoryEventLog)
	if !wholeScript.Done() {
		t.Fatal("the uninterrupted staged script did not finish")
	}
	var digDone contracts.Tick
	if o, _ := whole.Outcome(stagedDigID); o.Status == contracts.ActionStatusCompleted && o.EndedTick != nil {
		digDone = *o.EndedTick
	}
	stop := digDone/2 + 3
	if digDone != 60 || stop%DefaultCheckpointEveryTicks == 0 {
		t.Fatalf("dig done at %d, stop at %d", digDone, stop)
	}

	log := NewMemoryEventLog()
	first, script := startStaged(t, stagedConfig(), data, log)
	pumpUntil(t, first, script, stop, nil)
	abandoned := log.Cursor("wld_island") // first is abandoned here
	cp, ok, err := log.LatestCheckpoint(ctx, "wld_island")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	resume := max(committed(t, log)[abandoned-1].Tick, cp.Tick)
	if resume != 30 {
		t.Fatalf("resume tick %d, want 30 (pre-flight I7)", resume)
	}

	r, err := Restore(ctx, stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.currentTick(); got != resume {
		t.Fatalf("restored at tick %d, want %d", got, resume)
	}
	if stateHash(t, r.state) != hashes[resume] {
		t.Fatalf("restored hash at tick %d differs from the uninterrupted run's", resume)
	}
	if snap := r.Snapshot(); r.Epoch() == first.Epoch() || snap.Revision != 0 || snap.EventCursor != abandoned {
		t.Fatalf("restored epoch %s (was %s), revision %d, cursor %d (log %d)", r.Epoch(), first.Epoch(), snap.Revision, snap.EventCursor, abandoned)
	}
	kept := MemoryCheckpoints(log, "wld_island")
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if got := MemoryCheckpoints(log, "wld_island"); !reflect.DeepEqual(got, kept) {
		t.Fatalf("the restored start wrote a checkpoint: %d kept, was %d (pre-flight I2)", len(got), len(kept))
	}
	script = NewCommandScript(editCommands())
	if err := script.Pump(ctx, r); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, r, script, stagedEnd, nil)
	if !script.Done() || len(script.Stopped()) != 0 {
		t.Fatalf("the resumed script: done %v, stopped %+v", script.Done(), script.Stopped())
	}

	want, got := committed(t, wholeLog), committed(t, log)
	if len(got) != len(want)+1 {
		t.Fatalf("restored log has %d events, uninterrupted %d (+1 expected)", len(got), len(want))
	}
	for i, e := range got {
		switch {
		case contracts.EventCursor(i) < abandoned:
			if !reflect.DeepEqual(withEpoch(e, whole.Epoch()), want[i]) {
				t.Fatalf("seq %d differs before the restart: %+v, want %+v", e.Seq, e, want[i])
			}
		case contracts.EventCursor(i) == abandoned:
			if e.Seq != contracts.EventSeq(abandoned)+1 || !isRestoredStart(e, resume, r.Epoch()) || e.WallUnixMillis != stagedWallMilli {
				t.Fatalf("inserted event %+v, want world_started{restored, %d} at seq %d", e, resume, abandoned+1)
			}
		default:
			shifted := want[i-1]
			shifted.Seq++
			if !reflect.DeepEqual(e, shifted) {
				t.Fatalf("seq %d is not the uninterrupted seq %d shifted: %+v, want %+v", e.Seq, want[i-1].Seq, e, shifted)
			}
		}
	}
	if a, b := r.state.Entity("ent_000001").Inventory.Items, whole.state.Entity("ent_000001").Inventory.Items; !slices.Equal(a, b) {
		t.Fatalf("restored inventory %v, uninterrupted %v", a, b)
	}
	if a, b := r.Snapshot().Blocks.Fingerprint, whole.Snapshot().Blocks.Fingerprint; a != b {
		t.Fatalf("restored block fingerprint %s, uninterrupted %s", a, b)
	}
}

// tailRun is pre-flight M14's scenario: the staged dig submitted at tick 12
// on a log with the default checkpoint period, run to tick 13, where it is
// abandoned. Its tail after the tick-10 checkpoint holds the dig's admission
// (tick 12) and its running event (tick 13).
func tailRun(t *testing.T, data WorldData) (*Runtime, *MemoryEventLog) {
	t.Helper()
	log := NewMemoryEventLog()
	r, err := New(stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, r, nil, 12, nil)
	script := NewCommandScript(editCommands()[:1])
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, r, script, 13, nil)
	if o, _ := r.Outcome(stagedDigID); o.Status != contracts.ActionStatusRunning || o.AppliedTick != 13 {
		t.Fatalf("the dig at tick 13: %+v", o)
	}
	return r, log
}

func TestRestartReplaysTheTailSinceTheCheckpoint(t *testing.T) {
	data := editWorld(t)
	first, log := tailRun(t, data)
	cp, ok, err := log.LatestCheckpoint(t.Context(), "wld_island")
	if err != nil || !ok || cp.Tick != 10 {
		t.Fatalf("latest checkpoint at tick %d (%v, %v), want 10", cp.Tick, ok, err)
	}
	tail := committed(t, log)[cp.EventCursor:]
	if len(tail) != 2 || tail[0].Tick != 12 || tail[1].Tick != 13 {
		t.Fatalf("tail after the checkpoint: %+v", tail)
	}
	r, err := Restore(t.Context(), stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if r.currentTick() != 13 || stateHash(t, r.state) != stateHash(t, first.state) {
		t.Fatalf("restored at tick %d, hash equal %v; want tick 13 and the abandoned hash", r.currentTick(), stateHash(t, r.state) == stateHash(t, first.state))
	}
	a, _ := r.Outcome(stagedDigID)
	b, _ := first.Outcome(stagedDigID)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("restored dig %+v, abandoned %+v", a, b)
	}
}

// Task 4 carry: replay writes no checkpoint, even when the period changed
// between runs so that a replayed step (tick 12) is a checkpoint tick.
func TestReplayUnderAnotherCheckpointPeriodWritesNone(t *testing.T) {
	data := editWorld(t)
	first, log := tailRun(t, data)
	kept := MemoryCheckpoints(log, "wld_island")
	cfg := stagedConfig()
	cfg.CheckpointEveryTicks = 4
	r, err := Restore(t.Context(), cfg, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if r.currentTick() != 13 || stateHash(t, r.state) != stateHash(t, first.state) {
		t.Fatalf("restored at tick %d, hash equal %v", r.currentTick(), stateHash(t, r.state) == stateHash(t, first.state))
	}
	if got := MemoryCheckpoints(log, "wld_island"); !reflect.DeepEqual(got, kept) {
		t.Fatalf("replay wrote a checkpoint: %d kept, was %d", len(got), len(kept))
	}
}

// tailAfter is log's tail after its latest checkpoint.
func tailAfter(t *testing.T, log *MemoryEventLog) []contracts.WorldEvent {
	t.Helper()
	cp, ok, err := log.LatestCheckpoint(t.Context(), "wld_island")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return committed(t, log)[cp.EventCursor:]
}

// sameRestored fails unless r restored a's tick, hash and block summary,
// revision included (the stamps replay rebuilt).
func sameRestored(t *testing.T, r, a *Runtime) {
	t.Helper()
	if r.currentTick() != a.currentTick() || stateHash(t, r.state) != stateHash(t, a.state) || r.Snapshot().Blocks != a.Snapshot().Blocks {
		t.Fatalf("restored tick %d, blocks %+v; abandoned tick %d, blocks %+v; hash equal %v",
			r.currentTick(), r.Snapshot().Blocks, a.currentTick(), a.Snapshot().Blocks, stateHash(t, r.state) == stateHash(t, a.state))
	}
}

// Replay stamps blocks and links commands at the logged seqs (pre-flight
// M12): with a period of 7 the tick-56 checkpoint precedes the dig's
// completion at tick 60 (blocks_changed, inventory_changed) and the build's
// admission on that same tick after the step's events (pre-flight I2's
// tick). Restored at tick 61, the hash and the stamped block summary are the
// abandoned run's.
func TestRestartReplaysTheDigCompletionAndBuildAdmission(t *testing.T) {
	data := editWorld(t)
	cfg := stagedConfig()
	cfg.CheckpointEveryTicks = 7
	log := NewMemoryEventLog()
	first, script := startStaged(t, cfg, data, log)
	pumpUntil(t, first, script, 61, nil)
	tail := tailAfter(t, log)
	rows, err := log.Admissions(t.Context(), "wld_island", 0)
	if err != nil {
		t.Fatal(err)
	}
	build := slices.IndexFunc(rows, func(c CommandRow) bool { return c.Command.CommandID == stagedBuildID })
	if build < 0 {
		t.Fatal("no admission row for the build")
	}
	stamped := slices.ContainsFunc(tail, func(e contracts.WorldEvent) bool {
		return e.Tick == 60 && e.Payload.BlocksChangedEvent != nil && e.Seq < rows[build].FirstSeq
	})
	if tail[0].Tick != 60 || !stamped {
		t.Fatalf("tail %+v, build row %d: want the tick-60 step's blocks_changed before the build's admission", tail, build)
	}
	r, err := Restore(t.Context(), cfg, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	sameRestored(t, r, first)
	for _, id := range []contracts.CommandID{stagedDigID, stagedBuildID} {
		a, _ := r.Outcome(id)
		b, _ := first.Outcome(id)
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("restored %s %+v, abandoned %+v", id, a, b)
		}
	}
}

// Replay under the production schedule ([LiquidSystem]): the lake breach,
// abandoned at tick 25 with the new fall (a flow with cell changes) in the
// tail after the tick-20 checkpoint, restores to the abandoned tick, hash and
// stamped block summary.
func TestRestartMidBreachReplaysLiquidFlow(t *testing.T) {
	data := waterIsland(t, breachFeet)
	systems := []world.System{world.LiquidSystem{}}
	log := NewMemoryEventLog()
	first, err := New(stagedConfig(), data, systems, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	script := NewCommandScript([]contracts.ActionCommand{{CommandID: breachDigID, WorldID: "wld_island", CreatureID: "ent_000001",
		Issuer: contracts.CommandIssuerTestScript, IssuedAtUnixMillis: stagedWallMilli,
		Action: contracts.ActionParams{DigParams: &contracts.DigParams{Cell: breachDig}}}})
	if err := script.Pump(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	// The dig completes at tick 20, in the commit of the tick-20 checkpoint;
	// the new fall is the flow at tick 25.
	pumpUntil(t, first, script, 25, nil)
	if !slices.ContainsFunc(tailAfter(t, log), func(e contracts.WorldEvent) bool {
		p := e.Payload.BlocksChangedEvent
		return p != nil && p.Cause == contracts.BlockChangeCauseFlow && len(p.Changes) > 0
	}) {
		t.Fatalf("no flow with changes in the tail %+v", tailAfter(t, log))
	}
	r, err := Restore(t.Context(), stagedConfig(), data, systems, log)
	if err != nil {
		t.Fatal(err)
	}
	sameRestored(t, r, first)
}

// A restart, then a pause and a resume and 3 event-free ticks, then a second
// restart before the next checkpoint: the second replay consumes
// world_started{restored} and both simulation_state_changed without stepping
// and resumes at the tick-30 checkpoint with the uninterrupted hash.
func TestSecondRestartInsideOneInterval(t *testing.T) {
	data := editWorld(t)
	ctx := t.Context()
	whole, wholeScript := startStaged(t, stagedConfig(), data, NewMemoryEventLog())
	hashes := map[contracts.Tick]string{}
	pumpUntil(t, whole, wholeScript, 40, hashes)

	log := NewMemoryEventLog()
	first, script := startStaged(t, stagedConfig(), data, log)
	pumpUntil(t, first, script, 33, nil)
	once := restoreStarted(t, stagedConfig(), data, log)
	if once.currentTick() != 30 {
		t.Fatalf("first restart at tick %d, want 30", once.currentTick())
	}
	if err := once.SetPaused(ctx, true, "operator"); err != nil {
		t.Fatal(err)
	}
	if err := once.SetPaused(ctx, false, "operator"); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, once, nil, 33, nil)

	cp, _, err := log.LatestCheckpoint(ctx, "wld_island")
	if err != nil || cp.Tick != 30 {
		t.Fatalf("latest checkpoint at %d (%v), want 30", cp.Tick, err)
	}
	tail := committed(t, log)[cp.EventCursor:]
	if len(tail) != 3 || !isRestoredStart(tail[0], 30, once.Epoch()) ||
		tail[1].Payload.SimulationStateChangedEvent == nil || tail[2].Payload.SimulationStateChangedEvent == nil ||
		tail[1].Tick != 30 || tail[2].Tick != 30 {
		t.Fatalf("tail after the tick-30 checkpoint: %+v", tail)
	}
	twice, err := Restore(ctx, stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if twice.currentTick() != 30 || stateHash(t, twice.state) != hashes[30] || twice.Snapshot().Status.Simulation != contracts.SimulationStateRunning {
		t.Fatalf("second restart at tick %d, %s, hash equal %v", twice.currentTick(), twice.Snapshot().Status.Simulation, stateHash(t, twice.state) == hashes[30])
	}
	if err := twice.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if all := committed(t, log); !isRestoredStart(all[len(all)-1], 30, twice.Epoch()) || twice.Epoch() == once.Epoch() {
		t.Fatalf("second start committed %+v", all[len(all)-1])
	}
}

// Review focus 3: a logged event that replay does not regenerate refuses the
// restart by its seq and leaves the log as it was.
func TestReplayDivergenceRefusesToStart(t *testing.T) {
	data := editWorld(t)
	_, log := tailRun(t, data)
	events := log.events["wld_island"]
	i := slices.IndexFunc(events, func(e contracts.WorldEvent) bool {
		p := e.Payload.ActionStatusChangedEvent
		return e.Tick == 13 && p != nil && p.Status == contracts.ActionStatusRunning
	})
	if i < 0 {
		t.Fatal("no running event at tick 13")
	}
	tampered := *events[i].Payload.ActionStatusChangedEvent
	tampered.Issuer = contracts.CommandIssuerMind
	events[i].Payload.ActionStatusChangedEvent = &tampered
	before := readLog(t, log)

	_, err := Restore(t.Context(), stagedConfig(), data, nil, log)
	if !errors.Is(err, ErrReplayDiverged) || !strings.Contains(err.Error(), fmt.Sprintf("seq %d", events[i].Seq)) {
		t.Fatalf("restore of a tampered seq %d: %v", events[i].Seq, err)
	}
	if after := readLog(t, log); !reflect.DeepEqual(after, before) {
		t.Fatal("a refused restart changed the log")
	}
}

// Review focus 5: replay never compares wall time.
func TestReplayIgnoresWallTime(t *testing.T) {
	data := editWorld(t)
	first, log := tailRun(t, data)
	cfg := stagedConfig()
	cfg.Now = func() time.Time { return time.UnixMilli(stagedWallMilli).Add(time.Hour) }
	r, err := Restore(t.Context(), cfg, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if r.currentTick() != 13 || stateHash(t, r.state) != stateHash(t, first.state) {
		t.Fatalf("restored an hour later at tick %d, hash equal %v", r.currentTick(), stateHash(t, r.state) == stateHash(t, first.state))
	}
}

// Review focus 5 and D7: a paused world restarts paused, replaying a paused
// admission on the paused path, and commits world_started{restored} while
// paused.
func TestPausedWorldRestartsPaused(t *testing.T) {
	data := editWorld(t)
	ctx := t.Context()
	log := NewMemoryEventLog()
	first, script := startStaged(t, stagedConfig(), data, log)
	pumpUntil(t, first, script, 5, nil)
	if err := first.SetPaused(ctx, true, "operator"); err != nil {
		t.Fatal(err)
	}
	build := restamp(editCommands()[1], first.currentTick())
	if o, err := first.SubmitAction(ctx, build); err != nil || o.Status != contracts.ActionStatusRejected ||
		o.ReasonCode == nil || *o.ReasonCode != contracts.ActionReasonCodeWorldPaused {
		t.Fatalf("paused build: %+v, %v", o, err)
	}
	hash := stateHash(t, first.state)

	r, err := Restore(ctx, stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if r.Snapshot().Status.Simulation != contracts.SimulationStatePaused || stateHash(t, r.state) != hash {
		t.Fatalf("restored %s, hash equal %v", r.Snapshot().Status.Simulation, stateHash(t, r.state) == hash)
	}
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	all := committed(t, log)
	if !isRestoredStart(all[len(all)-1], 5, r.Epoch()) || r.Snapshot().Status.Simulation != contracts.SimulationStatePaused {
		t.Fatalf("restored start %+v, simulation %s", all[len(all)-1], r.Snapshot().Status.Simulation)
	}
	if err := r.Tick(ctx); err != nil || r.currentTick() != 5 {
		t.Fatalf("a paused restored world ticked to %d: %v", r.currentTick(), err)
	}
	if o, _ := r.Outcome(stagedBuildID); o.Status != contracts.ActionStatusRejected {
		t.Fatalf("restored build outcome %+v", o)
	}
}

// Review focus 4 and D7: a command the book pruned is looked up in the log's
// rows. Resubmitting it replays its stored outcome and changes nothing.
func TestPrunedCommandIsDedupedDurably(t *testing.T) {
	data := editWorld(t)
	ctx := t.Context()
	r, log := stagedRuntime(t, data)
	r.state.Commands = world.NewCommandBook(20)
	script := NewCommandScript(editCommands())
	if err := script.Pump(ctx, r); err != nil {
		t.Fatal(err)
	}
	for !script.Done() {
		if r.currentTick() > stagedEnd {
			t.Fatal("the staged script did not finish")
		}
		pumpUntil(t, r, script, r.currentTick()+1, nil)
	}
	pumpUntil(t, r, script, r.currentTick()+30, nil)
	if o, held := r.Outcome(stagedDigID); held {
		t.Fatalf("the book still holds the dig: %+v", o)
	}
	stored, ok, err := log.Command(ctx, stagedDigID)
	if err != nil || !ok || stored.Outcome.Status != contracts.ActionStatusCompleted {
		t.Fatalf("stored dig row %+v (%v, %v)", stored, ok, err)
	}
	inventory := slices.Clone(r.state.Entity("ent_000001").Inventory.Items)
	cursor := log.Cursor("wld_island")

	o, err := r.SubmitAction(ctx, restamp(editCommands()[0], r.currentTick()))
	if err != nil {
		t.Fatal(err)
	}
	want := stored.Outcome
	want.Replayed = true
	if !reflect.DeepEqual(o, want) {
		t.Fatalf("resubmitted dig %+v, want the stored %+v", o, want)
	}
	if c := log.Cursor("wld_island"); c != cursor {
		t.Fatalf("the resubmission committed %d events", c-cursor)
	}
	if got := r.state.Entity("ent_000001").Inventory.Items; !slices.Equal(got, inventory) {
		t.Fatalf("inventory %v after the resubmission, was %v", got, inventory)
	}
}

// D8: a log written on the island refuses another bundle at its latest
// checkpoint (tick 0: the log stops before tick 10, pre-flight M15).
func TestRestoreRefusesAnotherBundle(t *testing.T) {
	worldDir, assetDir := installedIsland(t)
	data, err := LoadWorld(worldDir, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	log := NewMemoryEventLog()
	r, err := New(stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, r, nil, 3, nil)

	path := filepath.Join(worldDir, "manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	edited, err := LoadWorld(worldDir, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	before := readLog(t, log)
	_, err = Restore(t.Context(), stagedConfig(), edited, nil, log)
	if err == nil || !strings.Contains(err.Error(), "tick-0 checkpoint") || !strings.Contains(err.Error(), "bundle") {
		t.Fatalf("restore with another bundle: %v", err)
	}
	if after := readLog(t, log); !reflect.DeepEqual(after, before) {
		t.Fatal("a refused restart changed the log")
	}
}

// D8: another schedule (here the liquids added) refuses the restart with
// world.ErrScheduleChanged.
func TestRestartRefusesAnotherSchedule(t *testing.T) {
	data := editWorld(t)
	_, log := tailRun(t, data)
	before := readLog(t, log)
	_, err := Restore(t.Context(), stagedConfig(), data, []world.System{world.LiquidSystem{}}, log)
	if !errors.Is(err, world.ErrScheduleChanged) {
		t.Fatalf("restore under another schedule: %v", err)
	}
	if after := readLog(t, log); !reflect.DeepEqual(after, before) {
		t.Fatal("a refused restart changed the log")
	}
}

// D4: a log with events and no checkpoint is damaged, and an empty log has
// nothing to restore. Both are refused.
func TestRestartRefusesALogWithoutCheckpoint(t *testing.T) {
	data := editWorld(t)
	if _, err := Restore(t.Context(), stagedConfig(), data, nil, NewMemoryEventLog()); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("restore of an empty log: %v", err)
	}
	log := NewMemoryEventLog()
	started := contracts.WorldEvent{Seq: 1, WorldID: "wld_island", SubjectIDs: []contracts.EntityID{}, WallUnixMillis: stagedWallMilli,
		Payload: contracts.WorldEventPayload{WorldStartedEvent: &contracts.WorldStartedEvent{Mode: contracts.WorldStartModeColdStart, Epoch: NewEpoch()}}}
	if err := log.Commit(t.Context(), Commit{WorldID: "wld_island", Events: []contracts.WorldEvent{started}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(t.Context(), stagedConfig(), data, nil, log); err == nil || !strings.Contains(err.Error(), "no checkpoint") {
		t.Fatalf("restore of a log with no checkpoint: %v", err)
	}
}

// skewedLog reports its latest checkpoint's row cursor one past the state's.
type skewedLog struct{ *MemoryEventLog }

func (l skewedLog) LatestCheckpoint(ctx context.Context, worldID contracts.WorldID) (Checkpoint, bool, error) {
	cp, ok, err := l.MemoryEventLog.LatestCheckpoint(ctx, worldID)
	cp.EventCursor++
	return cp, ok, err
}

// The checkpoint's DurableCursor must equal its row's (D5).
func TestRestartRefusesACheckpointCursorMismatch(t *testing.T) {
	data := editWorld(t)
	_, log := tailRun(t, data)
	_, err := Restore(t.Context(), stagedConfig(), data, nil, skewedLog{log})
	if err == nil || !strings.Contains(err.Error(), "cursor") {
		t.Fatalf("restore with a skewed checkpoint cursor: %v", err)
	}
}

// contractJSON is v as contract JSON: carried tests compare values by JSON,
// not reflect.DeepEqual (Task 6 review Minor 5).
func contractJSON(t *testing.T, v contracts.Contract) string {
	t.Helper()
	b, err := contracts.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Task 5 review Minor 6, carried to Task 9: a double restart whose second
// replay steps through the first run's events. Run 1 is abandoned at tick 13,
// its tail after the tick-10 checkpoint holding the dig's admission (tick 12)
// and its running event (tick 13). Its restore starts, runs event-free to
// tick 17 and is abandoned in turn. The second Restore steps 10 -> 12,
// re-admits the dig, steps to 13 and consumes the first
// world_started{restored}, and resumes at tick 13 with the uninterrupted
// hash. Run on to tick 120, the log is the uninterrupted log with two
// world_started{restored} inserted and every other event equal but for its
// seq, shifted once per earlier insertion (J2).
func TestDoubleRestartReplaysTheFirstRunsEvents(t *testing.T) {
	data := editWorld(t)
	ctx := t.Context()
	whole, wholeLog := tailRun(t, data)
	hashes := map[contracts.Tick]string{13: stateHash(t, whole.state)}
	wholeScript := NewCommandScript(editCommands()[:1])
	if err := wholeScript.Pump(ctx, whole); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, whole, wholeScript, 120, hashes)

	_, log := tailRun(t, data)
	firstAbandoned := log.Cursor("wld_island")
	once := restoreStarted(t, stagedConfig(), data, log)
	if once.currentTick() != 13 {
		t.Fatalf("first restart at tick %d, want 13", once.currentTick())
	}
	pumpUntil(t, once, nil, 17, nil)
	secondAbandoned := log.Cursor("wld_island")
	tail := tailAfter(t, log)
	if len(tail) != 3 || tail[0].Tick != 12 || tail[1].Tick != 13 || !isRestoredStart(tail[2], 13, once.Epoch()) {
		t.Fatalf("tail after the tick-10 checkpoint: %+v; want the admission at 12, running at 13 and the first restored start", tail)
	}

	twice, err := Restore(ctx, stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if twice.currentTick() != 13 || stateHash(t, twice.state) != hashes[13] {
		t.Fatalf("second restart at tick %d, hash equal %v; want 13 and the uninterrupted hash", twice.currentTick(), stateHash(t, twice.state) == hashes[13])
	}
	if err := twice.Start(ctx); err != nil {
		t.Fatal(err)
	}
	script := NewCommandScript(editCommands()[:1])
	if err := script.Pump(ctx, twice); err != nil {
		t.Fatal(err)
	}
	pumpUntil(t, twice, script, 120, nil)

	want, got := committed(t, wholeLog), committed(t, log)
	if len(got) != len(want)+2 {
		t.Fatalf("the restored log holds %d events, the uninterrupted %d + 2", len(got), len(want))
	}
	if !isRestoredStart(got[firstAbandoned], 13, once.Epoch()) || !isRestoredStart(got[secondAbandoned], 13, twice.Epoch()) || once.Epoch() == twice.Epoch() {
		t.Fatalf("seqs %d and %d: %+v, %+v; want world_started{restored} from tick 13 in each restart's epoch", firstAbandoned+1, secondAbandoned+1, got[firstAbandoned], got[secondAbandoned])
	}
	inserted := 0
	for i, e := range got {
		if contracts.EventCursor(i) == firstAbandoned || contracts.EventCursor(i) == secondAbandoned {
			inserted++
			continue
		}
		w := want[i-inserted]
		w.Seq += contracts.EventSeq(inserted)
		if i == 0 {
			e, w = withEpoch(e, ""), withEpoch(w, "")
		}
		if a, b := contractJSON(t, e), contractJSON(t, w); a != b {
			t.Fatalf("seq %d: restored log %s, uninterrupted %s", e.Seq, a, b)
		}
	}
	if a, b := twice.Snapshot().Blocks.Fingerprint, whole.Snapshot().Blocks.Fingerprint; a != b {
		t.Fatalf("block fingerprint %s after two restarts, uninterrupted %s", a, b)
	}
}

// Task 5 review Minor 6, carried to Task 9: under the default period the
// build's admission lands on the tick-60 checkpoint tick, after that tick's
// step commit, so it is the first event of the tail. Abandoned at tick 61,
// the restore re-admits it without a step and gives the abandoned tick, hash
// and block summary.
func TestAdmissionOnADefaultPeriodCheckpointTickRestores(t *testing.T) {
	data := editWorld(t)
	log := NewMemoryEventLog()
	first, script := startStaged(t, stagedConfig(), data, log)
	pumpUntil(t, first, script, 61, nil)
	cp, _, err := log.LatestCheckpoint(t.Context(), "wld_island")
	if err != nil {
		t.Fatal(err)
	}
	tail := tailAfter(t, log)
	if cp.Tick != 60 || len(tail) == 0 || tail[0].Tick != 60 || tail[0].Payload.ActionStatusChangedEvent == nil {
		t.Fatalf("checkpoint at tick %d, tail %+v; want the tick-60 checkpoint and an admission first", cp.Tick, tail)
	}
	rows, err := log.Admissions(t.Context(), "wld_island", cp.EventCursor)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Command.CommandID != stagedBuildID || rows[0].FirstSeq != tail[0].Seq {
		t.Fatalf("admissions after the checkpoint %+v; want the build's at seq %d", rows, tail[0].Seq)
	}
	r, err := Restore(t.Context(), stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	sameRestored(t, r, first)
}

// protocolLog serves its latest checkpoint with the state's protocol set to
// protocol.
type protocolLog struct {
	t *testing.T
	*MemoryEventLog
	protocol contracts.ProtocolVersion
}

func (l protocolLog) LatestCheckpoint(ctx context.Context, worldID contracts.WorldID) (Checkpoint, bool, error) {
	cp, ok, err := l.MemoryEventLog.LatestCheckpoint(ctx, worldID)
	if err != nil || !ok {
		return cp, ok, err
	}
	doc := ckpttest.Read(l.t, cp.State)
	if doc["protocol"], err = json.Marshal(l.protocol); err != nil {
		return cp, ok, err
	}
	cp.State = doc.Frame(l.t)
	return cp, ok, err
}

// Task 5 review Minor 6, carried to Task 9: D8 at the Restore level, a
// checkpoint saved under another protocol refuses the restart, naming both
// protocols, and leaves the log untouched. The other protocol is derived from
// the current one, never a literal (PR #1 ruling).
func TestRestoreRefusesAnotherProtocol(t *testing.T) {
	data := editWorld(t)
	_, log := tailRun(t, data)
	before := readLog(t, log)
	other := contracts.ProtocolVersion(string(contracts.CurrentProtocolVersion) + "-other")
	_, err := Restore(t.Context(), stagedConfig(), data, nil, protocolLog{t: t, MemoryEventLog: log, protocol: other})
	if err == nil || !strings.Contains(err.Error(), "protocol") || !strings.Contains(err.Error(), string(other)) ||
		!strings.Contains(err.Error(), string(contracts.CurrentProtocolVersion)) {
		t.Fatalf("restore of a checkpoint under protocol %s: %v", other, err)
	}
	if after := readLog(t, log); !reflect.DeepEqual(after, before) {
		t.Fatal("a refused restart changed the log")
	}
}

func TestReplayStopsBeforeAdvancingCancelledTick(t *testing.T) {
	r, _ := startStaged(t, stagedConfig(), editWorld(t), NewMemoryEventLog())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	before := r.currentTick()
	err := r.replayTo(ctx, contracts.WorldEvent{Tick: before + 1})
	if !errors.Is(err, context.Canceled) || r.currentTick() != before {
		t.Fatalf("cancelled replay advanced from tick %d to %d, err=%v", before, r.currentTick(), err)
	}
}

// WorkshopRuntime builds a cold runtime with the production order and a
// short-lived command book for the durable retry case. Prune by stepping
// the kernel through a checkpoint, before abandoning the first runtime.
func WorkshopRuntime(t *testing.T, cfg Config, data WorldData, log EventLog, prune bool) *Runtime {
	t.Helper()
	r, err := New(cfg, data, ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if prune {
		// By the tick-1005 checkpoint this drops the first load (tick 40)
		// and its pickup (tick 670) but keeps the running second load (tick
		// 690). A running batch never outlives its load record.
		r.state.Commands = world.NewCommandBook(320)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return r
}

// WorkshopTestWorld adds finite supplies to the small plateau. The opening
// creature keeps the island pack and must gather both loads and the filler.
func WorkshopTestWorld(t *testing.T) WorldData {
	t.Helper()
	data := withCreatureAt(t, editWorld(t), contracts.BlockPos{X: 7, Y: 3, Z: 10})
	state, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	start, err := state.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := data.Manifest
	for i, node := range []struct {
		id   contracts.EntityID
		item contracts.Slug
		n    int64
	}{
		{"ent_clay", "material.wet_clay", 2},
		{"ent_fuel", "material.twig", 4},
		{"ent_apples", "food.apple", 321}, // ten full stacks plus one apple
	} {
		m.ResourceSupplies = append(m.ResourceSupplies, contracts.ResourceSupply{ItemType: node.item, DurationMillis: 1000})
		data.Entities = append(data.Entities, contracts.Entity{
			ID: node.id, Kind: "resource_node", AssetID: "flora.growth", Affordances: []contracts.ActionKind{"gather"},
			Transform: contracts.Transform{Position: contracts.Vec3{X: 3.25 + float64(i)*.5, Y: 1.5, Z: 6.25}},
			Resource:  &contracts.ResourceNode{ResourceType: node.item, Quantity: node.n, MaxQuantity: node.n},
		})
	}
	data.Entities = append(data.Entities, contracts.Entity{ID: "ent_kiln", Kind: "furniture", AssetID: "station.kiln",
		Transform:      contracts.Transform{Position: contracts.Vec3{X: 2.5, Y: 1.5, Z: 5.5}},
		PlacedItemType: new(contracts.Slug("station.kiln")), Affordances: []contracts.ActionKind{"inspect", "craft"},
		Construction: &contracts.Construction{Anchor: contracts.BlockPos{X: 4, Y: 3, Z: 10}, Footprint: contracts.GridFootprint{Width: 2, Depth: 2}, State: "complete", Progress: 1},
	})
	data, err = NewLabWorld(m, data.Entities, start, "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	return data
}
