package world

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// State is the complete authoritative world state. Everything that influences
// future steps lives here so a checkpoint of State (plus the command book) is
// sufficient to resume.
type State struct {
	WorldID    contracts.WorldID
	Seed       uint64
	Tick       contracts.Tick
	StepMillis int64
	Clock      contracts.ClockRules
	Rand       *Rand

	resources      []resourceCarry
	animals        []animalMind // one per animal, in ID order
	door           bool         // minds can connect (OpenDoor)
	minds          []mindLink   // behind a door one per creature, in ID order
	letters        savedLetters
	finds          *findState     // nil in a world without rules for them
	dueJobs        []jobDeadline  // derived from running entity jobs, by due tick then station ID
	actions        []activeAction // sorted by creature ID, including actors removed before their next tick
	bundle         *Bundle
	index          []*standPage
	exposure       []*cellBits    // derived diggable faces, shared until a solid edit
	static         []*cellBits    // walking-blocking scenery per chunk: the bundle's, less cleared props; copy-on-write
	ice            []*cellBits    // derived ice cells per chunk (liquids law 9), nil without any; copy-on-write
	scenery        []sceneryState // the scenery overlay, sorted by ID; copy-on-write
	indexUpdates   int
	volume         *blocks.Volume
	liquids        *liquidState  // the liquid index, derived from the volume and shared copy-on-write, and the liquids' saved state
	weather        *weatherState // immutable between samples, shared by staged clones
	plants         *plantState
	fields         *fieldState // sparse soil and bed balances, shared copy-on-write
	waterWrites    int         // body list writes, which tests count: a steady state makes none
	blocksRevision contracts.EventCursor
	plantBatch     plantBatch
	entities       map[contracts.EntityID]*contracts.Entity
	order          []contracts.EntityID // ascending; the only iteration order
	nextEntity     uint64
	Commands       *CommandBook

	fingerprintTerrain, publicFingerprint string

	// uncovered lists the patches a dig deleted, by taking their last
	// support, while they had a published snow level. The dig publishes
	// them at level 0 in its own step (emitUncovered), so the list is
	// empty between ticks and never saved.
	uncovered []patchKey

	// schedule is the kernel's schedule: the one NewKernel last bound, or the
	// one RestoreCheckpoint loaded. scheduleSaved marks a restored
	// schedule, which NewKernel must match (D8). durableCursor is the last seq
	// whose effects the state includes. The checkpoint saves all three; the
	// hash covers none.
	schedule      []ScheduleEntry
	scheduleSaved bool
	durableCursor contracts.EventCursor
}

// SetDurableCursor records the last event seq whose effects s includes, for
// the next checkpoint. It does not change the hash.
func (s *State) SetDurableCursor(c contracts.EventCursor) { s.durableCursor = c }

// DurableCursor is the cursor SetDurableCursor recorded or the checkpoint
// carried.
func (s *State) DurableCursor() contracts.EventCursor { return s.durableCursor }

// NewState creates tick zero from an installed bundle.
func NewState(bundle *Bundle, initial []contracts.Entity) (*State, error) {
	if bundle == nil || bundle.start == nil {
		return nil, errors.New("world: a block bundle is required")
	}
	m := bundle.manifest
	if m.Clock.StepMillis <= 0 || m.Clock.BioStepMillis%m.Clock.StepMillis != 0 {
		return nil, errors.New("world: bioStepMillis must be a positive multiple of stepMillis")
	}
	if m.Seed < 0 {
		return nil, errors.New("world: negative seed")
	}
	s := &State{
		WorldID:    m.WorldID,
		Seed:       uint64(m.Seed),
		StepMillis: m.Clock.StepMillis,
		Clock:      m.Clock,
		Rand:       NewRand(uint64(m.Seed)),
		bundle:     bundle, volume: bundle.start.Clone(), index: bundle.startIndex, exposure: bundle.startExposure, static: bundle.static,
		liquids:  newLiquidState(bundle, bundle.liquidStart.clone()),
		entities: map[contracts.EntityID]*contracts.Entity{},
		letters:  savedLetters{Next: 1, Letters: []contracts.Letter{}},
		Commands: NewCommandBook(DefaultCommandRetentionTicks),
	}
	s.initWeather()
	s.initFinds()
	// A water marker names a body of the starting export. Restores insert
	// entities against edited volumes, so only this opening load checks.
	startBodies := map[contracts.WaterBodyID]bool{}
	for _, wb := range bundle.start.Water() {
		startBodies[wb.ID] = true
	}
	for _, e := range initial {
		if e.WaterBodyID != nil && !startBodies[*e.WaterBodyID] {
			return nil, fmt.Errorf("world: water marker %s names body %s, which the export lacks", e.ID, *e.WaterBodyID)
		}
		if e.Creature != nil && e.Creature.Asleep {
			return nil, fmt.Errorf("world: initial creature %s is asleep", e.ID)
		}
		if e.Creature != nil && e.Creature.DozingSince != nil {
			return nil, fmt.Errorf("world: initial creature %s is dozing", e.ID)
		}
		if e.Creature != nil && e.Activity != nil {
			return nil, fmt.Errorf("world: initial creature %s has an activity", e.ID)
		}
		if e.Job != nil {
			return nil, fmt.Errorf("world: initial entity %s carries a station job", e.ID)
		}
		if err := s.insertEntity(e); err != nil {
			return nil, err
		}
		if e.Kind == contracts.EntityKindAnimal {
			s.addAnimal(&e)
		}
	}
	// Count the opening inventory as part of initial water storage.
	s.initFields()
	if err := s.initIce(); err != nil {
		return nil, err
	}
	if err := s.initResources(); err != nil {
		return nil, err
	}
	if err := s.initPlants(); err != nil {
		return nil, err
	}
	if err := s.validatePlacements(); err != nil {
		return nil, err
	}
	// A creature in a frontier cell makes it wait, not a lip, so the lips
	// follow the entities.
	s.deriveLips(bundle.liquidFrontier)
	return s, nil
}

// SimMillis is the simulated time of the current tick.
func (s *State) SimMillis() contracts.SimMillis {
	return contracts.SimMillis(int64(s.Tick) * s.StepMillis)
}

// TimeOfDay is the fraction of the simulated day in [0, 1).
func (s *State) TimeOfDay() float64 {
	_, fraction := s.calendarDayAt(s.Tick)
	return fraction
}

// Insert requires an explicit founder for new named flora.
func (s *State) Insert(e contracts.Entity) error {
	if e.Creature != nil && e.Creature.Asleep {
		return fmt.Errorf("world: cannot insert asleep creature %s", e.ID)
	}
	if e.Creature != nil && e.Creature.DozingSince != nil {
		return fmt.Errorf("world: cannot insert dozing creature %s", e.ID)
	}
	if e.Creature != nil && e.Activity != nil {
		return fmt.Errorf("world: cannot insert creature %s with an activity", e.ID)
	}
	if itemCount(e.Inventory, waterItem) != 0 {
		return fmt.Errorf("world: cannot insert raw water on %s", e.ID)
	}
	if e.Job != nil {
		return fmt.Errorf("world: cannot insert station job on %s", e.ID)
	}
	if e.PlacedItemType != nil && !s.roomForObject(*e.PlacedItemType, s.stationCount()) {
		return fmt.Errorf("world: no room for %s", e.ID)
	}
	if err := s.checkPlaced(e); err != nil {
		return err
	}
	if e.Kind != contracts.EntityKindFlora {
		if e.PlacedItemType == nil {
			box, creature, err := s.obstacleBox(&e)
			if err != nil {
				return err
			}
			if s.intersectsPlaced(box, creature) {
				return fmt.Errorf("world: %s overlaps a placed object", e.ID)
			}
		}
		rate, err := s.bundle.resourceRate(&e)
		if err != nil {
			return err
		}
		if err := s.insertEntity(e); err != nil {
			return err
		}
		if e.Kind == contracts.EntityKindAnimal {
			s.addAnimal(&e)
		}
		if e.Creature != nil && s.door {
			s.linkMind(e.ID)
		}
		if rate > 0 {
			i, _ := s.resourceIndex(e.ID)
			s.resources = slices.Insert(s.resources, i, resourceCarry{ID: e.ID, rateMilli: rate})
		}
		return nil
	}
	p, err := s.namedPlant(&e)
	if err != nil {
		return err
	}
	// As at opening and restore, the full rotated stem must fit. Use the
	// incoming pivot because the entity is not yet in the state.
	sp := s.bundle.species[p.Species]
	box := s.stageBox(e.Transform.Position, p.Support, p.Rotation, p.AssetID, sp.stages[p.Stage])
	if len(s.plants.Records) >= 32768 || slices.ContainsFunc(s.plantSpace().boxes, box.intersects) || s.intersectsPlaced(box, false) {
		return fmt.Errorf("world: no stem space for %s", e.ID)
	}
	added := plantStock{s.plants.AddedMass, s.plants.AddedNutrients}
	if err := added.addRecord(sp, p); err != nil {
		return err
	}
	room := s.plantRoom()
	if added.mass-s.plants.AddedMass > room.mass || added.nutrients-s.plants.AddedNutrients > room.nutrients {
		return fmt.Errorf("world: plant stock overflow inserting %s", e.ID)
	}
	pools := s.plants.pools
	if err := pools.record(sp, p, 1); err != nil {
		return err
	}
	if err := s.insertEntity(e); err != nil {
		return err
	}
	s.plants.pools = pools
	s.plants.AddedMass, s.plants.AddedNutrients = added.mass, added.nutrients
	p.projectEntity(s.entities[e.ID], sp)
	i, _ := s.plants.index(p.ID)
	s.plants.detach()
	s.plants.Records = slices.Insert(s.plants.Records, i, p)
	s.invalidateProjection()
	return nil
}

// A restore loads the matching saved roots after it verifies the entities.
func (s *State) insertEntity(e contracts.Entity) error {
	if len(s.order) >= maxEntities {
		return fmt.Errorf("world: entity limit reached")
	}
	if _, dup := s.entities[e.ID]; dup {
		return fmt.Errorf("world: duplicate entity %s", e.ID)
	}
	// At restore the named owner has not been loaded yet. Check its
	// stage at the supplied pivot, never the visual asset's larger box.
	if e.Kind == contracts.EntityKindFlora {
		f := s.bundle.founders[contracts.PlantKey(e.ID)]
		if f == nil {
			return fmt.Errorf("world: missing founder %s", e.ID)
		}
		stage := f.Stage
		if e.Growth != nil {
			stage = e.Growth.Stage
		}
		st := s.bundle.species[f.Species].stages[stage]
		support, err := plantSupport(s.volume.Spec(), e.Transform.Position)
		if err != nil || support != f.Support || st == nil || !slices.Contains(st.Assets, e.AssetID) || e.Construction != nil {
			return fmt.Errorf("world: invalid flora entity %s", e.ID)
		}
		box := s.stageBox(e.Transform.Position, support, plantRotation(&e), e.AssetID, st)
		if !s.volume.Inside(box.min.X, box.min.Y, box.min.Z) || !s.volume.Inside(box.max.X, box.max.Y, box.max.Z) {
			return fmt.Errorf("world: plant %s footprint outside block volume", e.ID)
		}
	} else if _, err := s.bundle.entityBox(e); err != nil {
		return fmt.Errorf("world: entity %s: %w", e.ID, err)
	}
	if err := s.bundle.checkAnimal(&e); err != nil {
		return fmt.Errorf("world: entity %s: %w", e.ID, err)
	}
	if err := s.bundle.checkRestoration(&e); err != nil {
		return err
	}
	if err := s.bundle.checkTrade(&e); err != nil {
		return err
	}
	if err := s.bundle.checkWear(e.Creature); err != nil {
		return err
	}
	if s.bundle.slotsOf(&e) == 0 { // a container is checked with its placement
		if err := s.bundle.checkInventory(e); err != nil {
			return fmt.Errorf("world: entity %s: %w", e.ID, err)
		}
	}
	c := copyEntity(e)
	s.entities[e.ID] = &c
	i, _ := slices.BinarySearch(s.order, e.ID)
	s.order = slices.Insert(s.order, i, e.ID)
	return nil
}

// NewEntityID returns the next deterministic ID (ent_ + zero-padded counter),
// skipping live entities and retired plant founders. Exhaustion returns the
// empty ID without wrapping.
func (s *State) NewEntityID() contracts.EntityID {
	id, next := s.freeEntityID()
	s.nextEntity = next
	return id
}

func (s *State) freeEntityID() (contracts.EntityID, uint64) {
	for n := s.nextEntity; n < ^uint64(0); {
		n++
		id := contracts.EntityID(fmt.Sprintf("ent_%06d", n))
		if _, taken := s.entities[id]; !taken && s.bundle.founders[contracts.PlantKey(id)] == nil {
			return id, n
		}
	}
	return "", s.nextEntity
}

// retireEntityID keeps the counter from issuing a removed ID again.
// freeEntityID skips only live IDs, so an object numbered above the counter,
// such as an opening object, would come back once picked up. If the removed
// ordinal is above the counter, the counter becomes that ordinal. Only
// pick_up calls it: other removals keep their law's counter.
func (s *State) retireEntityID(id contracts.EntityID) {
	digits, ok := strings.CutPrefix(string(id), "ent_")
	n, err := strconv.ParseUint(digits, 10, 64)
	if ok && err == nil && fmt.Sprintf("ent_%06d", n) == string(id) && n > s.nextEntity {
		s.nextEntity = n
	}
}

// Remove preserves carried water, paid batches and active reservations.
func (s *State) Remove(id contracts.EntityID) bool {
	e := s.entities[id]
	if e == nil || e.Job != nil || itemCount(e.Inventory, waterItem) != 0 {
		return false
	}
	if e.PlacedItemType != nil {
		for _, a := range s.actions {
			if station := s.reservedStation(a); station != nil && *station == id {
				return false
			}
		}
	}
	// Explicit entity removal takes the remaining reserves out of the world.
	if p, ok := s.plant(contracts.PlantKey(id)); ok {
		exported := plantStock{s.plants.ExportedMass, s.plants.ExportedNutrients}
		if err := exported.addRecord(s.bundle.species[p.Species], *p); err != nil {
			return false
		}
		pools := s.plants.pools
		if pools.record(s.bundle.species[p.Species], *p, -1) != nil {
			return false
		}
		s.plants.pools = pools
		s.plants.RemovedMass += exported.mass - s.plants.ExportedMass
		s.plants.RemovedNutrients += exported.nutrients - s.plants.ExportedNutrients
		s.plants.ExportedMass, s.plants.ExportedNutrients = exported.mass, exported.nutrients
	}
	if i, ok := s.resourceIndex(id); ok {
		s.resources = slices.Delete(s.resources, i, i+1)
	}
	if i, ok := s.animalIndex(id); ok {
		s.animals = slices.Delete(s.animals, i, i+1)
	}
	if i, ok := s.mindIndex(id); ok {
		s.minds = slices.Delete(s.minds, i, i+1)
	}
	delete(s.entities, id)
	s.removePlant(contracts.PlantKey(id))
	i, _ := slices.BinarySearch(s.order, id)
	s.order = slices.Delete(s.order, i, i+1)
	return true
}

// Entity returns the live entity for mutation by systems, or nil.
func (s *State) Entity(id contracts.EntityID) *contracts.Entity { return s.entities[id] }

// Each visits entities in ascending ID order.
func (s *State) Each(fn func(*contracts.Entity)) {
	for _, id := range s.order {
		fn(s.entities[id])
	}
}

// The named entity is a view of the owner. Never trust a stale stage or
// quantity in the presentation components when projecting a snapshot.
func (s *State) projectedEntity(e *contracts.Entity) contracts.Entity {
	out := copyEntity(*e)
	if e.Kind == contracts.EntityKindFlora {
		if p, ok := s.plant(contracts.PlantKey(e.ID)); ok {
			p.projectEntity(&out, s.bundle.species[p.Species])
		}
	}
	return out
}

// Entities returns copies in ascending ID order (for projection).
func (s *State) Entities() []contracts.Entity {
	out := make([]contracts.Entity, 0, len(s.order))
	s.Each(func(e *contracts.Entity) { out = append(out, s.projectedEntity(e)) })
	return out
}

// hashDoc is the canonical form hashed for determinism checks.
type hashDoc struct {
	Resources  []resourceCarry      `json:"resourceCarries"`
	Animals    []animalMind         `json:"animals,omitempty"`
	Minds      *savedMinds          `json:"minds,omitempty"`
	Letters    *savedLetters        `json:"letters,omitempty"`
	Finds      *findState           `json:"finds,omitempty"`
	Actions    []activeAction       `json:"actions,omitempty"`
	Scenery    []sceneryState       `json:"scenery,omitempty"`
	WorldID    contracts.WorldID    `json:"worldId"`
	Bundle     string               `json:"bundle"`
	Blocks     blockHash            `json:"blocks"`
	Tick       contracts.Tick       `json:"tick"`
	RNG        []byte               `json:"rng"`
	NextEntity uint64               `json:"nextEntity"`
	Entities   []contracts.Entity   `json:"entities"`
	Commands   []CommandRecordState `json:"commands"`
	Liquids    []savedLiquid        `json:"liquids"`
	Weather    *weatherState        `json:"weather"`
	Plants     *plantState          `json:"plants"`
	Fields     *fieldRecord         `json:"fields"`
	Inputs     []LiquidInput        `json:"inputs"`
	NextBody   uint64               `json:"nextBody"`
}

// Hash returns a stable digest of the complete state. Equal hashes after the
// same inputs are the determinism acceptance criterion.
func (s *State) Hash() (string, error) {
	rng, err := s.Rand.MarshalBinary()
	if err != nil {
		return "", err
	}
	doc := hashDoc{Animals: s.animals, Resources: s.resources, Actions: s.actions, Scenery: s.scenery, WorldID: s.WorldID, Tick: s.Tick, RNG: rng, NextEntity: s.nextEntity, Entities: s.Entities(), Commands: s.Commands.Records(),
		Weather: s.weather, Fields: s.savedFields(), Plants: s.plants, Liquids: s.savedLiquids(), Inputs: s.liquids.inputs, NextBody: s.liquids.nextBody}
	if s.door {
		doc.Minds = &savedMinds{s.door, s.minds}
	}
	if s.letters.Next > 1 {
		doc.Letters = &s.letters
	}
	if s.finds != nil && s.finds.Next > 0 {
		doc.Finds = s.finds
	}
	doc.Bundle = s.bundle.ID()
	doc.Blocks = blockHash{Fingerprint: s.BlocksFingerprint(), Revision: s.BlocksRevision()}
	for i := 0; i < s.volume.ChunkCount(); i++ {
		if r := s.volume.ChunkRevision(i); r != 0 {
			doc.Blocks.Revisions = append(doc.Blocks.Revisions, [2]int64{int64(i), int64(r)})
		}
	}
	b, err := json.Marshal(doc, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

type blockHash struct {
	Fingerprint string                `json:"fingerprint"`
	Revision    contracts.EventCursor `json:"revision"`
	Revisions   [][2]int64            `json:"revisions"`
}

func (s *State) BlocksRevision() contracts.EventCursor { return s.blocksRevision }

// invalidateProjection expires the cached summary on any prop or plant write.
// Terrain writes are detected independently via the volume's digest.
func (s *State) invalidateProjection() {
	s.publicFingerprint = ""
	if s.plants != nil {
		s.plants.space, s.plants.mask = nil, nil
	}
}

func (s *State) BlocksFingerprint() string {
	terrain := s.volume.Fingerprint()
	if s.publicFingerprint == "" || s.fingerprintTerrain != terrain {
		s.publicFingerprint = s.volume.PublicFingerprint(s.props(), s.publicPlants(), s.snowCover())
		s.fingerprintTerrain = terrain
	}
	return s.publicFingerprint
}

func (s *State) BlockChunks(indices []int) ([]contracts.BlockChunk, error) {
	return s.volume.Chunks(indices)
}

// BlockWorld projects a detached download of the volume. The runtime stamps its
// committed cursor and epoch while it holds the same lock used for ticks.
func (s *State) BlockWorld(indices []int) (contracts.BlockWorld, error) {
	chunks, err := s.BlockChunks(indices)
	if err != nil {
		return contracts.BlockWorld{}, err
	}
	return contracts.BlockWorld{
		Format: 3, Plants: s.publicPlants(), WorldID: s.WorldID, Volume: s.volume.Spec(), Materials: s.volume.Materials(),
		Chunks: chunks, Water: s.volume.Water(), Props: s.props(), Snow: s.snowCover(),
		ScatterSeed: s.bundle.scatterSeed, Fingerprint: s.BlocksFingerprint(),
	}, nil
}

func (s *State) setChunkRevision(i int, rev contracts.EventCursor) { s.volume.SetChunkRevision(i, rev) }
func (s *State) setBlocksRevision(rev contracts.EventCursor)       { s.blocksRevision = rev }

// StampBlocks records that the event log committed e as seq. The seq becomes
// the revision of every chunk e lists. Only a final part advances the
// summary. Scenery-only edits leave chunk revisions alone. The runtime
// calls it on the state it is about to install, after the log assigned the
// seq. A seq that does not move the summary forward, or a chunk outside the
// volume, is an error that changes nothing.
func (s *State) StampBlocks(seq contracts.EventSeq, e *contracts.BlocksChangedEvent) error {
	if e == nil {
		return errors.New("world: no blocks_changed event to stamp")
	}
	rev := contracts.EventCursor(seq)
	if rev <= s.blocksRevision {
		return fmt.Errorf("world: blocks_changed seq %d is not above the block revision %d", seq, s.blocksRevision)
	}
	if e.Plants != nil || e.Cause == contracts.BlockChangeCauseVegetation || e.Cause == contracts.BlockChangeCauseEat || s.PlantBatchPending() {
		if err := s.stampPlantPart(seq, e); err != nil {
			return err
		}
		if s.PlantBatchPending() {
			return nil
		}
	}
	n := int64(s.volume.ChunkCount())
	for _, ch := range e.Chunks {
		if ch.C < 0 || ch.C >= n {
			return fmt.Errorf("world: blocks_changed seq %d names chunk %d outside 0..%d", seq, ch.C, n-1)
		}
	}
	for _, ch := range e.Chunks {
		s.setChunkRevision(int(ch.C), rev)
		delete(s.liquids.unstampedExports, int(ch.C))
	}
	s.setBlocksRevision(rev)
	return nil
}

// StampSnow records that the event log committed a snow_cover_changed event as
// seq. The world fingerprint hashes the snow cover, so the seq becomes the
// summary's revision. The event changes no cell, so chunk revisions stay. A seq
// that does not move the summary forward, or one inside a plant batch, is an
// error that changes nothing.
func (s *State) StampSnow(seq contracts.EventSeq) error {
	rev := contracts.EventCursor(seq)
	if rev <= s.blocksRevision {
		return fmt.Errorf("world: snow_cover_changed seq %d is not above the block revision %d", seq, s.blocksRevision)
	}
	if s.PlantBatchPending() {
		return fmt.Errorf("world: snow_cover_changed seq %d inside a plant batch", seq)
	}
	s.setBlocksRevision(rev)
	return nil
}

func (s *State) BlockSummary() contracts.BlockSummary {
	return contracts.BlockSummary{Revision: s.BlocksRevision(), Fingerprint: s.BlocksFingerprint()}
}
