package world

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"slices"

	"symbios/generated/go/contracts"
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

	moves      []activeMove // sorted by creature ID, including actors removed before their next tick
	terrain    *Terrain
	entities   map[contracts.EntityID]*contracts.Entity
	order      []contracts.EntityID // ascending; the only iteration order
	nextEntity uint64
	Commands   *CommandBook
}

// NewState builds a terrain-free state (legacy checkpoint format 1).
func NewState(m contracts.WorldManifest, initial []contracts.Entity) (*State, error) {
	return newState(m, initial, nil)
}

// NewStateWithTerrain binds tick-0 state to the validated static definition.
func NewStateWithTerrain(m contracts.WorldManifest, initial []contracts.Entity, terrain *Terrain) (*State, error) {
	if terrain == nil || !terrain.matchesManifest(m) {
		return nil, errors.New("world: terrain bundle does not match the world manifest")
	}
	return newState(m, initial, terrain)
}

func newState(m contracts.WorldManifest, initial []contracts.Entity, terrain *Terrain) (*State, error) {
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
		terrain:    terrain,
		entities:   map[contracts.EntityID]*contracts.Entity{},
		Commands:   NewCommandBook(DefaultCommandRetentionTicks),
	}
	for _, e := range initial {
		if err := s.Insert(e); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// SimMillis is the simulated time of the current tick.
func (s *State) SimMillis() contracts.SimMillis {
	return contracts.SimMillis(int64(s.Tick) * s.StepMillis)
}

// TimeOfDay is the fraction of the simulated day in [0, 1).
func (s *State) TimeOfDay() float64 {
	day := float64(s.Clock.DayLengthMillis)
	t := float64(s.SimMillis())/day + float64(s.Clock.StartTimeOfDay)
	return t - math.Floor(t)
}

// Insert adds an entity with an existing ID (loading world data or restoring).
func (s *State) Insert(e contracts.Entity) error {
	if _, dup := s.entities[e.ID]; dup {
		return fmt.Errorf("world: duplicate entity %s", e.ID)
	}
	if s.terrain != nil {
		if err := s.terrain.validateEntity(e); err != nil {
			return err
		}
	}
	c := copyEntity(e)
	s.entities[e.ID] = &c
	i, _ := slices.BinarySearch(s.order, e.ID)
	s.order = slices.Insert(s.order, i, e.ID)
	return nil
}

// NewEntityID returns the next deterministic ID (ent_ + zero-padded counter),
// skipping IDs already present.
func (s *State) NewEntityID() contracts.EntityID {
	for {
		s.nextEntity++
		id := contracts.EntityID(fmt.Sprintf("ent_%06d", s.nextEntity))
		if _, taken := s.entities[id]; !taken {
			return id
		}
	}
}

// Remove deletes an entity; it reports whether it existed.
func (s *State) Remove(id contracts.EntityID) bool {
	if _, ok := s.entities[id]; !ok {
		return false
	}
	delete(s.entities, id)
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

// Entities returns copies in ascending ID order (for projection).
func (s *State) Entities() []contracts.Entity {
	out := make([]contracts.Entity, 0, len(s.order))
	s.Each(func(e *contracts.Entity) { out = append(out, copyEntity(*e)) })
	return out
}

// hashDoc is the canonical form hashed for determinism checks.
type hashDoc struct {
	BookOnlyMoveIDs []contracts.CommandID `json:"bookOnlyMoveIds,omitempty"`
	Moves           []activeMove          `json:"moves,omitempty"`
	WorldID         contracts.WorldID     `json:"worldId"`
	TerrainBundle   string                `json:"terrainBundle,omitzero"`
	Tick            contracts.Tick        `json:"tick"`
	RNG             []byte                `json:"rng"`
	NextEntity      uint64                `json:"nextEntity"`
	Entities        []contracts.Entity    `json:"entities"`
	Commands        []CommandRecordState  `json:"commands"`
}

// Hash returns a stable digest of the complete state. Equal hashes after the
// same inputs are the determinism acceptance criterion.
func (s *State) Hash() (string, error) {
	rng, err := s.Rand.MarshalBinary()
	if err != nil {
		return "", err
	}
	doc := hashDoc{Moves: s.moves, WorldID: s.WorldID, Tick: s.Tick, RNG: rng, NextEntity: s.nextEntity, Entities: s.Entities(), Commands: s.Commands.Records()}
	if len(s.moves) != 0 {
		doc.BookOnlyMoveIDs = s.Commands.bookOnlyMoveIDs()
	}
	if s.terrain != nil {
		doc.TerrainBundle = s.terrain.BundleID()
	}
	b, err := json.Marshal(doc, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
