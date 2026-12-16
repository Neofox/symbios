package world

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func placementCatalog(m *c.WorldManifest, cat *c.AssetManifest) {
	m.Actions = append(m.Actions, c.ActionDefinition{Kind: "place", Target: "cell", ParamsContract: "PlaceParams",
		MaxDurationMillis: 30000, Interruptible: true, Exclusive: true, RangeMeters: 2})
	for i := range cat.Assets {
		if a := &cat.Assets[i]; a.AssetID == "test.bench" {
			a.Footprint = c.GridFootprint{Width: 2, Depth: 3}
			a.BoundsMeters.Max.Y = 0.51 // reserves a second layer
		}
	}
	cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "test.tile", Footprint: c.GridFootprint{Width: 1, Depth: 1},
		BlocksNavigation: true, BoundsMeters: c.AABB{Max: c.Vec3{Y: 0.5}}})
	for _, item := range []c.Slug{"test.tile", "test.decor"} {
		m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: item})
	}
	m.Workshop.Objects = append(m.Workshop.Objects,
		c.ObjectRule{ItemType: "test.tile", AssetID: "test.tile", Kind: "prop", Affordances: []c.ActionKind{}},
		c.ObjectRule{ItemType: "test.decor", AssetID: "test.bench", Kind: "prop", Affordances: []c.ActionKind{"inspect"}})
}

func placementWorld(t *testing.T) (*State, c.ActionCommand) {
	t.Helper()
	s := workWorldWith(t, placementCatalog)
	cmd := workCommand(s, "cmd_place001", c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: "test.bench", Cell: blockPos(15, 3, 13)}})
	placeCreature(t, s, cmd.CreatureID, Cell{14, 3, 13})
	setItems(t, s, cmd.CreatureID, stack("test.bench", 1))
	return s, cmd
}

func TestW6Placement(t *testing.T) {
	for _, stage := range []string{"admission", "start", "completion"} {
		t.Run("hidden/"+stage, func(t *testing.T) {
			s, cmd := placementWorld(t)
			if stage != "admission" {
				requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
				if stage == "completion" {
					for range 29 {
						stepActions(t, s)
					}
				}
			}
			// Unsupported first cell, then a wall hiding either air or a solid.
			writeCell(s, Cell{15, 2, 13}, air)
			for _, y := range []int{4, 5} {
				writeCell(s, Cell{15, y, 14}, bt.Stone)
			}
			var first StepOutput
			for _, material := range []uint16{air, bt.Stone} {
				w := s.Clone()
				writeCell(w, Cell{16, 3, 15}, material)
				actor := w.Entity(cmd.CreatureID)
				if !w.seesCell(actor, Cell{15, 3, 13}) || w.seesCell(actor, Cell{16, 3, 15}) {
					t.Fatal("invalid visibility setup", material)
				}
				before := w.nextEntity
				var out StepOutput
				if stage == "admission" {
					w.SubmitAction(cmd, &out)
				} else {
					out = stepActions(t, w)
				}
				o := outcomeOf(t, w, cmd.CommandID)
				if o.ReasonCode == nil {
					t.Fatal(o)
				}
				if why := *o.ReasonCode; why != c.ActionReasonCodeUnknownTarget || w.nextEntity != before {
					t.Fatal(why, w.nextEntity)
				}
				if !slices.Equal(items(w, actor.ID), []c.ItemStack{stack("test.bench", 1)}) || len(w.order) != 3 || len(out.Events) != 1 {
					t.Fatal("hidden target mutated world")
				}
				if material == air {
					first = out
				} else if !reflect.DeepEqual(first, out) {
					t.Fatal("hidden occupancy changed refusal")
				}
			}
		})
	}
	t.Run("hidden support", func(t *testing.T) {
		// The tile cell is visible over a low wall, but the face it would
		// stand on is not. Its support must not decide the refusal.
		s := workWorldWith(t, placementCatalog)
		cmd := workCommand(s, "cmd_place002", c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: "test.tile", Cell: blockPos(12, 3, 13)}})
		placeCreature(t, s, cmd.CreatureID, Cell{10, 3, 13})
		setItems(t, s, cmd.CreatureID, stack("test.tile", 1))
		writeCell(s, Cell{11, 3, 13}, bt.Stone)
		var first c.ActionOutcome
		for _, material := range []uint16{bt.Stone, air} {
			w := s.Clone()
			writeCell(w, Cell{12, 2, 13}, material)
			actor := w.Entity(cmd.CreatureID)
			eye := w.eyePosition(actor.Transform.Position)
			if !w.seesCell(actor, Cell{12, 3, 13}) || w.sightRay(eye, Cell{12, 2, 13}, Cell{Y: 1}) {
				t.Fatal("invalid visibility setup", material)
			}
			o := w.SubmitAction(cmd, &StepOutput{})
			requireOutcome(t, o, "rejected", "unknown_target")
			if material == bt.Stone {
				first = o
			} else if !reflect.DeepEqual(first, o) {
				t.Fatal("hidden support changed refusal")
			}
		}
	})
	for turns, yaw := range []float64{0, math.Pi / 2, math.Pi, -math.Pi / 2} {
		t.Run(fmt.Sprintf("rotation/%d", turns), func(t *testing.T) {
			s, cmd := placementWorld(t)
			p := cmd.Action.PlaceParams
			p.Rotation = c.QuarterTurns(turns)
			production := func(w *State) func() StepOutput {
				return scheduledSteps(t, w, productionTestSystems()...)
			}
			step := production(s)
			summary := s.BlockSummary()
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
			for range 29 {
				step()
			}
			if s.nextEntity != 0 || itemCount(s.Entity(cmd.CreatureID).Inventory, p.ItemType) != 1 {
				t.Fatal("spent before completion")
			}
			r := roundTrip(t, s)
			out, resumed := step(), production(r)()
			if !reflect.DeepEqual(out, resumed) || hash(t, s) != hash(t, r) {
				t.Fatal("diverged across restart")
			}
			requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "completed", "")
			if s.Tick != 30 || s.nextEntity != 3 || len(items(s, cmd.CreatureID)) != 0 || s.BlockSummary() != summary {
				t.Fatal(s.Tick, s.nextEntity, items(s, cmd.CreatureID), s.BlockSummary())
			}
			e := s.Entity("ent_000003")
			pos := c.Vec3{X: 8, Y: 1.5, Z: 7.25}
			if turns%2 == 1 {
				pos.X, pos.Z = 8.25, 7
			}
			con := c.Construction{Anchor: p.Cell, Footprint: c.GridFootprint{Width: 2, Depth: 3}, Rotation: p.Rotation, State: "complete", Progress: 1}
			if e == nil || e.Construction == nil || *e.Construction != con || e.Transform != (c.Transform{Position: pos, Yaw: yaw}) ||
				e.PlacedItemType == nil || *e.PlacedItemType != p.ItemType || e.Kind != "furniture" || e.AssetID != "test.bench" || !slices.Equal(e.Affordances, []c.ActionKind{"craft"}) {
				t.Fatalf("placed %+v", e)
			}
			if len(out.Events) != 3 || out.Events[0].Payload.EntityCreatedEvent == nil || out.Events[1].Payload.InventoryChangedEvent == nil ||
				!slices.Equal(statuses(out), []c.ActionStatus{"completed"}) {
				t.Fatal(out.Events)
			}
			for _, d := range out.Events {
				wireDraft(t, s, d)
				if d.CorrelationID == nil || *d.CorrelationID != c.CorrelationID(cmd.CommandID) || d.ActorID == nil || *d.ActorID != cmd.CreatureID {
					t.Fatal(d)
				}
			}
			created, debit := out.Events[0].Payload.EntityCreatedEvent, out.Events[1].Payload.InventoryChangedEvent
			if created.EntityID != e.ID || created.Transform != e.Transform || created.Kind != e.Kind || created.AssetID != e.AssetID ||
				debit.ItemType != p.ItemType || debit.Delta != -1 || debit.QuantityAfter != 0 {
				t.Fatal(created, debit)
			}
			clone, snapshot := s.Clone(), s.Entities()
			clone.Entity(e.ID).Construction.Anchor.X++
			snapshot[2].Construction.Rotation++
			*snapshot[2].PlacedItemType = "test.decor"
			if *e.Construction != con || *e.PlacedItemType != p.ItemType {
				t.Fatal("projection aliases construction")
			}
			placeCreature(t, s, cmd.CreatureID, Cell{1, 3, 1})
			if hash(t, roundTrip(t, s)) != hash(t, s) {
				t.Fatal("placed object changed on restore")
			}
		})
	}
	t.Run("refusals", testPlacementRefusals)
	t.Run("limits", testPlacementLimits)
	t.Run("simultaneous", testPlacementRace)
	t.Run("named stem", testPlacementNamedStem)
	t.Run("insert", testPlacementInsert)
	t.Run("restore", testPlacementRestore)
	t.Run("edits", testPlacementEdits)
	t.Run("flood", testPlacementFlood)
	t.Run("navigation", testPlacementNavigation)
}

func testPlacementRefusals(t *testing.T) {
	for _, tc := range []struct {
		name string
		why  c.ActionReasonCode
		edit func(*State, *c.PlaceParams)
	}{
		{"edge", "out_of_bounds", func(_ *State, p *c.PlaceParams) { p.Cell.X = 30 }},
		{"top", "out_of_bounds", func(_ *State, p *c.PlaceParams) { p.Cell.Y = 8 }},
		{"rotated", "out_of_bounds", func(_ *State, p *c.PlaceParams) { p.Rotation, p.Cell.X = 1, 29 }},
		{"range", "target_out_of_range", func(s *State, p *c.PlaceParams) {
			p.ItemType = "test.tile"
			s.Entity("ent_000001").Transform.Position.X = 7.75 - math.Sqrt(4-0.25*0.25) - 1e-10
		}},
		{"far corner", "target_out_of_range", func(_ *State, p *c.PlaceParams) { p.Cell.X = 17 }},
		{"support", "no_support", func(s *State, _ *c.PlaceParams) { writeCell(s, Cell{16, 2, 15}, air) }},
		{"upper layer hides base", "unknown_target", func(s *State, _ *c.PlaceParams) { writeCell(s, Cell{16, 4, 15}, bt.Stone) }},
		{"solid", "cell_not_empty", func(s *State, _ *c.PlaceParams) { writeCell(s, Cell{16, 3, 15}, bt.Stone) }},
		{"body", "placement_blocked", func(s *State, _ *c.PlaceParams) { placeCreature(t, s, "ent_000002", Cell{16, 3, 15}) }},
		{"scenery", "placement_blocked", func(s *State, p *c.PlaceParams) {
			placeCreature(t, s, "ent_000001", Cell{9, 3, 8})
			p.Cell = blockPos(10, 3, 7)
		}},
		{"water", "cell_not_empty", func(s *State, p *c.PlaceParams) {
			placeCreature(t, s, "ent_000001", Cell{8, 3, 9})
			p.Cell, p.ItemType = blockPos(8, 2, 10), "test.tile"
			setItems(t, s, "ent_000001", stack("test.tile", 1))
		}},
		{"not object", "not_placeable", func(s *State, p *c.PlaceParams) {
			p.ItemType = "block.plank"
			setItems(t, s, "ent_000001", stack(p.ItemType, 1))
		}},
		{"missing item", "insufficient_resources", func(_ *State, p *c.PlaceParams) { p.ItemType = "test.tile" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, cmd := placementWorld(t)
			tc.edit(s, cmd.Action.PlaceParams)
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", tc.why)
			if s.nextEntity != 0 || len(s.order) != 3 || len(items(s, cmd.CreatureID)) != 1 {
				t.Fatal("refusal mutated world")
			}
		})
	}
	t.Run("plant", func(t *testing.T) {
		plants := harvestWorld(t)
		s := workWorldWith(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
			*m = plants.bundle.manifest
			placementCatalog(m, cat)
		})
		setItems(t, s, "ent_000001", stack("test.tile", 1))
		cmd := workCommand(s, "cmd_place001", c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: "test.tile", Cell: posOf(s.plantSpace().boxes[0].min)}})
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "placement_blocked")
	})
}

func testPlacementLimits(t *testing.T) {
	s, cmd := placementWorld(t)
	// Six rows of eleven benches, leaving two spaces for actor and target.
	for i := range 66 {
		x, z := int64(1+i%11*2), int64(13+i/11*3)
		if z == 13 && (x == 13 || x == 15) {
			continue
		}
		e, _, why := s.bundle.placementShape(c.PlaceParams{ItemType: "test.bench", Cell: blockPos(x, 3, z)})
		if why != "" {
			t.Fatal(why)
		}
		e.ID = c.EntityID(fmt.Sprintf("ent_test%03d", i))
		if err := s.Insert(e); err != nil {
			t.Fatal(err)
		}
	}
	if s.stationCount() != 64 {
		t.Fatal(s.stationCount())
	}
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "placement_blocked")
	checkChoices := func(s *State, want ...c.Slug) {
		t.Helper()
		obs := mustObserve(t, s, cmd.CreatureID)
		_, place := actionTargets(obs, "place")
		if place != (len(want) > 0) || !slices.Equal(obs.Workshop.Objects, want) {
			t.Errorf("objects %v, place %t, want %v", obs.Workshop.Objects, place, want)
		}
	}
	checkChoices(s)
	setItems(t, s, cmd.CreatureID, stack("test.bench", 1), stack("test.decor", 1))
	checkChoices(s, "test.decor")
	// A decorative object using the very same mesh consumes no station slot.
	setItems(t, s, cmd.CreatureID, stack("test.decor", 1))
	cmd.Action.PlaceParams.ItemType = "test.decor"
	cmd.CommandID = "cmd_putdecor"
	requireOutcome(t, runAction(t, s, cmd), "completed", "")
	if s.stationCount() != 64 {
		t.Fatal(s.stationCount())
	}
	requireRestores(t, s, "64 stations and decor")
	s, cmd = placementWorld(t)
	for i := len(s.order); i < 4096; i++ {
		e := workCrate()
		e.ID = c.EntityID(fmt.Sprintf("ent_test%04d", i))
		if err := s.Insert(e); err != nil {
			t.Fatal(err)
		}
	}
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "placement_blocked")
	setItems(t, s, cmd.CreatureID, stack("test.bench", 1), stack("test.decor", 1))
	checkChoices(s)
}

func testPlacementRace(t *testing.T) {
	s, first := placementWorld(t)
	second := workCommand(s, "cmd_place002", first.Action)
	second.CreatureID = "ent_000002"
	placeCreature(t, s, second.CreatureID, Cell{17, 3, 13})
	setItems(t, s, second.CreatureID, stack("test.bench", 1))
	for _, cmd := range []c.ActionCommand{second, first} {
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	}
	for range 30 {
		stepActions(t, s)
	}
	requireOutcome(t, outcomeOf(t, s, first.CommandID), "completed", "")
	requireOutcome(t, outcomeOf(t, s, second.CommandID), "failed", "placement_blocked")
	if s.nextEntity != 3 || len(items(s, first.CreatureID)) != 0 || itemCount(s.Entity(second.CreatureID).Inventory, "test.bench") != 1 {
		t.Fatal("second placement spent an item or ID")
	}
}

func testPlacementNamedStem(t *testing.T) {
	tree := gatherTree(t)
	b, err := workBundle(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
		*m = tree.bundle.manifest
		placementCatalog(m, cat)
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, tree.Entities())
	if err != nil {
		t.Fatal(err)
	}
	owner := *s.Entity("ent_000030")
	cell := s.plantSpace().boxes[0].min
	if !s.Remove(owner.ID) {
		t.Fatal("failed to retire tree")
	}
	s.nextEntity = 29 // ent_000030 is a retired founder, not a free construction ID.
	placeCreature(t, s, "ent_000001", Cell{cell.X + 1, 3, cell.Z})
	setItems(t, s, "ent_000001", stack("test.tile", 1))
	cmd := workCommand(s, "cmd_plantbed", c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: "test.tile", Cell: posOf(cell)}})
	requireOutcome(t, runAction(t, s, cmd), "completed", "")
	if s.nextEntity != 31 || s.Entity("ent_000031") == nil {
		t.Fatal("placement reused a retired founder ID", s.nextEntity)
	}
	requireRestores(t, s, "placement after retirement")
	if s.Insert(owner) == nil {
		t.Fatal("reinserted named stem through a placed object")
	}
}

func testPlacementInsert(t *testing.T) {
	s, cmd := placementWorld(t)
	cmd.Action.PlaceParams.Rotation = 1 // x=15..17, z=13..14
	requireOutcome(t, runAction(t, s, cmd), "completed", "")
	crate := workCrate()
	crate.ID = "ent_testcrate"
	crate.Transform.Position = c.Vec3{X: 9, Y: 1.5, Z: 7.5} // corner overlaps (17,3,14)
	for _, e := range []c.Entity{workCreature("ent_testbody", 17, 14), crate} {
		before := hash(t, s)
		if err := s.Insert(e); err == nil || hash(t, s) != before {
			t.Errorf("insertion of %s must fail without mutation", e.ID)
		}
	}

	// A walkable object reserves its footprint for building only.
	s = workWorldWith(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
		placementCatalog(m, cat)
		for i := range cat.Assets {
			if cat.Assets[i].AssetID == "test.tile" {
				cat.Assets[i].BlocksNavigation = false
			}
		}
	})
	tile, _, why := s.bundle.placementShape(c.PlaceParams{ItemType: "test.tile", Cell: blockPos(17, 3, 14)})
	if why != "" {
		t.Fatal(why)
	}
	tile.ID = "ent_testtile"
	if err := s.Insert(tile); err != nil {
		t.Fatal(err)
	}
	if err := s.Insert(workCreature("ent_testbody", 17, 14)); err != nil {
		t.Fatal(err)
	}
	requireRestores(t, s, "walking through decoration")
	if err := s.Insert(crate); err == nil {
		t.Error("prop overlaps walkable decoration")
	}
}

func testPlacementRestore(t *testing.T) {
	s, cmd := placementWorld(t)
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	stepActions(t, s)
	bad := s.Clone()
	bad.actions[0].DoneAt++
	rejectTimedSave(t, bad)
	for range 29 {
		stepActions(t, s)
	}
	for _, at := range []Cell{{16, 2, 15}, {16, 4, 15}} {
		bad := s.Clone()
		if at.Y == 2 {
			writeCell(bad, at, air)
		} else {
			writeCell(bad, at, bt.Stone)
		}
		rejectTimedSave(t, bad)
	}
	for name, edit := range map[string]func(*c.Entity){
		"pivot":            func(e *c.Entity) { e.Transform.Position.X += 0.25 },
		"yaw":              func(e *c.Entity) { e.Transform.Yaw = 1 },
		"progress":         func(e *c.Entity) { e.Construction.Progress = 0.5 },
		"state":            func(e *c.Entity) { e.Construction.State = "building" },
		"missing type":     func(e *c.Entity) { e.PlacedItemType = nil },
		"wrong kind":       func(e *c.Entity) { e.Kind = "prop" },
		"wrong item":       func(e *c.Entity) { *e.PlacedItemType = "test.decor" },
		"wrong affordance": func(e *c.Entity) { e.Affordances = nil },
		"no anchor":        func(e *c.Entity) { e.Construction = nil },
	} {
		t.Run(name, func(t *testing.T) {
			bad := s.Clone()
			edit(bad.Entity("ent_000003"))
			rejectTimedSave(t, bad)
		})
	}
}

func testPlacementEdits(t *testing.T) {
	s, cmd := placementWorld(t)
	shows := func() bool {
		obs, err := Observe(s, cmd.CreatureID)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(obs.AvailableActions, func(a c.AvailableAction) bool { return a.Kind == "place" })
	}
	if !shows() {
		t.Fatal("carried object unavailable")
	}
	finishWork(t, s, cmd)
	if shows() {
		t.Fatal("spent item still offered")
	}
	setItems(t, s, cmd.CreatureID, stack("block.plank", 1), stack("test.bench", 1))
	for _, tc := range []struct {
		id     string
		action c.ActionParams
		why    c.ActionReasonCode
	}{
		{"cmd_digbench", digAction(16, 2, 15), "would_unsupport"},
		{"cmd_buildhere", buildAction("block.plank", 16, 3, 15), "placement_blocked"},
		{"cmd_duplicate", cmd.Action, "placement_blocked"},
	} {
		requireOutcome(t, s.SubmitAction(workCommand(s, tc.id, tc.action), &StepOutput{}), "rejected", tc.why)
	}
	box := blockBox{min: Cell{16, 3, 15}, max: Cell{16, 4, 15}}
	if s.reserveGrowth([]growthIntent{{owner: "scn_000005", box: box}})[0].allowed {
		t.Fatal("growth crossed construction")
	}
	e := s.Entity("ent_000003")
	e.Job = &c.StationJob{State: "ready"}
	if s.Remove(e.ID) || s.Entity(e.ID) == nil {
		t.Fatal("removed occupied station")
	}
}

func testPlacementFlood(t *testing.T) {
	s, cmd := placementWorld(t)
	placeCreature(t, s, cmd.CreatureID, Cell{7, 3, 9})
	cmd.Action.PlaceParams = &c.PlaceParams{ItemType: "test.tile", Cell: blockPos(8, 3, 9)}
	setItems(t, s, cmd.CreatureID, stack("test.tile", 1))
	finishWork(t, s, cmd)
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "input_a", Material: "water", Area: ColumnArea{X0: 8, X1: 8, Z0: 10, Z1: 10}, MmPerStep: 1000}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50 && s.volume.At(8, 3, 9) == air; i++ {
		out := stepLiquids(t, s)
		for _, d := range out.Events {
			if ch := d.Payload.BlocksChangedEvent; ch != nil {
				if err := s.StampBlocks(c.EventSeq(s.Tick), ch); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if s.volume.At(8, 3, 9) != bt.Water {
		t.Fatal("missing flood", s.volume.Water())
	}
	requireRestores(t, s, "flooded object")
}
