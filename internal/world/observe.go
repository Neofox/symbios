package world

import (
	"cmp"
	"fmt"
	"math"
	"math/bits"
	"slices"

	"symbios/generated/go/contracts"
)

// Observe projects what one creature perceives at the current tick (O1). It
// is bounded and deterministic, and never scans the whole volume:
//   - blocks.nearby checks cells within both reach and vision, at most
//     11³ with 2.5 m reach and 0.5 m blocks;
//   - blocks.nearest walks only the index pages of the chunks within vision;
//   - water reads the top-liquid index of at most 73 × 73 block columns;
//   - scenery is one pass over the props and recruits, visibleEntities one pass
//     over the entities.
//
// Sight tests are bounded by each candidate's distance from the eye.
// Distance ties break by volume index or ID. The environment is sampled
// at the creature's feet. recentEvents and knownPlaces
// stay empty until a scheduler feeds them. The result shares no memory with s.
func Observe(s *State, creature contracts.EntityID) (contracts.Observation, error) {
	obs, _, err := observe(s, creature)
	return obs, err
}

// Schema caps of the observation's lists.
const (
	maxNearbyBlocks    = 64
	maxNearestBlocks   = 32
	maxPlaceable       = 64
	maxObservedScenery = 16
	maxVisibleEntities = 64
	maxActionTargets   = 32
	maxLabelRunes      = 60
)

// observeCost counts what one observation reads, for the bound tests.
// CellReads is the number of distinct cells whose material the nearby scan
// reads: cells within reach and vision and their face neighbours. Pages is
// the number of index pages the nearest walk visits; it checks the exposed
// diggable blocks on them. Props is the number of props the
// scenery pass examines.
type observeCost struct{ CellReads, Pages, Props, WaterColumns int }

func observe(s *State, id contracts.EntityID) (contracts.Observation, observeCost, error) {
	var cost observeCost
	e := s.entities[id]
	if e == nil || e.Kind != contracts.EntityKindCreature || e.Creature == nil {
		return contracts.Observation{}, cost, fmt.Errorf("world: %s is not a creature", id)
	}
	from := e.Transform.Position
	feet, ok := cellAt(s.volume, from)
	if !ok {
		return contracts.Observation{}, cost, fmt.Errorf("world: creature %s stands outside the block volume", id)
	}
	self := copyEntity(*e)
	env, _ := s.EnvironmentForRegion(s.weatherRegionAt(feet.X, feet.Z))
	spec := s.volume.Spec()
	visible := s.visibleEntities(self)
	obs := contracts.Observation{
		WorldID: s.WorldID, CreatureID: id, Tick: s.Tick, SimMillis: s.SimMillis(),
		Self: contracts.SelfState{Transform: self.Transform, Body: *self.Creature, Inventory: self.Inventory, Activity: self.Activity, Warmth: s.feltWarmth(e)},
		Blocks: contracts.ObservedBlocks{Origin: spec.Origin, BlockMeters: spec.BlockMeters,
			Cell: contracts.BlockPos{X: int64(feet.X), Y: int64(feet.Y), Z: int64(feet.Z)}, Placeable: s.placeable(e)},
		Water:           []contracts.ObservedWater{},
		VisibleEntities: visible,
		KnownPlaces:     []contracts.KnownPlace{},
		RecentEvents:    []contracts.EventRef{},
		Environment:     env,
	}
	if s.unread() > 0 && s.hasLetterBox() {
		obs.LetterBell = new(true)
	}
	obs.Blocks.Nearby, cost.CellReads = s.nearbyBlocks(from)
	obs.Blocks.Nearest, cost.Pages = s.nearestMaterials(from)
	obs.Scenery, cost.Props = s.observedScenery(&self)
	obs.Water, cost.WaterColumns = s.observedWater(from, feet)
	banks := s.projectWaterSources(e, obs.Water)
	s.projectCasts(e, obs.Water)
	workshop, stations, hand := s.workshopView(e, visible)
	obs.Workshop = &workshop
	obs.AvailableActions = s.availableActions(e, &obs, banks, stations, hand)
	return obs, cost, nil
}

// dist2 is the squared distance between a and b. Each square is rounded on
// its own, which forbids fusing it into the sum (Go spec, floating-point
// operators), so every platform computes the same value.
func dist2(a, b contracts.Vec3) float64 {
	dx, dy, dz := b.X-a.X, b.Y-a.Y, b.Z-a.Z
	return float64(dx*dx) + float64(dy*dy) + float64(dz*dz)
}

// volumeIndex orders cells x first, then z, then y.
func (s *State) volumeIndex(c Cell) int {
	w, _, d := s.volume.Size()
	return c.X + w*(c.Z+d*c.Y)
}

// cellsWithin is the box of cells whose centre can lie within r of p, clamped
// to the volume. Each axis spans at most floor(2r / blockMeters) + 1 cells.
func (s *State) cellsWithin(p contracts.Vec3, r float64) (lo, hi Cell) {
	spec := s.volume.Spec()
	w, h, d := s.volume.Size()
	axis := func(p, origin float64, n int) (int, int) {
		a := int(math.Ceil((p-r-origin)/spec.BlockMeters - 0.5))
		b := int(math.Floor((p+r-origin)/spec.BlockMeters - 0.5))
		return max(a, 0), min(b, n-1)
	}
	lo.X, hi.X = axis(p.X, spec.Origin.X, w)
	lo.Y, hi.Y = axis(p.Y, spec.Origin.Y, h)
	lo.Z, hi.Z = axis(p.Z, spec.Origin.Z, d)
	return lo, hi
}

// reachMeters is the longest reach of an action on a block or bed.
func (s *State) reachMeters() float64 {
	reach := 0.0
	for _, kind := range []contracts.ActionKind{contracts.ActionKindDig, contracts.ActionKindBuildBlock, contracts.ActionKindPlant, contracts.ActionKindWater} {
		if def, ok := s.actionDefinition(kind); ok {
			reach = max(reach, def.RangeMeters)
		}
	}
	return reach
}

// solid reports whether material m is a block a creature can dig into or
// build against: ground, building or bedrock.
func (s *State) solid(m uint16) bool {
	switch s.volume.Category(m) {
	case contracts.BlockCategoryGround, contracts.BlockCategoryBuilding, contracts.BlockCategoryBedrock:
		return true
	}
	return false
}

// nearbyBlocks lists visible solids whose centres lie within both reach and
// vision. Each has an air or fluid face neighbour inside the volume. It
// takes the first 64, nearest first, then by volume index, and reports how
// many distinct cells it read. Reads are memoized over the box grown by one
// cell, which holds every face neighbour.
func (s *State) nearbyBlocks(from contracts.Vec3) ([]contracts.ObservedBlock, int) {
	eye := s.eyePosition(from)
	radius := min(s.reachMeters(), s.bundle.manifest.Perception.VisionRangeMeters)
	spec := s.volume.Spec()
	lo, hi := s.cellsWithin(from, radius)
	nx, ny, nz := hi.X-lo.X+3, hi.Y-lo.Y+3, hi.Z-lo.Z+3
	if nx < 3 || ny < 3 || nz < 3 {
		return []contracts.ObservedBlock{}, 0
	}
	memo := make([]int32, nx*ny*nz) // the material plus one; zero is unread
	reads := 0
	at := func(c Cell) uint16 {
		i := (c.X - lo.X + 1) + nx*((c.Z-lo.Z+1)+nz*(c.Y-lo.Y+1))
		if memo[i] == 0 {
			memo[i] = int32(s.volume.At(c.X, c.Y, c.Z)) + 1
			reads++
		}
		return uint16(memo[i] - 1)
	}
	exposed := func(c Cell) bool {
		for _, f := range faces {
			n := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
			if !s.volume.Inside(n.X, n.Y, n.Z) {
				continue
			}
			switch s.volume.Category(at(n)) {
			case contracts.BlockCategoryAir, contracts.BlockCategoryFluid:
				return true
			}
		}
		return false
	}
	type ranked struct {
		block contracts.ObservedBlock
		dist  float64
		index int
	}
	var found []ranked
	for y := lo.Y; y <= hi.Y; y++ {
		for z := lo.Z; z <= hi.Z; z++ {
			for x := lo.X; x <= hi.X; x++ {
				c := Cell{x, y, z}
				p := contracts.BlockPos{X: int64(x), Y: int64(y), Z: int64(z)}
				if !blockInReach(from, spec, p, radius) {
					continue
				}
				m := at(c)
				if !s.solid(m) || !exposed(c) || !s.lineOfSight(eye, c) {
					continue
				}
				found = append(found, ranked{contracts.ObservedBlock{B: p, Material: s.bundle.manifest.Blocks.Materials[m].Slug},
					dist2(from, blockCentreOf(spec, p)), s.volumeIndex(c)})
			}
		}
	}
	slices.SortFunc(found, func(a, b ranked) int { return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(a.index, b.index)) })
	out := make([]contracts.ObservedBlock, 0, min(len(found), maxNearbyBlocks))
	for _, r := range found[:min(len(found), maxNearbyBlocks)] {
		r.block.GroundCondition = s.groundCondition(eye, cellOf(r.block.B))
		r.block.SnowCover = s.snowCoverAt(cellOf(r.block.B))
		out = append(out, r.block)
	}
	return out, reads
}

// snowCoverAt is the cue of a block that is the exposed top bed of a patch at
// level 1 or 2: the patch's level, not the single bed's. Buried beds, beds
// under a liquid and bare patches have none.
func (s *State) snowCoverAt(bed Cell) *contracts.SnowCover {
	p := s.fieldPatchAt(bed.X, bed.Z)
	if p == nil || p.CoverLevel == 0 {
		return nil
	}
	i, ok := slices.BinarySearchFunc(p.terrain, bed, compareSurface)
	if !ok || p.sheltered(i) {
		return nil
	}
	if y, _ := s.liquids.index.top(bed.X, bed.Z); y >= bed.Y {
		return nil
	}
	cover := contracts.SnowCoverDusting
	if p.CoverLevel == 2 {
		cover = contracts.SnowCoverDeep
	}
	return &cover
}

// A visible side alone reveals no moisture on the surface above. Missing
// soil is distinct from dry soil. Standing water can cover either.
func (s *State) groundCondition(eye contracts.Vec3, bed Cell) *contracts.GroundCondition {
	if !s.sightRay(eye, bed, Cell{Y: 1}) {
		return nil
	}
	f, ok := s.FieldAt(bed)
	if !ok {
		return nil
	}
	if f.ExposureDepthMM() > 0 {
		return new(contracts.GroundConditionStandingWater)
	}
	if !f.HasSoil {
		return nil
	}
	// Match the moisture bands roots experience, including credited μL.
	fill := (f.WaterML*1000 + f.WaterRemainderUL) / f.CapacityML
	switch {
	case fill < 200:
		return new(contracts.GroundConditionDry)
	case fill >= 950:
		return new(contracts.GroundConditionSaturated)
	default:
		return new(contracts.GroundConditionDamp)
	}
}

// nearestMaterials checks only the exposure pages within vision. A visible
// winner rules out any cell of its material that ranks behind it. Select
// the closest winners before publishing in slug order.
func (s *State) nearestMaterials(from contracts.Vec3) ([]contracts.NearestMaterial, int) {
	eye := s.eyePosition(from)
	vision := s.bundle.manifest.Perception.VisionRangeMeters
	spec := s.volume.Spec()
	materials := s.bundle.manifest.Blocks.Materials
	type best struct {
		block contracts.NearestMaterial
		dist  float64
		index int
	}
	nearest := make([]best, len(materials))
	pages := 0
	lo, hi := s.cellsWithin(from, vision)
	if lo.X > hi.X || lo.Y > hi.Y || lo.Z > hi.Z {
		return []contracts.NearestMaterial{}, 0
	}
	for cy := lo.Y >> 4; cy <= hi.Y>>4; cy++ {
		for cz := lo.Z >> 4; cz <= hi.Z>>4; cz++ {
			for cx := lo.X >> 4; cx <= hi.X>>4; cx++ {
				i := s.volume.ChunkOf(cx<<4, cy<<4, cz<<4)
				pages++
				page := s.exposure[i]
				if page == nil {
					continue
				}
				o := chunkOrigin(s.volume, i)
				for word, set := range page {
					for ; set != 0; set &= set - 1 {
						local := (word << 6) | bits.TrailingZeros64(set) // blocks.CellIndex order: x, then z, then y
						c := Cell{o.X + (local & 15), o.Y + (local >> 8), o.Z + ((local >> 4) & 15)}
						p := posOf(c)
						d := dist2(from, blockCentreOf(spec, p))
						if d > float64(vision*vision) {
							continue
						}
						m := s.volume.At(c.X, c.Y, c.Z)
						index := s.volumeIndex(c)
						b := &nearest[m]
						if (b.block.Material == "" || d < b.dist || d == b.dist && index < b.index) && s.lineOfSight(eye, c) {
							*b = best{contracts.NearestMaterial{Material: materials[m].Slug, B: p}, d, index}
						}
					}
				}
			}
		}
	}
	winners := slices.DeleteFunc(nearest, func(b best) bool { return b.block.Material == "" })
	if len(winners) > maxNearestBlocks {
		slices.SortFunc(winners, func(a, b best) int { return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(a.index, b.index)) })
		winners = winners[:maxNearestBlocks]
	}
	out := make([]contracts.NearestMaterial, len(winners))
	for i, b := range winners {
		out[i] = b.block
	}
	slices.SortFunc(out, func(a, b contracts.NearestMaterial) int { return cmp.Compare(a.Material, b.Material) })
	return out, pages
}

// Rank visible pivots before deriving obtainable products. Never enumerate
// an adopted prop twice or expose a named entity as scenery.
func (s *State) observedScenery(actor *contracts.Entity) ([]contracts.ObservedScenery, int) {
	from := actor.Transform.Position
	eye := s.eyePosition(from)
	vision := s.bundle.manifest.Perception.VisionRangeMeters
	type ranked struct {
		id   contracts.SceneryID
		dist float64
	}
	var found []ranked
	add := func(id contracts.SceneryID, pivot contracts.Vec3) {
		d := dist2(from, pivot)
		if d <= float64(vision*vision) && s.visiblePivot(eye, pivot) {
			found = append(found, ranked{id, d})
		}
	}
	for i, p := range s.bundle.props {
		if !s.isCleared(i) {
			add(p.ID, contracts.Vec3{X: p.X, Y: p.Y, Z: p.Z})
		}
	}
	// Recruits sort after every named owner and export, including tombstones.
	first, _ := s.plants.index(contracts.PlantKey(fmt.Sprintf("scn_%06d", s.bundle.firstPlantOrdinal())))
	recruits := s.plants.Records[first:]
	for i := range recruits {
		p := &recruits[i]
		add(contracts.SceneryID(p.ID), s.plantPivot("", p.Support))
	}
	slices.SortFunc(found, func(a, b ranked) int { return cmp.Or(cmp.Compare(a.dist, b.dist), compareScenery(a.id, b.id)) })
	limit := min(len(found), maxObservedScenery)
	out := make([]contracts.ObservedScenery, 0, limit)
	for _, r := range found[:limit] {
		o, why := s.sceneryOwner(r.id)
		if why != "" {
			continue
		}
		sc := contracts.ObservedScenery{ID: r.id, Position: o.pivot}
		if o.prop >= 0 {
			k := s.bundle.sceneryKind(o.prop)
			sc.Kind = k.Kind
			if len(k.AssetIDs) > 1 && k.Species == nil {
				sc.Looks = new(s.bundle.props[o.prop].AssetID)
			}
		} else {
			sc.Kind = o.plant.Species
		}
		if p := o.plant; p != nil {
			sc.Stage, sc.Condition = new(p.Stage), new(plantCondition(p.ConditionPermille))
		}
		if s.inHarvestReach(from, contracts.ActionKindClear, o.box) {
			target := sc.Kind
			var yields []contracts.ItemStack
			if p := o.plant; p != nil {
				target = p.Species
				yields, _ = p.clearOffer(s.bundle.species[p.Species])
			} else if clear := s.bundle.sceneryKind(o.prop).Clear; clear != nil {
				yields = clear.Yields
			}
			if len(yields) > 0 && s.hasHarvestTool(actor, contracts.ActionKindClear, target) {
				_, _, why := s.planTransfer(actor, nil, yields)
				sc.Clearable = why == ""
			}
		}
		if o.plant != nil || s.bundle.sceneryKind(o.prop).Gather != nil {
			sc.Products, sc.Gatherable = s.observeGather(actor, o)
		}
		out = append(out, sc)
	}
	return out, len(s.bundle.props) + len(recruits)
}

// The caller already checked sight and the observation cap. List only
// obtainable products in reach, ordered like the prepaid stock. A target
// is usable if at least one of its one-unit offers fits the inventory.
func (s *State) observeGather(actor *contracts.Entity, o harvestOwner) ([]contracts.PlantProduct, bool) {
	if !s.inHarvestReach(actor.Transform.Position, contracts.ActionKindGather, o.box) {
		return nil, false
	}
	fits := func(stock contracts.ItemStack) bool {
		_, _, why := s.planTransfer(actor, nil, []contracts.ItemStack{stock})
		return why == ""
	}
	if o.plant == nil {
		stock, _, why := o.gatherOffer(s, "", 1)
		if why != "" || !s.hasHarvestTool(actor, contracts.ActionKindGather, stock.ItemType) {
			return nil, false
		}
		if o.node != nil {
			// Named resources already expose their own resource and fill.
			return nil, fits(stock)
		}
		g := s.bundle.sceneryKind(o.prop).Gather
		fill := observedResource(&contracts.ResourceNode{Quantity: s.gathersLeft(o.prop), MaxQuantity: g.Uses}).Fill
		return []contracts.PlantProduct{{ItemType: stock.ItemType, Fill: fill}}, fits(stock)
	}
	var products []contracts.PlantProduct
	gatherable := false
	p := o.plant
	sp := s.bundle.species[p.Species]
	for _, stock := range p.Products {
		y := sp.yields[stock.ItemType]
		offer, _, why := p.gatherOffer(sp, stock.ItemType, 1)
		if why != "" || !s.hasHarvestTool(actor, contracts.ActionKindGather, stock.ItemType) {
			continue
		}
		reserved, _ := structuralStock(y, y.Quantity)
		fill := observedResource(&contracts.ResourceNode{Quantity: stock.Quantity - reserved, MaxQuantity: y.Quantity - reserved}).Fill
		products = append(products, contracts.PlantProduct{ItemType: stock.ItemType, Fill: fill})
		gatherable = gatherable || fits(offer)
	}
	return products, gatherable
}

// observedResource uses the same fill bands as the rendered resource.
func observedResource(r *contracts.ResourceNode) *contracts.ObservedResource {
	if r == nil {
		return nil
	}
	fill := contracts.ResourceFillPartial
	switch {
	case r.Quantity == 0:
		fill = contracts.ResourceFillEmpty
	case 5*r.Quantity > 3*max(1, r.MaxQuantity):
		fill = contracts.ResourceFillFull
	}
	return &contracts.ObservedResource{ResourceType: r.ResourceType, Fill: fill}
}

// A new placement or a visiting boat must be discovered. Require a sighting
// before resolving a guessed ID, including the observation's rank limit.
// This only gates new commands. A walk may temporarily lose its target.
func (s *State) hiddenPlacement(actor *contracts.Entity, id *contracts.EntityID) bool {
	if id == nil {
		return false
	}
	e := s.Entity(*id)
	return e != nil && (e.PlacedItemType != nil || e.Trade != nil) && !slices.ContainsFunc(s.visibleEntities(*actor), func(v contracts.ObservedEntity) bool { return v.EntityID == *id })
}

// visibleEntities lists every other entity within vision of self, nearest
// first, then by ID, at most the manifest's maxVisibleEntities. A distance is
// rounded to the centimetre.
func (s *State) visibleEntities(self contracts.Entity) []contracts.ObservedEntity {
	rules := s.bundle.manifest.Perception
	from := self.Transform.Position
	eye := s.eyePosition(from)
	type ranked struct {
		entity contracts.ObservedEntity
		dist   float64
	}
	var found []ranked
	s.Each(func(e *contracts.Entity) {
		d := dist2(from, e.Transform.Position)
		if e.ID == self.ID || d > float64(rules.VisionRangeMeters*rules.VisionRangeMeters) || !s.visiblePivot(eye, e.Transform.Position) {
			return
		}
		if e.Kind == contracts.EntityKindFlora {
			e = new(s.projectedEntity(e))
		}
		label := []rune(string(e.AssetID))
		if e.PlacedItemType != nil {
			label = []rune(string(*e.PlacedItemType)) // it lies there as what one can pick up
		}
		if e.Label != nil {
			label = []rune(*e.Label)
		}
		affordances := append([]contracts.ActionKind{}, e.Affordances...)
		var animal *contracts.AnimalBody
		if e.Animal != nil {
			animal = new(*e.Animal)
		}
		var growth *contracts.ObservedGrowth
		if e.Growth != nil {
			growth = &contracts.ObservedGrowth{Stage: e.Growth.Stage}
		}
		found = append(found, ranked{contracts.ObservedEntity{EntityID: e.ID, Kind: e.Kind, Label: string(label[:min(len(label), maxLabelRunes)]),
			Position: e.Transform.Position, DistanceMeters: math.Round(math.Sqrt(d)*100) / 100, Affordances: affordances,
			Resource: observedResource(e.Resource), Growth: growth, Animal: animal}, d})
	})
	slices.SortFunc(found, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(a.entity.EntityID, b.entity.EntityID))
	})
	limit := max(0, min(len(found), int(rules.MaxVisibleEntities), maxVisibleEntities))
	out := make([]contracts.ObservedEntity, 0, limit)
	for _, r := range found[:limit] {
		e := s.Entity(r.entity.EntityID)
		if e.PlacedItemType != nil {
			if _, station := s.bundle.workshop.stations[*e.PlacedItemType]; station {
				state := contracts.ObservedStationStateIdle
				if e.Job != nil {
					state = contracts.ObservedStationState(e.Job.State)
				}
				r.entity.StationState = &state
			}
			r.entity.Bears = slices.Clone(s.bears(e))
			r.entity.WorkTitle = workTitle(e.Work)
			r.entity.Holds, r.entity.FreeSlots = s.looksInto(&self, e)
			if s.letterBox(e) {
				r.entity.UnreadLetters = new(int64(s.unread()))
			}
		}
		if e.Restoration != nil {
			r.entity.Restoration = new(copyRestoration(*e.Restoration))
			if at := s.bundle.restorations[e.AssetID]; r.dist <= hintMeters*hintMeters {
				r.entity.Hint = s.bundle.manifest.Restorations[at.rule].Stages[at.stage].Hint
			}
		}
		if e.Trade != nil {
			r.entity.Trade = new(copyTrade(*e.Trade))
		}
		if root, ok := s.RootAt(r.entity.EntityID); ok {
			r.entity.PlantCondition = new(plantCondition(root.ConditionPermille))
		}
		if r.entity.Kind == contracts.EntityKindFlora || holdsResource(s.entities[r.entity.EntityID]) {
			usable := false
			if o, why := s.gatherOwner(&contracts.GatherParams{TargetEntityID: &r.entity.EntityID}); why == "" {
				r.entity.Products, usable = s.observeGather(&self, o)
			}
			r.entity.Gatherable = &usable
		}
		out = append(out, r.entity)
	}
	return out
}

// placeable lists, by slug, the carried item types that build_block accepts.
func (s *State) placeable(actor *contracts.Entity) []contracts.Slug {
	inv := actor.Inventory
	out := []contracts.Slug{}
	if inv == nil {
		return out
	}
	for _, it := range inv.Items {
		if _, ok := materialForItem(s.bundle.manifest.Blocks, it.ItemType); !ok || slices.Contains(out, it.ItemType) {
			continue
		}
		if _, _, why := s.planDebitOne(actor, it.ItemType); why == "" {
			out = append(out, it.ItemType)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), maxPlaceable)]
}

// ImplementsAction reports handler coverage independently of the
// manifest and the creature's current observation.
func ImplementsAction(kind contracts.ActionKind) bool {
	_, ok := (activeAction{Kind: kind}).handler()
	return ok
}

// Keep dig/build and scenery capabilities for multi-step decisions, even
// with no immediate target. A dig may yield the block to build. The
// individual choices always come from this capped observation.
func (s *State) availableActions(actor *contracts.Entity, obs *contracts.Observation, banks []contracts.WaterBodyID, stations []contracts.EntityID, hand bool) []contracts.AvailableAction {
	visible, nearby := obs.VisibleEntities, obs.Blocks.Nearby
	out := []contracts.AvailableAction{}
	for _, kind := range contracts.ActionKindValues {
		if _, defined := s.actionDefinition(kind); !defined || !ImplementsAction(kind) {
			continue
		}
		targets := []contracts.EntityID{}
		usable := true
		switch kind {
		case contracts.ActionKindPlace:
			usable = len(obs.Workshop.Objects) > 0
		case contracts.ActionKindPickUp:
			targets = s.pickUpTargets(actor, visible)
			usable = len(targets) > 0
		case contracts.ActionKindInscribe, contracts.ActionKindPostLetter, contracts.ActionKindPutIn, contracts.ActionKindTakeOut:
			for _, e := range visible {
				if slices.Contains(e.Affordances, kind) && len(targets) < maxActionTargets {
					if box, err := s.bundle.entityBox(*s.Entity(e.EntityID)); err == nil && s.inHarvestReach(actor.Transform.Position, kind, box) {
						targets = append(targets, e.EntityID)
					}
				}
			}
			usable = len(targets) > 0
		case contracts.ActionKindHandleAnimal:
			for _, e := range visible {
				if e.Animal != nil && e.DistanceMeters <= throwWithin && len(targets) < maxActionTargets {
					targets = append(targets, e.EntityID)
				}
			}
			usable = len(targets) > 0
		case contracts.ActionKindPlay:
			usable = actor.Inventory != nil && slices.ContainsFunc(actor.Inventory.Items, func(i contracts.ItemStack) bool { return s.bundle.instrument(i.ItemType) })
		case contracts.ActionKindFish:
			usable = slices.ContainsFunc(obs.Water, func(w contracts.ObservedWater) bool { return w.Cast != nil })
		case contracts.ActionKindBreakIce:
			usable = s.canBreakIce(actor, obs.Water)
		case contracts.ActionKindCraft:
			targets = stations
			usable = hand || len(targets) > 0
		case contracts.ActionKindPlant:
			usable = s.canPlantNearby(actor, nearby)
		case contracts.ActionKindWater:
			targets, usable = s.wateringTargets(actor, visible, nearby)
		case contracts.ActionKindMoveTo, contracts.ActionKindGather:
			for _, e := range visible {
				if kind == contracts.ActionKindGather && (e.Gatherable == nil || !*e.Gatherable) {
					continue
				}
				targets = append(targets, e.EntityID)
				if len(targets) == maxActionTargets {
					break
				}
			}
		default:
			if isPersonal(kind) {
				targets, usable = s.personalTargets(actor, kind, visible, banks)
			}
		}
		if usable {
			out = append(out, contracts.AvailableAction{Kind: kind, TargetEntityIDs: targets})
		}
	}
	return out
}
