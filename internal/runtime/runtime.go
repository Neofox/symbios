// Package runtime owns the authoritative loop: it advances the world on a
// fixed step, commits semantic events, projects snapshots for observers and
// (in Wave 1D) schedules cognition without ever blocking a tick on it.
//
// Ownership: Wave 1D. Wave 0A provides the loop skeleton, epoch/revision
// bookkeeping, world data loading, the in-memory event log, snapshot
// projection and the mind HTTP client.
package runtime

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// Config tunes the loop.
type Config struct {
	// TimeScale multiplies simulated speed (1 = real time). Tests may use >1.
	TimeScale float64
	Now       func() time.Time
	Logger    *slog.Logger
	// Door opens a new world for minds (ADR 0028): its creatures doze while no
	// mind is connected. Without it a script drives them. A world keeps what
	// it began with, so Restore refuses the other.
	Door bool
	// CheckpointEveryTicks is the checkpoint period (D4): the step commit of
	// every tick with tick % CheckpointEveryTicks == 0 carries a checkpoint.
	// 0 means DefaultCheckpointEveryTicks.
	CheckpointEveryTicks int
	// CommitTimeout bounds every durable commit (D3). A commit still running
	// at the deadline fails like any other: the runtime stops and the restart
	// replays. It also bounds command lookups under the tick lock. A failed
	// read rejects only that submission. 0 means DefaultCommitTimeout.
	CommitTimeout time.Duration
}

// DefaultCheckpointEveryTicks is about one checkpoint a second (ADR 0008).
const DefaultCheckpointEveryTicks = 10

// DefaultCommitTimeout is generous against the measured checkpoint commits
// (about 3.4 ms on Postgres and 30 ms on the file store with fsync, M1 Max), so
// only a stalled store reaches it.
const DefaultCommitTimeout = 5 * time.Second

// ErrRuntimeFailed is returned by every Tick, SubmitAction, SetPaused and
// Start after a durable commit failed (D3). The commit may have landed with
// its acknowledgement lost, so the runtime never retries it: the process
// exits and a restart recovers the state from the log.
var ErrRuntimeFailed = errors.New("runtime: stopped after a failed commit")

// Runtime owns one world.
type Runtime struct {
	cfg      Config
	manifest contracts.WorldManifest
	kernel   *world.Kernel
	events   EventLog
	epoch    contracts.Epoch

	mu        sync.Mutex
	state     *world.State
	bundle    *world.Bundle
	revision  contracts.Revision
	paused    bool
	running   bool
	afterTick []func(context.Context) error
	// failed is the commit failure that stopped the runtime (D3).
	failed error
	// restoredFrom is the tick Restore resumed at; nil for a cold start.
	restoredFrom *contracts.Tick
	beginning    contracts.Epoch // the world's first epoch (Beginning)
	savedTick    contracts.Tick  // see Progress
	saved        chan struct{}   // closed and replaced by markSaved
	senses       senses          // what a mind is told (senses.go)

	// Stream observers (stream.go). published is the projection the last
	// delta described; it is nil while nobody subscribes.
	subs      []*subscriber
	published *projection
}

// New builds a runtime from loaded world data. Its kernel runs the systems
// in the supplied order, each on its declared cadence and phase (D6). The
// action system runs at its first explicit position, or after custom systems
// when omitted. Every system must be world.Scheduled, and a declaration the
// kernel refuses fails New.
func New(cfg Config, data WorldData, systems []world.System, events EventLog) (*Runtime, error) {
	cfg, err := prepare(cfg, data)
	if err != nil {
		return nil, err
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		return nil, err
	}
	if cfg.Door {
		if err := s.OpenDoor(); err != nil {
			return nil, err
		}
	}
	return build(cfg, data, systems, events, s)
}

// prepare fills cfg's defaults and checks data's bundle against its manifest.
func prepare(cfg Config, data WorldData) (Config, error) {
	if cfg.TimeScale <= 0 {
		cfg.TimeScale = 1
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.CheckpointEveryTicks < 0 {
		return cfg, fmt.Errorf("runtime: checkpoint period %d ticks is negative", cfg.CheckpointEveryTicks)
	}
	if cfg.CheckpointEveryTicks == 0 {
		cfg.CheckpointEveryTicks = DefaultCheckpointEveryTicks
	}
	if cfg.CommitTimeout < 0 {
		return cfg, fmt.Errorf("runtime: commit timeout %s is negative", cfg.CommitTimeout)
	}
	if cfg.CommitTimeout == 0 {
		cfg.CommitTimeout = DefaultCommitTimeout
	}
	if data.Bundle == nil || !data.Bundle.MatchesManifest(data.Manifest) {
		return cfg, errors.New("runtime: bundle and world manifest differ")
	}
	return cfg, nil
}

// build binds a kernel to s, a new or a restored state (so NewKernel checks a
// restored schedule), and returns a runtime on it in a new epoch.
func build(cfg Config, data WorldData, systems []world.System, events EventLog, s *world.State) (*Runtime, error) {
	kernel, err := newKernel(s, systems)
	if err != nil {
		return nil, err
	}
	r := &Runtime{cfg: cfg, manifest: data.Manifest, kernel: kernel, events: events, epoch: NewEpoch(), state: s, bundle: data.Bundle,
		saved: make(chan struct{})}
	r.beginning = r.epoch
	if r.senses, err = newSenses(data.Manifest); err != nil {
		return nil, err
	}
	return r, nil
}

// newKernel binds both live and lab worlds to the same action ordering.
func newKernel(s *world.State, systems []world.System) (*world.Kernel, error) {
	kernel, err := world.NewKernel(s, withActions(systems))
	if err != nil {
		return nil, fmt.Errorf("runtime: %w", err)
	}
	return kernel, nil
}

// ProductionSystems is the shared fixed-step order before runtime actions.
func ProductionSystems() []world.System {
	return []world.System{world.WeatherSystem{}, world.RainSystem{}, world.SoilSystem{}, world.LiquidSystem{}, world.VegetationSystem{}, world.ResourceSystem{}, world.WorkshopSystem{}, world.AnimalSystem{}, world.MindSystem{}, world.NeedsSystem{}, world.FindSystem{}}
}

func withActions(systems []world.System) []world.System {
	ordered := make([]world.System, 0, len(systems)+1)
	hasActions := false
	for _, system := range systems {
		switch system.(type) {
		case world.ActionSystem, *world.ActionSystem:
			if hasActions {
				continue
			}
			hasActions = true
			system = world.ActionSystem{}
		}
		ordered = append(ordered, system)
	}
	if !hasActions {
		ordered = append(ordered, world.ActionSystem{})
	}
	return ordered
}

// Epoch identifies this process instance for stream clients.
func (r *Runtime) Epoch() contracts.Epoch { return r.epoch }

// WorldID returns the world this runtime owns.
func (r *Runtime) WorldID() contracts.WorldID { return r.manifest.WorldID }

// Manifest returns the loaded manifest.
func (r *Runtime) Manifest() contracts.WorldManifest { return r.manifest }

// Running reports whether the loop goroutine is active (readiness).
func (r *Runtime) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// SetPaused pauses or resumes simulation and records a durable event.
func (r *Runtime) SetPaused(ctx context.Context, paused bool, reason string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.stopped(); err != nil {
		return err
	}
	if r.paused == paused {
		return nil
	}
	state := contracts.SimulationStateRunning
	if paused {
		state = contracts.SimulationStatePaused
	}
	events, err := r.change(ctx, false, func(*world.State) ([]world.EventDraft, contracts.CommandID, error) {
		return []world.EventDraft{{Payload: contracts.WorldEventPayload{
			SimulationStateChangedEvent: &contracts.SimulationStateChangedEvent{State: state, Reason: reason}}}}, "", nil
	})
	if err != nil {
		return err
	}
	r.paused = paused
	r.publish(events, true)
	return nil
}

// HasMind reports whether a mind can connect to the creature.
func (r *Runtime) HasMind(creature contracts.EntityID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state.HasMind(creature)
}

// SetMindPresence records that a creature's mind connected or left. It is an
// input of the world, so its events are durable before the caller hears of
// it, and Restore applies it again. It works while paused, like world_started.
func (r *Runtime) SetMindPresence(ctx context.Context, creature contracts.EntityID, presence contracts.MindPresence) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.stopped(); err != nil {
		return err
	}
	if !r.state.HasMind(creature) {
		return fmt.Errorf("%w: %s", world.ErrNoDoor, creature) // a refusal, not a failed commit
	}
	events, err := r.change(ctx, false, func(s *world.State) ([]world.EventDraft, contracts.CommandID, error) {
		var out world.StepOutput
		err := s.SetMindPresence(creature, presence, &out)
		return out.Events, "", err
	})
	if err != nil {
		return err
	}
	if len(events) > 0 {
		r.publish(events, true)
	}
	return nil
}

// Letters returns the letters the world keeps, oldest first.
func (r *Runtime) Letters() []contracts.Letter {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state.Letters()
}

// PostLetter puts a visitor's letter into the letter box. Like a mind's
// presence it is an input of the world: durable before the visitor hears of
// it, and applied again by Restore. The world's refusals (world.ErrNoLetter,
// ErrNoLetterBox and ErrLetterBoxFull) change nothing.
func (r *Runtime) PostLetter(ctx context.Context, letter contracts.NewLetter) (contracts.Letter, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.stopped(); err != nil {
		return contracts.Letter{}, err
	}
	if err := r.state.RefuseLetter(letter); err != nil {
		return contracts.Letter{}, err
	}
	var posted contracts.Letter
	events, err := r.change(ctx, false, func(s *world.State) ([]world.EventDraft, contracts.CommandID, error) {
		var out world.StepOutput
		var err error
		posted, err = s.DeliverLetter(letter, &out)
		return out.Events, "", err
	})
	if err != nil {
		return contracts.Letter{}, err
	}
	r.publish(events, true)
	return posted, nil
}

// commit makes s's drafts durable in one Commit (D2). Callers hold mu, and s
// is staged: the caller drops it when commit fails. The runtime assigns seqs
// from the log's cursor + 1, links each status event to its command's outcome
// (effect events are linked by correlationId only) and stamps each
// blocks_changed seq onto s as the revision of the chunks it lists and of the
// block summary (ADR 0012; of a plant batch in parts, only the final part
// moves the summary), and each snow_cover_changed seq as the block summary's
// revision alone (ADR 0022), all before anything is written, so a stamp
// failure writes nothing. The commit carries a command row per command the
// events touch and, when checkpointable and s.Tick is a checkpoint tick, a
// checkpoint of s (D4, pre-flight I2). It runs under context.WithoutCancel:
// once it starts, a caller that goes away cannot stop it (D3). It is bounded
// by cfg.CommitTimeout instead, so a stalled store fails the commit and stops
// the runtime rather than freezing the world while it holds mu; the restart
// replays. Postgres honours the deadline; the file store's fsync ignores
// contexts, so a stalled disk there is not bounded. admitted names the
// command whose admission drafted the events, if any.
func (r *Runtime) commit(ctx context.Context, s *world.State, drafts []world.EventDraft, admitted contracts.CommandID, checkpointable bool) ([]contracts.WorldEvent, error) {
	due := checkpointable && r.checkpointDue(s.Tick)
	if len(drafts) == 0 && !due {
		return nil, nil
	}
	worldID := r.manifest.WorldID
	cursor := r.events.Cursor(worldID)
	events, touched, err := stampEvents(s, cursor, drafts, r.cfg.Now)
	if err != nil {
		return nil, err
	}
	c := Commit{WorldID: worldID, Tick: s.Tick, Events: events, Commands: commandRows(s, touched, admitted, events)}
	if due {
		state, err := s.MarshalCheckpoint()
		if err != nil {
			return nil, fmt.Errorf("runtime: tick %d: checkpoint: %w", s.Tick, err)
		}
		c.Checkpoint = &Checkpoint{Tick: s.Tick, EventCursor: s.DurableCursor(), Format: world.CheckpointVersion, State: state}
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.cfg.CommitTimeout)
	defer cancel()
	if err := r.events.Commit(cctx, c); err != nil {
		return nil, fmt.Errorf("runtime: tick %d: commit: %w", s.Tick, err)
	}
	return events, nil
}

func (r *Runtime) checkpointDue(tick contracts.Tick) bool {
	return tick%contracts.Tick(r.cfg.CheckpointEveryTicks) == 0
}

// stampEvents assigns the stream cursor and stamps the corresponding command
// and block state. Both the durable runtime and the isolated lab use it.
func stampEvents(s *world.State, cursor contracts.EventCursor, drafts []world.EventDraft, now func() time.Time) ([]contracts.WorldEvent, []contracts.CommandID, error) {
	var events []contracts.WorldEvent
	if len(drafts) > 0 {
		events = make([]contracts.WorldEvent, 0, len(drafts))
		sim, wall := s.SimMillis(), contracts.UnixMillis(now().UnixMilli())
		for i, d := range drafts {
			subjects := d.SubjectIDs
			if subjects == nil {
				subjects = []contracts.EntityID{}
			}
			events = append(events, contracts.WorldEvent{
				Seq: contracts.EventSeq(cursor) + contracts.EventSeq(i+1), WorldID: s.WorldID, Tick: s.Tick, SimMillis: sim,
				WallUnixMillis: wall, ActorID: d.ActorID, SubjectIDs: subjects, CorrelationID: d.CorrelationID, Payload: d.Payload,
			})
		}
	}
	var touched []contracts.CommandID // in the order of their first status event
	for _, e := range events {
		switch p := e.Payload; {
		case p.ActionStatusChangedEvent != nil:
			id := p.ActionStatusChangedEvent.CommandID
			s.Commands.RecordEvent(id, e.Seq)
			if !slices.Contains(touched, id) {
				touched = append(touched, id)
			}
		case p.BlocksChangedEvent != nil:
			if err := s.StampBlocks(e.Seq, p.BlocksChangedEvent); err != nil {
				return nil, nil, fmt.Errorf("runtime: tick %d: stamp event %d: %w", s.Tick, e.Seq, err)
			}
		case p.SnowCoverChangedEvent != nil:
			if err := s.StampSnow(e.Seq); err != nil {
				return nil, nil, fmt.Errorf("runtime: tick %d: stamp event %d: %w", s.Tick, e.Seq, err)
			}
		}
	}
	if s.PlantBatchPending() {
		return nil, nil, fmt.Errorf("runtime: tick %d: incomplete plant batch", s.Tick)
	}
	s.SetDurableCursor(cursor + contracts.EventCursor(len(events)))
	return events, touched, nil
}

// commandRows are the rows of the commands touched, in order: the admitted
// command's admission row, whose FirstSeq is the commit's first seq (under
// supersession that is the older command's cancelled, D1), and an update row
// for every other command.
func commandRows(s *world.State, touched []contracts.CommandID, admitted contracts.CommandID, events []contracts.WorldEvent) []CommandRow {
	if len(touched) == 0 {
		return nil
	}
	rows := make([]CommandRow, 0, len(touched))
	for _, id := range touched {
		rec, ok := s.Commands.Record(id)
		if !ok {
			continue // a status event for an unknown command links nothing (RecordEvent)
		}
		row := CommandRow{Command: rec.Command, Outcome: rec.Outcome}
		if id == admitted {
			row.FirstSeq = events[0].Seq
		}
		rows = append(rows, row)
	}
	return rows
}

// change stages apply on a clone of the state and makes it current only after
// its events commit. A caller's cancelled context returns before staging and
// changes nothing. Any later error (the step, a stamp, the commit) drops the
// staged state and stops the runtime (D3).
func (r *Runtime) change(ctx context.Context, checkpointable bool, apply func(*world.State) ([]world.EventDraft, contracts.CommandID, error)) ([]contracts.WorldEvent, error) {
	if err := r.stopped(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("runtime: tick %d: %w", r.state.Tick, err)
	}
	next := r.state.Clone()
	drafts, admitted, err := apply(next)
	if err != nil {
		return nil, r.fail(err)
	}
	events, err := r.commit(ctx, next, drafts, admitted, checkpointable)
	if err != nil {
		return nil, r.fail(err)
	}
	r.state = next
	if len(events) > 0 || checkpointable && r.checkpointDue(next.Tick) {
		r.markSaved(next.Tick)
	}
	return events, nil
}

// fail stops the runtime on err (D3) and returns it.
func (r *Runtime) fail(err error) error {
	r.failed = err
	r.cfg.Logger.Error("runtime stopped", "err", err)
	return err
}

// stopped returns ErrRuntimeFailed, with its cause, once a commit failed.
// Callers hold mu.
func (r *Runtime) stopped() error {
	if r.failed != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeFailed, r.failed)
	}
	return nil
}

// SubmitAction admits a generated action at the current tick. Semantic
// rejections are recorded outcomes. Schema and commit errors are returned.
func (r *Runtime) SubmitAction(ctx context.Context, cmd contracts.ActionCommand) (contracts.ActionOutcome, error) {
	if _, err := contracts.Encode(cmd); err != nil {
		return contracts.ActionOutcome{}, fmt.Errorf("runtime: invalid action command: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.stopped(); err != nil {
		return contracts.ActionOutcome{}, err
	}
	if err := ctx.Err(); err != nil {
		return contracts.ActionOutcome{}, fmt.Errorf("runtime: tick %d: %w", r.state.Tick, err)
	}
	// The book's dedupe runs first on both the running and the paused path,
	// and a duplicate changes nothing, so it needs no staged clone.
	if replayed, ok := r.state.Commands.Outcome(cmd.CommandID); ok {
		replayed.Replayed = true
		return replayed, nil
	}
	// A command the book pruned (or never held) may still have a durable row:
	// its stored outcome is replayed, with no event and no state change (D7,
	// ADR 0004). A failed read commits nothing, so it does not stop the
	// runtime. Keep the caller's cancellation and bound the wait under mu
	// even when a script supplies a context without a deadline.
	lookup, cancel := context.WithTimeout(ctx, r.cfg.CommitTimeout)
	row, ok, err := r.events.Command(lookup, cmd.CommandID)
	cancel()
	if err != nil {
		return contracts.ActionOutcome{}, fmt.Errorf("runtime: tick %d: look up command %s: %w", r.state.Tick, cmd.CommandID, err)
	} else if ok {
		replayed := row.Outcome
		replayed.EventSeqs = slices.Clone(replayed.EventSeqs)
		replayed.Replayed = true
		return replayed, nil
	}
	var admitted contracts.ActionOutcome
	events, err := r.change(ctx, false, func(s *world.State) ([]world.EventDraft, contracts.CommandID, error) {
		var out world.StepOutput
		if r.paused {
			admitted = s.SubmitActionWhilePaused(cmd, &out)
		} else {
			admitted = s.SubmitAction(cmd, &out)
		}
		if admitted.Replayed {
			return out.Events, "", nil
		}
		return out.Events, cmd.CommandID, nil
	})
	if err != nil {
		return contracts.ActionOutcome{}, err
	}
	r.publish(events, !admitted.Replayed)
	// The world admitted the command before the event log assigned its seqs.
	result, _ := r.state.Commands.Outcome(cmd.CommandID)
	result.Replayed = admitted.Replayed
	return result, nil
}

// StateHash returns the hash of the committed world state (world.State.Hash).
// It is a diagnostic accessor, read under the tick lock: the restart gate
// compares it with an uninterrupted run's at the resume tick (J2). It is not
// part of any contract and no observer sees it.
func (r *Runtime) StateHash() (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state.Hash()
}

// Outcome returns the current outcome of a known command.
func (r *Runtime) Outcome(id contracts.CommandID) (contracts.ActionOutcome, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state.Commands.Outcome(id)
}

// AfterTick registers fn to run after each tick Run commits, outside the
// tick lock, in registration order. A paused tick commits nothing and calls
// no hook. An error from fn stops Run. Register hooks before Run.
func (r *Runtime) AfterTick(fn func(context.Context) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.afterTick = append(r.afterTick, fn)
}

// Start commits the world_started event. A cold start's commit carries the
// tick-0 checkpoint, so every durable log names its bundle, schedule and
// protocol from seq 1 (D4). A restored runtime's (Restore) is
// world_started{restored, restoredFromTick} at its resume tick, committed even
// while paused, and carries no checkpoint (pre-flight I2). Call once before
// Run.
func (r *Runtime) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	events, err := r.change(ctx, r.restoredFrom == nil, func(s *world.State) ([]world.EventDraft, contracts.CommandID, error) {
		s.MindsAway()
		return startDrafts(r.epoch, r.restoredFrom), "", nil
	})
	if err != nil {
		return err
	}
	r.publish(events, false)
	return nil
}

func startDrafts(epoch contracts.Epoch, restoredFrom *contracts.Tick) []world.EventDraft {
	started := &contracts.WorldStartedEvent{Mode: contracts.WorldStartModeColdStart, Epoch: epoch}
	if restoredFrom != nil {
		from := *restoredFrom
		started.Mode, started.RestoredFromTick = contracts.WorldStartModeRestored, &from
	}
	return []world.EventDraft{{Payload: contracts.WorldEventPayload{WorldStartedEvent: started}}}
}

// Run advances the world on the fixed step until ctx is cancelled. A slow
// step skips missed wall-clock ticks instead of bursting (no catch-up storms);
// offline time is never simulated retroactively.
func (r *Runtime) Run(ctx context.Context) error {
	step := time.Duration(float64(time.Duration(r.manifest.Clock.StepMillis)*time.Millisecond) / r.cfg.TimeScale)
	if step <= 0 {
		return errors.New("runtime: step duration rounds to zero")
	}
	t := time.NewTicker(step)
	defer t.Stop()
	r.mu.Lock()
	r.running = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.running = false
		r.mu.Unlock()
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			if err := r.tickAndHooks(ctx); err != nil {
				if errors.Is(err, ctx.Err()) {
					return nil
				}
				return err
			}
		}
	}
}

// tickAndHooks runs one tick, then the AfterTick hooks if it committed.
func (r *Runtime) tickAndHooks(ctx context.Context) error {
	stepped, err := r.tick(ctx)
	if err != nil || !stepped {
		return err
	}
	r.mu.Lock()
	hooks := r.afterTick
	r.mu.Unlock()
	for _, fn := range hooks {
		if err := fn(ctx); err != nil {
			return err
		}
	}
	return nil
}

// Tick advances one step unless paused. Exposed for deterministic tests; it
// runs no AfterTick hook.
func (r *Runtime) Tick(ctx context.Context) error {
	_, err := r.tick(ctx)
	return err
}

// tick advances one step unless paused and reports whether it committed one.
func (r *Runtime) tick(ctx context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.stopped(); err != nil {
		return false, err
	}
	if r.paused {
		return false, nil
	}
	events, err := r.change(ctx, true, func(s *world.State) ([]world.EventDraft, contracts.CommandID, error) {
		out, err := r.kernel.Step(s)
		if err != nil {
			// A kernel error already names its tick.
			return nil, "", fmt.Errorf("runtime: %w", err)
		}
		return out.Events, "", nil
	})
	if err != nil {
		return false, err
	}
	r.publish(events, true)
	return true, nil
}

// BlockWorld returns the committed world or the requested subset of chunks.
func (r *Runtime) BlockWorld(chunks []int) (contracts.BlockWorld, error) {
	indices := slices.Clone(chunks)
	slices.Sort(indices)
	r.mu.Lock()
	defer r.mu.Unlock()
	w, err := r.state.BlockWorld(indices)
	if err != nil {
		return contracts.BlockWorld{}, err
	}
	epoch := r.epoch
	w.Epoch = &epoch
	w.EventCursor = r.events.Cursor(r.state.WorldID)
	return w, nil
}

// Snapshot projects the observer view of the current state.
func (r *Runtime) Snapshot() contracts.WorldSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snapshot()
}

// snapshot projects the observer view. Callers hold mu. The result shares no
// memory with the live state, so it may be encoded after mu is released.
func (r *Runtime) snapshot() contracts.WorldSnapshot {
	sim := contracts.SimulationStateRunning
	if r.paused {
		sim = contracts.SimulationStatePaused
	}

	return contracts.WorldSnapshot{
		Blocks:          r.state.BlockSummary(),
		ProtocolVersion: contracts.CurrentProtocolVersion,
		WorldID:         r.manifest.WorldID,
		Epoch:           r.epoch,
		Revision:        r.revision,
		Tick:            r.state.Tick,
		SimMillis:       r.state.SimMillis(),
		WallUnixMillis:  contracts.UnixMillis(r.cfg.Now().UnixMilli()),
		EventCursor:     r.events.Cursor(r.manifest.WorldID),
		Entities:        r.state.Entities(),
		Environment:     r.state.WorldEnvironment(),
		Status: contracts.RuntimeStatus{Simulation: sim,
			Telemetry: contracts.TelemetryStateSyntheticOnly, TimeScale: r.cfg.TimeScale},
	}
}

// Observe projects what creature perceives in the committed state: the
// world's bounded observation (O1) under the creature's regional weather.
// Its tick is the observedTick of the commands planned from it.
func (r *Runtime) Observe(creature contracts.EntityID) (contracts.Observation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return world.Observe(r.state, creature)
}

const epochAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// NewEpoch returns a fresh process-instance identifier.
func NewEpoch() contracts.Epoch {
	var b [20]byte
	_, _ = rand.Read(b[:])
	var s strings.Builder
	s.WriteString("ep_")
	for _, c := range b {
		s.WriteByte(epochAlphabet[int(c)%len(epochAlphabet)])
	}
	return contracts.Epoch(s.String())
}
