package runtime_test

import (
	"math"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

type positionProbe struct {
	samples []float64
}

func (*positionProbe) Name() string { return "position probe" }

func (p *positionProbe) Step(s *world.State, _ *world.StepOutput) {
	p.samples = append(p.samples, s.Entity("ent_000001").Transform.Position.X)
}

func TestRuntimeRegistersMovementOnce(t *testing.T) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	const startX = 0.5
	// The first segment points from spawn to the adjacent block centre.
	afterOneStep := startX + 0.12*0.75/math.Hypot(0.75, 0.25)
	probe := &positionProbe{}
	for _, tc := range []struct {
		name    string
		systems []world.System
		samples []float64
	}{
		{"default", nil, nil},
		{"empty", []world.System{}, nil},
		{"custom only", []world.System{probe}, []float64{startX}},
		{"explicit value", []world.System{probe, world.MovementSystem{}, probe}, []float64{startX, afterOneStep}},
		{"explicit pointer", []world.System{&world.MovementSystem{}, probe}, []float64{afterOneStep}},
		{"repeated registrations", []world.System{probe, &world.MovementSystem{}, probe, world.MovementSystem{}, probe}, []float64{startX, afterOneStep, afterOneStep}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe.samples = nil
			systems := tc.systems
			sentinel := &positionProbe{}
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
				t.Errorf("x after one movement step = %g, want %g", got, afterOneStep)
			}
			if !slices.EqualFunc(probe.samples, tc.samples, close) || len(sentinel.samples) != 0 {
				t.Errorf("custom systems observed %v, want %v; caller's replacement ran %d times", probe.samples, tc.samples, len(sentinel.samples))
			}
		})
	}
}
