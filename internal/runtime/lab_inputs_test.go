package runtime

import (
	"encoding/json/v2"
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

func TestW3LabInputs(t *testing.T) {
	data := StormWorld(t) // 700 ms clock, water every 5 ticks, weather every 429
	cfg := stagedConfig()
	const until contracts.Tick = 440
	commands := stagedCommands()
	site := contracts.BlockPos{X: 6, Y: 2, Z: 4}
	commands[0].Action.DigParams.Cell = site
	commands[1].Action.BuildBlockParams.Cell = site
	script := []contracts.LabCommand{{SubmitTick: 1, Command: commands[0]}, {SubmitTick: 10, Command: commands[1]}}
	for i := range script {
		script[i].Command.ObservedTick = script[i].SubmitTick
		script[i].Command.ExpiresAtTick = until
	}
	production := func(script []contracts.LabCommand) (string, []contracts.WorldEvent) {
		log := NewMemoryEventLog()
		r, err := New(cfg, data, ProductionSystems(), log)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		for tick := contracts.Tick(1); tick <= until; tick++ {
			if err := r.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
			for _, c := range script {
				if c.SubmitTick == tick {
					out, err := r.SubmitAction(t.Context(), c.Command)
					if err != nil || out.Status != contracts.ActionStatusAccepted {
						t.Fatal(err, out)
					}
				}
			}
		}
		for _, c := range script {
			if outcome, ok := r.state.Commands.Outcome(c.Command.CommandID); !ok || outcome.Status != contracts.ActionStatusCompleted {
				t.Fatal(outcome)
			}
		}
		hash, err := r.StateHash()
		if err != nil {
			t.Fatal(err)
		}
		return hash, committed(t, log)[1:] // independent cold epochs
	}
	type result struct {
		hash       string
		events     []contracts.WorldEvent
		weather    contracts.Environment
		rain       int64
		checkpoint *LabCheckpoint
	}
	lab := func(inputs LabInputs, period contracts.Tick) result {
		var got result
		got.checkpoint = &LabCheckpoint{}
		inputs.Checkpoints = map[contracts.Tick]*LabCheckpoint{6: got.checkpoint}
		_, err := RunLabWithInputs(data, until, cfg.Now, inputs, func(s *world.State, ev []contracts.WorldEvent) error {
			if s.Tick == 0 {
				if len(ev) != 1 || ev[0].Payload.WorldStartedEvent == nil {
					t.Fatalf("cold events %v", ev)
				}
			} else {
				got.events = append(got.events, ev...)
			}
			if s.Tick%period == 0 {
				if err := s.CheckFieldBalances(); err != nil {
					return err
				}
				_ = s.Entities()
			}
			var err error
			if s.Tick == until {
				got.weather, _ = s.EnvironmentForRegion(contracts.WeatherRegionNorthwest)
				got.rain = s.WaterBudget().AdmittedRainML
				got.hash, err = s.Hash()
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	productionHash, _ := production(nil)
	noInput := lab(LabInputs{}, 1)
	if noInput.hash != productionHash {
		t.Fatal("empty inputs diverged from production")
	}
	control := lab(LabInputs{}, 37)
	cut := lab(LabInputs{Commands: script}, 37)
	if cut.hash == control.hash {
		t.Fatal("legal dig and build had no effect")
	}
	hash, events := production(script)
	if cut.hash != hash || !reflect.DeepEqual(cut.events, events) {
		t.Fatal("step, command or stamp order diverged from production")
	}
	// Six forced ticks straddle a water step. One whole mm falls on the
	// 8 x 8 northwest columns. Two adjacent intervals do not overlap.
	rain := []contracts.LabRainInterval{
		{StartTick: 5, EndTick: 7, Region: "northwest", MmPerHour: 1000},
		{StartTick: 1, EndTick: 5, Region: "northwest", MmPerHour: 1000},
		{StartTick: 0, EndTick: until, Region: "northeast"},
	}
	inputs := LabInputs{Commands: script, Rain: rain}
	wet := lab(inputs, 1)
	if wet.rain != 16000 || !reflect.DeepEqual(wet.weather, noInput.weather) {
		t.Fatalf("rain %d mL or weather changed: %+v", wet.rain, wet.weather)
	}
	again := lab(inputs, 37)
	if wet.hash != again.hash || !reflect.DeepEqual(wet.events, again.events) {
		t.Fatal("sample period changed the experiment")
	}
	inputs.Resume = wet.checkpoint
	tail := lab(inputs, 3)
	start := slices.IndexFunc(wet.events, func(e contracts.WorldEvent) bool { return e.Tick > 6 })
	if start < 0 || tail.hash != wet.hash || !reflect.DeepEqual(tail.events, wet.events[start:]) {
		t.Fatal("resume diverged after partial rain and pending dig")
	}
	sameTick := script[1]
	sameTick.SubmitTick = script[0].SubmitTick
	changed := slices.Clone(rain)
	changed[0].EndTick++
	invalid := []LabInputs{
		{Commands: script, Rain: changed, Resume: wet.checkpoint},
		{Commands: []contracts.LabCommand{script[0], sameTick}},
		{Commands: script, Resume: wet.checkpoint},
		{Rain: rain, Resume: wet.checkpoint},
		{Commands: []contracts.LabCommand{{Command: script[0].Command}}},
		{Commands: []contracts.LabCommand{script[1], script[0]}},
		{Commands: []contracts.LabCommand{script[0], script[0]}},
		{Commands: []contracts.LabCommand{{SubmitTick: 1}}},
		{Rain: []contracts.LabRainInterval{rain[0], rain[0]}},
		{Rain: []contracts.LabRainInterval{{Region: "northwest", EndTick: 1, MmPerHour: 1001}}},
		{Rain: []contracts.LabRainInterval{{Region: "northwest"}}},
		{Rain: []contracts.LabRainInterval{{Region: "elsewhere", EndTick: 1}}},
	}
	for i, bad := range invalid {
		_, err := RunLabWithInputs(data, until, cfg.Now, bad, func(*world.State, []contracts.WorldEvent) error { t.Fatalf("input %d was visited", i); return nil })
		if err == nil {
			t.Fatalf("input %d accepted", i)
		}
	}
}

// Compare the fractional carry against a per-tick integral. The ordinary
// weather changes at 858, inside the [855,860) water step.
func TestW3LabInputsBoundaries(t *testing.T) {
	data := StormWorld(t)
	dig := stagedCommands()[0]
	dig.Action.DigParams.Cell = contracts.BlockPos{X: 6, Y: 2, Z: 4}
	dig.ExpiresAtTick = 30
	inputs := LabInputs{
		Commands: []contracts.LabCommand{{SubmitTick: 1, Command: dig}},
		Rain: []contracts.LabRainInterval{
			{StartTick: 856, EndTick: 859, Region: "northwest", MmPerHour: 11},
			{StartTick: 859, EndTick: 861, Region: "northwest"},
		},
	}
	var total int64
	original := LabInputs{Commands: slices.Clone(inputs.Commands), Rain: slices.Clone(inputs.Rain)}
	original.Commands[0].Command.Action.DigParams = new(*dig.Action.DigParams)
	checkpoint := &LabCheckpoint{}
	inputs.Checkpoints = make(map[contracts.Tick]*LabCheckpoint)
	_, err := RunLabWithInputs(data, 865, stagedConfig().Now, inputs, func(s *world.State, _ []contracts.WorldEvent) error {
		if s.Tick == 0 {
			// A caller modifying either source after the run started
			// must not change the command target or the collected rain.
			dig.Action.DigParams.Cell = contracts.BlockPos{}
			inputs.Rain[0].MmPerHour = 0
			inputs.Checkpoints[857] = checkpoint
		}

		if s.Tick == 865 {
			if out, _ := s.Commands.Outcome(dig.CommandID); out.Status != contracts.ActionStatusCompleted {
				t.Fatal(out)
			}
			raw, err := s.MarshalCheckpoint()
			if err != nil {
				return err
			}
			var saved struct {
				Weather struct {
					Regions []struct {
						RainRemainder int64 `json:"rainRemainder"`
					} `json:"regions"`
				} `json:"weather"`
			}
			if err := json.Unmarshal(raw, &saved); err != nil {
				return err
			}
			if got := saved.Weather.Regions[0].RainRemainder; got != total%3600000 {
				t.Fatalf("northwest carry %d want %d", got, total%3600000)
			}
			return nil
		}
		env, _ := s.EnvironmentForRegion("northwest")
		for _, v := range env.Variables {
			if v.Variable != contracts.EnvironmentVariablePrecipitationRate {
				continue
			}
			rate := int64(v.Value)
			switch {
			case s.Tick >= 856 && s.Tick < 859:
				rate = 11
			case s.Tick >= 859 && s.Tick < 861:
				rate = 0
			case s.Tick == 861 && rate == 0:
				t.Fatal("fixture needs nonzero natural rain after the override")
			}
			total += rate * 700
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	original.Resume = checkpoint
	if _, err := RunLabWithInputs(data, 865, stagedConfig().Now, original, func(*world.State, []contracts.WorldEvent) error { return nil }); err != nil {
		t.Fatalf("checkpoint did not pin the inputs used by the kernel: %v", err)
	}
}
