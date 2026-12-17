package world

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Biomass and NutrientReserve are free stem stock. Products are already
// paid for and contribute their per-item costs separately to live stock.
type plantRecord struct {
	ID                   c.PlantKey     `json:"id"`
	Species              c.Slug         `json:"species"`
	Support              c.BlockPos     `json:"support"`
	AssetID              c.Slug         `json:"assetId"`
	Rotation             c.QuarterTurns `json:"rotation"`
	Stage                c.GrowthStage  `json:"stage"`
	AgeMS                int64          `json:"ageMs"`
	ProgressPermille     int64          `json:"progressPermille"`
	Biomass              int64          `json:"biomass"`
	NutrientReserve      int64          `json:"nutrientReserve"`
	Products             []c.ItemStack  `json:"products"`
	ProductionRemainder  int64          `json:"productionRemainder"`
	TurnoverRemainder    int64          `json:"turnoverRemainder"`
	MaintenanceRemainder int64          `json:"maintenanceRemainder"`
	ProgressRemainder    int64          `json:"progressRemainder"`
	StressMS             int64          `json:"stressMs"`
	// Vegetation law 4 winter state, absent from the JSON while awake.
	// WarmMS is the unbroken run of warm soil on lengthening days, zero
	// while awake. Bare is Dormant for a deciduous species: derived, so
	// never checkpointed, and kept here for the canopy and publication.
	Dormant bool  `json:"dormant,omitzero"`
	WarmMS  int64 `json:"warmMs,omitzero"`
	Bare    bool  `json:"bare,omitzero"`
	rootRecord
}

type plantState struct {
	// An action can remove a stem after soil allocation but before the
	// lab measures that tick's withdrawals. Like visits, these are transient.
	removedWaterML, removedNutrients int64
	visits                           int64           // current tick only, excluded from hashes and checkpoints
	receipts                         []labPlantDebit // non-nil only in an instrumented isolated trial
	mask                             *plantMask
	space                            *plantSpace
	arrivals, transitions            []seedTransition // transient, in release and settlement order
	changes                          []plantChange    // transient receipts for the last vegetation interval
	plantFlows
	pools             plantPools
	Records           []plantRecord `json:"records"`
	Lots              []seedCohort  `json:"lots"`
	OpeningMass       int64         `json:"openingMass"`
	OpeningNutrients  int64         `json:"openingNutrients"`
	Litter            []plantLitter `json:"litter"`
	RNG               *Rand         `json:"rng"`
	NextOrdinal       uint64        `json:"nextOrdinal"`
	AddedMass         int64         `json:"addedMass"`
	AddedNutrients    int64         `json:"addedNutrients"`
	ExportedMass      int64         `json:"exportedMass"`
	ExportedNutrients int64         `json:"exportedNutrients"`
	shared            bool
}

func (p *plantState) detach() {
	if !p.shared {
		return
	}
	p.Records = slices.Clone(p.Records)
	for i := range p.Records {
		p.Records[i].Products = slices.Clone(p.Records[i].Products)
	}
	p.Lots = slices.Clone(p.Lots)
	p.Litter = slices.Clone(p.Litter)
	p.shared = false
}

func (p *plantState) index(id c.PlantKey) (int, bool) {
	return slices.BinarySearchFunc(p.Records, id, func(r plantRecord, k c.PlantKey) int { return blocks.ComparePlantKeys(r.ID, k) })
}

// Read-only until plants.detach. Writers must invalidateProjection on
// changes to public fields, including a crossing of a condition band.
func (s *State) plant(id c.PlantKey) (*plantRecord, bool) {
	i, ok := s.plants.index(id)
	if !ok {
		return nil, false
	}
	return &s.plants.Records[i], true
}

func (s *State) removePlant(id c.PlantKey) {
	if i, ok := s.plants.index(id); ok {
		s.plants.removedWaterML += s.plants.Records[i].WaterUptakeML
		s.plants.removedNutrients += s.plants.Records[i].NutrientsTaken
		s.plants.detach()
		s.plants.Records = slices.Delete(s.plants.Records, i, i+1)
		s.invalidateProjection()
	}
}

func plantSupport(v c.BlockVolumeSpec, pos c.Vec3) (c.BlockPos, error) {
	y := (pos.Y - v.Origin.Y) / v.BlockMeters
	if math.Abs(y-math.Round(y)) > 1e-9 {
		return c.BlockPos{}, fmt.Errorf("plant pivot off supporting face")
	}
	return c.BlockPos{X: int64(math.Floor((pos.X - v.Origin.X) / v.BlockMeters)), Y: int64(math.Round(y)) - 1, Z: int64(math.Floor((pos.Z - v.Origin.Z) / v.BlockMeters))}, nil
}

func (s *State) plantSoil(sp *speciesProfile, pos c.BlockPos) bool {
	bed := cellOf(pos)
	if !s.fieldSupport(bed) || !s.volume.Inside(bed.X, bed.Y+1, bed.Z) {
		return false
	}
	mat := s.volume.At(bed.X, bed.Y, bed.Z)
	return slices.Contains(sp.AllowedSoils, s.bundle.fields.profiles[mat].Material)
}

func newPlant(f c.PlantFounder, asset c.Slug, turns c.QuarterTurns) plantRecord {
	p := plantRecord{ID: f.OwnerID, Species: f.Species, Support: f.Support, AssetID: asset, Rotation: turns, Stage: f.Stage, AgeMS: f.AgeMs, ProgressPermille: f.ProgressPermille, Biomass: f.Biomass, NutrientReserve: f.NutrientReserve, Products: slices.Clone(f.Products)}
	slices.SortFunc(p.Products, func(a, b c.ItemStack) int { return cmp.Compare(a.ItemType, b.ItemType) })
	p.ConditionPermille, p.LimitingFactor = f.ConditionPermille, "none"
	return p
}

func (p *plantRecord) quantity(item c.Slug) int64 {
	for _, stock := range p.Products {
		if stock.ItemType == item {
			return stock.Quantity
		}
	}
	return 0
}

func (p *plantRecord) projectEntity(e *c.Entity, sp *speciesProfile) {
	e.AssetID = p.AssetID
	if e.Growth == nil {
		e.Growth = &c.Growth{}
	}
	e.Growth.Stage = p.Stage
	e.Growth.Progress = float64(p.ProgressPermille) / 1000
	if r := e.Resource; r != nil {
		if sp.yields[r.ResourceType] == nil {
			e.Resource = nil
			return
		}
		r.Quantity = p.quantity(r.ResourceType)
		r.MaxQuantity = sp.yields[r.ResourceType].Quantity
		r.RegenPerHour = 0
	}
}

func (s *State) namedPlant(e *c.Entity) (plantRecord, error) {
	f := s.bundle.founders[c.PlantKey(e.ID)]
	bed, err := plantSupport(s.volume.Spec(), e.Transform.Position)
	if err != nil || f == nil || f.Support != bed {
		return plantRecord{}, fmt.Errorf("world: missing or misplaced founder %s", e.ID)
	}
	sp := s.bundle.species[f.Species]
	if !s.plantSoil(sp, bed) || !slices.Contains(sp.stages[f.Stage].Assets, e.AssetID) {
		return plantRecord{}, fmt.Errorf("world: invalid soil or asset for %s at %v", e.ID, bed)
	}
	if g := e.Growth; g != nil && (g.Stage != f.Stage || g.Progress != float64(f.ProgressPermille)/1000 || g.PlantedTick != nil && (*g.PlantedTick < 0 || *g.PlantedTick > s.Tick)) {
		return plantRecord{}, fmt.Errorf("world: inconsistent growth for %s", e.ID)
	}
	p := newPlant(*f, e.AssetID, plantRotation(e))
	if r := e.Resource; r != nil {
		y := sp.yields[r.ResourceType]
		if y == nil || y.Mode == c.PlantYieldModeDisperse || r.Quantity != p.quantity(r.ResourceType) || r.MaxQuantity != y.Quantity || r.RegenPerHour != 0 {
			return plantRecord{}, fmt.Errorf("world: inconsistent resource for %s", e.ID)
		}
	}
	return p, nil
}

func plantRotation(e *c.Entity) c.QuarterTurns {
	return c.QuarterTurns((int(math.Round(e.Transform.Yaw/(math.Pi/2)))%4 + 4) % 4)
}

func (s *State) initPlants() error {
	if s.bundle.firstPlantOrdinal() > maxPlantOrdinal {
		return fmt.Errorf("world: plant allocator exhausted")
	}
	pop := &plantState{RNG: NewRand(s.Seed ^ 0x57445f706c616e74), NextOrdinal: s.bundle.firstPlantOrdinal()}
	s.plants = pop
	for _, id := range s.order {
		e := s.entities[id]
		if e.Kind != c.EntityKindFlora {
			continue
		}
		p, err := s.namedPlant(e)
		if err != nil {
			return err
		}
		p.projectEntity(e, s.bundle.species[p.Species])
		pop.Records = append(pop.Records, p)
	}
	for i, prop := range s.bundle.props {
		if slug := s.bundle.sceneryKind(i).Species; slug != nil {
			p, err := s.sceneryPlant(prop, s.bundle.species[*slug])
			if err != nil {
				return err
			}
			pop.Records = append(pop.Records, p)
		}
	}
	if len(pop.Records) > 32768 {
		return fmt.Errorf("world: opening population exceeds limit")
	}
	for _, f := range s.bundle.manifest.Vegetation.Founders {
		if _, ok := s.plant(f.OwnerID); !ok {
			return fmt.Errorf("world: unbound founder %s", f.OwnerID)
		}
	}
	if err := s.validateStemSpace(); err != nil {
		return err
	}
	var opening plantStock
	for _, p := range pop.Records {
		if err := opening.addRecord(s.bundle.species[p.Species], p); err != nil {
			return err
		}
	}
	if err := s.initSeedLots(&opening); err != nil {
		return err
	}
	pop.OpeningMass, pop.OpeningNutrients = opening.mass, opening.nutrients
	var err error
	pop.pools, err = s.countPlantPools()
	return err
}

func (s *State) initSeedLots(opening *plantStock) error {
	lots := slices.Clone(s.bundle.manifest.Vegetation.SeedLots)
	patch := func(pos c.BlockPos) patchKey { return s.bundle.fields.patchKey(int(pos.X), int(pos.Z)) }
	slices.SortFunc(lots, func(a, b c.SeedLot) int {
		return cmp.Or(comparePatch(patch(a.Support), patch(b.Support)), compareBed(cellOf(a.Support), cellOf(b.Support)), cmp.Compare(a.Species, b.Species), cmp.Compare(b.AgeMs, a.AgeMs))
	})
	var face, total, ordinal int64
	cohorts := 0
	for i, l := range lots {
		sp := s.bundle.species[l.Species]
		if sp == nil || l.AgeMs >= sp.ViabilityMs || !s.plantSoil(sp, l.Support) {
			return fmt.Errorf("world: invalid seed lot at %v", l.Support)
		}
		if i == 0 || patch(l.Support) != patch(lots[i-1].Support) {
			total = 0
		}
		if i == 0 || l.Support != lots[i-1].Support {
			face, cohorts = 0, 0
		}
		if i == 0 || l.Support != lots[i-1].Support || l.Species != lots[i-1].Species {
			ordinal = 0
		}
		face += l.Count
		total += l.Count
		if i > 0 && l.Support == lots[i-1].Support && l.Species == lots[i-1].Species && l.AgeMs == lots[i-1].AgeMs {
			s.plants.Lots[len(s.plants.Lots)-1].Count += l.Count
		} else {
			cohorts++
			s.plants.Lots = append(s.plants.Lots, seedCohort{SeedLot: l, FirstOrdinal: ordinal})
		}
		ordinal += l.Count
		if face > 64 || total > 1024 || cohorts > 16 {
			return fmt.Errorf("world: seed capacity at %v", l.Support)
		}
		if err := opening.add(sp.SeedMass, sp.SeedNutrients, l.Count); err != nil {
			return err
		}
	}
	return nil
}

func plantCondition(n int64) c.PlantCondition {
	if n < 300 {
		return c.PlantConditionWilted
	}
	if n < 600 {
		return c.PlantConditionDrooping
	}
	return c.PlantConditionHealthy
}

func (p *plantRecord) public(st *c.StageProfile, yields []c.PlantYield) c.PublicPlant {
	out := c.PublicPlant{OwnerID: p.ID, Species: p.Species, Support: p.Support, AssetID: p.AssetID, Stage: p.Stage, Condition: plantCondition(p.ConditionPermille), Width: st.Width, Depth: st.Depth, Height: st.Height, Rotation: p.Rotation, Products: []c.PlantProduct{}}
	if p.Bare {
		out.Bare = new(true)
	}
	for _, y := range yields {
		if y.Mode == c.PlantYieldModeDisperse || !slices.Contains(y.Stages, p.Stage) {
			continue
		}
		r := observedResource(&c.ResourceNode{ResourceType: y.ItemType, Quantity: p.quantity(y.ItemType), MaxQuantity: y.Quantity})
		out.Products = append(out.Products, c.PlantProduct{ItemType: y.ItemType, Fill: r.Fill})
	}
	slices.SortFunc(out.Products, func(a, b c.PlantProduct) int { return cmp.Compare(a.ItemType, b.ItemType) })
	return out
}

func (s *State) publicPlants() []c.PublicPlant {
	out := make([]c.PublicPlant, len(s.plants.Records))
	for i, p := range s.plants.Records {
		sp := s.bundle.species[p.Species]
		out[i] = p.public(sp.stages[p.Stage], sp.Yields)
	}
	return out
}

// OpeningNamedPlants projects lab-authored entities before the block export
// is sealed. Binding independently checks the projection against live state.
func OpeningNamedPlants(v c.VegetationConfig, entities []c.Entity) ([]c.PublicPlant, error) {
	out := []c.PublicPlant{}
	for _, e := range entities {
		if e.Kind != c.EntityKindFlora {
			continue
		}
		i := slices.IndexFunc(v.Founders, func(f c.PlantFounder) bool { return f.OwnerID == c.PlantKey(e.ID) })
		if i < 0 {
			return nil, fmt.Errorf("world: missing founder %s", e.ID)
		}
		p, err := OpeningPlant(v, v.Founders[i], e.AssetID, plantRotation(&e))
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b c.PublicPlant) int { return blocks.ComparePlantKeys(a.OwnerID, b.OwnerID) })
	return out, nil
}

// OpeningPlant projects an explicit entity or scenery founder before sealing a plot.
func OpeningPlant(v c.VegetationConfig, f c.PlantFounder, asset c.Slug, rotation c.QuarterTurns) (c.PublicPlant, error) {
	p := newPlant(f, asset, rotation)
	j := slices.IndexFunc(v.Species, func(sp c.SpeciesProfile) bool { return sp.Slug == p.Species })
	if j < 0 {
		return c.PublicPlant{}, fmt.Errorf("world: unknown species %s", p.Species)
	}
	sp := v.Species[j]
	k := slices.IndexFunc(sp.Stages, func(st c.StageProfile) bool { return st.Stage == p.Stage })
	if k < 0 {
		return c.PublicPlant{}, fmt.Errorf("world: unknown stage %s", p.Stage)
	}
	return p.public(&sp.Stages[k], sp.Yields), nil
}
