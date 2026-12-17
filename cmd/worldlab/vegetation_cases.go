package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const gardenDay c.Tick = 432000

func vegetationDesign(name string) ([]string, c.Tick) {
	switch name {
	case "lineage":
		return []string{"seeded", "empty", "dry", "untracked"}, 60 * gardenDay
	case "competition":
		return []string{"water-single", "water-shared", "water-swapped", "nutrients-single", "nutrients-shared", "nutrients-swapped", "open", "shade", "blocked"}, 10 * gardenDay
	case "grove":
		return []string{"bank", "parents", "both", "neither", "flood"}, 180*gardenDay + 181
	case "geometry":
		return []string{"base", "shift", "turn", "deck", "edge", "burial", "bare"}, 10 * gardenDay
	case "products":
		var names []string
		for _, source := range harvestSources {
			for _, item := range source.items {
				for _, arm := range []string{"eligible", "immature", "depleted", "inventory-full", "untouched"} {
					names = append(names, string(item)+"-"+arm)
				}
			}
		}
		return names, 3000
	case "forest-island", "forest-basins", "seasons", "island-seasons":
		return []string{"single"}, 180 * gardenDay
	case "island":
		// Three 60-day years in calendar days: the island's clock opens at
		// 06:00, so the 180th midnight falls a quarter day before tick
		// 180 days.
		return []string{"single"}, 180*gardenDay - gardenDay/4
	case "scale":
		return []string{"sparse", "dense", "expanded"}, 100000
	}
	return nil, 0
}

// islandWorld builds the world of the island case, the gate of the island
// redesign (verify-island): the installed island as it is, without its
// creatures. Tests swap in a smaller world.
var islandWorld = func(seed int64) (runtime.WorldData, error) { return installedIsland(seed, false) }

// installedIsland is the installed island without its creatures under
// seed, with the seasons probe's climate when seasons is set.
func installedIsland(seed int64, seasons bool) (runtime.WorldData, error) {
	data, err := weatherWorld(labPath("worlds/island"), labPath(layoutAssets))
	if err != nil {
		return runtime.WorldData{}, err
	}
	start, err := runtime.LoadLabStart(data, labPath(layoutAssets))
	if err != nil {
		return runtime.WorldData{}, err
	}
	data.Manifest.Seed = seed
	if seasons {
		if err = withSeasons(&data.Manifest); err != nil {
			return runtime.WorldData{}, err
		}
	}
	return runtime.NewLabWorld(data.Manifest, data.Entities, start.Blocks, labPath(layoutAssets))
}

func vegetationCase(name, arm string, seed uint64) (runtime.WorldData, runtime.LabInputs, error) {
	var d runtime.WorldData
	var in runtime.LabInputs
	names, duration := vegetationDesign(name)
	if !slices.Contains(names, arm) || seed > 1<<53-1 {
		return d, in, fmt.Errorf("invalid vegetation experiment %s/%s seed %d", name, arm, seed)
	}
	if name == "products" {
		item, trial, _ := strings.Cut(arm, "-")
		return harvestWithSeed(c.Slug(item), trial, int64(seed))
	}
	if name == "forest-island" || name == "island-seasons" {
		d, err := installedIsland(int64(seed), name == "island-seasons")
		return d, in, err
	}
	if name == "island" {
		d, err := islandWorld(int64(seed))
		return d, in, err
	}
	if name == "seasons" {
		l, err := seasonsLayout()
		if err != nil {
			return d, in, err
		}
		l.manifest.Seed = int64(seed)
		d, err = l.build()
		return d, in, err
	}
	if name == "forest-basins" {
		l, err := fieldLayoutHeight("basins", 32)
		if err != nil {
			return d, in, err
		}
		l.manifest.Seed = int64(seed)
		// Both catchments keep their original landmarks, valleys and springs.
		// Both upper terraces above the spring heads. Alternate two canopy
		// species at 4-block centres, with pioneers at the stand margins.
		for _, x := range []int{1, 25} {
			for _, z := range []int{1, 28} {
				if z == 1 && x == 1 {
					continue
				}
				l.founder("flora.birch", "mature", x, 7, z, 700)
				l.founder("flora.pine", "mature", x+4, 7, z, 500)
				l.founder("flora.shrub", "mature", x+7, 7, z, 900)
			}
		}
		// One stand on the lower terrace with access to the rising ground.
		for _, x := range []int{1, 3, 5, 7} {
			l.founder("flora.birch", "mature", x, 4, 10, 100)
			l.founder("flora.pine", "mature", x, 4, 15, 700)
		}
		for _, x := range []int{9, 11} {
			l.founder("flora.shrub", "fruiting", x, 5, 9, 500)
		}
		d, err = l.build()
		return d, in, err
	}
	size := 32
	if name == "scale" {
		// Keep all active supports on the same side of the climate seams
		// in both area windows. Only the surrounding stone changes.
		size = 64
		if arm == "expanded" {
			size = 128
		}
	}
	l, err := newPlot(name, size, 32, size, c.Vec3{X: -8, Y: -2, Z: -8})
	if err != nil {
		return d, in, err
	}
	l.manifest.Seed = int64(seed)
	for z := range size {
		for x := range size {
			mat := c.BlockMaterialSlug("grass")
			if name == "geometry" || name == "competition" || name == "scale" {
				mat = "stone"
			}
			l.column(x, 4, z, mat)
		}
	}
	switch name {
	case "lineage":
		if arm != "empty" {
			pos := bed(18, 4, 10)
			l.lot("flora.carrot", pos)
			if arm != "untracked" {
				in.Trace = &c.LabTraceSelection{Support: pos, Species: "flora.carrot"}
			}
		}
		// Fertile comparison bed. The two water arms differ only by rainfall.
		l.soilProfile("grass").Nutrients = 500
		rate := int64(1)
		if arm == "dry" {
			rate = 0
		}
		for t := c.Tick(0); t < duration; t += gardenDay {
			forceRain(&in, t, t+gardenDay*5/12, rate)
			forceRain(&in, t+gardenDay*5/12, t+gardenDay, 0)
		}
	case "competition":
		l.competition(arm)
		forceRain(&in, 0, duration, 0)
	case "grove":
		l.grove(arm, &in)
	case "geometry":
		l.geometry(arm, &in)
		forceRain(&in, 0, duration, 0)
	case "scale":
		for z := 4; z < 28; z++ {
			for x := 4; x < 28; x++ {
				l.set(x, 4, z, "grass")
			}
		}
		stride := 2
		if arm == "sparse" {
			stride = 8
		}
		for z := 4; z < 28; z += stride {
			for x := 4; x < 28; x += stride {
				l.founder("flora.shrub", "mature", x, 4, z, 350)
			}
		}
		forceRain(&in, 0, duration, 0)
	}
	d, err = l.build()
	return d, in, err
}

func bed(x, y, z int) c.BlockPos { return c.BlockPos{X: int64(x), Y: int64(y), Z: int64(z)} }

func (l *terrain) soilProfile(mat c.BlockMaterialSlug) *c.SoilProfile {
	for i := range l.manifest.Soil.Profiles {
		if l.manifest.Soil.Profiles[i].Material == mat {
			return &l.manifest.Soil.Profiles[i]
		}
	}
	l.err = fmt.Errorf("missing soil %s", mat)
	return &c.SoilProfile{}
}

func (l *terrain) lot(slug c.Slug, pos c.BlockPos) {
	v := &l.manifest.Vegetation
	v.SeedLots = append(v.SeedLots, c.SeedLot{Species: slug, Support: pos, Count: 1})
}

func (l *terrain) founder(slug c.Slug, stage c.GrowthStage, x, y, z int, progress int64) c.SceneryID {
	v := &l.manifest.Vegetation
	id := c.SceneryID(fmt.Sprintf("scn_%06d", len(l.start.Props)+1))
	for _, sp := range v.Species {
		if sp.Slug != slug {
			continue
		}
		st := sp.Stages[slices.Index(c.GrowthStageValues, stage)]
		asset := st.Assets[0]
		pos := l.feet(x, y+1, z)
		f := c.PlantFounder{OwnerID: c.PlantKey(id), Species: slug, Support: bed(x, y, z), Stage: stage, AgeMs: 216000000, ConditionPermille: 900, ProgressPermille: progress, Biomass: 64, NutrientReserve: 24, Products: []c.ItemStack{}}
		for _, y := range sp.Yields {
			if slices.Contains(y.Stages, stage) {
				f.Products = append(f.Products, c.ItemStack{ItemType: y.ItemType, Quantity: y.Quantity})
			}
		}
		p, err := world.OpeningPlant(*v, f, asset, 0)
		if err != nil {
			l.err = err
			return id
		}
		v.Founders = append(v.Founders, f)
		l.start.Props = append(l.start.Props, c.StaticProp{ID: id, AssetID: asset, X: pos.X, Y: pos.Y, Z: pos.Z})
		l.start.Plants = append(l.start.Plants, p)
		return id
	}
	l.err = fmt.Errorf("missing %s", slug)
	return id
}

func (l *terrain) competition(arm string) {
	for x := 8; x < 12; x++ {
		l.set(x, 4, 9, "grass")
	}
	if strings.Contains(arm, "-") {
		// One connected four-bed zone. Leave the vacant support in single runs.
		p := l.soilProfile("grass")
		if strings.HasPrefix(arm, "water-") {
			p.InitialFillPermille = 1
			p.Nutrients = 200
		} else {
			p.Nutrients = 1
		}
		a, b := c.EntityID("ent_left"), c.EntityID("ent_right")
		if strings.HasSuffix(arm, "swapped") {
			a, b = b, a
		}
		l.plant(a, 9, 4, 9)
		if !strings.HasSuffix(arm, "single") {
			l.plant(b, 11, 4, 9)
		}
		slices.SortFunc(l.entities, func(a, b c.Entity) int { return cmp.Compare(a.ID, b.ID) })
		return
	}
	// The second tree is in another root zone. A ceiling above the
	// young birch intercepts its taller mature footprint only in blocked.
	l.set(13, 4, 9, "peat")
	l.founder("flora.birch", "young", 9, 4, 9, 999)
	if arm == "shade" {
		l.founder("flora.pine", "mature", 13, 4, 9, 100)
	}
	if arm == "blocked" {
		l.set(10, 13, 10, "plank")
	}
}

func (l *terrain) grove(arm string, in *runtime.LabInputs) {
	// A common downstream boundary keeps the valley open. Without a
	// receiving body the entire court is a closed rain barrel.
	for z := range 32 {
		l.set(31, 4, z, "air")
	}
	l.water("wb_coast", "sea", 31, 4, 0, 1, 32, 375)
	actor := l.seed[0]
	actor.Transform.Position = l.feet(9, 5, 13)
	l.entities = []c.Entity{actor}
	for i, z := range []int{11, 15} {
		id := l.founder("flora.oak", "mature", 11, 4, z, 100)
		commandAt(in, l.manifest.WorldID, c.Tick(1+100*i), c.ActionParams{ClearParams: &c.ClearParams{SceneryID: id}})
	}
	if arm != "neither" && arm != "parents" {
		for _, x := range []int{11, 15} {
			l.lot("flora.shrub", bed(x, 4, 11))
			l.lot("flora.oak", bed(x, 4, 15))
		}
	}
	if arm != "neither" && arm != "bank" {
		for _, z := range []int{10, 15} {
			l.founder("flora.oak", "fruiting", 22, 4, z, 500)
			l.founder("flora.shrub", "mature", 19, 4, z+2, 900)
		}
		// Mirror the east oak stand to the north. Both stands are five
		// blocks outside the gap, within normal dispersal range.
		for _, x := range []int{10, 15} {
			l.founder("flora.oak", "fruiting", x, 4, 5, 500)
		}
	}
	if arm == "flood" {
		l.manifest.Soil.GroundwaterInitialFillPermille = 1000
		for z := 9; z <= 18; z++ {
			for x := 9; x <= 18; x++ {
				if x == 9 || x == 18 || z == 9 || z == 18 {
					if x == 9 && z == 13 {
						continue
					}
					l.set(x, 5, z, "stone")
				}
			}
		}
		l.set(8, 5, 13, "stone")
		l.water("wb_gap", "pool", 10, 5, 10, 8, 8, 5600)
	}
}

func (l *terrain) geometry(arm string, in *runtime.LabInputs) {
	transform := func(x, z int) (int, int) {
		switch arm {
		case "shift":
			x += 3
		case "turn":
			x, z = 20-z, x
		}
		return x, z
	}
	for z := 6; z < 13; z++ {
		for x := 6; x < 14; x++ {
			a, b := transform(x, z)
			l.set(a, 4, b, "grass")
		}
	}
	if arm == "bare" {
		return
	}
	x, z := transform(9, 9)
	if arm == "edge" {
		x, z = 0, 0
		l.set(x, 4, z, "grass")
		l.founder("flora.carrot", "fruiting", x, 4, z, 999)
		return
	}
	l.lot("flora.carrot", bed(x, 4, z))
	l.lot("flora.wheat", bed(x, 4, z))
	if arm != "deck" && arm != "burial" {
		return
	}
	actor := l.seed[0]
	actor.Transform.Position = l.feet(7, 5, 9)
	l.entities = []c.Entity{actor}
	if arm == "deck" {
		l.set(x, 8, z, "grass")
		l.lot("flora.carrot", bed(x, 8, z))
		commandAt(in, l.manifest.WorldID, 72001, c.ActionParams{DigParams: &c.DigParams{Cell: bed(x, 8, z)}})
	} else {
		commandAt(in, l.manifest.WorldID, 1, c.ActionParams{BuildBlockParams: &c.BuildBlockParams{Cell: bed(x, 5, z), ItemType: "block.plank"}})
		commandAt(in, l.manifest.WorldID, 3001, c.ActionParams{DigParams: &c.DigParams{Cell: bed(x, 5, z)}})
		commandAt(in, l.manifest.WorldID, 6001, c.ActionParams{DigParams: &c.DigParams{Cell: bed(x, 4, z)}})
		commandAt(in, l.manifest.WorldID, 9001, c.ActionParams{BuildBlockParams: &c.BuildBlockParams{Cell: bed(x, 4, z), ItemType: "block.dirt"}})
	}
}

// Fixed regions are independent of seed, weather and eventual success.
func vegetationRegions(name, arm string, d runtime.WorldData, s *world.State) ([]c.LabComparisonRegion, error) {
	var regions []c.LabComparisonRegion
	square := func(label c.Slug, x, z int) {
		r := c.LabComparisonRegion{Region: label}
		for j := range 8 {
			for i := range 8 {
				r.Supports = append(r.Supports, bed(x+i, 4, z+j))
			}
		}
		regions = append(regions, r)
	}
	switch name {
	case "forest-island", "forest-basins", "island-seasons":
		return forestRegions(d, s)
	case "seasons":
		return seasonsRegions(), nil
	case "grove":
		square("gap", 10, 10)
		square("reference", 18, 10)
	case "lineage":
		square("garden", 14, 7)
	case "geometry":
		var faces []c.BlockPos
		for _, lot := range d.Manifest.Vegetation.SeedLots {
			faces = append(faces, lot.Support)
		}
		if len(faces) == 0 {
			faces = append(faces, bed(9, 4, 9))
		}
		if arm == "edge" {
			faces = []c.BlockPos{bed(0, 4, 0)}
		}
		regions = append(regions, c.LabComparisonRegion{Region: "trial", Supports: slices.Compact(faces)})
	case "competition":
		regions = append(regions, c.LabComparisonRegion{Region: "trial", Supports: []c.BlockPos{bed(9, 4, 9), bed(11, 4, 9), bed(13, 4, 9)}})
	case "products":
		regions = append(regions, c.LabComparisonRegion{Region: "trial", Supports: []c.BlockPos{bed(16, 4, 16)}})
	case "scale":
		square("core", 4, 4)
	}
	return regions, nil
}

func treeSpecies(slug c.Slug) bool {
	switch slug {
	case "flora.oak", "flora.birch", "flora.pine", "flora.round", "flora.maple", "flora.plum", "flora.apple":
		return true
	}
	return false
}

// Enumerate 8x8 windows beside a mature stand. Require a free, exposed
// pioneer and tree footprint at every gap face and both sources within
// dispersal range. Prefer more tree sources beside a pioneer source
// because trees have the longer interval between releases. Break ties by total
// reachable parents, then the closest combined distance to the gap.
// Use only the opening geometry, never realized landings or weather.
func forestRegions(d runtime.WorldData, s *world.State) ([]c.LabComparisonRegion, error) {
	size := d.Manifest.Blocks.Volume.Size
	radii := map[c.Slug]int{}
	for _, sp := range d.Manifest.Vegetation.Species {
		radii[sp.Slug] = int(sp.DispersalRadius)
	}
	parents := map[[2]int]c.LabPlant{}
	candidates := map[[2]int]bool{}
	s.LabPlants(func(p c.LabPlant, _ int64) {
		if p.Stage != "mature" && p.Stage != "fruiting" {
			return
		}
		x, z := int(p.Support.X), int(p.Support.Z)
		parents[[2]int{x, z}] = p
		if p.Species == "flora.shrub" || p.Species == "flora.berry" {
			radius := radii[p.Species]
			for i := -radius - 7; i <= radius; i++ {
				for j := -radius - 7; j <= radius; j++ {
					candidates[[2]int{x + i, z + j}] = true
				}
			}
		}
	})
	type eligibility struct {
		pos c.BlockPos
		ok  bool
	}
	tested := map[[2]int]eligibility{}
	var best []c.LabComparisonRegion
	score := 0
	for z := 0; z+8 <= int(size.Z); z++ {
		for x := 0; x+8 <= int(size.X); x++ {
			if !candidates[[2]int{x, z}] {
				continue
			}
			gap := c.LabComparisonRegion{Region: "gap"}
			for j := range 8 {
				for i := range 8 {
					k := [2]int{x + i, z + j}
					v, seen := tested[k]
					if !seen {
						v.pos, v.ok = s.LabHabitat(k[0], k[1], "flora.birch")
						if v.ok {
							_, v.ok = s.LabHabitat(k[0], k[1], "flora.shrub")
						}
						tested[k] = v
					}
					if !v.ok {
						break
					}
					gap.Supports = append(gap.Supports, v.pos)
				}
				if len(gap.Supports) != (j+1)*8 {
					break
				}
			}
			if len(gap.Supports) != 64 {
				continue
			}
			for _, off := range [][2]int{{-8, 0}, {8, 0}, {0, -8}, {0, 8}} {
				a, b := x+off[0], z+off[1]
				if a < 0 || b < 0 || a+8 > int(size.X) || b+8 > int(size.Z) {
					continue
				}
				var trees, shrubs, dist int
				for j := range 8 {
					for i := range 8 {
						u, v := a+i, b+j
						p, ok := parents[[2]int{u, v}]
						if !ok {
							continue
						}
						dx, dz := max(0, x-u, u-x-7), max(0, z-v, v-z-7)
						r := radii[p.Species]
						if dx*dx+dz*dz > r*r || !s.LabSeedReach(p.OwnerID, gap.Supports) {
							continue
						}
						if treeSpecies(p.Species) {
							trees++
						} else if p.Species == "flora.shrub" || p.Species == "flora.berry" {
							shrubs++
						} else {
							continue
						}
						dist += dx*dx + dz*dz
					}
				}
				// At most 64 parents, each within 16 blocks.
				n := (trees*65+trees+shrubs)*(64*16*16+1) - dist
				if trees == 0 || shrubs == 0 || n <= score {
					continue
				}
				ref := c.LabComparisonRegion{Region: "reference"}
				for j := range 8 {
					for i := range 8 {
						pos, _ := s.LabHabitat(a+i, b+j, "flora.shrub")
						if g := s.LabGroundAt(cellAt(pos)); g.HasSoil && g.RainReceiver {
							ref.Supports = append(ref.Supports, pos)
						}
					}
				}
				if len(ref.Supports) == 64 {
					best = []c.LabComparisonRegion{gap, ref}
					score = n
				}
			}
		}
	}
	if len(best) == 0 {
		return nil, fmt.Errorf("no open 8x8 habitat beside a reproductive shrub and tree stand on %s", d.Manifest.WorldID)
	}
	return best, nil
}
