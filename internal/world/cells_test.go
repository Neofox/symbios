package world

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// writeCell writes material m at c through applyCells, naming no body, and
// returns its changes.
func writeCell(s *State, c Cell, m uint16) []contracts.BlockCellChange {
	return s.applyCells([]cellWrite{{C: c, M: m}})
}

// writeOrphan writes liquid m at c in no body, which only the navigation
// tests need, on worlds with no bodies. applyCells refuses such a write
// (I19), so it writes the volume and refreshes the pages applyCells would.
func writeOrphan(s *State, c Cell, m uint16) {
	s.volume.Set(c.X, c.Y, c.Z, m)
	s.refreshPages(pagesOfWrites(s, []Cell{c}))
}

// requireIndexMatchesABuild compares the state's liquid index, lips excluded
// (I15, M8), with a fresh build from its volume.
func requireIndexMatchesABuild(t testing.TB, s *State, after string) {
	t.Helper()
	fresh, err := buildLiquidIndex(s.volume, s.bundle.liquidSpecs)
	if err != nil {
		t.Fatalf("%s: %v", after, err)
	}
	if d := indexDiff(s.liquids.index, fresh); d != "" {
		t.Fatalf("%s: the liquid index's %s differs from a build", after, d)
	}
}

// pagesOfWrites is the navigation pages a write at each of cells can
// change, distinct and ascending: a feet cell sees its floor and its own
// layer and the three above, so a write reaches its column from three layers
// down (never below 1) to one up.
func pagesOfWrites(s *State, cells []Cell) []int {
	_, h, _ := s.volume.Size()
	var pages []int
	for _, c := range cells {
		for y := max(c.Y-3, 1); y <= min(c.Y+1, h-1); y++ {
			pages = append(pages, s.volume.ChunkOf(c.X, y, c.Z))
		}
	}
	slices.Sort(pages)
	return slices.Compact(pages)
}

// TestApplyCellsMatchesOneByOne writes 64 cells over the island in one batch
// and one at a time: 40 cells anywhere outside the water, of air, dirt, stone
// or grass, and 12 pairs over the sea's surface, sea water at y17 and dirt on
// it at y18 that only this water wets, in either order.
func TestApplyCellsMatchesOneByOne(t *testing.T) {
	base := islandState(t)
	v, x := base.volume, base.liquids.index
	sea, _ := x.slotOf("wb_sea")
	sx, sy, sz := v.Size()
	r := NewRand(5)
	seen := map[Cell]bool{}
	var writes []cellWrite
	free := func(c Cell) bool { return !seen[c] && v.At(c.X, c.Y, c.Z) == air }
	for len(writes) < 40 {
		c := Cell{r.IntN(sx), r.IntN(sy), r.IntN(sz)}
		m := []uint16{bt.Air, bt.Dirt, bt.Stone, bt.Grass}[r.IntN(4)]
		if seen[c] || v.At(c.X, c.Y, c.Z) == m || v.Category(v.At(c.X, c.Y, c.Z)) == contracts.BlockCategoryFluid {
			continue
		}
		seen[c] = true
		writes = append(writes, cellWrite{C: c, M: m})
	}
	for pair := 0; len(writes) < 64; {
		water := Cell{r.IntN(sx), 17, r.IntN(sz)}
		dirt := Cell{water.X, 18, water.Z}
		if x.slotAt(Cell{water.X, 16, water.Z}) != sea || !free(water) || !free(dirt) {
			continue
		}
		seen[water], seen[dirt] = true, true
		first, second := cellWrite{C: water, M: bt.Water, Body: sea}, cellWrite{C: dirt, M: bt.Dirt}
		if pair%2 == 1 { // the dirt first, so its water flips it when written alone
			first, second = second, first
		}
		writes = append(writes, first, second)
		pair++
	}

	batch, single := base.Clone(), base.Clone()
	changes := batch.applyCells(writes)
	var cells []Cell
	singleFlips := 0
	for _, w := range writes {
		got := single.applyCells([]cellWrite{w})
		if len(got) < 1 || got[0].B != posOf(w.C) {
			t.Fatalf("writing %+v alone: %+v", w, got)
		}
		singleFlips += len(got) - 1
		cells = append(cells, w.C)
	}
	// Each of the 6 dirt cells written before its water is wetted by that
	// water's write, a wet-only flip when written alone. No other wettable
	// cell touches the new water.
	if singleFlips != 6 {
		t.Fatalf("the single writes flip %d wet bits, want 6", singleFlips)
	}
	if batch.volume.Fingerprint() != single.volume.Fingerprint() {
		t.Fatal("the batch's volume differs from the single writes'")
	}
	for i := range batch.volume.ChunkCount() {
		if batch.volume.ChunkFingerprint(i) != single.volume.ChunkFingerprint(i) {
			t.Fatalf("chunk %d's fingerprint differs", i)
		}
	}
	if !reflect.DeepEqual(batch.index, single.index) {
		t.Fatal("the batch's navigation pages differ from the single writes'")
	}
	if want := pagesOfWrites(base, cells); batch.indexUpdates != len(want) {
		t.Fatalf("indexUpdates %d, want %d distinct pages", batch.indexUpdates, len(want))
	}
	if !reflect.DeepEqual(batch.index, batch.bundle.buildIndex(batch.volume, batch.static, batch.ice)) {
		t.Fatal("the batch's navigation index differs from a full rebuild")
	}
	if d := indexDiff(batch.liquids.index, single.liquids.index); d != "" {
		t.Fatalf("the batch's liquid index differs at %s", d)
	}
	requireIndexMatchesABuild(t, batch, "the batch")

	// The changes: each write in order, then the wet-only flips ascending.
	if len(changes) < len(writes) {
		t.Fatalf("%d changes for %d writes", len(changes), len(writes))
	}
	rules := base.bundle.manifest.Blocks.Materials
	for i, w := range writes {
		ch, c := changes[i], w.C
		wantBody := (*contracts.WaterBodyID)(nil)
		if w.Body != 0 {
			id := x.idOf(w.Body)
			wantBody = &id
		}
		if ch.B != posOf(c) || ch.From != rules[v.At(c.X, c.Y, c.Z)].Slug || ch.To != rules[w.M].Slug ||
			ch.Wet != batch.volume.Wet(c.X, c.Y, c.Z) || !reflect.DeepEqual(ch.Body, wantBody) {
			t.Fatalf("change %d is %+v for write %+v", i, ch, w)
		}
		if w.M == bt.Dirt && c.Y == 18 && !ch.Wet {
			t.Fatalf("dirt %v on new water is dry", c)
		}
	}
	// In the batch those 6 dirt cells are written cells, whose own changes
	// carry their bits, so the batch has no wet-only change.
	// TestApplyCellsWetFlipsAscend pins the order of wet-only changes.
	if flips := changes[len(writes):]; len(flips) != 0 {
		t.Fatalf("the batch lists wet-only changes %+v", flips)
	}
}

// TestApplyCellsKeepsContactWetness: wb_test's water written into the dug
// (9, 2, 10) wets the dirt under it and the dirt (9, 2, 9) beside it, and
// leaves the stone (10, 2, 10) dry.
func TestApplyCellsKeepsContactWetness(t *testing.T) {
	s := workWorld(t)
	pool, _ := s.liquids.index.slotOf("wb_test")
	c := Cell{9, 2, 10}
	if got := writeCell(s, c, air); !reflect.DeepEqual(got, []contracts.BlockCellChange{{B: posOf(c), From: "stone", To: "air"}}) {
		t.Fatalf("digging %v: %+v", c, got)
	}
	id := contracts.WaterBodyID("wb_test")
	want := []contracts.BlockCellChange{
		{B: posOf(c), From: "air", To: "water", Wet: false, Body: &id},
		{B: blockPos(9, 1, 10), From: "dirt", To: "dirt", Wet: true}, // volume index 1353
		{B: blockPos(9, 2, 9), From: "dirt", To: "dirt", Wet: true},  // 2345
	}
	if got := s.applyCells([]cellWrite{{C: c, M: bt.Water, Body: pool}}); !reflect.DeepEqual(got, want) {
		t.Fatalf("water at %v: %s, want %s", c, jsonOf(t, got), jsonOf(t, want))
	}
	if s.volume.Wet(10, 2, 10) || s.volume.At(10, 2, 10) != bt.Stone || !s.contactWet(Cell{10, 2, 10}) {
		t.Fatal("the stone (10, 2, 10) beside the water is wet, or the water is not beside it")
	}
	if !s.volume.Wet(9, 1, 10) || !s.volume.Wet(9, 2, 9) || s.liquids.index.slotAt(c) != pool {
		t.Fatal("the volume or the index lost the write")
	}
	requireIndexMatchesABuild(t, s, "the water write")
	// And the water leaving dries them again.
	want = []contracts.BlockCellChange{
		{B: posOf(c), From: "water", To: "air"},
		{B: blockPos(9, 1, 10), From: "dirt", To: "dirt", Wet: false},
		{B: blockPos(9, 2, 9), From: "dirt", To: "dirt", Wet: false},
	}
	if got := writeCell(s, c, air); !reflect.DeepEqual(got, want) {
		t.Fatalf("draining %v: %s, want %s", c, jsonOf(t, got), jsonOf(t, want))
	}
	requireIndexMatchesABuild(t, s, "the drain")
}

// TestApplyCellsWetFlipsAscend: wet-only changes follow the writes in
// ascending volume index (W11), whatever order the writes and their faces
// (−X, +X, −Y, +Y, −Z, +Z) meet them in. Two one-cell pools on stone:
//   - wb_a at (4, 2, 4). Water written at (5, 2, 4) wets the dirt (6, 2, 4) on
//     its +X face (index 2182) before the dirt (5, 1, 4) on its −Y face
//     (1157).
//   - wb_b at (10, 2, 10). Two water writes in descending index order,
//     (10, 2, 11) then (10, 2, 9), wet the dirt (10, 2, 12) (2442) before the
//     dirt (10, 2, 8) (2314).
func TestApplyCellsWetFlipsAscend(t *testing.T) {
	cells := map[Cell]uint16{
		{4, 2, 4}: bt.Water, {6, 2, 4}: bt.Dirt, {5, 1, 4}: bt.Dirt,
		{10, 2, 10}: bt.Water, {10, 2, 12}: bt.Dirt, {10, 2, 8}: bt.Dirt,
	}
	s := liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_a", Cell{4, 2, 4}, nil, []int32{0, 0, 1}, 1400),
		pool("wb_b", Cell{10, 2, 10}, nil, []int32{0, 0, 1}, 1400),
	})
	x := s.liquids.index
	for _, c := range []Cell{{6, 2, 4}, {5, 1, 4}, {10, 2, 12}, {10, 2, 8}} {
		if s.volume.Wet(c.X, c.Y, c.Z) {
			t.Fatalf("the dirt %v starts wet", c)
		}
	}
	if x.index(Cell{6, 2, 4}) != 2182 || x.index(Cell{5, 1, 4}) != 1157 || x.index(Cell{10, 2, 12}) != 2442 || x.index(Cell{10, 2, 8}) != 2314 {
		t.Fatal("the dirt cells' volume indices moved")
	}
	a, b := contracts.WaterBodyID("wb_a"), contracts.WaterBodyID("wb_b")
	wet := func(p contracts.BlockPos) contracts.BlockCellChange {
		return contracts.BlockCellChange{B: p, From: "dirt", To: "dirt", Wet: true}
	}
	for _, tc := range []struct {
		name   string
		writes []cellWrite
		want   []contracts.BlockCellChange
	}{
		{"faces", []cellWrite{{C: Cell{5, 2, 4}, M: bt.Water, Body: mustSlot(t, s, a)}}, []contracts.BlockCellChange{
			{B: blockPos(5, 2, 4), From: "air", To: "water", Body: &a},
			wet(blockPos(5, 1, 4)), wet(blockPos(6, 2, 4)),
		}},
		{"writes", []cellWrite{{C: Cell{10, 2, 11}, M: bt.Water, Body: mustSlot(t, s, b)}, {C: Cell{10, 2, 9}, M: bt.Water, Body: mustSlot(t, s, b)}}, []contracts.BlockCellChange{
			{B: blockPos(10, 2, 11), From: "air", To: "water", Body: &b},
			{B: blockPos(10, 2, 9), From: "air", To: "water", Body: &b},
			wet(blockPos(10, 2, 8)), wet(blockPos(10, 2, 12)),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := s.applyCells(tc.writes); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("changes %s, want %s", jsonOf(t, got), jsonOf(t, tc.want))
			}
			requireIndexMatchesABuild(t, s, tc.name)
		})
	}
}

// TestBuildDirtOnThePoolIsWet fixes plan 4's dry dirt built on a pool: dirt
// built on wb_test, held by stone at (9, 3, 10), is wet in its event and in the
// volume, and the world passes ValidateWorld and restores from a checkpoint.
func TestBuildDirtOnThePoolIsWet(t *testing.T) {
	s := workWorld(t)
	writeCell(s, Cell{9, 3, 10}, bt.Stone) // water supports no block
	setItems(t, s, "ent_000001", stack("block.dirt", 1))
	c := workCommand(s, "cmd_build0011", buildAction("block.dirt", 8, 3, 10))
	o, out := finishWork(t, s, c)
	requireOutcome(t, o, contracts.ActionStatusCompleted, "")
	chunk := s.volume.ChunkOf(8, 3, 10)
	requireEffects(t, s, out, c, editEvent(contracts.BlockChangeCauseBuild,
		contracts.BlockCellChange{B: blockPos(8, 3, 10), From: "air", To: "dirt", Wet: true},
		chunk, referenceChunk(t, s, chunk, map[Cell]uint16{{9, 3, 10}: bt.Stone, {8, 3, 10}: bt.Dirt})), change("block.dirt", -1, 0))
	if !s.volume.Wet(8, 3, 10) {
		t.Fatal("the built dirt is dry")
	}
	requireIndexRebuilt(t, s)

	w, err := s.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := blocks.ValidateWorld(w, s.bundle.manifest.Blocks); err != nil {
		t.Fatalf("the built world fails ValidateWorld: %v", err)
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil {
		t.Fatalf("the checkpoint after the build does not restore: %v", err)
	}
	if hash(t, r) != hash(t, s) || !r.volume.Wet(8, 3, 10) {
		t.Fatal("the restored world differs")
	}
}

// TestWetFlipAcrossAChunkEdgeIsStamped (review focus 3): wb_edge's water
// written at x = 15 wets the dirt at x = 16, in the next chunk, and the event
// stamps both chunks with their fingerprints after the write.
func TestWetFlipAcrossAChunkEdgeIsStamped(t *testing.T) {
	cells := map[Cell]uint16{{14, 2, 4}: bt.Water, {16, 2, 4}: bt.Dirt}
	bodies := []contracts.WaterBody{pool("wb_edge", Cell{14, 2, 4}, nil, []int32{0, 0, 1}, 1400)}
	s := liquidWorld(t, cells, bodies)
	edge, _ := s.liquids.index.slotOf("wb_edge")
	if s.volume.Wet(16, 2, 4) {
		t.Fatal("the dirt at x = 16 starts wet")
	}
	at := Cell{15, 2, 4}
	changes := s.applyCells([]cellWrite{{C: at, M: bt.Water, Body: edge}})
	id := contracts.WaterBodyID("wb_edge")
	want := []contracts.BlockCellChange{
		{B: posOf(at), From: "air", To: "water", Body: &id},
		{B: blockPos(16, 2, 4), From: "dirt", To: "dirt", Wet: true},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes %s, want %s", jsonOf(t, changes), jsonOf(t, want))
	}
	e := s.blocksChanged(contracts.BlockChangeCauseFlow, changes, nil)
	// The reference: the same cells built from scratch, wet by contact.
	cells[at] = bt.Water
	r := s.bundle.manifest.Blocks
	fill := liquidFill(cells)
	ref := bt.World(r, fill, bt.ContactWet(r, fill), bodies)
	fp := func(i int) string {
		for _, ch := range ref.Chunks {
			if ch.I == int64(i) {
				return ch.Fingerprint
			}
		}
		return blocks.AirFingerprint()
	}
	left, right := s.volume.ChunkOf(15, 2, 4), s.volume.ChunkOf(16, 2, 4)
	if left == right {
		t.Fatal("x = 15 and x = 16 share a chunk")
	}
	stamps := []contracts.BlockChunkStamp{{C: int64(left), Fingerprint: fp(left)}, {C: int64(right), Fingerprint: fp(right)}}
	if !reflect.DeepEqual(e.Chunks, stamps) {
		t.Fatalf("stamps %+v, want %+v", e.Chunks, stamps)
	}
	wireDraft(t, s, EventDraft{Payload: contracts.WorldEventPayload{BlocksChangedEvent: &e}})
	requireIndexMatchesABuild(t, s, "the write")
}

// lakeColumns lists, by z then x, the lake's columns whose top liquid cell is
// at y27 inside the main body: the lake at y26 under it and under each of its
// four neighbours, and air at y28 over it. Removing such a top cell, or adding
// water over it, keeps every lake cell reachable from the anchor.
func lakeColumns(s *State) []Cell {
	x := s.liquids.index
	lake, _ := x.slotOf("wb_lake")
	sx, _, sz := s.volume.Size()
	var out []Cell
	for z := range sz {
		for cx := range sx {
			if y, b := x.top(cx, z); y != 27 || b != lake || s.volume.At(cx, 28, z) != air {
				continue
			}
			ok := true
			for _, d := range []Cell{{}, {X: -1}, {X: 1}, {Z: -1}, {Z: 1}} {
				ok = ok && x.slotAt(Cell{cx + d.X, 26, z + d.Z}) == lake
			}
			if ok {
				out = append(out, Cell{cx, 27, z})
			}
		}
	}
	return out
}

// TestApplyCellsKeepsTheIndex writes 32 cells of the lake's surface in four
// batches: 16 of lake water at y28 over a top cell, each a new column top, and
// 16 of air over a top cell at y27, each handing the top to y26. After each
// batch the index, lips excluded (I15, M8), equals a build from the volume.
func TestApplyCellsKeepsTheIndex(t *testing.T) {
	s := islandState(t)
	x := s.liquids.index
	lake, _ := x.slotOf("wb_lake")
	columns := lakeColumns(s)
	if len(columns) < 32 {
		t.Fatalf("%d lake columns", len(columns))
	}
	stride := len(columns) / 32
	var writes []cellWrite
	for k := range 32 {
		c := columns[k*stride]
		if k%2 == 0 {
			writes = append(writes, cellWrite{C: Cell{c.X, 28, c.Z}, M: bt.Water, Body: lake})
		} else {
			writes = append(writes, cellWrite{C: c, M: air})
		}
	}
	water := s.volume.Water()
	for batch := range 4 {
		changes := s.applyCells(writes[batch*8 : batch*8+8])
		for i, ch := range changes {
			if i < 8 && ch.B != posOf(writes[batch*8+i].C) || i >= 8 && ch.From != ch.To {
				t.Fatalf("batch %d: change %d is %+v", batch, i, ch)
			}
		}
		requireIndexMatchesABuild(t, s, fmt.Sprintf("batch %d", batch))
	}
	for _, w := range writes {
		if y, b := x.top(w.C.X, w.C.Z); b != lake || (w.M == air) != (y == 26) || (w.M == bt.Water) != (y == 28) {
			t.Fatalf("after %+v the column's top is (%d, %d)", w, y, b)
		}
	}
	if !reflect.DeepEqual(s.volume.Water(), water) {
		t.Fatal("applyCells changed the body list")
	}
}

// TestApplyCellsInACloneLeavesTheOriginal (Task 3 review, Minor 3) writes a
// column's top liquid cell in a clone, both ways: it removes the lake's top
// (348, 27, 154), and adds a new top over it. The original keeps its top, its
// chunk column and its counts.
func TestApplyCellsInACloneLeavesTheOriginal(t *testing.T) {
	s := islandState(t)
	x := s.liquids.index
	lake, _ := x.slotOf("wb_lake")
	c := Cell{348, 27, 154}
	if y, b := x.top(c.X, c.Z); y != 27 || b != lake || s.volume.At(c.X, 28, c.Z) != air {
		t.Fatalf("top(348, 154) = (%d, %d), or y28 is not air", y, b)
	}
	col := (c.X >> 4) + x.nx*(c.Z>>4)
	cols, counts := x.columns[col], slices.Clone(x.columns[col].counts)
	for _, w := range []cellWrite{{C: c, M: air}, {C: Cell{c.X, 28, c.Z}, M: bt.Water, Body: lake}} {
		clone := s.Clone()
		clone.applyCells([]cellWrite{w})
		if y, b := x.top(c.X, c.Z); y != 27 || b != lake || x.columns[col] != cols || !slices.Equal(x.columns[col].counts, counts) || x.slotAt(c) != lake {
			t.Fatalf("writing %+v in a clone changed the original's top or counts", w)
		}
		y, _ := clone.liquids.index.top(c.X, c.Z)
		if want := map[uint16]int{air: 26, bt.Water: 28}[w.M]; y != want {
			t.Fatalf("writing %+v: the clone's top is y%d, want y%d", w, y, want)
		}
		if clone.liquids.index.columns[col] == cols {
			t.Fatal("the clone wrote the shared chunk column")
		}
		requireIndexMatchesABuild(t, clone, "the clone's write")
	}
	if s.volume.At(c.X, c.Y, c.Z) != bt.Water || s.volume.At(c.X, 28, c.Z) != air {
		t.Fatal("a clone's write reached the original's volume")
	}
	requireIndexMatchesABuild(t, s, "the clones' writes")
}

// TestSetWaterKeepsTheIndexCache (Task 3 review, Minor 4): a new body list
// written through setWater, the lake lowered and the pond raised, reaches the
// index's cached levels and litres, so the index equals a build; a clone's
// list leaves the original's cache; and a list that does not name exactly the
// index's bodies is refused.
func TestSetWaterKeepsTheIndexCache(t *testing.T) {
	s := islandState(t)
	before := s.volume.Water()
	clone := s.Clone()
	bodies := clone.volume.Water()
	changed := map[contracts.WaterBodyID]int64{"wb_lake": 5500, "wb_pond": 2700}
	for i, b := range bodies {
		if level, ok := changed[b.ID]; ok {
			counts := clone.liquids.index.layers(mustSlot(t, clone, b.ID))
			liters := blocks.LitersAt(clone.liquids.index.baseMm, counts, level)
			bodies[i].LevelMm, bodies[i].VolumeLiters = level, &liters
		}
	}
	clone.setWater(bodies)
	requireIndexMatchesABuild(t, clone, "setWater")
	x := clone.liquids.index
	for id, level := range changed {
		if b := mustSlot(t, clone, id); x.levelOf(b) != level || x.litersOf(b) != blocks.LitersAt(x.baseMm, x.layers(b), level) {
			t.Fatalf("%s caches %d mm, %d L", id, x.levelOf(b), x.litersOf(b))
		}
	}
	if !reflect.DeepEqual(s.volume.Water(), before) || s.liquids.index.levelOf(mustSlot(t, s, "wb_lake")) != 5625 {
		t.Fatal("a clone's setWater changed the original")
	}
	requireIndexMatchesABuild(t, s, "the clone's setWater")
	for _, bad := range []struct {
		name string
		list []contracts.WaterBody
	}{
		{"a body missing", bodies[1:]},
		{"an unknown body", append(slices.Clone(bodies[1:]), pool("wb_zz", Cell{}, nil, nil, 0))},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("%s: setWater accepted the list", bad.name)
				}
			}()
			clone.Clone().setWater(bad.list)
		}()
	}
}

func mustSlot(t testing.TB, s *State, id contracts.WaterBodyID) bodySlot {
	t.Helper()
	b, ok := s.liquids.index.slotOf(id)
	if !ok {
		t.Fatalf("no body %s", id)
	}
	return b
}

// seaSurface is 1,024 air cells at y17 over the sea's surface in the island's
// corner, 64 in each of 16 chunks (every other column of the 4 × 4 chunk
// columns at x, z < 64).
func seaSurface(t testing.TB, s *State) []Cell {
	t.Helper()
	sea, _ := s.liquids.index.slotOf("wb_sea")
	var out []Cell
	for z := 0; z < 64; z += 2 {
		for x := 0; x < 64; x += 2 {
			if s.liquids.index.slotAt(Cell{x, 16, z}) != sea || s.volume.At(x, 17, z) != air {
				t.Fatalf("(%d, 17, %d) is not air over the sea", x, z)
			}
			out = append(out, Cell{x, 17, z})
		}
	}
	return out
}

// BenchmarkApplyCells1024 times one batch of 1,024 sea water writes over 16
// chunks (32 navigation pages, as y17 sees the page under it), with the
// event's chunk stamps, on a clone of the island state per iteration.
func BenchmarkApplyCells1024(b *testing.B) {
	s := islandState(b)
	sea, _ := s.liquids.index.slotOf("wb_sea")
	writes := make([]cellWrite, 0, 1024)
	for _, c := range seaSurface(b, s) {
		writes = append(writes, cellWrite{C: c, M: bt.Water, Body: sea})
	}
	var chunks, pages int
	for b.Loop() {
		clone := s.Clone()
		e := clone.blocksChanged(contracts.BlockChangeCauseFlow, clone.applyCells(writes), nil)
		chunks, pages = len(e.Chunks), clone.indexUpdates
	}
	if chunks != 16 || pages != 32 {
		b.Fatalf("%d chunks, %d pages", chunks, pages)
	}
}
