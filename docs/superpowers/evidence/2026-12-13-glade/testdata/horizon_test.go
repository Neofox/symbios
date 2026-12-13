// Go test overlay for the matched Genesis Island terrain study.
// See docs/reviews/2026-12-13-glade.md for the two inputs and command.
// This observer changes no inputs and does not score a W4 release.
package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestDrainageHorizon(t *testing.T) {
	dir := os.Getenv("OUT")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	seed, err := strconv.ParseUint(os.Getenv("SEED"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	days, err := strconv.Atoi(os.Getenv("DAYS"))
	if err != nil || days < 1 || days > 600 {
		t.Fatal("DAYS must be between 1 and 600")
	}
	data, in, err := vegetationCase("forest-island", "single", seed)
	if err != nil {
		t.Fatal(err)
	}
	in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{}
	for i := 0; i <= days; i++ {
		if i%15 == 0 || i == days {
			in.Checkpoints[c.Tick(i)*gardenDay] = &runtime.LabCheckpoint{}
		}
	}
	fmt.Println("BEGIN", seed, days, data.Bundle.ID())
	today := time.Now()
	rows, err := os.Create(filepath.Join(dir, "daily.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err = fmt.Fprintln(rows, "day,tick,cursor,hash,events,admittedMl,finiteMl,live,richness,seeds,mass,plantNutrients,soilNutrients,exportedNutrients,gladeWet,eastWet,otherWet,gladeMaxMm,gladeDeaths,otherDeaths,capacitySeeds,capacityWater"); err != nil {
		t.Fatal(err)
	}
	losses, err := os.Create(filepath.Join(dir, "losses.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := losses.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err = fmt.Fprintln(losses, "tick,cause,owner,species,x,y,z"); err != nil {
		t.Fatal(err)
	}
	sites := []world.Cell{}
	digest := sha256.New()
	var gladeLost, otherLost, capacity, limited, opening int64
	// Fixed block rectangles cover the glade, then the shelf to its east.
	// Each counted face contributes 0.25 square metres at the daily census.
	size := data.Manifest.Blocks.Volume.Size
	glade := func(x, z int) bool { return x >= 68 && x < 148 && z >= 172 && z < 252 }
	var cadence c.Tick
	var previous world.LabTickReading
	_, err = runtime.RunLabWithInputs(data, c.Tick(days)*gardenDay, vegetationNow, in, func(s *world.State, ev []c.WorldEvent) error {
		for _, e := range ev {
			if err := digestEvent(digest, e); err != nil {
				return err
			}
		}
		// Liquid steps every five ticks. This island has no commands.
		if s.Tick%5 != 0 {
			return nil
		}
		r := s.LabTickReading()
		if s.Tick == 0 {
			opening = r.FiniteML
			cadence = c.Tick((world.SoilSystem{}).Cadence(s))
			// Use each opening landscape as its own reference. Exclude
			// submerged soil and never substitute a new support.
			probe := s.LabTerrainProbe()
			for z := 0; z < int(size.Z); z++ {
				for x := 0; x < int(size.X); x++ {
					for y := int(size.Y) - 1; y >= 0; y-- {
						p := world.Cell{X: x, Y: y, Z: z}
						if !probe(p).Solid {
							continue
						}
						if s.LabExposedSoil(p) {
							v, ok := s.FieldAt(p)
							if ok && v.ExposureDepthMM() < 125 {
								sites = append(sites, p)
							}
						}
						break
					}
				}
			}
			fmt.Println("initial", len(sites))
		}
		if r.WaterResidualML != 0 || r.WaterResidualUL != 0 || r.NutrientResidual != 0 || r.FiniteML != opening+r.FiniteNetML || r.RootWaterML != r.UptakeML-previous.UptakeML || r.RootNutrients != r.UptakeNutrients-previous.UptakeNutrients {
			return fmt.Errorf("residual at %d %+v", s.Tick, r)
		}
		previous = r
		if r.CapacityLimited {
			if limited == 0 {
				fmt.Println("water capacity", s.Tick, r.Delay)
			}
			limited++
		}
		if s.Tick%cadence != 0 {
			return nil
		}
		s.VisitSeedTransfers(func(v world.SeedTransfer) {
			if v.Cause == "capacity" || v.Cause == "population_capacity" {
				if capacity == 0 {
					fmt.Println("seed capacity", s.Tick, v)
				}
				capacity += v.Count
			}
		})
		var writeErr error
		s.LabPlantLosses(func(l c.LabVegetationTransfer) {
			p := l.Support
			if writeErr != nil {
				return
			}
			_, writeErr = fmt.Fprintf(losses, "%d,%s,%s,%s,%d,%d,%d\n", s.Tick, l.Cause, *l.OwnerID, *l.Species, p.X, p.Y, p.Z)
			if l.Cause == "flood" {
				if glade(int(p.X), int(p.Z)) {
					gladeLost++
				} else {
					otherLost++
				}
			}
		})
		if writeErr != nil {
			return writeErr
		}
		if s.Tick%gardenDay != 0 {
			return nil
		}
		day := s.Tick / gardenDay
		w := s.WaterBudget()
		sample := s.VegetationSample()
		b := sample.Budget
		if b.NutrientResidual != 0 || b.MassResidual != 0 || w.ResidualML != 0 || w.ResidualUL != 0 || w.NutrientResidual != 0 {
			return fmt.Errorf("stock imbalance %d", day)
		}
		live, rich, seeds := int64(0), 0, int64(0)
		for _, sp := range sample.Regions[0].Species {
			n := int64(0)
			for _, st := range sp.Stages {
				if st.Stage != "withered" && st.Stage != "seed" {
					n += st.Count
				}
			}
			if n > 0 {
				rich++
			}
			live += n
			seeds += sp.Seeds
		}
		g, e, o, dep := 0, 0, 0, int64(0)
		for _, p := range sites {
			v, ok := s.FieldAt(p)
			if !ok {
				return fmt.Errorf("lost support %v", p)
			}
			mm := v.ExposureDepthMM()
			if glade(p.X, p.Z) {
				dep = max(dep, mm)
			}
			if mm < 125 {
				continue
			}
			if glade(p.X, p.Z) {
				g++
			} else if p.X >= 148 && p.X < 240 && p.Z >= 156 && p.Z < 268 {
				e++
			} else {
				o++
			}
		}
		h, err := s.Hash()
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(rows, "%d,%d,%d,%s,%x,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", day, s.Tick, s.DurableCursor(), h, digest.Sum(nil), w.AdmittedRainML, r.FiniteML, live, rich, seeds, b.LiveMass, b.LiveNutrients, w.AvailableNutrients, b.ExportedSeedNutrients, g, e, o, dep, gladeLost, otherLost, capacity, limited); err != nil {
			return err
		}
		fmt.Println("day", day, "glade", g, "east", e, "other", o, "plants", live, "elapsed", time.Since(today))
		if cp := in.Checkpoints[s.Tick]; cp != nil {
			file, err := os.Create(filepath.Join(dir, fmt.Sprintf("day-%04d.gz", day)))
			if err != nil {
				return err
			}
			gz, err := gzip.NewWriterLevel(file, gzip.BestSpeed)
			if err != nil {
				file.Close()
				return err
			}
			if err := json.NewEncoder(gz).Encode(cp); err != nil {
				file.Close()
				return err
			}
			if err := gz.Close(); err != nil {
				file.Close()
				return err
			}
			if err := file.Close(); err != nil {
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
