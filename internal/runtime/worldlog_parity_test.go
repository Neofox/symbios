package runtime_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/store"
	"symbios/internal/store/filelog"
	"symbios/internal/store/storetest"
)

const parityWorld contracts.WorldID = "wld_island"

// TestWorldLogParityWithFile runs the staged dig and build on the island once
// on a Postgres WorldLog and once on a file log (W1 Task 7, pre-flight I4),
// abandons both runs, reopens both stores and compares them: equal events,
// equal admissions and a byte-equal latest checkpoint. Only world_started's
// epoch differs, since each run draws its own. Values are compared by
// their contract JSON, the form both stores keep (Task 6 review, Minor 5).
// Each reopened store is then restored; both restorations reach the same
// hash. Stopping at tick 63 leaves a tail after the tick-60 checkpoint (the
// build's admission), so its restore replays the Postgres-decoded events;
// stopping at 300 runs the scenario to its end.
func TestWorldLogParityWithFile(t *testing.T) {
	for _, stop := range []contracts.Tick{63, 300} {
		t.Run(fmt.Sprintf("stop%d", stop), func(t *testing.T) {
			pool := storetest.Pool(t)
			dir := t.TempDir()
			cfg := runtime.StagedConfig()
			cfg.CheckpointEveryTicks = 10
			data := runtime.StagedIsland(t)

			pg := openWorldLog(t, pool)
			hashPG := runStaged(t, cfg, data, pg, stop)
			fl := openFileLog(t, dir)
			hashFile := runStaged(t, cfg, data, fl, stop)
			if hashPG != hashFile {
				t.Fatalf("the runs end on different hashes: Postgres %s, file %s", hashPG, hashFile)
			}
			// Abandon both runs: stop calling them and close the file log.
			if err := fl.Close(); err != nil {
				t.Fatal(err)
			}

			pg = openWorldLog(t, pool)
			fl = openFileLog(t, dir)
			if a, b := pg.Cursor(parityWorld), fl.Cursor(parityWorld); a != b || a == 0 {
				t.Fatalf("cursors: Postgres %d, file %d", a, b)
			}
			pgEvents, fileEvents := allEvents(t, pg), allEvents(t, fl)
			if len(pgEvents) != int(pg.Cursor(parityWorld)) {
				t.Fatalf("Postgres holds %d events under cursor %d", len(pgEvents), pg.Cursor(parityWorld))
			}
			// Each run starts a new random epoch; nothing else may differ.
			sameJSON(t, "events", withoutEpochs(pgEvents), withoutEpochs(fileEvents))

			pgAdm, fileAdm := admissionsOf(t, pg), admissionsOf(t, fl)
			if len(pgAdm) != 2 {
				t.Fatalf("Postgres admissions %d, want the dig and the build", len(pgAdm))
			}
			if len(pgAdm) != len(fileAdm) {
				t.Fatalf("admissions: Postgres %d, file %d", len(pgAdm), len(fileAdm))
			}
			for i := range pgAdm {
				if pgAdm[i].FirstSeq != fileAdm[i].FirstSeq {
					t.Fatalf("admission %d first seq: Postgres %d, file %d", i, pgAdm[i].FirstSeq, fileAdm[i].FirstSeq)
				}
				sameJSON(t, "admitted command", []contracts.ActionCommand{pgAdm[i].Command}, []contracts.ActionCommand{fileAdm[i].Command})
				sameJSON(t, "admission outcome", []contracts.ActionOutcome{pgAdm[i].Outcome}, []contracts.ActionOutcome{fileAdm[i].Outcome})
			}

			pgCP, fileCP := latestOf(t, pg), latestOf(t, fl)
			if want := stop / 10 * 10; pgCP.Tick != want {
				t.Fatalf("Postgres latest checkpoint at tick %d, want %d", pgCP.Tick, want)
			}
			if pgCP.Tick != fileCP.Tick || pgCP.EventCursor != fileCP.EventCursor || pgCP.Format != fileCP.Format || !bytes.Equal(pgCP.State, fileCP.State) {
				t.Fatalf("latest checkpoints differ: Postgres tick %d cursor %d format %d (%d bytes), file tick %d cursor %d format %d (%d bytes)",
					pgCP.Tick, pgCP.EventCursor, pgCP.Format, len(pgCP.State), fileCP.Tick, fileCP.EventCursor, fileCP.Format, len(fileCP.State))
			}
			if tail := len(pgEvents) - int(pgCP.EventCursor); stop%10 != 0 && tail == 0 {
				t.Fatalf("stopping at tick %d left no tail after the tick-%d checkpoint", stop, pgCP.Tick)
			}

			restoredPG, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), pg)
			if err != nil {
				t.Fatalf("restore from Postgres: %v", err)
			}
			restoredFile, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), fl)
			if err != nil {
				t.Fatalf("restore from the file log: %v", err)
			}
			if a, b := runtime.StateHash(t, restoredPG), runtime.StateHash(t, restoredFile); a != b {
				t.Fatalf("restored hashes: Postgres %s, file %s", a, b)
			}
			if stop%10 == 0 && runtime.StateHash(t, restoredPG) != hashPG {
				t.Fatalf("restored at the tick-%d checkpoint, the hash differs from the run's", stop)
			}
		})
	}
}

// runStaged starts the staged dig and build on log and ticks it, pumping the
// script after Start and each tick as cmd/runtime does, until tick stop. It
// returns the state hash there.
func runStaged(t *testing.T, cfg runtime.Config, data runtime.WorldData, log runtime.EventLog, stop contracts.Tick) string {
	t.Helper()
	r, err := runtime.New(cfg, data, runtime.ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	script := runtime.NewCommandScript(runtime.StagedCommands())
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	for range stop {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	if stop >= 300 && !script.Done() {
		t.Fatalf("the staged script is not done at tick %d", stop)
	}
	return runtime.StateHash(t, r)
}

func openWorldLog(t *testing.T, pool *pgxpool.Pool) *store.WorldLog {
	t.Helper()
	log, err := store.OpenWorldLog(t.Context(), pool, parityWorld)
	if err != nil {
		t.Fatal(err)
	}
	return log
}

func openFileLog(t *testing.T, dir string) *filelog.Log {
	t.Helper()
	log, err := filelog.Open(dir, parityWorld, filelog.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	return log
}

func allEvents(t *testing.T, log runtime.EventLog) []contracts.WorldEvent {
	t.Helper()
	got, more, err := log.After(t.Context(), parityWorld, 0, 1_000_000)
	if err != nil || more {
		t.Fatalf("After(0): more %v, %v", more, err)
	}
	return got
}

func admissionsOf(t *testing.T, log runtime.EventLog) []runtime.CommandRow {
	t.Helper()
	rows, err := log.Admissions(t.Context(), parityWorld, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func latestOf(t *testing.T, log runtime.EventLog) runtime.Checkpoint {
	t.Helper()
	cp, ok, err := log.LatestCheckpoint(t.Context(), parityWorld)
	if err != nil || !ok {
		t.Fatalf("LatestCheckpoint: %v (%v)", err, ok)
	}
	return cp
}

// withoutEpochs is events with every world_started epoch blanked.
func withoutEpochs(events []contracts.WorldEvent) []contracts.WorldEvent {
	out := make([]contracts.WorldEvent, len(events))
	for i, e := range events {
		if ws := e.Payload.WorldStartedEvent; ws != nil {
			blank := *ws
			blank.Epoch = "ep_parity"
			e.Payload.WorldStartedEvent = &blank
		}
		out[i] = e
	}
	return out
}

// sameJSON compares two lists of contract values by their JSON.
func sameJSON[T contracts.Contract](t *testing.T, what string, pg, file []T) {
	t.Helper()
	if len(pg) != len(file) {
		t.Fatalf("%s: Postgres %d, file %d", what, len(pg), len(file))
	}
	for i := range pg {
		a, err := contracts.Marshal(pg[i])
		if err != nil {
			t.Fatal(err)
		}
		b, err := contracts.Marshal(file[i])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("%s %d differs:\nPostgres %s\nfile     %s", what, i, a, b)
		}
	}
}

// workshopOpener reopens one isolated schema or directory. Release the
// file lock before each restart. A Postgres WorldLog owns no connection.
func workshopOpener(t *testing.T, backend string) func() runtime.EventLog {
	t.Helper()
	if backend == "postgres" {
		pool := storetest.Pool(t)
		return func() runtime.EventLog { return openWorldLog(t, pool) }
	}
	dir := t.TempDir()
	var file *filelog.Log
	return func() runtime.EventLog {
		if file != nil {
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
		}
		file = openFileLog(t, dir)
		return file
	}
}
