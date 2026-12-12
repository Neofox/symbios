// Package logtest is the conformance suite every runtime.EventLog passes: the
// in-memory log, the file store and the Postgres WorldLog (W1, Task 4).
//
// Each store asserts its own checkpoint retention (3) in its own test: the
// EventLog interface shows only the latest checkpoint (pre-flight ruling I3).
package logtest

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// WorldID is the world every commit of the suite names. A store bound to one
// world at open must be opened for it.
const WorldID contracts.WorldID = "wld_logtest"

// Run runs every subtest, each on a fresh, empty log. open makes that log and
// returns reopen: its first call returns the log, and each later call returns
// the same durable log opened again (a store closes the previous instance
// first). The suite never touches an instance after reopening it. open
// registers the store's own cleanup on t.
func Run(t *testing.T, open func(t *testing.T) (reopen func() runtime.EventLog)) {
	t.Run("GaplessCommit", func(t *testing.T) { gaplessCommit(t, open(t)()) })
	t.Run("AtomicCommit", func(t *testing.T) { atomicCommit(t, open(t)()) })
	t.Run("CommitPosition", func(t *testing.T) {
		log := open(t)()
		for _, ev := range [][]contracts.WorldEvent{nil, events(t, 1, 1, 11)} {
			if err := log.Commit(t.Context(), runtime.Commit{WorldID: WorldID, Tick: 10, Events: ev}); err == nil || log.Cursor(WorldID) != 0 {
				t.Fatalf("accepted empty commit or event for a different tick: %+v", ev)
			}
		}
		for _, cp := range []*runtime.Checkpoint{checkpoint(10, 0), checkpoint(10, 2), checkpoint(11, 1)} {
			c := runtime.Commit{WorldID: WorldID, Tick: 10, Events: events(t, 1, 1, 10), Checkpoint: cp}
			if err := log.Commit(t.Context(), c); err == nil {
				t.Fatalf("accepted inconsistent checkpoint %+v", cp)
			}
			if _, ok := latest(t, log); ok || log.Cursor(WorldID) != 0 {
				t.Fatal("a refused commit modified the log")
			}
		}
	})
	t.Run("AfterPages", func(t *testing.T) { afterPages(t, open(t)()) })
	t.Run("CheckpointRetention", func(t *testing.T) { checkpointRetention(t, open(t)()) })
	t.Run("CheckpointOnlyCommit", func(t *testing.T) { checkpointOnlyCommit(t, open(t)()) })
	t.Run("CheckpointNotAboveLatest", func(t *testing.T) { checkpointNotAboveLatest(t, open(t)()) })
	t.Run("AdmissionsOrdered", func(t *testing.T) { admissionsOrdered(t, open(t)()) })
	t.Run("CommandLookup", func(t *testing.T) { commandLookup(t, open(t)()) })
	t.Run("Reopen", func(t *testing.T) { reopen(t, open(t)) })
}

const (
	first  contracts.CommandID = "cmd_logtest0002" // admitted first, sorts second by ID
	second contracts.CommandID = "cmd_logtest0001"
	third  contracts.CommandID = "cmd_logtest0003"
	// elsewhere is the world a rejected command names: the row belongs to the
	// world whose commit stored it, not the one its command names.
	elsewhere contracts.WorldID    = "wld_elsewhere"
	wall      contracts.UnixMillis = 1_796_637_600_000
)

// canonical round-trips v through its contract JSON, so values compare equal
// to what a store that keeps the JSON returns.
func canonical[T contracts.Contract](t *testing.T, v T) T {
	t.Helper()
	b, err := contracts.Encode(v)
	if err != nil {
		t.Fatalf("logtest fixture %T: %v", v, err)
	}
	out, err := contracts.Decode[T](b)
	if err != nil {
		t.Fatalf("logtest fixture %T: %v", v, err)
	}
	return out
}

// event is a simulation_state_changed at seq, committed on tick.
func event(t *testing.T, seq contracts.EventSeq, tick contracts.Tick) contracts.WorldEvent {
	return canonical(t, contracts.WorldEvent{Seq: seq, WorldID: WorldID, Tick: tick, SimMillis: contracts.SimMillis(tick) * 100,
		WallUnixMillis: wall, SubjectIDs: []contracts.EntityID{}, Payload: contracts.WorldEventPayload{
			SimulationStateChangedEvent: &contracts.SimulationStateChangedEvent{State: contracts.SimulationStateRunning, Reason: fmt.Sprintf("logtest %d", seq)}}})
}

// events are the seqs from..to, all on tick.
func events(t *testing.T, from, to contracts.EventSeq, tick contracts.Tick) []contracts.WorldEvent {
	var out []contracts.WorldEvent
	for seq := from; seq <= to; seq++ {
		out = append(out, event(t, seq, tick))
	}
	return out
}

func command(t *testing.T, id contracts.CommandID, w contracts.WorldID) contracts.ActionCommand {
	return canonical(t, contracts.ActionCommand{CommandID: id, WorldID: w, CreatureID: "ent_000001", Issuer: contracts.CommandIssuerTestScript,
		ExpiresAtTick: 10, IssuedAtUnixMillis: wall, Action: contracts.ActionParams{DigParams: &contracts.DigParams{Cell: contracts.BlockPos{X: 1, Y: 2, Z: 3}}}})
}

// row is id's command row with status at tick, linked to seqs.
func row(t *testing.T, id contracts.CommandID, status contracts.ActionStatus, tick contracts.Tick, firstSeq contracts.EventSeq, seqs ...contracts.EventSeq) runtime.CommandRow {
	return rowIn(t, WorldID, id, status, tick, firstSeq, seqs...)
}

// rowIn is row for a command that names world w.
func rowIn(t *testing.T, w contracts.WorldID, id contracts.CommandID, status contracts.ActionStatus, tick contracts.Tick, firstSeq contracts.EventSeq, seqs ...contracts.EventSeq) runtime.CommandRow {
	o := contracts.ActionOutcome{CommandID: id, WorldID: w, CreatureID: "ent_000001", Kind: contracts.ActionKindDig, Status: status,
		AppliedTick: tick, EventSeqs: append([]contracts.EventSeq{}, seqs...)}
	switch status {
	case contracts.ActionStatusRunning:
		o.StartedTick = &tick
	case contracts.ActionStatusRejected:
		reason := contracts.ActionReasonCodePreconditionFailed
		o.ReasonCode, o.EndedTick = &reason, &tick
	}
	return runtime.CommandRow{Command: command(t, id, w), Outcome: canonical(t, o), FirstSeq: firstSeq}
}

// checkpoint is a checkpoint at tick whose state is a small valid JSON value.
func checkpoint(tick contracts.Tick, cursor contracts.EventCursor) *runtime.Checkpoint {
	return &runtime.Checkpoint{Tick: tick, EventCursor: cursor, Format: world.CheckpointVersion, State: fmt.Appendf(nil, `{"logtest":%d}`, tick)}
}

func commit(t *testing.T, log runtime.EventLog, c runtime.Commit) {
	t.Helper()
	c.WorldID = WorldID
	if err := log.Commit(t.Context(), c); err != nil {
		t.Fatalf("commit at tick %d: %v", c.Tick, err)
	}
}

func all(t *testing.T, log runtime.EventLog) []contracts.WorldEvent {
	t.Helper()
	got, more, err := log.After(t.Context(), WorldID, 0, 1_000)
	if err != nil || more {
		t.Fatalf("After(0): more %v, %v", more, err)
	}
	return got
}

func latest(t *testing.T, log runtime.EventLog) (runtime.Checkpoint, bool) {
	t.Helper()
	cp, ok, err := log.LatestCheckpoint(t.Context(), WorldID)
	if err != nil {
		t.Fatal(err)
	}
	return cp, ok
}

func admissions(t *testing.T, log runtime.EventLog, after contracts.EventCursor) []runtime.CommandRow {
	t.Helper()
	rows, err := log.Admissions(t.Context(), WorldID, after)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func lookup(t *testing.T, log runtime.EventLog, id contracts.CommandID) (runtime.CommandRow, bool) {
	t.Helper()
	r, ok, err := log.Command(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return r, ok
}

// sameEvents compares event lists, an empty one equal to nil.
func sameEvents(got, want []contracts.WorldEvent) bool {
	return len(got) == len(want) && (len(got) == 0 || reflect.DeepEqual(got, want))
}

func refused(t *testing.T, log runtime.EventLog, c runtime.Commit, what string) {
	t.Helper()
	c.WorldID = WorldID
	if err := log.Commit(t.Context(), c); !errors.Is(err, runtime.ErrNotNextSeq) {
		t.Fatalf("%s: got %v, want ErrNotNextSeq", what, err)
	}
}

// gaplessCommit: a commit whose first seq is not Cursor()+1, or whose seqs
// skip, is refused with ErrNotNextSeq and stores nothing.
func gaplessCommit(t *testing.T, log runtime.EventLog) {
	refused(t, log, runtime.Commit{Tick: 1, Events: events(t, 2, 2, 1)}, "first seq 2 on an empty log")
	commit(t, log, runtime.Commit{Tick: 1, Events: events(t, 1, 2, 1)})
	refused(t, log, runtime.Commit{Tick: 2, Events: events(t, 4, 4, 2)}, "first seq 4 after cursor 2")
	refused(t, log, runtime.Commit{Tick: 2, Events: events(t, 2, 2, 2)}, "first seq 2 again")
	refused(t, log, runtime.Commit{Tick: 2, Events: []contracts.WorldEvent{event(t, 3, 2), event(t, 5, 2)}}, "seqs 3 and 5")
	if c := log.Cursor(WorldID); c != 2 {
		t.Fatalf("cursor %d after refused commits, want 2", c)
	}
	if got := all(t, log); !sameEvents(got, events(t, 1, 2, 1)) {
		t.Fatalf("events after refused commits: %+v", got)
	}
	commit(t, log, runtime.Commit{Tick: 2, Events: events(t, 3, 3, 2)})
	if c := log.Cursor(WorldID); c != 3 {
		t.Fatalf("cursor %d, want 3", c)
	}
}

// atomicCommit: a refused commit carrying events, rows and a checkpoint
// leaves none of the three (pre-flight M6).
func atomicCommit(t *testing.T, log runtime.EventLog) {
	refused(t, log, runtime.Commit{Tick: 10, Events: events(t, 2, 3, 10),
		Commands:   []runtime.CommandRow{row(t, first, contracts.ActionStatusAccepted, 10, 2, 2)},
		Checkpoint: checkpoint(10, 3)}, "a commit starting at seq 2")
	if c := log.Cursor(WorldID); c != 0 {
		t.Fatalf("cursor %d after a refused commit", c)
	}
	if got := all(t, log); len(got) != 0 {
		t.Fatalf("a refused commit stored events %+v", got)
	}
	if _, ok := lookup(t, log, first); ok {
		t.Fatal("a refused commit stored its command row")
	}
	if rows := admissions(t, log, 0); len(rows) != 0 {
		t.Fatalf("a refused commit stored admissions %+v", rows)
	}
	if cp, ok := latest(t, log); ok {
		t.Fatalf("a refused commit stored checkpoint %+v", cp)
	}
}

// afterPages: After pages in seq order and reports whether more follow.
func afterPages(t *testing.T, log runtime.EventLog) {
	want := events(t, 1, 3, 1)
	commit(t, log, runtime.Commit{Tick: 1, Events: want})
	for _, p := range []struct {
		after contracts.EventCursor
		want  []contracts.WorldEvent
		more  bool
	}{{0, want[:2], true}, {2, want[2:], false}, {3, nil, false}} {
		got, more, err := log.After(t.Context(), WorldID, p.after, 2)
		if err != nil || more != p.more || !sameEvents(got, p.want) {
			t.Fatalf("After(%d, 2): %+v, more %v, %v; want %d events, more %v", p.after, got, more, err, len(p.want), p.more)
		}
	}
}

// checkpointRetention: after 5 checkpoint commits the latest is the fifth.
func checkpointRetention(t *testing.T, log runtime.EventLog) {
	var fifth runtime.Checkpoint
	for i := range 5 {
		tick := contracts.Tick(10 * i)
		seq := contracts.EventSeq(i + 1)
		cp := checkpoint(tick, contracts.EventCursor(seq))
		commit(t, log, runtime.Commit{Tick: tick, Events: events(t, seq, seq, tick), Checkpoint: cp})
		fifth = *cp
	}
	if cp, ok := latest(t, log); !ok || !reflect.DeepEqual(cp, fifth) {
		t.Fatalf("latest checkpoint %+v (%v), want the fifth %+v", cp, ok, fifth)
	}
}

// checkpointOnlyCommit: a commit with no events and a checkpoint is accepted
// and leaves the cursor unchanged (D4: a checkpoint tick commits even when it
// has no events).
func checkpointOnlyCommit(t *testing.T, log runtime.EventLog) {
	commit(t, log, runtime.Commit{Tick: 0, Events: events(t, 1, 1, 0), Checkpoint: checkpoint(0, 1)})
	cp := checkpoint(10, 1)
	commit(t, log, runtime.Commit{Tick: 10, Checkpoint: cp})
	if c := log.Cursor(WorldID); c != 1 {
		t.Fatalf("cursor %d after a checkpoint-only commit, want 1", c)
	}
	if got, ok := latest(t, log); !ok || !reflect.DeepEqual(got, *cp) {
		t.Fatalf("latest checkpoint %+v (%v), want %+v", got, ok, *cp)
	}
	if got := all(t, log); !sameEvents(got, events(t, 1, 1, 0)) {
		t.Fatalf("events %+v", got)
	}
}

// checkpointNotAboveLatest: a commit whose checkpoint tick is not above the
// latest checkpoint's is refused and stores none of its events, rows or
// checkpoint; the log stays usable (Task 6 review, Minor 3). The error is the
// store's own, so only its presence is checked.
func checkpointNotAboveLatest(t *testing.T, log runtime.EventLog) {
	cp := checkpoint(10, 1)
	commit(t, log, runtime.Commit{Tick: 10, Events: events(t, 1, 1, 10), Checkpoint: cp})
	for _, tick := range []contracts.Tick{10, 5} {
		c := runtime.Commit{WorldID: WorldID, Tick: tick, Events: events(t, 2, 2, tick),
			Commands: []runtime.CommandRow{row(t, first, contracts.ActionStatusAccepted, tick, 2, 2)}, Checkpoint: checkpoint(tick, 2)}
		if err := log.Commit(t.Context(), c); err == nil {
			t.Fatalf("a checkpoint at tick %d after one at tick 10 was accepted", tick)
		}
		if c := log.Cursor(WorldID); c != 1 {
			t.Fatalf("cursor %d after a refused checkpoint at tick %d, want 1", c, tick)
		}
		if got := all(t, log); !sameEvents(got, events(t, 1, 1, 10)) {
			t.Fatalf("a refused checkpoint at tick %d stored events %+v", tick, got)
		}
		if r, ok := lookup(t, log, first); ok {
			t.Fatalf("a refused checkpoint at tick %d stored row %+v", tick, r)
		}
		if got, ok := latest(t, log); !ok || !reflect.DeepEqual(got, *cp) {
			t.Fatalf("latest checkpoint %+v (%v) after a refused one at tick %d, want %+v", got, ok, tick, *cp)
		}
	}
	next := checkpoint(20, 2)
	commit(t, log, runtime.Commit{Tick: 20, Events: events(t, 2, 2, 20), Checkpoint: next})
	if got, ok := latest(t, log); !ok || !reflect.DeepEqual(got, *next) {
		t.Fatalf("latest checkpoint %+v (%v), want %+v", got, ok, *next)
	}
}

// admissionsOrdered: admissions come back by FirstSeq, after the cursor
// given, with their latest outcome; an update row keeps the stored FirstSeq.
func admissionsOrdered(t *testing.T, log runtime.EventLog) {
	commit(t, log, runtime.Commit{Tick: 1, Events: events(t, 1, 1, 1),
		Commands: []runtime.CommandRow{row(t, first, contracts.ActionStatusAccepted, 1, 1, 1)}})
	commit(t, log, runtime.Commit{Tick: 2, Events: events(t, 2, 3, 2),
		Commands: []runtime.CommandRow{row(t, second, contracts.ActionStatusRejected, 2, 2, 3)}})
	// The update names another FirstSeq, which the log must not take.
	running := row(t, first, contracts.ActionStatusRunning, 3, 4, 1, 4)
	commit(t, log, runtime.Commit{Tick: 3, Events: events(t, 4, 4, 3), Commands: []runtime.CommandRow{running}})
	// A command naming another world is rejected by this world and stored
	// with it: replay resubmits it to regenerate its rejection.
	foreign := rowIn(t, elsewhere, third, contracts.ActionStatusRejected, 4, 5, 5)
	commit(t, log, runtime.Commit{Tick: 4, Events: events(t, 5, 5, 4), Commands: []runtime.CommandRow{foreign}})

	want := running
	want.FirstSeq = 1
	rejected := row(t, second, contracts.ActionStatusRejected, 2, 2, 3)
	for _, c := range []struct {
		after contracts.EventCursor
		want  []runtime.CommandRow
	}{{0, []runtime.CommandRow{want, rejected, foreign}}, {1, []runtime.CommandRow{rejected, foreign}}, {2, []runtime.CommandRow{foreign}}, {5, nil}} {
		if got := admissions(t, log, c.after); len(got) != len(c.want) || len(got) > 0 && !reflect.DeepEqual(got, c.want) {
			t.Fatalf("Admissions(%d): %+v, want %+v", c.after, got, c.want)
		}
	}
}

// commandLookup: Command returns a command's latest row, and false for an
// unknown ID.
func commandLookup(t *testing.T, log runtime.EventLog) {
	commit(t, log, runtime.Commit{Tick: 1, Events: events(t, 1, 1, 1),
		Commands: []runtime.CommandRow{row(t, first, contracts.ActionStatusAccepted, 1, 1, 1)}})
	commit(t, log, runtime.Commit{Tick: 2, Events: events(t, 2, 2, 2),
		Commands: []runtime.CommandRow{row(t, first, contracts.ActionStatusRunning, 2, 0, 1, 2)}})
	want := row(t, first, contracts.ActionStatusRunning, 2, 1, 1, 2)
	if got, ok := lookup(t, log, first); !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("Command(%s): %+v (%v), want %+v", first, got, ok, want)
	}
	if got, ok := lookup(t, log, second); ok {
		t.Fatalf("Command(%s) found %+v for an unknown ID", second, got)
	}
	// An update row for a command the log does not hold is stored as given:
	// a FirstSeq of 0 keeps it out of Admissions.
	orphan := row(t, second, contracts.ActionStatusRunning, 3, 0, 3)
	commit(t, log, runtime.Commit{Tick: 3, Events: events(t, 3, 3, 3), Commands: []runtime.CommandRow{orphan}})
	if got, ok := lookup(t, log, second); !ok || !reflect.DeepEqual(got, orphan) {
		t.Fatalf("Command(%s) after an update for an unknown command: %+v (%v)", second, got, ok)
	}
	if got := admissions(t, log, 0); len(got) != 1 || got[0].Command.CommandID != first {
		t.Fatalf("admissions %+v, want %s alone", got, first)
	}
}

// reopen: a reopened log has the same cursor, events, rows and latest
// checkpoint.
func reopen(t *testing.T, reopen func() runtime.EventLog) {
	log := reopen()
	commit(t, log, runtime.Commit{Tick: 0, Events: events(t, 1, 1, 0), Checkpoint: checkpoint(0, 1)})
	commit(t, log, runtime.Commit{Tick: 1, Events: events(t, 2, 2, 1),
		Commands: []runtime.CommandRow{row(t, first, contracts.ActionStatusAccepted, 1, 2, 2)}})
	commit(t, log, runtime.Commit{Tick: 2, Events: events(t, 3, 4, 2),
		Commands: []runtime.CommandRow{row(t, first, contracts.ActionStatusRunning, 2, 0, 2, 3), row(t, second, contracts.ActionStatusRejected, 2, 4, 4)}})
	cp := checkpoint(10, 4)
	commit(t, log, runtime.Commit{Tick: 10, Checkpoint: cp})

	again := reopen()
	if c := again.Cursor(WorldID); c != 4 {
		t.Fatalf("reopened cursor %d, want 4", c)
	}
	if got := all(t, again); !sameEvents(got, append(append(events(t, 1, 1, 0), events(t, 2, 2, 1)...), events(t, 3, 4, 2)...)) {
		t.Fatalf("reopened events %+v", got)
	}
	running := row(t, first, contracts.ActionStatusRunning, 2, 2, 2, 3)
	rejected := row(t, second, contracts.ActionStatusRejected, 2, 4, 4)
	if got := admissions(t, again, 0); !reflect.DeepEqual(got, []runtime.CommandRow{running, rejected}) {
		t.Fatalf("reopened admissions %+v", got)
	}
	if got, ok := lookup(t, again, first); !ok || !reflect.DeepEqual(got, running) {
		t.Fatalf("reopened Command(%s): %+v (%v)", first, got, ok)
	}
	if got, ok := latest(t, again); !ok || !reflect.DeepEqual(got, *cp) {
		t.Fatalf("reopened latest checkpoint %+v (%v), want %+v", got, ok, *cp)
	}
	commit(t, again, runtime.Commit{Tick: 11, Events: events(t, 5, 5, 11)})
}
