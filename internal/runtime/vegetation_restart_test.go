package runtime_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// A short, manifest-driven trial. One ripe prop, 65 distinct free beds.
// Five unpicked seeds land on four possible neighbours, forcing a merge.
func grove(t *testing.T) runtime.WorldData {
	t.Helper()
	m, entities, err := runtime.LoadLabSeed("../../worlds/island")
	if err != nil {
		t.Fatal(err)
	}
	m.Geology = nil
	m.Blocks = bt.Rules(32, 16, 32)
	m.Placement = c.PlacementBounds{Min: c.BlockPos{X: 1, Y: 1, Z: 1}, Max: c.BlockPos{X: 30, Y: 14, Z: 30}}
	m.Clock.StepMillis, m.Clock.StartTimeOfDay = 1000, 0.5
	m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
	entities[0].Transform.Position = c.Vec3{X: 2.25, Y: 1.5, Z: 2.25}
	sp := &m.Vegetation.Species[0]
	sp.Stages[0].DurationMs, sp.Stages[4].DurationMs, sp.Stages[5].DurationMs = 300000, 600000, 300000
	sp.SeedsPerRelease, sp.Yields[0].Quantity, sp.DispersalRadius, sp.DecayMs = 8, 8, 1, 300000
	sp.Stages[4].Opening = &c.StageOpening{AgeMs: 100000, ConditionPermille: 900, Biomass: 30, NutrientReserve: 10, Products: []c.ItemStack{{ItemType: "seed.carrot", Quantity: 8}}}
	m.Scenery = []c.SceneryKind{{Kind: "scenery.crop", AssetIDs: []c.Slug{"flora.carrot"}, Species: &sp.Slug, Support: "ground"}}
	m.Vegetation.Founders = []c.PlantFounder{}
	m.Vegetation.SeedLots = []c.SeedLot{}
	for i := int64(0); i < 65; i++ {
		m.Vegetation.SeedLots = append(m.Vegetation.SeedLots, c.SeedLot{Species: sp.Slug, Support: c.BlockPos{X: 2 + 3*(i%10), Y: 2, Z: 10 + 3*(i/10)}, Count: 1})
	}
	w := bt.World(m.Blocks, func(_, y, _ int) uint16 {
		if y <= 2 {
			return bt.Grass
		}
		return bt.Air
	}, nil, nil)
	w.Props = []c.StaticProp{{ID: "scn_000001", AssetID: "flora.carrot", X: 3.75, Y: 1.5, Z: 2.25}}
	w.Plants = []c.PublicPlant{{OwnerID: "scn_000001", Support: c.BlockPos{X: 7, Y: 2, Z: 4}, Species: sp.Slug, AssetID: "flora.carrot", Stage: "fruiting", Condition: "healthy", Width: 2, Depth: 2, Height: 2, Products: []c.PlantProduct{{ItemType: "seed.carrot", Fill: "full"}}}}
	bt.Reseal(&w)
	data, err := runtime.NewLabWorld(m, entities[:1], w, "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func advanceGrove(t *testing.T, r *runtime.Runtime, n int) {
	t.Helper()
	for range n {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestW4Restart(t *testing.T) {
	data := grove(t)
	cfg := runtime.StagedConfig()
	// Tick 300 replays from start, 600 and 900 replay the tail after
	// 599. Keep the same event numbering by comparing before Start
	// appends an additional world_started in the new epoch.
	cfg.CheckpointEveryTicks = 599
	run := func(log runtime.EventLog) *runtime.Runtime {
		r := startStorm(t, data, cfg, log)
		advanceGrove(t, r, 1)
		cmd := runtime.StagedCommands()[0]
		cmd.Action = c.ActionParams{GatherParams: &c.GatherParams{SceneryID: new(c.SceneryID("scn_000001")), ItemType: new(c.Slug("seed.carrot")), MaxQuantity: new(int64(3))}}
		script := runtime.NewCommandScript([]c.ActionCommand{cmd})
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		advanceGrove(t, r, 299)
		if err := script.Pump(t.Context(), r); err != nil || !script.Done() || len(script.Stopped()) > 0 {
			t.Fatal(script.Stopped(), err)
		}
		return r
	}
	crashStorm(t, func(log runtime.EventLog) { run(log) }, func(t *testing.T, log runtime.EventLog) {
		controlLog := runtime.NewMemoryEventLog()
		control := run(controlLog)
		recoverRun := func() *runtime.Runtime {
			r, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), log)
			if err != nil {
				t.Fatal(err)
			}
			if runtime.StateHash(t, r) != runtime.StateHash(t, control) {
				t.Fatal("replay hash", r.Snapshot().Tick, control.Snapshot().Tick)
			}
			sameJSON(t, "replay", withoutEpochs(allEvents(t, log)), withoutEpochs(allEvents(t, controlLog)))
			return r
		}
		r := recoverRun()
		if w, err := r.BlockWorld(nil); err != nil || len(w.Plants) != 66 {
			t.Fatal("missing germination", len(w.Plants), err)
		}
		for range 2 {
			advanceGrove(t, r, 300)
			advanceGrove(t, control, 300)
			r = recoverRun()
			raw, err := runtime.StormState(r).MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			var saved struct {
				Plants struct {
					Lots []struct {
						Count    int64  `json:"count"`
						Released c.Tick `json:"released"`
					} `json:"lots"`
					Harvested int64 `json:"harvestedMass"`
					Decayed   int64 `json:"decomposedMass"`
				} `json:"plants"`
			}
			if err := json.Unmarshal(raw, &saved); err != nil {
				t.Fatal(err)
			}
			if r.Snapshot().Tick == 600 {
				merged := false
				for _, l := range saved.Plants.Lots {
					merged = merged || l.Released == 600 && l.Count > 1
				}
				if !merged || saved.Plants.Harvested != 6 {
					t.Fatal(saved.Plants)
				}
			} else if saved.Plants.Decayed == 0 {
				t.Fatal("no decay")
			}
		}
		commands := admissionsOf(t, log)
		if len(commands) != 1 {
			t.Fatal(commands)
		}
		in := runtime.LabInputs{Commands: []c.LabCommand{{SubmitTick: 1, Command: commands[0].Command}}}
		var events []c.WorldEvent
		schedule, err := runtime.RunLabWithInputs(data, 900, cfg.Now, in, func(s *world.State, batch []c.WorldEvent) error {
			events = append(events, batch...)
			if s.Tick == 900 {
				snap := r.Snapshot()
				h, err := s.Hash()
				if err != nil || h != runtime.StateHash(t, r) || snap.Blocks != s.BlockSummary() || snap.EventCursor != s.DurableCursor() || !reflect.DeepEqual(snap.Entities, s.Entities()) || !reflect.DeepEqual(snap.Environment, s.WorldEnvironment()) {
					t.Fatal("lab diverged", err)
				}
			}
			return nil
		})
		want := []world.ScheduleEntry{
			{Name: "weather", Version: 1, Cadence: 300},
			{Name: "rain", Version: 2, Cadence: 5},
			{Name: "soil", Version: 4, Cadence: 300},
			{Name: "liquids", Version: 8, Cadence: 5},
			{Name: "vegetation", Version: 2, Cadence: 300},
			{Name: "resources", Version: 1, Cadence: 1},
			{Name: "actions", Version: 4, Cadence: 1},
		}
		if err != nil || !slices.Equal(schedule, want) {
			t.Fatal(schedule, err)
		}
		sameJSON(t, "private run", withoutEpochs(events), withoutEpochs(allEvents(t, log)))
		if err := r.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		history := allEvents(t, log)
		started := history[len(history)-1].Payload.WorldStartedEvent
		if started == nil || started.Mode != "restored" || started.RestoredFromTick == nil || *started.RestoredFromTick != 900 {
			t.Fatal("missing restored epoch", started)
		}
	})
}

type groveProbe struct {
	runtime.EventLog
	failed []c.WorldEvent
}

var errGrove = errors.New("grove commit failure")

func (p *groveProbe) Commit(ctx context.Context, b runtime.Commit) error {
	if b.Tick == 300 {
		p.failed = b.Events
		return errGrove
	}
	return p.EventLog.Commit(ctx, b)
}

func TestW4RestartFailure(t *testing.T) {
	data := grove(t)
	cfg := runtime.StagedConfig()
	cfg.Logger = slog.New(slog.DiscardHandler)
	cfg.CheckpointEveryTicks = 300
	probe := &groveProbe{EventLog: runtime.NewMemoryEventLog()}
	r := startStorm(t, data, cfg, probe)
	advanceGrove(t, r, 299)
	sub := r.Subscribe(8)
	defer sub.Close()
	drain(t, sub)
	snapshotBefore := r.Snapshot()
	if err := r.Tick(t.Context()); !errors.Is(err, errGrove) {
		t.Fatal(err)
	}
	snapshotAfterFailure := r.Snapshot()
	framesPublished := len(drain(t, sub))
	if snapshotAfterFailure.Blocks != snapshotBefore.Blocks || framesPublished != 0 {
		t.Fatal("uncommitted publication")
	}
	if !reflect.DeepEqual(snapshotBefore, snapshotAfterFailure) || len(probe.failed) != 2 {
		t.Fatal("wrong failed batch", len(probe.failed))
	}
	for i, e := range probe.failed {
		if b := e.Payload.BlocksChangedEvent; b == nil || b.Plants == nil || b.Plants.Part != int64(i) || len(b.Plants.Upserts) != []int{64, 1}[i] {
			t.Fatal("bad part", i)
		}
	}
	if err := probe.EventLog.Commit(t.Context(), runtime.Commit{WorldID: parityWorld, Tick: 300, Events: probe.failed[:1]}); err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), probe); !errors.Is(err, runtime.ErrReplayDiverged) {
		t.Fatal("truncated tail", err)
	}
	// Make the row and state agree on a cursor that points into the batch.
	s := runtime.StormState(r)
	s.SetDurableCursor(probe.Cursor(parityWorld))
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	cp := runtime.Checkpoint{Tick: s.Tick, Format: world.CheckpointVersion, State: raw, EventCursor: s.DurableCursor()}
	if err := probe.EventLog.Commit(t.Context(), runtime.Commit{WorldID: parityWorld, Tick: cp.Tick, Checkpoint: &cp}); err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), probe); err == nil {
		t.Fatal("accepted a checkpoint at a partial batch")
	}
}
