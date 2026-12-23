package api

import (
	"net/http"
	"sync"
	"time"

	"symbios/generated/go/contracts"
)

// panels keeps the last thing each mind showed of itself, for readers. It is
// no part of the world: nothing here is saved, and no rule reads it.
type panels struct {
	mu   sync.Mutex
	told map[contracts.EntityID]toldPanel
}

type toldPanel struct {
	at    time.Time
	panel contracts.MindPanel
}

func (p *panels) put(id contracts.EntityID, m contracts.MindPanel) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.told == nil {
		p.told = map[contracts.EntityID]toldPanel{}
	}
	p.told[id] = toldPanel{time.Now(), m}
}

func (p *panels) get(id contracts.EntityID) (toldPanel, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	t, ok := p.told[id]
	return t, ok
}

// connected says whether the creature's mind is at the door now.
func (d *doorway) connected(id contracts.EntityID) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.minds[id] != nil
}

// panel serves GET /v1/worlds/{worldId}/creatures/{creatureId}/panel, for
// reading only, like the rest of what an observer sees.
func (s *Server) panel(w http.ResponseWriter, r *http.Request) {
	if !s.world(w, r) {
		return
	}
	id := contracts.EntityID(r.PathValue("creatureId"))
	if !s.Runtime.HasMind(id) {
		s.fail(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "no such creature, or its world is driven by a script")
		return
	}
	out := contracts.CreaturePanel{CreatureID: id, Presence: contracts.MindPresenceAway}
	if s.doors.connected(id) {
		out.Presence = contracts.MindPresenceConnected
	}
	if t, ok := s.panels.get(id); ok {
		out.ToldUnixMillis, out.Panel = new(contracts.UnixMillis(t.at.UnixMilli())), &t.panel
	}
	s.write(w, http.StatusOK, out)
}
