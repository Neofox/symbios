package world

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// The local cut, the pending seeds and the caps (plan 5, W6, W7, W12, I11).

// channelWorld is a basin world (y2 stone) holding wb_c at 1200 mm over the
// given cells of y2, anchored at anchor.
func channelWorld(t *testing.T, anchor Cell, cells ...Cell) *State {
	t.Helper()
	set := map[Cell]uint16{}
	for _, c := range cells {
		set[c] = bt.Water
	}
	return liquidWorld(t, basinCells(set), []contracts.WaterBody{pool("wb_c", anchor, nil, []int32{0, 0, int32(len(cells))}, 1200)})
}

// TestLocalCut (W6, W7): the 3×3×3 box decides whether a cell's same-body
// face-neighbours stay joined without it.
func TestLocalCut(t *testing.T) {
	t.Run("straight channel", func(t *testing.T) {
		s := channelWorld(t, Cell{4, 2, 10}, Cell{4, 2, 10}, Cell{5, 2, 10}, Cell{6, 2, 10}, Cell{7, 2, 10}, Cell{8, 2, 10})
		got := localCut(s, Cell{6, 2, 10}, mustSlot(t, s, "wb_c"))
		if !slices.Equal(got, []Cell{{5, 2, 10}, {7, 2, 10}}) {
			t.Fatalf("representatives %v", got)
		}
	})
	t.Run("joined around", func(t *testing.T) {
		var cells []Cell
		for x := 4; x <= 8; x++ {
			cells = append(cells, Cell{x, 2, 10}, Cell{x, 2, 11})
		}
		s := channelWorld(t, Cell{6, 2, 10}, cells...)
		b := mustSlot(t, s, "wb_c")
		if got := localCut(s, Cell{6, 2, 10}, b); got != nil {
			t.Fatalf("representatives %v", got)
		}
		// Cutting the anchor moves it to its smallest-index same-body
		// face-neighbour, (5,2,10), and lists no seed.
		e, w := s.editCell(Cell{6, 2, 10}, bt.Stone)
		if len(e) != 1 || len(w.Bodies) != 1 || w.Bodies[0].Anchor != blockPos(5, 2, 10) || len(w.Bodies[0].Pending) != 0 {
			t.Fatalf("changes %s, water %s", jsonOf(t, e), jsonOf(t, w))
		}
		requireIndexMatchesABuild(t, s, "the anchor cut")
		requireRestores(t, s, "the anchor cut")
	})
	t.Run("a lone anchor cell moves to the last seed", func(t *testing.T) {
		// The first cut seeds (4,2,10), the anchor, and (6,2,10). Cutting the
		// anchor, which has no neighbour left, moves it to (6,2,10), the one
		// seed left, which the body then no longer needs.
		s := channelWorld(t, Cell{4, 2, 10}, Cell{4, 2, 10}, Cell{5, 2, 10}, Cell{6, 2, 10})
		s.editCell(Cell{5, 2, 10}, bt.Stone)
		_, w := s.editCell(Cell{4, 2, 10}, bt.Stone)
		if len(w.Bodies) != 1 || w.Bodies[0].Anchor != blockPos(6, 2, 10) || len(w.Bodies[0].Pending) != 0 {
			t.Fatalf("water %s", jsonOf(t, w))
		}
		requireIndexMatchesABuild(t, s, "the anchor cut")
		requireRestores(t, s, "the anchor cut")
	})
	t.Run("a cut seed passes to its neighbour", func(t *testing.T) {
		s := channelWorld(t, Cell{4, 2, 10}, Cell{4, 2, 10}, Cell{5, 2, 10}, Cell{6, 2, 10}, Cell{7, 2, 10}, Cell{8, 2, 10})
		_, w := s.editCell(Cell{6, 2, 10}, bt.Stone)
		if len(w.Bodies) != 1 || !slices.Equal(w.Bodies[0].Pending, positions(Cell{5, 2, 10}, Cell{7, 2, 10})) {
			t.Fatalf("water %s", jsonOf(t, w))
		}
		// (7,2,10) is a seed with one neighbour left: it passes to (8,2,10).
		_, w = s.editCell(Cell{7, 2, 10}, bt.Stone)
		if len(w.Bodies) != 1 || !slices.Equal(w.Bodies[0].Pending, positions(Cell{5, 2, 10}, Cell{8, 2, 10})) {
			t.Fatalf("water %s", jsonOf(t, w))
		}
		requireReachableOrPending(t, s, "two cuts")
		requireRestores(t, s, "two cuts")
		// One water step resolves it: (8,2,10) becomes wb_f000001.
		e := flowOf(t, s, stepToWater(t, s))
		if len(e.Water.Bodies) != 2 || e.Water.Bodies[1].ID != "wb_f000001" || e.Water.Bodies[1].Anchor != blockPos(8, 2, 10) || len(e.Water.Bodies[0].Pending) != 0 {
			t.Fatalf("water %s", jsonOf(t, e.Water))
		}
		requireIndexMatchesABuild(t, s, "the split")
	})
}

// TestDisconnectingDrainListsSeeds (the Task 10 ruling, the Task 6 review's
// Important 2): with one write a step, the column (8,3,10)–(8,4,10) over
// wb_test drains from the bottom and strands its upper cell. The step that
// drains (8,3,10) either lists seeds for the stranded cell or names the
// body it becomes, every save restores, and the stranded cell drains at the
// next step.
func TestDisconnectingDrainListsSeeds(t *testing.T) {
	s := workWorld(t)
	one := LiquidSystem{limits: liquidLimits{Writes: 1}}
	b := mustSlot(t, s, "wb_test")
	s.applyCells([]cellWrite{{C: Cell{8, 3, 10}, M: bt.Water, Body: b}, {C: Cell{8, 4, 10}, M: bt.Water, Body: b}})
	start := finiteLiters(s)
	e := flowOf(t, s, stepWaterWith(t, s, one))
	if e.Changes[0].B != blockPos(8, 3, 10) || e.Changes[0].To != "air" {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	named := slices.ContainsFunc(e.Water.Bodies, func(w contracts.WaterBody) bool { return formedID(w.ID) })
	listed := slices.ContainsFunc(e.Water.Bodies, func(w contracts.WaterBody) bool { return len(w.Pending) > 0 })
	if !named && !listed {
		t.Fatalf("the drain disconnected (8,4,10) silently: water %s", jsonOf(t, e.Water))
	}
	requireReachableOrPending(t, s, "the drain")
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the drain")
	requireRestores(t, s, "the drain")
	flowOf(t, s, stepWaterWith(t, s, one))
	if s.volume.At(8, 4, 10) != air || s.volume.At(8, 2, 10) != bt.Water {
		t.Fatal("the stranded cell did not drain")
	}
	requireLedger(t, s, start)
	requireReachableOrPending(t, s, "the second drain")
	requireRestores(t, s, "the second drain")
}

// withSeeds gives body id n pending seeds, its smallest cells, through the
// body list.
func withSeeds(t testing.TB, s *State, id contracts.WaterBodyID, n int) {
	t.Helper()
	cells, _ := s.liquids.index.cellsOf(mustSlot(t, s, id))
	slices.Sort(cells)
	bodies := s.volume.Water()
	for i := range bodies {
		if bodies[i].ID == id {
			bodies[i].Pending = nil
			for _, c := range cells[:n] {
				bodies[i].Pending = append(bodies[i].Pending, posOf(s.liquids.index.cellAt(c)))
			}
		}
	}
	s.setWater(bodies)
}

// TestPendingCapRefusesCuts (W6, W12, I11): a body with 64 seeds refuses
// further cuts. A build into it is refused cell_not_empty and changes
// nothing; a drain of one of its cells waits as cap.
func TestPendingCapRefusesCuts(t *testing.T) {
	t.Run("build", func(t *testing.T) {
		s := damWorld(t, "pool")
		withSeeds(t, s, "wb_pool", 64)
		requireRestores(t, s, "64 seeds")
		c := workCommand(s, "cmd_capped0001", buildAction("block.stone", int64(damCell.X), int64(damCell.Y), int64(damCell.Z)))
		before, pending := worldHash(t, s), bodyOf(t, s, "wb_pool").Pending
		if o := s.SubmitAction(c, &StepOutput{}); o.Status != contracts.ActionStatusRejected || *o.ReasonCode != contracts.ActionReasonCodeCellNotEmpty {
			t.Fatalf("outcome %+v", o)
		}
		if worldHash(t, s) != before || s.volume.At(damCell.X, damCell.Y, damCell.Z) != bt.Water || !slices.Equal(bodyOf(t, s, "wb_pool").Pending, pending) {
			t.Fatal("the refused build changed the world")
		}
	})
	t.Run("drain", func(t *testing.T) {
		// wb_k: a basin, (1..30, 2, 10..12), and a pocket, (4,2,14), joined by a
		// bridge above the level, (4, 3, 12..14). Each bridge cell drains and
		// cuts the pocket off; with 64 seeds each waits as cap.
		set := map[Cell]uint16{{4, 2, 14}: bt.Water, {4, 3, 12}: bt.Water, {4, 3, 13}: bt.Water, {4, 3, 14}: bt.Water}
		for x := 1; x <= 30; x++ {
			for z := 10; z <= 12; z++ {
				set[Cell{x, 2, z}] = bt.Water
			}
		}
		s := liquidWorld(t, basinCells(set), []contracts.WaterBody{pool("wb_k", Cell{1, 2, 10}, nil, []int32{0, 0, 91, 3}, 1200)})
		withSeeds(t, s, "wb_k", 64)
		x := s.liquids.index
		bridge := []Cell{{4, 3, 12}, {4, 3, 13}, {4, 3, 14}}
		for _, c := range bridge {
			if localCut(s, c, mustSlot(t, s, "wb_k")) == nil {
				t.Fatalf("%v does not cut", c)
			}
			s.liquids.markDirty([]int32{x.index(c)})
		}
		requireRestores(t, s, "64 seeds")
		start := finiteLiters(s)
		// The step's search finds the seeds all in one part and clears them.
		if e := flowOf(t, s, stepToWater(t, s)); len(e.Changes) != 0 || len(e.Water.Bodies) != 1 || len(e.Water.Bodies[0].Pending) != 0 {
			t.Fatalf("the step drafted %s", jsonOf(t, e))
		}
		for _, c := range bridge {
			if s.volume.At(c.X, c.Y, c.Z) != bt.Water || waitingOf(s, c) != reasonCap {
				t.Fatalf("%v holds %d, waiting %q", c, s.volume.At(c.X, c.Y, c.Z), waitingOf(s, c))
			}
		}
		requireLedger(t, s, start)
		requireRestores(t, s, "the capped drain")
	})
}

// capWorld is a basin world of 256 bodies, the schema's bound:
//   - wb_c: the channel (4..6, 2, 10) at 1200 mm (150 L), anchored at
//     (6,2,10);
//   - wb_p: one cell, (20,2,20), at 1400 mm, beside the pit (21, 1..2, 20)
//     that a test clears;
//   - wb_z: one cell, (30,2,30), at 0 L, which drains when dirtied;
//   - 253 one-cell pools wb_t… at 1400 mm, on cells no two of which touch.
func capWorld(t *testing.T) *State {
	t.Helper()
	set := map[Cell]uint16{{4, 2, 10}: bt.Water, {5, 2, 10}: bt.Water, {6, 2, 10}: bt.Water, {20, 2, 20}: bt.Water, {30, 2, 30}: bt.Water}
	bodies := []contracts.WaterBody{
		pool("wb_c", Cell{6, 2, 10}, nil, []int32{0, 0, 3}, 1200),
		pool("wb_p", Cell{20, 2, 20}, nil, []int32{0, 0, 1}, 1400),
		pool("wb_z", Cell{30, 2, 30}, nil, []int32{0, 0, 1}, 1000),
	}
	taken := func(c Cell) bool {
		for _, f := range append(faces[:], Cell{}) {
			if _, ok := set[Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}]; ok {
				return true
			}
		}
		// Clear of the pit beside wb_p.
		return c.X >= 20 && c.X <= 22 && c.Z >= 19 && c.Z <= 21
	}
	n := 0
	for _, odd := range []int{0, 1} {
		for z := odd; z < 32 && len(bodies) < 256; z += 2 {
			for x := odd; x < 32 && len(bodies) < 256; x += 2 {
				c := Cell{x, 2, z}
				if taken(c) {
					continue
				}
				set[c] = bt.Water
				bodies = append(bodies, pool(contracts.WaterBodyID(fmt.Sprintf("wb_t%03d", n)), c, nil, []int32{0, 0, 1}, 1400))
				n++
			}
		}
	}
	slices.SortFunc(bodies, func(a, b contracts.WaterBody) int { return cmp.Compare(a.ID, b.ID) })
	s := liquidWorld(t, basinCells(set), bodies)
	if len(s.volume.Water()) != 256 {
		t.Fatalf("%d bodies", len(s.volume.Water()))
	}
	return s
}

// TestBodyCapKeepsComponentsPending (W6, I11): at 256 bodies no body forms.
// A resolved split component stays pending, with its search halted, and
// forms once a body is gone; a pour onto solid waits as cap.
func TestBodyCapKeepsComponentsPending(t *testing.T) {
	t.Run("split", func(t *testing.T) {
		s := capWorld(t)
		_, w := s.editCell(Cell{5, 2, 10}, bt.Stone)
		if len(w.Bodies) != 1 || !slices.Equal(w.Bodies[0].Pending, positions(Cell{4, 2, 10}, Cell{6, 2, 10})) {
			t.Fatalf("water %s", jsonOf(t, w))
		}
		for range 2 {
			noBlocksChanged(t, stepToWater(t, s))
			if b := bodyOf(t, s, "wb_c"); len(b.Pending) != 2 || len(s.volume.Water()) != 256 {
				t.Fatalf("wb_c %s, %d bodies", jsonOf(t, b), len(s.volume.Water()))
			}
			requireReachableOrPending(t, s, "at the cap")
			requireRestores(t, s, "at the cap")
		}
		// wb_z drains away, and the component forms in the same step.
		s.liquids.markDirty([]int32{s.liquids.index.index(Cell{30, 2, 30})})
		e := flowOf(t, s, stepToWater(t, s))
		seventyFive := int64(75)
		wantF := contracts.WaterBody{ID: "wb_f000001", Kind: contracts.WaterBodyKindPool, Anchor: blockPos(4, 2, 10), LevelMm: 1300, VolumeLiters: &seventyFive, Falls: []contracts.WaterFall{}}
		wantC := wantF
		wantC.ID, wantC.Anchor = "wb_c", blockPos(6, 2, 10)
		if jsonOf(t, e.Water.Bodies) != jsonOf(t, []contracts.WaterBody{wantC, wantF}) || !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_z"}) {
			t.Fatalf("water %s", jsonOf(t, e.Water))
		}
		requireIndexMatchesABuild(t, s, "the release")
		requireRestores(t, s, "the release")
	})
	t.Run("pour", func(t *testing.T) {
		s := capWorld(t)
		clearCell(t, s, Cell{21, 2, 20})
		clearCell(t, s, Cell{21, 1, 20})
		noBlocksChanged(t, stepToWater(t, s))
		if waitingOf(s, Cell{21, 2, 20}) != reasonCap || s.volume.At(21, 1, 20) != air {
			t.Fatalf("the lip waits %q", waitingOf(s, Cell{21, 2, 20}))
		}
		requireRestores(t, s, "the capped pour")
	})
}

// TestSplitStateRoundTripsAndIsHashed (W15): an open search is saved, hashed
// and restored, and a restore refuses one it could not have saved.
func TestSplitStateRoundTripsAndIsHashed(t *testing.T) {
	s := damWorld(t, "pool")
	damBuild(t, s, LiquidSystem{limits: liquidLimits{Visits: 64}})
	stepWaterWith(t, s, LiquidSystem{limits: liquidLimits{Visits: 64}})
	splits := s.liquids.runs[0].splits
	if len(splits) != 1 || len(splits[0].Groups) != 2 || len(splits[0].Groups[0].Queue) == 0 {
		t.Fatalf("splits %+v", splits)
	}
	r := requireRestores(t, s, "an open search")
	if jsonOf(t, r.liquids.runs[0].splits) != jsonOf(t, splits) {
		t.Fatal("the search did not round-trip")
	}
	base := hash(t, s)
	for name, edit := range map[string]func(*State){
		"queue": func(c *State) {
			c.liquids.runs[0].splits[0].Groups[0].Queue = c.liquids.runs[0].splits[0].Groups[0].Queue[1:]
		},
		"visited": func(c *State) { c.liquids.runs[0].splits[0].Groups[1].Visited[0][1]-- },
	} {
		c := s.Clone()
		edit(c)
		if hash(t, c) == base || hash(t, s) != base {
			t.Fatalf("%s is not hashed, or the clone shares it", name)
		}
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*checkpoint){
		"body":      func(c *checkpoint) { c.Liquids[0].Splits[0].Body = "wb_none" },
		"one group": func(c *checkpoint) { c.Liquids[0].Splits[0].Groups = c.Liquids[0].Splits[0].Groups[:1] },
		"visited order": func(c *checkpoint) {
			g := &c.Liquids[0].Splits[0].Groups[0]
			g.Visited = append(g.Visited, g.Visited[0])
		},
		"visited empty":   func(c *checkpoint) { c.Liquids[0].Splits[0].Groups[0].Visited = [][2]int64{} },
		"queue unvisited": func(c *checkpoint) { g := &c.Liquids[0].Splits[0].Groups[0]; g.Queue = append(g.Queue, 0) },
		"overlap": func(c *checkpoint) {
			gs := c.Liquids[0].Splits[0].Groups
			gs[1].Visited = append(slices.Clone(gs[0].Visited), gs[1].Visited...)
		},
		"foreign cell": func(c *checkpoint) {
			gs := c.Liquids[0].Splits[0].Groups
			gs[0].Visited, gs[0].Queue = [][2]int64{{0, 1}}, []int64{0}
		},
		"next body floor": func(c *checkpoint) {
			c.Blocks.Water[0].ID = "wb_f000009"
			c.Liquids[0].Splits[0].Body = "wb_f000009"
			c.NextBody = 9
		},
	} {
		var cp checkpoint
		if err := json.Unmarshal(raw, &cp); err != nil {
			t.Fatal(err)
		}
		edit(&cp)
		bad, err := json.Marshal(cp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(bad, s.bundle); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
	// The floor itself: wb_f000009 restores with next body 10 (the Task 5
	// review's Minor 4).
	var cp checkpoint
	if err := json.Unmarshal(raw, &cp); err != nil {
		t.Fatal(err)
	}
	cp.Blocks.Water[0].ID, cp.Liquids[0].Splits[0].Body, cp.NextBody = "wb_f000009", "wb_f000009", 10
	good, err := json.Marshal(cp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(good, s.bundle); err != nil {
		t.Fatalf("next body 10 over wb_f000009: %v", err)
	}
}

// visitedCells is the cells body id's open search has reached.
func visitedCells(t testing.TB, s *State, id contracts.WaterBodyID) int64 {
	t.Helper()
	j, found := s.liquids.runs[0].splitAt(id)
	if !found {
		t.Fatalf("%s has no search", id)
	}
	n := int64(0)
	for _, g := range s.liquids.runs[0].splits[j].Groups {
		for _, r := range g.Visited {
			n += r[1] - r[0]
		}
	}
	return n
}

// A cut restarts an open search. Adding an unreached cell preserves the
// queues and visited regions until the frontier reaches it.
func TestSplitAfterCutAndSpread(t *testing.T) {
	slow := LiquidSystem{limits: liquidLimits{Visits: 64}}
	s := damWorld(t, "pool")
	damBuild(t, s, slow)
	stepWaterWith(t, s, slow)
	if visitedCells(t, s, "wb_pool") <= 2 {
		t.Fatal("the search reached nothing")
	}
	t.Run("build", func(t *testing.T) {
		c := s.Clone()
		c.editCell(Cell{10, 4, 10}, bt.Stone)
		want := freshSplit("wb_pool", []int32{c.liquids.index.index(damWest), c.liquids.index.index(damEast)})
		if jsonOf(t, c.liquids.runs[0].splits) != jsonOf(t, []splitState{want}) {
			t.Fatalf("splits %s", jsonOf(t, c.liquids.runs[0].splits))
		}
		requireRestores(t, c, "the restart")
	})
	t.Run("spread", func(t *testing.T) {
		dug, plain := s.Clone(), s.Clone()
		clearCell(t, dug, Cell{10, 4, 63})
		e := flowOf(t, dug, stepWaterWith(t, dug, slow))
		stepWaterWith(t, plain, slow)
		if e.Changes[0].B != blockPos(10, 4, 63) || visitedCells(t, dug, "wb_pool") != visitedCells(t, plain, "wb_pool") {
			t.Fatalf("changes %s; reached %d cells, %d without the dig", jsonOf(t, e.Changes), visitedCells(t, dug, "wb_pool"), visitedCells(t, plain, "wb_pool"))
		}
		requireRestores(t, dug, "the restart")
	})
}

// TestMergeTakesTheSeeds (W5, W6): wb_d, cut at (4,2,10), holds the seeds
// (3,2,10), its anchor's one-cell part, and (5,2,10). Its spread into the
// dug (6,2,11) merges it into wb_big, the larger at the step's start, which
// takes wb_d's seeds and its anchor as its own and restarts the search. The
// same step's search finds (3,2,10) cut off: it becomes wb_f000001, and
// wb_big keeps the rest with no seed.
func TestMergeTakesTheSeeds(t *testing.T) {
	set := map[Cell]uint16{}
	for x := 1; x <= 10; x++ {
		set[Cell{x, 2, 12}] = bt.Water
	}
	for x := 3; x <= 8; x++ {
		set[Cell{x, 2, 10}] = bt.Water
	}
	s := liquidWorld(t, basinCells(set), []contracts.WaterBody{
		pool("wb_big", Cell{1, 2, 12}, nil, []int32{0, 0, 10}, 1200),
		pool("wb_d", Cell{3, 2, 10}, nil, []int32{0, 0, 6}, 1300),
	})
	start := finiteLiters(s)
	s.editCell(Cell{4, 2, 10}, bt.Stone)
	if b := bodyOf(t, s, "wb_d"); !slices.Equal(b.Pending, positions(Cell{3, 2, 10}, Cell{5, 2, 10})) {
		t.Fatalf("wb_d %s", jsonOf(t, b))
	}
	clearCell(t, s, Cell{6, 2, 11})
	e := flowOf(t, s, stepToWater(t, s))
	if ch := e.Changes[0]; ch.B != blockPos(6, 2, 11) || ch.Body == nil || *ch.Body != "wb_big" {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	if !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_d"}) || len(e.Water.Bodies) != 2 {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	big, f := e.Water.Bodies[0], e.Water.Bodies[1]
	if big.ID != "wb_big" || len(big.Pending) != 0 || f.ID != "wb_f000001" || f.Anchor != blockPos(3, 2, 10) || len(f.Pending) != 0 {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	if len(s.liquids.runs[0].splits) != 0 {
		t.Fatalf("splits %+v", s.liquids.runs[0].splits)
	}
	requireLedger(t, s, start)
	requireReachableOrPending(t, s, "the merge")
	requireIndexMatchesABuild(t, s, "the merge")
	requireRestores(t, s, "the merge")
}

// requireSplitBodiesValid is the split invariant: every finite body holds a
// volume of 0 or more, its published level is LevelOf its volume over its
// cells, and the world restores.
func requireSplitBodiesValid(t testing.TB, s *State, after string) {
	t.Helper()
	x := s.liquids.index
	for _, w := range s.volume.Water() {
		if w.VolumeLiters == nil {
			continue
		}
		b := mustSlot(t, s, w.ID)
		if *w.VolumeLiters < 0 || w.LevelMm != blocks.LevelOf(x.baseMm, x.layers(b), *w.VolumeLiters) {
			t.Fatalf("%s: %s holds %d L at %d mm", after, w.ID, *w.VolumeLiters, w.LevelMm)
		}
	}
	requireReachableOrPending(t, s, after)
	requireIndexMatchesABuild(t, s, after)
	requireRestores(t, s, after)
}

// TestSplitPartGetsItsGeometricVolume (I4 as amended by the Task 7 review):
// wb_col fills the walled column (4, 2..5, 10), capped by stone, at 2600 mm
// (400 L). A build at (4,3,10) seeds (4,2,10) and (4,4,10) and lifts the
// level to 3100 mm, above the column's top. The sealed cell (4,2,10)
// exhausts first and becomes wb_f000001 with the litres its one cell holds
// at 3100 mm, a full layer (125 L) and no more; wb_col keeps the remaining
// 275 L at 3100 mm, above its own top.
func TestSplitPartGetsItsGeometricVolume(t *testing.T) {
	set := map[Cell]uint16{{4, 2, 10}: bt.Water, {4, 6, 10}: bt.Stone}
	for y := 3; y <= 5; y++ {
		set[Cell{4, y, 10}] = bt.Water
		for _, c := range []Cell{{3, y, 10}, {5, y, 10}, {4, y, 9}, {4, y, 11}} {
			set[c] = bt.Stone
		}
	}
	s := liquidWorld(t, basinCells(set), []contracts.WaterBody{pool("wb_col", Cell{4, 5, 10}, nil, []int32{0, 0, 1, 1, 1, 1}, 2600)})
	_, w := s.editCell(Cell{4, 3, 10}, bt.Stone)
	if len(w.Bodies) != 1 || w.Bodies[0].LevelMm != 3100 || !slices.Equal(w.Bodies[0].Pending, positions(Cell{4, 2, 10}, Cell{4, 4, 10})) {
		t.Fatalf("the build: water %s", jsonOf(t, w))
	}
	e := flowOf(t, s, stepToWater(t, s))
	full, rest := int64(125), int64(275)
	want := []contracts.WaterBody{
		{ID: "wb_col", Kind: contracts.WaterBodyKindPool, Anchor: blockPos(4, 5, 10), LevelMm: 3100, VolumeLiters: &rest, Falls: []contracts.WaterFall{}},
		{ID: "wb_f000001", Kind: contracts.WaterBodyKindPool, Anchor: blockPos(4, 2, 10), LevelMm: 1500, VolumeLiters: &full, Falls: []contracts.WaterFall{}},
	}
	if jsonOf(t, e.Water.Bodies) != jsonOf(t, want) {
		t.Fatalf("water %s, want %s", jsonOf(t, e.Water.Bodies), jsonOf(t, want))
	}
	requireSplitBodiesValid(t, s, "the sealed split")
}

// mergeBoundWorld is the Task 7 review's probe: wb_a, 90 cells at 1400 mm
// over (1..30, 2, 2..4), with n pending seeds, its smallest cells, and its
// anchor (30,2,4) not among them; wb_b, 450 cells at 1200 mm over
// (1..30, 2, 6..20). The dug (15,2,5) lies between them: wb_a spreads into
// it, and wb_b, the larger, absorbs wb_a, taking its seeds and its anchor.
func mergeBoundWorld(t *testing.T, n int) *State {
	t.Helper()
	set := map[Cell]uint16{}
	for x := 1; x <= 30; x++ {
		for z := 2; z <= 4; z++ {
			set[Cell{x, 2, z}] = bt.Water
		}
		for z := 6; z <= 20; z++ {
			set[Cell{x, 2, z}] = bt.Water
		}
	}
	s := liquidWorld(t, basinCells(set), []contracts.WaterBody{
		pool("wb_a", Cell{30, 2, 4}, nil, []int32{0, 0, 90}, 1400),
		pool("wb_b", Cell{1, 2, 6}, nil, []int32{0, 0, 450}, 1200),
	})
	withSeeds(t, s, "wb_a", n)
	clearCell(t, s, Cell{15, 2, 5})
	return s
}

// TestMergeSeedBoundCountsAnchors (W6, I11): a merge that would give the
// survivor 65 seeds, wb_a's 64 and its anchor, waits as cap and changes no
// body; with 63 seeds the merge is made and wb_b holds 64.
func TestMergeSeedBoundCountsAnchors(t *testing.T) {
	t.Run("over", func(t *testing.T) {
		s := mergeBoundWorld(t, 64)
		stepToWater(t, s)
		if s.volume.At(15, 2, 5) != air || waitingOf(s, Cell{15, 2, 5}) != reasonCap || len(s.volume.Water()) != 2 {
			t.Fatalf("(15,2,5) holds %d, waiting %q; bodies %d", s.volume.At(15, 2, 5), waitingOf(s, Cell{15, 2, 5}), len(s.volume.Water()))
		}
		requireSplitBodiesValid(t, s, "the capped merge")
	})
	t.Run("at", func(t *testing.T) {
		s := mergeBoundWorld(t, 63)
		e := flowOf(t, s, stepToWater(t, s))
		if !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_a"}) {
			t.Fatalf("water %s", jsonOf(t, e.Water))
		}
		if b := bodyOf(t, s, "wb_b"); len(b.Pending) != 64 && len(b.Pending) != 0 {
			t.Fatalf("wb_b holds %d seeds", len(b.Pending))
		}
		requireSplitBodiesValid(t, s, "the merge at the bound")
	})
}

// TestWorldFileSeedsIncludeTheAnchor (W6): a world file's wb_p holds three
// separate cells, anchored at (4,2,10) with the seeds (8,2,10) and
// (12,2,10). Its search starts from the anchor too, so every part is found:
// (4,2,10) and (8,2,10) become wb_f000001 and wb_f000002, 50 L each, and
// wb_p keeps (12,2,10), its anchor moved there.
func TestWorldFileSeedsIncludeTheAnchor(t *testing.T) {
	set := map[Cell]uint16{{4, 2, 10}: bt.Water, {8, 2, 10}: bt.Water, {12, 2, 10}: bt.Water}
	s := liquidWorld(t, basinCells(set), []contracts.WaterBody{pool("wb_p", Cell{4, 2, 10}, []Cell{{8, 2, 10}, {12, 2, 10}}, []int32{0, 0, 3}, 1200)})
	e := flowOf(t, s, stepToWater(t, s))
	fifty := int64(50)
	body := func(id contracts.WaterBodyID, c Cell) contracts.WaterBody {
		return contracts.WaterBody{ID: id, Kind: contracts.WaterBodyKindPool, Anchor: posOf(c), LevelMm: 1200, VolumeLiters: &fifty, Falls: []contracts.WaterFall{}}
	}
	want := []contracts.WaterBody{body("wb_f000001", Cell{4, 2, 10}), body("wb_f000002", Cell{8, 2, 10}), body("wb_p", Cell{12, 2, 10})}
	if jsonOf(t, e.Water.Bodies) != jsonOf(t, want) {
		t.Fatalf("water %s, want %s", jsonOf(t, e.Water.Bodies), jsonOf(t, want))
	}
	requireSplitBodiesValid(t, s, "the world file's split")
}

func TestDamSplitsUnderVolumeOnlyInput(t *testing.T) {
	s := damWorld(t, "pool")
	water := LiquidSystem{limits: liquidLimits{Visits: 512}}
	damBuild(t, s, water)
	input := LiquidInput{ID: "input", Material: "water", MmPerStep: 1, Area: ColumnArea{X0: 2, Z0: 2, X1: 5, Z1: 5}}
	if err := s.SetLiquidInputs([]LiquidInput{input}); err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 64; step++ {
		out := stepWaterWith(t, s, water)
		for _, e := range out.Events {
			if flow := e.Payload.BlocksChangedEvent; flow != nil && len(flow.Changes) > 0 {
				t.Fatalf("step %d changed %d cells", step, len(flow.Changes))
			}
		}
		if got := s.LiquidLedger("water").InputIn; got != int64(step*4) {
			t.Fatalf("step %d received %d L", step, got)
		}
		requireLedger(t, s, damTotal)
		if _, ok := s.liquids.index.slotOf("wb_f000001"); ok {
			t.Logf("split at step %d, tick %d, after %d L", step, s.Tick, step*4)
			return
		}
	}
	t.Fatal("dam still unsplit after 64 water steps")
}

// Flood the material from each published anchor. Every physical component
// must have exactly one anchor, and all wet cells must carry its body's slot.
func requireWaterComponents(t *testing.T, s *State, want int) {
	t.Helper()
	v, x := s.volume, s.liquids.index
	if got := len(v.Water()); got != want {
		t.Fatalf("found %d bodies, want %d components", got, want)
	}
	seen := map[Cell]bool{}
	for _, w := range v.Water() {
		a := cellOf(w.Anchor)
		if seen[a] || len(w.Pending) != 0 {
			t.Fatalf("body %s shares a component or still has seeds", w.ID)
		}
		slot := mustSlot(t, s, w.ID)
		queue := []Cell{a}
		seen[a] = true
		for n := 0; n < len(queue); n++ {
			c := queue[n]
			if v.At(c.X, c.Y, c.Z) != bt.Water || x.slotAt(c) != slot {
				t.Fatalf("cell %v flooded from %s has material %d slot %d", c, w.ID, v.At(c.X, c.Y, c.Z), x.slotAt(c))
			}
			for _, f := range faces {
				d := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
				if v.Inside(d.X, d.Y, d.Z) && v.At(d.X, d.Y, d.Z) == bt.Water && !seen[d] {
					seen[d] = true
					queue = append(queue, d)
				}
			}
		}
	}
	sx, sy, sz := v.Size()
	for y := range sy {
		for z := range sz {
			for x := range sx {
				if v.At(x, y, z) == bt.Water && !seen[Cell{x, y, z}] {
					t.Fatalf("water at (%d,%d,%d) has no anchor", x, y, z)
				}
			}
		}
	}
}

func TestLiquidInputSpreadsDuringSplit(t *testing.T) {
	// A narrow channel from x3 through x27 has one basin to its west.
	// At 120 mm its air cells wait for the 125 mm spreading threshold.
	set := map[Cell]uint16{}
	for x := 3; x <= 27; x++ {
		set[Cell{x, 2, 8}] = bt.Water
	}
	for z := 9; z <= 28; z++ {
		for x := 2; x <= 14; x++ {
			set[Cell{x, 2, z}] = air
		}
	}
	s := liquidWorld(t, basinCells(set), []contracts.WaterBody{pool("wb_channel", Cell{3, 2, 8}, nil, []int32{0, 0, 25}, 1120)})
	start := finiteLiters(s)
	gate := Cell{15, 2, 8}
	s.editCell(gate, bt.Stone)
	s.liquids.markDirty([]int32{s.liquids.index.index(Cell{3, 2, 9})})
	water := LiquidSystem{limits: liquidLimits{Visits: 2}}
	// The same basin in dry conditions never advances into the western air.
	dry := s.Clone()
	for range 5 {
		for _, e := range stepWaterWith(t, dry, water).Events {
			if f := e.Payload.BlocksChangedEvent; f != nil && len(f.Changes) > 0 {
				t.Fatalf("control moved cells without input: %+v", f.Changes)
			}
		}
	}
	input := LiquidInput{ID: "input", Material: "water", MmPerStep: 32, Area: ColumnArea{X0: 3, Z0: 8, X1: 6, Z1: 8}}
	if err := s.SetLiquidInputs([]LiquidInput{input}); err != nil {
		t.Fatal(err)
	}
	checkStep := func(s *State) StepOutput {
		t.Helper()
		out := stepWaterWith(t, s, water)
		requireLedger(t, s, start)
		if s.LiquidLedger("water").InputIn != int64(s.Tick/5)*32 {
			t.Fatalf("input ledger %+v at %d", s.LiquidLedger("water"), s.Tick)
		}
		return out
	}
	for step := 1; step <= 5; step++ {
		out := checkStep(s)
		e := flowOf(t, s, out)
		if !slices.ContainsFunc(e.Changes, func(c contracts.BlockCellChange) bool {
			return c.From == "air" && c.To == "water" && c.B.X < 15 && c.B.Z >= 9
		}) || len(s.liquids.runs[0].splits) != 1 {
			t.Fatalf("step %d did not grow the west basin during the search: %+v", step, e.Changes)
		}
	}
	for _, tc := range []struct {
		name   string
		reopen bool
		parts  int
	}{{"disconnected", false, 2}, {"reconnected", true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			a := s.Clone()
			b := requireRestores(t, a, "mid-search under input")
			if tc.reopen {
				clearCell(t, a, gate)
				clearCell(t, b, gate)
			}
			for step := 6; step <= 32; step++ {
				e1, e2 := checkStep(a), checkStep(b)
				if eventsJSON(t, e1.Events) != eventsJSON(t, e2.Events) || hash(t, a) != hash(t, b) {
					t.Fatalf("restored continuation differs at step %d", step)
				}
				if tc.reopen && step == 6 && a.volume.At(gate.X, gate.Y, gate.Z) != bt.Water {
					t.Fatal("input did not reconnect the two reached channel ends")
				}
				if len(a.liquids.runs[0].splits) == 0 {
					requireWaterComponents(t, a, tc.parts)
					if tc.reopen && a.liquids.nextBody != 1 {
						t.Fatal("reconnection temporarily published a false split")
					}
					t.Logf("resolved at water step %d", step)
					return
				}
			}
			t.Fatal("search did not resolve through continued input-driven writes")
		})
	}
}
