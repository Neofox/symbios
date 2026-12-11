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
}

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
	cognition contracts.CognitionState
	env       contracts.Environment
	afterTick []func(context.Context) error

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
	if cfg.TimeScale <= 0 {
		cfg.TimeScale = 1
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if data.Bundle == nil || !data.Bundle.MatchesManifest(data.Manifest) {
		return nil, errors.New("runtime: bundle and world manifest differ")
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		return nil, err
	}
	kernel, err := world.NewKernel(s, withActions(systems))
	if err != nil {
		return nil, fmt.Errorf("runtime: %w", err)
	}
	r := &Runtime{cfg: cfg, manifest: data.Manifest, kernel: kernel, events: events, epoch: NewEpoch(), state: s, bundle: data.Bundle,
		cognition: contracts.CognitionStateDisabled}
	r.env = r.baselineEnvironment()
	return r, nil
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
	if r.paused == paused {
		return nil
	}
	state := contracts.SimulationStateRunning
	if paused {
		state = contracts.SimulationStatePaused
	}
	events, err := r.commit(ctx, r.state, []world.EventDraft{{Payload: contracts.WorldEventPayload{
		SimulationStateChangedEvent: &contracts.SimulationStateChangedEvent{State: state, Reason: reason}}}})
	if err != nil {
		return err
	}
	r.paused = paused
	r.publish(events, true)
	return nil
}

// commit appends drafts to the event log for the current tick and returns the
// committed events. Callers hold mu. Once the log has assigned seqs, it links
// each status event to its command's outcome (effect events are linked by
// correlationId only) and stamps each blocks_changed seq onto s as the
// revision of the chunks it lists and of the block summary (ADR 0012). A
// stamping error fails the commit. In Wave 1B this becomes one transaction
// with the state change.
func (r *Runtime) commit(ctx context.Context, s *world.State, drafts []world.EventDraft) ([]contracts.WorldEvent, error) {
	if len(drafts) == 0 {
		return nil, nil
	}
	events, err := r.events.Append(ctx, r.manifest.WorldID, s.Tick, s.SimMillis(), r.cfg.Now(), drafts)
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		switch p := e.Payload; {
		case p.ActionStatusChangedEvent != nil:
			s.Commands.RecordEvent(p.ActionStatusChangedEvent.CommandID, e.Seq)
		case p.BlocksChangedEvent != nil:
			if err := s.StampBlocks(e.Seq, p.BlocksChangedEvent); err != nil {
				return nil, fmt.Errorf("runtime: stamp event %d: %w", e.Seq, err)
			}
		}
	}
	return events, nil
}

// change publishes the proposed state only after its semantic events commit.
// The in-memory log's Append always succeeds, so the normal 10 Hz loop can
// mutate in place. With a fallible log, stage on a copy-on-write state.
// Wave 1B can replace this staging copy with its tick transaction.
// An apply error drops the drafts and commits nothing. With the in-memory log
// the state has then already changed in place; W1's staged durable commit
// (D3) removes that.
func (r *Runtime) change(ctx context.Context, apply func(*world.State) ([]world.EventDraft, error)) ([]contracts.WorldEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	next := r.state
	if _, infallible := r.events.(*MemoryEventLog); !infallible {
		next = r.state.Clone()
	}
	drafts, err := apply(next)
	if err != nil {
		return nil, err
	}
	events, err := r.commit(ctx, next, drafts)
	if err != nil {
		return nil, err
	}
	r.state = next
	return events, nil
}

// SubmitAction admits a generated action at the current tick. Semantic
// rejections are recorded outcomes. Schema and commit errors are returned.
func (r *Runtime) SubmitAction(ctx context.Context, cmd contracts.ActionCommand) (contracts.ActionOutcome, error) {
	if _, err := contracts.Encode(cmd); err != nil {
		return contracts.ActionOutcome{}, fmt.Errorf("runtime: invalid action command: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var admitted contracts.ActionOutcome
	events, err := r.change(ctx, func(s *world.State) ([]world.EventDraft, error) {
		var out world.StepOutput
		if r.paused {
			admitted = s.SubmitActionWhilePaused(cmd, &out)
		} else {
			admitted = s.SubmitAction(cmd, &out)
		}
		return out.Events, nil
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

// Start commits the world_started event. Call once before Run.
func (r *Runtime) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	events, err := r.commit(ctx, r.state, []world.EventDraft{{Payload: contracts.WorldEventPayload{WorldStartedEvent: &contracts.WorldStartedEvent{
		Mode: contracts.WorldStartModeColdStart, Epoch: r.epoch}}}})
	if err != nil {
		return err
	}
	r.publish(events, false)
	return nil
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
	if r.paused {
		return false, nil
	}
	events, err := r.change(ctx, func(s *world.State) ([]world.EventDraft, error) {
		out, err := r.kernel.Step(s)
		return out.Events, err
	})
	if err != nil {
		// A kernel error already names its tick.
		return false, fmt.Errorf("runtime: %w", err)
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
	env := r.env
	env.Variables = slices.Clone(env.Variables)
	env.TimeOfDay = r.state.TimeOfDay()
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
		Environment:     env,
		Status: contracts.RuntimeStatus{Simulation: sim, Cognition: r.cognition,
			Telemetry: contracts.TelemetryStateSyntheticOnly, TimeScale: r.cfg.TimeScale},
	}
}

// Observe projects what creature perceives in the committed state: the
// world's bounded observation (O1) under the runtime's environment at the
// current time of day, as the snapshot reports it. Its tick is the
// observedTick of the commands planned from it.
func (r *Runtime) Observe(creature contracts.EntityID) (contracts.Observation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	env := r.env
	env.TimeOfDay = r.state.TimeOfDay()
	return world.Observe(r.state, creature, env)
}

// baselineEnvironment is a placeholder until internal/telemetry (Wave 1F)
// provides mapped values.
func (r *Runtime) baselineEnvironment() contracts.Environment {
	return contracts.Environment{TimeOfDay: r.state.TimeOfDay(), Daylight: 0.5, Variables: []contracts.EnvironmentValue{}}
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
