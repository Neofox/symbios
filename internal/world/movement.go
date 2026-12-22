package world

import (
	"fmt"
	"math"

	"symbios/generated/go/contracts"
)

const walkSpeedMetersPerSecond = 1.2

// activeMove is move_to's part of its action cursor. Waypoints begin at the
// next unvisited point; the creature's transform carries fractional segment
// progress.
type activeMove struct {
	Target    walkTarget       `json:"target"`
	Waypoints []contracts.Vec3 `json:"waypoints"`
	Travelled float64          `json:"travelled"`
	Total     float64          `json:"total"`
}

func (m *activeMove) plan(n *Navigation, from contracts.Vec3, target walkTarget, radius float64) contracts.ActionReasonCode {
	path, reason := planWalk(n, from, target, radius)
	if reason != "" {
		return reason
	}
	m.Waypoints, m.Target, m.Total = path, target, m.Travelled
	for _, p := range path {
		m.Total += math.Hypot(p.X-from.X, p.Z-from.Z)
		// Route length counts the vertical distance of each climb.
		if climb := n.climbLength(from, p); climb > 0 {
			m.Total += climb
		}
		from = p
	}
	return ""
}

// walkActor is the actor check while walking: a known creature, awake and
// able to move.
func (s *State) walkActor(id contracts.EntityID) (*contracts.Entity, contracts.ActionReasonCode) {
	actor, reason := s.actionActor(id, false)
	if reason != "" {
		return nil, reason
	}
	if actor.Creature.MaxSpeedMetersPerSecond <= 0 {
		return nil, contracts.ActionReasonCodePreconditionFailed
	}
	return actor, ""
}

// admitMove is move_to's admission: the creature can move and a route to the
// target exists now. stepMove plans again from the pose of its first step.
func admitMove(s *State, actor *contracts.Entity, cmd contracts.ActionCommand) (int64, contracts.ActionReasonCode) {
	if actor.Creature.MaxSpeedMetersPerSecond <= 0 {
		return 0, contracts.ActionReasonCodePreconditionFailed
	}
	if s.hiddenPlacement(actor, cmd.Action.MoveToParams.TargetEntityID) {
		return 0, contracts.ActionReasonCodeUnknownTarget
	}
	target, radius, reason := s.walkTarget(cmd.Action.MoveToParams)
	if reason != "" {
		return 0, reason
	}
	nav, err := s.Navigation()
	if err != nil {
		return 0, contracts.ActionReasonCodePreconditionFailed
	}
	var route activeMove
	if reason = route.plan(nav, actor.Transform.Position, target, radius); reason != "" {
		return 0, reason
	}
	def, _ := s.actionDefinition(contracts.ActionKindMoveTo)
	return int64(def.MaxDurationMillis), ""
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
		if i, ok := s.plants.index(contracts.PlantKey(e.ID)); ok {
			box, err = s.plantSpace().boxes[i], nil
		}
		if err != nil {
			return goal, 0, contracts.ActionReasonCodePreconditionFailed
		}
		goal.MinX = blockCoordinate(spec.Origin.X, float64(box.min.X), spec.BlockMeters)
		goal.MaxX = blockCoordinate(spec.Origin.X, float64(box.max.X+1), spec.BlockMeters)
		goal.MinZ = blockCoordinate(spec.Origin.Z, float64(box.min.Z), spec.BlockMeters)
		goal.MaxZ = blockCoordinate(spec.Origin.Z, float64(box.max.Z+1), spec.BlockMeters)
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

func (s *State) stepMove(a *activeAction, out *StepOutput) bool {
	m := a.Move
	rec := s.Commands.mut(a.CommandID)
	actor, reason := s.walkActor(a.CreatureID)
	fail := func(reason contracts.ActionReasonCode) bool {
		updateMoveProgress(&rec.Outcome, m)
		s.finishAction(a.CommandID, contracts.ActionStatusFailed, reason, out)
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
	def, _ := s.actionDefinition(contracts.ActionKindMoveTo)
	elapsedBefore := int64(s.Tick-a.AcceptedAt-1) * s.StepMillis
	leftMillis := int64(def.MaxDurationMillis) - elapsedBefore
	if leftMillis <= 0 {
		return fail(contracts.ActionReasonCodeTimeout)
	}
	starting := rec.Outcome.Status == contracts.ActionStatusAccepted
	if starting || target != m.Target || !nav.pathClear(actor.Transform.Position, m.Waypoints) {
		if reason = m.plan(nav, actor.Transform.Position, target, radius); reason != "" {
			return fail(reason)
		}
	}
	if starting {
		phase := contracts.ActionPhaseApproach
		rec.Outcome.Phase = &phase
		s.transitionAction(a.CommandID, contracts.ActionStatusRunning, "", out)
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
		if cell, ok := nav.CellAt(pos); ok && nav.Standable(cell) && nav.arrived(target, radius, pos, cell) {
			// Y snaps only off a ladder: a climb is interpolated.
			if !nav.Ladder(cell) {
				actor.Transform.Position.Y = nav.ContactHeight(cell)
			}
			s.finishAction(a.CommandID, contracts.ActionStatusCompleted, "", out)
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
	actor.Activity = &contracts.Activity{CommandID: a.CommandID, Kind: contracts.ActionKindMoveTo,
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

// restoreMove checks move_to's part of a cursor that restoreActions has
// matched to its command.
func (s *State) restoreMove(a activeAction, rec *CommandRecordState) error {
	m := a.Move
	def, _ := s.actionDefinition(contracts.ActionKindMoveTo)
	if m.Travelled < 0 || m.Total < 0 || a.DoneAt != a.AcceptedAt+s.ticksFor(int64(def.MaxDurationMillis)) ||
		rec.Outcome.Status == contracts.ActionStatusAccepted && m.Travelled != 0 ||
		rec.Outcome.Status == contracts.ActionStatusRunning && len(m.Waypoints) == 0 {
		return fmt.Errorf("world: invalid movement cursor for %s", a.CommandID)
	}
	for _, point := range m.Waypoints {
		cell := cellFrom(s.volume.Spec(), point)
		if !s.volume.Inside(cell.X, cell.Y, cell.Z) {
			return fmt.Errorf("world: movement waypoint outside grid for %s", a.CommandID)
		}
	}
	return nil
}
