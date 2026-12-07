package world

import (
	"fmt"

	"symbios/generated/go/contracts"
)

// DefaultCommandRetentionTicks bounds in-memory dedupe history (one simulated
// day at 10 Hz). Durable dedupe beyond that is the store's commands table,
// whose primary key is the command ID.
const DefaultCommandRetentionTicks = 864_000

var transitions = map[contracts.ActionStatus][]contracts.ActionStatus{
	contracts.ActionStatusRequested: {contracts.ActionStatusAccepted, contracts.ActionStatusRejected},
	contracts.ActionStatusAccepted:  {contracts.ActionStatusRunning, contracts.ActionStatusCancelled, contracts.ActionStatusFailed},
	contracts.ActionStatusRunning:   {contracts.ActionStatusCompleted, contracts.ActionStatusFailed, contracts.ActionStatusCancelled},
}

// CanTransition reports whether the lifecycle allows from -> to.
func CanTransition(from, to contracts.ActionStatus) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Terminal reports whether no further transition is possible.
func Terminal(s contracts.ActionStatus) bool { return len(transitions[s]) == 0 }

// NeedsReason reports whether an outcome in status s must carry a reason code.
func NeedsReason(s contracts.ActionStatus) bool {
	return s == contracts.ActionStatusFailed || s == contracts.ActionStatusCancelled || s == contracts.ActionStatusRejected
}

// CommandRecordState is one command and its current outcome.
type CommandRecordState struct {
	Command contracts.ActionCommand `json:"command"`
	Outcome contracts.ActionOutcome `json:"outcome"`

	// The low-level book can record a move without scheduling its execution.
	// World admission claims that record before installing its movement cursor.
	scheduledMove bool
}

func (r *CommandRecordState) pendingMove() bool {
	return r.Command.Action.MoveToParams != nil && (r.Outcome.Status == contracts.ActionStatusAccepted || r.Outcome.Status == contracts.ActionStatusRunning)
}

// Validator checks a command's preconditions against current state. It
// returns a reason code and false when the command must be rejected.
type Validator func(cmd contracts.ActionCommand) (contracts.ActionReasonCode, bool)

// CommandBook makes commands idempotent and enforces the lifecycle. It is part
// of world state, so it is checkpointed with entities and RNG.
type CommandBook struct {
	retain contracts.Tick
	byID   map[contracts.CommandID]*CommandRecordState
	order  []contracts.CommandID // submission order
}

// NewCommandBook creates an empty book that prunes terminal records older
// than retainTicks.
func NewCommandBook(retainTicks contracts.Tick) *CommandBook {
	return &CommandBook{retain: retainTicks, byID: map[contracts.CommandID]*CommandRecordState{}}
}

// Submit registers a command at tick now. A repeated commandId returns the
// recorded outcome with Replayed=true and no side effects. Rejections are
// recorded too, so a retried invalid command is rejected identically.
func (b *CommandBook) Submit(cmd contracts.ActionCommand, world contracts.WorldID, now contracts.Tick, validate Validator) contracts.ActionOutcome {
	if rec, ok := b.byID[cmd.CommandID]; ok {
		out := copyOutcome(rec.Outcome)
		out.Replayed = true
		return out
	}
	out := contracts.ActionOutcome{
		CommandID:   cmd.CommandID,
		WorldID:     cmd.WorldID,
		CreatureID:  cmd.CreatureID,
		Kind:        contracts.ActionKind(cmd.Action.Kind()),
		Status:      contracts.ActionStatusAccepted,
		AppliedTick: now,
		EventSeqs:   []contracts.EventSeq{},
	}
	reject := func(r contracts.ActionReasonCode) {
		out.Status = contracts.ActionStatusRejected
		out.ReasonCode = &r
	}
	switch {
	case cmd.WorldID != world:
		reject(contracts.ActionReasonCodeInvalidParams)
	case now > cmd.ExpiresAtTick:
		reject(contracts.ActionReasonCodeExpired)
	case cmd.ObservedTick > now:
		reject(contracts.ActionReasonCodeStaleObservation)
	case validate != nil:
		if reason, ok := validate(cmd); !ok {
			reject(reason)
		}
	}
	b.byID[cmd.CommandID] = &CommandRecordState{Command: copyCommand(cmd), Outcome: out}
	b.order = append(b.order, cmd.CommandID)
	return copyOutcome(out)
}

// Transition moves a command along the lifecycle. reason is required for
// failed and cancelled; progress is clamped to [0, 1].
func (b *CommandBook) Transition(id contracts.CommandID, to contracts.ActionStatus, now contracts.Tick, reason *contracts.ActionReasonCode, progress float64) (contracts.ActionOutcome, error) {
	rec, ok := b.byID[id]
	if !ok {
		return contracts.ActionOutcome{}, fmt.Errorf("world: unknown command %s", id)
	}
	from := rec.Outcome.Status
	if !CanTransition(from, to) {
		return copyOutcome(rec.Outcome), fmt.Errorf("world: illegal transition %s -> %s for %s", from, to, id)
	}
	if NeedsReason(to) && reason == nil {
		return copyOutcome(rec.Outcome), fmt.Errorf("world: %s requires a reason code", to)
	}
	o := &rec.Outcome
	o.Status, o.AppliedTick, o.ReasonCode = to, now, copyPtr(reason)
	o.Progress = min(max(progress, 0), 1)
	switch {
	case to == contracts.ActionStatusRunning:
		t := now
		o.StartedTick = &t
	case Terminal(to):
		t := now
		o.EndedTick = &t
		o.Phase = nil
		if to == contracts.ActionStatusCompleted {
			o.Progress = 1
		}
	}
	return copyOutcome(*o), nil
}

// RecordEvent links a committed durable event to the command's outcome.
func (b *CommandBook) RecordEvent(id contracts.CommandID, seq contracts.EventSeq) {
	if rec, ok := b.byID[id]; ok {
		rec.Outcome.EventSeqs = append(rec.Outcome.EventSeqs, seq)
	}
}

// Outcome returns the current outcome of a known command.
func (b *CommandBook) Outcome(id contracts.CommandID) (contracts.ActionOutcome, bool) {
	rec, ok := b.byID[id]
	if !ok {
		return contracts.ActionOutcome{}, false
	}
	return copyOutcome(rec.Outcome), true
}

// Prune drops terminal records whose last transition is older than the
// retention window. Non-terminal commands are never pruned.
func (b *CommandBook) Prune(now contracts.Tick) {
	kept := b.order[:0]
	for _, id := range b.order {
		rec := b.byID[id]
		if Terminal(rec.Outcome.Status) && now-rec.Outcome.AppliedTick > b.retain {
			delete(b.byID, id)
			continue
		}
		kept = append(kept, id)
	}
	b.order = kept
}

// Records returns all records in submission order (for checkpoints/hashing).
func (b *CommandBook) Records() []CommandRecordState {
	out := make([]CommandRecordState, 0, len(b.order))
	for _, id := range b.order {
		r := b.byID[id]
		out = append(out, CommandRecordState{Command: copyCommand(r.Command), Outcome: copyOutcome(r.Outcome)})
	}
	return out
}

// restore replaces the book's contents from checkpointed records.
func (b *CommandBook) restore(recs []CommandRecordState) {
	b.byID = make(map[contracts.CommandID]*CommandRecordState, len(recs))
	b.order = b.order[:0]
	for i := range recs {
		r := recs[i]
		b.byID[r.Command.CommandID] = &r
		b.order = append(b.order, r.Command.CommandID)
	}
}

// bookOnlyMoveIDs identifies nonterminal moves recorded without an executor, in submission order.
func (b *CommandBook) bookOnlyMoveIDs() []contracts.CommandID {
	var ids []contracts.CommandID
	for _, id := range b.order {
		if rec := b.byID[id]; rec.pendingMove() && !rec.scheduledMove {
			ids = append(ids, id)
		}
	}
	return ids
}
