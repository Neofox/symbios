package world

import (
	"slices"

	"symbios/generated/go/contracts"
)

// Rain law 3 admits a water step's whole millimetres as snow in a region
// whose air is at or below the winter threshold. Snow enters the budget
// once, exactly as rain does: a credit on a finite pool, an exclusion on
// the sea or a spring, and on land a lazy catch against the regional depth
// that rests on the same highest exposed support rain would wet. Snow
// never soaks in, runs off or evaporates. With winter disabled nothing
// snows and the law behaves as law 2.

// bedSnow is the snowpack on one supporting bed, in mL of water.
// MeltRemainder carries the melt rate between soil steps.
type bedSnow struct {
	Bed           Cell  `json:"bed"`
	ML            int64 `json:"ml"`
	MeltRemainder int64 `json:"meltRemainder"`
}

func compareSnow(b bedSnow, c Cell) int { return compareBed(b.Bed, c) }

func creditSnow(beds []bedSnow, bed Cell, ml int64) []bedSnow {
	i, ok := slices.BinarySearchFunc(beds, bed, compareSnow)
	if ok {
		beds[i].ML += ml
		return beds
	}
	return slices.Insert(beds, i, bedSnow{Bed: bed, ML: ml})
}

// snowing reports whether precipitation in r falls as snow.
func (s *State) snowing(r regionalWeather) bool {
	w := s.bundle.manifest.Climate.Winter
	return w.Enabled && int64(r.TemperatureDeciC) <= w.SnowAtOrBelowDeciC
}

func (s *State) admitSnow(region contracts.WeatherRegion, mm int64) {
	f := s.fields
	s.admitPrecipitation(region, mm, &f.SnowMM, &f.AdmittedSnowML, &f.ExcludedSnowML, &f.unflushedSnowML, &f.pendingSnowRegions)
}

func (f *fieldState) snowML(p *fieldPatch, region int) int64 {
	return (f.SnowMM[region] - p.AppliedSnowMM[region]) * columnMLPerMM
}

// patchSnow reads the snow awaiting its owner, as patchRain reads rain.
// When applying, p must be detached. Snow rests on the highest support of
// each column, skipping flooded columns, and never becomes film here.
func (s *State) patchSnow(p *fieldPatch, apply bool) int64 {
	f := s.fields
	if p.AppliedSnowMM == f.SnowMM {
		return 0
	}
	var total int64
	for i, surface := range p.terrain {
		if p.sheltered(i) {
			continue
		}
		ml := f.snowML(p, surface.region)
		if ml == 0 {
			continue
		}
		c := surface.bed
		if y, _ := s.liquids.index.top(c.X, c.Z); y >= c.Y {
			continue
		}
		total += ml
		if apply {
			p.Snow = creditSnow(p.Snow, c, ml)
		}
	}
	if apply {
		p.AppliedSnowMM = f.SnowMM
	}
	return total
}

// carrySnow moves an edited patch's snowpack to its rebuilt geometry. Snow
// on a support that is still exposed stays where it is. Any other bed's
// snow first melts into film on that bed, then follows the film relocation.
func (s *State) carrySnow(old, next *fieldPatch) {
	f := s.fields
	for _, b := range old.Snow {
		if k, ok := slices.BinarySearchFunc(next.terrain, b.Bed, compareSurface); ok && !next.sheltered(k) {
			next.Snow = append(next.Snow, b)
			continue
		}
		if b.ML > fieldLimit-f.MeltML {
			panic("world: melt volume overflow")
		}
		f.MeltML += b.ML
		s.relocateFilm(next, bedBalance{Bed: b.Bed, FilmML: b.ML})
	}
}

// LabSnowAt is the snowpack on the highest support of column (x, z) in
// whole mm of water, including snow not yet applied to the bed.
func (s *State) LabSnowAt(x, z int) int64 {
	p, col := s.fieldColumn(x, z)
	if len(col) == 0 {
		return 0
	}
	top := col[len(col)-1]
	var ml int64
	if i, ok := slices.BinarySearchFunc(p.Snow, top.bed, compareSnow); ok {
		ml = p.Snow[i].ML
	}
	if y, _ := s.liquids.index.top(x, z); y < top.bed.Y {
		ml += s.fields.snowML(p, top.region)
	}
	return ml / columnMLPerMM
}

// LabPrecipitationMM returns each region's cumulative rain and snow depths.
func (s *State) LabPrecipitationMM() (rain, snow [4]int64) {
	return s.fields.RainMM, s.fields.SnowMM
}
