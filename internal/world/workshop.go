package world

import (
	"cmp"
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// The job on the station is authoritative. Only running jobs need a wakeup.
// Store IDs, never entity pointers, so staged copies resolve their own jobs.
type jobDeadline struct {
	tick    c.Tick
	station c.EntityID
}

func (s *State) indexJob(station *c.Entity) {
	entry := jobDeadline{station.Job.DueTick, station.ID}
	i, _ := slices.BinarySearchFunc(s.dueJobs, entry, func(a, b jobDeadline) int {
		return cmp.Or(cmp.Compare(a.tick, b.tick), cmp.Compare(a.station, b.station))
	})
	s.dueJobs = slices.Insert(s.dueJobs, i, entry)
}

// The compiled catalog pins both the required model and its one station
// item. Other objects may share that model without acquiring the capability.
func (s *State) jobDueTick(station *c.Entity, recipe c.Recipe, loaded c.Tick) (c.Tick, bool) {
	if station == nil || station.PlacedItemType == nil || recipe.StationAssetID == nil || recipe.ProcessMillis == nil ||
		station.AssetID != *recipe.StationAssetID || station.Construction == nil || station.Construction.State != c.ConstructionStateComplete {
		return 0, false
	}
	rule := s.bundle.workshop.stations[*station.PlacedItemType]
	if rule.Mode != c.StationModeProcessing || rule.AssetID != station.AssetID || loaded < s.ticksFor(processingLoadMillis) {
		return 0, false
	}
	return s.finishTick(loaded, *recipe.ProcessMillis)
}

// startJob commits the load after the action's final checks and debit.
// A broken invariant here aborts the staged tick, including that debit.
func (s *State) startJob(station *c.Entity, recipe c.Recipe, cmd c.ActionCommand, out *StepOutput) {
	due, ok := s.jobDueTick(station, recipe, s.Tick)
	p := cmd.Action.CraftParams
	if !ok || station.Job != nil || s.Entity(station.ID) != station || cmd.CommandID == "" ||
		p == nil || p.StationEntityID == nil || *p.StationEntityID != station.ID || p.RecipeID != recipe.RecipeID || p.CollectLoadID != nil {
		out.Err = fmt.Errorf("world: invalid station load %s", cmd.CommandID)
		return
	}
	for _, id := range s.order {
		if job := s.entities[id].Job; job != nil && job.LoadCommandID == cmd.CommandID {
			out.Err = fmt.Errorf("world: duplicate station load %s", cmd.CommandID)
			return
		}
	}
	station.Job = &c.StationJob{RecipeID: recipe.RecipeID, LoadCommandID: cmd.CommandID,
		LoadedTick: s.Tick, DueTick: due, State: c.StationJobStateRunning}
	s.indexJob(station)
	emitStationJob(out, station, c.StationJobTransitionLoaded, &cmd)
}

// Collection keeps the original load in the payload but uses its own actor
// and correlation. Autonomous readiness has no actor or action transition.
func emitStationJob(out *StepOutput, station *c.Entity, transition c.StationJobTransition, cmd *c.ActionCommand) {
	job := station.Job
	correlation := c.CorrelationID(job.LoadCommandID)
	var actor *c.EntityID
	if cmd != nil {
		actor = new(cmd.CreatureID)
		correlation = c.CorrelationID(cmd.CommandID)
	}
	out.Emit(EventDraft{ActorID: actor, SubjectIDs: []c.EntityID{station.ID}, CorrelationID: &correlation,
		Payload: c.WorldEventPayload{StationJobChangedEvent: &c.StationJobChangedEvent{
			StationEntityID: station.ID, RecipeID: job.RecipeID, LoadCommandID: job.LoadCommandID, Transition: transition,
		}}})
}

// WorkshopSystem marks paid batches ready before actions on the due tick.
type WorkshopSystem struct{}

func (WorkshopSystem) Name() string       { return "workshop" }
func (WorkshopSystem) Cadence(*State) int { return 1 }
func (WorkshopSystem) Dirty(*State) []int { return nil }
func (WorkshopSystem) Spec() SystemSpec {
	return SystemSpec{Version: 1, After: []string{"vegetation", "resources"},
		Reads: []Facet{FacetEntities}, Writes: []Facet{FacetEntities}, Emits: []string{"station_job_changed"}}
}

func (WorkshopSystem) Step(s *State, out *StepOutput) {
	for len(s.dueJobs) != 0 && s.dueJobs[0].tick <= s.Tick {
		next := s.dueJobs[0]
		station := s.Entity(next.station)
		if next.tick != s.Tick || station == nil || station.Job == nil || station.Job.DueTick != next.tick || station.Job.State != c.StationJobStateRunning {
			out.Err = fmt.Errorf("world: invalid deadline for %s at tick %d", next.station, s.Tick)
			return
		}
		s.dueJobs = s.dueJobs[1:]
		station.Job.State = c.StationJobStateReady
		emitStationJob(out, station, c.StationJobTransitionReady, nil)
	}
}

// restoreJobs runs after validating placed objects and loading the command
// book. A ready job can outlive its load record indefinitely.
func (s *State) restoreJobs() error {
	s.dueJobs = nil
	seen := make(map[c.CommandID]bool)
	for _, id := range s.order {
		station := s.Entity(id)
		job := station.Job
		if job == nil {
			continue
		}
		recipe, _ := s.bundle.recipeByID(job.RecipeID)
		due, ok := s.jobDueTick(station, recipe, job.LoadedTick)
		if !ok || job.LoadedTick > s.Tick || job.DueTick != due || seen[job.LoadCommandID] {
			return fmt.Errorf("world: invalid or duplicate job on %s", id)
		}
		seen[job.LoadCommandID] = true
		if rec := s.Commands.record(job.LoadCommandID); rec != nil && !s.matchesLoad(station, rec) {
			return fmt.Errorf("world: job on %s differs from load %s", id, job.LoadCommandID)
		}
		if !job.State.Valid() || (due <= s.Tick) != (job.State == c.StationJobStateReady) {
			return fmt.Errorf("world: invalid job readiness on %s", id)
		}
		if job.State == c.StationJobStateRunning {
			s.indexJob(station)
		}
	}
	return nil
}

func (s *State) matchesLoad(station *c.Entity, rec *CommandRecordState) bool {
	cmd, o, job := rec.Command, rec.Outcome, station.Job
	p := cmd.Action.CraftParams
	accepted := job.LoadedTick - s.ticksFor(processingLoadMillis)
	return p != nil && p.StationEntityID != nil && *p.StationEntityID == station.ID && p.RecipeID == job.RecipeID &&
		p.CollectLoadID == nil && s.bundle.toolMillis(c.ActionKindCraft, job.RecipeID, p.ToolItemType, processingLoadMillis) == processingLoadMillis &&
		cmd.WorldID == s.WorldID && cmd.ObservedTick <= accepted && cmd.ExpiresAtTick >= accepted &&
		o.WorldID == s.WorldID && o.CreatureID == cmd.CreatureID && o.Kind == c.ActionKindCraft &&
		o.Status == c.ActionStatusCompleted && o.Progress == 1 && o.ReasonCode == nil && !o.Replayed &&
		o.StartedTick != nil && *o.StartedTick == accepted+1 && o.EndedTick != nil && *o.EndedTick == job.LoadedTick && o.AppliedTick == job.LoadedTick
}
