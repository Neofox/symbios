package world

import (
	"cmp"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// setSlot makes cell c a cell of body b, or of none when b is 0, and keeps
// the body rows, the chunks and the top columns in step. The caller writes
// the volume; the body list's fields are not touched.
func (x *liquidIndex) setSlot(c Cell, b bodySlot) {
	old := x.slotAt(c)
	if old == b || !x.inside(c) {
		return
	}
	x.spillRevision++ // merges and splits can relabel an unchanged material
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
	if body.level != level {
		x.spillRevision++
	}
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
	body := x.ownedBody(b)
	body.lips = slices.Clone(lips)
	body.spill = nil
}

// addLip makes cell i one of body b's lips.
func (x *liquidIndex) addLip(b bodySlot, i int32) {
	lips := x.lips(b)
	if j, found := slices.BinarySearch(lips, i); !found {
		x.setLips(b, slices.Insert(slices.Clone(lips), j, i))
	}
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
