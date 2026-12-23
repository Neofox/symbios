package world

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// Minds law 1 (ADR 0028). A creature's mind is a program outside the world.
// The world knows one thing about it: whether it is connected. A body whose
// mind has been away for dozeAfterMillis, and whose last action has ended,
// dozes where it is until its mind connects again.
//
// A world has this door from its first tick or never. Without it, as in a
// world driven by a script, no body dozes and nothing here is saved.

// dozeAfterMillis lets a mind reconnect before its body dozes off.
const dozeAfterMillis = 5000

// ErrNoDoor: the world was not opened for minds, or has no such creature.
var ErrNoDoor = errors.New("world: no mind can connect to this creature")

// mindLink is what the world knows of a creature's mind, one per creature in
// ID order.
type mindLink struct {
	ID        c.EntityID `json:"id"`
	Connected bool       `json:"connected"`
	Since     c.Tick     `json:"since"` // when it connected or left
}

func (m *mindLink) UnmarshalJSON(data []byte) error {
	type wire mindLink
	return decodeCompleteRecord(data, (*wire)(m), "mind link")
}

// savedMinds is the door and the links behind it. Without a door it is null
// in the hash and has no links in a checkpoint.
type savedMinds struct {
	Door  bool       `json:"door"`
	Links []mindLink `json:"links"`
}

func (m *savedMinds) UnmarshalJSON(data []byte) error {
	type wire savedMinds
	return decodeCompleteRecord(data, (*wire)(m), "minds")
}

func (s *State) mindIndex(id c.EntityID) (int, bool) {
	return slices.BinarySearchFunc(s.minds, id, func(m mindLink, id c.EntityID) int { return cmp.Compare(m.ID, id) })
}

// OpenDoor lets minds connect to the creatures of a world that has not begun.
// Every mind is away until it connects. A world without a creature may have a
// door too: it runs, and waits for nobody.
func (s *State) OpenDoor() error {
	if s.Tick != 0 || s.door {
		return errors.New("world: the door for minds opens once, before the first tick")
	}
	s.door = true
	for _, id := range s.order {
		if s.entities[id].Creature != nil {
			s.linkMind(id)
		}
	}
	return nil
}

// linkMind gives a creature a link, its mind away since now.
func (s *State) linkMind(id c.EntityID) {
	i, _ := s.mindIndex(id)
	s.minds = slices.Insert(s.minds, i, mindLink{ID: id, Since: s.Tick})
}

// HasDoor reports whether minds can connect to this world's creatures.
func (s *State) HasDoor() bool { return s.door }

// HasMind reports whether a mind can connect to creature id.
func (s *State) HasMind(id c.EntityID) bool {
	_, ok := s.mindIndex(id)
	return ok
}

// mindAbsent reports whether the creature waits for its mind. In a world
// without a door every creature is free to act.
func (s *State) mindAbsent(id c.EntityID) bool {
	i, ok := s.mindIndex(id)
	return ok && !s.minds[i].Connected
}

// SetMindPresence records that a creature's mind connected or left, now. On
// connecting, a dozing body wakes. Saying what is already so changes nothing.
func (s *State) SetMindPresence(id c.EntityID, presence c.MindPresence, out *StepOutput) error {
	i, ok := s.mindIndex(id)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNoDoor, id)
	}
	connected := presence == c.MindPresenceConnected
	if s.minds[i].Connected == connected {
		return nil
	}
	s.minds[i].Connected, s.minds[i].Since = connected, s.Tick
	out.Emit(EventDraft{SubjectIDs: []c.EntityID{id}, Payload: c.WorldEventPayload{
		MindPresenceChangedEvent: &c.MindPresenceChangedEvent{CreatureID: id, Presence: presence}}})
	if body := s.entities[id].Creature; connected && body.DozingSince != nil {
		since := *body.DozingSince
		body.DozingSince = nil
		emitDoze(out, id, false, since)
	}
	return nil
}

// MindsAway marks every mind as gone. It belongs to world_started: a process
// that starts holds no connection, whatever the last one saved.
func (s *State) MindsAway() {
	for i := range s.minds {
		if s.minds[i].Connected {
			s.minds[i].Connected, s.minds[i].Since = false, s.Tick
		}
	}
}

func emitDoze(out *StepOutput, id c.EntityID, dozing bool, since c.Tick) {
	out.Emit(EventDraft{SubjectIDs: []c.EntityID{id}, Payload: c.WorldEventPayload{
		DozeChangedEvent: &c.DozeChangedEvent{CreatureID: id, Dozing: dozing, Since: since}}})
}

// busy reports whether the creature has an action, accepted or running.
func (s *State) busy(id c.EntityID) bool {
	_, ok := slices.BinarySearchFunc(s.actions, id, func(a activeAction, id c.EntityID) int { return cmp.Compare(a.CreatureID, id) })
	return ok
}

// restoreMinds checks the saved links against the restored bodies and
// actions. Behind a door each creature has a link, and without one none has.
func (s *State) restoreMinds(minds savedMinds) error {
	saved, i := minds.Links, 0
	for _, id := range s.order {
		body := s.entities[id].Creature
		if body == nil {
			continue
		}
		if !minds.Door {
			if body.DozingSince != nil {
				return fmt.Errorf("world: %s dozes in a world without a door for minds", id)
			}
			continue
		}
		if i >= len(saved) || saved[i].ID != id || saved[i].Since < 0 || saved[i].Since > s.Tick {
			return fmt.Errorf("world: checkpoint requires the mind link of %s", id)
		}
		if since := body.DozingSince; since != nil && (saved[i].Connected || *since < saved[i].Since+s.ticksFor(dozeAfterMillis) || *since > s.Tick || s.busy(id)) {
			return fmt.Errorf("world: %s cannot be dozing since tick %d", id, *since)
		}
		i++
	}
	if i != len(saved) {
		return errors.New("world: checkpoint has a mind link without a creature")
	}
	s.door, s.minds = minds.Door, slices.Clone(saved)
	return nil
}

// MindSystem puts a body to sleep that its mind has left.
type MindSystem struct{}

func (MindSystem) Name() string { return "minds" }

// Cadence is 1: a body dozes off on the exact tick its wait ends.
func (MindSystem) Cadence(*State) int { return 1 }

func (MindSystem) Dirty(*State) []int { return nil }

func (MindSystem) Spec() SystemSpec {
	return SystemSpec{Version: 1, After: []string{"animals", "workshop", "resources", "vegetation"},
		Reads: []Facet{FacetEntities, FacetActions}, Writes: []Facet{FacetEntities}, Emits: []string{"doze_changed"}}
}

func (MindSystem) Step(s *State, out *StepOutput) {
	for _, m := range s.minds {
		e := s.entities[m.ID]
		if m.Connected || e.Creature.DozingSince != nil || s.Tick < m.Since+s.ticksFor(dozeAfterMillis) || s.busy(m.ID) {
			continue
		}
		since := s.Tick
		e.Creature.DozingSince = &since
		emitDoze(out, m.ID, true, since)
	}
}
