package world

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// A two-column floor, a flat saddle and a second low spot behind
// a higher bank, all in the same 4×4 patch except the eastern outlet.
// The western ramp has a roof one cell above the incoming stream.
type runoffCut struct {
	inlet, ramp, floor, twin, saddle, cut, outlet, across Cell
}

func runoffLayout(t *testing.T, w, d, x, z int, origin contracts.Vec3, closed bool) (*State, runoffCut) {
	t.Helper()
	m, cat := liquidTestInputs(t, w, 32, d, bt.Rules(w, 32, d).Materials)
	template, _ := fieldTestInputs(t)
	m.Blocks.Volume.Origin = origin
	m.Climate, m.Soil = template.Climate, template.Soil
	m.Soil.GroundwaterInitialFillPermille = 0
	c := runoffCut{
		Cell{x, 3, z}, Cell{x + 1, 2, z}, Cell{x + 2, 1, z}, Cell{x + 2, 1, z + 1},
		Cell{x + 3, 2, z}, Cell{x + 4, 2, z}, Cell{x + 5, 0, z}, Cell{x + 2, 1, z + 3},
	}
	s := liquidTestState(t, m, cat, func(a, y, b int) uint16 {
		if a == x+1 && y == 5 && b == z {
			return bt.Plank
		}
		height := 5
		for _, bed := range []Cell{c.inlet, c.ramp, c.floor, c.twin, c.saddle, c.cut, c.outlet, c.across} {
			if bed.X == a && bed.Z == b {
				height = bed.Y
			}
		}
		if a == x+2 && b == z+2 || closed && a == x+4 && b == z {
			height = 3
		}
		if y <= height {
			return bt.Stone
		}
		return air
	}, nil)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	return s, c
}

// Account for a measured pulse at one support independently of the
// regional rain integrator. Production exchange must seed all routing.
func runoffPulse(t *testing.T, s *State, bed Cell, ml int64) {
	t.Helper()
	p := terrainPatch(t, s, bed)
	p.Beds = creditFilm(p.Beds, bedBalance{Bed: bed, FilmML: ml})
	s.fields.setActive(p.Key, true)
	s.fields.AdmittedRainML += ml
	requireSoilStep(t, s.exchangeSoil(300000))
}

func runoffFilm(t *testing.T, s *State, bed Cell) int64 {
	t.Helper()
	v, ok := s.FieldAt(bed)
	if !ok {
		t.Fatalf("missing support at %v", bed)
	}
	return v.FilmML
}

func runoffFinish(t *testing.T, s *State, limit int) int {
	t.Helper()
	var total int
	for range 10000 {
		n := s.routeSurface(limit)
		if n < 0 || n > limit {
			t.Fatalf("visited %d with budget %d", n, limit)
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return total
		}
		total += n
	}
	t.Fatal("surface work never drained")
	return 0
}

func TestW3Runoff(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, false)
	before := s.BlockSummary()
	for _, ml := range []int64{249998, 2, 7001} {
		runoffPulse(t, s, c.inlet, ml)
		runoffFinish(t, s, 8192)
		b := s.WaterBudget()
		crossRidgeML, outletML := runoffFilm(t, s, c.across), runoffFilm(t, s, c.outlet)
		// Two columns × 500 mm × 250 mL/mm, then the next mL
		// crosses the two-cell saddle, but never the higher bank.
		if ml == 7001 {
			if !(crossRidgeML == 0 && outletML > 0) || outletML != 7001 {
				t.Fatalf("across ridge %d, outlet %d, want 0 and 7001", crossRidgeML, outletML)
			}
		} else if crossRidgeML != 0 || outletML != 0 {
			t.Fatalf("escaped before overtopping: %d + %d", crossRidgeML, outletML)
		}
		want := min(b.AdmittedRainML/2, 125000)
		if a, d := runoffFilm(t, s, c.floor), runoffFilm(t, s, c.twin); a != want || d != want || b.RunoffML == 0 {
			t.Fatalf("no routed surface flow: beds %d and %d, want %d each, runoff %d", a, d, want, b.RunoffML)
		}
		if s.BlockSummary() != before || b.FilmML != b.AdmittedRainML || b.TransitML != 0 {
			t.Fatalf("field-only routing changed geometry or lost stock: %+v", b)
		}
	}
}

func TestW3RunoffExtent(t *testing.T) {
	type trace struct {
		work                                           int
		floor, twin, ramp, outlet, across, transferred int64
	}
	measure := func(w, d, x, z int, origin contracts.Vec3, extra int64) []trace {
		s, c := runoffLayout(t, w, d, x, z, origin, true)
		var out []trace
		for i, ml := range []int64{250000, extra, 0, 3000} {
			if i == 2 {
				if extra == 10000 && runoffFilm(t, s, c.saddle) != 0 {
					t.Fatal("saddle should still be dry")
				}
				stampTerrain(t, s, cellWrite{C: Cell{c.cut.X, 3, c.cut.Z}, M: air})
			} else {
				runoffPulse(t, s, c.inlet, ml)
			}
			n := runoffFinish(t, s, 1)
			out = append(out, trace{n, runoffFilm(t, s, c.floor), runoffFilm(t, s, c.twin), runoffFilm(t, s, c.ramp),
				runoffFilm(t, s, c.outlet), runoffFilm(t, s, c.across), s.WaterBudget().RunoffML})
		}
		if extra == 40000 && (out[1].floor != 135000 || out[1].ramp != 10000) {
			t.Fatalf("incorrect area fill: %+v", out[1])
		}
		if out[1].outlet != 0 || out[2].work == 0 || out[2].outlet != extra || out[3].outlet != extra+3000 || out[3].across != 0 {
			t.Fatalf("incorrect area fill or cut: %+v", out)
		}
		return out
	}
	for _, extra := range []int64{40000, 10000} {
		a := measure(48, 32, 4, 4, contracts.Vec3{}, extra)
		b := measure(96, 48, 12, 8, contracts.Vec3{X: -16, Y: -4.5, Z: 12}, extra)
		if !slices.Equal(a, b) {
			t.Fatalf("translated local traces differ: %+v vs %+v", a, b)
		}
		t.Logf("extra %d mL, both extents: %+v", extra, a)
	}
}

func TestW3RunoffDryPath(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Blocks.Volume.Size.X = 48
	m.Soil.GroundwaterInitialFillPermille = 0
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if z == 4 && x >= 4 && x <= 28 && y == 2 || x == 28 && z == 4 && y == 3 || x == 29 && z == 4 && y == 1 {
			return bt.Stone
		}
		return air
	}, nil)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	source, lip, outlet := Cell{4, 2, 4}, Cell{27, 2, 4}, Cell{29, 1, 4}
	// Empty dry-flat lists decode as [] before their first allocation.
	restored := requireRestores(t, s, "before the first retained dry path")
	for _, branch := range []*State{s, restored} {
		runoffPulse(t, branch, source, 10000)
		runoffFinish(t, branch, 1)
	}
	if mustHash(t, restored) != mustHash(t, s) {
		t.Fatal("first retained dry path diverged after restart")
	}
	if runoffFilm(t, s, source) != 10000 || runoffFilm(t, s, lip) != 0 {
		t.Fatal("expected a dry 23-cell path")
	}
	before := mustHash(t, s)
	for _, r := range []*State{s.Clone(), requireRestores(t, s, "retained dry path")} {
		stampTerrain(t, r, cellWrite{C: Cell{28, 3, 4}, M: air})
		r = requireRestores(t, r, "dry path queued after edit")
		if r.routeSurface(1) != 1 || runoffFilm(t, r, outlet) != 0 {
			t.Fatal("dry flat walked outside its budget")
		}
		r = requireRestores(t, r, "dry search in progress")
		if n := runoffFinish(t, r, 1); n < 23 || runoffFilm(t, r, source) != 0 || runoffFilm(t, r, outlet) != 10000 || r.WaterBudget().RunoffML != 10000 {
			t.Fatalf("dry path failed to release exactly once after %d more visits", n)
		}
	}
	if mustHash(t, s) != before || s.routeSurface(1) != 0 {
		t.Fatal("staged wake leaked into parent")
	}
}

func TestW3RunoffDeferred(t *testing.T) {
	newState := func() (*State, runoffCut) {
		s, c := runoffLayout(t, 48, 32, 12, 8, contracts.Vec3{}, false)
		p := terrainPatch(t, s, c.inlet)
		p.Beds = []bedBalance{{Bed: c.inlet, FilmRemainderUL: 775}}
		s.fields.OpeningRemainderUL = 775
		runoffPulse(t, s, c.inlet, 283000)
		return s, c
	}
	s, c := newState()
	quiet := s.bundle.fields.patchKey(c.outlet.X, c.outlet.Z)
	if slices.Contains(s.fields.Active, quiet) {
		t.Fatal("lower patch not asleep")
	}
	before := mustHash(t, s)
	if n := s.routeSurface(0); n != 0 || mustHash(t, s) != before {
		t.Fatal("zero budget changed state")
	}
	parent := s
	s = s.Clone()
	for range 3 {
		if s.routeSurface(1) != 1 {
			t.Fatal("dry hollow never reached")
		}
	}
	if mustHash(t, parent) != before {
		t.Fatal("in-flight walk escaped clone")
	}
	r := requireRestores(t, s, "inside priority flood")
	for range 200 {
		previous := mustHash(t, s)
		discarded := s.Clone()
		discarded.routeSurface(8192)
		if mustHash(t, s) != previous {
			t.Fatal("discarding a flood changed its parent")
		}
		n := s.routeSurface(1)
		if n != r.routeSurface(1) || mustHash(t, r) != mustHash(t, s) {
			t.Fatal("resumed flood diverged")
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
		r = requireRestores(t, r, "budget cut")
	}
	fresh, _ := newState()
	runoffFinish(t, fresh, 8192)
	if mustHash(t, fresh) != mustHash(t, s) || !slices.Contains(s.fields.Active, quiet) {
		t.Fatal("smaller budget changed results or receiver asleep")
	}
	if b := s.WaterBudget(); b.AdmittedRainML != 283000 || b.StoredRemainderUL != 775 || b.PendingML != 283000 || b.FilmML != 283000 || b.TransitML != 0 {
		t.Fatalf("duplicate catch or lost remainder: %+v", b)
	}
	if v, _ := s.FieldAt(c.inlet); v.FilmML != 0 || v.FilmRemainderUL != 775 {
		t.Fatalf("source fraction moved: %+v", v)
	}
	if got := runoffFilm(t, s, c.outlet); got != 33000 {
		t.Fatalf("outlet %d", got)
	}
}

func TestW3RunoffBlockedOffer(t *testing.T) {
	s := soilWorld(t, 0, 1, 0, false)
	bed := Cell{1, 1, 1}
	s.admitRain(contracts.WeatherRegionNorthwest, 136)
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	runoffFinish(t, s, 1)
	if b := s.WaterBudget(); b.FilmML != 33550 || b.PendingML != 33550 || b.InfiltrationML != 250 || b.FilmEvaporationML != 200 {
		t.Fatalf("expected one funded, undepleted offer: %+v", b)
	}
	s.queuePool(bed, 500000)
	s.queuePool(bed, 500000)
	if len(s.fields.Pools) != 1 || s.fields.Pools[0].ML != 33550 {
		t.Fatalf("duplicate or overdrawn offers: %+v", s.fields.Pools)
	}
	first := s.fields.Pools[0].Since
	for i := int64(1); i <= 4; i++ {
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		runoffFinish(t, s, 1)
		b := s.WaterBudget()
		if b.FilmML != 33550-i*450 || b.AdmittedRainML != 34000 {
			t.Fatalf("waiting water immune to loss or counted twice: %+v", b)
		}
		if i < 4 && (b.PendingML != b.FilmML || len(s.fields.Pools) != 1 || s.fields.Pools[0].Since != first) {
			t.Fatal("lost request or wait age")
		}
	}
	if len(s.fields.Pools) != 0 || s.WaterBudget().PendingML != 0 || runoffFilm(t, s, bed) != 31750 {
		t.Fatal("promoted less than 32 L")
	}
}

func TestW3RunoffUnavailable(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterInitialFillPermille = 0
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if z == 1 && x == 4 && y == 3 {
			return bt.Stone
		}
		return air
	}, nil)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	source, receiver := Cell{4, 3, 1}, Cell{5, 1, 1}
	runoffPulse(t, s, source, 33000)
	runoffFinish(t, s, 1)
	if runoffFilm(t, s, source) != 33000 {
		t.Fatal("unavailable receiver lost water")
	}
	s = requireRestores(t, s, "missing receiving column")
	stampTerrain(t, s, cellWrite{C: receiver, M: bt.Stone})
	runoffFinish(t, s, 1)
	if runoffFilm(t, s, receiver) != 33000 || s.WaterBudget().RunoffML != 33000 {
		t.Fatal("receiver did not resume exactly once")
	}
	stampTerrain(t, s, cellWrite{C: receiver, M: air})
	if b := s.WaterBudget(); b.PendingML != 33000 || len(s.fields.Pools) > 0 {
		t.Fatalf("unsupported offer duplicated: %+v", b)
	}
	s = requireRestores(t, s, "temporarily missing support")
	stampTerrain(t, s, cellWrite{C: receiver, M: bt.Stone})
	runoffFinish(t, s, 1)
	if len(s.fields.Pools) != 1 || s.fields.Pools[0].Bed != receiver || s.WaterBudget().StoredML != 33000 {
		t.Fatal("missing restored offer")
	}
}

func TestW3RunoffFlat(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, true)
	runoffPulse(t, s, c.floor, 31999)
	runoffFinish(t, s, 1)
	if runoffFilm(t, s, c.floor) != 31999 || runoffFilm(t, s, c.twin) != 0 || s.WaterBudget().PendingML != 0 {
		t.Fatal("sub-threshold film left its site on a closed flat")
	}
}

func TestW3RunoffRepeatedExchange(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, true)
	runoffPulse(t, s, c.inlet, 290000)
	for range 80 {
		// An unfinished flood should survive even an artificially tiny
		// budget spanning many more soil exchanges than in production.
		s.routeSurface(1)
		if runoffFilm(t, s, c.saddle) == 10000 && runoffFilm(t, s, c.ramp) == 10000 {
			break
		}
		requireSoilStep(t, s.exchangeSoil(300000))
	}
	if runoffFilm(t, s, c.saddle) != 10000 || s.WaterBudget().AdmittedRainML != 290000 {
		t.Fatal("repeated soil steps starved the deferred flat")
	}
}

func TestW3RunoffObstruction(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 12, 8, contracts.Vec3{}, false)
	runoffPulse(t, s, c.inlet, 290000)
	for range 100 {
		s.routeSurface(1)
		if w := s.fields.Surface.Walk; w != nil && w.Outlet != nil {
			break
		}
	}
	if w := s.fields.Surface.Walk; w == nil || w.Outlet == nil {
		t.Fatal("did not pause at the spill")
	}
	stampTerrain(t, s, cellWrite{C: Cell{c.cut.X, 3, c.cut.Z}, M: bt.Stone})
	s = requireRestores(t, s, "obstruction during spill")
	runoffFinish(t, s, 1)
	if runoffFilm(t, s, c.outlet) != 0 || runoffFilm(t, s, c.floor) != 135000 {
		t.Fatal("followed an obstructed path")
	}
}

func TestW3RunoffDense(t *testing.T) {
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
	requireSoilStep(t, s.exchangeSoil(300000))
	before := s.WaterBudget()
	work := s.routeSurface(100000)
	if work != 8192 {
		t.Fatalf("unexpected first budget %d", work)
	}
	work += runoffFinish(t, s, 8192)
	if work > 5*96*48 || before != s.WaterBudget() {
		t.Fatalf("whole-flat search repeated for individual seeds or changed water: work %d", work)
	}
	h := mustHash(t, s)
	for range 50 {
		if s.routeSurface(8192) != 0 {
			t.Fatal("quiet visit")
		}
	}
	if h != mustHash(t, s) {
		t.Fatal("quiet steps changed field work")
	}
}

func TestW3RunoffRainDuringWalk(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, false)
	runoffPulse(t, s, c.floor, 70000)
	s.routeSurface(1)
	s.admitRain(contracts.WeatherRegionNorthwest, 2)
	// A change away from the flood, but in its patch, flushes
	// the patch's entire prior catch before altering the exposure.
	stampTerrain(t, s, cellWrite{C: Cell{4, 6, 7}, M: bt.Plank})
	r := requireRestores(t, s, "same-patch surface rain")
	for _, w := range []*State{s, r} {
		runoffFinish(t, w, 1)
		if w.WaterBudget().AdmittedRainML != 70000+24*16*500 {
			t.Fatal("second credit for the same pulse")
		}
	}
	if mustHash(t, s) != mustHash(t, r) {
		t.Fatal("rain during traversal changed replay")
	}
}

func TestW3RunoffWaterReceiver(t *testing.T) {
	s := rainColumns(t, contracts.WaterBodyKindSea)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	source, under := Cell{1, 1, 2}, Cell{2, 1, 2}
	before := s.BlockSummary()
	runoffPulse(t, s, source, 2001)
	runoffFinish(t, s, 1)
	if s.BlockSummary() != before || runoffFilm(t, s, under) != 2001 || len(s.fields.Pools) != 1 || s.fields.Pools[0].Bed != under {
		t.Fatal("film did not reach the finite body")
	}
}

// Once routed water reaches an occupied bed it has a physical receiver.
// Its clearance cannot depend on finishing unrelated upstream work.
func TestW3RunoffReadyReceiver(t *testing.T) {
	s := rainColumns(t, contracts.WaterBodyKindSea)
	from, to := Cell{1, 1, 2}, Cell{2, 1, 2}
	p := terrainPatch(t, s, from)
	p.Beds = creditFilm(p.Beds, bedBalance{Bed: from, FilmML: 209347})
	s.fields.AdmittedRainML += 209347
	s.moveFilm(from, to, 209347, true)
	if len(s.fields.Pools) != 1 || s.readyPool(s.fields.Pools[0]) != 209347 {
		t.Fatal("arrival at existing pool did not offer its water")
	}
	// The next soil step may seed that site while an older walk is
	// still finding the other contributors to the outlet.
	a := terrainPatch(t, s, to)
	i, ok := slices.BinarySearchFunc(a.Beds, to, compareBalance)
	if !ok {
		t.Fatal("missing funded outlet")
	}
	a.Beds[i].Routing = true
	s.fields.Surface.Seeds = append(s.fields.Surface.Seeds, to)
	if s.readyPool(s.fields.Pools[0]) != 209347 {
		t.Fatal("a routing flag withheld settled outlet water")
	}
	fieldWaterStep(t, s, LiquidSystem{})
	if b := s.WaterBudget(); b.FieldInML != 209000 || b.FilmML != 347 || b.ResidualML != 0 {
		t.Fatalf("outlet credit %+v", b)
	}
}

func TestW3RunoffInvalidCheckpoint(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, false)
	runoffPulse(t, s, c.floor, 90000)
	s.routeSurface(1)
	requireRestores(t, s, "valid flat")
	check := func(name string, corrupt func(*fieldState)) {
		t.Helper()
		u := s.Clone()
		u.fields.detach()
		corrupt(u.fields)
		raw, err := u.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(raw, u.bundle); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
	check("unbounded cursor", func(f *fieldState) { f.Surface.Cursor = 3 })
	check("inflated flood", func(f *fieldState) { f.Surface.Walk.ML++ })
	check("invalid frontier", func(f *fieldState) { f.Surface.Walk.Frontier[0].Y-- })
	check("unreachable frontier", func(f *fieldState) { f.Surface.Walk.Frontier[0] = c.across })
	check("unreachable outlet", func(f *fieldState) { f.Surface.Walk.Outlet = &c.outlet })
	check("orphan seed", func(f *fieldState) { f.Surface.Seeds = []Cell{c.ramp} })
	runoffFinish(t, s, 1)
	check("duplicate offer", func(f *fieldState) { f.Pools[1] = f.Pools[0] })
	check("inflated offer", func(f *fieldState) { f.Pools[0].ML++ })
	check("future offer", func(f *fieldState) { f.Pools[0].Since = s.Tick + 1 })
}

func TestW3RunoffFairRetry(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, true)
	runoffPulse(t, s, c.floor, 90000)
	runoffPulse(t, s, c.across, 33000)
	if s.routeSurface(1) != 1 {
		t.Fatal("expected a partially visited contour")
	}
	// Repeated edits at the first seed must not postpone the other
	// basin forever. No water or pending offer crosses this bank.
	for i := range 32 {
		m := bt.Plank
		if i%2 == 1 {
			m = air
		}
		stampTerrain(t, s, cellWrite{C: Cell{c.floor.X, 6, c.floor.Z}, M: m})
		s.routeSurface(1)
		if len(s.fields.Pools) > 0 && s.fields.Pools[0].Bed == c.across {
			break
		}
	}
	if len(s.fields.Pools) != 1 || s.fields.Pools[0].Bed != c.across {
		t.Fatal("restarted seed starved independent hollow")
	}
	runoffFinish(t, s, 1)
	if len(s.fields.Pools) != 3 || s.WaterBudget().PendingML != 123000 {
		t.Fatal("restarted basin never caught up")
	}
}

func TestW3RunoffRevalidate(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, true)
	runoffPulse(t, s, c.inlet, 90000)
	runoffFinish(t, s, 1)
	offer := s.fields.Pools[0]
	if s.readyPool(offer) != 45000 {
		t.Fatal("funded bed unavailable")
	}
	requireSoilStep(t, s.exchangeSoil(300000))
	if s.readyPool(offer) != 0 {
		t.Fatal("reserved water during possible overflow")
	}
	runoffFinish(t, s, 1)
	stampTerrain(t, s, cellWrite{C: Cell{offer.Bed.X, offer.Bed.Y + 1, offer.Bed.Z}, M: bt.Stone})
	if s.readyPool(offer) != 0 {
		t.Fatal("accepted stale offer on buried support")
	}
	runoffFinish(t, s, 1)
	if s.WaterBudget().PendingML != 90000 || runoffFilm(t, s, c.twin) != 90000 {
		t.Fatal("relocated water did not reach the remaining hollow")
	}
}

func TestW3RunoffDeferredFraction(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, false)
	p := terrainPatch(t, s, c.inlet)
	p.Beds = []bedBalance{{Bed: c.inlet, FilmRemainderUL: 375}}
	s.fields.OpeningRemainderUL = 375
	runoffPulse(t, s, c.inlet, 25)
	s.weather.Regions[0].HumidityPermille = 0
	s.weather.Regions[0].TemperatureDeciC = 300
	requireSoilStep(t, s.exchangeSoil(millisPerHour))
	runoffFinish(t, s, 1)
	if a, _ := s.FieldAt(c.inlet); a.FilmML != 0 || a.FilmRemainderUL != 375 || s.WaterBudget().RunoffML != 0 {
		t.Fatalf("deferred fraction moved after evaporation: %+v", a)
	}
}

func TestW3RunoffWaitingAge(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, false)
	runoffPulse(t, s, c.floor, 250000)
	runoffFinish(t, s, 1)
	first := s.fields.Pools[0].Since
	s.Tick += 3000
	runoffPulse(t, s, c.floor, 42000)
	runoffFinish(t, s, 1)
	if len(s.fields.Pools) != 3 || s.fields.Pools[0].Since != first || s.fields.Pools[0].ML != 125000 {
		t.Fatalf("overtopping reset a funded waiting site's age: %+v", s.fields.Pools)
	}
}

// A funding hold from a preceding contour remains visible until the writer
// can resolve it. Its transient concentration in one column does not predict
// the depth after the open two-column basin has balanced.
func TestW3OpenContourPassability(t *testing.T) {
	s, c := runoffLayout(t, 48, 32, 4, 4, contracts.Vec3{}, false)
	runoffPulse(t, s, c.floor, 250000)
	s.queuePool(c.floor, 250000)
	if s.routeSurface(1) != 1 || s.fields.Surface.Walk == nil {
		t.Fatal("open contour was not staged")
	}
	b := s.WaterBudget()
	if b.PendingML != 250000 || b.FilmML != 250000 || b.CapacityLimited {
		t.Fatalf("premature isolated-column access verdict: %+v", b)
	}
	bindTestKernel(t, s, LiquidSystem{}, ActionSystem{})
	r := requireRestores(t, s, "open contour")
	for _, state := range []*State{s, r} {
		runoffFinish(t, state, 1)
		fieldWaterStep(t, state, LiquidSystem{})
		a, ok := state.FieldAt(c.floor)
		if !ok || a.DepthMM != 500 || !blockNav(t, state).Standable(Cell{c.floor.X, c.floor.Y + 1, c.floor.Z}) || state.WaterBudget().PendingML != 0 {
			t.Fatalf("actual resolved geometry %+v %+v", a, state.WaterBudget())
		}
	}
	if mustHash(t, r) != mustHash(t, s) {
		t.Fatal("open contour restore diverged")
	}
}

func TestW3RunoffIntoExistingLiquid(t *testing.T) {
	for _, kind := range []contracts.WaterBodyKind{"sea", "spring", "pool"} {
		for _, substrate := range []string{"rock", "water", "air"} {
			t.Run(string(kind)+"/"+substrate, func(t *testing.T) {
				m, cat := fieldTestInputs(t)
				m.Soil.GroundwaterInitialFillPermille = 0
				bank := Cell{1, 3, 1}
				target := Cell{2, 1, 1}
				counts := []int32{0, 1}
				if substrate == "water" {
					counts[0]++
				}
				body := pool("wb_receiver", target, nil, counts, 876)
				if kind != "pool" {
					body.Kind, body.VolumeLiters, body.LevelMm = kind, nil, 875
				}
				if kind == "spring" {
					body.InflowLitersPerTick = new(int64(1))
				}
				s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
					if x == target.X && z == target.Z {
						if y == target.Y || y == 0 && substrate == "water" {
							return bt.Water
						}
						if y == 0 && substrate == "rock" {
							return bt.Stone
						}
						return air
					}
					if y <= bank.Y {
						return bt.Stone
					}
					return air
				}, []contracts.WaterBody{body})
				for i := range s.weather.Regions {
					s.weather.Regions[i].HumidityPermille = 1000
				}
				const pulse = 1250
				runoffPulse(t, s, bank, pulse)
				if n := runoffFinish(t, s, 1); n != 1 {
					t.Fatalf("adjacent lower liquid required %d visits", n)
				}
				bindTestKernel(t, s, LiquidSystem{}, ActionSystem{})
				r := requireRestores(t, s, "routed but unsettled")
				for _, next := range []*State{s, r} {
					for range 2 {
						fieldWaterStep(t, next, LiquidSystem{})
					}
					b := next.WaterBudget()
					if b.RunoffML != pulse || next.filmML(bank) != 0 || b.ResidualML != 0 || b.TransitML != 0 ||
						kind == "sea" && b.SurfaceToSeaML != pulse || kind == "spring" && b.SurfaceToSpringML != pulse ||
						kind == "pool" && (b.FieldInML != 1000 || b.FilmML != 250) {
						t.Fatalf("bank film %d, budget %+v", next.filmML(bank), b)
					}
					requireRestores(t, next, "after writer")
				}
				if mustHash(t, r) != mustHash(t, s) {
					t.Fatal("diverged after restore")
				}
			})
		}
	}
}

// A 4 mm pulse on a shelf at 1500 mm can reach the sea at 1376 mm.
// The pit to the west has a bed at 500 mm. Its water level determines
// whether it is a better outlet than the sea.
func TestRunoffChoosesLowerSurface(t *testing.T) {
	for _, tc := range []struct {
		name          string
		poolLevel     int64
		source, shore int
		wantSea       int64
	}{
		{"beside both", 1600, 3, 4, 1000},
		{"across a flat", 1600, 5, 8, 1000},
		{"beside the full pit", 1600, 3, 8, 1000},
		{"two adjacent drops", 1400, 3, 4, 1000},
		{"lower pool", 1300, 5, 8, 0},
		{"equal levels prefer west by bed order", 1376, 6, 8, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat := fieldTestInputs(t)
			counts := []int32{0, 1, 1}
			if tc.poolLevel > 1500 {
				counts = append(counts, 1)
			}
			sea := contracts.WaterBody{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: blockPos(int64(tc.shore), 2, 4), LevelMm: 1376, Falls: []contracts.WaterFall{}}
			pond := pool("wb_pit", Cell{2, 1, 4}, nil, counts, tc.poolLevel)
			s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
				if z != 4 || x < 2 || x > tc.shore {
					if y <= 3 {
						return bt.Stone
					}
					return air
				}
				switch x {
				case 2:
					if y == 0 {
						return bt.Stone
					}
					if y < len(counts) {
						return bt.Water
					}
				case tc.shore:
					if y <= 1 {
						return bt.Stone
					}
					if y == 2 {
						return bt.Water
					}
				default:
					if y <= 2 {
						return bt.Stone
					}
				}
				return air
			}, []contracts.WaterBody{pond, sea})
			for i := range s.weather.Regions {
				s.weather.Regions[i].HumidityPermille = 1000
			}
			noBlocksChanged(t, stepToWater(t, s))
			runoffPulse(t, s, Cell{tc.source, 2, 4}, 1000)
			s.routeSurface(1)
			restored := requireRestores(t, s, "partway through runoff")
			for _, w := range []*State{s, restored} {
				runoffFinish(t, w, 1)
				fieldWaterStep(t, w, LiquidSystem{})
				b := w.WaterBudget()
				if b.SurfaceToSeaML != tc.wantSea || b.FieldInML != 1000-tc.wantSea || b.ResidualML != 0 || b.ResidualUL != 0 {
					t.Fatalf("pool received %d mL, sea received %d mL, want %d to sea; residual %d mL + %d µL", b.FieldInML, b.SurfaceToSeaML, tc.wantSea, b.ResidualML, b.ResidualUL)
				}
			}
			if hash(t, s) != hash(t, restored) {
				t.Fatal("runoff diverged after resume")
			}
		})
	}
}

// Stepped stone terraces along x: an upper terrace at y 3 with a
// one-column hollow at y 2, a one-block riser down to a lower terrace at
// y 2, and a two-column pit at y 0 beyond the lower terrace's step.
// Every other column stands at y 5.
type riserCut struct{ hollow, upper, foot, lower, pit, pit2 Cell }

func riserLayout(t *testing.T) (*State, riserCut) {
	t.Helper()
	const z = 4
	m, cat := liquidTestInputs(t, 32, 32, 16, bt.Rules(32, 32, 16).Materials)
	template, _ := fieldTestInputs(t)
	m.Climate, m.Soil = template.Climate, template.Soil
	m.Soil.GroundwaterInitialFillPermille = 0
	c := riserCut{Cell{5, 2, z}, Cell{6, 3, z}, Cell{7, 2, z}, Cell{8, 2, z}, Cell{11, 0, z}, Cell{12, 0, z}}
	s := liquidTestState(t, m, cat, func(x, y, b int) uint16 {
		height := 5
		if b == z {
			switch {
			case x == 4 || x == 6:
				height = 3
			case x == 5 || x >= 7 && x <= 10:
				height = 2
			case x == 11 || x == 12:
				height = 0
			}
		}
		if y <= height {
			return bt.Stone
		}
		return air
	}, nil)
	for i := range s.weather.Regions {
		s.weather.Regions[i].HumidityPermille = 1000
	}
	return s, c
}

// The column at a riser's foot can hold a full layer of film when the
// walk above takes it in, because the upper terrace's runoff lands there
// faster than its own walk routes it on. That layer is not a pool, so the
// walk above must not offer it to the liquid writer: the column's own
// walk drains it to its own terrace's step. A real hollow in the
// upper terrace, as full and taken in the same way, keeps its pool.
func TestRunoffRiserFootDrains(t *testing.T) {
	s, c := riserLayout(t)
	for _, b := range []bedBalance{{Bed: c.upper, FilmML: 50000}, {Bed: c.hollow, FilmML: 125000}, {Bed: c.foot, FilmML: 125000}} {
		p := terrainPatch(t, s, b.Bed)
		p.Beds = creditFilm(p.Beds, b)
		s.fields.setActive(p.Key, true)
		s.fields.AdmittedRainML += b.FilmML
	}
	requireSoilStep(t, s.exchangeSoil(300000))
	if s.fields.Surface.Seeds[0] != c.upper {
		t.Fatalf("seeds %v, want the upper terrace first", s.fields.Surface.Seeds)
	}
	bindTestKernel(t, s, LiquidSystem{}, ActionSystem{})
	// Every partial walk saves and restores.
	for s.fields.Surface.Cursor == 0 {
		if s.routeSurface(1) == 0 {
			t.Fatal("surface work ended inside the walk above")
		}
		requireRestores(t, s, "inside the walk above")
	}
	for _, o := range s.fields.Pools {
		if o.Bed == c.foot {
			t.Fatalf("the walk above offered the riser's foot as a pool: %+v", s.fields.Pools)
		}
	}
	// The foot is queued twice: its first seed and the walk above's
	// hand-off. A checkpoint carries both.
	if n := len(slices.DeleteFunc(slices.Clone(s.fields.Surface.Seeds[s.fields.Surface.Cursor:]), func(b Cell) bool { return b != c.foot })); n != 2 {
		t.Fatalf("foot queued %d times, want 2: %v", n, s.fields.Surface.Seeds)
	}
	restored := requireRestores(t, s, "after the walk above")
	for _, w := range []*State{s, restored} {
		fieldWaterStep(t, w, LiquidSystem{})
		for runoffFinish(t, w, 1) > 0 {
			fieldWaterStep(t, w, LiquidSystem{})
		}
		if w.at(Cell{c.foot.X, c.foot.Y + 1, c.foot.Z}) == w.bundle.fields.water || runoffFilm(t, w, c.foot) != 0 || runoffFilm(t, w, c.lower) != 0 {
			t.Fatalf("the riser's foot kept water: film %d mL, lower %d mL", runoffFilm(t, w, c.foot), runoffFilm(t, w, c.lower))
		}
		if w.at(Cell{c.hollow.X, c.hollow.Y + 1, c.hollow.Z}) != w.bundle.fields.water || w.at(Cell{c.pit.X, c.pit.Y + 1, c.pit.Z}) != w.bundle.fields.water {
			t.Fatal("the hollow or the pit has no pool")
		}
		if b := w.WaterBudget(); b.FilmML+b.FieldInML-b.FieldOutML != b.AdmittedRainML {
			t.Fatalf("water lost: %+v", b)
		}
	}
	if mustHash(t, restored) != mustHash(t, s) {
		t.Fatal("riser walk diverged after restore")
	}
}
