package world

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

// The island's water under phase 3 (plan 5, Task 6): the enclosed pit under
// wb_river_13 (W5), the pond breach (G3), conservation (G4) and a dig by the
// sea (review focus 4). Digs are made by ent_000001, placed at the feet cell
// each scenario names.

// coastCell is the first sand cell at y16 face-adjacent to sea water scanning
// x ascending at z = 256. It was found once, by a scan of the island export,
// and is pinned here: it touches the sea at (474,16,255) and stands on sand.
var coastCell = Cell{474, 16, 256}

// enclosedPit places ent_000001 at (269,28,114), wading in wb_river_13, and
// digs the dirt (268,26,114), then the pond_bed (268,27,114) under the pool.
func enclosedPit(t testing.TB, s *State, l LiquidSystem) {
	t.Helper()
	placeCreature(t, s, "ent_000001", Cell{269, 28, 114})
	digCell(t, s, l, "ent_000001", Cell{268, 26, 114})
	digCell(t, s, l, "ent_000001", Cell{268, 27, 114})
}

// TestEnclosedPitKeepsTheNamedPool (W5, I8, review focus 5): the dug bed cell
// is a lip of wb_river_13 over the pit. Its pour forms a wb_f body that
// outranks the pool, claims the lip, spreads into it and merges back in the
// same step: wb_river_13 keeps its ID and anchor and its 10,125 L over
// 26:1, 27:1, 28:108, at 6366 mm. No wb_f body is published. The spring then
// refills it to 6375 mm in two steps.
func TestEnclosedPitKeepsTheNamedPool(t *testing.T) {
	s := islandState(t)
	start := finiteLiters(s)
	anchor := bodyOf(t, s, "wb_river_13").Anchor
	enclosedPit(t, s, LiquidSystem{})
	e := flowOf(t, s, stepToWater(t, s))
	requirePool(t, s, "wb_river_13", 10125, 6366, map[int]int32{26: 1, 27: 1, 28: 108})
	if got := bodyOf(t, s, "wb_river_13").Anchor; got != anchor {
		t.Fatalf("anchor %v, want %v", got, anchor)
	}
	for _, b := range e.Water.Bodies {
		if strings.HasPrefix(string(b.ID), "wb_f") {
			t.Fatalf("published %s", b.ID)
		}
	}
	for _, id := range e.Water.Removed {
		if strings.HasPrefix(string(id), "wb_f") {
			t.Fatalf("removed %s", id)
		}
	}
	for _, ch := range e.Changes {
		if ch.Body != nil && *ch.Body != "wb_river_13" {
			t.Fatalf("change %+v names %s", ch, *ch.Body)
		}
	}
	if s.liquids.nextBody != 2 || len(s.volume.Water()) != 7 {
		t.Fatalf("next body %d, bodies %d", s.liquids.nextBody, len(s.volume.Water()))
	}
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the enclosed pit")
	stepToWater(t, s)
	stepToWater(t, s)
	if b := bodyOf(t, s, "wb_river_13"); b.LevelMm != 6375 {
		t.Fatalf("two steps later wb_river_13 is at %d mm", b.LevelMm)
	}
	requireLedger(t, s, start)
}

// TestPondBreach (G3): digging the bank (277,16,265) from (277,16,266) gives
// the pond 73 cells at 370 mm; digging the bed (274,15,266) from
// (275,16,266) on a fresh island gives 368 mm. The pond keeps 6,750 L.
func TestPondBreach(t *testing.T) {
	t.Run("bank", func(t *testing.T) {
		s := islandState(t)
		placeCreature(t, s, "ent_000001", Cell{277, 16, 266})
		digCell(t, s, LiquidSystem{}, "ent_000001", Cell{277, 16, 265})
		e := flowOf(t, s, stepToWater(t, s))
		if ch := e.Changes[0]; ch.B != blockPos(277, 16, 265) || ch.Body == nil || *ch.Body != "wb_pond" {
			t.Fatalf("changes %s", jsonOf(t, e.Changes))
		}
		requirePool(t, s, "wb_pond", 6750, 370, map[int]int32{16: 73})
		requireIndexMatchesABuild(t, s, "the bank")
		noBlocksChanged(t, stepToWater(t, s))
	})
	t.Run("bed", func(t *testing.T) {
		s := islandState(t)
		placeCreature(t, s, "ent_000001", Cell{275, 16, 266})
		digCell(t, s, LiquidSystem{}, "ent_000001", Cell{274, 15, 266})
		flowOf(t, s, stepToWater(t, s))
		requirePool(t, s, "wb_pond", 6750, 368, map[int]int32{15: 1, 16: 72})
		requireIndexMatchesABuild(t, s, "the bed")
		noBlocksChanged(t, stepToWater(t, s))
	})
}

// TestWaterIsConserved (G4): W4's identity holds after every tick of the
// pond breach, the enclosed pit and the lake breach to rest, digs included.
func TestWaterIsConserved(t *testing.T) {
	for _, c := range []struct {
		name  string
		feet  Cell
		digs  []Cell
		ticks int
	}{
		{"pond bank", Cell{277, 16, 266}, []Cell{{277, 16, 265}}, 50},
		{"enclosed pit", Cell{269, 28, 114}, []Cell{{268, 26, 114}, {268, 27, 114}}, 50},
		// G2 to rest: the probe-measured rest is 1,661 water steps after the
		// dig; 9,000 ticks cover it with 120 quiet steps to spare.
		{"lake breach", breachFeet, []Cell{breachDig}, 9000},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := islandState(t)
			checked := ledgerChecked{t: t, start: finiteLiters(s)}
			placeCreature(t, s, "ent_000001", c.feet)
			for _, d := range c.digs {
				digCell(t, s, checked, "ent_000001", d)
			}
			step := scheduledSteps(t, s, checked, ActionSystem{})
			for range c.ticks {
				step()
				requireLedger(t, s, checked.start)
			}
			if s.LiquidLedger("water").SpringOut == 0 {
				t.Fatal("the spring never ran")
			}
		})
	}
}

// ledgerChecked is the liquid system followed by the ledger identity.
type ledgerChecked struct {
	LiquidSystem
	t     testing.TB
	start int64
}

func (c ledgerChecked) Step(s *State, out *StepOutput) {
	c.LiquidSystem.Step(s, out)
	requireLedger(c.t, s, c.start)
}

// TestDigBesideTheSeaReadsFewCells (review focus 4, W4): the sea spreads
// into a dug coastal cell for free. The step's dirty pass reads at most 64
// distinct cells, never the sea's 271,220; the event names wb_sea on the
// cell and lists no body; the ledger moves only by the spring's 200 L.
func TestDigBesideTheSeaReadsFewCells(t *testing.T) {
	s := islandState(t)
	before := s.LiquidLedger("water")
	clearCell(t, s, coastCell)
	probe := &costProbe{LiquidSystem: LiquidSystem{countReads: true}}
	step := scheduledSteps(t, s, probe, ActionSystem{})
	var out StepOutput
	for {
		out = step()
		if s.Tick%5 == 0 {
			break
		}
	}
	if probe.cost.CellReads < 1 || probe.cost.CellReads > 64 || probe.cost.Writes != 1 {
		t.Fatalf("the step cost %+v", probe.cost)
	}
	e := flowOf(t, s, out)
	if ch := e.Changes[0]; ch.B != posOf(coastCell) || ch.From != "air" || ch.To != "water" || ch.Body == nil || *ch.Body != "wb_sea" {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	for _, ch := range e.Changes[1:] {
		if ch.From != ch.To {
			t.Fatalf("change %+v", ch)
		}
	}
	if len(e.Water.Bodies) != 0 || len(e.Water.Removed) != 0 {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	after := s.LiquidLedger("water")
	if after.SpringOut-before.SpringOut != springPerStep || after.SeaIn-before.SeaIn != springPerStep || after.SeaOut != before.SeaOut || after.InputIn != before.InputIn {
		t.Fatalf("ledger %+v → %+v", before, after)
	}
	requireIndexMatchesABuild(t, s, "the coast")
}

// costProbe is a liquid system that keeps the cost of its last step.
type costProbe struct {
	LiquidSystem
	cost liquidCost
}

func (p *costProbe) Step(s *State, out *StepOutput) {
	p.cost = p.LiquidSystem.step(s, out)
}

// The lake breach (G2, plan 5 Task 8, survey §11.3–11.7). ent_000001 wades
// in the lake at breachFeet and digs the pond_bed breachDig under the lake's
// outflow arm. The dug cell joins the lake through layer y27 only, so
// draining y27 cuts the arm off the y25 ∪ y26 main body at breachCut,
// removal 2,828 in ascending order (§11.5).
var (
	breachFeet = Cell{419, 27, 201}
	breachDig  = Cell{419, 26, 202}
	breachCut  = Cell{381, 27, 185}
	lakeAnchor = Cell{348, 25, 154}
)

// breach places ent_000001 and digs breachDig, stepping [l, ActionSystem].
func breach(t testing.TB, s *State, l System) {
	t.Helper()
	placeCreature(t, s, "ent_000001", breachFeet)
	digCell(t, s, l, "ent_000001", breachDig)
}

// lakeArm is the outflow arm on the export (§11.5): the lake's y27 cells
// that ascending drains leave connected to breachDig's column once
// breachCut has gone, 308 cells with no lake water under them.
func lakeArm(t testing.TB, s *State) map[Cell]bool {
	t.Helper()
	x := s.liquids.index
	lake := mustSlot(t, s, "wb_lake")
	cut := x.index(breachCut)
	arm := map[Cell]bool{{419, 27, 202}: true}
	queue := []Cell{{419, 27, 202}}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, f := range faces {
			n := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
			if n.Y == 27 && x.index(n) > cut && x.slotAt(n) == lake && !arm[n] {
				arm[n] = true
				queue = append(queue, n)
			}
		}
	}
	for c := range arm {
		if x.slotAt(Cell{c.X, 26, c.Z}) == lake {
			t.Fatalf("the arm cell %v has lake water under it", c)
		}
	}
	if len(arm) != 308 {
		t.Fatalf("the arm has %d cells, the survey 308", len(arm))
	}
	return arm
}

// splitsFrom lists the bodies s holds that prev did not, whose anchor was a
// cell of body id in prev: the parts a split of id formed in one step.
func splitsFrom(prev, x *liquidIndex, id contracts.WaterBodyID) []contracts.WaterBodyID {
	var out []contracts.WaterBodyID
	for _, e := range x.byID {
		if _, ok := prev.slotOf(e.id); ok {
			continue
		}
		if b := prev.slotAt(x.anchorOf(e.slot)); b != 0 && prev.idOf(b) == id {
			out = append(out, e.id)
		}
	}
	return out
}

// TestBreachOpensAWaterfall (G2, I24, I26; gate option A: the end state is
// recorded, not predicted). Step-indexed from the dig:
//   - the first flow event adds {(419,26,202), wb_river_03} to the lake's
//     falls at 5875 mm, and the second step lowers it (I24);
//   - until the cut the lake never rises, wb_river_02 and wb_river_03 stay at
//     875 and 1375 mm, and wb_river_13 never falls below 6375 mm (its pours
//     share the write budget with the lake’s y27 drain; its peak is recorded
//     in the log); wb_river_16 stays at 7875 mm on every step;
//   - the lake reaches 5500 mm or less and its 8 exported falls close;
//   - the drain splits wb_lake exactly once: the stranded part is a wb_f body
//     holding breachDig, inside the arm plus breachDig, and wb_lake keeps its
//     ID and anchor;
//   - every flow event writes at most 256 cells and touches at most 192
//     chunks, and validates;
//   - the run comes to rest, 120 water steps with no flow event, within
//     4,000 water steps of the dig.
//
// The end state goes to the log and the Task 8 report.
func TestBreachOpensAWaterfall(t *testing.T) {
	s := islandState(t)
	start := finiteLiters(s)
	arm := lakeArm(t, s)
	exported := bodyOf(t, s, "wb_lake").Falls
	if len(exported) != 8 {
		t.Fatalf("the export lists %d lake falls", len(exported))
	}
	newFall := contracts.WaterFall{At: posOf(breachDig), To: "wb_river_03"}
	breach(t, s, LiquidSystem{})

	var (
		lastFlow, cutStep, lakeSplits int
		level                         = int64(5875)
		lowest                        = level
		r13Peak                       contracts.WaterBody
	)
	for step := 1; step-lastFlow <= 120; step++ {
		if step > 4000+120 {
			t.Fatalf("no rest: the last flow event was at step %d", lastFlow)
		}
		prev := s.liquids.index.clone()
		out := stepToWater(t, s)
		requireLedger(t, s, start)
		lake := bodyOf(t, s, "wb_lake")
		if lake.Anchor != posOf(lakeAnchor) {
			t.Fatalf("step %d: the lake's anchor is %v", step, lake.Anchor)
		}
		if parts := splitsFrom(prev, s.liquids.index, "wb_lake"); len(parts) > 0 {
			lakeSplits += len(parts)
			if lakeSplits > 1 {
				t.Fatalf("step %d: wb_lake split again into %v", step, parts)
			}
			cutStep = step
			id := parts[0]
			if !strings.HasPrefix(string(id), "wb_f") {
				t.Fatalf("step %d: the stranded part is %s", step, id)
			}
			cells, _ := s.liquids.index.cellsOf(mustSlot(t, s, id))
			holdsDig := false
			for _, i := range cells {
				c := s.liquids.index.cellAt(i)
				holdsDig = holdsDig || c == breachDig
				if c != breachDig && !arm[c] {
					t.Fatalf("step %d: %s holds %v, outside the arm", step, id, c)
				}
			}
			if !holdsDig || len(cells) > len(arm)+1 {
				t.Fatalf("step %d: %s holds %d cells, the dug cell %v", step, id, len(cells), holdsDig)
			}
			if lowest > 5500 || slices.ContainsFunc(lake.Falls, func(f contracts.WaterFall) bool { return slices.Contains(exported, f) }) {
				t.Fatalf("step %d: the cut, with the lake at %d mm and falls %s", step, lowest, jsonOf(t, lake.Falls))
			}
			t.Logf("step %d (tick %d): the cut; %s holds %d cells (%d arm cells drained in the cut's step); wb_lake %s",
				step, s.Tick, id, len(cells), len(arm)+1-len(cells), jsonOf(t, lake))
			requireSplitBodiesValid(t, s, fmt.Sprintf("the cut, step %d", step))
		}
		if b := bodyOf(t, s, "wb_river_16"); b.LevelMm != 7875 {
			t.Fatalf("step %d: wb_river_16 at %d mm", step, b.LevelMm)
		}
		if cutStep == 0 || cutStep == step {
			if lake.LevelMm > level {
				t.Fatalf("step %d: the lake rose from %d to %d mm before the cut", step, level, lake.LevelMm)
			}
			for id, want := range map[contracts.WaterBodyID]int64{"wb_river_02": 875, "wb_river_03": 1375} {
				if b := bodyOf(t, s, id); b.LevelMm != want {
					t.Fatalf("step %d: %s at %d mm before the cut", step, id, b.LevelMm)
				}
			}
			r13 := bodyOf(t, s, "wb_river_13")
			if r13.LevelMm < 6375 {
				t.Fatalf("step %d: wb_river_13 fell to %d mm before the cut", step, r13.LevelMm)
			}
			if r13Peak.VolumeLiters == nil || r13.LevelMm > r13Peak.LevelMm {
				r13Peak = r13
			}
		}
		level, lowest = lake.LevelMm, min(lowest, lake.LevelMm)
		var flow *contracts.BlocksChangedEvent
		for _, d := range out.Events {
			if d.Payload.BlocksChangedEvent != nil {
				flow = flowOf(t, s, out)
			}
		}
		switch step {
		case 1:
			if flow == nil || lake.LevelMm != 5875 || len(lake.Falls) != 9 || !slices.Contains(lake.Falls, newFall) {
				t.Fatalf("step 1: the lake %s", jsonOf(t, lake))
			}
		case 2:
			if lake.LevelMm >= 5875 {
				t.Fatalf("step 2: the lake at %d mm", lake.LevelMm)
			}
		}
		if flow == nil {
			continue
		}
		lastFlow = step
		writes := 0
		for _, ch := range flow.Changes {
			if ch.From != ch.To {
				writes++
			}
		}
		if writes > 256 || len(flow.Chunks) > 192 {
			t.Fatalf("step %d: the flow event writes %d cells in %d chunks", step, writes, len(flow.Chunks))
		}
	}
	if cutStep == 0 || lakeSplits != 1 {
		t.Fatalf("the lake split %d times", lakeSplits)
	}
	if lastFlow > 4000 {
		t.Fatalf("the last flow event came %d water steps after the dig", lastFlow)
	}
	t.Logf("wb_river_13's peak before the cut: %d mm, %d L", r13Peak.LevelMm, *r13Peak.VolumeLiters)
	t.Logf("lowest lake level %d mm; at rest from step %d (the last flow event; tick %d now); nextBody %d",
		lowest, lastFlow, s.Tick, s.liquids.nextBody)
	for _, b := range s.volume.Water() {
		if b.Kind != contracts.WaterBodyKindSea {
			t.Logf("end: %s layers %v", jsonOf(t, b), nonZeroLayers(s, b.ID))
		}
	}
	requireIndexMatchesABuild(t, s, "the rest")
	requireRestores(t, s, "the rest")
}

// nonZeroLayers is body id's cells per layer, the layers that hold some.
func nonZeroLayers(s *State, id contracts.WaterBodyID) map[int]int32 {
	b, _ := s.liquids.index.slotOf(id)
	out := map[int]int32{}
	for y, n := range s.liquids.index.layers(b) {
		if n > 0 {
			out[y] = n
		}
	}
	return out
}

// TestBreachCheckpointMidDrain (G5, review focus 2): a save at the first step
// whose end leaves the lake's y27 partly drained (cells above the level
// still water), and a save at the end of the cut's step (the stranded part
// just published), each validate (RestoreVolume runs ValidateWorld), restore and
// then match every event and ledger through rest, including the final hash
// and field balances. With 64 visits a step, the save at the cut's step holds the arm's
// split genuinely pending: the lake lists seeds and no part has formed.
func TestBreachCheckpointMidDrain(t *testing.T) {
	for _, c := range []struct {
		name string
		l    LiquidSystem
	}{
		{"default", LiquidSystem{}},
		{"64 visits", LiquidSystem{limits: liquidLimits{Visits: 64}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := islandState(t)
			breach(t, s, c.l)
			systems := []System{c.l, ActionSystem{}}
			advance := scheduledSteps(t, s, systems...)
			type follower struct {
				*State
				step func() StepOutput
			}
			var followers []follower
			save := func(what string) {
				t.Helper()
				requireReachableOrPending(t, s, what)
				r := requireRestores(t, s, what)
				followers = append(followers, follower{r, scheduledSteps(t, r, systems...)})
			}
			midDrain, cut := c.l.limits.Visits != 0, false
			lastFlow := 0
			for step := 1; step-lastFlow <= 120; step++ {
				if step > 4000+120 {
					t.Fatalf("no rest: the last flow event was at step %d", lastFlow)
				}
				for {
					out := advance()
					want := eventsJSON(t, out.Events)
					for k, f := range followers {
						if got := eventsJSON(t, f.step().Events); got != want || f.LiquidLedger("water") != s.LiquidLedger("water") {
							t.Fatalf("tick %d: the run restored at save %d differs:\n%s\n%s", s.Tick, k+1, want, got)
						}
					}
					if len(out.Events) > 0 && s.Tick%5 == 0 {
						lastFlow = step
					}
					if s.Tick%5 == 0 {
						break
					}
				}
				lake := mustSlot(t, s, "wb_lake")
				if n := s.liquids.index.layers(lake)[27]; !midDrain && n > 0 && n < 3332 {
					midDrain = true
					if level := s.liquids.index.levelOf(lake); level >= s.liquids.index.bottom(27) {
						t.Fatalf("step %d: the lake at %d mm keeps y27", step, level)
					}
					save(fmt.Sprintf("mid-drain, step %d, %d y27 cells", step, n))
				}
				if !cut && s.at(breachCut) == air {
					cut = true
					w := bodyOf(t, s, "wb_lake")
					arm := s.liquids.index.slotAt(breachDig)
					// River 13 may have active pours at the cut. Check the
					// stranded water itself, independently of unrelated bodies.
					if c.l.limits.Visits != 0 && (len(w.Pending) == 0 || arm != lake) {
						t.Fatalf("step %d: arm slot %d, lake slot %d, pending %v", step, arm, lake, w.Pending)
					}
					if c.l.limits.Visits == 0 && (len(w.Pending) != 0 || arm == 0 || !formedID(s.liquids.index.idOf(arm))) {
						t.Fatalf("step %d: arm slot %d, pending %v", step, arm, w.Pending)
					}
					save(fmt.Sprintf("the cut, step %d", step))
				}
			}
			final := hash(t, s)
			for i, f := range followers {
				if hash(t, f.State) != final || f.WaterBudget() != s.WaterBudget() {
					t.Fatalf("save %d diverged by tick %d", i+1, f.Tick)
				}
			}
			if !midDrain || !cut || len(followers) != map[bool]int{true: 1, false: 2}[c.l.limits.Visits != 0] {
				t.Fatalf("saves: mid-drain %v, cut %v, %d", midDrain, cut, len(followers))
			}
		})
	}
}

func TestW3InstalledMaterials(t *testing.T) {
	b := islandBundle(t)
	if b.fields == nil {
		t.Fatal("no installed profiles")
	}
	// One isolated column per material, with the authored opening fill
	// and the same one-hour 60 mm pulse.
	m, cat := fieldTestInputs(t)
	m.Soil = b.manifest.Soil
	for i, mat := range b.manifest.Blocks.Materials {
		if mat.Category == contracts.BlockCategoryFluid || mat.Category == contracts.BlockCategoryAir {
			continue
		}
		p := b.fields.profiles[i]
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if x == 1 && y == 1 && z == 1 {
				return uint16(i)
			}
			return air
		}, nil)
		bed := Cell{1, 1, 1}
		f, ok := s.FieldAt(bed)
		if !ok || p.Material != mat.Slug {
			t.Fatalf("%s has no support or profile", mat.Slug)
		}
		var capacity, infiltration, drainage, nutrients int64
		fill := int64(500)
		var mud bool
		switch mat.Slug {
		case "loam":
			capacity, infiltration, drainage, nutrients = 130, 7500, 1500, 65
		case "gravel":
			capacity, infiltration, drainage, nutrients, fill = 20, 3250, 2500, 4, 350
		case "peat":
			capacity, infiltration, drainage, nutrients, fill = 180, 4500, 500, 75, 750
		case "grey_clay":
			capacity, infiltration, drainage, nutrients, fill = 140, 750, 250, 30, 600
		case "red_clay":
			capacity, infiltration, drainage, nutrients, fill = 110, 1500, 0, 25, 400
		case "sand", "dune_sand":
			capacity, infiltration, drainage, nutrients = 40, 5000, 5000, 10
		case "clay":
			capacity, infiltration, drainage, nutrients, mud = 120, 1000, 500, 30, true
		case "grass", "meadow_grass", "forest_floor", "autumn_floor", "glade_moss", "marsh", "dirt", "path", "tilled_soil", "pond_bed":
			capacity, infiltration, drainage, nutrients, mud = 100, 5000, 2000, 50, true
		}
		if f.HasSoil != (capacity > 0) || f.WaterML != 250*capacity*fill/1000 || f.CapacityML != 250*capacity ||
			f.Nutrients != nutrients || p.MudEligible != mud || p.CompostDose != 0 || f.GroundML != 12500 {
			t.Fatalf("opening %s: %+v, %+v", mat.Slug, f, p)
		}
		s.weather.Regions[0].HumidityPermille = 1000
		s.admitRain(contracts.WeatherRegionNorthwest, 60)
		if mat.Slug == "sand" || mat.Slug == "dune_sand" {
			// The hour-long comparison hits the storage cap. A shorter
			// window independently exercises both uncapped sand rates.
			short := s.Clone()
			requireSoilStep(t, short.exchangeSoil(millisPerHour/4))
			if got := short.WaterBudget(); got.InfiltrationML != 3750 || got.DrainageML != 1500 || got.ResidualML != 0 {
				t.Fatalf("%s after 15 minutes: %+v", mat.Slug, got)
			}
		}
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		if got := s.WaterBudget(); got.InfiltrationML != infiltration || got.DrainageML != drainage || got.ResidualML != 0 {
			t.Fatalf("%s: %+v", mat.Slug, got)
		}
	}
}
