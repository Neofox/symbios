package world

import (
	"fmt"
	"slices"
)

// The multi-rate kernel (W1, D6). It runs Scheduled systems in the list's
// order, each on its own cadence and phase, and checks every event a system
// drafts against the types it declares. NewKernel validates the declarations
// once; State.Step stays for tests and consults none of them.

// ScheduleEntry is one system of a kernel's schedule, in kernel order.
type ScheduleEntry struct {
	Name    string
	Version uint32
	Cadence int
	Phase   int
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
var knownFacets = []Facet{FacetEntities, FacetActions, FacetCommands, FacetBlocks, FacetLiquids, FacetLiquidInputs, FacetScenery, FacetRand}

// NewKernel validates systems, in order, and computes each Cadence once on s.
// It refuses:
//   - a System that is not Scheduled, and a duplicate name;
//   - a negative cadence, a Phase outside [0, Cadence), and a non-zero Phase
//     on a cadence of 0 (which never steps);
//   - a facet it does not know;
//   - an After naming the system itself or a system listed later (a name
//     absent from the list is ignored);
//   - a system that reads or writes a facet an earlier system writes without
//     reaching that system through After, directly or transitively.
//
// Each system's own declaration is checked first, then the order, each in
// list order. An error names the systems and facet involved.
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
			if j >= i {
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
	return k, nil
}

// Step advances exactly one fixed tick: it steps the due systems in order,
// checks each one's new drafts against its Emits, then prunes the command
// book, as State.Step does. A system steps on ticks where
// (tick − Phase) % Cadence == 0. An undeclared event type fails the tick
// with the drafts so far; the caller must drop the state.
func (k *Kernel) Step(s *State) (StepOutput, error) {
	s.Tick++
	var out StepOutput
	for _, e := range k.systems {
		if e.cadence == 0 || (int64(s.Tick)-int64(e.spec.Phase))%int64(e.cadence) != 0 {
			continue
		}
		n := len(out.Events)
		e.system.Step(s, &out)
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
