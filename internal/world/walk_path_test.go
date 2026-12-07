package world

import (
	"math"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

func walkPoint(x, z float64) contracts.Vec3 { return contracts.Vec3{X: x, Y: 1, Z: z} }

func TestPlanWalkExactAndArrivalCircle(t *testing.T) {
	m, data, catalog := flatInputs()
	_, n := buildNavigation(t, m, data, catalog, nil)
	from := walkPoint(0.5, 2.5)
	target := walkPoint(3, 2.5)
	n.occupied[n.terrain.index(grid(3, 2))] = true
	if _, why := planWalk(n, from, target, 0); why != contracts.ActionReasonCodePathNotFound {
		t.Fatalf("exact position in blocked cell: %s", why)
	}
	path, why := planWalk(n, from, target, 0.25)
	if why != "" || len(path) == 0 || path[len(path)-1] != walkPoint(2.75, 2.5) {
		t.Fatalf("sub-cell arrival on circle: %v %v", path, why)
	}
	again, _ := planWalk(n, from, target, 0.25)
	if !slices.Equal(path, again) {
		t.Fatalf("repeated plan changed: %v / %v", path, again)
	}
	if path, why := planWalk(n, walkPoint(2.75, 2.5), target, 0.25); why != "" || len(path) != 0 {
		t.Fatalf("already on circle: %v %v", path, why)
	}
	// An out-of-world or disconnected pivot stays invalid even if the radius
	// overlaps the world or the only geometric contact is in a blocked cell.
	if _, why := planWalk(n, from, walkPoint(5, 2.5), 10); why != contracts.ActionReasonCodeOutOfBounds {
		t.Fatal(why)
	}
	if _, why := planWalk(n, from, target, -1); why != contracts.ActionReasonCodeInvalidParams {
		t.Fatal(why)
	}
	for z := range int64(5) {
		n.occupied[n.terrain.index(grid(2, z))] = true
	}
	if _, why := planWalk(n, from, walkPoint(2.5, 2.5), 0.5); why != contracts.ActionReasonCodePathNotFound {
		t.Fatalf("west cell does not own its east boundary: %v", why)
	}
	if path, why := planWalk(n, walkPoint(3.5, 1.5), walkPoint(2.5, 1.5), 0.5); why != "" || path[len(path)-1].X != 3 {
		t.Fatalf("east cell owns its west boundary: %v %v", path, why)
	}
	if _, why := planWalk(n, from, walkPoint(4.5, 2.5), 0.6); why != contracts.ActionReasonCodePathNotFound {
		t.Fatalf("isolated region: %s", why)
	}
}

func TestAdvanceWalkCarriesBudgetAndStopsBeforeIllegalEdge(t *testing.T) {
	m, data, catalog := flatInputs()
	_, n := buildNavigation(t, m, data, catalog, nil)
	start := walkPoint(0.9, 0.5)
	path := []contracts.Vec3{walkPoint(1.2, 0.5), walkPoint(1.2, 1.5), walkPoint(2.2, 1.5)}
	pos, yaw, rest, used, blocked := advanceWalk(n, start, 2, path, 0.8)
	if blocked || math.Abs(used-0.8) > 1e-12 || math.Abs(pos.Z-1) > 1e-12 || pos.X != 1.2 || pos.Y != 1 || yaw != 0 || !slices.Equal(rest, path[1:]) {
		t.Fatalf("two segments: %+v, yaw %g, rest %v, used %g, blocked %v", pos, yaw, rest, used, blocked)
	}
	n.occupied[n.terrain.index(grid(2, 1))] = true
	pos, yaw, rest, used, blocked = advanceWalk(n, pos, yaw, rest, 10)
	if !blocked || math.Abs(used-0.5) > 1e-12 || pos != path[1] || len(rest) != 1 || rest[0] != path[2] {
		t.Fatalf("block after legal prefix: %+v, rest %v, used %g, blocked %v", pos, rest, used, blocked)
	}
	delete(n.occupied, n.terrain.index(grid(2, 1)))
	pos, yaw, rest, used, blocked = advanceWalk(n, pos, yaw, rest, 10)
	if blocked || len(rest) != 0 || math.Abs(used-1) > 1e-12 || yaw != math.Pi/2 || pos != path[2] {
		t.Fatalf("final heading/position: %+v %g %v %g %v", pos, yaw, rest, used, blocked)
	}
	if _, _, _, used, blocked := advanceWalk(n, start, 0, []contracts.Vec3{walkPoint(2.5, 1.5)}, 0.05); !blocked || used != 0 {
		t.Fatal("invalid long/diagonal segment accepted")
	}
}

func TestPlanWalkIslandBanksRampsAndDeck(t *testing.T) {
	m, data, catalog, entities := loadTerrainInputs(t)
	s, n := buildNavigation(t, m, data, catalog, entities)
	spawn := s.Entity("ent_000001").Transform.Position
	oak := s.Entity("ent_000011").Transform.Position
	path, why := planWalk(n, spawn, oak, 1)
	if why != "" || len(path) == 0 {
		t.Fatalf("exact 1 m approach to a blocked 2x2 oak: %s", why)
	}
	stop := path[len(path)-1]
	if math.Hypot(stop.X-oak.X, stop.Z-oak.Z) != 1 {
		t.Fatalf("expected tangency: %+v to %+v", stop, oak)
	}
	for _, coords := range [][4]float64{{3.5, 3.5, 4.75, 3.5}, {68.5, -36.5, 68.5, -30.5}} {
		from := contracts.Vec3{X: coords[0], Z: coords[1]}
		to := contracts.Vec3{X: coords[2], Z: coords[3]}
		from.Y, _ = n.WalkHeight(from.X, from.Z)
		to.Y, _ = n.WalkHeight(to.X, to.Z)
		path, why = planWalk(n, from, to, 0)
		if why != "" || len(path) == 0 {
			t.Fatalf("no route for %v: %s", coords, why)
		}
		pos, yaw := from, 0.0
		for steps := 0; len(path) > 0; steps++ {
			next, heading, rest, used, blocked := advanceWalk(n, pos, yaw, path, 0.12)
			h, ok := n.WalkHeight(next.X, next.Z)
			if blocked || used <= 0 || used > 0.12+1e-12 || !ok || next.Y != h || steps > 100 {
				t.Fatalf("bad step %d for %v: %+v %v %g %g", steps, coords, next, blocked, used, h)
			}
			if next.Z < -31 && next.Z >= -36 && next.X == 68.5 && next.Y != 6 {
				t.Fatalf("bridge contact height %v", next)
			}
			pos, yaw, path = next, heading, rest
		}
		if pos != to {
			t.Fatalf("landed %+v, want %+v", pos, to)
		}
	}
}

func TestArrivalAtLastRepresentablePointOnWalkableSide(t *testing.T) {
	m, data, catalog := flatInputs()
	m.Spatial.Origin.X, data.Origin.X, data.WorldGrid.Origin.X = -2, -2, -2
	_, n := buildNavigation(t, m, data, catalog, nil)
	// The pivot at x=0 is in cell 2. Subtracting the grid origin rounds a
	// range of small negative x positions into the same blocked cell.
	for z := range int64(5) {
		n.occupied[n.terrain.index(grid(2, z))] = true
	}
	from, target := walkPoint(-1.75, 2.5), walkPoint(0, 2.5)
	radius := math.Nextafter(math.Ldexp(1, -53), 1)
	path, reason := planWalk(n, from, target, radius)
	if reason != "" || len(path) == 0 || path[len(path)-1] != walkPoint(-radius, 2.5) {
		t.Fatalf("narrowest legal approach: %v %s", path, reason)
	}
	pos, _, rest, _, blocked := advanceWalk(n, from, 0, path, 20)
	if blocked || len(rest) != 0 || pos != path[len(path)-1] {
		t.Fatalf("approach crossed into the blocker: %v %v %v", pos, rest, blocked)
	}
	if _, reason := planWalk(n, from, target, math.Nextafter(radius, 0)); reason != contracts.ActionReasonCodePathNotFound {
		t.Fatalf("next smaller radius should only touch blocked cells: %s", reason)
	}
}

func TestReplanWalkPreservesLegalSegment(t *testing.T) {
	m, data, catalog := flatInputs()
	_, n := buildNavigation(t, m, data, catalog, nil)
	from, waypoint := walkPoint(0.8, 1.5), walkPoint(1.5, 1.5)
	path, reason := replanWalk(n, from, walkPoint(4, 2), 0.1, []contracts.Vec3{waypoint})
	if reason != "" || len(path) == 0 || path[0] != waypoint {
		t.Fatalf("moving target turned the walker back: %v %s", path, reason)
	}
	path, reason = replanWalk(n, from, walkPoint(1.3, 1.5), 0.1, []contracts.Vec3{waypoint})
	if reason != "" || len(path) != 1 || math.Abs(path[0].X-1.2) > 1e-14 {
		t.Fatalf("arrival on retained segment: %v %s", path, reason)
	}
	if path, why := replanWalk(n, from, from, 0.1, []contracts.Vec3{waypoint}); why != "" || len(path) != 0 {
		t.Fatalf("already inside moved target radius: %v %s", path, why)
	}
	n.occupied[n.terrain.index(grid(1, 1))] = true
	path, reason = replanWalk(n, from, walkPoint(4, 2), 0.1, []contracts.Vec3{waypoint})
	if reason != "" || slices.Contains(path, waypoint) {
		t.Fatalf("blocked waypoint retained: %v %s", path, reason)
	}
	if _, why := replanWalk(n, from, walkPoint(-0.1, 1.5), 2, path); why != contracts.ActionReasonCodeOutOfBounds {
		t.Fatalf("accepted out-of-world moved target: %s", why)
	}
}
