package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// Fishing (ADR 0030): a creature with a rod casts its line into any water.
// Fish live in the sea and in every body that is large enough. They bite best
// around sunrise and sunset, and in rain. The world keeps no count of them:
// what limits a catch is the time it takes.

// The sun stands low between these elevations, in thousandths of a degree.
const fishSunFrom, fishSunTo = -9_000, 14_000

func (b *Bundle) rod(item c.Slug) bool {
	rule, ok := b.itemRule(item)
	return ok && rule.Rod != nil && *rule.Rod
}

func (b *Bundle) compileFishing(rules c.WorkshopRules) error {
	def, can := b.manifestDefinition(c.ActionKindFish)
	f := rules.Fishing
	rods := slices.ContainsFunc(rules.Items, func(i c.ItemRule) bool { return i.Rod != nil && *i.Rod })
	if rods && f == nil || f != nil && !can {
		return fmt.Errorf("world: a rod needs a rule for fishing, and the rule its action")
	}
	if f == nil {
		return nil
	}
	if def.Target != c.ActionTargetKindSource || int64(def.MaxDurationMillis) < f.CastMillis {
		return fmt.Errorf("world: invalid fish target or duration")
	}
	for i, catch := range f.Catches {
		if !b.knownItem(catch.ItemType) {
			return fmt.Errorf("world: a line cannot bring up the unknown item %s", catch.ItemType)
		}
		for _, other := range f.Catches[:i] {
			if other.ItemType == catch.ItemType {
				return fmt.Errorf("world: duplicate catch %s", catch.ItemType)
			}
		}
	}
	return nil
}

// surfaceOf is the water body whose surface is at this cell, under ice too,
// or zero.
func (s *State) surfaceOf(at Cell) bodySlot {
	if !s.volume.Inside(at.X, at.Y, at.Z) {
		return 0
	}
	x := s.liquids.index
	y, b := x.top(at.X, at.Z)
	if b == 0 || y != at.Y || x.levelOf(b) <= x.bottom(y) || x.liquidOf(b) != s.bundle.fields.water {
		return 0
	}
	return b
}

// castCell is the farthest open surface cell of a body that a line reaches,
// ties to the lower volume index, or nil when none is near. Under ice that is a
// hole.
func (s *State) castCell(actor *c.Entity, body c.WaterBodyID) *c.BlockPos {
	feet, ok := s.feetOf(actor)
	if !ok {
		return nil
	}
	def, _ := s.actionDefinition(c.ActionKindFish)
	spec := s.volume.Spec()
	r := int(def.RangeMeters/spec.BlockMeters) + 1
	var best *c.BlockPos
	far, index := -1.0, 0
	for z := max(feet.Z-r, 0); z <= min(feet.Z+r, s.liquids.index.sz-1); z++ {
		for x := max(feet.X-r, 0); x <= min(feet.X+r, s.liquids.index.sx-1); x++ {
			y, _ := s.liquids.index.top(x, z)
			at := Cell{x, y, z}
			if b := s.surfaceOf(at); b == 0 || s.liquids.index.idOf(b) != body || !s.openWater(body, at) {
				continue
			}
			p, i := posOf(at), s.volumeIndex(at)
			d := dist2(actor.Transform.Position, blockCentreOf(spec, p))
			if (d > far || d == far && i < index) && s.reachesBlock(actor, c.ActionKindFish, p) && s.seesCell(actor, at) {
				best, far, index = &p, d, i
			}
		}
	}
	return best
}

// projectCasts tells a creature with a rod where its line could land.
func (s *State) projectCasts(actor *c.Entity, visible []c.ObservedWater) {
	if actor.Inventory == nil || !slices.ContainsFunc(actor.Inventory.Items, func(i c.ItemStack) bool { return s.bundle.rod(i.ItemType) }) {
		return
	}
	for i := range visible {
		visible[i].Cast = s.castCell(actor, visible[i].BodyID)
	}
}

func (s *State) checkCast(actor *c.Entity, p *c.FishParams) c.ActionReasonCode {
	b := s.surfaceOf(cellOf(p.Source.Cell))
	switch {
	case itemCount(actor.Inventory, p.ItemType) == 0:
		return c.ActionReasonCodeInsufficientResources
	case !s.bundle.rod(p.ItemType):
		return c.ActionReasonCodeNotARod
	case b == 0 || s.liquids.index.idOf(b) != p.Source.BodyID || !s.seesCell(actor, cellOf(p.Source.Cell)):
		return c.ActionReasonCodeUnknownTarget
	case !s.openWater(p.Source.BodyID, cellOf(p.Source.Cell)):
		return c.ActionReasonCodeFrozen
	case !s.reachesBlock(actor, c.ActionKindFish, p.Source.Cell):
		return c.ActionReasonCodeTargetOutOfRange
	}
	return ""
}

func admitFish(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	if why := s.checkCast(actor, cmd.Action.FishParams); why != "" {
		return 0, why
	}
	return s.bundle.manifest.Workshop.Fishing.CastMillis, ""
}

func fishTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	return new(blockCentreOf(s.volume.Spec(), cmd.Action.FishParams.Source.Cell))
}

// bitePermille is how likely a cast into a body brings something up now.
func (s *State) bitePermille(slot bodySlot, at Cell) int {
	f, x := s.bundle.manifest.Workshop.Fishing, s.liquids.index
	if x.kindOf(slot) != c.WaterBodyKindSea && x.litersOf(slot) < f.MinLiters {
		return 0
	}
	bite := int(f.BitePermille)
	if sun := s.CelestialAt(s.Tick).SunElevationMilliDegrees; sun >= fishSunFrom && sun <= fishSunTo {
		bite *= 2
	}
	if s.rainsAt(at) {
		bite += bite / 2
	}
	return bite
}

// rainsAt reports whether rain or snow falls on the region around a cell.
func (s *State) rainsAt(at Cell) bool {
	i := slices.Index(weatherRegions[:], s.weatherRegionAt(at.X, at.Z))
	return s.weather.Regions[i].rainMmPerHour() > 0
}

func completeFish(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	p := cmd.Action.FishParams
	if why := s.checkCast(actor, p); why != "" {
		return why
	}
	at := cellOf(p.Source.Cell)
	fished := c.FishedEvent{BodyID: p.Source.BodyID, Cell: p.Source.Cell}
	var changes []c.InventoryChangedEvent
	// Water without fish asks chance nothing.
	if bite := s.bitePermille(s.surfaceOf(at), at); bite > 0 && s.Rand.IntN(1000) < bite {
		item := s.hooked()
		items, changed, why := s.planTransfer(actor, nil, []c.ItemStack{{ItemType: item, Quantity: 1}})
		if why != "" {
			return why
		}
		s.commitInventory(actor, items)
		fished.ItemType, changes = &item, changed
	}
	correlation := c.CorrelationID(cmd.CommandID)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{actor.ID}, CorrelationID: &correlation,
		Payload: c.WorldEventPayload{FishedEvent: &fished}})
	s.emitInventory(out, cmd, changes)
	return ""
}

// hooked draws what hangs on the line.
func (s *State) hooked() c.Slug {
	catches, all := s.bundle.manifest.Workshop.Fishing.Catches, 0
	for _, catch := range catches {
		all += int(catch.Weight)
	}
	n := s.Rand.IntN(all)
	for _, catch := range catches {
		if n -= int(catch.Weight); n < 0 {
			return catch.ItemType
		}
	}
	panic("world: a catch beyond all weights")
}
