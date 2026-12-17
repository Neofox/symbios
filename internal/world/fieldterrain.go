package world

import (
	"fmt"
	"slices"

	"symbios/internal/blocks"
)

// One supporting solid, including each lower level under an overhang.
// drop holds the landing Y plus one across each cardinal face. A zero
// means no downhill edge; -1 is an open drop to the physical floor.
type fieldSurface struct {
	bed    Cell
	region int
	zone   int // one-based index in the patch, zero for an impermeable support
	drop   [4]int16
}

func (p *fieldPatch) sheltered(i int) bool {
	c := p.terrain[i].bed
	return i+1 < len(p.terrain) && p.terrain[i+1].bed.X == c.X && p.terrain[i+1].bed.Z == c.Z
}

func compareSurface(a fieldSurface, b Cell) int { return compareBed(a.bed, b) }

// These indices follow patch key and then first supporting bed order.
// Valid only until the next terrain edit, including across a patch copy.
type zoneIndex struct{ patch, zone int }

func (s *State) zoneIndexAt(c Cell) (zoneIndex, bool) {
	i, ok := s.fields.patchIndex(s.bundle.fields.patchKey(c.X, c.Z))
	if !ok {
		return zoneIndex{}, false
	}
	surfaces := s.fields.Patches[i].terrain
	j, ok := slices.BinarySearchFunc(surfaces, c, compareSurface)
	if !ok || surfaces[j].zone == 0 {
		return zoneIndex{}, false
	}
	return zoneIndex{i, surfaces[j].zone - 1}, true
}

func (s *State) indexSurface(bed Cell) fieldSurface {
	f := fieldSurface{bed: bed, region: slices.Index(weatherRegions[:], s.weatherRegionAt(bed.X, bed.Z))}
	for i, off := range cardinal {
		x, z := bed.X+off.X, bed.Z+off.Z
		if !s.volume.Inside(x, bed.Y+1, z) || s.solid(s.volume.At(x, bed.Y+1, z)) {
			continue
		}
		f.drop[i] = -1
		for y := bed.Y; y >= 0; y-- {
			if s.solid(s.volume.At(x, y, z)) {
				f.drop[i] = 0
				if y < bed.Y {
					f.drop[i] = int16(y + 1)
				}
				break
			}
		}
	}
	return f
}

// Film balances live on the patch. Looking them up does not require
// finding all the solid surfaces in the column.
func (s *State) fieldPatchAt(x, z int) *fieldPatch {
	if !s.volume.Inside(x, 0, z) {
		return nil
	}
	i, ok := s.fields.patchIndex(s.bundle.fields.patchKey(x, z))
	if !ok {
		return nil
	}
	return s.fields.Patches[i]
}

// The terrain of a patch is sorted by column, then from lowest to highest.
func (s *State) fieldColumn(x, z int) (*fieldPatch, []fieldSurface) {
	p := s.fieldPatchAt(x, z)
	if p == nil {
		return nil, nil
	}
	// A full patch with no stacked surfaces is already a row-major grid.
	// Offset from its first local bed so a shifted world origin works too.
	if p.fullColumns {
		first := p.terrain[0].bed
		i := (z-first.Z)*patchSide + x - first.X
		return p, p.terrain[i : i+1]
	}
	start, _ := slices.BinarySearchFunc(p.terrain, Cell{x, 0, z}, compareSurface)
	end := start
	for end < len(p.terrain) && p.terrain[end].bed.X == x && p.terrain[end].bed.Z == z {
		end++
	}
	return p, p.terrain[start:end]
}

// The liquid index maintains the highest fluid independently, even if
// there is no supporting solid. Exactly one cell catches rain per column.
func (s *State) rainSurface(x, z int) (Cell, bool) {
	_, col := s.fieldColumn(x, z)
	top, _ := s.liquids.index.top(x, z)
	if len(col) > 0 && col[len(col)-1].bed.Y > top {
		return col[len(col)-1].bed, true
	}
	if top >= 0 {
		return Cell{x, top, z}, true
	}
	return Cell{}, false
}

// downhill gives strictly lower, face-connected landings in bed order.
// Traversing a flat or overtopping a saddle needs a separate water head.
func (s *State) downhill(bed Cell) []Cell {
	_, col := s.fieldColumn(bed.X, bed.Z)
	j, ok := slices.BinarySearchFunc(col, bed, compareSurface)
	if !ok {
		return nil
	}
	var out []Cell
	for i, y := range col[j].drop {
		x, z := bed.X+cardinal[i].X, bed.Z+cardinal[i].Z
		if y > 0 {
			out = append(out, Cell{x, int(y) - 1, z})
		} else if y < 0 {
			// Liquid can appear or recede independently of the solid index.
			if top, _ := s.liquids.index.top(x, z); top >= 0 {
				out = append(out, Cell{x, top, z})
			}
		}
	}
	slices.SortFunc(out, compareBed)
	return out
}

func (s *State) wakeFieldNeighbours(c Cell) {
	wake := func(x, z int) {
		key := s.bundle.fields.patchKey(x, z)
		if _, ok := s.fields.patchIndex(key); ok {
			s.fields.setActive(key, true)
		}
	}
	wake(c.X, c.Z)
	for _, off := range cardinal {
		wake(c.X+off.X, c.Z+off.Z)
	}
}

// Rebuild once per patch from the batch's final solids, then repair only
// the incoming edges of neighbouring columns. A route consists of these
// one-face edges, so no remote path survives an invalidated link.
func (s *State) rebuildBeds(changed []Cell) {
	f := s.fields
	if len(changed) == 0 {
		return
	}
	rules := s.bundle.fields
	rebuilt := make(map[patchKey]bool)
	var origins, neighbours []Cell
	for _, c := range changed {
		if !s.volume.Inside(c.X, c.Y, c.Z) {
			continue
		}
		key := rules.patchKey(c.X, c.Z)
		if !rebuilt[key] {
			rebuilt[key] = true
			x0 := c.X - ((c.X + rules.originX) & (patchSide - 1))
			z0 := c.Z - ((c.Z + rules.originZ) & (patchSide - 1))
			origins = append(origins, Cell{x0, 0, z0})
		}
		for _, off := range cardinal {
			n := Cell{c.X + off.X, 0, c.Z + off.Z}
			if rules.patchKey(n.X, n.Z) != key {
				neighbours = append(neighbours, n)
			}
		}
	}
	slices.SortFunc(origins, compareBed)
	for _, origin := range origins {
		s.rebuildPatch(origin)
	}
	s.releaseBuried(changed)
	// A floor film follows a contiguous fill at Y=0, never a roof.
	// Look up only changed floor cells against the final terrain.
	for _, c := range changed {
		if len(f.Floor) == 0 {
			break
		}
		if c.Y != 0 {
			continue
		}
		if i, ok := slices.BinarySearchFunc(f.Floor, c, compareFloor); ok && s.solid(s.at(c)) {
			j, _ := f.patchIndex(rules.patchKey(c.X, c.Z))
			s.relocateFilm(f.editPatch(j), bedBalance{Bed: c, FilmML: f.Floor[i].ML})
			f.labStocks.markSparse()
			f.Floor = slices.Delete(f.Floor, i, i+1)
		}
	}
	// Release reservations whose receiving zones disappeared or shrank.
	if len(f.Withdrawals) > 0 {
		s.beginSoilPass()
	}
	// Neighbours retain their exact zones, reserves and pending work.
	slices.SortFunc(neighbours, compareBed)
	copied := make(map[patchKey]bool)
	for _, n := range slices.Compact(neighbours) {
		p, col := s.fieldColumn(n.X, n.Z)
		if p == nil || rebuilt[p.Key] {
			continue
		}
		for _, old := range col {
			next := s.indexSurface(old.bed)
			next.zone = old.zone
			if next == old {
				continue
			}
			if !copied[p.Key] {
				i, _ := f.patchIndex(p.Key)
				p = f.editPatch(i)
				p.terrain = slices.Clone(p.terrain)
				copied[p.Key] = true
			}
			j, _ := slices.BinarySearchFunc(p.terrain, old.bed, compareSurface)
			p.terrain[j] = next
		}
	}
}

func (s *State) rebuildPatch(origin Cell) {
	f := s.fields
	key := s.bundle.fields.patchKey(origin.X, origin.Z)
	i, exists := f.patchIndex(key)
	next := s.patchGeometry(origin.X, origin.Z)
	if next == nil && !exists {
		return
	}
	if next == nil {
		next = &fieldPatch{Key: key}
	}
	f.detach()
	f.labStocks.mark(key)
	next.owner = f.owner
	f.setPatchKey(&f.thermal, key, len(next.Zones) > 0)
	// The old surfaces received their entire catch before the first
	// write. No new surface inherits rain or snow from an earlier pulse.
	next.AppliedMM, next.AppliedSnowMM = f.RainMM, f.SnowMM
	var oldMask uint8
	if exists {
		oldMask = f.Patches[i].rainRegions()
		s.tickFieldWork().EditRegionInspections += len(f.Patches[i].terrain)
	}
	s.tickFieldWork().EditRegionInspections += len(next.terrain)
	f.updateCatchment(key, oldMask, next.rainRegions())
	if exists {
		old := f.Patches[i]
		next.CoverLevel = old.CoverLevel // the published level stays until the next soil step
		s.repartition(old, next)
		for j, mark := range old.DryFlats {
			if mark == flatNone {
				continue
			}
			if k, ok := slices.BinarySearchFunc(next.terrain, old.terrain[j].bed, compareSurface); ok {
				if next.DryFlats == nil {
					next.DryFlats = make([]dryFlat, len(next.terrain))
				}
				next.DryFlats[k] = mark
			}
		}
		for j, r := range old.Evaporation {
			if r == 0 {
				continue
			}
			if k, ok := slices.BinarySearchFunc(next.terrain, old.terrain[j].bed, compareSurface); ok {
				if next.Evaporation == nil {
					next.Evaporation = make([]int64, len(next.terrain))
				}
				next.Evaporation[k] = r
			}
		}
		for _, b := range old.Beds {
			s.relocateFilm(next, b)
		}
		s.carrySnow(old, next)
		if len(next.terrain) == 0 {
			if old.CoverLevel > 0 {
				s.uncovered = append(s.uncovered, key)
			}
			f.Patches = slices.Delete(f.Patches, i, i+1)
			f.setActive(key, false)
			return
		}
		f.Patches[i] = next
	} else {
		for j := range next.Zones {
			z := &next.Zones[j]
			z.TempDeciC = int64(s.weather.Regions[z.region].TemperatureDeciC)
		}
		f.Patches = slices.Insert(f.Patches, i, next)
	}
	f.setActive(key, true)
	if len(f.Pending) > 0 {
		s.resolveSites(next)
	}
}

// bedShare gives one equal-area contribution. Earlier beds in compareBed
// order receive the indivisible units. No volume × area intermediate.
func bedShare(amount int64, index, count int) int64 {
	q := amount / int64(count)
	if int64(index) < amount%int64(count) {
		q++
	}
	return q
}

func (s *State) repartition(old, next *fieldPatch) {
	// Seed only temperature for newly exposed area. For each overlapping
	// cell replace that term with its old temperature before averaging.
	zones := make(map[Cell]*fieldZone)
	for j := range next.Zones {
		z := &next.Zones[j]
		z.TempDeciC = int64(len(z.beds)) * int64(s.weather.Regions[z.region].TemperatureDeciC)
		for _, bed := range z.beds {
			zones[bed] = z
		}
	}
	for j := range old.Zones {
		s.moveZone(&old.Zones[j], next, zones)
	}
	s.unbury(next)
	for j := range next.Zones {
		z := &next.Zones[j]
		// Average the signed residual separately. Adding a roof over
		// a cooling bed cannot advance its displayed temperature.
		n := int64(len(z.beds))
		rem := (z.TempDeciC%n*heatScale + z.HeatRemainder) / n
		z.TempDeciC, z.HeatRemainder = z.TempDeciC/n+rem/heatScale, rem%heatScale
		// A material change may also reduce capacity at the same height.
		ul := z.WaterML*1000 + z.WaterRemainderUL
		if excess := ul - z.capacityML*1000; excess > 0 {
			z.WaterML, z.WaterRemainderUL = z.capacityML, 0
			s.displaceWater(next, z.beds, excess)
		}
		// This is unused rate, never credited water. The next eligible
		// exchange consumes the carry once, even if supply is exhausted.
		z.InfiltrationCarryML = z.InfiltrationRemainder / millisPerHour
		z.InfiltrationRemainder %= millisPerHour
		z.DrainageCarryML = z.DrainageRemainder / millisPerHour
		z.DrainageRemainder %= millisPerHour
	}
	next.GroundML, next.GroundRemainderUL = old.GroundML, old.GroundRemainderUL
	next.GroundRates = old.GroundRates
	if excess := (next.GroundML-next.groundCapacityML)*1000 + next.GroundRemainderUL; excess > 0 {
		next.GroundML, next.GroundRemainderUL = next.groundCapacityML, 0
		var lost []Cell
		for i, v := range old.terrain {
			c := v.bed
			if i+1 < len(old.terrain) && old.terrain[i+1].bed.X == c.X && old.terrain[i+1].bed.Z == c.Z {
				continue
			}
			j, _ := slices.BinarySearchFunc(next.terrain, Cell{c.X, 0, c.Z}, compareSurface)
			if j == len(next.terrain) || next.terrain[j].bed.X != c.X || next.terrain[j].bed.Z != c.Z {
				lost = append(lost, c)
			}
		}
		s.displaceWater(next, lost, excess)
	}
}

func (s *State) moveZone(old *fieldZone, next *fieldPatch, zones map[Cell]*fieldZone) {
	var kept, removed []Cell
	for _, bed := range old.beds {
		if zones[bed] != nil {
			kept = append(kept, bed)
		} else {
			removed = append(removed, bed)
		}
	}
	ul := old.WaterML*1000 + old.WaterRemainderUL
	// Retain water over the remaining overlap up to its former capacity.
	// Release displaced storage at the cut, never across a ridge.
	available := old.capacityML / int64(len(old.beds)) * int64(len(kept)) * 1000
	if ul > available {
		s.displaceWater(next, removed, ul-available)
		ul = available
	}
	if len(kept) == 0 {
		// A bed whose soil a cover leaves in place keeps its equal share
		// there, unless soil alone now tops it. If a lower soil was
		// uncovered, it owns the rest.
		var receivers []*fieldZone
		left := old.Nutrients
		for i, bed := range removed {
			c, ok := s.surfaceAfterEdit(bed)
			if ok && zones[c] != nil && (!s.buriedSoil(bed) || s.soilColumn(bed, c)) {
				receivers = append(receivers, zones[c])
			} else if s.buriedSoil(bed) {
				share := bedShare(old.Nutrients, i, len(removed))
				s.bury(bed, share)
				left -= share
			}
		}
		if len(receivers) == 0 {
			s.fields.ExcavatedNutrients += left
		}
		for i, z := range receivers {
			z.Nutrients += bedShare(left, i, len(receivers))
		}
		return
	}
	for i, bed := range kept {
		z := zones[bed]
		share := bedShare(ul, i, len(kept)) + z.WaterRemainderUL
		z.WaterML += share / 1000
		z.WaterRemainderUL = share % 1000
		z.Nutrients += bedShare(old.Nutrients, i, len(kept))
		z.TempDeciC += old.TempDeciC - int64(s.weather.Regions[z.region].TemperatureDeciC)
		z.HeatRemainder += old.HeatRemainder
		z.InfiltrationRemainder += bedShare(old.InfiltrationCarryML*millisPerHour+old.InfiltrationRemainder, i, len(kept))
		z.DrainageRemainder += bedShare(old.DrainageCarryML*millisPerHour+old.DrainageRemainder, i, len(kept))
	}
}

func (s *State) displaceWater(p *fieldPatch, sites []Cell, ul int64) {
	for i, c := range sites {
		n := bedShare(ul, i, len(sites))
		if n > 0 {
			s.relocateFilm(p, bedBalance{Bed: c, FilmML: n / 1000, FilmRemainderUL: n % 1000})
		}
	}
}

func compareBalance(b bedBalance, c Cell) int { return compareBed(b.Bed, c) }

func creditFilm(balances []bedBalance, b bedBalance) []bedBalance {
	i, ok := slices.BinarySearchFunc(balances, b.Bed, compareBalance)
	if !ok {
		return slices.Insert(balances, i, b)
	}
	dst := &balances[i]
	ul := dst.FilmRemainderUL + b.FilmRemainderUL
	dst.FilmML += b.FilmML + ul/1000
	dst.FilmRemainderUL = ul % 1000
	return balances
}

func (s *State) relocateFilm(p *fieldPatch, b bedBalance) {
	bed, ok := s.surfaceAfterEdit(b.Bed)
	if !ok || bed != b.Bed {
		b.Routing = false // the old spatial key can no longer supply it
	}
	if !ok {
		s.fields.labStocks.markSparse()
		s.fields.Pending = creditFilm(s.fields.Pending, b)
		return
	}
	b.Bed = bed
	p.Beds = creditFilm(p.Beds, b)
}

// Pending sites are rare. Look up only this patch's supported columns
// rather than walking all unresolved sites on each edit.
func (s *State) resolveSites(p *fieldPatch) {
	s.fields.labStocks.markSparse()
	pending := s.fields.Pending
	for j, v := range p.terrain {
		c := v.bed
		if j > 0 && p.terrain[j-1].bed.X == c.X && p.terrain[j-1].bed.Z == c.Z {
			continue
		}
		i, _ := slices.BinarySearchFunc(pending, surfaceColumn(c), compareBalance)
		keep := i
		for i < len(pending) && pending[i].Bed.X == c.X && pending[i].Bed.Z == c.Z {
			b := pending[i]
			if bed, ok := s.surfaceAfterEdit(b.Bed); ok {
				b.Bed = bed
				p.Beds = creditFilm(p.Beds, b)
			} else {
				pending[keep] = b
				keep++
			}
			i++
		}
		pending = slices.Delete(pending, keep, i)
	}
	s.fields.Pending = pending
}

// Rain only needs each column's highest liquid. Evaporation also sees
// the surfaces below bridges and independently flooded upper floors.
// Index contiguous water runs once, then repair only edited columns.
// Body slots are resolved at use, including after a split or a merge.
type waterSurfacePage struct {
	chunk  int // horizontal chunk index, stable across copies
	owner  *fieldGeneration
	runs   []waterRun // local column order, then descending height
	hidden int        // surfaces below the highest liquid
}

type waterRun struct {
	local             uint8
	bottom, top       int16
	sheltered, hidden bool
}

func (s *State) indexWaterSurfaces() {
	const side = blocks.ChunkSize
	x := s.liquids.index
	s.fields.waterPages = nil
	for k, cols := range x.columns {
		if cols == nil {
			continue
		}
		for j, top := range cols.top {
			if top >= 0 {
				s.indexWaterColumn(k%x.nx*side+j%side, k/x.nx*side+j/side)
			}
		}
	}
}

func (s *State) indexWaterColumn(cx, cz int) {
	s.tickFieldWork().ColumnInspections++
	const side = blocks.ChunkSize
	f, x := s.fields, s.liquids.index
	k := (cz/side)*x.nx + cx/side
	local := uint8((cz%side)*side + cx%side)
	highest, _ := x.top(cx, cz)
	pageIndex, present := slices.BinarySearchFunc(f.waterPages, k, func(p *waterSurfacePage, k int) int { return p.chunk - k })
	if highest < 0 && !present {
		return
	}
	f.detach()
	var page *waterSurfacePage
	if present {
		page = f.waterPages[pageIndex]
		if page.owner != f.owner {
			page = &waterSurfacePage{chunk: k, owner: f.owner, runs: slices.Clone(page.runs), hidden: page.hidden}
			f.waterPages[pageIndex] = page
		}
	} else {
		page = &waterSurfacePage{chunk: k, owner: f.owner}
	}

	i, _ := slices.BinarySearchFunc(page.runs, local, func(run waterRun, target uint8) int { return int(run.local) - int(target) })
	end := i
	for end < len(page.runs) && page.runs[end].local == local {
		if page.runs[end].hidden {
			page.hidden--
		}
		end++
	}
	_, supports := s.fieldColumn(cx, cz)
	var small [2]waterRun
	runs := small[:0]
	for y := highest; y >= 0; {
		if s.volume.At(cx, y, cz) != s.bundle.fields.water {
			y--
			continue
		}
		top := y
		for y > 0 && s.volume.At(cx, y-1, cz) == s.bundle.fields.water {
			y--
		}
		covered := len(supports) > 0 && supports[len(supports)-1].bed.Y > top
		runs = append(runs, waterRun{local, int16(y), int16(top), covered, top < highest})
		if top < highest {
			page.hidden++
		}
		y--
	}
	page.runs = slices.Replace(page.runs, i, end, runs...)
	if len(page.runs) == 0 && present {
		f.waterPages = slices.Delete(f.waterPages, pageIndex, pageIndex+1)
	} else if len(page.runs) > 0 && !present {
		f.waterPages = slices.Insert(f.waterPages, pageIndex, page)
	}
}

// Changes to a face or one of its landings must wake water even
// between soil steps. A distant fill or drain leaves the walk intact.
func (s *State) refreshSurface(col Cell) {
	f := s.fields
	f.detach()
	neighbours := [5]Cell{col}
	for i, d := range cardinal {
		neighbours[i+1] = Cell{X: col.X + d.X, Z: col.Z + d.Z}
	}
	for _, c := range neighbours {
		if w := f.Surface.Walk; w != nil && w.contains(c) {
			f.Surface.retry()
			// A partly balanced walk may already have finalized its
			// original seed. All remaining volume is still on a bed.
			for _, bed := range w.Beds {
				s.wakeSurfaceColumn(surfaceColumn(bed))
			}
		}
		s.wakeSurfaceColumn(c)
	}
}

func (s *State) wakeSurfaceColumn(c Cell) {
	f := s.fields
	// An existing offer may have lost its support or liquid receiver.
	i, _ := slices.BinarySearchFunc(f.Pools, c, compareOffer)
	for i < len(f.Pools) && surfaceColumn(f.Pools[i].Bed) == c {
		old := f.Pools[i]
		before := len(f.Pools)
		s.queuePool(old.Bed, old.ML)
		if len(f.Pools) == before {
			i++
		}
	}
	p := s.fieldPatchAt(c.X, c.Z)
	if p == nil || len(p.Beds) == 0 && len(p.DryFlats) == 0 {
		return
	}
	j, _ := f.patchIndex(p.Key)
	if len(p.DryFlats) > 0 {
		start, _ := slices.BinarySearchFunc(p.terrain, c, compareSurface)
		for k := start; k < len(p.terrain) && surfaceColumn(p.terrain[k].bed) == c; k++ {
			if p.DryFlats[k] == flatRetained {
				p = f.editPatch(j)
				p.DryFlats[k] = flatQueued
				f.Surface.Seeds = append(f.Surface.Seeds, p.terrain[k].bed)
			}
		}
	}
	k, _ := slices.BinarySearchFunc(p.Beds, c, compareBalance)
	for k < len(p.Beds) && surfaceColumn(p.Beds[k].Bed) == c {
		if p.Beds[k].FilmML > 0 && !p.Beds[k].Routing {
			p = f.editPatch(j)
			p.Beds[k].Routing = true
			f.Surface.Seeds = append(f.Surface.Seeds, p.Beds[k].Bed)
		}
		k++
	}
}

// A full rectangle of chunks stores patches in exactly this order.
// Holes need a translation from that position to the actual sorted index.
type patchDirectory struct {
	minX, minZ, width int
	indices           []uint32
	sparse            map[patchKey]int
}

const patchesPerChunk = (blocks.ChunkSize / patchSide) * (blocks.ChunkSize / patchSide)

func (d *patchDirectory) slot(k patchKey) int {
	return ((k.ChunkZ-d.minZ)*d.width+k.ChunkX-d.minX)*patchesPerChunk + k.Offset
}

func (d *patchDirectory) hint(k patchKey) int {
	if d.sparse != nil {
		return d.sparse[k]
	}
	i := d.slot(k)
	if uint(i) < uint(len(d.indices)) {
		return int(d.indices[i])
	}
	return i
}

func newPatchDirectory(patches []*fieldPatch) patchDirectory {
	if len(patches) == 0 {
		return patchDirectory{}
	}
	// The sorted keys give both Z bounds. The first and last rows may
	// be incomplete, so scan every row for the horizontal extent.
	first := patches[0].Key
	minX, maxX := first.ChunkX, first.ChunkX
	for _, p := range patches {
		minX = min(minX, p.Key.ChunkX)
		maxX = max(maxX, p.Key.ChunkX)
	}
	d := patchDirectory{minX: minX, minZ: first.ChunkZ, width: maxX - minX + 1}
	height := patches[len(patches)-1].Key.ChunkZ - d.minZ + 1
	n := d.width * height * patchesPerChunk
	// Bound a partial grid to 32 bytes per patch (the key and index
	// alone in the sparse map). The volume spans at most 257² chunks.
	if n > 8*len(patches) {
		d.sparse = make(map[patchKey]int, len(patches))
		for i, p := range patches {
			d.sparse[p.Key] = i
		}
	} else if n != len(patches) {
		d.indices = make([]uint32, n)
		for i, p := range patches {
			d.indices[d.slot(p.Key)] = uint32(i)
		}
	}
	return d
}

// Snapshot a fast path for the initial ordered keys. Rain membership uses
// stable keys, so a local terrain edit never renumbers a whole catchment.
func (f *fieldState) indexPatchDirectory() {
	var catchments [16][]patchKey
	for _, p := range f.Patches {
		mask := p.rainRegions()
		catchments[mask] = append(catchments[mask], p.Key)
	}
	f.patchDirectory, f.catchments = newPatchDirectory(f.Patches), catchments
}

func (f *fieldState) updateCatchment(key patchKey, oldMask, newMask uint8) {
	if oldMask == newMask {
		return
	}
	if oldMask != 0 {
		keys := slices.Clone(f.catchments[oldMask])
		i, _ := slices.BinarySearchFunc(keys, key, comparePatch)
		f.catchments[oldMask] = slices.Delete(keys, i, i+1)
	}
	if newMask != 0 {
		keys := slices.Clone(f.catchments[newMask])
		i, _ := slices.BinarySearchFunc(keys, key, comparePatch)
		f.catchments[newMask] = slices.Insert(keys, i, key)
	}
}

// The regional partition can cut across a patch on a translated world.
func (p *fieldPatch) rainRegions() uint8 {
	var mask uint8
	for _, bed := range p.terrain {
		mask |= 1 << bed.region
	}
	return mask
}

func compareBuried(b buriedStock, c Cell) int { return compareBed(b.Bed, c) }

// buriedSoil reports whether c is root-zone soil under another solid.
func (s *State) buriedSoil(c Cell) bool {
	v := s.volume
	if !v.Inside(c.X, c.Y, c.Z) || !v.Inside(c.X, c.Y+1, c.Z) {
		return false
	}
	m := v.At(c.X, c.Y, c.Z)
	return s.solid(m) && s.bundle.fields.profiles[m].CapacityMm > 0 && s.solid(v.At(c.X, c.Y+1, c.Z))
}

// soilColumn reports whether every block from just above bed up to top is
// root-zone soil.
func (s *State) soilColumn(bed, top Cell) bool {
	for y := bed.Y + 1; y <= top.Y; y++ {
		if s.bundle.fields.profiles[s.volume.At(bed.X, y, bed.Z)].CapacityMm <= 0 {
			return false
		}
	}
	return true
}

// bury holds units of a covered bed's stock at that bed. The bed was a
// zone bed before this edit, so it has no record yet.
func (s *State) bury(bed Cell, units int64) {
	if units == 0 {
		return
	}
	f := s.fields
	f.detach()
	f.labStocks.markSparse()
	i, ok := slices.BinarySearchFunc(f.Buried, bed, compareBuried)
	if ok {
		panic(fmt.Sprintf("world: covered bed %v already holds buried stock", bed))
	}
	f.Buried = slices.Insert(f.Buried, i, buriedStock{Bed: bed, Nutrients: units})
}

// unbury returns held stock to the zones of uncovered beds, in zone and
// bed order.
func (s *State) unbury(p *fieldPatch) {
	f := s.fields
	if len(f.Buried) == 0 {
		return
	}
	for j := range p.Zones {
		z := &p.Zones[j]
		for _, bed := range z.beds {
			if i, ok := slices.BinarySearchFunc(f.Buried, bed, compareBuried); ok {
				f.detach()
				z.Nutrients += f.Buried[i].Nutrients
				f.Buried = slices.Delete(f.Buried, i, i+1)
				f.labStocks.markSparse()
			}
		}
	}
}

// A covered bed whose own soil an edit removed or replaced gives its stock
// to the soil now supporting the column, or exports it with the last soil.
func (s *State) releaseBuried(changed []Cell) {
	f := s.fields
	if len(f.Buried) == 0 {
		return
	}
	cells := slices.Clone(changed)
	slices.SortFunc(cells, compareBed)
	for _, c := range slices.Compact(cells) {
		i, ok := slices.BinarySearchFunc(f.Buried, c, compareBuried)
		if !ok || s.buriedSoil(c) {
			continue
		}
		f.detach()
		units := f.Buried[i].Nutrients
		f.Buried = slices.Delete(f.Buried, i, i+1)
		f.labStocks.markSparse()
		if top, ok := s.surfaceAfterEdit(c); ok {
			if j, ok := f.patchIndex(s.bundle.fields.patchKey(top.X, top.Z)); ok {
				if z := f.editPatch(j).zoneAt(top); z != nil {
					z.Nutrients += units
					continue
				}
			}
		}
		f.ExcavatedNutrients += units
	}
}

// An outstanding absorption owns its receiving space, even if it comes
// from another bed of this zone. Evaporation reserves no soil space. Do
// not replay or trim the withdrawal queue while quoting an action.
func (s *State) irrigationRoom(bed Cell) (zoneIndex, int64) {
	i, ok := s.zoneIndexAt(bed)
	if !ok || s.fields.IrrigatedML > fieldLimit-1000 {
		return zoneIndex{}, 0
	}
	zone := &s.fields.Patches[i.patch].Zones[i.zone]
	room := zone.spareML()
	for _, w := range s.fields.Withdrawals {
		if w.AbsorbML == 0 {
			continue
		}
		dest := w.Source
		dest.Y--
		if j, ok := s.zoneIndexAt(dest); ok && j == i {
			room -= w.AbsorbML
		}
	}
	return i, room
}
