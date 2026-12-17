package world

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world/ckpttest"
)

// The pool crosses both midlines. It has 4, 8, 4 and 8 surface columns
// in NW, NE, SW and SE. The sea and spring are enclosed in the NW.
func rainBasin(t *testing.T) *State {
	t.Helper()
	cells := map[Cell]uint16{}
	for x := 14; x < 20; x++ {
		for z := 14; z < 18; z++ {
			cells[Cell{x, 2, z}] = bt.Water
		}
	}
	for x := 1; x <= 4; x++ {
		cells[Cell{x, 2, 3}], cells[Cell{x, 2, 8}] = bt.Water, bt.Water
	}
	inflow := int64(40)
	s := liquidWorld(t, basinCells(cells), []contracts.WaterBody{
		pool("wb_pool", Cell{14, 2, 14}, nil, []int32{0, 0, 24}, 1200),
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: blockPos(1, 2, 3), LevelMm: 1375, Falls: []contracts.WaterFall{}},
		{ID: "wb_spring", Kind: contracts.WaterBodyKindSpring, Anchor: blockPos(1, 2, 8), LevelMm: 1375, InflowLitersPerTick: &inflow, Falls: []contracts.WaterFall{}},
	})
	return s
}

// Hold a measured rate constant between samples in the integration fixtures.
// The installed-island test below runs the unmodified weather law.
func holdRain(s *State, rates [4]int) {
	for i, rate := range rates {
		r := &s.weather.Regions[i]
		r.HumidityPermille, r.CloudPermille = 735+6*rate, 1000
	}
}

func TestRainHalfSecondBoundaryAndRestart(t *testing.T) {
	s := rainBasin(t)
	start := finiteLiters(s)
	holdRain(s, [4]int{6})
	systems := []System{RainSystem{}, LiquidSystem{}}
	step := scheduledSteps(t, s, systems...)
	for range 5995 { // 1,199 half-second water steps
		if out := step(); len(out.Events) != 0 {
			t.Fatalf("early flow at tick %d", s.Tick)
		}
	}
	if got := s.LiquidLedger("water").FieldIn; got != 0 {
		t.Fatalf("early credit %d", got)
	}
	h := hash(t, s)
	r := requireRestores(t, s, "half a second before the first mm")
	b := s.Clone()
	run, resume := scheduledSteps(t, b, systems...), scheduledSteps(t, r, systems...)
	flows := 0
	for range 10 {
		a, c := run(), resume()
		if !reflect.DeepEqual(a, c) || hash(t, b) != hash(t, r) {
			t.Fatalf("restored rain diverged at tick %d", b.Tick)
		}
		if b.Tick == 6000 {
			if b.LiquidLedger("water").FieldIn != 1 || litersOf(t, b, "wb_pool") != start+1 {
				t.Fatalf("one mm over four finite NW columns: %+v", b.LiquidLedger("water"))
			}
			if len(a.Events) != 1 || a.Events[0].Payload.BlocksChangedEvent.Cause != contracts.BlockChangeCauseFlow {
				t.Fatalf("missing flow at first pulse: %+v", a)
			}
		}
		flows += len(a.Events)
	}
	if flows != 1 || b.LiquidLedger("water").FieldIn != 1 || hash(t, s) != h {
		t.Fatal("extra pulse or clone changed its source", flows, b.LiquidLedger("water"))
	}
	requireBodiesExcept(t, b, "wb_pool")
	requireLedger(t, b, start)
}

func TestRainRegionalInputsAndCapacity(t *testing.T) {
	s := rainBasin(t)
	holdRain(s, [4]int{6, 12, 18, 24})
	start := finiteLiters(s)
	other := make([]LiquidInput, 64)
	for i := range other {
		// Dry ground in NW, beside the sea. These inputs must never add a body.
		other[i] = LiquidInput{ID: fmt.Sprintf("external_%02d", i), Material: "water", Area: ColumnArea{X0: 1, Z0: 1, X1: 3, Z1: 1}, MmPerStep: 4}
	}
	// All four names that weather once reserved are ordinary IDs.
	for i, id := range []string{"weather.northeast", "weather.northwest", "weather.southeast", "weather.southwest"} {
		other[60+i].ID = id
	}
	caller := slices.Clone(other)
	slices.Reverse(caller)
	if err := s.SetLiquidInputs(caller); err != nil {
		t.Fatal(err)
	}
	if caller[0] != other[63] {
		t.Fatal("sorted caller's slice in place")
	}
	caller[0].ID = "extra"
	if err := s.SetLiquidInputs(append(slices.Clone(other), caller[0])); err == nil {
		t.Fatal("accepted 65 external inputs")
	}
	fork := s.Clone()
	fork.liquids.inputs[0].ID = "changed"
	if !slices.Equal(s.LiquidInputs(), other) {
		t.Fatal("inputs changed through caller, refused replacement or clone")
	}
	step := scheduledSteps(t, s, RainSystem{}, LiquidSystem{})
	for range 6000 {
		step()
	}
	if got := s.LiquidLedger("water").FieldIn; got != 16 || finiteLiters(s) != start+got {
		t.Fatalf("1,2,3,4 mm over 4,8,4,8 finite columns credited %d L", got)
	}
	inputs := s.LiquidInputs()
	if !slices.Equal(other, inputs) || s.LiquidLedger("water").InputIn != 0 {
		t.Fatalf("unexpected inputs: %v, ledger %+v", inputs, s.LiquidLedger("water"))
	}
	requireRestores(t, s, "all 64 external inputs alongside regional rain")
	if err := s.SetLiquidInputs(inputs); err != nil {
		t.Fatal("read and replace", err)
	}
	if err := s.SetLiquidInputs(nil); err != nil || len(s.LiquidInputs()) != 0 {
		t.Fatal("clearing external inputs", err)
	}
	// The next water step credits one litre of external irrigation.
	irrigation := LiquidInput{ID: "irrigation", Material: "water", Area: ColumnArea{X0: 14, Z0: 14, X1: 14, Z1: 14}, MmPerStep: 4}
	if err := s.SetLiquidInputs([]LiquidInput{irrigation}); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		step()
	}
	if got := s.LiquidLedger("water").InputIn; got != 1 || !slices.Equal(s.LiquidInputs(), []LiquidInput{irrigation}) {
		t.Fatal(got, s.LiquidInputs())
	}
	requireBodiesExcept(t, s, "wb_pool")
	requireLedger(t, s, start)
}

// At tick 3000 a weather sample, a millimetre of rain, soil exchange and
// two external sources are due. Rain falls on water and land, skipping slurry.
func TestRainMixedLiquidInputsAtWeatherBoundary(t *testing.T) {
	s := slurryWorld(t)
	holdRain(s, [4]int{12})
	systems := []System{WeatherSystem{}, RainSystem{}, SoilSystem{}, LiquidSystem{}, ActionSystem{}}
	step := scheduledSteps(t, s, systems...)
	for s.Tick < 2999 {
		step()
	}
	inputs := []LiquidInput{
		{ID: "weather.northwest", Material: "test_slurry", Area: ColumnArea{X0: 4, Z0: 8, X1: 4, Z1: 8}, MmPerStep: 8},
		{ID: "well", Material: "water", Area: ColumnArea{X0: 8, Z0: 4, X1: 8, Z1: 4}, MmPerStep: 4},
	}
	if err := s.SetLiquidInputs(inputs); err != nil {
		t.Fatal(err)
	}
	r := requireRestores(t, s, "one tick before coincident rain")
	resume := scheduledSteps(t, r, systems...)
	for s.Tick < 3005 {
		out, replay := step(), resume()
		if !reflect.DeepEqual(out, replay) || hash(t, s) != hash(t, r) || s.WaterBudget() != r.WaterBudget() {
			t.Fatalf("restart diverged at tick %d", s.Tick)
		}
		if s.Tick == 3000 {
			flowOf(t, s, out)
			if s.weather.UpdatedTick != 3000 || s.weather.Regions[0].RainRemainder != 0 {
				t.Fatal("the old rate should complete one millimetre at the weather update")
			}
		}
	}
	water, other := s.LiquidLedger("water"), s.LiquidLedger("test_slurry")
	// The upper slurry pool and the open shaft to the lower pool
	// exclude 17 columns. FieldIn also includes runoff after soil runs.
	const rainML = (16*16 - 16 - 1) * 250
	if s.fields.RainMM != [4]int64{1} || s.WaterBudget().AdmittedRainML != rainML || water.InputIn != 2 ||
		other.FieldIn != 0 || other.FieldOut != 0 || other.InputIn != 2 || s.FiniteLiquidLiters("test_slurry") != 2202 ||
		!slices.Equal(s.LiquidInputs(), inputs) {
		t.Fatalf("rain %v, water %+v, slurry %+v, inputs %v, budget %+v", s.fields.RainMM, water, other, s.LiquidInputs(), s.WaterBudget())
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
}

func TestRainClearsWithinWaterStep(t *testing.T) {
	s := rainBasin(t)
	// A 7-tick water step straddles the weather update at 3000. Rain
	// falls for 3,000 ticks and stops for the remaining 3. Keep the
	// half millimetre through the dry spell, then resume at tick 6000.
	s.bundle.liquidSpecs[0].StepTicks = 7
	// Another fluid may be due sooner; this cannot change rain's cadence.
	s.bundle.liquidSpecs = append(s.bundle.liquidSpecs, liquidSpec{Slug: "oil", StepTicks: 3})
	if got := (RainSystem{}).Cadence(s); got != 7 {
		t.Fatalf("rain every %d ticks, want 7", got)
	}
	holdRain(s, [4]int{6})
	step := scheduledSteps(t, s, RainSystem{})
	for s.Tick < 9100 {
		if tick := s.Tick + 1; tick == 3000 || tick == 6000 {
			r := &s.weather.Regions[0]
			s.weather.UpdatedTick, r.PreviousRainMmPerHour = tick, r.rainMmPerHour()
			r.CloudPermille = 0
			if tick == 6000 {
				r.CloudPermille = 1000
			}
		}
		step()
		// The first eligible water step on or after 9,000 is 9,002.
		want := int64(0)
		if s.Tick >= 9002 {
			want = 1
		}
		if s.fields.RainMM[0] != want || len(s.LiquidInputs()) != 0 {
			t.Fatalf("tick %d: rain %v, inputs %v", s.Tick, s.fields.RainMM, s.LiquidInputs())
		}
		if s.Tick == 3003 || s.Tick == 6006 {
			wantNumerator := int64(1_800_000)
			if s.Tick == 6006 {
				wantNumerator += 6 * 6 * 100
			}
			if got := s.weather.Regions[0].RainRemainder; got != wantNumerator {
				t.Fatalf("tick %d: remainder %d want %d", s.Tick, got, wantNumerator)
			}
		}
	}
}

func TestRainCoincidentWeatherAndWaterBoundary(t *testing.T) {
	s := rainBasin(t)
	holdRain(s, [4]int{6})
	step := scheduledSteps(t, s, RainSystem{})
	for s.Tick < 3005 {
		if tick := s.Tick + 1; tick == 3000 {
			r := &s.weather.Regions[0]
			s.weather.UpdatedTick, r.PreviousRainMmPerHour = tick, r.rainMmPerHour()
			r.CloudPermille = 0
		}
		step()
	}
	if got := s.weather.Regions[0].RainRemainder; got != 1_800_000 {
		t.Fatalf("at the coincident update, the elapsed half-second still received 6 mm/hour: %d", got)
	}
}

func TestRainRejectsInvalidRemainder(t *testing.T) {
	s := rainBasin(t)
	cp, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []any{"missing", nil, -1, 3600000} {
		var doc map[string]any
		if err := json.Unmarshal(ckpttest.Read(t, cp)["weather"], &doc); err != nil {
			t.Fatal(err)
		}
		region := checkpointRegion(doc)
		if bad == "missing" {
			delete(region, "rainRemainder")
		} else {
			region["rainRemainder"] = bad
		}
		b := patchCheckpoint(t, cp, "weather", doc)
		if _, err := RestoreCheckpoint(b, s.bundle); err == nil {
			t.Fatal("accepted remainder", bad)
		}
	}
	h := hash(t, s)
	s.weather.Regions[0].RainRemainder++
	if hash(t, s) == h {
		t.Fatal("rain remainder absent from hash")
	}
}

// The rate drops to zero exactly when the old rate completes its first
// millimetre. Sleep through a long dry gap and resume without a second
// credit for the old interval. Each pulse covers 64 land columns.
func TestW3RainBoundaryAndRestart(t *testing.T) {
	m, cat := fieldTestInputs(t)
	build := func() *State {
		s := liquidTestState(t, m, cat, fieldTestFill, nil)
		holdRain(s, [4]int{6})
		step := scheduledSteps(t, s, RainSystem{})
		for range 5995 {
			step()
		}
		return s
	}
	s := build()
	if s.WaterBudget().AdmittedRainML != 0 || s.weather.Regions[0].RainRemainder != 3_597_000 {
		t.Fatalf("wrong credit at step 1199: %+v", s.WaterBudget())
	}
	h := mustHash(t, s)
	var want string
	for _, next := range []*State{build(), s.Clone(), requireRestores(t, s, "W3 rain remainder")} {
		step := scheduledSteps(t, next, RainSystem{})
		for next.Tick < 5999 {
			step()
		}
		sample := *next.weather
		sample.UpdatedTick = next.Tick + 1
		sample.Regions[0].PreviousRainMmPerHour = 6
		next.weather = &sample
		holdRain(next, [4]int{})
		step()
		if got := next.WaterBudget(); got.AdmittedRainML != 16_000 || got.FilmML != 16_000 || got.ResidualML != 0 || len(next.LiquidInputs()) > 0 {
			t.Fatalf("step 1200: %+v", got)
		}
		next = requireRestores(t, next, "first pulse before exchange")
		step = scheduledSteps(t, next, RainSystem{})
		for range 500_000 {
			step()
		}
		if got := next.WaterBudget(); got.AdmittedRainML != 16_000 || got.FilmML != 16_000 {
			t.Fatalf("dry spell: %+v", got)
		}
		holdRain(next, [4]int{6})
		for range 6000 {
			step()
		}
		if got := next.WaterBudget(); got.AdmittedRainML != 32_000 || got.ResidualML != 0 {
			t.Fatalf("resumed: %+v", got)
		}
		if got := mustHash(t, next); want != "" && got != want {
			t.Fatal("restored or repeated rain diverged")
		} else {
			want = got
		}
	}
	if mustHash(t, s) != h {
		t.Fatal("clone changed original")
	}
}

func TestW3RainInstalledStorm(t *testing.T) {
	s := islandState(t)
	if s.fields == nil {
		t.Fatal("soil disabled")
	}
	k, err := NewKernel(s, []System{WeatherSystem{}, RainSystem{}, SoilSystem{}, LiquidSystem{}, ActionSystem{}})
	if err != nil {
		t.Fatal(err)
	}
	opening := litersOf(t, s, "wb_pond")
	for s.Tick < 54249 {
		if _, err := k.Step(s); err != nil {
			t.Fatal(err)
		}
		if s.Tick == 54000 {
			t.Logf("tick %d: SE remainder %d/3600000 mm, pond %d L (opening %d L)", s.Tick, s.weather.Regions[3].RainRemainder, litersOf(t, s, "wb_pond"), opening)
		}
		if s.Tick == 6000 && s.weather.Regions[0].rainMmPerHour() != 3 || s.Tick == 42000 && s.weather.Regions[3].rainMmPerHour() != 7 {
			t.Fatalf("regional weather vector changed at %d", s.Tick)
		}
	}
	if s.fields.RainMM[3] != 0 {
		t.Fatal("early southeast credit")
	}
	// Isolate the gross credit before settlement. Net volume also reflects
	// infiltration, evaporation and other exchanges since the opening.
	pulse := s.Clone()
	pulse.Tick++
	RainSystem{}.Step(pulse, &StepOutput{})
	i := slices.IndexFunc(pulse.fields.PoolRain, func(c poolCredit) bool { return c.Body == "wb_pond" })
	if i < 0 || pulse.fields.PoolRain[i].ML != 144*250 {
		t.Fatalf("one mm over the pond's 144 exposed columns in the southeast: %+v", pulse.fields.PoolRain)
	}
	before := s.WaterBudget()
	if _, err := k.Step(s); err != nil {
		t.Fatal(err)
	}
	after := s.WaterBudget()
	gross := after.AdmittedRainML - before.AdmittedRainML + after.ExcludedRainML - before.ExcludedRainML
	if gross != 256*256*250 || s.fields.RainMM[3] != 1 || after.AdmittedRainML <= before.AdmittedRainML || after.OtherInputsML != 0 {
		t.Fatalf("SE gross %d mL, totals %+v", gross, after)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	t.Logf("tick %d: pond gross rain 36000 mL, net since opening %+d L, regional admitted %d mL, excluded %d mL", s.Tick,
		litersOf(t, s, "wb_pond")-opening, after.AdmittedRainML-before.AdmittedRainML, after.ExcludedRainML-before.ExcludedRainML)
}
