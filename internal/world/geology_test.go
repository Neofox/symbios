package world

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// Two chunks, a high meadow, a five-block drop, a pool against its bank,
// and a pair of bare dirt columns straddling the boundary.
func geologyFixture(t testing.TB) (c.WorldManifest, c.AssetManifest, c.BlockWorld) {
	t.Helper()
	m, cat := flatInputs(16)
	m.Blocks.Volume.Size.X = 32
	fill := func(x, y, z int) uint16 {
		if y == 0 {
			return bt.Bedrock
		}
		top := 10
		if z >= 10 {
			top = 5
		}
		if z == 3 && (x == 14 || x == 15) {
			top = 4
		}
		if y > top {
			return bt.Air
		}
		if y < top {
			return bt.Stone
		}
		switch {
		case z == 3 && x == 15:
			return bt.Water
		case z == 8 && (x == 15 || x == 16):
			return bt.Dirt
		case z == 7 && x == 1:
			return 16 // path
		case z == 7 && x == 2:
			return 17 // tilled
		case z == 7 && x == 3:
			return bt.Plank
		default:
			return bt.Grass
		}
	}
	liters := int64(125)
	w := bt.World(m.Blocks, fill, bt.ContactWet(m.Blocks, fill), []c.WaterBody{{ID: "wb_pool", Kind: "pool", Anchor: c.BlockPos{X: 15, Y: 4, Z: 3}, VolumeLiters: &liters, LevelMm: 2500}})
	w.WorldID = m.WorldID
	m.Geology = &c.GeologyConfig{Seed: 22,
		FixedSurfaces:   []c.BlockMaterialSlug{"path", "tilled_soil"},
		OutcropSurfaces: []c.BlockMaterialSlug{"dirt"},
		Regions: []c.GeologyRegion{
			{ID: "bank", Surfaces: []c.BlockMaterialSlug{"dirt"}, MinY: 10, MaxY: 10, Layers: []c.GeologyLayer{{Material: "rock", MinThickness: 1, MaxThickness: 1}}, Base: "clay"},
			{ID: "field", Surfaces: []c.BlockMaterialSlug{"grass", "dirt"}, MaxY: 10, Layers: []c.GeologyLayer{{Material: "sand", MinThickness: 0, MaxThickness: 2}}, Base: "clay"},
		},
		Deposits: []c.GeologyDeposit{
			{ID: "cross", Material: "ore", Hosts: []c.BlockMaterialSlug{"rock"}, MinDepth: 1, MaxDepth: 1, Count: 1, MinSize: 2, MaxSize: 2, Attempts: 4},
			{ID: "veins", Material: "ore", Hosts: []c.BlockMaterialSlug{"clay"}, MinDepth: 2, MaxDepth: 5, Count: 8, MinSize: 3, MaxSize: 6, ExposedCount: 3, Attempts: 64},
		},
		Protected: []c.GeologyBox{{Min: c.BlockPos{X: 6, Y: 3, Z: 7}, Max: c.BlockPos{X: 7, Y: 5, Z: 7}}},
	}
	return m, cat, w
}

func TestW5GeologyThicknessAcrossChunks(t *testing.T) {
	// Nodes at x,z = 0,16,32. The northwest patch rises one block
	// per column east and half a block south. Both slopes reverse
	// at the peak. Interpolate first, then round to the nearest block.
	grid := thicknessGrid{stride: 3, points: []uint16{
		0, 16, 0,
		8, 24, 0,
		5, 0, 0,
	}}
	for _, tc := range []struct{ x, z, want int }{
		{0, 0, 0}, {16, 0, 16}, {0, 16, 8}, {16, 16, 24},
		{15, 8, 19}, {16, 8, 20}, {17, 8, 19},
		{16, 15, 24}, {16, 17, 23}, {21, 4, 12},
	} {
		if got := grid.at(tc.x, tc.z); got != tc.want {
			t.Errorf("thickness at (%d,%d) = %d, want %d", tc.x, tc.z, got, tc.want)
		}
	}
}

func TestW5Geology(t *testing.T) {
	m, cat, w := geologyFixture(t)
	_, _, original := geologyFixture(t)
	generate := func() c.BlockWorld {
		t.Helper()
		a, err := GenerateGeology(m, cat, w, nil)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a, b := generate(), generate()
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same seed produced different worlds")
	}
	m.Geology.Seed++
	other := generate()
	if reflect.DeepEqual(a.Chunks, other.Chunks) {
		t.Fatal("seed had no effect")
	}
	var sites [2][]Cell
	for run, out := range []c.BlockWorld{a, other} {
		if out.EventCursor != 0 || out.Epoch != nil || !reflect.DeepEqual(out.Water, w.Water) {
			t.Fatal("opening water or revision changed")
		}
		for _, ch := range out.Chunks {
			if ch.Revision != 0 {
				t.Fatal("chunk revision changed")
			}
		}
		v, err := blocks.NewVolume(out, m.Blocks)
		if err != nil {
			t.Fatal(err)
		}
		input, err := blocks.NewVolume(w, m.Blocks)
		if err != nil {
			t.Fatal(err)
		}
		for z := range 16 {
			for x := range 32 {
				for y := range 16 {
					old, new := input.At(x, y, z), v.At(x, y, z)
					protected := z == 7 && (x >= 1 && x <= 3 || x >= 6 && x <= 7 && y >= 3 && y <= 5) || z == 3 && (x == 14 || x == 15)
					if old != bt.Stone || protected {
						if old != new || input.Wet(x, y, z) != v.Wet(x, y, z) {
							t.Fatalf("changed protected cell %d %d %d", x, y, z)
						}
					}
					if new == 15 && !(z == 8 && y == 9 && (x == 15 || x == 16)) {
						sites[run] = append(sites[run], Cell{x, y, z})
						depth := 10 - y
						if z >= 10 {
							depth = 5 - y
						}
						if depth < 2 || depth > 5 {
							t.Fatalf("ore outside depth at %d %d %d", x, y, z)
						}
					}
				}
			}
		}
		if v.At(15, 9, 8) != 15 || v.At(16, 9, 8) != 15 || !v.Wet(16, 4, 3) || v.At(16, 4, 3) != 12 || v.At(6, 2, 7) != 12 {
			t.Fatal("lost cross-chunk vein, bank contact or base below exclusion")
		}
		checkGeologyComponents(t, v)
	}
	if slices.Equal(sites[0], sites[1]) {
		t.Fatal("seed changed no vein cells")
	}
	if !reflect.DeepEqual(w, original) {
		t.Fatal("mutated template")
	}
	m.Geology.Deposits[1].MinSize = 1024
	m.Geology.Deposits[1].MaxSize = 1024
	m.Geology.Deposits[1].MaxDepth = 2
	out, err := GenerateGeology(m, cat, w, nil)
	if err == nil || !strings.Contains(err.Error(), "veins") || !strings.Contains(err.Error(), "8") || !reflect.DeepEqual(out, c.BlockWorld{}) || !reflect.DeepEqual(w, original) {
		t.Fatalf("partial result or missing shortfall after earlier vein succeeded: %v", err)
	}
	m.Geology = nil
	if !reflect.DeepEqual(generate(), original) {
		t.Fatal("absent rules changed template")
	}
}

// Slow reference flood, independent of generator traversal and chunk indices.
func checkGeologyComponents(t *testing.T, v *blocks.Volume) {
	t.Helper()
	var sizes []int
	seen := map[Cell]bool{}
	exposed := 0
	for y := range 16 {
		for x := range 32 {
			for z := range 16 {
				p := Cell{x, y, z}
				if v.At(x, y, z) != 15 || seen[p] {
					continue
				}
				queue := []Cell{p}
				seen[p] = true
				open := false
				for i := 0; i < len(queue); i++ {
					a := queue[i]
					for _, d := range []Cell{{0, 0, -1}, {0, 0, 1}, {1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}} {
						b := Cell{a.X + d.X, a.Y + d.Y, a.Z + d.Z}
						if !v.Inside(b.X, b.Y, b.Z) {
							continue
						}
						switch v.At(b.X, b.Y, b.Z) {
						case bt.Air, bt.Water:
							open = true
						case 15:
							if !seen[b] {
								seen[b] = true
								queue = append(queue, b)
							}
						}
					}
				}
				if open {
					exposed++
				}
				sizes = append(sizes, len(queue))
			}
		}
	}
	slices.Sort(sizes)
	if len(sizes) != 9 || sizes[0] != 2 || sizes[1] < 3 || sizes[8] > 6 || exposed != 3 {
		t.Fatalf("vein sizes %v, exposed %d", sizes, exposed)
	}
}

func TestW5GeologyFootprints(t *testing.T) {
	m, cat, w := geologyFixture(t)
	m.Geology.Deposits = nil
	m.Soil.Profiles = []c.SoilProfile{{Material: "grass", CapacityMm: 100}}
	cat.Assets = []c.AssetDefinition{
		{AssetID: "test.bench", Footprint: c.GridFootprint{Width: 1, Depth: 5}},
		{AssetID: "test.flora", Footprint: c.GridFootprint{Width: 1, Depth: 1}},
	}
	es := []c.Entity{
		{ID: "ent_000001", Kind: "furniture", AssetID: "test.bench", Transform: c.Transform{Position: c.Vec3{X: 2.25, Y: 5.5, Z: 2.25}, Yaw: math.Pi / 2}},
		{ID: "ent_000002", AssetID: "test.flora", Kind: "flora", Transform: c.Transform{Position: c.Vec3{X: 5.25, Y: 5.5, Z: 2.25}}},
	}
	m.Scenery = []c.SceneryKind{{Kind: "bench", AssetIDs: []c.Slug{"test.bench"}}}
	w.Props = []c.StaticProp{{ID: "scn_000001", AssetID: "test.bench", Rotation: 1, X: 4.25, Y: 3, Z: 6.25}}
	seedTestPlants(t, &m, es)
	for i := range m.Vegetation.Species[0].Stages {
		m.Vegetation.Species[0].Stages[i].Width = 5
	}
	var err error
	w.Plants, err = OpeningNamedPlants(m.Vegetation, es)
	if err != nil {
		t.Fatal(err)
	}
	bt.Reseal(&w)
	a, err := GenerateGeology(m, cat, w, es)
	if err != nil {
		t.Fatal(err)
	}
	v, err := blocks.NewVolume(a, m.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.Props, a.Props) || v.At(6, 2, 12) != bt.Stone || v.At(10, 2, 12) != bt.Stone {
		t.Fatal("rotated scenery lost its supports")
	}
	if !reflect.DeepEqual(w.Plants, a.Plants) || v.At(2, 5, 4) != bt.Stone || v.At(6, 5, 4) != bt.Stone || v.At(12, 5, 4) != bt.Stone || v.At(4, 5, 2) != 12 {
		t.Fatal("rotated asset or stage support was not reserved exactly")
	}
}

func TestW5GeologyValidation(t *testing.T) {
	m, cat, w := geologyFixture(t)
	for _, edit := range []func(*c.BlockWorld){
		func(w *c.BlockWorld) { w.EventCursor++ },
		func(w *c.BlockWorld) { w.Chunks[0].Revision++ },
		func(w *c.BlockWorld) { w.Chunks = w.Chunks[:1] },
		func(w *c.BlockWorld) { w.Format = 1 },
		func(w *c.BlockWorld) { w.WorldID = "wld_other" },
	} {
		bad := w
		bad.Chunks = slices.Clone(w.Chunks)
		edit(&bad)
		if _, err := GenerateGeology(m, cat, bad, nil); err == nil {
			t.Error("accepted invalid opening")
		}
	}
	for _, tc := range []struct {
		name string
		edit func(*c.GeologyConfig)
	}{
		{"unknown", func(g *c.GeologyConfig) { g.Regions[0].Base = "unknown" }},
		{"building", func(g *c.GeologyConfig) { g.Regions[0].Layers[0].Material = "plank" }},
		{"liquid", func(g *c.GeologyConfig) { g.Deposits[0].Hosts[0] = "water" }},
		{"duplicate", func(g *c.GeologyConfig) { g.Deposits[0].ID = "field" }},
		{"overlap", func(g *c.GeologyConfig) { g.Protected = append(g.Protected, g.Protected[0]) }},
		{"inverted", func(g *c.GeologyConfig) { g.Protected[0].Min.X = 8 }},
		{"outside", func(g *c.GeologyConfig) { g.Protected[0].Max.X = 32 }},
		{"height", func(g *c.GeologyConfig) { g.Regions[0].MaxY = 16 }},
		{"thickness", func(g *c.GeologyConfig) { g.Regions[0].Layers[0].MinThickness = 2 }},
		{"depth", func(g *c.GeologyConfig) { g.Deposits[0].MinDepth = 2 }},
		{"exposure", func(g *c.GeologyConfig) { g.Deposits[0].ExposedCount = 2 }},
		{"overflow", func(g *c.GeologyConfig) { g.Deposits[0].Attempts = math.MaxInt64 }},
		{"combined work", func(g *c.GeologyConfig) {
			for i := range g.Deposits {
				d := &g.Deposits[i]
				d.Count = 1000
				d.Attempts = 1000
				d.MaxSize = 9
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat, w := geologyFixture(t)
			tc.edit(m.Geology)
			if _, err := NewBundle(m, cat, w, testBundleID); err == nil {
				t.Error("accepted invalid geology during bundle load")
			}
			if _, err := GenerateGeology(m, cat, w, nil); err == nil {
				t.Error("generated invalid geology")
			}
		})
	}
	m.Geology.Deposits[0].MinDepth = 2
	m.Geology.Deposits[0].MaxDepth = 2
	if _, err := NewBundle(m, cat, w, testBundleID); err != nil {
		t.Fatal("bundle tried to generate", err)
	}
	if _, err := GenerateGeology(m, cat, w, nil); err == nil || !strings.Contains(err.Error(), "cross") {
		t.Fatal("accepted unavailable host at depth 2", err)
	}
}

func TestW5GeologyOutcrop(t *testing.T) {
	m, cat, w := geologyFixture(t)
	m.Geology.Deposits = []c.GeologyDeposit{
		{ID: "cut", Material: "ore", Hosts: []c.BlockMaterialSlug{"dirt", "grass"}, Count: 1, ExposedCount: 1, MinSize: 2, MaxSize: 2, Attempts: 1},
	}
	a, err := GenerateGeology(m, cat, w, nil)
	if err != nil {
		t.Fatal(err)
	}
	v, err := blocks.NewVolume(a, m.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	if v.At(15, 10, 8) != 15 || v.At(16, 10, 8) != 15 {
		t.Fatal("outcrop belongs only on bare dirt")
	}
	// Changing a climate seed or inserting a nonmatching region must not
	// advance either the layer or the deposit random streams.
	m.Seed++
	unused := m.Geology.Regions[0]
	unused.ID = "unused"
	unused.Surfaces = []c.BlockMaterialSlug{"rock"}
	m.Geology.Regions = append([]c.GeologyRegion{unused}, m.Geology.Regions...)
	b, err := GenerateGeology(m, cat, w, nil)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("unrelated rule or weather seed changed ground", err)
	}
	m.Geology.Protected = append(m.Geology.Protected, c.GeologyBox{Min: c.BlockPos{X: 16, Y: 10, Z: 8}, Max: c.BlockPos{X: 16, Y: 10, Z: 8}})
	if _, err = GenerateGeology(m, cat, w, nil); err == nil {
		t.Fatal("vein crossed exclusion or invaded living cover")
	}
}

func TestW5GeologySurfaceRules(t *testing.T) {
	m, cat, w := geologyFixture(t)
	// A world may allow geology under paths, or prohibit every outcrop.
	m.Geology.FixedSurfaces = []c.BlockMaterialSlug{}
	m.Geology.OutcropSurfaces = []c.BlockMaterialSlug{}
	m.Geology.Regions[1].Surfaces = []c.BlockMaterialSlug{"path"}
	m.Geology.Deposits = nil
	layered, err := GenerateGeology(m, cat, w, nil)
	if err != nil {
		t.Fatal(err)
	}
	v, err := blocks.NewVolume(layered, m.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	if layered.Materials[v.At(1, 2, 7)] != "clay" {
		t.Error("a path absent from fixedSurfaces should allow the field's clay base")
	}
	m.Geology.Deposits = []c.GeologyDeposit{
		{ID: "outcrop", Material: "ore", Hosts: []c.BlockMaterialSlug{"dirt"}, Count: 1, ExposedCount: 1, MinSize: 1, MaxSize: 1, Attempts: 1},
	}
	if _, err := GenerateGeology(m, cat, w, nil); err == nil || !strings.Contains(err.Error(), "outcrop") {
		t.Errorf("expected shortfall when outcropSurfaces is empty, got %v", err)
	}

	// Conversely, a non-island config can explicitly allow a path outcrop.
	m.Geology.OutcropSurfaces = []c.BlockMaterialSlug{"path"}
	m.Geology.Deposits[0].Hosts = []c.BlockMaterialSlug{"path"}
	if _, err := GenerateGeology(m, cat, w, nil); err != nil {
		t.Fatalf("path is the sole eligible surface and host: %v", err)
	}
}

func TestW5GeologySurfaceConflicts(t *testing.T) {
	for _, tc := range []struct {
		name, rule, material string
		edit                 func(*c.GeologyConfig)
	}{
		{"region", "field", "path", func(g *c.GeologyConfig) { g.Regions[1].Surfaces = append(g.Regions[1].Surfaces, "path") }},
		{"host", "veins", "tilled_soil", func(g *c.GeologyConfig) { g.Deposits[1].Hosts = append(g.Deposits[1].Hosts, "tilled_soil") }},
		{"outcrop", "outcropSurfaces", "path", func(g *c.GeologyConfig) { g.OutcropSurfaces = append(g.OutcropSurfaces, "path") }},
		{"fixed missing", "fixedSurfaces", "unknown", func(g *c.GeologyConfig) { g.FixedSurfaces[1] = "unknown" }},
		{"outcrop missing", "outcropSurfaces", "unknown", func(g *c.GeologyConfig) { g.OutcropSurfaces[0] = "unknown" }},
		{"fixed liquid", "fixedSurfaces", "water", func(g *c.GeologyConfig) { g.FixedSurfaces[0] = "water" }},
		{"outcrop building", "outcropSurfaces", "plank", func(g *c.GeologyConfig) { g.OutcropSurfaces[0] = "plank" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, cat, w := geologyFixture(t)
			tc.edit(m.Geology)
			_, err := NewBundle(m, cat, w, testBundleID)
			if err == nil || !strings.Contains(err.Error(), tc.rule) || !strings.Contains(err.Error(), tc.material) {
				t.Fatalf("expected load error naming %s and %s, got %v", tc.rule, tc.material, err)
			}
		})
	}
}
