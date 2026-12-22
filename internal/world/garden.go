package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

const gardenMillis = 2000

// Only immutable bindings belong in the cursor check. The command pins
// the base cell or support. A named plant's support is fixed by its founder.
func (b *Bundle) gardenBinding(a c.ActionParams) bool {
	if p := a.PlantParams; p != nil {
		item, ok := b.itemRule(p.ItemType)
		at := cellOf(p.Cell)
		return ok && item.SeedSpecies != nil && at.Y > 0 && b.start.Inside(at.X, at.Y, at.Z)
	}
	w := a.WaterParams
	if _, ok := b.itemRule(waterItem); !ok || w == nil || (w.Cell == nil) == (w.TargetEntityID == nil) {
		return false
	}
	if w.Cell != nil {
		def, _ := b.manifestDefinition(c.ActionKindWater)
		at := cellOf(*w.Cell)
		return def.Target == c.ActionTargetKindEntityOrCell && b.start.Inside(at.X, at.Y, at.Z)
	}
	return b.founders[c.PlantKey(*w.TargetEntityID)] != nil
}

func (s *State) checkGardenCell(actor *c.Entity, kind c.ActionKind, pos c.BlockPos) c.ActionReasonCode {
	at := cellOf(pos)
	if !s.volume.Inside(at.X, at.Y, at.Z) || kind == c.ActionKindPlant && at.Y == 0 {
		return c.ActionReasonCodeOutOfBounds
	}
	if !s.reachesBlock(actor, kind, pos) {
		return c.ActionReasonCodeTargetOutOfRange
	}
	if !s.seesCell(actor, at) {
		return c.ActionReasonCodeUnknownTarget
	}
	// An exposed side doesn't reveal the bed above it.
	if kind == c.ActionKindWater && !s.sightRay(s.eyePosition(actor.Transform.Position), at, Cell{Y: 1}) {
		return c.ActionReasonCodeUnknownTarget
	}
	return ""
}

func (s *State) checkPlant(actor *c.Entity, p c.PlantParams) c.ActionReasonCode {
	if why := s.checkGardenCell(actor, c.ActionKindPlant, p.Cell); why != "" {
		return why
	}
	support := p.Cell
	support.Y--
	if !s.sightRay(s.eyePosition(actor.Transform.Position), cellOf(support), Cell{Y: 1}) {
		return c.ActionReasonCodeUnknownTarget
	}
	if itemCount(actor.Inventory, p.ItemType) == 0 {
		return c.ActionReasonCodeInsufficientResources
	}
	if _, ok := s.sowingLot(p.ItemType, support); !ok {
		return c.ActionReasonCodePreconditionFailed
	}
	return ""
}

// The first visible target check also enforces the observation cap. A
// missing, concealed or ineligible owner does not identify a private bed.
func (s *State) checkWater(actor *c.Entity, w c.WaterParams, visible []c.ObservedEntity) (c.BlockPos, c.ActionReasonCode) {
	var bed c.BlockPos
	if w.TargetEntityID != nil {
		id := *w.TargetEntityID
		if !slices.ContainsFunc(visible, func(e c.ObservedEntity) bool {
			return e.EntityID == id && e.Kind == c.EntityKindFlora && slices.Contains(e.Affordances, c.ActionKindWater)
		}) {
			return bed, c.ActionReasonCodeUnknownTarget
		}
		p, ok := s.plant(c.PlantKey(id))
		if !ok || p.Stage == c.GrowthStageWithered {
			return bed, c.ActionReasonCodeUnknownTarget
		}
		bed = p.Support
	} else if w.Cell != nil {
		bed = *w.Cell
	}
	if why := s.checkGardenCell(actor, c.ActionKindWater, bed); why != "" {
		return bed, why
	}
	if !s.bundle.gardenBinding(c.ActionParams{WaterParams: &w}) {
		return bed, c.ActionReasonCodeInvalidParams
	}
	if _, ml := s.irrigationRoom(cellOf(bed)); ml <= 0 {
		return bed, c.ActionReasonCodePreconditionFailed
	}
	return bed, ""
}

func (s *State) planGarden(actor *c.Entity, a c.ActionParams) (c.BlockPos, []c.ItemStack, []c.InventoryChangedEvent, c.ActionReasonCode) {
	var bed c.BlockPos
	item := waterItem
	if p := a.PlantParams; p != nil {
		if why := s.checkPlant(actor, *p); why != "" {
			return bed, nil, nil, why
		}
		item, bed = p.ItemType, p.Cell
		bed.Y--
	} else {
		var visible []c.ObservedEntity
		if a.WaterParams.TargetEntityID != nil {
			visible = s.visibleEntities(*actor)
		}
		var why c.ActionReasonCode
		if bed, why = s.checkWater(actor, *a.WaterParams, visible); why != "" {
			return bed, nil, nil, why
		}
	}
	items, changes, why := s.planDebitOne(actor, item)
	return bed, items, changes, why
}

func admitGarden(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	if _, _, _, why := s.planGarden(actor, cmd.Action); why != "" {
		return 0, why
	}
	return gardenMillis, ""
}

func completeGarden(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	bed, items, changes, why := s.planGarden(actor, cmd.Action)
	if why != "" {
		return why
	}
	if p := cmd.Action.PlantParams; p != nil {
		if _, err := s.sow(p.ItemType, bed); err != nil {
			return c.ActionReasonCodePreconditionFailed
		}
	} else {
		if err := s.irrigate(cellOf(bed), 1000); err != nil {
			return c.ActionReasonCodePreconditionFailed
		}
		emitWaterTransfer(out, cmd, c.WaterTransferredEvent{Operation: c.WaterTransferOperationIrrigate, Bed: &bed, AmountMl: 1000})
	}
	s.commitInventory(actor, items)
	s.emitInventory(out, cmd, changes)
	return ""
}

func gardenTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	if p := cmd.Action.PlantParams; p != nil {
		return new(blockCentreOf(s.volume.Spec(), p.Cell))
	}
	if w := cmd.Action.WaterParams; w.Cell != nil {
		return new(blockCentreOf(s.volume.Spec(), *w.Cell))
	}
	return nil
}

// This read-only check must not advance the random stream or age any lot.
// The workshop may narrow a species' wild soils for deliberate sowing.
func (s *State) sowingLot(seed c.Slug, support c.BlockPos) (seedCohort, bool) {
	rule, ok := s.bundle.itemRule(seed)
	if !ok || rule.SeedSpecies == nil {
		return seedCohort{}, false
	}
	sp := s.bundle.species[*rule.SeedSpecies]
	bed := cellOf(support)
	if !s.plantSoil(sp, support) || s.at(Cell{bed.X, bed.Y + 1, bed.Z}) != air ||
		len(rule.SowingSoils) > 0 && !slices.Contains(rule.SowingSoils, s.material(bed).Slug) {
		return seedCohort{}, false
	}
	sprout := sp.stages[c.GrowthStageSprout]
	box := s.plantBox(&plantRecord{Support: support, AssetID: sprout.Assets[0]}, sprout)
	if s.checkObstacles(box, "", false, true) != "" || !s.fitsSeedStock(sp) {
		return seedCohort{}, false
	}
	lot := seedCohort{SeedLot: c.SeedLot{Species: sp.Slug, Support: support, Count: 1}, Released: s.Tick}
	ok = s.fitsSowing(&lot)
	return lot, ok
}

// The caller owns the matching inventory plan. There is no public plant
// until the ordinary vegetation pass establishes a sprout.
func (s *State) sow(seed c.Slug, support c.BlockPos) (c.LabTraceSelection, error) {
	l, ok := s.sowingLot(seed, support)
	if !ok {
		return c.LabTraceSelection{}, fmt.Errorf("world: sowing unavailable")
	}
	sp := s.bundle.species[l.Species]
	p := s.plants
	p.detach()
	p.Lots = append(p.Lots, l)
	s.orderArrivals(p.Lots, len(p.Lots)-1)
	p.importSeed(plantStock{sp.SeedMass, sp.SeedNutrients})
	key := l.selection()
	if p.receipts != nil {
		p.transitions = append(p.transitions, seedTransition{source: key, target: key, cause: "sow", count: 1})
	}
	return key, nil
}

// Discovery only considers visible beds and entities in this observation.
// No private seed locations or quantities leave the kernel.
func (s *State) canPlantNearby(actor *c.Entity, nearby []c.ObservedBlock) bool {
	if actor.Inventory == nil {
		return false
	}
	for _, item := range actor.Inventory.Items {
		rule, ok := s.bundle.itemRule(item.ItemType)
		if !ok || rule.SeedSpecies == nil {
			continue
		}
		if _, _, why := s.planDebitOne(actor, item.ItemType); why != "" {
			continue
		}
		for _, b := range nearby {
			if b.GroundCondition == nil {
				continue
			}
			base := b.B
			base.Y++
			if s.checkPlant(actor, c.PlantParams{ItemType: item.ItemType, Cell: base}) == "" {
				return true
			}
		}
	}
	return false
}

func (s *State) wateringTargets(actor *c.Entity, visible []c.ObservedEntity, nearby []c.ObservedBlock) ([]c.EntityID, bool) {
	if _, _, why := s.planDebitOne(actor, waterItem); why != "" {
		return nil, false
	}
	targets := []c.EntityID{}
	for _, e := range visible {
		if _, why := s.checkWater(actor, c.WaterParams{TargetEntityID: &e.EntityID}, visible); why == "" {
			targets = append(targets, e.EntityID)
			if len(targets) == maxActionTargets {
				break
			}
		}
	}
	if len(targets) != 0 {
		return targets, true
	}
	for _, b := range nearby {
		if b.GroundCondition != nil {
			if _, why := s.checkWater(actor, c.WaterParams{Cell: &b.B}, nil); why == "" {
				return targets, true
			}
		}
	}
	return nil, false
}
