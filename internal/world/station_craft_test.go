package world

import (
	"math"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func putWorkshopObject(t testing.TB, s *State, id c.EntityID, item c.Slug, at Cell, turns c.QuarterTurns) {
	t.Helper()
	e, _, why := s.bundle.placementShape(c.PlaceParams{ItemType: item, Cell: posOf(at), Rotation: turns})
	if why != "" {
		t.Fatal(why)
	}
	e.ID = id
	if err := s.Insert(e); err != nil {
		t.Fatal(err)
	}
}

func stationCraftWorld(t *testing.T) *State {
	t.Helper()
	s := workWorldWith(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
		bench := m.Recipes[2]
		catalogExample(m, cat)
		placementCatalog(m, cat)
		bench.ToolItemType = ptr(c.Slug("tool.chisel"))
		m.Recipes[2].Outputs = append(m.Recipes[2].Outputs, stack("block.clay_tile", 2))
		m.Recipes[2].ToolItemType = ptr(c.Slug("tool.chisel"))
		other := m.Recipes[2]
		other.RecipeID = "r.copy"
		m.Recipes = append(m.Recipes, bench, other)
	})
	placeCreature(t, s, "ent_000001", Cell{14, 3, 17})
	placeCreature(t, s, "ent_000002", Cell{15, 3, 17})
	putWorkshopObject(t, s, "ent_bench", "test.bench", Cell{14, 3, 14}, 1)
	putWorkshopObject(t, s, "ent_decor", "test.decor", Cell{17, 3, 14}, 0)
	putWorkshopObject(t, s, "ent_kiln", "test.kiln", Cell{15, 3, 19}, 0)
	setItems(t, s, "ent_000001", stack("block.clay", 1), stack("block.coal", 1), stack("block.log", 1), stack("tool.chisel", 1))
	setItems(t, s, "ent_000002", stack("block.log", 1), stack("tool.chisel", 1))
	bindTestKernel(t, s, productionTestSystems()...)
	return s
}

func stationCommand(s *State, id string, actor, station c.EntityID, recipe c.Slug, collect c.CommandID) c.ActionCommand {
	cmd := workCommand(s, id, craftAction(recipe))
	cmd.CreatureID = actor
	p := cmd.Action.CraftParams
	p.StationEntityID = &station
	if collect != "" {
		p.CollectLoadID = &collect
	} else {
		p.ToolItemType = ptr(c.Slug("tool.chisel"))
	}
	return cmd
}

func TestW6StationCraft(t *testing.T) {
	const first, second = "ent_000001", "ent_000002"
	t.Run("exclusive bench", func(t *testing.T) {
		s := stationCraftWorld(t)
		a := stationCommand(s, "cmd_firstwork", first, "ent_bench", "recipe.station_test", "")
		b := stationCommand(s, "cmd_contest01", second, "ent_bench", "recipe.station_test", "")
		requireOutcome(t, s.SubmitAction(a, &StepOutput{}), "accepted", "")
		requireOutcome(t, s.SubmitAction(b, &StepOutput{}), "rejected", "unknown_target")
		s = roundTrip(t, s)
		step := jobClockStep(t, s)
		step()
		if target := s.Entity(first).Activity.TargetEntityID; target == nil || *target != "ent_bench" {
			t.Fatal("missing work station")
		}
		bad := s.Clone()
		bad.Entity(first).Activity.TargetEntityID = ptr(c.EntityID("ent_decor"))
		rejectTimedSave(t, bad)
		b.CommandID = "cmd_contest02"
		requireOutcome(t, s.SubmitAction(b, &StepOutput{}), "rejected", "unknown_target")
		// A different command by the same actor cannot skip the reservation.
		again := a
		again.CommandID, again.SupersedesCommandID = "cmd_again001", &a.CommandID
		requireOutcome(t, s.SubmitAction(again, &StepOutput{}), "rejected", "unknown_target")
		load := stationCommand(s, "cmd_loadfire", first, "ent_kiln", "r.fire", "")
		load.SupersedesCommandID = &a.CommandID
		requireOutcome(t, s.SubmitAction(load, &StepOutput{}), "accepted", "")
		requireOutcome(t, outcomeOf(t, s, a.CommandID), "cancelled", "superseded")
		b.CommandID = "cmd_contest03"
		requireOutcome(t, s.SubmitAction(b, &StepOutput{}), "accepted", "")
		before := slices.Clone(items(s, first))
		step()
		move := workCommand(s, "cmd_switch01", moveAction(7.25, 1.5, 9.25))
		move.SupersedesCommandID = &load.CommandID
		requireOutcome(t, s.SubmitAction(move, &StepOutput{}), "accepted", "")
		requireOutcome(t, outcomeOf(t, s, load.CommandID), "cancelled", "superseded")
		if s.Entity("ent_kiln").Job != nil || !slices.Equal(items(s, first), before) {
			t.Fatal("paid for interrupted work")
		}
		for range 19 {
			step()
		}
		requireOutcome(t, outcomeOf(t, s, b.CommandID), "completed", "")
		if !slices.Equal(items(s, second), []c.ItemStack{stack("block.plank", 1), stack("tool.chisel", 1)}) {
			t.Fatal(items(s, second))
		}
	})
	t.Run("duplicate reservation corrupts recovery", func(t *testing.T) {
		s := stationCraftWorld(t)
		putWorkshopObject(t, s, "ent_another", "test.bench", Cell{11, 3, 15}, 0)
		a := stationCommand(s, "cmd_work0001", first, "ent_bench", "recipe.station_test", "")
		b := stationCommand(s, "cmd_work0002", second, "ent_another", "recipe.station_test", "")
		requireOutcome(t, s.SubmitAction(a, &StepOutput{}), "accepted", "")
		requireOutcome(t, s.SubmitAction(b, &StepOutput{}), "accepted", "")
		s = roundTrip(t, s)
		s.Commands.mut(b.CommandID).Command.Action.CraftParams.StationEntityID = a.Action.CraftParams.StationEntityID
		rejectTimedSave(t, s)
	})
	t.Run("reused load ID", func(t *testing.T) {
		// A batch outlives its load record after retention. A new load
		// cannot reuse that ID while the batch still waits at a station.
		s := stationCraftWorld(t)
		putWorkshopObject(t, s, "ent_kiln2", "test.kiln", Cell{11, 3, 19}, 0)
		s.Entity("ent_kiln2").Job = &c.StationJob{RecipeID: "r.fire", LoadCommandID: "cmd_reused01", State: c.StationJobStateReady}
		load := stationCommand(s, "cmd_reused01", first, "ent_kiln", "r.fire", "")
		requireOutcome(t, s.SubmitAction(load, &StepOutput{}), "rejected", "invalid_params")
		// No other command may take the ID either: restore would find it
		// in place of the load.
		collect := stationCommand(s, "cmd_reused01", first, "ent_kiln2", "r.fire", "cmd_reused01")
		requireOutcome(t, s.SubmitAction(collect, &StepOutput{}), "rejected", "invalid_params")
		wait := workCommand(s, "cmd_reused01", c.ActionParams{WaitParams: &c.WaitParams{DurationMillis: 1000}})
		wait.CreatureID = first
		requireOutcome(t, s.SubmitAction(wait, &StepOutput{}), "rejected", "invalid_params")
		load.CommandID = "cmd_fresh001"
		requireOutcome(t, s.SubmitAction(load, &StepOutput{}), "accepted", "")
	})
	t.Run("eligibility", func(t *testing.T) {
		s := stationCraftWorld(t)
		actor := s.Entity(first)
		cmd := stationCommand(s, "cmd_check001", first, "ent_bench", "recipe.station_test", "")
		// A rotated 3x2 box ends at x=8.5 m. Its pivot is out of reach.
		actor.Transform.Position.X = 10.5
		actor.Transform.Position.Z = 7.75
		if ms, why := admitCraft(s, actor, cmd); ms != 2000 || why != "" {
			t.Fatal(ms, why)
		}
		actor.Transform.Position.X = math.Nextafter(10.5, 11)
		if ms, why := admitCraft(s, actor, cmd); ms != 0 || why != "unknown_target" {
			t.Fatal(ms, why)
		}
		for _, test := range []struct {
			name string
			edit func(*State, *c.CraftParams)
		}{
			{"missing", func(_ *State, p *c.CraftParams) { p.RecipeID = "r.unknown" }},
			{"decorative mesh", func(_ *State, p *c.CraftParams) { *p.StationEntityID = "ent_decor" }},
			{"wrong station", func(_ *State, p *c.CraftParams) { *p.StationEntityID = "ent_kiln" }},
			{"incomplete", func(s *State, _ *c.CraftParams) { s.Entity("ent_bench").Construction.State = "building" }},
			{"model", func(s *State, _ *c.CraftParams) { s.Entity("ent_bench").AssetID = "test.rock" }},
			{"tool omitted", func(_ *State, p *c.CraftParams) { p.ToolItemType = nil }},
			{"tool missing", func(s *State, _ *c.CraftParams) { setItems(t, s, first, stack("block.log", 1)) }},
			{"tool before full", func(s *State, p *c.CraftParams) {
				setItems(t, s, first, append([]c.ItemStack{stack("block.log", 2)}, fullStacks(15)...)...)
				p.ToolItemType = nil
			}},
			{"no fuel", func(s *State, p *c.CraftParams) {
				p.RecipeID = "r.fire"
				*p.StationEntityID = "ent_kiln"
				setItems(t, s, first, stack("block.clay", 1), stack("tool.chisel", 1))
			}},
			{"capped", func(s *State, _ *c.CraftParams) { s.bundle.manifest.Perception.MaxVisibleEntities = 1 }},
			{"hidden", func(s *State, _ *c.CraftParams) {
				for y := 3; y <= 6; y++ {
					writeCell(s, Cell{15, y, 16}, bt.Stone)
					writeCell(s, Cell{14, y, 16}, bt.Stone)
				}
			}},
		} {
			t.Run(test.name, func(t *testing.T) {
				w := stationCraftWorld(t)
				command := copyCommand(cmd)
				test.edit(w, command.Action.CraftParams)
				e := w.Entity(first)
				if ms, why := admitCraft(w, e, command); ms != 0 || why != "unknown_target" {
					t.Fatal(ms, why)
				}
				requireOutcome(t, w.SubmitAction(command, &StepOutput{}), "rejected", "unknown_target")
			})
		}
	})
	t.Run("stale sight restores and fails on start", func(t *testing.T) {
		s := stationCraftWorld(t)
		cmd := stationCommand(s, "cmd_check002", first, "ent_bench", "recipe.station_test", "")
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		before := slices.Clone(items(s, first))
		for y := 3; y <= 6; y++ {
			writeCell(s, Cell{15, y, 16}, bt.Stone)
			writeCell(s, Cell{14, y, 16}, bt.Stone)
		}
		resumed := roundTrip(t, s)
		out := jobClockStep(t, resumed)()
		requireOutcome(t, outcomeOf(t, resumed, cmd.CommandID), "failed", "unknown_target")
		if len(out.Events) != 1 || len(resumed.actions) != 0 || !slices.Equal(items(resumed, first), before) {
			t.Fatal(out)
		}
	})
	t.Run("load work and collect", func(t *testing.T) {
		s := stationCraftWorld(t)
		step := jobClockStep(t, s)
		load := stationCommand(s, "cmd_load000a", first, "ent_kiln", "r.fire", "")
		requireOutcome(t, s.SubmitAction(load, &StepOutput{}), "accepted", "")
		for range 19 {
			step()
		}
		if len(items(s, first)) != 4 || s.Entity("ent_kiln").Job != nil {
			t.Fatal("early debit")
		}
		resumed := roundTrip(t, s)
		out := step()
		if !reflect.DeepEqual(out, jobClockStep(t, resumed)()) || hash(t, s) != hash(t, resumed) {
			t.Fatal("load replay differs")
		}
		checkCraftEvents(t, s, out, load, load.CommandID, "loaded", change("block.clay", -1, 0), change("block.coal", -1, 0))
		if s.Entity(first).Activity != nil || !slices.Equal(items(s, first), []c.ItemStack{stack("block.log", 1), stack("tool.chisel", 1)}) {
			t.Fatal(items(s, first))
		}
		missingTool := s.Clone()
		missingTool.Commands.mut(load.CommandID).Command.Action.CraftParams.ToolItemType = nil
		rejectTimedSave(t, missingTool)
		var repeat StepOutput
		if o := s.SubmitAction(load, &repeat); !o.Replayed || len(repeat.Events) != 0 {
			t.Fatal(o, repeat)
		}
		station := s.Entity("ent_kiln")
		if station.Job == nil || station.Job.State != "running" || station.Job.LoadedTick != 20 || station.Job.DueTick != 1220 {
			t.Fatal(station.Job)
		}
		early := stationCommand(s, "cmd_pickearly", second, station.ID, "r.fire", load.CommandID)
		requireOutcome(t, s.SubmitAction(early, &StepOutput{}), "rejected", "unknown_target")
		bench := stationCommand(s, "cmd_parallel", second, "ent_bench", "recipe.station_test", "")
		requireOutcome(t, s.SubmitAction(bench, &StepOutput{}), "accepted", "")
		for range 20 {
			step()
		}
		requireOutcome(t, outcomeOf(t, s, bench.CommandID), "completed", "")
		if station.Job.State != "running" {
			t.Fatal(station.Job)
		}
		for s.Tick < 1220 {
			step()
		}
		// The pickup uses a new actor without the fuel, ingredients or chisel.
		setItems(t, s, second, []c.ItemStack{}...)
		// Outlast the load record's retention. Only a ready batch can.
		for s.Tick <= station.Job.LoadedTick+DefaultCommandRetentionTicks {
			step()
		}
		if _, ok := s.Commands.Outcome(load.CommandID); ok {
			t.Fatal("load not pruned")
		}
		s = roundTrip(t, s)
		step = jobClockStep(t, s)
		station = s.Entity("ent_kiln")
		job := *station.Job
		if job.State != "ready" {
			t.Fatal(job)
		}
		wrong := stationCommand(s, "cmd_pickwrong", second, station.ID, "r.copy", load.CommandID)
		requireOutcome(t, s.SubmitAction(wrong, &StepOutput{}), "rejected", "unknown_target")
		unexpectedTool := stationCommand(s, "cmd_picktool", first, station.ID, "r.fire", load.CommandID)
		unexpectedTool.Action.CraftParams.ToolItemType = ptr(c.Slug("tool.chisel"))
		requireOutcome(t, s.SubmitAction(unexpectedTool, &StepOutput{}), "rejected", "unknown_target")
		reload := s.Clone()
		setItems(t, reload, first, stack("block.clay", 1), stack("block.coal", 1), stack("tool.chisel", 1))
		reloadCmd := stationCommand(reload, "cmd_overload", first, station.ID, "r.fire", "")
		requireOutcome(t, reload.SubmitAction(reloadCmd, &StepOutput{}), "rejected", "unknown_target")

		// A partial fit must not release any output.
		setItems(t, s, second, fullStacks(15)...)
		blocked := stationCommand(s, "cmd_pickfull", second, station.ID, "r.fire", load.CommandID)
		requireOutcome(t, s.SubmitAction(blocked, &StepOutput{}), "rejected", "inventory_full")
		setItems(t, s, second, []c.ItemStack{}...)
		blocked.CommandID = "cmd_picklate"
		requireOutcome(t, s.SubmitAction(blocked, &StepOutput{}), "accepted", "")
		for range 9 {
			step()
		}
		setItems(t, s, second, fullStacks(15)...)
		if out := step(); len(out.Events) != 1 || *station.Job != job || !slices.Equal(items(s, second), fullStacks(15)) {
			t.Fatal(out, station.Job)
		}
		requireOutcome(t, outcomeOf(t, s, blocked.CommandID), "failed", "inventory_full")
		setItems(t, s, second, []c.ItemStack{}...)
		pickup := stationCommand(s, "cmd_pick000a", second, station.ID, "r.fire", load.CommandID)
		requireOutcome(t, s.SubmitAction(pickup, &StepOutput{}), "accepted", "")
		competing := stationCommand(s, "cmd_compete1", first, station.ID, "r.fire", load.CommandID)
		requireOutcome(t, s.SubmitAction(competing, &StepOutput{}), "rejected", "unknown_target")
		bad := s.Clone()
		*bad.Commands.mut(pickup.CommandID).Command.Action.CraftParams.CollectLoadID = "cmd_loadnope"
		rejectTimedSave(t, bad)
		for range 9 {
			step()
		}
		if len(items(s, second)) != 0 || *station.Job != job {
			t.Fatal("early pickup")
		}
		interrupted := s.Clone()
		move := workCommand(interrupted, "cmd_cancel01", moveAction(7.75, 1.5, 9.25))
		move.CreatureID, move.SupersedesCommandID = second, &pickup.CommandID
		requireOutcome(t, interrupted.SubmitAction(move, &StepOutput{}), "accepted", "")
		requireOutcome(t, outcomeOf(t, interrupted, pickup.CommandID), "cancelled", "superseded")
		if *interrupted.Entity(station.ID).Job != job || len(items(interrupted, second)) != 0 {
			t.Fatal("interruption changed a paid batch")
		}

		// The final recheck must also reject a replacement of this same recipe.
		swapped := s.Clone()
		replacement := swapped.Entity(station.ID).Job
		replacement.LoadCommandID = "cmd_swapped1"
		failed := jobClockStep(t, swapped)()
		requireOutcome(t, outcomeOf(t, swapped, pickup.CommandID), "failed", "unknown_target")
		if len(failed.Events) != 1 || swapped.Entity(station.ID).Job != replacement || len(items(swapped, second)) != 0 {
			t.Fatal(failed)
		}
		resumed = roundTrip(t, s)
		out = step()
		if !reflect.DeepEqual(out, jobClockStep(t, resumed)()) || hash(t, s) != hash(t, resumed) {
			t.Fatal("collection replay differs")
		}
		checkCraftEvents(t, s, out, pickup, load.CommandID, "collected",
			c.InventoryChangedEvent{EntityID: second, ItemType: "block.brick", Delta: 1, QuantityAfter: 1},
			c.InventoryChangedEvent{EntityID: second, ItemType: "block.clay_tile", Delta: 2, QuantityAfter: 2})
		if o := s.SubmitAction(pickup, &repeat); !o.Replayed || len(repeat.Events) != 0 || station.Job != nil {
			t.Fatal(o, repeat)
		}
		actor := s.Entity(second)
		product := c.Slug("block.brick")
		before := itemCount(actor.Inventory, product)
		if before != 1 || itemCount(actor.Inventory, "block.clay_tile") != 2 {
			t.Fatal(actor.Inventory)
		}
		setItems(t, s, first, stack("block.clay", 1), stack("block.coal", 1), stack("tool.chisel", 1))
		next := stationCommand(s, "cmd_load000b", first, station.ID, "r.fire", "")
		idB := next.CommandID
		requireOutcome(t, s.SubmitAction(next, &StepOutput{}), "accepted", "")
		for range 20 {
			step()
		}
		for _, id := range []string{"cmd_stale001", "cmd_stale002"} {
			stale := stationCommand(s, id, second, station.ID, "r.fire", load.CommandID)
			requireOutcome(t, s.SubmitAction(stale, &StepOutput{}), "rejected", "unknown_target")
			if station.Job.LoadCommandID != idB || itemCount(actor.Inventory, product) != before {
				t.Fatal(station.Job)
			}
			for s.Tick < station.Job.DueTick {
				step()
			}
		}
	})
}

func checkCraftEvents(t *testing.T, s *State, out StepOutput, cmd c.ActionCommand, load c.CommandID, transition c.StationJobTransition, changes ...c.InventoryChangedEvent) {
	t.Helper()
	if len(out.Events) != len(changes)+2 || !slices.Equal(inventoryDrafts(out), changes) || !slices.Equal(statuses(out), []c.ActionStatus{"completed"}) {
		t.Fatal(out)
	}
	job := out.Events[len(changes)].Payload.StationJobChangedEvent
	if job == nil || job.StationEntityID != *cmd.Action.CraftParams.StationEntityID || job.LoadCommandID != load ||
		job.Transition != transition || job.RecipeID != cmd.Action.CraftParams.RecipeID || out.Events[len(changes)+1].Payload.ActionStatusChangedEvent == nil {
		t.Fatal(out)
	}
	for _, d := range out.Events {
		wireDraft(t, s, d)
		if d.ActorID == nil || *d.ActorID != cmd.CreatureID || d.CorrelationID == nil || *d.CorrelationID != c.CorrelationID(cmd.CommandID) {
			t.Fatal(d)
		}
	}
}

func TestW6ReservedStationRemoval(t *testing.T) {
	for _, tc := range []struct {
		station c.EntityID
		recipe  c.Slug
	}{
		{"ent_bench", "recipe.station_test"}, {"ent_kiln", "r.fire"},
	} {
		t.Run(string(tc.station), func(t *testing.T) {
			s := stationCraftWorld(t)
			cmd := stationCommand(s, "cmd_reserved", "ent_000001", tc.station, tc.recipe, "")
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
			for _, phase := range []c.ActionStatus{"accepted", "running"} {
				requireOutcome(t, outcomeOf(t, s, cmd.CommandID), phase, "")
				before := hash(t, s)
				if s.Remove(tc.station) || hash(t, s) != before {
					t.Fatal("removed reserved station", phase)
				}
				s = requireRestores(t, s, "reserved station")
				jobClockStep(t, s)()
			}
			// Superseding either action releases the unpaid reservation.
			move := workCommand(s, "cmd_abandon1", moveAction(7.25, 1.5, 9.25))
			move.SupersedesCommandID = &cmd.CommandID
			requireOutcome(t, s.SubmitAction(move, &StepOutput{}), "accepted", "")
			if !s.Remove(tc.station) {
				t.Fatal("reservation survived cancellation")
			}
			requireRestores(t, s, "released station")
		})
	}
}
