package world

import (
	"cmp"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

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

// layerOf is the layer holding a level's surface: the highest whose bottom
// lies below it, within the volume.
func (x *liquidIndex) layerOf(level int64) int {
	d := level - x.baseMm - 1
	y := d / blocks.LayerMm
	if d < 0 && d%blocks.LayerMm != 0 {
		y--
	}
	return int(min(max(y, 0), int64(x.sy-1)))
}

// beside reports whether a face-neighbour of c is a cell of body b.
func (x *liquidIndex) beside(c Cell, b bodySlot) bool {
	for _, f := range faces {
		if x.slotAt(Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}) == b {
			return true
		}
	}
	return false
}
