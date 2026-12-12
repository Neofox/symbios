package runtime_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/runtime/logtest"
	"symbios/internal/world"
)

func TestMemoryEventLogConforms(t *testing.T) {
	logtest.Run(t, func(t *testing.T) func() runtime.EventLog {
		log := runtime.NewMemoryEventLog()
		// The memory log reopens as the same instance.
		return func() runtime.EventLog { return log }
	})
}

// Pre-flight ruling I3: the memory log keeps the newest 3 checkpoints.
func TestMemoryEventLogKeepsThreeCheckpoints(t *testing.T) {
	log := runtime.NewMemoryEventLog()
	for i := range 5 {
		tick := contracts.Tick(10 * i)
		cp := &runtime.Checkpoint{Tick: tick, EventCursor: contracts.EventCursor(i + 1), Format: world.CheckpointVersion, State: fmt.Appendf(nil, `{"n":%d}`, i)}
		e := contracts.WorldEvent{Seq: contracts.EventSeq(i + 1), WorldID: logtest.WorldID, Tick: tick, SubjectIDs: []contracts.EntityID{},
			Payload: contracts.WorldEventPayload{SimulationStateChangedEvent: &contracts.SimulationStateChangedEvent{State: contracts.SimulationStateRunning, Reason: "test"}}}
		if err := log.Commit(t.Context(), runtime.Commit{WorldID: logtest.WorldID, Tick: tick, Events: []contracts.WorldEvent{e}, Checkpoint: cp}); err != nil {
			t.Fatal(err)
		}
	}
	var ticks []contracts.Tick
	for _, cp := range runtime.MemoryCheckpoints(log, logtest.WorldID) {
		ticks = append(ticks, cp.Tick)
	}
	if !slices.Equal(ticks, []contracts.Tick{20, 30, 40}) {
		t.Fatalf("kept checkpoints at ticks %v, want [20 30 40]", ticks)
	}
}

// D4: a tick with tick % CheckpointEveryTicks == 0 commits a checkpoint even
// with no events, and the cold start's world_started carries the tick-0 one.
func TestTickCommitsACheckpointEveryTenTicks(t *testing.T) {
	data := runtime.StagedIsland(t)
	cfg := runtime.StagedConfig()
	cfg.CheckpointEveryTicks = 10
	log := runtime.NewMemoryEventLog()
	r, err := runtime.New(cfg, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	cursors := map[contracts.Tick]contracts.EventCursor{0: log.Cursor(r.WorldID())}
	var at20 string
	for range 25 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		tick := r.Snapshot().Tick
		cursors[tick] = log.Cursor(r.WorldID())
		if tick == 20 {
			at20 = runtime.StateHash(t, r)
		}
	}
	events, _, err := log.After(t.Context(), r.WorldID(), 0, 10)
	if err != nil || len(events) != 1 || events[0].Payload.WorldStartedEvent == nil || events[0].Tick != 0 {
		t.Fatalf("the idle island committed %+v, %v; want world_started alone", events, err)
	}
	cps := runtime.MemoryCheckpoints(log, r.WorldID())
	var ticks []contracts.Tick
	for _, cp := range cps {
		ticks = append(ticks, cp.Tick)
		if cp.EventCursor != cursors[cp.Tick] || cp.Format != world.CheckpointVersion {
			t.Fatalf("checkpoint at tick %d: cursor %d, format %d; want cursor %d, format %d", cp.Tick, cp.EventCursor, cp.Format, cursors[cp.Tick], world.CheckpointVersion)
		}
	}
	if !slices.Equal(ticks, []contracts.Tick{0, 10, 20}) || cps[0].EventCursor != 1 {
		t.Fatalf("checkpoints at ticks %v (first cursor %d), want [0 10 20] with world_started", ticks, cps[0].EventCursor)
	}
	restored, err := world.RestoreCheckpoint(cps[2].State, data.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	if h, err := restored.Hash(); err != nil || h != at20 {
		t.Fatalf("the tick-20 checkpoint hashes %s (%v), the live state %s", h, err, at20)
	}
	if c := restored.DurableCursor(); c != cps[2].EventCursor {
		t.Fatalf("the tick-20 checkpoint's durable cursor %d, its row's %d", c, cps[2].EventCursor)
	}
}

// recordingLog keeps every commit its memory log accepted.
type recordingLog struct {
	*runtime.MemoryEventLog
	commits []runtime.Commit
}

func (l *recordingLog) Commit(ctx context.Context, c runtime.Commit) error {
	if err := l.MemoryEventLog.Commit(ctx, c); err != nil {
		return err
	}
	l.commits = append(l.commits, c)
	return nil
}

// statusSeq is the seq of the action_status_changed in events that moves id
// to status.
func statusSeq(t *testing.T, events []contracts.WorldEvent, id contracts.CommandID, status contracts.ActionStatus) contracts.EventSeq {
	t.Helper()
	for _, e := range events {
		if p := e.Payload.ActionStatusChangedEvent; p != nil && p.CommandID == id && p.Status == status {
			return e.Seq
		}
	}
	t.Fatalf("no %s event for %s", status, id)
	return 0
}

// The staged dig commits an admission row, then an update row per status
// event, and the log returns its completed outcome. Only tick commits and the
// cold start carry checkpoints, one per tick (pre-flight I2): the build is
// admitted on a checkpoint tick.
func TestCommitCarriesCommandRows(t *testing.T) {
	log := &recordingLog{MemoryEventLog: runtime.NewMemoryEventLog()}
	r, err := runtime.New(runtime.StagedConfig(), runtime.StagedIsland(t), nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	cmds := runtime.StagedCommands()
	dig, build := cmds[0].CommandID, cmds[1].CommandID
	script := runtime.NewCommandScript(cmds)
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	var buildAt contracts.Tick
	for {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		if o, ok := r.Outcome(build); ok && buildAt == 0 {
			buildAt = o.AppliedTick
		}
		if o, ok := r.Outcome(build); ok && world.Terminal(o.Status) {
			break
		}
		if r.Snapshot().Tick > 400 {
			t.Fatal("the staged script did not finish")
		}
	}

	var rows []runtime.CommandRow
	var seqs []contracts.EventSeq
	checkpointTicks := map[contracts.Tick]bool{}
	for _, c := range log.commits {
		for _, row := range c.Commands {
			if row.Command.CommandID != dig {
				continue
			}
			status := []contracts.ActionStatus{contracts.ActionStatusAccepted, contracts.ActionStatusRunning, contracts.ActionStatusCompleted}
			if len(rows) >= len(status) || row.Outcome.Status != status[len(rows)] {
				t.Fatalf("dig row %d: %+v", len(rows), row)
			}
			seqs = append(seqs, statusSeq(t, c.Events, dig, row.Outcome.Status))
			rows = append(rows, row)
		}
		if cp := c.Checkpoint; cp != nil {
			if cp.Tick != c.Tick || cp.Tick%10 != 0 || checkpointTicks[cp.Tick] {
				t.Fatalf("checkpoint at tick %d in a tick-%d commit (seen before: %v)", cp.Tick, c.Tick, checkpointTicks[cp.Tick])
			}
			checkpointTicks[cp.Tick] = true
		}
	}
	if len(rows) != 3 || rows[0].FirstSeq != seqs[0] || rows[1].FirstSeq != 0 || rows[2].FirstSeq != 0 {
		t.Fatalf("dig rows %+v, seqs %v", rows, seqs)
	}
	if buildAt == 0 || buildAt%10 != 0 || !checkpointTicks[buildAt] {
		t.Fatalf("the build was admitted at tick %d, checkpoints at %v", buildAt, checkpointTicks)
	}
	if last := r.Snapshot().Tick; len(checkpointTicks) != int(last/10)+1 {
		t.Fatalf("%d checkpoints through tick %d", len(checkpointTicks), last)
	}
	row, ok, err := log.Command(t.Context(), dig)
	if err != nil || !ok || row.Outcome.Status != contracts.ActionStatusCompleted || !slices.Equal(row.Outcome.EventSeqs, seqs) || row.FirstSeq != seqs[0] {
		t.Fatalf("Command(dig): %+v (%v, %v), want completed with seqs %v", row, ok, err, seqs)
	}
	admitted, err := log.Admissions(t.Context(), r.WorldID(), 0)
	if err != nil || len(admitted) != 2 || admitted[0].Command.CommandID != dig || admitted[1].Command.CommandID != build || admitted[0].FirstSeq >= admitted[1].FirstSeq {
		t.Fatalf("admissions %+v, %v", admitted, err)
	}
}

func TestMemoryLogRejectsCrossWorldCommandUpdates(t *testing.T) {
	log := runtime.NewMemoryEventLog()
	row := runtime.CommandRow{Command: contracts.ActionCommand{CommandID: "cmd_same0001"},
		Outcome: contracts.ActionOutcome{Status: contracts.ActionStatusAccepted}}
	c := runtime.Commit{WorldID: "wld_first", Events: []contracts.WorldEvent{{WorldID: "wld_first", Seq: 1}}, Commands: []runtime.CommandRow{row}}
	if err := log.Commit(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	c.WorldID = "wld_second"
	c.Commands[0].Outcome.Status = contracts.ActionStatusCompleted
	c.Events = []contracts.WorldEvent{{WorldID: c.WorldID, Seq: 1}}
	if err := log.Commit(t.Context(), c); err == nil {
		t.Fatal("command ID was overwritten by another world")
	}
	stored, ok, err := log.Command(t.Context(), row.Command.CommandID)
	if err != nil || !ok || stored.Outcome.Status != contracts.ActionStatusAccepted || log.Cursor(c.WorldID) != 0 {
		t.Fatal("a refused commit modified commands or events")
	}
}
