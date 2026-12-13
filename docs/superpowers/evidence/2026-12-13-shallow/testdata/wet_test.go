package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// The same observer works from a cold start or a validated World Lab checkpoint.
// Use opening soil faces for the denominator even when resuming later.
func TestWetSeason(t *testing.T) {
	dir := os.Getenv("OUT")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	data, in, err := vegetationCase("forest-island", "single", 20261208)
	if err != nil {
		t.Fatal(err)
	}
	s0, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	size := data.Manifest.Blocks.Volume.Size
	var sites []world.Cell
	probe := s0.LabTerrainProbe()
	for z := 0; z < int(size.Z); z++ {
		for x := 0; x < int(size.X); x++ {
			for y := int(size.Y) - 1; y >= 0; y-- {
				bed := world.Cell{X: x, Y: y, Z: z}
				if !probe(bed).Solid {
					continue
				}
				if s0.LabExposedSoil(bed) {
					v, ok := s0.FieldAt(bed)
					if ok && v.ExposureDepthMM() < 125 {
						sites = append(sites, bed)
					}
				}
				break
			}
		}
	}
	opening := s0.WaterBudget().FiniteML
	fmt.Println("island", data.Bundle.ID(), len(sites), "opening finite mL", opening)
	if src := os.Getenv("RESUME"); src != "" {
		f, err := os.Open(src)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		defer gz.Close()
		in.Resume = &runtime.LabCheckpoint{}
		if err := json.NewDecoder(gz).Decode(in.Resume); err != nil {
			t.Fatal(err)
		}
	}
	in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{}
	for day := 15; day <= 60; day += 15 {
		in.Checkpoints[c.Tick(day)*gardenDay] = &runtime.LabCheckpoint{}
	}
	rows, err := os.Create(filepath.Join(dir, "daily.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Error(err)
		}
	}()
	fmt.Fprintln(rows, "day,tick,cursor,hash,admittedMl,netOutMl,evaporationMl,uptakeMl,storedMl,finiteMl,soilMl,groundMl,filmMl,toSeaGroundMl,flooded,gladeWet,eastWet,nearLip,deep,filmOnly,floodLossesSinceStart,live,richness,capacityWater,capacitySeeds")
	started := time.Now()
	var prev world.LabTickReading
	var waterDelays, seedDenials, losses int64
	first := true
	_, err = runtime.RunLabWithInputs(data, 60*gardenDay, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		if s.Tick%5 != 0 {
			return nil
		}
		r := s.LabTickReading()
		if r.WaterResidualML != 0 || r.WaterResidualUL != 0 || r.NutrientResidual != 0 || r.FiniteML != opening+r.FiniteNetML || !first && (r.RootWaterML != r.UptakeML-prev.UptakeML || r.RootNutrients != r.UptakeNutrients-prev.UptakeNutrients) {
			return fmt.Errorf("ledger at %d: %+v", s.Tick, r)
		}
		prev = r
		if !first && r.CapacityLimited {
			waterDelays++
		}
		if s.Tick%3000 != 0 {
			return nil
		}
		if !first {
			s.VisitSeedTransfers(func(v world.SeedTransfer) {
				if v.Cause == "capacity" || v.Cause == "population_capacity" {
					seedDenials += v.Count
				}
			})
			s.LabPlantLosses(func(l c.LabVegetationTransfer) {
				if l.Cause == "flood" {
					losses++
				}
			})
		}
		first = false
		if s.Tick%gardenDay != 0 {
			return nil
		}
		day := s.Tick / gardenDay
		h, err := s.Hash()
		if err != nil {
			return err
		}
		w := s.WaterBudget()
		v := s.VegetationSample()
		if w.ResidualML != 0 || w.ResidualUL != 0 || w.NutrientResidual != 0 || v.Budget.NutrientResidual != 0 || v.Budget.MassResidual != 0 {
			return fmt.Errorf("stock at %d", s.Tick)
		}
		var live int64
		rich := 0
		for _, sp := range v.Regions[0].Species {
			var n int64
			for _, st := range sp.Stages {
				if st.Stage != "withered" && st.Stage != "seed" {
					n += st.Count
				}
			}
			if n > 0 {
				live += n
				rich++
			}
		}
		wet, g, e, near, deep, film := 0, 0, 0, 0, 0, 0
		for _, p := range sites {
			f, ok := s.FieldAt(p)
			if !ok {
				return fmt.Errorf("lost support %+v", p)
			}
			mm := f.ExposureDepthMM()
			if mm < 125 {
				continue
			}
			wet++
			if p.X >= 68 && p.X < 148 && p.Z >= 172 && p.Z < 252 {
				g++
			} else if p.X >= 148 && p.X < 240 && p.Z >= 156 && p.Z < 268 {
				e++
			}
			if mm >= 375 && mm <= 378 {
				near++
			}
			if mm >= 500 {
				deep++
			}
			if f.DepthMM == 0 {
				film++
			}
		}
		net := w.LiquidToSeaML + w.GroundwaterToSeaML - w.SpringOutML - w.SeaOutML
		evap := w.SoilEvaporationML + w.OpenEvaporationML + w.FilmEvaporationML
		if _, err := fmt.Fprintf(rows, "%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", day, s.Tick, s.DurableCursor(), h, w.AdmittedRainML, net, evap, w.UptakeML, w.StoredML, w.FiniteML, w.SoilML, w.GroundwaterML, w.FilmML, w.GroundwaterToSeaML, wet, g, e, near, deep, film, losses, live, rich, waterDelays, seedDenials); err != nil {
			return err
		}
		fmt.Println(day, "wet", wet, "near", near, "flood deaths", losses, "elapsed", time.Since(started))
		if cp := in.Checkpoints[s.Tick]; cp != nil {
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("day-%04d.gz", day)))
			if err != nil {
				return err
			}
			defer f.Close()
			z := gzip.NewWriter(f)
			if err := json.NewEncoder(z).Encode(cp); err != nil {
				return err
			}
			if err := z.Close(); err != nil {
				return err
			}
			delete(in.Checkpoints, s.Tick)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
