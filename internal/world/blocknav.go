package world

import (
	"fmt"
	"math"
	"math/bits"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Cell is a creature's feet in block coordinates.
type Cell struct{ X, Y, Z int }

var cardinal = [4]Cell{{Z: -1}, {X: 1}, {Z: 1}, {X: -1}}

type blockBox struct {
	min, max Cell
	blocking bool
}
type cellBits [64]uint64

func (b *cellBits) has(i int) bool { return b != nil && b[i>>6]&(uint64(1)<<uint(i&63)) != 0 }
func (b *cellBits) mark(i int)     { b[i>>6] |= uint64(1) << uint(i&63) }
func localCell(p Cell) int         { return blocks.CellIndex(p.X&15, p.Y&15, p.Z&15) }

type standPage struct {
	feet cellBits
	// Prefix populations give each standable cell a compact slot for a search.
	prefix [64]uint16
	count  int
}

func (p *standPage) rank(i int) int {
	word, bit := i>>6, uint(i&63)
	return int(p.prefix[word]) + bits.OnesCount64(p.feet[word]&((uint64(1)<<bit)-1))
}

func (b *Bundle) constructionTransform(con *c.Construction) c.Transform {
	spec := b.start.Spec()
	f := rotated(con.Footprint, con.Rotation)
	at := con.Anchor
	turns := con.Rotation
	if turns == 3 {
		turns = -1 // Normalize yaw to [-pi, pi].
	}
	return c.Transform{Yaw: float64(turns) * (math.Pi / 2), Position: c.Vec3{
		X: blockCoordinate(spec.Origin.X, float64(at.X)+float64(f.Width)/2, spec.BlockMeters),
		Y: blockCoordinate(spec.Origin.Y, float64(at.Y), spec.BlockMeters),
		Z: blockCoordinate(spec.Origin.Z, float64(at.Z)+float64(f.Depth)/2, spec.BlockMeters),
	}}
}

func (b *Bundle) assetBox(id c.Slug, pos c.Vec3, turns c.QuarterTurns, con *c.Construction) (blockBox, error) {
	asset, ok := b.assets[id]
	if !ok {
		return blockBox{}, fmt.Errorf("unknown asset %s", id)
	}
	spec := b.start.Spec()
	origin, size := spec.Origin, spec.BlockMeters
	if con == nil && !insideColumn(spec, pos) {
		return blockBox{}, fmt.Errorf("%s pivot outside block volume", id)
	}
	if turns < 0 || turns > 3 {
		return blockBox{}, fmt.Errorf("invalid quarter turn for %s", id)
	}
	f := rotated(asset.size, turns)
	layer := (pos.Y - origin.Y) / size
	if (asset.blocks || con != nil) && layer != math.Trunc(layer) {
		return blockBox{}, fmt.Errorf("%s base height is off the block grid", id)
	}
	x := int(math.Floor((pos.X-origin.X)/size - float64(f.Width)/2 + 0.5))
	z := int(math.Floor((pos.Z-origin.Z)/size - float64(f.Depth)/2 + 0.5))
	y := int(math.Floor(layer))
	if con != nil {
		if con.Footprint != asset.size {
			return blockBox{}, fmt.Errorf("construction footprint differs from catalog for %s", id)
		}
		if con.Anchor.Y != int64(y) {
			return blockBox{}, fmt.Errorf("construction layer differs from transform for %s", id)
		}
		x, z = int(con.Anchor.X), int(con.Anchor.Z)
	}
	box := blockBox{Cell{x, y, z}, Cell{x + int(f.Width) - 1, y + max(1, int(math.Ceil(asset.top/size))) - 1, z + int(f.Depth) - 1}, asset.blocks}
	if asset.blocks || con != nil {
		if f.Width <= 0 || f.Depth <= 0 || !b.start.Inside(x, y, z) || !b.start.Inside(box.max.X, box.max.Y, box.max.Z) {
			return blockBox{}, fmt.Errorf("%s footprint outside block volume", id)
		}
	}
	return box, nil
}
func (b *Bundle) propBox(p c.StaticProp) (blockBox, error) {
	return b.assetBox(p.AssetID, c.Vec3{X: p.X, Y: p.Y, Z: p.Z}, p.Rotation, nil)
}
func (b *Bundle) entityBox(e c.Entity) (blockBox, error) {
	turns := c.QuarterTurns(0)
	if e.Construction != nil {
		turns = e.Construction.Rotation
	} else {
		yaw := e.Transform.Yaw / (math.Pi / 2)
		nearest := math.Round(yaw)
		asset := b.assets[e.AssetID]
		if asset.blocks && asset.size.Width != asset.size.Depth && math.Abs(yaw-nearest) > 1e-6 {
			return blockBox{}, fmt.Errorf("rectangular blocker requires a quarter turn")
		}
		turns = c.QuarterTurns((int(nearest)%4 + 4) % 4)
	}
	return b.assetBox(e.AssetID, e.Transform.Position, turns, e.Construction)
}
func (box blockBox) each(fn func(Cell)) {
	box.every(func(p Cell) bool { fn(p); return true })
}

func (box blockBox) every(fn func(Cell) bool) bool {
	for y := box.min.Y; y <= box.max.Y; y++ {
		for z := box.min.Z; z <= box.max.Z; z++ {
			for x := box.min.X; x <= box.max.X; x++ {
				if !fn(Cell{x, y, z}) {
					return false
				}
			}
		}
	}
	return true
}
func (b *Bundle) initIndex() error {
	b.propBoxes = make([]blockBox, len(b.props))
	b.propsByChunk = make([][]int32, b.start.ChunkCount())
	for i, prop := range b.props {
		box, err := b.propBox(prop)
		if err != nil {
			return err
		}
		if !b.start.Inside(box.min.X, box.min.Y, box.min.Z) || !b.start.Inside(box.max.X, box.max.Y, box.max.Z) {
			return fmt.Errorf("world: prop %s box outside the block volume", prop.ID)
		}
		b.propBoxes[i] = box
		for _, c := range chunksIn(b.start, box) {
			b.propsByChunk[c] = append(b.propsByChunk[c], int32(i))
		}
	}
	b.static = make([]*cellBits, b.start.ChunkCount())
	for i := range b.static {
		b.static[i] = b.staticChunk(i, func(int) bool { return false })
	}
	b.startIndex = b.buildIndex(b.start, b.static, nil)
	return nil
}

// buildIndex builds every page over static occupancy and the ice.
func (b *Bundle) buildIndex(v *blocks.Volume, static, ice []*cellBits) []*standPage {
	index := make([]*standPage, v.ChunkCount())
	for i := range index {
		index[i] = b.buildPage(v, static, ice, i)
	}
	return index
}

// Build support and clearance directly from blocks. The top of the volume is
// open sky. A fluid floor supports only where it is ice (liquids law 9), and
// feet wade in a fluid cell only where it is not: ice holds a cell's bit per
// chunk, or is nil without any.
func (b *Bundle) buildPage(v *blocks.Volume, static, ice []*cellBits, i int) *standPage {
	_, h, _ := v.Size()
	o := chunkOrigin(v, i)
	x0, z0, y0 := o.X, o.Z, o.Y
	var page *standPage
	for y := max(1, y0); y < y0+16; y++ {
		for z := z0; z < z0+16; z++ {
			for x := x0; x < x0+16; x++ {
				floor := v.At(x, y-1, z)
				if floor == 0 || v.Category(floor) == c.BlockCategoryFluid && !iceAt(ice, v, Cell{x, y - 1, z}) {
					continue
				}
				m := v.At(x, y, z)
				if m != 0 && (v.Category(m) != c.BlockCategoryFluid || iceAt(ice, v, Cell{x, y, z})) {
					continue
				}
				clear := true
				for body := y; body < min(y+4, h); body++ {
					if (body > y && v.At(x, body, z) != 0) || static[v.ChunkOf(x, body, z)].has(localCell(Cell{x, body, z})) {
						clear = false
						break
					}
				}
				if clear {
					if page == nil {
						page = new(standPage)
					}
					page.feet.mark(localCell(Cell{x, y, z}))
				}
			}
		}
	}
	if page != nil {
		page.recount()
	}
	return page
}

// refreshPages rebuilds each of pages, from one copy of the page slice, and
// counts the distinct pages it rebuilt in indexUpdates. It sorts pages and
// returns them distinct.
func (s *State) refreshPages(pages []int) []int {
	return s.refreshMorePages(nil, pages)
}

// refreshMorePages rebuilds each of pages after an earlier refresh of the
// same operation rebuilt done, sorted and distinct, and counts the distinct
// pages of both in indexUpdates: a liquid step refreshes its cell batch's
// pages, then its ice's. It returns both, sorted and distinct.
func (s *State) refreshMorePages(done, pages []int) []int {
	slices.Sort(pages)
	pages = slices.Compact(pages)
	all := slices.Concat(done, pages)
	slices.Sort(all)
	all = slices.Compact(all)
	s.indexUpdates = len(all)
	if len(pages) == 0 {
		return all
	}
	s.index = slices.Clone(s.index)
	for _, i := range pages {
		s.index[i] = s.bundle.buildPage(s.volume, s.static, s.ice, i)
	}
	return all
}

// iceAt reports whether cell p, inside v, is ice.
func iceAt(ice []*cellBits, v *blocks.Volume, p Cell) bool {
	return ice != nil && ice[v.ChunkOf(p.X, p.Y, p.Z)].has(localCell(p))
}

// Plant masks are independent of terrain and shared by navigation
// snapshots until the population changes. A liquid or construction edit
// can replace stand pages without rebuilding every tree's mask.
type plantMask struct {
	bodies, feet map[int]*cellBits
	boxes        []blockBox
}

func (s *State) plantMask() *plantMask {
	if s.plants.mask != nil {
		return s.plants.mask
	}
	mask := &plantMask{bodies: make(map[int]*cellBits), feet: make(map[int]*cellBits), boxes: s.plantSpace().boxes}
	mark := func(pages map[int]*cellBits, p Cell) {
		if !s.volume.Inside(p.X, p.Y, p.Z) {
			return
		}
		k := s.volume.ChunkOf(p.X, p.Y, p.Z)
		if pages[k] == nil {
			pages[k] = new(cellBits)
		}
		pages[k].mark(localCell(p))
	}
	for _, box := range mask.boxes {
		if !box.blocking {
			continue
		}
		// The union of possible four-block bodies intersecting the trunk
		// extends three layers below its base.
		box.each(func(p Cell) { mark(mask.bodies, p) })
		box.min.Y = max(1, box.min.Y-3)
		box.each(func(p Cell) { mark(mask.feet, p) })
	}
	s.plants.mask = mask
	return mask
}

type Navigation struct {
	plants   *plantMask
	volume   *blocks.Volume
	index    []*standPage
	static   []*cellBits
	occupied map[int]*cellBits
	boxes    []blockBox
	// ladders holds each placed ladder's cell by chunk, nil without any.
	ladders map[int]*cellBits
}

func (s *State) Navigation() (*Navigation, error) {
	n := &Navigation{plants: s.plantMask(), volume: s.volume.Clone(), index: slices.Clone(s.index), static: s.static, occupied: make(map[int]*cellBits)}
	masked := make(map[int]bool)
	var ladders []Cell
	for _, id := range s.order {
		if s.entities[id].Kind == c.EntityKindFlora {
			if _, ok := s.bundle.assets[s.entities[id].AssetID]; !ok {
				return nil, fmt.Errorf("entity %s: unknown asset %s", id, s.entities[id].AssetID)
			}
			continue
		}
		box, err := s.bundle.entityBox(*s.entities[id])
		if err != nil {
			return nil, fmt.Errorf("entity %s: %w", id, err)
		}
		n.boxes = append(n.boxes, box)
		if cell, _, ok := s.bundle.ladderOf(s.entities[id]); ok {
			ladders = append(ladders, cell)
		}

		if !box.blocking {
			continue
		}
		box.each(func(p Cell) {
			i := n.volume.ChunkOf(p.X, p.Y, p.Z)
			if n.occupied[i] == nil {
				n.occupied[i] = new(cellBits)
			}
			n.occupied[i].mark(localCell(p))
			// One occupied body cell invalidates up to four possible feet layers.
			for y := max(1, p.Y-3); y <= p.Y; y++ {
				k := n.volume.ChunkOf(p.X, y, p.Z)
				page := n.index[k]
				if page == nil {
					continue
				}
				j := localCell(Cell{p.X, y, p.Z})
				if !page.feet.has(j) {
					continue
				}
				if !masked[k] {
					copy := *page
					page = &copy
					n.index[k] = page
					masked[k] = true
				}
				page.feet[j>>6] &^= uint64(1) << uint(j&63)
			}
		})
	}
	// Ladder cells stand once every blocker is in occupied.
	if len(ladders) > 0 {
		n.overlayLadders(ladders, s.ice, masked)
	}
	return n, nil
}
func (n *Navigation) CellAt(p c.Vec3) (Cell, bool) { return cellAt(n.volume, p) }

// cellAt is the feet cell of a body at p: the column holding p, at the layer
// nearest p's height.
func cellAt(v *blocks.Volume, p c.Vec3) (Cell, bool) {
	s := v.Spec()
	x := (p.X - s.Origin.X) / s.BlockMeters
	z := (p.Z - s.Origin.Z) / s.BlockMeters
	height := (p.Y - s.Origin.Y) / s.BlockMeters
	if !(height >= 0 && height < float64(s.Size.Y)) {
		return Cell{}, false
	}
	y := math.Round(height)
	cell := Cell{int(math.Floor(x)), int(y), int(math.Floor(z))}
	return cell, v.Inside(cell.X, cell.Y, cell.Z)
}

// blockCoordinate converts a block offset to metres. Round the offset
// before adding the origin so a fused multiply-add cannot move an edge.
func blockCoordinate(origin, offset, edge float64) float64 {
	return origin + float64(offset*edge)
}

func (n *Navigation) ContactHeight(p Cell) float64 {
	s := n.volume.Spec()
	return blockCoordinate(s.Origin.Y, float64(p.Y), s.BlockMeters)
}
func (n *Navigation) Centre(p Cell) c.Vec3 {
	s := n.volume.Spec()
	return c.Vec3{
		X: blockCoordinate(s.Origin.X, float64(p.X)+0.5, s.BlockMeters),
		Y: n.ContactHeight(p),
		Z: blockCoordinate(s.Origin.Z, float64(p.Z)+0.5, s.BlockMeters),
	}
}
func (n *Navigation) Standable(p Cell) bool {
	if !n.volume.Inside(p.X, p.Y, p.Z) {
		return false
	}
	i := n.volume.ChunkOf(p.X, p.Y, p.Z)
	page := n.index[i]
	return page != nil && page.feet.has(localCell(p)) && !n.plants.feet[i].has(localCell(p))
}
func (n *Navigation) clearAbove(p Cell) bool {
	y := p.Y + 4
	_, h, _ := n.volume.Size()
	if y >= h {
		return true
	}
	i := n.volume.ChunkOf(p.X, y, p.Z)
	j := localCell(Cell{p.X, y, p.Z})
	return n.volume.At(p.X, y, p.Z) == 0 && !n.static[i].has(j) && !n.occupied[i].has(j) && !n.plants.bodies[i].has(j)
}

// Step reports whether one edge joins a and b: a horizontal step, or a climb
// between stacked ladder cells.
func (n *Navigation) Step(a, b Cell) bool {
	if a.X == b.X && a.Z == b.Z {
		return n.climb(a, b)
	}
	if absInt(a.X-b.X)+absInt(a.Z-b.Z) != 1 || absInt(a.Y-b.Y) > 1 || !n.Standable(a) || !n.Standable(b) {
		return false
	}
	return a.Y == b.Y || (a.Y < b.Y && n.clearAbove(a)) || (b.Y < a.Y && n.clearAbove(b))
}
func absInt(i int) int {
	if i < 0 {
		return -i
	}
	return i
}
func (n *Navigation) neighbour(a, dir Cell) (Cell, bool) {
	p := Cell{a.X + dir.X, a.Y, a.Z + dir.Z}
	if n.Standable(p) {
		return p, true
	}
	p.Y++
	if n.Standable(p) {
		return p, n.clearAbove(a)
	}
	p.Y -= 2
	return p, n.Standable(p) && n.clearAbove(p)
}
func (n *Navigation) Route(from, to Cell) []Cell {
	if !n.Standable(to) {
		return nil
	}
	return n.routeToAny(from, func(p Cell) bool { return p == to })
}

type visit struct {
	cost   int32
	parent Cell
}

func (n *Navigation) routeToAny(from Cell, goal func(Cell) bool) []Cell {
	if !n.Standable(from) {
		return nil
	}
	// Costs increase by at most three per edge. Four FIFO buckets suffice.
	var buckets [4][]Cell
	pages := make([][]visit, len(n.index))
	record := func(p Cell) *visit {
		i := n.volume.ChunkOf(p.X, p.Y, p.Z)
		page := n.index[i]
		if pages[i] == nil {
			pages[i] = make([]visit, page.count)
		}
		return &pages[i][page.rank(localCell(p))]
	}
	// Store distance plus one, reserving zero for an unseen cell.
	record(from).cost = 1
	buckets[0] = append(buckets[0], from)
	pending := 1
	for cost := 0; pending > 0; cost++ {
		k := cost % 4
		queue := buckets[k]
		for _, p := range queue {
			pending--
			if int(record(p).cost) != cost+1 {
				continue
			}
			if goal(p) {
				path := []Cell{p}
				for p != from {
					p = record(p).parent
					path = append(path, p)
				}
				slices.Reverse(path)
				return path
			}
			for _, dir := range cardinal {
				to, ok := n.neighbour(p, dir)
				if !ok {
					continue
				}
				d := cost + 2
				if to.Y != p.Y {
					d++
				}
				r := record(to)
				if r.cost != 0 && int(r.cost) <= d+1 {
					continue
				}
				r.cost = int32(d + 1)
				r.parent = p
				i := d % 4
				buckets[i] = append(buckets[i], to)
				pending++
			}
			// A ladder cell also climbs to the ladder cells above and below
			// it, at cost 2. Without ladders this is one nil check.
			if n.ladders == nil || !n.Ladder(p) {
				continue
			}
			for _, dy := range [2]int{1, -1} {
				to := Cell{p.X, p.Y + dy, p.Z}
				if !n.climb(p, to) {
					continue
				}
				d := cost + 2
				r := record(to)
				if r.cost != 0 && int(r.cost) <= d+1 {
					continue
				}
				r.cost = int32(d + 1)
				r.parent = p
				i := d % 4
				buckets[i] = append(buckets[i], to)
				pending++
			}
		}
		buckets[k] = queue[:0]
	}
	return nil
}

// overlapsEntity includes non-blocking assets because all entities reserve their space.
func (n *Navigation) overlapsEntity(box blockBox) bool {
	for _, other := range n.plants.boxes {
		if box.intersects(other) {
			return true
		}
	}
	for _, other := range n.boxes {
		if box.intersects(other) {
			return true
		}
	}
	return false
}
