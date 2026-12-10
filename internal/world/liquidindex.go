package world

import (
	"cmp"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// The liquid index (plan 5, W14) is derived from the volume and its body
// list and never saved, except each body's lips (M8, checkpoint v7). It maps each
// liquid cell to its body's slot, and keeps per body its cells per layer, its
// chunks and its lips, and per chunk column the top liquid cell of each
// column (I18) with per-body counts of those top columns (I35). It is liquid
// generic (L3): a body floods its anchor's material only (L2).
//
// The index is copy-on-write in the Volume pattern: every private part
// carries the generation that may write it, a clone revokes the generation,
// and a writer copies a part it does not own before writing it. A clone is
// one struct copy, so State.Clone stays cheap however many cells hold liquid.

// bodySlot names a body inside the index: 0 for none, else 1 + its row in the
// body table. Slots are uint16 because 256 bodies and none do not fit a byte
// (I5). They are never observable: no order, hash or event depends on them.
type bodySlot uint16

// ColumnArea is a rectangle of block columns, bounds included (R1, I34).
type ColumnArea struct {
	X0 int `json:"x0"`
	Z0 int `json:"z0"`
	X1 int `json:"x1"`
	Z1 int `json:"z1"`
}

// liquidGen identifies the writer of an index's private parts. It is not
// empty, so two generations never share an address.
type liquidGen struct{ marker byte }

// slotChunk holds the body slot of each cell of one chunk. A chunk with no
// liquid cell has none.
type slotChunk struct {
	owner *liquidGen
	cells int32 // non-zero slots
	slots [blocks.ChunkCells]bodySlot
}

// liquidChunk is one chunk of a body and the number of its cells there.
type liquidChunk struct{ Chunk, Cells int32 }

// liquidBody is one body's row. id, kind, anchor, level and liters copy the
// body list's fields, which classify reads per neighbour and the liquid step
// moves before it writes the list; the rest is derived from the cells.
type liquidBody struct {
	owner  *liquidGen
	id     contracts.WaterBodyID
	kind   contracts.WaterBodyKind
	liquid uint16        // the anchor's material
	anchor int32         // the anchor's volume cell index
	level  int64         // levelMm
	liters int64         // a pool's volumeLiters; 0 for a sea or a spring
	start  int64         // liters as the current liquid step began; 0 for a body it formed (W5)
	layers []int32       // cells per layer, sized by the volume's y
	chunks []liquidChunk // ascending by chunk
	lips   []int32       // volume cell indices, ascending
	// pending copies the body list's seeds (W6): volume cell indices,
	// ascending and unique, at most 64; nil when the body has none.
	pending []int32
}

// columnCount is one body's number of top columns in a chunk column.
type columnCount struct {
	Body    bodySlot
	Columns int32
}

// liquidColumns is one chunk column's top liquid cells. A chunk column with no
// liquid cell has none.
type liquidColumns struct {
	owner  *liquidGen
	top    [blocks.ChunkSize * blocks.ChunkSize]int16 // by (x&15) + 16·(z&15): the highest liquid cell's y, or −1
	counts []columnCount                              // ascending by body, none zero
}

type idSlot struct {
	id   contracts.WaterBodyID
	slot bodySlot
}

type liquidIndex struct {
	owner        *liquidGen // nil until the next write mints one
	sx, sy, sz   int        // the volume's size in blocks
	nx, nz       int        // chunks along x and z
	baseMm       int64
	chunks       []*slotChunk // by chunk index
	chunksOwner  *liquidGen
	bodies       []*liquidBody // by slot − 1; nil is a free slot
	bodiesOwner  *liquidGen
	columns      []*liquidColumns // by chunk column (x>>4) + nx·(z>>4)
	columnsOwner *liquidGen
	byID         []idSlot // ascending by id; replaced whole, never written in place
}

// buildLiquidIndex floods every body of v from its anchor and pending seeds,
// in body ID order: body k takes slot k + 1.
func buildLiquidIndex(v *blocks.Volume, specs []liquidSpec) (*liquidIndex, error) {
	x, _, err := floodLiquids(v, specs)
	return x, err
}

// floodLiquids builds the index and also returns, ascending and unique, the
// volume indices of the air cells beside a body whose bottom lies below that
// body's level: the only cells that can be frontier, from which a state
// derives the lips without scanning a body again.
//
// The volume's validators have refused orphan liquid cells and touching
// bodies, so the build scans no chunk for orphans. It refuses an anchor or a
// seed that is not a liquid cell of the body's material, and a body whose
// region reaches another body's.
func floodLiquids(v *blocks.Volume, specs []liquidSpec) (*liquidIndex, []int32, error) {
	sx, sy, sz := v.Size()
	water := v.Water()
	if len(water) >= 1<<16 {
		return nil, nil, fmt.Errorf("world: %d bodies do not fit the liquid index", len(water))
	}
	x := &liquidIndex{
		sx: sx, sy: sy, sz: sz, nx: sx / blocks.ChunkSize, nz: sz / blocks.ChunkSize, baseMm: blocks.BaseMm(v.Spec()),
		chunks: make([]*slotChunk, v.ChunkCount()), bodies: make([]*liquidBody, len(water)), byID: make([]idSlot, len(water)),
	}
	x.columns = make([]*liquidColumns, x.nx*x.nz)
	g := x.gen()
	x.chunksOwner, x.bodiesOwner, x.columnsOwner = g, g, g
	liquid := func(m uint16) bool {
		for _, s := range specs {
			if s.Material == m {
				return true
			}
		}
		return false
	}
	perChunk := make([]int32, len(x.chunks))
	var touched, queue, frontier []int32
	for k, w := range water {
		slot := bodySlot(k + 1)
		a := cellOf(w.Anchor)
		if !v.Inside(a.X, a.Y, a.Z) || !liquid(v.At(a.X, a.Y, a.Z)) {
			return nil, nil, fmt.Errorf("world: body %s: anchor %v is not a liquid cell", w.ID, a)
		}
		mine := v.At(a.X, a.Y, a.Z)
		body := &liquidBody{owner: g, id: w.ID, kind: w.Kind, liquid: mine, anchor: x.index(a), level: w.LevelMm, layers: make([]int32, sy)}
		if w.VolumeLiters != nil {
			body.liters = *w.VolumeLiters
			body.start = body.liters
		}
		for _, p := range w.Pending {
			body.pending = append(body.pending, x.index(cellOf(p)))
		}
		x.bodies[k], x.byID[k] = body, idSlot{w.ID, slot}
		label := func(c Cell) {
			i := x.chunkOf(c)
			ch := x.chunks[i]
			if ch == nil {
				ch = &slotChunk{owner: g}
				x.chunks[i] = ch
			}
			ch.slots[localCell(c)] = slot
			ch.cells++
			body.layers[c.Y]++
			if perChunk[i] == 0 {
				touched = append(touched, int32(i))
			}
			perChunk[i]++
			queue = append(queue, x.index(c))
		}
		queue, touched = queue[:0], touched[:0]
		seeds := append([]contracts.BlockPos{w.Anchor}, w.Pending...)
		for _, p := range seeds {
			c := cellOf(p)
			if !v.Inside(c.X, c.Y, c.Z) || v.At(c.X, c.Y, c.Z) != mine {
				return nil, nil, fmt.Errorf("world: body %s: seed %v is not a cell of its liquid", w.ID, c)
			}
			switch b := x.slotAt(c); b {
			case slot:
			case 0:
				label(c)
			default:
				return nil, nil, fmt.Errorf("world: body %s: seed %v lies in the region of %s", w.ID, c, x.idOf(b))
			}
		}
		for head := 0; head < len(queue); head++ {
			c := x.cellAt(queue[head])
			for _, d := range faces {
				n := Cell{c.X + d.X, c.Y + d.Y, c.Z + d.Z}
				if !v.Inside(n.X, n.Y, n.Z) {
					continue
				}
				switch m := v.At(n.X, n.Y, n.Z); {
				case m == mine:
					switch b := x.slotAt(n); b {
					case 0:
						label(n)
					case slot:
					default:
						return nil, nil, fmt.Errorf("world: body %s: its region reaches %s's", w.ID, x.idOf(b))
					}
				case m == air && x.bottom(n.Y) < w.LevelMm:
					frontier = append(frontier, x.index(n))
				}
			}
		}
		slices.Sort(touched)
		body.chunks = make([]liquidChunk, len(touched))
		for j, i := range touched {
			body.chunks[j] = liquidChunk{i, perChunk[i]}
			perChunk[i] = 0
		}
	}
	x.buildColumns(g)
	slices.Sort(frontier)
	frontier = slices.Compact(frontier)
	// The build's generation ends here: a bundle's index is then never written,
	// and a clone of it never writes into its source.
	x.owner = nil
	return x, frontier, nil
}

// buildColumns derives every chunk column's top cells and counts from the
// slots.
func (x *liquidIndex) buildColumns(g *liquidGen) {
	per := x.nx * x.nz
	for i, ch := range x.chunks {
		if ch == nil {
			continue
		}
		col, cy := i%per, i/per
		cols := x.columns[col]
		if cols == nil {
			cols = newColumns(g)
			x.columns[col] = cols
		}
		for k := range cols.top {
			for ly := blocks.ChunkSize - 1; ly >= 0; ly-- {
				if ch.slots[k+ly*blocks.ChunkSize*blocks.ChunkSize] != 0 {
					cols.top[k] = max(cols.top[k], int16(cy*blocks.ChunkSize+ly))
					break
				}
			}
		}
	}
	n := make([]int32, len(x.bodies)+1)
	for col, cols := range x.columns {
		if cols == nil {
			continue
		}
		ox, oz := col%x.nx*blocks.ChunkSize, col/x.nx*blocks.ChunkSize
		for k, y := range cols.top {
			if y >= 0 {
				n[x.slotAt(Cell{ox + k&15, int(y), oz + k>>4})]++
			}
		}
		for b, c := range n {
			if c > 0 {
				cols.counts = append(cols.counts, columnCount{bodySlot(b), c})
				n[b] = 0
			}
		}
	}
}

func newColumns(g *liquidGen) *liquidColumns {
	c := &liquidColumns{owner: g}
	for k := range c.top {
		c.top[k] = -1
	}
	return c
}

// clone shares every part with x. Both then copy what they write.
func (x *liquidIndex) clone() *liquidIndex {
	if x.owner != nil {
		x.owner = nil
	}
	out := *x
	return &out
}

// gen is x's writing generation, minted on x's first write after a build or a
// clone, so it never equals the owner of a shared part.
func (x *liquidIndex) gen() *liquidGen {
	if x.owner == nil {
		x.owner = &liquidGen{}
	}
	return x.owner
}

// ownedChunk is chunk i, private to x and allocated if it held no liquid.
func (x *liquidIndex) ownedChunk(i int) *slotChunk {
	g := x.gen()
	if x.chunksOwner != g {
		x.chunks = slices.Clone(x.chunks)
		x.chunksOwner = g
	}
	switch ch := x.chunks[i]; {
	case ch == nil:
		x.chunks[i] = &slotChunk{owner: g}
	case ch.owner != g:
		out := *ch
		out.owner = g
		x.chunks[i] = &out
	}
	return x.chunks[i]
}

// ownBodies makes the body table private to x.
func (x *liquidIndex) ownBodies() *liquidGen {
	g := x.gen()
	if x.bodiesOwner != g {
		x.bodies = slices.Clone(x.bodies)
		x.bodiesOwner = g
	}
	return g
}

// ownedBody is body b's row, private to x.
func (x *liquidIndex) ownedBody(b bodySlot) *liquidBody {
	g := x.ownBodies()
	body := x.bodies[b-1]
	if body.owner != g {
		out := *body
		out.owner = g
		out.layers = slices.Clone(body.layers)
		out.chunks = slices.Clone(body.chunks)
		out.lips = slices.Clone(body.lips)
		out.pending = slices.Clone(body.pending)
		body = &out
		x.bodies[b-1] = body
	}
	return body
}

// ownedColumns is chunk column col, private to x and allocated if it held no
// liquid.
func (x *liquidIndex) ownedColumns(col int) *liquidColumns {
	g := x.gen()
	if x.columnsOwner != g {
		x.columns = slices.Clone(x.columns)
		x.columnsOwner = g
	}
	switch cols := x.columns[col]; {
	case cols == nil:
		x.columns[col] = newColumns(g)
	case cols.owner != g:
		out := *cols
		out.owner = g
		out.counts = slices.Clone(cols.counts)
		x.columns[col] = &out
	}
	return x.columns[col]
}

func (x *liquidIndex) inside(c Cell) bool {
	return c.X >= 0 && c.X < x.sx && c.Y >= 0 && c.Y < x.sy && c.Z >= 0 && c.Z < x.sz
}
func (x *liquidIndex) chunkOf(c Cell) int {
	return (c.X >> 4) + x.nx*((c.Z>>4)+x.nz*(c.Y>>4))
}

// index is c's volume cell index, x + sizeX·(z + sizeZ·y).
func (x *liquidIndex) index(c Cell) int32 { return int32(c.X + x.sx*(c.Z+x.sz*c.Y)) }
func (x *liquidIndex) cellAt(i int32) Cell {
	n := int(i)
	return Cell{n % x.sx, n / (x.sx * x.sz), n / x.sx % x.sz}
}

// bottom is the world y, in millimetres, of the bottom of layer y.
func (x *liquidIndex) bottom(y int) int64 { return x.baseMm + blocks.LayerMm*int64(y) }

// slotAt is the body of cell c, or 0 when c holds no liquid or lies outside
// the volume.
func (x *liquidIndex) slotAt(c Cell) bodySlot {
	if !x.inside(c) {
		return 0
	}
	ch := x.chunks[x.chunkOf(c)]
	if ch == nil {
		return 0
	}
	return ch.slots[localCell(c)]
}

func (x *liquidIndex) slotOf(id contracts.WaterBodyID) (bodySlot, bool) {
	i, ok := slices.BinarySearchFunc(x.byID, id, func(e idSlot, id contracts.WaterBodyID) int { return cmp.Compare(e.id, id) })
	if !ok {
		return 0, false
	}
	return x.byID[i].slot, true
}

// The readers below take a slot that names a body. The slices they return
// belong to the index: callers never write them.
func (x *liquidIndex) idOf(b bodySlot) contracts.WaterBodyID     { return x.bodies[b-1].id }
func (x *liquidIndex) kindOf(b bodySlot) contracts.WaterBodyKind { return x.bodies[b-1].kind }
func (x *liquidIndex) liquidOf(b bodySlot) uint16                { return x.bodies[b-1].liquid }
func (x *liquidIndex) levelOf(b bodySlot) int64                  { return x.bodies[b-1].level }
func (x *liquidIndex) litersOf(b bodySlot) int64                 { return x.bodies[b-1].liters }
func (x *liquidIndex) layers(b bodySlot) []int32                 { return x.bodies[b-1].layers }
func (x *liquidIndex) chunksOf(b bodySlot) []liquidChunk         { return x.bodies[b-1].chunks }
func (x *liquidIndex) lips(b bodySlot) []int32                   { return x.bodies[b-1].lips }
func (x *liquidIndex) anchorOf(b bodySlot) Cell                  { return x.cellAt(x.bodies[b-1].anchor) }
func (x *liquidIndex) startOf(b bodySlot) int64                  { return x.bodies[b-1].start }
func (x *liquidIndex) pendingOf(b bodySlot) []int32              { return x.bodies[b-1].pending }

// empty reports whether body b holds no cell.
func (x *liquidIndex) empty(b bodySlot) bool { return len(x.bodies[b-1].chunks) == 0 }

// outranks reports whether body a claims a frontier cell before body b: the
// higher level, then the smaller ID (W5).
func (x *liquidIndex) outranks(a, b bodySlot) bool {
	la, lb := x.levelOf(a), x.levelOf(b)
	return la > lb || (la == lb && x.idOf(a) < x.idOf(b))
}

// top is the highest liquid cell of column (cx, cz) and its body, or (−1, 0).
func (x *liquidIndex) top(cx, cz int) (int, bodySlot) {
	if cx < 0 || cx >= x.sx || cz < 0 || cz >= x.sz {
		return -1, 0
	}
	cols := x.columns[(cx>>4)+x.nx*(cz>>4)]
	if cols == nil {
		return -1, 0
	}
	y := int(cols.top[(cx&15)+blocks.ChunkSize*(cz&15)])
	if y < 0 {
		return -1, 0
	}
	return y, x.slotAt(Cell{cx, y, cz})
}

// topColumns counts the columns of area, clipped to the volume, whose highest
// liquid cell is body b's. A chunk column wholly inside the area reads its
// count; one the area cuts is read column by column (I35).
func (x *liquidIndex) topColumns(b bodySlot, a ColumnArea) int64 {
	x0, z0, x1, z1 := max(a.X0, 0), max(a.Z0, 0), min(a.X1, x.sx-1), min(a.Z1, x.sz-1)
	if x0 > x1 || z0 > z1 {
		return 0
	}
	n := int64(0)
	for cz := z0 >> 4; cz <= z1>>4; cz++ {
		for cx := x0 >> 4; cx <= x1>>4; cx++ {
			cols := x.columns[cx+x.nx*cz]
			if cols == nil {
				continue
			}
			lx0, lz0 := max(x0-cx*blocks.ChunkSize, 0), max(z0-cz*blocks.ChunkSize, 0)
			lx1, lz1 := min(x1-cx*blocks.ChunkSize, blocks.ChunkSize-1), min(z1-cz*blocks.ChunkSize, blocks.ChunkSize-1)
			if lx0 == 0 && lz0 == 0 && lx1 == blocks.ChunkSize-1 && lz1 == blocks.ChunkSize-1 {
				if i, ok := slices.BinarySearchFunc(cols.counts, b, func(e columnCount, b bodySlot) int { return cmp.Compare(e.Body, b) }); ok {
					n += int64(cols.counts[i].Columns)
				}
				continue
			}
			for lz := lz0; lz <= lz1; lz++ {
				for lx := lx0; lx <= lx1; lx++ {
					if y := cols.top[lx+blocks.ChunkSize*lz]; y >= 0 && x.slotAt(Cell{cx*blocks.ChunkSize + lx, int(y), cz*blocks.ChunkSize + lz}) == b {
						n++
					}
				}
			}
		}
	}
	return n
}

// setSlot makes cell c a cell of body b, or of none when b is 0, and keeps
// the body rows, the chunks and the top columns in step. The caller writes
// the volume; the body list's fields are not touched.
func (x *liquidIndex) setSlot(c Cell, b bodySlot) {
	old := x.slotAt(c)
	if old == b || !x.inside(c) {
		return
	}
	i := x.chunkOf(c)
	ch := x.ownedChunk(i)
	ch.slots[localCell(c)] = b
	switch {
	case old == 0:
		ch.cells++
	case b == 0:
		ch.cells--
		if ch.cells == 0 {
			x.chunks[i] = nil
		}
	}
	if old != 0 {
		x.ownedBody(old).count(c.Y, int32(i), -1)
	}
	if b != 0 {
		x.ownedBody(b).count(c.Y, int32(i), 1)
	}
	x.retop(c, old, b)
}

// count adds d to the body's cells in layer y and in chunk i.
func (body *liquidBody) count(y int, i int32, d int32) {
	body.layers[y] += d
	j, ok := slices.BinarySearchFunc(body.chunks, i, func(e liquidChunk, i int32) int { return cmp.Compare(e.Chunk, i) })
	if !ok {
		body.chunks = slices.Insert(body.chunks, j, liquidChunk{i, 0})
	}
	body.chunks[j].Cells += d
	if body.chunks[j].Cells == 0 {
		body.chunks = slices.Delete(body.chunks, j, j+1)
	}
}

// retop updates c's column after c went from body old to body b.
func (x *liquidIndex) retop(c Cell, old, b bodySlot) {
	col, k := (c.X>>4)+x.nx*(c.Z>>4), (c.X&15)+blocks.ChunkSize*(c.Z&15)
	t := -1
	if cols := x.columns[col]; cols != nil {
		t = int(cols.top[k])
	}
	switch {
	case c.Y > t && b != 0: // a liquid cell above the column's top
		cols := x.ownedColumns(col)
		if t >= 0 {
			cols.count(x.slotAt(Cell{c.X, t, c.Z}), -1)
		}
		cols.top[k] = int16(c.Y)
		cols.count(b, 1)
	case c.Y == t:
		cols := x.ownedColumns(col)
		cols.count(old, -1)
		if b == 0 {
			cols.top[k] = -1
			for y := c.Y - 1; y >= 0; y-- {
				if s := x.slotAt(Cell{c.X, y, c.Z}); s != 0 {
					cols.top[k] = int16(y)
					b = s
					break
				}
			}
		}
		if b != 0 {
			cols.count(b, 1)
		}
		if len(cols.counts) == 0 {
			x.columns[col] = nil
		}
	}
}

// count adds d to body b's top columns in the chunk column.
func (cols *liquidColumns) count(b bodySlot, d int32) {
	j, ok := slices.BinarySearchFunc(cols.counts, b, func(e columnCount, b bodySlot) int { return cmp.Compare(e.Body, b) })
	if !ok {
		cols.counts = slices.Insert(cols.counts, j, columnCount{b, 0})
	}
	cols.counts[j].Columns += d
	if cols.counts[j].Columns == 0 {
		cols.counts = slices.Delete(cols.counts, j, j+1)
	}
}

// setBody writes body b's copies of its kind, level and litres, as the body
// list holds them.
func (x *liquidIndex) setBody(b bodySlot, kind contracts.WaterBodyKind, level, liters int64) {
	if body := x.bodies[b-1]; body.kind == kind && body.level == level && body.liters == liters {
		return
	}
	body := x.ownedBody(b)
	body.kind, body.level, body.liters = kind, level, liters
}

// setAnchor moves body b's anchor to cell c.
func (x *liquidIndex) setAnchor(b bodySlot, c Cell) {
	if i := x.index(c); x.bodies[b-1].anchor != i {
		x.ownedBody(b).anchor = i
	}
}

// setStart records body b's litres as a liquid step begins (W5's
// start-of-step volume).
func (x *liquidIndex) setStart(b bodySlot, liters int64) {
	if x.bodies[b-1].start != liters {
		x.ownedBody(b).start = liters
	}
}

// setPending replaces body b's pending seeds, which must be ascending and
// unique volume indices; an empty list is stored as none.
func (x *liquidIndex) setPending(b bodySlot, seeds []int32) {
	if slices.Equal(x.pendingOf(b), seeds) {
		return
	}
	if len(seeds) == 0 {
		seeds = nil
	}
	x.ownedBody(b).pending = slices.Clone(seeds)
}

// setLips replaces body b's lips, which must be ascending volume indices.
func (x *liquidIndex) setLips(b bodySlot, lips []int32) {
	if slices.Equal(x.lips(b), lips) {
		return
	}
	x.ownedBody(b).lips = slices.Clone(lips)
}

// addLip makes cell i one of body b's lips.
func (x *liquidIndex) addLip(b bodySlot, i int32) {
	lips := x.lips(b)
	if j, found := slices.BinarySearch(lips, i); !found {
		x.setLips(b, slices.Insert(slices.Clone(lips), j, i))
	}
}

// lipOwners is the bodies whose lips hold cell i, in ascending slot.
func (x *liquidIndex) lipOwners(i int32) []bodySlot {
	var out []bodySlot
	for k, body := range x.bodies {
		if body == nil || len(body.lips) == 0 {
			continue
		}
		if _, found := slices.BinarySearch(body.lips, i); found {
			out = append(out, bodySlot(k+1))
		}
	}
	return out
}

// dropLip removes cell i from every body's lips but keep's (0 for none): a
// stale lip may belong to a body it no longer touches (I15).
func (x *liquidIndex) dropLip(i int32, keep bodySlot) {
	for k, body := range x.bodies {
		if body == nil || len(body.lips) == 0 || bodySlot(k+1) == keep {
			continue
		}
		if j, found := slices.BinarySearch(body.lips, i); found {
			x.setLips(bodySlot(k+1), slices.Delete(slices.Clone(body.lips), j, j+1))
		}
	}
}

// addBody adds a body that holds no cell yet in the lowest free slot, with
// its anchor at c, the cell the caller writes next. It panics on an ID the
// index already holds. A body formed in a step started it with no litres.
func (x *liquidIndex) addBody(id contracts.WaterBodyID, kind contracts.WaterBodyKind, liquid uint16, level, liters int64, anchor Cell) bodySlot {
	i, found := slices.BinarySearchFunc(x.byID, id, func(e idSlot, id contracts.WaterBodyID) int { return cmp.Compare(e.id, id) })
	if found {
		panic(fmt.Sprintf("world: the liquid index already holds body %s", id))
	}
	g := x.ownBodies()
	k := slices.Index(x.bodies, nil)
	if k < 0 {
		k = len(x.bodies)
		x.bodies = append(x.bodies, nil)
	}
	x.bodies[k] = &liquidBody{owner: g, id: id, kind: kind, liquid: liquid, anchor: x.index(anchor), level: level, liters: liters, layers: make([]int32, x.sy)}
	slot := bodySlot(k + 1)
	x.byID = slices.Insert(slices.Clone(x.byID), i, idSlot{id, slot})
	return slot
}

// removeBody frees body b's slot. It panics if the body still holds a cell,
// so a merge or a drain that loses track of one fails loudly.
func (x *liquidIndex) removeBody(b bodySlot) {
	id := x.idOf(b)
	if !x.empty(b) {
		panic(fmt.Sprintf("world: body %s holds cells and cannot be removed", id))
	}
	x.ownBodies()
	x.bodies[b-1] = nil
	x.byID = slices.DeleteFunc(slices.Clone(x.byID), func(e idSlot) bool { return e.id == id })
}

// cellsIn appends to out the volume indices of body b's cells in layer y,
// ascending, reading only the slots of b's chunks in that layer's chunk layer.
// It returns them and the number of slots read.
func (x *liquidIndex) cellsIn(b bodySlot, y int, out []int32) ([]int32, int) {
	if y < 0 || y >= x.sy {
		return out, 0
	}
	per, cy, ly := x.nx*x.nz, y/blocks.ChunkSize, y%blocks.ChunkSize
	from := len(out)
	reads := 0
	for _, ch := range x.chunksOf(b) {
		i := int(ch.Chunk)
		if i/per != cy {
			continue
		}
		slots := &x.chunks[i].slots
		ox, oz := i%per%x.nx*blocks.ChunkSize, i%per/x.nx*blocks.ChunkSize
		base := ly * blocks.ChunkSize * blocks.ChunkSize
		for k := range blocks.ChunkSize * blocks.ChunkSize {
			reads++
			if slots[base+k] == b {
				out = append(out, x.index(Cell{ox + k%blocks.ChunkSize, y, oz + k/blocks.ChunkSize}))
			}
		}
	}
	slices.Sort(out[from:])
	return out, reads
}

// cellsOf is every cell of body b, by chunk ascending and within a chunk by
// local index, read from the slots of b's chunks only, and the slots read.
func (x *liquidIndex) cellsOf(b bodySlot) ([]int32, int) {
	var out []int32
	reads := 0
	per := x.nx * x.nz
	for _, ch := range x.chunksOf(b) {
		i := int(ch.Chunk)
		slots := &x.chunks[i].slots
		ox, oy, oz := i%per%x.nx*blocks.ChunkSize, i/per*blocks.ChunkSize, i%per/x.nx*blocks.ChunkSize
		for k := range blocks.ChunkCells {
			reads++
			if slots[k] == b {
				l := k % (blocks.ChunkSize * blocks.ChunkSize)
				out = append(out, x.index(Cell{ox + l%blocks.ChunkSize, oy + k/(blocks.ChunkSize*blocks.ChunkSize), oz + l/blocks.ChunkSize}))
			}
		}
	}
	return out, reads
}
