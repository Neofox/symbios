package world

import (
	"encoding/json/v2"
	"fmt"
	"math"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

func walkingWorld(t *testing.T, maxDuration int64, interruptible bool) *State {
	t.Helper()
	m, d, cat := flatInputs()
	m.Actions = []contracts.ActionDefinition{{Kind: contracts.ActionKindMoveTo, MaxDurationMillis: contracts.DurationMillis(maxDuration), Interruptible: interruptible}}
	cat.Assets = append(cat.Assets,
		contracts.AssetDefinition{AssetID: "creature.test", Footprint: contracts.GridFootprint{Width: 1, Depth: 1}},
		contracts.AssetDefinition{AssetID: "prop.blocker", Footprint: contracts.GridFootprint{Width: 1, Depth: 1}, BlocksNavigation: true},
	)
	actor := contracts.Entity{ID: "ent_000001", Kind: contracts.EntityKindCreature, AssetID: "creature.test",
		Creature: &contracts.CreatureBody{MaxSpeedMetersPerSecond: 1.4}, Transform: contracts.Transform{Position: contracts.Vec3{X: 0.5, Y: 1, Z: 2.5}}}
	s, _ := buildNavigation(t, m, d, cat, []contracts.Entity{actor})
	return s
}

func walkCommand(id string, x, z float64) contracts.ActionCommand {
	c := cmd(id, 0, 2) // expiry bounds admission only
	c.WorldID = "wld_test"
	c.Action = contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &contracts.Vec3{X: x, Y: 42, Z: z}}}
	return c
}

func stepWalk(s *State) StepOutput { return s.Step([]System{MovementSystem{}}) }

func statuses(out StepOutput) []contracts.ActionStatus {
	var statuses []contracts.ActionStatus
	for _, draft := range out.Events {
		statuses = append(statuses, draft.Payload.ActionStatusChangedEvent.Status)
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
	start := stepWalk(s)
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
		step := stepWalk(s)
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
	if len(out.Events) != 1 || len(stepWalk(s).Events) != 0 {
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
	stepWalk(s)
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
		s.Entity(first.CreatureID).Activity != nil || len(s.moves) != 1 || s.moves[0].CommandID != second.CommandID {
		t.Fatalf("replacement was not atomic: %v, %v", statuses(out), s.moves)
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
			if got := statuses(stepWalk(s)); !slices.Equal(got, []contracts.ActionStatus{contracts.ActionStatusFailed}) {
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
	stepWalk(s)
	stepWalk(s)
	o, _ := s.Commands.Outcome(c.CommandID)
	requireOutcome(t, o, contracts.ActionStatusFailed, contracts.ActionReasonCodeTimeout)
	if math.Abs(actor.Transform.Position.X-0.575) > 1e-12 || *o.EndedTick != 2 || actor.Activity != nil {
		t.Fatalf("fractional-tick timeout and body speed cap: %+v, %+v", o, actor)
	}
}

func TestMovementReplansAroundNewObstacle(t *testing.T) {
	s := walkingWorld(t, 20000, true)
	c := walkCommand("cmd_obstacle", 4.5, 2.5)
	var out StepOutput
	s.SubmitAction(c, &out)
	stepWalk(s)
	prop := contracts.Entity{ID: "ent_block", Kind: contracts.EntityKindProp, AssetID: "prop.blocker",
		Transform: contracts.Transform{Position: contracts.Vec3{X: 1.5, Y: 1, Z: 2.5}}}
	if err := s.Insert(prop); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		before := s.Entity(c.CreatureID).Transform.Position
		stepWalk(s)
		after := s.Entity(c.CreatureID).Transform.Position
		cell, _ := s.terrain.CellAt(after.X, after.Z)
		if cell == grid(1, 2) || math.Hypot(after.X-before.X, after.Z-before.Z) > 0.120000001 {
			t.Fatalf("crossed obstacle or exceeded per-tick speed: %v -> %v", before, after)
		}
		if len(s.moves) == 0 {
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
	for i := range 55 {
		// Pick up the same accepted move and several running cursors mid-segment.
		if i == 0 || i == 1 || i == 7 || i == 17 {
			raw, err := s.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			priorHash := hash(t, s)
			s, err = RestoreCheckpointWithTerrain(raw, s.terrain)
			if err != nil || hash(t, s) != priorHash {
				t.Fatalf("restore at tick %d: %v", i, err)
			}
		}
		a, b := stepWalk(s), stepWalk(fullRun)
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
	if err := json.Unmarshal(raw, &cp); err != nil || cp.Version != terrainCheckpointVersion {
		t.Fatalf("terrain checkpoint without an active move: version %d, %v", cp.Version, err)
	}
}

func TestMovementRejectsDamagedCursor(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	c := walkCommand("cmd_corrupt0", 2.5, 2.5)
	var out StepOutput
	s.SubmitAction(c, &out)
	stepWalk(s)
	raw, _ := s.MarshalCheckpoint()
	for _, mutate := range []func(*checkpoint){
		func(cp *checkpoint) { cp.Moves[0].CommandID = "cmd_other000" },
		func(cp *checkpoint) { cp.Moves[0].Waypoints = nil },
		func(cp *checkpoint) { cp.Moves = append(cp.Moves, cp.Moves[0]) },
		func(cp *checkpoint) { cp.Commands[0].Outcome.StartedTick = nil },
		func(cp *checkpoint) { cp.Version = terrainCheckpointVersion },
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
		if _, err := RestoreCheckpointWithTerrain(corrupt, s.terrain); err == nil {
			t.Fatal("restored malformed move")
		}
	}
}

func TestMovePursuesMovingCreatureWithoutRecentering(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	leader := s.Entity("ent_000001")
	follower := *leader
	follower.ID = "ent_000002"
	leader.Transform.Position.X = 2.2
	if err := s.Insert(follower); err != nil {
		t.Fatal(err)
	}
	chase := walkCommand("cmd_follow00", 0, 0)
	chase.CreatureID = follower.ID
	chase.Action.MoveToParams = &contracts.MoveToParams{TargetEntityID: &leader.ID} // 1m default
	away := walkCommand("cmd_leader00", 4.8, 2.5)
	var out StepOutput
	s.SubmitAction(chase, &out) // Submit the higher actor ID first.
	s.SubmitAction(away, &out)
	for tick := range 12 {
		before := s.Entity(follower.ID).Transform.Position.X
		step := stepWalk(s)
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
		stepWalk(s)
		if len(s.moves) == 0 {
			break
		}
	}
	final := s.Entity(follower.ID).Transform.Position
	if math.Hypot(final.X-leader.Transform.Position.X, final.Z-leader.Transform.Position.Z) > 1 {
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
		{"target cell occupied", func(s *State) { s.Entity("ent_target").AssetID = "prop.blocker" }, contracts.ActionReasonCodePathNotFound},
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
			stepWalk(s)
			tc.edit(s)
			var events []contracts.ActionStatus
			for range 30 {
				events = append(events, statuses(stepWalk(s))...)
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
			s, err = RestoreCheckpointWithTerrain(raw, s.terrain)
			if err != nil {
				t.Fatal(err)
			}
		}
		stepWalk(s)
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
			stepWalk(s)
			before := actor.Transform.Position // x=0.62, heading east toward cell (1,2)
			target := contracts.Entity{ID: "ent_target", Kind: contracts.EntityKindProp, AssetID: "creature.test",
				Transform: contracts.Transform{Position: contracts.Vec3{X: 4.5, Y: 1, Z: 2.5}}}
			if change == "reversed at submission" {
				target.Transform.Position.X = 0.1
			}
			if err := s.Insert(target); err != nil {
				t.Fatal(err)
			}
			second := walkCommand("cmd_retarget", 0, 0)
			second.Action.MoveToParams = &contracts.MoveToParams{TargetEntityID: &target.ID, ArriveWithinMeters: ptr(0.0)}
			second.SupersedesCommandID = &first.CommandID
			requireOutcome(t, s.SubmitAction(second, &out), contracts.ActionStatusAccepted, "")
			if change == "target reversed after submission" {
				s.Entity(target.ID).Transform.Position.X = 0.1
			}
			if change == "edge blocked after submission" {
				if err := s.Insert(contracts.Entity{ID: "ent_block", Kind: contracts.EntityKindProp, AssetID: "prop.blocker",
					Transform: contracts.Transform{Position: contracts.Vec3{X: 1.5, Y: 1, Z: 2.5}}}); err != nil {
					t.Fatal(err)
				}
			}
			stepWalk(s)
			p := actor.Transform.Position
			if change == "edge blocked after submission" {
				if p.Z >= before.Z {
					t.Fatalf("should already have turned onto clear north detour: %v -> %v", before, p)
				}
			} else if math.Abs(p.X-(before.X-0.12)) > 1e-12 || p.Z != before.Z {
				t.Fatalf("should have immediately reversed: %v -> %v", before, p)
			}
			for range 100 {
				if len(s.moves) == 0 {
					break
				}
				stepWalk(s)
			}
			o, _ := s.Commands.Outcome(second.CommandID)
			requireOutcome(t, o, contracts.ActionStatusCompleted, "")
			if actor.Transform.Position != s.Entity(target.ID).Transform.Position {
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
	stepWalk(s)
	s.SubmitAction(second, &out) // one running cursor, one accepted cursor
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := RestoreCheckpointWithTerrain(raw, s.terrain)
	if err != nil || hash(t, resumed) != hash(t, s) {
		t.Fatalf("valid two-actor checkpoint: %v", err)
	}
	for _, keep := range []int{0, 1} {
		var cp checkpoint
		if err := json.Unmarshal(raw, &cp); err != nil {
			t.Fatal(err)
		}
		cp.Moves = cp.Moves[keep : keep+1]
		corrupt, err := json.Marshal(cp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpointWithTerrain(corrupt, s.terrain); err == nil {
			t.Fatalf("missing %s move cursor accepted", cp.Commands[1-keep].Outcome.Status)
		}
	}
}

func TestHistoricalCheckpointsAllowCommandsWithoutMovementCursors(t *testing.T) {
	installed := walkingWorld(t, 10000, true)
	legacy, err := NewState(installed.terrain.manifest, installed.Entities())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*State{legacy, installed} {
		// Formats 1 and 2 predate the movement executor. Historical callers
		// could record a nonterminal command through the low-level book.
		c := walkCommand("cmd_historic", 3, 3)
		s.Commands.Submit(c, s.WorldID, s.Tick, nil)
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		var resumed *State
		if s.terrain == nil {
			resumed, err = RestoreCheckpoint(raw)
		} else {
			resumed, err = RestoreCheckpointWithTerrain(raw, s.terrain)
		}
		if err != nil || hash(t, resumed) != hash(t, s) {
			t.Fatalf("historical checkpoint lost command state: %v", err)
		}
	}
}

func savedMovementCheckpoint(t testing.TB, s *State) ([]byte, checkpoint) {
	t.Helper()
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	var cp checkpoint
	if err = json.Unmarshal(raw, &cp); err != nil {
		t.Fatal(err)
	}
	return raw, cp
}

func TestLegacyBookMovesSurviveNewMovementEpisodes(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	accepted := walkCommand("cmd_historic1", 3, 3)
	running := walkCommand("cmd_historic2", 4, 3)
	s.Commands.Submit(accepted, s.WorldID, s.Tick, nil)
	s.Commands.Submit(running, s.WorldID, s.Tick, nil)
	if _, err := s.Commands.Transition(running.CommandID, contracts.ActionStatusRunning, s.Tick, nil, 0.3); err != nil {
		t.Fatal(err)
	}
	s.Commands.RecordEvent(running.CommandID, 9)
	historicalIDs := []contracts.CommandID{accepted.CommandID, running.CommandID}
	restore := func(wantVersion int, wantBookOnly []contracts.CommandID) {
		t.Helper()
		raw, cp := savedMovementCheckpoint(t, s)
		if cp.Version != wantVersion || !slices.Equal(cp.BookOnlyMoveIDs, wantBookOnly) {
			t.Fatalf("version %d book-only %v, want version %d book-only %v", cp.Version, cp.BookOnlyMoveIDs, wantVersion, wantBookOnly)
		}
		before := hash(t, s)
		var err error
		s, err = RestoreCheckpointWithTerrain(raw, s.terrain)
		if err != nil || hash(t, s) != before {
			t.Fatalf("restore version %d: %v", wantVersion, err)
		}
	}
	restore(terrainCheckpointVersion, nil)
	var events StepOutput
	live := walkCommand("cmd_newmove1", 0.8, 2.5)
	requireOutcome(t, s.SubmitAction(live, &events), contracts.ActionStatusAccepted, "")
	restore(mixedMovementCheckpointVersion, historicalIDs)
	stepWalk(s)
	restore(mixedMovementCheckpointVersion, historicalIDs)
	var replay StepOutput
	a, b := s.SubmitAction(accepted, &replay), s.SubmitAction(running, &replay)
	requireOutcome(t, a, contracts.ActionStatusAccepted, "")
	requireOutcome(t, b, contracts.ActionStatusRunning, "")
	if !a.Replayed || !b.Replayed || b.Progress != 0.3 || !slices.Equal(b.EventSeqs, []contracts.EventSeq{9}) || len(replay.Events) != 0 {
		t.Fatalf("historical commands lost their dedupe history: %+v, %+v", a, b)
	}
	for range 2 {
		stepWalk(s)
	}
	o, _ := s.Commands.Outcome(live.CommandID)
	requireOutcome(t, o, contracts.ActionStatusCompleted, "")
	restore(terrainCheckpointVersion, nil)
	live = walkCommand("cmd_newmove2", 4, 3)
	live.ObservedTick, live.ExpiresAtTick = s.Tick, s.Tick+1
	requireOutcome(t, s.SubmitAction(live, &events), contracts.ActionStatusAccepted, "")
	restore(mixedMovementCheckpointVersion, historicalIDs)
	for i, id := range historicalIDs {
		if _, err := s.Commands.Transition(id, contracts.ActionStatusCancelled, s.Tick, ptr(contracts.ActionReasonCodeCancelledByIssuer), 0); err != nil {
			t.Fatal(err)
		}
		s.Commands.Prune(s.Tick + DefaultCommandRetentionTicks + 1)
		if i == 0 {
			restore(mixedMovementCheckpointVersion, historicalIDs[1:])
		} else {
			restore(movementCheckpointVersion, nil)
		}
	}
}

func TestMixedMovementCheckpointRejectsInvalidBookOnlyIDs(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	other := *s.Entity("ent_000001")
	other.ID = "ent_000002"
	if err := s.Insert(other); err != nil {
		t.Fatal(err)
	}
	old := walkCommand("cmd_bookonly", 2, 3)
	s.Commands.Submit(old, s.WorldID, s.Tick, nil)
	a, b := walkCommand("cmd_actual01", 3, 3), walkCommand("cmd_actual02", 3, 4)
	b.CreatureID = other.ID
	var events StepOutput
	s.SubmitAction(a, &events)
	s.SubmitAction(b, &events)
	stepWalk(s)
	_, cp := savedMovementCheckpoint(t, s)
	if cp.Version != mixedMovementCheckpointVersion || len(cp.Moves) != 2 {
		t.Fatal("expected a mixed checkpoint with two executing moves")
	}
	for _, tc := range []struct {
		name string
		edit func(*checkpoint)
	}{
		{"cursor marked book-only", func(c *checkpoint) { c.BookOnlyMoveIDs = append(c.BookOnlyMoveIDs, a.CommandID) }},
		{"unknown book-only command", func(c *checkpoint) { c.BookOnlyMoveIDs = []contracts.CommandID{"cmd_unknown0"} }},
		{"duplicate book-only command", func(c *checkpoint) { c.BookOnlyMoveIDs = append(c.BookOnlyMoveIDs, old.CommandID) }},
		{"missing marker", func(c *checkpoint) { c.BookOnlyMoveIDs = nil }},
		{"missing execution cursor", func(c *checkpoint) { c.Moves = c.Moves[1:] }},
		{"markers attached to format 3", func(c *checkpoint) { c.Version = movementCheckpointVersion }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			damaged := cp
			tc.edit(&damaged)
			raw, err := json.Marshal(damaged)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpointWithTerrain(raw, s.terrain); err == nil {
				t.Fatal("inconsistent movement provenance accepted")
			}
		})
	}
}
