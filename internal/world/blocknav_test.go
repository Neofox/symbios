package world

import (
	"math"
	"reflect"
	"slices"
	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"testing"
)

func navFloor(t testing.TB, size int) *State {
	t.Helper()
	return navFloorAt(t, size, c.Vec3{})
}
func navFloorAt(t testing.TB, size int, origin c.Vec3) *State {
	t.Helper()
	m, cat := flatInputs(size)
	m.Blocks.Volume.Origin = origin
	cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "test.box", Footprint: c.GridFootprint{Width: 2, Depth: 2}, BlocksNavigation: true, BoundsMeters: c.AABB{Max: c.Vec3{Y: 1}}}, c.AssetDefinition{AssetID: "test.decor", Footprint: c.GridFootprint{Width: 2, Depth: 2}})
	w := bt.World(m.Blocks, func(x, y, z int) uint16 {
		if y == 2 {
			return bt.Stone
		}
		if y == 0 {
			return bt.Bedrock
		}
		return bt.Air
	}, nil, nil)
	w.WorldID = m.WorldID
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func blockNav(t testing.TB, s *State) *Navigation {
	t.Helper()
	n, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	return n
}
func TestStandableRules(t *testing.T) {
	s := navFloor(t, 16)
	at := Cell{4, 3, 4}
	check := func(want bool) {
		t.Helper()
		if got := blockNav(t, s).Standable(at); got != want {
			t.Fatalf("%v standable %v, want %v", at, got, want)
		}
	}
	check(true)
	writeCell(s, Cell{4, 6, 4}, bt.Stone)
	check(false)
	writeCell(s, Cell{4, 6, 4}, 0)
	writeCell(s, Cell{4, 7, 4}, bt.Stone)
	check(true)
	writeOrphan(s, Cell{4, 3, 4}, bt.Water)
	check(true)
	writeOrphan(s, Cell{4, 4, 4}, bt.Water)
	check(false)
	writeCell(s, Cell{4, 4, 4}, 0)
	writeCell(s, Cell{4, 3, 4}, 0)
	writeOrphan(s, Cell{4, 2, 4}, bt.Water)
	check(false)
	writeCell(s, Cell{4, 2, 4}, 0)
	check(false)
	at.Y = 1
	check(true)
	at.X = 16
	check(false)
}
func TestStepRules(t *testing.T) {
	s := navFloor(t, 16)
	a, b := Cell{2, 3, 2}, Cell{3, 4, 2}
	writeCell(s, Cell{3, 3, 2}, bt.Stone)
	n := blockNav(t, s)
	if !n.Step(a, b) || !n.Step(b, a) {
		t.Fatal("open step")
	}
	writeCell(s, Cell{2, 7, 2}, bt.Stone)
	n = blockNav(t, s)
	if n.Step(a, b) || n.Step(b, a) {
		t.Fatal("swept headroom")
	}
	writeCell(s, Cell{2, 7, 2}, 0)
	writeCell(s, Cell{3, 4, 2}, bt.Stone)
	if blockNav(t, s).Step(a, Cell{3, 5, 2}) {
		t.Fatal("two-layer step")
	}
}
func TestRouteTieBreak(t *testing.T) {
	n := blockNav(t, navFloor(t, 16))
	want := []Cell{{1, 3, 1}, {2, 3, 1}, {3, 3, 1}, {3, 3, 2}, {3, 3, 3}}
	if got := n.Route(want[0], want[4]); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
func TestRouteAvoidsLevelChangesOnEqualLength(t *testing.T) {
	s := navFloor(t, 16)
	writeCell(s, Cell{2, 3, 1}, bt.Stone)
	want := []Cell{{1, 3, 1}, {1, 3, 2}, {2, 3, 2}}
	if got := blockNav(t, s).Route(want[0], want[2]); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
func TestOccupancyBlocksTheBody(t *testing.T) {
	s := navFloor(t, 16)
	e := c.Entity{ID: "ent_box", AssetID: "test.box", Transform: c.Transform{Position: c.Vec3{X: 2, Y: 2.5, Z: 2}}}
	at := Cell{4, 3, 4}
	if err := s.Insert(e); err != nil {
		t.Fatal(err)
	}
	old := blockNav(t, s)
	if old.Standable(at) {
		t.Fatal("body intersects box")
	}
	s.Entity(e.ID).Transform.Position.Y = 3.5
	if !blockNav(t, s).Standable(at) || old.Standable(at) {
		t.Fatal("snapshot changed or high box blocks")
	}
	s.Remove(e.ID)
	e.AssetID = "test.decor"
	if err := s.Insert(e); err != nil {
		t.Fatal(err)
	}
	if !blockNav(t, s).Standable(at) {
		t.Fatal("decoration blocks")
	}
}
func TestFreeStandingFootprintSnaps(t *testing.T) {
	s := navFloor(t, 16)
	box, err := s.bundle.propBox(c.StaticProp{AssetID: "test.box", X: 4.3125, Y: 1.5, Z: 2})
	if err != nil || box.min.X != 8 || box.max.X != 9 {
		t.Fatal(box, err)
	}
}
func TestIndexUpdatesPerChunk(t *testing.T) {
	s := navFloor(t, 32)
	writeCell(s, Cell{4, 12, 4}, bt.Stone)
	old := blockNav(t, s)
	writeCell(s, Cell{4, 16, 4}, bt.Stone)
	if s.indexUpdates != 2 {
		t.Fatal(s.indexUpdates)
	}
	if !old.Standable(Cell{4, 13, 4}) || blockNav(t, s).Standable(Cell{4, 13, 4}) {
		t.Fatal("lower page did not lose headroom")
	}
	want := s.bundle.buildIndex(s.volume, s.static, s.ice)
	if !reflect.DeepEqual(s.index, want) {
		t.Fatal("incremental index differs")
	}
	at := Cell{4, 17, 4}
	if old.Standable(at) || !blockNav(t, s).Standable(at) {
		t.Fatal("index snapshot leaked")
	}
}
func oakGoal(n *Navigation, c Cell) bool {
	p := n.Centre(c)
	// The oak ent_000011 stands at (-10, 5.5, -10) on a 2 × 2 m footprint.
	dx := max(-11-p.X, 0, p.X+9)
	dz := max(-11-p.Z, 0, p.Z+9)
	return math.Hypot(dx, dz) <= 1 && math.Abs(p.Y-5.5) <= 1
}
func TestIslandSpawnReachesOakAndPorch(t *testing.T) {
	n := blockNav(t, islandState(t))
	spawn := Cell{257, 29, 261}
	if !n.Standable(spawn) {
		t.Fatal("spawn")
	}
	if len(n.routeToAny(spawn, func(c Cell) bool { return c.X >= 236 && c.X <= 237 && c.Z >= 270 && c.Z <= 271 })) == 0 {
		t.Fatal("porch")
	}
	if len(n.routeToAny(spawn, func(c Cell) bool { return oakGoal(n, c) })) == 0 {
		t.Fatal("oak")
	}
	count := 0
	n.routeToAny(spawn, func(c Cell) bool { count++; return false })
	if count < 120000 {
		t.Fatal("component", count)
	}
	t.Logf("reachable %d", count)
	w, h, d := n.volume.Size()
	for y := 1; y < h; y++ {
		for z := 0; z < d; z++ {
			for x := 0; x < w; x++ {
				at := Cell{x, y, z}
				if !n.Standable(at) {
					continue
				}
				for _, dir := range cardinal {
					generated, ok := n.neighbour(at, dir)
					for dy := -1; dy <= 1; dy++ {
						to := Cell{x + dir.X, y + dy, z + dir.Z}
						if n.Step(at, to) != (ok && generated == to) || n.Step(at, to) != n.Step(to, at) {
							t.Fatalf("asymmetric edge %v %v", at, to)
						}
					}
				}
			}
		}
	}
}
func BenchmarkIslandIndexBuild(b *testing.B) {
	s := islandState(b)
	for b.Loop() {
		_ = s.bundle.buildIndex(s.volume, s.static, s.ice)
	}
}
func BenchmarkRouteSpawnToOak(b *testing.B) {
	n := blockNav(b, islandState(b))
	for b.Loop() {
		n.routeToAny(Cell{257, 29, 261}, func(c Cell) bool { return oakGoal(n, c) })
	}
}
func BenchmarkRouteExhaustsSpawnComponent(b *testing.B) {
	n := blockNav(b, islandState(b))
	for b.Loop() {
		n.routeToAny(Cell{257, 29, 261}, func(Cell) bool { return false })
	}
}
func BenchmarkNavigationSnapshot(b *testing.B) {
	s := islandState(b)
	for b.Loop() {
		blockNav(b, s)
	}
}

func TestCellAtRejectsPositionBelowOrigin(t *testing.T) {
	n := blockNav(t, navFloor(t, 16))
	if _, ok := n.CellAt(c.Vec3{X: 1, Y: -0.1, Z: 1}); ok {
		t.Fatal("position below volume rounded up")
	}
}

func TestFreeStandingPivotsMustBeInsideTheWorld(t *testing.T) {
	s := navFloor(t, 16)
	for _, x := range []float64{-0.01, 8} {
		pos := c.Vec3{X: x, Y: 1.5, Z: 4}
		e := c.Entity{ID: "ent_test", AssetID: "test.decor", Transform: c.Transform{Position: pos}}
		if err := s.Insert(e); err == nil {
			t.Errorf("accepted entity pivot x=%v", x)
			s.Remove(e.ID)
		}
		if _, err := s.bundle.propBox(c.StaticProp{AssetID: "test.decor", X: x, Y: 1.5, Z: 4}); err == nil {
			t.Errorf("accepted prop pivot x=%v", x)
		}
	}
}

func testPlacementNavigation(t *testing.T) {
	s, cmd := placementWorld(t)
	from, to := Cell{12, 3, 14}, Cell{19, 3, 14}
	placeCreature(t, s, "ent_000002", from)
	prior := blockNav(t, s)
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	for range 28 {
		stepActions(t, s)
	}
	pos := feetCentre(to)
	walk := workCommand(s, "cmd_walkpast", moveAction(pos.X, pos.Y, pos.Z))
	walk.CreatureID = "ent_000002"
	requireOutcome(t, s.SubmitAction(walk, &StepOutput{}), "accepted", "")
	stepActions(t, s)
	planned := slices.Clone(s.actions[1].Move.Waypoints)
	stepActions(t, s)
	n := blockNav(t, s)
	if len(prior.Route(from, to)) != 8 || len(n.Route(from, to)) != 12 || len(s.actions) != 1 || reflect.DeepEqual(planned, s.actions[0].Move.Waypoints) {
		t.Fatal("route unchanged after placement", n.Route(from, to))
	}
	for x := 15; x <= 16; x++ {
		for z := 13; z <= 15; z++ {
			if n.Standable(Cell{x, 3, z}) {
				t.Fatal(x, z)
			}
		}
	}
	for range 75 {
		stepActions(t, s)
		p, _ := s.feetOf(s.Entity(walk.CreatureID))
		if !n.Standable(p) {
			t.Fatal("walk entered construction", p)
		}
	}
	requireOutcome(t, outcomeOf(t, s, walk.CommandID), "completed", "")
}
