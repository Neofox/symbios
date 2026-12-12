package world

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// The liquid core is not water (plan 5, L3, L4): a second liquid,
// test_slurry, with its own depth, head, cap and cadence, spreads, drains,
// pours, splits and merges by its own rules beside a water body it never
// joins, and wets nothing.

// slurryWorld's materials.
const (
	slurry     uint16 = 3
	slurryDirt uint16 = 4
)

// slurryWorld is a 32 × 16 × 32 volume at the origin with 0.5 m blocks and
// the materials air, bedrock, water, test_slurry and dirt: y0 bedrock, y1–y5
// dirt, air above, except
//   - wb_slurry (test_slurry): x 4–7, z 4–7 at y5, 16 cells, 1,000 L at
//     2750 mm, its spill level; its one fall {(5,5,7) → wb_low} runs over the
//     lip (5,5,8) and the open shaft (5, 3..4, 8);
//   - wb_low (test_slurry): x 4–7, z 8–11 at y2, 16 cells, 1,200 L at
//     1300 mm;
//   - wb_water (water): x 8–11, z 4–7 at y5, 16 cells, 1,000 L at 2750 mm,
//     face to face with wb_slurry along x = 7 | 8.
//
// Only the dirt beside wb_water is wet. ent_000001 stands at (2,6,2). The
// world is at rest.
func slurryWorld(t testing.TB) *State {
	t.Helper()
	island := bt.Rules(1, 1, 1).Materials
	materials := []contracts.BlockMaterial{island[bt.Air], island[bt.Bedrock], island[bt.Water], slurryMaterial(), island[bt.Dirt]}
	m, cat := liquidTestInputs(t, 32, 16, 32, materials)
	cells := map[Cell]uint16{{5, 3, 8}: air, {5, 4, 8}: air, {5, 5, 8}: air}
	for a := range 4 {
		for b := range 4 {
			cells[Cell{4 + a, 5, 4 + b}] = slurry
			cells[Cell{4 + a, 2, 8 + b}] = slurry
			cells[Cell{8 + a, 5, 4 + b}] = bt.Water
		}
	}
	fill := func(x, y, z int) uint16 {
		if m, ok := cells[Cell{x, y, z}]; ok {
			return m
		}
		switch {
		case y == 0:
			return bt.Bedrock
		case y <= 5:
			return slurryDirt
		}
		return air
	}
	low := pool("wb_low", Cell{4, 2, 8}, nil, []int32{0, 0, 16}, 1300)
	high := pool("wb_slurry", Cell{4, 5, 4}, nil, []int32{0, 0, 0, 0, 0, 16}, 2750)
	high.Falls = []contracts.WaterFall{{At: blockPos(5, 5, 7), To: "wb_low"}}
	water := pool("wb_water", Cell{8, 5, 4}, nil, []int32{0, 0, 0, 0, 0, 16}, 2750)
	if *low.VolumeLiters != 1200 || *high.VolumeLiters != 1000 || *water.VolumeLiters != 1000 {
		t.Fatalf("volumes %d, %d, %d", *low.VolumeLiters, *high.VolumeLiters, *water.VolumeLiters)
	}
	return liquidTestState(t, m, cat, fill, []contracts.WaterBody{low, high, water}, creatureAt("ent_000001", Cell{2, 6, 2}))
}

// slurryWatch follows a run of a world with water and test_slurry and
// checks, after every tick:
//   - in every flow event, each wet-only change is face-adjacent to a cell
//     the event makes water or takes from water: slurry wets nothing (the
//     Task 4 review's Minor 1);
//   - every body keeps the liquid it first had, and each liquid's pools hold
//     the litres they held at the start: no slurry body absorbs, or is
//     absorbed by, a water body (L2). Neither liquid has a sea, a spring or
//     an input here.
type slurryWatch struct {
	t      *testing.T
	liquid map[contracts.WaterBodyID]contracts.BlockMaterialSlug
	liters map[contracts.BlockMaterialSlug]int64
	flows  map[contracts.Tick]*contracts.BlocksChangedEvent
}

func watchSlurry(t *testing.T, s *State) *slurryWatch {
	t.Helper()
	w := &slurryWatch{t: t, liquid: map[contracts.WaterBodyID]contracts.BlockMaterialSlug{}, flows: map[contracts.Tick]*contracts.BlocksChangedEvent{}}
	w.liters = w.sums(s)
	return w
}

// sums is each liquid's pool litres, recording each body's liquid.
func (w *slurryWatch) sums(s *State) map[contracts.BlockMaterialSlug]int64 {
	w.t.Helper()
	out := map[contracts.BlockMaterialSlug]int64{}
	for _, b := range s.volume.Water() {
		slug := s.material(cellOf(b.Anchor)).Slug
		if was, ok := w.liquid[b.ID]; ok && was != slug {
			w.t.Fatalf("tick %d: %s was %s and is %s", s.Tick, b.ID, was, slug)
		}
		w.liquid[b.ID] = slug
		out[slug] += *b.VolumeLiters
	}
	return out
}

// step steps s one tick and checks it.
func (w *slurryWatch) step(s *State) StepOutput {
	w.t.Helper()
	out := stepLiquids(w.t, s)
	w.check(s, out.Events)
	return out
}

// watchedLiquids is LiquidSystem with each step's drafts checked by w, for the
// helpers that step [l, ActionSystem] themselves (buildCell, digCell): the
// checks then run after the liquid step, before the action system's (T7 M3).
type watchedLiquids struct {
	LiquidSystem
	w *slurryWatch
}

func (l watchedLiquids) Step(s *State, out *StepOutput) {
	n := len(out.Events)
	l.LiquidSystem.Step(s, out)
	l.w.check(s, out.Events[n:])
}

// check checks one tick's drafts and the litres after them.
func (w *slurryWatch) check(s *State, events []EventDraft) {
	w.t.Helper()
	for _, d := range events {
		e := d.Payload.BlocksChangedEvent
		if e == nil || e.Cause != contracts.BlockChangeCauseFlow {
			continue
		}
		w.flows[s.Tick] = e
		for _, ch := range e.Changes {
			if ch.From != ch.To {
				continue
			}
			beside := false
			for _, o := range e.Changes {
				if (o.To == "water" || o.From == "water") && o.From != o.To && touches(cellOf(o.B), cellOf(ch.B)) {
					beside = true
				}
			}
			if !beside {
				w.t.Fatalf("tick %d: the wet flip %+v touches no water cell the event writes", s.Tick, ch)
			}
		}
	}
	for slug, n := range w.sums(s) {
		if n != w.liters[slug] {
			w.t.Fatalf("tick %d: the %s pools hold %d L, %d at the start", s.Tick, slug, n, w.liters[slug])
		}
	}
}

// run steps s to tick end.
func (w *slurryWatch) run(s *State, end contracts.Tick) {
	w.t.Helper()
	for s.Tick < end {
		w.step(s)
	}
}

// flowTicks is the ticks with a flow event.
func (w *slurryWatch) flowTicks() []contracts.Tick {
	var out []contracts.Tick
	for tick := range w.flows {
		out = append(out, tick)
	}
	slices.Sort(out)
	return out
}

// waitingIn is cell c's waiting reason in liquid k's run, or "".
func waitingIn(s *State, k int, c Cell) waitReason {
	i := int64(s.liquids.index.index(c))
	for _, w := range s.liquids.runs[k].waiting {
		if w.Cell == i {
			return w.Reason
		}
	}
	return ""
}

// TestLiquidCoreIsNotWater (L4): test_slurry {minDepthMm 250, spillHeadMm
// 250, lipLitersPerTick 50, stepTicks 10, wets false} beside water.
func TestLiquidCoreIsNotWater(t *testing.T) {
	t.Run("rest", func(t *testing.T) {
		s := slurryWorld(t)
		w := watchSlurry(t, s)
		w.run(s, 100)
		if ticks := w.flowTicks(); len(ticks) != 0 {
			t.Fatalf("flow events on ticks %v", ticks)
		}
	})
	t.Run("liquids_touch", func(t *testing.T) {
		s := slurryWorld(t)
		w := watchSlurry(t, s)
		clearCell(t, s, Cell{7, 5, 3})
		clearCell(t, s, Cell{8, 5, 3})
		w.run(s, 5)
		e := w.flows[5]
		if e == nil || len(e.Changes) < 2 || e.Changes[0].B != blockPos(8, 5, 3) || e.Changes[1].B != blockPos(7, 5, 3) || e.Changes[1].To != "water" {
			t.Fatalf("tick 5: %s", jsonOf(t, e))
		}
		requirePool(t, s, "wb_water", 1000, 2722, map[int]int32{5: 18})
		if len(s.liquids.runs[1].dirty) == 0 {
			t.Fatal("water's step left slurry's dirty set empty (I30)")
		}
		w.run(s, 10)
		if w.flows[10] != nil || len(s.liquids.runs[1].dirty) != 0 {
			t.Fatalf("tick 10: %s, slurry dirty %v", jsonOf(t, w.flows[10]), s.liquids.runs[1].dirty)
		}
		w.run(s, 100)
		requirePool(t, s, "wb_water", 1000, 2722, map[int]int32{5: 18})
		requirePool(t, s, "wb_slurry", 1000, 2750, map[int]int32{5: 16})
		requirePool(t, s, "wb_low", 1200, 1300, map[int]int32{2: 16})
		requireRestores(t, s, "the liquids touch")
	})
	t.Run("cap_and_cadence", func(t *testing.T) {
		s := slurryWorld(t)
		addLiters(t, s, "wb_slurry", 700)
		w := watchSlurry(t, s)
		w.run(s, 30)
		if ticks := w.flowTicks(); len(ticks) != 2 || ticks[0] != 10 || ticks[1] != 20 {
			t.Fatalf("flow events on ticks %v", ticks)
		}
		for _, tick := range []contracts.Tick{10, 20} {
			var ids []contracts.WaterBodyID
			for _, b := range w.flows[tick].Water.Bodies {
				ids = append(ids, b.ID)
			}
			if !slices.Equal(ids, []contracts.WaterBodyID{"wb_low", "wb_slurry"}) {
				t.Fatalf("tick %d lists %v, want wb_low and wb_slurry", tick, ids)
			}
		}
		for tick, want := range map[contracts.Tick][2]int64{10: {1200, 1700}, 20: {1000, 1900}} {
			for _, b := range w.flows[tick].Water.Bodies {
				if b.ID == "wb_water" {
					t.Fatalf("tick %d lists wb_water", tick)
				}
				if got := *b.VolumeLiters; (b.ID == "wb_slurry" && got != want[0]) || (b.ID == "wb_low" && got != want[1]) {
					t.Fatalf("tick %d: %s holds %d L, want %v", tick, b.ID, got, want)
				}
			}
		}
		requirePool(t, s, "wb_slurry", 1000, 2750, map[int]int32{5: 16})
		requirePool(t, s, "wb_low", 1900, 1475, map[int]int32{2: 16})
	})
	t.Run("spread_stops_at_its_depth", func(t *testing.T) {
		s := slurryWorld(t)
		w := watchSlurry(t, s)
		cleared := []Cell{{8, 2, 9}, {9, 2, 9}, {10, 2, 9}, {11, 2, 9}}
		for _, c := range cleared {
			clearCell(t, s, c)
		}
		w.run(s, 5)
		x := s.liquids.index
		for _, c := range cleared {
			if _, found := slices.BinarySearch(s.liquids.runs[1].dirty, x.index(c)); !found || w.flows[5] != nil {
				t.Fatalf("after tick 5 slurry's dirty set lacks %v (I30)", c)
			}
		}
		w.run(s, 10)
		if e := w.flows[10]; e == nil || len(e.Changes) != 3 {
			t.Fatalf("tick 10: %s", jsonOf(t, e))
		}
		requirePool(t, s, "wb_low", 1200, 1253, map[int]int32{2: 19})
		if s.volume.At(11, 2, 9) != air || waitingIn(s, 1, Cell{11, 2, 9}) != reasonDepth {
			t.Fatalf("(11,2,9) holds %d, waiting %q", s.volume.At(11, 2, 9), waitingIn(s, 1, Cell{11, 2, 9}))
		}
		w.run(s, 50)
		requirePool(t, s, "wb_low", 1200, 1253, map[int]int32{2: 19})
		requireRestores(t, s, "the slurry depth waiter")
	})
	t.Run("drain", func(t *testing.T) {
		s := slurryWorld(t)
		w := watchSlurry(t, s)
		// The write beside dirt flips no wet bit: slurry wets nothing.
		if ch := s.applyCells([]cellWrite{{C: Cell{5, 3, 10}, M: slurry, Body: mustSlot(t, s, "wb_low")}}); len(ch) != 1 {
			t.Fatalf("changes %s", jsonOf(t, ch))
		}
		requirePool(t, s, "wb_low", 1200, 1300, map[int]int32{2: 16, 3: 1})
		requireRestores(t, s, "a slurry cell above its level")
		w.run(s, 5)
		if s.volume.At(5, 3, 10) != slurry {
			t.Fatal("water's step drained slurry")
		}
		w.run(s, 10)
		if e := w.flows[10]; e == nil || len(e.Changes) != 1 || e.Changes[0] != (contracts.BlockCellChange{B: blockPos(5, 3, 10), From: "test_slurry", To: "air"}) {
			t.Fatalf("tick 10: %s", jsonOf(t, e))
		}
		requirePool(t, s, "wb_low", 1200, 1300, map[int]int32{2: 16})
	})
	t.Run("split_and_merge", func(t *testing.T) {
		s := damWorld(t, "slurry")
		w := watchSlurry(t, s)
		watched := watchedLiquids{w: w}
		e := blocksChangedIn(t, buildCell(t, s, watched, "ent_000001", damCell, "block.stone"), contracts.BlockChangeCauseBuild) // damBuild, watched
		if len(e.Water.Bodies) != 1 || len(e.Water.Bodies[0].Pending) != 2 {
			t.Fatalf("the dam: water %s", jsonOf(t, e.Water))
		}
		built := s.Tick
		for len(w.flows) == 0 {
			if s.Tick > built+30 {
				t.Fatal("the slurry never split")
			}
			w.step(s)
		}
		var split contracts.Tick
		for tick := range w.flows {
			split = tick
		}
		if split%10 != 0 || split <= built+10 || split > built+20 {
			t.Fatalf("the split published on tick %d, the dam built on %d", split, built)
		}
		if b := w.flows[split].Water.Bodies; len(b) != 2 || b[0].ID != "wb_f000001" || *b[0].VolumeLiters != damEastL || *b[1].VolumeLiters != damWestL {
			t.Fatalf("the split: %s", jsonOf(t, w.flows[split].Water))
		}
		// ent_000001 digs the dam; the next slurry step fills the dug cell
		// and wb_pool, the larger at the step's start, absorbs wb_f000001.
		digCell(t, s, watched, "ent_000001", damCell)
		dug := s.Tick
		for s.Tick%10 != 0 || s.Tick == dug {
			w.step(s)
		}
		f := w.flows[s.Tick]
		if f == nil || len(f.Changes) == 0 || f.Changes[0].B != posOf(damCell) || f.Changes[0].To != "test_slurry" || f.Changes[0].Body == nil ||
			*f.Changes[0].Body != "wb_pool" || len(f.Water.Removed) != 1 || f.Water.Removed[0] != "wb_f000001" {
			t.Fatalf("tick %d: %s", s.Tick, jsonOf(t, f))
		}
		if b := bodyOf(t, s, "wb_pool"); *b.VolumeLiters != damTotal || len(s.volume.Water()) != 1 {
			t.Fatalf("wb_pool %s", jsonOf(t, b))
		}
		requireIndexMatchesABuild(t, s, "the merge")
		requireRestores(t, s, "the merge")
	})
}

// TestLiquidCoreHasNoWaterValues (L3): the non-test liquid*.go files hold no
// string literal naming water and none of water's 125, 375 or 625. The wb_f
// ID format is generic.
func TestLiquidCoreHasNoWaterValues(t *testing.T) {
	files, err := filepath.Glob("liquid*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok {
				return true
			}
			switch lit.Kind {
			case token.STRING:
				if v, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(strings.ToLower(v), "water") {
					t.Errorf("%s: string literal %s names water", name, lit.Value)
				}
			case token.INT:
				if v, err := strconv.ParseInt(strings.ReplaceAll(lit.Value, "_", ""), 0, 64); err == nil && (v == 125 || v == 375 || v == 625) {
					t.Errorf("%s: integer literal %s is a water value", name, lit.Value)
				}
			}
			return true
		})
	}
	if checked < 7 {
		t.Fatalf("checked %d files", checked)
	}
}
