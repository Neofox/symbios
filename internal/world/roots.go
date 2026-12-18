package world

import "symbios/generated/go/contracts"

// RootSample describes the latest soil interval. Uptake is an actual
// withdrawal, already included in the cumulative water and nutrient budget.
type RootSample struct {
	LightPermille          int64          `json:"lightPermille"`
	EffectiveLightPermille int64          `json:"effectiveLightPermille"`
	CompetingWaterML       int64          `json:"competingWaterMl"`
	CompetingNutrients     int64          `json:"competingNutrients"`
	Support                Cell           `json:"-"`
	ConditionPermille      int64          `json:"conditionPermille"`
	WaterRequestedML       int64          `json:"waterRequestedMl"`
	WaterUptakeML          int64          `json:"waterUptakeMl"`
	NutrientsRequested     int64          `json:"nutrientsRequested"`
	NutrientsTaken         int64          `json:"nutrientsTaken"`
	TranspiredML           int64          `json:"transpiredMl"` // beyond growth demand; left the world (vegetation law 5)
	SubmergedTicks         contracts.Tick `json:"-"`
	LimitingFactor         contracts.Slug `json:"limitingFactor"`
}

// Embedded in the owner. A soil zone can
// split or disappear without erasing a plant's history.
type rootRecord struct {
	// Only for the vegetation pass of this same tick. Every new soil pass
	// replaces this sample. Only the resulting readings survive a checkpoint.
	opening   FieldSample
	nutrition int64 // permille available for stress and growth in this interval
	zeroMS    int64 // terminal time at zero condition in this interval
	resting   bool  // a dormant plant held its condition over this interval
	// transpireDemand is this soil step's transpiration demand, set by
	// allocateRoots and drawn and cleared by transpire in the same step.
	transpireDemand int64
	RootSample
	WaterRemainder     int64 `json:"waterRemainder"`
	NutrientRemainder  int64 `json:"nutrientRemainder"`
	ConditionRemainder int64 `json:"conditionRemainder"`
	SubmergedMS        int64 `json:"submergedMs"`
	// TranspirationRemainder carries the fractional transpiration demand.
	TranspirationRemainder int64 `json:"transpirationRemainder"`
}

func (s *State) rootBed(p *plantRecord) (Cell, FieldSample, bool) {
	bed := cellOf(p.Support)
	sample, ok := s.FieldAt(bed)
	return bed, sample, ok && sample.HasSoil
}

// RootAt returns a detached reading for a named plant touching soil.
func (s *State) RootAt(id contracts.EntityID) (RootSample, bool) {
	rec, ok := s.plant(contracts.PlantKey(id))
	if !ok || s.entities[id] == nil {
		return RootSample{}, false
	}
	bed, _, ok := s.rootBed(rec)
	if !ok {
		return RootSample{}, false
	}
	out := rec.RootSample
	out.Support = bed
	out.SubmergedTicks = contracts.Tick(rec.SubmergedMS / s.StepMillis)
	return out, true
}

func rootDemand(daily, activity, dtMS, dayMS int64, rest *int64) int64 {
	// compileProfile bounds daily × 1,000 × one hour plus the carry.
	n := daily*activity*dtMS + *rest
	scale := dayMS * 1000
	*rest = n % scale
	return n / scale
}

// Charge only the part of this interval after the species grace
// period. Recovery can start while shallow water still covers the bed.
func (r *rootRecord) updateCondition(soil FieldSample, dtMS, stepMS int64, sp *speciesProfile, st *contracts.StageProfile) {
	grace := r.submerge(soil, dtMS, stepMS, sp)
	if grace > 0 {
		r.respond(r.limit(soil, st, sp.LightIndependent), grace)
	}
	if dtMS > grace {
		r.respond("flood", dtMS-grace)
	}
}

// submerge advances the flood clock and returns the part of this interval
// still inside the species grace period.
func (r *rootRecord) submerge(soil FieldSample, dtMS, stepMS int64, sp *speciesProfile) int64 {
	if soil.ExposureDepthMM() < sp.FloodDepthMm {
		r.SubmergedMS = 0
		return dtMS
	}
	grace := min(dtMS, max(0, sp.FloodGraceMs-r.SubmergedMS))
	r.SubmergedMS = min(fieldLimit*stepMS, r.SubmergedMS+dtMS)
	return grace
}

// rest holds a dormant plant's condition, and so its stress, over the
// interval. Its flood clock is paused, neither run nor reset, so a plant that
// wakes under water is not killed at once by the time it slept. Only soil
// below the species frost limit applies the ordinary cold response. Ground
// dug away still kills it (the unsupported response, before rest).
func (r *rootRecord) rest(soil FieldSample, dtMS int64, sp *speciesProfile) {
	if soil.TempDeciC < sp.Dormancy.FrostLimitDeciC {
		r.respond("cold", dtMS)
		return
	}
	r.LimitingFactor, r.resting = "none", true
}

// A missed withdrawal can be buffered by free reserves. A zero request
// between integer draws cannot feed a plant whose bed and reserves are
// both empty. left is the zone's stock after every grant of this
// interval. Freeze the result before maintenance and stage costs.
func (r *rootRecord) nutrientSupply(st *contracts.StageProfile, reserve, left int64) int64 {
	if st.NutrientsPerDay == 0 {
		return 1000
	}
	available := reserve + r.NutrientsTaken
	if r.NutrientsRequested == 0 && available == 0 && left == 0 {
		return 0
	}
	return grantFraction(min(available, r.NutrientsRequested), r.NutrientsRequested)
}

// A light-independent species has no light limit at either end.
func (r *rootRecord) limit(soil FieldSample, st *contracts.StageProfile, lightIndependent bool) contracts.Slug {
	fill := (soil.WaterML*1000 + soil.WaterRemainderUL) / soil.CapacityML
	switch {
	case fill > st.MaxMoisturePermille:
		return "waterlogged"
	case fill < st.MinMoisturePermille || r.WaterUptakeML < r.WaterRequestedML:
		return "drought"
	case r.nutrition < 1000:
		return "nutrients"
	case soil.TempDeciC < st.MinTemperatureDeciC:
		return "cold"
	case soil.TempDeciC > st.MaxTemperatureDeciC:
		return "heat"
	case !lightIndependent && r.EffectiveLightPermille > st.MaxLightPermille:
		return "excess_light"
	case !lightIndependent && r.EffectiveLightPermille < st.MinLightPermille:
		return "shade"
	default:
		return "none"
	}
}

func (r *rootRecord) respond(factor contracts.Slug, dtMS int64) {
	r.LimitingFactor = factor
	rate := int64(-120)
	switch factor {
	case "none":
		rate = 90
	case "shade":
		rate = -18 // ordinary nights cost less than the following daylight can restore
	}
	start := r.ConditionPermille*millisPerHour + r.ConditionRemainder
	// A flood grace boundary can split this interval into two responses.
	if rate > 0 {
		r.zeroMS = 0
	} else {
		untilZero := (start - rate - 1) / (-rate)
		r.zeroMS += max(0, dtMS-untilZero)
	}
	n := start + rate*dtMS
	n = min(1000*millisPerHour, max(0, n))
	r.ConditionPermille, r.ConditionRemainder = n/millisPerHour, n%millisPerHour
}

// Bound even the last interval's diagnostics against cumulative withdrawals.
func (s *State) validRoots(f *fieldRecord) bool {
	day := s.Clock.DayLengthMillis
	water, nutrients, transpired := f.UptakeML, f.UptakeNutrients, f.TranspirationML
	for i := range s.plants.Records {
		r := &s.plants.Records[i]
		// Growth may have advanced the stage since the last soil interval.
		sp := s.bundle.species[r.Species]
		if sp == nil {
			return false
		}
		var waterRate, nutrientRate, transpirationMax int64
		for _, st := range sp.Stages {
			waterRate = max(waterRate, st.WaterMlPerDay)
			nutrientRate = max(nutrientRate, st.NutrientsPerDay)
			transpirationMax = max(transpirationMax, transpirationRate*canopyCells(&st))
		}
		switch r.LimitingFactor {
		case "none", "blocked", "unsupported", "flood", "waterlogged", "drought", "nutrients", "cold", "heat", "shade", "excess_light":
		default:
			return false
		}
		if r.ConditionPermille < 0 || r.ConditionPermille > 1000 || r.ConditionRemainder < 0 || r.ConditionRemainder >= millisPerHour ||
			r.ConditionPermille == 1000 && r.ConditionRemainder != 0 || r.SubmergedMS < 0 || r.SubmergedMS > fieldLimit*s.StepMillis ||
			r.WaterRemainder < 0 || r.WaterRemainder >= day*1000 || r.NutrientRemainder < 0 || r.NutrientRemainder >= day*1000 ||
			r.LightPermille < 0 || r.LightPermille > 1000 || r.EffectiveLightPermille < 0 || r.EffectiveLightPermille > r.LightPermille ||
			r.CompetingWaterML < 0 || r.CompetingWaterML > fieldLimit || r.CompetingNutrients < 0 || r.CompetingNutrients > fieldLimit ||
			r.WaterRequestedML > (waterRate*millisPerHour+day-1)/day || r.NutrientsRequested > (nutrientRate*millisPerHour+day-1)/day ||
			r.WaterUptakeML < 0 || r.WaterUptakeML > min(water, r.WaterRequestedML) ||
			r.NutrientsTaken < 0 || r.NutrientsTaken > min(nutrients, r.NutrientsRequested) ||
			r.TranspirationRemainder < 0 || r.TranspirationRemainder >= day*1000 ||
			r.TranspiredML < 0 || r.TranspiredML > min(transpired, (transpirationMax*millisPerHour+day-1)/day) ||
			sp.LightIndependent && r.TranspiredML != 0 {
			return false
		}
		water -= r.WaterUptakeML
		nutrients -= r.NutrientsTaken
		transpired -= r.TranspiredML
	}
	return true
}
