package main

import (
	"cmp"
	"math"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func blockPos(bed world.Cell) contracts.BlockPos {
	return contracts.BlockPos{X: int64(bed.X), Y: int64(bed.Y), Z: int64(bed.Z)}
}

func surfaceAt(bed world.Cell, g world.LabGround) contracts.LabSurface {
	sample := contracts.LabSurface{Support: blockPos(bed), Material: g.Material, Wet: g.Wet, DepthMm: g.DepthMM,
		FilmMl: g.FilmML, PendingMl: g.PendingML, PendingDepthMm: g.PendingDepthMM, WaitTicks: g.WaitTicks,
		GroundwaterMl: g.GroundML, LightPermille: g.LightPermille}
	if g.Body != "" {
		sample.BodyID = new(g.Body)
	}
	if g.HasSoil {
		sample.Soil = &contracts.LabSoil{WaterMl: g.WaterML, CapacityMl: g.CapacityML, MoisturePermille: moisture(g),
			TemperatureDeciC: g.TempDeciC, Nutrients: g.Nutrients}
	}
	return sample
}

// W3 plants stay at their initial pivots. Index every candidate, including
// plants over currently bare rock. RootAt checks the live support after edits.
func newFieldView(start contracts.LabStart, inputs runtime.LabInputs, entities []contracts.Entity) fieldView {
	v := fieldView{start: start, inputs: inputs, plantsAt: make(map[world.Cell][]contracts.EntityID)}
	vol := start.Blocks.Volume
	for _, e := range entities {
		if e.Kind != contracts.EntityKindFlora {
			continue
		}
		v.plants = append(v.plants, e.ID)
		p := e.Transform.Position
		bed := world.Cell{
			X: int(math.Floor((p.X - vol.Origin.X) / vol.BlockMeters)),
			Y: int(math.Round((p.Y-vol.Origin.Y)/vol.BlockMeters)) - 1,
			Z: int(math.Floor((p.Z - vol.Origin.Z) / vol.BlockMeters)),
		}
		v.plantsAt[bed] = append(v.plantsAt[bed], e.ID)
	}
	slices.Sort(v.plants)
	for _, ids := range v.plantsAt {
		slices.Sort(ids)
	}
	return v
}

func (v *fieldView) sampleFrame(s *world.State, epoch contracts.Epoch, bed world.Cell) contracts.LabFrame {
	f := contracts.LabFrame{Type: "lab_fields", BundleID: v.start.BundleID, Epoch: epoch, Tick: s.Tick, EventCursor: s.DurableCursor()}
	g := s.LabGroundAt(bed)
	switch g.Status {
	case "outside":
		f.Probe.LabProbeOutside = &contracts.LabProbeOutside{Support: blockPos(bed)}
	case "unknown":
		f.Probe.LabProbeUnknown = &contracts.LabProbeUnknown{Support: blockPos(bed)}
	case "ok":
		f.Probe.LabProbeReading = &contracts.LabProbeReading{
			Sample: surfaceAt(bed, g), Weather: v.probeWeather(s, g.Region),
		}
	}
	if g.Status != "outside" {
		f.Tiles = nearbySurfaces(s, bed, v.start.Blocks.Volume.Size)
	}
	v.projectPlants(s, bed, &f)
	return f
}

// Visit rooted tiles nearest to the selected support first. At most 256
// tiles need ranking. Use remaining slots for the usual ID-ordered overview.
func (v *fieldView) projectPlants(s *world.State, selected world.Cell, f *contracts.LabFrame) {
	const limit = 64
	type plantTile struct {
		bed      world.Cell
		distance int
	}
	var nearby []plantTile
	for _, tile := range f.Tiles {
		bed := cellAt(tile.Support)
		if tile.Soil == nil || len(v.plantsAt[bed]) == 0 {
			continue
		}
		dx, dy, dz := bed.X-selected.X, bed.Y-selected.Y, bed.Z-selected.Z
		nearby = append(nearby, plantTile{bed, dx*dx + dy*dy + dz*dz})
	}
	// Stable ties retain the tile frame's (z,x) order, then entity ID.
	slices.SortStableFunc(nearby, func(a, b plantTile) int { return cmp.Compare(a.distance, b.distance) })
	included := make(map[contracts.EntityID]bool)
	add := func(id contracts.EntityID) {
		if r, ok := s.RootAt(id); ok {
			included[id] = true
			// Before species activation, use the authored phenotype and current field light.
			e := s.Entity(id)
			stage := contracts.GrowthStageMature
			if e.Growth != nil {
				stage = e.Growth.Stage
			}
			light := s.LabGroundAt(r.Support).LightPermille
			f.Plants = append(f.Plants, contracts.LabPlant{
				OwnerID: contracts.PlantKey(id), Species: e.AssetID, Stage: stage, Support: blockPos(r.Support),
				LightPermille: light, EffectiveLightPermille: light, ConditionPermille: r.ConditionPermille,
				WaterRequestedMl: r.WaterRequestedML, WaterUptakeMl: r.WaterUptakeML, NutrientsRequested: r.NutrientsRequested,
				NutrientsTaken: r.NutrientsTaken, SubmergedTicks: r.SubmergedTicks, LimitingFactor: r.LimitingFactor})
		}
	}
localPlants:
	for _, tile := range nearby {
		for _, id := range v.plantsAt[tile.bed] {
			if len(f.Plants) == limit {
				break localPlants
			}
			add(id)
		}
	}
	for _, id := range v.plants {
		if len(f.Plants) == limit {
			break
		}
		if !included[id] {
			add(id)
		}
	}
	slices.SortFunc(f.Plants, func(a, b contracts.LabPlant) int { return cmp.Compare(a.OwnerID, b.OwnerID) })
}

// Project the effective rain rate at this tick without changing the
// detached regional reading used by the natural weather experiment.
func (v *fieldView) probeWeather(s *world.State, region contracts.WeatherRegion) contracts.Environment {
	weather, _ := s.EnvironmentForRegion(region)
	for _, r := range v.inputs.Rain {
		if r.Region != region || s.Tick < r.StartTick || s.Tick >= r.EndTick {
			continue
		}
		for i, val := range weather.Variables {
			if val.Variable == contracts.EnvironmentVariablePrecipitationRate {
				weather.Variables[i].Value = float64(r.MmPerHour)
				weather.Variables[i].UpdatedTick = s.Tick
				return weather
			}
		}
	}
	return weather
}

// One nearby support per column in a 16x16 window. Choose the closest
// elevation in a bounded vertical band, preferring the lower bed on ties.
// Picking below a bridge therefore samples the floor and picking its deck
// shows the deck, even when both occupy the same column.
func nearbySurfaces(s *world.State, bed world.Cell, size contracts.BlockExtent) []contracts.LabSurface {
	const half = 8
	var tiles []contracts.LabSurface
	for z := max(0, bed.Z-half); z < min(int(size.Z), bed.Z+half); z++ {
		for x := max(0, bed.X-half); x < min(int(size.X), bed.X+half); x++ {
			for delta := 0; delta <= half; delta++ {
				p := world.Cell{X: x, Y: bed.Y - delta, Z: z}
				if g := s.LabGroundAt(p); g.Status == "ok" {
					tiles = append(tiles, surfaceAt(p, g))
					break
				}
				if delta > 0 {
					p.Y = bed.Y + delta
					if g := s.LabGroundAt(p); g.Status == "ok" {
						tiles = append(tiles, surfaceAt(p, g))
						break
					}
				}
			}
		}
	}
	return tiles
}
