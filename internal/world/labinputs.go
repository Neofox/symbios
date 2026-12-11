package world

import (
	"cmp"
	"fmt"
	"slices"
	"sort"

	"symbios/generated/go/contracts"
)

// A lab schedule belongs to the isolated kernel. It is indexed by the same
// region order as weather and contains no mutable playback cursor.
type labRain [len(weatherRegions)][]contracts.LabRainInterval

// NewLabRain validates and copies disjoint half-open intervals per region.
func NewLabRain(intervals []contracts.LabRainInterval) (RainSystem, error) {
	if len(intervals) == 0 {
		return RainSystem{}, nil
	}
	if len(intervals) > 4096 {
		return RainSystem{}, fmt.Errorf("world: too many lab rain intervals")
	}
	var schedule labRain
	for j, r := range intervals {
		if _, err := contracts.Encode(r); err != nil {
			return RainSystem{}, fmt.Errorf("world: lab rain %d: %w", j, err)
		}
		i := slices.Index(weatherRegions[:], r.Region)
		if i < 0 || r.StartTick >= r.EndTick {
			return RainSystem{}, fmt.Errorf("world: invalid lab rain interval %d", j)
		}
		schedule[i] = append(schedule[i], r)
	}
	for _, rates := range schedule {
		slices.SortFunc(rates, func(a, b contracts.LabRainInterval) int { return cmp.Compare(a.StartTick, b.StartTick) })
		for i := 1; i < len(rates); i++ {
			if rates[i].StartTick < rates[i-1].EndTick {
				return RainSystem{}, fmt.Errorf("world: overlapping lab rain in %s", rates[i].Region)
			}
		}
	}
	return RainSystem{lab: &schedule}, nil
}

// Integrate mm/h × ticks over one constant-weather segment. Only the
// overlap changes, including when a water step straddles both boundaries.
func (r *labRain) integrate(region int, start, end contracts.Tick, natural int) int64 {
	total := int64(end-start) * int64(natural)
	if r == nil || start == end {
		return total
	}
	rates := r[region]
	first := sort.Search(len(rates), func(i int) bool { return rates[i].EndTick > start })
	for _, rate := range rates[first:] {
		if rate.StartTick >= end {
			break
		}
		span := min(end, rate.EndTick) - max(start, rate.StartTick)
		total += int64(span) * (rate.MmPerHour - int64(natural))
	}
	return total
}
