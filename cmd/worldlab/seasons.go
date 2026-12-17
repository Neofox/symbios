package main

import (
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// The seasons lab (W2.1) is a purpose-built layout under the four-season
// climate and winter-ready species of worlds/seasonlab. Every column drains
// to the sea without climbing, and each body's outlet notch sits a layer
// below its banks (findTraps). The land falls east in terraces to a sea
// strip. Each weather quadrant holds open land:
//
//   - northwest: a grove of deciduous trees and pine, with mushroom spores
//     under the crowns;
//   - northeast: a meadow of berries and shrubs;
//   - southwest: a spring at the head of a stepped stream, and a slope that
//     steps down one layer every four columns, with a plot of each annual;
//   - southeast: the stream's lower course and a still pond whose notch
//     spills into it.
const (
	seasonsWorld   c.WorldID = "wld_seasonlab"
	seasonsWidth             = 64
	seasonsHeight            = 32
	seasonsDepth             = 48
	seasonsSeaX              = 60 // first sea column
	seasonsStreamZ           = 24 // the stream's groove
)

// −32, −4, −24 blocks: on the 2 m patch grid that snow cover needs.
var seasonsOrigin = c.Vec3{X: -16, Y: -2, Z: -12}

func seasonsLayout() (*terrain, error) { return seasonsLayoutAt(labPath("worlds/seasonlab")) }

// seasonsTop is the top solid of column (x, z), under any water. Every
// land row falls east to the sea, so no land column is trapped.
func seasonsTop(x, z int) int {
	terrace := 5 + (seasonsSeaX-1-x)/12 // 9, 8, 7, 6 and 5 from the west
	switch {
	case x >= seasonsSeaX:
		return 3 // the sea floor
	case z == seasonsStreamZ && x == 2:
		return 8 // the spring's floor
	case z == seasonsStreamZ && x > 2:
		return max(4, terrace-2) // the groove, at least a layer below its banks
	case x >= 40 && x <= 43 && z >= 27 && z <= 30:
		return 4 // the pond's floor, two layers below the terrace
	case x == 41 && (z == 25 || z == 26):
		return 5 // the pond's notch and its step down to the groove
	case z >= 28:
		return max(terrace, 12-x/4) // the steeper bare slope
	}
	return terrace
}

// seasonsGround is the top material of column (x, z): stone under the sea,
// the stream and the pond, peat on the annual step, grass elsewhere.
func seasonsGround(x, z int) c.BlockMaterialSlug {
	if x >= seasonsSeaX || z == seasonsStreamZ && x >= 2 || x >= 40 && x <= 43 && z >= 27 && z <= 30 {
		return "stone"
	}
	if x <= seasonsAnnuals.x1 && z >= seasonsAnnuals.z0 {
		return "peat"
	}
	return "grass"
}

func seasonsLayoutAt(dir string) (*terrain, error) {
	l, err := newPlotFrom(dir, "seasonlab", seasonsWidth, seasonsHeight, seasonsDepth, seasonsOrigin)
	if err != nil {
		return nil, err
	}
	for z := range seasonsDepth {
		for x := range seasonsWidth {
			l.column(x, seasonsTop(x, z), z, seasonsGround(x, z))
		}
	}
	l.water("wb_sea", c.WaterBodyKindSea, seasonsSeaX, 4, 0, seasonsWidth-seasonsSeaX, seasonsDepth, 375)
	// The spring sits in a stone pocket at the stream's head. Its only open
	// side drops two layers into the groove, so it pours and never spreads.
	l.water("wb_spring", c.WaterBodyKindSpring, 2, 9, seasonsStreamZ, 1, 1, 375)
	// The pond's notch, one layer below its other banks, steps north into
	// the groove. Rain and runoff fill it; it spills only through the notch.
	l.water("wb_pond", c.WaterBodyKindPool, 40, 5, 27, 4, 4, 1600)

	// The grove on the two upper terraces. Supports keep each footprint on
	// one terrace; crowns of radius 4 overlap over the mushroom beds.
	for _, t := range []struct {
		slug c.Slug
		x, z int
	}{
		{"flora.oak", 4, 5}, {"flora.maple", 9, 4}, {"flora.birch", 9, 9}, {"flora.apple", 4, 11},
		{"flora.pine", 15, 4}, {"flora.round", 15, 10}, {"flora.plum", 20, 5}, {"flora.pine", 20, 11},
	} {
		l.founder(t.slug, "mature", t.x, seasonsTop(t.x, t.z), t.z, 500)
	}
	for _, p := range [][2]int{{7, 8}, {12, 7}, {18, 8}, {7, 14}, {12, 13}, {18, 14}} {
		l.seedLot("flora.mushroom", p[0], p[1], 2)
	}

	// The meadow: berries and shrubs on terrace 6.
	for i, p := range [][2]int{{37, 3}, {42, 3}, {37, 9}, {42, 9}, {37, 15}, {42, 15}} {
		slug := c.Slug("flora.berry")
		if i%2 == 1 {
			slug = "flora.shrub"
		}
		l.founder(slug, "mature", p[0], seasonsTop(p[0], p[1]), p[1], 500)
	}
	// The annual plots, one species each, on the slope's top step, the far
	// corner from the meadow. Groundwater fills a patch from its upslope
	// neighbours and drains it only toward lower ones, at a capped rate, so
	// after the thaw the slope's lower steps and the terrace flats hold their
	// root zones above 900‰ until about spring day 14. The top step has no
	// upslope neighbour: it drains by spring day 6, but its groundwater runs
	// out in summer, and as grass it was the southwest's driest ground. Its
	// peat holds 160 mm where grass holds 100, so the plots' uptake leaves
	// it above 200‰ longer. Lots stand two blocks apart, so the 2 x 2
	// sprouts, whose boxes extend east and south, never crowd each other.
	for i, slug := range []c.Slug{"flora.carrot", "flora.wheat", "flora.flax", "flora.herb"} {
		z0 := seasonsAnnuals.z0 + 5*i
		for _, p := range [][2]int{{0, 0}, {2, 0}, {0, 2}, {2, 2}} {
			l.seedLot(slug, seasonsAnnuals.x0+p[0], z0+p[1], 3)
		}
	}
	return l, l.err
}

// seasonsAnnuals is the slope's top step, which holds the annual plots
// (inclusive bounds).
var seasonsAnnuals = struct{ x0, z0, x1, z1 int }{0, 28, 3, seasonsDepth - 1}

func inSeasonsAnnuals(p c.BlockPos) bool {
	a := seasonsAnnuals
	return int(p.X) >= a.x0 && int(p.X) <= a.x1 && int(p.Z) >= a.z0 && int(p.Z) <= a.z1
}

// seedLot adds count fresh seeds of slug on the top support of column (x, z).
func (l *terrain) seedLot(slug c.Slug, x, z int, count int64) {
	v := &l.manifest.Vegetation
	v.SeedLots = append(v.SeedLots, c.SeedLot{Species: slug, Support: bed(x, seasonsTop(x, z), z), Count: count})
}

// seasonsRegions are three fixed 8 x 8 comparison windows: the grove floor
// on the upper terrace, the meadow on terrace 6 and the slope's top two
// steps beside the carrot and wheat plots.
func seasonsRegions() []c.LabComparisonRegion {
	square := func(label c.Slug, x0, z0 int) c.LabComparisonRegion {
		r := c.LabComparisonRegion{Region: label}
		for z := z0; z < z0+8; z++ {
			for x := x0; x < x0+8; x++ {
				r.Supports = append(r.Supports, bed(x, seasonsTop(x, z), z))
			}
		}
		return r
	}
	return []c.LabComparisonRegion{square("grove", 3, 6), square("meadow", 40, 2), square("annuals", 0, 28)}
}

// withSeasons gives the installed island's rules the seasons lab's climate
// and the species values seasonlab changes, matched by slug. The island keeps
// its own soils, openings and species list (island-seasons, a preview).
func withSeasons(m *c.WorldManifest) error {
	lab, _, err := runtime.LoadLabSeed(labPath("worlds/seasonlab"))
	if err != nil {
		return err
	}
	m.Climate = lab.Climate
	m.Vegetation.Species = slices.Clone(m.Vegetation.Species)
	for i := range m.Vegetation.Species {
		sp := &m.Vegetation.Species[i]
		j := slices.IndexFunc(lab.Vegetation.Species, func(l c.SpeciesProfile) bool { return l.Slug == sp.Slug })
		if j < 0 {
			continue
		}
		l := lab.Vegetation.Species[j]
		sp.Dormancy, sp.Deciduous, sp.BareShadePermille, sp.LightIndependent = l.Dormancy, l.Deciduous, l.BareShadePermille, l.LightIndependent
		sp.ViabilityMs = l.ViabilityMs
	}
	return nil
}

// seasonsOpenLand is the open land of a lab world: the top support of every
// day-0 land column that drains to the sea without climbing (untrappedLand),
// so neither a body's water nor a trap. Beds are in z, then x order.
func seasonsOpenLand(d runtime.WorldData) ([]world.Cell, error) {
	start, err := runtime.LoadLabStart(d, labPath(layoutAssets))
	if err != nil {
		return nil, err
	}
	v, err := blocks.NewVolume(start.Blocks, d.Manifest.Blocks)
	if err != nil {
		return nil, err
	}
	land := untrappedLand(v, start.Blocks.Water)
	w, h, depth := v.Size()
	var open []world.Cell
	for z := range depth {
		for x := range w {
			if !land[[2]int{x, z}] {
				continue
			}
			for y := h - 1; y >= 0; y-- {
				if cat := v.Category(v.At(x, y, z)); cat != c.BlockCategoryAir && cat != c.BlockCategoryFluid {
					open = append(open, world.Cell{X: x, Y: y, Z: z})
					break
				}
			}
		}
	}
	return open, nil
}

// seasonSample is one look at a seasons world. Counts are over the open beds
// still dry at the sample (no body above them), per weather region in
// contract order and overall: beds, beds with at least coverDustingMm of
// snow, beds with soil, frozen soil zones, and soil beds by root-zone fill.
// Open beds are column tops, so none is sheltered by a bed above it.
type seasonSample struct {
	Open, Snow, Soil, Frozen   [5]int // [4] is the whole world
	RootLow, RootMid, RootHigh [5]int // below 200‰, 200–900‰, above 900‰
	FrozenPools                []c.WaterBodyID
	Plants                     []seasonPlant
	Lots                       []seasonLot
	AirDeciC                   [4]int64
}

type seasonPlant struct {
	ID      c.PlantKey    `json:"id"`
	Species c.Slug        `json:"species"`
	Support c.BlockPos    `json:"support"`
	Stage   c.GrowthStage `json:"stage"`
	Dormant bool          `json:"dormant"`
	Bare    bool          `json:"bare"`
	AgeMS   int64         `json:"ageMs"`
	Limit   c.Slug        `json:"limitingFactor"`
	Light   int64         `json:"effectiveLightPermille"`
}

// sampleSeasons measures s over the open beds, counting a bed as snow
// covered at dusting mm (the manifest's coverDustingMm). It reads only the
// kernel.
func sampleSeasons(s *world.State, open []world.Cell, dusting int64) (seasonSample, error) {
	var out seasonSample
	for _, b := range open {
		g := s.LabGroundAt(b)
		if g.Status != "ok" || g.Body != "" {
			continue
		}
		r := slices.Index(c.WeatherRegionValues, g.Region)
		for _, i := range []int{r, 4} {
			out.Open[i]++
			if s.LabSnowAt(b.X, b.Z) >= dusting {
				out.Snow[i]++
			}
			if !g.HasSoil || g.CapacityML == 0 {
				continue
			}
			out.Soil[i]++
			if g.Frozen {
				out.Frozen[i]++
			}
			switch fill := (g.WaterML*1000 + g.WaterRemainderUL) / g.CapacityML; {
			case fill < 200:
				out.RootLow[i]++
			case fill > 900:
				out.RootHigh[i]++
			default:
				out.RootMid[i]++
			}
		}
	}
	for _, b := range s.LabWaterBodies() {
		if b.Kind == c.WaterBodyKindPool && b.Frozen != nil && *b.Frozen {
			out.FrozenPools = append(out.FrozenPools, b.ID)
		}
	}
	var err error
	if out.Plants, out.Lots, err = labPlantRecords(s); err != nil {
		return out, err
	}
	for i, region := range c.WeatherRegionValues {
		env, ok := s.EnvironmentForRegion(region)
		if !ok {
			return out, fmt.Errorf("seasons: no weather for %s", region)
		}
		for _, v := range env.Variables {
			if v.Variable == c.EnvironmentVariableAirTemperature {
				out.AirDeciC[i] = int64(math.Round(v.Value * 10))
			}
		}
	}
	return out, nil
}

// labPlantRecords reads the plant records and seed lots of s from its
// private plant evidence.
func labPlantRecords(s *world.State) ([]seasonPlant, []seasonLot, error) {
	raw, _, err := s.LabPlantEvidence()
	if err != nil {
		return nil, nil, err
	}
	var doc struct {
		Records []seasonPlant `json:"records"`
		Lots    []seasonLot   `json:"lots"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, err
	}
	return doc.Records, doc.Lots, nil
}

// seasonLoss is one plant that withered, at a soil step.
type seasonLoss struct {
	Tick    c.Tick
	Owner   c.PlantKey
	Species c.Slug
	Cause   c.Slug
	Last    seasonPlant // at the previous soil step
}

// runSeasonProbe is `worldlab season-probe -case seasons|island-seasons
// -seed N -days N -out FILE [-gates FILE]`, the tuning view of a seasons
// run. It samples the open land, pools and plants at 06:00 and 12:00 each
// day into a CSV, and prints each plant loss with its limiting factor (an
// annual's line starts "annual loss"), each deciduous plant's bare/leafed
// flips per year and the coldest soil under a dormant perennial. -gates adds
// the daily germination gates of the annual seed lots (lotGateDays).
func runSeasonProbe(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("season-probe", flag.ContinueOnError)
	f.SetOutput(progress)
	name := f.String("case", "seasons", "seasons or island-seasons")
	dir := f.String("world", "", "for -case seasons, a seasonlab copy to run instead of worlds/seasonlab")
	seed := f.Uint64("seed", 20261207, "weather seed")
	days := f.Int64("days", 60, "days to run")
	outPath := f.String("out", "", "new CSV file")
	gatesPath := f.String("gates", "", "optional new CSV file: per day, the germination gate holding each annual seed lot")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *outPath == "" || *days < 1 || *days > 180 || *name != "seasons" && *name != "island-seasons" {
		return errors.New("season-probe requires -case seasons|island-seasons -seed N -days 1..180 -out NEW_FILE")
	}
	if *dir != "" && *name != "seasons" {
		return errors.New("season-probe: -world applies to -case seasons only")
	}
	var d runtime.WorldData
	var in runtime.LabInputs
	var err error
	if *dir == "" {
		d, in, err = vegetationCase(*name, "single", *seed)
	} else {
		var l *terrain
		if l, err = seasonsLayoutAt(*dir); err == nil {
			l.manifest.Seed = int64(*seed)
			d, err = l.build()
		}
	}
	if err != nil {
		return err
	}
	open, err := seasonsOpenLand(d)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(*outPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return err
	}
	defer file.Close()
	w := csv.NewWriter(file)
	header := []string{"day", "hour", "airNW", "airNE", "airSW", "airSE", "open", "snow", "soil", "frozen"}
	for _, k := range []string{"snow", "frozen"} {
		for _, r := range []string{"NW", "NE", "SW", "SE"} {
			header = append(header, k+r)
		}
	}
	for _, k := range []string{"rootLow", "rootMid", "rootHigh"} {
		for _, r := range []string{"NW", "NE", "SW", "SE"} {
			header = append(header, k+r)
		}
	}
	header = append(header, "rootLow", "rootMid", "rootHigh", "frozenPools", "perennials", "dormant", "deciduous", "bare", "pineBare")
	annuals := []c.Slug{"flora.carrot", "flora.wheat", "flora.flax", "flora.herb", "flora.mushroom"}
	for _, a := range annuals {
		header = append(header, strings.TrimPrefix(string(a), "flora.")+"Plants", strings.TrimPrefix(string(a), "flora.")+"Seeds")
	}
	header = append(header, "mushroomFruiting", "annualLots", "lotsWet", "lotsCold", "lotsReady", "perennialsOnStep")
	if err := w.Write(header); err != nil {
		return err
	}
	species := map[c.Slug]c.SpeciesProfile{}
	for _, sp := range d.Manifest.Vegetation.Species {
		species[sp.Slug] = sp
	}
	clock := d.Manifest.Clock
	offset := int64(math.Round(clock.StartTimeOfDay * float64(clock.DayLengthMillis)))
	var gates *lotGateDays
	var gw *csv.Writer
	if *gatesPath != "" {
		gf, err := os.OpenFile(*gatesPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
		if err != nil {
			return err
		}
		defer gf.Close()
		gw = csv.NewWriter(gf)
		if gates, err = newLotGateDays(gw, annuals[:4], species); err != nil {
			return err
		}
	}
	end := c.Tick(*days * clock.DayLengthMillis / clock.StepMillis)
	at := map[c.Tick][2]int64{}
	for day := int64(0); day <= *days; day++ {
		for _, hour := range []int64{6, 12} {
			ms := day*clock.DayLengthMillis + hour*clock.DayLengthMillis/24 - offset
			if t := c.Tick((ms + clock.StepMillis - 1) / clock.StepMillis); ms >= 0 && t <= end {
				at[t] = [2]int64{day, hour}
			}
		}
	}
	dusting := d.Manifest.Climate.Winter.CoverDustingMm
	yearDays := d.Manifest.Climate.YearLengthDays
	bare := map[c.PlantKey]bool{}
	flips := map[c.PlantKey]map[int64]int{}
	minSoil := map[c.Slug][2]int64{} // deci-°C and tick
	last := map[c.PlantKey]seasonPlant{}
	var losses []seasonLoss
	var cadence c.Tick
	dayOf := func(t c.Tick) float64 {
		return float64(int64(t)*clock.StepMillis) / float64(clock.DayLengthMillis)
	}
	frac := func(n, of int) string {
		if of == 0 {
			return ""
		}
		return strconv.FormatFloat(float64(n)/float64(of), 'f', 3, 64)
	}
	_, err = runtime.RunLabWithInputs(d, end, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		if cadence == 0 {
			cadence = c.Tick((world.SoilSystem{}).Cadence(s))
		}
		dh, sampled := at[s.Tick]
		if s.Tick == 0 || s.Tick%cadence != 0 && !sampled {
			return nil
		}
		s.LabPlantLosses(func(v c.LabVegetationTransfer) {
			if v.OwnerID == nil || v.Species == nil {
				return
			}
			losses = append(losses, seasonLoss{Tick: s.Tick, Owner: *v.OwnerID, Species: *v.Species, Cause: v.Cause, Last: last[*v.OwnerID]})
		})
		sample, err := sampleSeasons(s, open, dusting)
		if err != nil {
			return err
		}
		if gates != nil && s.Tick%cadence == 0 {
			day := (int64(s.Tick)*clock.StepMillis + offset) / clock.DayLengthMillis
			if err := gates.step(s, day, sample.Lots, sample.Plants); err != nil {
				return err
			}
		}
		year := int64(s.Tick) * clock.StepMillis / clock.DayLengthMillis / yearDays
		for _, p := range sample.Plants {
			last[p.ID] = p
			sp := species[p.Species]
			if sp.Deciduous && p.Stage != "withered" {
				if was, ok := bare[p.ID]; ok && was != p.Bare {
					if flips[p.ID] == nil {
						flips[p.ID] = map[int64]int{}
					}
					flips[p.ID][year]++
				}
				bare[p.ID] = p.Bare
			}
			if p.Dormant {
				if g := s.LabGroundAt(cellAt(p.Support)); g.HasSoil {
					if v, ok := minSoil[p.Species]; !ok || g.TempDeciC < v[0] {
						minSoil[p.Species] = [2]int64{g.TempDeciC, int64(s.Tick)}
					}
				}
			}
		}
		if !sampled {
			return nil
		}
		row := []string{strconv.FormatInt(dh[0], 10), strconv.FormatInt(dh[1], 10)}
		for _, a := range sample.AirDeciC {
			row = append(row, strconv.FormatFloat(float64(a)/10, 'f', 1, 64))
		}
		row = append(row, strconv.Itoa(sample.Open[4]), frac(sample.Snow[4], sample.Open[4]), strconv.Itoa(sample.Soil[4]), frac(sample.Frozen[4], sample.Soil[4]))
		for i := range 4 {
			row = append(row, frac(sample.Snow[i], sample.Open[i]))
		}
		for i := range 4 {
			row = append(row, frac(sample.Frozen[i], sample.Soil[i]))
		}
		var perennials, dormant, deciduous, bareNow, pineBare, fruiting, intruders int
		alive, seeds := map[c.Slug]int{}, map[c.Slug]int64{}
		for _, p := range sample.Plants {
			// Perennials that reached the annual step (seasons lab only).
			if species[p.Species].ReproductiveMode == "perennial" && inSeasonsAnnuals(p.Support) {
				intruders++
			}
			if p.Stage == "withered" {
				continue
			}
			sp := species[p.Species]
			alive[p.Species]++
			if sp.ReproductiveMode == "perennial" {
				perennials++
				if p.Dormant {
					dormant++
				}
			}
			if sp.Deciduous {
				deciduous++
				if p.Bare {
					bareNow++
				}
			}
			if p.Species == "flora.pine" && p.Bare {
				pineBare++
			}
			if p.Species == "flora.mushroom" && p.Stage == "fruiting" {
				fruiting++
			}
		}
		var lots, wet, cold, ready int
		for _, l := range sample.Lots {
			seeds[l.Species] += l.Count
			if l.Species == "flora.mushroom" || !slices.Contains(annuals, l.Species) {
				continue
			}
			// The seed stage's soil window: moisture and temperature.
			st := species[l.Species].Stages
			i := slices.IndexFunc(st, func(p c.StageProfile) bool { return p.Stage == "seed" })
			g := s.LabGroundAt(cellAt(l.Support))
			if i < 0 || !g.HasSoil || g.CapacityML == 0 {
				continue
			}
			lots++
			fill := (g.WaterML*1000 + g.WaterRemainderUL) / g.CapacityML
			soaked, chilled := fill > st[i].MaxMoisturePermille, g.TempDeciC < st[i].MinTemperatureDeciC
			if soaked {
				wet++
			}
			if chilled {
				cold++
			}
			if !soaked && !chilled && fill >= st[i].MinMoisturePermille {
				ready++
			}
		}
		var pools []string
		for _, id := range sample.FrozenPools {
			pools = append(pools, string(id))
		}
		for _, k := range [][5]int{sample.RootLow, sample.RootMid, sample.RootHigh} {
			for i := range 4 {
				row = append(row, strconv.Itoa(k[i]))
			}
		}
		row = append(row, strconv.Itoa(sample.RootLow[4]), strconv.Itoa(sample.RootMid[4]), strconv.Itoa(sample.RootHigh[4]), strings.Join(pools, ";"),
			strconv.Itoa(perennials), strconv.Itoa(dormant), strconv.Itoa(deciduous), strconv.Itoa(bareNow), strconv.Itoa(pineBare))
		for _, a := range annuals {
			row = append(row, strconv.Itoa(alive[a]), strconv.FormatInt(seeds[a], 10))
		}
		row = append(row, strconv.Itoa(fruiting), strconv.Itoa(lots), strconv.Itoa(wet), strconv.Itoa(cold), strconv.Itoa(ready), strconv.Itoa(intruders))
		return w.Write(row)
	})
	w.Flush()
	err = errors.Join(err, w.Error())
	if gates != nil {
		err = errors.Join(err, gates.flush())
		gw.Flush()
		err = errors.Join(err, gw.Error())
	}
	if err != nil {
		return err
	}
	for _, l := range losses {
		kind := "loss"
		if species[l.Species].ReproductiveMode != "perennial" {
			kind = "annual loss"
		}
		fmt.Fprintf(progress, "%s day=%.2f owner=%s species=%s cause=%s stage=%s dormant=%t ageDays=%.1f support=%d,%d,%d limit=%s light=%d\n", kind, dayOf(l.Tick), l.Owner, l.Species, l.Cause, l.Last.Stage, l.Last.Dormant, float64(l.Last.AgeMS)/float64(clock.DayLengthMillis), l.Last.Support.X, l.Last.Support.Y, l.Last.Support.Z, l.Last.Limit, l.Last.Light)
	}
	causes := map[string]int{}
	for _, l := range losses {
		causes[string(l.Species)+"/"+string(l.Cause)]++
	}
	for _, k := range slices.Sorted(maps.Keys(causes)) {
		fmt.Fprintf(progress, "losses %s %d\n", k, causes[k])
	}
	for _, id := range slices.Sorted(maps.Keys(flips)) {
		fmt.Fprintf(progress, "flips %s %v\n", id, flips[id])
	}
	for _, sp := range slices.Sorted(maps.Keys(minSoil)) {
		fmt.Fprintf(progress, "coldest dormant soil %s %.1f C day=%.2f\n", sp, float64(minSoil[sp][0])/10, dayOf(c.Tick(minSoil[sp][1])))
	}
	return nil
}
