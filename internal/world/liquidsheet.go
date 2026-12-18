package world

import "symbios/internal/blocks"

// Land sheets (liquids law 10, W2.2). A body's spill level is its lowest
// counted lip's layer bottom plus a spill head. The head is its liquid's
// spillHeadMm, except for a land sheet, which has none: water rain or a pour
// has spread on the ground runs off its lip whole instead of standing at
// the head. On the island the head equals the minimum depth, so a sheet at
// a terrace's edge could never pour, and stood until it evaporated.
//
// A land sheet is a finite body whose cells all lie in one layer, every one
// of them air at the opening. Every other body keeps the head: the sea and
// springs, pools and streams that were water at the opening, a part split
// off one or refilled in its bed (its cells held water at the opening), a
// body more than one layer deep, and water in cells dug out of the ground.
// One such cell keeps the whole body at the head.
//
// The class is derived from the body's cells and the opening wherever a
// spill level is read, so it needs no state. A frozen sheet pours too: its
// water flows beneath the ice (law 9).

// spillHead is body b's spill head: none for a land sheet, else head, its
// liquid's spillHeadMm.
func (s *State) spillHead(b bodySlot, head int64) int64 {
	if s.landSheet(b) {
		return 0
	}
	return head
}

// landSheet reports whether body b is a land sheet. A body of one layer
// reads only that layer of its chunks.
func (s *State) landSheet(b bodySlot) bool {
	x := s.liquids.index
	if fixedLevel(x.kindOf(b)) {
		return false
	}
	y := -1
	for i, n := range x.layers(b) {
		if n == 0 {
			continue
		}
		if y >= 0 {
			return false
		}
		y = i
	}
	if y < 0 {
		return false
	}
	opening, ly := s.bundle.start, y%blocks.ChunkSize
	for _, lc := range x.chunksOf(b) {
		i := int(lc.Chunk)
		ch := x.chunks[i]
		if ch == nil {
			continue
		}
		cx, cz := i%x.nx*blocks.ChunkSize, i/x.nx%x.nz*blocks.ChunkSize
		for lz := range blocks.ChunkSize {
			for lx := range blocks.ChunkSize {
				if ch.slots[blocks.CellIndex(lx, ly, lz)] == b && opening.At(cx+lx, y, cz+lz) != air {
					return false
				}
			}
		}
	}
	return true
}
