package runtime_test

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// positionProbe samples the creature's x into a sequence the probes of one
// case share. It reads the entities and writes nothing, so it may run before
// actions; one listed after actions declares after ["actions"] (D6).
type positionProbe struct {
	name    string
	after   []string
	samples *[]float64
}

func (p *positionProbe) Name() string           { return p.name }
func (*positionProbe) Cadence(*world.State) int { return 1 }
func (*positionProbe) Dirty(*world.State) []int { return nil }
func (p *positionProbe) Spec() world.SystemSpec {
	return world.SystemSpec{Version: 1, After: p.after, Reads: []world.Facet{world.FacetEntities}}
}

func (p *positionProbe) Step(s *world.State, _ *world.StepOutput) {
	*p.samples = append(*p.samples, s.Entity("ent_000001").Transform.Position.X)
}

func TestRuntimeRegistersActionsOnce(t *testing.T) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	const startX = 0.5
	// The first segment points from spawn to the adjacent block centre.
	afterOneStep := startX + 0.12*0.75/math.Hypot(0.75, 0.25)
	var samples []float64
	probe := func(name string, after ...string) *positionProbe {
		return &positionProbe{name: name, after: after, samples: &samples}
	}
	before, after, last := probe("probe before"), probe("probe after", "actions"), probe("probe last", "actions")
	for _, tc := range []struct {
		name    string
		systems []world.System
		samples []float64
	}{
		{"default", nil, nil},
		{"empty", []world.System{}, nil},
		{"custom only", []world.System{before}, []float64{startX}},
		{"explicit value", []world.System{before, world.ActionSystem{}, after}, []float64{startX, afterOneStep}},
		{"explicit pointer", []world.System{&world.ActionSystem{}, after}, []float64{afterOneStep}},
		{"repeated registrations", []world.System{before, &world.ActionSystem{}, after, world.ActionSystem{}, last}, []float64{startX, afterOneStep, afterOneStep}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			samples = nil
			systems := tc.systems
			var replaced []float64
			sentinel := &positionProbe{name: "replacement", samples: &replaced}
			if systems != nil {
				// The caller owns the extra slot as well as the registered elements.
				backing := append(slices.Clone(systems), sentinel)
				systems = backing[:len(systems)]
			}
			r, err := runtime.New(runtime.Config{}, data, systems, runtime.NewMemoryEventLog())
			if err != nil {
				t.Fatal(err)
			}
			if systems != nil {
				if !slices.Equal(systems, tc.systems) || systems[:len(systems)+1][len(systems)] != sentinel {
					t.Fatal("constructor modified the caller's systems")
				}
				for i := range systems {
					systems[i] = sentinel
				}
			}
			cmd := moveCommand("cmd_composition")
			if out := submit(t, r, cmd); out.Status != contracts.ActionStatusAccepted {
				t.Fatalf("admission: %+v", out)
			}
			if err := r.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
			close := func(a, b float64) bool { return math.Abs(a-b) < 1e-10 }
			if got := r.Snapshot().Entities[0].Transform.Position.X; !close(got, afterOneStep) {
				t.Errorf("x after one action step = %g, want %g", got, afterOneStep)
			}
			if !slices.EqualFunc(samples, tc.samples, close) || len(replaced) != 0 {
				t.Errorf("custom systems observed %v, want %v; caller's replacement ran %d times", samples, tc.samples, len(replaced))
			}
		})
	}
	// One probe registered twice is a duplicate name the kernel refuses.
	if _, err := runtime.New(runtime.Config{}, data, []world.System{before, world.ActionSystem{}, before}, runtime.NewMemoryEventLog()); err == nil ||
		!strings.Contains(err.Error(), `duplicate system "probe before"`) {
		t.Fatalf("a probe registered twice: %v", err)
	}
}

// draftingProbe drafts a blocks_changed its Spec does not declare.
type draftingProbe struct{}

func (draftingProbe) Name() string             { return "drafting probe" }
func (draftingProbe) Cadence(*world.State) int { return 1 }
func (draftingProbe) Dirty(*world.State) []int { return nil }
func (draftingProbe) Spec() world.SystemSpec   { return world.SystemSpec{Version: 1} }
func (draftingProbe) Step(_ *world.State, out *world.StepOutput) {
	out.Emit(world.EventDraft{SubjectIDs: []contracts.EntityID{}, Payload: contracts.WorldEventPayload{BlocksChangedEvent: &contracts.BlocksChangedEvent{}}})
}

// TestUndeclaredEmitFailsTheRuntimeTick: the kernel's step error fails the
// tick, naming it, and commits nothing (D6). The tick was staged on a clone,
// so the snapshot keeps the tick before it, and the runtime stops (D3).
func TestUndeclaredEmitFailsTheRuntimeTick(t *testing.T) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	log := runtime.NewMemoryEventLog()
	r, err := runtime.New(runtime.StagedConfig(), data, []world.System{draftingProbe{}}, log)
	if err != nil {
		t.Fatal(err)
	}
	before := r.Snapshot()
	err = r.Tick(t.Context())
	if err == nil {
		t.Fatal("an undeclared blocks_changed committed")
	}
	for _, w := range []string{"tick 1", `"drafting probe"`, `"blocks_changed"`} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q does not name %s", err, w)
		}
	}
	if c := log.Cursor(r.WorldID()); c != 0 {
		t.Fatalf("cursor %d after a failed tick", c)
	}
	if after := r.Snapshot(); after.Tick != 0 || !reflect.DeepEqual(after, before) {
		t.Fatalf("a failed step changed the snapshot: tick %d, %+v", after.Tick, after)
	}
	if err := r.Tick(t.Context()); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("tick after a failed step: %v", err)
	}
}

func TestW4Schedule(t *testing.T) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	got, err := runtime.RunLab(data, 0, runtime.StagedConfig().Now, func(*world.State, []contracts.WorldEvent) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	want := []world.ScheduleEntry{
		{Name: "weather", Version: 3, Cadence: 3000},
		{Name: "rain", Version: 3, Cadence: 5},
		{Name: "soil", Version: 6, Cadence: 3000},
		{Name: "liquids", Version: 10, Cadence: 5},
		{Name: "vegetation", Version: 5, Cadence: 3000},
		{Name: "resources", Version: 1, Cadence: 1},
		{Name: "workshop", Version: 1, Cadence: 1},
		{Name: "animals", Version: 1, Cadence: 1},
		{Name: "minds", Version: 1, Cadence: 1},
		{Name: "needs", Version: 1, Cadence: 600},
		{Name: "finds", Version: 1, Cadence: 600},
		{Name: "actions", Version: 16, Cadence: 1},
	}
	if !slices.Equal(got, want) || world.CheckpointVersion != 23 {
		t.Fatalf("production schedule %v, checkpoint %d, want %v, checkpoint 21", got, world.CheckpointVersion, want)
	}
}

// Tick six crosses 3,600 simulated ms on this 700 ms clock. Its stock
// change must precede the creature's first step and replay from tick five.
func TestW5ResourceOrder(t *testing.T) {
	data := runtime.StormWorld(t)
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	data.Manifest.ResourceSupplies = append(data.Manifest.ResourceSupplies, contracts.ResourceSupply{ItemType: "block.log", Renewable: true, DurationMillis: 1250})
	const id = "ent_000099"
	nodes := append(s.Entities(), contracts.Entity{
		ID: id, Kind: contracts.EntityKindResourceNode, AssetID: "flora.carrot",
		Transform:   contracts.Transform{Position: contracts.Vec3{X: 5.25, Y: 1.5, Z: 2.25}},
		Affordances: []contracts.ActionKind{contracts.ActionKindGather},
		Resource:    &contracts.ResourceNode{ResourceType: "block.log", RegenPerHour: 1000, MaxQuantity: 2},
	})
	data, err = runtime.NewLabWorld(data.Manifest, nodes, w, "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	cfg, log := runtime.StagedConfig(), runtime.NewMemoryEventLog()
	cfg.CheckpointEveryTicks = 5
	r := startStorm(t, data, cfg, log)
	advanceGrove(t, r, 5)
	cmd := moveCommand("cmd_order0001")
	cmd.ObservedTick = 5
	cmd.Action.MoveToParams.Position = &contracts.Vec3{X: 1.25, Y: 1.5, Z: 2.25}
	if got := submit(t, r, cmd); got.Status != contracts.ActionStatusAccepted {
		t.Fatal(got)
	}
	advanceGrove(t, r, 1)
	events := allEvents(t, log)
	at := slices.IndexFunc(events, func(e contracts.WorldEvent) bool { return e.Tick == 6 })
	if at < 0 || at+1 >= len(events) || events[at].Payload.ResourceChangedEvent == nil || events[at+1].Payload.ActionStatusChangedEvent == nil {
		t.Fatalf("missing renewal before action: %v", events)
	}
	stock := events[at].Payload.ResourceChangedEvent
	if stock.EntityID != id || stock.Delta != 1 || stock.QuantityAfter != 1 || runtime.StormState(r).Entity(id).Resource.Quantity != 1 {
		t.Fatal("incorrect stock change", stock)
	}
	restarted, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), log)
	if err != nil || runtime.StateHash(t, restarted) != runtime.StateHash(t, r) {
		t.Fatal("replay changed stock", err)
	}
	var lab []contracts.ResourceChangedEvent
	_, err = runtime.RunLab(data, 6, cfg.Now, func(s *world.State, events []contracts.WorldEvent) error {
		for _, e := range events {
			if change := e.Payload.ResourceChangedEvent; change != nil {
				if s.Tick != 6 || s.Entity(id).Resource.Quantity != 1 {
					t.Fatal("Lab stock out of step", s.Tick)
				}
				lab = append(lab, *change)
			}
		}
		return nil
	})
	if err != nil || !slices.Equal(lab, []contracts.ResourceChangedEvent{*stock}) {
		t.Fatal("Lab differs", lab, err)
	}
}
