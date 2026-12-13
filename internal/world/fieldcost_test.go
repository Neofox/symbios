package world

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// Each wet support lies in a separate one-column hollow. Extend the cold
// rock shelf independently of the number of local storm cells.
func costStorm(t testing.TB, width, wet int) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Blocks.Volume.Size.X = int64(width)
	m.Soil.GroundwaterInitialFillPermille = 0
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		// Reserve a genuinely empty patch for a local insertion.
		if x >= 1 && x <= 4 && z >= 9 && z <= 12 {
			return air
		}
		h := 3
		if x%4 == 2 && z == 2 {
			h = 1
		}
		if y <= h {
			return bt.Stone
		}
		return air
	}, nil)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	s.Tick = 3000
	for j := range wet {
		bed := Cell{4*j + 2, 1, 2}
		i, _ := s.fields.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
		p := s.fields.editPatch(i)
		p.Beds = creditFilm(p.Beds, bedBalance{Bed: bed, FilmML: 40000})
		s.fields.setActive(p.Key, true)
		s.fields.AdmittedRainML += 40000
	}
	return s
}

func TestW3WorkBounds(t *testing.T) {
	measure := func(width, wet int) FieldWork {
		s := costStorm(t, width, wet)
		requireSoilStep(t, s.exchangeSoil(300000))
		s.routeSurface(8192)
		w := s.FieldWork()
		if w.ActivePatches != wet || w.SoilPatches != wet || w.RouteVisits == 0 || w.RouteVisits > 8192 || w.ColumnInspections == 0 || w.WaitingPools != wet {
			t.Fatalf("width %d, storm %d: %+v", width, wet, w)
		}
		s.Tick += 5
		due := s.FieldWork()
		if due.MaxWaitTicks != 5 {
			t.Fatalf("age: %+v", due)
		}
		(LiquidSystem{}).Step(s, &StepOutput{})
		if w := s.FieldWork(); w.WaitingPools != 0 || w.RouteVisits > 8192 {
			t.Fatal(w)
		}
		s.Tick += 5
		(LiquidSystem{}).Step(s, &StepOutput{})
		quietWaterColumnScans := s.FieldWork().ColumnInspections
		if quietWaterColumnScans != 0 || s.FieldWork().RouteVisits != 0 {
			t.Fatal(s.FieldWork())
		}
		t.Logf("width=%d rainCells=%d work=%+v", width, wet, w)
		return w
	}
	small, large, storm := measure(32, 2), measure(96, 2), measure(96, 6)
	if small.RouteVisits != large.RouteVisits || small.ColumnInspections != large.ColumnInspections || storm.ColumnInspections <= large.ColumnInspections || storm.RouteVisits <= large.RouteVisits {
		t.Fatal(small, large, storm)
	}
}

func TestW3WorkBoundsReference(t *testing.T) {
	rock, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, true)
	// The edit exposes a permeable floor that on subsequent exchanges
	// can take water from the already flooded basin.
	m := rock.bundle.manifest
	soil := m.Soil
	soil.Profiles = slices.Clone(soil.Profiles)
	soil.Profiles[0].InfiltrationMmPerHour = 30
	m.Soil = soil
	_, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 { return rock.at(Cell{x, y, z}) }, nil)
	awake := s.Clone()
	for _, branch := range []*State{s, awake} {
		i, _ := branch.fields.patchIndex(branch.bundle.fields.patchKey(c.inlet.X, c.inlet.Z))
		p := branch.fields.editPatch(i)
		p.Beds = creditFilm(p.Beds, bedBalance{Bed: c.inlet, FilmML: 285000})
		branch.fields.setActive(p.Key, true)
		branch.fields.AdmittedRainML += 285000
		if branch == awake {
			for _, p := range branch.fields.Patches {
				branch.fields.setActive(p.Key, true)
			}
		}
		requireSoilStep(t, branch.exchangeSoil(300000))
		if branch.routeSurface(3) != 3 || branch.fields.Surface.Walk == nil {
			t.Fatal("no in-flight walk")
		}
	}
	if mustHash(t, s) != mustHash(t, awake) {
		t.Fatal("storm diverged from fully awake reference")
	}
	systems := []System{SoilSystem{}, LiquidSystem{}}
	step := scheduledSteps(t, s, systems...)
	r := requireRestores(t, s, "mid-queue")
	steps := []func() StepOutput{scheduledSteps(t, awake, systems...), step, scheduledSteps(t, r, systems...)}
	base := s.FieldWork()
	staged := s.Clone()
	staged.routeSurface(1)
	if s.FieldWork() != base || staged.FieldWork().RouteVisits != base.RouteVisits+1 {
		t.Fatal("measurement escaped staged state", base, s.FieldWork(), staged.FieldWork())
	}
	for _, branch := range []*State{s, r, awake} {
		stampTerrain(t, branch, cellWrite{C: Cell{c.cut.X, 3, c.cut.Z}, M: air}, cellWrite{C: c.floor, M: bt.Dirt})
	}
	soilExchanges := 0
	initial, _ := s.FieldAt(c.floor)
	for step := range 6005 {
		var want StepOutput
		for j, branch := range []*State{awake, s, r} {
			due := (branch.Tick+1)%contracts.Tick((SoilSystem{}).Cadence(branch)) == 0
			if j == 0 && due {
				for _, p := range branch.fields.Patches {
					branch.fields.setActive(p.Key, true)
				}
			}
			out := steps[j]()
			for _, draft := range out.Events {
				if e := draft.Payload.BlocksChangedEvent; e != nil {
					if err := branch.StampBlocks(contracts.EventSeq(branch.BlocksRevision()+1), e); err != nil {
						t.Fatal(err)
					}
				}
			}
			if due && j == 0 && branch.FieldWork().SoilPatches == len(branch.fields.Patches) {
				soilExchanges++
			}
			if j > 0 && due && mustHash(t, branch) != mustHash(t, awake) {
				t.Fatalf("soil exchange diverged at %d", branch.Tick)
			}
			if j == 0 {
				want = out
			} else if !reflect.DeepEqual(out, want) {
				t.Fatalf("events diverged after edit at %d", step)
			}
		}
	}
	last, _ := s.FieldAt(c.floor)
	if soilExchanges < 2 || !last.HasSoil || last.WaterML == initial.WaterML {
		t.Fatalf("missed post-edit soil exchange: exchanges=%d water %d -> %d", soilExchanges, initial.WaterML, last.WaterML)
	}
	t.Logf("after the edit and mid-queue restore: %d soil exchanges, %d -> %d mL in edited bed", soilExchanges, initial.WaterML, last.WaterML)
	if s.FieldWork().QueuedSeeds != 0 || mustHash(t, s) != mustHash(t, r) || mustHash(t, s) != mustHash(t, awake) || s.WaterBudget().ResidualML != 0 {
		t.Fatal("edited catchment diverged")
	}
}

func TestW3WorkBoundsRegionalRain(t *testing.T) {
	s := costStorm(t, 96, 0)
	s.admitRain(contracts.WeatherRegionNorthwest, 1)
	cold := requireRestores(t, s, "regional catch before exchange")
	all := s.Clone()
	// Feed the independent reference every patch, in original patch order.
	// Identical admissions and soils must yield identical canonical state.
	all.fields.catchments = [16][]patchKey{}
	for _, p := range all.fields.Patches {
		all.fields.catchments[15] = append(all.fields.catchments[15], p.Key)
	}
	for _, r := range []*State{s, cold, all} {
		requireSoilStep(t, r.exchangeSoil(300000))
	}
	if s.FieldWork().ColumnInspections >= all.FieldWork().ColumnInspections || s.FieldWork() != cold.FieldWork() || mustHash(t, s) != mustHash(t, all) || mustHash(t, cold) != mustHash(t, all) {
		t.Fatalf("regional/reference work %+v / %+v", s.FieldWork(), all.FieldWork())
	}
}

// The wide, continuous storm saturates a water step. Preserve and then
// service the deferred work. Restore midway at the physical budget.
func TestW3WorkBoundsStormQueue(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Blocks.Volume.Size.X, m.Blocks.Volume.Size.Z = 96, 48
	m.Soil.GroundwaterInitialFillPermille = 0
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if y == 1 {
			return bt.Stone
		}
		return air
	}, nil)
	for i, r := range weatherRegions {
		s.weather.Regions[i].HumidityPermille = 1000
		s.admitRain(r, 1)
	}
	s.Tick = 3000
	requireSoilStep(t, s.exchangeSoil(300000))
	fieldWaterStep(t, s, LiquidSystem{})
	first := s.FieldWork()
	if first.RouteVisits != 8192 || first.QueuedSeeds == 0 {
		t.Fatalf("no deferred work: %+v", first)
	}
	r := requireRestores(t, s, "full visit budget")
	for range 10 {
		fieldWaterStep(t, s, LiquidSystem{})
		fieldWaterStep(t, r, LiquidSystem{})
		w := s.FieldWork()
		if w.RouteVisits > 8192 || w != r.FieldWork() {
			t.Fatal(w, r.FieldWork())
		}
		if w.QueuedSeeds == 0 {
			break
		}
	}
	if s.FieldWork().QueuedSeeds != 0 || mustHash(t, s) != mustHash(t, r) || s.CheckFieldBalances() != nil {
		t.Fatal("deferred storm did not settle")
	}
}

func TestW3WorkBoundsCapacity(t *testing.T) {
	s, bed := fieldFullTable(t)
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 160450}}
	s.fields.AdmittedRainML += 160450
	s.seedSurface()
	fieldWaterStep(t, s, LiquidSystem{})
	w := s.FieldWork()
	reading := s.LabTickReading()
	if !reading.CapacityLimited || reading.Delay == nil || w.BodyCapacityDenials != 1 || w.WaitingPools != 1 || w.Bodies != w.BodyLimit || w != reading.Work {
		t.Fatalf("omitted denial or access failure: %+v", w)
	}
}

func TestW3WorkBoundsChargedChunks(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Blocks.Volume.Size.X = 32
	m.Soil.GroundwaterInitialFillPermille = 0
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case x == 17 && y == 2 && z == 2:
			return bt.Water
		case x == 16 && y == 2 && z == 2:
			return bt.Dirt
		case x == 15 && y >= 2 && z == 2:
			return air
		case y <= 3:
			return bt.Stone
		default:
			return air
		}
	}, []contracts.WaterBody{pool("wb_wet", Cell{17, 2, 2}, nil, []int32{0, 0, 1}, 1004)})
	bed := Cell{15, 1, 2}
	if !s.volume.Wet(16, 2, 2) {
		t.Fatal("cross-chunk neighbour must already be wet")
	}
	p := terrainPatch(t, s, bed)
	p.Beds = []bedBalance{{Bed: bed, FilmML: 40000}}
	s.fields.AdmittedRainML += 40000
	s.queuePool(bed, 40000)
	e := fieldWaterStep(t, s, LiquidSystem{})
	if e == nil || len(e.Chunks) != 1 || s.FieldWork().TouchedChunks != 2 || !s.volume.Wet(16, 2, 2) {
		t.Fatalf("flow=%+v work=%+v", e, s.FieldWork())
	}
}

func TestW3WorkBoundsLastSlot(t *testing.T) {
	base, first := fieldFullTable(t)
	bodies := base.volume.Water()
	empty := cellOf(bodies[len(bodies)-1].Anchor)
	// Remove one authored body. The second dry hollow is independent
	// of the first and both can fund a formation in the same pass.
	second := Cell{48, 1, 40}
	_, cat := fieldTestInputs(t)
	s := liquidTestState(t, base.bundle.manifest, cat, func(x, y, z int) uint16 {
		if (Cell{x, y, z}) == empty {
			return bt.Stone
		}
		if x == second.X && z == second.Z && y > second.Y {
			return air
		}
		return base.at(Cell{x, y, z})
	}, bodies[:len(bodies)-1])
	for _, bed := range []Cell{first, second} {
		p := terrainPatch(t, s, bed)
		p.Beds = []bedBalance{{Bed: bed, FilmML: 40000}}
		s.fields.AdmittedRainML += 40000
		s.queuePool(bed, 40000)
	}
	if w := s.FieldWork(); w.Bodies != 255 || w.WaitingPools != 2 {
		t.Fatal(w)
	}
	fieldWaterStep(t, s, LiquidSystem{})
	w := s.FieldWork()
	if w.Bodies != 256 || w.WaitingPools != 1 || w.BodyCapacityDenials != 1 || s.WaterBudget().PendingML != 40000 {
		t.Fatalf("last-slot accounting: %+v", w)
	}
}

func TestW3WorkBoundsLocalEdit(t *testing.T) {
	measure := func(width, wet int) FieldWork {
		s := costStorm(t, width, wet)
		requireSoilStep(t, s.exchangeSoil(300000))
		fieldWaterStep(t, s, LiquidSystem{})
		s.Tick++
		bed := Cell{1, 1, 9}
		if p, _ := s.fieldColumn(bed.X, bed.Z); p != nil {
			t.Fatal("patch already exists")
		}
		stampTerrain(t, s, cellWrite{C: bed, M: bt.Dirt})
		requireSoilStep(t, s.exchangeSoil(300000))
		w := s.FieldWork()
		if w.WaterPageProbes != (wet+3)/4 || w.EditRegionInspections != 1 {
			t.Fatalf("width %d storm %d: %+v", width, wet, w)
		}
		t.Logf("width %d storm %d after insertion: %+v", width, wet, w)
		return w
	}
	a, b, c := measure(32, 2), measure(96, 2), measure(96, 6)
	if a.WaterPageProbes != b.WaterPageProbes || a.EditRegionInspections != b.EditRegionInspections || a.ColumnInspections != b.ColumnInspections || c.ColumnInspections <= b.ColumnInspections {
		t.Fatal(a, b, c)
	}
}

// A structural edit shifts later indices in the sorted checkpoint record.
// Compare the live lookup against a freshly rebuilt directory through both
// insertion and removal. The untouched sibling must keep its old membership.
func TestW3WorkBoundsEditMembership(t *testing.T) {
	parent := costStorm(t, 96, 0)
	before := mustHash(t, parent)
	live := parent.Clone()
	bed := Cell{1, 1, 9}
	for _, material := range []uint16{bt.Dirt, air} {
		stampTerrain(t, live, cellWrite{C: bed, M: material})
		rebuilt := requireRestores(t, live, "structural terrain edit")
		for _, s := range []*State{live, rebuilt} {
			for i, region := range weatherRegions {
				s.admitRain(region, int64(i+1))
			}
			s.flushRain()
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		}
		if mustHash(t, live) != mustHash(t, rebuilt) {
			t.Fatal("edited rain membership diverged from restored geometry")
		}
	}
	if mustHash(t, parent) != before {
		t.Fatal("edit leaked to parent")
	}
}

func TestW3WorkBoundsSpillInvalidation(t *testing.T) {
	s := shareWorld(t)
	src, _ := s.liquids.index.slotOf("wb_s")
	original := s.planSpill(src)
	r := s.Clone()
	// A solid under one lip changes its landing without changing any
	// water level or relabelling any liquid cell.
	r.applyCells([]cellWrite{{C: Cell{12, 3, 10}, M: bt.Stone}})
	after := r.planSpill(src)
	if len(original.falls) != 3 || len(after.falls) != 2 || len(s.planSpill(src).falls) != 3 {
		t.Fatalf("edited fall escaped clone: %v -> %v", original.falls, after.falls)
	}
	// Raising the other receiver closes the remaining falls, also without
	// changing the source level, its lips or its own volume.
	x := r.liquids.index
	recv, _ := x.slotOf("wb_a")
	x.setBody(recv, x.kindOf(recv), x.levelOf(src), x.litersOf(recv))
	if falls := r.planSpill(src).falls; len(falls) != 0 {
		t.Fatal("stale target levels", falls)
	}
}

func BenchmarkW3Catchment(b *testing.B) {
	for _, c := range []struct{ width, wet int }{{32, 2}, {96, 2}, {96, 6}} {
		b.Run(fmt.Sprintf("width%d/storm%d", c.width, c.wet), func(b *testing.B) {
			start := costStorm(b, c.width, c.wet)
			var w FieldWork
			for b.Loop() {
				s := start.Clone()
				requireSoilStep(b, s.exchangeSoil(300000))
				s.routeSurface(8192)
				w = s.FieldWork()
			}
			b.ReportMetric(float64(w.ColumnInspections), "columns/op")
			b.ReportMetric(float64(w.RouteVisits), "visits/op")
		})
	}
}

// Measure the complete local edit on a fork. Timing and allocations include
// copy-on-write directories and shifts of the sorted checkpoint patch list.
func BenchmarkW3CatchmentLocalEdit(b *testing.B) {
	for _, c := range []struct{ width, wet int }{{32, 2}, {96, 2}, {96, 6}} {
		b.Run(fmt.Sprintf("width%d/storm%d", c.width, c.wet), func(b *testing.B) {
			start := costStorm(b, c.width, c.wet)
			requireSoilStep(b, start.exchangeSoil(300000))
			start.Tick += 5
			(LiquidSystem{}).Step(start, &StepOutput{})
			start.Tick++
			var w FieldWork
			for b.Loop() {
				s := start.Clone()
				stampTerrain(b, s, cellWrite{C: Cell{1, 1, 9}, M: bt.Dirt})
				requireSoilStep(b, s.exchangeSoil(300000))
				w = s.FieldWork()
			}
			b.ReportMetric(float64(w.WaterPageProbes), "water-pages/op")
			b.ReportMetric(float64(w.EditRegionInspections), "region-inspections/op")
			b.ReportMetric(float64(w.ColumnInspections), "columns/op")
		})
	}
}

// A single pulse in the middle of a flat wider than a liquid step. The
// first cut must save a nonempty heap, not just a list of donors.
func wideRunoff(t testing.TB) *State {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Blocks.Volume.Size.X, m.Blocks.Volume.Size.Z = 128, 96
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if y == 1 {
			return bt.Stone
		}
		return air
	}, nil)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	s.Tick = 3000
	bed := Cell{64, 1, 48}
	i, _ := s.fields.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
	p := s.fields.editPatch(i)
	p.Beds = creditFilm(p.Beds, bedBalance{Bed: bed, FilmML: 1000})
	s.fields.setActive(p.Key, true)
	s.fields.AdmittedRainML += 1000
	requireSoilStep(t, s.exchangeSoil(300000))
	return s
}

func BenchmarkRunoffWideFrontier(b *testing.B) {
	benchmarkRunoffFork(b, wideRunoff(b))
}

func BenchmarkRunoffWideBalance(b *testing.B) {
	s := wideRunoff(b)
	s.routeSurface(surfaceVisitLimit)
	s.routeSurface(surfaceVisitLimit)
	if w := s.fields.Surface.Walk; w == nil || len(w.Frontier) != 0 || w.Donor == 0 {
		b.Fatal("expected a partially balanced contour")
	}
	benchmarkRunoffFork(b, s)
}

func benchmarkRunoffFork(b *testing.B, s *State) {
	initial := s.FieldWork()
	var w FieldWork
	for b.Loop() {
		branch := s.Clone()
		branch.routeSurface(surfaceVisitLimit)
		w = branch.FieldWork()
	}
	b.ReportMetric(float64(w.ColumnInspections-initial.ColumnInspections), "columns/op")
	b.ReportMetric(float64(w.RouteVisits-initial.RouteVisits), "visits/op")
}
