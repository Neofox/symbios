package world

import (
	"cmp"
	"fmt"
	"math"
	"math/bits"
	"slices"
)

// apportion uses largest remainders, with demand in canonical owner order.
// Invalid stock or an unrepresentable total returns nil.
func apportion(stock int64, demand []int64, interval uint64) []int64 {
	if stock < 0 {
		return nil
	}
	var total int64
	for _, d := range demand {
		if d < 0 || d > math.MaxInt64-total {
			return nil
		}
		total += d
	}
	grants := make([]int64, len(demand))
	if stock >= total {
		copy(grants, demand)
		return grants
	}
	if stock == 0 {
		return grants
	}
	type fraction struct {
		index     int
		remainder uint64
	}
	fractions := make([]fraction, 0, len(demand))
	left := stock
	for i, d := range demand {
		// stock < total, so even a 128-bit product divides down to at most d.
		hi, lo := bits.Mul64(uint64(stock), uint64(d))
		q, r := bits.Div64(hi, lo, uint64(total))
		grants[i] = int64(q)
		left -= int64(q)
		if r > 0 {
			fractions = append(fractions, fraction{i, r})
		}
	}
	slices.SortStableFunc(fractions, func(a, b fraction) int { return cmp.Compare(b.remainder, a.remainder) })
	for left > 0 {
		n := 1
		for n < len(fractions) && fractions[n].remainder == fractions[0].remainder {
			n++
		}
		offset := int(interval % uint64(n))
		take := min(int(left), n)
		for i := range take {
			grants[fractions[(offset+i)%n].index]++
		}
		fractions = fractions[n:]
		left -= int64(take)
	}
	return grants
}

// Each zone pointer is unique to its opening patch. Never keep it across
// edits or write through it: editPatch may detach the entire page.
type rootGroup struct {
	patch  int
	zone   *fieldZone
	owners []int
}

func (s *State) allocateRoots(dtMS int64) error {
	if len(s.plants.Records) == 0 || dtMS <= 0 {
		return nil
	}
	for dtMS > millisPerHour {
		if err := s.allocateRoots(millisPerHour); err != nil {
			return err
		}
		dtMS -= millisPerHour
	}
	f := s.fields
	next := make([]rootRecord, len(s.plants.Records))
	transpire := make([]int64, len(s.plants.Records))

	indices := make(map[*fieldZone]int)
	var groups []rootGroup
	for i := range s.plants.Records {
		s.plants.visits++
		p := &s.plants.Records[i]
		r := &next[i]
		*r = p.rootRecord
		r.opening = FieldSample{}
		r.zeroMS, r.resting = 0, false
		r.RootSample = RootSample{ConditionPermille: p.ConditionPermille}
		if p.Stage == "withered" {
			r.LimitingFactor = "none"
			r.SubmergedMS = 0
			continue
		}
		bed, soil, ok := s.rootBed(p)
		if !ok {
			r.SubmergedMS = 0
			r.respond("unsupported", dtMS)
			continue
		}
		r.opening = soil
		sp := s.bundle.species[p.Species]
		st := sp.stages[p.Stage]
		r.LightPermille = soil.LightPermille
		r.EffectiveLightPermille = s.shadedLight(bed, int(st.Height), p.ID, soil.LightPermille)
		// A dormant plant asks for nothing. Its fractional demand waits.
		if !p.Dormant {
			activity := rootActivity(soil.TempDeciC, r.EffectiveLightPermille, sp.LightIndependent)
			r.WaterRequestedML = rootDemand(st.WaterMlPerDay, activity, dtMS, s.Clock.DayLengthMillis, &r.WaterRemainder)
			// Saturation forfeits whole uptake opportunities. Only the fractional
			// part carries over, and founders keep any opening surplus.
			demand := rootDemand(st.NutrientsPerDay, activity, dtMS, s.Clock.DayLengthMillis, &r.NutrientRemainder)
			r.NutrientsRequested = min(demand, max(0, sp.nutrientCapacity-p.NutrientReserve))
		}
		patch, _ := f.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
		z := f.Patches[patch].zoneAt(bed)
		// Transpiration asks beyond growth, through the canopy, in the light
		// reaching the plant and the warmth of the zone's air.
		if transpires(p, sp, soil) {
			activity := transpirationActivity(int64(s.weather.Regions[z.region].TemperatureDeciC), r.EffectiveLightPermille)
			transpire[i] = rootDemand(transpirationRate*canopyCells(st), activity, dtMS, s.Clock.DayLengthMillis, &r.TranspirationRemainder)
		}
		j, found := indices[z]
		if !found {
			j = len(groups)
			indices[z] = j
			groups = append(groups, rootGroup{patch: patch, zone: z})
		}
		groups[j].owners = append(groups[j].owners, i)
	}

	// Preflight the complete transfer, including reservations by earlier
	// zones, before changing any carry, stock or cumulative counter.
	interval := uint64(s.Tick) / uint64((SoilSystem{}).Cadence(s))
	waterRoom := fieldLimit - f.UptakeML
	transpirationRoom := fieldLimit - f.TranspirationML
	nutrientRoom := min(fieldLimit-f.UptakeNutrients, s.plantRoom().nutrients)
	for _, g := range groups {
		water, nutrients := make([]int64, len(g.owners)), make([]int64, len(g.owners))
		var waterTotal, nutrientTotal int64
		for j, i := range g.owners {
			water[j], nutrients[j] = next[i].WaterRequestedML, next[i].NutrientsRequested
			if water[j] > fieldLimit-waterTotal || nutrients[j] > fieldLimit-nutrientTotal {
				return fmt.Errorf("world: root demand overflow at %v", g.zone.Bed)
			}
			waterTotal += water[j]
			nutrientTotal += nutrients[j]
		}
		water = apportion(g.zone.WaterML, water, interval)
		nutrients = apportion(g.zone.Nutrients, nutrients, interval)
		if water == nil || nutrients == nil {
			return fmt.Errorf("world: invalid root allocation at %v", g.zone.Bed)
		}
		// Transpiration shares only what growth leaves above the zone's stop:
		// the stomatal threshold, raised to the highest moisture minimum of
		// any plant rooted here, dormant or not. Unmet demand is forfeited,
		// as saturated uptake is.
		granted, stop := int64(0), int64(transpirationStopPermille)
		for _, w := range water {
			granted += w
		}
		var transpireTotal int64
		transpired := make([]int64, len(g.owners))
		for j, i := range g.owners {
			stop = max(stop, stopPermille(s.bundle.species[s.plants.Records[i].Species]))
			if transpire[i] > fieldLimit-transpireTotal {
				return fmt.Errorf("world: transpiration demand overflow at %v", g.zone.Bed)
			}
			transpired[j] = transpire[i]
			transpireTotal += transpire[i]
		}
		if transpired = apportion(g.zone.aboveStopML(granted, stop), transpired, interval); transpired == nil {
			return fmt.Errorf("world: invalid transpiration at %v", g.zone.Bed)
		}
		// Supply sees the stock left after every grant in the zone, so an
		// owner's place in ID order cannot hide a neighbour's withdrawal.
		left := g.zone.Nutrients
		for _, n := range nutrients {
			left -= n
		}
		for j, i := range g.owners {
			p := &s.plants.Records[i]
			if water[j] > waterRoom || nutrients[j] > nutrientRoom || nutrients[j] > fieldLimit-p.NutrientReserve {
				return fmt.Errorf("world: root uptake overflow for %s", p.ID)
			}
			if transpired[j] > transpirationRoom {
				return fmt.Errorf("world: transpiration overflow for %s", p.ID)
			}
			waterRoom -= water[j]
			nutrientRoom -= nutrients[j]
			transpirationRoom -= transpired[j]
			r := &next[i]
			r.WaterUptakeML, r.NutrientsTaken, r.TranspiredML = water[j], nutrients[j], transpired[j]
			r.CompetingWaterML = waterTotal - r.WaterRequestedML
			r.CompetingNutrients = nutrientTotal - r.NutrientsRequested
			sp := s.bundle.species[p.Species]
			st := sp.stages[p.Stage]
			if p.Dormant {
				r.nutrition = 0
				r.rest(r.opening, dtMS, sp)
				continue
			}
			r.nutrition = r.nutrientSupply(st, p.NutrientReserve, left)
			r.updateCondition(r.opening, dtMS, s.StepMillis, sp, st)
		}
	}
	s.plants.detach()
	// Uptake can change a public condition band. Stems and crowns
	// keep their opening geometry until vegetation settles this tick.
	s.publicFingerprint = ""
	for _, g := range groups {
		z := f.editPatch(g.patch).zoneAt(g.zone.Bed)
		for _, i := range g.owners {
			z.WaterML -= next[i].WaterUptakeML + next[i].TranspiredML
			z.Nutrients -= next[i].NutrientsTaken
		}
	}
	for i, r := range next {
		p := &s.plants.Records[i]
		p.rootRecord = r
		p.NutrientReserve += r.NutrientsTaken
		f.UptakeML += r.WaterUptakeML
		f.TranspirationML += r.TranspiredML
		f.UptakeNutrients += r.NutrientsTaken
		s.plants.pools[stemPool].nutrients += r.NutrientsTaken
	}
	return nil
}
