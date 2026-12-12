package world

import (
	"bytes"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func TestW4PlantState(t *testing.T) {
	m, w := bt.Island(t)
	_, entities := loadIsland(t)
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	f := m.Vegetation.Founders[0]
	m.Vegetation.SeedLots = []c.SeedLot{{Support: f.Support, Species: f.Species, Count: 2}}
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, entities)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = RestoreCheckpoint(patchCheckpoint(t, raw, "version", 10), b); err == nil {
		t.Error("accepted format 10")
	}
	for _, tc := range []struct {
		name   string
		change func(*plantState)
	}{
		{"tampered opening", func(p *plantState) { p.OpeningMass++; p.Records[0].Biomass++ }},
		{"stock", func(p *plantState) { p.Records[0].Biomass++ }},
		{"nutrients", func(p *plantState) { p.Records[0].NutrientReserve++ }},
		{"duplicate support", func(p *plantState) { p.Records[1].Support = p.Records[0].Support }},
		{"mixed owners", func(p *plantState) { p.Records[2].ID = "scn_000001" }},
		{"age", func(p *plantState) { p.Records[1].AgeMS = fieldLimit }},
		{"seed", func(p *plantState) { p.Lots[0].AgeMs = fieldLimit }},
		{"asset", func(p *plantState) { p.Records[0].AssetID = "invalid" }},
		{"order", func(p *plantState) { p.Records[0], p.Records[1] = p.Records[1], p.Records[0] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clone := s.Clone()
			clone.plants.detach()
			tc.change(clone.plants)
			raw, err := clone.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(raw, b); err == nil {
				t.Fatal("restored corrupt population")
			}
		})
	}
	before := mustHash(t, s)
	clone := s.Clone()
	clone.plants.detach()
	clone.plants.Lots[0].Count++
	clone.plants.Records[0].Products[0].Quantity++
	clone.plants.Records[0].WaterRemainder++
	if mustHash(t, s) != before || mustHash(t, clone) == before {
		t.Fatal("shared plant state")
	}
}

func TestW4PlantStateAllocator(t *testing.T) {
	m, cat := fieldTestInputs(t)
	cfg := readWorldJSON[c.WorldManifest](t, "../../worlds/fieldlab/manifest.json").Vegetation
	sp := cfg.Species[0]
	sp.AllowedSoils = []c.BlockMaterialSlug{"dirt"}
	sp.Stages[2].Opening = &c.StageOpening{AgeMs: 100, ConditionPermille: 700, Biomass: 10, NutrientReserve: 2, Products: []c.ItemStack{}}
	m.Vegetation.Species = []c.SpeciesProfile{sp}
	m.Vegetation.SeedLots = []c.SeedLot{
		{Support: blockPos(1, 1, 1), Species: sp.Slug, Count: 2, AgeMs: 100},
		{Support: blockPos(1, 1, 1), Species: sp.Slug, Count: 1, AgeMs: 200},
	}
	cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "flora.carrot", Footprint: c.GridFootprint{Width: 2, Depth: 2}})
	m.Scenery = []c.SceneryKind{{Kind: "scenery.crop", AssetIDs: []c.Slug{"flora.carrot"}, Support: "ground", Species: &sp.Slug}}
	w := bt.World(m.Blocks, fieldTestFill, nil, nil)
	w.WorldID = m.WorldID
	w.Props = []c.StaticProp{{ID: "scn_999999", AssetID: "flora.carrot", X: -7.75, Y: 1, Z: 0.25}}
	bt.Reseal(&w)
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.nextPlantID()
	if err != nil {
		t.Fatal(err)
	}
	if got != "scn_1000000" {
		t.Fatal(got)
	}
	before := mustHash(t, s)
	clone := s.Clone()
	if clone.plants.RNG.Uint64() != NewRand(s.Seed^0x57445f706c616e74).Uint64() || mustHash(t, s) != before || mustHash(t, clone) == before {
		t.Fatal("wrong or shared stream")
	}
	s = clone
	s.plants.detach()
	r := &s.plants.Records[0]
	s.setScenery(0, sceneryState{Cleared: true})
	s.plants.Lots[0].FirstOrdinal, s.plants.Lots[0].SuitableMS = 3, 30
	r.ID = c.PlantKey(got)
	r.Biomass--
	r.ProductionRemainder, r.ProgressRemainder, r.MaintenanceRemainder = 1, 2, 3
	s.plants.Litter = []plantLitter{{Support: r.Support, Species: r.Species, Mass: 1, AgeMS: 3, MassRemainder: 3}}
	restored := requireRestores(t, s, "recruit beside a cleared original")
	if restored.plants.RNG.Uint64() != s.plants.RNG.Uint64() || !restored.isCleared(0) {
		t.Fatal("lost stream or cleared prop")
	}
	for _, tc := range []struct {
		name   string
		change func(*plantState)
	}{
		{"future release", func(p *plantState) { p.Lots[0].Released = s.Tick + 1 }},
		{"seed order", func(p *plantState) { p.Lots[0], p.Lots[1] = p.Lots[1], p.Lots[0] }},
		{"ordinal", func(p *plantState) { p.Lots[1].FirstOrdinal = 63 }},
		{"missing RNG", func(p *plantState) { p.RNG = nil }},
		{"regressed", func(p *plantState) { p.NextOrdinal = 1000000 }},
		{"out of range", func(p *plantState) { p.NextOrdinal = 1000000000000000 }},
		{"cleared", func(p *plantState) { p.Records[0].ID = "scn_999999" }},
		{"unknown", func(p *plantState) { p.Records[0].ID = "scn_000001" }},
		{"noncanonical", func(p *plantState) { p.Records[0].ID = "scn_01000000" }},
		{"carry", func(p *plantState) { p.Records[0].ProgressRemainder = sp.Stages[2].DurationMs }},
		{"litter", func(p *plantState) { p.Litter[0].MassRemainder = sp.DecayMs }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clone := s.Clone()
			clone.plants.detach()
			tc.change(clone.plants)
			raw, err := clone.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(raw, b); err == nil {
				t.Fatal("restored corrupt continuation")
			}
		})
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	missing := bytes.Replace(raw, []byte(`"stressMs":0,`), nil, 1)
	if _, err := RestoreCheckpoint(missing, b); err == nil {
		t.Fatal("omitted zero stress counter")
	}
	restored.plants.ExportedMass = r.Biomass
	restored.plants.ExportedNutrients = r.NutrientReserve
	restored.removePlant(r.ID)
	retired := requireRestores(t, restored, "retired recruit")
	if id, err := retired.nextPlantID(); err != nil || id != "scn_1000001" || len(retired.scenery) != 1 {
		t.Fatal(id, err, retired.scenery)
	}
	retired.plants.NextOrdinal = 999999999999999
	if _, err := retired.nextPlantID(); err == nil || retired.plants.NextOrdinal != 999999999999999 {
		t.Fatal("allocator wrapped")
	}
}
