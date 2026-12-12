package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"symbios/generated/go/contracts"
)

// ErrNotNextSeq refuses a commit whose first event seq is not the log's
// cursor + 1, or whose seqs skip. The runtime assigns seqs itself (D2), so the
// log only checks them.
var ErrNotNextSeq = errors.New("runtime: commit does not start at the log's next seq")

// Commit is everything one tick (or one admission, pause or start) makes
// durable, written atomically: all of it or none (D2, D4).
type Commit struct {
	WorldID contracts.WorldID
	Tick    contracts.Tick
	// Events carry seqs from the log's cursor + 1, gapless. May be empty
	// when Checkpoint is set.
	Events []contracts.WorldEvent
	// Commands are the command rows the events touch, one per command.
	Commands []CommandRow
	// Checkpoint is set on a checkpoint tick's step commit and on the cold
	// start's commit (pre-flight I2).
	Checkpoint *Checkpoint
}

// ValidatePosition checks the event and checkpoint positions before any
// store writes a commit. A checkpoint includes every event of its own tick
// commit, even when there are none.
func (c Commit) ValidatePosition(cursor contracts.EventCursor) error {
	if len(c.Events) == 0 && c.Checkpoint == nil {
		return fmt.Errorf("runtime: commit at tick %d contains neither events nor a checkpoint", c.Tick)
	}
	for i, e := range c.Events {
		if want := contracts.EventSeq(cursor) + 1 + contracts.EventSeq(i); e.Seq != want {
			return fmt.Errorf("%w: event %d of the tick-%d commit has seq %d, want %d", ErrNotNextSeq, i, c.Tick, e.Seq, want)
		}
		if e.Tick != c.Tick {
			return fmt.Errorf("runtime: event %d names tick %d in a commit for tick %d", e.Seq, e.Tick, c.Tick)
		}
		if e.WorldID != c.WorldID {
			return fmt.Errorf("runtime: event %d names world %s in a commit for %s", e.Seq, e.WorldID, c.WorldID)
		}
	}
	if cp := c.Checkpoint; cp != nil && (cp.Tick != c.Tick || cp.EventCursor != cursor+contracts.EventCursor(len(c.Events))) {
		return fmt.Errorf("runtime: checkpoint tick or cursor disagrees with commit at tick %d", c.Tick)
	}
	return nil
}

// CommandRow is a command's durable record. An admission row (an accepted or
// rejected submission, never a duplicate) carries the submitted command and
// FirstSeq, the seq of the first event its admission produced (D1). An update
// row carries the command's latest outcome after a later status event; its
// FirstSeq is zero, and the log keeps the stored one.
type CommandRow struct {
	Command  contracts.ActionCommand
	Outcome  contracts.ActionOutcome
	FirstSeq contracts.EventSeq
}

// Checkpoint is a world checkpoint (world.MarshalCheckpoint) taken at a tick
// boundary. EventCursor is the last seq whose effects State includes, equal to
// the state's DurableCursor; Format is world.CheckpointVersion (pre-flight
// M10).
type Checkpoint struct {
	Tick        contracts.Tick
	EventCursor contracts.EventCursor
	Format      int
	State       []byte
}

// EventLog is the durable record of a world: its events, command rows and
// checkpoints. Commit is atomic, and the runtime notifies subscribers only
// after Commit returns successfully. Command IDs are global (pre-flight M11).
// logtest.Run is the conformance suite every implementation passes.
type EventLog interface {
	Commit(ctx context.Context, c Commit) error
	After(ctx context.Context, worldID contracts.WorldID, after contracts.EventCursor, limit int) (events []contracts.WorldEvent, hasMore bool, err error)
	Cursor(worldID contracts.WorldID) contracts.EventCursor
	LatestCheckpoint(ctx context.Context, worldID contracts.WorldID) (Checkpoint, bool, error)
	// Admissions are worldID's command rows with FirstSeq above after, in
	// ascending FirstSeq.
	Admissions(ctx context.Context, worldID contracts.WorldID, after contracts.EventCursor) ([]CommandRow, error)
	Command(ctx context.Context, id contracts.CommandID) (CommandRow, bool, error)
}

// memoryCheckpointsKept is how many checkpoints each log keeps (D4).
const memoryCheckpointsKept = 3

// MemoryEventLog is a non-durable EventLog for tests and SYMBIOS_STORE=memory.
type MemoryEventLog struct {
	mu          sync.Mutex
	events      map[contracts.WorldID][]contracts.WorldEvent
	commands    map[contracts.CommandID]memoryCommand
	checkpoints map[contracts.WorldID][]Checkpoint // oldest first
}

// memoryCommand is a command row and the world whose commit stored it: a
// rejected command may name another world.
type memoryCommand struct {
	world contracts.WorldID
	row   CommandRow
}

// NewMemoryEventLog returns an empty log.
func NewMemoryEventLog() *MemoryEventLog {
	return &MemoryEventLog{events: map[contracts.WorldID][]contracts.WorldEvent{}, commands: map[contracts.CommandID]memoryCommand{},
		checkpoints: map[contracts.WorldID][]Checkpoint{}}
}

func (l *MemoryEventLog) Commit(_ context.Context, c Commit) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	log := l.events[c.WorldID]
	if err := c.ValidatePosition(contracts.EventCursor(len(log))); err != nil {
		return err
	}
	for _, row := range c.Commands {
		if stored, ok := l.commands[row.Command.CommandID]; ok && stored.world != c.WorldID {
			return fmt.Errorf("runtime: command %s is stored under another world", row.Command.CommandID)
		}
	}
	if cp, kept := c.Checkpoint, l.checkpoints[c.WorldID]; cp != nil && len(kept) > 0 && cp.Tick <= kept[len(kept)-1].Tick {
		return fmt.Errorf("runtime: checkpoint at tick %d is not above the latest, at tick %d", cp.Tick, kept[len(kept)-1].Tick)
	}
	l.events[c.WorldID] = append(log, c.Events...)
	for _, row := range c.Commands {
		row = copyRow(row)
		if stored, ok := l.commands[row.Command.CommandID]; ok {
			stored.row.Outcome = row.Outcome
			l.commands[row.Command.CommandID] = stored
			continue
		}
		l.commands[row.Command.CommandID] = memoryCommand{world: c.WorldID, row: row}
	}
	if cp := c.Checkpoint; cp != nil {
		kept := append(l.checkpoints[c.WorldID], Checkpoint{Tick: cp.Tick, EventCursor: cp.EventCursor, Format: cp.Format, State: slices.Clone(cp.State)})
		l.checkpoints[c.WorldID] = kept[max(0, len(kept)-memoryCheckpointsKept):]
	}
	return nil
}

func (l *MemoryEventLog) After(_ context.Context, worldID contracts.WorldID, after contracts.EventCursor, limit int) ([]contracts.WorldEvent, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	log := l.events[worldID]
	start := min(max(int(after), 0), len(log))
	end := start + min(max(limit, 0), len(log)-start)
	return append([]contracts.WorldEvent(nil), log[start:end]...), end < len(log), nil
}

func (l *MemoryEventLog) Cursor(worldID contracts.WorldID) contracts.EventCursor {
	l.mu.Lock()
	defer l.mu.Unlock()
	return contracts.EventCursor(len(l.events[worldID]))
}

func (l *MemoryEventLog) LatestCheckpoint(_ context.Context, worldID contracts.WorldID) (Checkpoint, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	kept := l.checkpoints[worldID]
	if len(kept) == 0 {
		return Checkpoint{}, false, nil
	}
	cp := kept[len(kept)-1]
	cp.State = slices.Clone(cp.State)
	return cp, true, nil
}

func (l *MemoryEventLog) Admissions(_ context.Context, worldID contracts.WorldID, after contracts.EventCursor) ([]CommandRow, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var rows []CommandRow
	for _, c := range l.commands {
		if c.world == worldID && contracts.EventCursor(c.row.FirstSeq) > after {
			rows = append(rows, copyRow(c.row))
		}
	}
	slices.SortFunc(rows, func(a, b CommandRow) int {
		return cmp.Or(cmp.Compare(a.FirstSeq, b.FirstSeq), cmp.Compare(a.Command.CommandID, b.Command.CommandID))
	})
	return rows, nil
}

func (l *MemoryEventLog) Command(_ context.Context, id contracts.CommandID) (CommandRow, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.commands[id]
	if !ok {
		return CommandRow{}, false, nil
	}
	return copyRow(c.row), true, nil
}

// copyRow detaches a row's outcome seqs from the caller's.
func copyRow(r CommandRow) CommandRow {
	r.Outcome.EventSeqs = slices.Clone(r.Outcome.EventSeqs)
	return r
}
