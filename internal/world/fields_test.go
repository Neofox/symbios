package world

import (
	"math"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world/ckpttest"
)

// law1Climate is the climate of the installed island: the law-1 curves, with winter off.
func law1Climate(yearDays int64, latitude, tilt float64) contracts.ClimateRules {
	return contracts.ClimateRules{
		YearLengthDays: yearDays, LatitudeDegrees: latitude, AxialTiltDegrees: tilt,
		RegionLayout: contracts.WeatherRegionLayoutQuadrants,
		Temperature:  contracts.ClimateCurve{Mean: 130, Seasonal: 360, Daylight: 75, Harmonics: []contracts.ClimateHarmonic{}},
		Humidity:     contracts.ClimateCurve{Mean: 690, Seasonal: -180, Daylight: -100, Harmonics: []contracts.ClimateHarmonic{}},
		Winter: contracts.WinterRules{
			SnowAtOrBelowDeciC: 0, MeltMmPerDegreeDay: 4, MeltMmPerSunDay: 6, InsulationMm: 20,
			CoverDustingMm: 2, CoverDeepMm: 20, IceFreezeAtOrBelowDeciC: -20, IceThawAboveDeciC: 10,
			IceFreezeAfterMs: 43_200_000, IceThawAfterMs: 21_600_000,
		},
	}
}

func fieldTestInputs(t testing.TB) (contracts.WorldManifest, contracts.AssetManifest) {
	t.Helper()
	m, cat := liquidTestInputs(t, 16, 16, 16, bt.Rules(16, 16, 16).Materials)
	m.Blocks.Volume.Origin = contracts.Vec3{X: -8.5, Z: -0.5}
	m.Climate = law1Climate(60, 40, 25)
	m.Soil = contracts.SoilRules{
		GroundwaterCapacityMm: 200, GroundwaterInitialFillPermille: 250,
		Profiles: []contracts.SoilProfile{
			{Material: "dirt", CapacityMm: 100, InitialFillPermille: 500, Nutrients: 3},
			{Material: "grass", CapacityMm: 60, InitialFillPermille: 0, Nutrients: 2},
			{Material: "stone"},
		},
	}
	return m, cat
}

func fieldTestFill(x, y, z int) uint16 {
	switch {
	case y == 0:
		return bt.Bedrock
	case y == 4 && x == 1 && z == 1:
		return bt.Plank
	case y != 1:
		return bt.Air
	case x == 10:
		return bt.Stone
	case x == 12:
		return bt.Grass
	default:
		return bt.Dirt
	}
}

func TestW3FieldState(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, fieldTestFill, nil)
	var openingGround int64
	for _, patch := range s.fields.Patches {
		openingGround += patch.GroundML
	}
	if openingGround != 3200000 {
		t.Fatalf("groundwater over 256 columns with an extra deck: %d", openingGround)
	}
	before, summary := mustHash(t, s), s.BlockSummary()
	bed := Cell{1, 1, 1}
	p, ok := s.FieldAt(bed)
	if !ok || !p.HasSoil || !(p.CapacityML == 400000 && p.WaterML == 200000) || p.GroundML != 200000 || p.Nutrients != 48 {
		t.Fatalf("opening soil at %v: %+v, ok=%t", bed, p, ok)
	}
	if p.TempDeciC != int64(s.weather.Regions[0].TemperatureDeciC) {
		t.Fatalf("opening temperature %d differs from local air", p.TempDeciC)
	}
	for _, tc := range []struct {
		bed                     Cell
		capacity, water, ground int64
	}{
		{Cell{4, 1, 4}, 400000, 200000, 200000},
		{Cell{0, 1, 0}, 25000, 12500, 12500},    // partial patch at (-17,-1)
		{Cell{5, 1, 1}, 300000, 150000, 200000}, // weather boundary at local x=8
		{Cell{8, 1, 1}, 100000, 50000, 200000},
		{Cell{9, 1, 1}, 100000, 50000, 200000}, // stone strip separates like soils
		{Cell{10, 1, 1}, 0, 0, 200000},
		{Cell{11, 1, 1}, 100000, 50000, 200000},
		{Cell{12, 1, 1}, 60000, 0, 200000}, // dry soil differs from stone
		{Cell{1, 4, 1}, 0, 0, 200000},      // shared reserve, separate supporting deck
	} {
		got, ok := s.FieldAt(tc.bed)
		if !ok || got.HasSoil != (tc.capacity > 0) || got.CapacityML != tc.capacity || got.WaterML != tc.water || got.GroundML != tc.ground {
			t.Errorf("%+v: %+v, ok=%t", tc, got, ok)
		}
	}
	for _, c := range []Cell{{1, 0, 1}, {1, 2, 1}, {-1, 1, 1}, {16, 1, 1}} {
		if _, ok := s.FieldAt(c); ok {
			t.Errorf("invalid support %v sampled", c)
		}
	}
	if s.volume.Wet(1, 1, 1) || summary != s.BlockSummary() || before != mustHash(t, s) {
		t.Fatal("reading soil changed wetness, revisions or state")
	}
	repeat := liquidTestState(t, m, cat, fieldTestFill, nil)
	if before != mustHash(t, repeat) {
		t.Fatal("opening fields depend on construction order")
	}
	m.Blocks.Materials[bt.Dirt], m.Blocks.Materials[bt.Stone] = m.Blocks.Materials[bt.Stone], m.Blocks.Materials[bt.Dirt]
	permuted := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		id := fieldTestFill(x, y, z)
		switch id {
		case bt.Dirt:
			return bt.Stone
		case bt.Stone:
			return bt.Dirt
		}
		return id
	}, nil)
	if got, ok := permuted.FieldAt(bed); !ok || got != p {
		t.Fatalf("palette permutation gave %+v, want %+v", got, p)
	}
	m.Soil = contracts.SoilRules{Profiles: []contracts.SoilProfile{}}
	rock := liquidTestState(t, m, cat, fieldTestFill, nil)
	if sample, ok := rock.FieldAt(bed); !ok || sample.HasSoil || sample.GroundML != 0 {
		t.Fatalf("expected support without roots or groundwater: %+v, %t", sample, ok)
	}
}

func TestW3FieldStateRules(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*contracts.WorldManifest)
	}{
		{"old protocol", func(m *contracts.WorldManifest) { m.ProtocolVersion = "4.2.0" }},
		{"missing climate", func(m *contracts.WorldManifest) { m.Climate = contracts.ClimateRules{} }},
		{"missing soil", func(m *contracts.WorldManifest) { m.Soil = contracts.SoilRules{} }},
		{"missing water", func(m *contracts.WorldManifest) { m.Blocks.Materials[bt.Water] = slurryMaterial() }},
		{"duplicate profile", func(m *contracts.WorldManifest) { m.Soil.Profiles[1].Material = "dirt" }},
		{"unknown profile", func(m *contracts.WorldManifest) { m.Soil.Profiles[0].Material = "absent" }},
		{"fluid profile", func(m *contracts.WorldManifest) { m.Soil.Profiles[0].Material = "water" }},
		{"negative flow", func(m *contracts.WorldManifest) { m.Soil.Profiles[0].DrainageMmPerHour = -1 }},
		{"overfill", func(m *contracts.WorldManifest) { m.Soil.Profiles[0].InitialFillPermille = 1001 }},
		{"unsafe capacity", func(m *contracts.WorldManifest) { m.Soil.Profiles[0].CapacityMm = math.MaxInt64 }},
		{"unsafe reserve", func(m *contracts.WorldManifest) { m.Soil.GroundwaterCapacityMm = math.MaxInt64 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			tc.change(&m)
			w := bt.World(m.Blocks, fieldTestFill, nil, nil)
			w.WorldID = m.WorldID
			if _, err := NewBundle(m, cat, w, testBundleID); err == nil {
				t.Fatal("accepted invalid field rules")
			}
		})
	}
}

func TestW3FieldStateCloneCheckpoint(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, fieldTestFill, nil)
	bed := Cell{1, 1, 1}
	key := patchKey{-1, 0, 0}
	i, ok := s.fields.patchIndex(key)
	if !ok || s.bundle.fields.patchKey(0, 0) != (patchKey{-2, -1, 15}) {
		t.Fatal("signed patch addresses lost the world origin")
	}
	before := mustHash(t, s)
	staged := s.Clone()
	staged.fields.setActive(staged.fields.Active[0], false)
	if mustHash(t, staged) == before {
		t.Error("sleeping patch omitted from hash")
	}
	staged.fields.setActive(s.fields.Patches[0].Key, true)
	if mustHash(t, staged) != before {
		t.Fatal("waking a patch changed work order")
	}
	staged.fields.setActive(staged.fields.Active[0], false)
	sleeping := mustHash(t, staged)
	p := staged.fields.editPatch(i)
	z := p.zoneAt(bed)
	z.WaterML -= 37
	z.Nutrients--
	staged.fields.ExcavatedNutrients++ // no root in this barren fixture
	z.TempDeciC = -23
	z.InfiltrationRemainder = millisPerHour - 1
	z.DrainageRemainder = 17
	p.GroundML += 7
	p.Beds = []bedBalance{{Bed: bed, FilmML: 30}}
	if mustHash(t, staged) == sleeping || mustHash(t, s) != before || staged.BlockSummary() != s.BlockSummary() {
		t.Fatal("field edit missing from hash, leaked to parent or marked blocks changed")
	}
	expected := mustHash(t, staged)
	fork := staged.Clone()
	staged.fields.editPatch(i).Beds[0].FilmML = 5
	staged.fields.editPatch(i).Zones[0].Nutrients = 1
	if mustHash(t, fork) != expected {
		t.Fatal("parent mutated an already-owned page after clone")
	}
	systems := []System{WeatherSystem{}, RainSystem{}, LiquidSystem{}}
	step := scheduledSteps(t, fork, systems...)
	b, err := fork.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(b, fork.bundle)
	if err != nil {
		t.Fatal(err)
	}
	sample, ok := r.FieldAt(bed)
	if !ok || sample.WaterML != 199963 || sample.GroundML != 200007 || sample.FilmML != 30 || sample.Nutrients != 47 || sample.TempDeciC != -23 ||
		mustHash(t, r) != expected || !slices.Equal(fork.fields.Active, r.fields.Active) {
		t.Fatalf("restored fields differ: %+v", sample)
	}
	resume := scheduledSteps(t, r, systems...)
	for range 3005 {
		step()
		resume()
	}
	if mustHash(t, fork) != mustHash(t, r) {
		t.Fatal("field checkpoint diverged after the next weather sample")
	}
}

func TestW3FieldStateInvalidCheckpoint(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, fieldTestFill, nil)
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	parts := ckpttest.Read(t, b)
	saved, err := decodeFields(parts["fields"], s)
	if err != nil || len(saved.Patches) < 2 || len(saved.Active) < 2 {
		t.Fatalf("missing field balances or active keys in checkpoint: %v", err)
	}
	if _, err = RestoreCheckpoint(patchCheckpoint(t, b, "fields", nil), s.bundle); err == nil {
		t.Fatal("missing fields restored")
	}
	for _, tc := range []struct {
		name string
		edit func(f *fieldRecord, p *fieldPatch)
	}{
		{"duplicate patch", func(f *fieldRecord, p *fieldPatch) { f.Patches[1] = p }},
		{"duplicate root zone", func(f *fieldRecord, p *fieldPatch) { p.Zones = append(p.Zones, p.Zones[0]) }},
		{"buried zone", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].Bed.Y-- }},
		{"unknown active patch", func(f *fieldRecord, p *fieldPatch) { f.Active[0].ChunkX-- }},
		{"unordered work", func(f *fieldRecord, p *fieldPatch) { f.Active[0], f.Active[1] = f.Active[1], f.Active[0] }},
		{"duplicate work", func(f *fieldRecord, p *fieldPatch) { f.Active[1] = f.Active[0] }},
		{"negative ground credit", func(f *fieldRecord, p *fieldPatch) { p.GroundRemainderUL = -1 }},
		{"whole ground credit", func(f *fieldRecord, p *fieldPatch) { p.GroundRemainderUL = 1000 }},
		{"ground credit above capacity", func(f *fieldRecord, p *fieldPatch) { p.GroundML = 50000; p.GroundRemainderUL = 1 }},
		{"negative soil credit", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].WaterRemainderUL = -1 }},
		{"whole soil credit", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].WaterRemainderUL = 1000 }},
		{"soil credit above capacity", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].WaterML = 25000; p.Zones[0].WaterRemainderUL = 1 }},
		{"negative reserve", func(f *fieldRecord, p *fieldPatch) { p.GroundML = -1 }},
		{"excess reserve", func(f *fieldRecord, p *fieldPatch) { p.GroundML = 50001 }},
		{"negative soil", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].WaterML = -1 }},
		{"excess soil", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].WaterML = 25001 }},
		{"invalid temperature", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].TempDeciC = 1501 }},
		{"excess total nutrients", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].Nutrients = 1<<53 - 1 }},
		{"excess total film", func(f *fieldRecord, p *fieldPatch) {
			p.Beds = []bedBalance{{Bed: Cell{0, 1, 0}, FilmML: 1<<53 - 1}}
			q := f.Patches[1]
			q.Beds = []bedBalance{{Bed: q.Zones[0].Bed, FilmML: 1}}
		}},
		{"negative stock", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].Nutrients = -1 }},
		{"negative remainder", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].DrainageRemainder = -1 }},
		{"unsettled remainder", func(f *fieldRecord, p *fieldPatch) { p.Zones[0].InfiltrationRemainder = millisPerHour }},
		{"negative film", func(f *fieldRecord, p *fieldPatch) { p.Beds = []bedBalance{{Bed: Cell{0, 1, 0}, FilmML: -1}} }},
		{"wrong patch", func(f *fieldRecord, p *fieldPatch) { p.Beds = []bedBalance{{Bed: Cell{1, 1, 1}, FilmML: 2}} }},
		{"unsupported film", func(f *fieldRecord, p *fieldPatch) { p.Beds = []bedBalance{{Bed: Cell{0, 2, 0}, FilmML: 2}} }},
		{"duplicate film", func(f *fieldRecord, p *fieldPatch) {
			p.Beds = []bedBalance{{Bed: Cell{0, 1, 0}, FilmML: 2}, {Bed: Cell{0, 1, 0}, FilmML: 3}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := decodeFields(parts["fields"], s)
			if err != nil {
				t.Fatal(err)
			}
			tc.edit(f, f.Patches[0])
			body, err := encodeFields(f, s)
			if err != nil {
				// Keys and zone beds are derived, active membership is
				// a set, and unsupported beds have no index on the wire.
				switch tc.name {
				case "duplicate patch", "buried zone", "unknown active patch", "unordered work", "duplicate work", "wrong patch", "unsupported film", "duplicate film":
					return
				}
				t.Fatal(err)
			}
			mutated := ckpttest.Read(t, b)
			mutated["fields"] = body
			if _, err := RestoreCheckpoint(mutated.Frame(t), s.bundle); err == nil || !strings.Contains(err.Error(), "field") {
				t.Fatalf("malformed checkpoint: %v", err)
			}
		})
	}
}

// A 1 mm capacity over one 0.25 m² column at 3‰ fill holds 750 µL.
// Four isolated columns therefore carry 3 mL in each enabled store.
func TestW3FieldStateFractionalFill(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterCapacityMm = 1
	m.Soil.GroundwaterInitialFillPermille = 3
	m.Soil.Profiles[0].CapacityMm = 1
	m.Soil.Profiles[0].InitialFillPermille = 3
	for _, mat := range []uint16{bt.Dirt, bt.Stone} {
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if y == 1 && x%8 == 0 && z%8 == 0 {
				return mat
			}
			return bt.Air
		}, nil)
		if len(s.fields.Patches) != 4 || len(s.fields.Active) != 4 {
			t.Fatalf("material %d: %d patches, %d active", mat, len(s.fields.Patches), len(s.fields.Active))
		}
		before := mustHash(t, s)
		b, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		r, err := RestoreCheckpoint(b, s.bundle)
		if err != nil {
			t.Fatal(err)
		}
		if mustHash(t, r) != before {
			t.Fatal("restoring fractional balances changed hash")
		}
		for _, p := range r.fields.Patches {
			if p.GroundML != 0 || p.GroundRemainderUL != 750 {
				t.Fatalf("ground at %+v: %d mL + %d µL", p.Key, p.GroundML, p.GroundRemainderUL)
			}
			if mat == bt.Dirt {
				if len(p.Zones) != 1 || p.Zones[0].WaterML != 0 || p.Zones[0].WaterRemainderUL != 750 {
					t.Fatalf("fractional root water: %+v", p.Zones)
				}
			}
		}
		clone := r.Clone()
		p := clone.fields.editPatch(0)
		p.GroundRemainderUL = 500
		changed := mustHash(t, clone)
		if changed == before || mustHash(t, r) != before {
			t.Fatal("fractional groundwater omitted from hash or leaked across clone")
		}
		if mat == bt.Dirt {
			p.Zones[0].WaterRemainderUL = 250
			if mustHash(t, clone) == changed || mustHash(t, r) != before {
				t.Fatal("fractional soil water omitted from hash or leaked across clone")
			}
		}
	}
}

func TestWinterRulesRejected(t *testing.T) {
	// fieldTestInputs starts at −17, −1 blocks, off the patch grid. The rule
	// cases move it to −16, 0 blocks, on the grid, so each fails for its rule.
	aligned := contracts.Vec3{X: -8}
	for _, tc := range []struct {
		name   string
		change func(*contracts.ClimateRules)
	}{
		{"deep cover below dusting", func(c *contracts.ClimateRules) {
			c.Winter.Enabled, c.Winter.CoverDeepMm = true, c.Winter.CoverDustingMm-1
		}},
		{"thaw below freeze", func(c *contracts.ClimateRules) {
			c.Winter.Enabled, c.Winter.IceThawAboveDeciC = true, c.Winter.IceFreezeAtOrBelowDeciC-1
		}},
		{"repeated cycles", func(c *contracts.ClimateRules) {
			c.Temperature.Harmonics = []contracts.ClimateHarmonic{{Cycles: 1, Sin: 5}, {Cycles: 1, Cos: 5}}
		}},
		{"temperature mean too high", func(c *contracts.ClimateRules) { c.Temperature.Mean = 501 }},
		{"temperature mean too low", func(c *contracts.ClimateRules) { c.Temperature.Mean = -401 }},
		{"humidity mean negative", func(c *contracts.ClimateRules) { c.Humidity.Mean = -1 }},
		{"humidity mean too high", func(c *contracts.ClimateRules) { c.Humidity.Mean = 1001 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			m.Blocks.Volume.Origin = aligned
			tc.change(&m.Climate)
			w := bt.World(m.Blocks, fieldTestFill, nil, nil)
			w.WorldID = m.WorldID
			if _, err := NewBundle(m, cat, w, testBundleID); err == nil {
				t.Fatal("accepted invalid climate")
			}
		})
	}
	for _, origin := range []contracts.Vec3{{X: -7.5}, {X: -8, Z: 1}, {X: -8.5, Z: -0.5}} {
		m, cat := fieldTestInputs(t)
		m.Blocks.Volume.Origin, m.Climate.Winter.Enabled = origin, true
		w := bt.World(m.Blocks, fieldTestFill, nil, nil)
		w.WorldID = m.WorldID
		if _, err := NewBundle(m, cat, w, testBundleID); err == nil {
			t.Fatalf("accepted winter with origin %v off the patch grid", origin)
		}
	}
	// With winter off the winter cross checks stay inert.
	m, cat := fieldTestInputs(t)
	m.Climate.Winter.CoverDeepMm = m.Climate.Winter.CoverDustingMm - 1
	w := bt.World(m.Blocks, fieldTestFill, nil, nil)
	w.WorldID = m.WorldID
	if _, err := NewBundle(m, cat, w, testBundleID); err != nil {
		t.Fatalf("rejected disabled winter: %v", err)
	}
	// Winter on the patch grid is accepted.
	m, cat = fieldTestInputs(t)
	m.Blocks.Volume.Origin, m.Climate.Winter.Enabled = aligned, true
	w = bt.World(m.Blocks, fieldTestFill, nil, nil)
	w.WorldID = m.WorldID
	if _, err := NewBundle(m, cat, w, testBundleID); err != nil {
		t.Fatalf("rejected aligned winter: %v", err)
	}
}
