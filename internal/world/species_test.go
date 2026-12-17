package world

import (
	"math"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func TestW4Species(t *testing.T) {
	t.Run("barren", func(t *testing.T) {
		s := navFloor(t, 16)
		w, err := s.BlockWorld(nil)
		if err != nil || len(w.Plants) != 0 {
			t.Fatal(w.Plants, err)
		}
	})
	t.Run("garden", func(t *testing.T) {
		m := readWorldJSON[c.WorldManifest](t, "../../worlds/fieldlab/manifest.json")
		if len(m.Vegetation.Founders) != 1 || m.Vegetation.Founders[0].OwnerID != "ent_garden" {
			t.Fatal("expected one garden founder")
		}
	})
	t.Run("named", func(t *testing.T) {
		s := islandState(t)
		w, err := s.BlockWorld(nil)
		if err != nil || len(w.Plants) != 1181 {
			t.Fatal("expected three named and 1178 scenery plants", len(w.Plants), err)
		}
		for i, id := range []c.PlantKey{"ent_000010", "ent_000011", "ent_000031"} {
			e := s.Entity(c.EntityID(id))
			if w.Plants[i].OwnerID != id || e.Growth == nil || e.Growth.Stage != w.Plants[i].Stage {
				t.Fatal(id)
			}
			p, ok := s.plant(id)
			if !ok {
				t.Fatal(id)
			}
			lab, ok := s.LabPlantAt(e.ID)
			if !ok || lab.Species != p.Species || lab.Stage != p.Stage || lab.AgeMs != p.AgeMS || lab.Biomass != p.Biomass || lab.Support != p.Support {
				t.Fatal("inconsistent private projection", lab)
			}
			ageMS, plantedTick, tick := p.AgeMS, c.Tick(0), s.Tick
			if e.Growth.PlantedTick != nil {
				plantedTick = *e.Growth.PlantedTick
			}
			if ageMS < 0 || plantedTick > tick {
				t.Fatal("future founder")
			}
		}
	})
	m, w := bt.Island(t)
	_, entities := loadIsland(t)
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	if len(m.Vegetation.Species) == 0 {
		t.Fatal("missing profiles")
	}
	for _, tc := range []struct {
		name   string
		change func(*c.VegetationConfig)
	}{
		{"duplicate", func(v *c.VegetationConfig) { v.Species = append(v.Species, v.Species[0]) }},
		{"misplaced support", func(v *c.VegetationConfig) { v.Founders[0].Support = v.Founders[1].Support }},
		{"unknown owner", func(v *c.VegetationConfig) { v.Founders[0].OwnerID = "ent_unknown" }},
		{"unbound", func(v *c.VegetationConfig) { v.Founders = v.Founders[1:] }},
		{"cyclic", func(v *c.VegetationConfig) { v.Species[0].Stages[2].Stage = "sprout" }},
		{"age", func(v *c.VegetationConfig) { v.Founders[0].AgeMs = fieldLimit }},
		{"product", func(v *c.VegetationConfig) { v.Founders[0].Products[0].Quantity = 10000 }},
		{"reserve consumes entire product", func(v *c.VegetationConfig) { y := &v.Species[3].Yields[0]; y.ClearReserve.Quantity = y.Quantity }},
		{"reserve on seed", func(v *c.VegetationConfig) {
			v.Species[0].Yields[0].ClearReserve = &c.PlantClearReserve{Quantity: 1, DurationMs: 3000}
		}},
		{"reserve duration", func(v *c.VegetationConfig) { v.Species[3].Yields[0].ClearReserve.DurationMs = 30001 }},
		{"private nonseed", func(v *c.VegetationConfig) { v.Species[3].Yields[1].Seed = false }},
		{"missing reserve", func(v *c.VegetationConfig) { v.Species[3].Yields = v.Species[3].Yields[:1] }},
		{"zero gather duration", func(v *c.VegetationConfig) { v.Species[0].Yields[0].DurationMs = 0 }},
		{"seed cost", func(v *c.VegetationConfig) { v.Species[0].SeedMass = fieldLimit }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := loadIsland(t)
			tc.change(&m.Vegetation)
			if b, err := NewBundle(m, cat, w, testBundleID); err == nil {
				if _, err := NewState(b, slices.Clone(entities)); err == nil {
					t.Fatal("accepted invalid vegetation")
				}
			}
		})
	}
}

func TestW4SpeciesPublicDigest(t *testing.T) {
	s := islandState(t)
	before, private := s.BlocksFingerprint(), mustHash(t, s)
	staged := s.Clone()
	staged.plants.detach()
	p, ok := staged.plant("ent_000010")
	if !ok {
		t.Fatal("berry not bound")
	}
	p.Biomass++
	staged.invalidateProjection()
	if staged.BlocksFingerprint() != before || mustHash(t, staged) == private || mustHash(t, s) != private {
		t.Fatal("wrong private mass visibility")
	}
	p.Products[0].Quantity = 1
	staged.invalidateProjection()
	if staged.Entities()[1].Resource.Quantity != 1 || s.Entities()[1].Resource.Quantity != 7 || staged.BlocksFingerprint() != before {
		t.Fatal("entity and product band must project the same owner")
	}
	if !staged.Remove("ent_000010") || staged.BlocksFingerprint() == before || s.BlocksFingerprint() != before {
		t.Fatal("stale or shared public projection")
	}
	dry := rootWorld(t, 0, 50, rootID)
	cached := dry.BlocksFingerprint()
	requireSoilStep(t, dry.allocateRoots(millisPerHour))
	if dry.BlocksFingerprint() == cached || dry.publicPlants()[0].Condition != "drooping" {
		t.Fatal("condition change not published")
	}
}

func TestW4SpeciesPropAndLots(t *testing.T) {
	m, cat := fieldTestInputs(t)
	cfg := readWorldJSON[c.WorldManifest](t, "../../worlds/fieldlab/manifest.json").Vegetation
	sp := cfg.Species[0]
	sp.AllowedSoils = []c.BlockMaterialSlug{"dirt"}
	sp.Stages[2].Opening = &c.StageOpening{AgeMs: 100, ConditionPermille: 700, Biomass: 10, NutrientReserve: 2, Products: []c.ItemStack{}}
	m.Vegetation.Species = []c.SpeciesProfile{sp}
	cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "flora.carrot", Footprint: c.GridFootprint{Width: 2, Depth: 2}})
	m.Scenery = []c.SceneryKind{{Kind: "scenery.crop", AssetIDs: []c.Slug{"flora.carrot"}, Support: "ground", Species: &sp.Slug}}
	w := bt.World(m.Blocks, fieldTestFill, nil, nil)
	w.WorldID = m.WorldID
	w.Props = []c.StaticProp{{ID: "scn_999999", AssetID: "flora.carrot", X: -7.75, Y: 1, Z: 0.25}, {ID: "scn_1000000", AssetID: "flora.carrot", X: -6.75, Y: 1, Z: 0.25}}
	bt.Reseal(&w)
	f := cfg.Founders[0]
	f.OwnerID, f.Support = "scn_1000000", blockPos(3, 1, 1)
	m.Vegetation.Founders = []c.PlantFounder{f}
	lot := c.SeedLot{Species: sp.Slug, Support: blockPos(1, 1, 1), Count: 3}
	older := lot
	older.AgeMs = 1000
	m.Vegetation.SeedLots = []c.SeedLot{lot, older, lot}
	start := func() (*State, error) {
		b, err := NewBundle(m, cat, w, testBundleID)
		if err != nil {
			return nil, err
		}
		return NewState(b, nil)
	}
	s, err := start()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.plants.Records) != 2 || s.plants.Records[0].AgeMS != 100 || s.plants.Records[1].AgeMS != f.AgeMs {
		t.Fatal("incorrect prop defaults or override", s.plants.Records)
	}
	if len(s.plants.Lots) != 2 || s.plants.Lots[0].SeedLot != older || s.plants.Lots[1].Count != 6 || s.plants.OpeningMass != 10+f.Biomass+18 || s.plants.OpeningNutrients != 2+f.NutrientReserve+9 {
		t.Fatal("incorrect seed accounting", s.plants)
	}
	requireRestores(t, s, "opening scenery and seeds")
	m.Vegetation.SeedLots[0].Count = 64
	if _, err := start(); err == nil {
		t.Fatal("overfull bed accepted")
	}
	m.Vegetation.SeedLots = []c.SeedLot{}
	m.Vegetation.Founders = []c.PlantFounder{}
	w.Props[1].X = w.Props[0].X
	if _, err := start(); err == nil {
		t.Fatal("two stems accepted on one support")
	}
}

func TestW4SpeciesSuccessionIntervals(t *testing.T) {
	const hour = 3600000
	const viability = 225 * hour // 18.75 twelve-hour world days
	for _, name := range []string{"fieldlab", "island"} {
		m := readWorldJSON[c.WorldManifest](t, "../../worlds/"+name+"/manifest.json")
		for _, sp := range m.Vegetation.Species {
			switch sp.Slug {
			case "flora.shrub", "flora.berry":
				if sp.ViabilityMs != viability {
					t.Errorf("%s %s viability %d", name, sp.Slug, sp.ViabilityMs)
				}
			case "flora.birch", "flora.oak", "flora.maple", "flora.round", "flora.pine", "flora.apple", "flora.plum":
				if !slices.ContainsFunc(sp.Stages, func(p c.StageProfile) bool { return p.Stage == "mature" && p.DurationMs == 144*hour }) {
					t.Errorf("%s %s mature interval", name, sp.Slug)
				}
			}
		}
	}
	// Use occupied soil to keep each lot dormant through the boundary.
	s := islandState(t)
	bundle := *s.bundle
	s.bundle = &bundle
	var lots []c.SeedLot
	for _, slug := range []c.Slug{"flora.shrub", "flora.berry"} {
		i := slices.IndexFunc(s.plants.Records, func(p plantRecord) bool { return p.Species == slug })
		if i < 0 {
			t.Fatal("missing pioneer", slug)
		}
		lots = append(lots, c.SeedLot{Species: slug, Support: s.plants.Records[i].Support, Count: 3, AgeMs: viability - 600000})
	}
	s.bundle.manifest.Vegetation.SeedLots = lots
	if err := s.initPlants(); err != nil {
		t.Fatal(err)
	}
	seedInterval(t, s)
	if len(s.plants.Lots) != 2 || s.plants.OnSiteSeedMass != 0 {
		t.Fatal("premature seed loss")
	}
	seedInterval(t, s)
	if len(s.plants.Lots) != 0 || s.plants.OnSiteSeedMass != 12 || s.plants.OnSiteSeedNutrients != 6 {
		t.Fatalf("expected expired stock in litter, lots=%d, mass=%d, nutrients=%d", len(s.plants.Lots), s.plants.OnSiteSeedMass, s.plants.OnSiteSeedNutrients)
	}
}

func TestW4StemFootprints(t *testing.T) {
	m, cat := fieldTestInputs(t)
	cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "flora.test", Footprint: c.GridFootprint{Width: 1, Depth: 1}})
	// Supports (2,1,2) and (2,1,3) share a crown but not a stem until
	// the first 2x1 stem turns toward +Z. A third sits on the upper deck.
	var entities []c.Entity
	for i, pos := range []c.Vec3{{X: -7.25, Y: 1, Z: .75}, {X: -7.25, Y: 1, Z: 1.25}, {X: -7.25, Y: 3, Z: .75}} {
		entities = append(entities, c.Entity{ID: []c.EntityID{"ent_one", "ent_two", "ent_top"}[i], Kind: c.EntityKindFlora, AssetID: "flora.test",
			Transform: c.Transform{Position: pos}, Growth: &c.Growth{Stage: "mature", Progress: .25}})
	}
	seedAdjacentTestPlants(t, &m, entities)
	w := bt.World(m.Blocks, func(x, y, z int) uint16 {
		if x == 2 && y == 5 && z == 2 {
			return bt.Dirt
		}
		return fieldTestFill(x, y, z)
	}, nil, nil)
	w.WorldID = m.WorldID
	bt.Reseal(&w)
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, entities)
	if err != nil {
		t.Fatal(err)
	}
	staged := requireRestores(t, s, "stacked and adjacent")
	entities[0].Transform.Yaw = math.Pi / 2
	if _, err := NewState(b, entities); err == nil {
		t.Error("accepted overlapping opening stems")
	}
	if !staged.Remove(entities[0].ID) {
		t.Fatal("failed to remove the first stem")
	}
	before := mustHash(t, staged)
	if err := staged.Insert(entities[0]); err == nil {
		t.Fatal("inserted an overlapping stem")
	}
	if mustHash(t, staged) != before {
		t.Fatal("rejected insertion changed the state")
	}
	s.entities["ent_one"].Transform.Yaw = math.Pi / 2
	p, _ := s.plant("ent_one")
	p.Rotation = 1
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(raw, b); err == nil {
		t.Error("restored overlapping stems")
	}
	// The authored pivot can put the extra cell on the other side of
	// the support. Snapping it to the centre would falsely report overlap.
	entities[0].Transform.Position.Z = .6
	if _, err := NewState(b, entities); err != nil {
		t.Fatal(err)
	}
	if err := staged.Insert(entities[0]); err != nil {
		t.Fatal(err)
	}
	requireRestores(t, staged, "reinserted with a non-overlapping pivot")
}
