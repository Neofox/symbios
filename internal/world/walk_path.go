package world

import (
	"math"

	"symbios/generated/go/contracts"
)

// planWalk returns future waypoints; an empty successful plan means the creature
// is already inside the arrival circle. Distance is horizontal even on stairs.
func planWalk(n *Navigation, from, target contracts.Vec3, radius float64) ([]contracts.Vec3, contracts.ActionReasonCode) {
	if radius < 0 || math.IsNaN(radius) || math.IsInf(radius, 0) {
		return nil, contracts.ActionReasonCodeInvalidParams
	}
	t := n.terrain
	start, startOK := t.CellAt(from.X, from.Z)
	_, targetOK := t.CellAt(target.X, target.Z)
	if !startOK || !targetOK {
		return nil, contracts.ActionReasonCodeOutOfBounds
	}
	if !n.Passable(start) {
		return nil, contracts.ActionReasonCodePathNotFound
	}
	if math.Hypot(from.X-target.X, from.Z-target.Z) <= radius {
		return nil, ""
	}
	if radius == 0 {
		path := n.RouteToPoint(from, target)
		if len(path) == 0 {
			return nil, contracts.ActionReasonCodePathNotFound
		}
		return path[1:], ""
	}

	// The first reachable cell intersecting the circle may have its centre
	// outside the radius. Project the pivot onto the cell to find a sub-cell goal.
	var endpoint contracts.Vec3
	route := n.routeToAny(start, func(c contracts.GridCoord) bool {
		var ok bool
		endpoint, ok = walkEndpoint(t.manifest.Spatial, c, target, radius)
		return ok
	})
	if len(route) == 0 {
		return nil, contracts.ActionReasonCodePathNotFound
	}
	path := n.routePoints(from, endpoint, route)
	return trimWalkAtArrival(n, from, path[1:], target, radius), ""
}

// When a target moves, finish the legal segment already in progress. Repeated
// replans from a sub-cell pose would otherwise steer back to its cell centre.
func replanWalk(n *Navigation, from, target contracts.Vec3, radius float64, remaining []contracts.Vec3) ([]contracts.Vec3, contracts.ActionReasonCode) {
	if len(remaining) == 0 || math.Hypot(from.X-target.X, from.Z-target.Z) <= radius {
		return planWalk(n, from, target, radius)
	}
	at := remaining[0]
	start, ok := n.terrain.CellAt(from.X, from.Z)
	if !ok || !n.Passable(start) || !n.legalWaypoint(start, at) {
		return planWalk(n, from, target, radius)
	}
	tail, reason := planWalk(n, at, target, radius)
	if reason != "" {
		return nil, reason
	}
	return trimWalkAtArrival(n, from, append([]contracts.Vec3{at}, tail...), target, radius), ""
}

// Consecutive waypoints must stay inside one cell or a legal cardinal pair.
func (n *Navigation) legalWaypoint(c contracts.GridCoord, at contracts.Vec3) bool {
	dest, ok := n.terrain.CellAt(at.X, at.Z)
	return ok && (dest == c || n.CanStep(c, dest))
}

// Project the pivot onto a reachable cell. At a shared boundary, the closest
// representable point must actually belong to this half-open cell in CellAt.
func walkEndpoint(s contracts.SpatialRules, c contracts.GridCoord, target contracts.Vec3, radius float64) (contracts.Vec3, bool) {
	size := s.CellSizeMeters
	x0 := s.Origin.X + float64(c.X)*size
	z0 := s.Origin.Z + float64(c.Z)*size
	x := min(max(target.X, x0), s.Origin.X+float64(c.X+1)*size)
	z := min(max(target.Z, z0), s.Origin.Z+float64(c.Z+1)*size)
	if math.Hypot(target.X-x, target.Z-z) > radius {
		return contracts.Vec3{}, false
	}
	inside := func(edge, origin float64, cell int64) float64 {
		belongs := func(v float64) bool { return math.Floor((v-origin)/size) == float64(cell) }
		if belongs(edge) {
			return edge
		}
		centre := origin + (float64(cell)+0.5)*size
		if near := math.Nextafter(edge, centre); belongs(near) {
			return near
		}
		// A large origin can round several world-space floats to the same
		// grid-line coordinate. Find the closest one on the walkable side.
		for {
			mid := centre + (edge-centre)/2
			if mid == centre || mid == edge {
				return centre
			}
			if belongs(mid) {
				centre = mid
			} else {
				edge = mid
			}
		}
	}
	x = inside(x, s.Origin.X, c.X)
	z = inside(z, s.Origin.Z, c.Z)
	return contracts.Vec3{X: x, Z: z}, math.Hypot(target.X-x, target.Z-z) <= radius
}

// Clamp rounding to the segment endpoints. Every planned segment lies within
// one cell or a cardinal pair; interpolating inside its bounding box preserves
// that invariant even a single representable float from an excluded grid edge.
func walkLerp(a, b, fraction float64) float64 {
	if fraction == 1 {
		return b
	}
	return min(max(a+fraction*(b-a), min(a, b)), max(a, b))
}

// Clip the first segment touching the circle. Bisection keeps the chosen point
// inside even when a line/circle intersection rounds outwards.
func trimWalkAtArrival(n *Navigation, from contracts.Vec3, path []contracts.Vec3, target contracts.Vec3, radius float64) []contracts.Vec3 {
	for i, end := range path {
		dx, dz := end.X-from.X, end.Z-from.Z
		hi := 1.0
		x, z := end.X, end.Z
		if math.Hypot(x-target.X, z-target.Z) > radius {
			length2 := dx*dx + dz*dz
			if length2 == 0 {
				continue
			}
			hi = min(1, max(0, ((target.X-from.X)*dx+(target.Z-from.Z)*dz)/length2))
			x, z = walkLerp(from.X, end.X, hi), walkLerp(from.Z, end.Z, hi)
			if math.Hypot(x-target.X, z-target.Z) > radius {
				from = end
				continue
			}
		}
		lo := 0.0
		for {
			mid := (lo + hi) / 2
			if mid == lo || mid == hi {
				break
			}
			mx, mz := walkLerp(from.X, end.X, mid), walkLerp(from.Z, end.Z, mid)
			if math.Hypot(mx-target.X, mz-target.Z) <= radius {
				hi, x, z = mid, mx, mz
			} else {
				lo = mid
			}
		}
		y, _ := n.WalkHeight(x, z)
		path[i] = contracts.Vec3{X: x, Y: y, Z: z}
		return path[:i+1]
	}
	return path
}

// advanceWalk spends a horizontal distance budget across consecutive waypoints.
// Checking each segment in the current navigation snapshot also catches a newly
// blocked edge when the creature is partway between centres.
func advanceWalk(n *Navigation, pos contracts.Vec3, yaw float64, remaining []contracts.Vec3, budget float64) (next contracts.Vec3, heading float64, rest []contracts.Vec3, consumed float64, blocked bool) {
	c, ok := n.terrain.CellAt(pos.X, pos.Z)
	if !ok || !n.Passable(c) {
		return pos, yaw, remaining, 0, true
	}
	for len(remaining) > 0 && budget > 0 {
		at := remaining[0]
		if !n.legalWaypoint(c, at) {
			return pos, yaw, remaining, consumed, true
		}
		dx, dz := at.X-pos.X, at.Z-pos.Z
		length := math.Hypot(dx, dz)
		if length == 0 {
			remaining = remaining[1:]
			continue
		}
		travel := min(length, budget)
		if travel < length {
			fraction := travel / length
			at.X, at.Z = walkLerp(pos.X, at.X, fraction), walkLerp(pos.Z, at.Z, fraction)
		}
		at.Y, ok = n.WalkHeight(at.X, at.Z)
		if !ok {
			return pos, yaw, remaining, consumed, true
		}
		pos, yaw = at, math.Atan2(dx, dz)
		consumed += travel
		budget -= travel
		if travel == length {
			remaining = remaining[1:]
			c, _ = n.terrain.CellAt(pos.X, pos.Z)
		}
	}
	return pos, yaw, remaining, consumed, false
}
