package world

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

func blockPos(x, y, z int64) contracts.BlockPos { return contracts.BlockPos{X: x, Y: y, Z: z} }

func digAction(x, y, z int64) contracts.ActionParams {
	return contracts.ActionParams{DigParams: &contracts.DigParams{Cell: blockPos(x, y, z)}}
}

func buildAction(item contracts.Slug, x, y, z int64) contracts.ActionParams {
	return contracts.ActionParams{BuildBlockParams: &contracts.BuildBlockParams{ItemType: item, Cell: blockPos(x, y, z)}}
}

func moveAction(x, y, z float64) contracts.ActionParams {
	return contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &contracts.Vec3{X: x, Y: y, Z: z}, ArriveWithinMeters: ptr(0.0)}}
}

// blockCentre is the centre of cell p in meters.
func blockCentre(s *State, p contracts.BlockPos) contracts.Vec3 {
	spec := s.volume.Spec()
	at := func(origin float64, i int64) float64 { return origin + (float64(i)+0.5)*spec.BlockMeters }
	return contracts.Vec3{X: at(spec.Origin.X, p.X), Y: at(spec.Origin.Y, p.Y), Z: at(spec.Origin.Z, p.Z)}
}

// feetCentre is where a creature stands with its feet in cell p.
func feetCentre(p Cell) contracts.Vec3 {
	return contracts.Vec3{X: (float64(p.X) + 0.5) * 0.5, Y: float64(p.Y) * 0.5, Z: (float64(p.Z) + 0.5) * 0.5}
}

// referenceChunk is chunk i's fingerprint in a work world built from scratch,
// with edits over its blocks and contact wetness over the result.
func referenceChunk(t testing.TB, s *State, i int, edits map[Cell]uint16) string {
	t.Helper()
	r := s.bundle.manifest.Blocks
	w := bt.World(r, workBlock(edits), workWet(r, edits), workWater())
	for _, ch := range w.Chunks {
		if ch.I == int64(i) {
			return ch.Fingerprint
		}
	}
	return blocks.AirFingerprint()
}

// editEvent is the blocks_changed of a one-cell edit.
func editEvent(cause contracts.BlockChangeCause, change contracts.BlockCellChange, chunk int, fingerprint string) contracts.BlocksChangedEvent {
	return contracts.BlocksChangedEvent{Cause: cause, Changes: []contracts.BlockCellChange{change},
		Chunks:  []contracts.BlockChunkStamp{{C: int64(chunk), Fingerprint: fingerprint}},
		Scenery: []contracts.SceneryChange{}, Water: contracts.WaterChange{Bodies: []contracts.WaterBody{}, Removed: []contracts.WaterBodyID{}}}
}

// finishWork submits c and steps until it is terminal, at most 100 ticks. It
// returns the outcome and the drafts of the last tick.
func finishWork(t testing.TB, s *State, c contracts.ActionCommand) (contracts.ActionOutcome, StepOutput) {
	t.Helper()
	if o := s.SubmitAction(c, &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("%s: %+v", c.CommandID, o)
	}
	for range 100 {
		out := stepActions(t, s)
		if o, _ := s.Commands.Outcome(c.CommandID); Terminal(o.Status) {
			return o, out
		}
	}
	t.Fatalf("%s did not finish", c.CommandID)
	return contracts.ActionOutcome{}, StepOutput{}
}

// requireIndexRebuilt checks the per-chunk refresh after one edit: at most
// two pages, and the index a full rebuild would give.
func requireIndexRebuilt(t testing.TB, s *State) {
	t.Helper()
	if s.indexUpdates < 1 || s.indexUpdates > 2 {
		t.Fatalf("indexUpdates %d, want 1 or 2", s.indexUpdates)
	}
	requireNavigationMatchesOverlay(t, s)
}

func TestDigCompletes(t *testing.T) {
	s := workWorld(t)
	for range 3 {
		stepActions(t, s)
	}
	T := s.Tick
	c := workCommand(s, "cmd_dig000001", digAction(9, 2, 7))
	requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
	if s.actions[0].DoneAt != T+60 {
		t.Fatalf("a 6,000 ms dig is done at %d, want %d", s.actions[0].DoneAt, T+60)
	}
	actor := s.Entity("ent_000001")
	for s.Tick < T+59 {
		out := stepActions(t, s)
		if s.Tick == T+1 && !slices.Equal(statuses(out), []contracts.ActionStatus{contracts.ActionStatusRunning}) || s.Tick > T+1 && len(out.Events) != 0 {
			t.Fatalf("tick %d drafts %+v", s.Tick, out.Events)
		}
		if s.volume.At(9, 2, 7) != bt.Stone {
			t.Fatalf("dug at tick %d", s.Tick)
		}
	}
	if a := actor.Activity; a == nil || a.Kind != contracts.ActionKindDig || a.Phase != contracts.ActionPhasePerform ||
		a.TargetPosition == nil || *a.TargetPosition != blockCentre(s, blockPos(9, 2, 7)) {
		t.Fatalf("mid-dig activity %+v", a)
	}
	if _, err := contracts.Encode(*actor); err != nil {
		t.Fatalf("digging creature failed wire validation: %v", err)
	}

	out := stepActions(t, s)
	chunk := s.volume.ChunkOf(9, 2, 7)
	requireEffects(t, s, out, c, editEvent(contracts.BlockChangeCauseDig,
		contracts.BlockCellChange{B: blockPos(9, 2, 7), From: "stone", To: "air", Wet: false},
		chunk, referenceChunk(t, s, chunk, map[Cell]uint16{{9, 2, 7}: bt.Air})), change("block.stone", 1, 1))
	o := outcomeOf(t, s, c.CommandID)
	requireOutcome(t, o, contracts.ActionStatusCompleted, "")
	if *o.EndedTick != T+60 || actor.Activity != nil || len(s.actions) != 0 {
		t.Fatalf("outcome %+v, activity %+v", o, actor.Activity)
	}
	if s.volume.At(9, 2, 7) != bt.Air || !slices.Equal(items(s, "ent_000001"), []contracts.ItemStack{stack("block.stone", 1)}) {
		t.Fatalf("cell %d, items %v", s.volume.At(9, 2, 7), items(s, "ent_000001"))
	}
	requireIndexRebuilt(t, s)
}

func TestDigClearsWetExplicitly(t *testing.T) {
	s := workWorld(t)
	// From the bank the eye sees the wet dirt through the pool.
	placeCreature(t, s, "ent_000001", Cell{8, 3, 9})
	cell := Cell{8, 1, 10}
	if s.volume.At(8, 1, 10) != bt.Dirt || !s.volume.Wet(8, 1, 10) {
		t.Fatal("the work world has no wet dirt at (8, 1, 10)")
	}
	c := workCommand(s, "cmd_dig000002", digAction(8, 1, 10))
	_, out := finishWork(t, s, c)
	chunk := s.volume.ChunkOf(8, 1, 10)
	want := referenceChunk(t, s, chunk, map[Cell]uint16{cell: bt.Air})
	requireEffects(t, s, out, c, editEvent(contracts.BlockChangeCauseDig,
		contracts.BlockCellChange{B: blockPos(8, 1, 10), From: "dirt", To: "air", Wet: false}, chunk, want), change("block.dirt", 1, 1))
	if s.volume.Wet(8, 1, 10) {
		t.Fatal("the dug cell is still wet")
	}

	// The served chunk carries no wet bit, and its fingerprint counts the
	// cleared wet byte: the same cells with the bit still set hash otherwise.
	served, err := s.volume.Chunks([]int{chunk})
	if err != nil {
		t.Fatal(err)
	}
	if ch := served[0]; ch.Wet != nil {
		bits, err := blocks.DecodeWet(*ch.Wet)
		if err != nil || slices.ContainsFunc(bits, func(b byte) bool { return b != 0 }) {
			t.Fatalf("served chunk wet %q (%v)", *ch.Wet, err)
		}
	}
	cells, err := blocks.DecodeRuns(served[0].Data, len(s.volume.Materials()))
	if err != nil {
		t.Fatal(err)
	}
	stale := make([]byte, blocks.WetBytes)
	k := blocks.CellIndex(8, 1, 10)
	stale[k/8] |= 1 << uint(k%8)
	if served[0].Fingerprint != want || blocks.ChunkFingerprint(cells, stale) == want {
		t.Fatal("the chunk fingerprint does not reflect the cleared wet byte")
	}
	requireIndexRebuilt(t, s)
}

func TestBuildNeedsSight(t *testing.T) {
	const actor = "ent_000001"
	stone := stack("block.stone", 1)
	target := buildAction(stone.ItemType, 8, 3, 6)
	// From (8,3,8), the column in z=7 screens the target centre and
	// both eye-facing faces of a solid in the same cell.
	screen := func(t testing.TB, s *State) {
		stampTerrain(t, s, cellWrite{C: Cell{8, 3, 7}, M: bt.Stone}, cellWrite{C: Cell{8, 4, 7}, M: bt.Stone})
	}
	for _, tc := range []struct {
		name     string
		hidden   bool
		occupied bool
		want     contracts.ActionReasonCode
	}{
		{"hidden air", true, false, contracts.ActionReasonCodeUnknownTarget},
		{"hidden solid", true, true, contracts.ActionReasonCodeUnknownTarget},
		{"visible air", false, false, ""},
		{"visible solid", false, true, contracts.ActionReasonCodeCellNotEmpty},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := workWorld(t)
			setItems(t, s, actor, stone)
			if tc.hidden {
				screen(t, s)
			}
			if tc.occupied {
				stampTerrain(t, s, cellWrite{C: Cell{8, 3, 6}, M: bt.Stone})
			}
			o := s.SubmitAction(workCommand(s, "cmd_buildsight", target), &StepOutput{})
			if tc.want == "" {
				requireOutcome(t, o, contracts.ActionStatusAccepted, "")
			} else {
				requireOutcome(t, o, contracts.ActionStatusRejected, tc.want)
			}
		})
	}
	t.Run("out of vision but within reach", func(t *testing.T) {
		s := workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Perception.VisionRangeMeters = 1 })
		setItems(t, s, actor, stone)
		o := s.SubmitAction(workCommand(s, "cmd_buildsight", target), &StepOutput{})
		requireOutcome(t, o, contracts.ActionStatusRejected, contracts.ActionReasonCodeUnknownTarget)
	})
	t.Run("through water", func(t *testing.T) {
		s := damWorld(t, "pool")
		// The ray from the bank crosses water in layers 4 and 3
		// before reaching the bottom layer of the pool.
		placeCreature(t, s, actor, Cell{30, 5, 31})
		buildCell(t, s, LiquidSystem{}, actor, Cell{29, 2, 31}, stone.ItemType)
	})
	t.Run("beside the body", func(t *testing.T) {
		s := workWorld(t)
		setItems(t, s, actor, stone)
		buildCell(t, s, LiquidSystem{}, actor, Cell{8, 3, 7}, stone.ItemType)
	})
	for _, phase := range []string{"start", "completion"} {
		t.Run("lost sight at "+phase, func(t *testing.T) {
			s := workWorld(t)
			setItems(t, s, actor, stone)
			cmd := workCommand(s, "cmd_buildsight", target)
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), contracts.ActionStatusAccepted, "")
			if phase == "completion" {
				for done := s.actions[0].DoneAt; s.Tick < done-1; {
					stepActions(t, s)
				}
				requireOutcome(t, outcomeOf(t, s, cmd.CommandID), contracts.ActionStatusRunning, "")
			}
			screen(t, s)
			out := stepActions(t, s)
			requireOutcome(t, outcomeOf(t, s, cmd.CommandID), contracts.ActionStatusFailed, contracts.ActionReasonCodeUnknownTarget)
			if len(out.Events) != 1 || !slices.Equal(items(s, actor), []contracts.ItemStack{stone}) || s.volume.At(8, 3, 6) != bt.Air {
				t.Fatal("obscured build changed inventory or terrain")
			}
		})
	}
}

func TestBuildBlockCompletes(t *testing.T) {
	s := workWorld(t)
	setItems(t, s, "ent_000001", stack("block.stone", 1))
	// The walker starts on row z = 9, so its only shortest route to (7, 3, 9)
	// crosses (9, 3, 9).
	walker := s.Entity("ent_000002")
	walker.Transform.Position = feetCentre(Cell{13, 3, 9})
	target := Cell{9, 3, 9}
	through := feetCentre(target)

	T := s.Tick
	c := workCommand(s, "cmd_build0001", buildAction("block.stone", 9, 3, 9))
	requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
	if s.actions[0].DoneAt != T+60 {
		t.Fatalf("building stone (digMillis 6,000) is done at %d, want %d", s.actions[0].DoneAt, T+60)
	}
	for s.Tick < T+52 {
		stepActions(t, s)
	}
	walk := workCommand(s, "cmd_walk00001", moveAction(feetCentre(Cell{7, 3, 9}).X, 1.5, feetCentre(Cell{7, 3, 9}).Z))
	walk.CreatureID = "ent_000002"
	requireOutcome(t, s.SubmitAction(walk, &StepOutput{}), contracts.ActionStatusAccepted, "")
	stepActions(t, s)
	cursor := func() *activeMove {
		for i := range s.actions {
			if s.actions[i].CreatureID == walk.CreatureID {
				return s.actions[i].Move
			}
		}
		return nil
	}
	if m := cursor(); m == nil || !slices.Contains(m.Waypoints, through) {
		t.Fatalf("the walk is not planned through %v: %+v", target, m)
	}
	for s.Tick < T+59 {
		stepActions(t, s)
	}
	if s.volume.At(9, 3, 9) != bt.Air {
		t.Fatal("built early")
	}

	out := stepActions(t, s)
	chunk := s.volume.ChunkOf(9, 3, 9)
	requireEffects(t, s, out, c, editEvent(contracts.BlockChangeCauseBuild,
		contracts.BlockCellChange{B: blockPos(9, 3, 9), From: "air", To: "stone", Wet: false},
		chunk, referenceChunk(t, s, chunk, map[Cell]uint16{target: bt.Stone})), change("block.stone", -1, 0))
	o := outcomeOf(t, s, c.CommandID)
	requireOutcome(t, o, contracts.ActionStatusCompleted, "")
	if *o.EndedTick != T+60 || s.volume.At(9, 3, 9) != bt.Stone || len(items(s, "ent_000001")) != 0 {
		t.Fatalf("outcome %+v, cell %d, items %v", o, s.volume.At(9, 3, 9), items(s, "ent_000001"))
	}
	requireIndexRebuilt(t, s)

	// The walk replans once it reaches the built cell: its plan drops the
	// cell, it never stands in it, and it still arrives.
	replanned := false
	var visited []Cell
	for range 100 {
		if m := cursor(); m != nil && !slices.Contains(m.Waypoints, through) {
			replanned = true
		}
		cell, ok := cellAt(s.volume, walker.Transform.Position)
		if !ok || cell == target {
			t.Fatalf("tick %d: the walker stands in %v (%v)", s.Tick, cell, ok)
		}
		if len(visited) == 0 || visited[len(visited)-1] != cell {
			visited = append(visited, cell)
		}
		if o, _ := s.Commands.Outcome(walk.CommandID); Terminal(o.Status) {
			break
		}
		stepActions(t, s)
	}
	requireOutcome(t, outcomeOf(t, s, walk.CommandID), contracts.ActionStatusCompleted, "")
	if !replanned || visited[len(visited)-1] != (Cell{7, 3, 9}) {
		t.Fatalf("replanned %v, walked %v", replanned, visited)
	}
	t.Logf("walked after the build: %v", visited)
}

// editRefusal is one row of the plan's Refusals table for dig or build_block,
// run by ent_000001 on a fresh work world.
type editRefusal struct {
	name   string
	setup  func(t testing.TB, s *State)
	action contracts.ActionParams
	want   contracts.ActionReasonCode
}

func carrying(held ...contracts.ItemStack) func(testing.TB, *State) {
	return func(t testing.TB, s *State) { setItems(t, s, "ent_000001", held...) }
}

var digRefusals = []editRefusal{
	{"outside", nil, digAction(40, 2, 8), contracts.ActionReasonCodeOutOfBounds},
	{"out_of_reach", nil, digAction(14, 2, 8), contracts.ActionReasonCodeTargetOutOfRange},
	{"just_out_of_reach", nil, digAction(13, 2, 8), contracts.ActionReasonCodeTargetOutOfRange}, // 2.51 m
	{"air", nil, digAction(9, 3, 7), contracts.ActionReasonCodeNotDiggable},
	{"water", nil, digAction(8, 2, 10), contracts.ActionReasonCodeNotDiggable},
	{"bedrock", func(t testing.TB, s *State) {
		clearCell(t, s, Cell{8, 2, 9})
		clearCell(t, s, Cell{8, 1, 9})
	}, digAction(8, 0, 9), contracts.ActionReasonCodeNotDiggable},
	{"under_creature_over_a_hollow", func(t testing.TB, s *State) { clearCell(t, s, Cell{8, 1, 8}) }, digAction(8, 2, 8), contracts.ActionReasonCodeWouldUnsupport},
	{"under_entity", nil, digAction(6, 2, 5), contracts.ActionReasonCodeWouldUnsupport},
	{"under_scenery", nil, digAction(10, 2, 8), contracts.ActionReasonCodeWouldUnsupport},
	{"inventory_full", carrying(fullStacks(16)...), digAction(9, 2, 7), contracts.ActionReasonCodeInventoryFull},
}

var buildRefusals = []editRefusal{
	{"outside_bounds", carrying(stack("block.stone", 1)), buildAction("block.stone", 0, 3, 8), contracts.ActionReasonCodeOutOfBounds},
	{"above_cap", carrying(stack("block.stone", 1)), buildAction("block.stone", 8, 9, 8), contracts.ActionReasonCodeOutOfBounds},
	{"out_of_reach", carrying(stack("block.stone", 1)), buildAction("block.stone", 14, 3, 8), contracts.ActionReasonCodeTargetOutOfRange},
	{"just_out_of_reach", carrying(stack("block.stone", 1)), buildAction("block.stone", 13, 3, 8), contracts.ActionReasonCodeTargetOutOfRange}, // 2.51 m
	{"ore", carrying(stack("block.ore", 1)), buildAction("block.ore", 9, 3, 7), contracts.ActionReasonCodeNotPlaceable},
	{"grass", carrying(stack("block.grass", 1)), buildAction("block.grass", 9, 3, 7), contracts.ActionReasonCodeNotPlaceable},
	{"apple", carrying(stack("food.apple", 1)), buildAction("food.apple", 9, 3, 7), contracts.ActionReasonCodeNotPlaceable},
	{"missing_item", carrying(stack("block.dirt", 1)), buildAction("block.stone", 9, 3, 7), contracts.ActionReasonCodeInsufficientResources},
	{"stone", carrying(stack("block.stone", 1)), buildAction("block.stone", 9, 2, 7), contracts.ActionReasonCodeCellNotEmpty},
	// The one-cell pool's last cell (W12).
	{"last_cell", carrying(stack("block.stone", 1)), buildAction("block.stone", 8, 2, 10), contracts.ActionReasonCodeCellNotEmpty},
	{"floating", carrying(stack("block.stone", 1)), buildAction("block.stone", 9, 5, 7), contracts.ActionReasonCodeNoSupport},
	// Its own feet cell it may fill, and is lifted (TestABlockUnderItsFeetLiftsIt),
	// but not against a ceiling.
	{"own_feet_under_a_ceiling", func(t testing.TB, s *State) {
		setItems(t, s, "ent_000001", stack("block.stone", 1))
		writeCell(s, Cell{8, 7, 8}, bt.Stone)
	}, buildAction("block.stone", 8, 3, 8), contracts.ActionReasonCodePlacementBlocked},
	// A body is the feet cell and the three above: (8, 4, 8), held by a
	// stone set at (9, 4, 8), is ent_000001's second layer.
	{"own_body_above_feet", func(t testing.TB, s *State) {
		setItems(t, s, "ent_000001", stack("block.stone", 1))
		writeCell(s, Cell{9, 4, 8}, bt.Stone)
	}, buildAction("block.stone", 8, 4, 8), contracts.ActionReasonCodePlacementBlocked},
	{"other_creature", carrying(stack("block.stone", 1)), buildAction("block.stone", 12, 3, 8), contracts.ActionReasonCodePlacementBlocked},
	{"entity", carrying(stack("block.stone", 1)), buildAction("block.stone", 7, 3, 6), contracts.ActionReasonCodePlacementBlocked},
	{"scenery", carrying(stack("block.stone", 1)), buildAction("block.stone", 5, 3, 8), contracts.ActionReasonCodePlacementBlocked},
	// The bush blocks building but not walking.
	{"open_scenery", carrying(stack("block.stone", 1)), buildAction("block.stone", 10, 3, 8), contracts.ActionReasonCodePlacementBlocked},
}

// refuseEdit runs one refusal on a fresh work world. It requires the
// rejection with its code, only the rejected status draft, and a world that
// is unchanged: hash (without the command book, as worldHash), blocks, index,
// inventory and scenery. It returns the outcome.
func refuseEdit(t testing.TB, r editRefusal) contracts.ActionOutcome {
	t.Helper()
	s := workWorld(t)
	if r.setup != nil {
		r.setup(t, s)
	}
	c := workCommand(s, "cmd_refuse002", r.action)
	if _, err := contracts.Encode(c); err != nil {
		t.Fatal(err)
	}
	before, fingerprint, index, held := worldHash(t, s), s.BlocksFingerprint(), slices.Clone(s.index), slices.Clone(items(s, "ent_000001"))
	var out StepOutput
	o := s.SubmitAction(c, &out)
	if o.Status != contracts.ActionStatusRejected || o.ReasonCode == nil || *o.ReasonCode != r.want {
		t.Fatalf("%s: outcome %+v, want rejected %s", r.name, o, r.want)
	}
	if got := statuses(out); len(out.Events) != 1 || !slices.Equal(got, []contracts.ActionStatus{contracts.ActionStatusRejected}) {
		t.Fatalf("%s: drafts %+v", r.name, out.Events)
	}
	wireDraft(t, s, out.Events[0])
	if worldHash(t, s) != before || s.BlocksFingerprint() != fingerprint || !slices.Equal(s.index, index) ||
		!slices.Equal(items(s, "ent_000001"), held) || len(s.scenery) != 0 || len(s.actions) != 0 || s.Entity("ent_000001").Activity != nil {
		t.Fatalf("%s: the refusal changed the world", r.name)
	}
	return o
}

func TestDigRefusals(t *testing.T) {
	for _, r := range digRefusals {
		t.Run(r.name, func(t *testing.T) { refuseEdit(t, r) })
	}
	// Once the bush is cleared, the ground under it can be dug.
	s := workWorld(t)
	requireOutcome(t, runAction(t, s, workCommand(s, "cmd_clear0006", clearAction("scn_000002"))), contracts.ActionStatusCompleted, "")
	requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_dig000006", digAction(10, 2, 8)), &StepOutput{}), contracts.ActionStatusAccepted, "")
}

func TestBuildRefusals(t *testing.T) {
	if box, err := workWorld(t).bundle.entityBox(workCrate()); err != nil || box != (blockBox{Cell{6, 3, 5}, Cell{7, 3, 6}, true}) {
		t.Fatalf("crate box %+v (%v)", box, err)
	}
	for _, r := range buildRefusals {
		t.Run(r.name, func(t *testing.T) { refuseEdit(t, r) })
	}
	// Once the bush is cleared, its cells can be built in.
	s := workWorld(t)
	setItems(t, s, "ent_000001", stack("block.stone", 1))
	requireOutcome(t, runAction(t, s, workCommand(s, "cmd_clear0007", clearAction("scn_000002"))), contracts.ActionStatusCompleted, "")
	requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_build0007", buildAction("block.stone", 10, 3, 8)), &StepOutput{}), contracts.ActionStatusAccepted, "")

	// Bedrock supports a block: (8, 1, 6) with air on every other face.
	s = workWorld(t)
	setItems(t, s, "ent_000001", stack("block.stone", 1))
	for _, c := range []Cell{{8, 1, 6}, {7, 1, 6}, {9, 1, 6}, {8, 1, 5}, {8, 1, 7}, {8, 2, 6}} {
		writeCell(s, c, bt.Air)
	}
	placeCreature(t, s, "ent_000001", Cell{8, 3, 7}) // Look down from the rim of the opening.
	requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_build0010", buildAction("block.stone", 8, 1, 6)), &StepOutput{}), contracts.ActionStatusAccepted, "")
}

// Both creatures edit the same cell from tick T. ent_000001 completes first,
// in ascending creature order; ent_000002's completion re-check then fails in
// the same tick, with no inventory change.
func TestEditFailsWhenTargetChangedBeforeCompletion(t *testing.T) {
	for _, tc := range []struct {
		name   string
		held   []contracts.ItemStack
		action contracts.ActionParams
		why    contracts.ActionReasonCode
		after  [2][]contracts.ItemStack
	}{
		{"dig", nil, digAction(10, 2, 7), contracts.ActionReasonCodeNotDiggable,
			[2][]contracts.ItemStack{{stack("block.stone", 1)}, {}}},
		{"build", []contracts.ItemStack{stack("block.stone", 1)}, buildAction("block.stone", 10, 3, 7), contracts.ActionReasonCodeCellNotEmpty,
			[2][]contracts.ItemStack{{}, {stack("block.stone", 1)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := workWorld(t)
			T := s.Tick
			first := workCommand(s, "cmd_edit00003", tc.action)
			second := workCommand(s, "cmd_edit00004", tc.action)
			second.CreatureID = "ent_000002"
			for _, c := range []contracts.ActionCommand{first, second} {
				if tc.held != nil {
					setItems(t, s, c.CreatureID, slices.Clone(tc.held)...)
				}
				requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
			}
			for s.Tick < T+59 {
				stepActions(t, s)
			}
			out := stepActions(t, s)
			requireOutcome(t, outcomeOf(t, s, first.CommandID), contracts.ActionStatusCompleted, "")
			o := outcomeOf(t, s, second.CommandID)
			requireOutcome(t, o, contracts.ActionStatusFailed, tc.why)
			if *o.EndedTick != T+60 {
				t.Fatalf("the second edit ended at %d, want %d", *o.EndedTick, T+60)
			}
			if len(out.Events) != 4 || out.Events[0].Payload.BlocksChangedEvent == nil || out.Events[1].Payload.InventoryChangedEvent == nil {
				t.Fatalf("drafts %+v", out.Events)
			}
			for i, want := range []struct {
				id     contracts.CommandID
				status contracts.ActionStatus
			}{{first.CommandID, contracts.ActionStatusCompleted}, {second.CommandID, contracts.ActionStatusFailed}} {
				if got := out.Events[2+i].Payload.ActionStatusChangedEvent; got == nil || got.CommandID != want.id || got.Status != want.status {
					t.Fatalf("draft %d %+v, want %s %s", 2+i, out.Events[2+i].Payload, want.id, want.status)
				}
			}
			for i, id := range []contracts.EntityID{"ent_000001", "ent_000002"} {
				if !slices.Equal(items(s, id), tc.after[i]) {
					t.Fatalf("%s holds %v, want %v", id, items(s, id), tc.after[i])
				}
			}
		})
	}
}

// editScript is a queue of actions per creature, each submitted in the tick
// after the one before it is terminal, in ascending creature order.
type editScript map[contracts.EntityID][]contracts.ActionParams

func runEditScript(t *testing.T, s *State, sc editScript, ticks int) (hashes []string, events []EventDraft, outcomes []contracts.ActionOutcome) {
	t.Helper()
	creatures := make([]contracts.EntityID, 0, len(sc))
	for id := range sc {
		creatures = append(creatures, id)
	}
	slices.Sort(creatures)
	next := map[contracts.EntityID]int{}
	current := map[contracts.EntityID]contracts.CommandID{}
	n := 0
	for range ticks {
		var submitted StepOutput
		for _, id := range creatures {
			if cmd, ok := current[id]; ok {
				o, _ := s.Commands.Outcome(cmd)
				if !Terminal(o.Status) {
					continue
				}
				outcomes = append(outcomes, o)
				delete(current, id)
			}
			if next[id] == len(sc[id]) {
				continue
			}
			n++
			c := workCommand(s, fmt.Sprintf("cmd_script%03d", n), sc[id][next[id]])
			c.CreatureID = id
			next[id]++
			current[id] = c.CommandID
			s.SubmitAction(c, &submitted)
		}
		out := stepActions(t, s)
		events = append(events, submitted.Events...)
		events = append(events, out.Events...)
		hashes = append(hashes, hash(t, s))
	}
	for _, id := range creatures {
		if cmd, ok := current[id]; ok {
			o, _ := s.Commands.Outcome(cmd)
			outcomes = append(outcomes, o)
		}
	}
	return hashes, events, outcomes
}

// Both creatures edit at once: their digs, builds, clear, gather, crafts and
// walks overlap in time.
func TestDeterminismWithEdits(t *testing.T) {
	sc := editScript{
		"ent_000001": {
			digAction(9, 2, 7),
			clearAction("scn_000001"),
			craftAction("recipe.plank"),
			buildAction("block.stone", 9, 2, 7),
			moveAction(3.75, 1.5, 3.75),
		},
		"ent_000002": {
			buildAction("block.stone", 13, 3, 7),
			gatherAction("scn_000002"),
			digAction(13, 2, 9),
			craftAction("recipe.cobble"),
			moveAction(7.25, 1.5, 5.25),
		},
	}
	run := func() ([]string, []EventDraft, []contracts.ActionOutcome) {
		s := workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Seed = 42 })
		setItems(t, s, "ent_000002", stack("block.stone", 1))
		return runEditScript(t, s, sc, 260)
	}
	hashA, evA, outcomes := run()
	hashB, evB, _ := run()
	for i := range hashA {
		if hashA[i] != hashB[i] {
			t.Fatalf("hashes differ at tick %d", i+1)
		}
	}
	if eventsJSON(t, evA) != eventsJSON(t, evB) {
		t.Fatal("the two runs drafted different events")
	}
	kinds := map[contracts.ActionKind]int{}
	for _, o := range outcomes {
		requireOutcome(t, o, contracts.ActionStatusCompleted, "")
		kinds[o.Kind]++
	}
	if len(outcomes) != 10 || len(kinds) != 6 {
		t.Fatalf("completed %v of %d commands", kinds, len(outcomes))
	}
}

func TestCheckpointRestoreMidDigAndBuild(t *testing.T) {
	s := workWorld(t)
	setItems(t, s, "ent_000002", stack("block.stone", 1))
	T := s.Tick
	dig := workCommand(s, "cmd_dig000005", digAction(9, 2, 7))
	build := workCommand(s, "cmd_build0005", buildAction("block.stone", 13, 3, 7))
	build.CreatureID = "ent_000002"
	for _, c := range []contracts.ActionCommand{dig, build} {
		requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
	}
	for s.Tick < T+30 {
		stepActions(t, s)
	}
	restore := func(s *State) *State {
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		r, err := RestoreCheckpoint(raw, s.bundle)
		if err != nil {
			t.Fatal(err)
		}
		if hash(t, r) != hash(t, s) {
			t.Fatalf("restored hash differs at tick %d", s.Tick)
		}
		return r
	}
	r := restore(s)
	for s.Tick < T+70 {
		a, b := stepActions(t, s), stepActions(t, r)
		if hash(t, s) != hash(t, r) || eventsJSON(t, a.Events) != eventsJSON(t, b.Events) {
			t.Fatalf("restored state diverges at tick %d", s.Tick)
		}
	}
	for _, c := range []contracts.CommandID{dig.CommandID, build.CommandID} {
		o := outcomeOf(t, r, c)
		requireOutcome(t, o, contracts.ActionStatusCompleted, "")
		if *o.EndedTick != T+60 {
			t.Fatalf("%s ended at %d, want %d", c, *o.EndedTick, T+60)
		}
	}
	if r.volume.At(9, 2, 7) != bt.Air || r.volume.At(13, 3, 7) != bt.Stone ||
		!slices.Equal(items(r, "ent_000001"), []contracts.ItemStack{stack("block.stone", 1)}) || len(items(r, "ent_000002")) != 0 {
		t.Fatalf("restored run: cells %d and %d, items %v and %v", r.volume.At(9, 2, 7), r.volume.At(13, 3, 7), items(r, "ent_000001"), items(r, "ent_000002"))
	}
	// The edited chunks round-trip too.
	again := restore(r)
	requireNavigationMatchesOverlay(t, again)
}

// Edits near water, a dig two cells from the pool and builds beside and on it,
// leave a checkpoint that RestoreVolume's water validation accepts. No
// liquid step runs, so the pool stays as exported.
func TestEditsNearWaterLeaveARestorableCheckpoint(t *testing.T) {
	s := workWorld(t)
	setItems(t, s, "ent_000001", stack("block.stone", 2))
	for _, c := range []contracts.ActionCommand{
		workCommand(s, "cmd_dig000007", digAction(10, 2, 10)),
		workCommand(s, "cmd_build0008", buildAction("block.stone", 9, 3, 10)),
		workCommand(s, "cmd_build0009", buildAction("block.stone", 8, 3, 10)), // on the pool, held by (9, 3, 10)
	} {
		c.ObservedTick, c.ExpiresAtTick = s.Tick, s.Tick+10
		o, _ := finishWork(t, s, c)
		requireOutcome(t, o, contracts.ActionStatusCompleted, "")
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil {
		t.Fatalf("a checkpoint after edits near water does not restore: %v", err)
	}
	if hash(t, r) != hash(t, s) || r.volume.At(8, 2, 10) != bt.Water || !reflect.DeepEqual(r.volume.Water(), workWater()) {
		t.Fatal("the restored world differs")
	}
	for _, at := range []Cell{{10, 2, 10}, {9, 3, 10}, {8, 3, 10}} {
		if r.volume.At(at.X, at.Y, at.Z) != s.volume.At(at.X, at.Y, at.Z) {
			t.Fatalf("restored %v differs", at)
		}
	}
}

func TestBundleChecksDigAndBuildDurations(t *testing.T) {
	maximum := func(m *contracts.WorldManifest, kind contracts.ActionKind, millis contracts.DurationMillis) {
		for i := range m.Actions {
			if m.Actions[i].Kind == kind {
				m.Actions[i].MaxDurationMillis = millis
			}
		}
	}
	type edit = func(*contracts.WorldManifest, *contracts.AssetManifest)
	for _, tc := range []struct {
		name string
		edit edit
		want []string
	}{
		// Ore (8,000 ms) is diggable but not placeable.
		{"a dig longer than dig's maximum", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			maximum(m, contracts.ActionKindDig, 7999)
		}, []string{"ore", "dig"}},
		// Stone (6,000 ms) is the first placeable material above 5,999 ms.
		{"a build longer than build_block's maximum", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			maximum(m, contracts.ActionKindBuildBlock, 5999)
		}, []string{"stone", "build_block"}},
		{"a placeable material without digMillis", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			for i := range m.Blocks.Materials {
				if mat := &m.Blocks.Materials[i]; mat.Slug == "stone" {
					mat.Diggable, mat.DigMillis, mat.Yields = false, nil, nil
				}
			}
		}, []string{"stone", "build_block"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bundleError(t, tc.edit)
			for _, want := range tc.want {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("NewBundle: %v, want an error naming %v", err, tc.want)
				}
			}
		})
	}
	// Gemstone is the slowest material to dig or place. Equality is legal.
	if err := bundleError(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
		maximum(m, contracts.ActionKindDig, 9600)
		maximum(m, contracts.ActionKindBuildBlock, 9600)
	}); err != nil {
		t.Fatalf("durations at the maximum refused: %v", err)
	}
	// The island's materials fit both definitions.
	islandBundle(t)
}

// filmWorld is TestMinimumDepthStopsAFilm's end state: wb_test holds 100 L
// over (8..10, 2, 10) at 1133 mm, the dug (11,2,10) waits for depth, and
// ent_000001 carries the three stones it dug.
func filmWorld(t testing.TB) *State {
	t.Helper()
	s := workWorld(t)
	digCell(t, s, LiquidSystem{}, "ent_000001", Cell{9, 2, 10})
	digCell(t, s, LiquidSystem{}, "ent_000001", Cell{10, 2, 10})
	stepToWater(t, s)
	digCell(t, s, LiquidSystem{}, "ent_000001", Cell{11, 2, 10})
	stepToWater(t, s)
	requirePool(t, s, "wb_test", 100, 1133, map[int]int32{2: 3})
	if waitingOf(s, Cell{11, 2, 10}) != reasonDepth {
		t.Fatal("(11,2,10) does not wait for depth")
	}
	return s
}

// TestBuildIntoWater (W7b, W12, W8): building stone into the pool's
// (8,2,10) is one blocks_changed, cause build: the cell's change, then the
// wet-only flip of the dirt under it, now dry, and wb_test's replacement:
// 2 cells, the same 100 L, the risen 1200 mm, its anchor moved to the
// smallest same-body face-neighbour (9,2,10). The rise sends the depth waiter
// back, and the next water step spreads into it: 3 cells at 1133 mm.
func TestBuildIntoWater(t *testing.T) {
	s := filmWorld(t)
	start := finiteLiters(s)
	e := blocksChangedIn(t, buildCell(t, s, LiquidSystem{}, "ent_000001", Cell{8, 2, 10}, "block.stone"), contracts.BlockChangeCauseBuild)
	want := []contracts.BlockCellChange{
		{B: blockPos(8, 2, 10), From: "water", To: "stone"},
		{B: blockPos(8, 1, 10), From: "dirt", To: "dirt", Wet: false},
	}
	if jsonOf(t, e.Changes) != jsonOf(t, want) {
		t.Fatalf("changes %s, want %s", jsonOf(t, e.Changes), jsonOf(t, want))
	}
	hundred := int64(100)
	body := contracts.WaterBody{ID: "wb_test", Kind: contracts.WaterBodyKindPool, Anchor: blockPos(9, 2, 10), LevelMm: 1200, VolumeLiters: &hundred, Falls: []contracts.WaterFall{}}
	if jsonOf(t, e.Water.Bodies) != jsonOf(t, []contracts.WaterBody{body}) || len(e.Water.Removed) != 0 {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	if s.volume.Wet(8, 1, 10) {
		t.Fatal("the dirt under the build stays wet")
	}
	requirePool(t, s, "wb_test", 100, 1200, map[int]int32{2: 2})
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the build")
	f := flowOf(t, s, stepToWater(t, s))
	if ch := f.Changes[0]; ch.B != blockPos(11, 2, 10) || ch.To != "water" || ch.Body == nil || *ch.Body != "wb_test" {
		t.Fatalf("changes %s", jsonOf(t, f.Changes))
	}
	requirePool(t, s, "wb_test", 100, 1133, map[int]int32{2: 3})
	requireLedger(t, s, start)
}

// TestBuildIntoWaterSavesBeforeTheNextStep (review focus 1): a checkpoint
// taken in the tick of the build, before the next water step, holds the
// depth waiter sent back by the rise and the build's dirty cells, restores,
// and publishes the same flow event on the same tick as the straight run.
func TestBuildIntoWaterSavesBeforeTheNextStep(t *testing.T) {
	s := filmWorld(t)
	buildCell(t, s, LiquidSystem{}, "ent_000001", Cell{8, 2, 10}, "block.stone")
	x, run := s.liquids.index, s.liquids.runs[0]
	if waitingOf(s, Cell{11, 2, 10}) != "" || !slices.Contains(run.dirty, x.index(Cell{11, 2, 10})) || !slices.Contains(run.dirty, x.index(Cell{8, 2, 10})) {
		t.Fatalf("dirty %v, waiting %v", run.dirty, run.waiting)
	}
	r := requireRestores(t, s, "the build")
	if fmt.Sprintf("%+v", r.liquids.runs) != fmt.Sprintf("%+v", s.liquids.runs) {
		t.Fatalf("restored %+v, saved %+v", r.liquids.runs, s.liquids.runs)
	}
	a, b := stepToWater(t, s), stepToWater(t, r)
	if s.Tick != r.Tick || eventsJSON(t, a.Events) != eventsJSON(t, b.Events) || hash(t, r) != hash(t, s) {
		t.Fatalf("the restored run differs:\n%s\n%s", eventsJSON(t, a.Events), eventsJSON(t, b.Events))
	}
	if e := flowOf(t, s, a); e.Changes[0].B != blockPos(11, 2, 10) {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
}

func TestW6BuildCapacity(t *testing.T) {
	s := workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
		for i := range m.Workshop.Items {
			if r := &m.Workshop.Items[i]; r.ItemType == "block.stone" {
				r.SlotBonus = new(int64(8))
			}
		}
	})
	e := s.Entity("ent_000001")
	carry := func(n int64) {
		s.commitInventory(e, append([]contracts.ItemStack{stack("block.stone", n)}, fullStacks(17)...))
	}
	listed := func() bool { return slices.Contains(mustObserve(t, s, e.ID).Blocks.Placeable, "block.stone") }
	carry(1)
	if listed() {
		t.Error("spending the last bonus block would overfill the pack")
	}
	before := slices.Clone(e.Inventory.Items)
	action := buildAction("block.stone", 9, 3, 9)
	requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_laststone", action), &StepOutput{}), "rejected", "inventory_full")
	if !slices.Equal(e.Inventory.Items, before) || s.at(Cell{9, 3, 9}) != air {
		t.Fatal("rejected build changed inventory or terrain")
	}

	carry(2)
	if !listed() {
		t.Fatal("the remaining block preserves capacity")
	}
	o, _ := finishWork(t, s, workCommand(s, "cmd_extrastone", action))
	requireOutcome(t, o, "completed", "")
	if !slices.Equal(e.Inventory.Items, before) || e.Inventory.Capacity != 24 || s.at(Cell{9, 3, 9}) != bt.Stone || listed() {
		t.Fatal("wrong capacity after spending the spare", e.Inventory)
	}
}
