package runtime

import (
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// LabInputs is local to a trial. Commands are ordered by submission tick,
// then command ID. A resumed trial takes the same complete input lists.
type LabInputs struct {
	// RunDigest optionally binds checkpoints to the complete recorded
	// experiment, including its measurement sites and comparison schedule.
	RunDigest        contracts.LabDigest
	MeasureTransfers bool
	// Trace selects a starting seed. OnLineage receives detached rows before
	// checkpoint capture and visit, so it can request a checkpoint this tick.
	Trace     *contracts.LabTraceSelection
	OnLineage func([]contracts.LabLineageEntry) error
	Commands  []contracts.LabCommand
	Rain      []contracts.LabRainInterval
	Resume    *LabCheckpoint
	// Optional, in-process destinations at named ticks. Each is filled
	// before visit, using the original validated inputs, after admissions.
	Checkpoints map[contracts.Tick]*LabCheckpoint
}

// LabCheckpoint pairs an ordinary kernel checkpoint (including tick and
// stamped cursor) with the identity of the experiment that produced it.
// This in-process record never enters a production store or world hash.
type LabCheckpoint struct {
	Trace  *lineage
	State  []byte
	Digest [sha256.Size]byte
}

// Pin the original input lists once, before any callback. Seed entities
// are part of the experiment, but not part of the block bundle ID.
func labIdentity(data WorldData, commands []contracts.LabCommand, rain []contracts.LabRainInterval, trace *contracts.LabTraceSelection, run contracts.LabDigest) ([sha256.Size]byte, error) {
	raw, err := json.Marshal([]any{data.Bundle.ID(), data.Entities, commands, rain, trace, run}, json.Deterministic(true))
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(raw), nil
}

func labDigest(id [sha256.Size]byte, state []byte, trace *lineage) ([sha256.Size]byte, error) {
	h := sha256.New()
	h.Write(id[:])
	if trace != nil {
		raw, err := json.Marshal(trace, json.Deterministic(true))
		if err != nil {
			return [sha256.Size]byte{}, err
		}
		cursor := sha256.Sum256(raw)
		h.Write(cursor[:])
	}
	h.Write(state)
	return [sha256.Size]byte(h.Sum(nil)), nil
}

func labCommands(entries []contracts.LabCommand) ([]contracts.LabCommand, error) {
	if len(entries) > 4096 {
		return nil, fmt.Errorf("runtime: too many lab commands")
	}
	seen := make(map[contracts.CommandID]bool)
	commands := make([]contracts.LabCommand, len(entries))
	for i, entry := range entries {
		id := entry.Command.CommandID
		if entry.SubmitTick == 0 || seen[id] {
			return nil, fmt.Errorf("runtime: tick-zero or duplicate lab command %s", id)
		}
		if i > 0 {
			prev := entries[i-1]
			if prev.SubmitTick > entry.SubmitTick || prev.SubmitTick == entry.SubmitTick && prev.Command.CommandID > id {
				return nil, fmt.Errorf("runtime: out-of-order lab command %s", id)
			}
		}
		seen[id] = true
		// A command contains pointers, so a shallow slice copy is insufficient.
		raw, err := contracts.Marshal(entry)
		if err != nil {
			return nil, err
		}
		commands[i], err = contracts.Decode[contracts.LabCommand](raw)
		if err != nil {
			return nil, fmt.Errorf("runtime: lab command %d: %w", i, err)
		}
	}
	return commands, nil
}

// RunLab executes an isolated cold world without external inputs.
func RunLab(data WorldData, ticks contracts.Tick, now func() time.Time, visit func(*world.State, []contracts.WorldEvent) error) ([]world.ScheduleEntry, error) {
	return RunLabWithInputs(data, ticks, now, LabInputs{}, visit)
}

// RunLabWithInputs advances to an absolute tick without wall-clock pacing.
// Visit reads the single-owner state and stamped events at the starting
// tick and after each step. It must not retain or mutate them. A resumed
// run visits its checkpoint with no new events. Any error ends the run.
func RunLabWithInputs(data WorldData, ticks contracts.Tick, now func() time.Time, inputs LabInputs, visit func(*world.State, []contracts.WorldEvent) error) ([]world.ScheduleEntry, error) {
	if ticks < 0 {
		return nil, fmt.Errorf("runtime: negative lab tick limit %d", ticks)
	}
	cfg, err := prepare(Config{Now: now}, data)
	if err != nil {
		return nil, err
	}
	commands, err := labCommands(inputs.Commands)
	if err != nil {
		return nil, err
	}
	rain, err := world.NewLabRain(inputs.Rain)
	if err != nil {
		return nil, err
	}

	var identity [sha256.Size]byte
	if inputs.Resume != nil || inputs.Checkpoints != nil {
		identity, err = labIdentity(data, commands, inputs.Rain, inputs.Trace, inputs.RunDigest)
		if err != nil {
			return nil, err
		}
	}
	var trace *lineage
	var s *world.State
	var drafts []world.EventDraft
	if cp := inputs.Resume; cp != nil {
		digest, err := labDigest(identity, cp.State, cp.Trace)
		if err != nil || digest != cp.Digest || (inputs.Trace == nil) != (cp.Trace == nil) {
			return nil, fmt.Errorf("runtime: lab checkpoint or inputs changed")
		}
		if cp.Trace != nil {
			trace = new(*cp.Trace)
		}
		s, err = world.RestoreCheckpoint(cp.State, data.Bundle)
		if err != nil {
			return nil, err
		}
		if ticks < s.Tick {
			return nil, fmt.Errorf("runtime: lab tick limit %d before checkpoint %d", ticks, s.Tick)
		}
		for len(commands) > 0 && commands[0].SubmitTick <= s.Tick {
			commands = commands[1:]
		}
	} else {
		s, err = world.NewState(data.Bundle, data.Entities)
		if err != nil {
			return nil, err
		}
		if inputs.Trace != nil {
			if _, err := contracts.Encode(*inputs.Trace); err != nil {
				return nil, err
			}
			if !s.HasSeed(*inputs.Trace) {
				return nil, fmt.Errorf("runtime: missing starting seed")
			}
			trace = &lineage{Source: *inputs.Trace, Generation: 1}
		}
		// No clients subscribe to this fixed, reproducible cold epoch.
		drafts = startDrafts("ep_00000000000000000000", nil)
	}
	if inputs.MeasureTransfers {
		s.EnableLabTransfers()
	}
	systems := ProductionSystems()
	if len(inputs.Rain) > 0 {
		if rain.Cadence(s) == 0 {
			return nil, fmt.Errorf("runtime: lab rain requires regional weather and liquid water")
		}
		for i, system := range systems {
			if _, ok := system.(world.RainSystem); ok {
				systems[i] = rain
			}
		}
	}
	kernel, err := newKernel(s, systems)
	if err != nil {
		return nil, err
	}
	resuming := inputs.Resume != nil
	for {
		var events []contracts.WorldEvent
		if len(drafts) > 0 {
			events, _, err = stampEvents(s, s.DurableCursor(), drafts, cfg.Now)
			if err != nil {
				return nil, err
			}
		}
		// Each admission follows the fully stamped tick and observes the
		// effects of the preceding admission, just as Runtime.SubmitAction.
		for len(commands) > 0 && commands[0].SubmitTick == s.Tick {
			var out world.StepOutput
			s.SubmitAction(commands[0].Command, &out)
			commands = commands[1:]
			admitted, _, err := stampEvents(s, s.DurableCursor(), out.Events, cfg.Now)
			if err != nil {
				return nil, err
			}
			events = append(events, admitted...)
		}
		if trace != nil && !resuming {
			rows := trace.advance(s)
			if len(rows) > 0 && inputs.OnLineage != nil {
				if err := inputs.OnLineage(rows); err != nil {
					return nil, err
				}
			}
		}
		resuming = false
		if cp := inputs.Checkpoints[s.Tick]; cp != nil {
			state, err := s.MarshalCheckpoint()
			if err != nil {
				return nil, err
			}
			digest, err := labDigest(identity, state, trace)
			if err != nil {
				return nil, err
			}
			*cp = LabCheckpoint{State: state, Digest: digest}
			if trace != nil {
				cp.Trace = new(*trace)
			}
		}
		if err := visit(s, events); err != nil {
			return nil, err
		}
		if s.Tick == ticks {
			return kernel.Schedule(), nil
		}
		out, err := kernel.Step(s)
		if err != nil {
			return nil, fmt.Errorf("runtime: %w", err)
		}
		drafts = out.Events
	}
}
