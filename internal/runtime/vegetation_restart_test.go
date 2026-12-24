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
	"symbios/internal/world/ckpttest"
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
	bt.W6Climate(t, &m)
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
			state, err := world.RestoreCheckpoint(raw, data.Bundle)
			if err != nil {
				t.Fatal(err)
			}
			population, _, err := state.LabPlantEvidence()
			if err != nil {
				t.Fatal(err)
			}
			var saved struct {
				Lots []struct {
					Count    int64  `json:"count"`
					Released c.Tick `json:"released"`
				} `json:"lots"`
				Harvested int64 `json:"harvestedMass"`
				Decayed   int64 `json:"decomposedMass"`
			}
			if err := json.Unmarshal(population, &saved); err != nil {
				t.Fatal(err)
			}
			if r.Snapshot().Tick == 600 {
				merged := false
				for _, l := range saved.Lots {
					merged = merged || l.Released == 600 && l.Count > 1
				}
				if !merged || saved.Harvested != 6 {
					t.Fatal(saved)
				}
			} else if saved.Decayed == 0 {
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
			{Name: "weather", Version: 3, Cadence: 300},
			{Name: "rain", Version: 3, Cadence: 5},
			{Name: "soil", Version: 6, Cadence: 300},
			{Name: "liquids", Version: 10, Cadence: 5},
			{Name: "vegetation", Version: 5, Cadence: 300},
			{Name: "resources", Version: 1, Cadence: 1},
			{Name: "workshop", Version: 1, Cadence: 1},
			{Name: "animals", Version: 1, Cadence: 1},
			{Name: "minds", Version: 1, Cadence: 1},
			{Name: "needs", Version: 1, Cadence: 60},
			{Name: "finds", Version: 1, Cadence: 600},
			{Name: "actions", Version: 16, Cadence: 1},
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

// The compact production world starts with seven berries and three carried.
// At 700 ms per step, the gather takes three ticks. Replay the final tick
// over the in-flight checkpoint, first within a band and then across one.
func TestW5GatherRestart(t *testing.T) {
	data := runtime.StormWorld(t)
	cfg, log := runtime.StagedConfig(), runtime.NewMemoryEventLog()
	cfg.CheckpointEveryTicks = 2
	r := startStorm(t, data, cfg, log)
	for _, tc := range []struct {
		id                       c.CommandID
		take, remaining, carried int64
		public                   bool
	}{
		{"cmd_pickonce1", 1, 6, 4, false},
		{"cmd_pickrest1", 6, 0, 10, true},
	} {
		prev := r.Snapshot()
		cmd := moveCommand(tc.id)
		cmd.ObservedTick = prev.Tick
		cmd.Action = c.ActionParams{GatherParams: &c.GatherParams{TargetEntityID: new(c.EntityID("ent_000010")), ItemType: new(c.Slug("food.berry")), MaxQuantity: &tc.take}}
		if o := submit(t, r, cmd); o.Status != "accepted" {
			t.Fatal(o)
		}
		advanceGrove(t, r, 3)
		after := r.Snapshot()
		if after.Entities[1].Resource.Quantity != tc.remaining || after.Entities[0].Inventory.Items[0].Quantity != tc.carried {
			t.Fatal(after.Entities)
		}
		if !tc.public && prev.Blocks != after.Blocks || tc.public && (prev.Blocks.Revision >= after.Blocks.Revision || prev.Blocks.Fingerprint == after.Blocks.Fingerprint) {
			t.Fatal("wrong public change", prev.Blocks, after.Blocks)
		}
		replay, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), log)
		if err != nil || runtime.StateHash(t, replay) != runtime.StateHash(t, r) {
			t.Fatal("replay diverged", err)
		}
		fresh := replay.Snapshot()
		if fresh.Blocks != after.Blocks || !reflect.DeepEqual(fresh.Entities, after.Entities) {
			t.Fatal("wrong restored projection")
		}
		if err := replay.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		cursor := log.Cursor(parityWorld)
		if o := submit(t, replay, cmd); !o.Replayed || o.Status != "completed" || log.Cursor(parityWorld) != cursor {
			t.Fatal("duplicate transfer", o)
		}
		r = replay
		advanceGrove(t, r, 1) // Start the next gather on another even tick.
	}
}

// The sixth 700 ms step earns a unit and overshoots by 600 ms.
// Filling the node discards that remainder before the gather opens space.
func TestW5GatherAfterRefill(t *testing.T) {
	data := runtime.StormWorld(t)
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	data.Manifest.ResourceSupplies = append(data.Manifest.ResourceSupplies, c.ResourceSupply{ItemType: "block.log", Renewable: true, DurationMillis: 1250})
	const id = "ent_000099"
	nodes := append(s.Entities(), c.Entity{
		ID: id, Kind: "resource_node", AssetID: "flora.carrot",
		Transform:   c.Transform{Position: c.Vec3{X: 3.75, Y: 1.5, Z: 2.25}},
		Affordances: []c.ActionKind{"gather"},
		Resource:    &c.ResourceNode{ResourceType: "block.log", RegenPerHour: 1000, Quantity: 1, MaxQuantity: 2},
	})
	data, err = runtime.NewLabWorld(data.Manifest, nodes, w, "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	cfg, log := runtime.StagedConfig(), runtime.NewMemoryEventLog()
	cfg.CheckpointEveryTicks = 5
	r := startStorm(t, data, cfg, log)
	advanceGrove(t, r, 4)
	cmd := moveCommand("cmd_fillpick1")
	cmd.ObservedTick = 4
	cmd.Action = c.ActionParams{GatherParams: &c.GatherParams{TargetEntityID: new(c.EntityID(id))}}
	if o := submit(t, r, cmd); o.Status != "accepted" {
		t.Fatal(o)
	}
	advanceGrove(t, r, 2)
	events := slices.DeleteFunc(allEvents(t, log), func(e c.WorldEvent) bool { return e.Tick != 6 })
	if len(events) != 4 {
		t.Fatal(events)
	}
	for i, want := range []c.ResourceChangedEvent{{EntityID: id, ResourceType: "block.log", Delta: 1, QuantityAfter: 2}, {EntityID: id, ResourceType: "block.log", Delta: -1, QuantityAfter: 1}} {
		if got := events[i].Payload.ResourceChangedEvent; got == nil || *got != want || !slices.Equal(events[i].SubjectIDs, []c.EntityID{id}) {
			t.Fatal(got)
		}
	}
	if events[0].CorrelationID != nil || events[0].ActorID != nil {
		t.Fatal("refill attributed to command")
	}
	for _, e := range events[1:] {
		if e.ActorID == nil || *e.ActorID != cmd.CreatureID || e.CorrelationID == nil || *e.CorrelationID != c.CorrelationID(cmd.CommandID) {
			t.Fatal(e)
		}
	}
	if got := events[2].Payload.InventoryChangedEvent; got == nil || *got != (c.InventoryChangedEvent{EntityID: cmd.CreatureID, ItemType: "block.log", Delta: 1, QuantityAfter: 1}) || events[3].Payload.ActionStatusChangedEvent == nil || events[3].Payload.ActionStatusChangedEvent.Status != "completed" {
		t.Fatal(events)
	}
	replay, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), log)
	if err != nil || runtime.StateHash(t, replay) != runtime.StateHash(t, r) {
		t.Fatal("replay diverged", err)
	}
	raw, err := runtime.StormState(replay).MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	var resources []struct {
		Carry *int64 `json:"carry"`
	}
	if err := json.Unmarshal(ckpttest.Read(t, raw)["resourceCarries"], &resources); err != nil || len(resources) != 1 || resources[0].Carry == nil || *resources[0].Carry != 0 {
		t.Fatal("banked carry", err)
	}
	advanceGrove(t, r, 5)
	if runtime.StormState(r).Entity(id).Resource.Quantity != 1 {
		t.Fatal("early credit")
	}
	advanceGrove(t, r, 1)
	if runtime.StormState(r).Entity(id).Resource.Quantity != 2 {
		t.Fatal("missing next credit")
	}
}
