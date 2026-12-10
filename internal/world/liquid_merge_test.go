package world

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// Merges of the dirty-cell rule (plan 5, W5, Task 6, the Task 10 ruling): the
// survivor, a pour joining a named pool, the volume's edge as a wall and
// the sea's face contact, two merges from one write. basinWorld and
// basinCells build the small walled worlds the liquid tests share.

// basinPool is a pool of basinWorld: cells x0..x1 at (·, 2, 10), at level.
type basinPool struct {
	id     contracts.WaterBodyID
	x0, x1 int
	level  int64
}

// basinWorld is a liquidWorld whose layer y2 is stone but for the pools'
// cells, so each pool is walled and the air above it lies above its level.
func basinWorld(t *testing.T, pools ...basinPool) *State {
	t.Helper()
	set := map[Cell]uint16{}
	var bodies []contracts.WaterBody
	for _, p := range pools {
		for x := p.x0; x <= p.x1; x++ {
			set[Cell{x, 2, 10}] = bt.Water
		}
		bodies = append(bodies, pool(p.id, Cell{p.x0, 2, 10}, nil, []int32{0, 0, int32(p.x1 - p.x0 + 1)}, p.level))
	}
	slices.SortFunc(bodies, func(a, b contracts.WaterBody) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return liquidWorld(t, basinCells(set), bodies)
}

// TestMergeSurvivor (W5, M14, review focus 5): a dug cell joins two pools.
// The claimant (higher level, then smaller ID) spreads into it and the new
// cell merges the two: the larger start-of-step volume survives; at equal
// volume an ID without the wb_f prefix, then the smaller ID. The survivor
// holds the sum at LevelOf over the union, the event names it on the new
// cell (Task 10 ruling) and removes the other.
func TestMergeSurvivor(t *testing.T) {
	cases := []struct {
		name        string
		pools       []basinPool
		dig         Cell
		survivor    contracts.WaterBodyID
		gone        contracts.WaterBodyID
		liters      int64
		level       int64
		cells       int32
		claimantWas contracts.WaterBodyID
	}{
		{"the same level, the larger volume", []basinPool{{"wb_c", 4, 5, 1200}, {"wb_d", 7, 10, 1200}}, Cell{6, 2, 10}, "wb_d", "wb_c", 300, 1171, 7, "wb_c"},
		{"the larger volume, not the claimant", []basinPool{{"wb_a", 4, 4, 1400}, {"wb_b", 6, 9, 1200}}, Cell{5, 2, 10}, "wb_b", "wb_a", 300, 1200, 6, "wb_a"},
		{"equal volumes, no wb_f prefix", []basinPool{{"wb_f000005", 4, 4, 1400}, {"wb_z", 6, 7, 1200}}, Cell{5, 2, 10}, "wb_z", "wb_f000005", 200, 1200, 4, "wb_f000005"},
		{"equal volumes, the same level, a named pool over wb_f", []basinPool{{"wb_f000005", 4, 5, 1200}, {"wb_z", 7, 8, 1200}}, Cell{6, 2, 10}, "wb_z", "wb_f000005", 200, 1160, 5, "wb_f000005"},
		{"equal volumes, the smaller ID", []basinPool{{"wb_m", 6, 7, 1200}, {"wb_n", 4, 4, 1400}}, Cell{5, 2, 10}, "wb_m", "wb_n", 200, 1200, 4, "wb_n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := basinWorld(t, c.pools...)
			if f := s.classify(c.dig, waterSpec(t, s)); f.Kind != notFrontier {
				t.Fatalf("the wall %v classifies %+v", c.dig, f)
			}
			start := finiteLiters(s)
			clearCell(t, s, c.dig)
			if f := s.classify(c.dig, waterSpec(t, s)); f.Kind != spreads || s.liquids.index.idOf(f.Body) != c.claimantWas {
				t.Fatalf("the dug cell classifies %+v", f)
			}
			e := flowOf(t, s, stepToWater(t, s))
			if e.Changes[0].B != posOf(c.dig) || e.Changes[0].Body == nil || *e.Changes[0].Body != c.survivor {
				t.Fatalf("first change %s, want the dug cell in %s", jsonOf(t, e.Changes[0]), c.survivor)
			}
			if len(e.Water.Bodies) != 1 || e.Water.Bodies[0].ID != c.survivor || !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{c.gone}) {
				t.Fatalf("water %s", jsonOf(t, e.Water))
			}
			requirePool(t, s, c.survivor, c.liters, c.level, map[int]int32{2: c.cells})
			if got := blocks.LevelOf(0, []int32{0, 0, c.cells}, c.liters); got != c.level {
				t.Fatalf("LevelOf over the union gives %d", got)
			}
			if len(s.volume.Water()) != 1 || finiteLiters(s) != start {
				t.Fatalf("body list %s", jsonOf(t, s.volume.Water()))
			}
			requireIndexMatchesABuild(t, s, "the merge")
			requireRestores(t, s, "the merge")
			noBlocksChanged(t, stepToWater(t, s))
		})
	}
}

// pourWorld is a liquidWorld where a pour forms a wb_f body beside a small
// named pool, within one step:
//   - wb_s is the one cell (10,4,10) on stone at 2500 mm (125 L), walled at
//     y4; the stone (11,4,10) east of it is the cell a test digs;
//   - under that cell, (11,3,10) and (11,2,10) are air over the stone of y1;
//   - wb_t is the one cell (12,2,10) at 1040 mm (10 L), beside (11,2,10).
func pourWorld(t *testing.T) *State {
	t.Helper()
	cells := map[Cell]uint16{{10, 4, 10}: bt.Water, {12, 2, 10}: bt.Water}
	for _, c := range []Cell{
		{10, 3, 10}, {9, 4, 10}, {10, 4, 9}, {10, 4, 11}, {11, 4, 10}, {11, 4, 9}, {11, 4, 11},
		{11, 3, 9}, {11, 3, 11}, {12, 3, 10},
		{10, 2, 10}, {11, 2, 9}, {11, 2, 11}, {12, 2, 9}, {12, 2, 11}, {13, 2, 10},
	} {
		cells[c] = bt.Stone
	}
	return liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_s", Cell{10, 4, 10}, nil, []int32{0, 0, 0, 0, 1}, 2500),
		pool("wb_t", Cell{12, 2, 10}, nil, []int32{0, 0, 1}, 1040),
	})
}

// TestPourMergesIntoTheNamedPool (W5 "formed in the same step", I8, the Task
// 10 ruling): the dug (11,4,10) is a lip of wb_s over solid. It pours its
// share, 125 − 94 = 31 L, into wb_f000001 at (11,2,10), which touches wb_t
// and merges into it in the same step: wb_t's start-of-step volume, 10 L,
// beats wb_f000001's 0 although wb_f000001 then holds 31 L. The poured cell
// is named wb_t in the event, and wb_f000001 appears in neither list.
func TestPourMergesIntoTheNamedPool(t *testing.T) {
	s := pourWorld(t)
	start := finiteLiters(s)
	clearCell(t, s, Cell{11, 4, 10})
	e := flowOf(t, s, stepToWater(t, s))
	if e.Changes[0].B != blockPos(11, 2, 10) || e.Changes[0].To != "water" || e.Changes[0].Body == nil || *e.Changes[0].Body != "wb_t" {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	for _, b := range e.Water.Bodies {
		if strings.HasPrefix(string(b.ID), "wb_f") {
			t.Fatalf("water %s", jsonOf(t, e.Water))
		}
	}
	if len(e.Water.Removed) != 0 || s.liquids.nextBody != 2 {
		t.Fatalf("water %s, next body %d", jsonOf(t, e.Water), s.liquids.nextBody)
	}
	requirePool(t, s, "wb_t", 41, 1082, map[int]int32{2: 2})
	requirePool(t, s, "wb_s", 94, 2376, map[int]int32{4: 1})
	if f := bodyOf(t, s, "wb_s").Falls; !slices.Equal(f, []contracts.WaterFall{{At: blockPos(10, 4, 10), To: "wb_t"}}) {
		t.Fatalf("wb_s falls %v", f)
	}
	if finiteLiters(s) != start {
		t.Fatalf("the pools hold %d L, %d at the start", finiteLiters(s), start)
	}
	requireIndexMatchesABuild(t, s, "the pour and merge")
	requireRestores(t, s, "the pour and merge")
}

// basinCells is basinWorld's stone layer y2 with the given cells set.
func basinCells(set map[Cell]uint16) map[Cell]uint16 {
	cells := map[Cell]uint16{}
	for x := range 32 {
		for z := range 32 {
			cells[Cell{x, 2, z}] = bt.Stone
		}
	}
	maps.Copy(cells, set)
	return cells
}

// TestEdgeIsAWall (I13, the Task 7 ruling): the volume's edge is a
// permanent wall for every liquid. wb_e spreads into a dug cell on the edge
// (x = 0) that touches no sea cell, and the cell stays wb_e's: 2 cells at
// 1200 mm, 100 L, the sea and the ledger untouched, and the world restores.
// A finite body joins the sea only by face contact
// (TestFiniteBodyJoinsTheSeaByFaceContact).
func TestEdgeIsAWall(t *testing.T) {
	sea := map[Cell]uint16{{1, 2, 20}: bt.Water}
	for _, c := range []Cell{{0, 2, 10}, {1, 2, 10}, {0, 2, 11}, {1, 2, 11}} {
		sea[c] = bt.Water
	}
	s := liquidWorld(t, basinCells(sea), []contracts.WaterBody{
		pool("wb_e", Cell{1, 2, 20}, nil, []int32{0, 0, 1}, 1400),
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: posOf(Cell{0, 2, 10}), LevelMm: 1375, Falls: []contracts.WaterFall{}},
	})
	seaBefore := bodyOf(t, s, "wb_sea")
	clearCell(t, s, Cell{0, 2, 20})
	e := flowOf(t, s, stepToWater(t, s))
	if ch := e.Changes[0]; ch.B != blockPos(0, 2, 20) || ch.To != "water" || ch.Body == nil || *ch.Body != "wb_e" {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	if len(e.Water.Removed) != 0 || jsonOf(t, bodyOf(t, s, "wb_sea")) != jsonOf(t, seaBefore) {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	requirePool(t, s, "wb_e", 100, 1200, map[int]int32{2: 2})
	if l := s.LiquidLedger("water"); l != (liquidLedger{}) {
		t.Fatalf("ledger %+v", l)
	}
	requireRestores(t, s, "the edge spread")
	requireIndexMatchesABuild(t, s, "the edge spread")
	noBlocksChanged(t, stepToWater(t, s))
}

// TestFiniteBodyJoinsTheSeaByFaceContact (W5, I12, I13): a dug cell between
// wb_e (1400 mm) and the sea (1375 mm) is wb_e's to spread into, and the
// new cell's face contact merges wb_e into the sea, which always survives:
// wb_e is removed, its 100 L counted in seaIn, both its cells become the
// sea's, and the event names the sea on the written cell.
func TestFiniteBodyJoinsTheSeaByFaceContact(t *testing.T) {
	sea := map[Cell]uint16{{3, 2, 10}: bt.Water}
	for _, c := range []Cell{{0, 2, 10}, {1, 2, 10}, {0, 2, 11}, {1, 2, 11}} {
		sea[c] = bt.Water
	}
	s := liquidWorld(t, basinCells(sea), []contracts.WaterBody{
		pool("wb_e", Cell{3, 2, 10}, nil, []int32{0, 0, 1}, 1400),
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: posOf(Cell{0, 2, 10}), LevelMm: 1375, Falls: []contracts.WaterFall{}},
	})
	start := finiteLiters(s)
	clearCell(t, s, Cell{2, 2, 10})
	e := flowOf(t, s, stepToWater(t, s))
	if ch := e.Changes[0]; ch.B != blockPos(2, 2, 10) || ch.To != "water" || ch.Body == nil || *ch.Body != "wb_sea" {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	if len(e.Water.Bodies) != 0 || !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_e"}) {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	if l := s.LiquidLedger("water"); l != (liquidLedger{SeaIn: 100}) || finiteLiters(s) != 0 {
		t.Fatalf("ledger %+v, finite %d L", l, finiteLiters(s))
	}
	requireLedger(t, s, start)
	sea0 := mustSlot(t, s, "wb_sea")
	if s.liquids.index.slotAt(Cell{3, 2, 10}) != sea0 {
		t.Fatal("wb_e's cell is not the sea's")
	}
	requireIndexMatchesABuild(t, s, "the sea merge")
	requireRestores(t, s, "the sea merge")
}

// TestTwoMergesFromOneFill (W5, the Task 10 ruling): wb_a spreads into the
// dug (4,2,9), then the dug (5,2,10) touches wb_a, wb_b and wb_c. Its
// claimant wb_c (1400 mm) spreads into it, and the one write merges wb_c
// into wb_a (equal starts, the smaller ID: wb_a survives) and then wb_a
// into wb_b (250 L against 200). Both written cells name wb_b, the final
// owner, which holds the 450 L over 9 cells at 1200 mm.
func TestTwoMergesFromOneFill(t *testing.T) {
	set := map[Cell]uint16{{4, 2, 10}: bt.Water, {5, 2, 11}: bt.Water}
	for x := 6; x <= 10; x++ {
		set[Cell{x, 2, 10}] = bt.Water
	}
	s := liquidWorld(t, basinCells(set), []contracts.WaterBody{
		pool("wb_a", Cell{4, 2, 10}, nil, []int32{0, 0, 1}, 1400),
		pool("wb_b", Cell{6, 2, 10}, nil, []int32{0, 0, 5}, 1200),
		pool("wb_c", Cell{5, 2, 11}, nil, []int32{0, 0, 1}, 1400),
	})
	start := finiteLiters(s)
	clearCell(t, s, Cell{4, 2, 9})
	clearCell(t, s, Cell{5, 2, 10})
	e := flowOf(t, s, stepToWater(t, s))
	for k, c := range []Cell{{4, 2, 9}, {5, 2, 10}} {
		if ch := e.Changes[k]; ch.B != posOf(c) || ch.To != "water" || ch.Body == nil || *ch.Body != "wb_b" {
			t.Fatalf("change %d: %s", k, jsonOf(t, e.Changes))
		}
	}
	if len(e.Water.Bodies) != 1 || e.Water.Bodies[0].ID != "wb_b" || !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_a", "wb_c"}) {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	requirePool(t, s, "wb_b", 450, 1200, map[int]int32{2: 9})
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the merges")
	requireRestores(t, s, "the merges")
}
