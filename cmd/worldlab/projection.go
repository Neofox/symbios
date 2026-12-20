package main

import (
	"cmp"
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
			TemperatureDeciC: g.TempDeciC, Nutrients: g.Nutrients, SnowMm: g.SnowMM, Frozen: g.Frozen}
	}
	return sample
}

func newFieldView(start contracts.LabStart, inputs runtime.LabInputs) fieldView {
	return fieldView{start: start, inputs: inputs, now: vegetationNow}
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
	v.projectVegetation(s, bed, &f)
	return f
}

// Retain only the closest 64 owners. Compare the full supporting cell so
// another storey can never displace the selected owner. Equal distances
// preserve the kernel's stable owner order.
func (v *fieldView) projectVegetation(s *world.State, bed world.Cell, f *contracts.LabFrame) {
	probe := s.LabVegetationAt(blockPos(bed))
	f.Vegetation = &probe
	distance := func(p contracts.LabPlant) int64 {
		dx, dy, dz := p.Support.X-probe.Support.X, p.Support.Y-probe.Support.Y, p.Support.Z-probe.Support.Z
		return dx*dx + dy*dy + dz*dz
	}
	s.LabPlants(func(p contracts.LabPlant, _ int64) {
		d := distance(p)
		if len(f.Plants) == 64 && distance(f.Plants[63]) <= d {
			return
		}
		i, _ := slices.BinarySearchFunc(f.Plants, d, func(q contracts.LabPlant, d int64) int { return cmp.Compare(distance(q), d+1) })
		f.Plants = slices.Insert(f.Plants, i, p)
		if len(f.Plants) > 64 {
			f.Plants = f.Plants[:64]
		}
	})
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
