package world

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// Phase 3 of the liquid step, the dirty-cell rule (plan 5, Task 6), on the
// work world and on small liquid worlds: spread and minimum depth, drain,
// lips and pours, creatures, merges, the write budget and determinism.

// digCell has creature id dig cell c, stepping [l, ActionSystem] until the dig
// is terminal, and returns the drafts of the tick that completed it. Water
// steps on the way may draft flow events.
func digCell(t testing.TB, s *State, l System, id contracts.EntityID, c Cell) StepOutput {
	t.Helper()
	cmd := contracts.ActionCommand{
		CommandID: contracts.CommandID(fmt.Sprintf("cmd_dig%03d%03d%03d%06d", c.X, c.Y, c.Z, s.Tick)), WorldID: s.WorldID, CreatureID: id,
		Issuer: contracts.CommandIssuerTestScript, ObservedTick: s.Tick, ExpiresAtTick: s.Tick + 10, Action: digAction(int64(c.X), int64(c.Y), int64(c.Z)),
	}
	if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("dig %v: %+v", c, o)
	}
	for range 400 {
		out := s.Step([]System{l, ActionSystem{}})
		if o, _ := s.Commands.Outcome(cmd.CommandID); Terminal(o.Status) {
			if o.Status != contracts.ActionStatusCompleted {
				t.Fatalf("dig %v: %+v", c, o)
			}
			return out
		}
	}
	t.Fatalf("dig %v did not finish", c)
	return StepOutput{}
}

// clearCell writes air at c through applyCells, as a dig would, without a
// creature.
func clearCell(t testing.TB, s *State, c Cell) {
	t.Helper()
	if ch := s.applyCells([]cellWrite{{C: c, M: air}}); len(ch) == 0 {
		t.Fatalf("%v is already air", c)
	}
}

// stepWaterWith steps [l, ActionSystem] up to and including the next water
// tick (tick % 5 == 0) and returns that tick's drafts.
func stepWaterWith(t testing.TB, s *State, l LiquidSystem) StepOutput {
	t.Helper()
	for {
		out := s.Step([]System{l, ActionSystem{}})
		if s.Tick%5 == 0 {
			return out
		}
		if len(out.Events) > 0 {
			t.Fatalf("tick %d, off the water cadence, drafted %s", s.Tick, eventsJSON(t, out.Events))
		}
	}
}

// flowOf is out's one flow draft. It checks the draft's shape (W11) and its
// wire validity.
func flowOf(t testing.TB, s *State, out StepOutput) *contracts.BlocksChangedEvent {
	t.Helper()
	var found *contracts.BlocksChangedEvent
	for _, d := range out.Events {
		if e := d.Payload.BlocksChangedEvent; e != nil && e.Cause == contracts.BlockChangeCauseFlow {
			if found != nil {
				t.Fatal("two flow drafts in one tick")
			}
			if d.ActorID != nil || d.CorrelationID != nil || d.SubjectIDs == nil || len(d.SubjectIDs) != 0 {
				t.Fatalf("flow draft %+v", d)
			}
			wireDraft(t, s, d)
			found = e
		}
	}
	if found == nil {
		t.Fatalf("no flow draft in %s", eventsJSON(t, out.Events))
	}
	return found
}

// requireRestores checks a checkpoint of s validates, restores and hashes as
// s does.
func requireRestores(t testing.TB, s *State, after string) *State {
	t.Helper()
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatalf("%s: %v", after, err)
	}
	r, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil {
		t.Fatalf("%s: restore: %v", after, err)
	}
	if hash(t, r) != hash(t, s) {
		t.Fatalf("%s: the restored hash differs", after)
	}
	return r
}

// waitingOf is cell c's waiting reason for the first liquid, or "".
func waitingOf(s *State, c Cell) waitReason {
	i := int64(s.liquids.index.index(c))
	for _, w := range s.liquids.runs[0].waiting {
		if w.Cell == i {
			return w.Reason
		}
	}
	return ""
}

// requirePool checks body id's litres, level and cells per layer.
func requirePool(t testing.TB, s *State, id contracts.WaterBodyID, liters, level int64, layers map[int]int32) {
	t.Helper()
	b := bodyOf(t, s, id)
	if b.VolumeLiters == nil || *b.VolumeLiters != liters || b.LevelMm != level {
		t.Fatalf("tick %d: %s is %s, want %d L at %d mm", s.Tick, id, jsonOf(t, b), liters, level)
	}
	slot := mustSlot(t, s, id)
	for y, n := range s.liquids.index.layers(slot) {
		if n != layers[y] {
			t.Fatalf("tick %d: %s has %d cells in layer %d, want %d (want %v)", s.Tick, id, n, y, layers[y], layers)
		}
	}
}

func water(id contracts.WaterBodyID) *contracts.WaterBodyID { return &id }

// TestDigBesideThePoolSpreads: the first water step after the dig of
// (9,2,10) spreads wb_test into it, in one flow event whose first change is
// the spread, naming its body (I19), followed by the wet-only flips; the
// pool is 2 cells at 1200 mm and 100 L. Nothing moves afterwards.
func TestDigBesideThePoolSpreads(t *testing.T) {
	s := workWorld(t)
	digCell(t, s, LiquidSystem{}, "ent_000001", Cell{9, 2, 10})
	e := flowOf(t, s, stepToWater(t, s))
	want := contracts.BlockCellChange{B: blockPos(9, 2, 10), From: "air", To: "water", Wet: false, Body: water("wb_test")}
	if len(e.Changes) < 2 || jsonOf(t, e.Changes[0]) != jsonOf(t, want) {
		t.Fatalf("changes %s, want %s first", jsonOf(t, e.Changes), jsonOf(t, want))
	}
	for _, ch := range e.Changes[1:] {
		if ch.From != ch.To || ch.Body != nil {
			t.Fatalf("change %+v after the spread is not wet-only", ch)
		}
	}
	requirePool(t, s, "wb_test", 100, 1200, map[int]int32{2: 2})
	if len(e.Water.Bodies) != 1 || e.Water.Bodies[0].ID != "wb_test" || e.Water.Bodies[0].LevelMm != 1200 || len(e.Water.Removed) != 0 {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	requireIndexMatchesABuild(t, s, "the spread")
	if len(s.liquids.runs[0].dirty) != 0 {
		t.Fatalf("dirty after the pass: %v", s.liquids.runs[0].dirty)
	}
	for range 4 {
		noBlocksChanged(t, stepToWater(t, s))
	}
}

// TestMinimumDepthStopsAFilm (W2): two digs give the pool 3 cells at
// 1133 mm. A fourth cell would leave 1100 mm, 100 mm in its layer, below
// water's 125 mm, so the third dig stays air and waits for depth.
func TestMinimumDepthStopsAFilm(t *testing.T) {
	s := workWorld(t)
	digCell(t, s, LiquidSystem{}, "ent_000001", Cell{9, 2, 10})
	digCell(t, s, LiquidSystem{}, "ent_000001", Cell{10, 2, 10})
	stepToWater(t, s)
	requirePool(t, s, "wb_test", 100, 1133, map[int]int32{2: 3})
	digCell(t, s, LiquidSystem{}, "ent_000001", Cell{11, 2, 10})
	noBlocksChanged(t, stepToWater(t, s))
	if s.volume.At(11, 2, 10) != air || waitingOf(s, Cell{11, 2, 10}) != reasonDepth {
		t.Fatalf("(11,2,10) holds %d, waiting %q", s.volume.At(11, 2, 10), waitingOf(s, Cell{11, 2, 10}))
	}
	requirePool(t, s, "wb_test", 100, 1133, map[int]int32{2: 3})
	// A depth waiter is not a chunk the next step reads first (Dirty).
	if d := (LiquidSystem{}).Dirty(s); len(d) != 0 {
		t.Fatalf("dirty chunks %v", d)
	}
	requireRestores(t, s, "the depth waiter")
}

// pitSteps digs the pit (9,1,10) then (9,2,10) beside wb_test with l.
func pitSteps(t testing.TB, s *State, l LiquidSystem) {
	t.Helper()
	digCell(t, s, l, "ent_000001", Cell{9, 1, 10})
	digCell(t, s, l, "ent_000001", Cell{9, 2, 10})
}

// TestPitBesideThePoolOpensAFall (I8, I7, I6, I15): the dug (9,2,10) is a
// lip over the pit (9,1,10), whose floor is bedrock. Its pour is the lip's
// spill-law share, 100 − LitersAt(1375) = 6 L, which forms wb_f000001 at the
// landing, 524 mm. wb_test keeps 94 L at 1376 mm and falls into it.
func TestPitBesideThePoolOpensAFall(t *testing.T) {
	s := workWorld(t)
	pitSteps(t, s, LiquidSystem{})
	e := flowOf(t, s, stepToWater(t, s))
	want := []contracts.BlockCellChange{
		{B: blockPos(9, 1, 10), From: "air", To: "water", Body: water("wb_f000001")},
		{B: blockPos(9, 1, 9), From: "dirt", To: "dirt", Wet: true},
		{B: blockPos(10, 1, 10), From: "dirt", To: "dirt", Wet: true},
		{B: blockPos(9, 1, 11), From: "dirt", To: "dirt", Wet: true},
	}
	if jsonOf(t, e.Changes) != jsonOf(t, want) {
		t.Fatalf("changes %s, want %s", jsonOf(t, e.Changes), jsonOf(t, want))
	}
	six, ninetyFour := int64(6), int64(94)
	wantBodies := []contracts.WaterBody{
		{ID: "wb_f000001", Kind: contracts.WaterBodyKindPool, Anchor: blockPos(9, 1, 10), LevelMm: 524, VolumeLiters: &six, Falls: []contracts.WaterFall{}},
		{ID: "wb_test", Kind: contracts.WaterBodyKindPool, Anchor: blockPos(8, 2, 10), LevelMm: 1376, VolumeLiters: &ninetyFour,
			Falls: []contracts.WaterFall{{At: blockPos(8, 2, 10), To: "wb_f000001"}}},
	}
	if jsonOf(t, e.Water.Bodies) != jsonOf(t, wantBodies) || len(e.Water.Removed) != 0 || jsonOf(t, s.volume.Water()) != jsonOf(t, wantBodies) {
		t.Fatalf("water %s, body list %s", jsonOf(t, e.Water), jsonOf(t, s.volume.Water()))
	}
	if s.liquids.nextBody != 2 {
		t.Fatalf("next body %d", s.liquids.nextBody)
	}
	requireIndexMatchesABuild(t, s, "the pour")
	requireRestores(t, s, "the pour")
	for range 20 {
		noBlocksChanged(t, stepToWater(t, s))
	}
	if jsonOf(t, s.volume.Water()) != jsonOf(t, wantBodies) {
		t.Fatalf("body list moved to %s", jsonOf(t, s.volume.Water()))
	}
}

// TestDrainEmptiesCellsAboveTheLevel (W2, the drain row): a water cell of
// wb_test above its 1400 mm level drains at the next step. The level and
// every fingerprinted field stay, so the event lists no body.
func TestDrainEmptiesCellsAboveTheLevel(t *testing.T) {
	s := workWorld(t)
	s.applyCells([]cellWrite{{C: Cell{8, 3, 10}, M: bt.Water, Body: mustSlot(t, s, "wb_test")}})
	requireRestores(t, s, "a cell above the level")
	e := flowOf(t, s, stepToWater(t, s))
	if want := (contracts.BlockCellChange{B: blockPos(8, 3, 10), From: "water", To: "air"}); len(e.Changes) == 0 || jsonOf(t, e.Changes[0]) != jsonOf(t, want) {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	if len(e.Water.Bodies) != 0 || len(e.Water.Removed) != 0 {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	requirePool(t, s, "wb_test", 100, 1400, map[int]int32{2: 1})
	requireIndexMatchesABuild(t, s, "the drain")
}

// TestCreatureBlocksTheFrontier (W13, I11): no water enters a creature's
// feet cell; the cell waits with reason creature, which the next step reads
// first, and spreads at the step after the creature leaves.
func TestCreatureBlocksTheFrontier(t *testing.T) {
	s := workWorld(t)
	digCell(t, s, LiquidSystem{}, "ent_000001", Cell{9, 2, 10})
	placeCreature(t, s, "ent_000002", Cell{9, 2, 10})
	for range 3 {
		noBlocksChanged(t, stepToWater(t, s))
		if s.volume.At(9, 2, 10) != air || waitingOf(s, Cell{9, 2, 10}) != reasonCreature {
			t.Fatalf("(9,2,10) holds %d, waiting %q", s.volume.At(9, 2, 10), waitingOf(s, Cell{9, 2, 10}))
		}
		if d := (LiquidSystem{}).Dirty(s); !slices.Equal(d, []int{0}) {
			t.Fatalf("dirty chunks %v", d)
		}
	}
	requireRestores(t, s, "the creature waiter")
	placeCreature(t, s, "ent_000002", Cell{12, 3, 8})
	e := flowOf(t, s, stepToWater(t, s))
	if e.Changes[0].B != blockPos(9, 2, 10) || e.Changes[0].To != "water" || waitingOf(s, Cell{9, 2, 10}) != "" {
		t.Fatalf("changes %s, waiting %v", jsonOf(t, e.Changes), s.liquids.runs[0].waiting)
	}
	requirePool(t, s, "wb_test", 100, 1200, map[int]int32{2: 2})
}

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
	cells := map[Cell]uint16{}
	for x := range 32 {
		for z := range 32 {
			cells[Cell{x, 2, z}] = bt.Stone
		}
	}
	var bodies []contracts.WaterBody
	for _, p := range pools {
		for x := p.x0; x <= p.x1; x++ {
			cells[Cell{x, 2, 10}] = bt.Water
		}
		bodies = append(bodies, pool(p.id, Cell{p.x0, 2, 10}, nil, []int32{0, 0, int32(p.x1 - p.x0 + 1)}, p.level))
	}
	slices.SortFunc(bodies, func(a, b contracts.WaterBody) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return liquidWorld(t, cells, bodies)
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
	return liquidWorld(t, cells, []contracts.WaterBody{
		pool("wb_b", Cell{10, 4, 10}, nil, []int32{0, 0, 0, 0, 4}, bLevel),
		pool("wb_d", Cell{12, 2, 10}, nil, d, dLevel),
	})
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
// wb_b has no fall. Rain lifts wb_b to 2475 mm in phase 0; at commit wb_d is
// lower, and wb_b's fall into it is listed.
func TestFallTargetIsLowerAtCommit(t *testing.T) {
	s := lipWorld(t, 2375, 2400, air)
	if f := bodyOf(t, s, "wb_b").Falls; len(f) != 0 {
		t.Fatalf("falls %v", f)
	}
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "rain_b", Material: "water", Area: ColumnArea{X0: 10, Z0: 10, X1: 11, Z1: 11}, MmPerStep: 100}}); err != nil {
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
// Rain over wb_a's columns, 100 L a step, feeds it, as river_13's pours fed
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
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "rain_a", Material: "water", Area: ColumnArea{X0: 5, Z0: 10, X1: 8, Z1: 10}, MmPerStep: 100}}); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestClosingFallMergesEqualLevels (W5, I7, the Task 8 ruling): rain lifts
// wb_a to 2475 mm and its lip opens a fall into wb_lake. The next step wb_a
// spills back to 2375 mm, wb_lake's level: the fall closes, its lip returns
// to the dirty set, and the same step's pass makes the connecting write at
// (9,4,10), which merges wb_a into wb_lake (the larger start volume). Rain
// then raises the lake to its spill level, which passes the rain on to the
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

// TestDrainMovesTheAnchor (W7): wb_a's anchor (4,3,10) lies above its level
// (1400 mm, 100 L) and drains; the anchor moves to its smallest-index
// same-body face-neighbour, (4,2,10), and the event lists the body for it.
func TestDrainMovesTheAnchor(t *testing.T) {
	s := liquidWorld(t, basinCells(map[Cell]uint16{{4, 2, 10}: bt.Water, {4, 3, 10}: bt.Water}),
		[]contracts.WaterBody{pool("wb_a", Cell{4, 3, 10}, nil, []int32{0, 0, 1, 1}, 1400)})
	s.liquids.markDirty([]int32{s.liquids.index.index(Cell{4, 3, 10})})
	e := flowOf(t, s, stepToWater(t, s))
	if ch := e.Changes[0]; ch.B != blockPos(4, 3, 10) || ch.To != "air" {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	if len(e.Water.Bodies) != 1 || e.Water.Bodies[0].Anchor != blockPos(4, 2, 10) {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	requirePool(t, s, "wb_a", 100, 1400, map[int]int32{2: 1})
	requireIndexMatchesABuild(t, s, "the anchor move")
	requireRestores(t, s, "the anchor move")
}

// TestLastCellDrainRemovesTheBody (I9): a pool at 0 L sits at its lowest
// layer's bottom, so its last cell drains and the step removes the body.
func TestLastCellDrainRemovesTheBody(t *testing.T) {
	s := liquidWorld(t, basinCells(map[Cell]uint16{{4, 2, 10}: bt.Water}),
		[]contracts.WaterBody{pool("wb_z", Cell{4, 2, 10}, nil, []int32{0, 0, 1}, 1000)})
	s.liquids.markDirty([]int32{s.liquids.index.index(Cell{4, 2, 10})})
	e := flowOf(t, s, stepToWater(t, s))
	if ch := e.Changes[0]; ch.B != blockPos(4, 2, 10) || ch.To != "air" || ch.Body != nil {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	if len(e.Water.Bodies) != 0 || !slices.Equal(e.Water.Removed, []contracts.WaterBodyID{"wb_z"}) || len(s.volume.Water()) != 0 {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	if _, ok := s.liquids.index.slotOf("wb_z"); ok {
		t.Fatal("the index still holds wb_z")
	}
	requireIndexMatchesABuild(t, s, "the removal")
	requireRestores(t, s, "the removal")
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
// claimant wb_c (1400 mm) spreads into it, and the one write merges wb_a
// into wb_c (equal starts, the smaller ID: wb_a survives) and then wb_a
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
