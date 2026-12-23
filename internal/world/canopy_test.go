package world

import (
	"math"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func canopyWorld(t *testing.T, shade int64) *State {
	t.Helper()
	s := rootWorld(t, 500, 100, "ent_aaa", "ent_bbb", "ent_ccc")
	s.weather.Regions[0].CloudPermille = 266
	s.weather.Regions[0].HumidityPermille = 400
	sp := s.bundle.species[s.plants.Records[0].Species]
	for i := range sp.Stages {
		sp.Stages[i].Width, sp.Stages[i].Depth = 1, 1
	}
	sp.stages["withered"].Height = 1
	for i, stage := range []c.GrowthStage{"sprout", "young", "mature"} {
		p := &s.plants.Records[i]
		p.enter(sp, stage)
		st := sp.stages[stage]
		st.CanopyRadius, st.Height, st.ShadePermille = 3, int64(i+1), []int64{90, 160, shade}[i]
		p.projectEntity(s.Entity(c.EntityID(p.ID)), sp)
	}
	s.invalidateProjection()
	return s
}

func TestW4Canopy(t *testing.T) {
	s := canopyWorld(t, 540)
	bed := Cell{1, 1, 1}
	if f, _ := s.FieldAt(bed); f.LightPermille != 800 {
		t.Fatal(f)
	}
	if got := s.plantLight(bed, 1, "ent_aaa"); got != 240 {
		t.Fatal(got)
	}
	if got := s.plantLight(bed, 2, "ent_ccc"); got != 800 {
		t.Fatal("self or equal height", got)
	}
	writeCell(s, Cell{1, 5, 3}, bt.Plank)
	if got := s.plantLight(bed, 1, "ent_aaa"); got != 672 {
		t.Fatal("separate roof", got)
	}
	writeCell(s, Cell{1, 5, 1}, bt.Plank)
	if got := s.plantLight(bed, 1, "ent_aaa"); got != 0 {
		t.Fatal("brightened roof", got)
	}
}

func TestW4CanopyOpening(t *testing.T) {
	a, b := canopyWorld(t, 540), canopyWorld(t, 0)
	for _, s := range []*State{a, b} {
		p := &s.plants.Records[2]
		p.AgeMS = s.bundle.species[p.Species].MaxAgeMs - 1
		s.admitRain(c.WeatherRegionNorthwest, 1)
		requireSoilStep(t, s.exchangeSoil(300000))
		if err := s.vegetationStep(&StepOutput{}); err != nil {
			t.Fatal(err)
		}
	}
	x, y := a.fields, b.fields
	if x.SoilEvaporationML+x.FilmEvaporationML == 0 || x.AdmittedRainML == 0 || x.AdmittedRainML != y.AdmittedRainML || x.SoilEvaporationML != y.SoilEvaporationML || x.FilmEvaporationML != y.FilmEvaporationML {
		t.Fatal("shade changed hydrology")
	}
	p := &a.plants.Records[0]
	if p.EffectiveLightPermille != 240 || p.WaterRequestedML >= b.plants.Records[0].WaterRequestedML || a.plants.Records[2].Stage != "withered" {
		t.Fatal(p.RootSample)
	}
	requireSoilStep(t, a.allocateRoots(300000))
	if p.EffectiveLightPermille != 672 {
		t.Fatal("stale crown", p.RootSample)
	}
}

// A one-block stem can advance to a three-block wide trunk. All other
// conditions, including the existing seed mass, suffice for growth.
func trunkWorld(t *testing.T, seedX int64) *State {
	t.Helper()
	lots := []c.SeedLot{{Support: blockPos(7, 1, 8), Count: 1}}
	if seedX != 0 {
		lots = append(lots, c.SeedLot{Support: blockPos(seedX, 1, 8), Count: 1})
	}
	s := seedWorld(t, lots...)
	l := &s.plants.Lots[0]
	sp := s.bundle.species[l.Species]
	asset := s.bundle.assets["flora.carrot"]
	asset.blocks = true
	s.bundle.assets["flora.carrot"] = asset
	for i := range sp.Stages {
		sp.Stages[i].Width, sp.Stages[i].Depth = 1, 1
	}
	sp.stages["sprout"].MinimumMass = 2
	sp.stages["young"].Width, sp.stages["young"].Height = 3, 4
	for i := range s.plants.Lots {
		l := &s.plants.Lots[i]
		l.SuitableMS = sp.stages["seed"].DurationMs - 600000
		if l.Support.X == 7 {
			l.SuitableMS += 300000
		}
		l.AgeMs = l.SuitableMS
	}
	seedInterval(t, s)
	if len(s.plants.Records) != 1 {
		t.Fatal("no opening stem")
	}
	s.plants.Records[0].ProgressPermille = 1000
	requireSoilStep(t, s.allocateRoots(300000))
	return s
}

func TestW4CanopyContest(t *testing.T) {
	for _, x := range []int64{6, 8} {
		s := trunkWorld(t, x)
		before := s.plants.NextOrdinal
		seedInterval(t, s)
		if x == 6 {
			if len(s.plants.Records) != 2 || s.plants.Records[0].Stage != "sprout" || s.plants.Records[0].LimitingFactor != "blocked" || !blockNav(t, s).Standable(Cell{8, 2, 8}) {
				t.Fatal("earlier recruit must deny entire expansion")
			}
		} else if len(s.plants.Records) != 1 || s.plants.Records[0].Stage != "young" || len(s.plants.Lots) != 1 || s.plants.Lots[0].Count != 1 || s.plants.NextOrdinal != before {
			t.Fatal("earlier expansion must preserve losing seed")
		}
		requireRestores(t, s, "joint claims")
	}
}

func TestW4CanopyMovingEdge(t *testing.T) {
	s := trunkWorld(t, 0)
	nav := blockNav(t, s)
	actor := creatureAt("ent_mover", Cell{8, 2, 8})
	actor.AssetID = "creature.test"
	actor.Transform.Position = nav.Centre(Cell{8, 2, 8})
	actor.Transform.Position.X += 0.249
	if err := s.Insert(actor); err != nil {
		t.Fatal(err)
	}
	seedInterval(t, s)
	mover := s.Entity(actor.ID)
	if mover.Transform.Position != actor.Transform.Position || s.plants.Records[0].Stage != "sprout" || !blockNav(t, s).Standable(Cell{6, 2, 8}) {
		t.Fatal("trunk grew across moving creature")
	}
	mover.Transform.Position.X += 0.002
	requireSoilStep(t, s.allocateRoots(300000))
	seedInterval(t, s)
	for _, state := range []*State{s, requireRestores(t, s, "expanded")} {
		if !nav.Standable(Cell{8, 2, 8}) || blockNav(t, state).Standable(Cell{8, 2, 8}) || !state.placementBlocked(blockPos(6, 5, 8), "") {
			t.Fatal("stale trunk occupancy")
		}
		eye := state.eyePosition(mover.Transform.Position)
		if state.lineOfSight(eye, Cell{5, 3, 8}) || !state.visiblePivot(eye, nav.Centre(Cell{7, 2, 8})) {
			t.Fatal("incorrect trunk sight")
		}
	}
}

func TestW4CanopyForcedStages(t *testing.T) {
	for _, stage := range []c.GrowthStage{"withered", "mature"} {
		s := growthWorld(t, "perennial")
		sp := s.bundle.species[s.plants.Lots[0].Species]
		sp.stages[stage].Height++
		if err := s.bundle.compileSpecies(); err == nil {
			t.Fatal("unchecked forced expansion", stage)
		}
	}
}

func TestW4CanopyReplan(t *testing.T) {
	s := trunkWorld(t, 0)
	s.bundle.manifest.Actions = append(s.bundle.manifest.Actions, c.ActionDefinition{Kind: c.ActionKindMoveTo, MaxDurationMillis: 90000})
	nav := blockNav(t, s)
	actor := creatureAt("ent_000001", Cell{8, 2, 4})
	actor.AssetID = "creature.test"
	actor.Transform.Position = nav.Centre(Cell{8, 2, 4})
	actor.Creature.MaxSpeedMetersPerSecond = .12
	if err := s.Insert(actor); err != nil {
		t.Fatal(err)
	}
	goal := nav.Centre(Cell{8, 2, 12})
	cmd := walkCommand("cmd_trunk001", goal.X, goal.Z)
	cmd.ObservedTick, cmd.ExpiresAtTick = s.Tick, s.Tick+2
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), c.ActionStatusAccepted, "")
	stepActions(t, s)
	before := s.Entity(actor.ID).Transform.Position
	if err := s.vegetationStep(&StepOutput{}); err != nil {
		t.Fatal(err)
	}
	restored := requireRestores(t, s, "mid-walk growth")
	for _, state := range []*State{s, restored} {
		stepActions(t, state)
		nav := blockNav(t, state)
		if len(state.actions) != 1 || nav.Standable(Cell{8, 2, 8}) {
			t.Fatal("expected an active detour")
		}
		for _, point := range state.actions[0].Move.Waypoints {
			if cell, _ := nav.CellAt(point); !nav.Standable(cell) {
				t.Fatal("stale path through trunk", cell)
			}
		}
		after := state.Entity(actor.ID).Transform.Position
		if math.Abs(math.Hypot(after.X-before.X, after.Z-before.Z)-.12) > 1e-9 {
			t.Fatal("recentered", before, after)
		}
		for i := 0; i < 80 && len(state.actions) > 0; i++ {
			stepActions(t, state)
		}
		outcome, _ := state.Commands.Outcome(cmd.CommandID)
		requireOutcome(t, outcome, c.ActionStatusCompleted, "")
	}
	if mustHash(t, s) != mustHash(t, restored) {
		t.Fatal("detour drift")
	}
}

func TestW4CanopySeedAndStructure(t *testing.T) {
	s := trunkWorld(t, 8)
	p := &s.plants.Records[0]
	sp := s.bundle.species[p.Species]
	st := sp.stages["sprout"]
	st.CanopyRadius, st.ShadePermille = 2, 1000
	s.invalidateProjection()
	l := &s.plants.Lots[0]
	before := l.SuitableMS
	// Block only the far upper corner after sampling.
	s.sampleSeedBeds()
	writeCell(s, Cell{6, 5, 8}, bt.Plank)
	if err := s.vegetationStep(&StepOutput{}); err != nil {
		t.Fatal(err)
	}
	if p.Stage != "sprout" || p.LimitingFactor != "blocked" || l.SuitableMS != before || l.opening.LightPermille != 0 {
		t.Fatal("ignored shade or lateral headroom", l, p.Stage)
	}
}

// The export's visual box is larger than the physical stem. Moving a
// quarter-turn pivot across the half-block boundary changes the snapped
// minimum of its even extent.
func TestW4CanopyAdoption(t *testing.T) {
	m, cat := fieldTestInputs(t)
	sp := readWorldJSON[c.WorldManifest](t, "../../worlds/fieldlab/manifest.json").Vegetation.Species[0]
	sp.AllowedSoils = []c.BlockMaterialSlug{"dirt"}
	for i := range sp.Stages {
		sp.Stages[i].Depth = 1
	}
	sp.Stages[2].Opening = &c.StageOpening{AgeMs: 100, ConditionPermille: 700, Biomass: 10, NutrientReserve: 2, Products: []c.ItemStack{}}
	m.Vegetation.Species = []c.SpeciesProfile{sp}
	cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "flora.carrot", Footprint: c.GridFootprint{Width: 4, Depth: 4}, BlocksNavigation: true})
	m.Scenery = []c.SceneryKind{{Kind: "scenery.crop", AssetIDs: []c.Slug{"flora.carrot"}, Support: "ground", Species: &sp.Slug, BlocksWalking: true, BlocksBuilding: true}}
	w := bt.World(m.Blocks, fieldTestFill, nil, nil)
	w.WorldID = m.WorldID
	w.Props = []c.StaticProp{{ID: "scn_000011", AssetID: "flora.carrot", X: -5.75, Y: 1, Z: 2.1, Rotation: 1}}
	bt.Reseal(&w)
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []*State{s, requireRestores(t, s, "adopted pivot")} {
		n := blockNav(t, state)
		if n.Standable(Cell{5, 2, 4}) || n.Standable(Cell{5, 2, 5}) || !n.Standable(Cell{5, 2, 6}) || !n.Standable(Cell{4, 2, 5}) || state.placementBlocked(blockPos(4, 2, 5), "") {
			t.Fatal("pivot or duplicate prop occupancy")
		}
	}
}

func TestW4CanopyNamedEdge(t *testing.T) {
	s := rootWorld(t, 500, 100, rootID)
	p := &s.plants.Records[0]
	sp := s.bundle.species[p.Species]
	// Only the visual asset extends over the edge. The stage still fits.
	sp.stages["young"].Assets = []c.Slug{"flora.large"}
	s.bundle.assets["flora.large"] = assetFootprint{blocks: true, size: c.GridFootprint{Width: 6, Depth: 6}, top: 3}
	p.ProgressPermille = 1000
	requireSoilStep(t, s.allocateRoots(300000))
	if err := s.vegetationStep(&StepOutput{}); err != nil {
		t.Fatal(err)
	}
	if p.Stage != "young" || p.AssetID != "flora.large" || blockNav(t, s).Standable(Cell{1, 2, 1}) {
		t.Fatal("missing trunk")
	}
	restored := requireRestores(t, s, "edge variant")
	if blockNav(t, restored).Standable(Cell{1, 2, 1}) {
		t.Fatal("restored stem lost occupancy")
	}
}

func TestW4CanopyForcedVariants(t *testing.T) {
	for _, tc := range []struct{ from, to c.GrowthStage }{{"young", "withered"}, {"fruiting", "mature"}} {
		t.Run(string(tc.to), func(t *testing.T) {
			s := growthWorld(t, "perennial")
			b := s.bundle
			sp := b.species[s.plants.Lots[0].Species]
			passable := b.assets["flora.carrot"]
			b.assets["flora.low"] = passable
			b.assets["flora.soft"] = passable
			trunk := passable
			trunk.blocks = true
			b.assets["flora.trunk"] = trunk
			// Reordering shared variants retains identity, even if their
			// navigation flags differ. This profile must remain legal.
			sp.stages[tc.from].Assets = []c.Slug{"flora.carrot", "flora.trunk"}
			sp.stages[tc.to].Assets = []c.Slug{"flora.trunk", "flora.carrot"}
			if err := b.compileSpecies(); err != nil {
				t.Fatal("retained variants", err)
			}
			// The third variant wraps to the blocking first slot. This would
			// strand an actor on the previously walkable stem.
			sp.stages[tc.from].Assets = []c.Slug{"flora.carrot", "flora.low", "flora.soft"}
			if err := b.compileSpecies(); err == nil {
				t.Fatal("forced transition can become blocking", tc)
			}
		})
	}
}
