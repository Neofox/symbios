package world

import (
	"fmt"
	"reflect"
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
		s.exchangeSoil(300000)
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
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, true)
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
		branch.exchangeSoil(300000)
		if branch.routeSurface(3) != 3 || branch.fields.Surface.Walk == nil {
			t.Fatal("no in-flight walk")
		}
	}
	if mustHash(t, s) != mustHash(t, awake) {
		t.Fatal("storm diverged from fully awake reference")
	}
	r := requireRestores(t, s, "mid-queue")
	base := s.FieldWork()
	staged := s.Clone()
	staged.routeSurface(1)
	if s.FieldWork() != base || staged.FieldWork().RouteVisits != base.RouteVisits+1 {
		t.Fatal("measurement escaped staged state", base, s.FieldWork(), staged.FieldWork())
	}
	for _, branch := range []*State{s, r, awake} {
		stampTerrain(t, branch, cellWrite{C: Cell{c.cut.X, 3, c.cut.Z}, M: air})
	}
	for step := range 25 {
		var want StepOutput
		for j, branch := range []*State{awake, s, r} {
			out := branch.Step([]System{LiquidSystem{}})
			if j == 0 {
				want = out
			} else if !reflect.DeepEqual(out, want) {
				t.Fatalf("events diverged after edit at %d", step)
			}
		}
	}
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
	all.fields.catchments = [16][]int{}
	for i := range all.fields.Patches {
		all.fields.catchments[15] = append(all.fields.catchments[15], i)
	}
	for _, r := range []*State{s, cold, all} {
		r.exchangeSoil(300000)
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
	s.exchangeSoil(300000)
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
				s.exchangeSoil(300000)
				s.routeSurface(8192)
				w = s.FieldWork()
			}
			b.ReportMetric(float64(w.ColumnInspections), "columns/op")
			b.ReportMetric(float64(w.RouteVisits), "visits/op")
		})
	}
}
