package world

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// The plan 5 final review's fix wave: a fall an edit closes, the transient
// ID never absorbing a named pool, a build over a lip, and the falls bound.

// pairWorld is the final review's probe B geometry: a liquidWorld whose y2..y4
// are stone over x 9..15, z 9..12, but for two pools:
//   - wb_b fills (10..11, 4, 10..11), with one lip (12,4,10) over wb_d's
//     (12,3,10);
//   - wb_d fills (12..13, 2..3, 10..11) and (14,2,10), capped: its only
//     upward cell is wb_b's lip.
func pairWorld(t *testing.T, dLevel int64) *State {
	t.Helper()
	cells := map[Cell]uint16{}
	for x := 9; x <= 15; x++ {
		for z := 9; z <= 12; z++ {
			for y := 2; y <= 4; y++ {
				cells[Cell{x, y, z}] = bt.Stone
			}
		}
	}
	for x := 10; x <= 11; x++ {
		for z := 10; z <= 11; z++ {
			cells[Cell{x, 4, z}] = bt.Water
		}
	}
	for _, c := range []Cell{{12, 2, 10}, {13, 2, 10}, {12, 2, 11}, {13, 2, 11}, {14, 2, 10}, {12, 3, 10}, {13, 3, 10}, {12, 3, 11}, {13, 3, 11}} {
		cells[c] = bt.Water
	}
	cells[Cell{12, 4, 10}] = air
	return liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_b", Cell{10, 4, 10}, nil, []int32{0, 0, 0, 0, 4}, 2375),
		pool("wb_d", Cell{12, 2, 10}, nil, []int32{0, 0, 5, 4}, dLevel),
	})
}

// requireMergesAfterBuild builds stone into wb_d at (14,2,10), which lifts it
// to or above wb_b's level and drops wb_b's fall, then requires the two to
// merge into wb_d within a few water steps, conserving litres (W5, I7, the
// final review's I1).
func requireMergesAfterBuild(t *testing.T, s *State) {
	t.Helper()
	if b := bodyOf(t, s, "wb_b"); len(b.Falls) != 1 {
		t.Fatalf("before the build: wb_b %s, want one fall into wb_d", jsonOf(t, b))
	}
	start := finiteLiters(s)
	_, w := s.editCell(Cell{14, 2, 10}, bt.Stone)
	if d := bodyOf(t, s, "wb_d"); d.LevelMm < bodyOf(t, s, "wb_b").LevelMm {
		t.Fatalf("the build left wb_d at %d mm, below wb_b", d.LevelMm)
	}
	if b := bodyOf(t, s, "wb_b"); len(b.Falls) != 0 {
		t.Fatalf("the build's water %s: wb_b keeps a fall into a body not lower", jsonOf(t, w))
	}
	requireRestores(t, s, "the build")
	for step := 1; step <= 5; step++ {
		stepToWater(t, s)
		if _, ok := s.liquids.index.slotOf("wb_b"); !ok {
			if got := s.volume.Water(); len(got) != 1 || got[0].ID != "wb_d" || finiteLiters(s) != start {
				t.Fatalf("step %d: bodies %s, litres %d, want wb_d alone holding %d", step, jsonOf(t, got), finiteLiters(s), start)
			}
			requireIndexMatchesABuild(t, s, "the merge")
			requireRestores(t, s, "the merge")
			return
		}
	}
	t.Fatalf("after 5 water steps the pair is still apart: %s", jsonOf(t, s.volume.Water()))
}

// TestBuildClosingAFallMerges (final review I1, probe B): wb_d stands capped
// at 2250 mm under wb_b, which rests at its spill level, 2375 mm, with a fall
// into wb_d. A build into wb_d lifts it to 2375 mm: editCell drops the fall,
// and the lip beside it goes back to the dirty set, so the next pass makes
// the connecting write that merges the pair.
func TestBuildClosingAFallMerges(t *testing.T) {
	s := pairWorld(t, 2250)
	for range 3 {
		stepToWater(t, s)
	}
	requireMergesAfterBuild(t, s)
}

// TestBuildClosingAnInputFedFallMerges (final review I1, probe B2): the same
// start state made by the engine. Input to wb_b for six steps raises wb_d
// above its cap; the world then rests with wb_b at its spill level and its
// fall listed, and a build lifts wb_d above wb_b.
func TestBuildClosingAnInputFedFallMerges(t *testing.T) {
	s := pairWorld(t, 1700)
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "input_b", Material: "water", Area: ColumnArea{X0: 10, Z0: 10, X1: 11, Z1: 11}, MmPerStep: 100}}); err != nil {
		t.Fatal(err)
	}
	for range 6 {
		stepToWater(t, s)
	}
	if err := s.SetLiquidInputs(nil); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		stepToWater(t, s)
	}
	noBlocksChanged(t, stepToWater(t, s))
	requireMergesAfterBuild(t, s)
}

// TestBuildOverALipDropsIt (final review Minor 1, probe A): shelfWorld at
// rest, with wb_lake falling through its one lip (15,4,10) into the sea. A
// build over the lip drops it: the build's water lists wb_lake with no fall,
// and the next step sends nothing to the sea.
func TestBuildOverALipDropsIt(t *testing.T) {
	s := shelfWorld(t)
	for range 30 {
		stepToWater(t, s)
	}
	if b := bodyOf(t, s, "wb_lake"); len(b.Falls) != 1 {
		t.Fatalf("at rest: wb_lake %s, want one fall into the sea", jsonOf(t, b))
	}
	_, w := s.editCell(Cell{15, 4, 10}, bt.Stone)
	if len(w.Bodies) != 1 || w.Bodies[0].ID != "wb_lake" || len(w.Bodies[0].Falls) != 0 {
		t.Fatalf("the build's water %s, want wb_lake with no fall", jsonOf(t, w))
	}
	if lips := s.liquids.index.lips(s.liquids.index.slotAt(Cell{14, 4, 10})); slices.Contains(lips, s.liquids.index.index(Cell{15, 4, 10})) {
		t.Fatalf("wb_lake keeps the built cell as a lip")
	}
	requireRestores(t, s, "the build")
	seaIn := s.LiquidLedger("water").SeaIn
	stepToWater(t, s)
	if got := s.LiquidLedger("water").SeaIn; got != seaIn {
		t.Fatalf("the step after the build sent %d L to the sea", got-seaIn)
	}
}

// TestMergeNeverRenamesANamedPool (final review I2, probe D): a wb_f body
// with the larger start-of-step volume merges with a named pool, which
// keeps its ID.
func TestMergeNeverRenamesANamedPool(t *testing.T) {
	s := basinWorld(t, basinPool{"wb_f000005", 4, 7, 1200}, basinPool{"wb_z", 9, 9, 1400})
	start := finiteLiters(s)
	clearCell(t, s, Cell{8, 2, 10})
	e := flowOf(t, s, stepToWater(t, s))
	if len(e.Water.Bodies) != 1 || e.Water.Bodies[0].ID != "wb_z" || !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_f000005"}) {
		t.Fatalf("water %s, want wb_z kept and wb_f000005 removed", jsonOf(t, e.Water))
	}
	requirePool(t, s, "wb_z", 300, 1200, map[int]int32{2: 6})
	if finiteLiters(s) != start {
		t.Fatalf("litres %d, want %d", finiteLiters(s), start)
	}
	requireIndexMatchesABuild(t, s, "the merge")
	requireRestores(t, s, "the merge")
}

// TestFormedIDIsWbFAndDigits (final review Minor 6): only wb_f followed by
// digits names a body the liquid step formed.
func TestFormedIDIsWbFAndDigits(t *testing.T) {
	for id, want := range map[contracts.WaterBodyID]bool{
		"wb_f000001": true, "wb_f000005": true, "wb_f1234567": true,
		"wb_falls": false, "wb_forest_pond": false, "wb_f": false, "wb_f00x1": false, "wb_lake": false,
	} {
		if got := formedID(id); got != want {
			t.Errorf("formedID(%q) = %v, want %v", id, got, want)
		}
	}
}

// TestAuthoredWbFallsIsNamed (final review Minor 6): an authored wb_falls
// merging with wb_g at an equal start volume survives by the smaller ID, as
// a named body does.
func TestAuthoredWbFallsIsNamed(t *testing.T) {
	s := basinWorld(t, basinPool{"wb_falls", 6, 7, 1200}, basinPool{"wb_g", 4, 4, 1400})
	clearCell(t, s, Cell{5, 2, 10})
	e := flowOf(t, s, stepToWater(t, s))
	if len(e.Water.Bodies) != 1 || e.Water.Bodies[0].ID != "wb_falls" || !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_g"}) {
		t.Fatalf("water %s, want wb_falls kept and wb_g removed", jsonOf(t, e.Water))
	}
	requireRestores(t, s, "the merge")
}

// combWorld is a liquidWorld with wb_up filling y5 at 2750 mm, below its
// spill level, in rows z even over x 0..30 joined by the column x 31, and
// wb_low filling y2 at 1250 mm. Each cell of y5 rows z odd over x 0..30 is a
// lip of wb_up over a shaft, air at y4 and y3, whose trace reaches wb_low:
// 496 lips beside 512 distinct cells of wb_up.
func combWorld(t testing.TB) *State {
	t.Helper()
	cells := map[Cell]uint16{}
	up := int32(0)
	for x := range 32 {
		for z := range 32 {
			cells[Cell{x, 2, z}] = bt.Water
			cells[Cell{x, 3, z}] = bt.Stone
			cells[Cell{x, 4, z}] = bt.Stone
			if z%2 == 0 || x == 31 {
				cells[Cell{x, 5, z}] = bt.Water
				up++
			} else {
				cells[Cell{x, 3, z}], cells[Cell{x, 4, z}] = air, air
			}
		}
	}
	return liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_low", Cell{0, 2, 0}, nil, []int32{0, 0, 1024}, 1250),
		pool("wb_up", Cell{0, 5, 0}, nil, []int32{0, 0, 0, 0, 0, up}, 2750),
	})
}

// TestFallsKeepTheSchemaBound (final review Minor 3): a body with 512
// distinct falls lists the first 256 in canonical order (the schema's
// falls.maxItems); every lip still counts, the ones beside no listed fall
// toward its first fall, as a lip beside no fall's at does (W3), and its
// checkpoint restores.
func TestFallsKeepTheSchemaBound(t *testing.T) {
	s := combWorld(t)
	x := s.liquids.index
	up := x.slotAt(Cell{0, 5, 0})
	var all []contracts.WaterFall
	for _, i := range x.lips(up) {
		c := x.cellAt(i)
		for _, f := range faces {
			if n := (Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}); x.slotAt(n) == up {
				all = append(all, contracts.WaterFall{At: posOf(n), To: "wb_low"})
			}
		}
	}
	slices.SortFunc(all, func(a, b contracts.WaterFall) int { return int(x.index(cellOf(a.At)) - x.index(cellOf(b.At))) })
	all = slices.Compact(all)
	if len(x.lips(up)) != 496 || len(all) != 512 {
		t.Fatalf("%d lips beside %d cells, want 496 beside 512", len(x.lips(up)), len(all))
	}
	want := all[:maxFalls]
	if got := s.fallsOf(up); !slices.Equal(got, want) {
		t.Fatalf("fallsOf lists %d falls, want the first %d in canonical order", len(got), len(want))
	}
	p := s.planSpill(up)
	unlisted, sum := int64(0), int64(0)
	for _, i := range x.lips(up) {
		if !slices.ContainsFunc(want, func(f contracts.WaterFall) bool { return touches(cellOf(f.At), x.cellAt(i)) }) {
			unlisted++
		}
	}
	for _, n := range p.lips {
		sum += n
	}
	if p.lipCells != 496 || sum != p.lipCells || unlisted == 0 || p.lips[0] < unlisted {
		t.Fatalf("plan: %d lips, %d counted toward falls, the first %d, %d beside no listed fall", p.lipCells, sum, p.lips[0], unlisted)
	}
	stepToWater(t, s)
	if b := bodyOf(t, s, "wb_up"); !slices.Equal(b.Falls, want) {
		t.Fatalf("after a step wb_up lists %d falls", len(b.Falls))
	}
	requireRestores(t, s, "512 falls")
}

// TestSpreadClosingAFallMerges (final review I1, the commit route): pairWorld
// in a wider stone block, with wb_d capped at 2350 mm under wb_b at its spill
// level, 2375 mm, falling into it. A dug cell beside wb_b takes its spread in
// the step's pass, which lowers wb_b to 2300 mm, below wb_d: the commit drops
// the fall, and its lip goes back to the dirty set, so the next pass merges
// the pair.
func TestSpreadClosingAFallMerges(t *testing.T) {
	cells := map[Cell]uint16{}
	for x := 8; x <= 16; x++ {
		for z := 8; z <= 13; z++ {
			for y := 2; y <= 4; y++ {
				cells[Cell{x, y, z}] = bt.Stone
			}
		}
	}
	for x := 10; x <= 11; x++ {
		for z := 10; z <= 11; z++ {
			cells[Cell{x, 4, z}] = bt.Water
		}
	}
	for _, c := range []Cell{{12, 2, 10}, {13, 2, 10}, {12, 2, 11}, {13, 2, 11}, {14, 2, 10}, {12, 3, 10}, {13, 3, 10}, {12, 3, 11}, {13, 3, 11}} {
		cells[c] = bt.Water
	}
	cells[Cell{12, 4, 10}] = air
	s := liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_b", Cell{10, 4, 10}, nil, []int32{0, 0, 0, 0, 4}, 2375),
		pool("wb_d", Cell{12, 2, 10}, nil, []int32{0, 0, 5, 4}, 2350),
	})
	for range 3 {
		stepToWater(t, s)
	}
	if b := bodyOf(t, s, "wb_b"); b.LevelMm != 2375 || len(b.Falls) != 1 {
		t.Fatalf("at rest: wb_b %s, want 2375 mm and one fall into wb_d", jsonOf(t, b))
	}
	start := finiteLiters(s)
	clearCell(t, s, Cell{10, 4, 12})
	stepToWater(t, s)
	if b, d := bodyOf(t, s, "wb_b"), bodyOf(t, s, "wb_d"); b.LevelMm >= d.LevelMm || len(b.Falls) != 0 {
		t.Fatalf("the spread step: wb_b %s, wb_d at %d mm", jsonOf(t, b), d.LevelMm)
	}
	requireRestores(t, s, "the spread")
	for step := 1; step <= 5; step++ {
		stepToWater(t, s)
		if got := s.volume.Water(); len(got) == 1 {
			if got[0].ID != "wb_d" || finiteLiters(s) != start {
				t.Fatalf("step %d: bodies %s, want wb_d holding %d L", step, jsonOf(t, got), start)
			}
			requireRestores(t, s, "the merge")
			return
		}
	}
	t.Fatalf("after 5 water steps the pair is still apart: %s", jsonOf(t, s.volume.Water()))
}

// closedThroughAMerge is pairWorld at rest, wb_b falling into wb_d through
// its lip (12,4,10), and a liquid step's tick that began with that fall
// recorded into wb_c, a body the step's pass merged into survivor; wb_d now
// stands at wb_b's level. It returns the tick and the lip's volume index.
func closedThroughAMerge(t *testing.T, survivor contracts.WaterBodyID) (*liquidTick, int32) {
	t.Helper()
	s := pairWorld(t, 2250)
	for range 3 {
		stepToWater(t, s)
	}
	b := bodyOf(t, s, "wb_b")
	if len(b.Falls) != 1 || b.Falls[0].To != "wb_d" {
		t.Fatalf("at rest: wb_b %s, want one fall into wb_d", jsonOf(t, b))
	}
	x := s.liquids.index
	tk := s.newLiquidTick(liquidLimits{}.orDefaults())
	tk.before = slices.Clone(tk.before) // this fixture rewrites the opening list
	for i := range tk.before {
		if tk.before[i].ID == "wb_b" {
			tk.before[i].Falls = []contracts.WaterFall{{At: b.Falls[0].At, To: "wb_c"}}
		}
	}
	tk.merged["wb_c"] = survivor
	d, _ := x.slotOf("wb_d")
	x.setBody(d, contracts.WaterBodyKindPool, 2375, x.litersOf(d))
	s.liquids.runs[0].dirty = nil
	return tk, x.index(Cell{12, 4, 10})
}

// TestCommitFollowsAFallsTargetThroughMerges (the final re-review's question
// 2): a fall listed as the step began whose target a merge of the same step
// absorbed is read at the survivor. wb_b's fall into wb_c, which the step
// merged into wb_d, closes when wb_d stands at wb_b's level, so the commit
// sends wb_b's lip beside it back to the dirty set (redirtyClosed), as it
// does for a fall into wb_d itself; and a target merged into wb_b itself
// closes nothing.
func TestCommitFollowsAFallsTargetThroughMerges(t *testing.T) {
	tk, lip := closedThroughAMerge(t, "wb_d")
	if tk.commit([]int{0}); !slices.Equal(tk.s.liquids.runs[0].dirty, []int32{lip}) {
		t.Fatalf("into wb_d: dirty %v, want wb_b's lip %d", tk.s.liquids.runs[0].dirty, lip)
	}
	tk, _ = closedThroughAMerge(t, "wb_b")
	if tk.commit([]int{0}); len(tk.s.liquids.runs[0].dirty) != 0 {
		t.Fatalf("into wb_b: dirty %v, want none", tk.s.liquids.runs[0].dirty)
	}
}

// TestSetWaterRefusesARepeatedBody (the Task 4 review's Minor 4): a body
// list that names one body twice and leaves another out has the index's
// length and names only bodies it holds, and setWater still refuses it, as
// it refuses one out of ID order; the list and the index are unchanged.
func TestSetWaterRefusesARepeatedBody(t *testing.T) {
	s := basinWorld(t, basinPool{"wb_c", 4, 5, 1200}, basinPool{"wb_d", 7, 10, 1200})
	list := s.volume.Water()
	requirePanics(t, "setWater lists wb_c after wb_c", func() { s.setWater([]contracts.WaterBody{list[0], list[0]}) })
	requirePanics(t, "setWater lists wb_c after wb_d", func() { s.setWater([]contracts.WaterBody{list[1], list[0]}) })
	if got := s.volume.Water(); jsonOf(t, got) != jsonOf(t, list) {
		t.Fatalf("the body list became %s", jsonOf(t, got))
	}
	requireIndexMatchesABuild(t, s, "the refused lists")
}
