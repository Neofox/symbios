package world

import (
	"fmt"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Liquid inputs (plan 5, R1, I34, I35) carry explicit external sources.
// Rain enters separately through the field budget.
// On each step of its liquid, before the spill pass, an input adds
// up to round_half_up(MmPerStep · columns / 4) litres to each finite body of its
// liquid, where columns counts the body's top-liquid columns inside the area.
// The sea and the spring keep their fixed levels and take nothing. The
// ledger's InputIn counts only admitted litres. Excess stays outside
// the world when a body or the cumulative input ledger is full.

// LiquidInput is one input: MmPerStep millimetres of Material over Area, per
// step of that liquid.
type LiquidInput struct {
	ID        string                      `json:"id"`
	Material  contracts.BlockMaterialSlug `json:"material"`
	Area      ColumnArea                  `json:"area"`
	MmPerStep int64                       `json:"mmPerStep"`
}

// Zero is a valid rate and coordinate. Require both explicitly on restore.
func (i *LiquidInput) UnmarshalJSON(data []byte) error {
	type wire LiquidInput
	return decodeCompleteRecord(data, (*wire)(i), "liquid input")
}

// maxLiquidInputs bounds the caller-supplied list (I34).
const maxLiquidInputs = 64

// SetLiquidInputs replaces the explicit sources with a sorted copy of in.
// Passing an empty list clears all sources.
func (s *State) SetLiquidInputs(in []LiquidInput) error {
	if err := s.checkInputValues(in); err != nil {
		return err
	}
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b LiquidInput) int { return strings.Compare(a.ID, b.ID) })
	for i := 1; i < len(out); i++ {
		if out[i-1].ID == out[i].ID {
			return fmt.Errorf("world: liquid input %s is repeated", out[i].ID)
		}
	}
	s.liquids.inputs = out
	return nil
}

// LiquidInputs is a copy of the input list, ascending by ID.
func (s *State) LiquidInputs() []LiquidInput { return slices.Clone(s.liquids.inputs) }

// Both fresh and restored inputs must satisfy the same bounds. Check
// uniqueness in ID order after sorting, or as saved on restore.
func (s *State) checkInputValues(in []LiquidInput) error {
	if len(in) > maxLiquidInputs {
		return fmt.Errorf("world: too many liquid inputs: %d", len(in))
	}
	sx, _, sz := s.volume.Size()
	for _, i := range in {
		a := i.Area
		liquid := slices.ContainsFunc(s.bundle.liquidSpecs, func(spec liquidSpec) bool { return spec.Slug == i.Material })
		switch {
		case i.ID == "":
			return fmt.Errorf("world: a liquid input has no ID")
		case !liquid:
			return fmt.Errorf("world: liquid input %s: %s is not a liquid", i.ID, i.Material)
		case a.X0 > a.X1 || a.Z0 > a.Z1:
			return fmt.Errorf("world: liquid input %s: area %+v is empty", i.ID, a)
		case a.X0 < 0 || a.Z0 < 0 || a.X1 >= sx || a.Z1 >= sz:
			return fmt.Errorf("world: liquid input %s: area %+v leaves the volume", i.ID, a)
		case i.MmPerStep < 0:
			return fmt.Errorf("world: liquid input %s: %d mm per step is negative", i.ID, i.MmPerStep)
		}
		// A single body could occupy the entire rectangle. Bound its
		// rounded offer before multiplying: (rate*columns+2)/4 <= limit.
		columns := int64(a.X1-a.X0+1) * int64(a.Z1-a.Z0+1)
		if i.MmPerStep > (4*maxLedgerLiters+1)/columns {
			return fmt.Errorf("world: liquid input %s: rate exceeds the ledger limit for its area", i.ID)
		}
	}
	return nil
}

// addInputs is phase 0 for one liquid: inputs by ID, then its finite bodies
// by ID, each getting its top columns inside the area times MmPerStep / 4
// litres, rounded half up (I35 reads whole chunk columns as one count).
func (t *liquidTick) addInputs(spec liquidSpec, run *liquidRun) {
	x := t.s.liquids.index
	for _, in := range t.s.liquids.inputs {
		if in.Material != spec.Slug || in.MmPerStep == 0 {
			continue
		}
		for _, e := range x.byID {
			b := e.slot
			if x.liquidOf(b) != spec.Material || fixedLevel(x.kindOf(b)) {
				continue
			}
			offered := (in.MmPerStep*x.topColumns(b, in.Area) + 2) / 4
			liters := x.fieldCredit(b, t.liters[b-1], min(offered, maxLedgerLiters-run.ledger.InputIn))
			t.liters[b-1] += liters
			run.ledger.InputIn += liters
		}
	}
}

// The block contract bounds a body's level and volume even in a
// sealed column. Leave excess field credits at their source until
// space opens. The slow search is only needed at the wire ceiling.
const maxBodyLevelMM = 32000

func (x *liquidIndex) fieldCredit(b bodySlot, current, offered int64) int64 {
	room := min(offered, max(0, 1<<40-current))
	if room == 0 || blocks.LevelOf(x.baseMm, x.layers(b), current+room) <= maxBodyLevelMM {
		return room
	}
	lo, hi := int64(0), room
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if blocks.LevelOf(x.baseMm, x.layers(b), current+mid) > maxBodyLevelMM {
			hi = mid
		} else {
			lo = mid
		}
	}
	return lo
}
