package world

import (
	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// LabTickReading separates withdrawals observed at the roots this tick from
// the cumulative credits of the water and nutrient ledgers.
type LabTickReading struct {
	RootWaterML, RootNutrients, UptakeML, UptakeNutrients int64
	MaxWaitTicks                                          contracts.Tick
	CapacityLimited                                       bool
	Delay                                                 *LabCapacityDelay
	ActivePatches, QueuedSeeds                            int
	FiniteML, FiniteNetML                                 int64
}

type LabGround struct {
	FieldSample
	Status            string
	Material          contracts.BlockMaterialSlug
	Wet, RainReceiver bool
	Body              contracts.WaterBodyID
	Region            contracts.WeatherRegion
}

func (s *State) LabGroundAt(bed Cell) LabGround {
	if !s.volume.Inside(bed.X, bed.Y, bed.Z) {
		return LabGround{Status: "outside"}
	}
	sample, ok := s.FieldAt(bed)
	if !ok {
		return LabGround{Status: "unknown"}
	}
	g := LabGround{FieldSample: sample, Status: "ok", Material: s.material(bed).Slug, Wet: s.volume.Wet(bed.X, bed.Y, bed.Z), Region: s.weatherRegionAt(bed.X, bed.Z)}
	rain, known := s.rainSurface(bed.X, bed.Z)
	g.RainReceiver = known && rain == bed
	slot := s.liquids.index.slotAt(Cell{bed.X, bed.Y + 1, bed.Z})
	if slot != 0 {
		g.Body = s.liquids.index.idOf(slot)
	}
	return g
}

func (s *State) LabTickReading() LabTickReading {
	var a LabTickReading
	f := s.fields
	if f == nil {
		return a
	}
	a.ActivePatches = len(f.Active)
	a.QueuedSeeds = len(f.Surface.Seeds) - f.Surface.Cursor
	a.UptakeML, a.UptakeNutrients = f.UptakeML, f.UptakeNutrients
	cadence := contracts.Tick((SoilSystem{}).Cadence(s))
	if s.Tick > 0 && s.Tick%cadence == 0 {
		for _, r := range f.Roots {
			a.RootWaterML += r.WaterUptakeML
			a.RootNutrients += r.NutrientsTaken
		}
	}
	a.MaxWaitTicks, a.Delay = s.poolWait()
	a.CapacityLimited = a.Delay != nil
	l := s.LiquidLedger("water")
	a.FiniteNetML = (l.InputIn + l.SpringOut + l.SeaOut - l.SeaIn + l.FieldIn - l.FieldOut) * 1000
	for _, id := range s.liquids.index.byID {
		b := id.slot
		if s.liquids.index.liquidOf(b) == s.bundle.fields.water && !fixedLevel(s.liquids.index.kindOf(b)) {
			a.FiniteML += s.liquids.index.litersOf(b) * 1000
		}
	}
	return a
}

// LabCapacityDelay localizes a funded, settled hold which would occupy
// the second body cell on a currently standable support.
type LabCapacityDelay struct {
	Bed                                                           Cell
	OfferML, FundedML, FilmUL, CommittedDepthMM, ProjectedDepthMM int64
	Since                                                         contracts.Tick
	Bodies, RoutingSeeds                                          int
	Body                                                          contracts.WaterBodyID
}

func (s *State) poolWait() (contracts.Tick, *LabCapacityDelay) {
	f, x := s.fields, s.liquids.index
	if len(f.Pools) == 0 {
		return 0, nil
	}
	spec, _ := s.bundle.specOf(s.bundle.fields.water)
	var age contracts.Tick
	var delay *LabCapacityDelay
	var nav *Navigation
	// Multiple funded films may feed the same pool. Compute its level
	// from the combined whole-litre credits and actual layer populations.
	var credits [maxLiquidBodies + 1]int64
	receiver := func(bed Cell) bodySlot {
		foot := Cell{bed.X, bed.Y + 1, bed.Z}
		if slot := x.slotAt(foot); slot != 0 {
			return slot
		}
		return s.claimant(foot, spec.Material)
	}
	for _, o := range f.Pools {
		age = max(age, s.Tick-o.Since)
		if amount := s.readyPool(o); amount >= 1000 {
			if slot := receiver(o.Bed); slot != 0 {
				credits[slot] += amount / 1000
			}
		}
	}
	for _, o := range f.Pools {
		// A preexisting hold can be inside the live saddle search. Its film
		// and age still count, but only the writer's resolved amount has a
		// physical destination. Comparing the raw hold with an isolated-cell
		// capacity can claim an impossible wall of water on a wide flat.
		ml := s.readyPool(o)
		if ml < 1000 {
			continue
		}
		bed := o.Bed
		if !s.volume.Inside(bed.X, bed.Y+2, bed.Z) {
			continue
		}
		slot := receiver(bed)
		var depth int64
		var body contracts.WaterBodyID
		if slot == 0 {
			depth = (ml / 1000) * 1000 / columnMLPerMM
		} else {
			body = x.idOf(slot)
			level := x.levelOf(slot)
			if !fixedLevel(x.kindOf(slot)) {
				counts := x.layers(slot)
				if x.slotAt(Cell{bed.X, bed.Y + 1, bed.Z}) == 0 {
					added := make([]int32, max(len(counts), bed.Y+2))
					copy(added, counts)
					counts = added
					counts[bed.Y+1]++
				}
				level = levelWith(x.baseMm, counts, bed.Y+2, x.litersOf(slot)+credits[slot])
			}
			depth = level - x.bottom(bed.Y+1)
		}
		if depth < blocks.LayerMm+spec.MinDepthMm {
			continue
		}
		if nav == nil {
			nav, _ = s.Navigation()
		}
		if nav != nil && nav.Standable(Cell{bed.X, bed.Y + 1, bed.Z}) {
			g, _ := s.FieldAt(bed)
			delay = &LabCapacityDelay{
				Bed: bed, OfferML: o.ML, FundedML: ml, FilmUL: 1000*g.FilmML + g.FilmRemainderUL,
				CommittedDepthMM: g.DepthMM, ProjectedDepthMM: depth, Since: o.Since,
				Bodies: len(x.byID), RoutingSeeds: len(f.Surface.Seeds) - f.Surface.Cursor, Body: body,
			}
			break
		}
	}
	return age, delay
}

type LabRegion struct {
	ID                                                      contracts.WeatherRegion
	Columns, Exposed, Supports, SoilSupports, Inundated     int64
	MoistureSumPermille, TemperatureSumDeciC, RainRemainder int64
}

func (s *State) LabRegions() [4]LabRegion {
	var out [4]LabRegion
	if s.fields == nil {
		return out
	}
	for i, id := range weatherRegions {
		r := s.weatherArea(i)
		out[i] = LabRegion{ID: id, Columns: int64((r.X1 - r.X0 + 1) * (r.Z1 - r.Z0 + 1)), RainRemainder: s.weather.Regions[i].RainRemainder}
	}
	for _, p := range s.fields.Patches {
		for j, surface := range p.terrain {
			r := &out[surface.region]
			r.Supports++
			if !p.sheltered(j) {
				r.Exposed++
			}
			if s.liquids.index.bedDepthMM(surface.bed, s.bundle.fields.water) > 0 {
				r.Inundated++
			}
		}
		for _, z := range p.Zones {
			r := &out[z.region]
			n := int64(len(z.beds))
			r.SoilSupports += n
			r.TemperatureSumDeciC += z.TempDeciC * n
			r.MoistureSumPermille += (z.WaterML*1000 + z.WaterRemainderUL) * n / z.capacityML
		}
	}
	return out
}

// LabWetColumns seeds a horizontal area measure once. Subsequent block
// batches need only resample the changed columns with LabWetColumn.
func (s *State) LabWetColumns(visit func(x, z int)) {
	w, _, d := s.volume.Size()
	for z := range d {
		for x := range w {
			if s.LabWetColumn(x, z) {
				visit(x, z)
			}
		}
	}
}
func (s *State) LabWetColumn(x, z int) bool {
	top, b := s.liquids.index.top(x, z)
	if b == 0 || s.bundle.fields == nil {
		return false
	}
	if s.liquids.index.liquidOf(b) == s.bundle.fields.water {
		return true
	}
	for y := top - 1; y >= 0; y-- {
		b = s.liquids.index.slotAt(Cell{x, y, z})
		if b != 0 && s.liquids.index.liquidOf(b) == s.bundle.fields.water {
			return true
		}
	}
	return false
}

// LabWaterBodies returns a detached copy of the bounded body list with
// authoritative levels and finite volumes, without encoding terrain chunks.
func (s *State) LabWaterBodies() []contracts.WaterBody { return s.volume.Water() }
