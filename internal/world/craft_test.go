package world

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

func outcomeOf(t *testing.T, s *State, id contracts.CommandID) contracts.ActionOutcome {
	t.Helper()
	o, ok := s.Commands.Outcome(id)
	if !ok {
		t.Fatalf("no outcome for %s", id)
	}
	return o
}

// inventoryDrafts lists the inventory_changed payloads among drafts.
func inventoryDrafts(out StepOutput) []contracts.InventoryChangedEvent {
	var changes []contracts.InventoryChangedEvent
	for _, d := range out.Events {
		if c := d.Payload.InventoryChangedEvent; c != nil {
			changes = append(changes, *c)
		}
	}
	return changes
}

func TestCraftTimedLifecycle(t *testing.T) {
	s := workWorld(t)
	for range 3 {
		stepActions(t, s)
	}
	setItems(t, s, "ent_000001", stack("block.log", 1))
	T := s.Tick
	c := workCommand(s, "cmd_craft0001", craftAction("recipe.plank"))
	var out StepOutput
	requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusAccepted, "")
	if got := statuses(out); !slices.Equal(got, []contracts.ActionStatus{contracts.ActionStatusAccepted}) {
		t.Fatalf("admission drafts %v", got)
	}

	out = stepActions(t, s)
	o := outcomeOf(t, s, c.CommandID)
	if o.Status != contracts.ActionStatusRunning || o.StartedTick == nil || *o.StartedTick != T+1 ||
		o.Phase == nil || *o.Phase != contracts.ActionPhasePerform || len(out.Events) != 1 {
		t.Fatalf("T+1: outcome %+v, drafts %v", o, statuses(out))
	}
	actor := s.Entity("ent_000001")
	if a := actor.Activity; a == nil || a.CommandID != c.CommandID || a.Kind != contracts.ActionKindCraft ||
		a.Phase != contracts.ActionPhasePerform || a.StartedTick != T+1 || a.TargetPosition != nil || a.TargetEntityID != nil {
		t.Fatalf("T+1 activity %+v", a)
	}
	for s.Tick < T+10 {
		if out = stepActions(t, s); len(out.Events) != 0 {
			t.Fatalf("tick %d drafts %v", s.Tick, out.Events)
		}
	}
	if o = outcomeOf(t, s, c.CommandID); o.Progress != 0.5 || actor.Activity.Progress != 0.5 {
		t.Fatalf("T+10 progress %v, activity %+v", o.Progress, actor.Activity)
	}
	if _, err := contracts.Encode(*actor); err != nil {
		t.Fatalf("crafting creature failed wire validation: %v", err)
	}
	for s.Tick < T+19 {
		if out = stepActions(t, s); len(out.Events) != 0 {
			t.Fatalf("tick %d drafts %v", s.Tick, out.Events)
		}
	}
	if items(s, "ent_000001")[0] != stack("block.log", 1) {
		t.Fatal("the log left before completion")
	}

	out = stepActions(t, s)
	if len(out.Events) != 3 {
		t.Fatalf("T+20 drafts %+v", out.Events)
	}
	if got := inventoryDrafts(out); !slices.Equal(got, []contracts.InventoryChangedEvent{change("block.log", -1, 0), change("block.plank", 4, 4)}) {
		t.Fatalf("inventory drafts %+v", got)
	}
	if out.Events[0].Payload.InventoryChangedEvent == nil || out.Events[1].Payload.InventoryChangedEvent == nil {
		t.Fatal("inventory drafts must come before the status")
	}
	if got := out.Events[2].Payload.ActionStatusChangedEvent; got == nil || got.Status != contracts.ActionStatusCompleted || got.CommandID != c.CommandID {
		t.Fatalf("last draft %+v", out.Events[2])
	}
	for _, d := range out.Events {
		if d.CorrelationID == nil || string(*d.CorrelationID) != string(c.CommandID) || d.ActorID == nil || *d.ActorID != "ent_000001" {
			t.Fatalf("draft %+v: want correlation %s and actor ent_000001", d, c.CommandID)
		}
		wireDraft(t, s, d)
	}
	o = outcomeOf(t, s, c.CommandID)
	if o.Status != contracts.ActionStatusCompleted || o.EndedTick == nil || *o.EndedTick != T+20 || o.Progress != 1 {
		t.Fatalf("T+20 outcome %+v", o)
	}
	if actor.Activity != nil || len(s.actions) != 0 {
		t.Fatalf("after completion: activity %+v, cursors %+v", actor.Activity, s.actions)
	}
	if got := items(s, "ent_000001"); !slices.Equal(got, []contracts.ItemStack{stack("block.plank", 4)}) {
		t.Fatalf("items %v", got)
	}

	s.Commands.Prune(T + 20 + DefaultCommandRetentionTicks)
	if _, ok := s.Commands.Outcome(c.CommandID); !ok {
		t.Fatal("pruned inside the retention window")
	}
	s.Commands.Prune(T + 20 + DefaultCommandRetentionTicks + 1)
	if _, ok := s.Commands.Outcome(c.CommandID); ok {
		t.Fatal("kept past the retention window")
	}
}

func TestTimedCompletionTick(t *testing.T) {
	s := workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
		m.Recipes = append(m.Recipes, contracts.Recipe{RecipeID: "recipe.quick",
			Inputs:  []contracts.ItemStack{stack("block.log", 1)},
			Outputs: []contracts.ItemStack{stack("block.plank", 4)}, DurationMillis: 50})
	})
	setItems(t, s, "ent_000001", stack("block.log", 1))
	T := s.Tick
	c := workCommand(s, "cmd_quick0001", craftAction("recipe.quick"))
	requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
	out := stepActions(t, s)
	if got := statuses(out); !slices.Equal(got, []contracts.ActionStatus{contracts.ActionStatusRunning, contracts.ActionStatusCompleted}) {
		t.Fatalf("T+1 statuses %v", got)
	}
	if len(inventoryDrafts(out)) != 2 || out.Events[0].Payload.ActionStatusChangedEvent == nil {
		t.Fatalf("T+1 drafts %+v: want running, two inventory changes, completed", out.Events)
	}
	o := outcomeOf(t, s, c.CommandID)
	if *o.StartedTick != T+1 || *o.EndedTick != T+1 || s.Entity("ent_000001").Activity != nil || len(s.actions) != 0 {
		t.Fatalf("outcome %+v", o)
	}
}

func TestCraftRefusals(t *testing.T) {
	station := contracts.EntityID("ent_000002")
	for _, tc := range []struct {
		name   string
		items  []contracts.ItemStack
		params contracts.CraftParams
		want   contracts.ActionReasonCode
	}{
		{"collect_hand_recipe", []contracts.ItemStack{stack("block.log", 1)}, contracts.CraftParams{RecipeID: "recipe.plank", CollectLoadID: new(contracts.CommandID("cmd_wrongload"))}, contracts.ActionReasonCodeUnknownTarget},
		{"unknown", []contracts.ItemStack{stack("block.log", 1)}, contracts.CraftParams{RecipeID: "recipe.nothing"}, contracts.ActionReasonCodeUnknownTarget},
		{"station_param", []contracts.ItemStack{stack("block.log", 1)}, contracts.CraftParams{RecipeID: "recipe.plank", StationEntityID: &station}, contracts.ActionReasonCodeNotPermitted},
		{"station_recipe", []contracts.ItemStack{stack("block.log", 1)}, contracts.CraftParams{RecipeID: "recipe.station_test"}, contracts.ActionReasonCodeNotPermitted},
		{"missing", []contracts.ItemStack{stack("block.stone", 1)}, contracts.CraftParams{RecipeID: "recipe.plank"}, contracts.ActionReasonCodeInsufficientResources},
		// The log stack stays (31 left), so the planks need a 17th slot.
		{"full", append([]contracts.ItemStack{stack("block.log", 32)}, fullStacks(15)...), contracts.CraftParams{RecipeID: "recipe.plank"}, contracts.ActionReasonCodeInventoryFull},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := workWorld(t)
			setItems(t, s, "ent_000001", tc.items...)
			before := slices.Clone(tc.items)
			c := workCommand(s, "cmd_refuse001", contracts.ActionParams{CraftParams: &tc.params})
			if _, err := contracts.Encode(c); err != nil {
				t.Fatal(err)
			}
			var out StepOutput
			requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusRejected, tc.want)
			if got := statuses(out); len(out.Events) != 1 || !slices.Equal(got, []contracts.ActionStatus{contracts.ActionStatusRejected}) {
				t.Fatalf("drafts %+v", out.Events)
			}
			if !slices.Equal(items(s, "ent_000001"), before) || len(s.actions) != 0 || s.Entity("ent_000001").Activity != nil {
				t.Fatalf("refusal changed state: items %v, cursors %v", items(s, "ent_000001"), s.actions)
			}
		})
	}
}

// Review focus 2: the slot a consumed input frees is available to the outputs.
func TestCraftOutputsUseTheSlotInputsFree(t *testing.T) {
	s := workWorld(t)
	setItems(t, s, "ent_000001", append([]contracts.ItemStack{stack("block.log", 1)}, fullStacks(15)...)...)
	c := workCommand(s, "cmd_craft0002", craftAction("recipe.plank"))
	requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
	for range 20 {
		stepActions(t, s)
	}
	requireOutcome(t, outcomeOf(t, s, c.CommandID), contracts.ActionStatusCompleted, "")
	if want := append([]contracts.ItemStack{stack("block.plank", 4)}, fullStacks(15)...); !slices.Equal(items(s, "ent_000001"), want) {
		t.Fatalf("items %v", items(s, "ent_000001"))
	}
}

func TestTimedBusyAndSupersede(t *testing.T) {
	t.Run("busy and superseded", func(t *testing.T) {
		s := workWorld(t)
		setItems(t, s, "ent_000001", stack("block.log", 2))
		first := workCommand(s, "cmd_first0001", craftAction("recipe.plank"))
		requireOutcome(t, s.SubmitAction(first, &StepOutput{}), contracts.ActionStatusAccepted, "")
		stepActions(t, s)
		second := workCommand(s, "cmd_second001", craftAction("recipe.plank"))
		requireOutcome(t, s.SubmitAction(second, &StepOutput{}), contracts.ActionStatusRejected, contracts.ActionReasonCodeBusy)
		requireOutcome(t, outcomeOf(t, s, first.CommandID), contracts.ActionStatusRunning, "")

		third := workCommand(s, "cmd_third0001", craftAction("recipe.plank"))
		third.SupersedesCommandID = &first.CommandID
		var out StepOutput
		requireOutcome(t, s.SubmitAction(third, &out), contracts.ActionStatusAccepted, "")
		requireOutcome(t, outcomeOf(t, s, first.CommandID), contracts.ActionStatusCancelled, contracts.ActionReasonCodeSuperseded)
		if got := statuses(out); !slices.Equal(got, []contracts.ActionStatus{contracts.ActionStatusCancelled, contracts.ActionStatusAccepted}) || len(out.Events) != 2 {
			t.Fatalf("supersede drafts %+v", out.Events)
		}
		if !slices.Equal(items(s, "ent_000001"), []contracts.ItemStack{stack("block.log", 2)}) || s.Entity("ent_000001").Activity != nil {
			t.Fatalf("cancelled craft changed the creature: %v %+v", items(s, "ent_000001"), s.Entity("ent_000001").Activity)
		}
		for range 20 {
			stepActions(t, s)
		}
		requireOutcome(t, outcomeOf(t, s, third.CommandID), contracts.ActionStatusCompleted, "")
		if !slices.Equal(items(s, "ent_000001"), []contracts.ItemStack{stack("block.log", 1), stack("block.plank", 4)}) {
			t.Fatalf("items %v", items(s, "ent_000001"))
		}
	})
	t.Run("craft supersedes a move", func(t *testing.T) {
		s := workWorld(t)
		setItems(t, s, "ent_000001", stack("block.log", 1))
		move := workCommand(s, "cmd_move00001", contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &contracts.Vec3{X: 4.25, Y: 1.5, Z: 7.25}}})
		requireOutcome(t, s.SubmitAction(move, &StepOutput{}), contracts.ActionStatusAccepted, "")
		stepActions(t, s)
		stepActions(t, s)
		requireOutcome(t, outcomeOf(t, s, move.CommandID), contracts.ActionStatusRunning, "")
		craft := workCommand(s, "cmd_craft0003", craftAction("recipe.plank"))
		craft.SupersedesCommandID = &move.CommandID
		requireOutcome(t, s.SubmitAction(craft, &StepOutput{}), contracts.ActionStatusAccepted, "")
		requireOutcome(t, outcomeOf(t, s, move.CommandID), contracts.ActionStatusCancelled, contracts.ActionReasonCodeSuperseded)
		if s.Entity("ent_000001").Activity != nil {
			t.Fatal("the cancelled move left its activity")
		}
		stepActions(t, s)
		if a := s.Entity("ent_000001").Activity; a == nil || a.Kind != contracts.ActionKindCraft {
			t.Fatalf("activity %+v", a)
		}
	})
	t.Run("not interruptible", func(t *testing.T) {
		s := workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
			for i := range m.Actions {
				if m.Actions[i].Kind == contracts.ActionKindCraft {
					m.Actions[i].Interruptible = false
				}
			}
		})
		setItems(t, s, "ent_000001", stack("block.log", 2))
		first := workCommand(s, "cmd_first0001", craftAction("recipe.plank"))
		requireOutcome(t, s.SubmitAction(first, &StepOutput{}), contracts.ActionStatusAccepted, "")
		second := workCommand(s, "cmd_second001", craftAction("recipe.plank"))
		second.SupersedesCommandID = &first.CommandID
		requireOutcome(t, s.SubmitAction(second, &StepOutput{}), contracts.ActionStatusRejected, contracts.ActionReasonCodeBusy)
		requireOutcome(t, outcomeOf(t, s, first.CommandID), contracts.ActionStatusAccepted, "")
	})
	t.Run("stray supersede", func(t *testing.T) {
		s := workWorld(t)
		setItems(t, s, "ent_000001", stack("block.log", 1))
		c := workCommand(s, "cmd_stray0001", craftAction("recipe.plank"))
		gone := contracts.CommandID("cmd_nothing01")
		c.SupersedesCommandID = &gone
		requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusRejected, contracts.ActionReasonCodePreconditionFailed)
	})
}

func TestTimedActionRevalidatesAtCompletion(t *testing.T) {
	s := workWorld(t)
	setItems(t, s, "ent_000001", stack("block.log", 1))
	T := s.Tick
	c := workCommand(s, "cmd_craft0004", craftAction("recipe.plank"))
	requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
	for s.Tick < T+10 {
		stepActions(t, s)
	}
	setItems(t, s, "ent_000001")
	for s.Tick < T+19 {
		if out := stepActions(t, s); len(out.Events) != 0 {
			t.Fatalf("tick %d drafts %+v", s.Tick, out.Events)
		}
	}
	out := stepActions(t, s)
	if len(out.Events) != 1 || len(inventoryDrafts(out)) != 0 {
		t.Fatalf("T+20 drafts %+v", out.Events)
	}
	o := outcomeOf(t, s, c.CommandID)
	requireOutcome(t, o, contracts.ActionStatusFailed, contracts.ActionReasonCodeInsufficientResources)
	if *o.EndedTick != T+20 || s.Entity("ent_000001").Activity != nil || len(s.actions) != 0 || len(items(s, "ent_000001")) != 0 {
		t.Fatalf("after failure: %+v, activity %+v, items %v", o, s.Entity("ent_000001").Activity, items(s, "ent_000001"))
	}
}

// Review focus 2 at completion: outputs that no longer fit change nothing.
func TestTimedActionFailsFullAtCompletion(t *testing.T) {
	s := workWorld(t)
	setItems(t, s, "ent_000001", append([]contracts.ItemStack{stack("block.log", 1)}, fullStacks(15)...)...)
	T := s.Tick
	c := workCommand(s, "cmd_craft0008", craftAction("recipe.plank"))
	requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
	for s.Tick < T+10 {
		stepActions(t, s)
	}
	full := append([]contracts.ItemStack{stack("block.log", 32)}, fullStacks(15)...)
	setItems(t, s, "ent_000001", full...)
	for s.Tick < T+19 {
		stepActions(t, s)
	}
	out := stepActions(t, s)
	requireOutcome(t, outcomeOf(t, s, c.CommandID), contracts.ActionStatusFailed, contracts.ActionReasonCodeInventoryFull)
	if len(out.Events) != 1 || len(inventoryDrafts(out)) != 0 || !slices.Equal(items(s, "ent_000001"), full) || len(s.actions) != 0 {
		t.Fatalf("T+20 drafts %+v, items %v", out.Events, items(s, "ent_000001"))
	}
}

func TestTimedActionFailsWhenItsActorCannotAct(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(s *State)
		want contracts.ActionReasonCode
	}{
		{"gone", func(s *State) { s.Remove("ent_000001") }, contracts.ActionReasonCodeUnknownCreature},
		{"asleep", func(s *State) { s.Entity("ent_000001").Creature.Asleep = true }, contracts.ActionReasonCodePreconditionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := workWorld(t)
			setItems(t, s, "ent_000001", stack("block.log", 1))
			c := workCommand(s, "cmd_craft0005", craftAction("recipe.plank"))
			requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
			for range 5 {
				stepActions(t, s)
			}
			tc.edit(s)
			out := stepActions(t, s)
			requireOutcome(t, outcomeOf(t, s, c.CommandID), contracts.ActionStatusFailed, tc.want)
			if len(out.Events) != 1 || len(s.actions) != 0 {
				t.Fatalf("drafts %+v, cursors %+v", out.Events, s.actions)
			}
			if e := s.Entity("ent_000001"); e != nil && (e.Activity != nil || len(e.Inventory.Items) != 1) {
				t.Fatalf("failed craft left %+v", e)
			}
		})
	}
}

func TestCheckpointRestoresInFlightCraft(t *testing.T) {
	for _, at := range []contracts.Tick{0, 7} {
		s := workWorld(t)
		setItems(t, s, "ent_000001", stack("block.log", 1), stack("block.stone", 2))
		T := s.Tick
		c := workCommand(s, "cmd_craft0006", craftAction("recipe.plank"))
		requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
		step := scheduledSteps(t, s, ActionSystem{})
		for s.Tick < T+at {
			step()
		}
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		r, err := RestoreCheckpoint(raw, s.bundle)
		if err != nil {
			t.Fatalf("restore at T+%d: %v", at, err)
		}
		if hash(t, r) != hash(t, s) {
			t.Fatalf("restored hash differs at T+%d", at)
		}
		resume := scheduledSteps(t, r, ActionSystem{})
		for s.Tick < T+30 {
			a, b := step(), resume()
			if hash(t, s) != hash(t, r) || eventsJSON(t, a.Events) != eventsJSON(t, b.Events) {
				t.Fatalf("restored at T+%d diverges at tick %d", at, s.Tick)
			}
			if s.Tick == T+21 {
				// Start a second craft so the window also covers one admitted
				// after the restore.
				next := workCommand(s, "cmd_craft0007", craftAction("recipe.cobble"))
				var outS, outR StepOutput
				s.SubmitAction(next, &outS)
				r.SubmitAction(next, &outR)
				if eventsJSON(t, outS.Events) != eventsJSON(t, outR.Events) {
					t.Fatal("second admission differs")
				}
			}
		}
		requireOutcome(t, outcomeOf(t, r, c.CommandID), contracts.ActionStatusCompleted, "")
		if *outcomeOf(t, r, c.CommandID).EndedTick != T+20 {
			t.Fatalf("restored craft ended at %d", *outcomeOf(t, r, c.CommandID).EndedTick)
		}
		requireOutcome(t, outcomeOf(t, r, "cmd_craft0007"), contracts.ActionStatusRunning, "")
	}
}

// Carried from the Task 2 review: admission enforces the definition's
// maxDurationMillis in ticks, as restore does.
func TestAdmissionEnforcesMaxDuration(t *testing.T) {
	for _, tc := range []struct {
		max    contracts.DurationMillis
		status contracts.ActionStatus
		why    contracts.ActionReasonCode
	}{
		{1900, contracts.ActionStatusRejected, contracts.ActionReasonCodeInternalError}, // 19 ticks < 20
		{1950, contracts.ActionStatusAccepted, ""},                                      // 20 ticks, as restore counts
	} {
		s := workWorld(t)
		for i := range s.bundle.manifest.Actions {
			if s.bundle.manifest.Actions[i].Kind == contracts.ActionKindCraft {
				s.bundle.manifest.Actions[i].MaxDurationMillis = tc.max
			}
		}
		setItems(t, s, "ent_000001", stack("block.log", 1))
		c := workCommand(s, "cmd_long00001", craftAction("recipe.plank"))
		var out StepOutput
		requireOutcome(t, s.SubmitAction(c, &out), tc.status, tc.why)
		if len(out.Events) != 1 || (tc.status == contracts.ActionStatusRejected) != (len(s.actions) == 0) {
			t.Fatalf("max %d: drafts %+v, cursors %+v", tc.max, out.Events, s.actions)
		}
	}
}
