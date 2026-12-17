package world

import (
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// A single tilled bed at (8,2,8), a neighbouring dirt bed and a named
// carrot. Use the island's real crop profiles and a small accounted pack.
func gardenWorld(t *testing.T, fill int64, lots ...c.SeedLot) *State {
	t.Helper()
	return gardenPlot(t, fill, false, lots...)
}

func gardenPlot(t *testing.T, fill int64, parent bool, lots ...c.SeedLot) *State {
	t.Helper()
	m, cat := drawInputs(t)
	island, _ := loadIsland(t)
	m.Clock = island.Clock
	m.Seed = island.Seed
	m.Soil = island.Soil
	bt.W6Climate(t, &m) // W6 weather: the garden scenarios assume its warm opening
	for i := range m.Soil.Profiles {
		m.Soil.Profiles[i].InitialFillPermille = fill
	}
	for _, def := range island.Actions {
		if def.Kind == "water" {
			def.Target = c.ActionTargetKindEntityOrCell
		}
		if def.Kind == "plant" || def.Kind == "water" {
			m.Actions = append(m.Actions, def)
		}
	}
	for _, sp := range island.Vegetation.Species {
		if sp.Slug != "flora.flax" && sp.Slug != "flora.wheat" && sp.Slug != "flora.carrot" {
			continue
		}
		m.Vegetation.Species = append(m.Vegetation.Species, sp)
		cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: sp.Slug, Footprint: c.GridFootprint{Width: 2, Depth: 2}})
		for _, y := range sp.Yields {
			r := c.ItemRule{ItemType: y.ItemType}
			if y.Seed {
				r.SeedSpecies = &sp.Slug
				if sp.Slug != "flora.carrot" {
					r.SowingSoils = []c.BlockMaterialSlug{"tilled_soil"}
				}
			}
			if i := slices.IndexFunc(m.Workshop.Items, func(v c.ItemRule) bool { return v.ItemType == r.ItemType }); i >= 0 {
				m.Workshop.Items[i] = r
			} else {
				m.Workshop.Items = append(m.Workshop.Items, r)
			}
		}
	}
	m.Vegetation.SeedLots = append([]c.SeedLot{}, lots...)
	for _, founder := range island.Vegetation.Founders {
		if founder.Species == "flora.carrot" {
			founder.OwnerID, founder.Support = c.PlantKey(rootID), blockPos(6, 2, 6)
			m.Vegetation.Founders = []c.PlantFounder{founder}
			break
		}
	}
	carrot := c.Entity{ID: rootID, Kind: c.EntityKindFlora, AssetID: "flora.carrot", Transform: c.Transform{Position: feetCentre(Cell{6, 3, 6})}, Affordances: []c.ActionKind{"water"}}
	actor := workCreature("ent_000001", 8, 6)
	actor.Inventory.Items = []c.ItemStack{stack(waterItem, 2), stack("seed.carrot", 1), stack("seed.flax", 2), stack("seed.wheat", 1)}
	entities := []c.Entity{actor, carrot}
	if parent {
		// An almost ripe founder disperses on the first vegetation step.
		// At the pinned seed its third and fourth seeds land on tilled soil
		// and dirt respectively.
		m.Vegetation.Founders = append(m.Vegetation.Founders, c.PlantFounder{OwnerID: "ent_parent", Support: blockPos(10, 2, 6), Species: "flora.flax", Stage: "fruiting", AgeMs: 216000000, ProgressPermille: 999, ConditionPermille: 900, Biomass: 36, NutrientReserve: 12, Products: []c.ItemStack{stack("seed.flax", 4)}})
		entities = append(entities, c.Entity{ID: "ent_parent", Kind: c.EntityKindFlora, AssetID: "flora.flax", Transform: c.Transform{Position: feetCentre(Cell{10, 3, 6})}})
	}
	tilled := slices.IndexFunc(m.Blocks.Materials, func(mat c.BlockMaterial) bool { return mat.Slug == "tilled_soil" })
	terrain := workBlock(map[Cell]uint16{{10, 2, 6}: bt.Dirt, {6, 2, 6}: bt.Dirt, {7, 2, 8}: bt.Dirt, {8, 2, 8}: uint16(tilled), {11, 6, 11}: bt.Dirt})
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		// A second raised bed drains onto the lower ground around it.
		if y == 2 && x >= 20 && x <= 24 && z >= 19 && z <= 24 {
			if x == 22 && z == 22 {
				return uint16(tilled)
			}
			if x == 20 || x == 24 || z == 19 || z == 24 {
				return bt.Air
			}
			return bt.Dirt
		}
		if y == 2 && x >= 8 && x < 12 && z >= 8 && z < 12 && terrain(x, y, z) == bt.Stone {
			return bt.Dirt
		}
		return terrain(x, y, z)
	}, workWater(), entities...)
	bindTestKernel(t, s, productionTestSystems()...)
	return s
}

func gardenStep(t *testing.T, s *State, id string, action c.ActionParams) StepOutput {
	t.Helper()
	cmd := workCommand(s, id, action)
	if _, err := c.Encode(cmd); err != nil {
		t.Fatal(err)
	}
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	if s.actions[0].DoneAt != s.Tick+20 {
		t.Fatal("wrong duration")
	}
	step := jobClockStep(t, s)
	for range 19 {
		step()
	}
	restored := requireRestores(t, s, "garden in progress")
	corrupt := s.Clone()
	corrupt.actions[0].DoneAt++
	rejectTimedSave(t, corrupt)
	corrupt = s.Clone()
	corrupt.Entity(cmd.CreatureID).Activity.TargetPosition = &c.Vec3{X: 1, Y: 1, Z: 1}
	rejectTimedSave(t, corrupt)
	if s.LabTickReading().WaterResidualML != 0 {
		t.Fatal("water stock before completion")
	}
	branch, before := s.Clone(), mustHash(t, s)
	out := step()
	if mustHash(t, branch) != before {
		t.Fatal("garden write leaked into clone")
	}
	if other := jobClockStep(t, restored)(); !reflect.DeepEqual(out.Events, other.Events) || mustHash(t, s) != mustHash(t, restored) {
		t.Fatal("restart diverged")
	}
	requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "completed", "")
	for _, d := range out.Events {
		wireDraft(t, s, d)
		if d.Payload.BlocksChangedEvent != nil {
			t.Fatal("public terrain edit")
		}
	}
	var replay StepOutput
	if o := s.SubmitAction(cmd, &replay); !o.Replayed || len(replay.Events) != 0 {
		t.Fatal("duplicate", o)
	}
	requireRestores(t, s, "garden complete")
	requireSoilStep(t, s.checkPlantBalance())
	requireSoilStep(t, s.CheckFieldBalances())
	return out
}

func TestW6Garden(t *testing.T) {
	const actor = "ent_000001"
	bed := blockPos(8, 2, 8)
	sow := func(item c.Slug, x int64) c.ActionParams {
		return c.ActionParams{PlantParams: &c.PlantParams{Cell: c.BlockPos{X: x, Y: 3, Z: 8}, ItemType: item}}
	}
	flax := sow("seed.flax", 8)
	water := c.ActionParams{WaterParams: &c.WaterParams{Cell: &bed}}
	selection := c.LabTraceSelection{Support: bed, Species: "flora.flax", CohortTick: 20}
	t.Run("sow and trace", func(t *testing.T) {
		s := gardenWorld(t, 500, c.SeedLot{Species: "flora.flax", Support: bed, Count: 2, AgeMs: 300000}, c.SeedLot{Species: "flora.carrot", Support: blockPos(9, 2, 8), Count: 3})
		s.EnableLabTransfers()
		p := s.plants
		m0, n0 := p.AddedMass, p.AddedNutrients
		fp := s.BlocksFingerprint()
		out := gardenStep(t, s, "cmd_sowflax1", flax)
		if !s.HasSeed(selection) || p.AddedMass != m0+2 || p.AddedNutrients != n0+1 {
			t.Fatal(selection)
		}
		if s.BlocksFingerprint() != fp || len(p.Lots) != 3 || p.Lots[1].selection() != selection || p.Lots[1].AgeMs != 0 || p.Lots[1].Count != 1 || itemCount(s.Entity(actor).Inventory, "seed.flax") != 1 {
			t.Fatal(p.Lots)
		}
		if len(out.Events) != 2 || out.Events[0].Payload.InventoryChangedEvent.Delta != -1 {
			t.Fatal(out.Events)
		}
		var receipts []SeedTransfer
		s.VisitSeedTransfers(func(x SeedTransfer) { receipts = append(receipts, x) })
		if len(receipts) != 1 || receipts[0].Cause != "sow" || receipts[0].Parent != "" || receipts[0].Target != selection || receipts[0].Count != 1 {
			t.Fatal(receipts)
		}
		if rows := s.LabDebits(); len(rows) != 1 || rows[0].Source != "inventory" || rows[0].Destination != "seed" || rows[0].Mass != 2 || rows[0].Nutrients != 1 {
			t.Fatal(rows)
		}
		var budget c.LabVegetationBudget
		causes := 0
		err := s.LabSeedReceipts(&budget, func(r c.LabVegetationTransfer, target *c.LabTraceSelection) error {
			if r.Cause != "sow" || r.Source != "inventory" || r.Destination != "seed" || r.Mass != 2 || r.Nutrients != 1 || target == nil || *target != selection {
				t.Fatal(r, target)
			}
			causes++
			_, err := c.Encode(r)
			return err
		})
		if err != nil || causes != 1 {
			t.Fatal(err, causes)
		}
		b := s.VegetationSample().Budget
		if b.AddedMass != 2 || b.AddedNutrients != 1 || b.MassResidual != 0 || b.NutrientResidual != 0 {
			t.Fatal(b)
		}
		for _, corrupt := range []func(*plantState){
			func(p *plantState) { p.AddedMass++ },
			func(p *plantState) { p.AddedNutrients++ },
		} {
			w := s.Clone()
			corrupt(w.plants)
			rejectTimedSave(t, w)
		}
		step := jobClockStep(t, s)
		step()
		s.VisitSeedTransfers(func(x SeedTransfer) { t.Fatal("old receipt", x) })
		// The next pass credits the sown seed only from its release, not
		// the whole interval a naturally banked lot has waited.
		sown := func() *seedCohort {
			i := slices.IndexFunc(s.plants.Lots, func(l seedCohort) bool { return l.selection() == selection })
			if i < 0 {
				t.Fatal("sown lot lost")
			}
			return &s.plants.Lots[i]
		}
		for sown().AgeMs == 0 {
			step()
		}
		if got, want := sown().AgeMs, int64(s.Tick-20)*s.StepMillis; got != want || want >= 300000 {
			t.Fatal("sown seed credit", got, want)
		}
	})
	t.Run("bank limits", func(t *testing.T) {
		full := []c.SeedLot{{Species: "flora.carrot", Support: blockPos(11, 6, 11), Count: 64}}
		for x := 8; x < 12; x++ {
			for z := 8; z < 12; z++ {
				pos := blockPos(int64(x), 2, int64(z))
				if pos == blockPos(8, 2, 10) {
					pos.Y--
				}
				if pos != bed {
					full = append(full, c.SeedLot{Species: "flora.carrot", Support: pos, Count: 64})
				}
			}
		}
		cohorts := []c.SeedLot{}
		for i := range 16 {
			cohorts = append(cohorts, c.SeedLot{Species: "flora.carrot", Support: bed, Count: 1, AgeMs: int64(i) * 300000})
		}
		for _, lots := range [][]c.SeedLot{full, cohorts, {{Species: "flora.carrot", Support: bed, Count: 64}}, {{Species: "flora.flax", Support: bed, Count: 1}}} {
			s := gardenWorld(t, 500, lots...)
			before := mustHash(t, s)
			if _, err := s.sow("seed.flax", bed); err == nil || mustHash(t, s) != before {
				t.Fatal("accepted overfull bank", lots)
			}
			requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_fullbank", flax), &StepOutput{}), "rejected", "precondition_failed")
		}
	})
	t.Run("near full runoff and mud", func(t *testing.T) {
		s := gardenWorld(t, 990)
		before := s.WaterBudget()
		out := gardenStep(t, s, "cmd_barebed1", water)
		b := s.WaterBudget()
		absorbedML, runoffML := b.SoilML-before.SoilML, b.FilmML-before.FilmML
		if absorbedML+runoffML != 1000 || b.ResidualUL != 0 {
			t.Fatal(b)
		}
		if absorbedML != 250 || b.IrrigatedML != 1000 || b.CarriedML != 1000 || s.filmML(cellOf(bed)) != 750 || s.LabTickReading().WaterResidualML != 0 {
			t.Fatal(b)
		}
		if len(out.Events) != 3 || out.Events[0].Payload.WaterTransferredEvent.Operation != "irrigate" || *out.Events[0].Payload.WaterTransferredEvent.Bed != bed || out.Events[1].Payload.InventoryChangedEvent.Delta != -1 {
			t.Fatal(out.Events)
		}
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_fullsoil", water), &StepOutput{}), "rejected", "precondition_failed")
		for _, w := range []*State{s, gardenWorld(t, 950)} {
			dig := workCommand(w, "cmd_muddig01", digAction(8, 2, 8))
			requireOutcome(t, w.SubmitAction(dig, &StepOutput{}), "accepted", "")
			step := jobClockStep(t, w)
			for len(w.actions) > 0 {
				step()
			}
			requireOutcome(t, outcomeOf(t, w, dig.CommandID), "completed", "")
			if (itemCount(w.Entity(actor).Inventory, "material.mud") == 1) != (w == s) {
				t.Fatal(items(w, actor))
			}
			requireSoilStep(t, w.CheckFieldBalances())
		}
	})
	t.Run("carrot", func(t *testing.T) {
		s := gardenWorld(t, 500)
		out := gardenStep(t, s, "cmd_carrot01", c.ActionParams{WaterParams: &c.WaterParams{TargetEntityID: ptr(rootID)}})
		if *out.Events[0].Payload.WaterTransferredEvent.Bed != blockPos(6, 2, 6) {
			t.Fatal(out.Events)
		}
	})
	t.Run("pending claim", func(t *testing.T) {
		s := gardenWorld(t, 990)
		pool := Cell{8, 1, 10}
		if s.requestBedWater(pool, 250) != 250 {
			t.Fatal("no reservation")
		}
		before := mustHash(t, s)
		if err := s.irrigate(pool, 1000); err == nil || mustHash(t, s) != before {
			t.Fatal("spent reserved room")
		}
	})
	t.Run("partial claim", func(t *testing.T) {
		s := gardenWorld(t, 990)
		pool := Cell{8, 1, 10}
		if s.requestBedWater(pool, 1) != 1 {
			t.Fatal("no reservation")
		}
		held := slices.Clone(s.fields.Withdrawals)
		e := s.Entity(actor)
		items, _, why := s.planTransfer(e, []c.ItemStack{stack(waterItem, 1)}, nil)
		if why != "" || s.irrigate(pool, 1000) != nil {
			t.Fatal("available room refused", why)
		}
		s.commitInventory(e, items)
		after, _ := s.FieldAt(pool)
		if after.WaterML != after.CapacityML-1 || after.FilmML != 751 || !slices.Equal(held, s.fields.Withdrawals) {
			t.Fatal(after, s.fields.Withdrawals)
		}
		requireRestores(t, s, "irrigated with an outstanding claim")
	})
	t.Run("reach and payment", func(t *testing.T) {
		s := gardenWorld(t, 500)
		for _, action := range []c.ActionParams{flax, water} {
			far := s.Clone()
			placeCreature(t, far, actor, Cell{8, 3, 5}) // 1.5 m horizontally plus 0.25 m vertically
			requireOutcome(t, far.SubmitAction(workCommand(far, "cmd_farplot0", action), &StepOutput{}), "rejected", "target_out_of_range")
			empty := s.Clone()
			setItems(t, empty, actor)
			requireOutcome(t, empty.SubmitAction(workCommand(empty, "cmd_nopay000", action), &StepOutput{}), "rejected", "insufficient_resources")
			for _, a := range mustObserve(t, empty, actor).AvailableActions {
				if a.Kind == "water" || a.Kind == "plant" {
					t.Fatal("empty pack", a)
				}
			}
		}
		cmd := workCommand(s, "cmd_notflora", c.ActionParams{WaterParams: &c.WaterParams{TargetEntityID: ptr(c.EntityID(actor))}})
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "unknown_target")
	})
	t.Run("lost sight", func(t *testing.T) {
		for _, action := range []c.ActionParams{flax, water} {
			for _, elapsed := range []int{0, 19} {
				s := gardenWorld(t, 500)
				cmd := workCommand(s, "cmd_latesight", action)
				requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
				before := slices.Clone(items(s, actor))
				step := jobClockStep(t, s)
				for range elapsed {
					step()
				}
				stampTerrain(t, s, cellWrite{C: Cell{8, 3, 7}, M: bt.Stone}, cellWrite{C: Cell{8, 4, 7}, M: bt.Stone})
				out := step()
				requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", "unknown_target")
				if len(out.Events) != 1 || !slices.Equal(before, items(s, actor)) || s.plants.AddedMass != 0 || s.fields.IrrigatedML != 0 {
					t.Fatal(out.Events)
				}
			}
		}
	})

	t.Run("natural arrival precedes completion", func(t *testing.T) {
		s := gardenPlot(t, 500, true)
		s.EnableLabTransfers()
		step := jobClockStep(t, s)
		for s.Tick < 2980 {
			step()
		}
		cmd := workCommand(s, "cmd_arrivals", flax)
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		for s.Tick < 2999 {
			step()
		}
		restored := requireRestores(t, s, "before natural release")
		restored.EnableLabTransfers()
		out := step()
		if after := jobClockStep(t, restored)(); !reflect.DeepEqual(after.Events, out.Events) || mustHash(t, s) != mustHash(t, restored) {
			t.Fatal("restart diverged")
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", "precondition_failed")
		var natural int
		s.VisitSeedTransfers(func(x SeedTransfer) {
			if x.Cause == "sow" {
				t.Fatal("charged rejected seed")
			}
			if x.Cause == "release" && x.Target.Support == bed {
				if x.Parent != "ent_parent" || x.Target.Ordinal != 0 || x.Count != 1 || !s.HasSeed(x.Target) {
					t.Fatal(x)
				}
				natural++
			}
		})
		wild := c.LabTraceSelection{Species: "flora.flax", Support: blockPos(11, 2, 8), CohortTick: 3000}
		if natural != 1 || !s.HasSeed(wild) || itemCount(s.Entity(actor).Inventory, "seed.flax") != 2 || s.plants.AddedMass != 0 || s.plants.AddedNutrients != 0 {
			t.Fatal(s.seedTransitions(), s.plants.Lots)
		}
		requireSoilStep(t, s.checkPlantBalance())
		requireRestores(t, s, "refused paid release")
	})
	t.Run("allowed soils and clear sprout", func(t *testing.T) {
		s := gardenWorld(t, 500)
		for _, item := range []c.Slug{"seed.wheat", "seed.flax"} {
			requireOutcome(t, s.Clone().SubmitAction(workCommand(s, "cmd_dirtsoil", sow(item, 7)), &StepOutput{}), "rejected", "precondition_failed")
			requireOutcome(t, s.Clone().SubmitAction(workCommand(s, "cmd_tilledok", sow(item, 8)), &StepOutput{}), "accepted", "")
		}
		gardenStep(t, s, "cmd_carrotsow", sow("seed.carrot", 7))
		s.VisitSeedTransfers(func(x SeedTransfer) { t.Fatal("live sow receipt", x) })
		stampTerrain(t, s, cellWrite{C: Cell{9, 4, 9}, M: bt.Stone})
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_nosprout", flax), &StepOutput{}), "rejected", "precondition_failed")
	})
	t.Run("physical stock limits", func(t *testing.T) {
		s := gardenWorld(t, 500)
		for _, corrupt := range []func(*plantState){
			func(p *plantState) { p.AddedMass = fieldLimit - 1; p.ExportedMass = fieldLimit - 1 },
			func(p *plantState) { p.AddedNutrients = fieldLimit; p.ExportedNutrients = fieldLimit },
			func(p *plantState) { p.ProducedMass = fieldLimit - p.OpeningMass },
		} {
			w := s.Clone()
			corrupt(w.plants)
			requireOutcome(t, w.SubmitAction(workCommand(w, "cmd_limittest", flax), &StepOutput{}), "rejected", "precondition_failed")
		}
		s.fields.IrrigatedML = fieldLimit - 999
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_limitwet", water), &StepOutput{}), "rejected", "precondition_failed")
	})
	t.Run("microlitres", func(t *testing.T) {
		s := gardenWorld(t, 990)
		p := terrainPatch(t, s, cellOf(bed))
		z := p.zoneAt(cellOf(bed))
		z.WaterRemainderUL = 1
		s.fields.OpeningRemainderUL++
		gardenStep(t, s, "cmd_fractions", water)
		after, _ := s.FieldAt(cellOf(bed))
		if after.WaterML != after.CapacityML-1 || after.WaterRemainderUL != 1 || after.FilmML != 751 {
			t.Fatal(after)
		}
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_less1ml0", water), &StepOutput{}), "rejected", "precondition_failed")
	})
	t.Run("germination", func(t *testing.T) {
		s := gardenWorld(t, 500)
		s.EnableLabTransfers()
		placeCreature(t, s, actor, Cell{22, 3, 20})
		bed := blockPos(22, 2, 22)
		selection := c.LabTraceSelection{Species: "flora.flax", Support: bed, CohortTick: 20}
		gardenStep(t, s, "cmd_paidseed", c.ActionParams{PlantParams: &c.PlantParams{ItemType: "seed.flax", Cell: blockPos(22, 3, 22)}})
		gardenStep(t, s, "cmd_irrigate", c.ActionParams{WaterParams: &c.WaterParams{Cell: &bed}})
		k := bindTestKernel(t, s, productionTestSystems()...)
		var owner c.PlantKey
		for s.Tick < 2*432000 && owner == "" {
			if _, err := k.Step(s); err != nil {
				t.Fatal(err)
			}
			if s.Tick%3000 == 0 {
				s.VisitSeedTransfers(func(x SeedTransfer) {
					if x.Cause == "germination" && x.Contains(selection) {
						owner = x.Owner
					}
				})
			}
		}
		t.Log("germination", s.Tick, owner)
		p, ok := s.plant(owner)
		if !ok || p.Support != bed || p.Species != "flora.flax" || p.Stage != "sprout" || s.HasSeed(selection) {
			t.Fatal(s.Tick, owner, s.plants.Lots)
		}
		requireSoilStep(t, s.checkPlantBalance())
		requireRestores(t, s, "germination")
	})
	t.Run("expiry", func(t *testing.T) {
		s := gardenWorld(t, 0)
		gardenStep(t, s, "cmd_dryseeds", flax)
		// At the existing seed cadence, sample the same dry bed for
		// its full catalog viability. Never promote or shorten a stage.
		dt := int64((SoilSystem{}).Cadence(s)) * s.StepMillis
		for age := int64(0); age < s.bundle.species[selection.Species].ViabilityMs; age += dt {
			if !s.HasSeed(selection) {
				t.Fatal("early expiry", age)
			}
			seedInterval(t, s)
		}
		tr := s.seedTransitions()
		if s.HasSeed(selection) || len(tr) != 1 || tr[0].cause != "expiry" || tr[0].source != selection || s.plants.OnSiteSeedMass != 2 {
			t.Fatal(tr)
		}
		requireSoilStep(t, s.checkPlantBalance())
	})
	t.Run("discovery", func(t *testing.T) {
		s := gardenWorld(t, 500)
		obs := mustObserve(t, s, actor)
		offered := func(kind c.ActionKind) bool {
			return slices.ContainsFunc(obs.AvailableActions, func(a c.AvailableAction) bool { return a.Kind == kind })
		}
		if !offered("plant") || !offered("water") {
			t.Fatal(obs.AvailableActions)
		}
		for _, a := range obs.AvailableActions {
			if a.Kind == "water" && !slices.Equal(a.TargetEntityIDs, []c.EntityID{rootID}) {
				t.Fatal(a)
			}
		}
		placeCreature(t, s, actor, Cell{14, 3, 22})
		obs = mustObserve(t, s, actor)
		if offered("plant") || offered("water") {
			t.Fatal("no usable beds", obs.AvailableActions)
		}
	})
}
