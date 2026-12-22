package world

import (
	"cmp"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// The at-rest classifier: the air rows of the dirty-cell rule (plan 5, W3),
// read-only. It decides whether an air cell is frontier of a body of one
// liquid, and if so whether that body's liquid spreads into it, falls over it
// as a lip, or waits. The pass (Task 6) acts on its answer; the liquid rows
// of the rule, drain and queue, are the pass's own. Every depth and head
// comes from the liquidSpec (L3), and a cell of another liquid counts as
// solid (L2). classify reads only the cell, its 6 face-neighbours and the
// column under it: it never scans a body.

type frontierKind uint8

const (
	// notFrontier: c is not air, or no face-neighbour is a cell of a body of
	// the liquid whose level lies above c's bottom.
	notFrontier frontierKind = iota
	// spreads: the claimant's liquid may fill c, which keeps at least the
	// liquid's minimum depth in its layer (W2).
	spreads
	// lip: the cell under c is air or another body's cell of the liquid; the
	// claimant's liquid falls over c (W3, I6–I8).
	lip
	// waitCreature: c is a creature's feet cell or one of the 3 above it.
	waitCreature
	// waitDepth: filling c would leave less than the minimum depth in its
	// layer.
	waitDepth
)

// frontier is classify's answer for one cell.
type frontier struct {
	Kind frontierKind
	// Body is the claimant: of the bodies beside the cell whose level lies
	// above its bottom, the highest level, then the smallest ID (W5).
	Body bodySlot
	// Landing, for a lip, is the lowest air cell of the column under it, where
	// a pour would land: the cell above the first cell that is not air. It is
	// the lip itself when the cell under it holds another body's liquid.
	Landing Cell
	// Target, for a lip, is the body whose cell the trace reaches, of the same
	// liquid, or 0 when it reaches solid, another liquid or the volume's floor.
	Target bodySlot
}

// classify is cell c's row in the dirty-cell rule for liquid spec.
func (s *State) classify(c Cell, spec liquidSpec) frontier {
	v, x := s.volume, s.liquids.index
	if !v.Inside(c.X, c.Y, c.Z) || s.at(c) != air {
		return frontier{}
	}
	bottom := x.bottom(c.Y)
	claim := s.claimant(c, spec.Material)
	if claim == 0 {
		return frontier{}
	}
	if s.creatureCell(c) {
		return frontier{Kind: waitCreature, Body: claim}
	}
	if c.Y > 0 {
		m := s.at(Cell{c.X, c.Y - 1, c.Z})
		if m == air || (m == spec.Material && x.slotAt(Cell{c.X, c.Y - 1, c.Z}) != claim) {
			landing, target := s.trace(c, spec)
			return frontier{Kind: lip, Body: claim, Landing: landing, Target: target}
		}
	}
	// Below is solid, another liquid, the floor or the claimant's own cell.
	level := x.levelOf(claim)
	if !fixedLevel(x.kindOf(claim)) {
		// A finite body keeps its litres, so its level over the cells with c
		// is LevelOf; the sea and a spring keep theirs (W4).
		level = levelWith(x.baseMm, x.layers(claim), c.Y, x.litersOf(claim))
	}
	if level-bottom < spec.MinDepthMm {
		return frontier{Kind: waitDepth, Body: claim}
	}
	return frontier{Kind: spreads, Body: claim}
}

// claimant is the body that owns an air cell's frontier work. Both
// scheduling and classify use the same level and ID tie-break.
func (s *State) claimant(c Cell, material uint16) bodySlot {
	x := s.liquids.index
	bottom := x.bottom(c.Y)
	var claim bodySlot
	for _, d := range faces {
		n := Cell{c.X + d.X, c.Y + d.Y, c.Z + d.Z}
		if !x.inside(n) || s.at(n) != material {
			continue
		}
		b := x.slotAt(n)
		if b != 0 && bottom < x.levelOf(b) && (claim == 0 || x.outranks(b, claim)) {
			claim = b
		}
	}
	return claim
}

// trace falls from air cell c through air (a creature's cells are air) to the
// first cell that is not air. landing is the cell above it; target is its
// body when it is a cell of spec's liquid, else 0.
func (s *State) trace(c Cell, spec liquidSpec) (landing Cell, target bodySlot) {
	y := c.Y
	for y > 0 && s.at(Cell{c.X, y - 1, c.Z}) == air {
		y--
	}
	landing = Cell{c.X, y, c.Z}
	if y > 0 && s.at(Cell{c.X, y - 1, c.Z}) == spec.Material {
		target = s.liquids.index.slotAt(Cell{c.X, y - 1, c.Z})
	}
	return landing, target
}

// at is cell c's material, which must lie inside the volume. A liquid step
// that counts its reads notes the cell (liquidCost).
func (s *State) at(c Cell) uint16 {
	if r := s.liquids.reads; r != nil {
		r.cells = append(r.cells, s.liquids.index.index(c))
	}
	return s.volume.At(c.X, c.Y, c.Z)
}

// levelWith is blocks.LevelOf over counts with one more cell in layer y,
// without copying counts (Task 3 review, Minor 7). counts may end below y.
func levelWith(baseMm int64, counts []int32, y int, liters int64) int64 {
	n := func(l int) int64 {
		k := int64(0)
		if l < len(counts) {
			k = int64(counts[l])
		}
		if l == y {
			k++
		}
		return k
	}
	top := y
	for l := len(counts) - 1; l > top; l-- {
		if counts[l] > 0 {
			top = l
			break
		}
	}
	below := int64(0)
	for l := 0; l <= top; l++ {
		k := n(l)
		if k <= 0 {
			continue
		}
		if liters <= below+blocks.BlockLiters*k || l == top {
			return baseMm + blocks.LayerMm*int64(l) + blocks.FloorDiv(8*(liters-below)+k, 2*k)
		}
		below += blocks.BlockLiters * k
	}
	return baseMm
}

// creatureCell reports whether c is one of a creature's body cells (bodyOf),
// as occupied counts them. A liquid step builds the creatures' feet once
// (liquidState.feet); otherwise they are read here.
func (s *State) creatureCell(c Cell) bool {
	feet := s.liquids.feet
	if feet == nil {
		feet = s.creatureFeet()
	}
	return occupiedByCreature(feet, c)
}

func occupiedByCreature(feet []Cell, c Cell) bool {
	j, _ := slices.BinarySearchFunc(feet, c, compareColumn)
	for ; j < len(feet) && compareColumn(feet[j], c) == 0; j++ {
		if inBody(feet[j], c, 3) {
			return true
		}
	}
	return false
}

// creatureFeet lists the base of every creature's four-layer body (bodyOf),
// ascending by column (x, then z), then by y. A creature stopped between
// layers on a ladder spans five layers and is listed as the two bodies that
// cover them. It is never nil.
func (s *State) creatureFeet() []Cell {
	feet := make([]Cell, 0, len(s.order))
	for _, id := range s.order {
		if body, ok := s.bodyOf(s.entities[id]); ok {
			feet = append(feet, body.min)
			if body.max.Y-body.min.Y > 3 {
				// Five layers between rungs: two overlapping bodies cover them.
				feet = append(feet, Cell{body.min.X, body.min.Y + 1, body.min.Z})
			}
		}
	}
	slices.SortFunc(feet, func(a, b Cell) int { return cmp.Or(compareColumn(a, b), cmp.Compare(a.Y, b.Y)) })
	return feet
}

func compareColumn(a, b Cell) int { return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Z, b.Z)) }

// feetOf is creature e's feet cell, the one Navigation.CellAt gives. ok is
// false for any other entity, and for a creature outside the volume.
func (s *State) feetOf(e *contracts.Entity) (Cell, bool) {
	if e.Kind != contracts.EntityKindCreature || e.Creature == nil {
		return Cell{}, false
	}
	return cellAt(s.volume, e.Transform.Position)
}

// bodyOf is creature e's body cells as a one-column box: its feet cell and
// the three above. A creature stopped between layers on a ladder also
// crosses the layer under its feet cell or the one over its head, so its
// body runs from floor(Y) to ceil(Y)+3 in layers. Every check that keeps
// blocks, objects, plants or liquid out of a creature reads this box. ok is
// false as for feetOf.
func (s *State) bodyOf(e *contracts.Entity) (blockBox, bool) {
	feet, ok := s.feetOf(e)
	if !ok {
		return blockBox{}, false
	}
	body := blockBox{min: feet, max: Cell{feet.X, feet.Y + 3, feet.Z}}
	spec := s.volume.Spec()
	// Off a ladder Y is always its feet cell's base, as the walker snaps it.
	switch base := blockCoordinate(spec.Origin.Y, float64(feet.Y), spec.BlockMeters); {
	case e.Transform.Position.Y < base:
		body.min.Y--
	case e.Transform.Position.Y > base:
		body.max.Y++
	}
	return body, true
}

// inBody reports whether c is a creature's body cell: its feet cell or one of
// the above cells over it.
func inBody(feet, c Cell, above int) bool {
	return feet.X == c.X && feet.Z == c.Z && c.Y >= feet.Y && c.Y <= feet.Y+above
}

// maxFalls is the schema's bound on a body's falls (falls.maxItems): a body
// with more would make its checkpoint unrestorable and its stream message
// invalid.
const maxFalls = 256

// counted reports whether lip cell c counts toward body b's spill: its bottom
// lies below b's level (I15).
func (x *liquidIndex) counted(b bodySlot, c Cell) bool { return x.countsAt(c, x.levelOf(b)) }

// countsAt reports whether lip cell c counts toward the spill of a body at
// level: its bottom lies below it (I15).
func (x *liquidIndex) countsAt(c Cell, level int64) bool { return x.bottom(c.Y) < level }

// fallsOf is body b's falls (I6): the distinct (at, to) pairs over every
// contact between one of b's counted lips and a face-adjacent cell of b, where
// to is the body of the same liquid the lip's trace reaches, strictly lower
// than b (I7). They are in canonical order: by at's volume index, then by to,
// and only the first maxFalls are kept: a lip beside none of them counts
// toward the first fall (planSpill), as a lip beside no fall's at does (W3).
func (s *State) fallsOf(b bodySlot) []contracts.WaterFall {
	return s.fallsAt(b, s.liquids.index.levelOf(b))
}

// fallsAt is fallsOf with b's lips counted at level rather than at b's level
// now. The liquid step's commit passes the step's start level, at which the
// spill counted them (I15); the target stays strictly lower than b's level
// now (I7).
func (s *State) fallsAt(b bodySlot, level int64) []contracts.WaterFall {
	if p := s.cachedPlan(b, level); p != nil {
		return p.falls
	}
	x := s.liquids.index
	spec, _ := s.bundle.specOf(x.liquidOf(b))
	type fall struct {
		at int32
		to contracts.WaterBodyID
	}
	var falls []fall
	for _, i := range x.lips(b) {
		c := x.cellAt(i)
		if !x.countsAt(c, level) {
			continue
		}
		_, d := s.trace(c, spec)
		if d == 0 || d == b || x.levelOf(d) >= x.levelOf(b) {
			continue
		}
		for _, f := range faces {
			if n := (Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}); x.slotAt(n) == b {
				falls = append(falls, fall{x.index(n), x.idOf(d)})
			}
		}
	}
	slices.SortFunc(falls, func(a, b fall) int {
		return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.to, b.to))
	})
	falls = slices.Compact(falls)
	falls = falls[:min(len(falls), maxFalls)]
	out := make([]contracts.WaterFall, len(falls))
	for j, f := range falls {
		out[j] = contracts.WaterFall{At: posOf(x.cellAt(f.at)), To: f.to}
	}
	return out
}

// spillLevel is body b's spill level: the bottom of its lowest counted lip's
// layer plus its spill head (W3, I15; none for a land sheet, law 10). ok is
// false when b has no counted lip.
func (s *State) spillLevel(b bodySlot) (int64, bool) {
	x := s.liquids.index
	lowest := -1
	for _, i := range x.lips(b) {
		if c := x.cellAt(i); x.counted(b, c) && (lowest < 0 || c.Y < lowest) {
			lowest = c.Y
		}
	}
	if lowest < 0 {
		return 0, false
	}
	spec, _ := s.bundle.specOf(x.liquidOf(b))
	return x.bottom(lowest) + s.spillHead(b, spec.SpillHeadMm), true
}

// deriveLips sets every body's lips from cells, ascending volume indices
// holding every candidate frontier cell: each cell the classifier finds a lip
// joins its claimant's lips. Queue affordable spreads for the first budgeted
// step. Keep shallow and occupied cells waiting so an
// inflow or a departing creature can free them without a block edit. A
// restore takes them from the checkpoint instead (M8), because a creature
// standing in a frontier cell changes the answer.
func (s *State) deriveLips(cells []int32) {
	x := s.liquids.index
	if s.liquids.feet == nil {
		s.liquids.feet = s.creatureFeet()
		defer func() { s.liquids.feet = nil }()
	}
	lips := make([][]int32, len(x.bodies))
	for k, spec := range s.bundle.liquidSpecs {
		run := &s.liquids.runs[k]
		for _, i := range cells {
			switch f := s.classify(x.cellAt(i), spec); f.Kind {
			case spreads:
				run.dirty = append(run.dirty, i)
			case waitDepth:
				run.wait(i, reasonDepth)
			case waitCreature:
				run.wait(i, reasonCreature)
			case lip:
				lips[f.Body-1] = append(lips[f.Body-1], i)
			}
		}
	}
	for k, body := range x.bodies {
		if body != nil {
			x.setLips(bodySlot(k+1), lips[k])
		}
	}
}

func posOf(c Cell) contracts.BlockPos {
	return contracts.BlockPos{X: int64(c.X), Y: int64(c.Y), Z: int64(c.Z)}
}
