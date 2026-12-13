package world

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Cohorts retain the ordinal of the first surviving seed through a partial
// germination. Opening lots share release tick zero and sort by age.
type seedCohort struct {
	opening FieldSample // transient, before the soil pass debits grants
	c.SeedLot
	Released     c.Tick `json:"released"`
	FirstOrdinal int64  `json:"firstOrdinal"`
	SuitableMS   int64  `json:"suitableMs"`
}

type plantLitter struct {
	Held              int64      `json:"held"`
	Support           c.BlockPos `json:"support"`
	Species           c.Slug     `json:"species"`
	AgeMS             int64      `json:"ageMs"`
	Mass              int64      `json:"mass"`
	Nutrients         int64      `json:"nutrients"`
	MassRemainder     int64      `json:"massRemainder"`
	NutrientRemainder int64      `json:"nutrientRemainder"`
}

func (p *plantState) UnmarshalJSON(data []byte) error {
	type wire plantState
	return decodeCompleteRecord(data, (*wire)(p), "plant")
}

func (p *plantState) clone() *plantState {
	p.shared = true
	// Later actions may append receipts on either side of a staged clone.
	p.transitions = slices.Clip(p.transitions)
	out := *p
	out.RNG = p.RNG.clone()
	out.receipts = slices.Clone(p.receipts)
	return &out
}

// Exports have already been validated and sorted by numeric suffix.
func (b *Bundle) firstPlantOrdinal() uint64 {
	if len(b.props) == 0 {
		return 1
	}
	return sceneryOrdinal(b.props[len(b.props)-1].ID) + 1
}

func sceneryOrdinal(id c.SceneryID) uint64 {
	n, _ := strconv.ParseUint(string(id[4:]), 10, 64)
	return n
}

// Keep a representable next ordinal even after the last legal allocation.
const maxPlantOrdinal = 999_999_999_999_999

func (s *State) nextPlantID() (c.SceneryID, error) {
	n := s.plants.NextOrdinal
	if n >= maxPlantOrdinal {
		return "", fmt.Errorf("world: plant allocator exhausted")
	}
	s.plants.NextOrdinal++
	return c.SceneryID(fmt.Sprintf("scn_%06d", n)), nil
}

type plantStock struct{ mass, nutrients int64 }

// The same conservation identity checked on restore gives the remaining
// aggregate capacity in constant time, including prepaid crops, lots and litter.
func (s *State) plantRoom() plantStock {
	p := s.plants
	return plantStock{
		mass:      fieldLimit - p.OpeningMass - p.AddedMass + p.ExportedMass + p.RespiredMass + p.DecomposedMass - p.ProducedMass,
		nutrients: fieldLimit - p.OpeningNutrients - p.AddedNutrients + p.ExportedNutrients - s.fields.UptakeNutrients + s.fields.ReturnedNutrients,
	}
}

func (p *plantStock) add(mass, nutrients, count int64) error {
	if count <= 0 || mass < 0 || nutrients < 0 || mass > (fieldLimit-p.mass)/count || nutrients > (fieldLimit-p.nutrients)/count {
		return fmt.Errorf("world: vegetation stock overflow")
	}
	p.mass += mass * count
	p.nutrients += nutrients * count
	return nil
}

// Count the free reserves and the already paid crop exactly once.
func (p *plantStock) addRecord(sp *speciesProfile, r plantRecord) error {
	if err := p.add(r.Biomass, r.NutrientReserve, 1); err != nil {
		return err
	}
	for _, item := range r.Products {
		y := sp.yields[item.ItemType]
		if y == nil {
			return fmt.Errorf("world: unknown plant product %s", item.ItemType)
		}
		if err := p.add(y.MassCost, y.NutrientCost, item.Quantity); err != nil {
			return err
		}
	}
	return nil
}

// Reconstruct the original stock independently of the saved population.
// A cleared prop or a removed entity still contributed its opening stock.
func (b *Bundle) openingPlants() (*plantStock, error) {
	var opening plantStock
	s := State{bundle: b, volume: b.start, plants: &plantState{}}
	for _, f := range b.manifest.Vegetation.Founders {
		if strings.HasPrefix(string(f.OwnerID), "ent_") {
			if err := opening.addRecord(b.species[f.Species], newPlant(f, "", 0)); err != nil {
				return nil, err
			}
		}
	}
	for i, prop := range b.props {
		if slug := b.sceneryKind(i).Species; slug != nil {
			sp := b.species[*slug]
			r, err := s.sceneryPlant(prop, sp)
			if err != nil {
				return nil, err
			}
			if err := opening.addRecord(sp, r); err != nil {
				return nil, err
			}
		}
	}
	return &opening, s.initSeedLots(&opening)
}

func (s *State) validPlantOwner(r *plantRecord) bool {
	if strings.HasPrefix(string(r.ID), "ent_") {
		e, f := s.entities[c.EntityID(r.ID)], s.bundle.founders[r.ID]
		if e == nil || e.Kind != c.EntityKindFlora || f == nil || f.Species != r.Species || f.Support != r.Support || r.Rotation != plantRotation(e) || e.AssetID != r.AssetID {
			return false
		}
		bed, err := plantSupport(s.volume.Spec(), e.Transform.Position)
		g := e.Growth
		if err != nil || bed != r.Support || g == nil || g.Stage != r.Stage || g.Progress != float64(r.ProgressPermille)/1000 || g.PlantedTick != nil && (*g.PlantedTick < 0 || *g.PlantedTick > s.Tick) {
			return false
		}
		if res := e.Resource; res != nil {
			y := s.bundle.species[r.Species].yields[res.ResourceType]
			if y == nil || y.Mode == c.PlantYieldModeDisperse || res.Quantity != r.quantity(res.ResourceType) || res.MaxQuantity != y.Quantity || res.RegenPerHour != 0 {
				return false
			}
		}
		return true
	}
	id := c.SceneryID(r.ID)
	if !sceneryIDPattern.MatchString(string(id)) {
		return false
	}
	n := sceneryOrdinal(id)
	if n >= s.bundle.firstPlantOrdinal() {
		// Recruits have no bundle position to compare with. Their original
		// rooting material must still be present while the stem occupies it.
		return n < s.plants.NextOrdinal && s.plantSoil(s.bundle.species[r.Species], r.Support)
	}
	i, ok := s.bundle.propIndex(id)
	if !ok || s.isCleared(i) {
		return false
	}
	slug, prop := s.bundle.sceneryKind(i).Species, s.bundle.props[i]
	bed, err := plantSupport(s.volume.Spec(), c.Vec3{X: prop.X, Y: prop.Y, Z: prop.Z})
	return err == nil && slug != nil && *slug == r.Species && prop.Rotation == r.Rotation && bed == r.Support
}

func (s *State) validatePlants() error {
	p := s.plants
	if p == nil || p.RNG == nil || p.NextOrdinal < s.bundle.firstPlantOrdinal() || p.NextOrdinal > maxPlantOrdinal || len(p.Records) > 32768 {
		return fmt.Errorf("world: invalid plant population, RNG or allocator")
	}
	if !s.validRoots(&s.fields.fieldRecord) {
		return fmt.Errorf("world: invalid field roots")
	}
	var stock plantStock
	for i := range p.Records {
		r := &p.Records[i]
		sp := s.bundle.species[r.Species]
		pos := cellOf(r.Support)
		if i > 0 && blocks.ComparePlantKeys(p.Records[i-1].ID, r.ID) >= 0 || !s.volume.Inside(pos.X, pos.Y, pos.Z) || !s.volume.Inside(pos.X, pos.Y+1, pos.Z) ||
			sp == nil || !sp.validContinuation(r) || !slices.Contains(sp.stages[r.Stage].Assets, r.AssetID) || r.Rotation < 0 || r.Rotation > 3 || !s.validPlantOwner(r) {
			return fmt.Errorf("world: invalid plant owner or support %s", r.ID)
		}
		for j := 1; j < len(r.Products); j++ {
			if r.Products[j-1].ItemType >= r.Products[j].ItemType {
				return fmt.Errorf("world: unordered plant products %s", r.ID)
			}
		}
		day := s.Clock.DayLengthMillis
		if r.ProgressPermille < 0 || r.ProgressPermille > 1000 || r.ProgressRemainder < 0 || r.ProgressRemainder >= sp.stages[r.Stage].DurationMs ||
			r.ProductionRemainder < 0 || r.ProductionRemainder >= day*1000 || r.MaintenanceRemainder < 0 || r.MaintenanceRemainder >= day ||
			r.TurnoverRemainder < 0 || r.TurnoverRemainder >= max(1, sp.ProductionPerDay) || r.StressMS < 0 || r.StressMS > sp.StressToleranceMs {
			return fmt.Errorf("world: invalid plant continuation %s", r.ID)
		}
		if err := stock.addRecord(sp, *r); err != nil {
			return err
		}
	}
	if err := s.validateStemSpace(); err != nil {
		return err
	}
	for _, id := range s.order {
		if s.entities[id].Kind == c.EntityKindFlora {
			if _, ok := p.index(c.PlantKey(id)); !ok {
				return fmt.Errorf("world: missing plant entity %s", id)
			}
		}
	}
	for i, prop := range s.bundle.props {
		if s.bundle.sceneryKind(i).Species != nil && !s.isCleared(i) {
			if _, ok := p.index(c.PlantKey(prop.ID)); !ok {
				return fmt.Errorf("world: missing scenery plant %s", prop.ID)
			}
		}
	}
	if err := s.validateCohorts(&stock); err != nil {
		return err
	}
	opening, err := s.bundle.openingPlants()
	if err != nil {
		return err
	}
	if opening.mass != p.OpeningMass || opening.nutrients != p.OpeningNutrients {
		return fmt.Errorf("world: invalid plant opening stock")
	}
	p.pools, err = s.countPlantPools()
	if err != nil {
		return err
	}
	return s.checkPlantJournal()
}

// A cover can hide a bed without destroying its cohorts.
func (s *State) cohortBed(pos c.BlockPos, sp *speciesProfile) bool {
	b := cellOf(pos)
	if sp == nil || !s.volume.Inside(b.X, b.Y, b.Z) || !s.volume.Inside(b.X, b.Y+1, b.Z) {
		return false
	}
	mat := s.volume.At(b.X, b.Y, b.Z)
	return s.solid(mat) && slices.Contains(sp.AllowedSoils, s.bundle.fields.profiles[mat].Material)
}

func (s *State) validateCohorts(stock *plantStock) error {
	patch := func(pos c.BlockPos) patchKey { return s.bundle.fields.patchKey(int(pos.X), int(pos.Z)) }
	before := func(a, b c.BlockPos, sa, sb c.Slug, ageA, ageB int64) bool {
		return s.compareCohorts(a, b, sa, sb, ageA, ageB) < 0
	}
	var face, total, cohorts int64
	for i, l := range s.plants.Lots {
		sp := s.bundle.species[l.Species]
		if !s.cohortBed(l.Support, sp) || l.AgeMs < 0 || l.AgeMs >= sp.ViabilityMs || l.Count < 1 || l.Count > 64 ||
			l.FirstOrdinal < 0 || l.FirstOrdinal > 64-l.Count || l.Released < 0 || l.Released > s.Tick || l.SuitableMS < 0 || l.SuitableMS > min(l.AgeMs, sp.stages["seed"].DurationMs) {
			return fmt.Errorf("world: invalid plant seed cohort %d", i)
		}
		if i > 0 {
			prev := s.plants.Lots[i-1]
			if !before(prev.Support, l.Support, prev.Species, l.Species, prev.AgeMs, l.AgeMs) {
				return fmt.Errorf("world: unordered seed cohorts")
			}
			if prev.Support == l.Support && prev.Species == l.Species && (prev.Released > l.Released || prev.Released == l.Released && (l.Released != 0 || prev.FirstOrdinal+prev.Count > l.FirstOrdinal)) {
				return fmt.Errorf("world: ambiguous seed ordinals")
			}
			if prev.Support != l.Support {
				face, cohorts = 0, 0
			}
			if patch(prev.Support) != patch(l.Support) {
				total = 0
			}
		}
		face += l.Count
		total += l.Count
		cohorts++
		if face > 64 || total > 1024 || cohorts > 16 {
			return fmt.Errorf("world: plant seed capacity at %v", l.Support)
		}
		if err := stock.add(sp.SeedMass, sp.SeedNutrients, l.Count); err != nil {
			return err
		}
	}
	for i, l := range s.plants.Litter {
		sp := s.bundle.species[l.Species]
		if !s.cohortBed(l.Support, sp) || l.AgeMS < 0 || l.AgeMS > sp.DecayMs || l.Mass == 0 && l.Nutrients == 0 ||
			l.MassRemainder < 0 || l.MassRemainder >= sp.DecayMs || l.NutrientRemainder < 0 || l.NutrientRemainder >= sp.DecayMs {
			return fmt.Errorf("world: invalid plant litter %d", i)
		}
		if _, err := l.advance(sp.DecayMs, 0); err != nil {
			return err
		}
		if i > 0 {
			prev := s.plants.Litter[i-1]
			if !before(prev.Support, l.Support, prev.Species, l.Species, prev.AgeMS, l.AgeMS) {
				return fmt.Errorf("world: unordered litter")
			}
		}
		if err := stock.add(l.Mass, l.Nutrients, 1); err != nil {
			return err
		}
	}
	return nil
}

// MaxAgeMs is exclusive for living plants and inclusive for the dead.
func (sp *speciesProfile) validContinuation(p *plantRecord) bool {
	age := p.AgeMS
	if p.Stage == "withered" && age == sp.MaxAgeMs {
		age--
	}
	return sp.validStock(p.Stage, age, p.Products)
}
