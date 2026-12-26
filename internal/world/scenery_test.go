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
	"symbios/internal/world/ckpttest"
)

func clearAction(id contracts.SceneryID) contracts.ActionParams {
	return contracts.ActionParams{ClearParams: &contracts.ClearParams{SceneryID: id}}
}

func gatherAction(id contracts.SceneryID) contracts.ActionParams {
	return contracts.ActionParams{GatherParams: &contracts.GatherParams{SceneryID: &id}}
}

// worldHash is the state hash without the command book. A refusal or a
// failure records its command there and nowhere else, so "changes nothing"
// compares this hash.
func worldHash(t testing.TB, s *State) string {
	t.Helper()
	c := s.Clone()
	c.Commands = NewCommandBook(s.Commands.retain)
	return hash(t, c)
}

// propOf finds a prop by ID, with its block box.
func propOf(t testing.TB, s *State, id contracts.SceneryID) (int, blockBox) {
	t.Helper()
	i, ok := s.bundle.propIndex(id)
	if !ok {
		t.Fatalf("no prop %s", id)
	}
	box, err := s.bundle.propBox(s.bundle.props[i])
	if err != nil {
		t.Fatal(err)
	}
	return i, box
}

// feet lists the box's bottom layer, where a creature's feet would stand.
func feet(box blockBox) []Cell {
	var cells []Cell
	for z := box.min.Z; z <= box.max.Z; z++ {
		for x := box.min.X; x <= box.max.X; x++ {
			cells = append(cells, Cell{x, box.min.Y, z})
		}
	}
	return cells
}

// chunksTouching counts the chunks holding any cell of the box, clamped to
// the volume.
func chunksTouching(s *State, box blockBox) int {
	w, h, d := s.volume.Size()
	seen := map[int]bool{}
	for y := max(box.min.Y, 0); y <= min(box.max.Y, h-1); y++ {
		for z := max(box.min.Z, 0); z <= min(box.max.Z, d-1); z++ {
			for x := max(box.min.X, 0); x <= min(box.max.X, w-1); x++ {
				seen[s.volume.ChunkOf(x, y, z)] = true
			}
		}
	}
	return len(seen)
}

// referenceStatic marks, cell by cell, every blocking prop of the bundle that
// the overlay has not cleared.
func referenceStatic(t testing.TB, s *State) []*cellBits {
	t.Helper()
	static := make([]*cellBits, s.volume.ChunkCount())
	for i, p := range s.bundle.props {
		box, err := s.bundle.propBox(p)
		if err != nil {
			t.Fatal(err)
		}
		if !box.blocking || s.bundle.sceneryKind(i).Species != nil || s.sceneryOf(i).Cleared {
			continue
		}
		box.each(func(c Cell) {
			k := s.volume.ChunkOf(c.X, c.Y, c.Z)
			if static[k] == nil {
				static[k] = new(cellBits)
			}
			static[k].mark(localCell(c))
		})
	}
	return static
}

// requireNavigationMatchesOverlay compares static occupancy and the index
// with a rebuild from the bundle props and the overlay.
func requireNavigationMatchesOverlay(t testing.TB, s *State) {
	t.Helper()
	static := referenceStatic(t, s)
	if !reflect.DeepEqual(s.static, static) {
		t.Fatal("static occupancy differs from a rebuild with the overlay")
	}
	if !reflect.DeepEqual(s.index, s.bundle.buildIndex(s.volume, static, s.ice)) {
		t.Fatal("index differs from a full rebuild with the overlay")
	}
}

func sceneryEvent(cause contracts.BlockChangeCause, changes ...contracts.SceneryChange) contracts.BlocksChangedEvent {
	return contracts.BlocksChangedEvent{Cause: cause, Changes: []contracts.BlockCellChange{}, Chunks: []contracts.BlockChunkStamp{},
		Scenery: changes, Water: contracts.WaterChange{Bodies: []contracts.WaterBody{}, Removed: []contracts.WaterBodyID{}}}
}

func jsonOf(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// runAction submits c and steps until it is terminal, at most 100 ticks.
func runAction(t testing.TB, s *State, c contracts.ActionCommand) contracts.ActionOutcome {
	t.Helper()
	if o := s.SubmitAction(c, &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("%s: %+v", c.CommandID, o)
	}
	for range 100 {
		stepActions(t, s)
		if o, _ := s.Commands.Outcome(c.CommandID); Terminal(o.Status) {
			return o
		}
	}
	t.Fatalf("%s did not finish", c.CommandID)
	return contracts.ActionOutcome{}
}

// requireEffects checks the drafts of a completing tick: blocks_changed, the
// inventory changes, then completed, all from cmd's creature and correlated
// with it, each valid on the wire. A flow draft of the liquid step, which
// runs first on a water tick (Task 6), is not the action's and is skipped.
func requireEffects(t *testing.T, s *State, out StepOutput, c contracts.ActionCommand, want contracts.BlocksChangedEvent, inventory ...contracts.InventoryChangedEvent) {
	t.Helper()
	out.Events = slices.DeleteFunc(slices.Clone(out.Events), func(d EventDraft) bool {
		e := d.Payload.BlocksChangedEvent
		return e != nil && e.Cause == contracts.BlockChangeCauseFlow
	})
	if len(out.Events) != 2+len(inventory) {
		t.Fatalf("drafts %+v", out.Events)
	}
	if got := out.Events[0].Payload.BlocksChangedEvent; got == nil || jsonOf(t, *got) != jsonOf(t, want) {
		t.Fatalf("first draft %+v, want blocks_changed %s", out.Events[0].Payload, jsonOf(t, want))
	}
	for i, wantChange := range inventory {
		if got := out.Events[1+i].Payload.InventoryChangedEvent; got == nil || *got != wantChange {
			t.Fatalf("draft %d %+v, want inventory_changed %+v", 1+i, out.Events[1+i].Payload, wantChange)
		}
	}
	if got := out.Events[len(out.Events)-1].Payload.ActionStatusChangedEvent; got == nil || got.Status != contracts.ActionStatusCompleted || got.CommandID != c.CommandID {
		t.Fatalf("last draft %+v", out.Events[len(out.Events)-1])
	}
	for _, d := range out.Events {
		if d.CorrelationID == nil || string(*d.CorrelationID) != string(c.CommandID) || d.ActorID == nil || *d.ActorID != c.CreatureID {
			t.Fatalf("draft %+v: want correlation %s and actor %s", d, c.CommandID, c.CreatureID)
		}
		// Every draft names the acting creature as its subject, as status
		// and inventory drafts do, so a creature's edits select by subject.
		if !slices.Equal(d.SubjectIDs, []contracts.EntityID{c.CreatureID}) {
			t.Fatalf("draft %+v: subjects %v, want [%s]", d.Payload, d.SubjectIDs, c.CreatureID)
		}
		wireDraft(t, s, d)
	}
}

func TestBundleValidatesScenery(t *testing.T) {
	kind := func(m *contracts.WorldManifest, slug contracts.Slug) *contracts.SceneryKind {
		for i := range m.Scenery {
			if m.Scenery[i].Kind == slug {
				return &m.Scenery[i]
			}
		}
		t.Fatalf("no kind %s", slug)
		return nil
	}
	type edit = func(*contracts.WorldManifest, *contracts.AssetManifest)
	type propsEdit = func([]contracts.StaticProp) []contracts.StaticProp
	for _, tc := range []struct {
		name  string
		edit  edit
		props propsEdit
		want  string
	}{
		{"a prop asset no kind covers", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Scenery = m.Scenery[:2] }, nil, "test.rock"},
		{"an asset in two kinds", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			k := kind(m, "test.bush")
			k.AssetIDs = append(k.AssetIDs, "test.tree")
		}, nil, "test.tree"},
		{"a kind asset missing from the catalog", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			k := kind(m, "test.rock")
			k.AssetIDs = append(k.AssetIDs, "test.nothing")
		}, nil, "test.nothing"},
		{"blocksWalking differs from blocksNavigation", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			kind(m, "test.tree").BlocksWalking = false
		}, nil, "test.tree"},
		{"a missing id", nil, func(p []contracts.StaticProp) []contracts.StaticProp { p[1].ID = ""; return p }, "scenery ids"},
		{"a malformed id", nil, func(p []contracts.StaticProp) []contracts.StaticProp { p[1].ID = "scn_2"; return p }, "scenery ids"},
		{"a duplicated id", nil, func(p []contracts.StaticProp) []contracts.StaticProp { p[2].ID = p[1].ID; return p }, "scenery ids"},
		{"ids not ascending", nil, func(p []contracts.StaticProp) []contracts.StaticProp {
			p[1].ID, p[2].ID = p[2].ID, p[1].ID
			return p
		}, "scenery ids"},
		{"an exported prop with scenery state", nil, func(p []contracts.StaticProp) []contracts.StaticProp {
			p[0].Cleared = ptr(true)
			return p
		}, "scn_000001"},
		{"an open prop outside the volume", nil, func(p []contracts.StaticProp) []contracts.StaticProp {
			p[1].Y = 16.5 // layer 33 of 32
			return p
		}, "scn_000002"},
		{"a clear longer than clear's maximum", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			kind(m, "test.tree").Clear.DurationMillis = 30001
		}, nil, "test.tree"},
		{"a gather longer than gather's maximum", func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			kind(m, "test.bush").Gather.DurationMillis = 60001
		}, nil, "test.bush"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("panicked: %v", r)
				}
			}()
			_, err := workBundleProps(t, tc.edit, tc.props)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("NewBundle: %v, want an error naming %q", err, tc.want)
			}
		})
	}
	// The maxima themselves are accepted.
	if _, err := workBundleProps(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
		kind(m, "test.tree").Clear.DurationMillis = 30000
		kind(m, "test.bush").Gather.DurationMillis = 60000
	}, nil); err != nil {
		t.Fatalf("durations at the maximum refused: %v", err)
	}

	// The work world's props have the boxes the tests rely on.
	s := workWorld(t)
	for id, want := range map[contracts.SceneryID]blockBox{
		"scn_000001": {Cell{5, 3, 8}, Cell{6, 4, 9}, true},
		"scn_000002": {Cell{10, 3, 8}, Cell{11, 3, 9}, false},
		"scn_000003": {Cell{24, 3, 24}, Cell{25, 4, 25}, true},
		"scn_000004": {Cell{24, 3, 8}, Cell{25, 3, 9}, false},
	} {
		if _, box := propOf(t, s, id); box != want {
			t.Errorf("%s box %+v, want %+v", id, box, want)
		}
	}

	// The island: every prop has a kind and the kind agrees with the catalog.
	b := islandBundle(t)
	if len(b.props) != 1323 || len(b.manifest.Scenery) != 36 {
		t.Fatalf("island: %d props, %d kinds", len(b.props), len(b.manifest.Scenery))
	}
	blocking := 0
	for i := range b.props {
		k := b.sceneryKind(i)
		if k == nil || !slices.Contains(k.AssetIDs, b.props[i].AssetID) {
			t.Fatalf("prop %s has kind %+v", b.props[i].ID, k)
		}
		if b.propBoxes[i].blocking {
			blocking++
		}
	}
	if blocking != 935 {
		t.Fatalf("island: %d blocking props, want 935 (and 388 open)", blocking)
	}
	// Ids are stable, so they have gaps: scn_000018, the stone altar's, was
	// retired when plan 6 stamped the altar as blocks. The two flower
	// banks moved off raised grass and received new IDs at the end.
	if i, ok := b.propIndex("scn_001365"); !ok || i != 1322 {
		t.Fatalf("propIndex(scn_001365) = %d, %v", i, ok)
	}
	for _, id := range []contracts.SceneryID{"scn_000001", "scn_000002", "scn_000018", "scn_001366"} {
		if _, ok := b.propIndex(id); ok {
			t.Fatalf("propIndex found the unknown id %s", id)
		}
	}
}

func TestClearMakesBlockingSceneryWalkable(t *testing.T) {
	s := workWorld(t)
	tree, box := propOf(t, s, "scn_000001")
	before := blockNav(t, s)
	for _, c := range feet(box) {
		if before.Standable(c) {
			t.Fatalf("%v is standable under the tree", c)
		}
	}
	crosses := func(route []Cell) bool {
		return slices.ContainsFunc(route, func(c Cell) bool {
			return c.X >= box.min.X && c.X <= box.max.X && c.Z >= box.min.Z && c.Z <= box.max.Z
		})
	}
	from, to := Cell{8, 3, 8}, Cell{3, 3, 8}
	if r := before.Route(from, to); r == nil || crosses(r) {
		t.Fatalf("route before clearing: %v", r)
	}

	for range 3 {
		stepActions(t, s)
	}
	T := s.Tick
	c := workCommand(s, "cmd_clear0001", clearAction("scn_000001"))
	requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
	actor := s.Entity("ent_000001")
	for s.Tick < T+9 {
		out := stepActions(t, s)
		if s.Tick == T+1 && !slices.Equal(statuses(out), []contracts.ActionStatus{contracts.ActionStatusRunning}) || s.Tick > T+1 && len(out.Events) != 0 {
			t.Fatalf("tick %d drafts %+v", s.Tick, out.Events)
		}
		if s.sceneryOf(tree).Cleared {
			t.Fatalf("cleared at tick %d", s.Tick)
		}
	}
	if a := actor.Activity; a == nil || a.Kind != contracts.ActionKindClear || a.Phase != contracts.ActionPhasePerform ||
		a.TargetPosition == nil || *a.TargetPosition != (contracts.Vec3{X: 3, Y: 1.5, Z: 4.5}) || a.TargetEntityID != nil {
		t.Fatalf("mid-clear activity %+v", a)
	}
	if _, err := contracts.Encode(*actor); err != nil {
		t.Fatalf("clearing creature failed wire validation: %v", err)
	}

	out := stepActions(t, s)
	requireEffects(t, s, out, c, sceneryEvent(contracts.BlockChangeCauseClear,
		contracts.SceneryChange{ID: "scn_000001", Cleared: true, GathersLeft: 0}), change("block.log", 2, 2))
	o := outcomeOf(t, s, c.CommandID)
	requireOutcome(t, o, contracts.ActionStatusCompleted, "")
	if *o.EndedTick != T+10 || actor.Activity != nil || len(s.actions) != 0 {
		t.Fatalf("outcome %+v, activity %+v", o, actor.Activity)
	}
	if st := s.sceneryOf(tree); !st.Cleared || st.GathersLeft != nil {
		t.Fatalf("overlay %+v", st)
	}

	after := blockNav(t, s)
	for _, c := range feet(box) {
		if !after.Standable(c) {
			t.Fatalf("%v is not standable after clearing", c)
		}
		if before.Standable(c) {
			t.Fatalf("a navigation taken before the clear sees %v standable", c)
		}
	}
	if r := after.Route(from, to); r == nil || !crosses(r) {
		t.Fatalf("route after clearing: %v", r)
	}
	down := box
	down.min.Y = max(1, box.min.Y-3)
	if want := chunksTouching(s, down); s.indexUpdates != want {
		t.Fatalf("indexUpdates %d, want %d", s.indexUpdates, want)
	}
	requireNavigationMatchesOverlay(t, s)
}

func TestGatherTakesOneUse(t *testing.T) {
	s := workWorld(t)
	bush, _ := propOf(t, s, "scn_000002")
	if st := s.sceneryOf(bush); st.Cleared || st.GathersLeft != nil {
		t.Fatalf("fresh overlay %+v", st)
	}
	for i, left := range []int64{1, 0} {
		T := s.Tick
		c := workCommand(s, fmt.Sprintf("cmd_gather%03d", i+1), gatherAction("scn_000002"))
		requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
		var out StepOutput
		for s.Tick < T+5 {
			if a := s.Entity("ent_000001").Activity; s.Tick > T && (a == nil || a.Kind != contracts.ActionKindGather ||
				a.TargetPosition == nil || *a.TargetPosition != (contracts.Vec3{X: 5.5, Y: 1.5, Z: 4.5})) {
				t.Fatalf("tick %d activity %+v", s.Tick, a)
			}
			out = stepActions(t, s)
		}
		requireOutcome(t, outcomeOf(t, s, c.CommandID), contracts.ActionStatusCompleted, "")
		requireEffects(t, s, out, c, sceneryEvent(contracts.BlockChangeCauseGather,
			contracts.SceneryChange{ID: "scn_000002", GathersLeft: left}), change("material.reed", 1, int64(i+1)))
		if st := s.sceneryOf(bush); st.Cleared || st.GathersLeft == nil || *st.GathersLeft != left {
			t.Fatalf("after gather %d: overlay %+v", i+1, st)
		}
	}
	before := worldHash(t, s)
	c := workCommand(s, "cmd_gather003", gatherAction("scn_000002"))
	var out StepOutput
	requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusRejected, contracts.ActionReasonCodeDepleted)
	if len(out.Events) != 1 || worldHash(t, s) != before {
		t.Fatalf("depleted gather: drafts %+v, world changed %v", out.Events, worldHash(t, s) != before)
	}
}

func TestClearAndGatherRefusals(t *testing.T) {
	other := contracts.EntityID("ent_000002")
	full := func(t *testing.T, s *State) { setItems(t, s, "ent_000001", fullStacks(16)...) }
	clearFirst := func(id contracts.SceneryID) func(*testing.T, *State) {
		return func(t *testing.T, s *State) {
			requireOutcome(t, runAction(t, s, workCommand(s, "cmd_firstclr1", clearAction(id))), contracts.ActionStatusCompleted, "")
		}
	}
	// A wall between the creature and the far bush hides it.
	wall := func(t *testing.T, s *State) {
		for z := 4; z <= 13; z++ {
			for y := 3; y <= 7; y++ {
				writeCell(s, Cell{16, y, z}, bt.Stone)
			}
		}
	}
	hiddenCleared := func(t *testing.T, s *State) {
		s.setScenery(3, sceneryState{Cleared: true})
		wall(t, s)
	}
	// Beside the rock, then behind a wall that hides it.
	nearRock := func(t *testing.T, s *State) { placeCreature(t, s, "ent_000001", Cell{22, 3, 24}) }
	hiddenRock := func(t *testing.T, s *State) {
		placeCreature(t, s, "ent_000001", Cell{20, 3, 24})
		for z := 20; z <= 28; z++ {
			for y := 3; y <= 7; y++ {
				writeCell(s, Cell{22, y, z}, bt.Stone)
			}
		}
	}
	for _, tc := range []struct {
		name   string
		setup  func(*testing.T, *State)
		action contracts.ActionParams
		want   contracts.ActionReasonCode
	}{
		{"clear_hidden_far", wall, clearAction("scn_000004"), contracts.ActionReasonCodeUnknownTarget},
		{"gather_hidden_far", wall, gatherAction("scn_000004"), contracts.ActionReasonCodeUnknownTarget},
		{"clear_hidden_cleared", hiddenCleared, clearAction("scn_000004"), contracts.ActionReasonCodeUnknownTarget},
		{"gather_hidden_cleared", hiddenCleared, gatherAction("scn_000004"), contracts.ActionReasonCodeUnknownTarget},
		{"clear_unknown", nil, clearAction("scn_000099"), contracts.ActionReasonCodeUnknownTarget},
		{"clear_twice", clearFirst("scn_000001"), clearAction("scn_000001"), contracts.ActionReasonCodeAlreadyCleared},
		// Sight and reach come before the kind of prop.
		{"clear_rock", nearRock, clearAction("scn_000003"), contracts.ActionReasonCodeNotClearable},
		{"clear_rock_far", nil, clearAction("scn_000003"), contracts.ActionReasonCodeTargetOutOfRange},
		{"clear_hidden_rock", hiddenRock, clearAction("scn_000003"), contracts.ActionReasonCodeUnknownTarget},
		{"gather_hidden_rock", hiddenRock, gatherAction("scn_000003"), contracts.ActionReasonCodeUnknownTarget},
		{"gather_rock", nearRock, gatherAction("scn_000003"), contracts.ActionReasonCodeNotGatherable},
		{"clear_far", nil, clearAction("scn_000004"), contracts.ActionReasonCodeTargetOutOfRange},
		{"clear_full", full, clearAction("scn_000001"), contracts.ActionReasonCodeInventoryFull},
		{"gather_creature", nil, contracts.ActionParams{GatherParams: &contracts.GatherParams{TargetEntityID: &other}}, contracts.ActionReasonCodeNotGatherable},
		{"gather_hidden_creature", func(t *testing.T, s *State) {
			for z := 4; z <= 13; z++ {
				for y := 3; y <= 7; y++ {
					writeCell(s, Cell{10, y, z}, bt.Stone)
				}
			}
		}, contracts.ActionParams{GatherParams: &contracts.GatherParams{TargetEntityID: &other}}, contracts.ActionReasonCodeUnknownTarget},
		{"gather_unknown", nil, gatherAction("scn_000099"), contracts.ActionReasonCodeUnknownTarget},
		{"gather_cleared", clearFirst("scn_000002"), gatherAction("scn_000002"), contracts.ActionReasonCodeAlreadyCleared},
		{"gather_tree", nil, gatherAction("scn_000001"), contracts.ActionReasonCodeNotGatherable},
		{"gather_far", nil, gatherAction("scn_000004"), contracts.ActionReasonCodeTargetOutOfRange},
		{"gather_full", full, gatherAction("scn_000002"), contracts.ActionReasonCodeInventoryFull},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := workWorld(t)
			if tc.setup != nil {
				tc.setup(t, s)
			}
			c := workCommand(s, "cmd_refuse001", tc.action)
			if _, err := contracts.Encode(c); err != nil {
				t.Fatal(err)
			}
			before, overlay, held := worldHash(t, s), slices.Clone(s.scenery), slices.Clone(items(s, "ent_000001"))
			var out StepOutput
			requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusRejected, tc.want)
			if got := statuses(out); len(out.Events) != 1 || !slices.Equal(got, []contracts.ActionStatus{contracts.ActionStatusRejected}) {
				t.Fatalf("drafts %+v", out.Events)
			}
			if worldHash(t, s) != before || !reflect.DeepEqual(s.scenery, overlay) || !slices.Equal(items(s, "ent_000001"), held) ||
				len(s.actions) != 0 || s.Entity("ent_000001").Activity != nil {
				t.Fatalf("refusal changed the world: overlay %+v, items %v, cursors %v", s.scenery, items(s, "ent_000001"), s.actions)
			}
		})
	}
	// World tests bypass the schema; a gather naming neither target is
	// refused, never a panic.
	s := workWorld(t)
	c := workCommand(s, "cmd_nothing01", contracts.ActionParams{GatherParams: &contracts.GatherParams{}})
	requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusRejected, contracts.ActionReasonCodeInvalidParams)
}

// Review focus 2 for scenery: a yield that does not fit changes nothing, at
// admission or at completion.
func TestYieldThatDoesNotFitChangesNothing(t *testing.T) {
	t.Run("at admission", func(t *testing.T) {
		s := workWorld(t)
		setItems(t, s, "ent_000001", append([]contracts.ItemStack{stack("block.log", 31)}, fullStacks(15)...)...)
		before, index, static := worldHash(t, s), slices.Clone(s.index), slices.Clone(s.static)
		var out StepOutput
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_clear0002", clearAction("scn_000001")), &out),
			contracts.ActionStatusRejected, contracts.ActionReasonCodeInventoryFull)
		if len(out.Events) != 1 || out.Events[0].Payload.ActionStatusChangedEvent == nil {
			t.Fatalf("drafts %+v", out.Events)
		}
		if worldHash(t, s) != before || len(s.scenery) != 0 || !slices.Equal(s.index, index) || !slices.Equal(s.static, static) {
			t.Fatal("a refused clear changed the world")
		}
	})
	t.Run("at completion", func(t *testing.T) {
		s, ref := workWorld(t), workWorld(t)
		for _, w := range []*State{s, ref} {
			setItems(t, w, "ent_000001", fullStacks(15)...)
		}
		T := s.Tick
		c := workCommand(s, "cmd_clear0003", clearAction("scn_000001"))
		requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
		for s.Tick < T+5 {
			stepActions(t, s)
			stepActions(t, ref)
		}
		for _, w := range []*State{s, ref} {
			setItems(t, w, "ent_000001", fullStacks(16)...)
		}
		for s.Tick < T+9 {
			stepActions(t, s)
			stepActions(t, ref)
		}
		out := stepActions(t, s)
		stepActions(t, ref)
		o := outcomeOf(t, s, c.CommandID)
		requireOutcome(t, o, contracts.ActionStatusFailed, contracts.ActionReasonCodeInventoryFull)
		if *o.EndedTick != T+10 || len(out.Events) != 1 || out.Events[0].Payload.ActionStatusChangedEvent == nil {
			t.Fatalf("outcome %+v, drafts %+v", o, out.Events)
		}
		if worldHash(t, s) != worldHash(t, ref) || len(s.scenery) != 0 ||
			!reflect.DeepEqual(s.index, ref.index) || !reflect.DeepEqual(s.static, ref.static) {
			t.Fatal("a failed clear changed the world")
		}
		if !slices.Equal(items(s, "ent_000001"), fullStacks(16)) {
			t.Fatalf("items %v", items(s, "ent_000001"))
		}
	})
}

func TestSceneryOverlayIsState(t *testing.T) {
	s := workWorld(t)
	tree, box := propOf(t, s, "scn_000001")
	bush, _ := propOf(t, s, "scn_000002")
	pristine := hash(t, s)

	// A clone clears and gathers; the original keeps its scenery.
	before := blockNav(t, s)
	cl := s.Clone()
	requireOutcome(t, runAction(t, cl, workCommand(cl, "cmd_clear0004", clearAction("scn_000001"))), contracts.ActionStatusCompleted, "")
	requireOutcome(t, runAction(t, cl, workCommand(cl, "cmd_gather004", gatherAction("scn_000002"))), contracts.ActionStatusCompleted, "")
	if cl.BlocksFingerprint() == s.BlocksFingerprint() || cl.volume.Fingerprint() != s.volume.Fingerprint() {
		t.Fatal("scenery must affect only the public digest")
	}
	if !cl.sceneryOf(tree).Cleared || *cl.sceneryOf(bush).GathersLeft != 1 {
		t.Fatalf("clone overlay %+v", cl.scenery)
	}
	if len(s.scenery) != 0 || hash(t, s) != pristine {
		t.Fatalf("the original's overlay changed: %+v", s.scenery)
	}
	for _, c := range feet(box) {
		if blockNav(t, s).Standable(c) || before.Standable(c) || !blockNav(t, cl).Standable(c) {
			t.Fatalf("standability of %v leaked between clone and original", c)
		}
	}
	requireNavigationMatchesOverlay(t, s)
	requireNavigationMatchesOverlay(t, cl)

	// A clone that changes an entry both already hold leaves the original's.
	shared := cl.Clone()
	sharedHash := hash(t, cl)
	requireOutcome(t, runAction(t, shared, workCommand(shared, "cmd_gather006", gatherAction("scn_000002"))), contracts.ActionStatusCompleted, "")
	if shared.BlocksFingerprint() == cl.BlocksFingerprint() {
		t.Fatal("cached fingerprint missed a gather")
	}
	if *shared.sceneryOf(bush).GathersLeft != 0 || *cl.sceneryOf(bush).GathersLeft != 1 || hash(t, cl) != sharedHash {
		t.Fatalf("a gather on a clone of a gathered state changed it: %+v", cl.scenery)
	}

	// The overlay is in the hash.
	for _, st := range []sceneryState{{ID: "scn_000001", Cleared: true}, {ID: "scn_000002", GathersLeft: ptr(int64(1))}} {
		u := workWorld(t)
		i, _ := u.bundle.propIndex(st.ID)
		u.setScenery(i, st)
		if hash(t, u) == pristine {
			t.Fatalf("overlay %+v is not in the hash", st)
		}
	}

	// A checkpoint round trip keeps cleared and gathersLeft. No block was
	// edited, so the restore must rebuild navigation from the overlay alone.
	raw, err := cl.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(raw, cl.bundle)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.scenery, cl.scenery) || hash(t, r) != hash(t, cl) {
		t.Fatalf("restored overlay %+v, want %+v", r.scenery, cl.scenery)
	}
	if !reflect.DeepEqual(r.static, cl.static) || !reflect.DeepEqual(r.index, cl.index) {
		t.Fatal("restored navigation differs")
	}
	requireNavigationMatchesOverlay(t, r)
	for _, c := range feet(box) {
		if !blockNav(t, r).Standable(c) {
			t.Fatalf("restored %v is not standable", c)
		}
	}

	// /blocks serves the overlay on the props (I14).
	fresh, err := s.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fresh.Props, s.bundle.props) {
		t.Fatalf("fresh props %+v", fresh.Props)
	}
	w, err := cl.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(cl.bundle.props)
	want[tree].Cleared = ptr(true)
	want[bush].GathersLeft = ptr(int64(1))
	if !reflect.DeepEqual(w.Props, want) {
		t.Fatalf("props %+v, want %+v", w.Props, want)
	}
	if _, err := contracts.Encode(w); err != nil {
		t.Fatalf("block world failed wire validation: %v", err)
	}
	if !reflect.DeepEqual(cl.bundle.props, workProps()) {
		t.Fatal("serving props changed the bundle's")
	}
}

func TestRestoreRejectsInvalidSceneryOverlay(t *testing.T) {
	s := workWorld(t)
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	with := func(overlay string) []byte {
		doc := ckpttest.Read(t, raw)
		doc["scenery"] = jsontext.Value(overlay)
		return doc.Frame(t)
	}
	for _, tc := range []struct{ name, overlay string }{
		{"unknown id", `[{"id":"scn_000099","cleared":true}]`},
		{"unsorted", `[{"id":"scn_000002","gathersLeft":1},{"id":"scn_000001","cleared":true}]`},
		{"duplicate", `[{"id":"scn_000001","cleared":true},{"id":"scn_000001","cleared":true}]`},
		{"no-op entry", `[{"id":"scn_000001"}]`},
		{"gathersLeft at uses", `[{"id":"scn_000002","gathersLeft":2}]`},
		{"negative gathersLeft", `[{"id":"scn_000002","gathersLeft":-1}]`},
		{"gathersLeft without gather", `[{"id":"scn_000001","gathersLeft":0}]`},
		{"cleared without clear", `[{"id":"scn_000003","cleared":true}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := RestoreCheckpoint(with(tc.overlay), s.bundle); err == nil || !strings.Contains(err.Error(), "scenery") {
				t.Fatalf("restore: %v, want a scenery error", err)
			}
		})
	}
	r, err := RestoreCheckpoint(with(`[{"id":"scn_000001","cleared":true},{"id":"scn_000002","cleared":true,"gathersLeft":0}]`), s.bundle)
	if err != nil {
		t.Fatalf("valid overlay refused: %v", err)
	}
	requireNavigationMatchesOverlay(t, r)
}

func TestW4ClearAdoptedPlantKeepsStaticNavigation(t *testing.T) {
	s := harvestWorld(t)
	before := blockNav(t, s)
	cell := s.plantSpace().boxes[0].min
	if before.Standable(cell) {
		t.Fatal("adopted tree does not block walking")
	}
	original := hash(t, s)
	cp := s.Clone()
	if err := cp.clearPlant("scn_000001"); err != nil {
		t.Fatal(err)
	}
	restored := requireRestores(t, cp, "adopted tree cleared")
	for _, state := range []*State{cp, restored} {
		if !state.isCleared(0) || !blockNav(t, state).Standable(cell) {
			t.Fatal("cleared tree still occupies its stem")
		}
		if &state.static[0] != &s.static[0] || &state.index[0] != &s.index[0] {
			t.Error("clearing only an adopted plant rebuilt static navigation")
		}
		requireNavigationMatchesOverlay(t, state)
	}
	if before.Standable(cell) || blockNav(t, s).Standable(cell) || hash(t, s) != original {
		t.Fatal("clear on clone changed the original or its navigation snapshot")
	}
}

func TestClearOverlappingStaticBlockers(t *testing.T) {
	b, err := workBundleProps(t, nil, func(props []contracts.StaticProp) []contracts.StaticProp {
		other := props[0]
		other.ID = "scn_000005"
		other.X += 0.5 // The two trees share one of their two columns.
		return append(props, other)
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, shared := Cell{5, 3, 8}, Cell{6, 3, 8}
	cp := s.Clone()
	cp.setScenery(0, sceneryState{Cleared: true})
	for _, state := range []*State{cp, requireRestores(t, cp, "one static blocker cleared")} {
		nav := blockNav(t, state)
		if !nav.Standable(first) || nav.Standable(shared) {
			t.Fatal("clearing one tree should free only its exclusive column")
		}
		requireNavigationMatchesOverlay(t, state)
	}
	cp.setScenery(4, sceneryState{Cleared: true})
	if !blockNav(t, cp).Standable(shared) || blockNav(t, s).Standable(first) || blockNav(t, s).Standable(shared) {
		t.Fatal("clearing both trees should free the shared column only on the clone")
	}
}

// Clearing one of several blockers in a chunk keeps the others, and a box
// that straddles chunks refreshes every page it touches.
func TestClearRebuildsSharedAndStraddlingChunks(t *testing.T) {
	s := islandState(t)
	b := s.bundle
	shared, straddling := -1, -1
	for i, box := range b.propBoxes {
		if !box.blocking || b.sceneryKind(i).Species != nil {
			continue
		}
		if straddling < 0 && chunksTouching(s, box) > 1 {
			straddling = i
		}
		if shared < 0 {
			c := s.volume.ChunkOf(box.min.X, box.min.Y, box.min.Z)
			others := 0
			for _, j := range b.propsByChunk[c] {
				if int(j) != i && b.propBoxes[j].blocking && b.sceneryKind(int(j)).Species == nil {
					others++
				}
			}
			if others > 0 && chunksTouching(s, box) == 1 {
				shared = i
			}
		}
	}
	if shared < 0 || straddling < 0 {
		t.Fatalf("no island prop to test: shared %d, straddling %d", shared, straddling)
	}
	for _, i := range []int{shared, straddling} {
		cp := s.Clone()
		cp.setScenery(i, sceneryState{ID: b.props[i].ID, Cleared: true})
		down := b.propBoxes[i]
		down.min.Y = max(1, down.min.Y-3)
		if want := chunksTouching(s, down); cp.indexUpdates != want {
			t.Fatalf("prop %s: indexUpdates %d, want %d", b.props[i].ID, cp.indexUpdates, want)
		}
		requireNavigationMatchesOverlay(t, cp)
		requireNavigationMatchesOverlay(t, s)
	}
}

// Force n adopted island props to finish withering together. Measure a clone
// and one vegetation pass, excluding setup and the rest of the tick.
func BenchmarkW4AdoptedRetirement(b *testing.B) {
	for _, n := range []int{0, 64, 256, 1024} {
		b.Run(fmt.Sprintf("retired=%d", n), func(b *testing.B) {
			s := islandState(b)
			retired := 0
			for i := range s.plants.Records {
				if retired == n {
					break
				}
				p := &s.plants.Records[i]
				if _, ok := s.bundle.propIndex(contracts.SceneryID(p.ID)); !ok {
					continue
				}
				if err := s.wither(p, "age"); err != nil {
					b.Fatal(err)
				}
				p.ProgressPermille = 1000
				retired++
			}
			if retired != n {
				b.Fatalf("found %d adopted plants, need %d", retired, n)
			}
			s.orderLitter()
			s.invalidateProjection()
			want := len(s.plants.Records) - n
			b.ReportAllocs()
			for b.Loop() {
				cp := s.Clone()
				if err := cp.vegetationStep(&StepOutput{}); err != nil {
					b.Fatal(err)
				}
				if len(cp.plants.Records) != want {
					b.Fatalf("got %d plants, want %d", len(cp.plants.Records), want)
				}
			}
		})
	}
}

func TestCheckpointRestoresInFlightClear(t *testing.T) {
	s := workWorld(t)
	T := s.Tick
	clr := workCommand(s, "cmd_clear0005", clearAction("scn_000001"))
	gth := workCommand(s, "cmd_gather005", gatherAction("scn_000002"))
	gth.CreatureID = "ent_000002"
	for _, c := range []contracts.ActionCommand{clr, gth} {
		requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
	}
	for s.Tick < T+4 {
		stepActions(t, s)
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	if hash(t, r) != hash(t, s) {
		t.Fatal("restored hash differs at T+4")
	}
	for s.Tick < T+20 {
		a, b := stepActions(t, s), stepActions(t, r)
		if hash(t, s) != hash(t, r) || eventsJSON(t, a.Events) != eventsJSON(t, b.Events) {
			t.Fatalf("restored state diverges at tick %d", s.Tick)
		}
	}
	for c, end := range map[contracts.CommandID]contracts.Tick{clr.CommandID: T + 10, gth.CommandID: T + 5} {
		o := outcomeOf(t, r, c)
		requireOutcome(t, o, contracts.ActionStatusCompleted, "")
		if *o.EndedTick != end {
			t.Fatalf("%s ended at %d, want %d", c, *o.EndedTick, end)
		}
	}
	tree, _ := propOf(t, r, "scn_000001")
	bush, _ := propOf(t, r, "scn_000002")
	if !r.sceneryOf(tree).Cleared || *r.sceneryOf(bush).GathersLeft != 1 {
		t.Fatalf("restored overlay %+v", r.scenery)
	}
	if !slices.Equal(items(r, "ent_000002"), []contracts.ItemStack{stack("material.reed", 1)}) {
		t.Fatalf("gatherer holds %v", items(r, "ent_000002"))
	}
	requireNavigationMatchesOverlay(t, r)
}
