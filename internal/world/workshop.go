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
	if s.heldLoad(cmd.CommandID) {
		out.Err = fmt.Errorf("world: duplicate station load %s", cmd.CommandID)
		return
	}
	station.Job = &c.StationJob{RecipeID: recipe.RecipeID, LoadCommandID: cmd.CommandID,
		LoadedTick: s.Tick, DueTick: due, State: c.StationJobStateRunning}
	s.indexJob(station)
	emitStationJob(out, station, c.StationJobTransitionLoaded, &cmd)
}

// heldLoad reports whether any station's batch carries load id.
func (s *State) heldLoad(id c.CommandID) bool {
	for _, e := range s.order {
		if job := s.entities[e].Job; job != nil && job.LoadCommandID == id {
			return true
		}
	}
	return false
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
		// A load completes at LoadedTick, and the book drops its record only
		// once the retention window has passed.
		rec := s.Commands.record(job.LoadCommandID)
		if rec == nil && s.Tick-job.LoadedTick <= s.Commands.retain {
			return fmt.Errorf("world: batch on %s lost its load %s within retention", id, job.LoadCommandID)
		}
		if rec != nil && !s.matchesLoad(station, rec) {
			return fmt.Errorf("world: job on %s differs from load %s", id, job.LoadCommandID)
		}
		if !job.State.Valid() || (due <= s.Tick) != (job.State == c.StationJobStateReady) {
			return fmt.Errorf("world: invalid job readiness on %s", id)
		}
		if job.State == c.StationJobStateRunning {
			s.indexJob(station)
		}
	}
	return s.checkBatchHistory(seen)
}

// Different stations can complete out of submission order. At one station
// reservations serialize every successful load and pickup, so the command
// book retains a suffix of that station's history. Pruning by terminal tick
// can drop a load before its pickup, never the pickup before its load.
func (s *State) checkBatchHistory(held map[c.CommandID]bool) error {
	var stations []c.EntityID
	last := make(map[c.EntityID]*CommandRecordState)
	collected := make(map[c.CommandID]bool)
	for _, id := range s.Commands.order {
		rec := s.Commands.record(id)
		p := rec.Command.Action.CraftParams
		if p == nil || rec.Outcome.Status != c.ActionStatusCompleted {
			continue
		}
		recipe, ok := s.recipe(p.RecipeID)
		if ok && recipe.ProcessMillis == nil && p.CollectLoadID == nil {
			continue
		}
		if recipe.ProcessMillis == nil || p.StationEntityID == nil {
			return fmt.Errorf("world: invalid batch command %s", id)
		}
		station := *p.StationEntityID
		prev := last[station]
		if prev == nil {
			stations = append(stations, station)
		}
		accepted, ok := s.batchTiming(rec)
		if !ok || prev != nil && prev.Outcome.AppliedTick > accepted {
			return fmt.Errorf("world: invalid batch timing for %s", id)
		}
		if p.CollectLoadID == nil {
			if prev != nil && prev.Command.Action.CraftParams.CollectLoadID == nil {
				return fmt.Errorf("world: batch on %s replaced without collection", station)
			}
		} else {
			load := *p.CollectLoadID
			if held[load] || collected[load] || s.Commands.record(load) != prev {
				return fmt.Errorf("world: invalid batch collection %s for %s", id, load)
			}
			if prev != nil {
				source := prev.Command.Action.CraftParams
				due, ok := s.finishTick(prev.Outcome.AppliedTick, *recipe.ProcessMillis)
				if source.CollectLoadID != nil || source.RecipeID != p.RecipeID || !ok || due > accepted {
					return fmt.Errorf("world: batch %s was not ready for %s", load, id)
				}
			}
			collected[load] = true
		}
		last[station] = rec
	}
	// A cleared station can disappear. Check the last retained transaction
	// even for station IDs no longer present in the entity list.
	for _, station := range stations {
		cmd := last[station].Command
		if cmd.Action.CraftParams.CollectLoadID == nil {
			if !held[cmd.CommandID] {
				return fmt.Errorf("world: missing batch from %s", cmd.CommandID)
			}
		} else if e := s.Entity(station); e != nil && e.Job != nil {
			return fmt.Errorf("world: unexpected batch on %s after %s", station, cmd.CommandID)
		}
	}
	return nil
}

func (s *State) matchesLoad(station *c.Entity, rec *CommandRecordState) bool {
	p, job := rec.Command.Action.CraftParams, station.Job
	return p != nil && p.StationEntityID != nil && *p.StationEntityID == station.ID && p.RecipeID == job.RecipeID &&
		p.CollectLoadID == nil && rec.Outcome.Status == c.ActionStatusCompleted && rec.Outcome.AppliedTick == job.LoadedTick
}

// Recover the admission tick from a completed load or pickup. Neither the
// actor's current inventory nor the station's continued existence is required.
func (s *State) batchTiming(rec *CommandRecordState) (c.Tick, bool) {
	cmd, o := rec.Command, rec.Outcome
	p := cmd.Action.CraftParams
	duration := int64(processingLoadMillis)
	if p.CollectLoadID != nil {
		if p.ToolItemType != nil {
			return 0, false
		}
		duration = processingCollectMillis
	} else if s.bundle.toolMillis(c.ActionKindCraft, p.RecipeID, p.ToolItemType, duration) != duration {
		return 0, false
	}
	accepted := o.AppliedTick - s.ticksFor(duration)
	return accepted, accepted >= 0 && o.AppliedTick <= s.Tick && cmd.WorldID == s.WorldID && cmd.ObservedTick <= accepted && cmd.ExpiresAtTick >= accepted &&
		o.WorldID == s.WorldID && o.CreatureID == cmd.CreatureID && o.Kind == c.ActionKindCraft && o.CommandID == cmd.CommandID &&
		o.Progress == 1 && o.ReasonCode == nil && o.Phase == nil && !o.Replayed &&
		o.StartedTick != nil && *o.StartedTick == accepted+1 && o.EndedTick != nil && *o.EndedTick == o.AppliedTick
}
