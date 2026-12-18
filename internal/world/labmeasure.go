package world

import (
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// LabTickReading separates withdrawals observed at the roots this tick from
// the cumulative credits of the water and nutrient ledgers.
type LabTickReading struct {
	Work                                                  FieldWork
	WaterResidualML, WaterResidualUL, NutrientResidual    int64
	RootWaterML, RootNutrients, UptakeML, UptakeNutrients int64
	ReturnedNutrients                                     int64
	MaxWaitTicks                                          contracts.Tick
	CapacityLimited                                       bool
	Delay                                                 *LabCapacityDelay
	ActivePatches, QueuedSeeds                            int
	OpeningCarriedML, CarriedML, DrawnML                  int64
	ConsumedML, IrrigatedML                               int64
	FiniteML, FiniteNetML                                 int64
}

type LabGround struct {
	FieldSample
	Status            string
	Material          contracts.BlockMaterialSlug
	Wet, RainReceiver bool
	Body              contracts.WaterBodyID
	Region            contracts.WeatherRegion
}

func (s *State) LabGroundAt(bed Cell) LabGround {
	if !s.volume.Inside(bed.X, bed.Y, bed.Z) {
		return LabGround{Status: "outside"}
	}
	sample, ok := s.FieldAt(bed)
	if !ok {
		return LabGround{Status: "unknown"}
	}
	g := LabGround{FieldSample: sample, Status: "ok", Material: s.material(bed).Slug, Wet: s.volume.Wet(bed.X, bed.Y, bed.Z), Region: s.weatherRegionAt(bed.X, bed.Z)}
	rain, known := s.rainSurface(bed.X, bed.Z)
	g.RainReceiver = known && rain == bed
	slot := s.liquids.index.slotAt(Cell{bed.X, bed.Y + 1, bed.Z})
	if slot != 0 {
		g.Body = s.liquids.index.idOf(slot)
	}
	return g
}

// LabGroundwater is a reading of the groundwater under a bed. HeadMM is
// its patch's head, BedTopMM the bed's top. GroundML and CapacityML are the
// patch's stock and capacity. Seeps is whether the patch would seep onto
// Outlet now, its head above the outlet's level OutletMM. Faces counts the
// patch's seepage faces with a body that could receive baseflow now.
type LabGroundwater struct {
	HeadMM, BedTopMM, GroundML, CapacityML int64
	Outlet                                 Cell
	OutletMM                               int64
	Seeps                                  bool
	Faces                                  int64
}

// LabGroundwaterReader returns a reader of the groundwater under beds of the
// current state; use it before the state steps again. It reads nothing
// back into the state.
func (s *State) LabGroundwaterReader() func(bed Cell) (LabGroundwater, bool) {
	land := s.landBodies()
	return func(bed Cell) (LabGroundwater, bool) {
		p, _ := s.fieldColumn(bed.X, bed.Z)
		if p == nil || len(p.ground.beds) == 0 || p.groundCapacityML == 0 {
			return LabGroundwater{}, false
		}
		head := p.headMM()
		r := LabGroundwater{HeadMM: head, BedTopMM: s.liquids.index.bottom(bed.Y + 1), GroundML: p.GroundML, CapacityML: p.groundCapacityML}
		r.Outlet, r.OutletMM = s.seepOutlet(p)
		r.Seeps = r.OutletMM < head
		for _, f := range s.seepageFaces(p, head, land) {
			r.Faces += f.faces
		}
		return r, true
	}
}

func (s *State) LabTickReading() LabTickReading {
	var a LabTickReading
	f := s.fields
	a.ReturnedNutrients = f.ReturnedNutrients
	a.ActivePatches = len(f.Active)
	a.QueuedSeeds = len(f.Surface.Seeds) - f.Surface.Cursor
	a.UptakeML, a.UptakeNutrients = f.UptakeML, f.UptakeNutrients
	cadence := contracts.Tick((SoilSystem{}).Cadence(s))
	if s.Tick > 0 && s.Tick%cadence == 0 {
		a.RootWaterML, a.RootNutrients = s.plants.removedWaterML, s.plants.removedNutrients
		for _, r := range s.plants.Records {
			a.RootWaterML += r.WaterUptakeML
			a.RootNutrients += r.NutrientsTaken
		}
	}
	a.MaxWaitTicks, a.Delay = s.poolWait()
	a.Work = s.fieldWork(a.MaxWaitTicks)
	a.CapacityLimited = a.Delay != nil
	l := s.LiquidLedger("water")
	a.FiniteNetML = (l.InputIn + l.SpringOut + l.SeaOut - l.SeaIn + l.FieldIn - l.FieldOut - l.DrawOut) * 1000
	for _, id := range s.liquids.index.byID {
		b := id.slot
		if s.liquids.index.liquidOf(b) == s.bundle.fields.water && !fixedLevel(s.liquids.index.kindOf(b)) {
			a.FiniteML += s.liquids.index.litersOf(b) * 1000
		}
	}
	a.CarriedML, a.DrawnML = s.carriedWaterML(), l.DrawOut*1000
	a.ConsumedML, a.IrrigatedML, a.OpeningCarriedML = f.ConsumedML, f.IrrigatedML, f.OpeningCarriedML
	stock := f.measuredStock()
	b := WaterBudget{fieldLedger: f.fieldLedger, StoredML: a.CarriedML + a.FiniteML + stock.ml + stock.ul/1000,
		StoredRemainderUL: stock.ul % 1000, AvailableNutrients: stock.nutrients}
	b.setLiquidTransfers(l)
	b.LiquidToSeaML += f.SurfaceToSeaML
	b.SpringOutML -= f.SurfaceToSpringML
	b.closeIdentities()
	a.WaterResidualML, a.WaterResidualUL, a.NutrientResidual = b.ResidualML, b.ResidualUL, b.NutrientResidual
	return a
}

// Optional for lab readers. The owner marks a patch on first write. A read
// replaces its previous measured stock with its actual current contents.
// Untouched pages cost no work. Each restored or cloned state starts cold.
type labStock struct{ ml, ul, nutrients int64 }
type labStockIndex struct {
	pages         map[patchKey]labStock
	marked        map[patchKey]bool
	dirty         []patchKey
	total, sparse labStock
	sparseChanged bool
}

func (a *labStockIndex) mark(key patchKey) {
	if a != nil && !a.marked[key] {
		a.marked[key] = true
		a.dirty = append(a.dirty, key)
	}
}
func (a *labStockIndex) markSparse() {
	if a != nil {
		a.sparseChanged = true
	}
}

func measurePatchStock(p *fieldPatch) labStock {
	stock := labStock{ml: p.GroundML, ul: p.GroundRemainderUL}
	for _, zone := range p.Zones {
		stock.ml += zone.WaterML
		stock.ul += zone.WaterRemainderUL
		stock.nutrients += zone.Nutrients
	}
	for _, bed := range p.Beds {
		stock.ml += bed.FilmML
		stock.ul += bed.FilmRemainderUL
	}
	for _, bed := range p.Snow {
		stock.ml += bed.ML
	}
	return stock
}

func (f *fieldState) measuredStock() labStock {
	a := f.labStocks
	if a == nil {
		a = &labStockIndex{pages: make(map[patchKey]labStock), marked: make(map[patchKey]bool), sparseChanged: true}
		for _, p := range f.Patches {
			a.mark(p.Key)
		}
		f.labStocks = a
	}
	for _, key := range a.dirty {
		old := a.pages[key]
		var current labStock
		if i, ok := f.patchIndex(key); ok {
			current = measurePatchStock(f.Patches[i])
			a.pages[key] = current
		} else {
			delete(a.pages, key)
		}
		a.total.ml += current.ml - old.ml
		a.total.ul += current.ul - old.ul
		a.total.nutrients += current.nutrients - old.nutrients
		delete(a.marked, key)
	}
	a.dirty = a.dirty[:0]
	if a.sparseChanged {
		a.sparse = labStock{}
		for _, bed := range f.Pending {
			a.sparse.ml += bed.FilmML
			a.sparse.ul += bed.FilmRemainderUL
		}
		for _, floor := range f.Floor {
			a.sparse.ml += floor.ML
		}
		for _, site := range f.Buried {
			a.sparse.nutrients += site.Nutrients
		}
		a.sparseChanged = false
	}
	stock := a.total
	stock.ml += a.sparse.ml + f.unflushedML + f.unflushedSnowML
	stock.ul += a.sparse.ul
	stock.nutrients += a.sparse.nutrients
	for _, rain := range f.PoolRain {
		stock.ml += rain.ML
	}
	return stock
}

// LabCapacityDelay localizes a funded, settled hold which would occupy
// the second body cell on a currently standable support. Source owns the
// pending film. Bed is the support whose access changes.
type LabCapacityDelay struct {
	Bed, Source                                                   Cell
	OfferML, FundedML, FilmUL, CommittedDepthMM, ProjectedDepthMM int64
	Since                                                         contracts.Tick
	Bodies, RoutingSeeds                                          int
	Body                                                          contracts.WaterBodyID
}

// One projection per receiving body, or per isolated offer that needs a new
// body. Source is the first funded offer to this receiver in stable bed order.
type poolProjection struct {
	slot             bodySlot
	source           poolOffer
	sourceML, liters int64
	layers           []int32 // projected populations, allocated only for added feet
	claims           []int32 // new feet cells funded by the ready offers
}

func (s *State) poolWait() (contracts.Tick, *LabCapacityDelay) {
	f, x := s.fields, s.liquids.index
	if len(f.Pools) == 0 {
		return 0, nil
	}
	spec, _ := s.bundle.specOf(s.bundle.fields.water)
	feet := s.liquids.feet
	occupied := func(c Cell) bool {
		if feet == nil {
			feet = s.creatureFeet()
		}
		return occupiedByCreature(feet, c)
	}
	var age contracts.Tick
	var projections []poolProjection
	var bySlot [maxLiquidBodies + 1]int // one-based index into projections
	for _, offer := range f.Pools {
		age = max(age, s.Tick-offer.Since)
		ml := s.readyPool(offer)
		if ml < 1000 {
			continue
		}
		foot := Cell{offer.Bed.X, offer.Bed.Y + 1, offer.Bed.Z}
		member := x.slotAt(foot)
		slot := member
		if slot == 0 {
			slot = s.claimant(foot, spec.Material)
		}
		i := bySlot[slot]
		if i == 0 {
			projections = append(projections, poolProjection{slot: slot, source: offer, sourceML: ml})
			i = len(projections)
			if slot != 0 {
				bySlot[slot] = i
			}
		}
		p := &projections[i-1]
		p.liters += ml / 1000
		if member != 0 || occupied(foot) {
			continue
		}
		p.claims = append(p.claims, x.index(foot))
		if slot != 0 && !fixedLevel(x.kindOf(slot)) {
			if p.layers == nil {
				p.layers = slices.Clone(x.layers(slot))
			}
			for len(p.layers) <= foot.Y {
				p.layers = append(p.layers, 0)
			}
			p.layers[foot.Y]++
		}
	}
	var nav *Navigation
	canBlock := func(foot Cell) bool {
		if foot.Y+1 >= x.sy || occupied(foot) || occupied(Cell{foot.X, foot.Y + 1, foot.Z}) {
			return false
		}
		page := s.index[x.chunkOf(foot)]
		if page == nil || !page.feet.has(localCell(foot)) {
			return false
		}
		if nav == nil {
			nav, _ = s.Navigation()
		}
		return nav != nil && nav.Standable(foot)
	}
	for _, p := range projections {
		foot, depth, found := p.blockedSupport(x, spec, canBlock)
		if !found {
			continue
		}
		bed := Cell{foot.X, foot.Y - 1, foot.Z}
		var body contracts.WaterBodyID
		if p.slot != 0 {
			body = x.idOf(p.slot)
		}
		source, _ := s.FieldAt(p.source.Bed)
		return age, &LabCapacityDelay{
			Bed: bed, Source: p.source.Bed, OfferML: p.source.ML, FundedML: p.sourceML,
			FilmUL: source.FilmML*1000 + source.FilmRemainderUL, Since: p.source.Since,
			CommittedDepthMM: x.bedDepthMM(bed, spec.Material), ProjectedDepthMM: depth,
			Bodies: len(x.byID), RoutingSeeds: len(f.Surface.Seeds) - f.Surface.Cursor, Body: body,
		}
	}
	return age, nil
}

// A funded rise affects every support of a finite receiver. First test the
// layer volumes against the writer's minimum for adding a second cell. Only
// potentially blocking layers read member cells, from that body's chunk index.
func (p poolProjection) blockedSupport(x *liquidIndex, spec liquidSpec, canBlock func(Cell) bool) (Cell, int64, bool) {
	minimum := blocks.LayerMm + spec.MinDepthMm
	if p.slot == 0 {
		depth := p.liters * 1000 / columnMLPerMM
		if len(p.claims) > 0 && depth >= minimum {
			foot := x.cellAt(p.claims[0])
			if canBlock(foot) {
				return foot, depth, true
			}
		}
		return Cell{}, 0, false
	}
	slices.Sort(p.claims)
	if fixedLevel(x.kindOf(p.slot)) {
		// Existing water at a fixed boundary keeps its level when it
		// accepts film. Only a new claimant can change geometry here.
		for _, i := range p.claims {
			foot := x.cellAt(i)
			depth := x.levelOf(p.slot) - x.bottom(foot.Y)
			if depth >= minimum && canBlock(foot) {
				return foot, depth, true
			}
		}
		return Cell{}, 0, false
	}
	members := x.layers(p.slot)
	counts := p.layers
	if counts == nil {
		counts = members
	}
	liters := x.litersOf(p.slot) + p.liters
	// Match the writer's two tests in order. The rounded surface must
	// clear the upper cell's bottom before it can become a frontier.
	// Then the added cell must retain the minimum depth.
	level := blocks.LevelOf(x.baseMm, counts, liters)
	var cells []int32
	for y, count := range counts {
		if count == 0 || y+1 >= x.sy || level <= x.bottom(y+1) {
			continue
		}
		depth := levelWith(x.baseMm, counts, y+1, liters) - x.bottom(y)
		if depth < minimum {
			continue
		}
		cells = cells[:0]
		if y < len(members) && members[y] > 0 {
			cells, _ = x.cellsIn(p.slot, y, cells)
		}
		start, _ := slices.BinarySearch(p.claims, x.index(Cell{Y: y}))
		stop, _ := slices.BinarySearch(p.claims, x.index(Cell{Y: y + 1}))
		cells = mergeSorted(cells, p.claims[start:stop])
		for _, i := range cells {
			foot := x.cellAt(i)
			if canBlock(foot) {
				return foot, depth, true
			}
		}
	}
	return Cell{}, 0, false
}

type LabRegion struct {
	ID                                                      contracts.WeatherRegion
	Columns, Exposed, Supports, SoilSupports, Inundated     int64
	MoistureSumPermille, TemperatureSumDeciC, RainRemainder int64
}

func (s *State) LabRegions() [4]LabRegion {
	var out [4]LabRegion
	for i, id := range weatherRegions {
		r := s.weatherArea(i)
		out[i] = LabRegion{ID: id, Columns: int64((r.X1 - r.X0 + 1) * (r.Z1 - r.Z0 + 1)), RainRemainder: s.weather.Regions[i].RainRemainder}
	}
	for _, p := range s.fields.Patches {
		for j, surface := range p.terrain {
			r := &out[surface.region]
			r.Supports++
			if !p.sheltered(j) {
				r.Exposed++
			}
			if s.liquids.index.bedDepthMM(surface.bed, s.bundle.fields.water) > 0 {
				r.Inundated++
			}
		}
		for _, z := range p.Zones {
			r := &out[z.region]
			n := int64(len(z.beds))
			r.SoilSupports += n
			r.TemperatureSumDeciC += z.TempDeciC * n
			r.MoistureSumPermille += (z.WaterML*1000 + z.WaterRemainderUL) * n / z.capacityML
		}
	}
	return out
}

// LabWetColumns seeds a horizontal area measure once. Subsequent block
// batches need only resample the changed columns with LabWetColumn.
func (s *State) LabWetColumns(visit func(x, z int)) {
	w, _, d := s.volume.Size()
	for z := range d {
		for x := range w {
			if s.LabWetColumn(x, z) {
				visit(x, z)
			}
		}
	}
}
func (s *State) LabWetColumn(x, z int) bool {
	top, b := s.liquids.index.top(x, z)
	if b == 0 {
		return false
	}
	if s.liquids.index.liquidOf(b) == s.bundle.fields.water {
		return true
	}
	for y := top - 1; y >= 0; y-- {
		b = s.liquids.index.slotAt(Cell{x, y, z})
		if b != 0 && s.liquids.index.liquidOf(b) == s.bundle.fields.water {
			return true
		}
	}
	return false
}

// LabWaterBodies returns a detached copy of the bounded body list with
// authoritative levels and finite volumes, without encoding terrain chunks.
func (s *State) LabWaterBodies() []contracts.WaterBody { return s.volume.Water() }

// LabPlantAt projects the private readings of one rooted named owner.
func (s *State) LabPlantAt(id contracts.EntityID) (contracts.LabPlant, bool) {
	r, ok := s.RootAt(id)
	if !ok {
		return contracts.LabPlant{}, false
	}
	p, _ := s.plant(contracts.PlantKey(id))
	light, effective := r.LightPermille, r.EffectiveLightPermille
	if s.Tick < contracts.Tick((SoilSystem{}).Cadence(s)) {
		light = s.LabGroundAt(r.Support).LightPermille
		effective = s.plantLight(r.Support, int(s.bundle.species[p.Species].stages[p.Stage].Height), p.ID)
	}
	return contracts.LabPlant{OwnerID: p.ID, Species: p.Species, Stage: p.Stage, Support: p.Support, AgeMs: p.AgeMS, Biomass: p.Biomass,
		LightPermille: light, EffectiveLightPermille: effective, CompetingWaterMl: r.CompetingWaterML, CompetingNutrients: r.CompetingNutrients, ConditionPermille: r.ConditionPermille,
		WaterRequestedMl: r.WaterRequestedML, WaterUptakeMl: r.WaterUptakeML, NutrientsRequested: r.NutrientsRequested,
		NutrientsTaken: r.NutrientsTaken, SubmergedTicks: r.SubmergedTicks, LimitingFactor: r.LimitingFactor}, true
}

// LabPlantVisits counts active records actually visited by root demand,
// growth, viable cohort ageing and litter decay this tick. Export and
// rendering work are outside the simulation and do not add visits.
func (s *State) LabPlantVisits() int64 { return s.plants.visits }

// LabCropStock returns the prepaid portion of live stock. Restoring a
// checkpoint rebuilds this pool from the actual products on each plant.
func (s *State) LabCropStock() (mass, nutrients int64) {
	p := s.plants.pools[cropPool]
	return p.mass, p.nutrients
}

// LabExposedSoil asks about solid cover only. Unlike rain, a crown can
// still extend over a submerged support.
func (s *State) LabExposedSoil(bed Cell) bool {
	p, col := s.fieldColumn(bed.X, bed.Z)
	return len(col) > 0 && col[len(col)-1].bed == bed && p.zoneAt(bed) != nil
}

// LabTerrainCell describes static material at a checkpoint, including the
// configured soil name when the material has a soil profile.
type LabTerrainCell struct {
	Inside, Solid bool
	Soil          contracts.BlockMaterialSlug
}

// LabTerrainProbe retains the volume and soil profiles without keeping an
// entire restored population alive. Use only on a stationary state.
func (s *State) LabTerrainProbe() func(Cell) LabTerrainCell {
	terrain := State{volume: s.volume}
	profiles := s.bundle.fields.profiles
	return func(p Cell) LabTerrainCell {
		v := terrain.volume
		if !v.Inside(p.X, p.Y, p.Z) {
			return LabTerrainCell{}
		}
		m := v.At(p.X, p.Y, p.Z)
		return LabTerrainCell{Inside: true, Solid: terrain.solid(m), Soil: profiles[m].Material}
	}
}
