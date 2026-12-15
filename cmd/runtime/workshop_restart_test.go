package main

import (
	"reflect"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/runtime"
	"symbios/internal/store"
	"symbios/internal/store/filelog"
	"symbios/internal/store/storetest"
	"symbios/internal/world"
)

// A single soil bed within reach of the opening actor and a finite pool.
// Keep the island's clock, climate, species, actions and two starting stacks.
func workshopGarden(t *testing.T) (runtime.WorldData, []c.ActionCommand) {
	t.Helper()
	m, entities, err := runtime.LoadLabSeed("../../worlds/island")
	if err != nil {
		t.Fatal(err)
	}
	m.Geology = nil
	m.Blocks = bt.Rules(16, 16, 16)
	m.Placement = c.PlacementBounds{Min: c.BlockPos{X: 1, Y: 1, Z: 1}, Max: c.BlockPos{X: 14, Y: 14, Z: 14}}
	m.Vegetation.Founders, m.Vegetation.SeedLots = []c.PlantFounder{}, []c.SeedLot{}
	actor := entities[0]
	actor.Transform.Position = c.Vec3{X: 4.25, Y: 1.5, Z: 3.25}
	bed := c.BlockPos{X: 8, Y: 2, Z: 8}
	pool := c.BlockPos{X: 6, Y: 2, Z: 6}
	fill := func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y > 2:
			return bt.Air
		case y == 2 && x == 6 && z == 6:
			return bt.Water
		case y == 2 && x == 8 && z == 8:
			return bt.Dirt
		default:
			return bt.Stone
		}
	}
	terrain := bt.World(m.Blocks, fill, bt.ContactWet(m.Blocks, fill), []c.WaterBody{{
		ID: "wb_pool", Kind: "pool", Anchor: pool, LevelMm: 1376, VolumeLiters: new(int64(94)), Falls: []c.WaterFall{},
	}})
	data, err := runtime.NewLabWorld(m, []c.Entity{actor}, terrain, "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	command := func(id c.CommandID, p c.ActionParams) c.ActionCommand {
		return c.ActionCommand{WorldID: m.WorldID, CreatureID: actor.ID, Issuer: "test_script", IssuedAtUnixMillis: restartWallMilli, CommandID: id, Action: p}
	}
	return data, []c.ActionCommand{
		command("cmd_gardendraw", c.ActionParams{GatherParams: &c.GatherParams{Source: &c.WaterSource{BodyID: "wb_pool", Cell: pool}}}),
		command("cmd_gardensow", c.ActionParams{PlantParams: &c.PlantParams{ItemType: "seed.carrot", Cell: c.BlockPos{X: 8, Y: 3, Z: 8}}}),
		command("cmd_gardenwater", c.ActionParams{WaterParams: &c.WaterParams{Cell: &bed}}),
		command("cmd_gardensleep", c.ActionParams{SleepParams: &c.SleepParams{MaxDurationMillis: new(int64(60000))}}),
	}
}

func TestW6WorkshopRestart(t *testing.T) {
	data, cmds := workshopGarden(t)
	reference := runtime.NewMemoryEventLog()
	gardenRestart(t, data, cmds, func() runtime.EventLog { return reference }, nil)
	t.Run("file", func(t *testing.T) {
		dir := t.TempDir()
		gardenRestart(t, data, cmds, func() runtime.EventLog {
			log, err := filelog.Open(dir, data.Manifest.WorldID, filelog.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { log.Close() })
			return log
		}, reference)
	})
	t.Run("postgres", func(t *testing.T) {
		pool := storetest.Pool(t)
		gardenRestart(t, data, cmds, func() runtime.EventLog {
			log, err := store.OpenWorldLog(t.Context(), pool, data.Manifest.WorldID)
			if err != nil {
				t.Fatal(err)
			}
			return log
		}, reference)
	})
}

func gardenRestart(t *testing.T, data runtime.WorldData, cmds []c.ActionCommand, open func() runtime.EventLog, reference runtime.EventLog) {
	t.Helper()
	ctx := t.Context()
	cfg := restartConfig()
	cfg.CheckpointEveryTicks = 10
	log := open()
	r, err := runtime.New(cfg, data, runtime.ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	start := func() *runtime.CommandScript {
		if err := r.Start(ctx); err != nil {
			t.Fatal(err)
		}
		script := runtime.NewCommandScript(cmds)
		if err := script.Pump(ctx, r); err != nil {
			t.Fatal(err)
		}
		return script
	}
	script := start()
	// Every cut has a real checkpoint. Pumping the next admission on its
	// tick (40 and 60) also tests replay across that checkpoint's cursor.
	var markers []c.EventSeq
	for _, cut := range []c.Tick{30, 40, 50, 60, 330, 660} {
		for r.Snapshot().Tick < cut {
			if err := r.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			if err := script.Pump(ctx, r); err != nil {
				t.Fatal(err)
			}
			if len(script.Stopped()) != 0 {
				t.Fatal(script.Stopped())
			}
		}
		cp, ok, err := log.LatestCheckpoint(ctx, r.WorldID())
		if err != nil || !ok || cp.Tick != cut {
			t.Fatal("missing checkpoint", cut, cp.Tick, err)
		}
		s, err := world.RestoreCheckpoint(cp.State, data.Bundle)
		if err != nil {
			t.Fatal(err)
		}
		actor := s.Entity(cmds[0].CreatureID)
		water := s.WaterBudget()
		seed := c.LabTraceSelection{Support: *cmds[2].Action.WaterParams.Cell, Species: "flora.carrot", CohortTick: 40}
		if s.HasSeed(seed) != (cut >= 40) || water.DrawnML != 1000 || water.CarriedML+water.IrrigatedML != 1000 ||
			(water.IrrigatedML == 1000) != (cut >= 60) || water.ResidualML != 0 || water.ResidualUL != 0 || actor.Creature.Asleep != (cut == 330) {
			t.Fatalf("tick %d seed %v water %+v asleep %v", cut, s.HasSeed(seed), water, actor.Creature.Asleep)
		}
		if reference == nil || cut == 660 {
			continue
		}
		before := r.Snapshot()
		hash := drainHash(t, r)
		if file, ok := log.(*filelog.Log); ok {
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
		}
		log = open()
		if cut == 60 {
			cfg.CheckpointEveryTicks = 330
		}
		r, err = runtime.Restore(ctx, cfg, data, runtime.ProductionSystems(), log)
		if err != nil {
			t.Fatal(err)
		}
		after := r.Snapshot()
		if drainHash(t, r) != hash || after.Tick != cut || after.Revision != 0 || after.Epoch == before.Epoch || after.EventCursor != before.EventCursor ||
			!reflect.DeepEqual(before.Entities, after.Entities) || log.Cursor(r.WorldID()) != before.EventCursor {
			t.Fatalf("changed on restore at tick %d", cut)
		}
		script = start()
		marker := allEvents(t, log)[before.EventCursor]
		p := marker.Payload.WorldStartedEvent
		if marker.Seq != c.EventSeq(before.EventCursor)+1 || marker.Tick != cut || p == nil || p.Epoch != r.Epoch() || p.Mode != "restored" ||
			p.RestoredFromTick == nil || *p.RestoredFromTick != cut || log.Cursor(r.WorldID()) != before.EventCursor+1 {
			t.Fatal("bad restart marker", marker)
		}
		markers = append(markers, marker.Seq)
		t.Logf("tick %d, checkpoint cursor %d, replayed %d events, seed %t, irrigated %d mL, asleep %t", cut, cp.EventCursor, before.EventCursor-cp.EventCursor, s.HasSeed(seed), water.IrrigatedML, actor.Creature.Asleep)
	}
	if !script.Done() || len(script.Stopped()) != 0 {
		t.Fatal("unfinished garden", script.Stopped())
	}
	for _, cmd := range cmds {
		o, ok := r.Outcome(cmd.CommandID)
		if !ok || o.Status != "completed" {
			t.Fatal(cmd.CommandID, o)
		}
	}
	pack := r.Snapshot().Entities[0].Inventory
	if pack.Capacity != 16 || !reflect.DeepEqual(pack.Items, []c.ItemStack{{ItemType: "food.berry", Quantity: 3}, {ItemType: "seed.carrot", Quantity: 1}}) {
		t.Fatal("garden inventory after waking", pack)
	}
	if reference == nil {
		return
	}
	// A restart inserts a marker, shifting all following sequences. The
	// fixed clock lets us compare the rest of each event, wall time too.
	got, want := allEvents(t, log), allEvents(t, reference)
	if len(got) != len(want)+len(markers) {
		t.Fatal("event count", len(got), len(want), markers)
	}
	offset := 0
	for i, e := range got {
		if offset < len(markers) && markers[offset] == c.EventSeq(i+1) {
			offset++
			continue
		}
		e.Seq -= c.EventSeq(offset)
		if eventJSON(t, coldEpochless(e)) != eventJSON(t, coldEpochless(want[i-offset])) {
			t.Fatalf("event %d diverged", i+1)
		}
	}
	if restBudget(t, log, data, 660) != restBudget(t, reference, data, 660) {
		t.Fatal("different water totals")
	}
}
