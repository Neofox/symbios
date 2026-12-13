package main

import (
	"fmt"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Compare flat grass, one half-block above a coastal sea. No uphill catchment or spring.
func TestCoastalBalance(t *testing.T) {
	island, _, err := runtime.LoadLabSeed(labPath("worlds/island"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		head, minimum int64
		dry           int
		trees         bool
	}{
		{"reference", 375, 125, -1, false},
		{"flat", 375, 125, -1, false},
		{"south", 375, 125, -1, false},
		{"head", 125, 125, -1, false},
		{"dry", 375, 125, 60, false},
		{"noRain", 375, 125, 0, false},
		{"thin", 125, 50, -1, false},
		{"shallow", 50, 50, -1, false},
		{"trees", 375, 125, -1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, err := newPlot("coast", 16, 32, 16, c.Vec3{X: -4, Y: -2, Z: -4})
			if err != nil {
				t.Fatal(err)
			}
			l.manifest.Seed = 20261208
			l.manifest.Clock = island.Clock
			l.manifest.Climate = island.Climate
			l.manifest.Soil.GroundwaterInitialFillPermille = island.Soil.GroundwaterInitialFillPermille
			l.manifest.Soil.GroundwaterCapacityMm = island.Soil.GroundwaterCapacityMm
			for _, p := range island.Soil.Profiles {
				if p.Material == "grass" {
					for i, q := range l.manifest.Soil.Profiles {
						if q.Material == p.Material {
							l.manifest.Soil.Profiles[i] = p
						}
					}
				}
			}
			spec := l.manifest.Blocks.Materials[l.indices["water"]].Liquid
			spec.SpillHeadMm = tc.head
			spec.MinDepthMm = tc.minimum
			for z := range 16 {
				for x := range 16 {
					if x < 12 {
						l.column(x, 4, z, "grass")
					} else {
						l.column(x, 3, z, "stone")
					}
				}
			}
			zDip := 0
			if tc.name == "south" {
				zDip = 15
			}
			if tc.name != "flat" {
				l.set(0, 4, zDip, "air")
				l.set(0, 3, zDip, "grass")
			}
			l.water("wb_tide", "sea", 12, 4, 0, 4, 16, 375)
			if tc.trees {
				for z := 2; z < 16; z += 4 {
					for x := 2; x < 12; x += 4 {
						l.founder("flora.pine", "mature", x, 4, z, 500)
					}
				}
			}
			d, err := l.build()
			if err != nil {
				t.Fatal(err)
			}
			var in runtime.LabInputs
			const ticks = 90 * gardenDay
			if tc.dry >= 0 {
				forceRain(&in, c.Tick(tc.dry)*gardenDay, ticks, 0)
			}
			fmt.Println("trial,day,admittedMl,evaporatedMl,rootsMl,netOutMl,toSeaGroundMl,infiltrationMl,drainageMl,seepMl,soilMl,groundMl,finiteMl,storedMl,wetFaces,peakMm,floodedFaceSamples,delays")
			var delayed, exposures int
			_, err = runtime.RunLabWithInputs(d, ticks, vegetationNow, in, func(s *world.State, ev []c.WorldEvent) error {
				if s.Tick%5 != 0 {
					return nil
				}
				r := s.LabTickReading()
				if r.CapacityLimited {
					delayed++
				}
				if r.WaterResidualML != 0 || r.WaterResidualUL != 0 || r.NutrientResidual != 0 {
					return fmt.Errorf("tick %d: unbalanced", s.Tick)
				}
				if s.Tick%3000 != 0 {
					return nil
				}
				w := s.WaterBudget()
				if w.ResidualML != 0 || w.ResidualUL != 0 || w.NutrientResidual != 0 {
					return fmt.Errorf("stock mismatch at %d", s.Tick)
				}
				wet := 0
				peak := int64(0)
				for z := range 16 {
					for x := range 12 {
						y := 4
						if x == 0 && z == zDip && tc.name != "flat" {
							y = 3
						}
						f, ok := s.FieldAt(world.Cell{X: x, Y: y, Z: z})
						if !ok || !f.HasSoil {
							return fmt.Errorf("lost soil at %d,%d", x, z)
						}
						mm := f.ExposureDepthMM()
						if mm >= 125 {
							wet++
						}
						peak = max(peak, mm)
					}
				}
				exposures += wet
				if s.Tick%gardenDay == 0 {
					evap := w.SoilEvaporationML + w.OpenEvaporationML + w.FilmEvaporationML
					out := w.LiquidToSeaML + w.GroundwaterToSeaML - w.SeaOutML - w.SpringOutML
					fmt.Printf("%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", tc.name, s.Tick/gardenDay, w.AdmittedRainML, evap, w.UptakeML, out, w.GroundwaterToSeaML, w.InfiltrationML, w.DrainageML, w.SeepageML, w.SoilML, w.GroundwaterML, w.FiniteML, w.StoredML, wet, peak, exposures, delayed)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
