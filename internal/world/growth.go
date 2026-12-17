package world

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	c "symbios/generated/go/contracts"
)

// A light-independent species, such as a fungus, takes light out of its
// activity, its bed and its limits entirely.
func rootActivity(temp, light int64, lightIndependent bool) int64 {
	lit := light * 1000 / 300
	if lightIndependent {
		lit = 1000
	}
	return max(0, min(1000, (temp-20)*10, (420-temp)*10, lit))
}

func suitableBed(st *c.StageProfile, soil FieldSample, light int64, lightIndependent bool) bool {
	if !soil.HasSoil || soil.CapacityML == 0 {
		return false
	}
	fill := (soil.WaterML*1000 + soil.WaterRemainderUL) / soil.CapacityML
	return fill >= st.MinMoisturePermille && fill <= st.MaxMoisturePermille &&
		(lightIndependent || light >= st.MinLightPermille && light <= st.MaxLightPermille) &&
		soil.TempDeciC >= st.MinTemperatureDeciC && soil.TempDeciC <= st.MaxTemperatureDeciC
}

func grantFraction(got, want int64) int64 {
	if want == 0 {
		return 1000
	}
	return got * 1000 / want
}

// A dormant plant is never productive. One that slept through the soil
// pass and has just woken has no nutrition for this interval either.
func (p *plantRecord) productivity(sp *speciesProfile, st *c.StageProfile) int64 {
	if p.Dormant || !suitableBed(st, p.opening, p.EffectiveLightPermille, sp.LightIndependent) || p.SubmergedMS > sp.FloodGraceMs {
		return 0
	}
	return min(rootActivity(p.opening.TempDeciC, p.EffectiveLightPermille, sp.LightIndependent),
		grantFraction(p.WaterUptakeML, p.WaterRequestedML), p.nutrition)
}

// Productive stages accumulate effective milliseconds. The fruit window
// and the standing dead period instead count all elapsed time.
func (p *plantRecord) advanceProgress(st *c.StageProfile, rate, dt int64) {
	n := p.ProgressRemainder + rate*dt
	p.ProgressPermille += n / st.DurationMs
	p.ProgressRemainder = n % st.DurationMs
	if p.ProgressPermille >= 1000 {
		p.ProgressPermille, p.ProgressRemainder = 1000, 0
	}
}

func (s *State) growPlant(p *plantRecord, dtMS int64) error {
	sp := s.bundle.species[p.Species]
	st := sp.stages[p.Stage]
	if p.Stage == "withered" {
		// A founder can already be withered and still own opening stock.
		if p.Biomass != 0 || p.NutrientReserve != 0 || len(p.Products) != 0 {
			if err := s.shedStock(p, sp); err != nil {
				return err
			}
		}
		p.advanceProgress(st, 1000, dtMS)
		return nil
	}
	p.AgeMS = min(sp.MaxAgeMs, p.AgeMS+dtMS)
	// Stress follows the soil pass: a held condition neither builds nor clears it.
	if !p.resting {
		if p.zeroMS < dtMS {
			p.StressMS = 0
		}
		p.StressMS = min(sp.StressToleranceMs, p.StressMS+p.zeroMS)
	}
	if p.AgeMS == sp.MaxAgeMs {
		return s.wither(p, "age")
	}
	if p.StressMS == sp.StressToleranceMs {
		return s.wither(p, p.LimitingFactor)
	}

	// Dormant now, or through the soil pass of a plant that has just woken.
	dormant := p.Dormant || p.resting
	activity := p.productivity(sp, st)
	day := s.Clock.DayLengthMillis
	produced := rootDemand(sp.ProductionPerDay, activity, dtMS, day, &p.ProductionRemainder)
	if produced > 0 {
		if err := s.transferPlant(production, stemPool, plantStock{mass: produced}); err != nil {
			return err
		}
		p.Biomass += produced
	}
	// compileProfile bounds the daily rate × 1,000 × one hour.
	rate := sp.MaintenancePerDay * dtMS
	if dormant {
		rate = rate * sp.Dormancy.MaintenancePermille / 1000
	}
	cost := rate + p.MaintenanceRemainder
	p.MaintenanceRemainder = cost % day
	if due := cost / day; due > 0 {
		paid := min(due, p.Biomass)
		if err := s.transferPlant(stemPool, respiration, plantStock{mass: paid}); err != nil {
			return err
		}
		p.Biomass -= paid
		if paid < due {
			return s.wither(p, "starvation")
		}
		if err := s.turnover(p, sp, st, paid); err != nil {
			return err
		}
	}
	if p.Stage == "fruiting" {
		// The fruiting timer and the seed release wait out dormancy.
		if dormant {
			return nil
		}
		p.advanceProgress(st, 1000, dtMS)
		if p.ProgressPermille == 1000 {
			return s.finishCrop(p, sp)
		}
		return nil
	}
	p.advanceProgress(st, activity, dtMS)
	return nil
}

// Maintained tissue sheds nutrients at the stage's active nutrient to
// biomass ratio. Only whole units of uncommitted stock enter local litter.
// The remainder is in units of 1/ProductionPerDay across all live stages.
func (s *State) turnover(p *plantRecord, sp *speciesProfile, st *c.StageProfile, paid int64) error {
	if sp.ProductionPerDay == 0 || st.NutrientsPerDay == 0 || !s.cohortBed(p.Support, sp) {
		return nil
	}
	if paid > (math.MaxInt64-p.TurnoverRemainder)/st.NutrientsPerDay {
		return fmt.Errorf("world: nutrient turnover overflow for %s", p.ID)
	}
	n := paid*st.NutrientsPerDay + p.TurnoverRemainder
	units := min(p.NutrientReserve, n/sp.ProductionPerDay)
	if err := s.depositLitter(stemPool, p.Support, p.Species, plantStock{nutrients: units}); err != nil {
		return err
	}
	p.NutrientReserve -= units
	p.TurnoverRemainder = n % sp.ProductionPerDay
	return nil
}

func (s *State) planStage(i int, intents []growthIntent) ([]growthIntent, error) {
	p := &s.plants.Records[i]
	sp := s.bundle.species[p.Species]
	st := sp.stages[p.Stage]
	// Preserve the opening diagnosis when inactivity alone prevents growth.
	if p.Stage == "withered" || p.Stage == "fruiting" || p.ProgressPermille < 1000 || p.Biomass < st.MinimumMass || p.productivity(sp, st) == 0 {
		return intents, nil
	}
	next := sp.Stages[slices.Index(c.GrowthStageValues, p.Stage)+1].Stage
	if !s.plantSoil(sp, p.Support) {
		p.LimitingFactor = "blocked"
		return intents, nil
	}
	// Only missing stock costs new reserves. An item that remains available
	// across the boundary keeps its original investment.
	var cost plantStock
	var products []c.ItemStack
	for _, y := range sp.Yields {
		if !slices.Contains(y.Stages, next) {
			continue
		}
		products = append(products, c.ItemStack{ItemType: y.ItemType, Quantity: y.Quantity})
		if n := y.Quantity - p.quantity(y.ItemType); n > 0 {
			if err := cost.add(y.MassCost, y.NutrientCost, n); err != nil {
				return nil, err
			}
		}
	}
	if cost.mass > p.Biomass-st.MinimumMass || cost.nutrients > p.NutrientReserve {
		return intents, nil
	}

	stage := sp.stages[next]
	return append(intents, growthIntent{bed: cellOf(p.Support), index: i, owner: p.ID, stage: stage, box: s.plantBox(p, stage), cost: cost, products: products}), nil
}

func (s *State) reserveStage(g growthIntent) error {
	p := &s.plants.Records[g.index]
	sp := s.bundle.species[p.Species]
	next, cost, products := g.stage.Stage, g.cost, g.products
	if err := s.transferPlant(stemPool, cropPool, cost); err != nil {
		return err
	}
	p.Biomass -= cost.mass
	p.NutrientReserve -= cost.nutrients
	for _, item := range p.Products {
		y := sp.yields[item.ItemType]
		if !slices.Contains(y.Stages, next) {
			if err := s.spoil(p, y, item.Quantity); err != nil {
				return err
			}
		}
	}
	slices.SortFunc(products, func(a, b c.ItemStack) int { return cmp.Compare(a.ItemType, b.ItemType) })
	p.Products = products
	p.enter(sp, next)
	return nil
}

func (p *plantRecord) enter(sp *speciesProfile, next c.GrowthStage) {
	p.AssetID = stageAsset(p.AssetID, sp.stages[p.Stage], sp.stages[next])
	p.Stage, p.ProgressPermille, p.ProgressRemainder = next, 0, 0
}

func (s *State) spoil(p *plantRecord, y *c.PlantYield, n int64) error {
	return s.depositLitter(cropPool, p.Support, p.Species, plantStock{y.MassCost * n, y.NutrientCost * n})
}

func (s *State) finishCrop(p *plantRecord, sp *speciesProfile) error {
	for _, item := range p.Products {
		if sp.yields[item.ItemType].Seed {
			if err := s.disperse(p, int(item.Quantity)); err != nil {
				return err
			}
			break
		}
	}
	kept := p.Products[:0]
	for _, item := range p.Products {
		y := sp.yields[item.ItemType]
		if slices.Contains(y.Stages, "mature") && sp.ReproductiveMode == "perennial" {
			kept = append(kept, item)
		} else {
			if err := s.spoil(p, y, item.Quantity); err != nil {
				return err
			}
		}
	}
	p.Products = kept
	if sp.ReproductiveMode == "annual" {
		return s.wither(p, "annual")
	}
	p.enter(sp, "mature")
	return nil
}

func (s *State) wither(p *plantRecord, cause c.Slug) error {
	sp := s.bundle.species[p.Species]
	var stock plantStock
	if err := stock.addRecord(sp, *p); err != nil {
		return err
	}
	if err := s.shedStock(p, sp); err != nil {
		return err
	}
	p.enter(sp, "withered")
	p.ConditionPermille, p.ConditionRemainder = 0, 0
	p.Dormant, p.WarmMS, p.Bare = false, 0, false
	s.plants.changes = append(s.plants.changes, plantChange{p.ID, p.Support, p.Species, cause, stock})
	return nil
}

func (s *State) shedStock(p *plantRecord, sp *speciesProfile) error {
	for _, item := range p.Products {
		if err := s.spoil(p, sp.yields[item.ItemType], item.Quantity); err != nil {
			return err
		}
	}
	if err := s.depositLitter(stemPool, p.Support, p.Species, plantStock{p.Biomass, p.NutrientReserve}); err != nil {
		return err
	}
	p.Biomass, p.NutrientReserve, p.Products = 0, 0, nil
	return nil
}
