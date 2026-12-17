package world

import (
	"cmp"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Rain law 3 admits a water step's whole millimetres as snow in a region
// whose air is at or below the winter threshold. Snow enters the budget
// once, exactly as rain does: a credit on a finite pool, an exclusion on
// the sea or a spring, and on land a lazy catch against the regional depth
// that rests on the same highest exposed support rain would wet. Snow
// never soaks in, runs off or evaporates: soil law 5 melts it into film on
// its bed, which then follows the laws of film. With winter disabled
// nothing snows and the law behaves as law 2.

// bedSnow is the snowpack on one supporting bed, in mL of water.
// MeltRemainder carries the melt rate between soil steps, in units of
// 1/meltScale mL.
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

// meltScale is the denominator of a melt remainder. Melt rates are in µm
// of water per day, so 1,000 × the day length in ms makes them exact.
func (s *State) meltScale() int64 { return 1000 * s.Clock.DayLengthMillis }

// meltSnow is the melt of soil law 5, for a detached patch. Snow on a bed
// under a liquid becomes film on that bed at once, so the laws of film
// carry it into the body or the soil. Elsewhere snow melts only while the
// air is above 0 °C: each bed then melts meltMmPerDegreeDay per °C and
// meltMmPerSunDay at full light, per day, exactly to the remainder and at
// most its stock. At or below 0 °C its remainder waits unchanged.
func (s *State) meltSnow(p *fieldPatch, now [4]soilForcing, dtMS int64) {
	if len(p.Snow) == 0 {
		return
	}
	w := s.bundle.manifest.Climate.Winter
	f, x := s.fields, s.liquids.index
	scale := s.meltScale()
	kept := p.Snow[:0]
	for _, b := range p.Snow {
		ml := b.ML // a bed under a liquid gives up its whole stock
		if x.slotAt(Cell{b.Bed.X, b.Bed.Y + 1, b.Bed.Z}) == 0 {
			k, _ := slices.BinarySearchFunc(p.terrain, b.Bed, compareSurface)
			r := now[p.terrain[k].region]
			ml = 0
			if r.Air > 0 {
				// At most (100 × 50 × 500 + 100 × 1,000) µm/day × 250 mL/mm
				// × 3,600,000 ms, plus a remainder below 1,000 × 604,800,000.
				n := (100*w.MeltMmPerDegreeDay*r.Air+w.MeltMmPerSunDay*r.Light)*columnMLPerMM*dtMS + b.MeltRemainder
				b.MeltRemainder = n % scale
				ml = min(b.ML, n/scale)
			}
		}
		if ml > 0 {
			f.countMelt(ml)
			b.ML -= ml
			p.Beds = creditFilm(p.Beds, bedBalance{Bed: b.Bed, FilmML: ml})
		}
		if b.ML > 0 {
			kept = append(kept, b)
		}
	}
	clear(p.Snow[len(kept):])
	p.Snow = kept
}

// holdsSnow reports any trace of snow in a field record: a regional or
// applied snow depth, a snowpack, a published cover level or a snow counter.
// Without winter nothing snows, so restore refuses any of them.
func (r *fieldRecord) holdsSnow() bool {
	if r.SnowMM != [4]int64{} || r.AdmittedSnowML != 0 || r.ExcludedSnowML != 0 || r.MeltML != 0 {
		return true
	}
	return slices.ContainsFunc(r.Patches, func(p *fieldPatch) bool {
		return len(p.Snow) > 0 || p.AppliedSnowMM != [4]int64{} || p.CoverLevel != 0
	})
}

// countMelt adds snow turned into film to the melt diagnostic.
func (f *fieldState) countMelt(ml int64) {
	if ml > fieldLimit-f.MeltML {
		panic("world: melt volume overflow")
	}
	f.MeltML += ml
}

// insulated reports a snowpack whose mean depth over the zone's beds is at
// least insulationMm. A zone with no snow is never insulated.
func (s *State) insulated(p *fieldPatch, z *fieldZone) bool {
	w := s.bundle.manifest.Climate.Winter
	if !w.Enabled || len(p.Snow) == 0 {
		return false
	}
	var ml int64
	for _, bed := range z.beds {
		if i, ok := slices.BinarySearchFunc(p.Snow, bed, compareSnow); ok {
			ml += p.Snow[i].ML
		}
	}
	return ml > 0 && ml >= w.InsulationMm*columnMLPerMM*int64(len(z.beds))
}

// snowCovered reports a snowpack of at least coverDustingMm on bed, which
// then has neither film nor soil evaporation.
func (s *State) snowCovered(p *fieldPatch, bed Cell) bool {
	w := s.bundle.manifest.Climate.Winter
	if !w.Enabled || len(p.Snow) == 0 {
		return false
	}
	i, ok := slices.BinarySearchFunc(p.Snow, bed, compareSnow)
	return ok && p.Snow[i].ML >= w.CoverDustingMm*columnMLPerMM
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
		f.countMelt(b.ML)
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

// maxCoverPatches is the most patches one snow_cover_changed event lists.
const maxCoverPatches = 4096

// coverPublishable reports a volume whose patches align with the patch grid, so
// that each published corner is a multiple of 4. Other volumes publish no cover.
func (s *State) coverPublishable() bool {
	r := s.bundle.fields
	return s.bundle.manifest.Climate.Winter.Enabled && r.originX&(patchSide-1) == 0 && r.originZ&(patchSide-1) == 0
}

// patchCorner is the smallest local block column of a patch. The volume is
// aligned to the patch grid (see coverPublishable).
func (s *State) patchCorner(key patchKey) (x, z int64) {
	r := s.bundle.fields
	return int64(key.ChunkX*16 + key.Offset%(blocks.ChunkSize/patchSide)*patchSide - r.originX),
		int64(key.ChunkZ*16 + key.Offset/(blocks.ChunkSize/patchSide)*patchSide - r.originZ)
}

// iceCover is, for each frozen pool, the snow lying on each exposed top cell
// of its ice: all it holds in transit, shared evenly, rounded down, over its
// top cells no solid covers. That is the rain and snow credited to the pool
// and, since the revert of runoff onto the ice, only the runoff that meets the
// pool with no bed under it; all of it reads as snow until the thaw. A pool that is not frozen holds none (-1).
type iceCover [maxLiquidBodies + 1]int64

func (s *State) iceCover() *iceCover {
	var out iceCover
	for i := range out {
		out[i] = -1
	}
	if !s.liquids.anyFrozen() {
		return &out
	}
	x, f := s.liquids.index, s.fields
	var covered [maxLiquidBodies + 1]int64
	for _, c := range f.covered {
		covered[x.slotAt(c)]++
	}
	var held [maxLiquidBodies + 1]int64
	for _, c := range f.PoolRain {
		if b, ok := x.slotOf(c.Body); ok {
			held[b] = c.ML
		}
	}
	w, _, d := s.volume.Size()
	for _, e := range s.liquids.Ice {
		b, ok := x.slotOf(e.Body)
		if !ok || !e.Frozen {
			continue
		}
		out[b] = 0
		if n := x.topColumns(b, ColumnArea{X1: w - 1, Z1: d - 1}) - covered[b]; n > 0 {
			out[b] = held[b] / n
		}
	}
	return &out
}

// iceTop reports whether the highest support of column c, its bed, lies under
// a frozen pool's ice, and the snow on that ice.
func (s *State) iceTop(c Cell, ice *iceCover) (int64, bool) {
	y, b := s.liquids.index.top(c.X, c.Z)
	if y < c.Y || b == 0 || ice[b] < 0 {
		return 0, false
	}
	return ice[b], true
}

// snowyIce reports whether a top bed of p lies under ice that holds snow.
func (s *State) snowyIce(p *fieldPatch, ice *iceCover) bool {
	if !s.liquids.anyFrozen() {
		return false
	}
	for i, surface := range p.terrain {
		if ml, ok := s.iceTop(surface.bed, ice); ok && ml > 0 && !p.sheltered(i) {
			return true
		}
	}
	return false
}

// patchCover is the snow cover level of a patch from its exposed tops: the
// highest support of each column that has neither a liquid nor a roof above
// it, the beds snow can land on, and the ice of a frozen pool over such a
// support, which holds the snow iceCover gives it. The level is 2 when their
// mean snow is at least coverDeepMm, 1 at coverDustingMm, otherwise 0,
// counting snow that fell on the land but is not yet applied to the patch.
func (s *State) patchCover(p *fieldPatch, ice *iceCover) uint8 {
	w := s.bundle.manifest.Climate.Winter
	f := s.fields
	pending := p.AppliedSnowMM != f.SnowMM
	var beds, ml int64
	for i, surface := range p.terrain {
		if p.sheltered(i) {
			continue
		}
		c := surface.bed
		if y, _ := s.liquids.index.top(c.X, c.Z); y >= c.Y {
			if snow, ok := s.iceTop(c, ice); ok {
				beds++
				ml += snow
			}
			continue
		}
		beds++
		if k, ok := slices.BinarySearchFunc(p.Snow, c, compareSnow); ok {
			ml += p.Snow[k].ML
		}
		if pending {
			ml += f.snowML(p, surface.region)
		}
	}
	switch {
	case beds == 0:
		return 0
	case ml >= w.CoverDeepMm*columnMLPerMM*beds:
		return 2
	case ml >= w.CoverDustingMm*columnMLPerMM*beds:
		return 1
	}
	return 0
}

// snowCover lists the patches with a published snow level of 1 or 2, sorted by
// z then x.
func (s *State) snowCover() []contracts.SnowColumn {
	var out []contracts.SnowColumn
	if !s.coverPublishable() {
		return out
	}
	for _, p := range s.fields.Patches {
		if p.CoverLevel > 0 {
			x, z := s.patchCorner(p.Key)
			out = append(out, contracts.SnowColumn{X: x, Z: z, Level: int64(p.CoverLevel)})
		}
	}
	slices.SortFunc(out, func(a, b contracts.SnowColumn) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
	return out
}

// publishSnowCover ends a soil step. Every patch whose level differs from the
// one last published takes the new level, and the changes go out in z then x
// order, at most maxCoverPatches to an event. Patches with no snow, none
// falling on them, no snowy ice and a published level of 0 are skipped.
func (s *State) publishSnowCover(out *StepOutput) {
	if !s.coverPublishable() {
		return
	}
	f := s.fields
	f.detach()
	ice := s.iceCover()
	changed := s.uncoveredPatches()
	for i := range f.Patches {
		p := f.Patches[i]
		if p.CoverLevel == 0 && len(p.Snow) == 0 && p.AppliedSnowMM == f.SnowMM && !s.snowyIce(p, ice) {
			continue
		}
		if level := s.patchCover(p, ice); level != p.CoverLevel {
			x, z := s.patchCorner(p.Key)
			changed = append(changed, contracts.SnowPatch{X: x, Z: z, Level: int64(level)})
			f.editPatch(i).CoverLevel = level
		}
	}
	s.emitCover(out, changed, nil)
}

// emitCover drafts changed in z then x order, at most maxCoverPatches to a
// snow_cover_changed, each with the command's actor and correlation when cmd
// is set.
func (s *State) emitCover(out *StepOutput, changed []contracts.SnowPatch, cmd *contracts.ActionCommand) {
	if len(changed) == 0 {
		return
	}
	s.publicFingerprint = ""
	slices.SortFunc(changed, func(a, b contracts.SnowPatch) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
	for len(changed) > 0 {
		n := min(len(changed), maxCoverPatches)
		d := EventDraft{Payload: contracts.WorldEventPayload{
			SnowCoverChangedEvent: &contracts.SnowCoverChangedEvent{Patches: slices.Clone(changed[:n])}}}
		if cmd != nil {
			correlation := contracts.CorrelationID(cmd.CommandID)
			d.ActorID, d.SubjectIDs, d.CorrelationID = &cmd.CreatureID, []contracts.EntityID{cmd.CreatureID}, &correlation
		}
		out.Emit(d)
		changed = changed[n:]
	}
}

// uncoveredPatches takes the list of patches deleted with a published level
// and returns them at level 0, but for any patch built again since, whose own
// level stands.
func (s *State) uncoveredPatches() []contracts.SnowPatch {
	var out []contracts.SnowPatch
	for _, key := range s.uncovered {
		if _, ok := s.fields.patchIndex(key); !ok {
			x, z := s.patchCorner(key)
			out = append(out, contracts.SnowPatch{X: x, Z: z})
		}
	}
	s.uncovered = nil
	return out
}

// emitUncovered publishes at level 0, in the dig's step, the patches the dig
// deleted while they had a published level: with the patch goes the record
// the next soil step would compare, so no later step would.
func (s *State) emitUncovered(out *StepOutput, cmd contracts.ActionCommand) {
	if len(s.uncovered) > 0 {
		s.emitCover(out, s.uncoveredPatches(), &cmd)
	}
}
