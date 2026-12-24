package world

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
)

// Holes in the ice (ADR 0033). Closed ice keeps everybody from the water under
// it. A creature that carries something hard breaks one cell open, and can
// drink, draw water and fish there. In the cold a hole freezes over after a
// while; when the pool thaws, its holes are gone with the ice.
const (
	iceHoleMillis  = 3 * 3_600_000 // how long the cold needs to close one
	iceHardness    = 4             // what breaks it is at least as hard
	iceBreakMillis = 48_000        // divided by how hard it is
	mostIceHoles   = 64            // in one body
)

// iceHole is one open cell. The liquid state keeps them ascending by body,
// then by volume cell.
type iceHole struct {
	Body   c.WaterBodyID `json:"body"`
	At     c.BlockPos    `json:"at"`
	Closes c.Tick        `json:"closes"`
}

func (h *iceHole) UnmarshalJSON(data []byte) error {
	type wire iceHole
	return decodeCompleteRecord(data, (*wire)(h), "ice hole")
}

func (s *State) compareHoles(a, b iceHole) int {
	return cmp.Or(cmp.Compare(a.Body, b.Body), cmp.Compare(s.volumeIndex(cellOf(a.At)), s.volumeIndex(cellOf(b.At))))
}

// holeAt reports whether a cell is a hole in the ice.
func (s *State) holeAt(at Cell) bool {
	return slices.ContainsFunc(s.liquids.Holes, func(h iceHole) bool { return cellOf(h.At) == at })
}

// holesOf is the published holes member of a body.
func (s *State) holesOf(id c.WaterBodyID) []c.BlockPos {
	var out []c.BlockPos
	for _, h := range s.liquids.Holes {
		if h.Body == id {
			out = append(out, h.At)
		}
	}
	return out
}

// openWater reports whether nothing keeps one from the water at a surface cell.
func (s *State) openWater(id c.WaterBodyID, at Cell) bool {
	return !s.bodyFrozen(id) || s.holeAt(at)
}

// nearestHole is the nearest hole in a body's ice that a creature sees, ties to
// the lower volume index.
func (s *State) nearestHole(actor *c.Entity, id c.WaterBodyID) *c.BlockPos {
	var best *c.BlockPos
	near := 0.0
	for _, h := range s.liquids.Holes {
		if h.Body != id || !s.seesCell(actor, cellOf(h.At)) {
			continue
		}
		if d := dist2(actor.Transform.Position, blockCentreOf(s.volume.Spec(), h.At)); best == nil || d < near {
			best, near = new(h.At), d
		}
	}
	return best
}

// stepHoles closes the holes that have frozen over and drops those that have
// lost their ice or their surface. It returns the bodies whose holes changed,
// ascending.
func (s *State) stepHoles() []c.WaterBodyID {
	if len(s.liquids.Holes) == 0 {
		return nil
	}
	x, w := s.liquids.index, s.bundle.manifest.Climate.Winter
	var next []iceHole
	var changed []c.WaterBodyID
	for _, h := range s.liquids.Holes {
		at, was := cellOf(h.At), h.Body
		b := s.surfaceOf(at)
		if b != 0 {
			h.Body = x.idOf(b) // a pool that split or merged passes its holes on
		}
		cold := s.regionAir(at) <= w.IceFreezeAtOrBelowDeciC
		if b == 0 || !s.bodyFrozen(h.Body) || s.Tick >= h.Closes && cold {
			changed = append(changed, was)
			continue
		}
		if h.Body != was {
			changed = append(changed, was, h.Body)
		}
		next = append(next, h)
	}
	slices.SortFunc(next, s.compareHoles)
	s.liquids.Holes = next
	slices.Sort(changed)
	return slices.Compact(changed)
}

// checkHoles refuses holes that a checkpoint could not have saved.
func (s *State) checkHoles(holes []iceHole) error {
	n := map[c.WaterBodyID]int{}
	for i, h := range holes {
		if at := cellOf(h.At); !s.bodyFrozen(h.Body) || !s.volume.Inside(at.X, at.Y, at.Z) || h.Closes <= 0 || i > 0 && s.compareHoles(holes[i-1], h) >= 0 {
			return fmt.Errorf("world: checkpoint hole in %s is out of order or in no ice", h.Body)
		}
		if n[h.Body]++; n[h.Body] > mostIceHoles {
			return fmt.Errorf("world: checkpoint has too many holes in %s", h.Body)
		}
	}
	for _, body := range s.volume.Water() {
		var want []c.BlockPos
		for _, h := range holes {
			if h.Body == body.ID {
				want = append(want, h.At)
			}
		}
		if !slices.Equal(body.Holes, want) {
			return fmt.Errorf("world: checkpoint holes of %s disagree with its body", body.ID)
		}
	}
	return nil
}

// iceMillis is how long an item takes to break ice, or zero if it cannot.
func (b *Bundle) iceMillis(item c.Slug) int64 {
	rule, ok := b.itemRule(item)
	if !ok || rule.Hardness < iceHardness || !strings.HasPrefix(string(item), "tool.") && !strings.HasPrefix(string(item), "block.") {
		return 0
	}
	return iceBreakMillis / rule.Hardness
}

func (s *State) checkBreakIce(actor *c.Entity, p *c.BreakIceParams) c.ActionReasonCode {
	at := cellOf(p.Source.Cell)
	b := s.surfaceOf(at)
	switch {
	case itemCount(actor.Inventory, p.ItemType) == 0:
		return c.ActionReasonCodeInsufficientResources
	case s.bundle.iceMillis(p.ItemType) == 0:
		return c.ActionReasonCodeTooSoft
	case b == 0 || s.liquids.index.idOf(b) != p.Source.BodyID || !s.seesCell(actor, at):
		return c.ActionReasonCodeUnknownTarget
	case s.openWater(p.Source.BodyID, at) || len(s.holesOf(p.Source.BodyID)) >= mostIceHoles:
		return c.ActionReasonCodePreconditionFailed
	case !s.reachesBlock(actor, c.ActionKindBreakIce, p.Source.Cell):
		return c.ActionReasonCodeTargetOutOfRange
	}
	// Nobody takes the ice from under a pair of feet.
	over := blockBox{min: Cell{at.X, at.Y + 1, at.Z}, max: Cell{at.X, at.Y + 1, at.Z}}
	for _, id := range s.order {
		if body, ok := s.bodyOf(s.entities[id]); ok && body.intersects(over) {
			return c.ActionReasonCodeInUse
		}
	}
	return ""
}

// canBreakIce reports whether it carries something for the nearest ice that it
// reaches.
func (s *State) canBreakIce(actor *c.Entity, visible []c.ObservedWater) bool {
	return actor.Inventory != nil && slices.ContainsFunc(actor.Inventory.Items, func(i c.ItemStack) bool {
		return s.bundle.iceMillis(i.ItemType) > 0 && slices.ContainsFunc(visible, func(w c.ObservedWater) bool {
			return w.Frozen != nil && s.checkBreakIce(actor, &c.BreakIceParams{ItemType: i.ItemType, Source: c.WaterSource{BodyID: w.BodyID, Cell: w.Nearest}}) == ""
		})
	})
}

func admitBreakIce(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	if why := s.checkBreakIce(actor, cmd.Action.BreakIceParams); why != "" {
		return 0, why
	}
	return s.bundle.iceMillis(cmd.Action.BreakIceParams.ItemType), ""
}

func breakIceTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	return new(blockCentreOf(s.volume.Spec(), cmd.Action.BreakIceParams.Source.Cell))
}

func completeBreakIce(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	p := cmd.Action.BreakIceParams
	if why := s.checkBreakIce(actor, p); why != "" {
		return why
	}
	h := iceHole{Body: p.Source.BodyID, At: p.Source.Cell, Closes: s.Tick + s.ticksFor(iceHoleMillis)}
	s.liquids.Holes = append(slices.Clone(s.liquids.Holes), h)
	slices.SortFunc(s.liquids.Holes, s.compareHoles)
	s.setWater(s.volume.Water())
	s.refreshPages(s.refreshIce())
	emitBlocksChanged(out, cmd, s.iceChanged([]c.WaterBodyID{p.Source.BodyID}))
	return ""
}
