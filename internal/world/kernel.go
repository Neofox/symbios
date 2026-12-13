package world

import (
	"errors"
	"fmt"
	"slices"
)

// The multi-rate kernel (W1, D6). It runs Scheduled systems in the list's
// order, each on its own cadence and phase, and checks every event a system
// drafts against the types it declares. NewKernel validates the declarations
// once when binding a schedule to the state.

// ErrScheduleChanged: NewKernel was given another schedule than the one the
// restored checkpoint was saved under (D8).
var ErrScheduleChanged = errors.New("world: kernel: schedule changed since the checkpoint")

// ScheduleEntry is one system of a kernel's schedule, in kernel order.
type ScheduleEntry struct {
	Name    string `json:"name"`
	Version uint32 `json:"version"`
	Cadence int    `json:"cadence"`
	Phase   int    `json:"phase"`
}

// Zero is a valid phase and cadence. Require those values to be explicit
// before comparing the saved schedule with the kernel.
func (entry *ScheduleEntry) UnmarshalJSON(data []byte) error {
	type wire ScheduleEntry
	return decodeCompleteRecord(data, (*wire)(entry), "schedule")
}

// Kernel steps a validated list of Scheduled systems.
type Kernel struct {
	systems []kernelEntry
}

type kernelEntry struct {
	system  Scheduled
	spec    SystemSpec
	cadence int
}

// knownFacets are the facets a SystemSpec may name.
var knownFacets = []Facet{FacetEntities, FacetActions, FacetCommands, FacetBlocks, FacetLiquids, FacetLiquidInputs, FacetScenery, FacetRand, FacetWeather, FacetFields, FacetVegetation}

// NewKernel validates systems, in order, and computes each Cadence once on s.
// It refuses:
//   - a System that is not Scheduled, and a duplicate name;
//   - a negative cadence, a Phase outside [0, Cadence), and a non-zero Phase
//     on a cadence of 0 (which never steps);
//   - a facet it does not know;
//   - an After naming the system itself or a system listed later (a name
//     absent from the list is ignored);
//   - a system that reads or writes a facet an earlier system writes without
//     reaching that system through After, directly or transitively;
//   - with ErrScheduleChanged, a schedule other than the one a restored
//     checkpoint saved (D8), naming the first entry that differs.
//
// Each system's own declaration is checked first, then the order, each in
// list order, then the saved schedule. An error names the systems and facet
// involved. On success s carries the kernel's schedule for its next
// checkpoint; a refusal leaves s unchanged.
func NewKernel(s *State, systems []System) (*Kernel, error) {
	k := &Kernel{systems: make([]kernelEntry, 0, len(systems))}
	at := make(map[string]int, len(systems))
	for i, sys := range systems {
		sch, ok := sys.(Scheduled)
		if !ok {
			return nil, fmt.Errorf("world: kernel: system %q is not Scheduled", sys.Name())
		}
		name := sch.Name()
		if _, dup := at[name]; dup {
			return nil, fmt.Errorf("world: kernel: duplicate system %q", name)
		}
		at[name] = i
		spec := sch.Spec()
		spec.After = slices.Clone(spec.After)
		spec.Reads = slices.Clone(spec.Reads)
		spec.Writes = slices.Clone(spec.Writes)
		spec.Emits = slices.Clone(spec.Emits)
		cadence := sch.Cadence(s)
		switch {
		case cadence < 0:
			return nil, fmt.Errorf("world: kernel: system %q has cadence %d", name, cadence)
		case cadence == 0 && spec.Phase != 0:
			return nil, fmt.Errorf("world: kernel: system %q has phase %d on cadence 0, which never steps", name, spec.Phase)
		case cadence > 0 && (spec.Phase < 0 || spec.Phase >= cadence):
			return nil, fmt.Errorf("world: kernel: system %q has phase %d outside [0, %d)", name, spec.Phase, cadence)
		}
		for _, f := range slices.Concat(spec.Reads, spec.Writes) {
			if !slices.Contains(knownFacets, f) {
				return nil, fmt.Errorf("world: kernel: system %q declares unknown facet %q", name, f)
			}
		}
		k.systems = append(k.systems, kernelEntry{system: sch, spec: spec, cadence: cadence})
	}
	// before[i] marks the systems i reaches through After, transitively.
	before := make([][]bool, len(k.systems))
	for i, e := range k.systems {
		before[i] = make([]bool, len(k.systems))
		for _, name := range e.spec.After {
			j, listed := at[name]
			if !listed {
				continue
			}
			if j == i {
				return nil, fmt.Errorf("world: kernel: system %q runs after itself", name)
			}
			if j > i {
				return nil, fmt.Errorf("world: kernel: system %q runs after %q, which is listed later", e.system.Name(), name)
			}
			before[i][j] = true
			for m, reached := range before[j] {
				before[i][m] = before[i][m] || reached
			}
		}
		for j, earlier := range k.systems[:i] {
			if before[i][j] {
				continue
			}
			for _, f := range earlier.spec.Writes {
				if slices.Contains(e.spec.Reads, f) || slices.Contains(e.spec.Writes, f) {
					return nil, fmt.Errorf("world: kernel: system %q uses facet %q, which %q writes earlier, without After reaching %q",
						e.system.Name(), f, earlier.system.Name(), earlier.system.Name())
				}
			}
		}
	}
	schedule := k.Schedule()
	if s.scheduleSaved {
		if err := sameSchedule(s.schedule, schedule); err != nil {
			return nil, err
		}
	}
	s.schedule = schedule
	return k, nil
}

// sameSchedule compares a saved schedule with a kernel's, entry by entry,
// and names the first that differs.
func sameSchedule(saved, now []ScheduleEntry) error {
	for i := range max(len(saved), len(now)) {
		switch {
		case i >= len(saved):
			return fmt.Errorf("%w: system %q (version %d, cadence %d, phase %d) was not in the saved schedule",
				ErrScheduleChanged, now[i].Name, now[i].Version, now[i].Cadence, now[i].Phase)
		case i >= len(now):
			return fmt.Errorf("%w: saved system %q (version %d, cadence %d, phase %d) is missing",
				ErrScheduleChanged, saved[i].Name, saved[i].Version, saved[i].Cadence, saved[i].Phase)
		case saved[i] != now[i]:
			a, b := saved[i], now[i]
			return fmt.Errorf("%w: entry %d was %q version %d, cadence %d, phase %d; now %q version %d, cadence %d, phase %d",
				ErrScheduleChanged, i, a.Name, a.Version, a.Cadence, a.Phase, b.Name, b.Version, b.Cadence, b.Phase)
		}
	}
	return nil
}

// Step advances exactly one fixed tick: it steps the due systems in order,
// checks each one's new drafts against its Emits, then prunes the command
// book. A system steps on ticks where
// (tick − Phase) % Cadence == 0. A system error or undeclared event fails the tick
// with the drafts so far; the caller must drop the state.
func (k *Kernel) Step(s *State) (StepOutput, error) {
	s.Tick++
	// A dig can consume seed ordinals between vegetation intervals. Keep
	// this tick's vegetation and action receipts together in execution order.
	if s.plants != nil {
		s.plants.visits = 0
		s.plants.removedWaterML, s.plants.removedNutrients = 0, 0
		s.plants.transitions = nil
		if len(s.plants.receipts) > 0 {
			s.plants.receipts = s.plants.receipts[:0]
		}
	}
	var out StepOutput
	for _, e := range k.systems {
		if e.cadence == 0 || (int64(s.Tick)-int64(e.spec.Phase))%int64(e.cadence) != 0 {
			continue
		}
		n := len(out.Events)
		e.system.Step(s, &out)
		if out.Err == nil && s.plants != nil {
			out.Err = s.checkPlantJournal()
		}
		if out.Err != nil {
			return out, fmt.Errorf("world: kernel: tick %d: system %q: %w", s.Tick, e.system.Name(), out.Err)
		}
		for _, d := range out.Events[n:] {
			if t := d.Payload.Type(); !slices.Contains(e.spec.Emits, t) {
				return out, fmt.Errorf("world: kernel: tick %d: system %q drafted %q, which it does not declare", s.Tick, e.system.Name(), t)
			}
		}
	}
	s.Commands.Prune(s.Tick)
	return out, nil
}

// Schedule lists the kernel's systems in order with their law version,
// cadence and phase.
func (k *Kernel) Schedule() []ScheduleEntry {
	out := make([]ScheduleEntry, len(k.systems))
	for i, e := range k.systems {
		out[i] = ScheduleEntry{Name: e.system.Name(), Version: e.spec.Version, Cadence: e.cadence, Phase: e.spec.Phase}
	}
	return out
}
