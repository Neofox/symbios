package world

import (
	"bytes"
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

// CheckpointVersion is the only private save format the runtime reads and
// writes. Protocol and kernel laws are pinned separately in the header.
const CheckpointVersion = envelopeVersion

// JSON sections are decoded independently, directly from the saved bytes.
// Fields and plants follow in their own binary sections.
type checkpoint struct {
	checkpointHeader
	WorldID    contracts.WorldID
	Seed       uint64
	Clock      contracts.ClockRules
	RNG        []byte
	NextEntity uint64
	Entities   []contracts.Entity
	Commands   []CommandRecordState
	Actions    []activeAction
	Scenery    []sceneryState
	Resources  []resourceCarry
	Blocks     checkpointBlocks
	Liquids    []savedLiquid
	Inputs     []LiquidInput
	NextBody   uint64
	Weather    *weatherState
	Animals    []animalMind
	Minds      savedMinds
	Letters    savedLetters
	Finds      savedFinds
}

type jsonSection struct {
	tag   byte
	value any
}

func (c *checkpoint) jsonSections() []jsonSection {
	return []jsonSection{
		{tagWorldID, &c.WorldID},
		{tagSeed, &c.Seed},
		{tagClock, &c.Clock},
		{tagRNG, &c.RNG},
		{tagNextEntity, &c.NextEntity},
		{tagEntities, &c.Entities},
		{tagCommands, &c.Commands},
		{tagActions, &c.Actions},
		{tagScenery, &c.Scenery},
		{tagResources, &c.Resources},
		{tagBlocks, &c.Blocks},
		{tagLiquids, &c.Liquids},
		{tagInputs, &c.Inputs},
		{tagNextBody, &c.NextBody},
		{tagWeather, &c.Weather},
		{tagAnimals, &c.Animals},
		{tagMinds, &c.Minds},
		{tagLetters, &c.Letters},
		{tagFinds, &c.Finds},
	}
}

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
	if len(s.uncovered) > 0 {
		return nil, fmt.Errorf("world: cannot checkpoint with %d uncovered snow patches unpublished", len(s.uncovered))
	}
	rng, err := s.Rand.MarshalBinary()
	if err != nil {
		return nil, err
	}
	c := checkpoint{
		checkpointHeader: checkpointHeader{Version: CheckpointVersion, Bundle: s.bundle.ID(), Tick: s.Tick,
			Schedule: s.schedule, EventCursor: s.durableCursor, Protocol: contracts.CurrentProtocolVersion},
		Animals: s.animals, Minds: savedMinds{s.door, s.minds}, Letters: s.letters, Finds: s.savedFinds(), Resources: s.resources, Actions: s.actions, Scenery: s.scenery,
		Blocks:  checkpointBlocks{Revision: &s.blocksRevision, Chunks: s.volume.Diff(s.bundle.start), Water: s.volume.Water()},
		WorldID: s.WorldID, Seed: s.Seed, Clock: s.Clock, RNG: rng, NextEntity: s.nextEntity, Entities: s.Entities(), Commands: s.Commands.Records(),
		Weather: s.weather, Liquids: s.savedLiquids(), Inputs: s.liquids.inputs, NextBody: s.liquids.nextBody,
	}
	sections := make([]section, 0, len(envelopeTags))
	budget := newCheckpointJSONBudget(s.bundle)
	for _, part := range c.jsonSections() {
		b, err := json.Marshal(part.value, json.Deterministic(true))
		if err != nil {
			return nil, fmt.Errorf("world: encode checkpoint %s: %w", sectionNames[part.tag], err)
		}
		if err := budget.check(part.tag, b); err != nil {
			return nil, fmt.Errorf("world: encode checkpoint %s: %w", sectionNames[part.tag], err)
		}
		sections = append(sections, section{part.tag, b})
	}
	fields, err := encodeFields(s.savedFields(), s)
	if err != nil {
		return nil, fmt.Errorf("world: encode checkpoint fields: %w", err)
	}
	plants, err := encodePlants(s.plants, s)
	if err != nil {
		return nil, fmt.Errorf("world: encode checkpoint plants: %w", err)
	}
	sections = append(sections, section{tagFields, fields}, section{tagPlants, plants})
	return encodeEnvelopeForBundle(c.checkpointHeader, sections, s.bundle)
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
	json.UnmarshalFunc(decodeCheckpointContract[contracts.Vec3]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.ClockRules]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.Entity]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.ActionCommand]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.ActionOutcome]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.BlockChunk]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.WaterBody]),
	json.UnmarshalFunc(decodeCheckpointContract[contracts.WaterSource]),
))

// RestoreCheckpoint restores format 23 against the exact installed bundle and
// protocol. The restored state keeps the saved schedule for NewKernel to
// compare, and the durable cursor.
func RestoreCheckpoint(b []byte, bundle *Bundle) (*State, error) {
	h, parts, err := decodeEnvelopeForBundle(b, bundle)
	if err != nil {
		return nil, err
	}
	c := checkpoint{checkpointHeader: h}
	budget := newCheckpointJSONBudget(bundle)
	for _, part := range c.jsonSections() {
		data := parts[part.tag]
		if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
			return nil, fmt.Errorf("world: checkpoint %s is required", sectionNames[part.tag])
		}
		if err := budget.check(part.tag, data); err != nil {
			return nil, fmt.Errorf("world: decode checkpoint %s: %w", sectionNames[part.tag], err)
		}
		if err := json.Unmarshal(data, part.value, json.RejectUnknownMembers(true), checkpointDecoders); err != nil {
			return nil, fmt.Errorf("world: decode checkpoint %s: %w", sectionNames[part.tag], err)
		}
	}
	m := bundle.manifest
	if m.WorldID != c.WorldID || m.Clock != c.Clock || uint64(m.Seed) != c.Seed {
		return nil, fmt.Errorf("world: checkpoint world, clock or seed differs from bundle")
	}
	if c.Tick < 0 || int64(c.Tick) > (1<<53-1)/c.Clock.StepMillis {
		return nil, fmt.Errorf("world: checkpoint tick %d is outside the simulated time range", c.Tick)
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
		schedule: c.Schedule, scheduleSaved: true, durableCursor: c.EventCursor,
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
	if err := s.restoreAnimals(c.Animals); err != nil {
		return nil, err
	}
	// The lips are the checkpoint's, not derived: the classifier depends on
	// where creatures stand (M8).
	if err := s.restoreLiquids(c.Liquids, c.Inputs, c.NextBody); err != nil {
		return nil, err
	}
	fields, err := decodeFields(parts[tagFields], s)
	if err != nil {
		return nil, fmt.Errorf("world: decode checkpoint fields: %w", err)
	}
	s.plants, err = decodePlants(parts[tagPlants], s)
	if err != nil {
		return nil, fmt.Errorf("world: decode checkpoint plants: %w", err)
	}
	if err := s.restoreFields(fields); err != nil {
		return nil, err
	}
	if err := s.validatePlacements(); err != nil {
		return nil, err
	}
	s.restoreExposure(c.Blocks.Chunks)
	// The ice is derived from the restored bodies and their ice state, never
	// saved: a still pond that froze has no edited chunk.
	s.ice = s.deriveIce()
	s.index = bundle.startIndex
	if len(c.Blocks.Chunks) > 0 || rebuilt || s.ice != nil {
		s.index = bundle.buildIndex(volume, s.static, s.ice)
	}
	// Recount carried water after inventory validation and the liquid and
	// field restores. Pool projections also require the stand index.
	if err := s.CheckFieldBalances(); err != nil {
		return nil, err
	}
	for _, record := range c.Commands {
		if record.Command.CommandID == "" || record.Command.CommandID != record.Outcome.CommandID {
			return nil, fmt.Errorf("world: missing or inconsistent checkpoint command or outcome")
		}
	}
	s.Commands.restore(c.Commands)
	// Validate jobs before reservations. An in-flight collection must
	// match a verified ready batch, including its original due tick.
	if err := s.restoreJobs(); err != nil {
		return nil, err
	}
	if err := s.restoreActions(c.Actions); err != nil {
		return nil, err
	}
	if err := s.restoreMinds(c.Minds); err != nil {
		return nil, err
	}
	if err := s.restoreLetters(c.Letters); err != nil {
		return nil, err
	}
	if err := s.restoreFinds(c.Finds); err != nil {
		return nil, err
	}
	return s, nil
}
