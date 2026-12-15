package world

import (
	"bytes"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world/ckpttest"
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
	s.plants.Lots[1].FirstOrdinal = 4 // younger lot shares opening tick zero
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
		{"recruit on disallowed soil", func(p *plantState) { p.Records[0].Support = blockPos(12, 1, 4) }},
		{"recruit above soil", func(p *plantState) { p.Records[0].Support = blockPos(4, 2, 4) }},
		{"future release", func(p *plantState) { p.Lots[0].Released = s.Tick + 1 }},
		{"seed order", func(p *plantState) { p.Lots[0], p.Lots[1] = p.Lots[1], p.Lots[0] }},
		{"overlapping ordinal", func(p *plantState) { p.Lots[1].FirstOrdinal = 3 }},
		{"ordinal", func(p *plantState) { p.Lots[1].FirstOrdinal = 63 }},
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
	parts := ckpttest.Read(t, raw)
	// Remove the mandatory stream, then the zero stress column.
	rng, err := s.plants.RNG.MarshalBinary()
	if err != nil || !bytes.HasSuffix(parts["plants"], rng) {
		t.Fatalf("expected final PCG stream: %v", err)
	}
	parts["plants"] = parts["plants"][:len(parts["plants"])-len(rng)]
	if err := restoreFields(t, parts, b); err == nil || !strings.Contains(err.Error(), "rng") {
		t.Fatalf("missing RNG: %v", err)
	}
	missing := replacePlantColumn(t, raw, 12, nil)
	if _, err := RestoreCheckpoint(missing, b); err == nil {
		t.Fatal("omitted zero stress counter")
	}
	requireSoilStep(t, restored.transferPlant(stemPool, harvest, plantStock{r.Biomass, r.NutrientReserve}))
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

// A real soil step must never accept stock that the checkpoint cannot represent.
func TestW4PlantStateUptake(t *testing.T) {
	for _, tc := range []struct {
		name     string
		reserves []int64
		fail     bool
	}{
		{"exact fit", []int64{fieldLimit - 2, 1}, false},
		{"combined overflow", []int64{fieldLimit - 1, 1}, true},
		{"saturated owner", []int64{fieldLimit}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			m.Clock.StartTimeOfDay = 0.5
			m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
			cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "flora.test", Footprint: c.GridFootprint{Width: 1, Depth: 1}})
			var entities []c.Entity
			for i := range tc.reserves {
				entities = append(entities, c.Entity{ID: []c.EntityID{"ent_first", "ent_second"}[i], Kind: c.EntityKindFlora, AssetID: "flora.test", Transform: c.Transform{Position: c.Vec3{X: -7.75, Y: 1, Z: 0.75 + float64(i)*0.5}}})
			}
			seedAdjacentTestPlants(t, &m, entities)
			for i, n := range tc.reserves {
				m.Vegetation.Founders[i].NutrientReserve = n
			}
			s := liquidTestState(t, m, cat, fieldTestFill, nil, entities...)
			r := &s.weather.Regions[0]
			r.HumidityPermille, r.TemperatureDeciC, r.CloudPermille = 1000, 220, 0
			terrainPatch(t, s, Cell{1, 1, 1}).Zones[0].TempDeciC = 300
			// Make the last owner due for uptake. A full owner must not
			// withdraw, even if a whole unit falls due.
			s.plants.Records[len(tc.reserves)-1].NutrientRemainder = s.Clock.DayLengthMillis*1000 - 1
			s.Tick = c.Tick((SoilSystem{}).Cadence(s)) - 1
			k, err := NewKernel(s, []System{SoilSystem{}})
			if err != nil {
				t.Fatal(err)
			}
			before := mustHash(t, s)
			staged := s.Clone()
			_, err = k.Step(staged)
			if tc.fail {
				if err == nil {
					t.Fatal("committed overflow", staged.fields.UptakeNutrients)
				}
				if mustHash(t, s) != before || staged.fields.UptakeNutrients != 0 || staged.fields.UptakeML != 0 {
					t.Fatal("overflow changed stocks")
				}
				requireRestores(t, s, "before failed uptake")
				return
			}
			want := int64(1)
			if len(tc.reserves) == 1 {
				want = 0
			}
			if err != nil || staged.fields.UptakeNutrients != want {
				t.Fatal(err, staged.fields.UptakeNutrients, staged.plants.Records, staged.Tick)
			}
			requireRestores(t, staged, "exact nutrient fit")
		})
	}
}
