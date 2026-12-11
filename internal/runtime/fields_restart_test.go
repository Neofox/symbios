package runtime_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Compare the field stores and derived geometry independently of the
// seq-stamped block revisions and command book.
func compareFields(t *testing.T, a, b *runtime.Runtime) {
	t.Helper()
	want, got := runtime.StormState(a), runtime.StormState(b)
	if err := got.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	if want.WaterBudget() != got.WaterBudget() || !reflect.DeepEqual(want.Entities(), got.Entities()) {
		t.Fatalf("tick %d: balances or inventory diverged", got.Tick)
	}
	for _, site := range []world.Cell{{X: 10, Y: 1, Z: 10}, {X: 8, Y: 2, Z: 8}} {
		x, ok := want.FieldAt(site)
		y, found := got.FieldAt(site)
		if !ok || !found || !x.HasSoil || x != y {
			t.Fatalf("tick %d: site %v %+v vs %+v", got.Tick, site, x, y)
		}
	}
	x, ok := want.RootAt("ent_000010")
	y, found := got.RootAt("ent_000010")
	if !ok || !found || x != y {
		t.Fatalf("tick %d: roots %+v vs %+v", got.Tick, x, y)
	}
}

type stormLogProbe struct {
	runtime.EventLog
	format int
	writes int
	fail   error
}

func (p *stormLogProbe) LatestCheckpoint(ctx context.Context, id contracts.WorldID) (runtime.Checkpoint, bool, error) {
	cp, ok, err := p.EventLog.LatestCheckpoint(ctx, id)
	if p.format != 0 {
		cp.Format = p.format
	}
	return cp, ok, err
}

func (p *stormLogProbe) Commit(ctx context.Context, c runtime.Commit) error {
	p.writes++
	if p.fail != nil {
		return p.fail
	}
	return p.EventLog.Commit(ctx, c)
}

func TestW3StormRestart(t *testing.T) {
	data := runtime.StormWorld(t)
	cfg := runtime.StagedConfig()
	cfg.Logger = slog.New(slog.DiscardHandler)
	cfg.CheckpointEveryTicks = 429
	const checkpoint contracts.Tick = 14 * 429
	const resume = checkpoint + 4 // next water tick settles the queued withdrawals
	const failAt = 20 * 429       // weather, soil, water and checkpoint coincide
	advance := func(t *testing.T, log runtime.EventLog, until contracts.Tick) *runtime.Runtime {
		t.Helper()
		r := startStorm(t, data, cfg, log)
		for tick := contracts.Tick(1); tick <= until; tick++ {
			if err := r.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
			if tick == checkpoint {
				cmd := runtime.StagedCommands()[0]
				cmd.Action.DigParams.Cell = contracts.BlockPos{X: 6, Y: 2, Z: 4}
				cmd.ObservedTick, cmd.ExpiresAtTick = tick, tick+30
				if out := submit(t, r, cmd); out.Status != contracts.ActionStatusAccepted {
					t.Fatal(out)
				}
			}
		}
		return r
	}
	crashStorm(t, "", func(log runtime.EventLog) {
		advance(t, log, resume+2)
	}, func(t *testing.T, log runtime.EventLog) {
		cp := latestOf(t, log)
		var saved struct {
			Weather struct {
				Regions []struct {
					RainRemainder int64 `json:"rainRemainder"`
				} `json:"regions"`
			} `json:"weather"`
			Fields struct {
				Withdrawals []jsontext.Value `json:"withdrawals"`
			} `json:"fields"`
		}
		if err := json.Unmarshal(cp.State, &saved); err != nil {
			t.Fatal(err)
		}
		var fraction int64
		for _, region := range saved.Weather.Regions {
			fraction = max(fraction, region.RainRemainder)
		}
		before := allEvents(t, log)
		if cp.Tick != checkpoint || fraction <= 0 || fraction >= 3600000 || len(saved.Fields.Withdrawals) == 0 {
			t.Fatalf("checkpoint %d: fraction %d, queued withdrawals %d", cp.Tick, fraction, len(saved.Fields.Withdrawals))
		}
		at := len(before)
		if at <= int(cp.EventCursor) || before[at-1].Tick != resume || before[at-1].Payload.BlocksChangedEvent == nil {
			t.Fatalf("missing durable flow at %d after checkpoint cursor %d", resume, cp.EventCursor)
		}
		probe := &stormLogProbe{EventLog: log}
		for _, tc := range []struct {
			format  int
			data    runtime.WorldData
			systems []world.System
			want    string
		}{
			{9, data, runtime.ProductionSystems(), "row format 9"},
			{0, data, []world.System{world.WeatherSystem{}, world.RainSystem{}, world.LiquidSystem{}}, "soil"},
			{0, runtime.StagedIsland(t), runtime.ProductionSystems(), "original bundle"},
		} {
			probe.format = tc.format
			_, err := runtime.Restore(t.Context(), cfg, tc.data, tc.systems, probe)
			if err == nil || !strings.Contains(err.Error(), tc.want) || probe.writes != 0 {
				t.Fatalf("restore without %s: %v, writes %d", tc.want, err, probe.writes)
			}
		}
		recovered, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), probe)
		if err != nil {
			t.Fatal(err)
		}
		controlLog := runtime.NewMemoryEventLog()
		control := advance(t, controlLog, resume)
		h := runtime.StateHash(t, control)
		if runtime.StateHash(t, recovered) != h || probe.writes != 0 || recovered.Snapshot().EventCursor != contracts.EventCursor(at) {
			t.Fatalf("replay diverged at tick %d", resume)
		}
		compareFields(t, control, recovered)
		opening := runtime.StormState(control).WaterBudget()
		if err := recovered.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		for tick := resume + 1; tick < failAt; tick++ {
			for _, r := range []*runtime.Runtime{control, recovered} {
				if err := r.Tick(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			runtime.CheckStormTick(t, tick, control, recovered)
			if control.Snapshot().EventCursor+1 != recovered.Snapshot().EventCursor {
				t.Fatalf("wrong cursor shift at %d", tick)
			}
			if tick%5 == 0 || tick%429 == 0 || tick == failAt-1 {
				compareFields(t, control, recovered)
			}
		}
		budget := runtime.StormState(recovered).WaterBudget()
		if budget.AdmittedRainML <= opening.AdmittedRainML || budget.OtherInputsML != 0 || budget.FieldOutML <= opening.FieldOutML {
			t.Fatalf("no storm exchanges: %+v", budget)
		}
		if out, ok := recovered.Outcome(runtime.StagedDigID()); !ok || out.Status != contracts.ActionStatusCompleted ||
			!slices.Contains(recovered.Snapshot().Entities[0].Inventory.Items, contracts.ItemStack{ItemType: "block.stone", Quantity: 1}) {
			t.Fatalf("missing post-restart dig yield: %+v", out)
		}
		later := checkStormHistory(t, log, controlLog, at, recovered, resume)
		probe.checkRollback(t, recovered, budget)
		t.Logf("checkpoint %d, fractional rain %d/3600000 mm, %d queued withdrawals, replay to %d hash %s, subsequent rain %d mL, %d events, rollback at %d", cp.Tick, fraction, len(saved.Fields.Withdrawals), resume, h, budget.AdmittedRainML-opening.AdmittedRainML, later, failAt)
	})
}

func (probe *stormLogProbe) checkRollback(t *testing.T, recovered *runtime.Runtime, budget world.WaterBudget) {
	t.Helper()
	cursor := probe.Cursor(parityWorld)
	// Reject the next coincident tick. The full checkpoint comparison
	// includes the world and all four regional RNGs, fields and queues.
	snapshot := func() []byte {
		raw, err := runtime.StormState(recovered).MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	raw, hash, durable := snapshot(), runtime.StateHash(t, recovered), latestOf(t, probe)
	probe.fail = errors.New("injected storm commit failure")
	if err := recovered.Tick(t.Context()); !errors.Is(err, probe.fail) {
		t.Fatalf("failed tick: %v", err)
	}
	if !bytes.Equal(raw, snapshot()) || runtime.StateHash(t, recovered) != hash || runtime.StormState(recovered).WaterBudget() != budget ||
		probe.Cursor(parityWorld) != cursor || !reflect.DeepEqual(durable, latestOf(t, probe)) {
		t.Fatal("failed tick changed state, RNG, balances or durable log")
	}
	if err := recovered.Tick(t.Context()); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("tick after failure: %v", err)
	}
}
