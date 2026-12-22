package world

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world/ckpttest"
)

// liquidWorld is a 32³ volume at the origin with 0.5 m blocks: bedrock at y0,
// stone at y1, air above, with the cells of cells over it and the given
// bodies. It has no entities.
func liquidWorld(t testing.TB, cells map[Cell]uint16, bodies []contracts.WaterBody) *State {
	t.Helper()
	m, cat := flatInputs(32)
	fill := liquidFill(cells)
	w := bt.World(m.Blocks, fill, bt.ContactWet(m.Blocks, fill), bodies)
	w.WorldID = m.WorldID
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// liquidFill fills liquidWorld: cells over bedrock at y0, stone at y1 and
// air above.
func liquidFill(cells map[Cell]uint16) func(x, y, z int) uint16 {
	return func(x, y, z int) uint16 {
		if m, ok := cells[Cell{x, y, z}]; ok {
			return m
		}
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Stone
		}
		return bt.Air
	}
}

// pool is a pool body with the given anchor and pending seeds whose level
// over counts (cells per layer) is levelMm, at a volume origin of 0.
func pool(id contracts.WaterBodyID, anchor Cell, pending []Cell, counts []int32, levelMm int64) contracts.WaterBody {
	liters := blocks.LitersAt(0, counts, levelMm)
	b := contracts.WaterBody{ID: id, Kind: contracts.WaterBodyKindPool, Anchor: posOf(anchor), LevelMm: levelMm, VolumeLiters: &liters, Falls: []contracts.WaterFall{}}
	for _, p := range pending {
		b.Pending = append(b.Pending, posOf(p))
	}
	return b
}

func TestLiquidSpecsFromRules(t *testing.T) {
	r := islandBundle(t).manifest.Blocks
	water := liquidSpec{Material: bt.Water, Slug: "water", MinDepthMm: 125, SpillHeadMm: 125, Cap: 625, StepTicks: 5, Wets: true}
	if got := liquidSpecs(r); !slices.Equal(got, []liquidSpec{water}) {
		t.Fatalf("island specs %+v, want %+v", got, []liquidSpec{water})
	}
	r.Materials = append(slices.Clone(r.Materials), contracts.BlockMaterial{Slug: "test_slurry", Category: contracts.BlockCategoryFluid,
		Liquid: &contracts.LiquidRules{MinDepthMm: 250, SpillHeadMm: 250, LipLitersPerTick: 50, StepTicks: 10, Wets: false}})
	slurry := liquidSpec{Material: uint16(len(r.Materials) - 1), Slug: "test_slurry", MinDepthMm: 250, SpillHeadMm: 250, Cap: 500, StepTicks: 10}
	if got := liquidSpecs(r); !slices.Equal(got, []liquidSpec{water, slurry}) {
		t.Fatalf("specs with slurry %+v, want %+v", got, []liquidSpec{water, slurry})
	}
}

// regionsOf floods each body's region from its anchor and pending seeds over
// cells of the anchor's material, independently of the index: cell index →
// body index + 1, and each body's cells per layer and per chunk.
func regionsOf(v *blocks.Volume) (label map[int]int, layers [][]int32, chunks []map[int]int32) {
	sx, sy, sz := v.Size()
	label = map[int]int{}
	index := func(c Cell) int { return c.X + sx*(c.Z+sz*c.Y) }
	for k, b := range v.Water() {
		mine := v.At(int(b.Anchor.X), int(b.Anchor.Y), int(b.Anchor.Z))
		layers = append(layers, make([]int32, sy))
		chunks = append(chunks, map[int]int32{})
		queue := []Cell{cellOf(b.Anchor)}
		for _, p := range b.Pending {
			queue = append(queue, cellOf(p))
		}
		for _, c := range queue {
			label[index(c)] = k + 1
		}
		for head := 0; head < len(queue); head++ {
			c := queue[head]
			layers[k][c.Y]++
			chunks[k][v.ChunkOf(c.X, c.Y, c.Z)]++
			for _, d := range faces {
				n := Cell{c.X + d.X, c.Y + d.Y, c.Z + d.Z}
				if !v.Inside(n.X, n.Y, n.Z) || v.At(n.X, n.Y, n.Z) != mine {
					continue
				}
				if _, seen := label[index(n)]; !seen {
					label[index(n)] = k + 1
					queue = append(queue, n)
				}
			}
		}
	}
	return label, layers, chunks
}

func TestLiquidIndexMatchesRegions(t *testing.T) {
	s := islandState(t)
	x, v := s.liquids.index, s.volume
	sx, _, sz := v.Size()
	label, layers, chunks := regionsOf(v)
	bodies := v.Water()
	slots := make([]bodySlot, len(bodies))
	for k, b := range bodies {
		slot, ok := x.slotOf(b.ID)
		if !ok || x.idOf(slot) != b.ID || x.liquidOf(slot) != bt.Water {
			t.Fatalf("%s: slot %d (%v), id %s, liquid %d", b.ID, slot, ok, x.idOf(slot), x.liquidOf(slot))
		}
		slots[k] = slot
	}
	for i, k := range label {
		c := Cell{i % sx, i / (sx * sz), i / sx % sz}
		if got := x.slotAt(c); got != slots[k-1] {
			t.Fatalf("%v: slot %d, want %d (%s)", c, got, slots[k-1], bodies[k-1].ID)
		}
	}
	// No cell outside the regions carries a slot: the slotted cells number
	// exactly the regions' cells.
	slotted := 0
	for _, ch := range x.chunks {
		if ch == nil {
			continue
		}
		n := 0
		for _, b := range ch.slots {
			if b != 0 {
				n++
			}
		}
		if int32(n) != ch.cells {
			t.Fatalf("a chunk counts %d cells and holds %d", ch.cells, n)
		}
		slotted += n
	}
	// The three sea stacks (plan 6) stand in 210 cells of the sea.
	if slotted != len(label) || len(label) != 283430 {
		t.Fatalf("%d slotted cells, %d region cells, want 283430", slotted, len(label))
	}
	for k, b := range bodies {
		slot := slots[k]
		if !slices.Equal(x.layers(slot), layers[k]) {
			t.Fatalf("%s: layers differ from its region's", b.ID)
		}
		var got []int
		for _, p := range x.chunksOf(slot) {
			if p.Cells != chunks[k][int(p.Chunk)] {
				t.Fatalf("%s: chunk %d counts %d cells, its region %d", b.ID, p.Chunk, p.Cells, chunks[k][int(p.Chunk)])
			}
			got = append(got, int(p.Chunk))
		}
		if len(got) != len(chunks[k]) || !slices.IsSorted(got) {
			t.Fatalf("%s: chunks %v, its region has %d", b.ID, got, len(chunks[k]))
		}
		// The named bodies' chunks are pinned; the drained lowlands' other
		// pools and rills only match their regions (W2.2).
		want, named := map[contracts.WaterBodyID][]int{
			"wb_lake":     {1262, 1263, 1264, 1265, 1266, 1267, 1296, 1297, 1298, 1299, 1300, 1301, 1332, 1333, 1334, 1335, 1336, 1363, 1364, 1365, 1366, 1367, 1368, 1396, 1397, 1398, 1399, 1400},
			"wb_pond":     {1522, 1553, 1554, 1585, 1586},
			"wb_river_11": {1368, 1369, 1370},
			"wb_river_16": {1232, 1264},
		}[b.ID]
		if b.ID == "wb_sea" {
			if len(got) != 894 {
				t.Fatalf("the sea spans %d chunks, want 894", len(got))
			}
		} else if named && !slices.Equal(got, want) {
			t.Fatalf("%s: chunks %v, want %v", b.ID, got, want)
		}
		if x.kindOf(slot) != b.Kind || x.levelOf(slot) != b.LevelMm {
			t.Fatalf("%s: kind %s level %d, the body list says %s %d", b.ID, x.kindOf(slot), x.levelOf(slot), b.Kind, b.LevelMm)
		}
		if liters := x.litersOf(slot); (b.VolumeLiters == nil && liters != 0) || (b.VolumeLiters != nil && liters != *b.VolumeLiters) {
			t.Fatalf("%s: %d L", b.ID, liters)
		}
	}
	lake, _ := x.slotOf("wb_lake")
	l := x.layers(lake)
	if len(l) != 80 || l[25] != 880 || l[26] != 3092 || l[27] != 3184 || l[24] != 0 || l[28] != 0 {
		t.Fatalf("lake layers 25:%d 26:%d 27:%d (len %d)", l[25], l[26], l[27], len(l))
	}
}

func TestLiquidIndexFloodsPending(t *testing.T) {
	a, b := Cell{4, 2, 4}, Cell{20, 2, 20}
	s := liquidWorld(t, map[Cell]uint16{a: bt.Water, b: bt.Water},
		[]contracts.WaterBody{pool("wb_test", a, []Cell{b}, []int32{0, 0, 2}, 1400)})
	x := s.liquids.index
	slot, ok := x.slotOf("wb_test")
	if !ok || x.slotAt(a) != slot || x.slotAt(b) != slot {
		t.Fatalf("slots %d and %d, want %d", x.slotAt(a), x.slotAt(b), slot)
	}
	if l := x.layers(slot); l[2] != 2 {
		t.Fatalf("layer 2 holds %d cells", l[2])
	}
	if got := x.chunksOf(slot); !slices.Equal(got, []liquidChunk{{0, 1}, {3, 1}}) {
		t.Fatalf("chunks %v", got)
	}
	if got := x.topColumns(slot, ColumnArea{0, 0, 31, 31}); got != 2 {
		t.Fatalf("%d top columns, want 2", got)
	}
}

// TestClassifyRows covers each air row of the dirty-cell rule on a small
// world of one-layer pools on stone (y1) at y2, whose layer bottom is 1000 mm:
//   - wb_a, 2 × 2 at (4..5, 2, 4..5), 1300 mm;
//   - wb_b, (7, 2, 4), 1400 mm, across the air cell (6, 2, 4) from wb_a;
//   - wb_d, 2 × 2 at (4..5, 2, 20..21), 1150 mm, too shallow to spread;
//   - wb_e, (6, 1, 5) in the stone layer, 900 mm, under the air beside wb_a;
//   - wb_f and wb_g, (10, 2, 10) and (12, 2, 10), both 1300 mm;
//
// and a hole in the stone at (4, 1, 6), under the air beside wb_a.
func TestClassifyRows(t *testing.T) {
	cells := map[Cell]uint16{{4, 1, 6}: bt.Air, {7, 2, 4}: bt.Water, {6, 1, 5}: bt.Water, {10, 2, 10}: bt.Water, {12, 2, 10}: bt.Water}
	for _, z := range []int{4, 5, 20, 21} {
		for _, x := range []int{4, 5} {
			cells[Cell{x, 2, z}] = bt.Water
		}
	}
	s := liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_a", Cell{4, 2, 4}, nil, []int32{0, 0, 4}, 1300),
		pool("wb_b", Cell{7, 2, 4}, nil, []int32{0, 0, 1}, 1400),
		pool("wb_d", Cell{4, 2, 20}, nil, []int32{0, 0, 4}, 1150),
		pool("wb_e", Cell{6, 1, 5}, nil, []int32{0, 1}, 900),
		pool("wb_f", Cell{10, 2, 10}, nil, []int32{0, 0, 1}, 1300),
		pool("wb_g", Cell{12, 2, 10}, nil, []int32{0, 0, 1}, 1300),
	})
	x, spec := s.liquids.index, waterSpec(t, s)
	slot := func(id contracts.WaterBodyID) bodySlot {
		b, ok := x.slotOf(id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		return b
	}
	for _, tc := range []struct {
		name string
		c    Cell
		want frontier
	}{
		{"spreads beside the pool", Cell{3, 2, 4}, frontier{Kind: spreads, Body: slot("wb_a")}},
		{"the higher level claims", Cell{6, 2, 4}, frontier{Kind: spreads, Body: slot("wb_b")}},
		{"the smaller ID claims a tie", Cell{11, 2, 10}, frontier{Kind: spreads, Body: slot("wb_f")}},
		{"too shallow waits", Cell{6, 2, 20}, frontier{Kind: waitDepth, Body: slot("wb_d")}},
		{"a lip over a hole lands on its floor", Cell{4, 2, 6}, frontier{Kind: lip, Body: slot("wb_a"), Landing: Cell{4, 1, 6}}},
		{"a lip over another body lands on itself", Cell{6, 2, 5}, frontier{Kind: lip, Body: slot("wb_a"), Landing: Cell{6, 2, 5}, Target: slot("wb_e")}},
		{"air above the level", Cell{4, 3, 4}, frontier{}},
		{"air beside no body", Cell{4, 1, 6}, frontier{}},
		{"a liquid cell", Cell{4, 2, 4}, frontier{}},
		{"a solid cell", Cell{3, 1, 4}, frontier{}},
		{"outside the volume", Cell{-1, 2, 4}, frontier{}},
	} {
		if got := s.classify(tc.c, spec); got != tc.want {
			t.Errorf("%s: classify(%v) = %+v, want %+v", tc.name, tc.c, got, tc.want)
		}
	}
	a := slot("wb_a")
	if got := x.lips(a); !slices.Equal(got, []int32{x.index(Cell{6, 2, 5}), x.index(Cell{4, 2, 6})}) {
		t.Fatalf("wb_a's lips %v", got)
	}
	if got := s.fallsOf(a); !slices.Equal(got, []contracts.WaterFall{{At: posOf(Cell{5, 2, 5}), To: "wb_e"}}) {
		t.Fatalf("wb_a's falls %v", got)
	}
	if spill, ok := s.spillLevel(a); !ok || spill != 1375 {
		t.Fatalf("wb_a's spill level %d (%v)", spill, ok)
	}
	for _, id := range []contracts.WaterBodyID{"wb_b", "wb_d", "wb_e", "wb_f", "wb_g"} {
		if len(x.lips(slot(id))) != 0 || len(s.fallsOf(slot(id))) != 0 {
			t.Fatalf("%s has lips or falls", id)
		}
		if _, ok := s.spillLevel(slot(id)); ok {
			t.Fatalf("%s has a spill level", id)
		}
	}
}

// TestCreatureCellWaits: a creature standing in a frontier cell makes it
// wait, and a lip is not derived there.
func TestCreatureCellWaits(t *testing.T) {
	s := workWorld(t)
	spec := waterSpec(t, s)
	pool, _ := s.liquids.index.slotOf("wb_test")
	c := Cell{9, 2, 10}
	s.volume.Set(c.X, c.Y, c.Z, air) // the stone beside the pool, dug
	if got := s.classify(c, spec); got != (frontier{Kind: spreads, Body: pool}) {
		t.Fatalf("dug cell: %+v", got)
	}
	s.Entity("ent_000001").Transform.Position = contracts.Vec3{X: 4.75, Y: 1, Z: 5.25} // feet (9, 2, 10)
	if got := s.classify(c, spec); got != (frontier{Kind: waitCreature, Body: pool}) {
		t.Fatalf("creature's feet: %+v", got)
	}
	s.Entity("ent_000001").Transform.Position = contracts.Vec3{X: 4.75, Y: -0.5, Z: 5.25} // feet (9, -1, 10): outside
	if got := s.classify(c, spec); got.Kind != spreads {
		t.Fatalf("creature gone: %+v", got)
	}
}

// directTop is the highest liquid cell of column (x, z), read from the volume.
func directTop(s *State, x, z int) int {
	_, sy, _ := s.volume.Size()
	for y := sy - 1; y >= 0; y-- {
		if s.volume.Category(s.volume.At(x, y, z)) == contracts.BlockCategoryFluid {
			return y
		}
	}
	return -1
}

func TestTopLiquidColumns(t *testing.T) {
	s := islandState(t)
	x := s.liquids.index
	sx, _, sz := s.volume.Size()
	tops := make([]int, sx*sz)
	direct := map[bodySlot]int64{}
	for z := range sz {
		for cx := range sx {
			y := directTop(s, cx, z)
			tops[cx+sx*z] = y
			var want bodySlot
			if y >= 0 {
				want = x.slotAt(Cell{cx, y, z})
				direct[want]++
			}
			if gy, gb := x.top(cx, z); gy != y || gb != want {
				t.Fatalf("top(%d, %d) = (%d, %d), want (%d, %d)", cx, z, gy, gb, y, want)
			}
		}
	}
	if len(direct) != 37 {
		t.Fatalf("%d bodies have top columns", len(direct))
	}
	// Per body, the chunk columns' counts sum to its top columns.
	sums := map[bodySlot]int64{}
	for _, col := range x.columns {
		if col == nil {
			continue
		}
		for _, n := range col.counts {
			if n.Columns <= 0 {
				t.Fatalf("a chunk column keeps a count of %d", n.Columns)
			}
			sums[n.Body] += int64(n.Columns)
		}
	}
	areas := []ColumnArea{
		{0, 0, sx - 1, sz - 1}, // the whole volume
		{256, 128, 447, 255},   // aligned to chunk columns
		{261, 107, 430, 230},   // cut on all four sides
		{3, 3, 5, 5},           // inside one chunk column
		{-10, -10, 20, 600},    // clipped to the volume
		{284, 246, 295, 275},   // the pond's box
		{348, 154, 348, 154},   // one column, the lake's anchor
		{300, 300, 200, 200},   // empty
	}
	for b, n := range direct {
		if sums[b] != n {
			t.Fatalf("%s: chunk columns count %d top columns, the volume %d", x.idOf(b), sums[b], n)
		}
		for _, a := range areas {
			want := int64(0)
			for z := max(a.Z0, 0); z <= min(a.Z1, sz-1); z++ {
				for cx := max(a.X0, 0); cx <= min(a.X1, sx-1); cx++ {
					if y := tops[cx+sx*z]; y >= 0 && x.slotAt(Cell{cx, y, z}) == b {
						want++
					}
				}
			}
			if got := x.topColumns(b, a); got != want {
				t.Fatalf("%s over %+v: %d top columns, want %d", x.idOf(b), a, got, want)
			}
		}
	}
}

// indexDiff names the first difference between two indexes, lips excluded,
// or returns "". Bodies compare by ID: a slot is an allocation detail, so an
// index that merged, formed or removed bodies matches a fresh build whose
// slots follow ID order.
func indexDiff(a, b *liquidIndex) string {
	if len(a.chunks) != len(b.chunks) || len(a.columns) != len(b.columns) {
		return "sizes"
	}
	if len(a.byID) != len(b.byID) {
		return "ids"
	}
	for i := range a.byID {
		if a.byID[i].id != b.byID[i].id {
			return "ids"
		}
	}
	idOf := func(x *liquidIndex, s bodySlot) contracts.WaterBodyID {
		if s == 0 {
			return ""
		}
		return x.idOf(s)
	}
	for i := range a.chunks {
		ca, cb := a.chunks[i], b.chunks[i]
		if (ca == nil) != (cb == nil) || (ca != nil && ca.cells != cb.cells) {
			return fmt.Sprintf("chunk %d", i)
		}
		if ca == nil {
			continue
		}
		for k := range ca.slots {
			if ca.slots[k] != cb.slots[k] && idOf(a, ca.slots[k]) != idOf(b, cb.slots[k]) {
				return fmt.Sprintf("chunk %d", i)
			}
		}
	}
	for i := range a.columns {
		ca, cb := a.columns[i], b.columns[i]
		if (ca == nil) != (cb == nil) || (ca != nil && (ca.top != cb.top || len(ca.counts) != len(cb.counts))) {
			return fmt.Sprintf("chunk column %d", i)
		}
		if ca == nil {
			continue
		}
		byID := func(x *liquidIndex, counts []columnCount) map[contracts.WaterBodyID]int32 {
			m := map[contracts.WaterBodyID]int32{}
			for _, c := range counts {
				m[x.idOf(c.Body)] = c.Columns
			}
			return m
		}
		if !maps.Equal(byID(a, ca.counts), byID(b, cb.counts)) {
			return fmt.Sprintf("chunk column %d", i)
		}
	}
	for _, e := range a.byID {
		ba, bb := a.bodies[e.slot-1], b.bodies[mustSlotOf(b, e.id)-1]
		if ba.id != bb.id || ba.kind != bb.kind || ba.liquid != bb.liquid || ba.level != bb.level || ba.liters != bb.liters ||
			ba.anchor != bb.anchor ||
			!slices.Equal(ba.layers, bb.layers) || !slices.Equal(ba.chunks, bb.chunks) {
			return fmt.Sprintf("body %s", ba.id)
		}
	}
	for k, body := range a.bodies {
		if body != nil {
			if s, ok := a.slotOf(body.id); !ok || s != bodySlot(k+1) {
				return fmt.Sprintf("slot %d", k+1)
			}
		}
	}
	return ""
}

func mustSlotOf(x *liquidIndex, id contracts.WaterBodyID) bodySlot {
	s, ok := x.slotOf(id)
	if !ok {
		panic(fmt.Sprintf("no body %s", id))
	}
	return s
}

// TestSetSlotKeepsTheIndex writes water and air through the volume and
// setSlot, across a chunk edge and over and under a column's top, and
// compares the index with a fresh build.
func TestSetSlotKeepsTheIndex(t *testing.T) {
	cells := map[Cell]uint16{}
	for z := 14; z <= 17; z++ {
		for x := 14; x <= 17; x++ {
			cells[Cell{x, 2, z}] = bt.Water
		}
	}
	s := liquidWorld(t, cells,
		[]contracts.WaterBody{pool("wb_test", Cell{14, 2, 14}, nil, []int32{0, 0, 16}, 1300)})
	x := s.liquids.index
	slot, _ := x.slotOf("wb_test")
	write := func(c Cell, m uint16, b bodySlot) {
		t.Helper()
		if !s.volume.Set(c.X, c.Y, c.Z, m) {
			t.Fatalf("%v already holds %d", c, m)
		}
		x.setSlot(c, b)
		fresh, err := buildLiquidIndex(s.volume, s.bundle.liquidSpecs)
		if err != nil {
			t.Fatal(err)
		}
		if d := indexDiff(x, fresh); d != "" {
			t.Fatalf("after writing %d at %v: %s differs from a build", m, c, d)
		}
	}
	write(Cell{15, 3, 15}, bt.Water, slot) // a new top over its column
	write(Cell{15, 3, 15}, bt.Air, 0)      // the top leaves; the cell under it is the top again
	write(Cell{17, 2, 17}, bt.Air, 0)      // a column loses its only cell
	write(Cell{17, 2, 16}, bt.Air, 0)
	write(Cell{16, 2, 17}, bt.Air, 0)
	write(Cell{16, 2, 16}, bt.Air, 0) // chunk 3 and its chunk column hold no liquid
	if x.chunks[3] != nil || x.columns[3] != nil {
		t.Fatal("an empty chunk or chunk column is kept")
	}
	write(Cell{16, 2, 16}, bt.Water, slot) // and hold liquid again
	write(Cell{14, 2, 15}, bt.Air, 0)      // under no other cell
}

// liquidSink keeps a benchmarked clone alive, so it is allocated.
var liquidSink *liquidState

func TestLiquidIndexCloneIsCheap(t *testing.T) {
	s := islandState(t)
	if n := bytesPerOp(20, func() { liquidSink = s.liquids.clone() }); n >= 64<<10 {
		t.Fatalf("cloning the liquid index allocates %d B/op", n)
	}
	x := s.liquids.index
	lake, _ := x.slotOf("wb_lake")
	c := Cell{348, 25, 154} // the lake's anchor
	i := s.volume.ChunkOf(c.X, c.Y, c.Z)
	chunk, slots := x.chunks[i], x.chunks[i].slots
	layers, lips := slices.Clone(x.layers(lake)), slices.Clone(x.lips(lake))
	clone := s.Clone()
	clone.liquids.index.setSlot(c, 0)
	clone.liquids.index.setLips(lake, nil)
	if x.slotAt(c) != lake || x.chunks[i] != chunk || x.chunks[i].slots != slots {
		t.Fatal("a slot written in the clone changed the original")
	}
	if !slices.Equal(x.layers(lake), layers) || !slices.Equal(x.lips(lake), lips) || len(lips) != 6 {
		t.Fatal("a body written in the clone changed the original")
	}
	if y := clone.liquids.index; y.slotAt(c) != 0 || y.layers(lake)[25] != layers[25]-1 || len(y.lips(lake)) != 0 {
		t.Fatal("the clone lost its writes")
	}
	// Neither the bundle's start index nor a fresh state sees the writes.
	if islandBundle(t).liquidStart.slotAt(c) != lake {
		t.Fatal("the bundle's index changed")
	}
	if fresh := islandState(t).liquids.index; fresh.slotAt(c) != lake || len(fresh.lips(lake)) != 6 {
		t.Fatal("a new state sees a clone's writes")
	}
	// And the original's own writes stay out of the clone.
	x.setSlot(Cell{348, 26, 154}, 0)
	if clone.liquids.index.slotAt(Cell{348, 26, 154}) != lake {
		t.Fatal("a slot written in the original changed the clone")
	}
}

func TestNewBodyTakesTheLowestFreeSlot(t *testing.T) {
	s := islandState(t)
	x := s.liquids.index
	pond, _ := x.slotOf("wb_pond")
	for _, p := range slices.Clone(x.chunksOf(pond)) {
		o := chunkOrigin(s.volume, int(p.Chunk))
		for i := range blocks.ChunkCells {
			if c := (Cell{o.X + i&15, o.Y + i>>8, o.Z + i>>4&15}); x.slotAt(c) == pond {
				x.setSlot(c, 0)
			}
		}
	}
	if len(x.chunksOf(pond)) != 0 || slices.Max(x.layers(pond)) != 0 {
		t.Fatal("the pond still holds cells")
	}
	x.removeBody(pond)
	if _, ok := x.slotOf("wb_pond"); ok {
		t.Fatal("removed body still named")
	}
	if b := x.addBody("wb_f000001", contracts.WaterBodyKindPool, bt.Water, 375, 0, Cell{286, 20, 266}); b != pond || x.idOf(b) != "wb_f000001" {
		t.Fatalf("new body took slot %d, want %d", b, pond)
	}
	n := len(x.bodies)
	b := x.addBody("wb_f000002", contracts.WaterBodyKindPool, bt.Water, 375, 0, Cell{286, 20, 266})
	if int(b) != n+1 {
		t.Fatalf("new body took slot %d, want %d", b, n+1)
	}
	// At the sea's level, the claim goes to the smaller ID, not the smaller
	// slot: wb_f000002 is after wb_sea in slots and before it in IDs.
	if sea, _ := x.slotOf("wb_sea"); sea > b || !x.outranks(b, sea) || x.outranks(sea, b) {
		t.Fatalf("wb_f000002 (slot %d) does not outrank wb_sea (slot %d)", b, sea)
	}
	if ids := x.byID; !slices.IsSortedFunc(ids, func(a, b idSlot) int {
		if a.id < b.id {
			return -1
		}
		if a.id > b.id {
			return 1
		}
		return 0
	}) || len(ids) != 38 {
		t.Fatalf("ids %v", ids)
	}
	if start := islandBundle(t).liquidStart; start.slotAt(Cell{286, 20, 266}) != pond || start.idOf(pond) != "wb_pond" {
		t.Fatal("the bundle's index lost the pond")
	}
}

// sameLips reports whether two indexes hold the same lips per slot.
func sameLips(a, b *liquidIndex) bool {
	for k := range a.bodies {
		if !slices.Equal(a.lips(bodySlot(k+1)), b.lips(bodySlot(k+1))) {
			return false
		}
	}
	return true
}

// TestRestoreRebuildsTheLiquidIndex: a restore shares the bundle's index
// while the volume is the start's, rebuilds it from the restored volume
// otherwise, and restores the same lips either way.
func TestRestoreRebuildsTheLiquidIndex(t *testing.T) {
	s := islandState(t)
	lake := Cell{348, 25, 154}
	i := s.volume.ChunkOf(lake.X, lake.Y, lake.Z)
	restore := func() *liquidIndex {
		t.Helper()
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		r, err := RestoreCheckpoint(raw, s.bundle)
		if err != nil {
			t.Fatal(err)
		}
		if d := indexDiff(r.liquids.index, s.liquids.index); d != "" || !sameLips(r.liquids.index, s.liquids.index) {
			t.Fatalf("restored index differs: %q, or its lips", d)
		}
		return r.liquids.index
	}
	if x := restore(); x.chunks[i] != s.bundle.liquidStart.chunks[i] {
		t.Fatal("an unchanged volume rebuilt the index")
	}
	writeCell(s, Cell{1, 78, 1}, bt.Dirt)
	if x := restore(); x.chunks[i] == s.bundle.liquidStart.chunks[i] {
		t.Fatal("a changed volume kept the bundle's index")
	}
	if lake, _ := s.liquids.index.slotOf("wb_lake"); len(s.liquids.index.lips(lake)) != 6 {
		t.Fatal("the lake has no lips")
	}
}

func BenchmarkIslandLiquidIndex(b *testing.B) {
	bundle := islandBundle(b)
	for b.Loop() {
		if _, err := buildLiquidIndex(bundle.start, bundle.liquidSpecs); err != nil {
			b.Fatal(err)
		}
	}
}

// TestFloodRefusesSeedsOutsideTheAnchorPart: a body with 64 pending seeds none
// of which lies in the part holding its anchor is refused at load, by NewBundle
// and by RestoreCheckpoint alike, because the anchor cannot become a 65th seed.
// The pool has part A, the anchor and (5, 2, 4), and part B, 8 × 8 cells at
// y2, face-disconnected from A.
func TestFloodRefusesSeedsOutsideTheAnchorPart(t *testing.T) {
	anchor, inA := Cell{4, 2, 4}, Cell{5, 2, 4}
	cells := map[Cell]uint16{anchor: bt.Water, inA: bt.Water}
	var partB []Cell
	for z := 10; z < 18; z++ {
		for x := 10; x < 18; x++ {
			c := Cell{x, 2, z}
			cells[c] = bt.Water
			partB = append(partB, c)
		}
	}
	seedsOf := func(inPartA bool, nB int) []Cell {
		var s []Cell
		if inPartA {
			s = append(s, inA)
		}
		return append(s, partB[:nB]...)
	}
	cases := []struct {
		name   string
		seeds  []Cell
		refuse bool
	}{
		{"64 in B", seedsOf(false, 64), true},
		{"63 in B and 1 in A", seedsOf(true, 63), false},
		{"63 in B", seedsOf(false, 63), false},
	}
	fill := liquidFill(cells)
	m, cat := flatInputs(32)
	build := func(seeds []Cell) (*Bundle, error) {
		w := bt.World(m.Blocks, fill, bt.ContactWet(m.Blocks, fill),
			[]contracts.WaterBody{pool("wb_test", anchor, seeds, []int32{0, 0, 66}, 1400)})
		w.WorldID = m.WorldID
		return NewBundle(m, cat, w, testBundleID)
	}
	base, err := build(seedsOf(true, 1))
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(ckpttest.Read(t, raw)["blocks"], &doc); err != nil {
		t.Fatal(err)
	}
	water := doc["water"].([]any)[0].(map[string]any)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			check := func(what string, err error) {
				t.Helper()
				switch {
				case tc.refuse && (err == nil || !strings.Contains(err.Error(), "wb_test") || !strings.Contains(err.Error(), "anchor")):
					t.Fatalf("%s: error %v, want one naming wb_test and its anchor", what, err)
				case !tc.refuse && err != nil:
					t.Fatalf("%s: %v", what, err)
				}
			}
			_, err := build(tc.seeds)
			check("NewBundle", err)
			var pend []any
			for _, c := range tc.seeds {
				p := posOf(c)
				pend = append(pend, map[string]any{"x": p.X, "y": p.Y, "z": p.Z})
			}
			water["pending"] = pend
			edited := patchCheckpoint(t, raw, "blocks", doc)
			_, err = RestoreCheckpoint(edited, base)
			check("RestoreCheckpoint", err)
		})
	}
}
