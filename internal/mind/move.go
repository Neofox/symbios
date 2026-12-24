package mind

import (
	"maps"
	"slices"

	"symbios/generated/go/contracts"
)

// When the world starts over (C14), the creature stays itself. Its new body wakes
// on a fresh island with the opening pack. It keeps its name, character, skills,
// memories, works and letters, and it knows what has happened. What it built or
// carried is gone, and of what it knew it is no longer sure. It moves only when
// Jérôme says so: until then the mind stays away, and the new body dozes.

// Its life goes on counting while the world's clock begins anew. Ahead is by how
// much: a whole number of days, so that morning is morning. Ticks inside the mind
// are its own. They are turned round where the world's words come in and where
// its own go out.

// moves leaves the world that is no more.
func (m *Mind) moves() {
	m.Moving, m.Beginning, m.Epoch, m.Cursor = true, nil, "", 0
	m.Connected, m.Looking = false, false
	m.Doing, m.Leaves, m.Twice, m.View, m.Still = nil, nil, "", nil, 0
	m.Known.leave()

	in := &m.Inner
	for i := range in.Songs {
		in.Songs[i].OnIsland = false
	}
	in.Steps, in.Stuck, in.Bell, in.Vain, in.Urged = []Step{}, false, false, 0, true
	if in.Project != nil && in.Project.Building != nil {
		// The drawing it still has in its head.
		in.Project.Building = &Building{Blocks: in.Project.Building.Blocks, Layers: in.Project.Building.Layers}
	}
	in.News = []string{"You fell asleep, and woke up on another island. It looks like the one you know, with the same hills and the same cottage, but nothing that you built, planted or carried is here, and nobody remembers you. You remember everything."}
	m.Known.remember(Moment{Tick: m.Tick, Verb: "moved", Came: Good, Weight: 1000})
	if a := m.Thinking.Asking; a != nil {
		m.Thinking.Asking = nil // an answer about the old island would come too late
	}
}

// arrives sets its clock, once the new world has told its own.
func (m *Mind) arrives(now contracts.Tick) {
	day := m.ticks(dayMillis)
	m.Ahead = (m.Tick/day + 1) * day
	m.Moving, m.Tick, m.SavedTick = false, now+m.Ahead, 0
}

// leave makes it doubt what may be different now, and forget what cannot be there.
func (k *Known) leave() {
	maps.DeleteFunc(k.Places, func(_ string, p *Place) bool { return p.Own || p.Moves || p.Gives != nil })
	for _, p := range k.Places { // in any order: each is changed by itself
		p.Before, p.Picked, p.PickedItem, p.Bared, p.Failed = true, 0, "", false, false
		p.Box, p.Inside, p.Store, p.Room, p.Read = false, false, nil, 0, false
		p.Stage, p.Stages, p.Wants, p.Hint = 0, 0, nil, ""
	}
	for _, r := range k.Rules {
		r.Right = min(r.Right, 2) // it holds again after it was right once more
	}
	for _, s := range k.Skills {
		s.Worked = min(s.Worked, 1)
	}
	k.Jobs, k.Been, k.Avoid = map[string]*Job{}, map[string]contracts.Tick{}, map[string]contracts.Tick{}
	k.Built, k.Scaffold, k.Plan, k.Beside, k.Hoped, k.Walled, k.Charts = nil, nil, nil, "", false, 0, nil
	k.Unsaved, k.Doubted = []glimpse{}, []glimpse{}
}

// hither turns the ticks of what the world says into its own.
func (m *Mind) hither(r contracts.MindReply) contracts.MindReply {
	if m.Ahead == 0 {
		return r
	}
	shift := func(at *contracts.Tick) *contracts.Tick {
		if at == nil {
			return nil
		}
		return new(*at + m.Ahead)
	}
	switch {
	case r.MindWelcome != nil:
		w := *r.MindWelcome
		w.Tick, w.SavedTick = w.Tick+m.Ahead, w.SavedTick+m.Ahead
		r.MindWelcome = &w
	case r.MindSeen != nil:
		s := *r.MindSeen
		s.SavedTick, s.Observation.Tick = s.SavedTick+m.Ahead, s.Observation.Tick+m.Ahead
		r.MindSeen = &s
	case r.MindHeard != nil:
		h := *r.MindHeard
		h.Tick, h.SavedTick, h.Events = h.Tick+m.Ahead, h.SavedTick+m.Ahead, slices.Clone(h.Events)
		for i := range h.Events {
			e := &h.Events[i]
			e.Tick += m.Ahead
			if p := e.Payload.WorldStartedEvent; p != nil {
				p := *p
				p.RestoredFromTick, e.Payload.WorldStartedEvent = shift(p.RestoredFromTick), &p
			}
			if p := e.Payload.DozeChangedEvent; p != nil {
				p := *p
				p.Since, e.Payload.DozeChangedEvent = p.Since+m.Ahead, &p
			}
		}
		r.MindHeard = &h
	}
	return r
}

// yonder turns a tick of its own into one of the world. What was before this
// world began was at its beginning.
func (m *Mind) yonder(at contracts.Tick) contracts.Tick { return max(0, at-m.Ahead) }
