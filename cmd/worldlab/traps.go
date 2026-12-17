package main

import (
	"container/heap"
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
type trapGrid struct {
	w, d  int
	top   []int
	flood []int
	water []int // index of the body whose water fills the column, or -1
	cols  [][]int
}

const noTop = -1

func buildTrapGrid(v *blocks.Volume, bodies []c.WaterBody) *trapGrid {
	w, h, d := v.Size()
	g := &trapGrid{w: w, d: d, top: make([]int, w*d), flood: make([]int, w*d), water: make([]int, w*d), cols: make([][]int, len(bodies))}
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

type floodItem struct{ level, z, x int }
type floodHeap []floodItem

func (h floodHeap) Len() int { return len(h) }
func (h floodHeap) Less(a, b int) bool {
	if h[a].level != h[b].level {
		return h[a].level < h[b].level
	}
	if h[a].z != h[b].z {
		return h[a].z < h[b].z
	}
	return h[a].x < h[b].x
}
func (h floodHeap) Swap(a, b int) { h[a], h[b] = h[b], h[a] }
func (h *floodHeap) Push(x any)   { *h = append(*h, x.(floodItem)) }
func (h *floodHeap) Pop() any {
	old := *h
	n := len(old) - 1
	x := old[n]
	*h = old[:n]
	return x
}

// flood runs the priority flood from the columns of every sea body. A column's
// level is the lowest height at which water standing on it could be reached
// from the sea: the minimum over four-neighbour paths of the highest top on
// the path. Only the sea drains; the edge of the volume does not.
func (g *trapGrid) floodFromSea(bodies []c.WaterBody) bool {
	seen := make([]bool, g.w*g.d)
	var h floodHeap
	sea := false
	for b, body := range bodies {
		if body.Kind != c.WaterBodyKindSea {
			continue
		}
		for _, i := range g.cols[b] {
			sea = true
			if !seen[i] {
				seen[i] = true
				g.flood[i] = g.top[i]
				heap.Push(&h, floodItem{g.top[i], i / g.w, i % g.w})
			}
		}
	}
	for h.Len() > 0 {
		it := heap.Pop(&h).(floodItem)
		for _, o := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			x, z := it.x+o[0], it.z+o[1]
			if x < 0 || z < 0 || x >= g.w || z >= g.d || seen[z*g.w+x] {
				continue
			}
			i := z*g.w + x
			seen[i] = true
			g.flood[i] = max(g.top[i], it.level)
			heap.Push(&h, floodItem{g.flood[i], z, x})
		}
	}
	return sea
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
	if !g.floodFromSea(bodies) {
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
	if !g.floodFromSea(bodies) {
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
		data, err = runtime.LoadWorld(*dir, labPath(layoutAssets))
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
