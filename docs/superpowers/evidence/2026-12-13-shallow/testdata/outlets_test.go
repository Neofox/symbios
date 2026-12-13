package world

import (
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// Read-only snapshots. Never load a checkpoint into a differently scheduled kernel.
func TestWetOutlets(t *testing.T) {
	dir := os.Getenv("OUT")
	cat := readWorldJSON[contracts.AssetManifest](t, "../../assets/runtime/manifest.json")
	m, w := bt.Island(t)
	m.Seed = 20261208
	b, err := NewBundle(m, cat, w, "fc839efd80856b4cdf4d459a34cdd83b9f2b09243d0e8876d796ea3189d6c235")
	if err != nil {
		t.Fatal(err)
	}
	s0 := islandState(t)
	width, height, depth := s0.volume.Size()
	terrain := make([]byte, width*depth)
	var sites []Cell
	for z := range depth {
		for x := range width {
			for y := height - 1; y >= 0; y-- {
				bed := Cell{x, y, z}
				if !s0.solid(s0.volume.At(x, y, z)) {
					continue
				}
				i := z*width + x
				f, ok := s0.FieldAt(bed)
				if s0.liquids.index.slotAt(Cell{x, y + 1, z}) == 0 {
					terrain[i] = byte(y + 1)
				}
				if ok && s0.LabExposedSoil(bed) && f.ExposureDepthMM() < 125 {
					sites = append(sites, bed)
					terrain[i] |= 128
				}
				break
			}
		}
	}
	if len(sites) != 148112 {
		t.Fatal(len(sites))
	}
	if err := os.WriteFile(filepath.Join(dir, "terrain.bin"), terrain, 0644); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(filepath.Join(dir, "daily.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("day,flooded,lowerWater,lipOnly,noLip,fixed,filmOnly,filmTipped,atOrBelowSpill,within3mm,wetAtSpill,headAtBed,fullReserve,fullSoil,wetBodies,lipBodies,lipExcessL,subShareL,lowerAtOrBelow,lowerWithin3mm,lowerWetAtSpill,near375WithLip,atLipElevation,withSeaFall")
	for _, row := range rows[1:] {
		day, err := strconv.Atoi(row[0])
		if err != nil {
			t.Fatal(err)
		}
		if day == 0 || day%15 != 0 {
			continue
		}
		s := readWetState(t, b, filepath.Join(dir, fmt.Sprintf("day-%04d.gz", day)))
		if h, err := s.Hash(); err != nil || h != row[3] {
			t.Fatalf("day %d: %s vs %s, %v", day, h, row[3], err)
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		x := s.liquids.index
		pixels := make([]byte, len(terrain))
		var count [7]int
		var tipped, under, near, held, high, full, sat, bodies, lips, lowerUnder, lowerNear, lowerHeld, near375, shelf int
		var excess, sub int64
		plans := map[bodySlot]spillPlan{}
		seaFalls := map[bodySlot]int{}
		flooded := map[bodySlot]int{}
		for _, bed := range sites {
			f, ok := s.FieldAt(bed)
			if !ok {
				t.Fatal(bed)
			}
			mm := f.ExposureDepthMM()
			if mm < 125 {
				continue
			}
			p, _ := s.fieldColumn(bed.X, bed.Z)
			bottom := x.bottom(bed.Y + 1)
			if p.headMM() >= bottom {
				high++
			}
			if p.spareGroundML() == 0 {
				full++
			}
			if f.WaterML >= f.CapacityML {
				sat++
			}
			slot := x.slotAt(Cell{bed.X, bed.Y + 1, bed.Z})
			var kind byte
			switch {
			case f.DepthMM == 0:
				kind = 5
			case slot == 0:
				t.Fatal("missing pool", bed)
			case fixedLevel(x.kindOf(slot)):
				kind = 4
			default:
				if f.DepthMM < 125 {
					tipped++
				}
				flooded[slot]++
				plan, seen := plans[slot]
				if !seen {
					plan = s.planSpill(slot)
					plans[slot] = plan
					for _, fall := range plan.falls {
						if dest, ok := x.slotOf(fall.To); ok && x.kindOf(dest) == contracts.WaterBodyKindSea {
							seaFalls[slot]++
						}
					}
					bodies++
				}
				kind = 3
				if plan.lipCells > 0 {
					kind = 2
					lower := len(plan.falls) > 0
					if lower {
						kind = 1
					}
					extra := x.litersOf(slot) - blocks.LitersAt(x.baseMm, x.layers(slot), plan.spill)
					if !seen {
						lips++
						excess += max(0, extra)
						if !lower && extra > 0 && extra < plan.lipCells {
							sub += extra
						}
					}
					if extra <= 0 {
						under++
						if lower {
							lowerUnder++
						}
					}
					delta := x.levelOf(slot) - plan.spill
					if delta >= -3 && delta <= 3 {
						near++
						if lower {
							lowerNear++
						}
					}
					if plan.spill-bottom >= 125 {
						held++
						if lower {
							lowerHeld++
						}
					}
					if mm >= 375 && mm <= 378 {
						near375++
					}
					if plan.spill-bottom == 375 {
						shelf++
					}
				}
			}
			count[kind]++
			count[0]++
			// A direct fall to the sea is a subset of lower-water outlets.
			if kind == 1 && seaFalls[slot] > 0 {
				kind = 6
				count[6]++
			}
			pixels[bed.Z*width+bed.X] = kind
		}
		// Distinguish a fall to a neighboring pool from one directly into the sea.
		for _, e := range x.byID {
			slot := e.slot
			if flooded[slot] == 0 {
				continue
			}
			plan := plans[slot]
			var extra int64
			if plan.lipCells > 0 {
				extra = x.litersOf(slot) - blocks.LitersAt(x.baseMm, x.layers(slot), plan.spill)
			}
			t.Logf("day=%d id=%s flooded=%d levelMm=%d spillMm=%d excessL=%d counted=%d falls=%d directToSea=%d", day, x.idOf(slot), flooded[slot], x.levelOf(slot), plan.spill, extra, plan.lipCells, len(plan.falls), seaFalls[slot])
		}
		if strconv.Itoa(count[0]) != row[14] || strconv.Itoa(count[5]) != row[19] {
			t.Fatal("mismatched exposure", day, count, row)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("outlets-%02d.bin", day)), pixels, 0644); err != nil {
			t.Fatal(err)
		}
		fmt.Printf("%d", day)
		for _, n := range append(count[:6:6], tipped, under, near, held, high, full, sat, bodies, lips, int(excess), int(sub), lowerUnder, lowerNear, lowerHeld, near375, shelf, count[6]) {
			fmt.Printf(",%d", n)
		}
		fmt.Println()
	}
}

func readWetState(t *testing.T, b *Bundle, path string) *State {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	var cp struct{ State []byte }
	if err := json.NewDecoder(g).Decode(&cp); err != nil {
		t.Fatal(err)
	}
	s, err := RestoreCheckpoint(cp.State, b)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
