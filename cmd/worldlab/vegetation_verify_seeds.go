package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// Cohorts share species, support and release tick. At tick zero different
// opening ages occupy adjacent ordinal ranges but are separate cohorts.
type seedOwner struct {
	parent     c.PlantKey
	openingAge int64
}

type seedGroup struct {
	pos        c.BlockPos
	species    c.Slug
	tick       c.Tick
	openingAge int64
}

type seedIndex struct {
	seeds              map[c.LabTraceSelection]seedOwner
	sizes              map[seedGroup]int64
	seedlings, cohorts map[c.BlockPos]int64
	patches            map[[2]int64]int64
	originX, originZ   int64
}

func (b *receiptBook) openingSeeds(m c.WorldManifest) error {
	v := m.Blocks.Volume
	b.seedIndex = seedIndex{
		seeds:     map[c.LabTraceSelection]seedOwner{},
		sizes:     map[seedGroup]int64{},
		seedlings: map[c.BlockPos]int64{},
		cohorts:   map[c.BlockPos]int64{},
		patches:   map[[2]int64]int64{},
		originX:   int64(math.Floor(v.Origin.X / v.BlockMeters)),
		originZ:   int64(math.Floor(v.Origin.Z / v.BlockMeters)),
	}
	lots := slices.Clone(m.Vegetation.SeedLots)
	slices.SortFunc(lots, func(a, b c.SeedLot) int { return cmp.Compare(b.AgeMs, a.AgeMs) })
	next := map[c.LabTraceSelection]int64{}
	for _, lot := range lots {
		key := c.LabTraceSelection{Species: lot.Species, Support: lot.Support}
		for range lot.Count {
			k := key
			k.Ordinal = next[key]
			if err := b.addSeed(k, seedOwner{openingAge: lot.AgeMs}); err != nil {
				return err
			}
			next[key]++
		}
	}
	return nil
}

// W3 patches are four columns square in signed absolute block coordinates.
// Stacked supports compete for the same patch budget.
func (b *seedIndex) patch(pos c.BlockPos) [2]int64 {
	return [2]int64{(pos.X + b.originX) >> 2, (pos.Z + b.originZ) >> 2}
}

func (b *receiptBook) addSeed(k c.LabTraceSelection, owner seedOwner) error {
	pos := k.Support
	group := seedGroup{pos, k.Species, k.CohortTick, owner.openingAge}
	size := b.sizes[group]
	if _, ok := b.seeds[k]; ok || k.CohortTick != 0 && k.Ordinal != size {
		return fmt.Errorf("invalid or duplicate seed ordinal at %v", pos)
	}
	patch := b.patch(pos)
	if b.seedlings[pos] >= 64 || size == 0 && b.cohorts[pos] >= 16 || b.patches[patch] >= 1024 {
		return fmt.Errorf("seed capacity at %v: %d seeds, %d cohorts, %d in patch", pos, b.seedlings[pos], b.cohorts[pos], b.patches[patch])
	}
	b.seeds[k] = owner
	if size == 0 {
		b.cohorts[pos]++
	}
	b.sizes[group]++
	b.seedlings[pos]++
	b.patches[patch]++
	b.regions(pos, k.Species, func(key populationKey) { b.population(key).Seeds++ })
	return nil
}

// A remap only renumbers survivors. Germination, expiry and excavation
// release a cohort slot only when the last member leaves.
func (b *receiptBook) removeSeed(k c.LabTraceSelection) {
	pos := k.Support
	group := seedGroup{pos, k.Species, k.CohortTick, b.seeds[k].openingAge}
	delete(b.seeds, k)
	b.sizes[group]--
	if b.sizes[group] == 0 {
		delete(b.sizes, group)
		b.cohorts[pos]--
	}
	b.seedlings[pos]--
	b.patches[b.patch(pos)]--
	b.regions(pos, k.Species, func(key populationKey) { b.population(key).Seeds-- })
}

// A founder can start partway through fruiting. For recruits, use
// germination time rather than the potentially stale daily stage. At
// full productivity each stage takes whole vegetation intervals and
// progress resets at each transition.
func (r *vegetationRun) canRelease(p c.SpeciesProfile, born, tick c.Tick) bool {
	if born == 0 {
		return true
	}
	interval := int64(r.cadence) * r.report.Clock.StepMillis
	var steps int64
	for _, st := range p.Stages {
		switch st.Stage {
		case "sprout", "young", "mature", "fruiting":
			steps += (st.DurationMs + interval - 1) / interval
		}
	}
	return tick-born >= c.Tick(steps)*r.cadence
}

// Probe the most recent restored terrain. Solid edits have their own pins.
func seedLaunch(p c.SpeciesProfile, from c.BlockPos, terrain func(world.Cell) world.LabTerrainCell) (world.Cell, bool) {
	start := cellAt(from)
	if terrain == nil || !terrain(start).Solid {
		return start, false
	}
	for _, stage := range p.Stages {
		if stage.Stage != "fruiting" {
			continue
		}
		for range stage.Height {
			next := start
			next.Y++
			if cell := terrain(next); !cell.Inside || cell.Solid {
				break
			}
			start = next
		}
		return start, true
	}
	return start, false
}

// Receipts give the landing, not the random draw. Check that at least one
// legal nonzero draw can reach it, including draws clipped by a wall.
func validLanding(p c.SpeciesProfile, from, to c.BlockPos, terrain func(world.Cell) world.LabTerrainCell) bool {
	dx, dz, r := to.X-from.X, to.Z-from.Z, p.DispersalRadius
	if dx < -r || dx > r || dz < -r || dz > r || dx*dx+dz*dz > r*r {
		return false
	}
	start, ok := seedLaunch(p, from, terrain)
	if !ok {
		return false
	}
	// Drop from the launch height onto the first solid face. A buried
	// soil block or a different material cannot receive a viable lot.
	bed := cellAt(to)
	support := terrain(bed)
	if start.Y == int(from.Y) || bed.Y >= start.Y || !support.Solid || !slices.Contains(p.AllowedSoils, support.Soil) {
		return false
	}
	for bed.Y < start.Y {
		bed.Y++
		if cell := terrain(bed); !cell.Inside || cell.Solid {
			return false
		}
	}
	// Most landings come from the direct draw. If it fails, a longer
	// vector may enter the target cell along a different line and stop
	// there. The species radius is bounded to sixteen blocks.
	if (dx != 0 || dz != 0) && flightEnd(start, int(dx), int(dz), terrain) == bed {
		return true
	}
	for x := -r; x <= r; x++ {
		for z := -r; z <= r; z++ {
			if x*x+z*z <= dx*dx+dz*dz || x*x+z*z > r*r {
				continue
			}
			if flightEnd(start, int(x), int(z), terrain) == bed {
				return true
			}
		}
	}
	return false
}

// Loss receipts have no target. At least one legal draw must allow the
// reported exit or an in-bounds drop without a usable first solid face.
func validSeedLoss(p c.SpeciesProfile, from c.BlockPos, offMap bool, terrain func(world.Cell) world.LabTerrainCell) bool {
	start, ok := seedLaunch(p, from, terrain)
	if !ok {
		return false
	}
	r := int(p.DispersalRadius)
	if r == 0 || start.Y == int(from.Y) {
		return !offMap
	}
	for dx := -r; dx <= r; dx++ {
		for dz := -r; dz <= r; dz++ {
			if d := dx*dx + dz*dz; d == 0 || d > r*r {
				continue
			}
			// In a rectangular volume, only rays aimed outside can exit.
			// A wall can still clip one onto an unsuitable face inside.
			if offMap && terrain(world.Cell{X: start.X + dx, Y: start.Y, Z: start.Z + dz}).Inside {
				continue
			}
			end := flightEnd(start, dx, dz, terrain)
			cell := terrain(end)
			if !cell.Inside {
				if offMap {
					return true
				}
				continue
			}
			if !offMap {
				for end.Y > 0 && !cell.Solid {
					end.Y--
					cell = terrain(end)
				}
				if !cell.Solid || !slices.Contains(p.AllowedSoils, cell.Soil) {
					return true
				}
			}
		}
	}
	return false
}

// Walk the horizontal ray from one cell centre to another. Each successive
// face crossing is a half step, then full steps along that axis. Scale both
// times by 2*|dx|*|dz| for exact corner ties. A zero component keeps the
// other axis's crossing time at zero, so only that axis advances. An exit
// returns the first cell outside the volume.
func flightEnd(pos world.Cell, dx, dz int, terrain func(world.Cell) world.LabTerrainCell) world.Cell {
	sx, sz := cmp.Compare(dx, 0), cmp.Compare(dz, 0)
	nx, nz := dx*sx, dz*sz
	endX, endZ := pos.X+dx, pos.Z+dz
	tx, tz := nz, nx
	for pos.X != endX || pos.Z != endZ {
		next := pos
		stepX, stepZ := tx <= tz, tz <= tx
		if stepX {
			next.X += sx
			tx += 2 * nz
		}
		if stepZ {
			next.Z += sz
			tz += 2 * nx
		}
		if stepX && stepZ && (terrain(world.Cell{X: next.X, Y: pos.Y, Z: pos.Z}).Solid ||
			terrain(world.Cell{X: pos.X, Y: pos.Y, Z: next.Z}).Solid) {
			break
		}
		cell := terrain(next)
		if !cell.Inside {
			return next
		}
		if cell.Solid {
			break
		}
		pos = next
	}
	return pos
}
