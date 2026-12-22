package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
)

// A trapReport lists what keeps a block world from draining to its sea.
// Columns are {x, z} pairs sorted by z, then x. Pools are sorted by body ID.
// NoSea is set when no sea body holds water: nothing can drain, so the other
// fields are empty and the caller must treat the world as failing.
type trapReport struct {
	Columns [][2]int
	Pools   []poolTrap
	NoSea   bool
}

// A poolTrap is a finite pool whose outlet is not at least one layer below
// every other rim column, or whose outlet column is itself trapped. OutletY and
// BankY are column tops: the lowest rim column, then the lowest other one (-1
// when there is none).
type poolTrap struct {
	Body           c.WaterBodyID
	OutletY, BankY int
}

func (r trapReport) clean() bool { return !r.NoSea && len(r.Columns) == 0 && len(r.Pools) == 0 }

// trapGrid is the column view of a volume: each column's top solid cell, the
// columns of each water body and the priority-flood level of every column.
// The flood itself runs through the volume's open cells, so water passes under
// an overhang (floodFromSea).
type trapGrid struct {
	v     *blocks.Volume
	w, d  int
	top   []int
	flood []int
	water []int // index of the body whose water fills the column, or -1
	cols  [][]int
	sea   [][3]int // every water cell of the sea bodies
}

const noTop = -1

func buildTrapGrid(v *blocks.Volume, bodies []c.WaterBody) *trapGrid {
	w, h, d := v.Size()
	g := &trapGrid{v: v, w: w, d: d, top: make([]int, w*d), flood: make([]int, w*d), water: make([]int, w*d), cols: make([][]int, len(bodies))}
	fluid := func(x, y, z int) bool { return v.Category(v.At(x, y, z)) == c.BlockCategoryFluid }
	for z := range d {
		for x := range w {
			i := z*w + x
			g.top[i], g.water[i] = noTop, -1
			for y := h - 1; y >= 0; y-- {
				if cat := v.Category(v.At(x, y, z)); cat != c.BlockCategoryAir && cat != c.BlockCategoryFluid {
					g.top[i] = y
					break
				}
			}
		}
	}
	// A body's region is the connected liquid from its anchor (six faces).
	for b, body := range bodies {
		ax, ay, az := int(body.Anchor.X), int(body.Anchor.Y), int(body.Anchor.Z)
		if !v.Inside(ax, ay, az) || !fluid(ax, ay, az) {
			continue
		}
		seen := map[[3]int]bool{{ax, ay, az}: true}
		queue := [][3]int{{ax, ay, az}}
		for len(queue) > 0 {
			p := queue[0]
			queue = queue[1:]
			if body.Kind == c.WaterBodyKindSea {
				g.sea = append(g.sea, p)
			}
			if i := p[2]*w + p[0]; g.water[i] != b {
				g.water[i] = b
				g.cols[b] = append(g.cols[b], i)
			}
			for _, o := range [][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
				n := [3]int{p[0] + o[0], p[1] + o[1], p[2] + o[2]}
				if !seen[n] && v.Inside(n[0], n[1], n[2]) && fluid(n[0], n[1], n[2]) {
					seen[n] = true
					queue = append(queue, n)
				}
			}
		}
		slices.Sort(g.cols[b])
	}
	return g
}

// floodFromSea runs a priority flood from the water of every sea body through
// the open cells of the volume, those neither solid nor outside it, six faces
// at a time. A cell's level is the lowest layer water standing in it must rise
// to before it reaches the sea: the minimum over paths of open cells of the
// highest layer on the path. Rain lands on a column's top, so a column's flood
// is the level of the cell over its top, less one: the lowest height at which
// water standing on it could be reached from the sea, the same as the highest
// top on the best four-neighbour path where no column has an overhang, and
// lower where water passes under one (a doorway under a lintel). A top that
// the flood never reaches is trapped. Only the sea drains; the edge of the
// volume does not.
//
// Nothing above the layer over the highest top is open to the flood: that
// layer is open over every column, so no path needs to rise above it.
func (g *trapGrid) floodFromSea() bool {
	if len(g.sea) == 0 {
		return false
	}
	_, h, _ := g.v.Size()
	ceiling := 0
	for _, t := range g.top {
		ceiling = max(ceiling, t+1)
	}
	ceiling = min(ceiling, h-1)
	layer := g.w * g.d
	index := func(x, y, z int) int { return x + g.w*z + layer*y }
	open := make([]bool, layer*(ceiling+1))
	level := make([]int16, len(open))
	for y := 0; y <= ceiling; y++ {
		for z := range g.d {
			for x := range g.w {
				i := index(x, y, z)
				cat := g.v.Category(g.v.At(x, y, z))
				open[i] = cat == c.BlockCategoryAir || cat == c.BlockCategoryFluid
				level[i] = -1
			}
		}
	}
	// A bucket per level: a popped level never falls, so each bucket is done
	// once the flood moves past it, and a cell is final when first reached.
	buckets := make([][]int32, ceiling+1)
	for _, p := range g.sea {
		if i := index(p[0], p[1], p[2]); p[1] <= ceiling && level[i] < 0 {
			level[i] = int16(p[1])
			buckets[p[1]] = append(buckets[p[1]], int32(i))
		}
	}
	for l := 0; l <= ceiling; l++ {
		for k := 0; k < len(buckets[l]); k++ {
			i := int(buckets[l][k])
			x, z, y := i%g.w, i/g.w%g.d, i/layer
			for _, o := range [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
				nx, ny, nz := x+o[0], y+o[1], z+o[2]
				if nx < 0 || nz < 0 || ny < 0 || nx >= g.w || nz >= g.d || ny > ceiling {
					continue
				}
				n := index(nx, ny, nz)
				if !open[n] || level[n] >= 0 {
					continue
				}
				nl := max(ny, l)
				level[n] = int16(nl)
				buckets[nl] = append(buckets[nl], int32(n))
			}
		}
		buckets[l] = nil
	}
	for i, t := range g.top {
		switch {
		case t+1 > ceiling:
			g.flood[i] = t
		case level[index(i%g.w, t+1, i/g.w)] < 0:
			g.flood[i] = h
		default:
			g.flood[i] = int(level[index(i%g.w, t+1, i/g.w)]) - 1
		}
	}
	return true
}

func (g *trapGrid) trapped(i int) bool { return g.flood[i] > g.top[i] }

// findTraps checks that the terrain of v drains to its sea. A land column (not
// sea, spring or pool water) is trapped when its flood level is above its top.
// Pool and spring water columns are judged only by the pool rule, never as
// column traps: every non-sea finite body must have an outlet, its lowest rim
// column set, at least one layer below every rim column outside it, with at
// least one notch column itself untrapped. The outlet is a contiguous notch:
// the rim columns sharing the lowest top that are four-connected to the first
// such column (lowest, then z, then x), possibly several columns wide. A
// second, unconnected rim column at the same lowest level is a bank at that
// level, so the pool fails. A spring is judged like a pool: its inflow
// does not change where its water can leave.
func findTraps(v *blocks.Volume, bodies []c.WaterBody) trapReport {
	g := buildTrapGrid(v, bodies)
	var r trapReport
	if !g.floodFromSea() {
		r.NoSea = true
		return r
	}
	for i := range g.top {
		if g.water[i] < 0 && g.trapped(i) {
			r.Columns = append(r.Columns, [2]int{i % g.w, i / g.w})
		}
	}
	for b, body := range bodies {
		if body.Kind == c.WaterBodyKindSea || len(g.cols[b]) == 0 {
			continue
		}
		var rim []int
		for _, i := range g.cols[b] {
			x, z := i%g.w, i/g.w
			for _, o := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				nx, nz := x+o[0], z+o[1]
				if nx < 0 || nz < 0 || nx >= g.w || nz >= g.d || g.water[nz*g.w+nx] == b {
					continue
				}
				rim = append(rim, nz*g.w+nx)
			}
		}
		// Lowest first; equal tops by column index (z, then x).
		slices.SortFunc(rim, func(a, b int) int {
			if g.top[a] != g.top[b] {
				return g.top[a] - g.top[b]
			}
			return a - b
		})
		rim = slices.Compact(rim)
		p := poolTrap{Body: body.ID, OutletY: noTop, BankY: noTop}
		ok := len(rim) > 0
		if ok {
			// The outlet is the notch: the rim columns at the lowest top that are
			// four-connected to the first of them. It may be several columns wide.
			p.OutletY = g.top[rim[0]]
			notch := map[int]bool{rim[0]: true}
			queue := []int{rim[0]}
			for len(queue) > 0 {
				i := queue[0]
				queue = queue[1:]
				for _, o := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					nx, nz := i%g.w+o[0], i/g.w+o[1]
					if nx < 0 || nz < 0 || nx >= g.w || nz >= g.d {
						continue
					}
					n := nz*g.w + nx
					if !notch[n] && g.top[n] == p.OutletY && slices.Contains(rim, n) {
						notch[n] = true
						queue = append(queue, n)
					}
				}
			}
			open := false
			for _, i := range rim {
				if notch[i] {
					open = open || !g.trapped(i)
				} else if p.BankY == noTop || g.top[i] < p.BankY {
					p.BankY = g.top[i]
				}
			}
			ok = open && (p.BankY == noTop || p.OutletY <= p.BankY-1)
		}
		if !ok {
			r.Pools = append(r.Pools, p)
		}
	}
	slices.SortFunc(r.Columns, func(a, b [2]int) int {
		if a[1] != b[1] {
			return a[1] - b[1]
		}
		return a[0] - b[0]
	})
	slices.SortFunc(r.Pools, func(a, b poolTrap) int {
		if a.Body < b.Body {
			return -1
		}
		if a.Body > b.Body {
			return 1
		}
		return 0
	})
	return r
}

// untrappedLand is every land column (not the water of any body) that is not
// trapped, keyed by {x, z}. It is empty when the world has no sea.
func untrappedLand(v *blocks.Volume, bodies []c.WaterBody) map[[2]int]bool {
	g := buildTrapGrid(v, bodies)
	land := map[[2]int]bool{}
	if !g.floodFromSea() {
		return land
	}
	for i := range g.top {
		if g.water[i] < 0 && !g.trapped(i) {
			land[[2]int{i % g.w, i / g.w}] = true
		}
	}
	return land
}

// runTraps is `worldlab traps -world DIR | -case NAME`. It prints the report
// and returns an error when the world has no sea or any trap.
func runTraps(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("traps", flag.ContinueOnError)
	f.SetOutput(progress)
	dir := f.String("world", "", "installed world directory")
	name := f.String("case", "", "lab layout name, for example island")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || (*dir == "") == (*name == "") {
		return errors.New("traps requires exactly one of -world DIR or -case NAME")
	}
	var data runtime.WorldData
	var err error
	if *dir != "" {
		data, err = loadWorldDir(*dir)
	} else {
		data, err = loadLayout(*name)
	}
	if err != nil {
		return err
	}
	start, err := runtime.LoadLabStart(data, labPath(layoutAssets))
	if err != nil {
		return err
	}
	v, err := blocks.NewVolume(start.Blocks, data.Manifest.Blocks)
	if err != nil {
		return err
	}
	r := findTraps(v, start.Blocks.Water)
	if r.NoSea {
		fmt.Fprintln(progress, "no sea to drain to")
		return errors.New("no sea to drain to")
	}
	fmt.Fprintf(progress, "trapped columns: %d, trapped pools: %d\n", len(r.Columns), len(r.Pools))
	for i, p := range r.Columns {
		if i == 40 {
			fmt.Fprintf(progress, "  ... %d more columns\n", len(r.Columns)-i)
			break
		}
		fmt.Fprintf(progress, "  column x=%d z=%d\n", p[0], p[1])
	}
	for _, p := range r.Pools {
		fmt.Fprintf(progress, "  pool %s outlet y=%d bank y=%d\n", p.Body, p.OutletY, p.BankY)
	}
	if !r.clean() {
		return fmt.Errorf("%d trapped columns and %d trapped pools", len(r.Columns), len(r.Pools))
	}
	return nil
}
