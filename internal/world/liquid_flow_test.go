package world

import (
	"fmt"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// Phase 3 of the liquid step, the dirty-cell rule (plan 5, Task 6), on the
// work world and on small liquid worlds: spread and minimum depth, drain,
// a pit's fall and creatures, with the helpers the liquid tests share. The
// rule's merges are in liquid_merge_test.go, its lips, falls and pours in
// liquid_falls_test.go, and the pass as a whole in liquid_pass_test.go.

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
	step := scheduledSteps(t, s, l, ActionSystem{})
	for range 400 {
		out := step()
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
	step := scheduledSteps(t, s, l, ActionSystem{})
	for {
		out := step()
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

// A sealed cavity is fixture geometry. Verify that the creature cannot
// excavate it through the roof, then open the roof with a real dig.
func seedPit(t testing.TB, s *State, cmd contracts.ActionCommand) {
	t.Helper()
	if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != contracts.ActionStatusRejected || o.ReasonCode == nil || *o.ReasonCode != contracts.ActionReasonCodeUnknownTarget {
		t.Fatalf("expected hidden pit refusal: %+v", o)
	}
	clearCell(t, s, cellOf(cmd.Action.DigParams.Cell))
}

// pitSteps opens the pit beside wb_test with l.
func pitSteps(t testing.TB, s *State, l LiquidSystem) {
	t.Helper()
	seedPit(t, s, workCommand(s, "cmd_dig009001010000000", digAction(9, 1, 10)))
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
