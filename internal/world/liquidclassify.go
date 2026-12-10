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
	if !v.Inside(c.X, c.Y, c.Z) || v.At(c.X, c.Y, c.Z) != air {
		return frontier{}
	}
	bottom := x.bottom(c.Y)
	var claim bodySlot
	for _, d := range faces {
		n := Cell{c.X + d.X, c.Y + d.Y, c.Z + d.Z}
		if !v.Inside(n.X, n.Y, n.Z) || v.At(n.X, n.Y, n.Z) != spec.Material {
			continue
		}
		b := x.slotAt(n)
		if b == 0 || bottom >= x.levelOf(b) {
			continue
		}
		if claim == 0 || x.outranks(b, claim) {
			claim = b
		}
	}
	if claim == 0 {
		return frontier{}
	}
	if s.creatureCell(c) {
		return frontier{Kind: waitCreature, Body: claim}
	}
	if c.Y > 0 {
		m := v.At(c.X, c.Y-1, c.Z)
		if m == air || (m == spec.Material && x.slotAt(Cell{c.X, c.Y - 1, c.Z}) != claim) {
			landing, target := s.trace(c, spec)
			return frontier{Kind: lip, Body: claim, Landing: landing, Target: target}
		}
	}
	// Below is solid, another liquid, the floor or the claimant's own cell.
	level := x.levelOf(claim)
	if x.kindOf(claim) == contracts.WaterBodyKindPool {
		// A finite body keeps its litres, so its level over the cells with c
		// is LevelOf; the sea and a spring keep theirs (W4).
		counts := slices.Clone(x.layers(claim))
		counts[c.Y]++
		level = blocks.LevelOf(x.baseMm, counts, x.litersOf(claim))
	}
	if level-bottom < spec.MinDepthMm {
		return frontier{Kind: waitDepth, Body: claim}
	}
	return frontier{Kind: spreads, Body: claim}
}

// trace falls from air cell c through air (a creature's cells are air) to the
// first cell that is not air. landing is the cell above it; target is its
// body when it is a cell of spec's liquid, else 0.
func (s *State) trace(c Cell, spec liquidSpec) (landing Cell, target bodySlot) {
	v := s.volume
	y := c.Y
	for y > 0 && v.At(c.X, y-1, c.Z) == air {
		y--
	}
	landing = Cell{c.X, y, c.Z}
	if y > 0 && v.At(c.X, y-1, c.Z) == spec.Material {
		target = s.liquids.index.slotAt(Cell{c.X, y - 1, c.Z})
	}
	return landing, target
}

// creatureCell reports whether c is a creature's feet cell or one of the 3
// cells above it, as occupied counts a creature's body.
func (s *State) creatureCell(c Cell) bool {
	for _, id := range s.order {
		e := s.entities[id]
		if e.Kind != contracts.EntityKindCreature || e.Creature == nil {
			continue
		}
		if feet, ok := cellAt(s.volume, e.Transform.Position); ok && feet.X == c.X && feet.Z == c.Z && c.Y >= feet.Y && c.Y <= feet.Y+3 {
			return true
		}
	}
	return false
}

// counted reports whether lip cell c counts toward body b's spill: its bottom
// lies below b's level (I15).
func (x *liquidIndex) counted(b bodySlot, c Cell) bool { return x.countsAt(c, x.levelOf(b)) }

// countsAt reports whether lip cell c counts toward the spill of a body at
// level: its bottom lies below it (I15).
func (x *liquidIndex) countsAt(c Cell, level int64) bool { return x.bottom(c.Y) < level }

// fallsOf is body b's falls (I6): the distinct (at, to) pairs over every
// contact between one of b's counted lips and a face-adjacent cell of b, where
// to is the body of the same liquid the lip's trace reaches, strictly lower
// than b (I7). They are in canonical order: by at's volume index, then by to.
func (s *State) fallsOf(b bodySlot) []contracts.WaterFall {
	return s.fallsAt(b, s.liquids.index.levelOf(b))
}

// fallsAt is fallsOf with b's lips counted at level rather than at b's level
// now. The liquid step's commit passes the step's start level, at which the
// spill counted them (I15); the target stays strictly lower than b's level
// now (I7).
func (s *State) fallsAt(b bodySlot, level int64) []contracts.WaterFall {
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
	out := make([]contracts.WaterFall, len(falls))
	for j, f := range falls {
		out[j] = contracts.WaterFall{At: posOf(x.cellAt(f.at)), To: f.to}
	}
	return out
}

// spillLevel is body b's spill level: the bottom of its lowest counted lip's
// layer plus its liquid's spill head (W3, I15). ok is false when b has no
// counted lip.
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
	return x.bottom(lowest) + spec.SpillHeadMm, true
}

// deriveLips sets every body's lips from cells, ascending volume indices
// holding every candidate frontier cell: each cell the classifier finds a lip
// joins its claimant's lips. NewState derives the start lips this way; a
// restore takes them from the checkpoint instead (M8), because a creature
// standing in a frontier cell changes the answer.
func (s *State) deriveLips(cells []int32) {
	x := s.liquids.index
	lips := make([][]int32, len(x.bodies))
	for _, spec := range s.bundle.liquidSpecs {
		for _, i := range cells {
			if f := s.classify(x.cellAt(i), spec); f.Kind == lip {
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
