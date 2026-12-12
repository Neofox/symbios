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

// A nonzero draw can stop in the launch column only at the first crossing.
// Require both a real obstruction at fruit height and the original support.
// Probe the most recent restored terrain. Solid edits have their own pins.
func validLanding(p c.SpeciesProfile, from, to c.BlockPos, terrain func(world.Cell) world.LabTerrainCell) bool {
	dx, dz, r := to.X-from.X, to.Z-from.Z, p.DispersalRadius
	if dx < -r || dx > r || dz < -r || dz > r || dx*dx+dz*dz > r*r {
		return false
	}
	if terrain == nil {
		return false
	}
	start := cellAt(from)
	if !terrain(start).Solid {
		return false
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
		break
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
	if dx != 0 || dz != 0 {
		return true
	}
	if to != from {
		return false
	}
	for x := -1; x <= 1; x++ {
		for z := -1; z <= 1; z++ {
			if x == 0 && z == 0 || int64(x*x+z*z) > r*r {
				continue
			}
			if terrain(world.Cell{X: start.X + x, Y: start.Y, Z: start.Z + z}).Solid {
				return true
			}
		}
	}
	return false
}
