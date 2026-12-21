package world

import (
	"math"
	"symbios/generated/go/contracts"
)

// walkTarget is a movement cursor's horizontal goal rectangle and base elevation.
type walkTarget struct {
	Position contracts.Vec3 `json:"position"`
	MinX     float64        `json:"minX"`
	MaxX     float64        `json:"maxX"`
	MinZ     float64        `json:"minZ"`
	MaxZ     float64        `json:"maxZ"`
}

func (g walkTarget) distance(p contracts.Vec3) float64 {
	return math.Hypot(max(g.MinX-p.X, 0, p.X-g.MaxX), max(g.MinZ-p.Z, 0, p.Z-g.MaxZ))
}
func (g walkTarget) reached(p contracts.Vec3, height, r float64) bool {
	return math.Abs(height-g.Position.Y) <= 1 && g.distance(p) <= r
}
func insideColumn(s contracts.BlockVolumeSpec, p contracts.Vec3) bool {
	x, z := (p.X-s.Origin.X)/s.BlockMeters, (p.Z-s.Origin.Z)/s.BlockMeters
	return x >= 0 && x < float64(s.Size.X) && z >= 0 && z < float64(s.Size.Z)
}
func cellFrom(s contracts.BlockVolumeSpec, p contracts.Vec3) Cell {
	return Cell{int(math.Floor((p.X - s.Origin.X) / s.BlockMeters)), int(math.Round((p.Y - s.Origin.Y) / s.BlockMeters)), int(math.Floor((p.Z - s.Origin.Z) / s.BlockMeters))}
}

// goalPoint chooses a point owned by this half-open cell, nearest the rectangle.
func (n *Navigation) goalPoint(cell Cell, g walkTarget, r float64) (contracts.Vec3, bool) {
	s := n.volume.Spec()
	edge := s.BlockMeters
	y := n.ContactHeight(cell)
	if math.Abs(y-g.Position.Y) > 1 {
		return contracts.Vec3{}, false
	}
	axis := func(origin float64, i int, lo, hi float64) float64 {
		left := blockCoordinate(origin, float64(i), edge)
		right := blockCoordinate(origin, float64(i+1), edge)
		centre := left + edge/2
		p := min(right, max(left, min(hi, max(lo, centre))))
		return insideEdge(p, origin, edge, i)
	}
	p := contracts.Vec3{X: axis(s.Origin.X, cell.X, g.MinX, g.MaxX), Y: y, Z: axis(s.Origin.Z, cell.Z, g.MinZ, g.MaxZ)}
	return p, g.distance(p) <= r
}
func planWalk(n *Navigation, from contracts.Vec3, g walkTarget, r float64) ([]contracts.Vec3, contracts.ActionReasonCode) {
	if r < 0 || math.IsNaN(r) || math.IsInf(r, 0) {
		return nil, contracts.ActionReasonCodeInvalidParams
	}
	if !insideColumn(n.volume.Spec(), g.Position) || !insideColumn(n.volume.Spec(), from) {
		return nil, contracts.ActionReasonCodeOutOfBounds
	}
	start, ok := n.CellAt(from)
	if !ok || !n.Standable(start) {
		return nil, contracts.ActionReasonCodePathNotFound
	}
	if n.arrived(g, r, from, start) {
		return nil, ""
	}
	var end contracts.Vec3
	var route []Cell
	ladder, exact := n.ladderGoal(g)
	if exact {
		route, end = n.routeToAny(start, func(p Cell) bool { return p == ladder }), n.Centre(ladder)
	} else {
		route = n.routeToAny(start, func(p Cell) bool { var ok bool; end, ok = n.goalPoint(p, g, r); return ok })
	}
	if len(route) == 0 {
		return nil, contracts.ActionReasonCodePathNotFound
	}
	path := make([]contracts.Vec3, 0, len(route)+2)
	// Climbs run centre to centre along Y: see climbStart.
	for _, p := range n.climbStart(from, route) {
		path = append(path, p)
		from = p
	}
	for i := 1; i < len(route)-1; i++ {
		p := n.Centre(route[i])
		path = append(path, p)
		from = p
	}
	goal := route[len(route)-1]
	// An exact ladder goal ends at its cell's centre, unclipped.
	if exact {
		if from == end {
			return path, ""
		}
		return append(path, end), ""
	}
	// A route that climbs into its last cell reaches the centre first.
	if last := len(route) - 2; last >= 0 && route[last].X == goal.X && route[last].Z == goal.Z {
		p := n.Centre(goal)
		path = append(path, p)
		from = p
	}
	// Clip the final segment at the first contact with the arrival radius on
	// the selected floor. Evaluating the column also handles vertical steps.
	if r > 0 {
		lo, hi := 0., 1.
		best := end
		for {
			mid := (lo + hi) / 2
			if mid == lo || mid == hi {
				break
			}
			p := contracts.Vec3{X: walkLerp(from.X, end.X, mid), Y: end.Y, Z: walkLerp(from.Z, end.Z, mid)}
			c := cellFrom(n.volume.Spec(), p)
			if c == goal && g.distance(p) <= r {
				hi = mid
				best = p
			} else {
				lo = mid
			}
		}
		end = best
	}
	return append(path, end), ""
}

func insideEdge(edge, origin, size float64, cell int) float64 {
	belongs := func(v float64) bool { return math.Floor((v-origin)/size) == float64(cell) }
	if belongs(edge) {
		return edge
	}
	centre := blockCoordinate(origin, float64(cell)+0.5, size)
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
func walkLerp(a, b, fraction float64) float64 {
	if fraction == 1 {
		return b
	}
	return min(max(a+float64(fraction*(b-a)), min(a, b)), max(a, b))
}

// A trunk can occupy a later waypoint or a swept head cell while
// the actor is between centres. Replan before spending any of this tick.
func (n *Navigation) pathClear(pos contracts.Vec3, path []contracts.Vec3) bool {
	prev, ok := n.CellAt(pos)
	if !ok || !n.Standable(prev) {
		return false
	}
	for _, point := range path {
		dest, ok := n.CellAt(point)
		if !ok || (prev != dest && !n.Step(prev, dest)) {
			return false
		}
		prev = dest
	}
	return true
}

func advanceWalk(n *Navigation, pos contracts.Vec3, yaw float64, remaining []contracts.Vec3, budget float64) (next contracts.Vec3, heading float64, rest []contracts.Vec3, consumed float64, blocked bool) {
	c, ok := n.CellAt(pos)
	if !ok || !n.Standable(c) {
		return pos, yaw, remaining, 0, true
	}
	for len(remaining) > 0 && budget > 0 {
		at := remaining[0]
		dest, ok := n.CellAt(at)
		if !ok || !n.Standable(dest) || (dest != c && !n.Step(c, dest)) {
			return pos, yaw, remaining, consumed, true
		}
		dx, dz := at.X-pos.X, at.Z-pos.Z
		// A climb moves along Y alone at walking speed, interpolated and
		// never snapped, and keeps the heading.
		if dx == 0 && dz == 0 && at.Y != pos.Y && n.Ladder(dest) {
			length := math.Abs(at.Y - pos.Y)
			travel := min(length, budget)
			if travel < length {
				at.Y = walkLerp(pos.Y, at.Y, travel/length)
			}
			pos = at
			consumed += travel
			budget -= travel
			if travel == length {
				remaining = remaining[1:]
				c, _ = n.CellAt(pos)
			}
			continue
		}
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
		column := cellFrom(n.volume.Spec(), at)
		if column.X == dest.X && column.Z == dest.Z {
			at.Y = n.ContactHeight(dest)
		} else if column.X == c.X && column.Z == c.Z {
			at.Y = n.ContactHeight(c)
		} else {
			return pos, yaw, remaining, consumed, true
		}
		pos, yaw = at, math.Atan2(dx, dz)
		consumed += travel
		budget -= travel
		if travel == length {
			remaining = remaining[1:]
			c, _ = n.CellAt(pos)
		}
	}
	return pos, yaw, remaining, consumed, false
}
