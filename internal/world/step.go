package world

import (
	"encoding/json/v2"
	"fmt"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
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
	Actions    []activeAction       `json:"actions,omitempty"`
	Scenery    []sceneryState       `json:"scenery,omitempty"`
	Bundle     string               `json:"bundle"`
	Blocks     checkpointBlocks     `json:"blocks"`
	WorldID    contracts.WorldID    `json:"worldId"`
	Seed       uint64               `json:"seed"`
	Tick       contracts.Tick       `json:"tick"`
	Clock      contracts.ClockRules `json:"clock"`
	RNG        []byte               `json:"rng"`
	NextEntity uint64               `json:"nextEntity"`
	Entities   []contracts.Entity   `json:"entities"`
	Commands   []CommandRecordState `json:"commands"`
}

// Format 6 replaced format 5's walk cursors with one action cursor per
// pending command, of any kind. Its optional scenery member is the overlay;
// a checkpoint without one has cleared and gathered nothing.
const checkpointVersion = 6

type checkpointBlocks struct {
	Revision *contracts.EventCursor `json:"revision"`
	Chunks   []contracts.BlockChunk `json:"chunks"`
	Water    []contracts.WaterBody  `json:"water"`
}

// MarshalCheckpoint serializes the complete state, including RNG and pending
// commands, for atomic persistence.
func (s *State) MarshalCheckpoint() ([]byte, error) {
	rng, err := s.Rand.MarshalBinary()
	if err != nil {
		return nil, err
	}
	c := checkpoint{
		Version: checkpointVersion, Bundle: s.bundle.ID(), Actions: s.actions, Scenery: s.scenery,
		Blocks:  checkpointBlocks{Revision: &s.blocksRevision, Chunks: s.volume.Diff(s.bundle.start), Water: s.volume.Water()},
		WorldID: s.WorldID, Seed: s.Seed, Tick: s.Tick, Clock: s.Clock,
		RNG: rng, NextEntity: s.nextEntity, Entities: s.Entities(), Commands: s.Commands.Records(),
	}
	return json.Marshal(c, json.Deterministic(true))
}

// Validate the original bytes before absent contract fields can acquire Go zero values.
func decodeCheckpointContract[T contracts.Contract](data []byte, out *T) error {
	value, err := contracts.Decode[T](data)
	if err == nil {
		*out = value
	}
	return err
}

var blockRecordDecoders = json.WithUnmarshalers(json.JoinUnmarshalers(
	json.UnmarshalFunc(decodeCheckpointContract[contracts.BlockChunk]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.WaterBody]),
))

// RestoreCheckpoint restores format 6 against the exact installed bundle.
func RestoreCheckpoint(b []byte, bundle *Bundle) (*State, error) {
	// Read the version alone first, so an older format is named rather than
	// failing on a member this format no longer has.
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return nil, fmt.Errorf("world: decode checkpoint: %w", err)
	}
	if head.Version != checkpointVersion {
		return nil, fmt.Errorf("world: checkpoint version %d unsupported; this runtime restores version %d", head.Version, checkpointVersion)
	}
	var c checkpoint
	if err := json.Unmarshal(b, &c, json.RejectUnknownMembers(true), blockRecordDecoders); err != nil {
		return nil, fmt.Errorf("world: decode checkpoint: %w", err)
	}
	if bundle == nil || bundle.ID() != c.Bundle {
		return nil, fmt.Errorf("world: checkpoint requires its original bundle")
	}
	m := bundle.manifest
	if m.WorldID != c.WorldID || m.Clock != c.Clock || uint64(m.Seed) != c.Seed {
		return nil, fmt.Errorf("world: checkpoint world, clock or seed differs from bundle")
	}
	if c.Blocks.Chunks == nil || c.Blocks.Water == nil || c.Blocks.Revision == nil || *c.Blocks.Revision < 0 || *c.Blocks.Revision > 1<<53-1 {
		return nil, fmt.Errorf("world: invalid checkpoint block summary")
	}
	for _, ch := range c.Blocks.Chunks {
		if ch.Revision > *c.Blocks.Revision {
			return nil, fmt.Errorf("world: chunk %d revision %d exceeds block summary %d", ch.I, ch.Revision, *c.Blocks.Revision)
		}
	}
	volume, err := blocks.RestoreVolume(bundle.start, c.Blocks.Chunks, c.Blocks.Water)
	if err != nil {
		return nil, err
	}
	s := &State{
		WorldID: c.WorldID, Seed: c.Seed, Tick: c.Tick, StepMillis: c.Clock.StepMillis, Clock: c.Clock,
		Rand: &Rand{}, bundle: bundle, volume: volume, blocksRevision: *c.Blocks.Revision, entities: map[contracts.EntityID]*contracts.Entity{}, nextEntity: c.NextEntity,
		Commands: NewCommandBook(DefaultCommandRetentionTicks),
	}
	// Static occupancy follows the overlay, and the index follows both it and
	// the edited chunks.
	s.static = bundle.static
	rebuilt, err := s.restoreScenery(c.Scenery)
	if err != nil {
		return nil, err
	}
	s.index = bundle.startIndex
	if len(c.Blocks.Chunks) > 0 || rebuilt {
		s.index = bundle.buildIndex(volume, s.static)
	}
	// The liquid index is the bundle's while the volume is the start's, cells
	// and bodies, and is rebuilt from the restored volume otherwise.
	liquids, frontier := bundle.liquidStart, bundle.liquidFrontier
	if len(c.Blocks.Chunks) > 0 || volume.Fingerprint() != bundle.start.Fingerprint() {
		if liquids, frontier, err = floodLiquids(volume, bundle.liquidSpecs); err != nil {
			return nil, err
		}
	}
	s.liquids = &liquidState{index: liquids.clone()}
	if err := s.Rand.UnmarshalBinary(c.RNG); err != nil {
		return nil, err
	}
	for _, e := range c.Entities {
		if err := s.Insert(e); err != nil {
			return nil, err
		}
	}
	// Format 6 saves no lips: derive them, as NewState does. Task 5's format 7
	// takes them from the checkpoint (M8).
	s.deriveLips(frontier)
	s.Commands.restore(c.Commands)
	if err := s.restoreActions(c.Actions); err != nil {
		return nil, err
	}
	return s, nil
}
