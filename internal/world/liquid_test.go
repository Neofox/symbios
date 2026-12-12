package world

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// The liquid system's generic parts (plan 5, Task 5): cadence and dirty
// regions, the dirty set every write feeds, the spill share, liquid inputs
// and the saved, hashed state of checkpoint v7.

// TestLiquidsDeclareCadenceAndDirtyChunks: LiquidSystem is Scheduled; its
// cadence is the gcd of the liquids' stepTicks, and its dirty regions are the
// chunks of the cells its next step reads.
func TestLiquidsDeclareCadenceAndDirtyChunks(t *testing.T) {
	var sys System = LiquidSystem{}
	l, ok := sys.(Scheduled)
	if !ok || sys.Name() != "liquids" {
		t.Fatal("LiquidSystem is not a Scheduled system named liquids")
	}
	// Its zero value takes W9's budgets (I14).
	if got := (LiquidSystem{}).limits.orDefaults(); got != (liquidLimits{Writes: 256, Chunks: 192, Visits: 8192}) {
		t.Fatalf("default limits %+v", got)
	}
	s := islandState(t)
	if got := l.Cadence(s); got != 5 {
		t.Fatalf("island cadence %d, want 5", got)
	}
	two := workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
		materials := slices.Clone(m.Blocks.Materials)
		for i := range materials {
			if materials[i].Slug == "water" {
				water := *materials[i].Liquid
				water.StepTicks = 4
				materials[i].Liquid = &water
			}
		}
		m.Blocks.Materials = append(materials, contracts.BlockMaterial{Slug: "test_slurry", Category: contracts.BlockCategoryFluid,
			Liquid: &contracts.LiquidRules{MinDepthMm: 250, SpillHeadMm: 250, LipLitersPerTick: 50, StepTicks: 6}})
	})
	if got := l.Cadence(two); got != 2 {
		t.Fatalf("cadence %d for liquids of 4 and 6 stepTicks, want 2", got)
	}
	// A write dirties its cells in every liquid's set: the liquids step on
	// different ticks, and one's pass must not consume the other's work.
	two.applyCells([]cellWrite{{C: Cell{9, 2, 10}, M: air}})
	if len(two.liquids.runs) != 2 || !slices.Equal(two.liquids.runs[0].dirty, workDug) || !slices.Equal(two.liquids.runs[1].dirty, workDug) {
		t.Fatalf("dirty sets %+v, want %v in both", two.liquids.runs, workDug)
	}
	if d := l.Dirty(s); len(d) != 0 {
		t.Fatalf("dirty %v at rest", d)
	}
	// The ground cell (256,16,256) sits on a chunk corner: its neighbours
	// (255,16,256), (256,15,256) and (256,16,255) lie in three other chunks.
	if s.volume.At(256, 16, 256) == air {
		t.Fatal("(256,16,256) is air")
	}
	s.applyCells([]cellWrite{{C: Cell{256, 16, 256}, M: air}})
	want := []int{s.volume.ChunkOf(256, 15, 256), s.volume.ChunkOf(256, 16, 255), s.volume.ChunkOf(255, 16, 256), s.volume.ChunkOf(256, 16, 256)}
	if got := l.Dirty(s); !slices.Equal(got, want) || !slices.Equal(want, []int{528, 1520, 1551, 1552}) {
		t.Fatalf("dirty %v after the dig, want %v", got, want)
	}
}

// TestSetLiquidInputsRefuses (I34): each malformed list is refused whole and
// changes nothing; a valid list is kept sorted by ID.
func TestSetLiquidInputsRefuses(t *testing.T) {
	s := islandState(t)
	kept := []LiquidInput{{ID: "input_kept", Material: "water", Area: pondWest, MmPerStep: 2}}
	if err := s.SetLiquidInputs(kept); err != nil {
		t.Fatal(err)
	}
	before := hash(t, s)
	ok := LiquidInput{ID: "input_a", Material: "water", Area: pondWest, MmPerStep: 8}
	with := func(edit func(*LiquidInput)) []LiquidInput {
		in := ok
		edit(&in)
		return []LiquidInput{in}
	}
	many := make([]LiquidInput, 65)
	for i := range many {
		many[i] = ok
		many[i].ID = fmt.Sprintf("input_%02d", i)
	}
	for name, in := range map[string][]LiquidInput{
		"empty ID":       with(func(in *LiquidInput) { in.ID = "" }),
		"repeated ID":    {ok, ok},
		"dirt":           with(func(in *LiquidInput) { in.Material = "dirt" }),
		"unknown":        with(func(in *LiquidInput) { in.Material = "lava" }),
		"outside":        with(func(in *LiquidInput) { in.Area = ColumnArea{X0: 500, Z0: 0, X1: 512, Z1: 3} }),
		"negative":       with(func(in *LiquidInput) { in.Area = ColumnArea{X0: -1, Z0: 0, X1: 3, Z1: 3} }),
		"X0 > X1":        with(func(in *LiquidInput) { in.Area.X0, in.Area.X1 = in.Area.X1, in.Area.X0 }),
		"Z0 > Z1":        with(func(in *LiquidInput) { in.Area.Z0, in.Area.Z1 = in.Area.Z1, in.Area.Z0 }),
		"MmPerStep -1":   with(func(in *LiquidInput) { in.MmPerStep = -1 }),
		"65 inputs":      many,
		"one bad of two": {ok, {ID: "input_b", Material: "dirt", Area: pondWest}},
	} {
		if err := s.SetLiquidInputs(in); err == nil {
			t.Fatalf("%s: accepted", name)
		}
		if !slices.Equal(s.LiquidInputs(), kept) || hash(t, s) != before {
			t.Fatalf("%s: the refusal changed the inputs to %v", name, s.LiquidInputs())
		}
	}
	b := ok
	b.ID = "input_b"
	in := []LiquidInput{b, ok}
	if err := s.SetLiquidInputs(in); err != nil {
		t.Fatal(err)
	}
	if got := s.LiquidInputs(); !slices.Equal(got, []LiquidInput{ok, b}) || in[0].ID != "input_b" {
		t.Fatalf("inputs %v, want sorted by ID and the caller's list untouched", got)
	}
	got := s.LiquidInputs()
	got[0].MmPerStep = 99
	if s.LiquidInputs()[0].MmPerStep != 8 {
		t.Fatal("LiquidInputs returned the state's own list")
	}
	if err := s.SetLiquidInputs(many[:64]); err != nil {
		t.Fatalf("64 inputs: %v", err)
	}
	if err := s.SetLiquidInputs(nil); err != nil || len(s.LiquidInputs()) != 0 {
		t.Fatalf("clearing the inputs: %v", err)
	}
}

// workDug is the dirty set the dig of (9,2,10) leaves on the work world: the
// cell and its 6 face-neighbours, ascending by x + 32·(z + 32·y).
var workDug = []int32{
	9 + 32*(10+32*1), // (9,1,10)
	9 + 32*(9+32*2),  // (9,2,9)
	8 + 32*(10+32*2), // (8,2,10)
	9 + 32*(10+32*2), // (9,2,10)
	10 + 32*(10+32*2),
	9 + 32*(11+32*2),
	9 + 32*(10+32*3), // (9,3,10)
}

// TestEditsDirtyTheirCells: a dig dirties the dug cell and its 6
// face-neighbours in every liquid's dirty set, and a checkpoint taken in that
// tick restores them for the next water step.
func TestEditsDirtyTheirCells(t *testing.T) {
	s := workWorld(t)
	if o, _ := finishWork(t, s, workCommand(s, "cmd_dig000001", digAction(9, 2, 10))); o.Status != contracts.ActionStatusCompleted {
		t.Fatalf("dig: %+v", o)
	}
	if got := s.liquids.runs[0].dirty; !slices.Equal(got, workDug) {
		t.Fatalf("dirty %v, want %v", got, workDug)
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.liquids.runs[0].dirty, workDug) || hash(t, r) != hash(t, s) {
		t.Fatalf("restored dirty %v", r.liquids.runs[0].dirty)
	}
	if d := (LiquidSystem{}).Dirty(r); !slices.Equal(d, []int{0}) {
		t.Fatalf("restored dirty chunks %v", d)
	}
}

// TestRestoreRejectsVersion6Checkpoint: v6 is refused, by name (W15).
func TestRestoreRejectsVersion6Checkpoint(t *testing.T) {
	s := workWorld(t)
	cp := checkpointFields(t, s)
	cp["version"] = []byte("6")
	if err := restoreFields(t, cp, s.bundle); err == nil || !strings.Contains(err.Error(), "version 6") {
		t.Fatalf("version 6 checkpoint: %v", err)
	}
}

// liquidStateWorld is the work world with every saved liquid field set.
func liquidStateWorld(t *testing.T) *State {
	t.Helper()
	s := workWorld(t)
	run := &s.liquids.runs[0]
	run.dirty = []int32{5, workDug[3]}
	run.waiting = []liquidWait{{Cell: int64(workDug[5]), Reason: reasonDepth}}
	run.scans = []liquidScan{{Body: "wb_test", Layer: 2}}
	run.ledger = liquidLedger{SpringOut: 1, SeaIn: 8, SeaOut: 3, InputIn: 4}
	slot, _ := s.liquids.index.slotOf("wb_test")
	s.liquids.index.setLips(slot, []int32{workDug[6]})
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "input_a", Material: "water", Area: ColumnArea{X0: 0, Z0: 0, X1: 3, Z1: 3}, MmPerStep: 8}}); err != nil {
		t.Fatal(err)
	}
	s.liquids.nextBody = 7
	return s
}

func roundTrip(t *testing.T, s *State) *State {
	t.Helper()
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestLiquidStateRoundTripsAndIsHashed (W15, I30, M8, R1): every saved liquid
// field survives a checkpoint, and each one is in the hash.
func TestLiquidStateRoundTripsAndIsHashed(t *testing.T) {
	s := liquidStateWorld(t)
	slot, _ := s.liquids.index.slotOf("wb_test")
	r := roundTrip(t, s)
	if hash(t, r) != hash(t, s) || !reflect.DeepEqual(r.liquids.runs, s.liquids.runs) || !slices.Equal(r.LiquidInputs(), s.LiquidInputs()) ||
		r.liquids.nextBody != 7 || !slices.Equal(r.liquids.index.lips(slot), []int32{workDug[6]}) {
		t.Fatalf("restored %+v, saved %+v", r.liquids, s.liquids)
	}
	base := hash(t, s)
	for name, edit := range map[string]func(*State){
		"dirty":          func(c *State) { c.liquids.runs[0].dirty[1]++ },
		"waiting cell":   func(c *State) { c.liquids.runs[0].waiting[0].Cell++ },
		"waiting reason": func(c *State) { c.liquids.runs[0].waiting[0].Reason = reasonCreature },
		"scans":          func(c *State) { c.liquids.runs[0].scans[0].Layer = 3 },
		"lips":           func(c *State) { c.liquids.index.setLips(slot, []int32{workDug[6] + 1}) },
		"springOut":      func(c *State) { c.liquids.runs[0].ledger.SpringOut++ },
		"seaIn":          func(c *State) { c.liquids.runs[0].ledger.SeaIn++ },
		"seaOut":         func(c *State) { c.liquids.runs[0].ledger.SeaOut++ },
		"inputIn":        func(c *State) { c.liquids.runs[0].ledger.InputIn++ },
		"input area":     func(c *State) { c.liquids.inputs[0].Area.X1++ },
		"input rate":     func(c *State) { c.liquids.inputs[0].MmPerStep++ },
		"nextBody":       func(c *State) { c.liquids.nextBody++ },
	} {
		c := s.Clone()
		edit(c)
		if hash(t, c) == base {
			t.Fatalf("%s is not hashed", name)
		}
		if hash(t, s) != base {
			t.Fatalf("editing %s in a clone changed the original", name)
		}
		// After testing the isolated hash mutation, match the pool volume
		// to the changed ledger so the checkpoint is physically valid.
		switch name {
		case "springOut", "seaOut", "inputIn":
			addLiters(t, c, "wb_test", 1)
		case "seaIn":
			addLiters(t, c, "wb_test", -1)
		}
		if hash(t, roundTrip(t, c)) != hash(t, c) {
			t.Fatalf("%s does not round-trip", name)
		}
	}
}

func TestLiquidCheckpointRequiresWorkLists(t *testing.T) {
	s := liquidStateWorld(t)
	cp := checkpointFields(t, s)
	var liquids []map[string]jsontext.Value
	if err := json.Unmarshal(cp["liquids"], &liquids); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"dirty", "waiting", "scans", "lips", "splits"} {
		saved := liquids[0][key]
		for _, bad := range []string{"missing", "null"} {
			if bad == "missing" {
				delete(liquids[0], key)
			} else {
				liquids[0][key] = jsontext.Value("null")
			}
			raw, err := json.Marshal(liquids)
			if err != nil {
				t.Fatal(err)
			}
			cp["liquids"] = raw
			if err := restoreFields(t, cp, s.bundle); err == nil {
				t.Errorf("restored a liquid with %s %s", bad, key)
			}
		}
		liquids[0][key] = saved
	}
}

// TestLiquidStateRestoreRefusesDamage: a restore refuses a liquid state it
// could not have saved.
func TestLiquidStateRestoreRefusesDamage(t *testing.T) {
	s := liquidStateWorld(t)
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*checkpoint){
		"no liquid":        func(c *checkpoint) { c.Liquids = nil },
		"denied unknown":   func(c *checkpoint) { c.Liquids[0].Denied = []contracts.WaterBodyID{"wb_none"} },
		"denied twice":     func(c *checkpoint) { c.Liquids[0].Denied = []contracts.WaterBodyID{"wb_test", "wb_test"} },
		"material":         func(c *checkpoint) { c.Liquids[0].Material = "dirt" },
		"dirty order":      func(c *checkpoint) { c.Liquids[0].Dirty = []int64{9, 5} },
		"dirty outside":    func(c *checkpoint) { c.Liquids[0].Dirty = []int64{32 * 32 * 32} },
		"waiting reason":   func(c *checkpoint) { c.Liquids[0].Waiting[0].Reason = "thirst" },
		"waiting repeated": func(c *checkpoint) { c.Liquids[0].Waiting = append(c.Liquids[0].Waiting, c.Liquids[0].Waiting[0]) },
		"scan body":        func(c *checkpoint) { c.Liquids[0].Scans[0].Body = "wb_none" },
		"scan layer":       func(c *checkpoint) { c.Liquids[0].Scans[0].Layer = 32 },
		"lips body":        func(c *checkpoint) { c.Liquids[0].Lips[0].Body = "wb_none" },
		"lips order":       func(c *checkpoint) { c.Liquids[0].Lips[0].Cells = []int64{9, 5} },
		"lips empty":       func(c *checkpoint) { c.Liquids[0].Lips[0].Cells = []int64{} },
		"input":            func(c *checkpoint) { c.Inputs[0].Material = "dirt" },
		"duplicate input":  func(c *checkpoint) { c.Inputs = append(c.Inputs, c.Inputs[0]) },
		"65 inputs": func(c *checkpoint) {
			in := c.Inputs[0]
			c.Inputs = make([]LiquidInput, 65)
			for i := range c.Inputs {
				in.ID = fmt.Sprintf("source_%02d", i)
				c.Inputs[i] = in
			}
		},
		"input order": func(c *checkpoint) {
			c.Inputs = append(c.Inputs, LiquidInput{ID: "input_0", Material: "water", Area: c.Inputs[0].Area})
		},
		"nextBody": func(c *checkpoint) { c.NextBody = 0 },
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
}

// TestLiquidStateCloneIsIndependent: State.Clone owns the liquid state, so a
// write, a step and new inputs in the clone leave the original as it was.
func TestLiquidStateCloneIsIndependent(t *testing.T) {
	s := liquidStateWorld(t)
	before, runs, inputs := hash(t, s), slices.Clone(s.liquids.runs), s.LiquidInputs()
	c := s.Clone()
	c.applyCells([]cellWrite{{C: Cell{9, 2, 10}, M: air}})
	c.liquids.runs[0].waiting = append(c.liquids.runs[0].waiting, liquidWait{Cell: 1, Reason: reasonCap})
	c.liquids.runs[0].scans[0].Layer = 5
	c.liquids.inputs[0].MmPerStep = 40
	for range 10 {
		stepLiquids(t, c)
	}
	if hash(t, s) != before || !reflect.DeepEqual(s.liquids.runs[0].dirty, runs[0].dirty) || !slices.Equal(s.LiquidInputs(), inputs) ||
		s.liquids.runs[0].scans[0].Layer != 2 || len(s.liquids.runs[0].waiting) != 1 || s.liquids.runs[0].ledger != runs[0].ledger {
		t.Fatal("the clone's liquid state is shared with the original")
	}
}

// shareWorld is a liquidWorld whose pool wb_s (4 cells at y4, 2375 mm, its
// spill level) has three lips over two lower pools: (9,4,10) and (9,4,11)
// fall into wb_a, (12,4,10) into wb_b, each lip beside one fall's at.
func shareWorld(t *testing.T) *State {
	t.Helper()
	cells := map[Cell]uint16{}
	for x := 10; x <= 11; x++ {
		for z := 10; z <= 11; z++ {
			cells[Cell{x, 3, z}], cells[Cell{x, 4, z}] = bt.Stone, bt.Water
		}
	}
	for _, c := range []Cell{{10, 4, 9}, {11, 4, 9}, {10, 4, 12}, {11, 4, 12}, {12, 4, 11}} {
		cells[c] = bt.Stone
	}
	// wb_a fills x 8–9 and wb_b x 12–13, z 10–13 at y2, each walled in stone.
	for _, x0 := range []int{8, 12} {
		for z := 9; z <= 14; z++ {
			for x := x0 - 1; x <= x0+2; x++ {
				if z == 9 || z == 14 || x == x0-1 || x == x0+2 {
					cells[Cell{x, 2, z}] = bt.Stone
				} else {
					cells[Cell{x, 2, z}] = bt.Water
				}
			}
		}
	}
	layer := func(y int, n int32) []int32 {
		counts := make([]int32, y+1)
		counts[y] = n
		return counts
	}
	src := pool("wb_s", Cell{10, 4, 10}, nil, layer(4, 4), 2375)
	src.Falls = []contracts.WaterFall{{At: posOf(Cell{10, 4, 10}), To: "wb_a"}, {At: posOf(Cell{11, 4, 10}), To: "wb_b"}, {At: posOf(Cell{10, 4, 11}), To: "wb_a"}}
	return liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_a", Cell{8, 2, 10}, nil, layer(2, 8), 1125),
		pool("wb_b", Cell{12, 2, 10}, nil, layer(2, 8), 1125),
		src,
	})
}

// TestSpillSharesLipsAcrossFalls (W3, I6): wb_s's 1,000 L above its spill
// level leave in one step, ⌊1000 · 1/3⌋ = 333 L to each later fall and the
// remainder, 334 L, to the first, so wb_a gains 667 L and wb_b 333 L.
func TestSpillSharesLipsAcrossFalls(t *testing.T) {
	s := shareWorld(t)
	x := s.liquids.index
	src, _ := x.slotOf("wb_s")
	p := s.planSpill(src)
	if p.lipCells != 3 || !slices.Equal(p.lips, []int64{1, 1, 1}) || !slices.Equal(p.falls, bodyOf(t, s, "wb_s").Falls) {
		t.Fatalf("plan %+v", p)
	}
	addLiters(t, s, "wb_s", 1000)
	start := finiteLiters(s)
	out := stepToWater(t, s)
	for id, want := range map[contracts.WaterBodyID][2]int64{"wb_s": {375, 2375}, "wb_a": {917, 1459}, "wb_b": {583, 1292}} {
		if b := bodyOf(t, s, id); *b.VolumeLiters != want[0] || b.LevelMm != want[1] {
			t.Fatalf("%s is %d L at %d mm, want %v", id, *b.VolumeLiters, b.LevelMm, want)
		}
	}
	if e := out.Events[0].Payload.BlocksChangedEvent; len(out.Events) != 1 || len(e.Water.Bodies) != 3 {
		t.Fatalf("drafts %s", eventsJSON(t, out.Events))
	}
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the shared spill")
	noBlocksChanged(t, stepToWater(t, s))
}

// terraceWorld is a liquidWorld whose pool wb_t has lips in two layers:
//   - wb_t fills x 10–11, z 10–11 at y3 and y4, with one more cell at
//     (9,4,11) over stone, at 2100 mm (625 L), its spill level 1875 mm;
//   - its lower lip (12,3,10) falls into wb_b (x 12–13, z 10–11, at y1);
//   - its upper lip (8,4,11) falls into wb_a (x 7–8, z 10–11, at y1);
//   - wb_a and wb_b are 4 cells each at 625 mm (125 L), walled by the stone of
//     y1.
//
// The upper fall's at, (9,4,11), is the third y4 cell in volume order, so a
// write budget of 2 drains the layer over steps (Task 6).
func terraceWorld(t *testing.T) *State {
	t.Helper()
	cells := map[Cell]uint16{}
	for x := 10; x <= 11; x++ {
		for z := 10; z <= 11; z++ {
			cells[Cell{x, 2, z}], cells[Cell{x, 3, z}], cells[Cell{x, 4, z}] = bt.Stone, bt.Water, bt.Water
		}
		for _, y := range []int{3, 4} {
			cells[Cell{x, y, 9}], cells[Cell{x, y, 12}] = bt.Stone, bt.Stone
		}
	}
	cells[Cell{9, 4, 11}] = bt.Water
	for _, c := range []Cell{{9, 3, 10}, {9, 3, 11}, {12, 3, 11}, {9, 4, 10}, {9, 4, 12}, {12, 4, 10}, {12, 4, 11}} {
		cells[c] = bt.Stone
	}
	for _, x := range []int{7, 8, 12, 13} {
		for z := 10; z <= 11; z++ {
			cells[Cell{x, 1, z}] = bt.Water
		}
	}
	lower, upper := []int32{0, 4}, []int32{0, 0, 0, 4, 5}
	src := pool("wb_t", Cell{10, 3, 10}, nil, upper, 2100)
	src.Falls = []contracts.WaterFall{{At: posOf(Cell{11, 3, 10}), To: "wb_b"}, {At: posOf(Cell{9, 4, 11}), To: "wb_a"}}
	return liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_a", Cell{7, 1, 10}, nil, lower, 625),
		pool("wb_b", Cell{12, 1, 10}, nil, lower, 625),
		src,
	})
}

// TestFallsAtCommitCountLipsAtTheStartLevel (I15, I7): falls at commit come
// from the lips counted at the body's start-of-step level. wb_t spills 250 L
// in one step, 125 L down each fall, and ends at its spill level, 1875 mm,
// below the upper lip's bottom (2000 mm). Its y4 cells now lie above the
// level and drain, two a step under a write budget of 2 (Task 6), so the
// upper fall's at, (9,4,11), is still water at the first commit: the step
// that carried water over the upper lip still publishes that lip's fall. The
// next step drains the at cell and drops the fall.
func TestFallsAtCommitCountLipsAtTheStartLevel(t *testing.T) {
	s := terraceWorld(t)
	two := LiquidSystem{limits: liquidLimits{Writes: 2}}
	both := bodyOf(t, s, "wb_t").Falls
	if src, _ := s.liquids.index.slotOf("wb_t"); s.planSpill(src).lipCells != 2 || !slices.Equal(s.fallsOf(src), both) {
		t.Fatalf("plan %+v, falls %v", s.planSpill(src), s.fallsOf(src))
	}
	start := finiteLiters(s)
	out := stepWaterWith(t, s, two)
	for id, want := range map[contracts.WaterBodyID][2]int64{"wb_t": {375, 1875}, "wb_a": {250, 750}, "wb_b": {250, 750}} {
		if b := bodyOf(t, s, id); *b.VolumeLiters != want[0] || b.LevelMm != want[1] {
			t.Fatalf("step 1: %s is %d L at %d mm, want %v", id, *b.VolumeLiters, b.LevelMm, want)
		}
	}
	if got := bodyOf(t, s, "wb_t").Falls; !slices.Equal(got, both) {
		t.Fatalf("step 1 published falls %v, want %v: the upper lip carried water this step", got, both)
	}
	if len(out.Events) != 1 || len(out.Events[0].Payload.BlocksChangedEvent.Water.Bodies) != 3 {
		t.Fatalf("step 1 drafted %s", eventsJSON(t, out.Events))
	}
	if s.volume.At(9, 4, 11) != bt.Water || s.volume.At(10, 4, 10) != air || s.volume.At(11, 4, 10) != air {
		t.Fatal("step 1 did not drain the first two y4 cells only")
	}
	out = stepWaterWith(t, s, two)
	lowerOnly := both[:1]
	if got := bodyOf(t, s, "wb_t").Falls; !slices.Equal(got, lowerOnly) {
		t.Fatalf("step 2 published falls %v, want %v", got, lowerOnly)
	}
	if e := out.Events; len(e) != 1 || len(e[0].Payload.BlocksChangedEvent.Water.Bodies) != 1 || e[0].Payload.BlocksChangedEvent.Water.Bodies[0].ID != "wb_t" {
		t.Fatalf("step 2 drafted %s", eventsJSON(t, out.Events))
	}
	if b := bodyOf(t, s, "wb_t"); *b.VolumeLiters != 375 || b.LevelMm != 1875 {
		t.Fatalf("step 2: wb_t %+v", b)
	}
	// The last y4 cell drains at step 3; then the terrace is still.
	if e := flowOf(t, s, stepWaterWith(t, s, two)); len(e.Water.Bodies) != 0 || e.Changes[0].B != posOf(Cell{11, 4, 11}) {
		t.Fatalf("step 3 drafted %s", jsonOf(t, e))
	}
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the terrace")
	noBlocksChanged(t, stepWaterWith(t, s, two))
}

// boundsWorld is a liquidWorld where each fixed-level kind meets a fall:
//   - the sea wb_sea (4 cells at y4, 2375 mm) has one lip, (3,4,10), over the
//     pool wb_p (24 cells at y2, 1125 mm), wide enough to stay in layer 2
//     while it takes three of the sea's steps, so no cell moves (Task 6);
//   - the pool wb_q (4 cells at y4, 2375 mm) has one lip, (19,4,10), over the
//     spring wb_spring (4 cells at y2, 1375 mm, 40 L a tick), which has no
//     lip and so no fall.
func boundsWorld(t *testing.T) *State {
	t.Helper()
	cells := map[Cell]uint16{}
	// A 2 × 2 body at y4 on stone, walled except for its lip at (x1+1, 4, 10).
	upper := func(x0 int) {
		for x := x0; x <= x0+1; x++ {
			for z := 10; z <= 11; z++ {
				cells[Cell{x, 3, z}], cells[Cell{x, 4, z}] = bt.Stone, bt.Water
			}
			cells[Cell{x, 4, 9}], cells[Cell{x, 4, 12}] = bt.Stone, bt.Stone
		}
		cells[Cell{x0 - 1, 4, 10}], cells[Cell{x0 - 1, 4, 11}], cells[Cell{x0 + 2, 4, 11}] = bt.Stone, bt.Stone, bt.Stone
	}
	// A body at y2 over x0..x0+1 and z 10..z1, walled in stone.
	lower := func(x0, z1 int) {
		for z := 9; z <= z1+1; z++ {
			for x := x0 - 1; x <= x0+2; x++ {
				if z == 9 || z == z1+1 || x == x0-1 || x == x0+2 {
					cells[Cell{x, 2, z}] = bt.Stone
				} else {
					cells[Cell{x, 2, z}] = bt.Water
				}
			}
		}
	}
	upper(1)
	lower(3, 21)
	upper(17)
	lower(19, 11)
	layer := func(y int, n int32) []int32 {
		counts := make([]int32, y+1)
		counts[y] = n
		return counts
	}
	q := pool("wb_q", Cell{17, 4, 10}, nil, layer(4, 4), 2375)
	q.Falls = []contracts.WaterFall{{At: posOf(Cell{18, 4, 10}), To: "wb_spring"}}
	inflow := int64(40)
	return liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_p", Cell{3, 2, 10}, nil, layer(2, 24), 1125),
		q,
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: posOf(Cell{1, 4, 10}), LevelMm: 2375,
			Falls: []contracts.WaterFall{{At: posOf(Cell{2, 4, 10}), To: "wb_p"}}},
		{ID: "wb_spring", Kind: contracts.WaterBodyKindSpring, Anchor: posOf(Cell{19, 2, 10}), LevelMm: 1375,
			InflowLitersPerTick: &inflow, Falls: []contracts.WaterFall{}},
	})
}

// TestSpillThroughTheSeaAndTheSpring (W4, I12, waterbounds): the sea releases
// a full lip cap a step, 625 L, counted in seaOut; a fall into the spring
// takes its share back from springOut; a spring with no fall creates
// nothing; and the ledger balances throughout.
func TestSpillThroughTheSeaAndTheSpring(t *testing.T) {
	s := boundsWorld(t)
	addLiters(t, s, "wb_q", 1000)
	start := finiteLiters(s)
	want := []struct {
		p, q   [2]int64 // litres, level
		ledger liquidLedger
	}{
		{[2]int64{1375, 1229}, [2]int64{750, 2750}, liquidLedger{SpringOut: -625, SeaOut: 625}},
		{[2]int64{2000, 1333}, [2]int64{375, 2375}, liquidLedger{SpringOut: -1000, SeaOut: 1250}},
		{[2]int64{2625, 1438}, [2]int64{375, 2375}, liquidLedger{SpringOut: -1000, SeaOut: 1875}},
	}
	for step, w := range want {
		if e := flowOf(t, s, stepToWater(t, s)); len(e.Changes) != 0 {
			t.Fatalf("step %d moved cells: %s", step+1, jsonOf(t, e.Changes))
		}
		for id, b := range map[contracts.WaterBodyID][2]int64{"wb_p": w.p, "wb_q": w.q} {
			if got := bodyOf(t, s, id); *got.VolumeLiters != b[0] || got.LevelMm != b[1] {
				t.Fatalf("step %d: %s is %d L at %d mm, want %v", step+1, id, *got.VolumeLiters, got.LevelMm, b)
			}
		}
		if l := s.LiquidLedger("water"); l != w.ledger {
			t.Fatalf("step %d: ledger %+v, want %+v", step+1, l, w.ledger)
		}
		if b := bodyOf(t, s, "wb_spring"); b.LevelMm != 1375 || b.VolumeLiters != nil {
			t.Fatalf("step %d: spring %+v", step+1, b)
		}
		requireLedger(t, s, start)
		requireIndexMatchesABuild(t, s, fmt.Sprintf("step %d", step+1))
	}
}

// stepBeforeThePass runs phases 0–2 of a liquid step for every liquid, as
// the step runs them (levelPhases), and commits, as a step would before its
// dirty pass: the scans, dirty cells and waiters are as phase 2 leaves them,
// before phase 3 consumes them in the same step (Task 6). The tick does not
// advance, and no event is emitted.
func stepBeforeThePass(t testing.TB, s *State) {
	t.Helper()
	tk := s.newLiquidTick(liquidLimits{}.orDefaults())
	var due []int
	for k, spec := range s.bundle.liquidSpecs {
		tk.levelPhases(spec, &s.liquids.runs[k])
		due = append(due, k)
	}
	tk.commit(due)
}

// TestLiquidInputRiseSchedulesScansAndRequeuesDepthWaiters (I16, phase 2): input
// that lifts wb_test from 1400 mm (layer 2) to 1800 mm (layer 3) schedules a
// scan of both layers, and the rise sends the depth waiter beside the pool
// back to the dirty set; other waiters stay. The next dirty pass consumes
// the scans and the dirty cell, and leaves the far waiter waiting.
func TestLiquidInputRiseSchedulesScansAndRequeuesDepthWaiters(t *testing.T) {
	s := workWorld(t)
	beside, far, creature := int64(workDug[6]-1), int64(20+32*(20+32*3)), int64(workDug[6]) // (8,3,10), (20,3,20), (9,3,10)
	run := &s.liquids.runs[0]
	run.waiting = []liquidWait{{Cell: beside, Reason: reasonDepth}, {Cell: creature, Reason: reasonCreature}, {Cell: far, Reason: reasonDepth}}
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "input_pool", Material: "water", Area: ColumnArea{X0: 8, Z0: 10, X1: 8, Z1: 10}, MmPerStep: 400}}); err != nil {
		t.Fatal(err)
	}
	stepBeforeThePass(t, s)
	if b := bodyOf(t, s, "wb_test"); *b.VolumeLiters != 200 || b.LevelMm != 1800 {
		t.Fatalf("wb_test %+v", b)
	}
	run = &s.liquids.runs[0]
	if !slices.Equal(run.scans, []liquidScan{{Body: "wb_test", Layer: 2}, {Body: "wb_test", Layer: 3}}) {
		t.Fatalf("scans %v", run.scans)
	}
	if !slices.Equal(run.dirty, []int32{int32(beside)}) || !slices.Equal(run.waiting, []liquidWait{{Cell: creature, Reason: reasonCreature}, {Cell: far, Reason: reasonDepth}}) {
		t.Fatalf("dirty %v, waiting %v", run.dirty, run.waiting)
	}
	if d := (LiquidSystem{}).Dirty(s); !slices.Equal(d, []int{0}) {
		t.Fatalf("dirty chunks %v", d)
	}
	requireIndexMatchesABuild(t, s, "the rise")
	s.SetLiquidInputs(nil)
	stepToWater(t, s)
	run = &s.liquids.runs[0]
	if len(run.scans) != 0 || s.volume.At(8, 3, 10) != bt.Water || waitingOf(s, Cell{20, 3, 20}) != reasonDepth {
		t.Fatalf("after the pass: scans %v, (8,3,10) holds %d, waiting %v", run.scans, s.volume.At(8, 3, 10), run.waiting)
	}
}

// TestLiquidInputRoundsHalfUp (R1): each input adds round_half_up(MmPerStep ·
// columns / 4) to each body, so over wb_test's one column 2 mm gives 1 L and
// 1 mm gives none, and wb_test gains 1 L a step.
func TestLiquidInputRoundsHalfUp(t *testing.T) {
	s := workWorld(t)
	column := ColumnArea{X0: 8, Z0: 10, X1: 8, Z1: 10}
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "input_half", Material: "water", Area: column, MmPerStep: 2},
		{ID: "input_quarter", Material: "water", Area: column, MmPerStep: 1}}); err != nil {
		t.Fatal(err)
	}
	for step := int64(1); step <= 3; step++ {
		stepToWater(t, s)
		if b := bodyOf(t, s, "wb_test"); *b.VolumeLiters != 100+step || s.LiquidLedger("water").InputIn != step {
			t.Fatalf("step %d: wb_test %+v, ledger %+v", step, b, s.LiquidLedger("water"))
		}
	}
	if b := bodyOf(t, s, "wb_test"); b.LevelMm != 1412 {
		t.Fatalf("wb_test at %d mm, want 1412 (103 L over one cell)", b.LevelMm)
	}
}

// TestApplyCellsPanicsOnAnOrphanLiquid (Task 4 review, Minor 2): a liquid
// write must name its body (I19).
func TestApplyCellsPanicsOnAnOrphanLiquid(t *testing.T) {
	s := workWorld(t)
	defer func() {
		// The guard's own refusal, before the volume is written: not the index
		// failing on slot 0 afterwards.
		if msg, _ := recover().(string); !strings.Contains(msg, "names no body") || s.volume.At(9, 2, 10) != bt.Stone {
			t.Fatalf("a liquid write with no body: %q", msg)
		}
	}()
	s.applyCells([]cellWrite{{C: Cell{9, 2, 10}, M: bt.Water}})
}

// TestLiquidStepOnACloneLeavesTheOriginal (copies.go): a spill on a clone
// changes neither the original's hash, body list nor liquid index, and the
// original then steps to the clone's state.
func TestLiquidStepOnACloneLeavesTheOriginal(t *testing.T) {
	s := islandState(t)
	addLiters(t, s, "wb_lake", 10000)
	h, bodies := hash(t, s), s.volume.Water()
	c := s.Clone()
	stepToWater(t, c)
	if *bodyOf(t, c, "wb_lake").VolumeLiters != 754950 {
		t.Fatalf("the clone's lake %+v", bodyOf(t, c, "wb_lake"))
	}
	if hash(t, s) != h || !reflect.DeepEqual(s.volume.Water(), bodies) {
		t.Fatal("stepping the clone changed the original")
	}
	requireIndexMatchesABuild(t, s, "the original")
	stepToWater(t, s)
	if hash(t, s) != hash(t, c) {
		t.Fatal("the original stepped elsewhere than its clone")
	}
}

// TestEmptiedWaitersRestoreToTheSameHash (W15): a rise that re-queues the
// last depth waiter leaves the waiting list empty; a restore of that state
// hashes and continues identically.
func TestEmptiedWaitersRestoreToTheSameHash(t *testing.T) {
	s := workWorld(t)
	s.liquids.runs[0].waiting = []liquidWait{{Cell: int64(workDug[6] - 1), Reason: reasonDepth}} // (8,3,10)
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "input_pool", Material: "water", Area: ColumnArea{X0: 8, Z0: 10, X1: 8, Z1: 10}, MmPerStep: 400}}); err != nil {
		t.Fatal(err)
	}
	// Phases 0–2 only: the pass would spread into the re-queued cell and
	// make new waiters beside it (Task 6).
	stepBeforeThePass(t, s)
	if w := s.liquids.runs[0].waiting; len(w) != 0 {
		t.Fatalf("waiting %v after the rise", w)
	}
	bindTestKernel(t, s, LiquidSystem{}, ActionSystem{})
	r := roundTrip(t, s)
	for step := range 4 {
		if hash(t, r) != hash(t, s) {
			t.Fatalf("step %d: the restored state hashes differently", step)
		}
		a, b := stepToWater(t, s), stepToWater(t, r)
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("step %d: outputs differ", step+1)
		}
	}
}
