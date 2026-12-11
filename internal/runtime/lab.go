package runtime

import (
	"fmt"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// RunLab executes a cold, isolated world without wall-clock pacing. The
// callback reads the single-owner state and stamped events at tick zero and
// after every fixed step. It must not retain or mutate them. Discarding each
// prior tick bounds history. Any error ends the run and discards the state,
// so a lab needs neither a rollback clone nor a recoverable checkpoint.
func RunLab(data WorldData, ticks contracts.Tick, now func() time.Time, visit func(*world.State, []contracts.WorldEvent) error) ([]world.ScheduleEntry, error) {
	if ticks < 0 {
		return nil, fmt.Errorf("runtime: negative lab tick limit %d", ticks)
	}
	cfg, err := prepare(Config{Now: now}, data)
	if err != nil {
		return nil, err
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		return nil, err
	}
	kernel, err := newKernel(s, ProductionSystems())
	if err != nil {
		return nil, err
	}
	// No client subscribes to a lab epoch. A fixed epoch makes its complete
	// event stream reproducible, including the cold start.
	drafts := startDrafts("ep_00000000000000000000", nil)
	for {
		var events []contracts.WorldEvent
		if len(drafts) > 0 {
			events, _, err = stampEvents(s, s.DurableCursor(), drafts, cfg.Now)
			if err != nil {
				return nil, err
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
