package world

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"symbios/generated/go/contracts"
)

type footprint struct {
	anchor contracts.GridCoord
	size   contracts.GridFootprint
}

func (f footprint) cells(yield func(contracts.GridCoord) bool) {
	for dz := range f.size.Depth {
		for dx := range f.size.Width {
			if !yield(contracts.GridCoord{X: f.anchor.X + dx, Z: f.anchor.Z + dz}) {
				return
			}
		}
	}
}

func rotated(size contracts.GridFootprint, turns contracts.QuarterTurns) contracts.GridFootprint {
	if turns%2 != 0 {
		size.Width, size.Depth = size.Depth, size.Width
	}
	return size
}

func (t *Terrain) fits(f footprint) bool {
	s := t.manifest.Spatial
	return t.inside(f.anchor) && f.size.Width > 0 && f.size.Width <= s.GridWidth-f.anchor.X &&
		f.size.Depth > 0 && f.size.Depth <= s.GridDepth-f.anchor.Z
}

// For a free-standing blocking asset the pivot determines its cells. Visual
// props and nonblocking entities have no obstacle footprint.
func (t *Terrain) pivotFootprint(id contracts.Slug, x, z float64, turns contracts.QuarterTurns) (footprint, error) {
	a, known := t.assets[id]
	if !known {
		return footprint{}, fmt.Errorf("unknown asset %s", id)
	}
	c, ok := t.CellAt(x, z)
	if !ok || turns < 0 || turns > 3 {
		return footprint{}, fmt.Errorf("pivot outside grid or invalid rotation")
	}
	if !a.blocks {
		return footprint{}, nil
	}
	size := rotated(a.size, turns)
	if size.Width == 1 && size.Depth == 1 {
		return footprint{c, size}, nil
	}
	s := t.manifest.Spatial
	ax := (x-s.Origin.X)/s.CellSizeMeters - float64(size.Width)/2
	az := (z-s.Origin.Z)/s.CellSizeMeters - float64(size.Depth)/2
	f := footprint{contracts.GridCoord{X: int64(ax), Z: int64(az)}, size}
	if ax != math.Floor(ax) || az != math.Floor(az) || !t.fits(f) {
		return footprint{}, fmt.Errorf("blocking footprint is off-grid or extends outside terrain")
	}
	return f, nil
}

func (t *Terrain) entityFootprint(e contracts.Entity) (footprint, error) {
	a, ok := t.assets[e.AssetID]
	if !ok {
		return footprint{}, fmt.Errorf("unknown asset %s", e.AssetID)
	}
	if c := e.Construction; c != nil {
		// The anchor is authoritative, independent of the rendered transform.
		f := footprint{c.Anchor, rotated(c.Footprint, c.Rotation)}
		if c.Footprint != a.size {
			return footprint{}, errors.New("construction footprint disagrees with catalog asset")
		}
		if c.Rotation < 0 || c.Rotation > 3 || !t.fits(f) {
			return footprint{}, errors.New("construction footprint outside grid or invalid rotation")
		}
		return f, nil
	}
	var turns contracts.QuarterTurns
	if a.blocks && a.size.Width != a.size.Depth {
		quarter := e.Transform.Yaw / (math.Pi / 2)
		nearest := math.Round(quarter)
		if math.Abs(quarter-nearest) > 1e-6 {
			return footprint{}, errors.New("rectangular blocker requires a quarter turn")
		}
		turns = contracts.QuarterTurns((int64(nearest)%4 + 4) % 4)
	}
	p := e.Transform.Position
	return t.pivotFootprint(e.AssetID, p.X, p.Z, turns)
}

func (t *Terrain) validateEntity(e contracts.Entity) error {
	if _, err := t.entityFootprint(e); err != nil {
		return fmt.Errorf("world: entity %s: %w", e.ID, err)
	}
	return nil
}

// Navigation is a query snapshot: static terrain plus the current authoritative
// footprints. Take a fresh view after editing, inserting or removing entities.
type Navigation struct {
	terrain *Terrain
	// An occupied cell always prevents placement. Its bool says whether the
	// corresponding asset also blocks walking.
	occupied map[int]bool
}

// Navigation captures occupancy in ascending entity-ID order. Rebuilding just
// the small overlay also observes mutations through the existing live Entity API.
func (s *State) Navigation() (*Navigation, error) {
	if s.terrain == nil {
		return nil, errors.New("world: navigation requires a terrain bundle")
	}
	n := &Navigation{terrain: s.terrain, occupied: make(map[int]bool)}
	for _, id := range s.order {
		e := s.entities[id]
		f, err := n.terrain.entityFootprint(*e)
		if err != nil {
			return nil, fmt.Errorf("world: entity %s: %w", id, err)
		}
		blocks := n.terrain.assets[e.AssetID].blocks
		for c := range f.cells {
			i := n.terrain.index(c)
			n.occupied[i] = n.occupied[i] || blocks
		}
	}
	return n, nil
}

// Passable reports whether a creature can occupy the cell in this view.
func (n *Navigation) Passable(c contracts.GridCoord) bool {
	t := n.terrain
	return t.inside(c) && t.walkable(t.cells[t.index(c)]) && !n.occupied[t.index(c)]
}

// CanStep checks one cardinal edge in both the static and dynamic layers.
func (n *Navigation) CanStep(from, to contracts.GridCoord) bool {
	t := n.terrain
	if !t.inside(from) || !t.inside(to) || n.occupied[t.index(from)] || n.occupied[t.index(to)] {
		return false
	}
	for d := north; d <= west; d++ {
		if adjacent(from, d, 1) == to {
			return t.cells[t.index(from)].edges&(1<<d) != 0
		}
	}
	return false
}

// Route returns a shortest cardinal path including both endpoints, or nil if
// unreachable. Neighbours are considered north, east, south and west in order.
func (n *Navigation) Route(from, to contracts.GridCoord) []contracts.GridCoord {
	if !n.Passable(to) {
		return nil
	}
	return n.routeToAny(from, func(c contracts.GridCoord) bool { return c == to })
}

// routeToAny finds the first reachable goal in the same stable breadth-first
// order for exact destinations and for sub-cell arrival circles.
func (n *Navigation) routeToAny(from contracts.GridCoord, goal func(contracts.GridCoord) bool) []contracts.GridCoord {
	if !n.Passable(from) {
		return nil
	}
	t := n.terrain
	start := t.index(from)
	parent := make([]direction, len(t.cells)) // direction from each visited cell back to its parent
	parent[start] = north                     // mark root visited; it has no parent
	queue := []int{start}
	for head := 0; head < len(queue); head++ {
		i := queue[head]
		c := t.coord(i)
		if goal(c) {
			path := []contracts.GridCoord{c}
			for i != start {
				c = adjacent(c, parent[i], 1)
				i = t.index(c)
				path = append(path, c)
			}
			slices.Reverse(path)
			return path
		}
		for d := north; d <= west; d++ {
			if t.cells[i].edges&(1<<d) == 0 {
				continue
			}
			next := t.index(adjacent(c, d, 1))
			if parent[next] == noDirection && !n.occupied[next] {
				parent[next] = opposite(d)
				queue = append(queue, next)
			}
		}
	}
	return nil
}

// WalkHeight returns contact height on a passable cell, including the deck or
// the ramp treads. GroundHeight also samples ground underneath a bridge.
func (n *Navigation) WalkHeight(x, z float64) (float64, bool) {
	t := n.terrain
	c, ok := t.CellAt(x, z)
	if !ok || !n.Passable(c) {
		return 0, false
	}
	cell := t.cells[t.index(c)]
	if cell.deck != noDirection {
		return t.meters(cell.deckHeight), true
	}
	return t.GroundHeight(x, z)
}

// RouteToPoint preserves both sub-cell endpoints, sampling their actual contact
// height. Cell centres keep the connecting segments inside the traversed cells.
func (n *Navigation) RouteToPoint(from, to contracts.Vec3) []contracts.Vec3 {
	t := n.terrain
	start, a := t.CellAt(from.X, from.Z)
	end, b := t.CellAt(to.X, to.Z)
	if !a || !b {
		return nil
	}
	route := n.Route(start, end)
	if len(route) == 0 {
		return nil
	}
	if len(route) == 1 {
		route = nil // same cell: walk directly to the point
	}
	return n.pointsVia(from, to, route)
}

// pointsVia samples both endpoints and the centres of the supplied cells.
func (n *Navigation) pointsVia(from, to contracts.Vec3, via []contracts.GridCoord) []contracts.Vec3 {
	from.Y, _ = n.WalkHeight(from.X, from.Z)
	to.Y, _ = n.WalkHeight(to.X, to.Z)
	points := []contracts.Vec3{from}
	s := n.terrain.manifest.Spatial
	for _, c := range via {
		x := s.Origin.X + (float64(c.X)+0.5)*s.CellSizeMeters
		z := s.Origin.Z + (float64(c.Z)+0.5)*s.CellSizeMeters
		y, _ := n.WalkHeight(x, z)
		at := contracts.Vec3{X: x, Y: y, Z: z}
		if at != points[len(points)-1] {
			points = append(points, at)
		}
	}
	if to != points[len(points)-1] {
		points = append(points, to)
	}
	return points
}

// WithinPondRange checks the horizontal distance from a dry, passable bank
// position to the nearest point of any cell in the named pond's water mask.
func (n *Navigation) WithinPondRange(x, z float64, pondID string, meters float64) bool {
	t := n.terrain
	at, ok := t.CellAt(x, z)
	if !ok || !n.Passable(at) || meters < 0 {
		return false
	}
	cell := t.cells[t.index(at)]
	if cell.deck != noDirection || !t.dry(cell) {
		return false
	}
	s := t.manifest.Spatial
	for _, i := range t.ponds[pondID] {
		c := t.coord(int(i))
		x0 := s.Origin.X + float64(c.X)*s.CellSizeMeters
		z0 := s.Origin.Z + float64(c.Z)*s.CellSizeMeters
		dx := max(x0-x, 0, x-x0-s.CellSizeMeters)
		dz := max(z0-z, 0, z-z0-s.CellSizeMeters)
		if math.Hypot(dx, dz) <= meters {
			return true
		}
	}
	return false
}

// CanPlace checks the entire rotated footprint and the finished height in metres.
func (n *Navigation) CanPlace(id contracts.Slug, anchor contracts.GridCoord, turns contracts.QuarterTurns) bool {
	t := n.terrain
	a, ok := t.assets[id]
	f := footprint{anchor, rotated(a.size, turns)}
	if !ok || turns < 0 || turns > 3 || !t.fits(f) {
		return false
	}
	bounds := t.manifest.Placement
	if anchor.X < bounds.Min.X || anchor.Z < bounds.Min.Z ||
		anchor.X+f.size.Width-1 > bounds.Max.X || anchor.Z+f.size.Depth-1 > bounds.Max.Z {
		return false
	}
	level := t.cells[t.index(anchor)].height
	if t.meters(level)+a.top > bounds.MaxHeightMeters {
		return false
	}
	for c := range f.cells {
		i := t.index(c)
		cell := t.cells[i]
		if _, used := n.occupied[i]; used || cell.blocked || cell.height != level ||
			!t.dry(cell) || cell.path || cell.ramp != noDirection || cell.deck != noDirection {
			return false
		}
	}
	return true
}
