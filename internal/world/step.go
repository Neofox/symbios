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
	BookOnlyMoveIDs []contracts.CommandID `json:"bookOnlyMoveIds,omitempty"`
	Version         int                   `json:"version"`
	Moves           []activeMove          `json:"moves,omitempty"`
	TerrainBundle   string                `json:"terrainBundle,omitzero"`
	WorldID         contracts.WorldID     `json:"worldId"`
	Seed            uint64                `json:"seed"`
	Tick            contracts.Tick        `json:"tick"`
	Clock           contracts.ClockRules  `json:"clock"`
	RNG             []byte                `json:"rng"`
	NextEntity      uint64                `json:"nextEntity"`
	Entities        []contracts.Entity    `json:"entities"`
	Commands        []CommandRecordState  `json:"commands"`
}

const (
	legacyCheckpointVersion        = 1
	terrainCheckpointVersion       = 2
	movementCheckpointVersion      = 3
	mixedMovementCheckpointVersion = 4
)

// MarshalCheckpoint serializes the complete state, including RNG and pending
// commands, for atomic persistence.
func (s *State) MarshalCheckpoint() ([]byte, error) {
	rng, err := s.Rand.MarshalBinary()
	if err != nil {
		return nil, err
	}
	c := checkpoint{
		Version: legacyCheckpointVersion, WorldID: s.WorldID, Seed: s.Seed, Tick: s.Tick, Clock: s.Clock,
		RNG: rng, NextEntity: s.nextEntity, Entities: s.Entities(), Commands: s.Commands.Records(),
	}
	if s.terrain != nil {
		c.Version = terrainCheckpointVersion
		c.TerrainBundle = s.terrain.BundleID()
	}
	if len(s.moves) != 0 {
		c.Version = movementCheckpointVersion
		c.Moves = s.moves
		c.BookOnlyMoveIDs = s.Commands.bookOnlyMoveIDs()
		if len(c.BookOnlyMoveIDs) != 0 {
			c.Version = mixedMovementCheckpointVersion
		}
	}
	return json.Marshal(c, json.Deterministic(true))
}

// RestoreCheckpoint opens legacy terrain-free checkpoints.
func RestoreCheckpoint(b []byte) (*State, error) {
	return restoreCheckpoint(b, nil)
}

// RestoreCheckpointWithTerrain opens a checkpoint against its original bundle.
func RestoreCheckpointWithTerrain(b []byte, terrain *Terrain) (*State, error) {
	if terrain == nil {
		return nil, fmt.Errorf("world: restore requires a terrain bundle")
	}
	return restoreCheckpoint(b, terrain)
}

func restoreCheckpoint(b []byte, terrain *Terrain) (*State, error) {
	var c checkpoint
	if err := json.Unmarshal(b, &c, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("world: decode checkpoint: %w", err)
	}
	hasMovement := c.Version == movementCheckpointVersion || c.Version == mixedMovementCheckpointVersion
	if c.Version == mixedMovementCheckpointVersion && len(c.BookOnlyMoveIDs) == 0 ||
		c.Version != mixedMovementCheckpointVersion && c.BookOnlyMoveIDs != nil {
		return nil, fmt.Errorf("world: checkpoint version %d inconsistent with book-only move IDs", c.Version)
	}
	if (len(c.Moves) != 0) != hasMovement {
		return nil, fmt.Errorf("world: checkpoint version %d inconsistent with active moves", c.Version)
	}
	switch c.Version {
	case legacyCheckpointVersion:
		if terrain != nil || c.TerrainBundle != "" {
			return nil, fmt.Errorf("world: checkpoint version 1 has no terrain provenance")
		}
	case terrainCheckpointVersion, movementCheckpointVersion, mixedMovementCheckpointVersion:
		if terrain == nil || terrain.BundleID() != c.TerrainBundle {
			return nil, fmt.Errorf("world: checkpoint requires its original terrain bundle")
		}
		m := terrain.manifest
		if c.WorldID != m.WorldID || c.Clock != m.Clock || c.Seed != uint64(m.Seed) {
			return nil, fmt.Errorf("world: checkpoint world, clock or seed differs from the terrain bundle")
		}
	default:
		return nil, fmt.Errorf("world: checkpoint version %d unsupported", c.Version)
	}
	s := &State{
		WorldID: c.WorldID, Seed: c.Seed, Tick: c.Tick, StepMillis: c.Clock.StepMillis, Clock: c.Clock,
		Rand: &Rand{}, terrain: terrain, entities: map[contracts.EntityID]*contracts.Entity{}, nextEntity: c.NextEntity,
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
	if hasMovement {
		if err := s.restoreMoves(c.Moves, c.BookOnlyMoveIDs); err != nil {
			return nil, err
		}
	}
	return s, nil
}
