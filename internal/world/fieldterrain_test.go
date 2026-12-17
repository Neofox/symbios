package world

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func stampTerrain(t testing.TB, s *State, writes ...cellWrite) {
	t.Helper()
	changes := s.applyCells(writes)
	e := s.blocksChanged(contracts.BlockChangeCauseAdmin, changes, nil)
	if err := s.StampBlocks(contracts.EventSeq(s.BlocksRevision()+1), &e); err != nil {
		t.Fatal(err)
	}
}

func TestW3Surfaces(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Clock.StartTimeOfDay = 0.5
	cat.Assets = append(cat.Assets, contracts.AssetDefinition{AssetID: "structure.test", Footprint: contracts.GridFootprint{Width: 1, Depth: 1}})
	fill := func(x, y, z int) uint16 {
		switch {
		case y == 1:
			return bt.Dirt
		case y == 2 && z == 2 && x >= 2 && x <= 5:
			return bt.Water
		case y == 2:
			return bt.Stone
		}
		return air
	}
	s := liquidTestState(t, m, cat, fill, []contracts.WaterBody{pool("wb_channel", Cell{2, 2, 2}, nil, []int32{0, 0, 4}, 1250)})
	bed, roof := Cell{3, 1, 2}, Cell{3, 4, 2}
	before, ok := s.FieldAt(bed)
	env, _ := s.EnvironmentForRegion(contracts.WeatherRegionNorthwest)
	if !ok || before.LightPermille != int64(math.Floor(env.Daylight*1000)) || before.LightPermille == 0 || before.DepthMM != 250 || before.WaterML == 0 {
		t.Fatalf("open noon channel: %+v (daylight %v)", before, env.Daylight)
	}
	water := Cell{3, 2, 2}
	if c, ok := s.rainSurface(3, 2); !ok || c != water {
		t.Fatalf("open channel catches on %v", c)
	}
	initial := mustHash(t, s)
	staged := s.Clone()
	staged.editCell(roof, bt.Plank)
	below, ok := staged.FieldAt(bed)
	deck, exists := staged.FieldAt(roof)
	if !ok || !exists || !(below.LightPermille == 0 && below.WaterML == before.WaterML && below.DepthMM > 0 && deck.DepthMM == 0) || deck.LightPermille != before.LightPermille {
		t.Fatalf("bed and deck lost independent exposure: %+v / %+v", below, deck)
	}
	if c, ok := staged.rainSurface(3, 2); !ok || c != roof {
		t.Fatalf("covered channel catches on %v", c)
	}
	// A change to level alone must reach a sheltered bed.
	if err := staged.SetLiquidInputs([]LiquidInput{{ID: "rise", Material: "water", Area: ColumnArea{X0: 2, X1: 5, Z0: 2, Z1: 2}, MmPerStep: 10}}); err != nil {
		t.Fatal(err)
	}
	e := flowOf(t, staged, stepWaterWith(t, staged, LiquidSystem{}))
	if len(e.Changes) != 0 {
		t.Fatalf("unexpected cell writes: %+v", e.Changes)
	}
	if sample, _ := staged.FieldAt(bed); sample.DepthMM != 260 || sample.LightPermille != 0 {
		t.Fatalf("level-only under cover: %+v", sample)
	}
	stampTerrain(t, staged, cellWrite{C: roof, M: air})
	if _, ok := staged.FieldAt(roof); ok {
		t.Fatal("removed deck still sampled")
	}
	if sample, _ := staged.FieldAt(bed); sample.DepthMM != 260 || sample.LightPermille == 0 {
		t.Fatalf("after deck removal: %+v", sample)
	}
	restored := requireRestores(t, staged, "removing deck")
	if a, _ := restored.FieldAt(bed); a.DepthMM != 260 || a.LightPermille == 0 {
		t.Fatalf("rebuilt channel: %+v", a)
	}
	if mustHash(t, s) != initial {
		t.Fatal("staged edits leaked to original")
	}
	structure := contracts.Entity{ID: "ent_awning", Kind: contracts.EntityKindStructure, AssetID: "structure.test", Transform: contracts.Transform{Position: blockCentreOf(m.Blocks.Volume, posOf(roof))}}
	if err := s.Insert(structure); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.FieldAt(bed); a != before {
		t.Fatalf("entity shadow: %+v", a)
	}
	if c, ok := s.rainSurface(3, 2); !ok || c != water {
		t.Fatalf("entity intercepted rain at %v", c)
	}
}

// Exercise the same contact and fingerprint vector as both block codecs.
// Grass here is wettable, but has no root-zone storage.
func TestW3SurfacesContact(t *testing.T) {
	raw, err := os.ReadFile("../../tests/contracts/testdata/block-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		WorldCases []struct {
			Name  string         `json:"name"`
			World jsontext.Value `json:"world"`
		} `json:"worldCases"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases.WorldCases {
		if c.Name != "contact wetness across x and z chunk faces" {
			continue
		}
		w, err := contracts.Decode[contracts.BlockWorld](c.World)
		if err != nil {
			t.Fatal(err)
		}
		m, cat := fieldTestInputs(t)
		m.WorldID, m.Blocks.Volume = w.WorldID, w.Volume
		m.Soil.Profiles[1] = contracts.SoilProfile{Material: "grass"}
		b, err := NewBundle(m, cat, w, testBundleID)
		if err != nil {
			t.Fatal(err)
		}
		s, err := NewState(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		if s.BlocksFingerprint() != w.Fingerprint {
			t.Fatal("shared vector fingerprint mismatch")
		}
		bank := Cell{16, 8, 12}
		wetBefore := s.volume.Wet(16, 8, 12)
		sample, ok := s.FieldAt(bank)
		changes, _ := s.editCell(Cell{15, 8, 12}, air)
		wetAfter := s.volume.Wet(16, 8, 12)
		if !ok || !(wetBefore && !wetAfter && !sample.HasSoil) || !slices.Contains(changes, contracts.BlockCellChange{B: posOf(bank), From: "grass", To: "grass", Wet: false}) {
			t.Fatalf("bank contact %v → %v: %+v, writes %+v", wetBefore, wetAfter, sample, changes)
		}
		if surface, _ := s.rainSurface(15, 12); surface != (Cell{15, 7, 12}) {
			t.Fatalf("drained receiver: %v", surface)
		}
		// Format 3 ends each body with its frozen byte (here 0), which moved the
		// digest from 01c7b09571dabf7d, the value the TS codec once encoded for
		// this world after the remaining fifteen cells share 1,500 L at a
		// level of -3,600 mm. The Go and TS codecs agree on the byte through
		// the shared vectors.
		if got := s.volume.Fingerprint(); got != "efae80d8032a3bd2" {
			t.Fatalf("drained terrain digest differs from TS: %s", got)
		}
		summary := s.BlockSummary()
		s.fields.editPatch(0).GroundML--
		if s.BlockSummary() != summary {
			t.Fatal("field-only update changed block revision or fingerprint")
		}
		return
	}
	t.Fatal("shared contact fixture missing")
}

// Re-scan physical cells for every query without the index. Cross the open
// face immediately above a bed and descend to the first solid, never through
// a wall, an upper deck or a physical edge.
func checkTerrainAgainstVolume(t *testing.T, s *State) {
	t.Helper()
	w, h, d := s.volume.Size()
	solid := func(x, y, z int) bool {
		return s.volume.Inside(x, y, z) && s.volume.At(x, y, z) != air && s.volume.At(x, y, z) != bt.Water
	}
	for z := range d {
		for x := range w {
			top, highest := -1, -1
			for y := h - 1; y >= 0; y-- {
				if top == -1 && s.volume.At(x, y, z) != air {
					top = y
				}
				if highest == -1 && solid(x, y, z) {
					highest = y
				}
			}
			rain, ok := s.rainSurface(x, z)
			if ok != (top >= 0) || ok && rain != (Cell{x, top, z}) {
				t.Fatalf("rain at %d,%d got %v,%t want y=%d", x, z, rain, ok, top)
			}
			env, _ := s.EnvironmentForRegion(s.weatherRegionAt(x, z))
			for y := range h {
				bed := Cell{x, y, z}
				sample, ok := s.FieldAt(bed)
				if ok != (solid(x, y, z) && !solid(x, y+1, z)) {
					t.Fatalf("support %v: %v", bed, ok)
				}
				if !ok {
					continue
				}
				var light int64
				if y == highest {
					light = int64(math.Round(env.Daylight*4_000_000)) / 4000
				}
				if sample.LightPermille != light || sample.DepthMM != 0 {
					t.Fatalf("sample at %v: %+v, want light %d and dry", bed, sample, light)
				}
				var drops []Cell
				for _, off := range []Cell{{X: -1}, {X: 1}, {Z: -1}, {Z: 1}} {
					nx, nz := x+off.X, z+off.Z
					if !s.volume.Inside(nx, y+1, nz) {
						continue
					}
					for ny := y + 1; ny >= 0; ny-- {
						if solid(nx, ny, nz) {
							if ny < y {
								drops = append(drops, Cell{nx, ny, nz})
							}
							break
						}
					}
				}
				got := s.downhill(bed)
				slices.SortFunc(drops, compareBed)
				if !slices.Equal(got, drops) {
					t.Fatalf("drops from %v: got %v, want %v", bed, got, drops)
				}
			}
		}
	}
}

func TestW3SurfacesRoutes(t *testing.T) {
	for _, offset := range []int{0, 8} {
		m, cat := fieldTestInputs(t)
		m.Blocks.Volume.Size.X = 48
		m.Clock.StartTimeOfDay = 0.5
		// Different signed origins preserve the same local patch offsets.
		m.Blocks.Volume.Origin.X = -8 - float64(offset)/2
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			height := 3
			if x == offset+8 {
				height = 5
			} // ridge
			if z == 5 && x != offset+8 {
				height = 1
			} // one-column trench
			if y <= height {
				return bt.Dirt
			}
			if z == 5 && (y == 8 || y == 11) && x >= offset+7 && x <= offset+9 {
				return bt.Plank
			}
			return air
		}, nil)
		checkTerrainAgainstVolume(t, s)
		before := mustHash(t, s)
		staged := s.Clone()
		// A cut at the seam changes the drop from its immediate neighbour.
		var cut []cellWrite
		for y := 5; y >= 1; y-- {
			cut = append(cut, cellWrite{C: Cell{8 + offset, y, 5}, M: air})
		}
		stampTerrain(t, staged, cut...)
		if !slices.Contains(staged.downhill(Cell{7 + offset, 1, 5}), Cell{8 + offset, 0, 5}) {
			t.Fatal("cross-seam cut missed")
		}
		checkTerrainAgainstVolume(t, staged)
		rebuilt := requireRestores(t, staged, "cut through ridge")
		checkTerrainAgainstVolume(t, rebuilt)
		if mustHash(t, s) != before {
			t.Fatal("route edit changed original state")
		}
		checkTerrainAgainstVolume(t, s)
		// Reverse input order, holding the post-batch geometry fixed.
		slices.Reverse(cut)
		stampTerrain(t, s, cut...)
		if mustHash(t, s) != mustHash(t, staged) {
			t.Fatal("repartition depended on write order")
		}
		for _, state := range []*State{staged, rebuilt} {
			stampTerrain(t, state, cellWrite{C: Cell{8 + offset, 1, 5}, M: bt.Stone}, cellWrite{C: Cell{8 + offset, 2, 5}, M: bt.Stone})
			checkTerrainAgainstVolume(t, state)
		}
		if mustHash(t, rebuilt) != mustHash(t, staged) {
			t.Fatal("diverged after restored obstruction")
		}
	}
}

func terrainPatch(t *testing.T, s *State, bed Cell) *fieldPatch {
	t.Helper()
	i, ok := s.fields.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
	if !ok {
		t.Fatalf("no patch for %v", bed)
	}
	return s.fields.editPatch(i)
}

func TestW3SurfacesRepartition(t *testing.T) {
	m, cat := fieldTestInputs(t)
	left, middle, right := Cell{1, 1, 1}, Cell{2, 1, 1}, Cell{3, 1, 1}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if y == 0 {
			return bt.Bedrock
		}
		if z == 1 && x >= 1 && x <= 3 && y == 1 {
			return bt.Dirt
		}
		return air
	}, nil)
	zone := terrainPatch(t, s, left).zoneAt(left)
	zone.WaterML, zone.WaterRemainderUL = 40_000, 3
	zone.TempDeciC, zone.Nutrients = -15, 7
	// The hand-seeded zone replaces the ordinary 37,500 mL and nine
	// nutrient units at opening.
	s.fields.OpeningML += 2500
	s.fields.OpeningRemainderUL = 3
	s.fields.OpeningNutrients -= 2
	zone.InfiltrationRemainder, zone.DrainageRemainder = 13, 21
	original := mustHash(t, s)
	staged := s.Clone()
	stampTerrain(t, staged, cellWrite{C: middle, M: bt.Stone})
	p := terrainPatch(t, staged, left)
	a, b := p.zoneAt(left), p.zoneAt(right)
	if a == nil || b == nil || a == b || a.WaterML != 20000 || a.WaterRemainderUL != 2 || b.WaterML != 20000 || b.WaterRemainderUL != 1 ||
		a.Nutrients != 4 || b.Nutrients != 3 || a.TempDeciC != -15 || b.TempDeciC != -15 ||
		a.InfiltrationRemainder != 7 || b.InfiltrationRemainder != 6 || a.DrainageRemainder != 11 || b.DrainageRemainder != 10 {
		t.Fatalf("split over remaining supports: %+v / %+v", a, b)
	}
	if mustHash(t, s) != original {
		t.Fatal("split leaked from staged state")
	}
	a.InfiltrationRemainder, b.InfiltrationRemainder = millisPerHour-1, 2
	a.DrainageRemainder, b.DrainageRemainder = millisPerHour-1, 3
	stampTerrain(t, staged, cellWrite{C: middle, M: bt.Dirt})
	restored := requireRestores(t, staged, "joined soil")
	joined := terrainPatch(t, restored, left).zoneAt(left)
	if joined == nil || joined.WaterML != 40000 || joined.WaterRemainderUL != 3 || joined.Nutrients != 7 ||
		joined.InfiltrationRemainder != 1 || joined.InfiltrationCarryML != 1 || joined.DrainageRemainder != 2 || joined.DrainageCarryML != 1 {
		t.Fatalf("joined with new unfunded soil: %+v", joined)
	}
	// One column disappears from a full bed. Only the lost storage
	// capacity and its exact fraction move out to the new local surface.
	zone = terrainPatch(t, s, left).zoneAt(left)
	zone.WaterML = 70_000
	s.fields.OpeningML += 30_000
	stampTerrain(t, s, cellWrite{C: middle, M: air})
	sample, ok := s.FieldAt(Cell{middle.X, 0, middle.Z})
	if !ok || sample.FilmML != 20000 || sample.FilmRemainderUL != 3 || sample.HasSoil {
		t.Fatalf("displaced water: %+v", sample)
	}
	for _, bed := range []Cell{left, right} {
		sample, ok = s.FieldAt(bed)
		if !ok || sample.WaterML != 25000 || sample.WaterRemainderUL != 0 {
			t.Fatalf("split capacity: %+v", sample)
		}
	}
	requireRestores(t, s, "fractional displacement")
}

func TestW3SurfacesPending(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterCapacityMm, m.Soil.GroundwaterInitialFillPermille = 1, 3
	m.Soil.Profiles[0].CapacityMm, m.Soil.Profiles[0].InitialFillPermille = 1, 3
	bed := Cell{1, 1, 1}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if (Cell{x, y, z}) == bed {
			return bt.Dirt
		}
		return air
	}, nil)
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 250, FilmRemainderUL: 9}}
	s.fields.OpeningML += 250
	s.fields.OpeningRemainderUL += 9
	stampTerrain(t, s, cellWrite{C: bed, M: air})
	if _, ok := s.FieldAt(bed); ok || len(s.fields.Patches) != 0 || len(s.fields.Pending) != 1 || s.fields.ExcavatedNutrients != 3 {
		t.Fatalf("last support retained or unaccounted: %+v", s.fields.fieldRecord)
	}
	// No support remains. The old film and both 750 µL stores wait together.
	want := bedBalance{Bed: bed, FilmML: 251, FilmRemainderUL: 509}
	if s.fields.Pending[0] != want {
		t.Fatalf("pending %+v want %+v", s.fields.Pending, want)
	}
	original := mustHash(t, s)
	restored := requireRestores(t, s, "support gone")
	clone := s.Clone()
	for _, r := range []*State{clone, restored} {
		stampTerrain(t, r, cellWrite{C: bed, M: bt.Dirt})
		stampTerrain(t, r, cellWrite{C: Cell{1, 4, 1}, M: bt.Plank})
		sample, ok := r.FieldAt(bed)
		if !ok || sample.FilmML != 251 || sample.FilmRemainderUL != 509 || sample.WaterML != 0 || sample.WaterRemainderUL != 0 || sample.GroundML != 0 || sample.GroundRemainderUL != 0 || sample.Nutrients != 0 || len(r.fields.Pending) != 0 || r.fields.ExcavatedNutrients != 3 {
			t.Fatalf("resolved twice or new block funded: %+v", sample)
		}
		requireRestores(t, r, "new receiver")
	}
	if mustHash(t, s) != original || mustHash(t, restored) != mustHash(t, clone) {
		t.Fatal("site balance leaked or restore diverged")
	}
}

func TestW3SurfacesCheckpoint(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, fieldTestFill, nil)
	bed := Cell{0, 1, 0}
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 1}}
	s.fields.OpeningML++
	for _, tc := range []struct {
		name        string
		breakRecord func(*fieldState, *fieldPatch)
	}{
		{"negative film credit", func(_ *fieldState, p *fieldPatch) { p.Beds[0].FilmRemainderUL = -1 }},
		{"whole film credit", func(_ *fieldState, p *fieldPatch) { p.Beds[0].FilmRemainderUL = 1000 }},
		{"duplicate pending credit", func(f *fieldState, p *fieldPatch) { f.Pending = []bedBalance{p.Beds[0]} }},
		{"pending outside", func(f *fieldState, p *fieldPatch) { f.Pending = []bedBalance{{Bed: Cell{-1, 1, 0}, FilmML: 3}} }},
		{"excavation", func(f *fieldState, _ *fieldPatch) { f.ExcavatedNutrients = -1 }},
		{"infiltration", func(_ *fieldState, p *fieldPatch) { p.Zones[0].InfiltrationCarryML = 16 }},
		{"drainage", func(_ *fieldState, p *fieldPatch) { p.Zones[0].DrainageCarryML = -1 }},
		{"insufficient film headroom", func(_ *fieldState, p *fieldPatch) { p.Beds[0].FilmML = 1<<53 - 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clone := s.Clone()
			tc.breakRecord(clone.fields, terrainPatch(t, clone, bed))
			data, err := clone.MarshalCheckpoint()
			if tc.name == "pending outside" && err != nil && strings.Contains(err.Error(), "cell outside volume") {
				// A cell column has no code for a cell outside the volume.
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(data, s.bundle); err == nil {
				t.Fatal("invalid terrain balances survived restore")
			}
		})
	}
	p = terrainPatch(t, s, bed)
	p.Beds[0] = bedBalance{Bed: bed, FilmRemainderUL: 750}
	s.fields.OpeningML--
	s.fields.OpeningRemainderUL = 750
	restored := requireRestores(t, s, "fractional-only film")
	if sample, _ := restored.FieldAt(bed); sample.FilmML != 0 || sample.FilmRemainderUL != 750 {
		t.Fatalf("film: %+v", sample)
	}
}

func TestW3SurfacesUnderDeckFlow(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Clock.StartTimeOfDay = 0.5
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 1:
			return bt.Dirt
		case y == 2 && z == 5 && x == 4:
			return bt.Water
		case y == 2:
			return bt.Stone
		case y == 4 && z == 5 && x == 5:
			return bt.Plank
		}
		return air
	}, []contracts.WaterBody{pool("wb_test", Cell{4, 2, 5}, nil, []int32{0, 0, 1}, 1400)})
	bed, deck := Cell{5, 1, 5}, Cell{5, 4, 5}
	stampTerrain(t, s, cellWrite{C: Cell{5, 2, 5}, M: air})
	opening, ok := s.FieldAt(bed)
	if !ok || opening.LightPermille != 0 || opening.DepthMM != 0 {
		t.Fatalf("opening: %+v", opening)
	}
	// Wake both sides of a sleeping patch seam without repartitioning
	// every soil zone for an air-to-liquid write.
	for _, x := range []int{4, 5} {
		s.fields.setActive(s.bundle.fields.patchKey(x, 5), false)
	}
	staged := s.Clone()
	e := flowOf(t, staged, stepWaterWith(t, staged, LiquidSystem{}))
	if err := staged.StampBlocks(2, e); err != nil {
		t.Fatal(err)
	}
	for _, next := range []*State{staged, requireRestores(t, staged, "under-deck flow")} {
		below, ok := next.FieldAt(bed)
		if !ok || below.WaterML != opening.WaterML || below.DepthMM != 200 || below.LightPermille != 0 {
			t.Fatalf("covered bed after spread: %+v", below)
		}
		if sample, ok := next.FieldAt(deck); !ok || sample.DepthMM != 0 || sample.LightPermille <= 0 {
			t.Fatalf("deck after spread: %+v", sample)
		}
		if c, ok := next.rainSurface(5, 5); !ok || c != deck {
			t.Fatalf("water stole roof rain: %v", c)
		}
		for _, x := range []int{4, 5} {
			if !slices.Contains(next.fields.Active, next.bundle.fields.patchKey(x, 5)) {
				t.Fatalf("flow did not wake patch at x=%d", x)
			}
		}
	}
	if original, _ := s.FieldAt(bed); original != opening {
		t.Fatal("under-deck flow leaked to parent")
	}
}

func TestW3PendingRefillUnderDeck(t *testing.T) {
	for _, height := range []int{1, 4} {
		m, cat := fieldTestInputs(t)
		bed := Cell{1, height, 1}
		deck := Cell{1, height + 2, 1}
		other := Cell{2, height, 1}
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			switch (Cell{x, y, z}) {
			case bed, other:
				return bt.Dirt
			case deck:
				return bt.Plank
			}
			return air
		}, nil)
		stampTerrain(t, s, cellWrite{C: bed, M: air}, cellWrite{C: other, M: air})
		if len(s.fields.Pending) != 2 {
			t.Fatalf("displaced water at two sites: %+v", s.fields.Pending)
		}
		waiting, untouched := s.fields.Pending[0], s.fields.Pending[1]
		stampTerrain(t, s, cellWrite{C: Cell{1, height + 1, 1}, M: bt.Plank})
		requireRestores(t, s, "before connecting deck")
		stampTerrain(t, s, cellWrite{C: bed, M: bt.Plank})
		requireRestores(t, s, "after connecting deck")
		if !slices.Equal(s.fields.Pending, []bedBalance{untouched}) || s.filmML(deck) != waiting.FilmML || waiting.FilmML <= 0 {
			t.Fatalf("height %d: film at deck %d, pending %+v, initial %+v", height, s.filmML(deck), s.fields.Pending, waiting)
		}
	}
}

// W3 spec: keep nutrients at the site while the support remains. A
// non-soil cover leaves the soil block in place, so uncovering it must
// give back the same stock and record no excavation loss (ADR 0016).
func TestW4CoveredSoilKeepsNutrients(t *testing.T) {
	bed, cover := Cell{1, 1, 1}, Cell{1, 2, 1}
	for _, m := range []struct {
		name string
		mat  uint16
	}{{"dirt", bt.Dirt}, {"plank", bt.Plank}, {"stone", bt.Stone}} {
		t.Run(m.name, func(t *testing.T) {
			s := rootWorld(t, 500, 7, rootID)
			if !s.Remove(rootID) {
				t.Fatal("remove owner")
			}
			want := terrainPatch(t, s, bed).Zones[0].Nutrients
			if want == 0 {
				t.Fatal("fixture bed has no nutrients")
			}
			stampTerrain(t, s, cellWrite{C: cover, M: m.mat})
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
			if got := s.WaterBudget(); got.ExcavatedNutrients != 0 || got.NutrientResidual != 0 {
				t.Fatalf("covering with %s booked %d units as excavated (residual %d)", m.name, got.ExcavatedNutrients, got.NutrientResidual)
			}
			s = requireRestores(t, s, "covered soil")
			stampTerrain(t, s, cellWrite{C: cover, M: air})
			if got := terrainPatch(t, s, bed).Zones[0].Nutrients; got != want {
				t.Fatalf("uncovered %s bed has %d nutrients, want %d", m.name, got, want)
			}
			if got := s.WaterBudget(); got.ExcavatedNutrients != 0 || got.NutrientResidual != 0 {
				t.Fatal(got)
			}
		})
	}
}

// requireSoilClosed checks both field identities and the excavation loss.
func requireSoilClosed(t *testing.T, s *State, excavated int64) {
	t.Helper()
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	if b := s.WaterBudget(); b.ExcavatedNutrients != excavated || b.NutrientResidual != 0 || b.ReturnedNutrients != 0 {
		t.Fatalf("excavated %d (want %d), returned %d, residual %d", b.ExcavatedNutrients, excavated, b.ReturnedNutrients, b.NutrientResidual)
	}
	// The lab reader keeps its own incremental stock index.
	if r := s.LabTickReading(); r.NutrientResidual != 0 {
		t.Fatalf("lab nutrient residual %d", r.NutrientResidual)
	}
}

func zoneNutrients(t *testing.T, s *State, bed Cell) int64 {
	t.Helper()
	z := terrainPatch(t, s, bed).zoneAt(bed)
	if z == nil {
		t.Fatalf("no zone at %v", bed)
	}
	return z.Nutrients
}

func bareBeds(t *testing.T, ids ...contracts.EntityID) *State {
	t.Helper()
	s := rootWorld(t, 500, 7, ids...)
	for _, id := range ids {
		if !s.Remove(id) {
			t.Fatal("remove owner", id)
		}
	}
	return s
}

func TestW4BuriedSoilStock(t *testing.T) {
	bed, cover, deck := Cell{1, 1, 1}, Cell{1, 2, 1}, Cell{1, 3, 1}
	t.Run("cover twice", func(t *testing.T) {
		s := bareBeds(t, rootID)
		want := zoneNutrients(t, s, bed)
		requireSoilClosed(t, s, 0) // warms the lab stock index
		stampTerrain(t, s, cellWrite{C: cover, M: bt.Plank})
		stampTerrain(t, s, cellWrite{C: deck, M: bt.Plank})
		requireSoilClosed(t, s, 0)
		s = requireRestores(t, s, "two covers")
		stampTerrain(t, s, cellWrite{C: deck, M: air})
		requireSoilClosed(t, s, 0)
		stampTerrain(t, s, cellWrite{C: cover, M: air})
		if got := zoneNutrients(t, s, bed); got != want || len(s.fields.Buried) != 0 {
			t.Fatalf("uncovered bed has %d, want %d", got, want)
		}
		requireSoilClosed(t, s, 0)
	})
	t.Run("dirt over the cover", func(t *testing.T) {
		s := bareBeds(t, rootID)
		want := zoneNutrients(t, s, bed)
		stampTerrain(t, s, cellWrite{C: cover, M: bt.Plank})
		stampTerrain(t, s, cellWrite{C: deck, M: bt.Dirt})
		// A newly placed block cannot inherit the stock below the plank.
		if got := zoneNutrients(t, s, deck); got != 0 {
			t.Fatalf("new top soil took %d units", got)
		}
		requireSoilClosed(t, s, 0)
		s = requireRestores(t, s, "dirt on the deck")
		stampTerrain(t, s, cellWrite{C: deck, M: air}, cellWrite{C: cover, M: air})
		if got := zoneNutrients(t, s, bed); got != want {
			t.Fatalf("uncovered bed has %d, want %d", got, want)
		}
		requireSoilClosed(t, s, 0)
	})
	// The stock stays at the bed whatever order or batch the deck and
	// its cover arrive in.
	for _, order := range []struct {
		name   string
		writes [][]cellWrite
	}{
		{"deck before the cover", [][]cellWrite{{{C: deck, M: bt.Dirt}}, {{C: cover, M: bt.Plank}}}},
		{"deck and cover together", [][]cellWrite{{{C: cover, M: bt.Plank}, {C: deck, M: bt.Dirt}}}},
		{"stone deck before the cover", [][]cellWrite{{{C: deck, M: bt.Stone}}, {{C: cover, M: bt.Plank}}}},
	} {
		t.Run(order.name, func(t *testing.T) {
			s := bareBeds(t, rootID)
			want := zoneNutrients(t, s, bed)
			for _, w := range order.writes {
				stampTerrain(t, s, w...)
			}
			if s.volume.At(deck.X, deck.Y, deck.Z) == bt.Dirt {
				if got := zoneNutrients(t, s, deck); got != 0 {
					t.Fatalf("deck took %d units from under the cover", got)
				}
			}
			if len(s.fields.Buried) != 1 || s.fields.Buried[0] != (buriedStock{Bed: bed, Nutrients: want}) {
				t.Fatal(s.fields.Buried)
			}
			requireSoilClosed(t, s, 0)
			s = requireRestores(t, s, order.name)
			stampTerrain(t, s, cellWrite{C: deck, M: air}, cellWrite{C: cover, M: air})
			if got := zoneNutrients(t, s, bed); got != want {
				t.Fatalf("uncovered bed has %d, want %d", got, want)
			}
			requireSoilClosed(t, s, 0)
		})
	}
	t.Run("dirt directly on the bed", func(t *testing.T) {
		s := bareBeds(t, rootID)
		want := zoneNutrients(t, s, bed)
		stampTerrain(t, s, cellWrite{C: deck, M: bt.Dirt}, cellWrite{C: cover, M: bt.Dirt})
		if got := zoneNutrients(t, s, deck); got != want || len(s.fields.Buried) != 0 {
			t.Fatalf("soil column top has %d, want %d, records %v", got, want, s.fields.Buried)
		}
		requireSoilClosed(t, s, 0)
	})
	t.Run("dug out under the cover", func(t *testing.T) {
		s := bareBeds(t, rootID)
		want := zoneNutrients(t, s, bed)
		requireSoilClosed(t, s, 0)
		stampTerrain(t, s, cellWrite{C: cover, M: bt.Plank})
		requireSoilClosed(t, s, 0)
		stampTerrain(t, s, cellWrite{C: bed, M: air})
		if len(s.fields.Buried) != 0 {
			t.Fatal("record outlived its soil", s.fields.Buried)
		}
		requireSoilClosed(t, s, want)
		requireRestores(t, s, "dug out")
	})
	t.Run("dug out onto lower soil", func(t *testing.T) {
		top, lower := Cell{15, 2, 6}, Cell{15, 1, 6}
		s := soilEditState(t, 0, map[Cell]contracts.BlockMaterialSlug{lower: "loam", top: "loam"}, false)
		want := zoneNutrients(t, s, top)
		if want == 0 {
			t.Fatal("fixture bed has no nutrients")
		}
		stampTerrain(t, s, cellWrite{C: Cell{15, 3, 6}, M: bt.Stone})
		if len(s.fields.Buried) != 1 || s.fields.Buried[0] != (buriedStock{Bed: top, Nutrients: want}) {
			t.Fatal(s.fields.Buried)
		}
		stampTerrain(t, s, cellWrite{C: top, M: air})
		if got := zoneNutrients(t, s, lower); got != want || len(s.fields.Buried) != 0 {
			t.Fatalf("lower soil has %d, want %d, records %v", got, want, s.fields.Buried)
		}
		requireSoilClosed(t, s, 0)
		requireRestores(t, s, "lower soil")
	})
	t.Run("soil replaced under the cover", func(t *testing.T) {
		s := bareBeds(t, rootID)
		want := zoneNutrients(t, s, bed)
		stampTerrain(t, s, cellWrite{C: cover, M: bt.Plank})
		stampTerrain(t, s, cellWrite{C: bed, M: bt.Stone})
		if len(s.fields.Buried) != 0 {
			t.Fatal("record outlived its soil", s.fields.Buried)
		}
		requireSoilClosed(t, s, want)
	})
	t.Run("partial cover", func(t *testing.T) {
		other := Cell{1, 1, 2}
		s := bareBeds(t, "ent_aaa", "ent_bbb")
		want := zoneNutrients(t, s, bed)
		if want != 14 {
			t.Fatalf("expected one two-bed zone with 14 units, got %d", want)
		}
		// The rest of the zone keeps the whole stock.
		stampTerrain(t, s, cellWrite{C: cover, M: bt.Plank})
		if got := zoneNutrients(t, s, other); got != want || len(s.fields.Buried) != 0 {
			t.Fatalf("remaining bed has %d, records %v", got, s.fields.Buried)
		}
		requireSoilClosed(t, s, 0)
		// Covering the last bed holds the stock there.
		stampTerrain(t, s, cellWrite{C: Cell{1, 2, 2}, M: bt.Plank})
		if len(s.fields.Buried) != 1 || s.fields.Buried[0] != (buriedStock{Bed: other, Nutrients: want}) {
			t.Fatal(s.fields.Buried)
		}
		requireSoilClosed(t, s, 0)
		s = requireRestores(t, s, "both covered")
		stampTerrain(t, s, cellWrite{C: cover, M: air})
		if got := zoneNutrients(t, s, bed); got != 0 {
			t.Fatalf("first bed took %d units held under the other", got)
		}
		stampTerrain(t, s, cellWrite{C: Cell{1, 2, 2}, M: air})
		if got := zoneNutrients(t, s, bed); got != want || len(s.fields.Buried) != 0 {
			t.Fatalf("rejoined zone has %d, want %d", got, want)
		}
		requireSoilClosed(t, s, 0)
	})
	t.Run("held litter", func(t *testing.T) {
		s, d := budgetLitter(t)
		if !s.Remove(rootID) {
			t.Fatal("remove owner")
		}
		support := cellOf(s.plants.Litter[0].Support)
		stock := zoneNutrients(t, s, support)
		stampTerrain(t, s, cellWrite{C: Cell{support.X, support.Y + 1, support.Z}, M: bt.Plank})
		requireSoilStep(t, s.decayLitter(d))
		if l := s.plants.Litter[0]; l.Held != 2 || s.fields.ReturnedNutrients != 0 || s.WaterBudget().ExcavatedNutrients != 0 {
			t.Fatal(l, s.WaterBudget())
		}
		requireSoilStep(t, s.checkPlantBalance())
		s = requireRestores(t, s, "stock and litter held")
		stampTerrain(t, s, cellWrite{C: Cell{support.X, support.Y + 1, support.Z}, M: air})
		if got := zoneNutrients(t, s, support); got != stock {
			t.Fatalf("uncovered bed has %d, want %d before the litter returns", got, stock)
		}
		requireSoilStep(t, s.decayLitter(1))
		if got := zoneNutrients(t, s, support); got != stock+2 || s.fields.ReturnedNutrients != 2 || len(s.plants.Litter) != 0 {
			t.Fatalf("bed has %d after the litter return, want %d", got, stock+2)
		}
		requireSoilStep(t, s.checkPlantBalance())
	})
}

func TestW4BuriedSoilStockCorruption(t *testing.T) {
	covered := bareBeds(t, "ent_aaa", "ent_bbb")
	stampTerrain(t, covered, cellWrite{C: Cell{1, 2, 1}, M: bt.Plank}, cellWrite{C: Cell{1, 2, 2}, M: bt.Plank})
	if len(covered.fields.Buried) != 2 {
		t.Fatal(covered.fields.Buried)
	}
	requireRestores(t, covered, "two records")
	exposed := bareBeds(t, "ent_aaa", "ent_bbb")
	for _, tc := range []struct {
		name    string
		base    *State
		corrupt func(w *State)
	}{
		{"duplicate", covered, func(w *State) { w.fields.Buried[1] = w.fields.Buried[0] }},
		{"unordered", covered, func(w *State) { b := w.fields.Buried; b[0], b[1] = b[1], b[0] }},
		{"zero", covered, func(w *State) { w.fields.Buried[0].Nutrients = 0 }},
		{"unbalanced", covered, func(w *State) { w.fields.Buried[0].Nutrients++ }},
		{"outside", covered, func(w *State) { w.fields.Buried[0].Bed.X = -1 }},
		{"on the cover", covered, func(w *State) { w.fields.Buried[0].Bed.Y++ }},
		{"in the air", covered, func(w *State) { w.fields.Buried[0].Bed.Y += 2 }},
		// Soil with nothing on it: the zone still holds its stock, so
		// moving one unit into a record keeps the books balanced.
		{"exposed soil", exposed, func(w *State) {
			bed := Cell{1, 1, 1}
			i, ok := w.fields.patchIndex(w.bundle.fields.patchKey(bed.X, bed.Z))
			if !ok {
				t.Fatal("no patch")
			}
			w.fields.editPatch(i).zoneAt(bed).Nutrients--
			w.fields.Buried = []buriedStock{{Bed: bed, Nutrients: 1}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := tc.base.Clone()
			w.fields.detach()
			w.fields.Buried = slices.Clone(w.fields.Buried)
			tc.corrupt(w)
			raw, err := w.MarshalCheckpoint()
			if tc.name == "outside" && err != nil && strings.Contains(err.Error(), "cell outside volume") {
				// A cell column has no code for a cell outside the volume.
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = RestoreCheckpoint(raw, w.bundle); err == nil {
				t.Fatal("accepted a corrupt buried record")
			}
		})
	}
}

// A fork owns its buried records: uncovering one bed and digging out the
// other on either branch leaves the other branch's records untouched.
func TestW4BuriedSoilStockFork(t *testing.T) {
	for _, forkEdits := range []bool{true, false} {
		s := bareBeds(t, "ent_aaa", "ent_bbb")
		stampTerrain(t, s, cellWrite{C: Cell{1, 2, 1}, M: bt.Plank}, cellWrite{C: Cell{1, 2, 2}, M: bt.Plank})
		if len(s.fields.Buried) != 2 {
			t.Fatal(s.fields.Buried)
		}
		fork := s.Clone()
		edited, kept := fork, s
		if !forkEdits {
			edited, kept = s, fork
		}
		records, budget, hash := slices.Clone(kept.fields.Buried), kept.WaterBudget(), mustHash(t, kept)
		stampTerrain(t, edited, cellWrite{C: Cell{1, 2, 1}, M: air})
		stampTerrain(t, edited, cellWrite{C: Cell{1, 1, 2}, M: air})
		if len(edited.fields.Buried) != 0 {
			t.Fatal("edited branch kept", edited.fields.Buried)
		}
		requireSoilClosed(t, edited, 7)
		if !slices.Equal(kept.fields.Buried, records) || kept.WaterBudget() != budget || mustHash(t, kept) != hash {
			t.Fatalf("fork edits %t: the other branch changed: %v", forkEdits, kept.fields.Buried)
		}
		requireSoilClosed(t, kept, 0)
	}
}
