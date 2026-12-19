package main

// Where the island's summer beds dry (gate.md, "Where the island dries in
// summer"). Not built in place: copy it into cmd/worldlab, then per climate
//
//	DRY_DIR=~/symbios-lab/island/c3-<seed> DRY_OUT=<dir>/dry-<seed>.csv \
//	  go test -count=1 -run '^TestScratchDrying$' ./cmd/worldlab
//
// and delete the copy. It replays the judged summer noons (days 15-29 of
// years 2 and 3) of an island recording with verify-island's replay and open
// beds, classes each bed's root zone as sampleSeasons does, and writes one row
// per bed. Then, from this folder,
//
//	DRY_CSV=<dir> python3 -I dry_analyze.py <repo> <seed>...  # checks against verify-island, by soil, height, site
//	DRY_CSV=<dir> python3 -I dry_steps.py <seed>...           # by the shape of the bed's 4 x 4 patch
//	DRY_CSV=<dir> python3 -I dry_cross.py <seed>...           # shape against soil, and the tilled bed

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

var errScratchNoon = errors.New("scratch: noon sampled")

type scratchDryProbe struct {
	beds       []world.Cell
	day, start c.Tick
	done       bool
	class      []int8 // -1 not judged, 0 below 200, 1 in 200-900, 2 above 900
	material   []c.BlockMaterialSlug
	capML      []int64 // the bed's whole soil zone
	region     []c.WeatherRegion
	plant      []c.Slug
	frozen     []bool
}

func (p *scratchDryProbe) visit(s *world.State, first, last bool) error {
	if (s.Tick+p.start)%p.day != p.day/2 {
		return nil
	}
	n := len(p.beds)
	p.class, p.material, p.capML, p.region, p.plant, p.frozen = make([]int8, n), make([]c.BlockMaterialSlug, n), make([]int64, n), make([]c.WeatherRegion, n), make([]c.Slug, n), make([]bool, n)
	plants, _, err := labPlantRecords(s)
	if err != nil {
		return err
	}
	at := map[c.BlockPos]c.Slug{}
	for _, pl := range plants {
		if pl.Stage != "seed" && pl.Stage != "withered" {
			at[pl.Support] = pl.Species
		}
	}
	for i, b := range p.beds {
		g := s.LabGroundAt(b)
		p.class[i] = -1
		p.material[i], p.region[i] = g.Material, g.Region
		p.plant[i] = at[c.BlockPos{X: int64(b.X), Y: int64(b.Y), Z: int64(b.Z)}]
		if g.Status != "ok" || g.Body != "" || !g.HasSoil || g.CapacityML == 0 {
			continue
		}
		p.capML[i], p.frozen[i] = g.CapacityML, g.Frozen
		switch fill := (g.WaterML*1000 + g.WaterRemainderUL) / g.CapacityML; {
		case fill < 200:
			p.class[i] = 0
		case fill > 900:
			p.class[i] = 2
		default:
			p.class[i] = 1
		}
	}
	p.done = true
	return errScratchNoon // the rest of the day is not needed
}

func TestScratchDrying(t *testing.T) {
	dir, out := os.Getenv("DRY_DIR"), os.Getenv("DRY_OUT")
	if dir == "" || out == "" {
		t.Skip("set DRY_DIR and DRY_OUT")
	}
	run, refs, err := openIslandRun(dir)
	if err != nil {
		t.Fatal(err)
	}
	g, err := newIslandGround(run.data)
	if err != nil {
		t.Fatal(err)
	}
	start, err := clockStart(run.data.Manifest.Clock)
	if err != nil {
		t.Fatal(err)
	}
	var days []int
	for d := 75; d <= 89; d++ {
		days = append(days, d)
	}
	for d := 135; d <= 149; d++ {
		days = append(days, d)
	}
	probes := make([]*scratchDryProbe, len(days))
	err = forEachDay(run, len(days), func(a *vegetationRun, i int) error {
		p := &scratchDryProbe{beds: g.beds, day: a.day, start: start}
		_, err := replaySeasonDay(a, refs[days[i]], refs[days[i]+1], p)
		if !p.done || (err != nil && !errors.Is(err, errScratchNoon)) {
			return fmt.Errorf("day %d: noon %t, %v", days[i], p.done, err)
		}
		probes[i] = p
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	w.Write([]string{"x", "y", "z", "region", "material", "capML", "judged", "below200", "in200to900", "above900", "frozen", "plantNoons", "plant"})
	for i, b := range g.beds {
		var cls [3]int
		var frozen, plantNoons, total int
		var plant c.Slug
		var capML int64
		for _, p := range probes {
			if p.plant[i] != "" {
				plantNoons++
				plant = p.plant[i]
			}
			if p.class[i] < 0 {
				continue
			}
			total++
			cls[p.class[i]]++
			capML = max(capML, p.capML[i])
			if p.frozen[i] {
				frozen++
			}
		}
		last := probes[len(probes)-1]
		w.Write([]string{strconv.Itoa(b.X), strconv.Itoa(b.Y), strconv.Itoa(b.Z), string(last.region[i]), string(last.material[i]), strconv.FormatInt(capML, 10),
			strconv.Itoa(total), strconv.Itoa(cls[0]), strconv.Itoa(cls[1]), strconv.Itoa(cls[2]), strconv.Itoa(frozen), strconv.Itoa(plantNoons), string(plant)})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatal(err)
	}
}
