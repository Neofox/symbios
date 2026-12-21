package world

import (
	"math"
	"slices"
	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"testing"
)

func wp(x, z float64) c.Vec3 { return c.Vec3{X: x, Y: 1.5, Z: z} }
func targetPoint(p c.Vec3) walkTarget {
	return walkTarget{Position: p, MinX: p.X, MaxX: p.X, MinZ: p.Z, MaxZ: p.Z}
}
func wall(s *State, x int) {
	_, _, d := s.volume.Size()
	for z := 0; z < d; z++ {
		for y := 3; y <= 5; y++ {
			writeCell(s, Cell{x, y, z}, bt.Stone)
		}
	}
}
func TestPlanWalkExactAndArrivalCircle(t *testing.T) {
	s := navFloor(t, 16)
	wall(s, 6)
	n := blockNav(t, s)
	from := wp(.25, 2.25)
	target := targetPoint(wp(3, 2.25))
	if _, why := planWalk(n, from, target, 0); why != c.ActionReasonCodePathNotFound {
		t.Fatal(why)
	}
	path, why := planWalk(n, from, target, .25)
	if why != "" || len(path) == 0 || path[len(path)-1] != wp(2.75, 2.25) {
		t.Fatal(path, why)
	}
	again, _ := planWalk(n, from, target, .25)
	if !slices.Equal(path, again) {
		t.Fatal("nondeterministic")
	}
	if path, why := planWalk(n, wp(2.75, 2.25), target, .25); why != "" || len(path) != 0 {
		t.Fatal(path, why)
	}
	if _, why := planWalk(n, from, targetPoint(wp(8, 2)), 10); why != c.ActionReasonCodeOutOfBounds {
		t.Fatal(why)
	}
	if _, why := planWalk(n, from, target, -1); why != c.ActionReasonCodeInvalidParams {
		t.Fatal(why)
	}
}
func TestAdvanceWalkCarriesBudgetAndStopsBeforeIllegalEdge(t *testing.T) {
	s := navFloor(t, 16)
	n := blockNav(t, s)
	start := wp(.4, .25)
	path := []c.Vec3{wp(.75, .25), wp(.75, .75), wp(1.25, .75)}
	pos, yaw, rest, used, blocked := advanceWalk(n, start, 0, path, .5)
	if blocked || math.Abs(used-.5) > 1e-12 || pos != wp(.75, .4) || yaw != 0 || len(rest) != 2 {
		t.Fatal(pos, yaw, rest, used, blocked)
	}
	writeCell(s, Cell{2, 4, 1}, bt.Stone)
	pos, yaw, rest, used, blocked = advanceWalk(blockNav(t, s), pos, yaw, rest, 10)
	if !blocked || pos != path[1] || len(rest) != 1 {
		t.Fatal(pos, rest, used)
	}
	writeCell(s, Cell{2, 4, 1}, 0)
	pos, yaw, rest, _, blocked = advanceWalk(blockNav(t, s), pos, yaw, rest, 10)
	if blocked || len(rest) != 0 || yaw != math.Pi/2 || pos != path[2] {
		t.Fatal(pos, yaw, rest)
	}
	if _, _, _, used, blocked := advanceWalk(n, start, 0, []c.Vec3{wp(2, 2)}, 1); !blocked || used != 0 {
		t.Fatal("illegal diagonal")
	}
}
func TestPlanWalkIslandBanksAndRamps(t *testing.T) {
	s := islandState(t)
	n := blockNav(t, s)
	spawn := s.Entity("ent_000001").Transform.Position
	p := c.MoveToParams{TargetEntityID: ptr(c.EntityID("ent_000011"))}
	target, _, _ := s.walkTarget(&p)
	path, why := planWalk(n, spawn, target, 1)
	if why != "" || len(path) == 0 {
		t.Fatal(why)
	}
	pos := spawn
	for len(path) > 0 {
		var blocked bool
		var used float64
		pos, _, path, used, blocked = advanceWalk(n, pos, 0, path, .12)
		cell, ok := n.CellAt(pos)
		if blocked || used <= 0 || used > .1200001 || !ok || !n.Standable(cell) || n.ContactHeight(cell) != pos.Y {
			t.Fatal("invalid island contact", pos)
		}
	}
	if target.distance(pos) > 1 {
		t.Fatal(pos)
	}

	// The island has no bridge deck; both crossings walk down one-block
	// steps, each exactly 0.5 m.
	for _, tc := range []struct {
		from, to c.Vec3
		steps    int
	}{
		{c.Vec3{X: 13.25, Y: 3, Z: 5.25}, c.Vec3{X: 14.75, Y: 2.5, Z: 5.25}, 1}, // the pond's west bank into its water
		{c.Vec3{X: 5.75, Y: 6.5, Z: 3.75}, c.Vec3{X: 9.25, Y: 4.5, Z: 3.75}, 4}, // the stairs from the yard toward the pond
	} {
		path, why := planWalk(n, tc.from, targetPoint(tc.to), 0)
		if why != "" {
			t.Fatal(tc, why)
		}
		pos, down := tc.from, 0
		for steps := 0; len(path) > 0; steps++ {
			var used float64
			var blocked bool
			y := pos.Y
			pos, _, path, used, blocked = advanceWalk(n, pos, 0, path, .12)
			cell, ok := n.CellAt(pos)
			if steps > 100 || used <= 0 || blocked || !ok || !n.Standable(cell) || n.ContactHeight(cell) != pos.Y {
				t.Fatal(tc, pos)
			}
			if pos.Y != y {
				if y-pos.Y != 0.5 {
					t.Fatal("not a one-block step down", tc, pos)
				}
				down++
			}
		}
		if pos != tc.to || down != tc.steps {
			t.Fatal("did not traverse crossing", tc, pos, down)
		}
	}
}
func TestArrivalAtLastRepresentablePointOnWalkableSide(t *testing.T) {
	s := navFloorAt(t, 16, c.Vec3{X: -2})
	wall(s, 4)
	n := blockNav(t, s)
	from := wp(-1.75, 2.25)
	target := targetPoint(wp(0, 2.25))
	r := math.Nextafter(math.Ldexp(1, -53), 1)
	path, why := planWalk(n, from, target, r)
	if why != "" || len(path) == 0 || path[len(path)-1].X != -r {
		t.Fatal(path, why)
	}
	pos, _, rest, _, blocked := advanceWalk(n, from, 0, path, 20)
	if blocked || len(rest) != 0 || pos != path[len(path)-1] {
		t.Fatal(pos, rest, blocked)
	}
	if _, why := planWalk(n, from, target, math.Nextafter(r, 0)); why != c.ActionReasonCodePathNotFound {
		t.Fatal(why)
	}

}
func TestPlanWalkFromFractionalPose(t *testing.T) {
	s := navFloor(t, 16)
	n := blockNav(t, s)
	from := wp(.4, 1.25)
	path, why := planWalk(n, from, targetPoint(wp(3.25, 1.25)), .1)
	if why != "" || path[0] != wp(.75, 1.25) {
		t.Fatal(path, why)
	}
	path, why = planWalk(n, from, targetPoint(wp(.75, 1.25)), .1)
	if why != "" || len(path) != 1 || math.Abs(path[0].X-.65) > 1e-12 {
		t.Fatal(path, why)
	}
	writeCell(s, Cell{1, 5, 2}, bt.Stone)
	path, why = planWalk(blockNav(t, s), from, targetPoint(wp(3.25, 1.25)), .1)
	if why != "" || slices.Contains(path, wp(.75, 1.25)) {
		t.Fatal(path, why)
	}
}
func TestStepUpChangesContactHeightAtTheColumnEdge(t *testing.T) {
	s := navFloor(t, 16)
	writeCell(s, Cell{2, 3, 1}, bt.Stone)
	n := blockNav(t, s)
	at := wp(.75, .75)
	dest := n.Centre(Cell{2, 4, 1})
	for _, budget := range []float64{.249, .25, .251} {
		p, _, _, _, blocked := advanceWalk(n, at, 0, []c.Vec3{dest}, budget)
		if blocked || (p.X < 1 && p.Y != 1.5) || (p.X >= 1 && p.Y != 2) {
			t.Fatal(p, blocked)
		}
	}
}
func TestArrivalMeasuredFromFootprintEdge(t *testing.T) {
	s := islandState(t)
	spawn := s.Entity("ent_000001").Transform.Position
	for _, radius := range []float64{1, .25} {
		p := c.MoveToParams{TargetEntityID: ptr(c.EntityID("ent_000011"))}
		if radius != 1 {
			p.ArriveWithinMeters = &radius
		}
		goal, r, why := s.walkTarget(&p)
		if why != "" || r != radius {
			t.Fatal(why, r)
		}
		path, why := planWalk(blockNav(t, s), spawn, goal, r)
		if why != "" || len(path) == 0 {
			t.Fatal(why)
		}
		end := path[len(path)-1]
		if goal.distance(end) > r || math.Hypot(end.X-goal.Position.X, end.Z-goal.Position.Z) <= 1 {
			t.Fatal(end, r)
		}
	}
}
func TestPositionTargetPicksLevel(t *testing.T) {
	s := navFloor(t, 16)
	for x := 0; x < 5; x++ {
		writeCell(s, Cell{x, 8, 2}, bt.Stone)
	}
	n := blockNav(t, s)
	for _, layer := range []int{3, 9} {
		start := n.Centre(Cell{1, layer, 2})
		goal := targetPoint(n.Centre(Cell{3, layer, 2}))
		path, why := planWalk(n, start, goal, 0)
		if why != "" || len(path) == 0 || path[len(path)-1].Y != goal.Position.Y {
			t.Fatal(layer, path, why)
		}
		goal.Position.Y = 3
		if _, why := planWalk(n, start, goal, 0); why != c.ActionReasonCodePathNotFound {
			t.Fatal(why)
		}
	}
}
func TestArrivalIgnoresOtherLevels(t *testing.T) {
	s := navFloor(t, 16)
	goal := targetPoint(wp(2.25, 2.25))
	goal.Position.Y += 1.5
	if _, why := planWalk(blockNav(t, s), wp(2.25, 2.25), goal, 1); why != c.ActionReasonCodePathNotFound {
		t.Fatal(why)
	}
}
func TestReplanOnColumnBoundary(t *testing.T) {
	s := navFloor(t, 16)
	writeCell(s, Cell{2, 3, 1}, bt.Stone)
	n := blockNav(t, s)
	from := c.Vec3{X: 1, Y: 2, Z: .75}
	path, why := planWalk(n, from, targetPoint(wp(.25, .75)), 0)
	if why != "" || len(path) == 0 {
		t.Fatal(path, why)
	}
	pos, _, _, _, blocked := advanceWalk(n, from, 0, path, .01)
	if blocked || pos.X >= 1 || pos.Y != 1.5 {
		t.Fatal(pos)
	}
}
func TestCheckpointMidStepAcrossLevel(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	writeCell(s, Cell{2, 2, 5}, bt.Dirt)
	a := s.Entity("ent_000001")
	a.Transform.Position.X = .63
	cmd := walkCommand("cmd_boundary", 1, 2.5)
	cmd.Action.MoveToParams.Position.Y = 1.5
	s.SubmitAction(cmd, &StepOutput{})
	stepActions(t, s)
	if a.Transform.Position.X != .75 || a.Transform.Position.Y != 1.5 {
		t.Fatal("not at boundary", a.Transform.Position)
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	copy, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	for range 10 {
		stepActions(t, s)
		stepActions(t, copy)
		if hash(t, s) != hash(t, copy) {
			t.Fatal("diverged")
		}
	}
}

func TestConstructionGoalUsesAuthoritativeAnchor(t *testing.T) {
	s := islandState(t)
	// The cottage's bed, reached through the door.
	bed := s.Entity("ent_000036")
	bed.Transform.Position.X = -999
	target, r, why := s.walkTarget(&c.MoveToParams{TargetEntityID: &bed.ID})
	if why != "" {
		t.Fatal(why)
	}
	path, why := planWalk(blockNav(t, s), s.Entity("ent_000001").Transform.Position, target, r)
	if why != "" || len(path) == 0 || target.distance(path[len(path)-1]) > 1 {
		t.Fatal(path, why)
	}
}
