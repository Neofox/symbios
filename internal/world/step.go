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
	openingPlants []contracts.PublicPlant // From the opening soil sample through vegetation settlement only.
	Err           error                   // a system failure aborts this staged tick
	Events        []EventDraft
}

// Emit appends an event draft.
func (o *StepOutput) Emit(e EventDraft) { o.Events = append(o.Events, e) }

// System is one ordered piece of simulation logic (navigation, metabolism,
// ecology...). Systems run in registration order and must be deterministic
// functions of State. The kernel runs only Scheduled systems, each on
// its due ticks.
type System interface {
	Name() string
	Step(s *State, out *StepOutput)
}

// Scheduled is a System the Kernel can run (W1, D6). It declares the tick
// multiple it steps on, where its next step works, and its SystemSpec.
// Kernel.Step consults Cadence and Phase and steps the system only on its due
// ticks. Dirty stays declared but is not consulted: an empty Dirty cannot skip
// a liquid step, because the step moves the ledger at rest (D6).
type Scheduled interface {
	System
	// Cadence is the tick multiple the system steps on; 0 means never.
	Cadence(s *State) int
	// Dirty lists, ascending, the chunks the next step reads first.
	Dirty(s *State) []int
	// Spec declares the system's law version, phase, order, facets and
	// event types.
	Spec() SystemSpec
}

// Facet names a part of State a system reads or writes. NewKernel orders the
// systems that share a facet with a writer (D6).
type Facet string

const (
	FacetEntities     Facet = "entities"
	FacetActions      Facet = "actions"
	FacetCommands     Facet = "commands"
	FacetBlocks       Facet = "blocks"
	FacetLiquids      Facet = "liquids"
	FacetLiquidInputs Facet = "liquid_inputs"
	FacetScenery      Facet = "scenery"
	FacetRand         Facet = "rand"
	FacetWeather      Facet = "weather"
	FacetFields       Facet = "fields"
	FacetVegetation   Facet = "vegetation"
)

// SystemSpec is what a Scheduled system declares to the Kernel.
type SystemSpec struct {
	// Version is the system's law version: bump it when its outputs change.
	Version uint32
	// Phase offsets the cadence: the system steps on ticks where
	// (tick − Phase) % Cadence == 0. It lies in [0, Cadence), and is 0 for a
	// cadence of 0.
	Phase int
	// After names the systems that must run before this one. Each must be
	// listed earlier; a name absent from the list is ignored.
	After []string
	// Reads and Writes are the facets of State the system's Step reads and
	// writes.
	Reads, Writes []Facet
	// Emits lists the WorldEventPayload.Type() discriminators the system's
	// Step may draft. Drafting any other type fails the tick.
	Emits []string
}

// IsBioTick reports whether the current tick is on the biology/ecology cadence.
func (s *State) IsBioTick() bool {
	every := s.Clock.BioStepMillis / s.StepMillis
	return int64(s.Tick)%every == 0
}

// checkpoint is the serialized form of State. Version it when the shape changes.
// Pointers distinguish counters legitimately at zero from absent or null ones.
type checkpoint struct {
	Resources  []resourceCarry      `json:"resourceCarries"`
	Version    int                  `json:"version"`
	Actions    []activeAction       `json:"actions,omitempty"`
	Scenery    []sceneryState       `json:"scenery,omitempty"`
	Bundle     string               `json:"bundle"`
	Blocks     checkpointBlocks     `json:"blocks"`
	WorldID    contracts.WorldID    `json:"worldId"`
	Seed       *uint64              `json:"seed"`
	Tick       *contracts.Tick      `json:"tick"`
	Clock      contracts.ClockRules `json:"clock"`
	RNG        []byte               `json:"rng"`
	NextEntity *uint64              `json:"nextEntity"`
	Entities   []contracts.Entity   `json:"entities"`
	Commands   []CommandRecordState `json:"commands"`
	Liquids    []savedLiquid        `json:"liquids"`
	Weather    *weatherState        `json:"weather"`
	Plants     *plantState          `json:"plants"`
	Fields     *fieldRecord         `json:"fields"`
	Inputs     []LiquidInput        `json:"inputs"`
	NextBody   uint64               `json:"nextBody"`
	// Recovery metadata is excluded from the state hash.
	Schedule    []ScheduleEntry           `json:"schedule"`
	EventCursor *contracts.EventCursor    `json:"eventCursor"`
	Protocol    contracts.ProtocolVersion `json:"protocol"`
}

// CheckpointVersion is the only format the runtime reads and writes.
// Format 14 records each active dig's admitted material and each positive-rate
// node's fractional carry. Recovery requires the exact protocol, bundle and
// kernel schedule. The event cursor marks the last included event.
const CheckpointVersion = 14

type checkpointBlocks struct {
	Revision *contracts.EventCursor `json:"revision"`
	Chunks   []contracts.BlockChunk `json:"chunks"`
	Water    []contracts.WaterBody  `json:"water"`
}

// MarshalCheckpoint serializes the complete state, including RNG and pending
// commands, for atomic persistence.
func (s *State) MarshalCheckpoint() ([]byte, error) {
	if s.PlantBatchPending() {
		return nil, fmt.Errorf("world: cannot checkpoint an incomplete plant batch")
	}
	rng, err := s.Rand.MarshalBinary()
	if err != nil {
		return nil, err
	}
	c := checkpoint{
		Resources: s.resources, Version: CheckpointVersion, Bundle: s.bundle.ID(), Actions: s.actions, Scenery: s.scenery,
		Blocks:  checkpointBlocks{Revision: &s.blocksRevision, Chunks: s.volume.Diff(s.bundle.start), Water: s.volume.Water()},
		WorldID: s.WorldID, Seed: &s.Seed, Tick: &s.Tick, Clock: s.Clock,
		RNG: rng, NextEntity: &s.nextEntity, Entities: s.Entities(), Commands: s.Commands.Records(),
		Weather: s.weather, Fields: s.savedFields(), Plants: s.plants, Liquids: s.savedLiquids(), Inputs: s.liquids.inputs, NextBody: s.liquids.nextBody,
		Schedule: s.schedule, EventCursor: &s.durableCursor, Protocol: contracts.CurrentProtocolVersion,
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

var checkpointDecoders = json.WithUnmarshalers(json.JoinUnmarshalers(
	json.UnmarshalFunc(decodeCheckpointContract[contracts.ClockRules]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.ResourceNode]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.BlockChunk]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.WaterBody]),
))

// RestoreCheckpoint restores format 14 against the exact installed bundle and
// protocol. The restored state keeps the saved schedule for NewKernel to
// compare, and the durable cursor.
func RestoreCheckpoint(b []byte, bundle *Bundle) (*State, error) {
	// Read the version and protocol alone first, so an older format is named
	// rather than failing on a member this format no longer has.
	var head struct {
		Version  int                       `json:"version"`
		Protocol contracts.ProtocolVersion `json:"protocol"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return nil, fmt.Errorf("world: decode checkpoint: %w", err)
	}
	if head.Version != CheckpointVersion {
		return nil, fmt.Errorf("world: checkpoint version %d unsupported; this runtime restores version %d", head.Version, CheckpointVersion)
	}
	if head.Protocol != contracts.CurrentProtocolVersion {
		return nil, fmt.Errorf("world: checkpoint protocol %q unsupported; this runtime speaks %q", head.Protocol, contracts.CurrentProtocolVersion)
	}
	var c checkpoint
	if err := json.Unmarshal(b, &c, json.RejectUnknownMembers(true), checkpointDecoders); err != nil {
		return nil, fmt.Errorf("world: decode checkpoint: %w", err)
	}
	if bundle == nil || bundle.ID() != c.Bundle {
		return nil, fmt.Errorf("world: checkpoint requires its original bundle")
	}
	if c.Seed == nil || c.Tick == nil || c.NextEntity == nil || c.EventCursor == nil {
		return nil, fmt.Errorf("world: checkpoint requires seed, tick, nextEntity and eventCursor")
	}
	if c.Entities == nil || c.Commands == nil || c.Liquids == nil {
		return nil, fmt.Errorf("world: checkpoint requires entities, commands and liquids lists")
	}
	m := bundle.manifest
	if m.WorldID != c.WorldID || m.Clock != c.Clock || uint64(m.Seed) != *c.Seed {
		return nil, fmt.Errorf("world: checkpoint world, clock or seed differs from bundle")
	}
	if *c.Tick < 0 || int64(*c.Tick) > (1<<53-1)/c.Clock.StepMillis {
		return nil, fmt.Errorf("world: checkpoint tick %d is outside the simulated time range", *c.Tick)
	}
	if c.Schedule == nil {
		return nil, fmt.Errorf("world: checkpoint schedule is required")
	}
	if c.Inputs == nil {
		return nil, fmt.Errorf("world: checkpoint inputs are required")
	}
	if *c.EventCursor < 0 || *c.EventCursor > 1<<53-1 {
		return nil, fmt.Errorf("world: invalid checkpoint event cursor %d", *c.EventCursor)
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
		WorldID: c.WorldID, Seed: *c.Seed, Tick: *c.Tick, StepMillis: c.Clock.StepMillis, Clock: c.Clock,
		Rand: &Rand{}, bundle: bundle, volume: volume, blocksRevision: *c.Blocks.Revision, entities: map[contracts.EntityID]*contracts.Entity{}, nextEntity: *c.NextEntity,
		Commands: NewCommandBook(DefaultCommandRetentionTicks),
		schedule: c.Schedule, scheduleSaved: true, durableCursor: *c.EventCursor,
	}
	if err := s.restoreWeather(c.Weather); err != nil {
		return nil, err
	}
	// Static occupancy follows the overlay, and the index follows both it and
	// the edited chunks.
	s.static = bundle.static
	rebuilt, err := s.restoreScenery(c.Scenery)
	if err != nil {
		return nil, err
	}
	// The liquid index is the bundle's while the volume is the start's, cells
	// and bodies, and is rebuilt from the restored volume otherwise.
	liquids := bundle.liquidStart
	if len(c.Blocks.Chunks) > 0 || volume.Fingerprint() != bundle.start.Fingerprint() {
		if liquids, err = buildLiquidIndex(volume, bundle.liquidSpecs); err != nil {
			return nil, err
		}
	}
	s.liquids = newLiquidState(bundle, liquids.clone())
	if err := s.Rand.UnmarshalBinary(c.RNG); err != nil {
		return nil, err
	}
	for _, e := range c.Entities {
		if err := s.insertEntity(e); err != nil {
			return nil, err
		}
	}
	if err := s.restoreResources(c.Resources); err != nil {
		return nil, err
	}
	// The lips are the checkpoint's, not derived: the classifier depends on
	// where creatures stand (M8).
	if err := s.restoreLiquids(c.Liquids, c.Inputs, c.NextBody); err != nil {
		return nil, err
	}
	s.plants = c.Plants
	if err := s.restoreFields(c.Fields); err != nil {
		return nil, err
	}
	s.restoreExposure(c.Blocks.Chunks)
	s.index = bundle.startIndex
	if len(c.Blocks.Chunks) > 0 || rebuilt {
		s.index = bundle.buildIndex(volume, s.static)
	}
	// Pool projections used by the balance check require the stand index.
	if err := s.CheckFieldBalances(); err != nil {
		return nil, err
	}
	s.Commands.restore(c.Commands)
	if err := s.restoreActions(c.Actions); err != nil {
		return nil, err
	}
	return s, nil
}
