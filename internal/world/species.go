package world

import (
	"fmt"
	"math"
	"slices"

	"symbios/generated/go/contracts"
)

// Profiles point into the bundle's private, immutable manifest. Stage order
// is part of the contract, including the perennial fruiting -> mature loop.
type speciesProfile struct {
	*contracts.SpeciesProfile
	stages           map[contracts.GrowthStage]*contracts.StageProfile
	yields           map[contracts.Slug]*contracts.PlantYield
	nutrientCapacity int64
}

func (b *Bundle) compileSpecies() error {
	v := &b.manifest.Vegetation
	if v.Species == nil || v.Founders == nil || v.SeedLots == nil {
		return fmt.Errorf("world: explicit vegetation arrays required")
	}
	if _, err := contracts.Encode(*v); err != nil {
		return fmt.Errorf("world: vegetation: %w", err)
	}
	b.species = make(map[contracts.Slug]*speciesProfile, len(v.Species))
	for i := range v.Species {
		p := &v.Species[i]
		if b.species[p.Slug] != nil {
			return fmt.Errorf("world: duplicate species %s", p.Slug)
		}
		sp := &speciesProfile{SpeciesProfile: p, stages: make(map[contracts.GrowthStage]*contracts.StageProfile), yields: make(map[contracts.Slug]*contracts.PlantYield)}
		if err := b.compileProfile(sp); err != nil {
			return fmt.Errorf("world: species %s: %w", p.Slug, err)
		}
		if err := checkWinterTraits(b.manifest.Climate.Winter.Enabled, p); err != nil {
			return fmt.Errorf("world: species %s: %w", p.Slug, err)
		}
		b.species[p.Slug] = sp
	}
	for _, k := range b.manifest.Scenery {
		if k.Species == nil {
			continue
		}
		sp := b.species[*k.Species]
		if sp == nil {
			return fmt.Errorf("world: unbound scenery species %s", *k.Species)
		}
		for _, asset := range k.AssetIDs {
			if !slices.ContainsFunc(sp.Stages, func(st contracts.StageProfile) bool { return slices.Contains(st.Assets, asset) }) {
				return fmt.Errorf("world: %s has no stage for %s", sp.Slug, asset)
			}
		}
	}
	b.founders = make(map[contracts.PlantKey]*contracts.PlantFounder, len(v.Founders))
	for i := range v.Founders {
		f := &v.Founders[i]
		sp := b.species[f.Species]
		if b.founders[f.OwnerID] != nil || sp == nil || !sp.validStock(f.Stage, f.AgeMs, f.Products) {
			return fmt.Errorf("world: invalid or duplicate founder %s", f.OwnerID)
		}
		b.founders[f.OwnerID] = f
	}
	return nil
}

// checkWinterTraits checks a species' winter traits (vegetation law 4). All
// winter physics sits behind climate.winter.enabled, so a bundle without
// winter refuses dormancy (enterDayLengthPermille above zero), deciduous and
// a bare-crown shade, which could never act. A restore then never meets a
// dormant or bare plant there: the plant section carries no dormancy.
//
// The traits must also agree: only a perennial goes dormant, and its frost
// limit lies below the soil temperature that wakes it, or a plant could wake
// into soil that kills it; only a dormant species drops its leaves, and only
// a deciduous one casts a bare-crown shade.
func checkWinterTraits(winter bool, sp *contracts.SpeciesProfile) error {
	d := sp.Dormancy
	dormant := d.EnterDayLengthPermille > 0
	switch {
	case !winter && (dormant || sp.Deciduous || sp.BareShadePermille > 0):
		return fmt.Errorf("a dormancy, deciduous or bare-shade trait needs winter")
	case dormant && sp.ReproductiveMode != contracts.ReproductiveModePerennial:
		return fmt.Errorf("dormancy needs a perennial")
	case dormant && d.FrostLimitDeciC >= d.WakeAtOrAboveDeciC:
		return fmt.Errorf("frost limit %d not below the wake threshold %d", d.FrostLimitDeciC, d.WakeAtOrAboveDeciC)
	case sp.Deciduous && !dormant:
		return fmt.Errorf("deciduous needs dormancy")
	case sp.BareShadePermille > 0 && !sp.Deciduous:
		return fmt.Errorf("bare-crown shade needs deciduous")
	}
	return nil
}

// stageAsset preserves an authored variant when possible and otherwise
// wraps its index into the destination list. Validation and growth must
// select exactly the same variant.
func stageAsset(asset contracts.Slug, from, next *contracts.StageProfile) contracts.Slug {
	if slices.Contains(next.Assets, asset) {
		return asset
	}
	return next.Assets[slices.Index(from.Assets, asset)%len(next.Assets)]
}

func (b *Bundle) compileProfile(sp *speciesProfile) error {
	for i, soil := range sp.AllowedSoils {
		if slices.Contains(sp.AllowedSoils[:i], soil) || !slices.ContainsFunc(b.manifest.Soil.Profiles, func(s contracts.SoilProfile) bool { return s.Material == soil && s.CapacityMm > 0 }) {
			return fmt.Errorf("invalid soil %s", soil)
		}
	}
	// A support can hold 64 seeds. Whole stocks must remain exact on the
	// wire. Fixed-point rates multiply by 1000 and at most one hour.
	const maxRate = (math.MaxInt64 - fieldLimit*1000) / (1000 * millisPerHour)
	if sp.SeedMass > fieldLimit/64 || sp.SeedNutrients > fieldLimit/64 || sp.ProductionPerDay > maxRate || sp.MaintenancePerDay > maxRate {
		return fmt.Errorf("unsafe seed cost or rate")
	}
	if sp.Stages[0].DurationMs > sp.ViabilityMs {
		return fmt.Errorf("seed expires before germination")
	}
	for i := range sp.Stages {
		st := &sp.Stages[i]
		if st.Stage != contracts.GrowthStageValues[i] || st.MinLightPermille > st.MaxLightPermille || st.MinMoisturePermille > st.MaxMoisturePermille || st.MinTemperatureDeciC > st.MaxTemperatureDeciC || st.WaterMlPerDay > maxRate || st.NutrientsPerDay > maxRate {
			return fmt.Errorf("invalid stage %s", st.Stage)
		}
		for j, a := range st.Assets {
			if _, ok := b.assets[a]; !ok || slices.Contains(st.Assets[:j], a) {
				return fmt.Errorf("unknown or duplicate asset %s", a)
			}
		}
		sp.stages[st.Stage] = st
	}
	// Death and the perennial return from fruiting are unconditional.
	// They cannot claim more space or block an actor on a walkable stem.
	fits := func(next, from *contracts.StageProfile) bool {
		if next.Width > from.Width || next.Depth > from.Depth || next.Height > from.Height {
			return false
		}
		for _, asset := range from.Assets {
			if !b.assets[asset].blocks && b.assets[stageAsset(asset, from, next)].blocks {
				return false
			}
		}
		return true
	}
	for i := range sp.Stages {
		st := &sp.Stages[i]
		if st.Stage != "seed" && !fits(sp.stages["withered"], st) {
			return fmt.Errorf("withered stage expands or adds blocking after %s", st.Stage)
		}
	}
	if sp.ReproductiveMode == "perennial" && !fits(sp.stages["mature"], sp.stages["fruiting"]) {
		return fmt.Errorf("mature stage expands or adds blocking on crop expiry")
	}
	seed := false
	for i := range sp.Yields {
		y := &sp.Yields[i]
		if sp.yields[y.ItemType] != nil || y.MassCost > fieldLimit/y.Quantity || y.NutrientCost > fieldLimit/y.Quantity {
			return fmt.Errorf("invalid product %s", y.ItemType)
		}
		if r := y.ClearReserve; r != nil && (y.Seed || y.Mode != contracts.PlantYieldModeGather || r.Quantity >= y.Quantity) {
			return fmt.Errorf("invalid clear reserve for %s", y.ItemType)
		}
		private := y.Mode == contracts.PlantYieldModeDisperse
		if private != (y.DurationMs == 0) || private && !y.Seed || y.Mode == contracts.PlantYieldModeClear && y.Seed {
			return fmt.Errorf("invalid product mode or duration for %s", y.ItemType)
		}
		if y.Seed {
			if seed || y.MassCost != sp.SeedMass || y.NutrientCost != sp.SeedNutrients || y.Quantity > sp.SeedsPerRelease || len(y.Stages) != 1 || y.Stages[0] != "fruiting" {
				return fmt.Errorf("invalid seed product %s", y.ItemType)
			}
			seed = true
		}
		for j, stage := range y.Stages {
			if stage == "seed" || slices.Contains(y.Stages[:j], stage) {
				return fmt.Errorf("invalid yield stage %s", stage)
			}
		}
		sp.yields[y.ItemType] = y
	}
	if sp.SeedsPerRelease > 0 && !seed {
		return fmt.Errorf("missing seed reserve")
	}
	// One active day of working stock plus space for the most costly
	// single stage. Products held by a plant have already been paid for.
	var daily, crop int64
	for _, st := range sp.Stages {
		if st.Stage != "seed" && st.Stage != "withered" {
			daily = max(daily, st.NutrientsPerDay)
			var cost plantStock
			for _, y := range sp.Yields {
				if slices.Contains(y.Stages, st.Stage) {
					if err := cost.add(0, y.NutrientCost, y.Quantity); err != nil {
						return err
					}
				}
			}
			crop = max(crop, cost.nutrients)
		}
		if o := st.Opening; o != nil && !sp.validStock(st.Stage, o.AgeMs, o.Products) {
			return fmt.Errorf("invalid %s opening", st.Stage)
		}
	}
	sp.nutrientCapacity = min(fieldLimit, daily+crop)
	return nil
}

func (sp *speciesProfile) validStock(stage contracts.GrowthStage, age int64, products []contracts.ItemStack) bool {
	if stage == "seed" || sp.stages[stage] == nil || age < 0 || age >= sp.MaxAgeMs {
		return false
	}
	for i, p := range products {
		y := sp.yields[p.ItemType]
		if y == nil || !slices.Contains(y.Stages, stage) || p.Quantity < 1 || p.Quantity > y.Quantity || slices.ContainsFunc(products[:i], func(other contracts.ItemStack) bool { return p.ItemType == other.ItemType }) {
			return false
		}
	}
	return true
}
