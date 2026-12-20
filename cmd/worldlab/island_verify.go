package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// verify-island is the island's four-season gate (the island redesign's
// "The gate") over a recording of `worldlab vegetation -case island -seed S
// -out DIR`: three 60-day years of the installed island, no creature, with a
// checkpoint at the opening and at every midnight. Like verify-seasons it
// reads the recording's report and checkpoints only, never its CSVs or
// summary figures. It rebuilds the case from the installed world, requires
// the report's identity to match, and replays every day from its checkpoint
// with the kernel, in parallel. Each replay must reach the next checkpoint's
// tick, cursor and hash. A replay measures what verify-seasons measures
// (seasonProbe) and the island's own series (islandProbe); island_criteria.go
// judges them. The tables and summary.json go to DIR/island-verify.

// runVerifyIsland is `worldlab verify-island -out DIR [-repeat DIR2]`.
func runVerifyIsland(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("verify-island", flag.ContinueOnError)
	f.SetOutput(progress)
	dir := f.String("out", "", "an island recording: the -out DIR of worldlab vegetation -case island")
	repeat := f.String("repeat", "", "optional second recording of the same seed")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *dir == "" || f.NArg() != 0 {
		return errors.New("verify-island requires -out DIR [-repeat DIR2]")
	}
	return checkIsland(*dir, *repeat, progress, 0)
}

func checkIsland(dir, repeat string, progress io.Writer, maxDayWorkers int) error {
	run, refs, err := openIslandRun(dir)
	if err != nil {
		return err
	}
	run.maxDayWorkers = maxDayWorkers
	out := filepath.Join(dir, "island-verify")
	if err := checkSummaryPath(out); err != nil {
		return err
	}
	var twin []c.LabVegetationCheckpointRef
	if repeat != "" {
		if twin, err = repeatCheckpoints(run, repeat, openIslandRun); err != nil {
			return err
		}
	}
	g, err := newIslandGround(run.data)
	if err != nil {
		return err
	}
	seasons, days, opening, err := replayIsland(run, refs, g, progress)
	if err != nil {
		return err
	}
	m := run.data.Manifest
	species := seasonSpeciesOf(m)
	var all []c.Slug
	for _, sp := range m.Vegetation.Species {
		all = append(all, sp.Slug)
	}
	slices.Sort(all)
	k := islandCheck{seasons: seasons, days: days, opening: *opening, year: m.Climate.YearLengthDays, dayTicks: int64(run.day), start: int64(run.start),
		groups: species, all: all, bodies: g.bodies, absent: g.absent, beds: g.beds, blockMeters: m.Blocks.Volume.BlockMeters, traps: g.traps, refs: refs, twin: twin}
	return judgeIsland(out, run, k, repeat, progress)
}

// judgeIsland writes the tables and summary.json of k into the new directory
// out and returns an error naming the first failed criterion, then the
// first failure of each other one.
func judgeIsland(out string, run *vegetationRun, k islandCheck, repeat string, progress io.Writer) error {
	if err := checkSummaryPath(out); err != nil {
		return err
	}
	tables, verdicts, reported := k.verdicts()
	var failed []string
	for _, v := range verdicts {
		if !v.Passed {
			failed = append(failed, v.Name+": "+v.Failures[0])
		}
	}
	var twin, first any
	if repeat != "" {
		twin = filepath.Base(repeat)
	}
	if len(failed) > 0 {
		first = failed[0]
	}
	if err := writeChecks(out, tables, map[string]any{
		"case": run.report.Experiment.CaseID, "seed": run.report.Seed, "bundleId": run.report.BundleID, "durationTicks": run.report.DurationTicks,
		"days": len(k.days), "countedBeds": len(k.beds), "finalHash": k.refs[len(k.refs)-1].Hash, "repeat": twin, "criteria": verdicts, "reported": reported,
		"midWinterRestartDays": k.seasonCheck().restartDays(), "firstFailure": first, "passed": len(failed) == 0,
	}); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(progress, "verify-island: %d days replayed, %d of %d criteria pass, wrote %s\n", len(k.days), len(verdicts)-len(failed), len(verdicts), out); err != nil {
		return err
	}
	if len(failed) == 0 {
		return nil
	}
	msg := "first failure: " + failed[0]
	if len(failed) > 1 {
		msg += "; then " + strings.Join(failed[1:], "; ")
	}
	return seasonalJudgment("island", verdicts, fmt.Errorf("verify-island: %d of %d criteria fail (all in summary.json); %s", len(failed), len(verdicts), msg))
}

// openIslandRun opens the island recording in dir: its single arm, and an
// island-verify directory if it was verified. It refuses a recording of
// another case, or a partial one, before rebuilding the world; openDailyRun
// then requires the report to be that run's.
func openIslandRun(dir string) (*vegetationRun, []c.LabVegetationCheckpointRef, error) {
	if err := checkIslandLayout(dir); err != nil {
		return nil, nil, err
	}
	path := filepath.Join(dir, "single")
	raw, err := os.ReadFile(filepath.Join(path, "report.json"))
	if err != nil {
		return nil, nil, err
	}
	r, err := c.Decode[c.LabReport](raw)
	if err != nil {
		return nil, nil, err
	}
	if r.Experiment.CaseID != "island" || r.Experiment.Arm != "single" {
		return nil, nil, fmt.Errorf("%s is not an island recording: it records %s/%s", dir, r.Experiment.CaseID, r.Experiment.Arm)
	}
	if _, end := vegetationDesign("island"); r.DurationTicks != end {
		return nil, nil, fmt.Errorf("%s is a partial island recording of %d ticks; the gate judges the whole %d ticks (three years to the 180th midnight): record it without -ticks", dir, r.DurationTicks, end)
	}
	return openDailyRun(path, r)
}

// checkIslandLayout requires dir to hold the arm single, and nothing else
// but an island-verify directory.
func checkIslandLayout(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	arm := false
	for _, e := range entries {
		switch {
		case e.Name() == "single" && e.IsDir():
			arm = true
		case e.Name() == "island-verify" && e.IsDir():
		default:
			return fmt.Errorf("%s is not an island recording: it must hold the arm single (and island-verify) only, not %s", dir, e.Name())
		}
	}
	if !arm {
		return fmt.Errorf("%s is not an island recording: it has no arm single", dir)
	}
	return nil
}

// islandGround is what the opening world fixes for the check. Counted
// ground is the open land at the opening: the top solid of every column
// whose highest non-air block is not a liquid, in (z, x) order, trapped
// columns included. Each bed keeps its weather region (the kernel's
// quadrants), its soil capacity and the columns of its 4 × 4 field patch
// that hold a solid, the groundwater's share basis. Bodies are the
// opening's named bodies (islandNamedBodies); absent, those it lacks.
type islandGround struct {
	beds    []world.Cell
	region  []uint8
	columns []int32 // columns with any support in the bed's patch
	capML   []int64 // the bed's soil capacity, mL (0 without a soil profile)
	bodies  []c.WaterBodyID
	absent  []c.WaterBodyID
	traps   trapReport
}

func newIslandGround(d runtime.WorldData) (*islandGround, error) {
	start, err := runtime.LoadLabStart(d, labPath(layoutAssets))
	if err != nil {
		return nil, err
	}
	m := d.Manifest
	v, err := blocks.NewVolume(start.Blocks, m.Blocks)
	if err != nil {
		return nil, err
	}
	g := &islandGround{traps: findTraps(v, start.Blocks.Water)}
	for _, id := range islandNamedBodies {
		if slices.ContainsFunc(start.Blocks.Water, func(b c.WaterBody) bool { return b.ID == id }) {
			g.bodies = append(g.bodies, id)
		} else {
			g.absent = append(g.absent, id)
		}
	}
	spec := v.Spec()
	originX, originZ := int(math.Floor(spec.Origin.X/spec.BlockMeters)), int(math.Floor(spec.Origin.Z/spec.BlockMeters))
	patch := func(x, z int) [2]int { return [2]int{(x + originX) >> 2, (z + originZ) >> 2} }
	capMM := map[c.BlockMaterialSlug]int64{}
	for _, p := range m.Soil.Profiles {
		capMM[p.Material] = p.CapacityMm
	}
	materials := v.Materials()
	columnML := spec.BlockMeters * spec.BlockMeters * 1000
	w, h, depth := v.Size()
	columns := map[[2]int]int32{}
	for z := range depth {
		for x := range w {
			// The column's highest non-air block, and its highest solid.
			top, solid := -1, -1
			for y := h - 1; y >= 0 && solid < 0; y-- {
				cat := v.Category(v.At(x, y, z))
				if cat == c.BlockCategoryAir {
					continue
				}
				if top < 0 {
					top = y
				}
				if cat != c.BlockCategoryFluid {
					solid = y
				}
			}
			if solid < 0 {
				continue
			}
			columns[patch(x, z)]++
			if solid != top {
				continue
			}
			g.beds = append(g.beds, world.Cell{X: x, Y: solid, Z: z})
			r := 0
			if x >= w/2 {
				r++
			}
			if z >= depth/2 {
				r += 2
			}
			g.region = append(g.region, uint8(r))
			g.capML = append(g.capML, int64(math.Round(columnML))*capMM[materials[v.At(x, solid, z)]])
		}
	}
	for _, b := range g.beds {
		g.columns = append(g.columns, columns[patch(b.X, b.Z)])
	}
	return g, nil
}

// flooded lists the counted beds under at least islandFloodMM of standing
// water, ascending, and counts those with no field sample (islandFlooded).
// Every bed is read: water standing as film has no liquid slot, so a wet
// column test would skip it.
func (g *islandGround) flooded(s *world.State) ([]int32, int) {
	return islandFlooded(g.beds, s.FieldAt)
}

// islandFlooded lists the beds whose standing water reaches islandFloodMM,
// by the kernel's exposure depth: the body level above the bed plus the film
// standing on it (a pool offer waiting for a body, sheet water and rain not
// yet applied), the depth at which plants drown. A body that cannot form
// (the kernel's body limit) leaves its water as film, which still counts. It
// also counts the beds with no sample.
func islandFlooded(beds []world.Cell, at func(world.Cell) (world.FieldSample, bool)) ([]int32, int) {
	var out []int32
	missing := 0
	for i, b := range beds {
		f, ok := at(b)
		switch {
		case !ok:
			missing++
		case f.ExposureDepthMM() >= islandFloodMM:
			out = append(out, int32(i))
		}
	}
	return out, missing
}

// stocks adds the water and nutrients under counted ground to x, per weather
// region. A bed holds its share of its soil zone by capacity (the zone's
// capacity is its beds' capacities) and an equal share of its patch's
// groundwater among the patch's columns.
func (g *islandGround) stocks(s *world.State, x *islandSample) {
	for i, b := range g.beds {
		f, ok := s.FieldAt(b)
		if !ok {
			x.Missing++
			continue
		}
		r := g.region[i]
		if g.columns[i] > 0 {
			x.Ground[r] += (f.GroundML*1000 + f.GroundRemainderUL) / int64(g.columns[i])
		}
		if f.HasSoil && f.CapacityML > 0 && g.capML[i] > 0 {
			x.Soil[r] += (f.WaterML*1000 + f.WaterRemainderUL) * g.capML[i] / f.CapacityML
			x.Nutrients[r] += f.Nutrients * g.capML[i] / f.CapacityML
		}
	}
}

// islandProbe measures an island day: a seasonProbe over counted ground,
// with its soil steps' germinations and fruiting plants, the flooded beds
// at each quarter day and the census at the opening and at each day's end.
type islandProbe struct {
	season     *seasonProbe
	ground     *islandGround
	bodies     map[c.WaterBodyID]bool
	day, start c.Tick
	opening    *islandSample
	out        map[int64]*islandDay
}

func newIslandProbe(a *vegetationRun, g *islandGround) (*islandProbe, error) {
	season, err := newSeasonProbe(a, g.beds)
	if err != nil {
		return nil, fmt.Errorf("verify-island: %w", err)
	}
	p := &islandProbe{season: season, ground: g, bodies: map[c.WaterBodyID]bool{}, day: a.day, start: season.start, out: map[int64]*islandDay{}}
	for _, b := range g.bodies {
		p.bodies[b] = true
	}
	season.onStep = p.step
	return p, nil
}

func (p *islandProbe) at(day int64) *islandDay {
	d := p.out[day]
	if d == nil {
		d = &islandDay{Day: day}
		p.out[day] = d
	}
	return d
}

// days returns what the probe measured, by day.
func (p *islandProbe) days() []islandDay {
	var out []islandDay
	for _, day := range slices.Sorted(maps.Keys(p.out)) {
		out = append(out, *p.out[day])
	}
	return out
}

// visit observes s at a soil step as seasonProbe.visit does, then takes the
// census at the opening and at each midnight that ends a day, and the
// flooded beds at each quarter day it starts from or passes.
func (p *islandProbe) visit(s *world.State, first, last bool) error {
	if err := p.season.visit(s, first, last); err != nil {
		return err
	}
	t := s.Tick
	if first && t == 0 {
		x, err := p.sample(s)
		if err != nil {
			return err
		}
		p.opening = &x
	}
	if !first && (t+p.start)%p.day == 0 {
		d := p.at(int64((t - 1 + p.start) / p.day))
		x, err := p.sample(s)
		if err != nil {
			return err
		}
		d.End, d.Closed = x, true
	}
	if tod := (t + p.start) % p.day; !last && tod%(p.day/4) == 0 {
		d, q := p.at(int64((t+p.start)/p.day)), tod/(p.day/4)
		d.Sampled[q] = true
		d.Floods[q], d.Unsampled[q] = p.ground.flooded(s)
	}
	return nil
}

// step takes a soil step's germinations and fruiting plants into the day
// the step reports to.
func (p *islandProbe) step(s *world.State, day int64, plants []seasonPlant) error {
	d := p.at(day)
	s.VisitSeedTransfers(func(x world.SeedTransfer) {
		if x.Cause == "germination" {
			d.Germinations = append(d.Germinations, islandGermination{Tick: s.Tick, Species: x.Source.Species, Support: x.Source.Support})
		}
	})
	seen := map[c.Slug]bool{}
	for _, pl := range plants {
		if pl.Stage == "fruiting" && !seen[pl.Species] {
			seen[pl.Species] = true
			if d.Fruiting == nil {
				d.Fruiting = map[c.Slug]int{}
			}
			d.Fruiting[pl.Species]++
		}
	}
	return nil
}

// sample is the census of s.
func (p *islandProbe) sample(s *world.State) (islandSample, error) {
	x := islandSample{Living: map[c.Slug]int64{}, Seeds: map[c.Slug]int64{}, Adults: map[c.Slug]int64{}, Levels: map[c.WaterBodyID]int64{}}
	plants, lots, err := labPlantRecords(s)
	if err != nil {
		return x, err
	}
	for _, pl := range plants {
		switch pl.Stage {
		case "seed", "withered":
			continue
		case "young", "mature", "fruiting":
			x.Adults[pl.Species]++
		}
		x.Living[pl.Species]++
	}
	for _, l := range lots {
		x.Seeds[l.Species] += l.Count
	}
	for _, b := range s.LabWaterBodies() {
		if p.bodies[b.ID] {
			x.Levels[b.ID] = b.LevelMm
		}
	}
	p.ground.stocks(s, &x)
	return x, nil
}

// replayIsland replays day i from refs[i] to refs[i+1] for every recorded
// day and returns what each measured, with whether it matched, and the
// census at the opening.
func replayIsland(run *vegetationRun, refs []c.LabVegetationCheckpointRef, g *islandGround, progress io.Writer) ([]seasonDay, []islandDay, *islandSample, error) {
	n := len(refs) - 1
	seasons, days := make([]seasonDay, n), make([]islandDay, n)
	var opening *islandSample
	err := replayEachDay(run, refs, "verify-island", progress, func(a *vegetationRun) (*islandProbe, error) { return newIslandProbe(a, g) },
		func(i int, probe *islandProbe, mismatch error) error {
			s, d := probe.season.days(), probe.days()
			if len(s) != 1 || s[0].Day != int64(i) || len(d) != 1 || d[0].Day != int64(i) {
				return fmt.Errorf("day %d: the replay measured %d and %d days", i, len(s), len(d))
			}
			seasons[i], days[i] = s[0], d[0]
			seasons[i].Matched = mismatch == nil
			if mismatch != nil {
				seasons[i].Mismatch = mismatch.Error()
			}
			if i == 0 {
				opening = probe.opening
			}
			return nil
		})
	if err == nil && opening == nil {
		err = errors.New("the replay of day 0 took no opening census")
	}
	return seasons, days, opening, err
}
