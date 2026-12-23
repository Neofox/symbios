package world

import (
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// dig and build_block edit one block each (A2, A4). Dig turns a diggable block
// into air for its material's yields; build_block places one carried block
// item into an empty or liquid, supported cell (W12). Each takes the
// material's digMillis (I7 for build_block), re-runs its checks at
// completion, writes the cell with applyCells, which keeps the index pages
// and contact wetness, and then drafts one blocks_changed (E1), the write
// and any wet-only flip, and for a build into a liquid its body's
// replacement (W7b), before its inventory change (E3).

// air is material 0; ValidateRules makes it the only air material.
const air uint16 = 0

// faces are the six face neighbours of a cell.
var faces = [6]Cell{{X: -1}, {X: 1}, {Y: -1}, {Y: 1}, {Z: -1}, {Z: 1}}

// surfaceAfterEdit follows a buried bed to the top of the contiguous
// fill, or a removed bed down to the first solid below. A roof separated
// by air cannot take water from the sheltered bed. With no floor in this
// column the balance must wait at its old site.
func (s *State) surfaceAfterEdit(bed Cell) (Cell, bool) {
	v := s.volume
	for !s.solid(v.At(bed.X, bed.Y, bed.Z)) {
		if bed.Y == 0 {
			return Cell{}, false
		}
		bed.Y--
	}
	for v.Inside(bed.X, bed.Y+1, bed.Z) && s.solid(v.At(bed.X, bed.Y+1, bed.Z)) {
		bed.Y++
	}
	return bed, true
}

func cellOf(p contracts.BlockPos) Cell { return Cell{int(p.X), int(p.Y), int(p.Z)} }

func (box blockBox) contains(c Cell) bool {
	return c.X >= box.min.X && c.X <= box.max.X && c.Y >= box.min.Y && c.Y <= box.max.Y && c.Z >= box.min.Z && c.Z <= box.max.Z
}

// blockCentreOf is the centre of block p in meters.
func blockCentreOf(spec contracts.BlockVolumeSpec, p contracts.BlockPos) contracts.Vec3 {
	at := func(origin float64, i int64) float64 {
		return blockCoordinate(origin, float64(i)+0.5, spec.BlockMeters)
	}
	return contracts.Vec3{X: at(spec.Origin.X, p.X), Y: at(spec.Origin.Y, p.Y), Z: at(spec.Origin.Z, p.Z)}
}

// blockInReach reports whether the centre of block p lies within r of from.
func blockInReach(from contracts.Vec3, spec contracts.BlockVolumeSpec, p contracts.BlockPos, r float64) bool {
	return dist2(from, blockCentreOf(spec, p)) <= float64(r*r)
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

// wouldUnsupport reports whether the cell above p is a creature's feet cell,
// inside another entity's box, or inside the box of uncleared scenery that
// stands on the ground, or whether p is the block a ladder is mounted on. An
// animal finds other ground, and so does the creature that digs, when it
// comes down with its floor (sinks).
func (s *State) wouldUnsupport(p contracts.BlockPos, digger contracts.EntityID) bool {
	above := Cell{int(p.X), int(p.Y) + 1, int(p.Z)}
	return s.volume.Inside(above.X, above.Y, above.Z) && s.occupied(above, 0, false, digger, func(k *contracts.SceneryKind) bool {
		return k.Support == contracts.ScenerySupportGround
	}) || s.mountsLadder(cellOf(p))
}

// placementBlocked reports whether p is a creature's body cell (bodyOf: its
// feet cell and the three above, and the layer a creature stopped between
// layers on a ladder also crosses), inside another entity's box, or inside
// the box of uncleared scenery that blocks building. The body of a builder
// that rises onto its own block (rises) is no obstacle.
func (s *State) placementBlocked(p contracts.BlockPos, builder contracts.EntityID) bool {
	return s.occupied(cellOf(p), 3, true, builder, func(k *contracts.SceneryKind) bool { return k.BlocksBuilding })
}

// occupied reports whether cell c, inside the volume, holds a creature's
// feet cell or one of the body layers up to above over it, a cell of any
// other entity's box, or a cell of an uncleared prop whose kind holds. A
// creature's feet cell is the one Navigation.CellAt gives; one stopped
// between layers on a ladder also holds the layer it crosses below its feet
// cell or above its body (bodyOf). Every other entity reserves its whole box,
// blocking or not, and an animal only when animals is set. An entity whose box
// cannot be computed reserves the cell. The body of but does not count.
func (s *State) occupied(c Cell, above int, animals bool, but contracts.EntityID, holds func(*contracts.SceneryKind) bool) bool {
	for _, id := range s.order {
		e := s.entities[id]
		if e.Kind == contracts.EntityKindCreature && e.Creature != nil {
			if id == but {
				continue
			}
			if body, ok := s.bodyOf(e); ok && c.X == body.min.X && c.Z == body.min.Z && c.Y >= body.min.Y && c.Y <= body.max.Y-3+above {
				return true
			}
			continue
		}
		if e.Kind == contracts.EntityKindFlora || e.Kind == contracts.EntityKindAnimal && !animals {
			continue
		}
		if box, err := s.bundle.entityBox(*e); err != nil || box.contains(c) {
			return true
		}
	}
	ix := s.plantSpace()
	for _, i := range ix.stems[s.volume.ChunkOf(c.X, c.Y, c.Z)] {
		if ix.boxes[i].contains(c) {
			return true
		}
	}
	for _, j := range s.bundle.propsByChunk[s.volume.ChunkOf(c.X, c.Y, c.Z)] {
		if prop := int(j); s.bundle.propBoxes[prop].contains(c) && !s.isCleared(prop) && s.bundle.sceneryKind(prop).Species == nil && holds(s.bundle.sceneryKind(prop)) {
			return true
		}
	}
	return false
}

// blocksChanged is the blocks_changed of an edit already applied: its cell
// changes and scenery states, and every chunk holding a changed cell,
// ascending, with its fingerprint after the edit. A wet-only change stamps its
// chunk too, so a flip across a chunk edge reaches the viewer (W8). Water
// is empty: the caller sets it for a flow or a build into a liquid. Every
// list is present, if empty.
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

// standsOff is the feet cell of a creature that stands on solid ground, not
// between the rungs of a ladder or on one.
func (s *State) standsOff(actor *contracts.Entity) (Cell, bool) {
	body, ok := s.bodyOf(actor)
	if !ok || body.max.Y-body.min.Y != 3 || body.min.Y == 0 || !s.solid(s.volume.At(body.min.X, body.min.Y-1, body.min.Z)) {
		return Cell{}, false
	}
	return body.min, true
}

// rises names the actor when a block in c would lift it: c is its own feet
// cell, and there is room for its head one cell higher. So a creature climbs
// as high as it has blocks.
func (s *State) rises(actor *contracts.Entity, c Cell) contracts.EntityID {
	feet, ok := s.standsOff(actor)
	head := Cell{c.X, c.Y + 4, c.Z}
	if !ok || feet != c || !s.volume.Inside(head.X, head.Y, head.Z) || s.at(head) != air || s.placementBlocked(posOf(head), actor.ID) {
		return ""
	}
	return actor.ID
}

// sinks names the actor when it would come down by one with block c: c is
// right under its feet, and the block below that is solid.
func (s *State) sinks(actor *contracts.Entity, c Cell) contracts.EntityID {
	feet, ok := s.standsOff(actor)
	if !ok || feet != (Cell{c.X, c.Y + 1, c.Z}) || c.Y == 0 || !s.solid(s.volume.At(c.X, c.Y-1, c.Z)) {
		return ""
	}
	return actor.ID
}

// shift moves the actor to the cell above or below its feet, once the block
// that held or lifts it is written.
func (s *State) shift(actor *contracts.Entity, to Cell, out *StepOutput) {
	nav, err := s.Navigation()
	if err != nil {
		out.Err = err
		return
	}
	actor.Transform.Position = nav.Centre(to)
}

// Check sight before material, support or yield at admission, start and
// completion. A hidden block must not give away its identity by refusal.
func (a activeAction) checkDig(s *State, actor *contracts.Entity, cmd contracts.ActionCommand) (Cell, contracts.BlockMaterial, contracts.ActionReasonCode) {
	p := cmd.Action.DigParams.Cell
	c := cellOf(p)
	if !s.volume.Inside(c.X, c.Y, c.Z) {
		return c, contracts.BlockMaterial{}, contracts.ActionReasonCodeOutOfBounds
	}
	if !s.reachesBlock(actor, contracts.ActionKindDig, p) {
		return c, contracts.BlockMaterial{}, contracts.ActionReasonCodeTargetOutOfRange
	}
	if !s.seesCell(actor, c) {
		return c, contracts.BlockMaterial{}, contracts.ActionReasonCodeUnknownTarget
	}
	index := s.volume.At(c.X, c.Y, c.Z)
	m := s.bundle.manifest.Blocks.Materials[index]
	switch {
	case !m.Diggable:
		return c, m, contracts.ActionReasonCodeNotDiggable
	case a.DigMaterial != nil && index != *a.DigMaterial:
		return c, m, contracts.ActionReasonCodePreconditionFailed
	case s.wouldUnsupport(p, s.sinks(actor, c)):
		return c, m, contracts.ActionReasonCodeWouldUnsupport
	}
	_, _, reason := s.planTransfer(actor, nil, s.digYieldAt(c, m))
	return c, m, reason
}

func (a activeAction) admitDig(s *State, actor *contracts.Entity, cmd contracts.ActionCommand) (int64, contracts.ActionReasonCode) {
	_, m, reason := a.checkDig(s, actor, cmd)
	if reason != "" {
		return 0, reason
	}
	return s.toolDuration(actor, a.Kind, contracts.Slug(m.Slug), cmd.Action.DigParams.ToolItemType, int64(*m.DigMillis))
}

func (a activeAction) completeDig(s *State, actor *contracts.Entity, cmd contracts.ActionCommand, out *StepOutput) contracts.ActionReasonCode {
	c, m, reason := a.checkDig(s, actor, cmd)
	if reason != "" {
		return reason
	}
	if err := s.editPlantBed(c, true); err != nil {
		out.Err = err
		return contracts.ActionReasonCodePreconditionFailed
	}
	changes, ok := s.transferItems(actor, nil, s.digYieldAt(c, m))
	if !ok {
		return contracts.ActionReasonCodeInventoryFull // unreachable: checkDig planned this transfer
	}
	sinks := s.sinks(actor, c) != ""
	emitBlocksChanged(out, cmd, s.blocksChanged(contracts.BlockChangeCauseDig, s.applyCells([]cellWrite{{C: c, M: air}}), nil))
	if sinks {
		s.shift(actor, c, out)
	}
	s.emitUncovered(out, cmd)
	s.emitInventory(out, cmd, changes)
	return ""
}

func digTarget(s *State, cmd contracts.ActionCommand) *contracts.Vec3 {
	c := blockCentreOf(s.volume.Spec(), cmd.Action.DigParams.Cell)
	return &c
}

type buildPlan struct {
	cell     Cell
	material uint16
	items    []contracts.ItemStack
	changes  []contracts.InventoryChangedEvent
}

// checkBuild runs at admission, start and completion. Check sight before
// occupancy so a hidden cavity and a hidden solid give the same refusal.
func (s *State) checkBuild(actor *contracts.Entity, cmd contracts.ActionCommand) (buildPlan, contracts.ActionReasonCode) {
	p := cmd.Action.BuildBlockParams
	if why := s.checkPlacementCell(actor, contracts.ActionKindBuildBlock, p.Cell); why != "" {
		return buildPlan{}, why
	}
	c := cellOf(p.Cell)
	if itemCount(actor.Inventory, p.ItemType) == 0 {
		return buildPlan{}, contracts.ActionReasonCodeInsufficientResources
	}
	m, ok := materialForItem(s.bundle.manifest.Blocks, p.ItemType)
	if !ok {
		return buildPlan{}, contracts.ActionReasonCodeNotPlaceable
	}
	items, changes, why := s.planDebitOne(actor, p.ItemType)
	if why != "" {
		return buildPlan{}, why
	}
	switch {
	case s.volume.At(c.X, c.Y, c.Z) != air && !s.buildableLiquid(c):
		return buildPlan{}, contracts.ActionReasonCodeCellNotEmpty
	case !s.neighbourIs(c, contracts.BlockCategoryGround, contracts.BlockCategoryBuilding, contracts.BlockCategoryBedrock):
		return buildPlan{}, contracts.ActionReasonCodeNoSupport
	case s.placementBlocked(p.Cell, s.rises(actor, c)) || !s.canAmend(c, m):
		return buildPlan{}, contracts.ActionReasonCodePlacementBlocked
	// Only a build can introduce an exported chunk. A dig starts with
	// a non-air cell, and even an emptied chunk retains its revision.
	case s.liquids.exportedChunks >= maxExportedChunks && s.needsExport(s.volume.ChunkOf(c.X, c.Y, c.Z)):
		return buildPlan{}, contracts.ActionReasonCodePlacementBlocked
	}
	return buildPlan{cell: c, material: m, items: items, changes: changes}, ""
}

func admitBuild(s *State, actor *contracts.Entity, cmd contracts.ActionCommand) (int64, contracts.ActionReasonCode) {
	plan, reason := s.checkBuild(actor, cmd)
	if reason != "" {
		return 0, reason
	}
	// NewBundle requires digMillis of every placeable material when
	// build_block is defined (I7).
	return int64(*s.bundle.manifest.Blocks.Materials[plan.material].DigMillis), ""
}

func completeBuild(s *State, actor *contracts.Entity, cmd contracts.ActionCommand, out *StepOutput) contracts.ActionReasonCode {
	plan, reason := s.checkBuild(actor, cmd)
	if reason != "" {
		return reason
	}
	c, m := plan.cell, plan.material
	if err := s.editPlantBed(Cell{c.X, c.Y - 1, c.Z}, false); err != nil {
		out.Err = err
		return contracts.ActionReasonCodePreconditionFailed
	}
	s.commitInventory(actor, plan.items)
	rises := s.rises(actor, c) != ""
	cells, water := s.editCell(c, m)
	if rises {
		s.shift(actor, Cell{c.X, c.Y + 1, c.Z}, out)
	}
	s.applyAmendment(c, s.bundle.fields.profiles[m].CompostDose)
	e := s.blocksChanged(contracts.BlockChangeCauseBuild, cells, nil)
	e.Water = water
	emitBlocksChanged(out, cmd, e)
	s.emitInventory(out, cmd, plan.changes)
	return ""
}

// buildableLiquid reports whether cell c holds a liquid a build may replace
// (W12): any liquid, unless c is its body's last cell or the cut would pass
// the seed bound (cutFits).
func (s *State) buildableLiquid(c Cell) bool {
	if _, ok := s.bundle.specOf(s.volume.At(c.X, c.Y, c.Z)); !ok {
		return false
	}
	x := s.liquids.index
	b := x.slotAt(c)
	if chunks := x.chunksOf(b); len(chunks) == 1 && chunks[0].Cells == 1 {
		return false
	}
	return s.cutFits(c, b)
}

// editCell writes solid m into cell c outside the liquid step (W7b) and
// returns the cell changes and the water change of the edit. A cell of a
// body leaves it: the body keeps its volume and takes the level LevelOf
// gives over its cells, its anchor moves when it stood on c, its falls at c
// drop, and the local test gives it its seeds (cutLiquid). A lip at c stops
// being one (dropLip), and each body that held it keeps only the falls its
// other lips still give (fallsOf), so the build lists no fall through the
// block and the next step spills none through it. Each fall into a
// body whose level rose to its source's drops too (I7), and the source's
// lips beside its at go back to the dirty set (redirtyClosed), so the next
// pass merges the pair. The cell and its neighbours are dirty for the next
// liquid step, which sees the rise.
func (s *State) editCell(c Cell, m uint16) ([]contracts.BlockCellChange, contracts.WaterChange) {
	x := s.liquids.index
	before := s.volume.Water()
	b := x.slotAt(c)
	i := x.index(c)
	lost := x.lipOwners(i)
	changes := s.applyCells([]cellWrite{{C: c, M: m}})
	if b == 0 && len(lost) == 0 {
		return changes, contracts.WaterChange{Bodies: []contracts.WaterBody{}, Removed: []contracts.WaterBodyID{}}
	}
	if b != 0 {
		s.cutLiquid(c, b)
	}
	x.dropLip(i, 0)
	after := make([]contracts.WaterBody, 0, len(x.byID))
	for _, w := range before {
		d, ok := x.slotOf(w.ID)
		if !ok {
			continue
		}
		if d == b {
			w = x.indexed(w, d)
		}
		was := w.Falls
		w.Falls = slices.DeleteFunc(slices.Clone(w.Falls), func(f contracts.WaterFall) bool {
			to, ok := x.slotOf(f.To)
			return cellOf(f.At) == c || !ok || x.levelOf(to) >= x.levelOf(d)
		})
		if slices.Contains(lost, d) {
			// A fall the remaining lips no longer give drops; none is added.
			now := s.fallsOf(d)
			w.Falls = slices.DeleteFunc(w.Falls, func(f contracts.WaterFall) bool { return !slices.Contains(now, f) })
		}
		s.redirtyClosed(d, was, w.Falls)
		after = append(after, w)
	}
	s.setWater(after)
	return changes, s.bodyChange(before)
}

func buildTarget(s *State, cmd contracts.ActionCommand) *contracts.Vec3 {
	c := blockCentreOf(s.volume.Spec(), cmd.Action.BuildBlockParams.Cell)
	return &c
}
