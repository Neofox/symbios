package world

import (
	"encoding/json/v2"
	"fmt"
	"math"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func walkingWorld(t *testing.T, maxDuration int64, interruptible bool) *State {
	t.Helper()
	m, cat := flatInputs(16)
	m.Blocks.Volume.Origin = contracts.Vec3{X: -0.25, Z: -0.25}
	m.Actions = []contracts.ActionDefinition{{Kind: contracts.ActionKindMoveTo, MaxDurationMillis: contracts.DurationMillis(maxDuration), Interruptible: interruptible}}
	cat.Assets = append(cat.Assets,
		contracts.AssetDefinition{AssetID: "creature.test", Footprint: contracts.GridFootprint{Width: 2, Depth: 2}},
		contracts.AssetDefinition{AssetID: "prop.blocker", Footprint: contracts.GridFootprint{Width: 2, Depth: 2}, BlocksNavigation: true},
	)
	actor := contracts.Entity{ID: "ent_000001", Kind: contracts.EntityKindCreature, AssetID: "creature.test",
		Creature: &contracts.CreatureBody{MaxSpeedMetersPerSecond: 1.4}, Transform: contracts.Transform{Position: contracts.Vec3{X: 0.5, Y: 1, Z: 2.5}}}
	w := bt.World(m.Blocks, func(x, y, z int) uint16 {
		if y == 1 {
			return bt.Dirt
		}
		return bt.Air
	}, nil, nil)
	w.WorldID = m.WorldID
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, []contracts.Entity{actor})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func walkCommand(id string, x, z float64) contracts.ActionCommand {
	c := cmd(id, 0, 2) // expiry bounds admission only
	c.WorldID = "wld_test"
	c.Action = contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &contracts.Vec3{X: x, Y: 1, Z: z}}}
	return c
}

// statuses lists the action status drafts, skipping any other payload.
func statuses(out StepOutput) []contracts.ActionStatus {
	var statuses []contracts.ActionStatus
	for _, draft := range out.Events {
		if change := draft.Payload.ActionStatusChangedEvent; change != nil {
			statuses = append(statuses, change.Status)
		}
	}
	return statuses
}

func requireOutcome(t *testing.T, o contracts.ActionOutcome, status contracts.ActionStatus, why contracts.ActionReasonCode) {
	t.Helper()
	if o.Status != status || (why == "") != (o.ReasonCode == nil) || why != "" && *o.ReasonCode != why {
		t.Fatalf("outcome %s = %+v; want %s %s", o.CommandID, o, status, why)
	}
	if _, err := contracts.Encode(o); err != nil {
		t.Fatalf("outcome failed wire validation: %v", err)
	}
}

func TestMoveLifecycleAndOwnedInputs(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	c := walkCommand("cmd_walk0001", 3.5, 2.5)
	var out StepOutput
	accepted := s.SubmitAction(c, &out)
	requireOutcome(t, accepted, contracts.ActionStatusAccepted, "")
	if !slices.Equal(statuses(out), []contracts.ActionStatus{contracts.ActionStatusAccepted}) {
		t.Fatalf("admission events: %v", statuses(out))
	}
	s.Commands.RecordEvent(c.CommandID, 1)
	if again := s.SubmitActionWhilePaused(c, &out); !again.Replayed || len(out.Events) != 1 || !slices.Equal(again.EventSeqs, []contracts.EventSeq{1}) {
		t.Fatal("paused replay repeated admission or lost event seq")
	}
	c.Action.MoveToParams.Position.X = 0.6
	start := stepActions(t, s)
	if !slices.Equal(statuses(start), []contracts.ActionStatus{contracts.ActionStatusRunning}) {
		t.Fatalf("start events: %v", statuses(start))
	}
	o, _ := s.Commands.Outcome(c.CommandID)
	requireOutcome(t, o, contracts.ActionStatusRunning, "")
	actor := s.Entity(c.CreatureID)
	if o.Phase == nil || *o.Phase != contracts.ActionPhaseApproach || o.StartedTick == nil || *o.StartedTick != 1 ||
		actor.Activity == nil || actor.Activity.Progress != o.Progress || o.Progress <= 0 ||
		math.Abs(actor.Transform.Position.X-0.62) > 1e-12 || actor.Transform.Yaw != math.Pi/2 || actor.Transform.Position.Y != 1 {
		t.Fatalf("first step: %+v, %+v", o, actor)
	}
	o.EventSeqs[0] = 999
	*o.Phase = contracts.ActionPhaseFinish
	*o.StartedTick = -1
	projection := s.Entities()[0]
	projection.Creature.Asleep = true
	projection.Activity.TargetPosition.X = -100
	if again := s.SubmitAction(c, &out); !again.Replayed || *again.Phase != contracts.ActionPhaseApproach ||
		*again.StartedTick != 1 || again.EventSeqs[0] != 1 || len(out.Events) != 1 {
		t.Fatalf("caller modified live outcome: %+v", again)
	}
	var terminal StepOutput
	for range 40 {
		step := stepActions(t, s)
		if len(step.Events) > 0 {
			terminal = step
			break
		}
	}
	if !slices.Equal(statuses(terminal), []contracts.ActionStatus{contracts.ActionStatusCompleted}) || actor.Activity != nil ||
		actor.Transform.Position != (contracts.Vec3{X: 3.5, Y: 1, Z: 2.5}) {
		t.Fatalf("completion pose/events: %+v %v", actor, statuses(terminal))
	}
	requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusCompleted, "")
	if len(out.Events) != 1 || len(stepActions(t, s).Events) != 0 {
		t.Fatal("terminal replay or extra tick repeated a transition")
	}
	for _, e := range []EventDraft{out.Events[0], start.Events[0], terminal.Events[0]} {
		if *e.ActorID != c.CreatureID || e.Payload.ActionStatusChangedEvent.CommandID != c.CommandID ||
			e.CorrelationID == nil || string(*e.CorrelationID) != string(c.CommandID) {
			t.Fatalf("event lost its actor/command identity: %+v", e)
		}
	}
}

func TestMoveAdmissionFailuresAndAtomicSupersession(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	for _, tc := range []struct {
		id   string
		edit func(*contracts.ActionCommand)
		why  contracts.ActionReasonCode
	}{
		{"cmd_missing1", func(c *contracts.ActionCommand) { c.CreatureID = "ent_gone" }, contracts.ActionReasonCodeUnknownCreature},
		{"cmd_wrongact", func(c *contracts.ActionCommand) {
			c.Action = contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 1000}}
		}, contracts.ActionReasonCodeNotPermitted},
		{"cmd_target00", func(c *contracts.ActionCommand) {
			c.Action.MoveToParams = &contracts.MoveToParams{TargetEntityID: ptr(contracts.EntityID("ent_gone"))}
		}, contracts.ActionReasonCodeUnknownTarget},
		{"cmd_outside0", func(c *contracts.ActionCommand) { c.Action.MoveToParams.Position.X = -1 }, contracts.ActionReasonCodeOutOfBounds},
		{"cmd_refbad00", func(c *contracts.ActionCommand) { c.SupersedesCommandID = ptr(contracts.CommandID("cmd_none0000")) }, contracts.ActionReasonCodePreconditionFailed},
	} {
		var out StepOutput
		c := walkCommand(tc.id, 2, 2)
		tc.edit(&c)
		requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusRejected, tc.why)
		requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusRejected, tc.why)
		if len(out.Events) != 1 {
			t.Fatal("duplicate rejection draft")
		}
	}
	var out StepOutput
	first := walkCommand("cmd_first000", 2, 2)
	requireOutcome(t, s.SubmitAction(first, &out), contracts.ActionStatusAccepted, "")
	stepActions(t, s)
	second := walkCommand("cmd_busy0000", 3, 3)
	requireOutcome(t, s.SubmitAction(second, &out), contracts.ActionStatusRejected, contracts.ActionReasonCodeBusy)
	second.SupersedesCommandID = &first.CommandID
	second.CommandID = "cmd_badplan0"
	second.Action.MoveToParams.Position.X = -1
	requireOutcome(t, s.SubmitAction(second, &out), contracts.ActionStatusRejected, contracts.ActionReasonCodeOutOfBounds)
	o, _ := s.Commands.Outcome(first.CommandID)
	requireOutcome(t, o, contracts.ActionStatusRunning, "")
	second.Action.MoveToParams.Position.X = 3
	second.CommandID = "cmd_pause000"
	requireOutcome(t, s.SubmitActionWhilePaused(second, &out), contracts.ActionStatusRejected, contracts.ActionReasonCodeWorldPaused)
	second.CommandID = "cmd_replace0"
	out = StepOutput{}
	requireOutcome(t, s.SubmitAction(second, &out), contracts.ActionStatusAccepted, "")
	if !slices.Equal(statuses(out), []contracts.ActionStatus{contracts.ActionStatusCancelled, contracts.ActionStatusAccepted}) ||
		s.Entity(first.CreatureID).Activity != nil || len(s.actions) != 1 || s.actions[0].CommandID != second.CommandID {
		t.Fatalf("replacement was not atomic: %v, %v", statuses(out), s.actions)
	}
	o, _ = s.Commands.Outcome(first.CommandID)
	requireOutcome(t, o, contracts.ActionStatusCancelled, contracts.ActionReasonCodeSuperseded)

	s = walkingWorld(t, 10000, false)
	s.SubmitAction(first, &out)
	requireOutcome(t, s.SubmitAction(second, &out), contracts.ActionStatusRejected, contracts.ActionReasonCodeBusy)
}

func TestMovementExecutionPreconditionsAndDuration(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*State, contracts.EntityID)
		why    contracts.ActionReasonCode
	}{
		{"removed actor", func(s *State, id contracts.EntityID) { s.Remove(id) }, contracts.ActionReasonCodeUnknownCreature},
		{"asleep", func(s *State, id contracts.EntityID) { s.Entity(id).Creature.Asleep = true }, contracts.ActionReasonCodePreconditionFailed},
		{"immobile", func(s *State, id contracts.EntityID) { s.Entity(id).Creature.MaxSpeedMetersPerSecond = 0 }, contracts.ActionReasonCodePreconditionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := walkingWorld(t, 10000, true)
			c := walkCommand("cmd_precheck", 4, 2)
			var out StepOutput
			s.SubmitAction(c, &out)
			tc.mutate(s, c.CreatureID)
			if got := statuses(stepActions(t, s)); !slices.Equal(got, []contracts.ActionStatus{contracts.ActionStatusFailed}) {
				t.Fatalf("execution precondition: %v", got)
			}
			o, _ := s.Commands.Outcome(c.CommandID)
			requireOutcome(t, o, contracts.ActionStatusFailed, tc.why)
		})
	}
	s := walkingWorld(t, 150, true)
	c := walkCommand("cmd_deadline", 4, 2.5)
	var out StepOutput
	actor := s.Entity(c.CreatureID)
	actor.Creature.MaxSpeedMetersPerSecond = 0.5
	s.SubmitAction(c, &out)
	doneAt := s.actions[0].DoneAt // a move's DoneAt is its timeout tick
	stepActions(t, s)
	stepActions(t, s)
	o, _ := s.Commands.Outcome(c.CommandID)
	requireOutcome(t, o, contracts.ActionStatusFailed, contracts.ActionReasonCodeTimeout)
	if math.Abs(actor.Transform.Position.X-0.575) > 1e-12 || *o.EndedTick != 2 || doneAt != 2 || actor.Activity != nil {
		t.Fatalf("fractional-tick timeout and body speed cap: %+v, %+v", o, actor)
	}
}

func TestMovementReplansAroundNewObstacle(t *testing.T) {
	s := walkingWorld(t, 20000, true)
	c := walkCommand("cmd_obstacle", 4.5, 2.5)
	var out StepOutput
	s.SubmitAction(c, &out)
	stepActions(t, s)
	prop := contracts.Entity{ID: "ent_block", Kind: contracts.EntityKindProp, AssetID: "prop.blocker",
		Transform: contracts.Transform{Position: contracts.Vec3{X: 1.5, Y: 1, Z: 2.5}}}
	if err := s.Insert(prop); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		before := s.Entity(c.CreatureID).Transform.Position
		stepActions(t, s)
		after := s.Entity(c.CreatureID).Transform.Position
		cell, _ := blockNav(t, s).CellAt(after)
		box, _ := s.bundle.entityBox(prop)
		if cell.X >= box.min.X && cell.X <= box.max.X && cell.Z >= box.min.Z && cell.Z <= box.max.Z || math.Hypot(after.X-before.X, after.Z-before.Z) > 0.120000001 {
			t.Fatalf("crossed obstacle or exceeded per-tick speed: %v -> %v", before, after)
		}
		if len(s.actions) == 0 {
			break
		}
	}
	o, _ := s.Commands.Outcome(c.CommandID)
	requireOutcome(t, o, contracts.ActionStatusCompleted, "")
}

func TestMovementCheckpointBetweenCellCentres(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	c := walkCommand("cmd_restore0", 4.4, 3.1)
	var out StepOutput
	s.SubmitAction(c, &out)
	fullRun := walkingWorld(t, 10000, true)
	var repeat StepOutput
	fullRun.SubmitAction(c, &repeat)
	if eventsJSON(t, out.Events) != eventsJSON(t, repeat.Events) {
		t.Fatal("identical admission did not produce identical drafts")
	}
	step, uninterrupted := scheduledSteps(t, s, ActionSystem{}), scheduledSteps(t, fullRun, ActionSystem{})
	for i := range 55 {
		// Pick up the same accepted move and several running cursors mid-segment.
		if i == 0 || i == 1 || i == 7 || i == 17 {
			raw, err := s.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			priorHash := hash(t, s)
			s, err = RestoreCheckpoint(raw, s.bundle)
			if err != nil || hash(t, s) != priorHash {
				t.Fatalf("restore at tick %d: %v", i, err)
			}
			step = scheduledSteps(t, s, ActionSystem{})
		}
		a, b := step(), uninterrupted()
		if eventsJSON(t, a.Events) != eventsJSON(t, b.Events) || hash(t, s) != hash(t, fullRun) ||
			s.Entity(c.CreatureID).Transform != fullRun.Entity(c.CreatureID).Transform {
			t.Fatalf("movement diverged at tick %d", s.Tick)
		}
	}
	o, _ := s.Commands.Outcome(c.CommandID)
	requireOutcome(t, o, contracts.ActionStatusCompleted, "")
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	var cp checkpoint
	if err := json.Unmarshal(raw, &cp); err != nil || cp.Version != CheckpointVersion {
		t.Fatalf("terrain checkpoint without an active move: version %d, %v", cp.Version, err)
	}
}

func TestMovementRejectsDamagedCursor(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	c := walkCommand("cmd_corrupt0", 2.5, 2.5)
	var out StepOutput
	s.SubmitAction(c, &out)
	stepActions(t, s)
	raw, _ := s.MarshalCheckpoint()
	for _, mutate := range []func(*checkpoint){
		func(cp *checkpoint) { cp.Actions[0].CommandID = "cmd_other000" },
		func(cp *checkpoint) { cp.Actions[0].Move.Waypoints = nil },
		func(cp *checkpoint) { cp.Actions = append(cp.Actions, cp.Actions[0]) },
		func(cp *checkpoint) { cp.Commands[0].Outcome.StartedTick = nil },
		func(cp *checkpoint) { cp.Version = 4 },
	} {
		var cp checkpoint
		if err := json.Unmarshal(raw, &cp); err != nil {
			t.Fatal(err)
		}
		mutate(&cp)
		corrupt, err := json.Marshal(cp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(corrupt, s.bundle); err == nil {
			t.Fatal("restored malformed move")
		}
	}
}

func TestMovePursuesMovingCreatureWithoutRecentering(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	leader := s.Entity("ent_000001")
	follower := *leader
	follower.ID = "ent_000002"
	leader.Transform.Position.X = 3.0
	if err := s.Insert(follower); err != nil {
		t.Fatal(err)
	}
	chase := walkCommand("cmd_follow00", 0, 0)
	chase.CreatureID = follower.ID
	chase.Action.MoveToParams = &contracts.MoveToParams{TargetEntityID: &leader.ID} // 1m default
	away := walkCommand("cmd_leader00", 6.2, 2.5)
	var out StepOutput
	s.SubmitAction(chase, &out) // Submit the higher actor ID first.
	s.SubmitAction(away, &out)
	for tick := range 12 {
		before := s.Entity(follower.ID).Transform.Position.X
		step := stepActions(t, s)
		if tick == 0 && (len(step.Events) != 2 || *step.Events[0].ActorID != leader.ID || *step.Events[1].ActorID != follower.ID) {
			t.Fatalf("moves stepped outside actor-ID order: %+v", step)
		}
		if after := s.Entity(follower.ID).Transform.Position.X; after <= before {
			t.Fatalf("tick %d: pursuit backed up from %g to %g as target moved", tick, before, after)
		}
	}
	if s.Entity(follower.ID).Transform.Position.X <= follower.Transform.Position.X+1 || leader.Activity == nil {
		t.Fatal("follower failed to advance more than a cell while leader was still walking")
	}
	for range 50 {
		stepActions(t, s)
		if len(s.actions) == 0 {
			break
		}
	}
	final := s.Entity(follower.ID).Transform.Position
	target, _, _ := s.walkTarget(chase.Action.MoveToParams)
	if target.distance(final) > 1 {
		t.Fatalf("completed at old target: follower %v, leader %v", final, leader.Transform.Position)
	}
	o, _ := s.Commands.Outcome(chase.CommandID)
	requireOutcome(t, o, contracts.ActionStatusCompleted, "")
}

func TestMovementTargetChangesAtExecution(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*State)
		why  contracts.ActionReasonCode
	}{
		{"target removed", func(s *State) { s.Remove("ent_target") }, contracts.ActionReasonCodeUnknownTarget},
		{"target leaves grid", func(s *State) { s.Entity("ent_target").Transform.Position.X = 1000 }, contracts.ActionReasonCodeOutOfBounds},
		{"target footprint surrounded by obstacles", func(s *State) {
			e := s.Entity("ent_target")
			e.AssetID = "prop.blocker"
			box, _ := s.bundle.entityBox(*e)
			for x := box.min.X - 1; x <= box.max.X+1; x++ {
				for z := box.min.Z - 1; z <= box.max.Z+1; z++ {
					writeCell(s, Cell{x, 4, z}, bt.Stone)
				}
			}
		}, contracts.ActionReasonCodePathNotFound},
		{"target moves to unreachable layer", func(s *State) { s.Entity("ent_target").Transform.Position.Y = 4.5 }, contracts.ActionReasonCodePathNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := walkingWorld(t, 10000, true)
			target := contracts.Entity{ID: "ent_target", Kind: contracts.EntityKindProp, AssetID: "creature.test",
				Transform: contracts.Transform{Position: contracts.Vec3{X: 2.5, Y: 1, Z: 2.5}}}
			if err := s.Insert(target); err != nil {
				t.Fatal(err)
			}
			c := walkCommand("cmd_approach", 0, 0)
			c.Action.MoveToParams = &contracts.MoveToParams{TargetEntityID: &target.ID, ArriveWithinMeters: ptr(0.0)}
			var out StepOutput
			requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusAccepted, "")
			stepActions(t, s)
			tc.edit(s)
			var events []contracts.ActionStatus
			for range 30 {
				events = append(events, statuses(stepActions(t, s))...)
				if len(events) > 0 {
					break
				}
			}
			o, _ := s.Commands.Outcome(c.CommandID)
			requireOutcome(t, o, contracts.ActionStatusFailed, tc.why)
			if !slices.Equal(events, []contracts.ActionStatus{contracts.ActionStatusFailed}) || s.Entity(c.CreatureID).Activity != nil {
				t.Fatalf("execution failure transitions: %v", events)
			}
		})
	}
}

func TestMoveReplacementsContinueFromCurrentPose(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	var prev contracts.CommandID
	var out StepOutput
	for i := range 20 {
		c := walkCommand(fmt.Sprintf("cmd_forward%02d", i), 4.3+float64(i%2)/10, 2.5)
		c.ObservedTick, c.ExpiresAtTick = s.Tick, s.Tick+1
		if prev != "" {
			c.SupersedesCommandID = &prev
		}
		requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusAccepted, "")
		prev = c.CommandID
		if i == 3 {
			// Supersede a still-accepted replacement, then checkpoint before
			// its first movement system tick. No new command has travelled yet.
			c.CommandID, c.SupersedesCommandID = "cmd_chained0", &prev
			requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusAccepted, "")
			prev = c.CommandID
			raw, err := s.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			s, err = RestoreCheckpoint(raw, s.bundle)
			if err != nil {
				t.Fatal(err)
			}
		}
		stepActions(t, s)
		p := s.Entity(c.CreatureID).Transform.Position
		want := 0.5 + float64(i+1)*0.12
		if math.Abs(p.X-want) > 1e-12 || p.Z != 2.5 {
			t.Fatalf("replacement tick %d: pose %v, want x=%g", i, p, want)
		}
	}
}

func TestMoveReplacementRevalidatesDirectionAndOccupancy(t *testing.T) {
	for _, change := range []string{"reversed at submission", "target reversed after submission", "edge blocked after submission"} {
		t.Run(change, func(t *testing.T) {
			s := walkingWorld(t, 10000, true)
			first := walkCommand("cmd_outbound", 4.5, 2.5)
			actor := s.Entity(first.CreatureID)
			var out StepOutput
			s.SubmitAction(first, &out)
			stepActions(t, s)
			before := actor.Transform.Position // x=0.62, heading east toward cell (1,2)
			target := contracts.Entity{ID: "ent_target", Kind: contracts.EntityKindProp, AssetID: "creature.test",
				Transform: contracts.Transform{Position: contracts.Vec3{X: 4.5, Y: 1, Z: 2.5}}}
			if change == "reversed at submission" {
				target.Transform.Position.X = -0.2
			}
			if err := s.Insert(target); err != nil {
				t.Fatal(err)
			}
			second := walkCommand("cmd_retarget", 0, 0)
			second.Action.MoveToParams = &contracts.MoveToParams{TargetEntityID: &target.ID, ArriveWithinMeters: ptr(0.0)}
			second.SupersedesCommandID = &first.CommandID
			requireOutcome(t, s.SubmitAction(second, &out), contracts.ActionStatusAccepted, "")
			if change == "target reversed after submission" {
				s.Entity(target.ID).Transform.Position.X = -0.2
			}
			if change == "edge blocked after submission" {
				if err := s.Insert(contracts.Entity{ID: "ent_block", Kind: contracts.EntityKindProp, AssetID: "prop.blocker",
					Transform: contracts.Transform{Position: contracts.Vec3{X: 1.5, Y: 1, Z: 2.5}}}); err != nil {
					t.Fatal(err)
				}
			}
			stepActions(t, s)
			p := actor.Transform.Position
			if change == "edge blocked after submission" {
				if p.Z >= before.Z {
					t.Fatalf("should already have turned onto clear north detour: %v -> %v", before, p)
				}
			} else if math.Abs(p.X-(before.X-0.12)) > 1e-12 || p.Z != before.Z {
				t.Fatalf("should have immediately reversed: %v -> %v", before, p)
			}
			for range 100 {
				if len(s.actions) == 0 {
					break
				}
				stepActions(t, s)
			}
			o, _ := s.Commands.Outcome(second.CommandID)
			requireOutcome(t, o, contracts.ActionStatusCompleted, "")
			goal, _, _ := s.walkTarget(second.Action.MoveToParams)
			if goal.distance(actor.Transform.Position) > 0 {
				t.Fatalf("replacement arrived at %v, target %v", actor.Transform.Position, s.Entity(target.ID).Transform.Position)
			}
		})
	}
}

func TestRestoreRequiresCursorForEveryActiveMove(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	secondActor := *s.Entity("ent_000001")
	secondActor.ID = "ent_000002"
	if err := s.Insert(secondActor); err != nil {
		t.Fatal(err)
	}
	var out StepOutput
	first, second := walkCommand("cmd_cursor01", 4, 1), walkCommand("cmd_cursor02", 3, 3)
	second.CreatureID = secondActor.ID
	s.SubmitAction(first, &out)
	stepActions(t, s)
	s.SubmitAction(second, &out) // one running cursor, one accepted cursor
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil || hash(t, resumed) != hash(t, s) {
		t.Fatalf("valid two-actor checkpoint: %v", err)
	}
	for _, keep := range []int{0, 1} {
		var cp checkpoint
		if err := json.Unmarshal(raw, &cp); err != nil {
			t.Fatal(err)
		}
		cp.Actions = cp.Actions[keep : keep+1]
		corrupt, err := json.Marshal(cp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(corrupt, s.bundle); err == nil {
			t.Fatalf("missing %s move cursor accepted", cp.Commands[1-keep].Outcome.Status)
		}
	}
}
