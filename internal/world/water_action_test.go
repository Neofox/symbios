package world

import (
	"bytes"
	"math"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world/ckpttest"
)

func drawCatalog(m *c.WorldManifest, cat *c.AssetManifest) {
	catalogExample(m, cat)
	for i := range m.Actions {
		if m.Actions[i].Kind == c.ActionKindGather {
			m.Actions[i].Target = c.ActionTargetKindEntitySceneryOrSource
		}
	}
	m.Soil.Profiles = []c.SoilProfile{{Material: "dirt", CapacityMm: 100, InitialFillPermille: 500, Nutrients: 3}}
}

// Use the small work world's pool and dirt floor, with a measured opening
// stock and two observers on opposite banks.
func drawInputs(t *testing.T) (c.WorldManifest, c.AssetManifest) {
	t.Helper()
	var m c.WorldManifest
	var cat c.AssetManifest
	workWorldWith(t, func(man *c.WorldManifest, assets *c.AssetManifest) {
		drawCatalog(man, assets)
		m, cat = *man, *assets
	})
	return m, cat
}

func drawWorld(t *testing.T, liters int64) *State {
	t.Helper()
	m, cat := drawInputs(t)
	water := workWater()
	water[0].VolumeLiters, water[0].LevelMm = &liters, 1000+4*liters
	s := liquidTestState(t, m, cat, workBlock(nil), water, workCreature("ent_000001", 8, 8), workCreature("ent_000002", 8, 12))
	bindTestKernel(t, s, productionTestSystems()...)
	return s
}

func drawCommand(s *State, id string) c.ActionCommand {
	return workCommand(s, id, c.ActionParams{GatherParams: &c.GatherParams{Source: &c.WaterSource{BodyID: "wb_test", Cell: blockPos(8, 2, 10)}}})
}

func TestW6Draw(t *testing.T) {
	const first, second = "ent_000001", "ent_000002"
	t.Run("last litre commits once", func(t *testing.T) {
		s := drawWorld(t, 1)
		a, other := drawCommand(s, "cmd_draw0001"), drawCommand(s, "cmd_draw0002")
		other.CreatureID = second
		for _, cmd := range []c.ActionCommand{other, a} {
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		}
		step := jobClockStep(t, s)
		for range 19 {
			step()
		}
		if litersOf(t, s, "wb_test") != 1 || len(items(s, first)) != 0 {
			t.Fatal("premature draw")
		}
		r := requireRestores(t, s, "before draw")
		out := step()
		if other := jobClockStep(t, r)(); !reflect.DeepEqual(other.Events, out.Events) || mustHash(t, r) != mustHash(t, s) {
			t.Fatal("restart diverged")
		}
		requireOutcome(t, outcomeOf(t, s, a.CommandID), "completed", "")
		if outcomeOf(t, s, other.CommandID).Status != "failed" || litersOf(t, s, "wb_test") != 0 || itemCount(s.Entity(first).Inventory, waterItem) != 1 || len(items(s, second)) != 0 {
			t.Fatal("contested litre not awarded in ID order")
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		b := s.WaterBudget()
		drawnML, carriedML := b.DrawnML, b.CarriedML
		if drawnML != 1000 || carriedML != 1000 || b.ResidualML != 0 || b.ResidualUL != 0 {
			t.Fatal(b)
		}
		if l := s.LabTickReading(); l.FiniteNetML != -1000 || l.FiniteML != 0 || l.WaterResidualML != 0 || l.WaterResidualUL != 0 {
			t.Fatal(l)
		}
		if len(out.Events) != 5 {
			t.Fatal(eventsJSON(t, out.Events))
		}
		for i, d := range out.Events {
			wireDraft(t, s, d)
			if i < 4 && (d.CorrelationID == nil || *d.CorrelationID != c.CorrelationID(a.CommandID) || d.ActorID == nil || *d.ActorID != first) {
				t.Fatal(d)
			}
		}
		verifyDraw(t, out, 0)
		if e := out.Events[2].Payload.InventoryChangedEvent; e == nil || e.Delta != 1 || e.ItemType != waterItem {
			t.Fatal(e)
		}
		if cells := mustObserve(t, s, first).Water; len(cells) != 0 {
			t.Fatal("dry marker visible", cells)
		}
		after := requireRestores(t, s, "before drainage")
		next := jobClockStep(t, after)
		for range 5 {
			next()
		}
		if _, ok := after.liquids.index.slotOf("wb_test"); ok || after.CheckFieldBalances() != nil {
			t.Fatal("depleted pool did not drain")
		}
		if s.Remove(first) {
			t.Fatal("removed a full pack")
		}
		for _, tamper := range []func(*State){
			func(w *State) { w.fields.OpeningCarriedML++ },
			func(w *State) { w.fields.ConsumedML += 1000 },
			func(w *State) { w.fields.IrrigatedML += 1000 },
			func(w *State) { w.liquids.runs[0].ledger.DrawOut++ },
			func(w *State) { w.Entity(first).Inventory.Items[0].Quantity++ },
		} {
			bad := s.Clone()
			tamper(bad)
			if bad.CheckFieldBalances() == nil || mustHash(t, bad) == mustHash(t, s) {
				t.Fatal("unaccounted inventory mutation")
			}
			rejectTimedSave(t, bad)
		}
	})
	t.Run("one mL already promised", func(t *testing.T) {
		s := drawWorld(t, 1)
		if got := s.requestBedWater(Cell{8, 1, 10}, 1); got != 1 {
			t.Fatal(got)
		}
		before := mustHash(t, s)
		granted := 0
		for _, actor := range []c.EntityID{first, second} {
			cmd := drawCommand(s, "cmd_pending1")
			cmd.CreatureID = actor
			if _, why := (activeAction{}).admitGather(s, s.Entity(actor), cmd); why == "" {
				granted++
			}
		}
		after := mustHash(t, s)
		if granted != 0 || before != after {
			t.Fatal(granted)
		}
	})
	t.Run("pending evaporation and credit", func(t *testing.T) {
		s := drawWorld(t, 1)
		s.fields.creditPool("wb_test", 1000)
		s.fields.AdmittedRainML += 1000
		if got := s.beginSoilPass().reserve(Cell{8, 2, 10}, nil, 1); got != 1 {
			t.Fatal(got)
		}
		before := mustHash(t, s)
		cmd := drawCommand(s, "cmd_credit01")
		if _, why := (activeAction{}).admitGather(s, s.Entity(first), cmd); why == "" || mustHash(t, s) != before {
			t.Fatal("spent pending credits")
		}
		if w := observedWaterOf(t, mustObserve(t, s, first), "wb_test"); w.Source != nil {
			t.Fatal("advertised reserved litre")
		}
	})
	t.Run("preserve prior claims", func(t *testing.T) {
		s := drawWorld(t, 2)
		if got := s.requestBedWater(Cell{8, 1, 10}, 1); got != 1 {
			t.Fatal(got)
		}
		held := slices.Clone(s.fields.Withdrawals)
		cmd := drawCommand(s, "cmd_spare001")
		var out StepOutput
		if why := (activeAction{}).completeGather(s, s.Entity(first), cmd, &out); why != "" {
			t.Fatal(why)
		}
		if !slices.Equal(held, s.fields.Withdrawals) || litersOf(t, s, "wb_test") != 1 {
			t.Fatal(s.fields.Withdrawals)
		}
		requireRestores(t, s, "after draw with soil claim")
	})
	t.Run("recheck", func(t *testing.T) {
		for _, test := range []struct {
			name string
			edit func(*State)
		}{
			{"full pack", func(w *State) { setItems(t, w, first, fullStacks(16)...) }},
			{"lost reach", func(w *State) { placeCreature(t, w, first, Cell{8, 3, 16}) }},
			{"lost sight", func(w *State) { w.editCell(Cell{8, 3, 10}, bt.Stone) }},
			{"draw ledger", func(w *State) { w.liquids.runs[0].ledger.DrawOut = maxLedgerLiters }},
		} {
			t.Run(test.name, func(t *testing.T) {
				s := drawWorld(t, 1)
				cmd := drawCommand(s, "cmd_redraw01")
				requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
				step := jobClockStep(t, s)
				for range 19 {
					step()
				}
				test.edit(s)
				before := s.WaterBudget()
				out := step()
				if o := outcomeOf(t, s, cmd.CommandID); o.Status != "failed" || len(out.Events) != 1 || before != s.WaterBudget() {
					t.Fatal(o, eventsJSON(t, out.Events))
				}
			})
		}
	})
	t.Run("source parameters", func(t *testing.T) {
		s := drawWorld(t, 1)
		for _, edit := range []func(*c.GatherParams){
			func(g *c.GatherParams) { g.ItemType = ptr(c.Slug("food.apple")) },
			func(g *c.GatherParams) { g.MaxQuantity = ptr(int64(2)) },
			func(g *c.GatherParams) { g.ToolItemType = ptr(c.Slug("tool.chisel")) },
			func(g *c.GatherParams) { g.Source.BodyID = "wb_false" },
			func(g *c.GatherParams) { g.Source.Cell.X++ },
			func(g *c.GatherParams) { g.TargetEntityID = ptr(c.EntityID(second)) },
			func(g *c.GatherParams) { g.SceneryID = ptr(c.SceneryID("scn_000001")) },
		} {
			cmd := drawCommand(s, "cmd_invalid1")
			edit(cmd.Action.GatherParams)
			if ms, why := (activeAction{}).admitGather(s, s.Entity(first), cmd); why == "" || ms != 0 {
				t.Fatal(cmd.Action.GatherParams)
			}
		}
		cmd := drawCommand(s, "cmd_correct1")
		cmd.Action.GatherParams.ItemType, cmd.Action.GatherParams.MaxQuantity = ptr(waterItem), ptr(int64(1))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		corrupt := s.Clone()
		corrupt.Commands.mut(cmd.CommandID).Command.Action.GatherParams.MaxQuantity = ptr(int64(2))
		rejectTimedSave(t, corrupt)
		corrupt = s.Clone()
		corrupt.actions[0].DoneAt--
		rejectTimedSave(t, corrupt)
		plain := workWorld(t)
		if _, why := (activeAction{}).admitGather(plain, plain.Entity(first), cmd); why == "" {
			t.Fatal("world without source gather")
		}
	})
	t.Run("empty opening and unmetered changes", func(t *testing.T) {
		s := drawWorld(t, 1)
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		sections := ckpttest.Read(t, raw)
		liquids := sections["liquids"]
		if !bytes.Contains(liquids, []byte(`,"drawOut":0`)) {
			t.Fatal("no opening ledger")
		}
		sections["liquids"] = bytes.Replace(liquids, []byte(`,"drawOut":0`), nil, 1)
		if _, err := RestoreCheckpoint(sections.Frame(t), s.bundle); err == nil {
			t.Fatal("accepted missing draw counter")
		}
		for _, tamper := range []func(*State){
			func(w *State) { w.fields.OpeningCarriedML += 1000 },
			func(w *State) { w.fields.ConsumedML += 1000 },
			func(w *State) { w.fields.IrrigatedML += 1000 },
			func(w *State) { w.liquids.runs[0].ledger.DrawOut++ },
			func(w *State) { setItems(t, w, first, stack(waterItem, 1)) },
		} {
			bad := s.Clone()
			tamper(bad)
			if bad.CheckFieldBalances() == nil || mustHash(t, bad) == mustHash(t, s) {
				t.Fatal("accepted unmetered litre")
			}
			rejectTimedSave(t, bad)
		}
	})
	t.Run("invalid source rules", func(t *testing.T) {
		for _, test := range []struct {
			name string
			edit func(m *c.WorldManifest)
		}{
			{"placeable water", func(m *c.WorldManifest) {
				m.Workshop.Objects = append(m.Workshop.Objects, c.ObjectRule{ItemType: waterItem, AssetID: "test.tree", Kind: c.EntityKindProp, Affordances: []c.ActionKind{c.ActionKindInspect}})
			}},
			{"edible water", func(m *c.WorldManifest) {
				for i, v := range m.Workshop.Items {
					if v.ItemType == waterItem {
						m.Workshop.Items[i].Edible = true
					}
				}
			}},
			{"duration too short", func(m *c.WorldManifest) {
				for i, v := range m.Actions {
					if v.Kind == "gather" {
						m.Actions[i].MaxDurationMillis = 1999
					}
				}
			}},
		} {
			t.Run(test.name, func(t *testing.T) {
				if err := bundleError(t, func(m *c.WorldManifest, cat *c.AssetManifest) { drawCatalog(m, cat); test.edit(m) }); err == nil {
					t.Fatal("accepted invalid source rules")
				}
			})
		}
	})
	t.Run("source visibility and depth", testDrawVisibility)
	t.Run("meter once", testDrawMeter)
	t.Run("closed fall", testDrawFall)
	t.Run("non water ledger", func(t *testing.T) {
		s := slurryWorld(t)
		bindTestKernel(t, s, productionTestSystems()...)
		s.runOf(slurry).ledger.DrawOut = 1
		if s.CheckFieldBalances() == nil {
			t.Fatal("slurry draw")
		}
		rejectTimedSave(t, s)
	})
}

func verifyDraw(t *testing.T, out StepOutput, liters int64) {
	t.Helper()
	if len(out.Events) < 2 {
		t.Fatal(out)
	}
	e := out.Events[0].Payload.BlocksChangedEvent
	if e == nil || e.Cause != "gather" || len(e.Changes) != 0 || len(e.Chunks) != 0 || len(e.Water.Bodies) != 1 || len(e.Water.Removed) != 0 || *e.Water.Bodies[0].VolumeLiters != liters {
		t.Fatal(e)
	}
	tr := out.Events[1].Payload.WaterTransferredEvent
	if tr == nil || tr.Operation != "draw" || tr.AmountMl != 1000 || tr.BodyID == nil || *tr.BodyID != e.Water.Bodies[0].ID || tr.Bed != nil {
		t.Fatal(tr)
	}
}

func testDrawVisibility(t *testing.T) {
	const first = "ent_000001"
	m, cat := drawInputs(t)
	draw := func(s *State, p c.BlockPos) c.ActionReasonCode {
		cmd := drawCommand(s, "cmd_drawtest")
		cmd.Action.GatherParams.Source.Cell = p
		_, why := (activeAction{}).admitGather(s, s.Entity(first), cmd)
		return why
	}
	t.Run("full pack leaves direct drinking possible", func(t *testing.T) {
		test := m
		test.Actions = append(slices.Clone(m.Actions), c.ActionDefinition{Kind: c.ActionKindDrink, Target: c.ActionTargetKindEntityItemOrSource, RangeMeters: 1.5, MaxDurationMillis: 2000})
		s := liquidTestState(t, test, cat, workBlock(nil), workWater(), workCreature(first, 8, 8))
		source := *drawCommand(s, "cmd_direct01").Action.GatherParams.Source
		setItems(t, s, first, fullStacks(16)...)
		if why := draw(s, source.Cell); why != "inventory_full" {
			t.Fatal(why)
		}
		if slot, why := s.checkDraw(s.Entity(first), source, c.ActionKindDrink); slot == 0 || why != "" {
			t.Fatal(slot, why)
		}
		s.fields.ConsumedML = fieldLimit - 999
		if _, why := s.checkDraw(s.Entity(first), source, c.ActionKindDrink); why == "" {
			t.Fatal("exceeded consumption limit")
		}
		s.fields.ConsumedML = 0
		s.fields.Withdrawals = []fieldWithdrawal{{Source: cellOf(source.Cell), EvaporateML: 99001}}
		if _, why := s.checkDraw(s.Entity(first), source, c.ActionKindDrink); why == "" {
			t.Fatal("spent reserved litre")
		}
	})
	t.Run("two visible columns", func(t *testing.T) {
		near, far := Cell{8, 2, 10}, Cell{9, 2, 10}
		s := liquidTestState(t, m, cat, workBlock(map[Cell]uint16{far: bt.Water}), []c.WaterBody{pool("wb_test", near, nil, []int32{0, 0, 2}, 1400)}, workCreature(first, 8, 9))
		w := observedWaterOf(t, mustObserve(t, s, first), "wb_test")
		if w.CellsInRange != 2 || w.Nearest != posOf(near) || w.Source == nil || w.Source.Cell != w.Nearest || draw(s, posOf(far)) != "" {
			t.Fatal(w)
		}
		s.editCell(Cell{8, 3, 10}, bt.Stone)
		w = observedWaterOf(t, mustObserve(t, s, first), "wb_test")
		if w.CellsInRange != 1 || w.Nearest != posOf(far) || w.Source == nil || w.Source.Cell != w.Nearest || draw(s, posOf(near)) != "unknown_target" {
			t.Fatal(w)
		}
		s.editCell(Cell{9, 3, 10}, bt.Stone)
		if len(mustObserve(t, s, first).Water) != 0 || draw(s, posOf(far)) != "unknown_target" {
			t.Fatal("hidden alternate")
		}
	})
	t.Run("fixed levels", func(t *testing.T) {
		for _, kind := range []c.WaterBodyKind{"sea", "spring"} {
			water := workWater()
			water[0].Kind, water[0].VolumeLiters = kind, nil
			if kind == "spring" {
				water[0].InflowLitersPerTick = ptr(int64(1))
			}
			s := liquidTestState(t, m, cat, workBlock(nil), water, workCreature(first, 8, 8))
			if w := observedWaterOf(t, mustObserve(t, s, first), "wb_test"); w.Source != nil || draw(s, w.Nearest) == "" {
				t.Fatal(w)
			}
		}
	})
	t.Run("cross a layer", func(t *testing.T) {
		high := Cell{8, 3, 10}
		water := pool("wb_test", Cell{8, 2, 10}, nil, []int32{0, 0, 1, 1}, 1504)
		s := liquidTestState(t, m, cat, workBlock(map[Cell]uint16{high: bt.Water}), []c.WaterBody{water}, workCreature(first, 8, 9))
		if draw(s, water.Anchor) == "" {
			t.Fatal("submerged source")
		}
		cmd := drawCommand(s, "cmd_layer001")
		cmd.Action.GatherParams.Source.Cell = posOf(high)
		var out StepOutput
		if why := (activeAction{}).completeGather(s, s.Entity(first), cmd, &out); why != "" {
			t.Fatal(why)
		}
		verifyDraw(t, out, 125)
		if w := bodyOf(t, s, "wb_test"); w.LevelMm != 1500 || len(s.liquids.runs[0].scans) < 2 || draw(s, posOf(high)) == "" {
			t.Fatal(w)
		}
		bindTestKernel(t, s, productionTestSystems()...)
		requireRestores(t, s, "crossed a layer")
	})
	t.Run("same rounded level", func(t *testing.T) {
		edits := map[Cell]uint16{}
		for i := range 10 {
			edits[Cell{8 + i, 2, 10}] = bt.Water
		}
		water := pool("wb_test", Cell{8, 2, 10}, nil, []int32{0, 0, 10}, 1400)
		s := liquidTestState(t, m, cat, workBlock(edits), []c.WaterBody{water}, workCreature(first, 8, 9))
		// The far target is five cells away along the water. One ULP
		// further rounds to 2.50 m, but is already outside actual reach.
		pos := &s.Entity(first).Transform.Position
		*pos = c.Vec3{X: 6.75, Y: 1.25, Z: 5.25}
		if why := draw(s, water.Anchor); why != "" {
			t.Fatal(why)
		}
		pos.X = math.Nextafter(pos.X, 7)
		if why := draw(s, water.Anchor); why != "target_out_of_range" {
			t.Fatal(why)
		}
		pos.X = 6.75
		var out StepOutput
		if why := (activeAction{}).completeGather(s, s.Entity(first), drawCommand(s, "cmd_wide0001"), &out); why != "" {
			t.Fatal(why)
		}
		verifyDraw(t, out, 999)
		if w := bodyOf(t, s, "wb_test"); w.LevelMm != 1400 {
			t.Fatal(w)
		}
	})
}

func testDrawFall(t *testing.T) {
	// Four cells per layer, so losing a litre lowers wb_b exactly one mm.
	s := lipWorld(t, 2376, 2375, air)
	x := s.liquids.index
	slot := mustSlot(t, s, "wb_b")
	before := s.volume.Water()
	before[0].Falls = s.fallsOf(slot)
	if len(before[0].Falls) != 1 {
		t.Fatal(before)
	}
	s.setWater(before)
	bindTestKernel(t, s, productionTestSystems()...)
	var out StepOutput
	// Exercise the same debit as a direct drink, with no pack transfer.
	cmd := workCommand(s, "cmd_drink001", c.ActionParams{DrinkParams: &c.DrinkParams{Source: &c.WaterSource{BodyID: "wb_b", Cell: before[0].Anchor}}})
	s.drawLitre(slot, cmd, &out)
	b := s.WaterBudget()
	if b.ConsumedML != 1000 || b.CarriedML != 0 || b.DrawnML != 1000 || s.CheckFieldBalances() != nil {
		t.Fatal(b)
	}
	if len(bodyOf(t, s, "wb_b").Falls) != 0 || !slices.Contains(s.runOf(bt.Water).dirty, x.index(Cell{12, 4, 10})) {
		t.Fatal("did not close and dirty the lip")
	}
	if out.Events[0].Payload.BlocksChangedEvent.Cause != "drink" || out.Events[1].Payload.WaterTransferredEvent.Operation != "drink" {
		t.Fatal(out)
	}
	requireRestores(t, s, "closed fall")
}

func testDrawMeter(t *testing.T) {
	const first = "ent_000001"
	m, cat := drawInputs(t)
	m.Recipes[0].Inputs = []c.ItemStack{stack(waterItem, 2)}
	m.Recipes[2].Inputs = append(m.Recipes[2].Inputs, stack(waterItem, 1))
	actor := workCreature(first, 15, 17)
	actor.Inventory.Items = []c.ItemStack{stack("block.clay", 1), stack("block.coal", 1), stack(waterItem, 3)}
	s := liquidTestState(t, m, cat, workBlock(nil), workWater(), actor)
	putWorkshopObject(t, s, "ent_kiln", "test.kiln", Cell{15, 3, 19}, 0)
	bindTestKernel(t, s, productionTestSystems()...)
	extra := workCreature("ent_000003", 8, 8)
	extra.Inventory.Items = []c.ItemStack{stack(waterItem, 1)}
	if s.Insert(extra) == nil {
		t.Fatal("granted water")
	}
	if _, ok := s.transferItems(s.Entity(first), nil, extra.Inventory.Items); ok {
		t.Fatal("granted water through generic transfer")
	}
	check := func(consumed int64) {
		t.Helper()
		b := s.WaterBudget()
		if b.OpeningCarriedML != 3000 || b.ConsumedML != consumed || b.CarriedML != 3000-consumed || b.DrawnML != 0 || b.ResidualML != 0 || b.ResidualUL != 0 || s.CheckFieldBalances() != nil {
			t.Fatal(b)
		}
		s = requireRestores(t, s, "metered")
	}
	check(0)
	hand := workCommand(s, "cmd_fresh001", craftAction("r.chisel"))
	full := s.Clone()
	full.fields.ConsumedML = fieldLimit - 999
	if _, why := admitCraft(full, full.Entity(first), hand); why == "" {
		t.Fatal("consumed counter would overflow")
	}
	run := func(cmd c.ActionCommand, n int) {
		t.Helper()
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		step := jobClockStep(t, s)
		for range n {
			step()
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "completed", "")
	}
	run(hand, 1)
	check(2000)
	load := jobLoad(s, "ent_kiln", "r.fire")
	run(load, 20)
	check(3000)
	step := jobClockStep(t, s)
	for range 1200 {
		step()
	}
	check(3000)
	collect := stationCommand(s, "cmd_pick0001", first, "ent_kiln", "r.fire", load.CommandID)
	run(collect, 10)
	check(3000)
}
