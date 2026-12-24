package world

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"

	"symbios/generated/go/contracts"
)

// activeAction is the private resumable cursor of one admitted command, kept
// in State.actions sorted by creature ID. A creature has at most one. DoneAt
// is the tick a timed action completes; for move_to it is the timeout tick,
// which stepMove enforces itself. Move is set exactly for move_to.
type activeAction struct {
	CreatureID  contracts.EntityID     `json:"creatureId"`
	CommandID   contracts.CommandID    `json:"commandId"`
	Kind        contracts.ActionKind   `json:"kind"`
	AcceptedAt  contracts.Tick         `json:"acceptedAt"`
	DoneAt      contracts.Tick         `json:"doneAt"`
	DigMaterial *uint16                `json:"digMaterial,omitzero"` // accepted material index, only for dig
	Drink       *contracts.WaterSource `json:"drink,omitzero"`       // surface resolved from a named water marker
	Harvest     *harvestTiming         `json:"harvest,omitzero"`
	Move        *activeMove            `json:"move,omitempty"`
}

// actionHandler is one kind's rules. admit runs after the generic checks and
// returns the action's duration in milliseconds, or a reason to refuse it.
// complete applies the whole effect in the completing tick, or returns a
// reason to fail with no change. target gives Activity.TargetPosition.
// move_to has admit only: stepMove walks and finishes it.
type actionHandler struct {
	admit    func(s *State, actor *contracts.Entity, cmd contracts.ActionCommand) (millis int64, reason contracts.ActionReasonCode)
	complete func(s *State, actor *contracts.Entity, cmd contracts.ActionCommand, out *StepOutput) contracts.ActionReasonCode
	target   func(s *State, cmd contracts.ActionCommand) *contracts.Vec3
}

// handler returns the handler of every implemented kind. Any other kind is
// refused not_permitted, even when the manifest defines it.
func (a activeAction) handler() (actionHandler, bool) {
	switch a.Kind {
	case contracts.ActionKindInspect, contracts.ActionKindEat, contracts.ActionKindDrink, contracts.ActionKindRest, contracts.ActionKindSleep, contracts.ActionKindWait:
		return actionHandler{admit: a.admitPersonal, complete: a.completePersonal, target: a.personalTarget}, true
	case contracts.ActionKindMoveTo:
		return actionHandler{admit: admitMove}, true
	case contracts.ActionKindCraft:
		return actionHandler{admit: admitCraft, complete: completeCraft}, true
	case contracts.ActionKindGather:
		return actionHandler{admit: a.admitGather, complete: a.completeGather, target: gatherTarget}, true
	case contracts.ActionKindClear:
		return actionHandler{admit: a.admitScenery, complete: completeScenery, target: sceneryTarget}, true
	case contracts.ActionKindDig:
		return actionHandler{admit: a.admitDig, complete: a.completeDig, target: digTarget}, true
	case contracts.ActionKindPlant, contracts.ActionKindWater:
		return actionHandler{admit: admitGarden, complete: completeGarden, target: gardenTarget}, true
	case contracts.ActionKindPlace:
		return actionHandler{admit: admitPlace, complete: completePlace, target: placeTarget}, true
	case contracts.ActionKindBuildBlock:
		return actionHandler{admit: admitBuild, complete: completeBuild, target: buildTarget}, true
	case contracts.ActionKindPickUp:
		return actionHandler{admit: admitPickUp, complete: completePickUp, target: pickUpTarget}, true
	case contracts.ActionKindInscribe:
		return actionHandler{admit: admitInscribe, complete: completeInscribe, target: inscribeTarget}, true
	case contracts.ActionKindPlay:
		return actionHandler{admit: admitPlay, complete: completePlay}, true
	case contracts.ActionKindPostLetter:
		return actionHandler{admit: admitPost, complete: completePost, target: postTarget}, true
	case contracts.ActionKindFish:
		return actionHandler{admit: admitFish, complete: completeFish, target: fishTarget}, true
	case contracts.ActionKindPutIn, contracts.ActionKindTakeOut:
		return actionHandler{admit: admitStore, complete: completeStore, target: storeTarget}, true
	case contracts.ActionKindHandleAnimal:
		return actionHandler{admit: admitHandling, complete: completeHandling, target: handlingTarget}, true
	case contracts.ActionKindBreakIce:
		return actionHandler{admit: admitBreakIce, complete: completeBreakIce, target: breakIceTarget}, true
	}
	return actionHandler{}, false
}

// actionDefinition looks up the manifest's definition of kind.
func (s *State) actionDefinition(kind contracts.ActionKind) (contracts.ActionDefinition, bool) {
	if s.bundle == nil {
		return contracts.ActionDefinition{}, false
	}
	return s.bundle.manifestDefinition(kind)
}

func (t *Bundle) manifestDefinition(kind contracts.ActionKind) (contracts.ActionDefinition, bool) {
	for _, def := range t.manifest.Actions {
		if def.Kind == kind {
			return def, true
		}
	}
	return contracts.ActionDefinition{}, false
}

// Only running sleep can own the asleep flag. While it runs, the busy
// check governs competing commands and the action advances normally.
func (s *State) actionActor(id contracts.EntityID, runningSleep bool) (*contracts.Entity, contracts.ActionReasonCode) {
	actor := s.Entity(id)
	if actor == nil || actor.Kind != contracts.EntityKindCreature || actor.Creature == nil {
		return nil, contracts.ActionReasonCodeUnknownCreature
	}
	if actor.Creature.Asleep && !runningSleep {
		return nil, contracts.ActionReasonCodePreconditionFailed
	}
	return actor, ""
}

// ticksFor is the number of steps an action of millis takes, at least one.
func (s *State) ticksFor(millis int64) contracts.Tick {
	return contracts.Tick(max(1, (millis+s.StepMillis-1)/s.StepMillis))
}

// finishTick bounds an action or process by the last representable
// simulated millisecond. Durations and step sizes are catalog bounded.
func (s *State) finishTick(start contracts.Tick, millis int64) (contracts.Tick, bool) {
	ticks := s.ticksFor(millis)
	if start < 0 || start > contracts.Tick((1<<53-1)/s.StepMillis)-ticks {
		return 0, false
	}
	return start + ticks, true
}

// A load must leave enough clock range for the unattended work too.
func (s *State) processFits(p *contracts.CraftParams, done contracts.Tick) bool {
	if p == nil || p.CollectLoadID != nil {
		return true
	}
	r, _ := s.bundle.recipeByID(p.RecipeID)
	if r.ProcessMillis == nil {
		return true
	}
	_, ok := s.finishTick(done, *r.ProcessMillis)
	return ok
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

// submitAction runs the generic checks in their fixed order (the command
// book's world, expiry and observation checks first), then the kind's own.
func (s *State) submitAction(cmd contracts.ActionCommand, out *StepOutput, paused bool) contracts.ActionOutcome {
	i, busy := slices.BinarySearchFunc(s.actions, cmd.CreatureID, func(a activeAction, id contracts.EntityID) int {
		return cmp.Compare(a.CreatureID, id)
	})
	kind := contracts.ActionKind(cmd.Action.Kind())
	a := activeAction{CreatureID: cmd.CreatureID, CommandID: cmd.CommandID, Kind: kind, AcceptedAt: s.Tick}
	o := s.Commands.Submit(cmd, s.WorldID, s.Tick, func(cmd contracts.ActionCommand) (contracts.ActionReasonCode, bool) {
		if paused {
			return contracts.ActionReasonCodeWorldPaused, false
		}
		// A running sleep owns the flag. The normal busy and replacement
		// checks below still apply, and only acceptance can wake the actor.
		sleeping := busy && s.actions[i].Kind == contracts.ActionKindSleep && s.Commands.record(s.actions[i].CommandID).Outcome.Status == contracts.ActionStatusRunning
		actor, reason := s.actionActor(cmd.CreatureID, sleeping)
		if reason != "" {
			return reason, false
		}
		// Only its mind acts for a creature, and a mind connects first.
		if s.mindAbsent(cmd.CreatureID) {
			return contracts.ActionReasonCodePreconditionFailed, false
		}
		def, defined := s.actionDefinition(kind)
		if d := cmd.Action.DrinkParams; d != nil && d.TargetEntityID != nil {
			a.Drink = &contracts.WaterSource{}
		}
		if needsHarvestTiming(cmd.Action) {
			a.Harvest = &harvestTiming{}
		}
		h, implemented := a.handler()
		if !defined || !implemented {
			return contracts.ActionReasonCodeNotPermitted, false
		}
		if busy {
			active, _ := s.actionDefinition(s.actions[i].Kind)
			if cmd.SupersedesCommandID == nil || *cmd.SupersedesCommandID != s.actions[i].CommandID || !active.Interruptible {
				return contracts.ActionReasonCodeBusy, false
			}
		} else if actor.Activity != nil {
			return contracts.ActionReasonCodeBusy, false
		} else if cmd.SupersedesCommandID != nil {
			return contracts.ActionReasonCodePreconditionFailed, false
		}
		// A pruned load's ID can return while its batch still waits. No
		// command may take it, or restore could not find the load.
		if s.heldLoad(cmd.CommandID) {
			return contracts.ActionReasonCodeInvalidParams, false
		}
		millis, reason := h.admit(s, actor, cmd)
		if reason != "" {
			return reason, false
		}
		// Restore refuses a cursor that outlasts its definition, counted in
		// ticks; admission refuses to create one. Bundle checks keep the data
		// inside it, so this is a fault rather than a rule.
		if s.ticksFor(millis) > s.ticksFor(int64(def.MaxDurationMillis)) {
			return contracts.ActionReasonCodeInternalError, false
		}
		done, fits := s.finishTick(s.Tick, millis)
		if !fits || !s.processFits(cmd.Action.CraftParams, done) {
			return contracts.ActionReasonCodeInternalError, false
		}
		a.DoneAt = done
		if kind == contracts.ActionKindDig {
			c := cellOf(cmd.Action.DigParams.Cell)
			a.DigMaterial = new(s.volume.At(c.X, c.Y, c.Z))
		}
		if kind == contracts.ActionKindMoveTo {
			// stepMove plans the route from the creature's pose on its first step.
			a.Move = &activeMove{}
		}
		return "", true
	})
	if o.Replayed {
		return o
	}
	if o.Status == contracts.ActionStatusAccepted {
		// Retire any idle attachment. Timed work shows its selected tool
		// from the first running tick, and walking leaves the hand empty.
		s.Entity(cmd.CreatureID).Creature.HeldItem = nil
		if busy {
			s.finishAction(s.actions[i].CommandID, contracts.ActionStatusCancelled, contracts.ActionReasonCodeSuperseded, out)
			s.actions[i] = a
		} else {
			s.actions = slices.Insert(s.actions, i, a)
		}
	}
	emitAction(out, cmd, o)
	return o
}

// ActionSystem advances active actions in ascending creature-ID order.
type ActionSystem struct{}

func (ActionSystem) Name() string { return "actions" }

// Cadence is 1: the actions step on every tick.
func (ActionSystem) Cadence(*State) int { return 1 }

// Dirty is nil: the actions declare no dirty region.
func (ActionSystem) Dirty(*State) []int { return nil }

// Spec declares actions after the animals' step. An action's step moves
// creatures, edits blocks and scenery (which dirties the liquids), changes
// soil and inventories, and finishes commands. Law 8: a creature walks over
// the ice of a frozen pool (liquids law 9), and a dig that takes a snowy
// patch's last support publishes the patch bare. Law 9: pick_up returns a
// placed object to the pack and removes its entity. Law 10: gather takes
// from an animal. Law 11: a creature may try to eat or drink anything it holds
// or reaches, wild scenery too, and learns at the end whether it was food.
// Law 12: a creature inscribes objects, plays tunes and posts letters, and a
// block built into its own feet cell lifts it, as one dug from under them
// lowers it. Law 13: a creature with a rod fishes in any water. Law 14: what it
// eats and drinks fills what its body needs. Law 15: closed ice keeps it from
// the water, and with something hard it breaks a hole. Law 16: it puts things into
// a container and takes them out, and a book grows page by page. Law 17: it calls,
// feeds, strokes and names animals, and throws them something to run after. Law
// 18: tools wear out, and it brings an old thing what it takes to be restored.
// 19: a delivery can pay for an order on the boat.
func (ActionSystem) Spec() SystemSpec {
	all := []Facet{FacetEntities, FacetActions, FacetCommands, FacetBlocks, FacetLiquids, FacetScenery, FacetFields, FacetVegetation}
	return SystemSpec{Version: 19, After: []string{"weather", "rain", "liquids", "vegetation", "resources", "workshop", "animals", "minds", "needs", "finds"}, Reads: append(all, FacetWeather), Writes: all,
		Emits: []string{"action_status_changed", "blocks_changed", "inventory_changed", "resource_changed", "entity_created", "entity_removed", "station_job_changed", "water_transferred", "inspected", "snow_cover_changed", "work_changed", "letter_posted", "letters_read", "fished", "animal_deed", "tool_worn_out", "restoration", "traded"}}
}

func (ActionSystem) Step(s *State, out *StepOutput) {
	for i := 0; i < len(s.actions); {
		a := &s.actions[i]
		var done bool
		if a.Move != nil {
			done = s.stepMove(a, out)
		} else {
			done = s.stepTimed(a, out)
		}
		if done {
			s.actions = slices.Delete(s.actions, i, i+1)
		} else {
			i++
		}
	}
}

// stepTimed advances an action with a fixed duration. Its first step makes it
// running in phase perform. Progress is the elapsed fraction of
// (AcceptedAt, DoneAt]. At DoneAt the kind's complete re-runs its checks and
// applies the whole effect, its drafts before completed; a failed check ends
// it failed with no change. Any terminal status clears the creature's Activity
// and, by returning true, the cursor.
func (s *State) stepTimed(a *activeAction, out *StepOutput) bool {
	rec := s.Commands.mut(a.CommandID)
	h, _ := a.handler()
	rec.Outcome.Progress = min(1, float64(s.Tick-a.AcceptedAt)/float64(a.DoneAt-a.AcceptedAt))
	actor, reason := s.actionActor(a.CreatureID, a.Kind == contracts.ActionKindSleep && rec.Outcome.Status == contracts.ActionStatusRunning)
	if reason != "" {
		s.finishAction(a.CommandID, contracts.ActionStatusFailed, reason, out)
		return true
	}
	starting := rec.Outcome.Status == contracts.ActionStatusAccepted
	if starting || s.Tick >= a.DoneAt {
		millis, why := h.admit(s, actor, rec.Command)
		if why == "" && s.ticksFor(millis) != a.DoneAt-a.AcceptedAt {
			why = contracts.ActionReasonCodePreconditionFailed
		}
		if why != "" {
			s.finishAction(a.CommandID, contracts.ActionStatusFailed, why, out)
			return true
		}
	}
	if starting {
		actor.Creature.Asleep = a.Kind == contracts.ActionKindSleep
		actor.Creature.HeldItem = copyPtr(inHand(rec.Command.Action))
		phase := contracts.ActionPhasePerform
		rec.Outcome.Phase = &phase
		s.transitionAction(a.CommandID, contracts.ActionStatusRunning, "", out)
	}
	if s.Tick >= a.DoneAt {
		status := contracts.ActionStatusCompleted
		if reason = h.complete(s, actor, rec.Command, out); reason != "" {
			status = contracts.ActionStatusFailed
		} else {
			s.wears(actor, rec.Command, out)
		}
		s.finishAction(a.CommandID, status, reason, out)
		return true
	}
	var target *contracts.Vec3
	if h.target != nil {
		target = h.target(s, rec.Command)
	}
	actor.Activity = &contracts.Activity{CommandID: a.CommandID, Kind: a.Kind, Phase: contracts.ActionPhasePerform,
		Progress: rec.Outcome.Progress, StartedTick: *rec.Outcome.StartedTick, TargetPosition: target}
	if p := rec.Command.Action.CraftParams; p != nil {
		actor.Activity.TargetEntityID = copyPtr(p.StationEntityID)
	} else if p := rec.Command.Action.WaterParams; p != nil {
		actor.Activity.TargetEntityID = copyPtr(p.TargetEntityID)
	} else if id := objectTarget(rec.Command.Action); id != nil {
		actor.Activity.TargetEntityID = copyPtr(id)
	} else if p := rec.Command.Action.PlayParams; p != nil {
		actor.Activity.Tune = copyTune(&p.Tune)
	} else if p := rec.Command.Action.HandleAnimalParams; p != nil {
		actor.Activity.TargetEntityID, actor.Activity.How = copyPtr(&p.TargetEntityID), copyPtr(&p.How)
	} else {
		actor.Activity.TargetEntityID = copyPtr(personalTargetID(rec.Command.Action))
	}
	return false
}

// Internal callers select transitions from the lifecycle table. An illegal
// internal transition would be a programming error, never a command rejection.
func (s *State) transitionAction(id contracts.CommandID, status contracts.ActionStatus, reason contracts.ActionReasonCode, out *StepOutput) {
	rec := s.Commands.record(id)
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

// finishAction ends a command and clears its creature's Activity.
func (s *State) finishAction(id contracts.CommandID, status contracts.ActionStatus, reason contracts.ActionReasonCode, out *StepOutput) {
	s.transitionAction(id, status, reason, out)
	rec := s.Commands.record(id)
	actor := s.Entity(rec.Command.CreatureID)
	if actor != nil {
		if actor.Creature != nil {
			if rec.Command.Action.SleepParams != nil {
				actor.Creature.Asleep = false
			}
			actor.Creature.HeldItem = nil
		}
		if actor.Activity != nil && actor.Activity.CommandID == id {
			actor.Activity = nil
		}
	}
}

// restoreActions checks each cursor against its command, and every pending
// command against its cursor. An actor or target may have gone since the last
// tick; the next step records that failure.
func (s *State) restoreActions(actions []activeAction) error {
	seen := make(map[contracts.CommandID]bool, len(actions))
	reserved := make(map[contracts.EntityID]bool)
	for i, a := range actions {
		rec := s.Commands.record(a.CommandID)
		ok := rec != nil
		def, defined := s.actionDefinition(a.Kind)
		_, implemented := a.handler()
		if i > 0 && actions[i-1].CreatureID >= a.CreatureID || !ok || !defined || !implemented ||
			rec.Command.CreatureID != a.CreatureID || contracts.ActionKind(rec.Command.Action.Kind()) != a.Kind ||
			rec.Outcome.CommandID != a.CommandID || rec.Outcome.CreatureID != a.CreatureID ||
			rec.Outcome.Kind != a.Kind || rec.Outcome.WorldID != s.WorldID ||
			rec.Command.WorldID != s.WorldID || rec.Command.ObservedTick > a.AcceptedAt || rec.Command.ExpiresAtTick < a.AcceptedAt ||
			a.AcceptedAt < 0 || a.AcceptedAt > s.Tick || a.DoneAt <= a.AcceptedAt ||
			a.DoneAt-a.AcceptedAt > s.ticksFor(int64(def.MaxDurationMillis)) ||
			a.DoneAt > contracts.Tick((1<<53-1)/s.StepMillis) || !s.processFits(rec.Command.Action.CraftParams, a.DoneAt) {
			return fmt.Errorf("world: invalid action cursor for %s", a.CommandID)
		}
		if !rec.pending() {
			return fmt.Errorf("world: inactive command %s has an action cursor", a.CommandID)
		}
		if err := s.validateTiming(a, rec.Command); err != nil {
			return err
		}
		if p := rec.Command.Action.CraftParams; p != nil && p.StationEntityID != nil {
			if reserved[*p.StationEntityID] {
				return fmt.Errorf("world: duplicate reservation on %s", *p.StationEntityID)
			}
			reserved[*p.StationEntityID] = true
		}
		if err := s.checkSleepCursor(a); err != nil {
			return err
		}
		if err := s.validateActionStatus(a, rec); err != nil {
			return err
		}
		if a.Move != nil {
			if err := s.restoreMove(a, rec); err != nil {
				return err
			}
		}
		seen[a.CommandID] = true
	}
	// Each cursor above belongs to a distinct command (its creature IDs are
	// strictly ordered). The reverse check catches a lost cursor too.
	if s.Commands.size != len(s.Commands.order) {
		return fmt.Errorf("world: duplicate command IDs in checkpoint")
	}
	for _, id := range s.Commands.order {
		if pending := s.Commands.record(id).pending(); pending && !seen[id] {
			return fmt.Errorf("world: pending command %s has no action cursor", id)
		}
	}
	for _, id := range s.order {
		e := s.Entity(id)
		if e.Creature == nil {
			continue
		}
		if e.Creature.Asleep && e.Activity == nil {
			return fmt.Errorf("world: asleep creature %s has no running sleep", id)
		}
		// An activity without its own running cursor would leave the actor
		// permanently busy. validateActionStatus checks the other direction.
		if a := e.Activity; a != nil && (!seen[a.CommandID] || s.Commands.record(a.CommandID).Command.CreatureID != id) {
			return fmt.Errorf("world: creature %s has an unowned activity %s", id, a.CommandID)
		}
	}
	s.actions = actions
	return nil
}

// Status and the displayed activity describe the same cursor. Never require
// a target's position or even existence to be unchanged between checks.
func (s *State) validateActionStatus(a activeAction, rec *CommandRecordState) error {
	o := rec.Outcome
	if a.DoneAt <= s.Tick || o.StartedTick != nil && *o.StartedTick != a.AcceptedAt+1 {
		return fmt.Errorf("world: invalid %s timing for %s", a.Kind, a.CommandID)
	}
	if o.EndedTick != nil || o.ReasonCode != nil || o.Replayed {
		return fmt.Errorf("world: invalid pending action %s", a.CommandID)
	}
	var tool *contracts.Slug
	switch o.Status {
	case contracts.ActionStatusAccepted:
		if o.AppliedTick != a.AcceptedAt || s.Tick != a.AcceptedAt || o.StartedTick != nil || o.Phase != nil || o.Progress != 0 {
			return fmt.Errorf("world: invalid accepted action %s", a.CommandID)
		}
	case contracts.ActionStatusRunning:
		phase := contracts.ActionPhasePerform
		if a.Move != nil {
			phase = contracts.ActionPhaseApproach
		} else if o.Progress != float64(s.Tick-a.AcceptedAt)/float64(a.DoneAt-a.AcceptedAt) {
			return fmt.Errorf("world: invalid progress for %s", a.CommandID)
		}
		if o.StartedTick == nil || *o.StartedTick > s.Tick || o.AppliedTick != *o.StartedTick || o.Phase == nil || *o.Phase != phase {
			return fmt.Errorf("world: invalid running action %s", a.CommandID)
		}
		tool = inHand(rec.Command.Action)
	default:
		return fmt.Errorf("world: inactive command %s has an action cursor", a.CommandID)
	}
	if actor := s.Entity(a.CreatureID); actor != nil && actor.Creature != nil {
		if !sameSelection(actor.Creature.HeldItem, tool) {
			return fmt.Errorf("world: invalid held tool for %s", a.CommandID)
		}
		act := actor.Activity
		if (act != nil) != (o.Status == contracts.ActionStatusRunning) ||
			act != nil && (act.CommandID != a.CommandID || act.Kind != a.Kind || act.StartedTick != *o.StartedTick || act.Phase != *o.Phase || act.Progress != o.Progress) {
			return fmt.Errorf("world: invalid activity for %s", a.CommandID)
		}
		if p := rec.Command.Action.CraftParams; act != nil && p != nil && !sameSelection(act.TargetEntityID, p.StationEntityID) {
			return fmt.Errorf("world: invalid station target for %s", a.CommandID)
		}
		// The object may be gone by now, so only its ID is fixed.
		if id := objectTarget(rec.Command.Action); act != nil && id != nil && !sameSelection(act.TargetEntityID, id) {
			return fmt.Errorf("world: invalid object target for %s", a.CommandID)
		}
		if p := rec.Command.Action.PlayParams; act != nil && ((act.Tune != nil) != (p != nil) || p != nil && !reflect.DeepEqual(*act.Tune, p.Tune)) {
			return fmt.Errorf("world: invalid tune for %s", a.CommandID)
		}
		if act != nil && rec.Command.Action.FishParams != nil && !sameSelection(act.TargetPosition, fishTarget(s, rec.Command)) {
			return fmt.Errorf("world: invalid water for %s", a.CommandID)
		}
		if act != nil && rec.Command.Action.BreakIceParams != nil && !sameSelection(act.TargetPosition, breakIceTarget(s, rec.Command)) {
			return fmt.Errorf("world: invalid ice for %s", a.CommandID)
		}
		if act != nil && isPersonal(a.Kind) && (!sameSelection(act.TargetEntityID, personalTargetID(rec.Command.Action)) || !sameSelection(act.TargetPosition, a.personalTarget(s, rec.Command))) {
			return fmt.Errorf("world: invalid personal target for %s", a.CommandID)
		}
		if act != nil && (a.Kind == contracts.ActionKindPlant || a.Kind == contracts.ActionKindWater) {
			var id *contracts.EntityID
			if w := rec.Command.Action.WaterParams; w != nil {
				id = w.TargetEntityID
			}
			if !sameSelection(act.TargetEntityID, id) || !sameSelection(act.TargetPosition, gardenTarget(s, rec.Command)) {
				return fmt.Errorf("world: invalid garden target for %s", a.CommandID)
			}
		}
	}
	return nil
}

func sameSelection[T comparable](a, b *T) bool {
	return a == b || a != nil && b != nil && *a == *b
}
