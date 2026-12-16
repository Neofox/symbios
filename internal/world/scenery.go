package world

import (
	"fmt"
	"regexp"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Scenery is the export's static props, each a canonical scenery ID in export order,
// over a sparse State overlay (D2, D3). A prop's kind, from the manifest's
// scenery table, says whether it blocks walking and building, and whether it
// can be cleared (destructive) or gathered (non-destructive).

// sceneryState is one prop's entry in State.scenery, sorted by ID. The
// overlay holds only props that differ from the bundle: a cleared prop, and
// gathersLeft once a gather has used one of the kind's uses.
type sceneryState struct {
	ID          contracts.SceneryID `json:"id"`
	Cleared     bool                `json:"cleared,omitzero"`
	GathersLeft *int64              `json:"gathersLeft,omitzero"`
}

var sceneryIDPattern = regexp.MustCompile(`^scn_([0-9]{6}|[1-9][0-9]{6,14})$`)

// initScenery checks the scenery table against the catalog and the action
// definitions, and gives every prop its kind. It runs before initIndex.
func (b *Bundle) initScenery() error {
	if def, ok := b.manifestDefinition(contracts.ActionKindGather); ok {
		if !supportsGatherTargets(def.Target) {
			return fmt.Errorf("world: gather must target entity or scenery, optionally water")
		}
		if def.Target == contracts.ActionTargetKindEntitySceneryOrSource && def.MaxDurationMillis < drawMillis {
			return fmt.Errorf("world: water draw exceeds gather duration")
		}
	}
	if def, ok := b.manifestDefinition(contracts.ActionKindClear); ok && def.Target != contracts.ActionTargetKindScenery {
		return fmt.Errorf("world: clear must target scenery")
	}
	for _, sp := range b.manifest.Vegetation.Species {
		for _, y := range sp.Yields {
			if def, ok := b.manifestDefinition(contracts.ActionKindClear); ok && y.ClearReserve != nil && y.ClearReserve.DurationMs > int64(def.MaxDurationMillis) {
				return fmt.Errorf("world: %s product %s exceeds clear duration", sp.Slug, y.ItemType)
			}
			if def, ok := b.manifestDefinition(contracts.ActionKind(y.Mode)); ok && y.DurationMs > int64(def.MaxDurationMillis) {
				return fmt.Errorf("world: %s product %s exceeds %s duration", sp.Slug, y.ItemType, y.Mode)
			}
		}
	}
	kindOf := make(map[contracts.Slug]int)
	for k, kind := range b.manifest.Scenery {
		if kind.Species != nil && (kind.Gather != nil || kind.Clear != nil) {
			return fmt.Errorf("world: plant %s cannot also have static yields", kind.Kind)
		}
		if g := kind.Gather; g != nil {
			if _, err := contracts.Encode(*g); err != nil || g.DurationMillis <= 0 || len(g.Yields) != 1 || g.Yields[0].Quantity != 1 {
				return fmt.Errorf("world: %s needs a valid single-unit gather", kind.Kind)
			}
		}
		for _, id := range kind.AssetIDs {
			if _, dup := kindOf[id]; dup {
				return fmt.Errorf("world: asset %s is in two scenery kinds", id)
			}
			kindOf[id] = k
			asset, ok := b.assets[id]
			if !ok {
				return fmt.Errorf("world: scenery kind %s names unknown asset %s", kind.Kind, id)
			}
			if asset.blocks != kind.BlocksWalking {
				return fmt.Errorf("world: scenery kind %s says blocksWalking %v but asset %s blocksNavigation %v", kind.Kind, kind.BlocksWalking, id, asset.blocks)
			}
		}
		if def, ok := b.manifestDefinition(contracts.ActionKindClear); ok && kind.Clear != nil && kind.Clear.DurationMillis > def.MaxDurationMillis {
			return fmt.Errorf("world: clearing %s takes %d ms, longer than clear's %d", kind.Kind, kind.Clear.DurationMillis, def.MaxDurationMillis)
		}
		if def, ok := b.manifestDefinition(contracts.ActionKindGather); ok && kind.Gather != nil && kind.Gather.DurationMillis > def.MaxDurationMillis {
			return fmt.Errorf("world: gathering %s takes %d ms, longer than gather's %d", kind.Kind, kind.Gather.DurationMillis, def.MaxDurationMillis)
		}
	}
	b.propKinds = make([]int, len(b.props))
	for i, p := range b.props {
		if !sceneryIDPattern.MatchString(string(p.ID)) || i > 0 && compareScenery(b.props[i-1].ID, p.ID) >= 0 {
			return fmt.Errorf("world: scenery ids must be canonical and strictly ascending; prop %d has %q", i, p.ID)
		}
		if p.Cleared != nil || p.GathersLeft != nil {
			return fmt.Errorf("world: exported prop %s carries scenery state", p.ID)
		}
		k, ok := kindOf[p.AssetID]
		if !ok {
			return fmt.Errorf("world: prop %s asset %s has no scenery kind", p.ID, p.AssetID)
		}
		b.propKinds[i] = k
	}
	return nil
}

func compareScenery(a, b contracts.SceneryID) int {
	return blocks.ComparePlantKeys(contracts.PlantKey(a), contracts.PlantKey(b))
}

// propIndex finds a prop by its scenery ID.
func (b *Bundle) propIndex(id contracts.SceneryID) (int, bool) {
	return slices.BinarySearchFunc(b.props, id, func(p contracts.StaticProp, id contracts.SceneryID) int {
		return compareScenery(p.ID, id)
	})
}

// sceneryKind is prop's kind. It points into the bundle and is read-only.
func (b *Bundle) sceneryKind(prop int) *contracts.SceneryKind {
	return &b.manifest.Scenery[b.propKinds[prop]]
}

// sceneryPlant adopts one species-bound prop at its authored pivot.
// A declared founder overrides the default of a unique stage variant.
func (s *State) sceneryPlant(prop contracts.StaticProp, sp *speciesProfile) (plantRecord, error) {
	id := contracts.PlantKey(prop.ID)
	bed, err := plantSupport(s.volume.Spec(), contracts.Vec3{X: prop.X, Y: prop.Y, Z: prop.Z})
	if err != nil || !s.plantSoil(sp, bed) {
		return plantRecord{}, fmt.Errorf("world: invalid soil under %s", id)
	}
	f := s.bundle.founders[id]
	if f == nil {
		for _, st := range sp.Stages {
			if o := st.Opening; o != nil && slices.Contains(st.Assets, prop.AssetID) {
				if f != nil {
					return plantRecord{}, fmt.Errorf("world: ambiguous opening for %s", id)
				}
				f = &contracts.PlantFounder{OwnerID: id, Species: sp.Slug, Support: bed, Stage: st.Stage, AgeMs: o.AgeMs, ProgressPermille: o.ProgressPermille, ConditionPermille: o.ConditionPermille, Biomass: o.Biomass, NutrientReserve: o.NutrientReserve, Products: o.Products}
			}
		}
	}
	if f == nil || f.Species != sp.Slug || f.Support != bed || !slices.Contains(sp.stages[f.Stage].Assets, prop.AssetID) {
		return plantRecord{}, fmt.Errorf("world: invalid scenery founder %s", id)
	}
	return newPlant(*f, prop.AssetID, prop.Rotation), nil
}

// chunkOrigin is the lowest cell of chunk i.
func chunkOrigin(v *blocks.Volume, i int) Cell {
	w, _, d := v.Size()
	nx, nz := w/16, d/16
	return Cell{(i % nx) * 16, (i / (nx * nz)) * 16, (i / nx % nz) * 16}
}

// chunksIn lists, ascending, the chunks holding any cell of box inside v.
func chunksIn(v *blocks.Volume, box blockBox) []int {
	w, h, d := v.Size()
	lo := Cell{max(box.min.X, 0) >> 4, max(box.min.Y, 0) >> 4, max(box.min.Z, 0) >> 4}
	hi := Cell{min(box.max.X, w-1) >> 4, min(box.max.Y, h-1) >> 4, min(box.max.Z, d-1) >> 4}
	var out []int
	for cy := lo.Y; cy <= hi.Y; cy++ {
		for cz := lo.Z; cz <= hi.Z; cz++ {
			for cx := lo.X; cx <= hi.X; cx++ {
				out = append(out, v.ChunkOf(cx*16, cy*16, cz*16))
			}
		}
	}
	return out
}

// Adopted plants block walking through their current stem in plantMask.
// Only static blockers contribute to the terrain's standability index.
func staticBlocker(kind *contracts.SceneryKind) bool {
	return kind.Species == nil && kind.BlocksWalking
}

// staticChunk marks chunk i's cells of each uncleared static blocker.
// A chunk with none is nil.
func (b *Bundle) staticChunk(i int, cleared func(prop int) bool) *cellBits {
	o := chunkOrigin(b.start, i)
	var bits *cellBits
	for _, j := range b.propsByChunk[i] {
		if !staticBlocker(b.sceneryKind(int(j))) || cleared(int(j)) {
			continue
		}
		box := b.propBoxes[j]
		for y := max(box.min.Y, o.Y); y <= min(box.max.Y, o.Y+15); y++ {
			for z := max(box.min.Z, o.Z); z <= min(box.max.Z, o.Z+15); z++ {
				for x := max(box.min.X, o.X); x <= min(box.max.X, o.X+15); x++ {
					if bits == nil {
						bits = new(cellBits)
					}
					bits.mark(localCell(Cell{x, y, z}))
				}
			}
		}
	}
	return bits
}

func (s *State) findScenery(id contracts.SceneryID) (int, bool) {
	return slices.BinarySearchFunc(s.scenery, id, func(st sceneryState, id contracts.SceneryID) int {
		return compareScenery(st.ID, id)
	})
}

// sceneryOf is prop's overlay entry, or its bundle state when it has none.
// GathersLeft nil means the kind's full uses.
func (s *State) sceneryOf(prop int) sceneryState {
	id := s.bundle.props[prop].ID
	if i, ok := s.findScenery(id); ok {
		return s.scenery[i]
	}
	return sceneryState{ID: id}
}

func (s *State) isCleared(prop int) bool { return s.sceneryOf(prop).Cleared }

// gathersLeft is how many gathers prop has left: 0 for a kind without gather.
func (s *State) gathersLeft(prop int) int64 {
	g := s.bundle.sceneryKind(prop).Gather
	if g == nil {
		return 0
	}
	if left := s.sceneryOf(prop).GathersLeft; left != nil {
		return *left
	}
	return g.Uses
}

// sceneryChange is prop's state as blocks_changed carries it.
func (s *State) sceneryChange(prop int) contracts.SceneryChange {
	return contracts.SceneryChange{ID: s.bundle.props[prop].ID, Cleared: s.isCleared(prop), GathersLeft: s.gathersLeft(prop)}
}

// setScenery records prop's state, keeping the overlay canonical: no entry
// for a prop in its bundle state, and gathersLeft only while it differs from
// the kind's uses. Clones share the overlay, static occupancy and the index,
// so each is replaced, never written in place. Clearing or restoring a
// static blocker rebuilds static occupancy in each chunk its box
// touches, then refreshes the index pages that can see it.
func (s *State) setScenery(prop int, st sceneryState) {
	kind := s.bundle.sceneryKind(prop)
	st.ID = s.bundle.props[prop].ID
	st.GathersLeft = copyPtr(st.GathersLeft)
	if st.GathersLeft != nil && (kind.Gather == nil || *st.GathersLeft == kind.Gather.Uses) {
		st.GathersLeft = nil
	}
	was := s.isCleared(prop)
	i, found := s.findScenery(st.ID)
	overlay := slices.Clone(s.scenery)
	switch {
	case !st.Cleared && st.GathersLeft == nil:
		if found {
			overlay = slices.Delete(overlay, i, i+1)
		}
	case found:
		overlay[i] = st
	default:
		overlay = slices.Insert(overlay, i, st)
	}
	s.scenery = overlay
	s.invalidateProjection()
	if was != st.Cleared && staticBlocker(kind) {
		box := s.bundle.propBoxes[prop]
		s.static = slices.Clone(s.static)
		for _, c := range chunksIn(s.volume, box) {
			s.static[c] = s.bundle.staticChunk(c, s.isCleared)
		}
		s.refreshIndexBox(box)
	}
}

// restoreScenery accepts a checkpoint's overlay only in the canonical form
// setScenery keeps, then rebuilds static occupancy for the props it clears.
// It reports whether static occupancy differs from the bundle's.
func (s *State) restoreScenery(overlay []sceneryState) (bool, error) {
	var touched []int
	for i, st := range overlay {
		prop, ok := s.bundle.propIndex(st.ID)
		if !ok || i > 0 && compareScenery(overlay[i-1].ID, st.ID) >= 0 {
			return false, fmt.Errorf("world: scenery overlay has an unknown or unordered id %s", st.ID)
		}
		kind := s.bundle.sceneryKind(prop)
		if !st.Cleared && st.GathersLeft == nil || st.Cleared && kind.Clear == nil && kind.Species == nil ||
			st.GathersLeft != nil && (kind.Gather == nil || *st.GathersLeft < 0 || *st.GathersLeft >= kind.Gather.Uses) {
			return false, fmt.Errorf("world: invalid scenery state for %s", st.ID)
		}
		if st.Cleared && staticBlocker(kind) {
			touched = append(touched, chunksIn(s.volume, s.bundle.propBoxes[prop])...)
		}
	}
	s.scenery = overlay
	s.invalidateProjection()
	if len(touched) == 0 {
		return false, nil
	}
	slices.Sort(touched)
	s.static = slices.Clone(s.static)
	for _, c := range slices.Compact(touched) {
		s.static[c] = s.bundle.staticChunk(c, s.isCleared)
	}
	return true, nil
}

// refreshIndexBox rebuilds, from one copy of the page slice, every index page
// whose feet cells can see a static change inside box: a feet cell needs
// clearance at its own layer and the three above, so the box reaches three
// layers down.
func (s *State) refreshIndexBox(box blockBox) {
	box.min.Y = max(1, box.min.Y-3)
	s.refreshPages(chunksIn(s.volume, box))
}

// props serves the bundle's props with the overlay (I14): cleared only when
// true, gathersLeft only once a gather has used one.
func (s *State) props() []contracts.StaticProp {
	out := slices.Clone(s.bundle.props)
	for _, st := range s.scenery {
		i, _ := s.bundle.propIndex(st.ID)
		if st.Cleared {
			cleared := true
			out[i].Cleared = &cleared
		}
		out[i].GathersLeft = copyPtr(st.GathersLeft)
	}
	return out
}

// boxInReach reports whether the nearest point of box, in meters, lies within
// r of from.
func boxInReach(from contracts.Vec3, spec contracts.BlockVolumeSpec, box blockBox, r float64) bool {
	nearest := func(p, origin float64, lo, hi int) float64 {
		left := blockCoordinate(origin, float64(lo), spec.BlockMeters)
		right := blockCoordinate(origin, float64(hi+1), spec.BlockMeters)
		return min(max(p, left), right)
	}
	point := contracts.Vec3{
		X: nearest(from.X, spec.Origin.X, box.min.X, box.max.X),
		Y: nearest(from.Y, spec.Origin.Y, box.min.Y, box.max.Y),
		Z: nearest(from.Z, spec.Origin.Z, box.min.Z, box.max.Z),
	}
	return dist2(from, point) <= float64(r*r)
}

// A plant always owns its prepaid crop, even on an adopted prop or named
// entity. Only a non-plant node owns its resource component. The prop
// index is -1 for recruits and entities.
type harvestOwner struct {
	node  *contracts.Entity
	prop  int
	plant *plantRecord
	pivot contracts.Vec3
	box   blockBox
}

func (s *State) sceneryOwner(id contracts.SceneryID) (harvestOwner, contracts.ActionReasonCode) {
	i, exported := s.bundle.propIndex(id)
	if exported {
		if s.isCleared(i) {
			// The owner locates the refusal. See sceneryRefusal.
			p := s.bundle.props[i]
			return harvestOwner{prop: i, pivot: contracts.Vec3{X: p.X, Y: p.Y, Z: p.Z}, box: s.bundle.propBoxes[i]}, contracts.ActionReasonCodeAlreadyCleared
		}
		if s.bundle.sceneryKind(i).Species == nil {
			p := s.bundle.props[i]
			return harvestOwner{prop: i, pivot: contracts.Vec3{X: p.X, Y: p.Y, Z: p.Z}, box: s.bundle.propBoxes[i]}, ""
		}
	} else {
		i = -1
	}
	p, ok := s.plant(contracts.PlantKey(id))
	if !ok || !sceneryIDPattern.MatchString(string(id)) {
		return harvestOwner{}, contracts.ActionReasonCodeUnknownTarget
	}
	return harvestOwner{prop: i, plant: p, pivot: s.plantPivot(p.ID, p.Support), box: s.plantBox(p, s.bundle.species[p.Species].stages[p.Stage])}, ""
}

func (s *State) inHarvestReach(from contracts.Vec3, kind contracts.ActionKind, box blockBox) bool {
	def, ok := s.actionDefinition(kind)
	return ok && boxInReach(from, s.volume.Spec(), box, def.RangeMeters)
}

// Sight comes before reach, so a hidden target never reports its range.
func (s *State) checkHarvestReach(from contracts.Vec3, kind contracts.ActionKind, o harvestOwner) contracts.ActionReasonCode {
	if !s.seesPivot(from, o.pivot) {
		return contracts.ActionReasonCodeUnknownTarget
	}
	if !s.inHarvestReach(from, kind, o.box) {
		return contracts.ActionReasonCodeTargetOutOfRange
	}
	return ""
}

func (s *State) seesPivot(from, pivot contracts.Vec3) bool {
	vision := s.bundle.manifest.Perception.VisionRangeMeters
	return dist2(from, pivot) <= float64(vision*vision) && s.visiblePivot(s.eyePosition(from), pivot)
}

// A cleared prop is recognizable only where its former pivot is in view.
// Elsewhere it refuses like an unknown ID.
func (s *State) sceneryRefusal(from contracts.Vec3, o harvestOwner, why contracts.ActionReasonCode) contracts.ActionReasonCode {
	if why == contracts.ActionReasonCodeAlreadyCleared && !s.seesPivot(from, o.pivot) {
		return contracts.ActionReasonCodeUnknownTarget
	}
	return why
}

func sceneryTarget(s *State, cmd contracts.ActionCommand) *contracts.Vec3 {
	owner, why := s.sceneryOwner(cmd.Action.ClearParams.SceneryID)
	if why != "" {
		return nil
	}
	return &owner.pivot
}

type sceneryPlan struct {
	owner    harvestOwner
	duration int64
	items    []contracts.ItemStack
	changes  []contracts.InventoryChangedEvent
}

func (s *State) checkScenery(actor *contracts.Entity, cmd contracts.ActionCommand) (sceneryPlan, contracts.ActionReasonCode) {
	var plan sceneryPlan
	o, why := s.sceneryOwner(cmd.Action.ClearParams.SceneryID)
	if why != "" {
		return plan, s.sceneryRefusal(actor.Transform.Position, o, why)
	}
	// Sight comes before the kind, so a hidden rock refuses like an unknown ID.
	if why = s.checkHarvestReach(actor.Transform.Position, contracts.ActionKindClear, o); why != "" {
		return plan, why
	}
	if o.plant == nil && s.bundle.sceneryKind(o.prop).Clear == nil {
		return plan, contracts.ActionReasonCodeNotClearable
	}
	plan.owner = o
	var yields []contracts.ItemStack
	if p := o.plant; p != nil {
		yields, plan.duration = p.clearOffer(s.bundle.species[p.Species])
		if len(yields) == 0 {
			return plan, contracts.ActionReasonCodeNotClearable
		}
	} else {
		clear := s.bundle.sceneryKind(o.prop).Clear
		yields, plan.duration = clear.Yields, int64(clear.DurationMillis)
	}
	plan.items, plan.changes, why = s.planTransfer(actor, nil, yields)
	return plan, why
}

func (a activeAction) admitScenery(s *State, actor *contracts.Entity, cmd contracts.ActionCommand) (int64, contracts.ActionReasonCode) {
	plan, why := s.checkScenery(actor, cmd)
	if why != "" {
		return 0, why
	}
	var target contracts.Slug
	if p := plan.owner.plant; p != nil {
		target = p.Species
	} else {
		target = s.bundle.sceneryKind(plan.owner.prop).Kind
	}
	return a.harvestDuration(s, actor, cmd, plan.owner, target, plan.duration)
}

func completeScenery(s *State, actor *contracts.Entity, cmd contracts.ActionCommand, out *StepOutput) contracts.ActionReasonCode {
	plan, why := s.checkScenery(actor, cmd)
	if why != "" {
		return why
	}
	o := plan.owner
	var edits *contracts.PlantEdits
	if o.plant != nil {
		id := cmd.Action.ClearParams.SceneryID
		if err := s.clearPlant(id); err != nil {
			out.Err = err
			return contracts.ActionReasonCodeInternalError
		}
		edits = newPlantPart()
		edits.Removed = append(edits.Removed, contracts.PlantKey(id))
	} else {
		st := s.sceneryOf(o.prop)
		st.Cleared = true
		s.setScenery(o.prop, st)
	}
	s.commitInventory(actor, plan.items)
	var overlay []contracts.SceneryChange
	if o.prop >= 0 {
		overlay = []contracts.SceneryChange{s.sceneryChange(o.prop)}
	}
	e := s.blocksChanged(contracts.BlockChangeCauseClear, nil, overlay)
	e.Plants = edits
	emitBlocksChanged(out, cmd, e)
	s.emitInventory(out, cmd, plan.changes)
	return ""
}
