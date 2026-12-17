package world

import (
	"slices"

	c "symbios/generated/go/contracts"
)

// Vegetation law 4 adds perennial winter dormancy. A plant hardens on short,
// cool days, ahead of the first frosts, and wakes once its soil has stayed
// warm on lengthening days. A deciduous species is bare exactly while it is
// dormant. A species with enterDayLengthPermille 0 is never dormant, so
// these rules are inert on the installed island.
//
// While dormant a plant asks for no water or nutrients, produces nothing,
// makes no progress, holds its fruit and seed, and pays maintenancePermille
// of its maintenance. Its condition and stress hold unless the soil falls
// below frostLimitDeciC, which applies the ordinary cold response. Age keeps
// counting.
//
// A seed lot on frozen ground banks no suitable time and cannot germinate
// (settleGrowth). Frozen ground needs winter enabled, so this too is inert
// on the island.

// stepDormancy advances p's winter state over the dtMS ending now, before
// growPlant accounts for that interval. It reports whether p entered or left
// dormancy. At most one transition happens per interval.
//
// Entry needs today's day length, the share of the full day with the sun
// up (CelestialSample.DayLengthPermille), at or below enterDayLengthPermille
// and the support region's air memory at or below enterAtOrBelowDeciC. Waking needs
// lengthening days and this interval's soil at or above wakeAtOrAboveDeciC,
// for wakeAfterMs in a row, counted in WarmMS.
func (s *State) stepDormancy(p *plantRecord, sp *speciesProfile, sky CelestialSample, dtMS int64) bool {
	d := sp.Dormancy
	if d.EnterDayLengthPermille == 0 || p.Stage == "withered" {
		return false
	}
	if !p.Dormant {
		if int64(sky.DayLengthPermille) > d.EnterDayLengthPermille || s.airMemory(cellOf(p.Support)) > d.EnterAtOrBelowDeciC {
			return false
		}
		p.Dormant = true
	} else {
		soil := p.opening
		if sky.DaysShortening() || !soil.HasSoil || soil.TempDeciC < d.WakeAtOrAboveDeciC {
			p.WarmMS = 0
			return false
		}
		p.WarmMS += dtMS
		if p.WarmMS < d.WakeAfterMs {
			return false
		}
		p.Dormant, p.WarmMS = false, 0
	}
	p.Bare = p.Dormant && sp.Deciduous
	return true
}

// airMemory is the mean air temperature, in deci-degrees, of the weather
// region holding column (x, z).
func (s *State) airMemory(b Cell) int64 {
	i := slices.Index(weatherRegions[:], s.weatherRegionAt(b.X, b.Z))
	return int64(s.weather.Regions[i].TemperatureMemory / weatherMemory)
}

// crownShade is the shade p's crown casts in stage st. A bare crown casts
// its species' bare-crown shade, never more than its full shade.
func (p *plantRecord) crownShade(sp *speciesProfile, st *c.StageProfile) int64 {
	if p.Bare {
		return min(st.ShadePermille, sp.BareShadePermille)
	}
	return st.ShadePermille
}

// dormancy reports whether any species can go dormant. Only then does the
// plants section carry each plant's dormancy.
func (b *Bundle) dormancy() bool {
	return slices.ContainsFunc(b.manifest.Vegetation.Species, func(sp c.SpeciesProfile) bool {
		return sp.Dormancy.EnterDayLengthPermille > 0
	})
}

// validDormancy checks one plant's winter state: dormant only in a species
// with dormancy and never once withered, bare exactly while dormant in a
// deciduous species, and a warm run short of wakeAfterMs, zero while awake.
func (sp *speciesProfile) validDormancy(p *plantRecord) bool {
	d := sp.Dormancy
	return p.Bare == (p.Dormant && sp.Deciduous) &&
		(!p.Dormant || d.EnterDayLengthPermille > 0 && p.Stage != "withered") &&
		(p.WarmMS == 0 || p.Dormant && p.WarmMS > 0 && p.WarmMS < d.WakeAfterMs)
}
