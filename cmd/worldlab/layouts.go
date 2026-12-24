package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const layoutAssets = "assets/runtime"

// The installed terrain stays byte-for-byte its own regression case.
// Experiments construct their other worlds from a separate seed and palette.
func loadLayout(name string) (runtime.WorldData, error) {
	if name == "island" {
		return runtime.LoadLabWorld(labPath("worlds/island"), labPath(layoutAssets))
	}
	if name == "seasonlab" {
		l, err := seasonsLayout()
		if err != nil {
			return runtime.WorldData{}, err
		}
		return l.build()
	}
	l, err := fieldLayout(name)
	if err != nil {
		return runtime.WorldData{}, err
	}
	return l.build()
}

// terrain is a small authoring surface for experiment variants. Coordinates
// are block indices, including the supporting solid's Y. All mutations end
// before NewLabWorld binds the bundle. No trial edits a running volume.
type terrain struct {
	manifest       contracts.WorldManifest
	seed, entities []contracts.Entity
	gardenFounder  contracts.PlantFounder
	start          contracts.BlockWorld
	volume         *blocks.Volume
	indices        map[contracts.BlockMaterialSlug]uint16
	err            error
}

func newTerrain(name string, width, depth int, origin contracts.Vec3) (*terrain, error) {
	return newPlot(name, width, 0, depth, origin)
}

func newPlot(name string, width, height, depth int, origin contracts.Vec3) (*terrain, error) {
	return newPlotFrom(labPath("worlds/fieldlab"), name, width, height, depth, origin)
}

// newPlotFrom starts a plot from the seed files of the world in dir, for
// example worlds/seasonlab or the installed island's rules.
func newPlotFrom(dir, name string, width, height, depth int, origin contracts.Vec3) (*terrain, error) {
	m, seed, err := runtime.LoadLabSeed(dir)
	if err != nil {
		return nil, err
	}
	return plotFromSeed(m, seed, name, width, height, depth, origin)
}

// loadWorldDir loads an installed world, or builds a lab world whose terrain
// is generated in code rather than exported (worlds/seasonlab).
func loadWorldDir(dir string) (runtime.WorldData, error) {
	m, _, err := runtime.LoadLabSeed(dir)
	if err != nil {
		return runtime.WorldData{}, err
	}
	if m.WorldID == seasonsWorld {
		l, err := seasonsLayoutAt(dir)
		if err != nil {
			return runtime.WorldData{}, err
		}
		return l.build()
	}
	return runtime.LoadLabWorld(dir, labPath(layoutAssets))
}

func plotFromSeed(m contracts.WorldManifest, seed []contracts.Entity, name string, width, height, depth int, origin contracts.Vec3) (*terrain, error) {
	var err error
	if id := contracts.WorldID("wld_" + name); id != m.WorldID {
		m.WorldID = id
		m.Name = name
	}
	v := &m.Blocks.Volume
	v.Origin = origin
	if height > 0 {
		v.Size.Y = int64(height)
	}
	v.Size.X, v.Size.Z = int64(width), int64(depth)
	m.Placement.Max = contracts.BlockPos{X: v.Size.X - 2, Y: v.Size.Y - 2, Z: v.Size.Z - 2}
	if _, err := contracts.Encode(m); err != nil {
		return nil, err
	}
	l := &terrain{manifest: m, seed: seed, indices: make(map[contracts.BlockMaterialSlug]uint16)}
	// The field lab's single founder is the garden template for plant().
	// Other seeds start without founders or seed lots (the installed island's
	// soil seed bank, W2.2); their layout adds its own.
	if len(m.Vegetation.Founders) == 1 {
		l.gardenFounder = m.Vegetation.Founders[0]
	}
	l.manifest.Vegetation.Founders = []contracts.PlantFounder{}
	l.manifest.Vegetation.SeedLots = []contracts.SeedLot{}
	l.start = contracts.BlockWorld{Format: 3, Plants: []contracts.PublicPlant{}, WorldID: m.WorldID, Volume: *v, ScatterSeed: 17}
	for i, mat := range m.Blocks.Materials {
		l.indices[mat.Slug] = uint16(i)
		l.start.Materials = append(l.start.Materials, mat.Slug)
	}
	chunks := v.Size.X * v.Size.Y * v.Size.Z / blocks.ChunkCells
	l.start.Fingerprint = blocks.WorldFingerprint(make([]string, chunks), nil, nil, nil, nil)
	l.volume, err = blocks.NewVolume(l.start, m.Blocks)
	if err != nil {
		return nil, err
	}
	for z := range depth {
		for x := range width {
			l.set(x, 0, z, "bedrock")
		}
	}
	return l, nil
}

func (l *terrain) set(x, y, z int, slug contracts.BlockMaterialSlug) {
	if l.err != nil {
		return
	}
	i, ok := l.indices[slug]
	if !ok || !l.volume.Inside(x, y, z) {
		l.err = fmt.Errorf("layout %s: invalid %s at %d,%d,%d", l.manifest.Name, slug, x, y, z)
		return
	}
	l.volume.Set(x, y, z, i)
}

// A filled column with stone substrate and a single exposed top.
func (l *terrain) column(x, y, z int, slug contracts.BlockMaterialSlug) {
	for i := 1; i < y; i++ {
		l.set(x, i, z, "stone")
	}
	l.set(x, y, z, slug)
}

func (l *terrain) feet(x, y, z int) contracts.Vec3 {
	v := l.manifest.Blocks.Volume
	return contracts.Vec3{X: v.Origin.X + (float64(x)+0.5)*v.BlockMeters, Y: v.Origin.Y + float64(y)*v.BlockMeters, Z: v.Origin.Z + (float64(z)+0.5)*v.BlockMeters}
}

// All comparison plants share the same seed traits.
func (l *terrain) plant(id contracts.EntityID, x, y, z int) {
	i := slices.IndexFunc(l.seed, func(e contracts.Entity) bool { return contracts.PlantKey(e.ID) == l.gardenFounder.OwnerID })
	if i < 0 {
		l.err = fmt.Errorf("layout %s: missing seed plant", l.manifest.Name)
		return
	}
	f := l.gardenFounder
	f.OwnerID = contracts.PlantKey(id)
	f.Support = contracts.BlockPos{X: int64(x), Y: int64(y), Z: int64(z)}
	f.Products = slices.Clone(f.Products)
	l.manifest.Vegetation.Founders = append(l.manifest.Vegetation.Founders, f)
	e := l.seed[i]
	if e.Growth != nil {
		e.Growth = new(*e.Growth)
	}
	if e.Resource != nil {
		e.Resource = new(*e.Resource)
	}
	e.ID = id
	// A carrot has a 2 x 2 footprint. Centre its pivot on the corner
	// of the southeast support cell where the root law samples it.
	e.Transform.Position = l.feet(x, y+1, z)
	e.Transform.Position.X -= l.manifest.Blocks.Volume.BlockMeters / 2
	e.Transform.Position.Z -= l.manifest.Blocks.Volume.BlockMeters / 2
	l.entities = append(l.entities, e)
}

// A rectangular one-layer body. Finite volume is authoritative. For
// fixed boundaries the input is depth in mm above this layer's bottom.
func (l *terrain) water(id contracts.WaterBodyID, kind contracts.WaterBodyKind, x, y, z, width, depth int, amount int64) {
	if width <= 0 || depth <= 0 || !l.volume.Inside(x, y, z) || !l.volume.Inside(x+width-1, y, z+depth-1) {
		l.err = fmt.Errorf("layout %s: invalid water rectangle for %s", l.manifest.Name, id)
		return
	}
	b := contracts.WaterBody{ID: id, Kind: kind, Anchor: contracts.BlockPos{X: int64(x), Y: int64(y), Z: int64(z)}, Falls: []contracts.WaterFall{}}
	for dz := range depth {
		for dx := range width {
			l.set(x+dx, y, z+dz, "water")
		}
	}
	if l.err != nil {
		return
	}
	base := blocks.BaseMm(l.start.Volume)
	if kind == contracts.WaterBodyKindPool {
		counts := make([]int32, y+1)
		counts[y] = int32(width * depth)
		b.VolumeLiters = &amount
		b.LevelMm = blocks.LevelOf(base, counts, amount)
	} else {
		b.LevelMm = base + int64(y)*blocks.LayerMm + amount
		if kind == contracts.WaterBodyKindSpring {
			b.InflowLitersPerTick = new(int64(1))
		}
	}
	l.start.Water = append(l.start.Water, b)
}

func (l *terrain) build() (runtime.WorldData, error) {
	if l.err != nil {
		return runtime.WorldData{}, l.err
	}
	v := l.volume.Clone()
	width, height, depth := v.Size()
	// Six-face contact only. SetWet checks the neighbour's wettable flag,
	// also across chunk boundaries and at the physical edge.
	for y := range height {
		for z := range depth {
			for x := range width {
				mat := l.manifest.Blocks.Materials[v.At(x, y, z)]
				if mat.Liquid == nil || !mat.Liquid.Wets {
					continue
				}
				for _, d := range [][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
					v.SetWet(x+d[0], y+d[1], z+d[2], true)
				}
			}
		}
	}
	slices.SortFunc(l.start.Water, func(a, b contracts.WaterBody) int { return cmp.Compare(a.ID, b.ID) })
	v.SetWater(l.start.Water)
	// Volume.Chunks uses the production EncodeRuns, EncodeWet and
	// ChunkFingerprint, omitting pristine air. Fingerprint includes bodies.
	chunks, err := v.Chunks(nil)
	if err != nil {
		return runtime.WorldData{}, err
	}
	named, err := world.OpeningNamedPlants(l.manifest.Vegetation, l.entities)
	if err != nil {
		return runtime.WorldData{}, err
	}
	start := l.start
	start.Plants = append(named, start.Plants...)
	start.Chunks, start.Fingerprint = chunks, v.PublicFingerprint(start.Props, start.Plants, nil)
	if l.manifest.Geology != nil {
		raw, err := os.ReadFile(labPath(layoutAssets + "/manifest.json"))
		if err != nil {
			return runtime.WorldData{}, err
		}
		catalog, err := contracts.Decode[contracts.AssetManifest](raw)
		if err != nil {
			return runtime.WorldData{}, err
		}
		start, err = world.GenerateGeology(l.manifest, catalog, start, l.entities)
		if err != nil {
			return runtime.WorldData{}, err
		}
	}
	return runtime.NewLabWorld(l.manifest, l.entities, start, labPath(layoutAssets))
}

func fieldLayout(name string) (*terrain, error) {
	return fieldLayoutHeight(name, 0)
}
func fieldLayoutHeight(name string, height int) (*terrain, error) {
	width, depth := 32, 16
	origin := contracts.Vec3{X: -8, Y: -2, Z: -4}
	switch name {
	case "fieldlab":
		depth = 32
		origin.Z = -8
	case "hollow", "coast":
	case "basins":
		width, depth = 48, 32
		origin.X, origin.Z = 12, -20
	default:
		return nil, fmt.Errorf("unknown lab layout %q", name)
	}
	l, err := newPlot(name, width, height, depth, origin)
	if err != nil {
		return nil, err
	}
	switch name {
	case "fieldlab":
		l.garden()
	case "hollow":
		// Eight by eight impermeable bottom straddling a chunk seam.
		// Four dry, permeable terraces drain toward it from all sides.
		for z := range depth {
			for x := range width {
				d := max(12-x, x-19, 4-z, z-11, 0)
				if d == 0 {
					l.column(x, 3, z, "stone")
				} else {
					l.column(x, 4+(d-1)/3, z, "loam")
				}
			}
		}
	case "coast":
		// Permeable shore, then a low strip of real sea at the east edge.
		for z := range depth {
			for x := range width {
				if x < 28 {
					l.column(x, 4+(27-x)/8, z, "gravel")
				} else {
					l.column(x, 3, z, "stone")
				}
			}
		}
		l.water("wb_tide", "sea", 28, 4, 0, 4, depth, 375)
	case "basins":
		// A ridge separates two spring heads and independently seeded
		// peat and gravel ponds. The west pond crosses a chunk seam.
		for z := range depth {
			for x := range width {
				if x == 23 || x == 24 {
					l.column(x, 7, z, "stone")
					continue
				}
				// Stepped uplands contain the spring heads. Each valley
				// below them drains toward its own rain-fed pond.
				d := max(10-z, z-21)
				l.column(x, 4+max(0, d+2)/3, z, "grass")
			}
		}
		for i, x := range []int{14, 34} {
			bed := []contracts.BlockMaterialSlug{"peat", "gravel"}[i]
			for z := 12; z < 18; z++ {
				for xx := x; xx < x+4; xx++ {
					l.set(xx, 3, z, bed)
				}
			}
			l.water([]contracts.WaterBodyID{"wb_fen", "wb_shingle"}[i], "pool", x, 4, 12, 4, 6, 1800)
			// The spring spills off a ledge into its own lined hollow.
			// Its head is below the rim, so it cannot claim the valley.
			for z := 4; z <= 5; z++ {
				for xx := x; xx <= x+2; xx++ {
					l.set(xx, 6, z, "air")
					l.set(xx, 5, z, "air")
					l.set(xx, 4, z, "stone")
				}
			}
			l.set(x+1, 6, 3, "air")
			l.set(x+1, 7, 3, "air")
			l.water([]contracts.WaterBodyID{"wb_west", "wb_east"}[i], "spring", x+1, 6, 3, 1, 1, 375)
			l.plant([]contracts.EntityID{"ent_west", "ent_east"}[i], x, 4, 19)
		}
	}
	return l, nil
}

func (l *terrain) garden() {
	for z := range 32 {
		for x := range 32 {
			if x < 3 || x > 28 || z < 3 || z > 28 {
				l.column(x, 5, z, "grass")
			} else if x < 10 || x > 21 || z < 5 || z > 14 {
				l.column(x, 4, z, "grass")
			} else {
				l.column(x, 4, z, "stone")
			}
		}
	}
	l.entities = slices.Clone(l.seed)
	l.manifest.Vegetation.Founders = append(l.manifest.Vegetation.Founders, l.gardenFounder)
	l.plant("ent_channel", 19, 3, 7)
	// One loam plug separates the header pool from a dry loam bed.
	l.water("wb_header", "pool", 12, 4, 6, 3, 3, 500)
	l.set(15, 4, 7, "loam")
	for x := 16; x <= 19; x++ {
		l.set(x, 4, 7, "air")
		if x >= 18 {
			l.set(x, 3, 7, "loam")
			l.set(x, 4, 6, "air")
			l.set(x, 3, 6, "loam")
		}
	}
	// Supports for a deck over the channel and a removable roof.
	for y := 5; y <= 6; y++ {
		l.set(16, y, 6, "plank")
	}
	for y := 5; y <= 7; y++ {
		l.set(18, y, 9, "plank")
	}
	// One portion of litter, three dry digs, a saturated dig, a
	// compost-placement recess and its nutrient-starved neighbour.
	l.start.Props = []contracts.StaticProp{{ID: "scn_000001", AssetID: "deco.fern", X: -2, Y: 0.5, Z: -3}}
	for i, slug := range []contracts.BlockMaterialSlug{"loam", "peat", "gravel", "stone", "air", "dirt"} {
		l.set(13+i, 4, 10, slug)
	}
	l.set(16, 4, 11, "clay")
	// Two approach gaps. Each has solid support, with the low approach
	// one step below the surrounding grade after construction.
	l.set(13, 4, 12, "air")
	l.set(13, 3, 12, "air")
	l.set(17, 4, 12, "air")
	// Paired dry and damp plots have equal nutrient stock. The third
	// plot starts under a separate persistent pool. All are in one region.
	for i, x := range []int{6, 10, 14} {
		for dx := range 2 {
			for dz := range 2 {
				l.set(x-dx, 3, 21-dz, []contracts.BlockMaterialSlug{"loam", "grass", "grass"}[i])
				l.set(x-dx, 4, 21-dz, "air")
			}
		}
		l.plant([]contracts.EntityID{"ent_plotone", "ent_plottwo", "ent_plotthree"}[i], x, 3, 21)
	}
	l.water("wb_plot", "pool", 13, 4, 20, 2, 2, 400)
}

// Resolve package and repository-root invocations to the same assets. The
// operator's data and environment never participate in this lookup.
func labPath(relative string) string {
	dir, err := os.Getwd()
	if err != nil {
		return relative
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "worlds", "fieldlab", "manifest.json")); err == nil {
			return filepath.Join(dir, relative)
		}
		up := filepath.Dir(dir)
		if up == dir {
			return relative
		}
		dir = up
	}
}
