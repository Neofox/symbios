package main

import (
	"encoding/json/v2"
	"log/slog"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/store"
	"symbios/internal/store/filelog"
	"symbios/internal/store/storetest"
	"symbios/internal/world"
)

// drainedMm is G2's lake level: the durable run stops at the first flow
// event showing wb_lake at or below it, as the smoke's kill does.
const drainedMm = 5500

// restartWallMilli is the injected wall clock of every run here, so the
// uninterrupted and the restored logs compare whole (pre-flight M22).
const restartWallMilli = 1_796_637_600_000

func restartConfig() runtime.Config {
	return runtime.Config{CheckpointEveryTicks: 227, Logger: slog.New(slog.DiscardHandler), Now: func() time.Time { return time.UnixMilli(restartWallMilli) }}
}

// tickView is what must stay equal tick for tick across the restart (J2).
type tickView struct {
	fingerprint string
	entities    string
}

// breachRun is the uninterrupted breach on a memory log, run to rest.
type breachRun struct {
	views      map[contracts.Tick]tickView
	drainHash  string
	restBudget world.WaterBudget
	// drainTick is the tick of the first flow event with wb_lake at or below
	// drainedMm; drainBodies the bodies (sea aside) after it.
	drainTick   contracts.Tick
	drainBodies string
	restTick    contracts.Tick
	events      []contracts.WorldEvent
}

// drains reports whether e is a flow event showing wb_lake at or below
// drainedMm.
func drains(e contracts.WorldEvent) bool {
	p := e.Payload.BlocksChangedEvent
	if p == nil || p.Cause != contracts.BlockChangeCauseFlow {
		return false
	}
	for _, b := range p.Water.Bodies {
		if b.ID == "wb_lake" && b.LevelMm <= drainedMm {
			return true
		}
	}
	return false
}

// Compare the full state once at the replay boundary. Later revisions
// include the restored start event and legitimately differ.
func drainHash(t *testing.T, r *runtime.Runtime) string {
	t.Helper()
	h, err := r.StateHash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func viewOf(t *testing.T, r *runtime.Runtime) (contracts.Tick, tickView) {
	t.Helper()
	snap := r.Snapshot()
	return snap.Tick, tickView{fingerprint: snap.Blocks.Fingerprint, entities: jsonString(t, snap.Entities)}
}

// The 227-tick period places a checkpoint at rest (tick 10215), allowing
// a direct comparison of both ledgers after all the resumed edits.
func restBudget(t *testing.T, log runtime.EventLog, data runtime.WorldData, tick contracts.Tick) world.WaterBudget {
	t.Helper()
	cp, ok, err := log.LatestCheckpoint(t.Context(), data.Manifest.WorldID)
	if err != nil || !ok || cp.Tick != tick {
		t.Fatalf("rest checkpoint at %d, want %d: %v", cp.Tick, tick, err)
	}
	s, err := world.RestoreCheckpoint(cp.State, data.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	return s.WaterBudget()
}

// bodiesOf is r's water bodies but the sea, as JSON.
func bodiesOf(t *testing.T, r *runtime.Runtime) string {
	t.Helper()
	w, err := r.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []contracts.WaterBody
	for _, b := range w.Water {
		if b.Kind != contracts.WaterBodyKindSea {
			out = append(out, b)
		}
	}
	return jsonString(t, out)
}

// allEvents reads log's whole history for the island.
func allEvents(t *testing.T, log runtime.EventLog) []contracts.WorldEvent {
	t.Helper()
	var out []contracts.WorldEvent
	for after := contracts.EventCursor(0); ; {
		page, more, err := log.After(t.Context(), "wld_island", after, 4096)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, page...)
		if len(page) > 0 {
			after = contracts.EventCursor(page[len(page)-1].Seq)
		}
		if !more || len(page) == 0 {
			return out
		}
	}
}

// eventJSON is e as contract JSON, the form the stores keep (reopened
// stores decode nil slices as empty ones, so values compare by JSON).
func eventJSON(t *testing.T, e contracts.WorldEvent) string {
	t.Helper()
	b, err := contracts.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// coldEpochless is e with a cold world_started's epoch cleared: two cold
// runs differ only there.
func coldEpochless(e contracts.WorldEvent) contracts.WorldEvent {
	if p := e.Payload.WorldStartedEvent; p != nil && p.Mode == contracts.WorldStartModeColdStart {
		started := *p
		started.Epoch = ""
		e.Payload.WorldStartedEvent = &started
	}
	return e
}

// startBreach starts the breach script on a new runtime over log, pumped once
// after Start, as cmd/runtime does.
func startBreach(t *testing.T, data runtime.WorldData, cmds []contracts.ActionCommand, log runtime.EventLog) (*runtime.Runtime, *runtime.CommandScript) {
	t.Helper()
	r, err := runtime.New(restartConfig(), data, runtime.ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	script := runtime.NewCommandScript(cmds)
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	return r, script
}

// step ticks r and pumps script, then returns the events committed since
// cursor and the new cursor.
func step(t *testing.T, r *runtime.Runtime, script *runtime.CommandScript, log runtime.EventLog, cursor contracts.EventCursor) ([]contracts.WorldEvent, contracts.EventCursor) {
	t.Helper()
	if err := r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	events, _, err := log.After(t.Context(), "wld_island", cursor, 1_000_000)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) > 0 {
		cursor = contracts.EventCursor(events[len(events)-1].Seq)
	}
	return events, cursor
}

// runUninterrupted runs breach.json on a memory log to rest (restTicks with
// no flow event after the script is done), recording each tick's view and
// the hash at the drain.
func runUninterrupted(t *testing.T, data runtime.WorldData, cmds []contracts.ActionCommand) breachRun {
	t.Helper()
	log := runtime.NewMemoryEventLog()
	r, script := startBreach(t, data, cmds, log)
	run := breachRun{views: map[contracts.Tick]tickView{}}
	tick, view := viewOf(t, r)
	run.views[tick] = view
	var (
		cursor   = log.Cursor("wld_island")
		lastFlow contracts.Tick
		drained  bool
	)
	for i := 0; ; i++ {
		if i == 30_000 {
			t.Fatal("the uninterrupted breach did not come to rest in 30,000 ticks")
		}
		var events []contracts.WorldEvent
		events, cursor = step(t, r, script, log, cursor)
		tick, view = viewOf(t, r)
		run.views[tick] = view
		for _, e := range events {
			if p := e.Payload.BlocksChangedEvent; p != nil && p.Cause == contracts.BlockChangeCauseFlow {
				lastFlow = e.Tick
			}
			if !drained && drains(e) {
				drained, run.drainTick = true, e.Tick
			}
		}
		if drained && tick == run.drainTick && run.drainBodies == "" {
			run.drainBodies = bodiesOf(t, r)
			run.drainHash = drainHash(t, r)
		}
		if drained && script.Done() && tick-lastFlow >= restTicks {
			break
		}
	}
	if len(script.Stopped()) != 0 {
		t.Fatalf("the uninterrupted breach stopped: %+v", script.Stopped())
	}
	run.restTick = r.Snapshot().Tick
	run.restBudget = restBudget(t, log, data, run.restTick)
	if got, want := bodiesOf(t, r), canonicalBodies(t, breachEndBodies); got != want {
		t.Fatalf("the uninterrupted breach rests on %s, not breachEndBodies", got)
	}
	run.events = allEvents(t, log)
	return run
}

// canonicalBodies is a bodies literal re-encoded, to compare with bodiesOf.
func canonicalBodies(t *testing.T, literal string) string {
	t.Helper()
	var bodies []contracts.WaterBody
	if err := json.Unmarshal([]byte(literal), &bodies); err != nil {
		t.Fatal(err)
	}
	return jsonString(t, bodies)
}

// TestBreachRestartMidDrain is W1's gate (Task 9, J2): breach.json runs on a
// durable store until the first flow event shows wb_lake at 5500 mm or less,
// where the runtime is abandoned between checkpoints. Restore resumes in a
// new epoch at that tick with the uninterrupted run's hash, after replaying
// the tail since the latest checkpoint. Continued to rest, the bodies are
// breachEndBodies, the block fingerprint and the entities equal the
// uninterrupted run's on every tick, and the log is the uninterrupted log
// with one world_started{restored} inserted and every later seq + 1.
func TestBreachRestartMidDrain(t *testing.T) {
	cmds, err := loadCommands(breachScript)
	if err != nil {
		t.Fatal(err)
	}
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	whole := runUninterrupted(t, data, cmds)
	t.Logf("uninterrupted: drained at tick %d, at rest at tick %d, %d events", whole.drainTick, whole.restTick, len(whole.events))

	t.Run("file", func(t *testing.T) {
		dir := t.TempDir()
		open := func() runtime.EventLog {
			l, err := filelog.Open(dir, "wld_island", filelog.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = l.Close() })
			return l
		}
		abandon := func(l runtime.EventLog) {
			if err := l.(*filelog.Log).Close(); err != nil {
				t.Fatal(err)
			}
		}
		restartMidDrain(t, whole, data, cmds, open, abandon)
	})
	t.Run("postgres", func(t *testing.T) {
		// A fresh schema, and no writer lock: the lock is database-wide, and
		// internal/store's tests lock wld_island in parallel (Task 8 concern 2).
		pool := storetest.Pool(t)
		open := func() runtime.EventLog {
			l, err := store.OpenWorldLog(t.Context(), pool, "wld_island")
			if err != nil {
				t.Fatal(err)
			}
			return l
		}
		restartMidDrain(t, whole, data, cmds, open, func(runtime.EventLog) {})
	})
}

// restartMidDrain runs the durable half of TestBreachRestartMidDrain on the
// log open returns; abandon stops using a log, writing nothing else.
func restartMidDrain(t *testing.T, whole breachRun, data runtime.WorldData, cmds []contracts.ActionCommand, open func() runtime.EventLog, abandon func(runtime.EventLog)) {
	ctx := t.Context()
	log := open()
	first, script := startBreach(t, data, cmds, log)
	cursor := log.Cursor("wld_island")
	for stopped := false; !stopped; {
		if first.Snapshot().Tick > whole.drainTick {
			t.Fatalf("the durable run passed tick %d without the drain", whole.drainTick)
		}
		var events []contracts.WorldEvent
		events, cursor = step(t, first, script, log, cursor)
		for _, e := range events {
			stopped = stopped || drains(e)
		}
	}
	stopTick := first.Snapshot().Tick
	cp, ok, err := log.LatestCheckpoint(ctx, "wld_island")
	if err != nil || !ok {
		t.Fatalf("latest checkpoint: %v, %v", ok, err)
	}
	if stopTick != whole.drainTick || cursor <= cp.EventCursor {
		t.Fatalf("abandoned at tick %d, cursor %d, the latest checkpoint at tick %d, cursor %d: want the drain tick %d with a tail to replay",
			stopTick, cursor, cp.Tick, cp.EventCursor, whole.drainTick)
	}
	abandoned := cursor
	abandon(log)

	log = open()
	began := time.Now()
	r, err := runtime.Restore(ctx, restartConfig(), data, runtime.ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("abandoned at tick %d, cursor %d; restored from the tick-%d checkpoint, replaying %d events, in %s",
		stopTick, abandoned, cp.Tick, abandoned-cp.EventCursor, time.Since(began))
	tick, view := viewOf(t, r)
	h := drainHash(t, r)
	if tick != stopTick || h != whole.drainHash {
		t.Fatalf("restored at tick %d, hash equal %v; want tick %d and the uninterrupted hash", tick, h == whole.drainHash, stopTick)
	}
	if view != whole.views[tick] {
		t.Fatalf("restored view %+v, uninterrupted %+v", view, whole.views[tick])
	}
	if got := bodiesOf(t, r); got != whole.drainBodies {
		t.Fatalf("restored bodies %s, uninterrupted %s", got, whole.drainBodies)
	}
	if r.Epoch() == first.Epoch() {
		t.Fatalf("the restored runtime kept epoch %s", r.Epoch())
	}
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	// The script resumes through dedupe (D7), as cmd/runtime re-pumps it.
	script = runtime.NewCommandScript(cmds)
	if err := script.Pump(ctx, r); err != nil {
		t.Fatal(err)
	}
	cursor = log.Cursor("wld_island")
	for r.Snapshot().Tick < whole.restTick {
		_, cursor = step(t, r, script, log, cursor)
		tick, view := viewOf(t, r)
		if view != whole.views[tick] {
			t.Fatalf("tick %d: restored view %+v, uninterrupted %+v", tick, view, whole.views[tick])
		}
	}
	if !script.Done() || len(script.Stopped()) != 0 {
		t.Fatalf("after the restart: done %v, stopped %+v", script.Done(), script.Stopped())
	}
	if got, want := bodiesOf(t, r), canonicalBodies(t, breachEndBodies); got != want {
		t.Fatalf("the restored breach rests on %s, not breachEndBodies", got)
	}

	if got := restBudget(t, log, data, whole.restTick); got != whole.restBudget {
		t.Fatalf("rest budget %+v, uninterrupted %+v", got, whole.restBudget)
	}

	// J2: the uninterrupted log with one world_started{restored} at the
	// abandoned cursor + 1, and every later event equal but for seq + 1.
	got := allEvents(t, log)
	if len(got) != len(whole.events)+1 {
		t.Fatalf("the restored log holds %d events, the uninterrupted %d + 1", len(got), len(whole.events))
	}
	at := int(abandoned)
	restored := got[at]
	if p := restored.Payload.WorldStartedEvent; p == nil || p.Mode != contracts.WorldStartModeRestored || p.Epoch != r.Epoch() ||
		p.RestoredFromTick == nil || *p.RestoredFromTick != stopTick || restored.Tick != stopTick || restored.Seq != contracts.EventSeq(at+1) {
		t.Fatalf("event %d is %s, want world_started{restored} from tick %d in epoch %s", at+1, eventJSON(t, restored), stopTick, r.Epoch())
	}
	for i, e := range got {
		var want contracts.WorldEvent
		switch {
		case i < at:
			want = whole.events[i]
		case i == at:
			continue
		default:
			want = whole.events[i-1]
			want.Seq++
		}
		if a, b := eventJSON(t, coldEpochless(e)), eventJSON(t, coldEpochless(want)); a != b {
			t.Fatalf("seq %d: restored log %s, uninterrupted %s", e.Seq, a, b)
		}
	}
}
