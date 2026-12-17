package world

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// Liquids law 9 (W2.1 Task 6): ice on still pools. The test manifests keep
// the installed thresholds (freeze at or below −2 °C, thaw above 1 °C) and
// shorten the spells so a test freezes in four water steps and thaws in two.

const (
	testFreezeMS = 2_000 // four water steps of 500 ms
	testThawMS   = 1_000 // two water steps
	waterStepMS  = 500
)

// iceInputs is the field test manifest at the volume origin, with winter on
// and the short spells.
func iceInputs(t testing.TB, winter bool) (contracts.WorldManifest, contracts.AssetManifest) {
	t.Helper()
	m, cat := fieldTestInputs(t)
	m.Blocks.Volume.Origin = contracts.Vec3{}
	w := &m.Climate.Winter
	w.Enabled = winter
	w.IceFreezeAfterMs, w.IceThawAfterMs = testFreezeMS, testThawMS
	return m, cat
}

// pondFill is bedrock at y0, dirt at y1 and stone at y2–3 but for the pond,
// which fills x 4–7 across the whole depth z 0–15 at y2 and y3. It parts the
// west bank (x 0–3) from the east bank (x 8–15), both with feet at y4, and,
// two layers deep, cannot be waded.
func pondFill(x, y, z int) uint16 {
	switch {
	case y == 0:
		return bt.Bedrock
	case y == 1:
		return bt.Dirt
	case y <= 3 && x >= 4 && x <= 7:
		return bt.Water
	case y <= 3:
		return bt.Stone
	}
	return bt.Air
}

const pondLevel = 1900 // 400 mm into layer 3

func pondState(t testing.TB, winter bool, entities ...contracts.Entity) *State {
	t.Helper()
	m, cat := iceInputs(t, winter)
	return liquidTestState(t, m, cat, pondFill, []contracts.WaterBody{pool("wb_pond", Cell{4, 2, 0}, nil, []int32{0, 0, 64, 64}, pondLevel)}, entities...)
}

var (
	westBank = Cell{1, 4, 8}
	eastBank = Cell{12, 4, 8}
	onPond   = Cell{5, 4, 8}
)

// iceStep steps [LiquidSystem, ActionSystem] to the next water tick, checks
// and stamps each blocks_changed draft, and checks the balances. It returns
// the step's flow and ice events, nil when absent. An ice event follows the
// flow event and carries bodies only.
func iceStep(t testing.TB, s *State) (flow, ice *contracts.BlocksChangedEvent) {
	t.Helper()
	out := stepToWater(t, s)
	for _, d := range out.Events {
		e := d.Payload.BlocksChangedEvent
		if e == nil {
			continue
		}
		wireDraft(t, s, d)
		if d.ActorID != nil || d.CorrelationID != nil || d.SubjectIDs == nil || len(d.SubjectIDs) != 0 {
			t.Fatalf("tick %d: draft %+v", s.Tick, d)
		}
		switch e.Cause {
		case contracts.BlockChangeCauseFlow:
			if flow != nil || ice != nil {
				t.Fatalf("tick %d: a flow event after %s", s.Tick, eventsJSON(t, out.Events))
			}
			flow = e
		case contracts.BlockChangeCauseIce:
			if ice != nil {
				t.Fatalf("tick %d: two ice events", s.Tick)
			}
			if len(e.Changes) != 0 || len(e.Chunks) != 0 || len(e.Scenery) != 0 || len(e.Water.Removed) != 0 || len(e.Water.Bodies) == 0 || e.Plants != nil {
				t.Fatalf("tick %d: ice event %s", s.Tick, jsonOf(t, e))
			}
			ice = e
		default:
			t.Fatalf("tick %d: unexpected %s", s.Tick, jsonOf(t, e))
		}
		if err := s.StampBlocks(contracts.EventSeq(s.BlocksRevision()+1), e); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatalf("tick %d: %v", s.Tick, err)
	}
	return flow, ice
}

// freezeAll holds the air at −5 °C and steps until the next ice event, which
// must come on the fourth water step.
func freezeAll(t testing.TB, s *State) *contracts.BlocksChangedEvent {
	t.Helper()
	holdAir(s, -50)
	for step := 1; step <= testFreezeMS/waterStepMS; step++ {
		if _, ice := iceStep(t, s); ice != nil {
			if step != testFreezeMS/waterStepMS {
				t.Fatalf("froze on step %d", step)
			}
			return ice
		}
	}
	t.Fatal("nothing froze")
	return nil
}

func frozen(p *bool) bool { return p != nil && *p }

func iceEntry(t testing.TB, s *State, id contracts.WaterBodyID) bodyIce {
	t.Helper()
	for _, e := range s.liquids.Ice {
		if e.Body == id {
			return e
		}
	}
	t.Fatalf("no ice state for %s in %+v", id, s.liquids.Ice)
	return bodyIce{}
}

// requireIce checks the derived ice bits and every stand page against a
// fresh derivation and build.
func requireIce(t testing.TB, s *State, after string) {
	t.Helper()
	if !reflect.DeepEqual(s.ice, s.deriveIce()) {
		t.Fatalf("%s: the ice bits differ from a derivation", after)
	}
	if !reflect.DeepEqual(s.index, s.bundle.buildIndex(s.volume, s.static, s.ice)) {
		t.Fatalf("%s: the stand pages differ from a build", after)
	}
}

// requireIceRestores is requireRestores, then the restored ice bits and stand
// pages equal the live ones.
func requireIceRestores(t testing.TB, s *State, after string) *State {
	t.Helper()
	requireIce(t, s, after)
	r := requireRestores(t, s, after)
	requireIce(t, r, after+" (restored)")
	if !reflect.DeepEqual(r.ice, s.ice) || !reflect.DeepEqual(r.index, s.index) {
		t.Fatalf("%s: the restored ice or stand pages differ", after)
	}
	return r
}

// requireStreamRebuilds applies an ice event to the download taken before it
// and checks the result against the summary after it, as a viewer does.
func requireStreamRebuilds(t testing.TB, before contracts.BlockWorld, e *contracts.BlocksChangedEvent, s *State) {
	t.Helper()
	w := before
	w.Water = slices.Clone(before.Water)
	for _, b := range e.Water.Bodies {
		i := slices.IndexFunc(w.Water, func(o contracts.WaterBody) bool { return o.ID == b.ID })
		if i < 0 {
			t.Fatalf("ice event names unknown %s", b.ID)
		}
		w.Water[i] = b
	}
	w.Fingerprint = s.BlockSummary().Fingerprint
	if err := blocks.VerifyFingerprints(w); err != nil {
		t.Fatalf("the stream does not rebuild /blocks: %v", err)
	}
	after, err := s.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	if jsonOf(t, after.Water) != jsonOf(t, w.Water) {
		t.Fatalf("rebuilt water %s, want %s", jsonOf(t, w.Water), jsonOf(t, after.Water))
	}
}

func download(t testing.TB, s *State) contracts.BlockWorld {
	t.Helper()
	w, err := s.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func moveTo(s *State, id contracts.EntityID, c Cell) {
	e := s.Entity(id)
	e.Transform.Position = contracts.Vec3{X: (float64(c.X) + 0.5) * 0.5, Y: float64(c.Y) * 0.5, Z: (float64(c.Z) + 0.5) * 0.5}
}

func feetAt(t testing.TB, s *State, id contracts.EntityID) Cell {
	t.Helper()
	c, ok := s.feetOf(s.Entity(id))
	if !ok {
		t.Fatalf("%s has no feet cell", id)
	}
	return c
}

func standable(t testing.TB, s *State, c Cell) bool {
	t.Helper()
	n, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	return n.Standable(c)
}

// TestPoolFreezesAfterColdSpell: at −5 °C the pond freezes on the water step
// that completes iceFreezeAfterMs, in one blocks_changed with cause ice that
// carries the body with frozen: true and no cells. A viewer rebuilds /blocks
// from it, the observation shows the ice, and nothing more is published while
// it stays cold.
func TestPoolFreezesAfterColdSpell(t *testing.T) {
	s := pondState(t, true)
	liters := litersOf(t, s, "wb_pond")
	holdAir(s, -50)
	before := download(t, s)
	for step := 1; step < testFreezeMS/waterStepMS; step++ {
		if flow, ice := iceStep(t, s); flow != nil || ice != nil || s.bodyFrozen("wb_pond") {
			t.Fatalf("step %d: flow %v, ice %v", step, flow != nil, ice != nil)
		}
		if e := iceEntry(t, s, "wb_pond"); e != (bodyIce{Body: "wb_pond", ColdMS: int64(step) * waterStepMS}) {
			t.Fatalf("step %d: %+v", step, e)
		}
	}
	flow, ice := iceStep(t, s)
	if flow != nil || ice == nil || len(ice.Water.Bodies) != 1 || ice.Water.Bodies[0].ID != "wb_pond" || !frozen(ice.Water.Bodies[0].Frozen) {
		t.Fatalf("freeze: flow %v, ice %s", flow != nil, jsonOf(t, ice))
	}
	if b := bodyOf(t, s, "wb_pond"); !frozen(b.Frozen) || *b.VolumeLiters != liters || !s.bodyFrozen("wb_pond") {
		t.Fatalf("frozen pond %s", jsonOf(t, b))
	}
	if e := iceEntry(t, s, "wb_pond"); e != (bodyIce{Body: "wb_pond", Frozen: true}) {
		t.Fatalf("frozen state %+v", e)
	}
	requireStreamRebuilds(t, before, ice, s)
	water, _ := s.observedWater(contracts.Vec3{X: 0.75, Y: 2, Z: 4.25}, westBank)
	if len(water) != 1 || water[0].BodyID != "wb_pond" || !frozen(water[0].Frozen) {
		t.Fatalf("observed %s", jsonOf(t, water))
	}
	for step := range 4 {
		if flow, ice := iceStep(t, s); flow != nil || ice != nil {
			t.Fatalf("cold step %d published", step)
		}
	}
	requireIceRestores(t, s, "the frozen pond")

	t.Run("a mild step restarts the count", func(t *testing.T) {
		s := pondState(t, true)
		holdAir(s, -50)
		for range 3 {
			iceStep(t, s)
		}
		holdAir(s, -20) // still freezing: −2 °C is at the threshold
		iceStep(t, s)
		if !s.bodyFrozen("wb_pond") {
			t.Fatal("−2 °C did not count")
		}
		s = pondState(t, true)
		holdAir(s, -50)
		for range 3 {
			iceStep(t, s)
		}
		holdAir(s, -19)
		if _, ice := iceStep(t, s); ice != nil || len(s.liquids.Ice) != 0 {
			t.Fatalf("−1.9 °C kept the count: %+v", s.liquids.Ice)
		}
		holdAir(s, -50)
		for range 3 {
			if _, ice := iceStep(t, s); ice != nil {
				t.Fatal("froze before a whole new spell")
			}
		}
	})

	t.Run("winter disabled", func(t *testing.T) {
		s := pondState(t, false)
		holdAir(s, -50)
		for range 3 * testFreezeMS / waterStepMS {
			if flow, ice := iceStep(t, s); flow != nil || ice != nil {
				t.Fatal("a winterless pond published")
			}
		}
		if len(s.liquids.Ice) != 0 || s.ice != nil || frozen(bodyOf(t, s, "wb_pond").Frozen) {
			t.Fatalf("a winterless pond froze: %+v", s.liquids.Ice)
		}
	})
}

// TestSeaAndSpringNeverFreeze: a fixed boundary holds no ice state and never
// freezes, while the pool beside it does.
func TestSeaAndSpringNeverFreeze(t *testing.T) {
	for _, kind := range []contracts.WaterBodyKind{contracts.WaterBodyKindSea, contracts.WaterBodyKindSpring} {
		t.Run(string(kind), func(t *testing.T) {
			boundary := contracts.WaterBody{ID: "wb_fixed", Kind: kind, Anchor: blockPos(6, 2, 6), LevelMm: 1375, Falls: []contracts.WaterFall{}}
			if kind == contracts.WaterBodyKindSpring {
				inflow := int64(40)
				boundary.InflowLitersPerTick = &inflow
			}
			m, cat := iceInputs(t, true)
			s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
				switch {
				case y == 0:
					return bt.Bedrock
				case y == 1:
					return bt.Dirt
				case y == 2 && z == 2 && (x == 2 || x == 3), y == 2 && x == 6 && z == 6:
					return bt.Water
				case y == 2:
					return bt.Stone
				}
				return air
			}, []contracts.WaterBody{boundary, pool("wb_pool", Cell{2, 2, 2}, nil, []int32{0, 0, 2}, 1200)})
			ice := freezeAll(t, s)
			if len(ice.Water.Bodies) != 1 || ice.Water.Bodies[0].ID != "wb_pool" {
				t.Fatalf("ice %s", jsonOf(t, ice))
			}
			for range 3 * testFreezeMS / waterStepMS {
				if _, ice := iceStep(t, s); ice != nil {
					t.Fatalf("ice %s", jsonOf(t, ice))
				}
			}
			if s.bodyFrozen("wb_fixed") || frozen(bodyOf(t, s, "wb_fixed").Frozen) || len(s.liquids.Ice) != 1 || s.liquids.Ice[0].Body != "wb_pool" {
				t.Fatalf("%s froze: %+v", kind, s.liquids.Ice)
			}
			requireIceRestores(t, s, "frozen beside "+string(kind))
		})
	}
}

// dry sets every region's humidity to zero.
func dry(s *State) {
	w := *s.weather
	for i := range w.Regions {
		w.Regions[i].HumidityPermille = 0
	}
	s.weather = &w
}

// TestFrozenPoolNoEvaporation: in dry air at −5 °C an open pond evaporates
// through the soil law; frozen, it reserves and loses nothing.
func TestFrozenPoolNoEvaporation(t *testing.T) {
	open := pondState(t, true)
	holdAir(open, -50)
	dry(open)
	requireSoilStep(t, open.exchangeSoil(millisPerHour))
	iceStep(t, open)
	if open.bodyFrozen("wb_pond") || open.WaterBudget().OpenEvaporationML <= 0 {
		t.Fatalf("the open control evaporated %d mL", open.WaterBudget().OpenEvaporationML)
	}

	s := pondState(t, true)
	freezeAll(t, s)
	dry(s)
	evaporated := s.WaterBudget().OpenEvaporationML
	for hour := range 3 {
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		for _, w := range s.fields.Withdrawals {
			if w.EvaporateML > 0 {
				t.Fatalf("hour %d: the frozen pond reserved %+v", hour, w)
			}
		}
		iceStep(t, s)
		if got := s.WaterBudget().OpenEvaporationML; got != evaporated || !s.bodyFrozen("wb_pond") {
			t.Fatalf("hour %d: open evaporation %d mL, was %d", hour, got, evaporated)
		}
	}
	if len(s.fields.OpenRates) != 0 {
		t.Fatalf("the frozen pond kept evaporation rates %+v", s.fields.OpenRates)
	}
}

// TestFrozenPoolHoldsPrecipitation: rain and snow on the frozen pond stay in
// transit, the pond's litres do not move and the balances close. The step
// after the thaw delivers the held litres.
func TestFrozenPoolHoldsPrecipitation(t *testing.T) {
	s := pondState(t, true)
	freezeAll(t, s)
	liters := litersOf(t, s, "wb_pond")
	transit := s.WaterBudget().TransitML
	// The pond has 32 columns in the northwest: 4 mm is 32 L each time.
	s.admitRain(contracts.WeatherRegionNorthwest, 4)
	s.admitSnow(contracts.WeatherRegionNorthwest, 4)
	if b := s.WaterBudget(); b.TransitML != transit+64_000 {
		t.Fatalf("transit %d mL, was %d", b.TransitML, transit)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	for step := range 4 {
		iceStep(t, s)
		if b := s.WaterBudget(); litersOf(t, s, "wb_pond") != liters || b.TransitML != transit+64_000 {
			t.Fatalf("step %d: pond %d L (was %d), transit %d mL", step, litersOf(t, s, "wb_pond"), liters, b.TransitML)
		}
	}
	holdAir(s, 50)
	for step := 1; ; step++ {
		_, ice := iceStep(t, s)
		if litersOf(t, s, "wb_pond") != liters {
			t.Fatalf("thaw step %d: the pond took its credits early", step)
		}
		if ice != nil {
			if step != testThawMS/waterStepMS || frozen(ice.Water.Bodies[0].Frozen) {
				t.Fatalf("thaw on step %d: %s", step, jsonOf(t, ice))
			}
			break
		}
	}
	iceStep(t, s)
	if b := s.WaterBudget(); litersOf(t, s, "wb_pond") != liters+64 || b.TransitML != transit {
		t.Fatalf("after the thaw: pond %d L (was %d), transit %d mL", litersOf(t, s, "wb_pond"), liters, b.TransitML)
	}
	requireIceRestores(t, s, "the thawed pond")
}

// springPond is a stone block x 1–14, y 2–6, z 9–11 over dirt, holding:
//   - wb_spring, 8 L a tick, at (2..3, 6, 10) and 3375 mm, whose lip (4,6,10)
//     falls down the shaft (4,5,10) onto the pond;
//   - wb_pond at (4..7, 3, 10) and (4..8, 4, 10) and its spill level, 2375 mm,
//     whose notch (9,4,10) falls down the shaft (9,3,10) into the sea;
//   - wb_sea at (9..11, 2, 10) and 1375 mm.
func springPond(t testing.TB) *State {
	t.Helper()
	cells := map[Cell]uint16{}
	for x := 1; x <= 14; x++ {
		for y := 2; y <= 6; y++ {
			for z := 9; z <= 11; z++ {
				cells[Cell{x, y, z}] = bt.Stone
			}
		}
	}
	cells[Cell{2, 6, 10}], cells[Cell{3, 6, 10}] = bt.Water, bt.Water
	cells[Cell{4, 6, 10}], cells[Cell{4, 5, 10}] = air, air
	for x := 4; x <= 8; x++ {
		cells[Cell{x, 4, 10}] = bt.Water
		if x <= 7 {
			cells[Cell{x, 3, 10}] = bt.Water
		}
	}
	cells[Cell{9, 4, 10}], cells[Cell{9, 3, 10}] = air, air
	for x := 9; x <= 11; x++ {
		cells[Cell{x, 2, 10}] = bt.Water
	}
	inflow := int64(8)
	m, cat := iceInputs(t, true)
	return liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if c, ok := cells[Cell{x, y, z}]; ok {
			return c
		}
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Dirt
		}
		return air
	}, []contracts.WaterBody{
		pool("wb_pond", Cell{4, 3, 10}, nil, []int32{0, 0, 0, 4, 5}, 2375),
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: blockPos(9, 2, 10), LevelMm: 1375, Falls: []contracts.WaterFall{}},
		{ID: "wb_spring", Kind: contracts.WaterBodyKindSpring, Anchor: blockPos(2, 6, 10), LevelMm: 3375, InflowLitersPerTick: &inflow, Falls: []contracts.WaterFall{}},
	})
}

// TestFlowContinuesUnderIce: the spring keeps feeding the frozen pond, which
// keeps spilling through its notch, so the sea's intake rises on every step.
func TestFlowContinuesUnderIce(t *testing.T) {
	s := springPond(t)
	start := finiteLiters(s)
	// Settle the chain while the cold spell counts.
	freezeAll(t, s)
	if !s.bodyFrozen("wb_pond") || s.bodyFrozen("wb_spring") || s.bodyFrozen("wb_sea") {
		t.Fatalf("ice %+v", s.liquids.Ice)
	}
	seaIn := s.LiquidLedger("water").SeaIn
	for step := range 12 {
		iceStep(t, s)
		l := s.LiquidLedger("water")
		if l.SeaIn <= seaIn || !s.bodyFrozen("wb_pond") {
			t.Fatalf("frozen step %d: seaIn %d after %d", step, l.SeaIn, seaIn)
		}
		seaIn = l.SeaIn
		requireLedger(t, s, start)
	}
	if l := s.LiquidLedger("water"); l.SpringOut-l.SeaIn > 200 {
		t.Fatalf("the frozen pond banks the spring: %+v", l)
	}
	if f := bodyOf(t, s, "wb_pond").Falls; !slices.Equal(f, []contracts.WaterFall{{At: blockPos(8, 4, 10), To: "wb_sea"}}) {
		t.Fatalf("pond falls %v", f)
	}
	requireIceRestores(t, s, "flow under the ice")
}

// TestWalkOnIce: no path crosses the open pond; once frozen one does, after a
// clone and a restore too; once thawed none does again.
func TestWalkOnIce(t *testing.T) {
	route := func(s *State) []Cell {
		t.Helper()
		n, err := s.Navigation()
		if err != nil {
			t.Fatal(err)
		}
		return n.Route(westBank, eastBank)
	}
	s := pondState(t, true)
	if r := route(s); r != nil {
		t.Fatalf("a path across the open pond: %v", r)
	}
	freezeAll(t, s)
	r := route(s)
	if r == nil || !slices.ContainsFunc(r, func(c Cell) bool { return c.X >= 4 && c.X <= 7 && c.Y == 4 }) {
		t.Fatalf("no path over the ice: %v", r)
	}
	requireIce(t, s, "frozen")
	if route(s.Clone()) == nil {
		t.Fatal("a clone lost the ice")
	}
	if route(requireIceRestores(t, s, "frozen")) == nil {
		t.Fatal("a restore lost the ice")
	}
	holdAir(s, 50)
	for range testThawMS / waterStepMS {
		iceStep(t, s)
	}
	if s.bodyFrozen("wb_pond") || s.ice != nil {
		t.Fatal("the pond did not thaw")
	}
	if r := route(s); r != nil {
		t.Fatalf("a path across the thawed pond: %v", r)
	}
	requireIce(t, s, "thawed")
}

// TestThawWaitsForCreature: the thaw waits while a creature stands on the
// ice, counting the deferral, and comes on the first step after it leaves. A
// cold step while it waits cancels the count.
func TestThawWaitsForCreature(t *testing.T) {
	s := pondState(t, true, creatureAt("ent_000001", onPond))
	freezeAll(t, s)
	holdAir(s, 50)
	for step := 1; step <= 6; step++ {
		if _, ice := iceStep(t, s); ice != nil || !s.bodyFrozen("wb_pond") {
			t.Fatalf("step %d: thawed under the creature", step)
		}
	}
	if e := iceEntry(t, s, "wb_pond"); e != (bodyIce{Body: "wb_pond", WarmMS: testThawMS, DeferredMS: 5 * waterStepMS, Frozen: true}) {
		t.Fatalf("deferred thaw %+v", e)
	}
	if feetAt(t, s, "ent_000001") != onPond || !standable(t, s, onPond) {
		t.Fatal("the creature moved or lost the ice")
	}
	requireIceRestores(t, s, "a deferred thaw")

	cold := s.Clone()
	holdAir(cold, -50)
	iceStep(t, cold)
	if e := iceEntry(t, cold, "wb_pond"); e != (bodyIce{Body: "wb_pond", Frozen: true}) {
		t.Fatalf("a cold step left %+v", e)
	}

	moveTo(s, "ent_000001", westBank)
	_, ice := iceStep(t, s)
	if ice == nil || frozen(ice.Water.Bodies[0].Frozen) || s.bodyFrozen("wb_pond") || len(s.liquids.Ice) != 0 {
		t.Fatalf("no thaw once the creature left: %s, %+v", jsonOf(t, ice), s.liquids.Ice)
	}
	if feetAt(t, s, "ent_000001") != westBank {
		t.Fatal("the thaw moved the creature off the bank")
	}
	requireIceRestores(t, s, "the late thaw")
}

// TestThawRelocatesAfterOneDay: after a whole day of deferral the creature is
// moved to the nearest standable cell off the ice, here (3,4,8) on the west
// bank two cells away, and the pond thaws in the same step.
func TestThawRelocatesAfterOneDay(t *testing.T) {
	s := pondState(t, true, creatureAt("ent_000001", onPond))
	freezeAll(t, s)
	holdAir(s, 50)
	for range testThawMS / waterStepMS {
		iceStep(t, s)
	}
	day := s.Clock.DayLengthMillis
	// Skip the rest of the day's deferral, 172,800 steps on this clock.
	i := slices.IndexFunc(s.liquids.Ice, func(e bodyIce) bool { return e.Body == "wb_pond" })
	if i < 0 || s.liquids.Ice[i].DeferredMS != waterStepMS {
		t.Fatalf("deferral %+v", s.liquids.Ice)
	}
	s.liquids.Ice[i].DeferredMS = day - 2*waterStepMS
	if _, ice := iceStep(t, s); ice != nil || feetAt(t, s, "ent_000001") != onPond || iceEntry(t, s, "wb_pond").DeferredMS != day-waterStepMS {
		t.Fatalf("moved before a day: %+v", s.liquids.Ice)
	}
	_, ice := iceStep(t, s)
	if ice == nil || frozen(ice.Water.Bodies[0].Frozen) || s.bodyFrozen("wb_pond") {
		t.Fatalf("no thaw after a day: %s", jsonOf(t, ice))
	}
	want := Cell{3, 4, 8}
	if got := feetAt(t, s, "ent_000001"); got != want || !standable(t, s, got) {
		t.Fatalf("the creature stands at %v, want %v", got, want)
	}
	if p := s.Entity("ent_000001").Transform.Position; p != (contracts.Vec3{X: 1.75, Y: 2, Z: 4.25}) {
		t.Fatalf("position %+v", p)
	}
	requireIceRestores(t, s, "the forced thaw")
}

// TestThawRelocatesAWalkingCreature: the forced thaw moves a creature in the
// middle of a move_to across the ice. The state restores exactly, and the
// walk goes on from the bank without an error.
func TestThawRelocatesAWalkingCreature(t *testing.T) {
	m, cat := iceInputs(t, true)
	m.Actions = append(m.Actions, contracts.ActionDefinition{Kind: contracts.ActionKindMoveTo, MaxDurationMillis: 90000, Interruptible: true})
	s := liquidTestState(t, m, cat, pondFill, []contracts.WaterBody{pool("wb_pond", Cell{4, 2, 0}, nil, []int32{0, 0, 64, 64}, pondLevel)},
		creatureAt("ent_000001", westBank))
	freezeAll(t, s)
	east := contracts.Vec3{X: 6.25, Y: 2, Z: 4.25} // eastBank's centre
	var out StepOutput
	requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_walk0001", contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &east}}), &out),
		contracts.ActionStatusAccepted, "")
	step := func() *contracts.BlocksChangedEvent {
		t.Helper()
		var ice *contracts.BlocksChangedEvent
		for _, d := range scheduledSteps(t, s, LiquidSystem{}, ActionSystem{})().Events {
			if e := d.Payload.BlocksChangedEvent; e != nil {
				wireDraft(t, s, d)
				if e.Cause == contracts.BlockChangeCauseIce {
					ice = e
				}
				if err := s.StampBlocks(contracts.EventSeq(s.BlocksRevision()+1), e); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		return ice
	}
	// Walk onto the ice in the cold, then thaw under the walking creature.
	for !s.onIce(feetAt(t, s, "ent_000001")) {
		if ice := step(); ice != nil || s.Tick > 200 {
			t.Fatalf("tick %d: the creature never reached the ice", s.Tick)
		}
	}
	holdAir(s, 50)
	for e, _ := s.liquids.iceOf("wb_pond"); e.DeferredMS == 0; e, _ = s.liquids.iceOf("wb_pond") {
		if ice := step(); ice != nil || s.Tick > 200 {
			t.Fatalf("tick %d: no deferral while walking on the ice", s.Tick)
		}
	}
	if at := feetAt(t, s, "ent_000001"); !s.onIce(at) || s.actions == nil {
		t.Fatalf("the creature at %v is off the ice or idle", at)
	}
	i := slices.IndexFunc(s.liquids.Ice, func(e bodyIce) bool { return e.Body == "wb_pond" })
	s.liquids.Ice[i].DeferredMS = s.Clock.DayLengthMillis - waterStepMS
	var jump float64 // walking covers at most 0.14 m a tick
	for s.bodyFrozen("wb_pond") {
		was := s.Entity("ent_000001").Transform.Position
		step()
		if p := s.Entity("ent_000001").Transform.Position; math.Hypot(p.X-was.X, p.Z-was.Z) > jump {
			jump = math.Hypot(p.X-was.X, p.Z-was.Z)
		}
		if s.Tick > 400 {
			t.Fatal("no thaw")
		}
	}
	if at := feetAt(t, s, "ent_000001"); s.onIce(at) || !standable(t, s, at) || jump < 0.2 || len(s.actions) != 1 {
		t.Fatalf("the creature stands at %v after the forced thaw, moved %.2f m in a tick, actions %d", at, jump, len(s.actions))
	}
	requireIceRestores(t, s, "a walking creature moved")
	for range 50 {
		step()
		if at := feetAt(t, s, "ent_000001"); !standable(t, s, at) {
			t.Fatalf("tick %d: the creature stands unsupported at %v", s.Tick, at)
		}
	}
}

// drainPond is a stone block y 2–4 over dirt with a pond at x 4–5, z 7–8, y
// 2–4 at 2375 mm. Past the stone notch (6,3,7) the cell (7,3,7) stands over
// the sea at (7..9, 2, 7), 1375 mm. Digging the notch lets the pond spill to
// 1875 mm, below its top layer.
func drainPond(t testing.TB, entities ...contracts.Entity) *State {
	t.Helper()
	m, cat := iceInputs(t, true)
	return liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Dirt
		case y > 4:
			return air
		case x >= 4 && x <= 5 && z >= 7 && z <= 8:
			return bt.Water
		case y == 2 && x >= 7 && x <= 9 && z == 7:
			return bt.Water
		case y == 3 && x == 7 && z == 7:
			return air
		}
		return bt.Stone
	}, []contracts.WaterBody{
		pool("wb_pond", Cell{4, 2, 7}, nil, []int32{0, 0, 4, 4, 4}, 2375),
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: blockPos(7, 2, 7), LevelMm: 1375, Falls: []contracts.WaterFall{}},
	}, entities...)
}

// TestIceLevelDropRelocates: the frozen pond spills a layer down under the ice.
// When the water under the creature's feet leaves, the creature moves at once
// to the nearest standable cell off the ice, (4,5,6), and it never ends a step
// unsupported.
func TestIceLevelDropRelocates(t *testing.T) {
	on := Cell{4, 5, 7}
	s := drainPond(t, creatureAt("ent_000001", on))
	freezeAll(t, s)
	if !standable(t, s, on) {
		t.Fatal("the creature is not on the ice")
	}
	clearCell(t, s, Cell{6, 3, 7})
	moved := false
	for step := 1; step <= 20 && !moved; step++ {
		iceStep(t, s)
		at := feetAt(t, s, "ent_000001")
		if !standable(t, s, at) {
			t.Fatalf("step %d: the creature stands unsupported at %v", step, at)
		}
		moved = at != on
	}
	if !moved {
		t.Fatalf("the pond did not drop: %s", jsonOf(t, bodyOf(t, s, "wb_pond")))
	}
	if got, want := feetAt(t, s, "ent_000001"), (Cell{4, 5, 6}); got != want {
		t.Fatalf("moved to %v, want %v", got, want)
	}
	if b := bodyOf(t, s, "wb_pond"); !frozen(b.Frozen) || b.LevelMm >= 2000 {
		t.Fatalf("pond %s", jsonOf(t, b))
	}
	requireIceRestores(t, s, "the dropped ice")
}

// TestIceStepCountsEveryPage: a world two chunks wide holds the pond in the
// west chunk and wb_b (x 20–23, z 4–7, y2–3) in the east one, where the air
// stays warm. On the water step the pond freezes, wb_b also spreads into a
// cell cleared on its bank, so the step rebuilds the stand pages of its cell
// batch (the east chunk) and then of the ice (the west chunk). Both pages
// are rebuilt, and indexUpdates counts both.
func TestIceStepCountsEveryPage(t *testing.T) {
	m, cat := iceInputs(t, true)
	wide, _ := liquidTestInputs(t, 32, 16, 16, bt.Rules(32, 16, 16).Materials)
	m.Blocks, m.Placement = wide.Blocks, wide.Placement
	east := func(x, z int) bool { return x >= 20 && x <= 23 && z >= 4 && z <= 7 }
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if y >= 2 && y <= 3 && east(x, z) {
			return bt.Water
		}
		return pondFill(min(x, 15), y, z)
	}, []contracts.WaterBody{
		pool("wb_b", Cell{20, 2, 4}, nil, []int32{0, 0, 16, 16}, pondLevel),
		pool("wb_pond", Cell{4, 2, 0}, nil, []int32{0, 0, 64, 64}, pondLevel),
	})
	holdAir(s, -50)
	for i := range s.weather.Regions {
		if i%2 == 1 {
			s.weather.Regions[i].TemperatureDeciC = 50
		}
	}
	for range testFreezeMS/waterStepMS - 1 {
		if _, ice := iceStep(t, s); ice != nil {
			t.Fatal("froze early")
		}
	}
	clearCell(t, s, Cell{24, 3, 5})
	flow, ice := iceStep(t, s)
	if flow == nil || ice == nil || !s.bodyFrozen("wb_pond") || s.bodyFrozen("wb_b") || s.at(Cell{24, 3, 5}) != bt.Water {
		t.Fatalf("flow %s, ice %s", jsonOf(t, flow), jsonOf(t, ice))
	}
	if s.indexUpdates != 2 {
		t.Fatalf("indexUpdates %d, want the batch's east page and the ice's west page", s.indexUpdates)
	}
	if !standable(t, s, onPond) {
		t.Fatal("the west page missed the ice")
	}
	// A restore rebuilds every page: the step's must match it.
	requireIceRestores(t, s, "a freeze beside a spread")
}

// thawAfterADay freezes s, warms it until the thaw is due under its creature
// and skips the rest of the day's deferral, so the next water step searches
// for a cell off the ice.
func thawAfterADay(t *testing.T, s *State) {
	t.Helper()
	freezeAll(t, s)
	holdAir(s, 50)
	for range testThawMS / waterStepMS {
		iceStep(t, s)
	}
	i := slices.IndexFunc(s.liquids.Ice, func(e bodyIce) bool { return e.Body == "wb_pond" })
	if i < 0 || s.liquids.Ice[i].DeferredMS != waterStepMS {
		t.Fatalf("deferral %+v", s.liquids.Ice)
	}
	s.liquids.Ice[i].DeferredMS = s.Clock.DayLengthMillis - waterStepMS
}

// TestThawRelocationPrefersTheShore: a wide pond (x 4–15, one layer at y7)
// lies over a cave (x 4–15, z 6–10, feet y2), and its only shore is the west
// bank, feet y8 at x ≤ 3. From (12,8,8) on the ice the cave floor below is 6
// cells away and the shore 9, but a cell under the ice's layer is taken only
// when no cell at or above it exists: the creature moves to the shore.
func TestThawRelocationPrefersTheShore(t *testing.T) {
	m, cat := iceInputs(t, true)
	on := Cell{12, 8, 8}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y >= 2 && y <= 5 && x >= 4 && z >= 6 && z <= 10:
			return air // the cave
		case y <= 6:
			return bt.Stone
		case y == 7 && x >= 4:
			return bt.Water
		case y == 7:
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{pool("wb_pond", Cell{4, 7, 0}, nil, []int32{0, 0, 0, 0, 0, 0, 0, 192}, 3900)}, creatureAt("ent_000001", on))
	cave := Cell{12, 2, 8}
	if !standable(t, s, cave) || !standable(t, s, Cell{3, 8, 8}) {
		t.Fatal("expected a standable cave floor and shore")
	}
	thawAfterADay(t, s)
	if _, ice := iceStep(t, s); ice == nil || s.bodyFrozen("wb_pond") {
		t.Fatalf("no thaw after a day: %s", jsonOf(t, ice))
	}
	if got, want := feetAt(t, s, "ent_000001"), (Cell{3, 8, 8}); got != want {
		t.Fatalf("the creature moved to %v, want the shore %v", got, want)
	}
	requireIceRestores(t, s, "a thaw over the cave")
}

// TestThawWithoutFirmCellKeepsTheIce: the pond fills every column two layers
// deep, so no cell off the ice can be stood on. The due thaw keeps the ice
// under the creature and restarts the day of waiting rather than searching
// the volume again on every water step. The state restores while it waits.
func TestThawWithoutFirmCellKeepsTheIce(t *testing.T) {
	m, cat := iceInputs(t, true)
	on := Cell{8, 4, 8}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Stone
		case y <= 3:
			return bt.Water
		}
		return air
	}, []contracts.WaterBody{pool("wb_pond", Cell{0, 2, 0}, nil, []int32{0, 0, 256, 256}, 1900)}, creatureAt("ent_000001", on))
	thawAfterADay(t, s)
	if _, ice := iceStep(t, s); ice != nil || !s.bodyFrozen("wb_pond") {
		t.Fatalf("thawed with nowhere to go: %s", jsonOf(t, ice))
	}
	if e := iceEntry(t, s, "wb_pond"); e != (bodyIce{Body: "wb_pond", WarmMS: testThawMS, Frozen: true}) {
		t.Fatalf("after the failed move %+v, want the day of waiting restarted", e)
	}
	if feetAt(t, s, "ent_000001") != on || !standable(t, s, on) {
		t.Fatal("the creature moved or lost the ice")
	}
	requireIceRestores(t, s, "a restarted deferral")
	iceStep(t, s)
	if e := iceEntry(t, s, "wb_pond"); e.DeferredMS != waterStepMS || !e.Frozen {
		t.Fatalf("the next step %+v, want a new day counting", e)
	}
}

// TestIceDropWithoutFirmCellStandsOnIce: drainPond under a solid roof from y7
// up, open only over the pond, so no cell off the ice can be stood on. When
// the ice drops a layer the creature stands on the lowered ice below it
// rather than staying unsupported.
func TestIceDropWithoutFirmCellStandsOnIce(t *testing.T) {
	m, cat := iceInputs(t, true)
	on := Cell{4, 5, 7}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		pond := x >= 4 && x <= 5 && z >= 7 && z <= 8
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Dirt
		case y >= 7 && !pond:
			return bt.Stone // the roof
		case y > 4:
			return air
		case pond:
			return bt.Water
		case y == 2 && x >= 7 && x <= 9 && z == 7:
			return bt.Water
		case y == 3 && x == 7 && z == 7:
			return air
		}
		return bt.Stone
	}, []contracts.WaterBody{
		pool("wb_pond", Cell{4, 2, 7}, nil, []int32{0, 0, 4, 4, 4}, 2375),
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: blockPos(7, 2, 7), LevelMm: 1375, Falls: []contracts.WaterFall{}},
	}, creatureAt("ent_000001", on))
	freezeAll(t, s)
	clearCell(t, s, Cell{6, 3, 7})
	moved := false
	for step := 1; step <= 20 && !moved; step++ {
		iceStep(t, s)
		at := feetAt(t, s, "ent_000001")
		if !standable(t, s, at) {
			t.Fatalf("step %d: the creature stands unsupported at %v", step, at)
		}
		moved = at != on
	}
	if got, want := feetAt(t, s, "ent_000001"), (Cell{4, 4, 7}); !moved || got != want || !s.onIce(got) {
		t.Fatalf("moved %t to %v, want the lowered ice at %v", moved, got, want)
	}
	requireIceRestores(t, s, "a creature on the lowered ice")
}

// TestWaderLiftedOntoIce: a creature wades in a one-layer pond (x 4–7 at y2,
// banks with feet at y3). Once the pond freezes no feet stand inside the ice:
// the wader is lifted onto it, the cell above, and no path runs through the
// ice at bed level.
func TestWaderLiftedOntoIce(t *testing.T) {
	m, cat := iceInputs(t, true)
	wading := Cell{5, 2, 8}
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Dirt
		case y == 2 && x >= 4 && x <= 7:
			return bt.Water
		case y == 2:
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{pool("wb_pond", Cell{4, 2, 0}, nil, []int32{0, 0, 64}, 1300)}, creatureAt("ent_000001", wading))
	if !standable(t, s, wading) {
		t.Fatal("expected a wading cell")
	}
	freezeAll(t, s)
	if standable(t, s, wading) {
		t.Fatal("feet can stand inside the ice")
	}
	if got, want := feetAt(t, s, "ent_000001"), (Cell{5, 3, 8}); got != want || !standable(t, s, got) || !s.onIce(got) {
		t.Fatalf("the wader stands at %v, want on the ice at %v", got, want)
	}
	n, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	r := n.Route(Cell{1, 3, 8}, Cell{12, 3, 8})
	if r == nil || slices.ContainsFunc(r, func(c Cell) bool { return c.Y < 3 }) {
		t.Fatalf("route across the ice %v", r)
	}
	requireIceRestores(t, s, "a lifted wader")
}

// mergePools is a stone layer y2 over dirt holding wb_a at x 5–7 (southwest)
// and wb_b at x 9–12 (southeast), both at (·, 2, 10) and 1200 mm, apart
// by the stone (8,2,10).
func mergePools(t testing.TB) *State {
	t.Helper()
	m, cat := iceInputs(t, true)
	return liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Dirt
		case y == 2 && z == 10 && (x >= 5 && x <= 7 || x >= 9 && x <= 12):
			return bt.Water
		case y == 2:
			return bt.Stone
		}
		return air
	}, []contracts.WaterBody{
		pool("wb_a", Cell{5, 2, 10}, nil, []int32{0, 0, 3}, 1200),
		pool("wb_b", Cell{9, 2, 10}, nil, []int32{0, 0, 4}, 1200),
	})
}

// TestFrozenMergeKeepsHeldCredits: a frozen pool holding rain merges into the
// larger pool. The survivor keeps its own ice state and takes the held
// credits: frozen, it holds them until its thaw; open, it takes them on the
// next step. A split keeps the credits on the body that keeps the ID, and
// both parts keep the ice state.
func TestFrozenMergeKeepsHeldCredits(t *testing.T) {
	t.Run("frozen survivor", func(t *testing.T) {
		s := mergePools(t)
		freezeAll(t, s)
		s.admitRain(contracts.WeatherRegionSouthwest, 4) // wb_a's 3 columns: 3 L
		iceStep(t, s)
		total := finiteLiters(s)
		if b := s.WaterBudget(); b.TransitML != 3000 || litersOf(t, s, "wb_a") != 150 {
			t.Fatalf("held %d mL, wb_a %d L", b.TransitML, litersOf(t, s, "wb_a"))
		}
		clearCell(t, s, Cell{8, 2, 10})
		iceStep(t, s)
		if _, ok := s.liquids.index.slotOf("wb_a"); ok {
			t.Fatal("no merge")
		}
		b := s.WaterBudget()
		if b.TransitML != 3000 || len(s.fields.PoolRain) != 1 || s.fields.PoolRain[0].Body != "wb_b" || finiteLiters(s) != total {
			t.Fatalf("held credits %+v after the merge, pools %d L (was %d)", s.fields.PoolRain, finiteLiters(s), total)
		}
		if !s.bodyFrozen("wb_b") || len(s.liquids.Ice) != 1 || !frozen(bodyOf(t, s, "wb_b").Frozen) {
			t.Fatalf("survivor ice %+v", s.liquids.Ice)
		}
		requireIceRestores(t, s, "the frozen merge")
		holdAir(s, 50)
		for range testThawMS / waterStepMS {
			iceStep(t, s)
		}
		iceStep(t, s)
		if litersOf(t, s, "wb_b") != total+3 || s.WaterBudget().TransitML != 0 {
			t.Fatalf("after the thaw wb_b %d L, transit %d", litersOf(t, s, "wb_b"), s.WaterBudget().TransitML)
		}
	})

	t.Run("open survivor", func(t *testing.T) {
		s := mergePools(t)
		holdAir(s, -50)
		s.weather.Regions[3].TemperatureDeciC = 50 // the southeast: wb_b stays open
		for range testFreezeMS / waterStepMS {
			iceStep(t, s)
		}
		if !s.bodyFrozen("wb_a") || s.bodyFrozen("wb_b") {
			t.Fatalf("ice %+v", s.liquids.Ice)
		}
		// One settlement delivers the open pool's credits and holds the
		// frozen one's.
		s.admitRain(contracts.WeatherRegionSouthwest, 4) // wb_a's 3 L
		s.admitRain(contracts.WeatherRegionSoutheast, 4) // wb_b's 4 L
		iceStep(t, s)
		if litersOf(t, s, "wb_a") != 150 || litersOf(t, s, "wb_b") != 204 || s.WaterBudget().TransitML != 3000 {
			t.Fatalf("wb_a %d L, wb_b %d L, credits %+v", litersOf(t, s, "wb_a"), litersOf(t, s, "wb_b"), s.fields.PoolRain)
		}
		// Clearing the stone also flushes the southeast's land rain, whose
		// runoff wb_b takes as FieldIn: count the credits through the ledger.
		clearCell(t, s, Cell{8, 2, 10})
		iceStep(t, s)
		if _, ok := s.liquids.index.slotOf("wb_a"); ok || s.bodyFrozen("wb_b") || len(s.liquids.Ice) != 0 || s.ice != nil {
			t.Fatalf("after the merge: ice %+v", s.liquids.Ice)
		}
		if len(s.fields.PoolRain) != 1 || s.fields.PoolRain[0] != (poolCredit{"wb_b", 3000}) {
			t.Fatalf("credits %+v", s.fields.PoolRain)
		}
		requireIceRestores(t, s, "the open merge")
		total, fieldIn := finiteLiters(s), s.LiquidLedger("water").FieldIn
		iceStep(t, s)
		if got := s.LiquidLedger("water").FieldIn - fieldIn; got < 3 || finiteLiters(s) != total+got || s.WaterBudget().TransitML != 0 {
			t.Fatalf("the open survivor took %d L, holds %d L, transit %d", got, finiteLiters(s), s.WaterBudget().TransitML)
		}
	})

	t.Run("split parts inherit", func(t *testing.T) {
		// A part counts on from the cold its body had counted.
		s := mergePools(t)
		holdAir(s, -50)
		iceStep(t, s)
		s.editCell(Cell{10, 2, 10}, bt.Stone)
		part, steps := splitPart(t, s)
		parent, inherited := iceEntry(t, s, "wb_b"), iceEntry(t, s, part)
		if parent.ColdMS != int64(1+steps)*waterStepMS || inherited != (bodyIce{Body: part, ColdMS: parent.ColdMS}) {
			t.Fatalf("the part's ice %+v, the parent's %+v", inherited, parent)
		}
		var ice *contracts.BlocksChangedEvent
		for ice == nil {
			_, ice = iceStep(t, s)
		}
		if len(ice.Water.Bodies) != 3 || !s.bodyFrozen(part) || !s.bodyFrozen("wb_b") || !s.bodyFrozen("wb_a") {
			t.Fatalf("the parts froze apart: %s", jsonOf(t, ice))
		}

		// A frozen body's part is frozen, and the held credits stay with the
		// body that keeps the ID.
		s = mergePools(t)
		freezeAll(t, s)
		s.admitRain(contracts.WeatherRegionSoutheast, 4) // wb_b's 4 columns: 4 L
		s.editCell(Cell{10, 2, 10}, bt.Stone)
		part, _ = splitPart(t, s)
		if e := iceEntry(t, s, part); e != (bodyIce{Body: part, Frozen: true}) || !frozen(bodyOf(t, s, part).Frozen) {
			t.Fatalf("the part's ice %+v", e)
		}
		if len(s.fields.PoolRain) != 1 || s.fields.PoolRain[0] != (poolCredit{"wb_b", 4000}) {
			t.Fatalf("credits %+v", s.fields.PoolRain)
		}
		requireIceRestores(t, s, "the frozen split")
	})
}

// splitPart steps s until wb_b's split forms its part, publishing no ice,
// and returns the part and the steps taken.
func splitPart(t testing.TB, s *State) (contracts.WaterBodyID, int) {
	t.Helper()
	for step := 1; step <= 4; step++ {
		if _, ice := iceStep(t, s); ice != nil {
			t.Fatalf("ice %s", jsonOf(t, ice))
		}
		for _, w := range s.volume.Water() {
			if strings.HasPrefix(string(w.ID), "wb_f") {
				return w.ID, step
			}
		}
	}
	t.Fatal("no part formed")
	return "", 0
}

// TestIceRestart: a restore at any point of a winter (mid count, frozen with
// held credits and a creature on the ice, mid deferral) continues exactly as
// the uninterrupted run.
func TestIceRestart(t *testing.T) {
	const steps = 16
	act := func(s *State, step int) {
		switch step {
		case 1:
			holdAir(s, -50)
		case 6:
			s.admitRain(contracts.WeatherRegionNorthwest, 4)
			s.admitSnow(contracts.WeatherRegionSouthwest, 2)
		case 7:
			holdAir(s, 50)
		case 12:
			moveTo(s, "ent_000001", westBank)
		}
	}
	run := func(s *State, from, to int) {
		for step := from; step <= to; step++ {
			act(s, step)
			iceStep(t, s)
		}
	}
	whole := pondState(t, true, creatureAt("ent_000001", onPond))
	run(whole, 1, steps)
	want := hash(t, whole)
	if whole.bodyFrozen("wb_pond") || whole.WaterBudget().TransitML != 0 {
		t.Fatal("the reference run did not thaw and deliver")
	}
	for _, at := range []int{2, 5, 6, 9, 11, 12} {
		s := pondState(t, true, creatureAt("ent_000001", onPond))
		run(s, 1, at)
		r := requireIceRestores(t, s, "mid winter")
		run(r, at+1, steps)
		if hash(t, r) != want {
			t.Fatalf("restored after step %d: diverged", at)
		}
		requireIce(t, r, "the restored run")
	}

	t.Run("rejects", func(t *testing.T) {
		s := pondState(t, true)
		freezeAll(t, s)
		for _, tc := range []struct {
			name string
			edit func(s *State)
		}{
			{"an unknown body", func(s *State) { s.liquids.Ice[0].Body = "wb_none" }},
			{"a negative count", func(s *State) { s.liquids.Ice[0].WarmMS = -1 }},
			{"a count past its spell", func(s *State) { s.liquids.Ice[0].WarmMS = testThawMS + 1 }},
			{"a deferral without a due thaw", func(s *State) { s.liquids.Ice[0].DeferredMS = waterStepMS }},
			{"a flag the body list lacks", func(s *State) { s.liquids.Ice[0].Frozen = false; s.liquids.Ice[0].ColdMS = waterStepMS }},
			{"a repeated body", func(s *State) { s.liquids.Ice = append(s.liquids.Ice, s.liquids.Ice[0]) }},
			{"an empty entry", func(s *State) { s.liquids.Ice[0] = bodyIce{Body: "wb_pond"} }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				c := s.Clone()
				tc.edit(c)
				raw, err := c.MarshalCheckpoint()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := RestoreCheckpoint(raw, c.bundle); err == nil || !strings.Contains(err.Error(), "ice") {
					t.Fatalf("restored: %v", err)
				}
			})
		}
		off := pondState(t, false)
		off.liquids.Ice = []bodyIce{{Body: "wb_pond", ColdMS: waterStepMS}}
		raw, err := off.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(raw, off.bundle); err == nil || !strings.Contains(err.Error(), "ice") {
			t.Fatalf("a winterless world restored ice: %v", err)
		}
	})
}

// TestInitIce: a start world may hold frozen pools. NewState takes each
// frozen member as a whole frozen pool with no counts, and derives the same
// ice and stand pages as the pond frozen in play. It refuses a frozen start
// body that cannot freeze: one without winter, a sea, a spring or a pool of
// another liquid.
func TestInitIce(t *testing.T) {
	m, cat := iceInputs(t, true)
	pond := pool("wb_pond", Cell{4, 2, 0}, nil, []int32{0, 0, 64, 64}, pondLevel)
	pond.Frozen = new(true)
	s := liquidTestState(t, m, cat, pondFill, []contracts.WaterBody{pond})
	if !slices.Equal(s.liquids.Ice, []bodyIce{{Body: "wb_pond", Frozen: true}}) || !s.bodyFrozen("wb_pond") {
		t.Fatalf("ice %+v", s.liquids.Ice)
	}
	played := pondState(t, true)
	freezeAll(t, played)
	if !reflect.DeepEqual(s.ice, played.ice) || !reflect.DeepEqual(s.index, played.index) {
		t.Fatal("the start ice or stand pages differ from the pond frozen in play")
	}
	requireIceRestores(t, s, "a frozen start")

	start := func(m contracts.WorldManifest, fill func(x, y, z int) uint16, bodies []contracts.WaterBody) error {
		w := bt.World(m.Blocks, fill, bt.ContactWet(m.Blocks, fill), bodies)
		w.WorldID = m.WorldID
		b, err := NewBundle(m, cat, w, testBundleID)
		if err != nil {
			return err
		}
		_, err = NewState(b, nil)
		return err
	}
	off, _ := iceInputs(t, false)
	if err := start(off, pondFill, []contracts.WaterBody{pond}); err == nil || !strings.Contains(err.Error(), "cannot freeze") {
		t.Fatalf("a winterless start took a frozen pool: %v", err)
	}
	for _, kind := range []contracts.WaterBodyKind{contracts.WaterBodyKindSea, contracts.WaterBodyKindSpring} {
		fixed := contracts.WaterBody{ID: "wb_pond", Kind: kind, Anchor: blockPos(4, 2, 0), LevelMm: pondLevel, Falls: []contracts.WaterFall{}, Frozen: new(true)}
		if kind == contracts.WaterBodyKindSpring {
			fixed.InflowLitersPerTick = new(int64(40))
		}
		if err := start(m, pondFill, []contracts.WaterBody{fixed}); err == nil || !strings.Contains(err.Error(), "cannot freeze") {
			t.Fatalf("a frozen %s started: %v", kind, err)
		}
	}
	other := m
	slurry := uint16(len(m.Blocks.Materials))
	other.Blocks.Materials = append(slices.Clone(m.Blocks.Materials), slurryMaterial())
	slurryFill := func(x, y, z int) uint16 {
		if f := pondFill(x, y, z); f != bt.Water {
			return f
		}
		return slurry
	}
	if err := start(other, slurryFill, []contracts.WaterBody{pond}); err == nil || !strings.Contains(err.Error(), "cannot freeze") {
		t.Fatalf("a frozen slurry pool started: %v", err)
	}
}

// TestIceRestoreRefusesFixedAndOtherLiquids: checkIce takes ice only on a
// pool of field water. A checkpoint with ice on a sea, a spring or a pool of
// another liquid is refused, frozen or still counting cold.
func TestIceRestoreRefusesFixedAndOtherLiquids(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Climate.Winter.Enabled = true
	m.Blocks.Volume.Origin = winterOrigin
	slurry := uint16(len(m.Blocks.Materials))
	m.Blocks.Materials = append(m.Blocks.Materials, slurryMaterial())
	fill := func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Dirt
		case y == 2 && x == 6 && z == 6, y == 2 && x == 10 && z == 10:
			return bt.Water
		case y == 2 && x == 2 && z == 2:
			return slurry
		case y == 2:
			return bt.Stone
		}
		return air
	}
	inflow := int64(40)
	bodies := []contracts.WaterBody{
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: blockPos(6, 2, 6), LevelMm: 1375, Falls: []contracts.WaterFall{}},
		pool("wb_slurry", Cell{2, 2, 2}, nil, []int32{0, 0, 1}, 1252),
		{ID: "wb_spring", Kind: contracts.WaterBodyKindSpring, Anchor: blockPos(10, 2, 10), LevelMm: 1375, InflowLitersPerTick: &inflow, Falls: []contracts.WaterFall{}},
	}
	s := liquidTestState(t, m, cat, fill, bodies)
	for _, id := range []contracts.WaterBodyID{"wb_sea", "wb_slurry", "wb_spring"} {
		for _, e := range []bodyIce{{Body: id, Frozen: true}, {Body: id, ColdMS: waterStepMS}} {
			c := s.Clone()
			c.liquids.Ice = []bodyIce{e}
			raw, err := c.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(raw, c.bundle); err == nil || !strings.Contains(err.Error(), "names no pool of field water") {
				t.Fatalf("restored ice %+v: %v", e, err)
			}
		}
	}
}

// BenchmarkRefreshIce measures refreshIce, which every cell batch runs while
// a pool is frozen, at island scale: the installed volume (5,120 chunks) with
// wb_lake and wb_pond frozen by hand and no bit changing between calls.
func BenchmarkRefreshIce(b *testing.B) {
	s := islandState(b)
	for _, id := range []contracts.WaterBodyID{"wb_lake", "wb_pond"} {
		if _, ok := s.liquids.index.slotOf(id); !ok {
			b.Fatalf("no %s", id)
		}
		s.liquids.Ice = append(s.liquids.Ice, bodyIce{Body: id, Frozen: true})
	}
	s.ice = s.deriveIce()
	for b.Loop() {
		if s.refreshIce() != nil {
			b.Fatal("the ice changed")
		}
	}
}

// shaftFill is a one-layer pond (x 4–7, y2) in an open shaft through solid
// stone to the top of the volume, so the shaft is the only open air, with an
// optional cave of air at x 0–2, y2–6 and an optional stone block at roof.
func shaftFill(cave bool, roof Cell) func(x, y, z int) uint16 {
	return func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Dirt
		case (Cell{x, y, z}) == roof:
			return bt.Stone
		case y == 2 && x >= 4 && x <= 7:
			return bt.Water
		case cave && x <= 2 && y <= 6:
			return bt.Air
		case x < 4 || x > 7:
			return bt.Stone
		}
		return bt.Air
	}
}

func shaftState(t testing.TB, fill func(x, y, z int) uint16, entities ...contracts.Entity) *State {
	t.Helper()
	m, cat := iceInputs(t, true)
	return liquidTestState(t, m, cat, fill, []contracts.WaterBody{pool("wb_pond", Cell{4, 2, 0}, nil, []int32{0, 0, 64, 64}, 1250)}, entities...)
}

// TestFirmCellDoesNotAllocatePerCell: the scan holds its candidates by value,
// so a full scan of a small frozen world allocates a handful of times, not
// once per cell it visits.
func TestFirmCellDoesNotAllocatePerCell(t *testing.T) {
	s := shaftState(t, shaftFill(true, Cell{-1, -1, -1}))
	freezeAll(t, s)
	n, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	// With surface above the volume every standable cell off the ice lies
	// below it, so the scan visits every cell.
	if allocs := testing.AllocsPerRun(5, func() { s.firmCell(n, Cell{5, 3, 8}, 1000, true) }); allocs > 2 {
		t.Fatalf("firmCell allocated %.0f times per scan", allocs)
	}
}

// TestDroppedCreatureLandsOnLoweredIce: a pond's ice drops one layer under a
// creature, and the only other standable cells are a cave far below the shore.
// The creature lands on the lowered ice one cell down, not in the cave.
func TestDroppedCreatureLandsOnLoweredIce(t *testing.T) {
	s := shaftState(t, shaftFill(true, Cell{-1, -1, -1}), creatureAt("ent_000001", Cell{5, 4, 8}))
	freezeAll(t, s)
	n, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	cave := Cell{1, 2, 8}
	if !n.Standable(cave) || n.Standable(Cell{5, 4, 8}) || !s.onIce(Cell{5, 3, 8}) {
		t.Fatalf("setup: cave %t, air %t, ice %t", n.Standable(cave), n.Standable(Cell{5, 4, 8}), s.onIce(Cell{5, 3, 8}))
	}
	old := make([]*cellBits, s.volume.ChunkCount())
	floor := Cell{5, 3, 8}
	k := s.volume.ChunkOf(floor.X, floor.Y, floor.Z)
	old[k] = new(cellBits)
	old[k].mark(localCell(floor))
	s.relocateDropped(old)
	if got := feetAt(t, s, "ent_000001"); got != (Cell{5, 3, 8}) {
		t.Fatalf("the creature stands at %v, want the lowered ice (5,3,8), not the cave", got)
	}
}

// TestLiftEmbeddedFallback: a creature whose feet are in the ice and whose
// cell above is solid is moved as a dropped creature is, here to the stone
// that roofs it.
func TestLiftEmbeddedFallback(t *testing.T) {
	roof := Cell{5, 3, 8}
	s := shaftState(t, shaftFill(false, roof), creatureAt("ent_000001", Cell{5, 2, 8}))
	freezeAll(t, s)
	moveTo(s, "ent_000001", Cell{5, 2, 8})
	if !s.iceCell(Cell{5, 2, 8}) || standable(t, s, Cell{5, 3, 8}) {
		t.Fatal("setup: the creature is not embedded under a solid cell")
	}
	s.liftEmbedded()
	if got := feetAt(t, s, "ent_000001"); got != (Cell{5, 4, 8}) || !standable(t, s, got) {
		t.Fatalf("the creature stands at %v, want (5,4,8) on the roof", got)
	}
}

// TestCheckpointRefusesUncovered: a state with a patch still waiting to be
// published at level 0 cannot be saved, so the event is never lost across a
// restore. Once the list is drained the state saves.
func TestCheckpointRefusesUncovered(t *testing.T) {
	s := pondState(t, true)
	s.uncovered = append(s.uncovered, patchKey{ChunkX: 1})
	if _, err := s.MarshalCheckpoint(); err == nil || !strings.Contains(err.Error(), "uncovered") {
		t.Fatalf("checkpoint with a pending uncovered patch: %v", err)
	}
	s.uncovered = nil
	if _, err := s.MarshalCheckpoint(); err != nil {
		t.Fatal(err)
	}
}
