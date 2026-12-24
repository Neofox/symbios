package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

const (
	placeMillis       = 3000
	maxPlacedStations = 64
	maxEntities       = 4096
)

// placementShape uses only the immutable catalog and command. No occupancy,
// inventory or sight is consulted here, including when recovering a cursor.
func (b *Bundle) placementShape(p c.PlaceParams) (c.Entity, blockBox, c.ActionReasonCode) {
	obj, ok := b.workshop.objects[p.ItemType]
	if !ok {
		return c.Entity{}, blockBox{}, c.ActionReasonCodeNotPlaceable
	}
	con := &c.Construction{Anchor: p.Cell, Footprint: b.assets[obj.AssetID].size, Rotation: p.Rotation,
		State: c.ConstructionStateComplete, Progress: 1}
	var holds *c.Inventory
	if obj.Slots != nil {
		holds = &c.Inventory{Capacity: *obj.Slots, Items: []c.ItemStack{}}
	}
	transform := b.constructionTransform(con)
	box, err := b.assetBox(obj.AssetID, transform.Position, con.Rotation, con)
	allowed := b.placementBounds()
	if err != nil || !allowed.contains(box.min) || !allowed.contains(box.max) {
		return c.Entity{}, blockBox{}, c.ActionReasonCodeOutOfBounds
	}
	return c.Entity{Kind: obj.Kind, AssetID: obj.AssetID, PlacedItemType: &p.ItemType,
		Transform: transform, Construction: con, Affordances: slices.Clone(obj.Affordances), Inventory: holds}, box, ""
}

func (b *Bundle) placementBounds() blockBox {
	bounds := b.manifest.Placement
	return blockBox{min: cellOf(bounds.Min), max: cellOf(bounds.Max)}
}

// The command reveals one cell even when the requested item is unknown.
func (s *State) checkPlacementCell(actor *c.Entity, kind c.ActionKind, pos c.BlockPos) c.ActionReasonCode {
	at := cellOf(pos)
	if !s.bundle.placementBounds().contains(at) {
		return c.ActionReasonCodeOutOfBounds
	}
	if !s.reachesBlock(actor, kind, pos) {
		return c.ActionReasonCodeTargetOutOfRange
	}
	if !s.seesCell(actor, at) {
		return c.ActionReasonCodeUnknownTarget
	}
	return ""
}

func (s *State) planPlacement(actor *c.Entity, p c.PlaceParams) (c.Entity, c.ActionReasonCode) {
	// For an unheld item, checking more than the explicit anchor would
	// disclose the item's existence and dimensions.
	if itemCount(actor.Inventory, p.ItemType) == 0 {
		if why := s.checkPlacementCell(actor, c.ActionKindPlace, p.Cell); why != "" {
			return c.Entity{}, why
		}
		return c.Entity{}, c.ActionReasonCodeInsufficientResources
	}
	e, box, why := s.bundle.placementShape(p)
	if why != "" {
		return c.Entity{}, why
	}
	// Complete each pass over the entire box before starting the next.
	// Even a visible missing support must not reveal a later hidden cell.
	def, _ := s.actionDefinition(c.ActionKindPlace)
	// One reaches down to where it is to stand, and need not reach the top of a
	// door.
	foot := box
	foot.max.Y = box.min.Y
	if !foot.every(func(at Cell) bool {
		return blockInReach(actor.Transform.Position, s.volume.Spec(), posOf(at), def.RangeMeters)
	}) {
		return c.Entity{}, c.ActionReasonCodeTargetOutOfRange
	}
	if !box.every(func(at Cell) bool { return s.seesCell(actor, at) }) {
		return c.Entity{}, c.ActionReasonCodeUnknownTarget
	}
	// The visible box decides emptiness first. The support test then reads
	// the cell below each base cell, so its top face must be visible too,
	// as for sowing. A ladder's support test reads its mount instead, so the
	// mount's face toward the ladder cell must be visible, and not the cell
	// below.
	if !box.every(func(at Cell) bool { return s.at(at) == air }) {
		return c.Entity{}, c.ActionReasonCodeCellNotEmpty
	}
	eye := s.eyePosition(actor.Transform.Position)
	if s.bundle.climbable(p.ItemType) {
		mount := ladderMount(box.min, p.Rotation)
		if !s.sightRay(eye, mount, Cell{box.min.X - mount.X, 0, box.min.Z - mount.Z}) {
			return c.Entity{}, c.ActionReasonCodeUnknownTarget
		}
	} else {
		if box.min.Y > 0 && !foot.every(func(at Cell) bool { return s.sightRay(eye, Cell{at.X, at.Y - 1, at.Z}, Cell{Y: 1}) }) {
			return c.Entity{}, c.ActionReasonCodeUnknownTarget
		}
	}
	if why = s.placementSpace(p, box, ""); why != "" {
		return c.Entity{}, why
	}
	if !s.roomForObject(p.ItemType, s.stationCount()) {
		return c.Entity{}, c.ActionReasonCodePlacementBlocked
	}
	_, _, why = s.planDebitOne(actor, p.ItemType)
	if why != "" {
		return c.Entity{}, why
	}
	return e, ""
}

// New objects require air. A restored object can have flooded since it was
// placed, but neither a solid nor another construction can enter its box.
// Every base cell stands on a solid, except a ladder's, which has its own
// support rule (ladderSupported). A non-blocking object may share a
// creature's body cells: a creature on a ladder places the next one into its
// own body.
func (s *State) placementSpace(p c.PlaceParams, box blockBox, existing c.EntityID) c.ActionReasonCode {
	if existing == "" && !box.every(func(at Cell) bool { return s.at(at) == air }) {
		return c.ActionReasonCodeCellNotEmpty
	}
	if s.bundle.climbable(p.ItemType) {
		if !s.ladderSupported(box.min, p.Rotation) {
			return c.ActionReasonCodeNoSupport
		}
	} else {
		base := box
		base.max.Y = box.min.Y
		if base.min.Y == 0 || !base.every(func(at Cell) bool {
			return s.solid(s.volume.At(at.X, at.Y-1, at.Z))
		}) {
			return c.ActionReasonCodeNoSupport
		}
	}
	shares := existing != "" || !box.blocking
	return s.checkObstacles(box, existing, shares, shares)
}

// checkObstacles refuses a box that a solid, a standing plant, blocking
// scenery or another entity holds. sharesBodies lets a creature's body
// overlap the box: a restored object's, or a new non-blocking object's. A new
// stem and a new blocking object must clear every creature. sharesAnimals does
// the same for animals, which make room for a stem.
func (s *State) checkObstacles(box blockBox, existing c.EntityID, sharesBodies, sharesAnimals bool) c.ActionReasonCode {
	// A new stem and a construction exclude the same solids, standing
	// plants and blocking scenery. Compare dynamic boxes once per entity.
	if !s.growthClear(growthIntent{box: box}, nil) {
		return c.ActionReasonCodePlacementBlocked
	}
	for _, id := range s.order {
		e := s.entities[id]
		if id == existing || e.Kind == c.EntityKindFlora || e.Kind == c.EntityKindAnimal && sharesAnimals {
			continue
		}
		other, creature, err := s.obstacleBox(e)
		if err != nil || box.excludes(other, creature && sharesBodies) {
			return c.ActionReasonCodePlacementBlocked
		}
	}
	return ""
}

func (s *State) obstacleBox(e *c.Entity) (blockBox, bool, error) {
	if body, ok := s.bodyOf(e); ok {
		return body, true, nil
	}
	box, err := s.bundle.entityBox(*e)
	return box, false, err
}

// Only a walking creature may share space with existing nonblocking decor.
// New placement must clear even that creature.
func (box blockBox) excludes(other blockBox, walking bool) bool {
	return (box.blocking || !walking) && box.intersects(other)
}

// Insertion must respect existing constructions just as restore does.
func (s *State) intersectsPlaced(box blockBox, walking bool) bool {
	for _, id := range s.order {
		if e := s.entities[id]; e.PlacedItemType != nil {
			if placed, err := s.bundle.entityBox(*e); err != nil || placed.excludes(box, walking) {
				return true
			}
		}
	}
	return false
}

func (s *State) stationCount() int {
	count := 0
	for _, id := range s.order {
		if item := s.entities[id].PlacedItemType; item != nil {
			if _, ok := s.bundle.workshop.stations[*item]; ok {
				count++
			}
		}
	}
	return count
}

func (s *State) roomForObject(item c.Slug, stations int) bool {
	_, station := s.bundle.workshop.stations[item]
	return len(s.order) < maxEntities && (!station || stations < maxPlacedStations)
}

// checkPlaced verifies the persisted item identity and all its derived
// geometry. An entity with a construction and no placed item is an opening
// structure, which has no workshop item.
func (s *State) checkPlaced(e c.Entity) error {
	if e.PlacedItemType == nil {
		if e.Job != nil || e.Work != nil || e.Construction != nil && slices.ContainsFunc(s.bundle.manifest.Workshop.Objects, func(obj c.ObjectRule) bool { return obj.AssetID == e.AssetID }) {
			return fmt.Errorf("world: missing placed item on %s", e.ID)
		}
		return nil
	}
	if e.Construction == nil || s.bundle.founders[c.PlantKey(e.ID)] != nil {
		return fmt.Errorf("world: missing construction or reserved plant ID on %s", e.ID)
	}
	p := c.PlaceParams{ItemType: *e.PlacedItemType, Cell: e.Construction.Anchor, Rotation: e.Construction.Rotation}
	want, box, why := s.bundle.placementShape(p)
	if why != "" || want.AssetID != e.AssetID || want.Kind != e.Kind || !slices.Equal(want.Affordances, e.Affordances) ||
		want.Transform != e.Transform || *want.Construction != *e.Construction || e.Creature != nil || !s.bundle.checkContainer(&e) ||
		e.Growth != nil || e.Resource != nil || e.WaterBodyID != nil || e.Activity != nil ||
		e.Job != nil && s.bundle.workshop.stations[p.ItemType].Mode != c.StationModeProcessing {
		return fmt.Errorf("world: invalid placed object %s", e.ID)
	}
	if !s.checkWork(&e) {
		return fmt.Errorf("world: %s cannot bear its work", e.ID)
	}
	var existing c.EntityID
	if s.entities[e.ID] != nil {
		existing = e.ID
	}
	if why = s.placementSpace(p, box, existing); why != "" {
		return fmt.Errorf("world: invalid placement for %s: %s", e.ID, why)
	}
	return nil
}

// PlacedObject is the entity, with id, that placing p creates: the kernel's
// own placement shape. It checks only the catalog and the placement bounds;
// State.Insert and restore check the site.
func (b *Bundle) PlacedObject(id c.EntityID, p c.PlaceParams) (c.Entity, error) {
	e, _, why := b.placementShape(p)
	if why != "" {
		return c.Entity{}, fmt.Errorf("world: cannot place %s at %v: %s", p.ItemType, p.Cell, why)
	}
	e.ID = id
	return e, nil
}

// Check after all entities and plant owners are known, irrespective of ID order.
func (s *State) validatePlacements() error {
	if s.stationCount() > maxPlacedStations {
		return fmt.Errorf("world: too many placed stations")
	}
	for _, id := range s.order {
		if err := s.checkPlaced(*s.entities[id]); err != nil {
			return err
		}
	}
	return nil
}

func admitPlace(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	if _, why := s.planPlacement(actor, *cmd.Action.PlaceParams); why != "" {
		return 0, why
	}
	return placeMillis, ""
}

func placeTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	e, _, _ := s.bundle.placementShape(*cmd.Action.PlaceParams)
	return &e.Transform.Position
}

func completePlace(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	// stepTimed has just revalidated the whole site. Stage the price and
	// next ID so that even a rejected insertion spends neither.
	p := cmd.Action.PlaceParams
	e, _, why := s.bundle.placementShape(*p)
	if why != "" {
		return why
	}
	items, changes, why := s.planDebitOne(actor, p.ItemType)
	if why != "" {
		return why
	}
	id, next := s.freeEntityID()
	if id == "" {
		return c.ActionReasonCodePlacementBlocked
	}
	e.ID = id
	if err := s.Insert(e); err != nil {
		return c.ActionReasonCodePlacementBlocked
	}
	s.nextEntity = next
	s.commitInventory(actor, items)
	correlation := c.CorrelationID(cmd.CommandID)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{actor.ID, e.ID}, CorrelationID: &correlation,
		Payload: c.WorldEventPayload{EntityCreatedEvent: &c.EntityCreatedEvent{
			EntityID: e.ID, Kind: e.Kind, AssetID: e.AssetID, Transform: e.Transform,
		}}})
	s.emitInventory(out, cmd, changes)
	return ""
}
