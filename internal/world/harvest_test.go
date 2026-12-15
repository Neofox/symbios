package world

import (
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func harvestWorld(t *testing.T) *State {
	t.Helper()
	return harvestWorldWithSoil(t, 0)
}

func harvestWorldWithSoil(t *testing.T, nutrients int64) *State {
	t.Helper()
	return workWorldWith(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
		m.Clock.StartTimeOfDay = 0.5
		m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
		m.Soil.Profiles = []c.SoilProfile{{Material: "stone", CapacityMm: 100, InitialFillPermille: 500, Nutrients: nutrients}}
		sp := readWorldJSON[c.WorldManifest](t, "../../worlds/fieldlab/manifest.json").Vegetation.Species[0]
		sp.AllowedSoils = []c.BlockMaterialSlug{"stone"}
		sp.ReproductiveMode = "perennial"
		sp.SeedsPerRelease = 0 // Deliberately sterile selector fixture.
		for i := range sp.Stages {
			sp.Stages[i].Assets = []c.Slug{"test.tree"}
			sp.Stages[i].Opening = nil
		}
		sp.Stages[4].Opening = &c.StageOpening{AgeMs: 100, ConditionPermille: 700, Biomass: 10, NutrientReserve: 2, Products: []c.ItemStack{stack("food.nut", 2), stack("material.sap", 3), stack("block.log", 1), stack("material.bark", 2)}}
		sp.Yields = []c.PlantYield{
			{ItemType: "food.nut", Mode: "gather", Stages: []c.GrowthStage{"young", "fruiting"}, Quantity: 2, DurationMs: 500, MassCost: 2, NutrientCost: 1},
			{ItemType: "material.sap", Mode: "gather", Stages: []c.GrowthStage{"fruiting", "mature"}, Quantity: 3, DurationMs: 700, MassCost: 3, NutrientCost: 1},
			{ItemType: "block.log", Mode: "clear", Stages: []c.GrowthStage{"fruiting", "mature"}, Quantity: 1, DurationMs: 600, MassCost: 4, NutrientCost: 2},
			{ItemType: "material.bark", Mode: "clear", Stages: []c.GrowthStage{"fruiting", "mature"}, Quantity: 2, DurationMs: 600, MassCost: 1, NutrientCost: 1},
		}
		m.Scenery[0].Species, m.Scenery[0].Clear = &sp.Slug, nil
		m.Vegetation.Species = []c.SpeciesProfile{sp}
		m.Vegetation.SeedLots = []c.SeedLot{{Support: blockPos(6, 2, 9), Species: sp.Slug, Count: 2}}
	})
}

func pickProduct(id c.SceneryID, item c.Slug) c.ActionParams {
	a := gatherAction(id)
	a.GatherParams.ItemType = &item
	return a
}

func TestW4Harvest(t *testing.T) {
	const id = "scn_000001"
	const actor = "ent_000001"
	t.Run("vanished fruit", func(t *testing.T) {
		s := harvestWorld(t)
		cmd := workCommand(s, "cmd_pickfruit", pickProduct(id, "food.nut"))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		stepActions(t, s)
		s = requireRestores(t, s, "mid harvest")
		p := &s.plants.Records[0]
		sapBefore := p.quantity("material.sap")
		p.ProgressPermille = 1000
		requireSoilStep(t, s.vegetationStep(&StepOutput{}))
		for len(s.actions) > 0 {
			stepActions(t, s)
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", "depleted")
		sapAfter := s.plants.Records[0].quantity("material.sap")
		credited := len(items(s, actor))
		if sapAfter != sapBefore || credited != 0 {
			t.Fatal("substituted product")
		}
		requireSoilStep(t, s.checkPlantBalance())
		sc := observedScenery(t, mustObserve(t, s, actor), id)
		if !slices.Equal(sc.Products, []c.PlantProduct{{ItemType: "material.sap", Fill: "full"}}) {
			t.Fatal(sc)
		}
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_ambiguous", gatherAction(id)), &StepOutput{}), "rejected", "invalid_params")
	})
	t.Run("tap and retry", func(t *testing.T) {
		s := harvestWorld(t)
		a := pickProduct(id, "material.sap")
		a.GatherParams.MaxQuantity = ptr(int64(2))
		cmd := workCommand(s, "cmd_pickstock", a)
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		*a.GatherParams.ItemType = "food.nut"
		*a.GatherParams.MaxQuantity = 1
		stepActions(t, s)
		restored := requireRestores(t, s, "mid tap")
		for len(s.actions) > 0 {
			if !reflect.DeepEqual(stepActions(t, s), stepActions(t, restored)) {
				t.Fatal("diverged")
			}
		}
		if s.Tick != 7 || mustHash(t, s) != mustHash(t, restored) {
			t.Fatal("duration or restart", s.Tick)
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "completed", "")
		if !s.SubmitAction(cmd, &StepOutput{}).Replayed || !slices.Equal(items(s, actor), []c.ItemStack{stack("material.sap", 2)}) || s.plants.HarvestedMass != 6 || s.plants.HarvestedNutrients != 2 {
			t.Fatal(items(s, actor), s.plants.plantFlows)
		}
		obs := mustObserve(t, s, actor)
		sc := observedScenery(t, obs, id)
		if _, offered := actionTargets(obs, "craft"); offered {
			t.Fatal("no recipe uses the two sap units alone")
		}
		if !sc.Clearable || !sc.Gatherable || sc.Stage == nil || *sc.Stage != "fruiting" || sc.Condition == nil || !slices.Equal(sc.Products, []c.PlantProduct{{ItemType: "food.nut", Fill: "full"}, {ItemType: "material.sap", Fill: "partial"}}) || len(obs.AvailableActions) != 5 {
			t.Fatal(sc, obs.AvailableActions)
		}
		patch, _ := s.fieldColumn(6, 9)
		zone := patch.zoneAt(Cell{6, 2, 9})
		zone.Nutrients++
		if !reflect.DeepEqual(obs, mustObserve(t, s, actor)) {
			t.Fatal("hidden reserve exposed")
		}
		zone.Nutrients--
		requireSoilStep(t, s.checkPlantBalance())
		requireRestores(t, s, "harvested")
	})
	t.Run("visibility", func(t *testing.T) {
		s := harvestWorld(t)
		for y := 3; y < 7; y++ {
			writeCell(s, Cell{7, y, 8}, bt.Plank)
			writeCell(s, Cell{7, y, 9}, bt.Plank)
		}
		if slices.Contains(sceneryIDs(mustObserve(t, s, actor)), id) {
			t.Fatal("through wall")
		}
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_wallstock", pickProduct(id, "material.sap")), &StepOutput{}), "rejected", "unknown_target")
		for y := 3; y < 7; y++ {
			writeCell(s, Cell{7, y, 8}, bt.Air)
			writeCell(s, Cell{7, y, 9}, bt.Air)
		}
		requireOutcome(t, runAction(t, s, workCommand(s, "cmd_doorstock", pickProduct(id, "food.nut"))), "completed", "")
		if s.plants.Records[0].quantity("food.nut") != 1 {
			t.Fatal("default limit")
		}
		placeCreature(t, s, actor, Cell{18, 3, 8})
		sc := observedScenery(t, mustObserve(t, s, actor), id)
		if sc.Gatherable || sc.Clearable || len(sc.Products) != 0 {
			t.Fatal("remote stock", sc)
		}
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_farstock", pickProduct(id, "food.nut")), &StepOutput{}), "rejected", "target_out_of_range")
	})
	t.Run("recheck before start", func(t *testing.T) {
		s := harvestWorld(t)
		cmd := workCommand(s, "cmd_shortstock", pickProduct(id, "food.nut"))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		placeCreature(t, s, actor, Cell{18, 3, 8})
		stepActions(t, s)
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", "target_out_of_range")
		requireSoilStep(t, s.checkPlantBalance())
	})
	t.Run("late overflow", func(t *testing.T) {
		s := harvestWorld(t)
		s.plants.ExportedMass = fieldLimit - 4
		before := mustHash(t, s)
		pools := s.plants.pools
		if s.clearPlant(id) == nil || mustHash(t, s) != before || s.plants.pools != pools {
			t.Fatal("partial clear")
		}
	})
	t.Run("capacity", func(t *testing.T) {
		s := harvestWorld(t)
		cmd := workCommand(s, "cmd_fullstock", pickProduct(id, "material.sap"))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		stepActions(t, s)
		setItems(t, s, actor, fullStacks(16)...)
		for len(s.actions) > 0 {
			stepActions(t, s)
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", "inventory_full")
		if s.plants.HarvestedMass != 0 || s.plants.Records[0].quantity("material.sap") != 3 {
			t.Fatal("debit on failure")
		}
	})
	t.Run("clear and reuse", func(t *testing.T) {
		s := harvestWorld(t)
		s.plantSpace()
		s.plantMask()
		source := s.Clone()
		requireOutcome(t, runAction(t, s, workCommand(s, "cmd_fellstock", clearAction(id))), "completed", "")
		if !slices.Equal(items(s, actor), []c.ItemStack{stack("block.log", 1), stack("material.bark", 2)}) || len(s.plantSpace().boxes) != 0 || !s.isCleared(0) || s.plants.HarvestedMass != 6 || s.plants.HarvestedNutrients != 4 || s.plants.pools[litterPool] != (plantStock{23, 7}) || !reflect.DeepEqual(s.plants.Lots, source.plants.Lots) || len(source.plantSpace().boxes) != 1 {
			t.Fatal("clear", s.plants, items(s, actor))
		}
		requireSoilStep(t, s.checkPlantBalance())
		s = requireRestores(t, s, "cleared")
		s.plants.Lots[0].AgeMs = s.bundle.species[s.plants.Lots[0].Species].stages["seed"].DurationMs
		s.plants.Lots[0].SuitableMS = s.bundle.species[s.plants.Lots[0].Species].stages["seed"].DurationMs
		seedInterval(t, s)
		if len(s.plants.Records) != 1 || s.plants.Records[0].ID == id {
			t.Fatal("no successor", s.plants.Lots, s.plants.transitions)
		}
		child := c.SceneryID(s.plants.Records[0].ID)
		observedScenery(t, mustObserve(t, s, actor), child)
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_premature", clearAction(child)), &StepOutput{}), "rejected", "not_clearable")
		// Pay for the successor's first nut using its seed reserves.
		sp := s.bundle.species[s.plants.Records[0].Species]
		requireSoilStep(t, s.reserveStage(growthIntent{stage: sp.stages["young"], products: []c.ItemStack{stack("food.nut", 1)}, cost: plantStock{2, 1}}))
		s.invalidateProjection()
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_stalestock", pickProduct(id, "food.nut")), &StepOutput{}), "rejected", "already_cleared")
		requireOutcome(t, runAction(t, s, workCommand(s, "cmd_childstock", pickProduct(child, "food.nut"))), "completed", "")
		if itemCount(s.Entity(actor).Inventory, "food.nut") != 1 || observedScenery(t, mustObserve(t, s, actor), child).Gatherable {
			t.Fatal("successor not depleted")
		}
		requireSoilStep(t, s.checkPlantBalance())
		requireRestores(t, s, "harvested successor")
	})
}

func TestW41ClearAfterRootUptake(t *testing.T) {
	s := harvestWorldWithSoil(t, 10)
	k := bindTestKernel(t, s)
	cadence := c.Tick((SoilSystem{}).Cadence(s))
	s.Tick = cadence
	requireSoilStep(t, s.allocateRoots(millisPerHour))
	before := s.LabTickReading()
	if before.RootWaterML == 0 || before.RootNutrients == 0 {
		t.Fatal("expected root withdrawals", before.RootWaterML, before.RootNutrients)
	}
	requireSoilStep(t, s.clearPlant("scn_000001"))
	after := s.LabTickReading()
	if after.RootWaterML != before.RootWaterML || after.RootNutrients != before.RootNutrients {
		t.Errorf("lost withdrawals on clear: %d/%d, want %d/%d", after.RootWaterML, after.RootNutrients, before.RootWaterML, before.RootNutrients)
	}
	s.Tick = 2*cadence - 1
	if _, err := k.Step(s); err != nil {
		t.Fatal(err)
	}
	if next := s.LabTickReading(); next.RootWaterML != 0 || next.RootNutrients != 0 {
		t.Fatal("carried a removed plant's withdrawals into the next interval")
	}
}
