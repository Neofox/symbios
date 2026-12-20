package main

import (
	"errors"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Native commands pass runtime.RunLabWithInputs directly. A suite attaches
// the W7 recorder to that call while preserving the original verifier layout.
type labExecutor func(runtime.WorldData, c.Tick, func() time.Time, runtime.LabInputs, func(*world.State, []c.WorldEvent) error) ([]world.ScheduleEntry, error)

func (p runPlan) runNative(dir string, log io.Writer, in runtime.LabInputs, visit func(*world.State, []c.WorldEvent) error) ([]world.ScheduleEntry, error) {
	if log == nil {
		log = io.Discard
	}
	if p.parent != nil || in.Resume != nil {
		return nil, errors.New("native audits require an unedited cold trajectory")
	}
	var schedule []world.ScheduleEntry
	execute := func(d runtime.WorldData, end c.Tick, now func() time.Time, native runtime.LabInputs, observe func(*world.State, []c.WorldEvent) error) ([]world.ScheduleEntry, error) {
		if native.Resume != nil {
			// A geology proof performs its own checkpoint replay after recording.
			native.RunDigest = in.RunDigest
			return runtime.RunLabWithInputs(d, end, now, native, observe)
		}
		if end != p.end || !now().Equal(p.now()) || d.Bundle.ID() != p.data.Bundle.ID() || !reflect.DeepEqual(d.Entities, p.data.Entities) ||
			!reflect.DeepEqual(native.Commands, in.Commands) || !slices.Equal(native.Rain, in.Rain) || !reflect.DeepEqual(native.Trace, in.Trace) ||
			native.MeasureTransfers != in.MeasureTransfers || p.trip == nil && native.RunDigest != in.RunDigest {
			return nil, errors.New("native and recorded inputs disagree")
		}
		combined := in
		// Each writer retires its own checkpoint entries. Capture the union
		// once, including extra native milestones requested during lineage.
		combined.Checkpoints = maps.Clone(native.Checkpoints)
		maps.Copy(combined.Checkpoints, in.Checkpoints)
		combined.OnLineage = func(rows []c.LabLineageEntry) error {
			for _, send := range []func([]c.LabLineageEntry) error{native.OnLineage, in.OnLineage} {
				if send != nil {
					if err := send(rows); err != nil {
						return err
					}
				}
			}
			for _, row := range rows {
				if cp := native.Checkpoints[row.Tick]; cp != nil {
					combined.Checkpoints[row.Tick] = cp
				}
			}
			return nil
		}
		var err error
		schedule, err = runtime.RunLabWithInputs(d, end, now, combined, func(s *world.State, events []c.WorldEvent) error {
			if cp := combined.Checkpoints[s.Tick]; cp != nil {
				for _, dst := range []*runtime.LabCheckpoint{native.Checkpoints[s.Tick], in.Checkpoints[s.Tick]} {
					if dst != nil && dst != cp {
						*dst = *cp
					}
				}
				delete(combined.Checkpoints, s.Tick)
			}
			if err := observe(s, events); err != nil {
				return err
			}
			return visit(s, events)
		})
		return schedule, err
	}
	switch {
	case p.vegetation != nil:
		p.vegetation.dir, p.vegetation.progress = dir, log
		err := p.vegetation.recordWith(execute)
		return schedule, err
	case p.workshop != nil:
		if err := os.Mkdir(dir, 0700); err != nil {
			return nil, err
		}
		p.workshop.dir = dir
		_, err := p.workshop.runWith(true, log, execute)
		return schedule, err
	case p.trip != nil:
		err := p.trip.proveWith(log, execute)
		return schedule, err
	default:
		return nil, errors.New("no native audit for this run")
	}
}
