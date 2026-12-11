package world

import (
	"reflect"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

const rootID contracts.EntityID = "ent_plant"

// One 25 L bed in a translated volume. The clock starts at clear noon,
// the regional air stays at 22 °C and the bed is at its 30 °C target.
func rootWorld(t *testing.T, fill, nutrients int64, ids ...contracts.EntityID) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterCapacityMm, m.Soil.GroundwaterInitialFillPermille = 0, 0
	m.Soil.Profiles[0].InitialFillPermille = fill
	m.Soil.Profiles[0].Nutrients = nutrients
	m.Clock.StartTimeOfDay = 0.5
	m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
	cat.Assets = append(cat.Assets, contracts.AssetDefinition{AssetID: "flora.test", Footprint: contracts.GridFootprint{Width: 1, Depth: 1}})
	var entities []contracts.Entity
	for _, id := range ids {
		entities = append(entities, contracts.Entity{
			ID: id, Kind: contracts.EntityKindFlora, AssetID: "flora.test",
			Transform: contracts.Transform{Position: contracts.Vec3{X: -7.75, Y: 1, Z: 0.25}},
			Growth:    &contracts.Growth{Stage: contracts.GrowthStageSprout, Progress: 0.25},
			Resource:  &contracts.ResourceNode{ResourceType: "food.berry", Quantity: 3, MaxQuantity: 8},
		})
	}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if x == 1 && y == 1 && z == 1 {
			return bt.Dirt
		}
		return bt.Air
	}, nil, entities...)
	r := &s.weather.Regions[0]
	r.HumidityPermille, r.TemperatureDeciC, r.CloudPermille = 1000, 220, 0
	terrainPatch(t, s, Cell{1, 1, 1}).Zones[0].TempDeciC = 300
	return s
}

func TestW3RootResponse(t *testing.T) {
	run := func(fill, rain int64) RootSample {
		s := rootWorld(t, fill, 50, rootID)
		entities, summary := s.Entities(), s.BlockSummary()
		s.admitRain(contracts.WeatherRegionNorthwest, rain)
		for range 12 {
			s.exchangeSoil(300000)
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		}
		if !reflect.DeepEqual(entities, s.Entities()) || summary != s.BlockSummary() {
			t.Fatal("root activity changed a growth stage, quantity or block revision")
		}
		r, _ := s.RootAt(rootID)
		return r
	}
	dry, damp, flooded := run(0, 0), run(500, 0), run(500, 125)
	if !(damp.ConditionPermille > dry.ConditionPermille && damp.ConditionPermille > flooded.ConditionPermille) {
		t.Fatalf("expected damp advantage, dry %+v, damp %+v, flooded %+v", dry, damp, flooded)
	}
	if damp.LimitingFactor != "none" || dry.LimitingFactor != "drought" || flooded.LimitingFactor != "flood" ||
		dry.WaterUptakeML != 0 || damp.WaterUptakeML == 0 || flooded.SubmergedTicks != 36000 {
		t.Fatalf("dry %+v, damp %+v, flooded %+v", dry, damp, flooded)
	}
}

func TestW3RootCompetition(t *testing.T) {
	const a, b = "ent_aaa", "ent_bbb"
	// A 25 L bed at 5 permille has 125 mL. Two hourly requests
	// compete for that stock and three nutrient units.
	left, right := rootWorld(t, 5, 3, a, b), rootWorld(t, 5, 3, b, a)
	for _, s := range []*State{left, right} {
		s.exchangeSoil(millisPerHour)
		first, _ := s.RootAt(a)
		last, _ := s.RootAt(b)
		if first.WaterRequestedML != 100 || last.WaterRequestedML != 100 || first.NutrientsRequested != 2 || last.NutrientsRequested != 2 ||
			first.WaterUptakeML != 100 || last.WaterUptakeML != 25 || first.NutrientsTaken != 2 || last.NutrientsTaken != 1 {
			t.Fatalf("wrong grants by ID: %+v %+v", first, last)
		}
		if got := s.WaterBudget(); got.UptakeML != 125 || got.SoilML != 0 || got.UptakeNutrients != 3 || got.AvailableNutrients != 0 {
			t.Fatal(got)
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
	}
	if mustHash(t, left) != mustHash(t, right) {
		t.Fatal("insertion order changed the result")
	}
}

func rootReading(t *testing.T, s *State) RootSample {
	t.Helper()
	got, ok := s.RootAt(rootID)
	if !ok || got.Support != (Cell{1, 1, 1}) {
		t.Fatalf("no rooted plant at test bed: %+v, %t", got, ok)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestW3RootLimitsAndRecovery(t *testing.T) {
	bed := Cell{1, 1, 1}
	for _, tc := range []struct {
		factor                       contracts.Slug
		fill, nutrients, temp, water int64
	}{
		{"drought", 0, 50, 300, 0},
		{"waterlogged", 1000, 50, 300, 100},
		{"nutrients", 500, 0, 300, 100},
		{"cold", 500, 50, 70, 50},
		{"heat", 500, 50, 370, 50},
		{"shade", 500, 50, 300, 0},
	} {
		t.Run(string(tc.factor), func(t *testing.T) {
			s := rootWorld(t, tc.fill, tc.nutrients, rootID)
			terrainPatch(t, s, bed).Zones[0].TempDeciC = tc.temp
			if tc.factor == "shade" {
				writeCell(s, Cell{1, 4, 1}, bt.Plank)
			}
			prev := rootReading(t, s)
			for range 12 {
				s.stepRoots(300000)
				got := rootReading(t, s)
				if got.LimitingFactor != tc.factor || got.ConditionPermille >= prev.ConditionPermille {
					t.Fatalf("no progressive decline: %+v -> %+v", prev, got)
				}
				prev = got
			}
			if b := s.WaterBudget(); b.UptakeML != tc.water || tc.factor == "nutrients" && b.UptakeNutrients != 0 {
				t.Fatal(b)
			}
			// End one controlled stress at a time. Account for the
			// fixture's rain, evaporation or amendment explicitly.
			z := &terrainPatch(t, s, bed).Zones[0]
			switch tc.factor {
			case "drought":
				z.WaterML += 12500
				s.fields.AdmittedRainML += 12500
			case "waterlogged":
				z.WaterML -= 12500
				s.fields.SoilEvaporationML += 12500
			case "nutrients":
				z.Nutrients += 50
				s.fields.CompostNutrients += 50
			case "cold", "heat":
				z.TempDeciC = 300
			case "shade":
				writeCell(s, Cell{1, 4, 1}, bt.Air)
			}
			for range 12 {
				s.stepRoots(300000)
				got := rootReading(t, s)
				if got.LimitingFactor != "none" || got.ConditionPermille <= prev.ConditionPermille || got.ConditionPermille-prev.ConditionPermille > 8 {
					t.Fatalf("no gradual recovery: %+v -> %+v", prev, got)
				}
				prev = got
			}
		})
	}
}

func TestW3RootThermalHistory(t *testing.T) {
	cold, warm := rootWorld(t, 500, 50, rootID), rootWorld(t, 500, 50, rootID)
	bed := Cell{1, 1, 1}
	terrainPatch(t, cold, bed).Zones[0].TempDeciC = 50
	withoutGrowth := rootWorld(t, 500, 50, rootID)
	withoutGrowth.Entity(rootID).Growth = nil
	if !reflect.DeepEqual(cold.Entity(rootID).Growth, warm.Entity(rootID).Growth) {
		t.Fatal("thermal comparison varies growth as well as soil temperature")
	}
	for _, s := range []*State{cold, warm, withoutGrowth} {
		s.exchangeSoil(300000)
	}
	// Warming from 5 to 5.8 °C first permits 38% activity, or 3 mL.
	a, b := rootReading(t, cold), rootReading(t, warm)
	if got := rootReading(t, withoutGrowth); got != b {
		t.Fatalf("growth metadata changed warm root activity: %+v vs %+v", got, b)
	}
	if a.WaterUptakeML != 3 || b.WaterUptakeML != 8 || a.ConditionPermille >= b.ConditionPermille || a.LimitingFactor != "cold" {
		t.Fatalf("equal air erased different soils: %+v %+v", a, b)
	}
	for range 180 {
		cold.exchangeSoil(300000)
		warm.exchangeSoil(300000)
	}
	c, _ := cold.FieldAt(bed)
	w, _ := warm.FieldAt(bed)
	a, b = rootReading(t, cold), rootReading(t, warm)
	if c.TempDeciC != w.TempDeciC || a.ConditionPermille != 1000 || b.ConditionPermille != 1000 || a.LimitingFactor != "none" || b.LimitingFactor != "none" {
		t.Fatalf("equal forcing did not converge: %+v %+v, soil temperatures %d %d", a, b, c.TempDeciC, w.TempDeciC)
	}
}

func TestW3RootSupport(t *testing.T) {
	s := rootWorld(t, 500, 50, rootID)
	plant := s.Entities()[0]
	// A second soil bed occupies the same column higher up. The
	// new soil has no opening stock, and the lower bed is shaded.
	writeCell(s, Cell{1, 4, 1}, bt.Dirt)
	s.exchangeSoil(millisPerHour)
	if r := rootReading(t, s); r.WaterUptakeML != 0 || r.LimitingFactor != "shade" {
		t.Fatal(r)
	}
	s.Entity(rootID).Transform.Position.Y = 2.5
	s.exchangeSoil(millisPerHour)
	if r, ok := s.RootAt(rootID); !ok || r.Support != (Cell{1, 4, 1}) || r.WaterUptakeML != 0 || r.NutrientsTaken != 0 {
		t.Fatalf("upper bed borrowed lower supplies: %+v", r)
	}
	writeCell(s, Cell{1, 4, 1}, bt.Air)
	for _, y := range []float64{2.5, 1.01, 0.99} {
		s.Entity(rootID).Transform.Position.Y = y
		s.exchangeSoil(millisPerHour)
		if _, ok := s.RootAt(rootID); ok || s.WaterBudget().UptakeML != 0 {
			t.Fatalf("plant at %f drew from distant support", y)
		}
	}
	s.Entity(rootID).Transform = plant.Transform
	requireRestores(t, s, "lost support")
	s.exchangeSoil(millisPerHour)
	if r := rootReading(t, s); r.WaterUptakeML != 100 || r.ConditionPermille >= 700 {
		t.Fatal("recontact erased stress or failed to resume use", r)
	}
	staged := s.Clone()
	if !staged.Remove(rootID) {
		t.Fatal("failed to remove plant")
	}
	if _, ok := staged.RootAt(rootID); ok {
		t.Fatal("removed root still visible")
	}
	staged.exchangeSoil(millisPerHour)
	if b := staged.WaterBudget(); b.UptakeML != 100 {
		t.Fatal("removed plant continued to feed", b)
	}
	staged = requireRestores(t, staged, "removed root")
	if err := staged.Insert(plant); err != nil {
		t.Fatal(err)
	}
	if r := rootReading(t, staged); r.ConditionPermille != 700 || r.WaterUptakeML != 0 || rootReading(t, s).WaterUptakeML != 100 {
		t.Fatalf("reused ID inherited history or removal changed parent: %+v", r)
	}
}

func TestW3RootInvalidCheckpoint(t *testing.T) {
	s := rootWorld(t, 500, 50, rootID)
	s.exchangeSoil(300000)
	requireRestores(t, s, "fractional demand")
	for _, tc := range []struct {
		name   string
		change func(*fieldState)
	}{
		{"missing", func(f *fieldState) { f.Roots = nil }},
		{"duplicate", func(f *fieldState) { f.Roots = append(f.Roots, f.Roots[0]) }},
		{"wrong entity", func(f *fieldState) { f.Roots[0].ID = "ent_wrong" }},
		{"condition", func(f *fieldState) { f.Roots[0].ConditionPermille = 1001 }},
		{"condition carry", func(f *fieldState) { f.Roots[0].ConditionRemainder = 3600000 }},
		{"water carry", func(f *fieldState) { f.Roots[0].WaterRemainder = 86400000000 }},
		{"nutrient carry", func(f *fieldState) { f.Roots[0].NutrientRemainder = -1 }},
		{"water grant", func(f *fieldState) { f.Roots[0].WaterUptakeML++ }},
		{"nutrient grant", func(f *fieldState) { f.Roots[0].NutrientsTaken++ }},
		{"depth clock", func(f *fieldState) { f.Roots[0].SubmergedMS = -1 }},
		{"factor", func(f *fieldState) { f.Roots[0].LimitingFactor = "unknown" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cloned := s.Clone()
			cloned.fields.detach()
			tc.change(cloned.fields)
			if mustHash(t, cloned) == mustHash(t, s) {
				t.Fatal("root corruption absent from hash or leaked through clone")
			}
			raw, err := cloned.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(raw, s.bundle); err == nil {
				t.Fatal("invalid root data restored")
			}
		})
	}
}

func TestW3RootFloodClock(t *testing.T) {
	// A half hour at 125 mm is tolerated. Duration beyond that
	// threshold causes stress even when all the water is still film.
	for _, tc := range []struct{ depth, condition int64 }{
		{124, 790}, {125, 685},
	} {
		s := rootWorld(t, 500, 50, rootID)
		s.admitRain(contracts.WeatherRegionNorthwest, tc.depth)
		hour := s.Clone()
		hour.stepRoots(millisPerHour)
		for range 5 {
			s.stepRoots(300000)
		}
		restored := requireRestores(t, s, "five intervals of film")
		for _, target := range []*State{s, restored} {
			for range 7 {
				target.stepRoots(300000)
			}
		}
		a, b := rootReading(t, s), rootReading(t, hour)
		if a.ConditionPermille != tc.condition || b.ConditionPermille != tc.condition || a.SubmergedTicks != b.SubmergedTicks ||
			mustHash(t, s) != mustHash(t, restored) {
			t.Fatalf("film %d mm: five-minute intervals %+v, single hour %+v", tc.depth, a, b)
		}
	}
}

func TestW3RootDryingBank(t *testing.T) {
	s := rootWorld(t, 500, 500, rootID)
	s.admitRain(contracts.WeatherRegionNorthwest, 128)
	s.exchangeSoil(300000)
	fieldWaterStep(t, s, LiquidSystem{})
	if !s.volume.Wet(1, 1, 1) {
		t.Fatal("no initial contact")
	}
	// At 22 °C and full light the open pool loses 40 mL each
	// interval. In the meantime roots spend 8 or 9 mL from the bed.
	s.weather.Regions[0].HumidityPermille = 0
	var declining, recovering int
	prev := rootReading(t, s)
	for i := 0; i < 820 && s.volume.Wet(1, 1, 1); i++ {
		s.exchangeSoil(300000)
		fieldWaterStep(t, s, LiquidSystem{})
		next := rootReading(t, s)
		if next.LimitingFactor == "flood" && next.ConditionPermille < prev.ConditionPermille {
			declining++
		}
		if declining > 0 && next.LimitingFactor == "none" && next.ConditionPermille > prev.ConditionPermille {
			recovering++
		}
		prev = next
	}
	if declining < 2 || recovering < 2 {
		t.Fatalf("committed flood: %d declines, %d recovery intervals", declining, recovering)
	}
	atDrain := rootReading(t, s)
	if s.volume.Wet(1, 1, 1) || s.WaterBudget().SoilML < 5000 || atDrain.ConditionPermille != 1000 || s.WaterBudget().OpenEvaporationML == 0 {
		t.Fatalf("expected a drained but still damp bank: %+v %+v", atDrain, s.WaterBudget())
	}
	before := mustHash(t, s)
	staged := s.Clone()
	restored := requireRestores(t, s, "last face dry")
	rev := s.BlockSummary()
	var first RootSample
	for i := range 150 {
		staged.exchangeSoil(300000)
		restored.exchangeSoil(300000)
		a, b := rootReading(t, staged), rootReading(t, restored)
		if i == 0 {
			first = a
		}
		if a != b || staged.WaterBudget() != restored.WaterBudget() || mustHash(t, staged) != mustHash(t, restored) || staged.BlockSummary() != rev {
			t.Fatalf("drying histories differed at %d: %+v %+v", i, a, b)
		}
	}
	last := rootReading(t, staged)
	if first.WaterUptakeML == 0 || first.ConditionPermille == 0 || first.SubmergedTicks != 0 || last.WaterUptakeML != 0 ||
		last.LimitingFactor != "drought" || last.ConditionPermille != 0 || staged.WaterBudget().SoilML != 0 || before != mustHash(t, s) {
		t.Fatalf("drying or stage isolation failed: first %+v last %+v budget %+v", first, last, staged.WaterBudget())
	}
}

func TestW3RootOrderAndDay(t *testing.T) {
	s := rootWorld(t, 3, 50, rootID)
	s.weather.Regions[0].HumidityPermille = 0
	s.exchangeSoil(millisPerHour)
	if b := s.WaterBudget(); b.UptakeML != 75 || b.SoilEvaporationML != 0 || b.SoilML != 0 {
		t.Fatalf("evaporation spent root water first: %+v", b)
	}
	s = rootWorld(t, 500, 50, rootID)
	for range 288 {
		s.stepRoots(300000)
	}
	if b := s.WaterBudget(); b.UptakeML != 2400 || b.UptakeNutrients != 48 || b.ResidualML != 0 || b.NutrientResidual != 0 {
		t.Fatalf("fractional demand lost over one day: %+v", b)
	}
}

func TestW3RootInstalled(t *testing.T) {
	// Test the actual entity pivots against the installed solid layers.
	// Enable only the two soils the three flora are standing on.
	b := *islandBundle(t)
	b.manifest.Soil = &contracts.SoilRules{Profiles: []contracts.SoilProfile{
		{Material: "grass", CapacityMm: 100, InitialFillPermille: 500, Nutrients: 50},
		{Material: "tilled_soil", CapacityMm: 100, InitialFillPermille: 500, Nutrients: 50},
	}}
	if err := b.compileFields(); err != nil {
		t.Fatal(err)
	}
	b.manifest.Clock.StartTimeOfDay = 0.5
	_, entities := loadIsland(t)
	s, err := NewState(&b, entities)
	if err != nil {
		t.Fatal(err)
	}
	props := s.props()
	for i := range s.weather.Regions {
		s.weather.Regions[i].CloudPermille = 0
	}
	for _, bed := range []Cell{{265, 17, 249}, {244, 18, 240}, {261, 17, 275}} {
		z := terrainPatch(t, s, bed).zoneAt(bed)
		if z == nil {
			t.Fatalf("missing installed soil at %v", bed)
		}
		z.TempDeciC = 250
	}
	s.stepRoots(millisPerHour)
	var ml, units int64
	for _, e := range entities {
		r, ok := s.RootAt(e.ID)
		if ok != (e.Kind == contracts.EntityKindFlora) || ok && (r.WaterUptakeML != 200 || r.NutrientsTaken != 4) {
			t.Fatalf("contact for %s: %+v %t", e.AssetID, r, ok)
		}
		ml += r.WaterUptakeML
		units += r.NutrientsTaken
	}
	if b := s.WaterBudget(); b.UptakeML != ml || b.UptakeNutrients != units || !reflect.DeepEqual(props, s.props()) {
		t.Fatal("scenery changed or took hidden supply", b)
	}
}

func TestW3RootSleepingBed(t *testing.T) {
	s := rootWorld(t, 0, 50, rootID)
	s.exchangeSoil(300000)
	before := rootReading(t, s)
	if len(s.fields.Active) != 0 {
		t.Fatal("dry bed did not sleep")
	}
	if chunks := (SoilSystem{}).Dirty(s); len(chunks) != 1 || chunks[0] != 0 {
		t.Fatalf("missing stressed plant on sleeping bed: %v", chunks)
	}
	s.exchangeSoil(300000)
	if after := rootReading(t, s); after.ConditionPermille >= before.ConditionPermille {
		t.Fatalf("drought stopped at thermal equilibrium: %+v %+v", before, after)
	}
}

func TestW3RootWaitingDepth(t *testing.T) {
	s, bed := fieldFullTable(t)
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 160450}}
	s.fields.AdmittedRainML += 160450
	s.seedSurface()
	fieldWaterStep(t, s, LiquidSystem{})
	if s.WaterBudget().PendingML != 160450 || s.volume.Wet(bed.X, bed.Y, bed.Z) {
		t.Fatal("expected a deferred pool on an unmarked bed")
	}
	plant := contracts.Entity{ID: rootID, Kind: contracts.EntityKindFlora, AssetID: "creature.test",
		Transform: contracts.Transform{Position: contracts.Vec3{X: 20.25, Y: 1, Z: 20.25}}}
	if err := s.Insert(plant); err != nil {
		t.Fatal(err)
	}
	s.exchangeSoil(millisPerHour)
	if r, ok := s.RootAt(rootID); !ok || r.SubmergedTicks != 36000 || r.LimitingFactor != "flood" {
		t.Fatalf("pending depth ignored: %+v", r)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
}
