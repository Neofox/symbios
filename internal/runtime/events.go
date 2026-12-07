package runtime

import (
	"context"
	"sync"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// EventLog assigns gapless sequence numbers and stores durable events.
// Append must be atomic with the state change it records (Wave 1B: one
// Postgres transaction with the checkpoint/command rows). Subscribers are
// notified only after Append returns successfully, never before commit.
type EventLog interface {
	Append(ctx context.Context, worldID contracts.WorldID, tick contracts.Tick, sim contracts.SimMillis, wall time.Time, drafts []world.EventDraft) ([]contracts.WorldEvent, error)
	After(ctx context.Context, worldID contracts.WorldID, after contracts.EventCursor, limit int) (events []contracts.WorldEvent, hasMore bool, err error)
	Cursor(worldID contracts.WorldID) contracts.EventCursor
}

// MemoryEventLog is a non-durable EventLog for tests and SYMBIOS_STORE=memory.
type MemoryEventLog struct {
	mu     sync.Mutex
	events map[contracts.WorldID][]contracts.WorldEvent
}

// NewMemoryEventLog returns an empty log.
func NewMemoryEventLog() *MemoryEventLog {
	return &MemoryEventLog{events: map[contracts.WorldID][]contracts.WorldEvent{}}
}

func (l *MemoryEventLog) Append(_ context.Context, worldID contracts.WorldID, tick contracts.Tick, sim contracts.SimMillis, wall time.Time, drafts []world.EventDraft) ([]contracts.WorldEvent, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	log := l.events[worldID]
	out := make([]contracts.WorldEvent, 0, len(drafts))
	for _, d := range drafts {
		subjects := d.SubjectIDs
		if subjects == nil {
			subjects = []contracts.EntityID{}
		}
		e := contracts.WorldEvent{
			Seq: contracts.EventSeq(len(log) + 1), WorldID: worldID, Tick: tick, SimMillis: sim,
			WallUnixMillis: contracts.UnixMillis(wall.UnixMilli()), ActorID: d.ActorID, SubjectIDs: subjects,
			CorrelationID: d.CorrelationID, Payload: d.Payload,
		}
		log = append(log, e)
		out = append(out, e)
	}
	l.events[worldID] = log
	return out, nil
}

func (l *MemoryEventLog) After(_ context.Context, worldID contracts.WorldID, after contracts.EventCursor, limit int) ([]contracts.WorldEvent, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	log := l.events[worldID]
	start := min(int(after), len(log))
	end := min(start+limit, len(log))
	return append([]contracts.WorldEvent(nil), log[start:end]...), end < len(log), nil
}

func (l *MemoryEventLog) Cursor(worldID contracts.WorldID) contracts.EventCursor {
	l.mu.Lock()
	defer l.mu.Unlock()
	return contracts.EventCursor(len(l.events[worldID]))
}
