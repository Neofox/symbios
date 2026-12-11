package world

import (
	"fmt"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Liquid inputs (plan 5, R1, I34, I35) carry regional rain and other explicit
// sources. On each step of its liquid, before the spill pass, an input adds
// round_half_up(MmPerStep · columns / 4) litres to every finite body of its
// liquid, where columns counts the body's top-liquid columns inside the area.
// The sea and the spring keep their fixed levels and take nothing. The
// ledger's InputIn counts the litres, and the existing rules then raise,
// spill or spread them.

// LiquidInput is one input: MmPerStep millimetres of Material over Area, per
// step of that liquid.
type LiquidInput struct {
	ID        string                      `json:"id"`
	Material  contracts.BlockMaterialSlug `json:"material"`
	Area      ColumnArea                  `json:"area"`
	MmPerStep int64                       `json:"mmPerStep"`
}

// maxLiquidInputs bounds the caller-supplied list (I34).
const maxLiquidInputs = 64

// SetLiquidInputs replaces the caller-supplied inputs (up to 64), keeping
// any current regional rain pulses. Passing LiquidInputs() back is valid;
// changing a weather-owned pulse or introducing its ID is refused.
func (s *State) SetLiquidInputs(in []LiquidInput) error {
	if err := s.checkInputs(in); err != nil {
		return err
	}
	out := make([]LiquidInput, 0, len(in))
	for _, input := range in {
		if !s.isRainInput(input) {
			out = append(out, input)
		} else if !slices.Contains(s.liquids.inputs, input) {
			return fmt.Errorf("world: liquid input %s belongs to the rain system", input.ID)
		}
	}
	for _, input := range s.liquids.inputs {
		if s.isRainInput(input) {
			out = append(out, input)
		}
	}
	s.installLiquidInputs(out)
	return nil
}

// installLiquidInputs takes ownership of the assembled inputs.
func (s *State) installLiquidInputs(out []LiquidInput) {
	if len(out) == 0 {
		out = nil
	}
	slices.SortFunc(out, func(a, b LiquidInput) int { return strings.Compare(a.ID, b.ID) })
	s.liquids.inputs = out
}

// LiquidInputs is a copy of the input list, ascending by ID.
func (s *State) LiquidInputs() []LiquidInput { return slices.Clone(s.liquids.inputs) }

// checkInputs applies SetLiquidInputs's refusals to a list in any order.
func (s *State) checkInputs(in []LiquidInput) error {
	if len(in) > maxLiquidInputs+len(rainInputIDs) {
		return fmt.Errorf("world: too many liquid inputs: %d", len(in))
	}
	sx, _, sz := s.volume.Size()
	ids := make([]string, 0, len(in))
	external := 0
	for _, i := range in {
		if region := s.rainInputRegion(i.ID); region >= 0 {
			if err := s.checkRainInput(i, region); err != nil {
				return err
			}
		} else {
			external++
		}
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
		ids = append(ids, i.ID)
	}
	if external > maxLiquidInputs {
		return fmt.Errorf("world: %d external liquid inputs, at most %d", external, maxLiquidInputs)
	}
	slices.Sort(ids)
	for k := 1; k < len(ids); k++ {
		if ids[k] == ids[k-1] {
			return fmt.Errorf("world: liquid input %s is repeated", ids[k])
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
			liters := (in.MmPerStep*x.topColumns(b, in.Area) + 2) / 4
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
