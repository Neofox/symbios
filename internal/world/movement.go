package world

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"symbios/generated/go/contracts"
)

const walkSpeedMetersPerSecond = 1.2

// activeMove is the private resumable cursor. Waypoints begin at the next
// unvisited point; the creature's transform carries fractional segment progress.
type activeMove struct {
	CreatureID contracts.EntityID  `json:"creatureId"`
	CommandID  contracts.CommandID `json:"commandId"`
	AcceptedAt contracts.Tick      `json:"acceptedAt"`
	Target     walkTarget          `json:"target"`
	Waypoints  []contracts.Vec3    `json:"waypoints"`
	Travelled  float64             `json:"travelled"`
	Total      float64             `json:"total"`
}

func (m *activeMove) plan(n *Navigation, from contracts.Vec3, target walkTarget, radius float64) contracts.ActionReasonCode {
	path, reason := planWalk(n, from, target, radius)
	if reason != "" {
		return reason
	}
	m.Waypoints, m.Target, m.Total = path, target, m.Travelled
	for _, p := range path {
		m.Total += math.Hypot(p.X-from.X, p.Z-from.Z)
		from = p
	}
	return ""
}

func (s *State) movementDefinition() (contracts.ActionDefinition, bool) {
	if s.bundle != nil {
		for _, def := range s.bundle.manifest.Actions {
			if def.Kind == contracts.ActionKindMoveTo {
				return def, true
			}
		}
	}
	return contracts.ActionDefinition{}, false
}

func (s *State) walkActor(id contracts.EntityID) (*contracts.Entity, contracts.ActionReasonCode) {
	actor := s.Entity(id)
	if actor == nil || actor.Kind != contracts.EntityKindCreature || actor.Creature == nil {
		return nil, contracts.ActionReasonCodeUnknownCreature
	}
	if actor.Creature.Asleep || actor.Creature.MaxSpeedMetersPerSecond <= 0 {
		return nil, contracts.ActionReasonCodePreconditionFailed
	}
	return actor, ""
}

func (s *State) walkTarget(p *contracts.MoveToParams) (walkTarget, float64, contracts.ActionReasonCode) {
	var goal walkTarget
	var radius float64
	if (p.Position == nil) == (p.TargetEntityID == nil) {
		return goal, 0, contracts.ActionReasonCodeInvalidParams
	}
	spec := s.volume.Spec()
	if p.Position != nil {
		pos := *p.Position
		goal = walkTarget{pos, pos.X, pos.X, pos.Z, pos.Z}
	} else {
		e := s.Entity(*p.TargetEntityID)
		if e == nil {
			return goal, 0, contracts.ActionReasonCodeUnknownTarget
		}
		goal.Position = e.Transform.Position
		if e.Construction == nil && !insideColumn(spec, goal.Position) {
			return goal, 0, contracts.ActionReasonCodeOutOfBounds
		}
		box, err := s.bundle.entityBox(*e)
		if err != nil {
			return goal, 0, contracts.ActionReasonCodePreconditionFailed
		}
		goal.MinX = spec.Origin.X + float64(box.min.X)*spec.BlockMeters
		goal.MaxX = spec.Origin.X + float64(box.max.X+1)*spec.BlockMeters
		goal.MinZ = spec.Origin.Z + float64(box.min.Z)*spec.BlockMeters
		goal.MaxZ = spec.Origin.Z + float64(box.max.Z+1)*spec.BlockMeters
		if e.Construction != nil {
			goal.Position.X = (goal.MinX + goal.MaxX) / 2
			goal.Position.Z = (goal.MinZ + goal.MaxZ) / 2
		}
		radius = 1
	}
	if p.ArriveWithinMeters != nil {
		radius = *p.ArriveWithinMeters
	}
	if !insideColumn(spec, goal.Position) {
		return goal, radius, contracts.ActionReasonCodeOutOfBounds
	}
	return goal, radius, ""
}

func emitAction(out *StepOutput, cmd contracts.ActionCommand, o contracts.ActionOutcome) {
	subjects := []contracts.EntityID{cmd.CreatureID}
	if p := cmd.Action.MoveToParams; p != nil && p.TargetEntityID != nil && *p.TargetEntityID != cmd.CreatureID {
		subjects = append(subjects, *p.TargetEntityID)
	}
	correlation := contracts.CorrelationID(cmd.CommandID)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: subjects, CorrelationID: &correlation,
		Payload: contracts.WorldEventPayload{ActionStatusChangedEvent: &contracts.ActionStatusChangedEvent{
			CommandID: o.CommandID, Kind: o.Kind, Status: o.Status, ReasonCode: copyPtr(o.ReasonCode), Issuer: cmd.Issuer,
		}},
	})
}

// SubmitAction admits an already contract-validated command at the current tick.
func (s *State) SubmitAction(cmd contracts.ActionCommand, out *StepOutput) contracts.ActionOutcome {
	return s.submitAction(cmd, out, false)
}

// SubmitActionWhilePaused records paused rejections with the usual idempotency
// and world/tick checks. A retry still returns its original outcome.
func (s *State) SubmitActionWhilePaused(cmd contracts.ActionCommand, out *StepOutput) contracts.ActionOutcome {
	return s.submitAction(cmd, out, true)
}

func (s *State) submitAction(cmd contracts.ActionCommand, out *StepOutput, paused bool) contracts.ActionOutcome {
	i, busy := slices.BinarySearchFunc(s.moves, cmd.CreatureID, func(m activeMove, id contracts.EntityID) int {
		return cmp.Compare(m.CreatureID, id)
	})
	m := activeMove{CreatureID: cmd.CreatureID, CommandID: cmd.CommandID, AcceptedAt: s.Tick}
	o := s.Commands.Submit(cmd, s.WorldID, s.Tick, func(cmd contracts.ActionCommand) (contracts.ActionReasonCode, bool) {
		if paused {
			return contracts.ActionReasonCodeWorldPaused, false
		}
		actor, reason := s.walkActor(cmd.CreatureID)
		if reason != "" {
			return reason, false
		}
		def, ok := s.movementDefinition()
		if !ok || cmd.Action.MoveToParams == nil {
			return contracts.ActionReasonCodeNotPermitted, false
		}
		if busy {
			if cmd.SupersedesCommandID == nil || *cmd.SupersedesCommandID != s.moves[i].CommandID || !def.Interruptible {
				return contracts.ActionReasonCodeBusy, false
			}
		} else if actor.Activity != nil {
			return contracts.ActionReasonCodeBusy, false
		} else if cmd.SupersedesCommandID != nil {
			return contracts.ActionReasonCodePreconditionFailed, false
		}
		target, radius, reason := s.walkTarget(cmd.Action.MoveToParams)
		if reason != "" {
			return reason, false
		}
		nav, err := s.Navigation()
		if err != nil {
			return contracts.ActionReasonCodePreconditionFailed, false
		}
		reason = m.plan(nav, actor.Transform.Position, target, radius)
		return reason, reason == ""
	})
	if o.Replayed {
		return o
	}
	if o.Status == contracts.ActionStatusAccepted {
		if busy {
			s.finishMove(s.moves[i].CommandID, contracts.ActionStatusCancelled, contracts.ActionReasonCodeSuperseded, out)
			s.moves[i] = m
		} else {
			s.moves = slices.Insert(s.moves, i, m)
		}
	}
	emitAction(out, cmd, o)
	return o
}

// MovementSystem advances active moves in ascending creature-ID order.
type MovementSystem struct{}

func (MovementSystem) Name() string { return "movement" }

func (MovementSystem) Step(s *State, out *StepOutput) {
	for i := 0; i < len(s.moves); {
		if s.stepMove(&s.moves[i], out) {
			s.moves = slices.Delete(s.moves, i, i+1)
		} else {
			i++
		}
	}
}

// Internal callers select transitions from the lifecycle table. An illegal
// internal transition would be a programming error, never a command rejection.
func (s *State) transitionMove(id contracts.CommandID, status contracts.ActionStatus, reason contracts.ActionReasonCode, out *StepOutput) {
	rec := s.Commands.byID[id]
	var why *contracts.ActionReasonCode
	if reason != "" {
		why = &reason
	}
	o, err := s.Commands.Transition(id, status, s.Tick, why, rec.Outcome.Progress)
	if err != nil {
		panic(err)
	}
	emitAction(out, rec.Command, o)
}

func (s *State) finishMove(id contracts.CommandID, status contracts.ActionStatus, reason contracts.ActionReasonCode, out *StepOutput) {
	s.transitionMove(id, status, reason, out)
	actor := s.Entity(s.Commands.byID[id].Command.CreatureID)
	if actor != nil && actor.Activity != nil && actor.Activity.CommandID == id {
		actor.Activity = nil
	}
}

func (s *State) stepMove(m *activeMove, out *StepOutput) bool {
	rec := s.Commands.byID[m.CommandID]
	actor, reason := s.walkActor(m.CreatureID)
	fail := func(reason contracts.ActionReasonCode) bool {
		updateMoveProgress(&rec.Outcome, m)
		s.finishMove(m.CommandID, contracts.ActionStatusFailed, reason, out)
		return true
	}
	if reason != "" {
		return fail(reason)
	}
	p := rec.Command.Action.MoveToParams
	target, radius, reason := s.walkTarget(p)
	if reason != "" {
		return fail(reason)
	}
	nav, err := s.Navigation()
	if err != nil {
		return fail(contracts.ActionReasonCodePreconditionFailed)
	}
	def, _ := s.movementDefinition()
	elapsedBefore := int64(s.Tick-m.AcceptedAt-1) * s.StepMillis
	leftMillis := int64(def.MaxDurationMillis) - elapsedBefore
	if leftMillis <= 0 {
		return fail(contracts.ActionReasonCodeTimeout)
	}
	starting := rec.Outcome.Status == contracts.ActionStatusAccepted
	if starting || target != m.Target {
		if reason = m.plan(nav, actor.Transform.Position, target, radius); reason != "" {
			return fail(reason)
		}
	}
	if starting {
		phase := contracts.ActionPhaseApproach
		rec.Outcome.Phase = &phase
		s.transitionMove(m.CommandID, contracts.ActionStatusRunning, "", out)
	}
	speed := min(walkSpeedMetersPerSecond, actor.Creature.MaxSpeedMetersPerSecond)
	budget := speed * float64(min(s.StepMillis, leftMillis)) / 1000
	if unspent, blocked := m.advance(nav, actor, budget); blocked {
		// A newly occupied cell invalidates the old path. Keep any legal
		// prefix already traversed; only the unspent distance is available.
		if reason = m.plan(nav, actor.Transform.Position, target, radius); reason != "" {
			return fail(reason)
		}
		if _, blocked = m.advance(nav, actor, unspent); blocked {
			return fail(contracts.ActionReasonCodePathNotFound)
		}
	}
	if len(m.Waypoints) == 0 {
		pos := actor.Transform.Position
		if cell, ok := nav.CellAt(pos); ok && nav.Standable(cell) && target.reached(pos, nav.ContactHeight(cell), radius) {
			actor.Transform.Position.Y = nav.ContactHeight(cell)
			s.finishMove(m.CommandID, contracts.ActionStatusCompleted, "", out)
			return true
		}
		if reason = m.plan(nav, pos, target, radius); reason != "" {
			return fail(reason)
		}
	}
	updateMoveProgress(&rec.Outcome, m)
	if leftMillis <= s.StepMillis {
		return fail(contracts.ActionReasonCodeTimeout)
	}
	actor.Activity = &contracts.Activity{CommandID: m.CommandID, Kind: contracts.ActionKindMoveTo,
		Phase: contracts.ActionPhaseApproach, Progress: rec.Outcome.Progress, StartedTick: *rec.Outcome.StartedTick,
		TargetEntityID: copyPtr(p.TargetEntityID), TargetPosition: copyPtr(p.Position)}
	return false
}

func updateMoveProgress(o *contracts.ActionOutcome, m *activeMove) {
	if m.Total > 0 {
		o.Progress = max(o.Progress, min(1, m.Travelled/m.Total))
	}
}

func (m *activeMove) advance(nav *Navigation, actor *contracts.Entity, budget float64) (float64, bool) {
	pos, yaw, rest, used, blocked := advanceWalk(nav, actor.Transform.Position, actor.Transform.Yaw, m.Waypoints, budget)
	actor.Transform = contracts.Transform{Position: pos, Yaw: yaw}
	m.Travelled += used
	m.Waypoints = rest
	return max(0, budget-used), blocked
}

// restoreMoves checks the cursor and its command together. A target or actor
// may have been removed since the last tick; the next step records that failure.
func (s *State) restoreMoves(moves []activeMove) error {
	seen := make(map[contracts.CommandID]bool, len(moves))
	for i, m := range moves {
		rec, ok := s.Commands.byID[m.CommandID]
		if i > 0 && moves[i-1].CreatureID >= m.CreatureID || !ok ||
			rec.Command.CreatureID != m.CreatureID || rec.Command.Action.MoveToParams == nil ||
			rec.Outcome.CommandID != m.CommandID || rec.Outcome.CreatureID != m.CreatureID ||
			rec.Outcome.Kind != contracts.ActionKindMoveTo || rec.Outcome.WorldID != s.WorldID ||
			m.AcceptedAt < 0 || m.AcceptedAt > s.Tick || m.Travelled < 0 || m.Total < 0 {
			return fmt.Errorf("world: invalid movement cursor for %s", m.CommandID)
		}
		switch rec.Outcome.Status {
		case contracts.ActionStatusAccepted:
			if rec.Outcome.AppliedTick != m.AcceptedAt || m.Travelled != 0 || rec.Outcome.StartedTick != nil {
				return fmt.Errorf("world: invalid accepted movement %s", m.CommandID)
			}
		case contracts.ActionStatusRunning:
			if rec.Outcome.StartedTick == nil || *rec.Outcome.StartedTick <= m.AcceptedAt || *rec.Outcome.StartedTick > s.Tick ||
				rec.Outcome.Phase == nil || *rec.Outcome.Phase != contracts.ActionPhaseApproach || len(m.Waypoints) == 0 {
				return fmt.Errorf("world: invalid running movement %s", m.CommandID)
			}
		default:
			return fmt.Errorf("world: inactive command %s has a movement cursor", m.CommandID)
		}
		seen[m.CommandID] = true
		for _, point := range m.Waypoints {
			cell := cellFrom(s.volume.Spec(), point)
			if !s.volume.Inside(cell.X, cell.Y, cell.Z) {
				return fmt.Errorf("world: movement waypoint outside grid for %s", m.CommandID)
			}
		}
	}
	// Each cursor above belongs to a distinct command (its creature IDs are
	// strictly ordered). The reverse check catches a lost cursor too.
	if len(s.Commands.byID) != len(s.Commands.order) {
		return fmt.Errorf("world: duplicate command IDs in movement checkpoint")
	}
	for _, id := range s.Commands.order {
		if s.Commands.byID[id].pendingMove() != seen[id] {
			return fmt.Errorf("world: movement cursor mismatch for %s", id)
		}
	}
	s.moves = moves
	return nil
}
