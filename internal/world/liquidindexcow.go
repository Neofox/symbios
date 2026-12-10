package world

import (
	"slices"
)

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
