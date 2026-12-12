package runtime_test

import (
	"encoding/json/v2"
	"errors"
	"flag"
	"os"
	"os/exec"
	"slices"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/store"
	"symbios/internal/store/storetest"
)

const pondPulseTick contracts.Tick = 45115

func stormLog(t *testing.T, backend, location string) runtime.EventLog {
	t.Helper()
	if backend == "file" {
		return openFileLog(t, location)
	}
	pool, err := pgxpool.New(t.Context(), location)
	if err != nil {
		t.Fatal("opening the storm test database failed")
	}
	t.Cleanup(pool.Close)
	if _, err := store.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return openWorldLog(t, pool)
}

func startStorm(t *testing.T, data runtime.WorldData, cfg runtime.Config, log runtime.EventLog) *runtime.Runtime {
	t.Helper()
	r, err := runtime.New(cfg, data, runtime.ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return r
}

// crashStorm runs the writer in a subprocess with no deferred close or cleanup.
// Only the child receives the private store address. The parent reopens it.
func crashStorm(t *testing.T, write func(runtime.EventLog), verify func(*testing.T, runtime.EventLog)) {
	t.Helper()
	if args := flag.Args(); len(args) == 2 && args[0] == "storm-writer" {
		write(stormLog(t, args[1], os.Getenv("SYMBIOS_TEST_STORM_STORE")))
		// SIGKILL runs no deferred functions, store Close or test cleanup.
		p, err := os.FindProcess(os.Getpid())
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Kill(); err != nil {
			t.Fatal(err)
		}
		// The kernel can return from Kill before delivering SIGKILL.
		// Keep the writer alive so the parent observes the signal status.
		<-t.Context().Done()
		t.Fatal("storm writer context ended before SIGKILL")
	}

	test := t.Name()
	for _, backend := range []string{"file", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			location := t.TempDir()
			if backend == "postgres" {
				location = storetest.URL(t) // fresh isolated schema; skips without the test URL
			}
			child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+test+"$", "--", "storm-writer", backend)
			child.Env = append(os.Environ(), "SYMBIOS_TEST_STORM_STORE="+location)
			output, err := child.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
				t.Fatalf("storm writer did not exit on SIGKILL: %v\n%s", err, output)
			}

			verify(t, stormLog(t, backend, location))
		})
	}
}

func TestStormRestartParity(t *testing.T) {
	ctx := t.Context()
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	data.Entities = slices.DeleteFunc(data.Entities, func(e contracts.Entity) bool { return e.Kind == contracts.EntityKindCreature })
	cfg := runtime.StagedConfig() // independent processes share the same event wall time
	cfg.CheckpointEveryTicks = 600
	crashStorm(t, func(log runtime.EventLog) {
		r := startStorm(t, data, cfg, log)
		for range pondPulseTick + 2 {
			if err := r.Tick(ctx); err != nil {
				t.Fatal(err)
			}
		}
		// The two event-free ticks after the pulse have no durable commit.
	}, func(t *testing.T, log runtime.EventLog) {
		cp := latestOf(t, log)
		var saved struct {
			Weather struct {
				Regions []struct {
					ID            contracts.WeatherRegion `json:"id"`
					RainRemainder int64                   `json:"rainRemainder"`
				} `json:"regions"`
			} `json:"weather"`
		}
		if err := json.Unmarshal(cp.State, &saved); err != nil {
			t.Fatal(err)
		}
		regions := saved.Weather.Regions
		if cp.Tick != 45000 || len(regions) != 4 || regions[3].ID != contracts.WeatherRegionSoutheast ||
			regions[3].RainRemainder <= 0 || regions[3].RainRemainder >= 3600000 {
			t.Fatalf("expected a fractional southeast mm at tick 45000: tick %d, regions %v", cp.Tick, regions)
		}
		before := allEvents(t, log)
		// Eight settlement events follow the weather boundary. The ninth
		// credits the first southeast millimetre over the pond.
		if len(before) != int(cp.EventCursor)+9 || before[len(before)-1].Tick != pondPulseTick {
			t.Fatalf("expected nine events after cursor %d, got %d total", cp.EventCursor, len(before))
		}
		recovered, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), log)
		if err != nil {
			t.Fatal(err)
		}
		controlLog := runtime.NewMemoryEventLog()
		control := startStorm(t, data, cfg, controlLog)
		for range pondPulseTick {
			if err := control.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		got, want := runtime.StateHash(t, recovered), runtime.StateHash(t, control)
		if got != want {
			t.Fatalf("at resume: recovered hash %s, uninterrupted %s", got, want)
		}
		runtime.CheckStormTick(t, pondPulseTick, control, recovered)
		if err := recovered.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		const endTick = 48000 // crosses later pond pulses and advances each regional RNG
		for tick := pondPulseTick + 1; tick <= endTick; tick++ {
			if err := control.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := recovered.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
			runtime.CheckStormTick(t, tick, control, recovered)
		}

		state := runtime.StormState(recovered)
		if err := state.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		if got, want := state.WaterBudget(), runtime.StormState(control).WaterBudget(); got != want || got.AdmittedRainML == 0 || got.OtherInputsML != 0 {
			t.Fatalf("storm budget %+v, uninterrupted %+v", got, want)
		}
		later := checkStormHistory(t, log, controlLog, len(before), recovered, pondPulseTick)
		t.Logf("SIGKILL at %d, checkpoint %d (SE remainder %d/3600000 mm), replayed %d events to %d, hash %s; parity through %d, %d later events",
			pondPulseTick+2, cp.Tick, regions[3].RainRemainder, len(before)-int(cp.EventCursor), pondPulseTick, got, endTick, later)
	})
}

func checkStormHistory(t *testing.T, log, controlLog runtime.EventLog, at int, recovered *runtime.Runtime, resume contracts.Tick) int {
	t.Helper()
	history, baseline := allEvents(t, log), allEvents(t, controlLog)
	if len(history) != len(baseline)+1 || len(baseline) <= at {
		t.Fatalf("expected further flow and one restored start: %d recovered, %d uninterrupted", len(history), len(baseline))
	}
	event := history[at]
	ws := event.Payload.WorldStartedEvent
	if ws == nil || ws.Mode != contracts.WorldStartModeRestored || ws.Epoch != recovered.Epoch() || ws.Epoch == history[0].Payload.WorldStartedEvent.Epoch ||
		ws.RestoredFromTick == nil || *ws.RestoredFromTick != resume || event.Tick != resume || event.Seq != contracts.EventSeq(at+1) {
		t.Fatalf("incorrect restored start: %+v", event)
	}
	sameJSON(t, "pre-crash history", withoutEpochs(history[:at]), withoutEpochs(baseline[:at]))
	for i := at; i < len(baseline); i++ {
		baseline[i].Seq++ // The restored start consumed the next sequence.
	}
	sameJSON(t, "continued storm", history[at+1:], baseline[at:])
	return len(baseline) - at
}
