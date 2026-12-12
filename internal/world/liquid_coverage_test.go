package world

import (
	"maps"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// The refactor step's Part C: coverage the plan 5 task reviews deferred to it
// (final-review-go.md, "Deferred-minor triage"). Each test names its row.

// raisedPool is liquidWorld with a stone bench at y2..5 for x 8..11 on row z
// 10 and wb_r's two cells (10,6,10) and (11,6,10) on it at 3400 mm. Beside
// the pool, (9,6,10) lies over the bench and (12,6,10) over air.
func raisedPool(t *testing.T) *State {
	t.Helper()
	return liquidWorld(t, raisedCells(nil), []contracts.WaterBody{pool("wb_r", Cell{10, 6, 10}, nil, []int32{0, 0, 0, 0, 0, 0, 2}, 3400)})
}

// TestCreatureUpperCellsWait (T3 M1): a creature occupies its feet cell and
// the 3 above it, so a frontier cell 1 or 3 cells over its feet waits and one
// 4 over does not; and a lip cell a creature stands in is no lip.
func TestCreatureUpperCellsWait(t *testing.T) {
	s := raisedPool(t)
	spec := waterSpec(t, s)
	x := s.liquids.index
	r, _ := x.slotOf("wb_r")
	c := Cell{9, 6, 10}
	if got := s.classify(c, spec); got != (frontier{Kind: spreads, Body: r}) {
		t.Fatalf("no creature: %+v", got)
	}
	for _, tc := range []struct {
		feet int
		want frontierKind
	}{{6, waitCreature}, {5, waitCreature}, {3, waitCreature}, {2, spreads}} {
		s.liquids.feet = []Cell{{9, tc.feet, 10}}
		if got := s.classify(c, spec); got.Kind != tc.want || got.Body != r {
			t.Fatalf("feet at y%d under (9,6,10): %+v, want %v", tc.feet, got, tc.want)
		}
	}
	s.liquids.feet = nil

	l := Cell{12, 6, 10}
	if got := s.classify(l, spec); got.Kind != lip {
		t.Fatalf("(12,6,10) over air: %+v, want a lip", got)
	}
	if !slices.Contains(x.lips(r), x.index(l)) {
		t.Fatalf("wb_r's start lips %v miss (12,6,10)", x.lips(r))
	}
	s.liquids.feet = []Cell{{12, 3, 10}} // its body reaches y6
	if got := s.classify(l, spec); got.Kind != waitCreature {
		t.Fatalf("a creature in the lip cell: %+v, want it to wait", got)
	}
	s.deriveLips([]int32{x.index(l)})
	s.liquids.feet = nil
	if slices.Contains(x.lips(r), x.index(l)) {
		t.Fatalf("a lip was derived in the creature's cell: %v", x.lips(r))
	}
}

// TestFloorAndFixedLevelSpread (T3 M2): the volume's floor is solid below.
//   - A frontier cell at y0 is no lip: it spreads.
//   - A lip whose column is air down to y0 lands at y0, on no body.
//   - A spring keeps its level (W4): beside a one-cell spring at 200 mm deep,
//     the new cell spreads, where a pool's 50 L would fall to 100 mm, under
//     the 125 mm minimum depth, and wait.
func TestFloorAndFixedLevelSpread(t *testing.T) {
	t.Run("floor", func(t *testing.T) {
		low := map[Cell]uint16{{10, 0, 20}: bt.Water, {11, 0, 20}: bt.Water, {9, 0, 20}: bt.Air}
		for x := 8; x <= 12; x++ {
			low[Cell{x, 1, 20}] = bt.Air
		}
		low[Cell{12, 1, 10}], low[Cell{12, 0, 10}] = bt.Air, bt.Air
		s := liquidWorld(t, raisedCells(low), []contracts.WaterBody{
			pool("wb_f", Cell{10, 0, 20}, nil, []int32{2}, 400),
			pool("wb_r", Cell{10, 6, 10}, nil, []int32{0, 0, 0, 0, 0, 0, 2}, 3400),
		})
		spec := waterSpec(t, s)
		f, _ := s.liquids.index.slotOf("wb_f")
		r, _ := s.liquids.index.slotOf("wb_r")
		if got := s.classify(Cell{9, 0, 20}, spec); got != (frontier{Kind: spreads, Body: f}) {
			t.Fatalf("a frontier cell at y0: %+v, want it to spread", got)
		}
		want := frontier{Kind: lip, Body: r, Landing: Cell{12, 0, 10}}
		if got := s.classify(Cell{12, 6, 10}, spec); got != want {
			t.Fatalf("a lip over air to the floor: %+v, want %+v", got, want)
		}
	})
	t.Run("spring", func(t *testing.T) {
		inflow := int64(40)
		spring := contracts.WaterBody{ID: "wb_spring", Kind: contracts.WaterBodyKindSpring, Anchor: posOf(Cell{10, 2, 10}), LevelMm: 1200,
			InflowLitersPerTick: &inflow, Falls: []contracts.WaterFall{}}
		cells := map[Cell]uint16{{10, 2, 10}: bt.Water}
		for _, tc := range []struct {
			body contracts.WaterBody
			want frontierKind
		}{{spring, spreads}, {pool("wb_q", Cell{10, 2, 10}, nil, []int32{0, 0, 1}, 1200), waitDepth}} {
			s := liquidWorld(t, cells, []contracts.WaterBody{tc.body})
			b, _ := s.liquids.index.slotOf(tc.body.ID)
			if got := s.classify(Cell{11, 2, 10}, waterSpec(t, s)); got != (frontier{Kind: tc.want, Body: b}) {
				t.Fatalf("beside %s: %+v, want %v", tc.body.ID, got, tc.want)
			}
		}
	})
}

// raisedCells is raisedPool's cells, with extra over them.
func raisedCells(extra map[Cell]uint16) map[Cell]uint16 {
	cells := map[Cell]uint16{{10, 6, 10}: bt.Water, {11, 6, 10}: bt.Water}
	for x := 8; x <= 11; x++ {
		for y := 2; y <= 5; y++ {
			cells[Cell{x, y, 10}] = bt.Stone
		}
	}
	maps.Copy(cells, extra)
	return cells
}

// edgePool is liquidWorld with wb_e's two cells (1,2,0) and (2,2,0) at
// 1200 mm, on the volume's z = 0 edge, anchored at (2,2,0).
func edgePool(t *testing.T) *State {
	t.Helper()
	return liquidWorld(t, map[Cell]uint16{{1, 2, 0}: bt.Water, {2, 2, 0}: bt.Water},
		[]contracts.WaterBody{pool("wb_e", Cell{2, 2, 0}, nil, []int32{0, 0, 2}, 1200)})
}

// TestApplyCellsEdgeCases (T4 M5) pins what applyCells does with a write
// outside the volume, a write of the material a cell holds, a cell written
// twice in one batch and a write on the volume's edge.
func TestApplyCellsEdgeCases(t *testing.T) {
	t.Run("outside and same material change nothing", func(t *testing.T) {
		s := edgePool(t)
		before, pages := hash(t, s), &s.index[0]
		dirty := slices.Clone(s.liquids.runs[0].dirty)
		got := s.applyCells([]cellWrite{
			{C: Cell{-1, 2, 0}, M: bt.Dirt}, {C: Cell{32, 2, 5}, M: bt.Dirt}, {C: Cell{5, 32, 5}, M: bt.Dirt},
			{C: Cell{5, 1, 5}, M: bt.Stone}, {C: Cell{5, 5, 5}, M: air},
			{C: Cell{1, 2, 0}, M: bt.Water, Body: mustSlot(t, s, "wb_e")},
		})
		if len(got) != 0 {
			t.Fatalf("changes %v, want none", got)
		}
		if hash(t, s) != before || &s.index[0] != pages || !slices.Equal(s.liquids.runs[0].dirty, dirty) || s.indexUpdates != 0 {
			t.Fatal("a batch with no change touched the state, its pages or its dirty cells")
		}
	})
	t.Run("a cell written twice reports its bit on its last write", func(t *testing.T) {
		s := edgePool(t)
		c := Cell{3, 2, 0} // beside wb_e: wettable there is wet
		got := s.applyCells([]cellWrite{{C: c, M: bt.Dirt}, {C: c, M: bt.Grass}})
		want := []contracts.BlockCellChange{
			{B: posOf(c), From: "air", To: "dirt"},
			{B: posOf(c), From: "dirt", To: "grass", Wet: true},
		}
		if jsonOf(t, got) != jsonOf(t, want) {
			t.Fatalf("changes %s, want %s", jsonOf(t, got), jsonOf(t, want))
		}
		got = s.applyCells([]cellWrite{{C: c, M: bt.Dirt}, {C: c, M: bt.Stone}})
		want = []contracts.BlockCellChange{
			{B: posOf(c), From: "grass", To: "dirt"},
			{B: posOf(c), From: "dirt", To: "stone"},
		}
		if jsonOf(t, got) != jsonOf(t, want) || s.volume.Wet(c.X, c.Y, c.Z) {
			t.Fatalf("changes %s, want %s, and the stone dry", jsonOf(t, got), jsonOf(t, want))
		}
	})
	t.Run("the volume's edge", func(t *testing.T) {
		s := edgePool(t)
		c := Cell{0, 2, 0} // the corner of x = 0 and z = 0, beside wb_e
		s.liquids.runs[0].dirty = nil
		got := s.applyCells([]cellWrite{{C: c, M: bt.Dirt}})
		if want := []contracts.BlockCellChange{{B: posOf(c), From: "air", To: "dirt", Wet: true}}; jsonOf(t, got) != jsonOf(t, want) {
			t.Fatalf("changes %s, want %s", jsonOf(t, got), jsonOf(t, want))
		}
		x := s.liquids.index
		want := []int32{x.index(c), x.index(Cell{1, 2, 0}), x.index(Cell{0, 1, 0}), x.index(Cell{0, 3, 0}), x.index(Cell{0, 2, 1})}
		slices.Sort(want)
		if !slices.Equal(s.liquids.runs[0].dirty, want) {
			t.Fatalf("dirty %v, want the cell and its 4 in-volume neighbours %v", s.liquids.runs[0].dirty, want)
		}
		got = s.applyCells([]cellWrite{{C: Cell{1, 2, 0}, M: air}})
		want2 := []contracts.BlockCellChange{{B: posOf(Cell{1, 2, 0}), From: "water", To: "air"}, {B: posOf(c), From: "dirt", To: "dirt"}}
		if jsonOf(t, got) != jsonOf(t, want2) { // the corner dirt dries: a wet-only change
			t.Fatalf("draining wb_e's edge cell: %s, want %s", jsonOf(t, got), jsonOf(t, want2))
		}
		requireIndexMatchesABuild(t, s, "the writes on the edge")
	})
}

// TestZeroVolumeBodyAndLastColumnInput (T5 M6):
//   - A pool at 0 L sits at its layer's bottom (LevelOf of 0 L): its lip
//     beside a drop does not count, so the spill pass moves nothing; both its
//     cells drain in one step and the commit that drains the last removes it
//     (I9). No litres appear anywhere.
//   - An input area may end on the volume's last column: X1 = sx-1 is inside,
//     and a body's top column there counts.
func TestZeroVolumeBodyAndLastColumnInput(t *testing.T) {
	t.Run("zero volume", func(t *testing.T) {
		s := liquidWorld(t, basinCells(map[Cell]uint16{{4, 2, 10}: bt.Water, {5, 2, 10}: bt.Water, {6, 2, 10}: air, {6, 1, 10}: air}),
			[]contracts.WaterBody{pool("wb_z", Cell{4, 2, 10}, nil, []int32{0, 0, 2}, 1000)})
		x := s.liquids.index
		z, _ := x.slotOf("wb_z")
		if lv := x.levelOf(z); lv != 1000 {
			t.Fatalf("wb_z at 0 L stands at %d mm, want its layer's bottom 1000", lv)
		}
		if got := s.classify(Cell{6, 2, 10}, waterSpec(t, s)); got.Kind != notFrontier {
			t.Fatalf("(6,2,10) beside a pool at its bottom: %+v, want no frontier", got)
		}
		s.liquids.markDirty([]int32{x.index(Cell{4, 2, 10}), x.index(Cell{5, 2, 10})})
		e := flowOf(t, s, stepToWater(t, s))
		if len(e.Changes) != 2 || e.Changes[0].To != "air" || e.Changes[1].To != "air" {
			t.Fatalf("changes %s, want both cells drained", jsonOf(t, e.Changes))
		}
		if len(e.Water.Bodies) != 0 || !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_z"}) || len(s.volume.Water()) != 0 {
			t.Fatalf("water %s, want wb_z removed", jsonOf(t, e.Water))
		}
		if l := s.LiquidLedger("water"); l != (liquidLedger{}) {
			t.Fatalf("ledger %+v, want nothing moved", l)
		}
		requireLedger(t, s, 0)
		requireIndexMatchesABuild(t, s, "the zero-volume drain")
	})
	t.Run("last column", func(t *testing.T) {
		s := liquidWorld(t, basinCells(map[Cell]uint16{{30, 2, 10}: bt.Water, {31, 2, 10}: bt.Water}),
			[]contracts.WaterBody{pool("wb_l", Cell{30, 2, 10}, nil, []int32{0, 0, 2}, 1200)})
		start := finiteLiters(s)
		if err := s.SetLiquidInputs([]LiquidInput{{ID: "input_edge", Material: "water", Area: ColumnArea{X0: 31, Z0: 10, X1: 31, Z1: 10}, MmPerStep: 8}}); err != nil {
			t.Fatalf("an area ending on the last column: %v", err)
		}
		stepToWater(t, s)
		// One top column inside the area: (8 · 1 + 2) / 4 = 2 L.
		if l := s.LiquidLedger("water"); l.InputIn != 2 {
			t.Fatalf("ledger %+v, want 2 L in from column 31", l)
		}
		requireLedger(t, s, start)
	})
}

// TestSpringSplitCountsSpringOut (T7 M6, W4, W6): the dam cuts basin E off a
// spring. It becomes wb_f000001 holding LitersAt at the spring's 2375 mm,
// springOut grows by exactly that (formPart's spring path, the one ledger
// path no test reached), and wb_spring keeps basin W and its anchor. With no
// lip, the spring emits nothing else.
func TestSpringSplitCountsSpringOut(t *testing.T) {
	s := damWorld(t, "spring")
	e := damBuild(t, s, LiquidSystem{})
	if len(e.Water.Bodies) != 1 || e.Water.Bodies[0].ID != "wb_spring" || !slices.Equal(e.Water.Bodies[0].Pending, positions(damWest, damEast)) {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	noBlocksChanged(t, stepToWater(t, s))
	e = flowOf(t, s, stepToWater(t, s))
	east, inflow := damEastL, int64(40)
	want := []contracts.WaterBody{
		{ID: "wb_f000001", Kind: contracts.WaterBodyKindPool, Anchor: posOf(damEastMin), LevelMm: damLevel, VolumeLiters: &east, Falls: []contracts.WaterFall{}},
		{ID: "wb_spring", Kind: contracts.WaterBodyKindSpring, Anchor: posOf(damAnchor), LevelMm: damLevel, InflowLitersPerTick: &inflow, Falls: []contracts.WaterFall{}},
	}
	if jsonOf(t, e.Water.Bodies) != jsonOf(t, want) {
		t.Fatalf("water %s, want %s", jsonOf(t, e.Water.Bodies), jsonOf(t, want))
	}
	if l := s.LiquidLedger("water"); l != (liquidLedger{SpringOut: damEastL}) {
		t.Fatalf("ledger %+v, want springOut %d", l, damEastL)
	}
	requireLedger(t, s, 0)
	requireIndexMatchesABuild(t, s, "the spring split")
	requireRestores(t, s, "the spring split")
}

// TestBuildAcrossALayerSchedulesScans (T7 M6, I16, W7b): a build into wb_c's
// cell (5,2,10) leaves its 200 L in one cell, so its level rises from
// 1400 mm (layer 2) to 1800 mm (layer 3) and the edit schedules a scan of
// both layers; Dirty lists their chunk, and the next step consumes them. A
// build that keeps the level in its layer schedules none.
func TestBuildAcrossALayerSchedulesScans(t *testing.T) {
	s := basinWorld(t, basinPool{"wb_c", 4, 5, 1400}, basinPool{"wb_d", 7, 9, 1200})
	run := &s.liquids.runs[0]
	run.dirty = nil
	s.editCell(Cell{8, 2, 10}, bt.Stone) // wb_d: 150 L over 2 cells, 1300 mm, still layer 2
	if b := bodyOf(t, s, "wb_d"); b.LevelMm != 1300 || len(run.scans) != 0 {
		t.Fatalf("a build within the layer: wb_d at %d mm, scans %v", b.LevelMm, run.scans)
	}
	s.editCell(Cell{5, 2, 10}, bt.Stone)
	if b := bodyOf(t, s, "wb_c"); b.LevelMm != 1800 {
		t.Fatalf("wb_c at %d mm, want 1800", b.LevelMm)
	}
	if !slices.Equal(run.scans, []liquidScan{{Body: "wb_c", Layer: 2}, {Body: "wb_c", Layer: 3}}) {
		t.Fatalf("scans %v, want wb_c's layers 2 and 3", run.scans)
	}
	if d := (LiquidSystem{}).Dirty(s); !slices.Contains(d, s.liquids.index.chunkOf(Cell{4, 2, 10})) {
		t.Fatalf("Dirty %v lacks the scanned chunk", d)
	}
	requireRestores(t, s, "the scans")
	stepToWater(t, s)
	if run := &s.liquids.runs[0]; len(run.scans) != 0 {
		t.Fatalf("after the step: scans %v", run.scans)
	}
}

// TestDirtyListsOpenSplitGroups (T7 M6, W9): after the dam's first water
// step spends its visits and publishes nothing, the pool's split search is
// open; Dirty lists the chunk of the cell each group visits next, besides
// what the other sources list.
func TestDirtyListsOpenSplitGroups(t *testing.T) {
	s := damWorld(t, "pool")
	damBuild(t, s, LiquidSystem{})
	noBlocksChanged(t, stepToWater(t, s))
	run := &s.liquids.runs[0]
	if len(run.splits) == 0 {
		t.Fatal("no open split search after the first step")
	}
	x := s.liquids.index
	var heads []int
	for _, sp := range run.splits {
		for _, g := range sp.Groups {
			if len(g.Queue) > 0 {
				heads = append(heads, x.chunkOf(x.cellAt(int32(g.Queue[0]))))
			}
		}
	}
	if len(heads) == 0 {
		t.Fatal("no split group has a next cell")
	}
	saved := run.splits
	run.splits = nil
	others := (LiquidSystem{}).Dirty(s)
	run.splits = saved
	want := slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(others), heads...))))
	if got := (LiquidSystem{}).Dirty(s); !slices.Equal(got, want) {
		t.Fatalf("Dirty %v, want the other sources %v and the groups' next chunks %v", got, others, heads)
	}
	if !slices.ContainsFunc(heads, func(h int) bool { return !slices.Contains(others, h) }) {
		t.Fatalf("every group's next chunk %v is listed by another source %v: the split branch goes unchecked", heads, others)
	}
}
