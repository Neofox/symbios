package world

import (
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
	spill  *cachedSpill // immutable across clones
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
	spillRevision uint64     // changes to geometry, slot ownership or any water level
	owner         *liquidGen // nil until the next write mints one
	sx, sy, sz    int        // the volume's size in blocks
	nx, nz        int        // chunks along x and z
	baseMm        int64
	chunks        []*slotChunk // by chunk index
	chunksOwner   *liquidGen
	bodies        []*liquidBody // by slot − 1; nil is a free slot
	bodiesOwner   *liquidGen
	columns       []*liquidColumns // by chunk column (x>>4) + nx·(z>>4)
	columnsOwner  *liquidGen
	byID          []idSlot // ascending by id; replaced whole, never written in place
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
		if len(w.Pending) == maxPendingSeeds && !anchorPartHasSeed(v, w, mine) {
			return nil, nil, fmt.Errorf("world: body %s: none of its %d pending seeds lies in its anchor's part, and the anchor cannot be a %dth seed", w.ID, maxPendingSeeds, maxPendingSeeds+1)
		}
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

// anchorPartHasSeed floods body w's anchor's part alone, inside the material
// mine and across faces, and reports whether it reaches a pending seed. Only a
// body at the seed bound needs it: a cut leaves room for the anchor as a seed
// below the bound, and a body at it with no seed in the anchor's part would
// orphan that part (plan 5 carry).
func anchorPartHasSeed(v *blocks.Volume, w contracts.WaterBody, mine uint16) bool {
	sx, sy, _ := v.Size()
	key := func(c Cell) int { return c.X + sx*(c.Y+sy*c.Z) }
	seeds := make(map[int]bool, len(w.Pending))
	for _, p := range w.Pending {
		seeds[key(cellOf(p))] = true
	}
	a := cellOf(w.Anchor)
	seen := map[int]bool{key(a): true}
	queue := []Cell{a}
	for head := 0; head < len(queue); head++ {
		c := queue[head]
		if seeds[key(c)] {
			return true
		}
		for _, d := range faces {
			n := Cell{c.X + d.X, c.Y + d.Y, c.Z + d.Z}
			if v.Inside(n.X, n.Y, n.Z) && v.At(n.X, n.Y, n.Z) == mine && !seen[key(n)] {
				seen[key(n)] = true
				queue = append(queue, n)
			}
		}
	}
	return false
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
