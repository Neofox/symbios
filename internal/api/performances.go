package api

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sync"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

const performancesPerPage = 32

// A server observes one world. Index completed performances by the order in
// which they finished. Everything needed to rebuild this list after a restart
// is already durable. Only the IDs stay in memory, and each refresh reads
// just the new events, even when a performance began on an earlier page.
type performanceIndex struct {
	mu      sync.Mutex
	through contracts.EventCursor
	ids     []contracts.CommandID
}

func (p *performanceIndex) completed(ctx context.Context, log runtime.EventLog, world contracts.WorldID) ([]contracts.CommandID, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	end := log.Cursor(world)
	for p.through < end {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page, _, err := log.After(ctx, world, p.through, min(maxPageLimit, int(end-p.through)))
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return nil, errors.New("missing events")
		}
		for _, e := range page {
			if e.WorldID != world || e.Seq != contracts.EventSeq(p.through)+1 {
				return nil, errors.New("inconsistent event log")
			}
			a := e.Payload.ActionStatusChangedEvent
			if a != nil && a.Kind == contracts.ActionKindPlay && a.Status == contracts.ActionStatusCompleted {
				p.ids = append(p.ids, a.CommandID)
			}
			p.through = contracts.EventCursor(e.Seq)
		}
	}
	// The list is append-only. Callers can safely read this prefix.
	return p.ids[:len(p.ids):len(p.ids)], nil
}

func performanceQuery(raw string) (id contracts.CommandID, before bool, ok bool) {
	q, err := url.ParseQuery(raw)
	if err != nil || len(q) > 1 {
		return "", false, false
	}
	for key, values := range q {
		if (key != "before" && key != "commandId") || len(values) != 1 {
			return "", false, false
		}
		value, err := json.Marshal(values[0])
		return contracts.CommandID(values[0]), key == "before", err == nil && contracts.Validate("CommandId", value) == nil
	}
	return "", false, true
}

func (s *Server) performances(w http.ResponseWriter, r *http.Request) {
	if !s.world(w, r) {
		return
	}
	id, before, ok := performanceQuery(r.URL.RawQuery)
	if !ok {
		s.fail(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "expected a single command ID as before or commandId")
		return
	}
	ctx, world := r.Context(), s.Runtime.WorldID()
	ids, err := s.played.completed(ctx, s.Events, world)
	if err != nil {
		s.fail(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "event log unavailable")
		return
	}
	if id != "" {
		i := slices.Index(ids, id)
		if i < 0 {
			s.fail(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "no such performance")
			return
		}
		if before {
			ids = ids[:i]
		} else {
			ids = ids[i : i+1]
		}
	}

	// Validate the entire page before committing a successful status. A
	// command lookup is global, so check the world as well as its outcome.
	var page bytes.Buffer
	for _, id := range slices.Backward(ids[max(0, len(ids)-performancesPerPage):]) {
		row, ok, err := s.Events.Command(ctx, id)
		c, o := row.Command, row.Outcome
		if err != nil || !ok || c.CommandID != id || c.WorldID != world || c.Action.PlayParams == nil ||
			o.CommandID != id || o.WorldID != world || o.CreatureID != c.CreatureID || o.Kind != contracts.ActionKindPlay || o.Status != contracts.ActionStatusCompleted {
			s.fail(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "performance unavailable")
			return
		}
		b, err := contracts.Encode(c)
		if err != nil {
			s.fail(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "response failed contract validation")
			return
		}
		page.Write(b)
		page.WriteByte('\n')
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(page.Bytes())
}
