package world

import (
	"maps"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

// reasonScenario reaches one reason code and returns the outcome that
// carries it.
type reasonScenario struct {
	name string
	run  func(t *testing.T) contracts.ActionOutcome
}

// reasonExempt lists the codes no plan 4 rule produces, each with why.
var reasonExempt = map[contracts.ActionReasonCode]string{
	// Nothing interrupts an action in plan 4: no need, threat or world event
	// preempts one; only a superseding command ends it early.
	contracts.ActionReasonCodeInterrupted: "nothing interrupts in plan 4",
	// There is no path for an issuer to cancel its own command.
	contracts.ActionReasonCodeCancelledByIssuer: "no path exists for an issuer to cancel",
	// A fault, not a rule: admission refuses a duration beyond its definition,
	// and NewBundle keeps every duration inside it.
	contracts.ActionReasonCodeInternalError: "a fault, not a rule",
}

// editScenario reuses a row of the dig or build refusal table.
func editScenario(kind string, table []editRefusal, name string) reasonScenario {
	return reasonScenario{kind + "/" + name, func(t *testing.T) contracts.ActionOutcome {
		for _, r := range table {
			if r.name == name {
				return refuseEdit(t, r)
			}
		}
		t.Fatalf("no %s refusal named %s", kind, name)
		return contracts.ActionOutcome{}
	}}
}

// submitScenario submits one ent_000001 command to a work world after setup,
// which may also edit the command, and returns its admission outcome.
func submitScenario(name string, action contracts.ActionParams, setup func(t *testing.T, s *State, c *contracts.ActionCommand)) reasonScenario {
	return reasonScenario{name, func(t *testing.T) contracts.ActionOutcome {
		s := workWorld(t)
		c := workCommand(s, "cmd_reason001", action)
		if setup != nil {
			setup(t, s, &c)
		}
		return s.SubmitAction(c, &StepOutput{})
	}}
}

// islandScenario submits a command about a stool that stands beside the
// creature on the island, with another one in its pack.
func islandScenario(name string, action func(stool contracts.EntityID) contracts.ActionParams) reasonScenario {
	return reasonScenario{name, func(t *testing.T) contracts.ActionOutcome {
		s := islandState(t)
		stool := placeAtFree(t, s, "cmd_reasonstool", "furniture.stool")
		giveItem(t, s, pickUpActor, "furniture.stool", 1)
		return s.SubmitAction(workCommand(s, "cmd_reason001", action(stool.ID)), &StepOutput{})
	}}
}

// tasteScenario tries a log to its end.
func tasteScenario(kind string, action contracts.ActionParams) reasonScenario {
	return reasonScenario{kind + "/a_log", func(t *testing.T) contracts.ActionOutcome {
		s := personalWorld(t)
		setItems(t, s, "ent_000001", stack("block.log", 1))
		c := workCommand(s, "cmd_reasontaste", action)
		s.SubmitAction(c, &StepOutput{})
		step := scheduledSteps(t, s, productionTestSystems()...)
		for range 20 {
			step()
		}
		return outcomeOf(t, s, c.CommandID)
	}}
}

// The generic checks, today's move and lifecycle cases, and every kind's
// refusals (TestDigRefusals, TestBuildRefusals, TestClearAndGatherRefusals,
// TestGatherTakesOneUse, TestCraftRefusals and TestPickUpRefusals).
var reasonScenarios = map[contracts.ActionReasonCode]reasonScenario{
	contracts.ActionReasonCodeInvalidParams: submitScenario("wrong world", digAction(9, 2, 7), func(_ *testing.T, _ *State, c *contracts.ActionCommand) {
		c.WorldID = "wld_other"
	}),
	contracts.ActionReasonCodeUnknownCreature: submitScenario("unknown actor", digAction(9, 2, 7), func(_ *testing.T, _ *State, c *contracts.ActionCommand) {
		c.CreatureID = "ent_000099"
	}),
	contracts.ActionReasonCodeUnknownTarget:    submitScenario("clear/clear_unknown", clearAction("scn_000099"), nil),
	contracts.ActionReasonCodeTargetOutOfRange: editScenario("dig", digRefusals, "out_of_reach"),
	contracts.ActionReasonCodePreconditionFailed: submitScenario("asleep actor", digAction(9, 2, 7), func(_ *testing.T, s *State, _ *contracts.ActionCommand) {
		s.Entity("ent_000001").Creature.Asleep = true
	}),
	contracts.ActionReasonCodeNotPermitted: submitScenario("wait is undefined in the work world", contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 100}}, nil),
	contracts.ActionReasonCodeExpired: submitScenario("window passed", digAction(9, 2, 7), func(t *testing.T, s *State, c *contracts.ActionCommand) {
		stepActions(t, s)
		c.ObservedTick, c.ExpiresAtTick = 0, 0
	}),
	contracts.ActionReasonCodeStaleObservation: submitScenario("observed in the future", digAction(9, 2, 7), func(_ *testing.T, s *State, c *contracts.ActionCommand) {
		c.ObservedTick = s.Tick + 1
	}),
	contracts.ActionReasonCodeBusy: submitScenario("a second dig while digging", digAction(10, 2, 7), func(t *testing.T, s *State, _ *contracts.ActionCommand) {
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_reason000", digAction(9, 2, 7)), &StepOutput{}), contracts.ActionStatusAccepted, "")
	}),
	contracts.ActionReasonCodeInsufficientResources: editScenario("build_block", buildRefusals, "missing_item"),
	contracts.ActionReasonCodeInventoryFull:         editScenario("dig", digRefusals, "inventory_full"),
	contracts.ActionReasonCodePlacementBlocked:      editScenario("build_block", buildRefusals, "own_body_above_feet"),
	contracts.ActionReasonCodeOutOfBounds:           editScenario("dig", digRefusals, "outside"),
	// No route reaches the feet cell under the rock.
	contracts.ActionReasonCodePathNotFound: submitScenario("move_to into the rock", moveAction(12.25, 1.5, 12.25), nil),
	contracts.ActionReasonCodeSuperseded: {"a dig superseded by a dig", func(t *testing.T) contracts.ActionOutcome {
		s := workWorld(t)
		first := workCommand(s, "cmd_reason000", digAction(9, 2, 7))
		requireOutcome(t, s.SubmitAction(first, &StepOutput{}), contracts.ActionStatusAccepted, "")
		stepActions(t, s)
		second := workCommand(s, "cmd_reason001", digAction(10, 2, 7))
		second.SupersedesCommandID = &first.CommandID
		requireOutcome(t, s.SubmitAction(second, &StepOutput{}), contracts.ActionStatusAccepted, "")
		return outcomeOf(t, s, first.CommandID)
	}},
	// TestMovementExecutionPreconditionsAndDuration's 150 ms walk.
	contracts.ActionReasonCodeTimeout: {"a walk past its 150 ms", func(t *testing.T) contracts.ActionOutcome {
		s := walkingWorld(t, 150, true)
		c := walkCommand("cmd_deadline", 4, 2.5)
		s.Entity(c.CreatureID).Creature.MaxSpeedMetersPerSecond = 0.5
		requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
		stepActions(t, s)
		stepActions(t, s)
		return outcomeOf(t, s, c.CommandID)
	}},
	contracts.ActionReasonCodeWorldPaused: {"submitted while paused", func(t *testing.T) contracts.ActionOutcome {
		s := workWorld(t)
		return s.SubmitActionWhilePaused(workCommand(s, "cmd_reason001", digAction(9, 2, 7)), &StepOutput{})
	}},
	contracts.ActionReasonCodeNotDiggable:    editScenario("dig", digRefusals, "air"),
	contracts.ActionReasonCodeWouldUnsupport: editScenario("dig", digRefusals, "under_entity"),
	contracts.ActionReasonCodeNotPlaceable:   editScenario("build_block", buildRefusals, "ore"),
	contracts.ActionReasonCodeCellNotEmpty:   editScenario("build_block", buildRefusals, "stone"),
	contracts.ActionReasonCodeNoSupport:      editScenario("build_block", buildRefusals, "floating"),
	contracts.ActionReasonCodeNotClearable: submitScenario("clear/clear_rock", clearAction("scn_000003"), func(t *testing.T, s *State, c *contracts.ActionCommand) {
		// Beside the rock: sight and reach come before its kind.
		placeCreature(t, s, "ent_000001", Cell{22, 3, 24})
	}),
	contracts.ActionReasonCodeAlreadyCleared: submitScenario("clear/clear_twice", clearAction("scn_000001"), func(t *testing.T, s *State, c *contracts.ActionCommand) {
		requireOutcome(t, runAction(t, s, workCommand(s, "cmd_reason000", clearAction("scn_000001"))), contracts.ActionStatusCompleted, "")
		c.ObservedTick, c.ExpiresAtTick = s.Tick, s.Tick+10
	}),
	contracts.ActionReasonCodeNotFood:  tasteScenario("eat", eatItem("block.log")),
	contracts.ActionReasonCodeNotDrink: tasteScenario("drink", contracts.ActionParams{DrinkParams: &contracts.DrinkParams{ItemType: new(contracts.Slug("block.log"))}}),
	contracts.ActionReasonCodeNotASurface: islandScenario("inscribe/a stool", func(stool contracts.EntityID) contracts.ActionParams {
		return inscribe(stool, contracts.Work{Words: new("Hi")})
	}),
	contracts.ActionReasonCodeNotAnInstrument: islandScenario("play/a stool", func(contracts.EntityID) contracts.ActionParams {
		return contracts.ActionParams{PlayParams: &contracts.PlayParams{ItemType: "furniture.stool", Tune: contracts.Tune{EighthMillis: 200, Notes: []contracts.Note{{Pitch: new(int64(60)), Eighths: 2}}}}}
	}),
	contracts.ActionReasonCodeNotARod: islandScenario("fish/a stool", func(contracts.EntityID) contracts.ActionParams {
		return contracts.ActionParams{FishParams: &contracts.FishParams{ItemType: "furniture.stool", Source: contracts.WaterSource{BodyID: "wb_pond"}}}
	}),
	contracts.ActionReasonCodeNotTame: {"handle_animal/calling a sheep", func(t *testing.T) contracts.ActionOutcome {
		s := islandState(t)
		return s.SubmitAction(workCommand(s, "cmd_reason001", handle("ent_000101", contracts.AnimalHandlingCall, "", "")), &StepOutput{})
	}},
	contracts.ActionReasonCodeShy: {"handle_animal/throwing a stick for a strange dog", func(t *testing.T) contracts.ActionOutcome {
		s, m, _ := dogState(t, 9)
		giveItem(t, s, pickUpActor, "material.twig", 1)
		return s.SubmitAction(workCommand(s, "cmd_reason001", handle(m.ID, contracts.AnimalHandlingThrow, "material.twig", "")), &StepOutput{})
	}},
	contracts.ActionReasonCodeNotWanted: {"put_in/wood for the walls of the lighthouse", func(t *testing.T) contracts.ActionOutcome {
		s := islandState(t)
		placeBeside(t, s, s.entities[lighthouse], 2.2)
		giveItem(t, s, pickUpActor, "block.plank", 1)
		return s.SubmitAction(workCommand(s, "cmd_reason001", putIn(lighthouse, "block.plank", 1)), &StepOutput{})
	}},
	contracts.ActionReasonCodeNotAContainer: islandScenario("put_in/a stool", func(stool contracts.EntityID) contracts.ActionParams {
		return putIn(stool, "furniture.stool", 1)
	}),
	contracts.ActionReasonCodeNotEmpty: {"pick_up/a chest with a stone", func(t *testing.T) contracts.ActionOutcome {
		s := islandState(t)
		chest := put(t, s, "furniture.chest")
		giveItem(t, s, pickUpActor, "block.stone", 1)
		act(t, s, "cmd_reason000", putIn(chest, "block.stone", 1))
		return s.SubmitAction(workCommand(s, "cmd_reason001", pickUpAction(chest)), &StepOutput{})
	}},
	contracts.ActionReasonCodeTooSoft: islandScenario("break_ice/a stool", func(contracts.EntityID) contracts.ActionParams {
		return breakIce("furniture.stool", "wb_pond", contracts.BlockPos{})
	}),
	contracts.ActionReasonCodeFrozen: {"drink/closed ice", func(t *testing.T) contracts.ActionOutcome {
		s, at := frozenPond(t)
		return s.SubmitAction(workCommand(s, "cmd_reason001", drinkFrom("wb_pond", at)), &StepOutput{})
	}},
	contracts.ActionReasonCodeNotALetterBox: islandScenario("post_letter/a stool", func(stool contracts.EntityID) contracts.ActionParams {
		return contracts.ActionParams{PostLetterParams: &contracts.PostLetterParams{TargetEntityID: stool, Words: "Hi"}}
	}),
	contracts.ActionReasonCodeNotGatherable: submitScenario("gather/gather_tree", gatherAction("scn_000001"), nil),
	contracts.ActionReasonCodeDepleted: submitScenario("gather/a third gather of a two-use bush", gatherAction("scn_000002"), func(t *testing.T, s *State, c *contracts.ActionCommand) {
		for _, id := range []contracts.CommandID{"cmd_reason00a", "cmd_reason00b"} {
			requireOutcome(t, runAction(t, s, workCommand(s, string(id), gatherAction("scn_000002"))), contracts.ActionStatusCompleted, "")
		}
		c.ObservedTick, c.ExpiresAtTick = s.Tick, s.Tick+10
	}),
	contracts.ActionReasonCodeNotPickable: pickUpScenario("oak"),
	contracts.ActionReasonCodeJobPending:  pickUpScenario("running_kiln"),
	contracts.ActionReasonCodeInUse:       pickUpScenario("resting_creature"),
}

// Every ActionReasonCode is reached by a named scenario, except the three
// exempt codes. A new code without a scenario fails here.
func TestEveryReasonCodeIsReachable(t *testing.T) {
	declared := map[contracts.ActionReasonCode]bool{}
	for _, code := range contracts.ActionReasonCodeValues {
		declared[code] = true
		t.Run(string(code), func(t *testing.T) {
			sc, covered := reasonScenarios[code]
			why, exempt := reasonExempt[code]
			switch {
			case covered && exempt:
				t.Fatalf("%s is exempt (%s) and reached by %q", code, why, sc.name)
			case exempt:
				t.Skipf("exempt: %s", why)
			case !covered:
				t.Fatalf("no scenario reaches %s: add one to reasonScenarios", code)
			}
			o := sc.run(t)
			if o.ReasonCode == nil || *o.ReasonCode != code {
				t.Fatalf("%q ended %+v, want reason %s", sc.name, o, code)
			}
			if _, err := contracts.Encode(o); err != nil {
				t.Fatalf("%q: outcome failed wire validation: %v", sc.name, err)
			}
			t.Logf("%s ← %s (%s)", code, sc.name, o.Status)
		})
	}
	for _, code := range slices.Sorted(maps.Keys(reasonScenarios)) {
		if !declared[code] {
			t.Errorf("a scenario reaches %q, which ActionReasonCode does not declare", code)
		}
	}
	for _, code := range slices.Sorted(maps.Keys(reasonExempt)) {
		if !declared[code] {
			t.Errorf("%q is exempt but ActionReasonCode does not declare it", code)
		}
	}
	if len(reasonExempt) != 3 {
		t.Errorf("%d exempt codes; plan 4 exempts exactly interrupted, cancelled_by_issuer and internal_error", len(reasonExempt))
	}
}
