package world

import (
	"cmp"
	"math"
	"slices"

	"symbios/generated/go/contracts"
)

// RootSample describes the latest soil interval. Uptake is an actual
// withdrawal, already included in the cumulative water and nutrient budget.
type RootSample struct {
	Support            Cell           `json:"-"`
	ConditionPermille  int64          `json:"conditionPermille"`
	WaterRequestedML   int64          `json:"waterRequestedMl"`
	WaterUptakeML      int64          `json:"waterUptakeMl"`
	NutrientsRequested int64          `json:"nutrientsRequested"`
	NutrientsTaken     int64          `json:"nutrientsTaken"`
	SubmergedTicks     contracts.Tick `json:"-"`
	LimitingFactor     contracts.Slug `json:"limitingFactor"`
}

// One record per flora entity, in ascending ID order. A soil zone can
// split or disappear without erasing a plant's history.
type rootRecord struct {
	ID contracts.EntityID `json:"id"`
	RootSample
	WaterRemainder     int64 `json:"waterRemainder"`
	NutrientRemainder  int64 `json:"nutrientRemainder"`
	ConditionRemainder int64 `json:"conditionRemainder"`
	SubmergedMS        int64 `json:"submergedMs"`
}

func (f *fieldState) rootIndex(id contracts.EntityID) (int, bool) {
	return slices.BinarySearchFunc(f.Roots, id, func(r rootRecord, id contracts.EntityID) int { return cmp.Compare(r.ID, id) })
}

func (f *fieldState) insertRoot(id contracts.EntityID) {
	i, _ := f.rootIndex(id)
	f.detach()
	f.Roots = slices.Insert(f.Roots, i, rootRecord{ID: id, RootSample: RootSample{ConditionPermille: 700, LimitingFactor: "none"}})
}

func (f *fieldState) removeRoot(id contracts.EntityID) {
	if i, ok := f.rootIndex(id); ok {
		f.detach()
		f.Roots = slices.Delete(f.Roots, i, i+1)
	}
}

// A single taproot touches the tile under the asset pivot. A neighbouring
// footprint tile, the highest deck or a lower bed cannot substitute for it.
func (s *State) rootBed(id contracts.EntityID) (Cell, FieldSample, bool) {
	e := s.entities[id]
	if e == nil || e.Kind != contracts.EntityKindFlora {
		return Cell{}, FieldSample{}, false
	}
	v, p := s.volume.Spec(), e.Transform.Position
	layer := (p.Y - v.Origin.Y) / v.BlockMeters
	y := math.Round(layer)
	if math.Abs(layer-y) > 1e-9 || y < 1 || y > float64(v.Size.Y) {
		return Cell{}, FieldSample{}, false
	}
	bed := Cell{int(math.Floor((p.X - v.Origin.X) / v.BlockMeters)), int(y) - 1, int(math.Floor((p.Z - v.Origin.Z) / v.BlockMeters))}
	sample, ok := s.FieldAt(bed)
	return bed, sample, ok && sample.HasSoil
}

// RootAt returns a detached reading for a plant currently touching soil.
func (s *State) RootAt(id contracts.EntityID) (RootSample, bool) {
	if s.fields == nil {
		return RootSample{}, false
	}
	i, ok := s.fields.rootIndex(id)
	if !ok {
		return RootSample{}, false
	}
	bed, _, ok := s.rootBed(id)
	if !ok {
		return RootSample{}, false
	}
	rec := &s.fields.Roots[i]
	out := rec.RootSample
	out.Support = bed
	out.SubmergedTicks = contracts.Tick(rec.SubmergedMS / s.StepMillis)
	return out, true
}

const (
	rootWaterPerDay     = 2400
	rootNutrientsPerDay = 48
)

func rootDemand(daily, activity, dtMS, dayMS int64, rest *int64) int64 {
	// At most 2,400 × 1,000 × 3,600,000 plus a fraction of a day.
	n := daily*activity*dtMS + *rest
	scale := dayMS * 1000
	*rest = n % scale
	return n / scale
}

func (s *State) stepRoots(dtMS int64) {
	f := s.fields
	if f == nil || len(f.Roots) == 0 || dtMS <= 0 {
		return
	}
	for dtMS > millisPerHour {
		s.stepRoots(millisPerHour)
		dtMS -= millisPerHour
	}
	f.detach()
	for i := range f.Roots {
		r := &f.Roots[i]
		bed, soil, ok := s.rootBed(r.ID)
		if !ok {
			r.RootSample = RootSample{ConditionPermille: r.ConditionPermille}
			r.SubmergedMS = 0
			r.respond("unsupported", dtMS)
			continue
		}
		// Temperature and light each cap potential demand. Sample the
		// current stock again for each ID, including previous grants.
		activity := max(0, min(1000, (soil.TempDeciC-20)*10, (420-soil.TempDeciC)*10, soil.LightPermille*1000/300))
		r.WaterRequestedML = rootDemand(rootWaterPerDay, activity, dtMS, s.Clock.DayLengthMillis, &r.WaterRemainder)
		r.NutrientsRequested = rootDemand(rootNutrientsPerDay, activity, dtMS, s.Clock.DayLengthMillis, &r.NutrientRemainder)
		j, _ := f.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
		f.supplyRoot(f.editPatch(j).zoneAt(bed), &r.RootSample)
		r.updateCondition(soil, dtMS, s.StepMillis)
	}
}

// Charge only the part of this interval after the 30-minute grace
// period. Recovery can start while shallow water still covers the bed.
func (r *rootRecord) updateCondition(soil FieldSample, dtMS, stepMS int64) {
	grace := dtMS
	if soil.ExposureDepthMM() >= 125 {
		grace = min(dtMS, max(0, millisPerHour/2-r.SubmergedMS))
		r.SubmergedMS = min(fieldLimit*stepMS, r.SubmergedMS+dtMS)
	} else {
		r.SubmergedMS = 0
	}
	if grace > 0 {
		r.respond(r.limit(soil), grace)
	}
	if dtMS > grace {
		r.respond("flood", dtMS-grace)
	}
}

// Use the pre-grant field sample so the last full grant still counts.
// Empty stores limit condition even between whole-unit requests.
func (r *rootRecord) limit(soil FieldSample) contracts.Slug {
	fill := (soil.WaterML*1000 + soil.WaterRemainderUL) / soil.CapacityML
	switch {
	case fill >= 950:
		return "waterlogged"
	case fill < 200 || r.WaterUptakeML < r.WaterRequestedML:
		return "drought"
	case soil.Nutrients == 0 || r.NutrientsTaken < r.NutrientsRequested:
		return "nutrients"
	case soil.TempDeciC < 120:
		return "cold"
	case soil.TempDeciC > 320:
		return "heat"
	case soil.LightPermille < 100:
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
	n := r.ConditionPermille*millisPerHour + r.ConditionRemainder + rate*dtMS
	n = min(1000*millisPerHour, max(0, n))
	r.ConditionPermille, r.ConditionRemainder = n/millisPerHour, n%millisPerHour
}

// A restore inserts entities before loading the field record. Match that
// exact flora sequence and bound even the last interval's diagnostics.
func (s *State) validRoots(f *fieldRecord) bool {
	day := s.Clock.DayLengthMillis
	water, nutrients := f.UptakeML, f.UptakeNutrients
	roots := f.Roots
	for _, id := range s.order {
		if s.entities[id].Kind != contracts.EntityKindFlora {
			continue
		}
		if len(roots) == 0 || roots[0].ID != id {
			return false
		}
		r := &roots[0]
		switch r.LimitingFactor {
		case "none", "unsupported", "flood", "waterlogged", "drought", "nutrients", "cold", "heat", "shade":
		default:
			return false
		}
		if r.ConditionPermille < 0 || r.ConditionPermille > 1000 || r.ConditionRemainder < 0 || r.ConditionRemainder >= millisPerHour ||
			r.ConditionPermille == 1000 && r.ConditionRemainder != 0 || r.SubmergedMS < 0 || r.SubmergedMS > fieldLimit*s.StepMillis ||
			r.WaterRemainder < 0 || r.WaterRemainder >= day*1000 || r.NutrientRemainder < 0 || r.NutrientRemainder >= day*1000 ||
			r.WaterRequestedML > (rootWaterPerDay*millisPerHour+day-1)/day || r.NutrientsRequested > (rootNutrientsPerDay*millisPerHour+day-1)/day ||
			r.WaterUptakeML < 0 || r.WaterUptakeML > min(water, r.WaterRequestedML) ||
			r.NutrientsTaken < 0 || r.NutrientsTaken > min(nutrients, r.NutrientsRequested) {
			return false
		}
		water -= r.WaterUptakeML
		nutrients -= r.NutrientsTaken
		roots = roots[1:]
	}
	return len(roots) == 0
}
