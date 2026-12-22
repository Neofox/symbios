// Command islandmap renders an installed world's opening block world top
// down to a PNG and reports how far spawn's creature walks to each resource
// the W6 workshop chains need.
//
//	go run ./tools/islandmap -world worlds/island -png map.png [-needs] [-sources N] [-scale 2]
//
// Colours follow the top block's material, shaded by height; water is blue
// by depth; founders are dots by species; seed lots are white rings; landmark
// props are black; land columns with no way down to the sea over the column
// tops (see trapped) are red. Walking distances use the kernel's navigation
// (steps of 0.5 m, a climb or drop counted as 0.5 m more), from the
// creature's feet.
package main

import (
	"container/heap"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"slices"
	"sort"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

var materialColour = map[c.BlockMaterialSlug]color.RGBA{
	"grass": {104, 160, 72, 255}, "meadow_grass": {150, 180, 80, 255}, "forest_floor": {58, 100, 52, 255},
	"autumn_floor": {184, 112, 48, 255}, "glade_moss": {80, 140, 110, 255}, "marsh": {96, 120, 88, 255},
	"dirt": {130, 96, 64, 255}, "sand": {232, 214, 160, 255}, "dune_sand": {222, 200, 140, 255},
	"clay": {176, 120, 96, 255}, "stone": {150, 150, 146, 255}, "rock": {110, 108, 112, 255},
	"path": {200, 176, 130, 255}, "tilled_soil": {110, 76, 52, 255}, "pond_bed": {90, 80, 60, 255},
	"loam": {150, 110, 60, 255}, "peat": {218, 176, 56, 255}, "gravel": {196, 190, 178, 255},
	"grey_clay": {150, 140, 130, 255}, "red_clay": {170, 90, 70, 255}, "limestone": {210, 205, 190, 255},
	"granite": {130, 120, 125, 255}, "sandstone": {214, 180, 130, 255}, "coal": {30, 30, 30, 255},
	"iron_ore": {150, 80, 60, 255},
}

var speciesColour = map[c.Slug]color.RGBA{
	"flora.pine": {16, 60, 30, 255}, "flora.birch": {245, 245, 235, 255}, "flora.round": {40, 120, 40, 255},
	"flora.maple": {200, 40, 30, 255}, "flora.apple": {230, 60, 90, 255}, "flora.plum": {140, 60, 160, 255},
	"flora.oak": {90, 60, 20, 255}, "flora.shrub": {70, 150, 70, 255}, "flora.berry": {170, 20, 120, 255},
	"flora.wheat": {250, 220, 40, 255}, "flora.flax": {80, 120, 250, 255}, "flora.herb": {255, 255, 255, 255},
	"flora.carrot": {255, 130, 0, 255}, "flora.mushroom": {255, 0, 255, 255},
}

func main() {
	dir := flag.String("world", "worlds/island", "installed world directory")
	out := flag.String("png", "", "PNG to write")
	scale := flag.Int("scale", 2, "pixels per block column")
	needs := flag.Bool("needs", false, "print the W6 needs table")
	sources := flag.Int("sources", 0, "with -needs, also list the N nearest scenery sources (scn_ and ent_ ids) of each need")
	crop := flag.String("crop", "", "optional world-metre window x0,z0,x1,z1")
	flag.Parse()
	if *crop != "" {
		if _, err := fmt.Sscanf(*crop, "%f,%f,%f,%f", &window[0], &window[1], &window[2], &window[3]); err != nil {
			fmt.Fprintln(os.Stderr, "islandmap: -crop:", err)
			os.Exit(2)
		}
		cropped = true
	}
	if err := run(*dir, *out, *scale, *needs, *sources); err != nil {
		fmt.Fprintln(os.Stderr, "islandmap:", err)
		os.Exit(1)
	}
}

type grid struct {
	v       *blocks.Volume
	w, h, d int
	top     []int // highest solid block, -1 if none
	water   []int // water blocks above top
	mat     []c.BlockMaterialSlug
}

func newGrid(v *blocks.Volume) *grid {
	w, h, d := v.Size()
	g := &grid{v: v, w: w, h: h, d: d, top: make([]int, w*d), water: make([]int, w*d), mat: make([]c.BlockMaterialSlug, w*d)}
	slugs := v.Materials()
	for z := range d {
		for x := range w {
			i := z*w + x
			g.top[i] = -1
			for y := h - 1; y >= 0; y-- {
				m := v.At(x, y, z)
				if m == 0 {
					continue
				}
				if v.Category(m) == c.BlockCategoryFluid {
					g.water[i]++
					continue
				}
				g.top[i], g.mat[i] = y, slugs[m]
				break
			}
		}
	}
	return g
}

// sea marks the columns of every sea body.
func (g *grid) sea(bodies []c.WaterBody) []bool {
	seaCols := make([]bool, g.w*g.d)
	for _, b := range bodies {
		if b.Kind != c.WaterBodyKindSea {
			continue
		}
		// The sea is every water column connected to its anchor column.
		start := int(b.Anchor.Z)*g.w + int(b.Anchor.X)
		q := []int{start}
		seaCols[start] = true
		for len(q) > 0 {
			i := q[0]
			q = q[1:]
			x, z := i%g.w, i/g.w
			for _, o := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				nx, nz := x+o[0], z+o[1]
				if nx < 0 || nz < 0 || nx >= g.w || nz >= g.d {
					continue
				}
				j := nz*g.w + nx
				if !seaCols[j] && g.water[j] > 0 && g.top[j]+g.water[j] == g.top[start]+g.water[start] {
					seaCols[j] = true
					q = append(q, j)
				}
			}
		}
	}
	return seaCols
}

// trapped marks land columns whose priority-flood level from the sea is above
// their top. It floods over the column tops alone, to colour the map. The
// screen that counts is `worldlab traps`: it floods through open cells, so it
// lets water out under a lintel, and it judges pools too. A floor behind a
// doorway, such as the watchtower's, can be red here and drain there.
func (g *grid) trapped(bodies []c.WaterBody) []bool {
	seaCols := g.sea(bodies)
	flood := make([]int, g.w*g.d)
	seen := make([]bool, g.w*g.d)
	h := &pq{}
	for i, s := range seaCols {
		if s {
			seen[i], flood[i] = true, g.top[i]
			heap.Push(h, item{g.top[i], i})
		}
	}
	for h.Len() > 0 {
		it := heap.Pop(h).(item)
		x, z := it.i%g.w, it.i/g.w
		for _, o := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, nz := x+o[0], z+o[1]
			if nx < 0 || nz < 0 || nx >= g.w || nz >= g.d {
				continue
			}
			j := nz*g.w + nx
			if seen[j] {
				continue
			}
			seen[j] = true
			flood[j] = max(g.top[j], it.level)
			heap.Push(h, item{flood[j], j})
		}
	}
	out := make([]bool, g.w*g.d)
	for i := range out {
		out[i] = g.water[i] == 0 && flood[i] > g.top[i]
	}
	return out
}

type item struct{ level, i int }
type pq []item

func (h pq) Len() int { return len(h) }
func (h pq) Less(a, b int) bool {
	if h[a].level != h[b].level {
		return h[a].level < h[b].level
	}
	return h[a].i < h[b].i
}
func (h pq) Swap(a, b int) { h[a], h[b] = h[b], h[a] }
func (h *pq) Push(x any)   { *h = append(*h, x.(item)) }
func (h *pq) Pop() any     { o := *h; x := o[len(o)-1]; *h = o[:len(o)-1]; return x }

func run(dir, out string, scale int, needs bool, sources int) error {
	data, err := runtime.LoadWorld(dir, "assets/runtime")
	if err != nil {
		return err
	}
	start, err := runtime.LoadLabStart(data, "assets/runtime")
	if err != nil {
		return err
	}
	v, err := blocks.NewVolume(start.Blocks, data.Manifest.Blocks)
	if err != nil {
		return err
	}
	g := newGrid(v)
	if out != "" {
		if err := render(g, start, data.Manifest, out, scale); err != nil {
			return err
		}
	}
	if needs {
		return report(g, data, start, sources)
	}
	return nil
}

func render(g *grid, start c.LabStart, m c.WorldManifest, out string, scale int) error {
	img := image.NewRGBA(image.Rect(0, 0, g.w*scale, g.d*scale))
	trap := g.trapped(start.Blocks.Water)
	set := func(x, z int, col color.RGBA) {
		for dz := range scale {
			for dx := range scale {
				img.SetRGBA(x*scale+dx, z*scale+dz, col)
			}
		}
	}
	for z := range g.d {
		for x := range g.w {
			i := z*g.w + x
			var col color.RGBA
			if g.water[i] > 0 {
				d := float64(g.water[i])
				col = color.RGBA{uint8(max(0, 90-15*d)), uint8(max(40, 150-15*d)), uint8(max(120, 230-10*d)), 255}
			} else {
				base, ok := materialColour[g.mat[i]]
				if !ok {
					base = color.RGBA{255, 0, 255, 255}
				}
				// Hillshade from the north-west, plus a height tint.
				hn := g.top[max(0, z-1)*g.w+x]
				hw := g.top[z*g.w+max(0, x-1)]
				shade := 1.0 + 0.12*float64(g.top[i]-hn) + 0.12*float64(g.top[i]-hw)
				shade = math.Max(0.55, math.Min(1.35, shade)) * (0.85 + 0.006*float64(g.top[i]-16))
				col = color.RGBA{clamp(float64(base.R) * shade), clamp(float64(base.G) * shade), clamp(float64(base.B) * shade), 255}
				if trap[i] {
					col = color.RGBA{255, 0, 0, 255}
				}
			}
			set(x, z, col)
		}
	}
	for _, p := range start.Blocks.Props {
		x, z := int((p.X-m.Blocks.Volume.Origin.X)/m.Blocks.Volume.BlockMeters), int((p.Z-m.Blocks.Volume.Origin.Z)/m.Blocks.Volume.BlockMeters)
		if strings.HasPrefix(string(p.AssetID), "prop.") && x >= 0 && z >= 0 && x < g.w && z < g.d {
			set(x, z, color.RGBA{0, 0, 0, 255})
		}
	}
	for _, p := range start.Blocks.Plants {
		col := speciesColour[p.Species]
		x, z := int(p.Support.X), int(p.Support.Z)
		r := 1
		if p.Species == "flora.oak" {
			r = 2
		}
		for dz := -r + 1; dz <= r; dz++ {
			for dx := -r + 1; dx <= r; dx++ {
				if x+dx >= 0 && z+dz >= 0 && x+dx < g.w && z+dz < g.d {
					set(x+dx, z+dz, col)
				}
			}
		}
	}
	for _, l := range m.Vegetation.SeedLots {
		x, z := int(l.Support.X), int(l.Support.Z)
		col := speciesColour[l.Species]
		for _, o := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
			if x+o[0] >= 0 && z+o[1] >= 0 && x+o[0] < g.w && z+o[1] < g.d {
				set(x+o[0], z+o[1], col)
			}
		}
		set(x, z, color.RGBA{255, 255, 255, 255})
	}
	var final image.Image = img
	if cropped {
		o := m.Blocks.Volume.Origin
		bm := m.Blocks.Volume.BlockMeters
		r := image.Rect(int((window[0]-o.X)/bm)*scale, int((window[1]-o.Z)/bm)*scale, int((window[2]-o.X)/bm)*scale, int((window[3]-o.Z)/bm)*scale)
		final = img.SubImage(r)
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, final)
}

var (
	window  [4]float64
	cropped bool
)

func clamp(v float64) uint8 { return uint8(math.Max(0, math.Min(255, v))) }

// walk is the walking distance in metres from spawn to every standable cell,
// keyed by column: the shortest over the column's standable layers.
func walk(nav *world.Navigation, from world.Cell, w, h, d int) []float64 {
	dist := make([]float64, w*d)
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	type node struct {
		c    world.Cell
		cost int
	}
	best := map[world.Cell]int{from: 0}
	queue := [][]world.Cell{{from}}
	for cost := 0; cost < len(queue); cost++ {
		for _, p := range queue[cost] {
			if best[p] != cost {
				continue
			}
			i := p.Z*w + p.X
			if m := float64(cost) * 0.25; m < dist[i] {
				dist[i] = m
			}
			for _, o := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				for _, dy := range []int{0, 1, -1} {
					q := world.Cell{X: p.X + o[0], Y: p.Y + dy, Z: p.Z + o[1]}
					if q.X < 0 || q.Z < 0 || q.X >= w || q.Z >= d || q.Y < 1 || q.Y >= h || !nav.Step(p, q) {
						continue
					}
					nc := cost + 2
					if dy != 0 {
						nc += 2
					}
					if b, ok := best[q]; ok && b <= nc {
						continue
					}
					best[q] = nc
					for len(queue) <= nc {
						queue = append(queue, nil)
					}
					queue[nc] = append(queue[nc], q)
					break
				}
			}
		}
	}
	return dist
}

type source struct {
	need, what string
	x, z       int // block column
}

func report(g *grid, data runtime.WorldData, start c.LabStart, sources int) error {
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		return err
	}
	nav, err := s.Navigation()
	if err != nil {
		return err
	}
	var spawn c.Vec3
	for _, e := range data.Entities {
		if e.Kind == c.EntityKindCreature {
			spawn = e.Transform.Position
		}
	}
	from, ok := nav.CellAt(spawn)
	if !ok {
		return fmt.Errorf("spawn %v has no feet cell", spawn)
	}
	dist := walk(nav, from, g.w, g.h, g.d)
	vol := data.Manifest.Blocks.Volume
	toWorld := func(x, z int) (float64, float64) {
		return vol.Origin.X + (float64(x)+0.5)*vol.BlockMeters, vol.Origin.Z + (float64(z)+0.5)*vol.BlockMeters
	}
	// The walking distance to a source is the shortest to any column within
	// two blocks of it (reach).
	reach := func(x, z int) float64 {
		bestD := math.Inf(1)
		for dz := -2; dz <= 2; dz++ {
			for dx := -2; dx <= 2; dx++ {
				if x+dx >= 0 && z+dz >= 0 && x+dx < g.w && z+dz < g.d {
					bestD = math.Min(bestD, dist[(z+dz)*g.w+x+dx])
				}
			}
		}
		return bestD
	}
	var all []source
	add := func(need, what string, x, z int) { all = append(all, source{need, what, x, z}) }
	for _, p := range start.Blocks.Plants {
		x, z := int(p.Support.X), int(p.Support.Z)
		switch {
		case p.Species == "flora.oak":
			add("oak (twigs, sap)", string(p.OwnerID), x, z)
		case slices.Contains([]c.Slug{"flora.flax", "flora.wheat", "flora.herb", "flora.mushroom"}, p.Species) && p.Stage == "fruiting":
			add("wild "+strings.TrimPrefix(string(p.Species), "flora."), string(p.OwnerID), x, z)
		case p.Species == "flora.pine" && p.Stage == "young":
			add("logs", "young pine "+string(p.OwnerID), x, z)
		case p.Species == "flora.shrub" && p.Stage == "mature":
			add("reeds (shrub)", string(p.OwnerID), x, z)
		}
	}
	for _, p := range start.Blocks.Props {
		x, z := int((p.X-vol.Origin.X)/vol.BlockMeters), int((p.Z-vol.Origin.Z)/vol.BlockMeters)
		switch p.AssetID {
		case "prop.quarry_blocks":
			add("quarry stone", string(p.ID), x, z)
		case "prop.ore_vein":
			add("quarry ore", string(p.ID), x, z)
		case "prop.driftwood":
			add("logs", "driftwood "+string(p.ID), x, z)
		case "prop.clay_mound":
			add("clay", "mound "+string(p.ID), x, z)
		}
	}
	bodyOf := map[c.WaterBodyID]c.WaterBody{}
	for _, b := range start.Blocks.Water {
		bodyOf[b.ID] = b
	}
	for z := range g.d {
		for x := range g.w {
			i := z*g.w + x
			if g.water[i] > 0 {
				continue
			}
			switch g.mat[i] {
			case "sand", "dune_sand":
				add("sand", string(g.mat[i]), x, z)
			case "clay":
				add("clay", "clay bed", x, z)
			case "dirt":
				// A mud bed: dirt beside a pool's water.
				for _, o := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					j := (z+o[1])*g.w + x + o[0]
					if g.water[j] > 0 && g.top[j] < g.top[i] {
						add("mud bed (dirt by water)", "dirt", x, z)
						break
					}
				}
			}
			// Coal and iron within two blocks of the surface.
			for y := g.top[i]; y >= max(1, g.top[i]-2); y-- {
				switch g.v.Materials()[g.v.At(x, y, z)] {
				case "coal":
					add("coal", fmt.Sprintf("coal y=%d", y), x, z)
				case "iron_ore":
					add("iron ore", fmt.Sprintf("iron y=%d", y), x, z)
				}
			}
		}
	}
	// Pond water with at least 36 L: any pool column.
	sea := g.sea(start.Blocks.Water)
	for z := range g.d {
		for x := range g.w {
			i := z*g.w + x
			if g.water[i] > 0 && !sea[i] {
				add("water (pool)", "pool", x, z)
			}
		}
	}
	type row struct {
		need, what               string
		x, z, wx, wz, line, walk float64
	}
	bestOf := map[string]row{}
	sx, sz := spawn.X, spawn.Z
	for _, src := range all {
		wx, wz := toWorld(src.x, src.z)
		r := row{src.need, src.what, float64(src.x), float64(src.z), wx, wz, math.Hypot(wx-sx, wz-sz), reach(src.x, src.z)}
		if b, ok := bestOf[src.need]; !ok || r.walk < b.walk || math.IsInf(b.walk, 1) && r.line < b.line {
			bestOf[src.need] = r
		}
	}
	var keys []string
	for k := range bestOf {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Printf("spawn (%.1f, %.1f) feet %v\n", sx, sz, from)
	fmt.Println("| Need | Nearest source | Position (x, z m) | Straight (m) | Walking (m) |")
	fmt.Println("| - | - | - | - | - |")
	for _, k := range keys {
		r := bestOf[k]
		fmt.Printf("| %s | %s | (%.1f, %.1f) | %.0f | %.0f |\n", r.need, r.what, r.wx, r.wz, r.line, r.walk)
	}
	if sources > 0 {
		// Every scenery source by need, nearest first: the ids a route
		// re-scouted by position needs (ids renumber when props change).
		byNeed := map[string][]row{}
		for _, src := range all {
			if !strings.Contains(src.what, "scn_") && !strings.Contains(src.what, "ent_") {
				continue
			}
			wx, wz := toWorld(src.x, src.z)
			byNeed[src.need] = append(byNeed[src.need], row{src.need, src.what, float64(src.x), float64(src.z), wx, wz, math.Hypot(wx-sx, wz-sz), reach(src.x, src.z)})
		}
		var needs []string
		for k := range byNeed {
			needs = append(needs, k)
		}
		sort.Strings(needs)
		fmt.Println()
		fmt.Println("| Need | Source | Position (x, z m) | Straight (m) | Walking (m) |")
		fmt.Println("| - | - | - | - | - |")
		for _, k := range needs {
			rs := byNeed[k]
			sort.SliceStable(rs, func(i, j int) bool {
				return rs[i].walk < rs[j].walk || rs[i].walk == rs[j].walk && rs[i].what < rs[j].what
			})
			for _, r := range rs[:min(sources, len(rs))] {
				fmt.Printf("| %s | %s | (%.1f, %.1f) | %.0f | %.0f |\n", r.need, r.what, r.wx, r.wz, r.line, r.walk)
			}
		}
	}
	return nil
}
