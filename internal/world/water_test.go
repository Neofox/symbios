package world

import (
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// The island's water under the liquid system (plan 5, Task 5): G1 at rest,
// the spill law down the spring chain, the flow event, rain (R1, R2) and the
// conservation ledger (W4).

// pondWest is the pond's west half, columns x 270–275: it holds pondWestK of
// the pond's 72 top columns and no other body's. Both were found once from
// the index (topColumns) and are pinned here.
var pondWest = ColumnArea{X0: 270, Z0: 266, X1: 275, Z1: 275}

const pondWestK = 36

// lakeBox is wb_lake's bounding box (survey §2). Its top columns, found once
// from the index: wb_lake 3,332 (exactly its y27 cells), wb_river_13 4 and
// wb_river_03 8; no other body has one.
var lakeBox = ColumnArea{X0: 274, Z0: 124, X1: 419, Z1: 207}

// The chain's falls: the spring sends 200 L per step (5 ticks × 40 L).
const springPerStep = 200

// stepToWater steps the tick loop up to and including the next tick on the
// water cadence (tick % 5 == 0) and returns that tick's drafts. The ticks in
// between must draft nothing.
func stepToWater(t testing.TB, s *State) StepOutput {
	t.Helper()
	for {
		out := stepLiquids(s)
		if s.Tick%5 == 0 {
			return out
		}
		if len(out.Events) > 0 {
			t.Fatalf("tick %d, off the water cadence, drafted %s", s.Tick, eventsJSON(t, out.Events))
		}
	}
}

// bodyOf is the body list's entry for id.
func bodyOf(t testing.TB, s *State, id contracts.WaterBodyID) contracts.WaterBody {
	t.Helper()
	for _, b := range s.volume.Water() {
		if b.ID == id {
			return b
		}
	}
	t.Fatalf("no body %s", id)
	return contracts.WaterBody{}
}

func litersOf(t testing.TB, s *State, id contracts.WaterBodyID) int64 {
	t.Helper()
	return *bodyOf(t, s, id).VolumeLiters
}

// addLiters is the test helper of the spill tests: it adds liters to pool id
// and sets its level from LevelOf, through setWater.
func addLiters(t testing.TB, s *State, id contracts.WaterBodyID, liters int64) {
	t.Helper()
	x := s.liquids.index
	bodies := s.volume.Water()
	for i := range bodies {
		if bodies[i].ID != id {
			continue
		}
		slot, _ := x.slotOf(id)
		v := *bodies[i].VolumeLiters + liters
		bodies[i].VolumeLiters = &v
		bodies[i].LevelMm = blocks.LevelOf(x.baseMm, x.layers(slot), v)
		s.setWater(bodies)
		return
	}
	t.Fatalf("no body %s", id)
}

// finiteLiters is the litres of every pool, the bodies the ledger balances.
func finiteLiters(s *State) int64 {
	n := int64(0)
	for _, b := range s.volume.Water() {
		if b.Kind == contracts.WaterBodyKindPool {
			n += *b.VolumeLiters
		}
	}
	return n
}

// requireLedger checks W4's identity with R1's inputs: the pools hold their
// litres at tick zero plus what the spring sent and the inputs added, less
// what the sea took, plus what the sea released and net field transfers.
func requireLedger(t testing.TB, s *State, start int64) {
	t.Helper()
	l := s.LiquidLedger("water")
	if got, want := finiteLiters(s), start+l.SpringOut-l.SeaIn+l.SeaOut+l.InputIn+l.FieldIn-l.FieldOut; got != want {
		t.Fatalf("tick %d: the pools hold %d L, the ledger %+v gives %d", s.Tick, got, l, want)
	}
}

// requireBodiesExcept checks every body but the named ones equals the
// export's.
func requireBodiesExcept(t testing.TB, s *State, skip ...contracts.WaterBodyID) {
	t.Helper()
	for _, b := range s.bundle.start.Water() {
		if slices.Contains(skip, b.ID) {
			continue
		}
		if got := bodyOf(t, s, b.ID); !reflect.DeepEqual(got, b) {
			t.Fatalf("tick %d: %s is %+v, exported %+v", s.Tick, b.ID, got, b)
		}
	}
}

func noBlocksChanged(t testing.TB, out StepOutput) {
	t.Helper()
	for _, d := range out.Events {
		if d.Payload.BlocksChangedEvent != nil {
			t.Fatalf("drafted %s", eventsJSON(t, []EventDraft{d}))
		}
	}
}

// TestIslandIsAtRestFor600Ticks is G1's running half (R2): with no input,
// 600 ticks of [LiquidSystem, ActionSystem] draft nothing, leave every body,
// the world fingerprint and the dirty set as they were, never write the body
// list, and step the water only on the 120 ticks divisible by 5, each moving
// the spring's 200 L down the chain to the sea.
func TestIslandIsAtRestFor600Ticks(t *testing.T) {
	s := islandState(t)
	bodies, fp, start := s.volume.Water(), s.BlocksFingerprint(), finiteLiters(s)
	for tick := 1; tick <= 600; tick++ {
		if out := stepLiquids(s); len(out.Events) > 0 {
			t.Fatalf("tick %d drafted %s", tick, eventsJSON(t, out.Events))
		}
		if want := int64(springPerStep * (tick / 5)); s.LiquidLedger("water") != (liquidLedger{SpringOut: want, SeaIn: want}) {
			t.Fatalf("tick %d: ledger %+v, want %d through", tick, s.LiquidLedger("water"), want)
		}
		requireLedger(t, s, start)
	}
	if !reflect.DeepEqual(s.volume.Water(), bodies) || s.BlocksFingerprint() != fp {
		t.Fatal("the island moved at rest")
	}
	if d := (LiquidSystem{}).Dirty(s); len(d) != 0 {
		t.Fatalf("dirty chunks %v at rest", d)
	}
	if s.waterWrites != 0 {
		t.Fatalf("the body list was written %d times at rest", s.waterWrites)
	}
	if l := s.LiquidLedger("water"); l != (liquidLedger{SpringOut: 24000, SeaIn: 24000}) {
		t.Fatalf("ledger %+v", l)
	}
	requireIndexMatchesABuild(t, s, "600 ticks")
}

// TestSpillReturnsAPoolToItsSpillLevel: litres above the lake's spill level
// (5875 mm, its y27 lips) leave within the step through its falls, at most
// 625 L per lip and 9 lips, and every river passes them on in the same step,
// so the rivers never change and the sea takes them all.
func TestSpillReturnsAPoolToItsSpillLevel(t *testing.T) {
	t.Run("1000", func(t *testing.T) {
		s := islandState(t)
		start := finiteLiters(s)
		addLiters(t, s, "wb_lake", 1000)
		start += 1000 // the helper's litres are not the ledger's
		if l := bodyOf(t, s, "wb_lake"); *l.VolumeLiters != 751375 || l.LevelMm != 5876 {
			t.Fatalf("lake %+v", l)
		}
		stepToWater(t, s)
		// The step moved 1,000 L and the spring's 200 L, 1,200 L, from the lake
		// to wb_river_03, and on to the sea.
		if l := bodyOf(t, s, "wb_lake"); *l.VolumeLiters != 750375 || l.LevelMm != 5875 {
			t.Fatalf("lake %+v after the step", l)
		}
		if l := s.LiquidLedger("water"); l.SeaIn != 1200 || l.SpringOut != 200 {
			t.Fatalf("ledger %+v", l)
		}
		requireBodiesExcept(t, s)
		requireLedger(t, s, start)
		requireIndexMatchesABuild(t, s, "the spill")
		for step := 2; step <= 10; step++ {
			noBlocksChanged(t, stepToWater(t, s))
			if l := s.LiquidLedger("water"); l.SeaIn != 1200+springPerStep*int64(step-1) {
				t.Fatalf("step %d: ledger %+v", step, l)
			}
			requireBodiesExcept(t, s)
			requireLedger(t, s, start)
		}
	})
	t.Run("10000", func(t *testing.T) {
		s := islandState(t)
		start := finiteLiters(s) + 10000
		addLiters(t, s, "wb_lake", 10000)
		x := s.liquids.index
		lake, _ := x.slotOf("wb_lake")
		// The first step moves exactly 625 × 9 = 5,625 L out of the lake: the
		// lip cap, not the 10,200 L above the spill level.
		stepToWater(t, s)
		want := int64(750375 + 10000 + springPerStep - 625*9)
		if l := bodyOf(t, s, "wb_lake"); *l.VolumeLiters != want || l.LevelMm != blocks.LevelOf(x.baseMm, x.layers(lake), want) {
			t.Fatalf("lake %+v after step 1, want %d L", l, want)
		}
		if l := s.LiquidLedger("water"); l.SeaIn != 5625 {
			t.Fatalf("step 1: ledger %+v", l)
		}
		requireBodiesExcept(t, s, "wb_lake")
		requireLedger(t, s, start)
		requireIndexMatchesABuild(t, s, "step 1")
		// The second step takes the lake back to its spill level, and the
		// island is at rest from the third.
		stepToWater(t, s)
		if l := bodyOf(t, s, "wb_lake"); *l.VolumeLiters != 750375 || l.LevelMm != 5875 {
			t.Fatalf("lake %+v after step 2", l)
		}
		if l := s.LiquidLedger("water"); l.SeaIn != 10400 {
			t.Fatalf("step 2: ledger %+v", l)
		}
		requireBodiesExcept(t, s) // every river, and the lake, as exported (T5 M5)
		requireLedger(t, s, start)
		requireIndexMatchesABuild(t, s, "step 2")
		for step := 3; step <= 10; step++ {
			noBlocksChanged(t, stepToWater(t, s))
			requireBodiesExcept(t, s)
			requireLedger(t, s, start)
		}
	})
}

// TestSpillOrderIsUpstreamFirst: the spill pass runs by descending level, so
// the spring's first 200 L cross river_13, the lake, river_03 and river_02
// and reach the sea in the step it leaves.
func TestSpillOrderIsUpstreamFirst(t *testing.T) {
	s := islandState(t)
	noBlocksChanged(t, stepToWater(t, s))
	if l := s.LiquidLedger("water"); l != (liquidLedger{SpringOut: 200, SeaIn: 200}) {
		t.Fatalf("ledger %+v after the first step", l)
	}
	requireBodiesExcept(t, s)
}

// TestSpillSharesTheLakeLips pins I6's share on the lake: its 9 counted lips
// each count once, toward the first fall (ascending at index) whose at
// touches it, so (418,27,204), beside both (418,27,203) and (417,27,204),
// counts toward (418,27,203), and (417,27,204) has none. Each fall takes
// ⌊M · lips / 9⌋ and the first fall the remainder.
func TestSpillSharesTheLakeLips(t *testing.T) {
	s := islandState(t)
	lake, _ := s.liquids.index.slotOf("wb_lake")
	p := s.planSpill(lake)
	if !slices.Equal(p.falls, bodyOf(t, s, "wb_lake").Falls) {
		t.Fatalf("falls %v", p.falls)
	}
	if p.lipCells != 9 || !slices.Equal(p.lips, []int64{1, 1, 2, 0, 1, 1, 1, 2}) {
		t.Fatalf("%d lips, per fall %v", p.lipCells, p.lips)
	}
	if got := p.shares(1200); !slices.Equal(got, []int64{136, 133, 266, 0, 133, 133, 133, 266}) {
		t.Fatalf("shares of 1,200 L: %v", got)
	}
	if got := p.shares(5625); !slices.Equal(got, []int64{625, 625, 1250, 0, 625, 625, 625, 1250}) {
		t.Fatalf("shares of 5,625 L: %v", got)
	}
}

// TestFlowEventShape is W11's emitter: the step after the lake gained
// 1,000 L drafts one blocks_changed, cause flow, with no actor, no
// correlation and no subject, no cell or chunk, and the lake's full body as
// the only water change.
func TestFlowEventShape(t *testing.T) {
	s := islandState(t)
	addLiters(t, s, "wb_lake", 1000)
	out := stepToWater(t, s)
	if len(out.Events) != 1 {
		t.Fatalf("drafts %s", eventsJSON(t, out.Events))
	}
	d := out.Events[0]
	e := d.Payload.BlocksChangedEvent
	if e == nil || d.ActorID != nil || d.CorrelationID != nil || d.SubjectIDs == nil || len(d.SubjectIDs) != 0 {
		t.Fatalf("draft %s", eventsJSON(t, out.Events))
	}
	var lake contracts.WaterBody
	for _, b := range s.bundle.start.Water() {
		if b.ID == "wb_lake" {
			lake = b
		}
	}
	want := contracts.BlocksChangedEvent{Cause: contracts.BlockChangeCauseFlow, Changes: []contracts.BlockCellChange{},
		Chunks: []contracts.BlockChunkStamp{}, Scenery: []contracts.SceneryChange{},
		Water: contracts.WaterChange{Bodies: []contracts.WaterBody{lake}, Removed: []contracts.WaterBodyID{}}}
	if !reflect.DeepEqual(*e, want) {
		t.Fatalf("event %s, want the lake back at 5875 mm", eventsJSON(t, out.Events))
	}
	wireDraft(t, s, d)
}

// TestRainRaisesThePond (R2): 8 mm a step over the pond's west half adds
// round_half_up(8 · 36 / 4) = 2 · 36 L a step to wb_pond, which has no lip,
// and to nothing else.
func TestRainRaisesThePond(t *testing.T) {
	s := islandState(t)
	start := finiteLiters(s)
	x := s.liquids.index
	pond, _ := x.slotOf("wb_pond")
	for _, b := range s.volume.Water() {
		slot, _ := x.slotOf(b.ID)
		if n := x.topColumns(slot, pondWest); (b.ID == "wb_pond") != (n > 0) || (b.ID == "wb_pond" && n != pondWestK) {
			t.Fatalf("%s has %d top columns in pondWest", b.ID, n)
		}
	}
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "rain_pond", Material: "water", Area: pondWest, MmPerStep: 8}}); err != nil {
		t.Fatal(err)
	}
	for step := int64(1); step <= 3; step++ {
		out := stepToWater(t, s)
		v := 6750 + 2*pondWestK*step
		p := bodyOf(t, s, "wb_pond")
		if *p.VolumeLiters != v || p.LevelMm != blocks.LevelOf(x.baseMm, x.layers(pond), v) {
			t.Fatalf("step %d: pond %+v, want %d L", step, p, v)
		}
		if e := out.Events[0].Payload.BlocksChangedEvent; len(out.Events) != 1 || len(e.Water.Bodies) != 1 || e.Water.Bodies[0].ID != "wb_pond" {
			t.Fatalf("step %d drafted %s", step, eventsJSON(t, out.Events))
		}
		if l := s.LiquidLedger("water"); l.InputIn != 2*pondWestK*step || l.SeaIn != springPerStep*step {
			t.Fatalf("step %d: ledger %+v", step, l)
		}
		requireBodiesExcept(t, s, "wb_pond")
		requireLedger(t, s, start)
		requireIndexMatchesABuild(t, s, "rain")
	}
	// 6,966 L over 72 cells at y16 is 387 mm, inside the layer.
	if p := bodyOf(t, s, "wb_pond"); *p.VolumeLiters != 6750+6*pondWestK || p.LevelMm != 387 {
		t.Fatalf("pond %+v after 3 steps", p)
	}
}

// TestRainOverTheLakeReachesTheSea (R2): 4 mm a step over the lake's box
// adds each finite body its top columns there in litres; the lake spills the
// rain with the spring's 200 L, and the chain carries it all to the sea in
// the step, so no level of the chain changes and nothing is drafted.
func TestRainOverTheLakeReachesTheSea(t *testing.T) {
	s := islandState(t)
	start := finiteLiters(s)
	x := s.liquids.index
	columns := map[contracts.WaterBodyID]int64{"wb_lake": 3332, "wb_river_13": 4, "wb_river_03": 8}
	for _, b := range s.volume.Water() {
		slot, _ := x.slotOf(b.ID)
		if n := x.topColumns(slot, lakeBox); n != columns[b.ID] {
			t.Fatalf("%s has %d top columns in the lake's box, pinned %d", b.ID, n, columns[b.ID])
		}
	}
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "rain_lake", Material: "water", Area: lakeBox, MmPerStep: 4}}); err != nil {
		t.Fatal(err)
	}
	const rain = 3332 + 4 + 8
	for step := int64(1); step <= 5; step++ {
		noBlocksChanged(t, stepToWater(t, s))
		if l := s.LiquidLedger("water"); l != (liquidLedger{SpringOut: springPerStep * step, SeaIn: (springPerStep + rain) * step, InputIn: rain * step}) {
			t.Fatalf("step %d: ledger %+v", step, l)
		}
		requireBodiesExcept(t, s)
		requireLedger(t, s, start)
	}
}

// TestRainSkipsTheSeaAndTheSpring (R1): an input over 256 sea columns and the
// spring's box adds nothing to the sea or the spring, whose levels are
// fixed; only wb_river_13's 28 columns in the spring's box count.
func TestRainSkipsTheSeaAndTheSpring(t *testing.T) {
	s := islandState(t)
	start := finiteLiters(s)
	x := s.liquids.index
	corner, springBox := ColumnArea{X0: 0, Z0: 0, X1: 15, Z1: 15}, ColumnArea{X0: 258, Z0: 110, X1: 269, Z1: 119}
	sea, _ := x.slotOf("wb_sea")
	spring, _ := x.slotOf("wb_river_16")
	river, _ := x.slotOf("wb_river_13")
	if x.topColumns(sea, corner) != 256 || x.topColumns(spring, springBox) != 84 || x.topColumns(river, springBox) != 28 {
		t.Fatal("the pinned columns moved")
	}
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "rain_sea", Material: "water", Area: corner, MmPerStep: 4},
		{ID: "rain_spring", Material: "water", Area: springBox, MmPerStep: 4}}); err != nil {
		t.Fatal(err)
	}
	for step := int64(1); step <= 3; step++ {
		noBlocksChanged(t, stepToWater(t, s))
		if l := s.LiquidLedger("water"); l != (liquidLedger{SpringOut: springPerStep * step, SeaIn: (springPerStep + 28) * step, InputIn: 28 * step}) {
			t.Fatalf("step %d: ledger %+v", step, l)
		}
		requireBodiesExcept(t, s)
		requireLedger(t, s, start)
	}
}

// TestWaterConservationLedger: W4's identity, with R1's inputIn, holds after
// every water step of the rest, spill and rain runs above.
func TestWaterConservationLedger(t *testing.T) {
	runs := []struct {
		name  string
		setup func(t *testing.T, s *State)
		steps int
	}{
		{"rest", func(*testing.T, *State) {}, 120},
		{"spill 1000", func(t *testing.T, s *State) { addLiters(t, s, "wb_lake", 1000) }, 12},
		{"spill 10000", func(t *testing.T, s *State) { addLiters(t, s, "wb_lake", 10000) }, 12},
		{"rain pond", func(t *testing.T, s *State) {
			if err := s.SetLiquidInputs([]LiquidInput{{ID: "rain_pond", Material: "water", Area: pondWest, MmPerStep: 8}}); err != nil {
				t.Fatal(err)
			}
		}, 3},
		{"rain lake", func(t *testing.T, s *State) {
			if err := s.SetLiquidInputs([]LiquidInput{{ID: "rain_lake", Material: "water", Area: lakeBox, MmPerStep: 4}}); err != nil {
				t.Fatal(err)
			}
		}, 12},
	}
	for _, run := range runs {
		t.Run(run.name, func(t *testing.T) {
			s := islandState(t)
			run.setup(t, s)
			start := finiteLiters(s)
			for range run.steps {
				stepToWater(t, s)
				requireLedger(t, s, start)
			}
			if l := s.LiquidLedger("water"); l.SpringOut != springPerStep*int64(run.steps) || l.SeaOut != 0 {
				t.Fatalf("ledger %+v", l)
			}
		})
	}
}

// TestSpillCheckpointWithACreatureOnALipContinues (M8, Task 3 review Minor
// 5): a creature standing in the lake's lip (420,27,202) makes the
// classifier wait there, so lips derived on restore would drop it and cap
// the next spill at 8 lips. Checkpoints taken before the spill, after its
// first step and while it rains restore the saved lips and continue tick for
// tick as the straight run does.
func TestSpillCheckpointWithACreatureOnALipContinues(t *testing.T) {
	s := islandState(t)
	lip := Cell{420, 27, 202}
	spec := s.volume.Spec()
	s.Entity("ent_000001").Transform.Position = contracts.Vec3{X: spec.Origin.X + (float64(lip.X)+0.5)*spec.BlockMeters,
		Y: spec.Origin.Y + float64(lip.Y)*spec.BlockMeters, Z: spec.Origin.Z + (float64(lip.Z)+0.5)*spec.BlockMeters}
	if f := s.classify(lip, waterSpec(t, s)); f.Kind != waitCreature {
		t.Fatalf("the creature does not hold the lip: %+v", f)
	}
	addLiters(t, s, "wb_lake", 10000)
	s.liquids.runs[0].ledger.InputIn += 10000 // include the opening injection in the saved balance
	if err := s.SetLiquidInputs([]LiquidInput{{ID: "rain_lake", Material: "water", Area: lakeBox, MmPerStep: 4}}); err != nil {
		t.Fatal(err)
	}
	lake, _ := s.liquids.index.slotOf("wb_lake")
	var restored []*State
	for tick := 0; tick <= 30; tick++ {
		if tick == 0 || tick == 5 || tick == 7 {
			raw, err := s.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			r, err := RestoreCheckpoint(raw, s.bundle)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.liquids.index.lips(lake); len(got) != 9 || !slices.Equal(got, s.liquids.index.lips(lake)) {
				t.Fatalf("tick %d: restored lake lips %v", tick, got)
			}
			if hash(t, r) != hash(t, s) {
				t.Fatalf("tick %d: the restored hash differs", tick)
			}
			restored = append(restored, r)
		}
		if tick == 30 {
			break
		}
		want := eventsJSON(t, stepLiquids(s).Events)
		for i, r := range restored {
			if got := eventsJSON(t, stepLiquids(r).Events); got != want || r.LiquidLedger("water") != s.LiquidLedger("water") {
				t.Fatalf("restore %d diverged at tick %d: %s, straight %s", i, s.Tick, got, want)
			}
		}
	}
	final := hash(t, s)
	for i, r := range restored {
		if hash(t, r) != final || r.WaterBudget() != s.WaterBudget() {
			t.Fatalf("restore %d diverged by tick %d", i, r.Tick)
		}
	}
	if l := s.LiquidLedger("water"); l.SeaIn < 10000 {
		t.Fatalf("the spill did not run: %+v", l)
	}
}

// BenchmarkIslandLiquidStep times one water step on the island: at rest (the
// spring's 200 L down the chain, nothing written), and the first step of the
// lake's 10,000 L spill from a clone (the clone, about 4 µs, included).
func BenchmarkIslandLiquidStep(b *testing.B) {
	b.Run("rest", func(b *testing.B) {
		s := islandState(b)
		s.Tick = 5
		var out StepOutput
		for b.Loop() {
			LiquidSystem{}.Step(s, &out)
		}
		if len(out.Events) > 0 || s.waterWrites > 0 {
			b.Fatal("the island moved at rest")
		}
	})
	b.Run("spill", func(b *testing.B) {
		s := islandState(b)
		addLiters(b, s, "wb_lake", 10000)
		s.Tick = 5
		for b.Loop() {
			var out StepOutput
			LiquidSystem{}.Step(s.Clone(), &out)
			if len(out.Events) != 1 {
				b.Fatal("no flow event")
			}
		}
	})
}
