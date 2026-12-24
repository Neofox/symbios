package world

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

// The multi-rate kernel (W1, Task 1, D6): declared systems in a fixed order,
// stepped on their cadence and phase, checked against their declared events.

// Bind before the first checkpoint, even when saving at tick zero.
func bindTestKernel(t testing.TB, s *State, systems ...System) *Kernel {
	t.Helper()
	k, err := NewKernel(s, systems)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func scheduledSteps(t testing.TB, s *State, systems ...System) func() StepOutput {
	t.Helper()
	k := bindTestKernel(t, s, systems...)
	return func() StepOutput {
		t.Helper()
		out, err := k.Step(s)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
}

// kernelProbe is a Scheduled test system with a free declaration. It records
// the ticks it steps on and runs emit, when set, on each of them.
type kernelProbe struct {
	name    string
	cadence int
	spec    SystemSpec
	steps   []contracts.Tick
	emit    func(s *State, out *StepOutput)
}

func (p *kernelProbe) Name() string       { return p.name }
func (p *kernelProbe) Cadence(*State) int { return p.cadence }
func (p *kernelProbe) Dirty(*State) []int { return nil }
func (p *kernelProbe) Spec() SystemSpec   { return p.spec }
func (p *kernelProbe) Step(s *State, out *StepOutput) {
	p.steps = append(p.steps, s.Tick)
	if p.emit != nil {
		p.emit(s, out)
	}
}

// probe is a cadence-1 kernelProbe at version 1.
func probe(name string, spec SystemSpec) *kernelProbe {
	spec.Version = 1
	return &kernelProbe{name: name, cadence: 1, spec: spec}
}

// liquidSpy is the liquid system, recording the ticks the kernel steps it on.
// LiquidSystem.Step gates itself and drafts nothing at rest, so only a spy
// can show the kernel skipping it (M4).
type liquidSpy struct {
	LiquidSystem
	steps []contracts.Tick
}

func (l *liquidSpy) Step(s *State, out *StepOutput) {
	l.steps = append(l.steps, s.Tick)
	l.LiquidSystem.Step(s, out)
}

// plainSystem is a System that is not Scheduled.
type plainSystem struct{}

func (plainSystem) Name() string             { return "plain" }
func (plainSystem) Step(*State, *StepOutput) {}

// referenceStep deliberately ignores the schedule. For kernel parity only,
// call each system every tick and let its own cadence guard decide.
func referenceStep(s *State, systems []System) StepOutput {
	s.Tick++
	var out StepOutput
	for _, sys := range systems {
		sys.Step(s, &out)
	}
	s.Commands.Prune(s.Tick)
	return out
}

// Compare every draft and ledger through the lake breach, plus periodic hashes.
func TestKernelMatchesReferenceDrain(t *testing.T) {
	s := islandState(t)
	breach(t, s, LiquidSystem{})
	b := s.Clone()
	k, err := NewKernel(b, []System{LiquidSystem{}, ActionSystem{}})
	if err != nil {
		t.Fatal(err)
	}
	flows := 0
	for range 1500 {
		want := referenceStep(s, []System{LiquidSystem{}, ActionSystem{}})
		got, err := k.Step(b)
		if err != nil {
			t.Fatalf("tick %d: %v", b.Tick, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("tick %d: kernel drafts %+v, reference drafts %+v", b.Tick, got, want)
		}
		if s.Tick != b.Tick || s.LiquidLedger("water") != b.LiquidLedger("water") {
			t.Fatalf("kernel diverged at tick %d", s.Tick)
		}
		if s.Tick%500 == 0 && mustHash(t, s) != mustHash(t, b) {
			t.Fatalf("kernel state diverged at tick %d", s.Tick)
		}
		flows += len(want.Events)
	}
	if flows == 0 {
		t.Fatal("the drain drafted nothing: the comparison saw no change")
	}
	t.Logf("%d drafts over 1,500 ticks", flows)
}

// TestKernelStepsOnlyDueSystems: a system steps on ticks where
// (tick − Phase) % Cadence == 0, and a cadence of 0 never steps.
func TestKernelStepsOnlyDueSystems(t *testing.T) {
	s := islandState(t)
	liquids := &liquidSpy{}
	third := &kernelProbe{name: "third", cadence: 3, spec: SystemSpec{Version: 1, Phase: 1}}
	never := &kernelProbe{name: "never", spec: SystemSpec{Version: 1}}
	k, err := NewKernel(s, []System{liquids, third, never})
	if err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if _, err := k.Step(s); err != nil {
			t.Fatal(err)
		}
	}
	if s.Tick != 10 {
		t.Fatalf("tick %d after 10 steps", s.Tick)
	}
	if want := []contracts.Tick{1, 4, 7, 10}; !slices.Equal(third.steps, want) {
		t.Fatalf("cadence 3, phase 1 stepped on %v, want %v", third.steps, want)
	}
	if want := []contracts.Tick{5, 10}; !slices.Equal(liquids.steps, want) {
		t.Fatalf("liquids stepped on %v, want %v", liquids.steps, want)
	}
	if len(never.steps) != 0 {
		t.Fatalf("cadence 0 stepped on %v", never.steps)
	}
}

// Mirror runtime.ProductionSystems plus the action system registered by
// the runtime. The world cannot import its caller.
func productionTestSystems() []System {
	return []System{WeatherSystem{}, RainSystem{}, SoilSystem{}, LiquidSystem{},
		VegetationSystem{}, ResourceSystem{}, WorkshopSystem{}, AnimalSystem{}, MindSystem{}, NeedsSystem{}, FindSystem{}, ActionSystem{}}
}

// TestKernelSchedule: the island's production schedule, in kernel order, and
// their declared facets and dependencies.
func TestKernelSchedule(t *testing.T) {
	s := islandState(t)
	k, err := NewKernel(s, productionTestSystems())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := k.Schedule(), []ScheduleEntry{{"weather", 3, 3000, 0}, {"rain", 3, 5, 0}, {"soil", 6, 3000, 0}, {"liquids", 10, 5, 0}, {"vegetation", 5, 3000, 0}, {"resources", 1, 1, 0}, {"workshop", 1, 1, 0}, {"animals", 3, 1, 0}, {"minds", 1, 1, 0}, {"needs", 2, 600, 0}, {"finds", 3, 600, 0}, {"actions", 19, 1, 0}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("schedule %v, want %v", got, want)
	}
	rain := SystemSpec{Version: 3, After: []string{"weather"},
		Reads:  []Facet{FacetWeather, FacetBlocks, FacetLiquids, FacetFields},
		Writes: []Facet{FacetWeather, FacetFields}}
	if got := (RainSystem{}).Spec(); !reflect.DeepEqual(got, rain) {
		t.Fatalf("rain spec %+v, want %+v", got, rain)
	}
	soil := SystemSpec{Version: 6, After: []string{"rain"},
		Reads:  []Facet{FacetWeather, FacetBlocks, FacetLiquids, FacetEntities, FacetFields, FacetVegetation},
		Writes: []Facet{FacetFields, FacetVegetation}, Emits: []string{"snow_cover_changed"}}
	if got := (SoilSystem{}).Spec(); !reflect.DeepEqual(got, soil) {
		t.Fatalf("soil spec %+v, want %+v", got, soil)
	}
	liquids := SystemSpec{Version: 10, After: []string{"rain", "soil"},
		Reads:  []Facet{FacetBlocks, FacetLiquids, FacetLiquidInputs, FacetEntities, FacetFields, FacetWeather},
		Writes: []Facet{FacetBlocks, FacetLiquids, FacetFields, FacetEntities},
		Emits:  []string{"blocks_changed"}}
	if got := (LiquidSystem{}).Spec(); !reflect.DeepEqual(got, liquids) {
		t.Fatalf("liquids spec %+v, want %+v", got, liquids)
	}
	vegetation := SystemSpec{Version: 5, After: []string{"soil", "liquids"},
		Reads:  []Facet{FacetBlocks, FacetLiquids, FacetFields, FacetEntities, FacetScenery, FacetVegetation, FacetWeather},
		Writes: []Facet{FacetFields, FacetEntities, FacetScenery, FacetVegetation, FacetBlocks},
		Emits:  []string{"blocks_changed"}}
	if got := (VegetationSystem{}).Spec(); !reflect.DeepEqual(got, vegetation) {
		t.Fatalf("vegetation spec %+v, want %+v", got, vegetation)
	}
	resources := SystemSpec{Version: 1, After: []string{"vegetation"},
		Reads: []Facet{FacetEntities}, Writes: []Facet{FacetEntities}, Emits: []string{"resource_changed"}}
	if got := (ResourceSystem{}).Spec(); !reflect.DeepEqual(got, resources) {
		t.Fatalf("resources spec %+v, want %+v", got, resources)
	}
	workshop := SystemSpec{Version: 1, After: []string{"vegetation", "resources"},
		Reads: []Facet{FacetEntities}, Writes: []Facet{FacetEntities}, Emits: []string{"station_job_changed"}}
	if got := (WorkshopSystem{}).Spec(); !reflect.DeepEqual(got, workshop) {
		t.Fatalf("workshop spec %+v, want %+v", got, workshop)
	}
	animals := SystemSpec{Version: 3, After: []string{"liquids", "vegetation", "resources", "workshop"},
		Reads:  []Facet{FacetEntities, FacetActions, FacetCommands, FacetBlocks, FacetLiquids, FacetScenery, FacetFields, FacetVegetation},
		Writes: []Facet{FacetEntities}, Emits: []string{"animal_deed", "inventory_changed", "entity_created"}}
	if got := (AnimalSystem{}).Spec(); !reflect.DeepEqual(got, animals) {
		t.Fatalf("animals spec %+v, want %+v", got, animals)
	}
	minds := SystemSpec{Version: 1, After: []string{"animals", "workshop", "resources", "vegetation"},
		Reads: []Facet{FacetEntities, FacetActions}, Writes: []Facet{FacetEntities}, Emits: []string{"doze_changed"}}
	if got := (MindSystem{}).Spec(); !reflect.DeepEqual(got, minds) {
		t.Fatalf("minds spec %+v, want %+v", got, minds)
	}
	needs := SystemSpec{Version: 2, After: []string{"minds"}, Reads: []Facet{FacetEntities, FacetActions}, Writes: []Facet{FacetEntities}, Emits: []string{"food_spoiled", "inventory_changed"}}
	if got := (NeedsSystem{}).Spec(); !reflect.DeepEqual(got, needs) {
		t.Fatalf("needs spec %+v, want %+v", got, needs)
	}
	finds := SystemSpec{Version: 3, After: []string{"liquids", "vegetation", "needs"}, Reads: []Facet{FacetEntities, FacetBlocks, FacetLiquids, FacetScenery, FacetFields, FacetVegetation},
		Writes: []Facet{FacetEntities}, Emits: []string{"entity_created", "entity_removed", "work_changed", "animal_deed"}}
	if got := (FindSystem{}).Spec(); !reflect.DeepEqual(got, finds) {
		t.Fatalf("finds spec %+v, want %+v", got, finds)
	}
	all := []Facet{FacetEntities, FacetActions, FacetCommands, FacetBlocks, FacetLiquids, FacetScenery, FacetFields, FacetVegetation}
	actions := SystemSpec{Version: 19, After: []string{"weather", "rain", "liquids", "vegetation", "resources", "workshop", "animals", "minds", "needs", "finds"}, Reads: append(all, FacetWeather), Writes: all,
		Emits: []string{"action_status_changed", "blocks_changed", "inventory_changed", "resource_changed", "entity_created", "entity_removed", "station_job_changed", "water_transferred", "inspected", "snow_cover_changed", "work_changed", "letter_posted", "letters_read", "fished", "animal_deed", "tool_worn_out", "restoration", "traded"}}
	if got := (ActionSystem{}).Spec(); !reflect.DeepEqual(got, actions) {
		t.Fatalf("actions spec %+v, want %+v", got, actions)
	}
	if c, d := (ActionSystem{}).Cadence(s), (ActionSystem{}).Dirty(s); c != 1 || d != nil {
		t.Fatalf("actions cadence %d, dirty %v", c, d)
	}
}

// TestNewKernelRefuses: NewKernel refuses an undeclared system, a duplicate
// name, an After naming a later system, a facet conflict that no After
// orders, and a phase outside the cadence, naming the systems or facet.
func TestNewKernelRefuses(t *testing.T) {
	s := islandState(t)
	blocks := SystemSpec{Writes: []Facet{FacetBlocks}}
	reader := SystemSpec{Reads: []Facet{FacetEntities}}
	for _, tc := range []struct {
		name    string
		systems []System
		want    []string // substrings of the error
	}{
		{"plain System", []System{plainSystem{}}, []string{`"plain"`, "Scheduled"}},
		{"duplicate name", []System{probe("a", reader), probe("a", reader)}, []string{`"a"`, "duplicate"}},
		{"After a later system", []System{probe("a", SystemSpec{After: []string{"b"}}), probe("b", SystemSpec{})}, []string{`"a"`, `"b"`, "later"}},
		{"After itself", []System{probe("a", SystemSpec{After: []string{"a"}})}, []string{`"a"`, "itself"}},
		{"workshop before resources", []System{WorkshopSystem{}, ResourceSystem{}}, []string{`"workshop"`, `"resources"`}},
		{"actions before workshop", []System{ActionSystem{}, WorkshopSystem{}}, []string{`"actions"`, `"workshop"`}},
		{"actions before liquids", []System{ActionSystem{}, LiquidSystem{}}, []string{`"actions"`, `"liquids"`}},
		{"unordered field reader", []System{probe("soil", SystemSpec{Writes: []Facet{FacetFields}}), probe("roots", SystemSpec{Reads: []Facet{FacetFields}})}, []string{`"soil"`, `"roots"`, `"fields"`}},
		{"unordered writers", []System{probe("a", blocks), probe("b", blocks)}, []string{`"a"`, `"b"`, `"blocks"`}},
		{"reader after an unordered writer", []System{probe("a", blocks), probe("b", SystemSpec{Reads: []Facet{FacetBlocks}})}, []string{`"a"`, `"b"`, `"blocks"`}},
		{"phase at the cadence", []System{&kernelProbe{name: "p", cadence: 3, spec: SystemSpec{Version: 1, Phase: 3}}}, []string{`"p"`, "phase 3"}},
		{"negative phase", []System{&kernelProbe{name: "p", cadence: 3, spec: SystemSpec{Version: 1, Phase: -1}}}, []string{`"p"`, "phase -1"}},
		{"phase on cadence 0", []System{&kernelProbe{name: "p", spec: SystemSpec{Version: 1, Phase: 1}}}, []string{`"p"`, "phase 1"}},
		{"negative cadence", []System{&kernelProbe{name: "p", cadence: -1, spec: SystemSpec{Version: 1}}}, []string{`"p"`, "cadence -1"}},
		{"unknown facet", []System{probe("a", SystemSpec{Reads: []Facet{"unregistered"}})}, []string{`"a"`, `"unregistered"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewKernel(s, tc.systems)
			if err == nil {
				t.Fatal("accepted")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not name %s", err, w)
				}
			}
		})
	}
	for _, tc := range []struct {
		name    string
		systems []System
	}{
		{"ordered field reader", []System{probe("soil", SystemSpec{Writes: []Facet{FacetFields}}), probe("roots", SystemSpec{After: []string{"soil"}, Reads: []Facet{FacetFields}})}},
		{"writers ordered by After", []System{probe("a", blocks), probe("b", SystemSpec{After: []string{"a"}, Writes: []Facet{FacetBlocks}})}},
		{"reader reaching the writer transitively", []System{probe("a", blocks), probe("b", SystemSpec{After: []string{"a"}}), probe("c", SystemSpec{After: []string{"b"}, Reads: []Facet{FacetBlocks}})}},
		{"read-only probe before actions", []System{probe("probe", reader), ActionSystem{}}},
		{"actions alone", []System{ActionSystem{}}},
		{"cadence 0, phase 0", []System{&kernelProbe{name: "p", spec: SystemSpec{Version: 1}}}},
		{"liquids before actions", []System{LiquidSystem{}, ActionSystem{}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewKernel(s, tc.systems); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestUndeclaredEmitFailsTheTick: a system that drafts a type its Emits does
// not declare fails the tick with an error naming it and the type.
func TestUndeclaredEmitFailsTheTick(t *testing.T) {
	s := islandState(t)
	p := probe("silent", SystemSpec{Emits: []string{}})
	p.emit = func(_ *State, out *StepOutput) {
		out.Emit(EventDraft{SubjectIDs: []contracts.EntityID{}, Payload: contracts.WorldEventPayload{BlocksChangedEvent: &contracts.BlocksChangedEvent{}}})
	}
	k, err := NewKernel(s, []System{p})
	if err != nil {
		t.Fatal(err)
	}
	_, err = k.Step(s)
	if err == nil {
		t.Fatal("an undeclared blocks_changed passed")
	}
	for _, w := range []string{`"silent"`, `"blocks_changed"`} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q does not name %s", err, w)
		}
	}
}

func TestW3KernelMatchesReferenceCadences(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Clock.StepMillis, m.Clock.BioStepMillis = 700, 1400
	s := liquidTestState(t, m, cat, fieldTestFill, nil)
	manual := s.Clone()
	systems := []System{WeatherSystem{}, RainSystem{}, SoilSystem{}, LiquidSystem{}, ActionSystem{}}
	k, err := NewKernel(s, systems)
	if err != nil {
		t.Fatal(err)
	}
	if got := k.Schedule(); got[2].Cadence != 429 || got[3].Cadence != 5 {
		t.Fatal(got)
	}
	for s.Tick < 2150 {
		got, err := k.Step(s)
		want := referenceStep(manual, systems)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("tick %d: %v, kernel %+v, manual %+v", s.Tick, err, got, want)
		}
		if s.Tick == 428 || s.Tick%429 == 0 || s.Tick == 2150 {
			if hash(t, manual) != hash(t, s) || s.weather.UpdatedTick != s.Tick/429*429 {
				t.Fatalf("cadence diverged at %d", s.Tick)
			}
		}
	}
	if s.WaterBudget().SoilEvaporationML == 0 {
		t.Fatal("soil exchange never ran")
	}
}

func TestKernelStepError(t *testing.T) {
	s := navFloor(t, 16)
	failure := errors.New("overflow")
	bad, later := probe("bad", SystemSpec{}), probe("later", SystemSpec{})
	bad.emit = func(_ *State, out *StepOutput) { out.Err = failure }
	k, err := NewKernel(s, []System{bad, later})
	if err != nil {
		t.Fatal(err)
	}
	out, err := k.Step(s.Clone())
	if !errors.Is(err, failure) || out.Err != failure || !strings.Contains(err.Error(), `tick 1: system "bad"`) || len(later.steps) > 0 {
		t.Fatal(out, err, later.steps)
	}
}
