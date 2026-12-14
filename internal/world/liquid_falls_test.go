package world

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// Lips, falls and pours of the dirty-cell rule (plan 5, W3, I6-I8, Task 6
// and Task 8): a lip with no fall, a fall's target at commit, the connecting
// write, the closing fall and the spring's capped pour.

// lipWorld is a liquidWorld where wb_b has a counted lip over a body that is
// not lower:
//   - wb_b fills x 10–11, z 10–11 at y4 on stone, walled, at bLevel; its lip
//     is (12,4,10), over (12,3,10), which holds under: air, or wb_d's water;
//   - wb_d fills x 12–13, z 10–11 at y2, walled and capped by stone at y3
//     except (12,3,10), at dLevel, which may lie above its region (I27 lets a
//     test world hold that).
func lipWorld(t *testing.T, bLevel, dLevel int64, under uint16) *State {
	t.Helper()
	cells := map[Cell]uint16{}
	for x := 9; x <= 14; x++ {
		for z := 9; z <= 12; z++ {
			cells[Cell{x, 2, z}], cells[Cell{x, 3, z}], cells[Cell{x, 4, z}] = bt.Stone, bt.Stone, bt.Stone
		}
	}
	for x := 10; x <= 11; x++ {
		for z := 10; z <= 11; z++ {
			cells[Cell{x, 4, z}] = bt.Water
			cells[Cell{x + 2, 2, z}] = bt.Water
		}
	}
	cells[Cell{12, 4, 10}], cells[Cell{12, 3, 10}] = air, under
	d := []int32{0, 0, 4}
	if under != air {
		d = append(d, 1)
	}
	s := liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_b", Cell{10, 4, 10}, nil, []int32{0, 0, 0, 0, 4}, bLevel),
		pool("wb_d", Cell{12, 2, 10}, nil, d, dLevel),
	})
	if under == air {
		// Isolate the lip rule from the overfilled receiver's upward
		// spread. Leave the artificial air gap in place for this test.
		run := &s.liquids.runs[0]
		if !slices.Equal(run.dirty, []int32{s.liquids.index.index(Cell{12, 3, 10})}) {
			t.Fatalf("unexpected opening spreads %v", run.dirty)
		}
		run.dirty = nil
	}
	return s
}

// TestNoFallBodyLosesNothing (the Task 5 review's Minor 1): wb_b holds 100 L
// above its spill level, 2375 mm, and its one counted lip falls onto wb_d,
// which is not lower. Phase 1 moves nothing (no fall), the lip waits in the
// dirty set (I7), and no litre is lost.
func TestNoFallBodyLosesNothing(t *testing.T) {
	s := lipWorld(t, 2475, 2600, air)
	b := mustSlot(t, s, "wb_b")
	if p := s.planSpill(b); p.lipCells != 1 || len(p.falls) != 0 || p.spill != 2375 {
		t.Fatalf("plan %+v", p)
	}
	start := finiteLiters(s)
	for step := range 3 {
		noBlocksChanged(t, stepToWater(t, s))
		requirePool(t, s, "wb_b", 475, 2475, map[int]int32{4: 4})
		requireLedger(t, s, start)
		if lip := s.liquids.index.index(Cell{12, 4, 10}); !slices.Contains(s.liquids.runs[0].dirty, lip) {
			t.Fatalf("step %d: the lip left the dirty set %v", step+1, s.liquids.runs[0].dirty)
		}
	}
	requireRestores(t, s, "the waiting lip")
}

// TestFallTargetIsLowerAtCommit (I7, the Task 5 fix round's open mutation):
// wb_d (2400 mm) is not lower than wb_b (2375 mm) as the step begins, so
// wb_b has no fall. Input lifts wb_b to 2475 mm in phase 0; at commit wb_d is
// lower, and wb_b's fall into it is listed.
func TestFallTargetIsLowerAtCommit(t *testing.T) {
	s := lipWorld(t, 2375, 2400, air)
	if f := bodyOf(t, s, "wb_b").Falls; len(f) != 0 {
		t.Fatalf("falls %v", f)
	}
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "input_b", Material: "water", Area: ColumnArea{X0: 10, Z0: 10, X1: 11, Z1: 11}, MmPerStep: 100}}); err != nil {
		t.Fatal(err)
	}
	stepToWater(t, s)
	requirePool(t, s, "wb_b", 475, 2475, map[int]int32{4: 4})
	if f := bodyOf(t, s, "wb_b").Falls; !slices.Equal(f, []contracts.WaterFall{{At: blockPos(11, 4, 10), To: "wb_d"}}) {
		t.Fatalf("falls %v, want wb_d now lower", f)
	}
	requireRestores(t, s, "the fall at commit")
}

// TestNotLowerTargetMergesWithOneWrite (I7): wb_b and wb_d stand at the
// same level, 2476 mm, and the cell under wb_b's lip holds wb_d's water.
// wb_b claims the lip (the smaller ID at an equal level), its trace lands on
// wb_d, which is not lower, so one connecting write makes the lip wb_b's
// water and merges the two: wb_d survives on its larger start volume (744 L
// against 476), holding 1,220 L over 2:4, 3:1, 4:5 at 2476 mm. The phase-1
// guard sent the overflowing lip back to the dirty set.
func TestNotLowerTargetMergesWithOneWrite(t *testing.T) {
	s := lipWorld(t, 2476, 2476, bt.Water)
	edge := Cell{12, 4, 10}
	if f := s.classify(edge, waterSpec(t, s)); f.Kind != lip || f.Body != mustSlot(t, s, "wb_b") || f.Target != mustSlot(t, s, "wb_d") || f.Landing != edge {
		t.Fatalf("the lip classifies %+v", f)
	}
	start := finiteLiters(s)
	e := flowOf(t, s, stepToWater(t, s))
	want := contracts.BlockCellChange{B: posOf(edge), From: "air", To: "water", Body: water("wb_d")}
	if jsonOf(t, e.Changes[0]) != jsonOf(t, want) || !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_b"}) {
		t.Fatalf("event %s", jsonOf(t, e))
	}
	requirePool(t, s, "wb_d", 1220, 2476, map[int]int32{2: 4, 3: 1, 4: 5})
	if finiteLiters(s) != start || len(s.volume.Water()) != 1 {
		t.Fatalf("body list %s", jsonOf(t, s.volume.Water()))
	}
	requireIndexMatchesABuild(t, s, "the connecting write")
	requireRestores(t, s, "the connecting write")
	noBlocksChanged(t, stepToWater(t, s))
}

// shelfWorld is the lake breach's end in small (Task 8): a source pool on a
// shelf whose lip stands over a lower pool's water, both with their lowest
// lip in layer 4, so both spill at 2375 mm. Along z = 10, walled at z 9 and
// 11, in a stone block x 3–21, y 2–4:
//   - wb_a, the source, fills (5..8, 4, 10) on stone at 2375 mm (375 L); its
//     one lip is (9,4,10), over wb_lake's (9,3,10);
//   - wb_lake fills (9..13, 3, 10) and (12..14, 4, 10) at 2375 mm (906 L);
//     its one lip is (15,4,10), over the air (15,3,10) and the sea;
//   - wb_sea fills (15..17, 2, 10) at 1375 mm.
//
// Input over wb_a's columns, 100 L a step, feeds it, as river_13's pours fed
// wb_f000003 over the lake.
func shelfWorld(t *testing.T) *State {
	t.Helper()
	cells := map[Cell]uint16{}
	for x := 3; x <= 21; x++ {
		for y := 2; y <= 4; y++ {
			for z := 9; z <= 11; z++ {
				cells[Cell{x, y, z}] = bt.Stone
			}
		}
	}
	for x := 5; x <= 8; x++ {
		cells[Cell{x, 4, 10}] = bt.Water
	}
	for x := 9; x <= 13; x++ {
		cells[Cell{x, 3, 10}] = bt.Water
	}
	for x := 12; x <= 14; x++ {
		cells[Cell{x, 4, 10}] = bt.Water
	}
	for x := 15; x <= 17; x++ {
		cells[Cell{x, 2, 10}] = bt.Water
	}
	cells[Cell{9, 4, 10}], cells[Cell{15, 4, 10}], cells[Cell{15, 3, 10}] = air, air, air
	lake := pool("wb_lake", Cell{9, 3, 10}, nil, []int32{0, 0, 0, 5, 3}, 2375)
	lake.Falls = []contracts.WaterFall{{At: posOf(Cell{14, 4, 10}), To: "wb_sea"}}
	s := liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_a", Cell{5, 4, 10}, nil, []int32{0, 0, 0, 0, 4}, 2375),
		lake,
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: posOf(Cell{15, 2, 10}), LevelMm: 1375, Falls: []contracts.WaterFall{}},
	})
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "input_a", Material: "water", Area: ColumnArea{X0: 5, Z0: 10, X1: 8, Z1: 10}, MmPerStep: 100}}); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestClosingFallMergesEqualLevels (W5, I7, the Task 8 ruling): input lifts
// wb_a to 2475 mm and its lip opens a fall into wb_lake. The next step wb_a
// spills back to 2375 mm, wb_lake's level: the fall closes, its lip returns
// to the dirty set, and the same step's pass makes the connecting write at
// (9,4,10), which merges wb_a into wb_lake (the larger start volume). Input
// then raises the lake to its spill level, which passes the input on to the
// sea, and the world comes to rest. Without the closing lip, wb_a would
// swing between 2375 mm with no fall and 2475 mm with one on every step,
// publishing a flow event forever.
func TestClosingFallMergesEqualLevels(t *testing.T) {
	s := shelfWorld(t)
	start := finiteLiters(s)
	flow := map[int]bool{}
	for step := 1; step <= 30; step++ {
		out := stepToWater(t, s)
		for _, d := range out.Events {
			if d.Payload.BlocksChangedEvent != nil {
				flowOf(t, s, out)
				flow[step] = true
			}
		}
		requireLedger(t, s, start)
		switch step {
		case 1:
			if b := bodyOf(t, s, "wb_a"); b.LevelMm != 2475 || !slices.Equal(b.Falls, []contracts.WaterFall{{At: blockPos(8, 4, 10), To: "wb_lake"}}) {
				t.Fatalf("step 1: wb_a %s", jsonOf(t, b))
			}
		case 2:
			if _, ok := s.liquids.index.slotOf("wb_a"); ok {
				t.Fatalf("step 2: wb_a is still a body: %s", jsonOf(t, s.volume.Water()))
			}
			requirePool(t, s, "wb_lake", 1281, 2328, map[int]int32{3: 5, 4: 8})
		}
	}
	for step := 4; step <= 30; step++ {
		if flow[step] {
			t.Fatalf("step %d published a flow event; flow steps %v", step, flow)
		}
	}
	requirePool(t, s, "wb_lake", 1375, 2375, map[int]int32{3: 5, 4: 8})
	if b := bodyOf(t, s, "wb_lake"); !slices.Equal(b.Falls, []contracts.WaterFall{{At: blockPos(14, 4, 10), To: "wb_sea"}}) || b.Anchor != blockPos(9, 3, 10) {
		t.Fatalf("wb_lake %s", jsonOf(t, b))
	}
	requireIndexMatchesABuild(t, s, "the rest")
	requireRestores(t, s, "the rest")
}

// TestSpringPourIsCappedByItsRelease (W4, I8; the Task 6 review's carried
// item): wb_spring, 40 L a tick, has two counted lips: (7,4,10) over wb_low,
// its fall, and (4,4,11) over solid. Phase 1 sends the step's 200 L through
// the fall, all a spring can emit; the pour at (4,4,11) in phase 3 then has
// nothing left to send, so no body forms and springOut grows by 200 only.
func TestSpringPourIsCappedByItsRelease(t *testing.T) {
	set := map[Cell]uint16{{7, 2, 10}: bt.Water, {8, 2, 10}: bt.Water, {7, 4, 11}: bt.Stone, {4, 4, 10}: bt.Stone}
	for x := 5; x <= 6; x++ {
		for z := 10; z <= 11; z++ {
			set[Cell{x, 3, z}], set[Cell{x, 4, z}] = bt.Stone, bt.Water
		}
		set[Cell{x, 4, 9}], set[Cell{x, 4, 12}] = bt.Stone, bt.Stone
	}
	inflow := int64(40)
	spring := contracts.WaterBody{ID: "wb_spring", Kind: contracts.WaterBodyKindSpring, Anchor: posOf(Cell{5, 4, 10}), LevelMm: 2375,
		InflowLitersPerTick: &inflow, Falls: []contracts.WaterFall{{At: posOf(Cell{6, 4, 10}), To: "wb_low"}}}
	s := liquidWorld(t, basinCells(set), []contracts.WaterBody{pool("wb_low", Cell{7, 2, 10}, nil, []int32{0, 0, 2}, 1200), spring})
	start := finiteLiters(s)
	s.liquids.markDirty([]int32{s.liquids.index.index(Cell{4, 4, 11})})
	stepToWater(t, s)
	if l := s.LiquidLedger("water"); l != (liquidLedger{SpringOut: 200}) || len(s.volume.Water()) != 2 {
		t.Fatalf("ledger %+v, bodies %s", l, jsonOf(t, s.volume.Water()))
	}
	if b := bodyOf(t, s, "wb_low"); *b.VolumeLiters != 300 {
		t.Fatalf("wb_low %s", jsonOf(t, b))
	}
	requireLedger(t, s, start)
	requireRestores(t, s, "the spring step")
}

// Four water cells occupy one square metre, with separate dry landings
// to the west and east. Each millimetre above the lip funds one litre.
func TestSpillSharesAcrossDryLips(t *testing.T) {
	for _, tc := range []struct {
		name           string
		excess         int64
		spring, spread bool
	}{
		{"at head", 0, false, false},
		{"two litres", 2, false, false},
		{"even", 100, false, false},
		{"remainder", 101, false, false},
		{"spring", 0, true, false},
		{"spring reaches new outlets", 0, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cells := map[Cell]uint16{}
			stone := blockBox{min: Cell{4, 2, 7}, max: Cell{11, 4, 9}}
			stone.each(func(c Cell) { cells[c] = bt.Stone })
			for x := 6; x <= 9; x++ {
				cells[Cell{x, 4, 8}] = bt.Water
			}
			for _, x := range []int{5, 10} {
				for y := 2; y <= 4; y++ {
					cells[Cell{x, y, 8}] = air
				}
			}
			source := pool("wb_source", Cell{7, 4, 8}, nil, []int32{0, 0, 0, 0, 4}, 2375+tc.excess)
			if tc.spring {
				source.Kind = contracts.WaterBodyKindSpring
				source.VolumeLiters = nil
				source.InflowLitersPerTick = new(int64(40))
			}
			if tc.spread {
				// The spring spreads onto two stone shoulders before discovering
				// the drops. The second discovery must not renew its allowance.
				cells[Cell{6, 4, 8}] = air
				cells[Cell{9, 4, 8}] = air
			}
			s := liquidWorld(t, cells, []contracts.WaterBody{source})
			opening := finiteLiters(s)
			stepToWater(t, s)
			requireLedger(t, s, opening)
			share := tc.excess / 2
			if tc.spring {
				share = 100
				if out := s.LiquidLedger("water").SpringOut; out != 200 || finiteLiters(s) != 200 {
					t.Fatalf("spring released %d L, finite %d L, want 200 L", out, finiteLiters(s))
				}
			} else if got := *bodyOf(t, s, source.ID).VolumeLiters; got != opening-2*share {
				t.Fatalf("source kept %d L, want %d L", got, opening-2*share)
			}
			if !tc.spread && share > 0 {
				for _, x := range []int{5, 10} {
					b := s.liquids.index.slotAt(Cell{x, 2, 8})
					if b == 0 || s.liquids.index.litersOf(b) != share {
						t.Fatalf("landing x=%d, want %d L: %s", x, share, jsonOf(t, s.volume.Water()))
					}
				}
			}
			r := requireRestores(t, s, "after first pours")
			for _, w := range []*State{s, r} {
				stepToWater(t, w)
				requireLedger(t, w, opening)
			}
			if hash(t, s) != hash(t, r) {
				t.Fatal("spill diverged after restore")
			}
		})
	}
}

// The existing fall receives the entire two-lip allowance in phase 1.
// A layer scan or a merge can bring the dry lip back to the dirty pass.
// Neither may spend the same allowance a second time.
func TestDryLipSharesStepCapWithFall(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		merge, spring, extra bool
	}{
		{"layer scan", false, false, false},
		{"merge into pool", true, false, false},
		{"merge into spring", true, true, false},
		{"spring with spare outlet", true, true, true},
		{"pool with spare outlet", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cells := map[Cell]uint16{}
			stone := blockBox{min: Cell{4, 2, 5}, max: Cell{23, 4, 14}}
			west := blockBox{min: Cell{5, 4, 6}, max: Cell{12, 4, 13}}
			east := blockBox{min: Cell{14, 4, 6}, max: Cell{21, 4, 11}}
			stone.each(func(c Cell) { cells[c] = bt.Stone })
			west.each(func(c Cell) { cells[c] = bt.Water })
			east.each(func(c Cell) { cells[c] = bt.Water })
			if tc.extra {
				for y := 2; y <= 4; y++ {
					cells[Cell{4, y, 12}] = air
				}
			}
			for _, z := range []int{8, 10} {
				for y := 2; y <= 4; y++ {
					cells[Cell{22, y, z}] = air
				}
			}
			cells[Cell{22, 2, 8}] = bt.Water
			sea := contracts.WaterBody{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: posOf(Cell{22, 2, 8}), LevelMm: 1375, Falls: []contracts.WaterFall{}}
			a := pool("wb_a", Cell{5, 4, 8}, nil, []int32{0, 0, 0, 0, 64}, 2401)
			if tc.spring {
				a.Kind, a.VolumeLiters = contracts.WaterBodyKindSpring, nil
				a.InflowLitersPerTick = new(int64(40))
			}
			level := int64(2520)
			if tc.merge {
				// A fills the gap and inherits B's outlets after B has spilled.
				cells[Cell{13, 4, 8}] = air
				level = 2480
			}
			b := pool("wb_b", Cell{14, 4, 8}, nil, []int32{0, 0, 0, 0, 48}, level)
			b.Falls = []contracts.WaterFall{{At: posOf(Cell{21, 4, 8}), To: sea.ID}}
			s := liquidWorld(t, cells, []contracts.WaterBody{a, b, sea})
			opening := finiteLiters(s)
			stepToWater(t, s)
			requireLedger(t, s, opening)
			want := 2 * waterSpec(t, s).Cap
			if _, present := s.liquids.index.slotOf(b.ID); present == tc.merge {
				t.Fatalf("expected merge %t, wb_b present %t", tc.merge, present)
			}
			if received := s.LiquidLedger("water").SeaIn; received != want {
				t.Fatalf("sea received %d L, want %d L", received, want)
			}
			// A third lip leaves room for the spring's own 200 L supply.
			// Its two dry landings get one third each. B's release used
			// lip capacity but did not use up the spring's inflow.
			var shares [2]int64
			if tc.extra && tc.spring {
				shares = [2]int64{200 / 3, 200 / 3}
			} else if tc.extra {
				// A finite union's third lip leaves 625 L of the step's
				// capacity. Its 332 L excess is less than an equal share
				// of the supply before B's release, so the first dry lip
				// the pass pops takes all of it and the union rests at its
				// spill level.
				shares = [2]int64{332, 0}
				if b := bodyOf(t, s, a.ID); b.LevelMm != 2375 {
					t.Fatalf("union at %d mm, want its spill level", b.LevelMm)
				}
			}
			for i, c := range []Cell{{22, 2, 10}, {4, 2, 12}} {
				x := s.liquids.index
				slot := x.slotAt(c)
				if (slot == 0 && shares[i] != 0) || (slot != 0 && x.litersOf(slot) != shares[i]) {
					t.Fatalf("landing %v, want %d L: %s", c, shares[i], jsonOf(t, s.volume.Water()))
				}
			}
			requireRestores(t, s, "after the spill")
		})
	}
}

// A fall that closes and merges in the step it pours moves water within
// the merged body: it never left through an outlet. The survivor's two
// dry lips must split its excess evenly, whichever body survives.
//
// wb_a fills x 5..8 on y4 over z 10..11, or z 9..12 when it is the
// larger, and falls at (8,4,10) through the lip (9,4,10) into wb_lake.
// The lake fills (9..13, 3, 10) and (12..14, 4, 9..11) at its spill
// level, 2375 mm. Its dry lips (15,4,10) and (13,4,12) drop to stone at
// y1. The release lifts the lake above wb_a, so the fall closes and the
// connecting write merges them; the gap cell takes 94 L of the release.
func TestClosedFallMergeSharesDryLips(t *testing.T) {
	for _, tc := range []struct {
		name     string
		z0, z1   int
		level    int64
		survivor contracts.WaterBodyID
		share    int64
		spring   bool
	}{
		{"lake survives", 10, 11, 2475, "wb_lake", 53, false},
		{"source survives", 9, 12, 2440, "wb_a", 83, false},
		// The spring sends its whole 200 L supply into the lake, which
		// rises past it and merges. The union's two dry lips count, but
		// get supply − own = 0 L (TestMergeSpillKeepsSpringOwnRelease).
		{"spring source survives", 10, 10, 2400, "wb_a", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cells := map[Cell]uint16{}
			stone := blockBox{min: Cell{3, 2, 7}, max: Cell{21, 4, 13}}
			stone.each(func(c Cell) { cells[c] = bt.Stone })
			source := blockBox{min: Cell{5, 4, tc.z0}, max: Cell{8, 4, tc.z1}}
			source.each(func(c Cell) { cells[c] = bt.Water })
			lake := blockBox{min: Cell{12, 4, 9}, max: Cell{14, 4, 11}}
			lake.each(func(c Cell) { cells[c] = bt.Water })
			for x := 9; x <= 13; x++ {
				cells[Cell{x, 3, 10}] = bt.Water
			}
			cells[Cell{9, 4, 10}] = air
			for y := 2; y <= 4; y++ {
				cells[Cell{15, y, 10}] = air
				cells[Cell{13, y, 12}] = air
			}
			a := pool("wb_a", Cell{5, 4, tc.z0}, nil, []int32{0, 0, 0, 0, int32(4 * (tc.z1 - tc.z0 + 1))}, tc.level)
			a.Falls = []contracts.WaterFall{{At: posOf(Cell{8, 4, 10}), To: "wb_lake"}}
			if tc.spring {
				a.Kind, a.VolumeLiters = contracts.WaterBodyKindSpring, nil
				a.InflowLitersPerTick = new(int64(40))
			}
			s := liquidWorld(t, cells, []contracts.WaterBody{a, pool("wb_lake", Cell{9, 3, 10}, nil, []int32{0, 0, 0, 5, 9}, 2375)})
			opening := finiteLiters(s)
			stepToWater(t, s)
			requireLedger(t, s, opening)
			x := s.liquids.index
			pours := 2
			if tc.share == 0 {
				pours = 0
			}
			if bodies := s.volume.Water(); len(bodies) != 1+pours || x.idOf(x.slotAt(Cell{9, 4, 10})) != tc.survivor {
				t.Fatalf("expected %s to absorb the other and %d pours: %s", tc.survivor, pours, jsonOf(t, bodies))
			}
			for _, c := range []Cell{{15, 2, 10}, {13, 2, 12}} {
				if slot := x.slotAt(c); (slot == 0) != (tc.share == 0) || slot != 0 && x.litersOf(slot) != tc.share {
					t.Fatalf("landing %v, want %d L: %s", c, tc.share, jsonOf(t, s.volume.Water()))
				}
			}
			requireRestores(t, s, "after the merge and pours")
		})
	}
}

// Merging the lake a spring just fell into leaves the union's used lip
// capacity below the spring's own release: the 200 L stayed inside. The
// "spring source survives" row of TestClosedFallMergeSharesDryLips shows
// its dry pours stay bounded by supply − own, which is conservative.
func TestMergeSpillKeepsSpringOwnRelease(t *testing.T) {
	tick := &liquidTick{
		merged:    map[contracts.WaterBodyID]contracts.WaterBodyID{},
		released:  map[contracts.WaterBodyID]spillUse{"wb_a": {total: 200, own: 200}},
		transfers: []spillTransfer{{from: "wb_a", to: "wb_lake", litres: 200}},
	}
	tick.mergeSpill("wb_a", "wb_lake")
	if got := tick.released["wb_a"]; got != (spillUse{total: 0, own: 200}) || tick.merged["wb_lake"] != "wb_a" {
		t.Fatalf("union uses %+v", got)
	}
}
