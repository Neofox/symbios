package world

import (
	"math"
	"math/bits"

	c "symbios/generated/go/contracts"
)

// Ladders (plan 6). A climbable workshop object is a walk-through one-block
// object mounted on the solid block behind it. Each ladder cell with four
// clear body cells is a standing position, stacked ladder cells join by
// vertical edges, and a creature climbs a run at walking speed. Every rule
// here applies only where a placed climbable object stands, so a world
// without ladders walks, digs and places exactly as before.

// ladderBacks is the cell behind a ladder at each quarter turn. The asset
// faces +Z with its rails against the −Z face, and a quarter turn r is the
// yaw r·π/2 about +Y that constructionTransform gives and the viewer applies
// (Yaw 0 faces +Z, π/2 faces +X). That yaw takes the back (0, −1) in (x, z)
// to (−sin, −cos): −Z, −X, +Z, +X.
var ladderBacks = [4]Cell{{Z: -1}, {X: -1}, {Z: 1}, {X: 1}}

// ladderMount is the block a ladder in cell, at quarter turn r, is mounted on:
// the neighbour behind it.
func ladderMount(cell Cell, r c.QuarterTurns) Cell {
	back := ladderBacks[r&3]
	return Cell{cell.X + back.X, cell.Y, cell.Z + back.Z}
}

// climbable reports whether placing item makes a ladder.
func (b *Bundle) climbable(item c.Slug) bool {
	obj, ok := b.workshop.objects[item]
	return ok && obj.Climbable != nil && *obj.Climbable
}

// ladderOf is the cell and quarter turn of e when e is a placed ladder. A
// climbable object's box is one block, so its cell is its anchor.
func (b *Bundle) ladderOf(e *c.Entity) (Cell, c.QuarterTurns, bool) {
	if e.PlacedItemType == nil || e.Construction == nil || !b.climbable(*e.PlacedItemType) {
		return Cell{}, 0, false
	}
	return cellOf(e.Construction.Anchor), e.Construction.Rotation, true
}

// checkClimbable refuses a climbable object whose asset is not a
// walk-through box of exactly one block.
func (b *Bundle) checkClimbable(obj c.ObjectRule, asset assetFootprint) bool {
	if obj.Climbable == nil || !*obj.Climbable {
		return true
	}
	height := max(1, int(math.Ceil(asset.top/b.start.Spec().BlockMeters)))
	return !asset.blocks && asset.size.Width == 1 && asset.size.Depth == 1 && height == 1
}

// ladderCells is the cell of every placed ladder.
func (s *State) ladderCells() map[Cell]bool {
	cells := map[Cell]bool{}
	for _, id := range s.order {
		if cell, _, ok := s.bundle.ladderOf(s.entities[id]); ok {
			cells[cell] = true
		}
	}
	return cells
}

// ladderSupported is the ladder support rule: the mount block behind the
// cell is solid, and the cell below is solid or holds another ladder.
func (s *State) ladderSupported(cell Cell, r c.QuarterTurns) bool {
	v := s.volume
	mount, below := ladderMount(cell, r), Cell{cell.X, cell.Y - 1, cell.Z}
	if !v.Inside(mount.X, mount.Y, mount.Z) || !v.Inside(below.X, below.Y, below.Z) || !s.solid(v.At(mount.X, mount.Y, mount.Z)) {
		return false
	}
	return s.solid(v.At(below.X, below.Y, below.Z)) || s.ladderCells()[below]
}

// mountsLadder reports whether block p is the mount of a placed ladder.
func (s *State) mountsLadder(p Cell) bool {
	for _, id := range s.order {
		if cell, r, ok := s.bundle.ladderOf(s.entities[id]); ok && ladderMount(cell, r) == p {
			return true
		}
	}
	return false
}

// ladderRefusal is pick_up's ladder rows, in table order: in_use when any
// creature, the actor included, stands on the ladder or on a ladder above it
// in its run, then would_unsupport when another ladder rests on it.
func (s *State) ladderRefusal(cell Cell) c.ActionReasonCode {
	ladders := s.ladderCells()
	top := cell
	for ladders[Cell{top.X, top.Y + 1, top.Z}] {
		top.Y++
	}
	for _, id := range s.order {
		if feet, ok := s.feetOf(s.entities[id]); ok && feet.X == cell.X && feet.Z == cell.Z && feet.Y >= cell.Y && feet.Y <= top.Y {
			return c.ActionReasonCodeInUse
		}
	}
	if top != cell {
		return c.ActionReasonCodeWouldUnsupport
	}
	return ""
}

// overlayLadders marks every ladder cell with four clear body cells as a
// standing position in this snapshot. A page it changes is copied first, or
// allocated where the chunk has none, and its prefix and count are
// recomputed, so each standing cell keeps a distinct search slot. masked
// names the pages this snapshot already owns.
func (n *Navigation) overlayLadders(ladders []Cell, ice []*cellBits, masked map[int]bool) {
	v := n.volume
	n.ladders = make(map[int]*cellBits)
	for _, p := range ladders {
		k := v.ChunkOf(p.X, p.Y, p.Z)
		if n.ladders[k] == nil {
			n.ladders[k] = new(cellBits)
		}
		n.ladders[k].mark(localCell(p))
	}
	var touched []int
	for _, p := range ladders {
		k, j := v.ChunkOf(p.X, p.Y, p.Z), localCell(p)
		page := n.index[k]
		if page != nil && page.feet.has(j) || !n.ladderClear(p, ice) {
			continue
		}
		if !masked[k] {
			if page == nil {
				page = new(standPage)
			} else {
				copy := *page
				page = &copy
			}
			n.index[k] = page
			masked[k] = true
		}
		page.feet.mark(j)
		touched = append(touched, k)
	}
	for _, k := range touched {
		n.index[k].recount()
	}
}

// ladderClear mirrors buildPage's clearance without its floor: the feet
// cell is air or unfrozen liquid, the three cells above are air, and no
// scenery or blocking entity holds any of the four. Standable still applies
// the plant mask.
func (n *Navigation) ladderClear(p Cell, ice []*cellBits) bool {
	v := n.volume
	if p.Y < 1 {
		return false
	}
	if m := v.At(p.X, p.Y, p.Z); m != 0 && (v.Category(m) != c.BlockCategoryFluid || iceAt(ice, v, p)) {
		return false
	}
	_, h, _ := v.Size()
	for body := p.Y; body < min(p.Y+4, h); body++ {
		k, j := v.ChunkOf(p.X, body, p.Z), localCell(Cell{p.X, body, p.Z})
		if (body > p.Y && v.At(p.X, body, p.Z) != 0) || n.static[k].has(j) || n.occupied[k].has(j) {
			return false
		}
	}
	return true
}

// recount recomputes the prefix populations and count from the feet bits.
func (p *standPage) recount() {
	p.count = 0
	for i, word := range p.feet {
		p.prefix[i] = uint16(p.count)
		p.count += bits.OnesCount64(word)
	}
}

// Ladder reports whether cell p holds a placed ladder, whether or not it is
// a standing position.
func (n *Navigation) Ladder(p Cell) bool {
	if n.ladders == nil || !n.volume.Inside(p.X, p.Y, p.Z) {
		return false
	}
	return n.ladders[n.volume.ChunkOf(p.X, p.Y, p.Z)].has(localCell(p))
}

// climb reports whether a and b are one vertical step of a run: stacked
// ladder cells that are both standing positions.
func (n *Navigation) climb(a, b Cell) bool {
	return a.X == b.X && a.Z == b.Z && absInt(a.Y-b.Y) == 1 && n.Ladder(a) && n.Ladder(b) && n.Standable(a) && n.Standable(b)
}

// climbLength is the vertical distance of a climb from p to q: a segment
// along Y alone that ends in a ladder cell. Any other segment has none.
func (n *Navigation) climbLength(p, q c.Vec3) float64 {
	if p.X != q.X || p.Z != q.Z || p.Y == q.Y {
		return 0
	}
	if cell, ok := n.CellAt(q); ok && n.Ladder(cell) {
		return math.Abs(q.Y - p.Y)
	}
	return 0
}

// ladderGoal is the goal cell of a move_to to a position whose cell holds a
// ladder. Such a goal is exact: only that cell reaches it, at its base,
// whatever the arrival radius. An entity target is never exact.
func (n *Navigation) ladderGoal(g walkTarget) (Cell, bool) {
	if g.MinX != g.MaxX || g.MinZ != g.MaxZ || g.MinX != g.Position.X || g.MinZ != g.Position.Z {
		return Cell{}, false
	}
	cell, ok := n.CellAt(g.Position)
	return cell, ok && n.Ladder(cell)
}

// arrived reports whether a body at p, with its feet in cell, has reached
// g within r: at the base of an exact ladder goal's cell, otherwise within
// r of the rectangle and 1 m of its height.
func (n *Navigation) arrived(g walkTarget, r float64, p c.Vec3, cell Cell) bool {
	if goal, ok := n.ladderGoal(g); ok {
		return cell == goal && p.Y == n.ContactHeight(goal)
	}
	return g.reached(p, n.ContactHeight(cell), r)
}

// climbStart is the path prefix a route from a ladder cell needs so that
// every climb runs centre to centre along Y: to the column's centre before a
// first vertical step, or down or up to the cell's base before a first step
// off a run that an interrupted climb left between cells.
func (n *Navigation) climbStart(from c.Vec3, route []Cell) []c.Vec3 {
	start := route[0]
	if !n.Ladder(start) {
		return nil
	}
	centre := n.Centre(start)
	if len(route) > 1 && route[1].X == start.X && route[1].Z == start.Z {
		if from.X != centre.X || from.Z != centre.Z {
			return []c.Vec3{{X: centre.X, Y: from.Y, Z: centre.Z}}
		}
		return nil
	}
	if from.Y != centre.Y {
		return []c.Vec3{{X: from.X, Y: centre.Y, Z: from.Z}}
	}
	return nil
}
