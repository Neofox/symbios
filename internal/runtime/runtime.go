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
	systems  []world.System
	events   EventLog
	epoch    contracts.Epoch

	mu        sync.Mutex
	state     *world.State
	revision  contracts.Revision
	paused    bool
	running   bool
	cognition contracts.CognitionState
	env       contracts.Environment
}

// New builds a runtime from loaded world data. Systems run in order each tick.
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
	s, err := world.NewStateWithTerrain(data.Manifest, data.Entities, data.Terrain)
	if err != nil {
		return nil, err
	}
	r := &Runtime{cfg: cfg, manifest: data.Manifest, systems: systems, events: events, epoch: NewEpoch(), state: s,
		cognition: contracts.CognitionStateDisabled}
	r.env = r.baselineEnvironment()
	return r, nil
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
	r.paused = paused
	state := contracts.SimulationStateRunning
	if paused {
		state = contracts.SimulationStatePaused
	}
	r.revision++
	_, err := r.commit(ctx, []world.EventDraft{{Payload: contracts.WorldEventPayload{
		SimulationStateChangedEvent: &contracts.SimulationStateChangedEvent{State: state, Reason: reason}}}})
	return err
}

// commit appends drafts to the event log for the current tick. Callers hold mu.
// In Wave 1B this becomes one transaction with the state change.
func (r *Runtime) commit(ctx context.Context, drafts []world.EventDraft) ([]contracts.WorldEvent, error) {
	if len(drafts) == 0 {
		return nil, nil
	}
	return r.events.Append(ctx, r.manifest.WorldID, r.state.Tick, r.state.SimMillis(), r.cfg.Now(), drafts)
}

// Start commits the world_started event. Call once before Run.
func (r *Runtime) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, err := r.commit(ctx, []world.EventDraft{{Payload: contracts.WorldEventPayload{WorldStartedEvent: &contracts.WorldStartedEvent{
		Mode: contracts.WorldStartModeColdStart, Epoch: r.epoch}}}})
	return err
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
			if err := r.Tick(ctx); err != nil {
				return err
			}
		}
	}
}

// Tick advances one step unless paused. Exposed for deterministic tests.
func (r *Runtime) Tick(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.paused {
		return nil
	}
	out := r.state.Step(r.systems)
	r.revision++
	if _, err := r.commit(ctx, out.Events); err != nil {
		return fmt.Errorf("runtime: commit tick %d: %w", r.state.Tick, err)
	}
	return nil
}

// Snapshot projects the observer view of the current state.
func (r *Runtime) Snapshot() contracts.WorldSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	sim := contracts.SimulationStateRunning
	if r.paused {
		sim = contracts.SimulationStatePaused
	}
	env := r.env
	env.TimeOfDay = r.state.TimeOfDay()
	return contracts.WorldSnapshot{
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
