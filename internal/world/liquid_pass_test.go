package world

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// The dirty-cell pass as a whole (plan 5, Task 6): the settled frontier, a
// valid checkpoint after every commit, determinism, the dirty chunks, the
// level formula, classification without allocation, the index's refusals
// and the chunk budget.

// settledWorld is the Task 6 review's reproduction (fix round 1): a basin
// world where
//   - wb_b is (6,2,10) and (7,2,10) at 1180 mm (90 L);
//   - L = (8,2,10) is air beside it, which a third cell would leave too
//     shallow (W2);
//   - wb_s fills x 9–13, z 8–11 at y3 on stone, at 2000 mm (2,500 L), walled
//     at y3 by stone at x 8 and 14 (z 8–11) and z 7 and 12 (x 9–13); the wall
//     cell l = (8,3,10) stands over L;
//   - n = (6,3,10) is air over wb_b, walled by stone at (5,3,10), (7,3,10),
//     (6,3,11) and (6,3,9).
func settledWorld(t *testing.T) *State {
	t.Helper()
	set := map[Cell]uint16{{6, 2, 10}: bt.Water, {7, 2, 10}: bt.Water, {8, 2, 10}: air}
	for x := 9; x <= 13; x++ {
		for z := 8; z <= 11; z++ {
			set[Cell{x, 3, z}] = bt.Water
		}
		set[Cell{x, 3, 7}], set[Cell{x, 3, 12}] = bt.Stone, bt.Stone
	}
	for z := 8; z <= 11; z++ {
		set[Cell{8, 3, z}], set[Cell{14, 3, z}] = bt.Stone, bt.Stone
	}
	for _, c := range []Cell{{5, 3, 10}, {7, 3, 10}, {6, 3, 11}, {6, 3, 9}} {
		set[c] = bt.Stone
	}
	return liquidWorld(t, basinCells(set), []contracts.WaterBody{
		pool("wb_b", Cell{6, 2, 10}, nil, []int32{0, 0, 2}, 1180),
		pool("wb_s", Cell{9, 3, 8}, nil, []int32{0, 0, 0, 20}, 2000),
	})
}

// TestSettledFrontierIsCarried (G1, I10; the Task 6 review's Important 1):
// clearing (6,3,9) dirties n, which the pass settles first as no frontier.
// Clearing l opens wb_s over L: its pour and the merges that follow end with
// wb_s holding wb_b's cells and 2,590 L at 1922 mm, above n's bottom. The
// rise reaches n only through wb_b's old cells, after n was settled, so n
// must stay dirty for the next step rather than be dropped; it then spreads,
// and the world comes to rest with nothing dirty and only depth waiters.
func TestSettledFrontierIsCarried(t *testing.T) {
	s := settledWorld(t)
	start := finiteLiters(s)
	n := Cell{6, 3, 10}
	clearCell(t, s, Cell{6, 3, 9})
	clearCell(t, s, Cell{8, 3, 10})
	e := flowOf(t, s, stepToWater(t, s))
	if !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_b"}) {
		t.Fatalf("step 1: water %s", jsonOf(t, e.Water))
	}
	if b := bodyOf(t, s, "wb_s"); b.LevelMm != 1922 || *b.VolumeLiters != 2590 {
		t.Fatalf("step 1: wb_s %s", jsonOf(t, b))
	}
	for step := range 6 {
		stepToWater(t, s)
		requireLedger(t, s, start)
		requireIndexMatchesABuild(t, s, fmt.Sprintf("step %d", step+2))
	}
	if f := s.classify(n, waterSpec(t, s)); s.volume.At(n.X, n.Y, n.Z) != bt.Water || f.Kind != notFrontier {
		t.Fatalf("n holds %d and classifies %+v", s.volume.At(n.X, n.Y, n.Z), f)
	}
	// Through n and the cleared (6,3,9), wb_s spreads over the open stone of
	// y3 until a further cell would leave less than 125 mm: 3 cells in y2
	// and 71 in y3 at 1625 mm. The cells beyond wait for depth, which is rest.
	requirePool(t, s, "wb_s", 2590, 1625, map[int]int32{2: 3, 3: 71})
	run := s.liquids.runs[0]
	if len(run.dirty) != 0 || len(run.scans) != 0 || slices.ContainsFunc(run.waiting, func(w liquidWait) bool { return w.Reason != reasonDepth }) {
		t.Fatalf("at rest: dirty %v, waiting %v, scans %v", run.dirty, run.waiting, run.scans)
	}
	noBlocksChanged(t, stepToWater(t, s))
	requireRestores(t, s, "at rest")
}

// TestEveryCommitValidates (review focus 2): with a write budget of 1 the
// pit, the drain, the terrace's drain and the island's enclosed pit take
// several steps, and every state between water steps validates, restores and
// hashes alike.
func TestEveryCommitValidates(t *testing.T) {
	one := LiquidSystem{limits: liquidLimits{Writes: 1}}
	// After every water step the state validates and restores, and the
	// restored copy takes the next step exactly as the original does.
	check := func(t *testing.T, s *State, steps int) {
		t.Helper()
		r := requireRestores(t, s, "the start")
		for step := range steps {
			after := fmt.Sprintf("water step %d", step+1)
			if a, b := eventsJSON(t, stepWaterWith(t, s, one).Events), eventsJSON(t, stepWaterWith(t, r, one).Events); a != b || hash(t, r) != hash(t, s) {
				t.Fatalf("%s: the restored run differs:\n%s\n%s", after, a, b)
			}
			r = requireRestores(t, s, after)
			requireIndexMatchesABuild(t, s, after)
		}
	}
	t.Run("pit", func(t *testing.T) {
		s := workWorld(t)
		pitSteps(t, s, one)
		check(t, s, 3)
		requirePool(t, s, "wb_test", 94, 1376, map[int]int32{2: 1})
	})
	t.Run("drain", func(t *testing.T) {
		s := workWorld(t)
		b := mustSlot(t, s, "wb_test")
		s.applyCells([]cellWrite{{C: Cell{8, 3, 10}, M: bt.Water, Body: b}})
		check(t, s, 2)
		if s.volume.At(8, 3, 10) != air {
			t.Fatal("the cell above the level did not drain")
		}
	})
	// The Task 6 review's Important 2: a column of two drains in ascending
	// order, so the first step strands the upper cell behind a pending seed,
	// and every save until it drains validates.
	t.Run("disconnecting drain", func(t *testing.T) {
		s := workWorld(t)
		b := mustSlot(t, s, "wb_test")
		s.applyCells([]cellWrite{{C: Cell{8, 3, 10}, M: bt.Water, Body: b}, {C: Cell{8, 4, 10}, M: bt.Water, Body: b}})
		check(t, s, 3)
		// The pool's cell, the anchor's part, is the part the search exhausts
		// first: it becomes wb_f000001 with the 100 L, and wb_test keeps the
		// stranded cell, which drains empty (B1).
		w := s.volume.Water()
		if s.volume.At(8, 3, 10) != air || s.volume.At(8, 4, 10) != air || len(w) != 1 || w[0].ID != "wb_f000001" || *w[0].VolumeLiters != 100 || len(w[0].Pending) != 0 {
			t.Fatalf("the column did not drain: %s", jsonOf(t, w))
		}
	})
	// Review focus 2 itself: wb_t spills to 1875 mm at its first step, and
	// its 5 cells in y4 now lie above the level; one write a step drains them
	// one by one, so each save in between holds cells above the level.
	t.Run("terrace mid-drain", func(t *testing.T) {
		s := terraceWorld(t)
		for left := int32(4); left >= 0; left-- {
			check(t, s, 1)
			b := bodyOf(t, s, "wb_t")
			if got := s.liquids.index.layers(mustSlot(t, s, "wb_t"))[4]; got != left || b.LevelMm != 1875 {
				t.Fatalf("wb_t holds %d cells in y4 at %d mm, want %d at 1875", got, b.LevelMm, left)
			}
		}
		requirePool(t, s, "wb_t", 375, 1875, map[int]int32{3: 4})
	})
	t.Run("island pit", func(t *testing.T) {
		if testing.Short() {
			t.Skip("island restores")
		}
		s := islandState(t)
		placeCreature(t, s, "ent_000001", Cell{269, 28, 114})
		digCell(t, s, one, "ent_000001", Cell{268, 26, 114})
		digCell(t, s, one, "ent_000001", Cell{268, 27, 114})
		check(t, s, 3)
		if b := bodyOf(t, s, "wb_river_13"); len(s.volume.Water()) != 7 || b.Anchor != blockPos(268, 28, 114) {
			t.Fatalf("body list %s", jsonOf(t, s.volume.Water()))
		}
	})
}

// pitScript runs the pit scenario for ticks ticks from tick 0 with commands
// at fixed ticks, recording each tick's hash, events and block fingerprint.
func pitScript(t *testing.T, s *State, ticks int) (hashes, events, prints []string) {
	t.Helper()
	dig := func(c Cell, at contracts.Tick) contracts.ActionCommand {
		return contracts.ActionCommand{CommandID: contracts.CommandID(fmt.Sprintf("cmd_dig%03d%03d%03d", c.X, c.Y, c.Z)), WorldID: s.WorldID, CreatureID: "ent_000001",
			Issuer: contracts.CommandIssuerTestScript, ObservedTick: at, ExpiresAtTick: at + 10, Action: digAction(int64(c.X), int64(c.Y), int64(c.Z))}
	}
	for range ticks {
		switch s.Tick {
		case 1:
			s.SubmitAction(dig(Cell{9, 1, 10}, 1), &StepOutput{})
		case 70:
			s.SubmitAction(dig(Cell{9, 2, 10}, 70), &StepOutput{})
		}
		out := stepLiquids(s)
		hashes = append(hashes, hash(t, s))
		events = append(events, eventsJSON(t, out.Events))
		prints = append(prints, s.BlocksFingerprint())
	}
	return hashes, events, prints
}

// TestWaterDeterminism (G5): the same seed gives the same hash and events on
// every tick of the pit scenario; another seed moves only the RNG, so the
// events and blocks agree while the hashes differ.
func TestWaterDeterminism(t *testing.T) {
	h1, e1, p1 := pitScript(t, workWorld(t), 160)
	h2, e2, p2 := pitScript(t, workWorld(t), 160)
	if !slices.Equal(h1, h2) || !slices.Equal(e1, e2) || !slices.Equal(p1, p2) {
		t.Fatal("the same seed gave two histories")
	}
	if !slices.ContainsFunc(e1, func(e string) bool { return strings.Contains(e, `"wb_f000001"`) }) {
		t.Fatal("the scenario never poured")
	}
	h3, e3, p3 := pitScript(t, workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Seed++ }), 160)
	if !slices.Equal(e1, e3) || !slices.Equal(p1, p3) {
		t.Fatal("another seed changed the events or the blocks")
	}
	for i := range h1 {
		if h1[i] == h3[i] {
			t.Fatalf("tick %d: another seed kept the hash", i+1)
		}
	}
}

// dirtyWorld is a liquidWorld (2 × 2 × 2 chunks) whose pool wb_p spans
// chunks 0 and 1 in chunk layer 0 (y15) and chunk 5 in chunk layer 1 (y16).
func dirtyWorld(t *testing.T) *State {
	t.Helper()
	cells := map[Cell]uint16{{15, 15, 15}: bt.Water, {16, 15, 15}: bt.Water, {16, 16, 15}: bt.Water}
	return liquidWorld(t, cells, []contracts.WaterBody{pool("wb_p", Cell{15, 15, 15}, nil, append(make([]int32, 15), 2, 1), 8200)})
}

// TestDirtyListsWaitersAndScans (the Task 5 review's Minor 2): Dirty lists
// the chunks of creature and cap waiters but not of depth waiters, and a
// scan of a layer lists only the body's chunks in that layer's chunk layer.
func TestDirtyListsWaitersAndScans(t *testing.T) {
	s := dirtyWorld(t)
	x, run := s.liquids.index, &s.liquids.runs[0]
	if got := x.chunkOf(Cell{16, 16, 15}); got != 5 {
		t.Fatalf("(16,16,15) is in chunk %d", got)
	}
	run.waiting = []liquidWait{
		{Cell: int64(x.index(Cell{1, 3, 17})), Reason: reasonCreature}, // chunk 2
		{Cell: int64(x.index(Cell{17, 3, 17})), Reason: reasonDepth},   // chunk 3
		{Cell: int64(x.index(Cell{1, 20, 1})), Reason: reasonCap},      // chunk 4
	}
	slices.SortFunc(run.waiting, func(a, b liquidWait) int { return int(a.Cell - b.Cell) })
	for _, c := range []struct {
		layer int64
		want  []int
	}{{15, []int{0, 1, 2, 4}}, {16, []int{2, 4, 5}}} {
		run.scans = []liquidScan{{Body: "wb_p", Layer: c.layer}}
		if got := (LiquidSystem{}).Dirty(s); !slices.Equal(got, c.want) {
			t.Fatalf("a scan of layer %d: dirty chunks %v, want %v", c.layer, got, c.want)
		}
	}
}

// TestLevelWithMatchesLevelOf: classify's allocation-free level with one more
// cell equals LevelOf over a copy of the counts with that cell added.
func TestLevelWithMatchesLevelOf(t *testing.T) {
	r := NewRand(5)
	for range 2000 {
		counts := make([]int32, 8)
		for y := range counts {
			if r.Float64() < 0.4 {
				counts[y] = int32(r.Float64() * 6)
			}
		}
		y := int(r.Float64() * 8)
		liters := int64(r.Float64() * 4000)
		plus := slices.Clone(counts)
		plus[y]++
		if got, want := levelWith(-8000, counts, y, liters), blocks.LevelOf(-8000, plus, liters); got != want {
			t.Fatalf("levelWith(%v, %d, %d) = %d, LevelOf gives %d", counts, y, liters, got, want)
		}
	}
}

// TestClassifyAllocatesNothing (the Task 3 review's Minor 7): a pool's
// spread decision copies no layers.
func TestClassifyAllocatesNothing(t *testing.T) {
	s := workWorld(t)
	clearCell(t, s, Cell{9, 2, 10})
	spec := waterSpec(t, s)
	s.liquids.feet = s.creatureFeet()
	defer func() { s.liquids.feet = nil }()
	if f := s.classify(Cell{9, 2, 10}, spec); f.Kind != spreads {
		t.Fatalf("classify %+v", f)
	}
	if n := testing.AllocsPerRun(100, func() { s.classify(Cell{9, 2, 10}, spec) }); n != 0 {
		t.Fatalf("classify allocates %v times", n)
	}
}

// requirePanics runs f and checks it panics with a message holding want.
func requirePanics(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		r := recover()
		if r == nil || !strings.Contains(fmt.Sprint(r), want) {
			t.Fatalf("panic %v, want one holding %q", r, want)
		}
	}()
	f()
}

// TestIndexRefusesBodyMistakes (the Task 3 review's Minor 8, the Task 4
// review's Minor 3): removing a body that holds cells, adding a duplicate ID
// and relabelling a liquid cell through applyCells all panic.
func TestIndexRefusesBodyMistakes(t *testing.T) {
	s := basinWorld(t, basinPool{"wb_a", 4, 4, 1400}, basinPool{"wb_b", 6, 6, 1400})
	x := s.liquids.index
	a, b := mustSlot(t, s, "wb_a"), mustSlot(t, s, "wb_b")
	requirePanics(t, "holds cells", func() { x.removeBody(a) })
	requirePanics(t, "already", func() { x.addBody("wb_b", contracts.WaterBodyKindPool, bt.Water, 0, 0, Cell{1, 2, 1}) })
	requirePanics(t, "names body wb_b", func() { s.applyCells([]cellWrite{{C: Cell{4, 2, 10}, M: bt.Water, Body: b}}) })
}

// TestChunkBudgetCarriesTheWrite (W9, I31): with one chunk a step, wb_p's
// spread into (13,2,10), in chunk 0, is written, and its spread into
// (16,2,10), across the chunk edge, is refused, stays dirty and is written
// at the next step.
func TestChunkBudgetCarriesTheWrite(t *testing.T) {
	s := liquidWorld(t, basinCells(map[Cell]uint16{{14, 2, 10}: bt.Water, {15, 2, 10}: bt.Water}),
		[]contracts.WaterBody{pool("wb_p", Cell{14, 2, 10}, nil, []int32{0, 0, 2}, 1400)})
	one := LiquidSystem{limits: liquidLimits{Chunks: 1}}
	clearCell(t, s, Cell{13, 2, 10})
	clearCell(t, s, Cell{16, 2, 10})
	x := s.liquids.index
	if x.chunkOf(Cell{13, 2, 10}) == x.chunkOf(Cell{16, 2, 10}) {
		t.Fatal("the two cells share a chunk")
	}
	e := flowOf(t, s, stepWaterWith(t, s, one))
	if len(e.Changes) != 1 || e.Changes[0].B != blockPos(13, 2, 10) || s.volume.At(16, 2, 10) != air {
		t.Fatalf("step 1: changes %s", jsonOf(t, e.Changes))
	}
	if _, found := slices.BinarySearch(s.liquids.runs[0].dirty, x.index(Cell{16, 2, 10})); !found {
		t.Fatalf("(16,2,10) is not carried: dirty %v", s.liquids.runs[0].dirty)
	}
	requireRestores(t, s, "the refused write")
	e = flowOf(t, s, stepWaterWith(t, s, one))
	if e.Changes[0].B != blockPos(16, 2, 10) || e.Changes[0].To != "water" {
		t.Fatalf("step 2: changes %s", jsonOf(t, e.Changes))
	}
	requirePool(t, s, "wb_p", 200, 1200, map[int]int32{2: 4})
}
