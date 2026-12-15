package store_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/runtime/logtest"
	"symbios/internal/store"
	"symbios/internal/store/storetest"
	"symbios/internal/world"
)

const testWorld = logtest.WorldID

func TestWorldLogConforms(t *testing.T) {
	logtest.Run(t, func(t *testing.T) func() runtime.EventLog {
		pool := testPool(t)
		// Reopen opens a new WorldLog on the same schema; the previous one
		// is dropped, which holds nothing but its cursor.
		return func() runtime.EventLog { return openLog(t, pool) }
	})
}

// Pre-flight ruling I3: the Postgres log keeps the newest 3 checkpoint rows.
func TestWorldLogKeepsThreeCheckpoints(t *testing.T) {
	pool := testPool(t)
	log := openLog(t, pool)
	for i := range 5 {
		tick := contracts.Tick(10 * i)
		seq := contracts.EventSeq(i + 1)
		mustCommit(t, log, runtime.Commit{Tick: tick, Events: events(seq, seq, tick), Checkpoint: checkpoint(tick, contracts.EventCursor(seq))})
	}
	if got := checkpointTicks(t, pool); !slices.Equal(got, []int64{20, 30, 40}) {
		t.Fatalf("checkpoint rows at ticks %v, want [20 30 40]", got)
	}
	// A checkpoint-only commit prunes too.
	mustCommit(t, log, runtime.Commit{Tick: 50, Checkpoint: checkpoint(50, 5)})
	if got := checkpointTicks(t, pool); !slices.Equal(got, []int64{30, 40, 50}) {
		t.Fatalf("checkpoint rows at ticks %v, want [30 40 50]", got)
	}
}

func TestWorldLogRejectsOversizedCheckpoint(t *testing.T) {
	log := openLog(t, testPool(t))
	for _, tick := range []contracts.Tick{0, 10} {
		cp := checkpoint(tick, 0)
		cp.State = bytes.Repeat([]byte("x"), int(tick)+1)
		mustCommit(t, log, runtime.Commit{Tick: tick, Checkpoint: cp})
	}
	// A size filter on the query would silently select the older row.
	ctx := t.Context()
	if cp, ok, err := store.LatestCheckpointWithLimit(log, ctx, 10); ok || cp.State != nil || err == nil ||
		!strings.Contains(err.Error(), "tick 10") || !strings.Contains(err.Error(), "checkpoint too large") {
		t.Fatalf("wanted a size error for the newest row, got tick %d, found %t, error %v", cp.Tick, ok, err)
	}
	if cp, ok, err := store.LatestCheckpointWithLimit(log, ctx, 11); err != nil || !ok || cp.Tick != 10 || string(cp.State) != "xxxxxxxxxxx" {
		t.Fatalf("checkpoint exactly at the limit: %+v, found %t, error %v", cp, ok, err)
	}
}

// PostgreSQL keeps opaque bytes. Restore must reject the row version
// before trying to decode its state or appending to the world history.
func TestWorldLogRefusesCheckpoint14(t *testing.T) {
	pool := testPool(t)
	ctx := t.Context()
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	id := data.Manifest.WorldID
	old := []byte(`{"version":14}`)
	if _, err := pool.Exec(ctx, `INSERT INTO checkpoints (world_id,tick,event_cursor,format_version,state)
		VALUES ($1,0,0,14,$2)`, id, old); err != nil {
		t.Fatal(err)
	}
	log, err := store.OpenWorldLog(ctx, pool, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Restore(ctx, runtime.Config{}, data, runtime.ProductionSystems(), log); err == nil ||
		!strings.Contains(err.Error(), "row format 14") || !strings.Contains(err.Error(), "format 15") {
		t.Fatalf("want refusal naming the stored and required formats, got %v", err)
	}
	cp, ok, err := log.LatestCheckpoint(ctx, id)
	if err != nil || !ok || cp.Tick != 0 || cp.EventCursor != 0 || cp.Format != 14 || !bytes.Equal(cp.State, old) || log.Cursor(id) != 0 {
		t.Fatalf("refused restore changed the store, checkpoint %+v, found %t, error %v", cp, ok, err)
	}
}

// A commit fills the columns beside the JSON: the event's type, correlation
// and times; the command row's world (the commit's), creature, status and
// ticks (the commit's tick); and the checkpoint's format.
func TestWorldLogFillsColumns(t *testing.T) {
	pool := testPool(t)
	log := openLog(t, pool)
	ev := events(1, 2, 7)
	corr := contracts.CorrelationID("cmd_worldlog0001")
	ev[1].CorrelationID = &corr
	admitted := row("cmd_worldlog0001", contracts.ActionStatusAccepted, 2)
	admitted.Command.WorldID = "wld_elsewhere" // stored under the commit's world
	cp := checkpoint(7, 2)
	cp.Format = 99 // the store persists the runtime's Format (pre-flight M10)
	mustCommit(t, log, runtime.Commit{Tick: 7, Events: ev, Commands: []runtime.CommandRow{admitted}, Checkpoint: cp})

	rows, err := pool.Query(t.Context(), `SELECT seq, tick, sim_millis, wall_time, event_type, correlation_id FROM world_events WHERE world_id = $1 ORDER BY seq`, testWorld)
	if err != nil {
		t.Fatal(err)
	}
	type eventCols struct {
		Seq, Tick, Sim int64
		Wall           time.Time
		Type           string
		Corr           *string
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[eventCols])
	if err != nil {
		t.Fatal(err)
	}
	wall := time.UnixMilli(1_796_637_600_000)
	if len(got) != 2 || got[0].Seq != 1 || got[0].Tick != 7 || got[0].Sim != 700 || !got[0].Wall.Equal(wall) || got[0].Type != "simulation_state_changed" ||
		got[0].Corr != nil || got[1].Corr == nil || *got[1].Corr != string(corr) {
		t.Fatalf("event columns %+v", got)
	}

	assertCommandColumns(t, pool, "cmd_worldlog0001", testWorld, "accepted", 7, 7, ptr[int64](2))
	update := row("cmd_worldlog0001", contracts.ActionStatusRunning, 0)
	mustCommit(t, log, runtime.Commit{Tick: 9, Events: events(3, 3, 9), Commands: []runtime.CommandRow{update}})
	assertCommandColumns(t, pool, "cmd_worldlog0001", testWorld, "running", 7, 9, ptr[int64](2))
	// An update row for a command the log does not hold is stored as given,
	// with no first seq.
	orphan := row("cmd_worldlog0002", contracts.ActionStatusCompleted, 0)
	mustCommit(t, log, runtime.Commit{Tick: 11, Events: events(4, 4, 11), Commands: []runtime.CommandRow{orphan}})
	assertCommandColumns(t, pool, "cmd_worldlog0002", testWorld, "completed", 11, 11, nil)

	var format int
	if err := pool.QueryRow(t.Context(), `SELECT format_version FROM checkpoints WHERE world_id = $1 AND tick = 7`, testWorld).Scan(&format); err != nil || format != 99 {
		t.Fatalf("format_version %d: %v", format, err)
	}
}

// Review focus 1 (D3): COMMIT lands but its acknowledgement is lost. The log
// keeps its cursor, refuses the same seqs and the next ones (the database's
// max(seq) is ahead of it), and a reopened log holds the commit, so the
// restart replays it.
func TestWorldLogAckLostIsRecovered(t *testing.T) {
	pool := testPool(t)
	log := openLog(t, pool)
	lost := errors.New("injected: acknowledgement lost")
	store.SetCommitHooks(log, nil, func() error { return lost })
	err := log.Commit(t.Context(), runtime.Commit{WorldID: testWorld, Tick: 0, Events: events(1, 2, 0),
		Commands: []runtime.CommandRow{row("cmd_worldlog0001", contracts.ActionStatusAccepted, 1)}, Checkpoint: checkpoint(0, 2)})
	if !errors.Is(err, lost) {
		t.Fatalf("commit with a lost acknowledgement: %v", err)
	}
	store.SetCommitHooks(log, nil, nil)
	if c := log.Cursor(testWorld); c != 0 {
		t.Fatalf("cursor %d after a commit reported failed, want 0", c)
	}
	for _, retry := range []runtime.Commit{
		{WorldID: testWorld, Tick: 0, Events: events(1, 2, 0)}, // the same seqs again
		{WorldID: testWorld, Tick: 1, Events: events(1, 1, 1)}, // the cursor's next seq
	} {
		if err := log.Commit(t.Context(), retry); !errors.Is(err, runtime.ErrNotNextSeq) {
			t.Fatalf("a log behind the database accepted seq %d: %v", retry.Events[0].Seq, err)
		}
	}

	again := openLog(t, pool)
	if c := again.Cursor(testWorld); c != 2 {
		t.Fatalf("reopened cursor %d, want 2", c)
	}
	if r, ok, err := again.Command(t.Context(), "cmd_worldlog0001"); err != nil || !ok || r.FirstSeq != 1 {
		t.Fatalf("reopened row %+v (%v): %v", r, ok, err)
	}
	if cp, ok, err := again.LatestCheckpoint(t.Context(), testWorld); err != nil || !ok || cp.Tick != 0 || cp.EventCursor != 2 {
		t.Fatalf("reopened checkpoint %+v (%v): %v", cp, ok, err)
	}
	mustCommit(t, again, runtime.Commit{Tick: 1, Events: events(3, 3, 1)})
}

// A transaction that fails before COMMIT rolls back: nothing is stored, the
// cursor stays, and the same commit then lands.
func TestWorldLogFailedTransactionStoresNothing(t *testing.T) {
	pool := testPool(t)
	log := openLog(t, pool)
	mustCommit(t, log, runtime.Commit{Tick: 0, Events: events(1, 1, 0), Checkpoint: checkpoint(0, 1)})
	crash := errors.New("injected: connection lost before COMMIT")
	store.SetCommitHooks(log, func() error { return crash }, nil)
	c := runtime.Commit{WorldID: testWorld, Tick: 10, Events: events(2, 3, 10),
		Commands: []runtime.CommandRow{row("cmd_worldlog0001", contracts.ActionStatusAccepted, 2)}, Checkpoint: checkpoint(10, 3)}
	if err := log.Commit(t.Context(), c); !errors.Is(err, crash) {
		t.Fatalf("commit with a failing transaction: %v", err)
	}
	store.SetCommitHooks(log, nil, nil)
	for _, l := range []*store.WorldLog{log, openLog(t, pool)} {
		if got := l.Cursor(testWorld); got != 1 {
			t.Fatalf("cursor %d after a rolled-back commit, want 1", got)
		}
		if _, ok, err := l.Command(t.Context(), "cmd_worldlog0001"); ok || err != nil {
			t.Fatalf("a rolled-back commit stored its row (%v)", err)
		}
		if cp, _, err := l.LatestCheckpoint(t.Context(), testWorld); err != nil || cp.Tick != 0 {
			t.Fatalf("latest checkpoint %+v after a rolled-back commit: %v", cp, err)
		}
	}
	if got := checkpointTicks(t, pool); !slices.Equal(got, []int64{0}) {
		t.Fatalf("checkpoint rows %v", got)
	}
	mustCommit(t, log, c)
}

// A WorldLog holds one world: it refuses a commit for another, and an event
// naming another; neither writes anything.
func TestWorldLogRefusesAnotherWorld(t *testing.T) {
	pool := testPool(t)
	log := openLog(t, pool)
	foreign := events(1, 1, 1)
	foreign[0].WorldID = "wld_another"
	for _, c := range []runtime.Commit{
		{WorldID: "wld_another", Tick: 1, Events: events(1, 1, 1)},
		{WorldID: testWorld, Tick: 1, Events: foreign},
	} {
		if err := log.Commit(t.Context(), c); err == nil {
			t.Fatalf("commit %+v accepted", c)
		}
	}
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM world_events`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d events stored: %v", n, err)
	}
	mustCommit(t, log, runtime.Commit{Tick: 1, Events: events(1, 1, 1)})
}

// Another world's command row is never overwritten: command IDs are global
// (pre-flight M11), so a row whose ID another world stored fails the commit.
func TestWorldLogKeepsAnotherWorldsCommand(t *testing.T) {
	pool := testPool(t)
	other, err := store.OpenWorldLog(t.Context(), pool, "wld_other")
	if err != nil {
		t.Fatal(err)
	}
	theirs := row("cmd_worldlog0001", contracts.ActionStatusAccepted, 1)
	otherEvents := events(1, 1, 1)
	otherEvents[0].WorldID = "wld_other"
	if err := other.Commit(t.Context(), runtime.Commit{WorldID: "wld_other", Tick: 1, Events: otherEvents, Commands: []runtime.CommandRow{theirs}}); err != nil {
		t.Fatal(err)
	}
	log := openLog(t, pool)
	if err := log.Commit(t.Context(), runtime.Commit{WorldID: testWorld, Tick: 1, Events: events(1, 1, 1),
		Commands: []runtime.CommandRow{row("cmd_worldlog0001", contracts.ActionStatusRunning, 0)}}); err == nil {
		t.Fatal("a commit overwrote another world's command row")
	}
	if c := log.Cursor(testWorld); c != 0 {
		t.Fatalf("cursor %d after a refused commit", c)
	}
	assertCommandColumns(t, pool, "cmd_worldlog0001", "wld_other", "accepted", 1, 1, ptr[int64](1))
}

// BenchmarkWorldLogCommand measures the D7 read SubmitAction makes under the
// runtime lock for every new admission (Task 5 review, Minor 3): a miss (the
// common case, a new command) and a hit, on a table of 10,000 command rows.
func BenchmarkWorldLogCommand(b *testing.B) {
	pool := storetest.Pool(b)
	log, err := store.OpenWorldLog(b.Context(), pool, testWorld)
	if err != nil {
		b.Fatal(err)
	}
	const n = 10_000
	for i := range n {
		seq := contracts.EventSeq(i + 1)
		r := row(contracts.CommandID(fmt.Sprintf("cmd_bench%06d", i)), contracts.ActionStatusCompleted, seq)
		if err := log.Commit(b.Context(), runtime.Commit{WorldID: testWorld, Tick: contracts.Tick(i), Events: events(seq, seq, contracts.Tick(i)), Commands: []runtime.CommandRow{r}}); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := pool.Exec(b.Context(), `ANALYZE commands`); err != nil {
		b.Fatal(err)
	}
	for _, c := range []struct {
		name string
		id   contracts.CommandID
		want bool
	}{{"miss", "cmd_benchnew", false}, {"hit", "cmd_bench005000", true}} {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				if _, ok, err := log.Command(b.Context(), c.id); err != nil || ok != c.want {
					b.Fatalf("Command(%s): %v, %v", c.id, ok, err)
				}
			}
		})
	}
}

// BenchmarkWorldLogCommit measures one commit's latency (one transaction):
// an event tick with one event and one command row, and a checkpoint-only
// tick with a 1 MiB state. After reads a 1,000-event page.
func BenchmarkWorldLogCommit(b *testing.B) {
	state := bytes.Repeat([]byte("x"), 1<<20)
	b.Run("events", func(b *testing.B) {
		log, err := store.OpenWorldLog(b.Context(), storetest.Pool(b), testWorld)
		if err != nil {
			b.Fatal(err)
		}
		i := 0
		for b.Loop() {
			seq := contracts.EventSeq(i + 1)
			r := row(contracts.CommandID(fmt.Sprintf("cmd_bench%06d", i)), contracts.ActionStatusAccepted, seq)
			if err := log.Commit(b.Context(), runtime.Commit{WorldID: testWorld, Tick: contracts.Tick(i), Events: events(seq, seq, contracts.Tick(i)), Commands: []runtime.CommandRow{r}}); err != nil {
				b.Fatal(err)
			}
			i++
		}
	})
	b.Run("checkpoint", func(b *testing.B) {
		log, err := store.OpenWorldLog(b.Context(), storetest.Pool(b), testWorld)
		if err != nil {
			b.Fatal(err)
		}
		i := 0
		for b.Loop() {
			cp := &runtime.Checkpoint{Tick: contracts.Tick(10 * i), Format: world.CheckpointVersion, State: state}
			if err := log.Commit(b.Context(), runtime.Commit{WorldID: testWorld, Tick: cp.Tick, Checkpoint: cp}); err != nil {
				b.Fatal(err)
			}
			i++
		}
	})
	b.Run("after1000", func(b *testing.B) {
		log, err := store.OpenWorldLog(b.Context(), storetest.Pool(b), testWorld)
		if err != nil {
			b.Fatal(err)
		}
		if err := log.Commit(b.Context(), runtime.Commit{WorldID: testWorld, Tick: 1, Events: events(1, 1000, 1)}); err != nil {
			b.Fatal(err)
		}
		for b.Loop() {
			if got, _, err := log.After(b.Context(), testWorld, 0, 1000); err != nil || len(got) != 1000 {
				b.Fatalf("After: %d events, %v", len(got), err)
			}
		}
	})
}

func openLog(t *testing.T, pool *pgxpool.Pool) *store.WorldLog {
	t.Helper()
	log, err := store.OpenWorldLog(t.Context(), pool, testWorld)
	if err != nil {
		t.Fatal(err)
	}
	return log
}

func mustCommit(t *testing.T, log runtime.EventLog, c runtime.Commit) {
	t.Helper()
	c.WorldID = testWorld
	if err := log.Commit(t.Context(), c); err != nil {
		t.Fatalf("commit at tick %d: %v", c.Tick, err)
	}
}

func events(from, to contracts.EventSeq, tick contracts.Tick) []contracts.WorldEvent {
	var out []contracts.WorldEvent
	for seq := from; seq <= to; seq++ {
		out = append(out, contracts.WorldEvent{Seq: seq, WorldID: testWorld, Tick: tick, SimMillis: contracts.SimMillis(tick) * 100,
			WallUnixMillis: 1_796_637_600_000, SubjectIDs: []contracts.EntityID{}, Payload: contracts.WorldEventPayload{
				SimulationStateChangedEvent: &contracts.SimulationStateChangedEvent{State: contracts.SimulationStateRunning, Reason: fmt.Sprintf("worldlog %d", seq)}}})
	}
	return out
}

// row is id's command row with status, admitted at firstSeq (0: an update).
func row(id contracts.CommandID, status contracts.ActionStatus, firstSeq contracts.EventSeq) runtime.CommandRow {
	cmd := contracts.ActionCommand{CommandID: id, WorldID: testWorld, CreatureID: "ent_000001", Issuer: contracts.CommandIssuerTestScript,
		ExpiresAtTick: 10, IssuedAtUnixMillis: 1_796_637_600_000, Action: contracts.ActionParams{DigParams: &contracts.DigParams{Cell: contracts.BlockPos{X: 1, Y: 2, Z: 3}}}}
	out := contracts.ActionOutcome{CommandID: id, WorldID: testWorld, CreatureID: "ent_000001", Kind: contracts.ActionKindDig,
		Status: status, AppliedTick: 0, EventSeqs: []contracts.EventSeq{}}
	if status == contracts.ActionStatusRunning || status == contracts.ActionStatusCompleted {
		started := contracts.Tick(1)
		out.StartedTick = &started
	}
	if status == contracts.ActionStatusCompleted {
		ended := contracts.Tick(2)
		out.EndedTick = &ended
	}
	return runtime.CommandRow{Command: cmd, Outcome: out, FirstSeq: firstSeq}
}

func checkpoint(tick contracts.Tick, cursor contracts.EventCursor) *runtime.Checkpoint {
	return &runtime.Checkpoint{Tick: tick, EventCursor: cursor, Format: world.CheckpointVersion, State: fmt.Appendf(nil, `{"worldlog":%d}`, tick)}
}

func checkpointTicks(t *testing.T, pool *pgxpool.Pool) []int64 {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT tick FROM checkpoints WHERE world_id = $1 ORDER BY tick`, testWorld)
	if err != nil {
		t.Fatal(err)
	}
	ticks, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	return ticks
}

func assertCommandColumns(t *testing.T, pool *pgxpool.Pool, id contracts.CommandID, world contracts.WorldID, status string, submitted, updated int64, firstSeq *int64) {
	t.Helper()
	var (
		gotWorld, creature, gotStatus string
		gotSubmitted, gotUpdated      int64
		gotFirst                      *int64
	)
	err := pool.QueryRow(context.Background(), `SELECT world_id, creature_id, status, submitted_tick, updated_tick, first_seq FROM commands WHERE command_id = $1`, id).
		Scan(&gotWorld, &creature, &gotStatus, &gotSubmitted, &gotUpdated, &gotFirst)
	if err != nil {
		t.Fatal(err)
	}
	if gotWorld != string(world) || creature != "ent_000001" || gotStatus != status || gotSubmitted != submitted || gotUpdated != updated ||
		(gotFirst == nil) != (firstSeq == nil) || gotFirst != nil && *gotFirst != *firstSeq {
		t.Fatalf("%s columns: world %s, creature %s, status %s, submitted %d, updated %d, first_seq %v; want %s, %s, %d, %d, %v",
			id, gotWorld, creature, gotStatus, gotSubmitted, gotUpdated, gotFirst, world, status, submitted, updated, firstSeq)
	}
}

func ptr[T any](v T) *T { return &v }

func TestLostWriterSessionCannotCommit(t *testing.T) {
	ctx := t.Context()
	pool := testPool(t)
	// Advisory locks span schemas, so give both writers the test schema's random suffix.
	schema := pool.Config().ConnConfig.RuntimeParams["search_path"]
	worldID := contracts.WorldID("wld_writerloss" + strings.TrimPrefix(schema, "t_"))
	lock, err := store.AcquireWriter(ctx, pool, string(worldID))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release(context.Background())
	log, err := lock.OpenWorldLog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := store.DropWriterConnection(lock)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WaitSessionGone(ctx, pool, pid); err != nil {
		t.Fatalf("waiting for writer session %d to exit: %v", pid, err)
	}
	replacement, err := store.AcquireWriter(ctx, pool, string(worldID))
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Release(context.Background())

	// Same cursor, checkpoint-only tick. A max(seq) check cannot fence this write.
	c := runtime.Commit{WorldID: worldID, Tick: 10, Checkpoint: checkpoint(10, 0)}
	if err := log.Commit(ctx, c); err == nil {
		t.Fatal("the old runtime committed after losing the writer session")
	}
	if _, ok, err := log.LatestCheckpoint(ctx, worldID); err != nil || ok {
		t.Fatalf("checkpoint after failed commit: present=%v, err=%v", ok, err)
	}
	next, err := replacement.OpenWorldLog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := next.Commit(ctx, c); err != nil {
		t.Fatalf("replacement writer could not commit: %v", err)
	}
}
