package world

import (
	"fmt"

	"symbios/generated/go/contracts"
)

// Transpiration (vegetation law 5). An active plant draws water beyond its
// growth demand through its canopy. The draw grows with the canopy's area,
// the light reaching the plant and the air's warmth. allocateRoots sets each
// plant's demand beside its growth demand; transpire draws it from the
// plant's root zone later in the same soil step, after growth uptake and
// land evaporation. The water leaves the world.
//
// Calibrated on the island (W2.2, Task 3c; calibration.md in
// docs/superpowers/evidence/2026-12-18-island). On gate candidate 3,
// 1.1-1.5% of rain and snow leaves through canopies in year 2 and 1.9-2.2%
// in year 3 (docs/adr/0023-island-redesign.md).
const (
	// transpirationRate is one canopy cell's draw in mL per day in full light
	// and full warmth.
	transpirationRate = 1000
	// transpirationWarmDeciC is the air temperature of full warmth. The
	// warmth factor rises linearly from none at 0 °C.
	transpirationWarmDeciC = 250
	// transpirationStopPermille is the lowest zone fill at or below which
	// stomata close: transpiration draws only the water above it, so it
	// alone never dries a zone toward the 200‰ drying limit. A zone's stop
	// rises to the highest moisture minimum of the plants rooted in it and
	// the seed lots lying on it (stopPermille), so it alone never makes a
	// neighbour drought-limited or keeps a lot from germinating.
	transpirationStopPermille = 400
)

// canopyCells is the number of cells under a stage's crown: the disc of
// canopyRadius around the support that shadedLight uses, its centre cell
// alone at radius 0.
func canopyCells(st *contracts.StageProfile) int64 {
	r := st.CanopyRadius
	var n int64
	for dz := -r; dz <= r; dz++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dz*dz <= r*r {
				n++
			}
		}
	}
	return n
}

// transpirationActivity is the permille of a full draw: light times warmth.
func transpirationActivity(airDeciC, light int64) int64 {
	warmth := max(0, min(1000, airDeciC*1000/transpirationWarmDeciC))
	return warmth * max(0, min(1000, light)) / 1000
}

// transpires reports whether a plant draws transpiration water from its
// opening soil: it is active, so not dormant (a bare deciduous crown is
// always dormant); it has leaves, so it is not a light-independent fungus;
// and its zone is not frozen, as roots draw no water from frozen ground.
func transpires(p *plantRecord, sp *speciesProfile, soil FieldSample) bool {
	return !p.Dormant && !sp.LightIndependent && !soil.Frozen
}

// stopPermille is the fill a zone keeps from transpiration with a plant or
// a seed lot of sp in it: the stomatal threshold, or the species' highest
// moisture minimum over its seed and growing stages if that is higher.
// limit reads a fill below a stage's minimum as drought, and a lot below
// its seed stage's minimum waits, so transpiration alone never takes a
// zone below it.
func stopPermille(sp *speciesProfile) int64 {
	stop := int64(transpirationStopPermille)
	for _, st := range sp.Stages {
		if st.Stage != "withered" {
			stop = max(stop, st.MinMoisturePermille)
		}
	}
	return stop
}

// aboveStopML is the whole millilitres a zone holds above stop permille.
func (z *fieldZone) aboveStopML(stop int64) int64 {
	return max(0, (z.WaterML*1000+z.WaterRemainderUL-z.capacityML*stop)/1000)
}

// transpireGroup is one zone with transpiration demand: its plants in ID
// order and its stop.
type transpireGroup struct {
	patch  int
	zone   *fieldZone // the opening page's; never written through
	owners []int
	stop   int64
}

// transpire draws the demand allocateRoots set this soil step. Each zone's
// plants share, by apportion in ID order, the whole millilitres the zone
// holds above its stop, which the highest minimum among every plant rooted
// in the zone and every seed lot lying on it raises. Unmet demand is
// forfeited, as saturated uptake is, and never limits a plant: limit
// compares growth uptake with growth demand alone. Every demand is cleared.
func (s *State) transpire() error {
	if len(s.plants.Records) == 0 {
		return nil
	}
	f := s.fields
	zoneOf := func(bed Cell) (int, *fieldZone) {
		i, ok := f.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
		if !ok {
			return 0, nil
		}
		return i, f.Patches[i].zoneAt(bed)
	}
	indices := make(map[*fieldZone]int)
	var groups []transpireGroup
	for i := range s.plants.Records {
		if p := &s.plants.Records[i]; p.transpireDemand > 0 {
			if patch, z := zoneOf(cellOf(p.Support)); z != nil {
				if _, ok := indices[z]; !ok {
					indices[z] = len(groups)
					groups = append(groups, transpireGroup{patch: patch, zone: z, stop: transpirationStopPermille})
				}
			}
		}
	}
	if len(groups) > 0 {
		for i := range s.plants.Records {
			p := &s.plants.Records[i]
			if p.Stage == "withered" {
				continue
			}
			if _, z := zoneOf(cellOf(p.Support)); z != nil {
				if j, ok := indices[z]; ok {
					g := &groups[j]
					g.stop = max(g.stop, stopPermille(s.bundle.species[p.Species]))
					if p.transpireDemand > 0 {
						g.owners = append(g.owners, i)
					}
				}
			}
		}
		for i := range s.plants.Lots {
			l := &s.plants.Lots[i]
			if _, z := zoneOf(cellOf(l.Support)); z != nil {
				if j, ok := indices[z]; ok {
					groups[j].stop = max(groups[j].stop, stopPermille(s.bundle.species[l.Species]))
				}
			}
		}
	}
	// Preflight every draw before changing a stock or a counter.
	interval := uint64(s.Tick) / uint64((SoilSystem{}).Cadence(s))
	room := fieldLimit - f.TranspirationML
	drawn := make([][]int64, len(groups))
	for k, g := range groups {
		demand := make([]int64, len(g.owners))
		var total int64
		for j, i := range g.owners {
			d := s.plants.Records[i].transpireDemand
			if d > fieldLimit-total {
				return fmt.Errorf("world: transpiration demand overflow at %v", g.zone.Bed)
			}
			demand[j] = d
			total += d
		}
		if drawn[k] = apportion(g.zone.aboveStopML(g.stop), demand, interval); drawn[k] == nil {
			return fmt.Errorf("world: invalid transpiration at %v", g.zone.Bed)
		}
		for _, ml := range drawn[k] {
			if ml > room {
				return fmt.Errorf("world: transpiration overflow at %v", g.zone.Bed)
			}
			room -= ml
		}
	}
	s.plants.detach()
	for i := range s.plants.Records {
		s.plants.Records[i].transpireDemand = 0
	}
	for k, g := range groups {
		z := f.editPatch(g.patch).zoneAt(g.zone.Bed)
		for j, i := range g.owners {
			s.plants.Records[i].TranspiredML = drawn[k][j]
			z.WaterML -= drawn[k][j]
			f.TranspirationML += drawn[k][j]
		}
	}
	return nil
}
