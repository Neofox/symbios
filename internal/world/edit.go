package world

import (
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// dig and build_block edit one block each (A2, A4). Dig turns a diggable block
// into air for its material's yields; build_block places one carried block
// item into an empty, supported cell. Each takes the material's digMillis
// (I7 for build_block), re-runs its checks at completion, writes the cell with
// setBlock, which refreshes the index pages, and then drafts one
// blocks_changed (E1) before its inventory change (E3).

// air is material 0; ValidateRules makes it the only air material.
const air uint16 = 0

// faces are the six face neighbours of a cell.
var faces = [6]Cell{{X: -1}, {X: 1}, {Y: -1}, {Y: 1}, {Z: -1}, {Z: 1}}

func cellOf(p contracts.BlockPos) Cell { return Cell{int(p.X), int(p.Y), int(p.Z)} }

func (box blockBox) contains(c Cell) bool {
	return c.X >= box.min.X && c.X <= box.max.X && c.Y >= box.min.Y && c.Y <= box.max.Y && c.Z >= box.min.Z && c.Z <= box.max.Z
}

// blockCentreOf is the centre of block p in meters.
func blockCentreOf(spec contracts.BlockVolumeSpec, p contracts.BlockPos) contracts.Vec3 {
	at := func(origin float64, i int64) float64 { return origin + (float64(i)+0.5)*spec.BlockMeters }
	return contracts.Vec3{X: at(spec.Origin.X, p.X), Y: at(spec.Origin.Y, p.Y), Z: at(spec.Origin.Z, p.Z)}
}

// blockInReach reports whether the centre of block p lies within r of from.
func blockInReach(from contracts.Vec3, spec contracts.BlockVolumeSpec, p contracts.BlockPos, r float64) bool {
	c := blockCentreOf(spec, p)
	dx, dy, dz := c.X-from.X, c.Y-from.Y, c.Z-from.Z
	return dx*dx+dy*dy+dz*dz <= r*r
}

// materialForItem is the material a block item places: item must be
// block.<slug> of a placeable material.
func materialForItem(rules contracts.BlockRules, item contracts.Slug) (uint16, bool) {
	slug, ok := strings.CutPrefix(string(item), "block.")
	if !ok {
		return 0, false
	}
	for i, m := range rules.Materials {
		if string(m.Slug) == slug {
			return uint16(i), m.Placeable
		}
	}
	return 0, false
}

// material is the rules' entry for cell c, which must lie inside the volume.
func (s *State) material(c Cell) contracts.BlockMaterial {
	return s.bundle.manifest.Blocks.Materials[s.volume.At(c.X, c.Y, c.Z)]
}

// neighbourIs reports whether a face neighbour of c inside the volume has a
// material in one of the categories.
func (s *State) neighbourIs(c Cell, categories ...contracts.BlockCategory) bool {
	for _, f := range faces {
		n := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
		if s.volume.Inside(n.X, n.Y, n.Z) && slices.Contains(categories, s.material(n).Category) {
			return true
		}
	}
	return false
}

// holdsBackWater reports whether a face neighbour of p is a fluid cell.
// Plan 4 has no flow, so digging there is refused (A3).
func (s *State) holdsBackWater(p contracts.BlockPos) bool {
	return s.neighbourIs(cellOf(p), contracts.BlockCategoryFluid)
}

// wouldUnsupport reports whether the cell above p is a creature's feet cell,
// inside another entity's box, or inside the box of uncleared scenery that
// stands on the ground.
func (s *State) wouldUnsupport(p contracts.BlockPos) bool {
	above := Cell{int(p.X), int(p.Y) + 1, int(p.Z)}
	return s.volume.Inside(above.X, above.Y, above.Z) && s.occupied(above, 0, func(k *contracts.SceneryKind) bool {
		return k.Support == contracts.ScenerySupportGround
	})
}

// placementBlocked reports whether p is a creature's body cell (its feet cell
// and the three above), inside another entity's box, or inside the box of
// uncleared scenery that blocks building.
func (s *State) placementBlocked(p contracts.BlockPos) bool {
	return s.occupied(cellOf(p), 3, func(k *contracts.SceneryKind) bool { return k.BlocksBuilding })
}

// occupied reports whether cell c, inside the volume, holds a creature's
// feet cell or one of the body layers up to above over it, a cell of any
// other entity's box, or a cell of an uncleared prop whose kind holds. A
// creature's feet cell is the one Navigation.CellAt gives; every other entity
// reserves its whole box, blocking or not. An entity whose box cannot be
// computed reserves the cell.
func (s *State) occupied(c Cell, above int, holds func(*contracts.SceneryKind) bool) bool {
	for _, id := range s.order {
		e := s.entities[id]
		if e.Kind == contracts.EntityKindCreature && e.Creature != nil {
			if feet, ok := cellAt(s.volume, e.Transform.Position); ok && feet.X == c.X && feet.Z == c.Z && c.Y >= feet.Y && c.Y <= feet.Y+above {
				return true
			}
			continue
		}
		if box, err := s.bundle.entityBox(*e); err != nil || box.contains(c) {
			return true
		}
	}
	for _, j := range s.bundle.propsByChunk[s.volume.ChunkOf(c.X, c.Y, c.Z)] {
		if prop := int(j); s.bundle.propBoxes[prop].contains(c) && !s.isCleared(prop) && holds(s.bundle.sceneryKind(prop)) {
			return true
		}
	}
	return false
}

// cellChange is cell c's change from material from, read back from the
// volume after the write: its material and its wet bit now.
func (s *State) cellChange(c Cell, from contracts.BlockMaterialSlug) contracts.BlockCellChange {
	return contracts.BlockCellChange{B: contracts.BlockPos{X: int64(c.X), Y: int64(c.Y), Z: int64(c.Z)},
		From: from, To: s.material(c).Slug, Wet: s.volume.Wet(c.X, c.Y, c.Z)}
}

// blocksChanged is the blocks_changed of an edit already applied: its cell
// changes and scenery states, and every chunk holding a changed cell,
// ascending, with its fingerprint after the edit. Water stays empty until it
// flows (plan 5). Every list is present, if empty.
func (s *State) blocksChanged(cause contracts.BlockChangeCause, cells []contracts.BlockCellChange, scenery []contracts.SceneryChange) contracts.BlocksChangedEvent {
	touched := make([]int, 0, len(cells))
	for _, ch := range cells {
		touched = append(touched, s.volume.ChunkOf(int(ch.B.X), int(ch.B.Y), int(ch.B.Z)))
	}
	slices.Sort(touched)
	chunks := []contracts.BlockChunkStamp{}
	for _, i := range slices.Compact(touched) {
		chunks = append(chunks, contracts.BlockChunkStamp{C: int64(i), Fingerprint: s.volume.ChunkFingerprint(i)})
	}
	return contracts.BlocksChangedEvent{Cause: cause,
		Changes: append([]contracts.BlockCellChange{}, cells...), Chunks: chunks,
		Scenery: append([]contracts.SceneryChange{}, scenery...),
		Water:   contracts.WaterChange{Bodies: []contracts.WaterBody{}, Removed: []contracts.WaterBodyID{}}}
}

// emitBlocksChanged emits one blocks_changed draft caused by cmd. Like every
// command draft it names the acting creature as actor and subject (spec §5),
// so a creature's edits select by subject.
func emitBlocksChanged(out *StepOutput, cmd contracts.ActionCommand, e contracts.BlocksChangedEvent) {
	correlation := contracts.CorrelationID(cmd.CommandID)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []contracts.EntityID{cmd.CreatureID}, CorrelationID: &correlation,
		Payload: contracts.WorldEventPayload{BlocksChangedEvent: &e}})
}

// reachesBlock reports whether block p lies within kind's range of actor.
func (s *State) reachesBlock(actor *contracts.Entity, kind contracts.ActionKind, p contracts.BlockPos) bool {
	def, _ := s.actionDefinition(kind)
	return blockInReach(actor.Transform.Position, s.volume.Spec(), p, def.RangeMeters)
}

func digYield(m contracts.BlockMaterial) []contracts.ItemStack {
	return []contracts.ItemStack{{ItemType: *m.Yields, Quantity: 1}}
}

// checkDig runs dig's checks in their refusal order, at admission and again
// at completion.
func (s *State) checkDig(actor *contracts.Entity, cmd contracts.ActionCommand) (Cell, contracts.BlockMaterial, contracts.ActionReasonCode) {
	p := cmd.Action.DigParams.Cell
	c := cellOf(p)
	if !s.volume.Inside(c.X, c.Y, c.Z) {
		return c, contracts.BlockMaterial{}, contracts.ActionReasonCodeOutOfBounds
	}
	m := s.material(c)
	switch {
	case !s.reachesBlock(actor, contracts.ActionKindDig, p):
		return c, m, contracts.ActionReasonCodeTargetOutOfRange
	case !m.Diggable:
		return c, m, contracts.ActionReasonCodeNotDiggable
	case s.holdsBackWater(p):
		return c, m, contracts.ActionReasonCodeHoldsBackWater
	case s.wouldUnsupport(p):
		return c, m, contracts.ActionReasonCodeWouldUnsupport
	}
	_, _, reason := s.planTransfer(actor, nil, digYield(m))
	return c, m, reason
}

func admitDig(s *State, actor *contracts.Entity, cmd contracts.ActionCommand) (int64, contracts.ActionReasonCode) {
	_, m, reason := s.checkDig(actor, cmd)
	if reason != "" {
		return 0, reason
	}
	return int64(*m.DigMillis), ""
}

func completeDig(s *State, actor *contracts.Entity, cmd contracts.ActionCommand, out *StepOutput) contracts.ActionReasonCode {
	c, m, reason := s.checkDig(actor, cmd)
	if reason != "" {
		return reason
	}
	changes, ok := s.transferItems(actor, nil, digYield(m))
	if !ok {
		return contracts.ActionReasonCodeInventoryFull // unreachable: checkDig planned this transfer
	}
	s.setBlock(c.X, c.Y, c.Z, air)
	emitBlocksChanged(out, cmd, s.blocksChanged(contracts.BlockChangeCauseDig, []contracts.BlockCellChange{s.cellChange(c, m.Slug)}, nil))
	s.emitInventory(out, cmd, changes)
	return ""
}

func digTarget(s *State, cmd contracts.ActionCommand) *contracts.Vec3 {
	c := blockCentreOf(s.volume.Spec(), cmd.Action.DigParams.Cell)
	return &c
}

// checkBuild runs build_block's checks in their refusal order, at admission
// and again at completion. It returns the cell and the material placed.
func (s *State) checkBuild(actor *contracts.Entity, cmd contracts.ActionCommand) (Cell, uint16, contracts.ActionReasonCode) {
	p := cmd.Action.BuildBlockParams
	lo, hi := s.bundle.manifest.Placement.Min, s.bundle.manifest.Placement.Max
	if p.Cell.X < lo.X || p.Cell.Y < lo.Y || p.Cell.Z < lo.Z || p.Cell.X > hi.X || p.Cell.Y > hi.Y || p.Cell.Z > hi.Z {
		return Cell{}, 0, contracts.ActionReasonCodeOutOfBounds
	}
	c := cellOf(p.Cell) // inside the volume: NewBundle keeps placement inside it
	if !s.reachesBlock(actor, contracts.ActionKindBuildBlock, p.Cell) {
		return c, 0, contracts.ActionReasonCodeTargetOutOfRange
	}
	m, ok := materialForItem(s.bundle.manifest.Blocks, p.ItemType)
	switch {
	case !ok:
		return c, m, contracts.ActionReasonCodeNotPlaceable
	case itemCount(actor.Inventory, p.ItemType) < 1:
		return c, m, contracts.ActionReasonCodeInsufficientResources
	case s.volume.At(c.X, c.Y, c.Z) != air: // water included in plan 4
		return c, m, contracts.ActionReasonCodeCellNotEmpty
	case !s.neighbourIs(c, contracts.BlockCategoryGround, contracts.BlockCategoryBuilding, contracts.BlockCategoryBedrock):
		return c, m, contracts.ActionReasonCodeNoSupport
	case s.placementBlocked(p.Cell):
		return c, m, contracts.ActionReasonCodePlacementBlocked
	}
	return c, m, ""
}

func admitBuild(s *State, actor *contracts.Entity, cmd contracts.ActionCommand) (int64, contracts.ActionReasonCode) {
	_, m, reason := s.checkBuild(actor, cmd)
	if reason != "" {
		return 0, reason
	}
	// NewBundle requires digMillis of every placeable material when
	// build_block is defined (I7).
	return int64(*s.bundle.manifest.Blocks.Materials[m].DigMillis), ""
}

func completeBuild(s *State, actor *contracts.Entity, cmd contracts.ActionCommand, out *StepOutput) contracts.ActionReasonCode {
	c, m, reason := s.checkBuild(actor, cmd)
	if reason != "" {
		return reason
	}
	item := cmd.Action.BuildBlockParams.ItemType
	changes, ok := s.transferItems(actor, []contracts.ItemStack{{ItemType: item, Quantity: 1}}, nil)
	if !ok {
		return contracts.ActionReasonCodeInsufficientResources // unreachable: checkBuild counted the item
	}
	from := s.material(c).Slug
	s.setBlock(c.X, c.Y, c.Z, m)
	emitBlocksChanged(out, cmd, s.blocksChanged(contracts.BlockChangeCauseBuild, []contracts.BlockCellChange{s.cellChange(c, from)}, nil))
	s.emitInventory(out, cmd, changes)
	return ""
}

func buildTarget(s *State, cmd contracts.ActionCommand) *contracts.Vec3 {
	c := blockCentreOf(s.volume.Spec(), cmd.Action.BuildBlockParams.Cell)
	return &c
}
