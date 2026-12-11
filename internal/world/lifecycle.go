package world

import (
	"fmt"
	"maps"
	"slices"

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
}

// pending reports whether the command still needs its action cursor.
func (r *CommandRecordState) pending() bool { return !Terminal(r.Outcome.Status) }

// Validator checks a command's preconditions against current state. It
// returns a reason code and false when the command must be rejected.
type Validator func(cmd contracts.ActionCommand) (contracts.ActionReasonCode, bool)

// CommandBook makes commands idempotent and enforces the lifecycle. It is part
// of world state, so it is checkpointed with entities and RNG.
//
// The book is copy-on-write, like the block volume and the liquid index: a
// clone shares every shard, record and the order with its source, and each
// side copies what it writes, minting its writing generation on its first
// write after the clone. The runtime clones the state every tick (D3), and
// the book keeps finished commands for DefaultCommandRetentionTicks, so a
// clone costs a fixed array of shard pointers, not the book.
type CommandBook struct {
	retain contracts.Tick
	owner  *bookGen // nil until the first write after a build or a clone
	// shards index records by commandBookShard(id). A shard or record whose
	// owner is not owner is shared, and is copied before a write.
	shards [commandBookShards]*bookShard
	// order lists the command IDs in submission order (for checkpoints and
	// hashing). It is shared unless orderOwner is owner.
	order      []contracts.CommandID
	orderOwner *bookGen
	size       int // records held
	// pruneAt is the first tick at which Prune can drop a record, when
	// prunable: derived from the terminal records, never saved or hashed.
	pruneAt  contracts.Tick
	prunable bool
}

// commandBookShards keeps a shard copy to a few dozen records with 10,000
// kept commands.
const commandBookShards = 256

// bookGen is a book's writing generation. It is not zero-sized, so two
// generations never share an address.
type bookGen struct{ marker byte }

type bookShard struct {
	owner *bookGen
	byID  map[contracts.CommandID]*bookRecord
}

type bookRecord struct {
	CommandRecordState
	owner *bookGen
}

// commandBookShard is id's shard: FNV-1a over its bytes.
func commandBookShard(id contracts.CommandID) int {
	h := uint32(2166136261)
	for i := 0; i < len(id); i++ {
		h ^= uint32(id[i])
		h *= 16777619
	}
	return int(h % commandBookShards)
}

// NewCommandBook creates an empty book that prunes terminal records older
// than retainTicks.
func NewCommandBook(retainTicks contracts.Tick) *CommandBook {
	return &CommandBook{retain: retainTicks}
}

// clone shares every part of b. Both then copy what they write.
func (b *CommandBook) clone() *CommandBook {
	b.owner = nil
	out := *b
	return &out
}

// gen is b's writing generation, minted on its first write after a build or
// a clone, so it never owns a shared part.
func (b *CommandBook) gen() *bookGen {
	if b.owner == nil {
		b.owner = &bookGen{}
	}
	return b.owner
}

// get is id's record, read-only; nil when b does not hold id.
func (b *CommandBook) get(id contracts.CommandID) *bookRecord {
	if sh := b.shards[commandBookShard(id)]; sh != nil {
		return sh.byID[id]
	}
	return nil
}

// ownedShard is shard i, private to b.
func (b *CommandBook) ownedShard(i int) *bookShard {
	g := b.gen()
	switch sh := b.shards[i]; {
	case sh == nil:
		b.shards[i] = &bookShard{owner: g, byID: map[contracts.CommandID]*bookRecord{}}
	case sh.owner != g:
		b.shards[i] = &bookShard{owner: g, byID: maps.Clone(sh.byID)}
	}
	return b.shards[i]
}

// mut is id's record, private to b, for writing; nil when b does not hold id.
// A caller may hold it across other writes to b: they return the same record.
func (b *CommandBook) mut(id contracts.CommandID) *CommandRecordState {
	if b.get(id) == nil {
		return nil
	}
	g := b.gen()
	sh := b.ownedShard(commandBookShard(id))
	rec := sh.byID[id]
	if rec.owner != g {
		rec = &bookRecord{CommandRecordState: CommandRecordState{Command: copyCommand(rec.Command), Outcome: copyOutcome(rec.Outcome)}, owner: g}
		sh.byID[id] = rec
	}
	return &rec.CommandRecordState
}

// record is id's record for reading; nil when b does not hold id. Callers
// never write through it.
func (b *CommandBook) record(id contracts.CommandID) *CommandRecordState {
	if rec := b.get(id); rec != nil {
		return &rec.CommandRecordState
	}
	return nil
}

// insert adds a record b does not hold.
func (b *CommandBook) insert(r CommandRecordState) {
	g := b.gen()
	sh := b.ownedShard(commandBookShard(r.Command.CommandID))
	if _, held := sh.byID[r.Command.CommandID]; !held {
		b.size++
	}
	sh.byID[r.Command.CommandID] = &bookRecord{CommandRecordState: r, owner: g}
	if b.orderOwner != g {
		b.order = slices.Clone(b.order)
		b.orderOwner = g
	}
	b.order = append(b.order, r.Command.CommandID)
	b.notePrunable(r.Outcome)
}

// notePrunable lowers pruneAt to the tick at which o's record could go.
func (b *CommandBook) notePrunable(o contracts.ActionOutcome) {
	if !Terminal(o.Status) {
		return
	}
	if at := o.AppliedTick + b.retain + 1; !b.prunable || at < b.pruneAt {
		b.pruneAt, b.prunable = at, true
	}
}

// Submit registers a command at tick now. A repeated commandId returns the
// recorded outcome with Replayed=true and no side effects. Rejections are
// recorded too, so a retried invalid command is rejected identically.
func (b *CommandBook) Submit(cmd contracts.ActionCommand, world contracts.WorldID, now contracts.Tick, validate Validator) contracts.ActionOutcome {
	if rec := b.get(cmd.CommandID); rec != nil {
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
	b.insert(CommandRecordState{Command: copyCommand(cmd), Outcome: out})
	return copyOutcome(out)
}

// Transition moves a command along the lifecycle. reason is required for
// failed and cancelled; progress is clamped to [0, 1].
func (b *CommandBook) Transition(id contracts.CommandID, to contracts.ActionStatus, now contracts.Tick, reason *contracts.ActionReasonCode, progress float64) (contracts.ActionOutcome, error) {
	held := b.record(id)
	if held == nil {
		return contracts.ActionOutcome{}, fmt.Errorf("world: unknown command %s", id)
	}
	from := held.Outcome.Status
	if !CanTransition(from, to) {
		return copyOutcome(held.Outcome), fmt.Errorf("world: illegal transition %s -> %s for %s", from, to, id)
	}
	if NeedsReason(to) && reason == nil {
		return copyOutcome(held.Outcome), fmt.Errorf("world: %s requires a reason code", to)
	}
	rec := b.mut(id)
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
	b.notePrunable(*o)
	return copyOutcome(*o), nil
}

// RecordEvent links a committed durable event to the command's outcome.
func (b *CommandBook) RecordEvent(id contracts.CommandID, seq contracts.EventSeq) {
	if rec := b.mut(id); rec != nil {
		rec.Outcome.EventSeqs = append(rec.Outcome.EventSeqs, seq)
	}
}

// Outcome returns the current outcome of a known command.
func (b *CommandBook) Outcome(id contracts.CommandID) (contracts.ActionOutcome, bool) {
	rec := b.get(id)
	if rec == nil {
		return contracts.ActionOutcome{}, false
	}
	return copyOutcome(rec.Outcome), true
}

// Record returns a copy of a known command's record.
func (b *CommandBook) Record(id contracts.CommandID) (CommandRecordState, bool) {
	rec := b.get(id)
	if rec == nil {
		return CommandRecordState{}, false
	}
	return CommandRecordState{Command: copyCommand(rec.Command), Outcome: copyOutcome(rec.Outcome)}, true
}

// Prune drops terminal records whose last transition is older than the
// retention window. Non-terminal commands are never pruned. Before pruneAt no
// record can go, so it returns at once.
func (b *CommandBook) Prune(now contracts.Tick) {
	if !b.prunable || now < b.pruneAt {
		return
	}
	g := b.gen()
	kept := make([]contracts.CommandID, 0, len(b.order))
	b.prunable = false
	for _, id := range b.order {
		rec := b.get(id)
		if Terminal(rec.Outcome.Status) && now-rec.Outcome.AppliedTick > b.retain {
			delete(b.ownedShard(commandBookShard(id)).byID, id)
			b.size--
			continue
		}
		b.notePrunable(rec.Outcome)
		kept = append(kept, id)
	}
	b.order, b.orderOwner = kept, g
}

// Records returns all records in submission order (for checkpoints/hashing).
func (b *CommandBook) Records() []CommandRecordState {
	out := make([]CommandRecordState, 0, len(b.order))
	for _, id := range b.order {
		r := b.get(id)
		out = append(out, CommandRecordState{Command: copyCommand(r.Command), Outcome: copyOutcome(r.Outcome)})
	}
	return out
}

// restore replaces the book's contents from checkpointed records. A repeated
// command ID leaves size below len(order), which restoreActions refuses.
func (b *CommandBook) restore(recs []CommandRecordState) {
	*b = CommandBook{retain: b.retain}
	for _, r := range recs {
		b.insert(CommandRecordState{Command: copyCommand(r.Command), Outcome: copyOutcome(r.Outcome)})
	}
}
