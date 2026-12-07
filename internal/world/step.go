package world

import (
	"encoding/json/v2"
	"fmt"

	"symbios/generated/go/contracts"
)

// EventDraft is a semantic event produced by a step. The runtime assigns seq,
// wall time and world ID when it commits the event with the state change.
type EventDraft struct {
	ActorID       *contracts.EntityID
	SubjectIDs    []contracts.EntityID
	CorrelationID *contracts.CorrelationID
	Payload       contracts.WorldEventPayload
}

// StepOutput collects what one tick produced.
type StepOutput struct {
	Events []EventDraft
}

// Emit appends an event draft.
func (o *StepOutput) Emit(e EventDraft) { o.Events = append(o.Events, e) }

// System is one ordered piece of simulation logic (navigation, metabolism,
// ecology...). Systems run in registration order every tick and must be
// deterministic functions of State.
type System interface {
	Name() string
	Step(s *State, out *StepOutput)
}

// IsBioTick reports whether the current tick is on the biology/ecology cadence.
func (s *State) IsBioTick() bool {
	every := s.Clock.BioStepMillis / s.StepMillis
	return int64(s.Tick)%every == 0
}

// Step advances exactly one fixed tick and runs systems in order.
func (s *State) Step(systems []System) StepOutput {
	s.Tick++
	var out StepOutput
	for _, sys := range systems {
		sys.Step(s, &out)
	}
	s.Commands.Prune(s.Tick)
	return out
}

// checkpoint is the serialized form of State. Version it when the shape changes.
type checkpoint struct {
	Version    int                  `json:"version"`
	WorldID    contracts.WorldID    `json:"worldId"`
	Seed       uint64               `json:"seed"`
	Tick       contracts.Tick       `json:"tick"`
	Clock      contracts.ClockRules `json:"clock"`
	RNG        []byte               `json:"rng"`
	NextEntity uint64               `json:"nextEntity"`
	Entities   []contracts.Entity   `json:"entities"`
	Commands   []CommandRecordState `json:"commands"`
}

const checkpointVersion = 1

// MarshalCheckpoint serializes the complete state, including RNG and pending
// commands, for atomic persistence.
func (s *State) MarshalCheckpoint() ([]byte, error) {
	rng, err := s.Rand.MarshalBinary()
	if err != nil {
		return nil, err
	}
	return json.Marshal(checkpoint{
		Version: checkpointVersion, WorldID: s.WorldID, Seed: s.Seed, Tick: s.Tick, Clock: s.Clock,
		RNG: rng, NextEntity: s.nextEntity, Entities: s.Entities(), Commands: s.Commands.Records(),
	}, json.Deterministic(true))
}

// RestoreCheckpoint rebuilds State from MarshalCheckpoint output.
func RestoreCheckpoint(b []byte) (*State, error) {
	var c checkpoint
	if err := json.Unmarshal(b, &c, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("world: decode checkpoint: %w", err)
	}
	if c.Version != checkpointVersion {
		return nil, fmt.Errorf("world: checkpoint version %d unsupported", c.Version)
	}
	s := &State{
		WorldID: c.WorldID, Seed: c.Seed, Tick: c.Tick, StepMillis: c.Clock.StepMillis, Clock: c.Clock,
		Rand: &Rand{}, entities: map[contracts.EntityID]*contracts.Entity{}, nextEntity: c.NextEntity,
		Commands: NewCommandBook(DefaultCommandRetentionTicks),
	}
	if err := s.Rand.UnmarshalBinary(c.RNG); err != nil {
		return nil, err
	}
	for _, e := range c.Entities {
		if err := s.Insert(e); err != nil {
			return nil, err
		}
	}
	s.Commands.restore(c.Commands)
	return s, nil
}
