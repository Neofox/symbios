package world

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

// The island's water under phase 3 (plan 5, Task 6): the enclosed pit under
// wb_river_11 (W5), the pond breach (G3), conservation (G4) and a dig by the
// sea (review focus 4). Digs are made by ent_000001, placed at the feet cell
// each scenario names.

// coastCell is the first sand cell at y16 face-adjacent to sea water scanning
// x ascending at z = 256. It was found once, by a scan of the island export,
// and is pinned here: it touches the sea at (474,16,255) and stands on sand.
var coastCell = Cell{474, 16, 256}

// enclosedPit places ent_000001 at (395,26,166), wading in wb_river_11, and
// digs the pond_bed (394,25,166) above a sealed cavity under the pool.
func enclosedPit(t testing.TB, s *State, l System) {
	t.Helper()
	placeCreature(t, s, "ent_000001", Cell{395, 26, 166})
	seedPit(t, s, workCommand(s, "cmd_dig394024166000000", digAction(394, 24, 166)))
	digCell(t, s, l, "ent_000001", Cell{394, 25, 166})
}

// TestEnclosedPitKeepsTheNamedPool (W5, I8, review focus 5): the dug bed cell
// is a lip of wb_river_11 over the pit. Its pour forms a wb_f body that
// outranks the pool, claims the lip, spreads into it and merges back in the
// same step: wb_river_11 keeps its ID and anchor and its 27,000 L over
// 24:1, 25:169, 26:192, at 5120 mm. No wb_f body is published. The lake's
// spill then refills it to 5125 mm in two steps.
func TestEnclosedPitKeepsTheNamedPool(t *testing.T) {
	s := islandState(t)
	start := finiteLiters(s)
	anchor := bodyOf(t, s, "wb_river_11").Anchor
	enclosedPit(t, s, LiquidSystem{})
	e := flowOf(t, s, stepToWater(t, s))
	requirePool(t, s, "wb_river_11", 27000, 5120, map[int]int32{24: 1, 25: 169, 26: 192})
	if got := bodyOf(t, s, "wb_river_11").Anchor; got != anchor {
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
		if ch.Body != nil && *ch.Body != "wb_river_11" {
			t.Fatalf("change %+v names %s", ch, *ch.Body)
		}
	}
	if s.liquids.nextBody != 2 || len(s.volume.Water()) != 37 {
		t.Fatalf("next body %d, bodies %d", s.liquids.nextBody, len(s.volume.Water()))
	}
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the enclosed pit")
	stepToWater(t, s)
	stepToWater(t, s)
	if b := bodyOf(t, s, "wb_river_11"); b.LevelMm != 5125 {
		t.Fatalf("two steps later wb_river_11 is at %d mm", b.LevelMm)
	}
	requireLedger(t, s, start)
}

// TestPondBreach (G3): digging the bank (285,20,266) from (284,21,266) gives
// the pond's bottom layer 65 cells; digging the bed (286,19,266) under it
// from (286,21,265) on a fresh island gives it a y19 cell. Either way the
// pond keeps 13,125 L, at 2622 mm.
func TestPondBreach(t *testing.T) {
	t.Run("bank", func(t *testing.T) {
		s := islandState(t)
		placeCreature(t, s, "ent_000001", Cell{284, 21, 266})
		digCell(t, s, LiquidSystem{}, "ent_000001", Cell{285, 20, 266})
		e := flowOf(t, s, stepToWater(t, s))
		if ch := e.Changes[0]; ch.B != blockPos(285, 20, 266) || ch.Body == nil || *ch.Body != "wb_pond" {
			t.Fatalf("changes %s", jsonOf(t, e.Changes))
		}
		requirePool(t, s, "wb_pond", 13125, 2622, map[int]int32{20: 65, 21: 164})
		requireIndexMatchesABuild(t, s, "the bank")
		noBlocksChanged(t, stepToWater(t, s))
	})
	t.Run("bed", func(t *testing.T) {
		s := islandState(t)
		placeCreature(t, s, "ent_000001", Cell{286, 21, 265})
		digCell(t, s, LiquidSystem{}, "ent_000001", Cell{286, 19, 266})
		flowOf(t, s, stepToWater(t, s))
		requirePool(t, s, "wb_pond", 13125, 2622, map[int]int32{19: 1, 20: 64, 21: 164})
		requireIndexMatchesABuild(t, s, "the bed")
		noBlocksChanged(t, stepToWater(t, s))
	})
}

// TestWaterIsConserved (G4): W4's identity holds after every tick of the
// pond breach, the enclosed pit and the lake breach to rest, digs included.
func TestWaterIsConserved(t *testing.T) {
	for _, c := range []struct {
		name  string
		open  func(testing.TB, *State, System)
		ticks int
	}{
		{"pond bank", func(t testing.TB, s *State, l System) {
			placeCreature(t, s, "ent_000001", Cell{284, 21, 266})
			digCell(t, s, l, "ent_000001", Cell{285, 20, 266})
		}, 50},
		{"enclosed pit", enclosedPit, 50},
		// G2 to rest: the probe-measured last flow is 663 water steps after
		// the dig; 4,000 ticks cover it with 120 quiet steps to spare.
		{"lake breach", breach, 4000},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := islandState(t)
			checked := ledgerChecked{t: t, start: finiteLiters(s)}
			c.open(t, s, checked)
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
// distinct cells, never the sea's 271,896; the event names wb_sea on the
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

// The lake breach (G2, plan 5 Task 8, survey §11.3–11.7). ent_000001 stands
// on the lake's east bank at breachFeet and digs the pond_bed breachDig under
// the lake's fall cell breachCut, beside wb_river_11's water. The lake takes
// wb_river_11 in the first step and drains through the river's falls into
// wb_river_08. The dug cell joins the lake through layer y27 only, at
// breachCut, so draining y27 cuts the river's cells and the dug cell, the
// arm, off the lake again.
var (
	breachFeet = Cell{394, 28, 165}
	breachDig  = Cell{393, 26, 168}
	breachCut  = Cell{393, 27, 168}
	lakeAnchor = Cell{348, 25, 154}
)

// breach places ent_000001 and digs breachDig, stepping [l, ActionSystem].
func breach(t testing.TB, s *State, l System) {
	t.Helper()
	placeCreature(t, s, "ent_000001", breachFeet)
	digCell(t, s, l, "ent_000001", breachDig)
}

// lakeArm is the arm on the export: wb_river_11's 360 cells, one of them
// beside breachDig. The dug cell's only lake neighbour is breachCut, above it.
func lakeArm(t testing.TB, s *State) map[Cell]bool {
	t.Helper()
	x := s.liquids.index
	lake := mustSlot(t, s, "wb_lake")
	cells, _ := x.cellsOf(mustSlot(t, s, "wb_river_11"))
	arm := map[Cell]bool{}
	for _, i := range cells {
		arm[x.cellAt(i)] = true
	}
	beside := false
	for _, f := range faces {
		n := Cell{breachDig.X + f.X, breachDig.Y + f.Y, breachDig.Z + f.Z}
		if (x.slotAt(n) == lake) != (n == breachCut) {
			t.Fatalf("the dug cell's neighbour %v is lake %v", n, x.slotAt(n) == lake)
		}
		beside = beside || arm[n]
	}
	if len(arm) != 360 || !beside {
		t.Fatalf("the arm has %d cells, beside the dug cell %v", len(arm), beside)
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
//   - the first flow event merges wb_river_11 into the lake, which takes the
//     river's 6 falls into wb_river_08 at 5602 mm, and the second step lowers
//     it (I24);
//   - until the cut the lake never rises, wb_river_08 never falls below its
//     3625 mm spill level (the lake pours more than its 4 lips pass on; its
//     peak is recorded in the log), the rivers downstream of wb_river_08
//     never fall below theirs (its overflow spreads onto the bank as a land
//     sheet, which pours off its lip into them under liquids law 10), every
//     other exported body but the lake and wb_river_11 keeps its level, and
//     wb_river_16 stays at 7625 mm on every step;
//   - the lake reaches 5500 mm or less and its 6 exported falls close;
//   - the drain splits wb_lake twice: first a y26 basin by the spring that
//     only y27 joined to the rest, then the arm, a wb_f body holding
//     breachDig, inside the arm plus breachDig; wb_lake keeps its ID and
//     anchor;
//   - every flow event writes at most 256 cells and touches at most 192
//     chunks, and validates;
//   - the run comes to rest, 120 water steps with no flow event, within
//     4,000 water steps of the dig.
//
// The end state goes to the log.
func TestBreachOpensAWaterfall(t *testing.T) {
	s := islandState(t)
	start := finiteLiters(s)
	arm := lakeArm(t, s)
	exported := bodyOf(t, s, "wb_lake").Falls
	if len(exported) != 6 {
		t.Fatalf("the export lists %d lake falls", len(exported))
	}
	lakeCells := map[Cell]bool{}
	cells, _ := s.liquids.index.cellsOf(mustSlot(t, s, "wb_lake"))
	for _, i := range cells {
		lakeCells[s.liquids.index.cellAt(i)] = true
	}
	newFall := contracts.WaterFall{At: blockPos(425, 26, 166), To: "wb_river_08"}
	downstream := map[contracts.WaterBodyID]bool{}
	for id := contracts.WaterBodyID("wb_river_08"); ; {
		var next contracts.WaterBodyID
		for _, b := range s.bundle.start.Water() {
			if b.ID == id && len(b.Falls) > 0 {
				next = b.Falls[0].To
			}
		}
		if next == "" || next == "wb_sea" || downstream[next] {
			break
		}
		downstream[next], id = true, next
	}
	if !downstream["wb_river_07"] || !downstream["wb_river_05"] {
		t.Fatalf("downstream of wb_river_08: %v", downstream)
	}
	breach(t, s, LiquidSystem{})

	var (
		lastFlow, basinStep, cutStep, lakeSplits int
		level                                    = int64(5625)
		lowest                                   = level
		r08Peak                                  contracts.WaterBody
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
		for _, id := range splitsFrom(prev, s.liquids.index, "wb_lake") {
			if lakeSplits++; lakeSplits > 2 {
				t.Fatalf("step %d: wb_lake split again into %s", step, id)
			}
			if !strings.HasPrefix(string(id), "wb_f") {
				t.Fatalf("step %d: the stranded part is %s", step, id)
			}
			cells, _ := s.liquids.index.cellsOf(mustSlot(t, s, id))
			holdsDig := slices.ContainsFunc(cells, func(i int32) bool { return s.liquids.index.cellAt(i) == breachDig })
			for _, i := range cells {
				c := s.liquids.index.cellAt(i)
				if holdsDig && c != breachDig && !arm[c] {
					t.Fatalf("step %d: %s holds %v, outside the arm", step, id, c)
				}
				if !holdsDig && (c.Y != 26 || !lakeCells[c]) {
					t.Fatalf("step %d: %s holds %v, outside the lake's y26", step, id, c)
				}
			}
			if !holdsDig {
				if basinStep != 0 || cutStep != 0 {
					t.Fatalf("step %d: %s splits off after the basin or the cut", step, id)
				}
				basinStep = step
				t.Logf("step %d (tick %d): %s, a y26 basin of %d cells, leaves the lake at %d mm", step, s.Tick, id, len(cells), lake.LevelMm)
				continue
			}
			cutStep = step
			if len(cells) > len(arm)+1 {
				t.Fatalf("step %d: %s holds %d cells", step, id, len(cells))
			}
			if lowest > 5500 || slices.ContainsFunc(lake.Falls, func(f contracts.WaterFall) bool { return slices.Contains(exported, f) }) {
				t.Fatalf("step %d: the cut, with the lake at %d mm and falls %s", step, lowest, jsonOf(t, lake.Falls))
			}
			t.Logf("step %d (tick %d): the cut; %s holds %d cells (%d arm cells drained in the cut's step); wb_lake %s",
				step, s.Tick, id, len(cells), len(arm)+1-len(cells), jsonOf(t, lake))
			requireSplitBodiesValid(t, s, fmt.Sprintf("the cut, step %d", step))
		}
		if b := bodyOf(t, s, "wb_river_16"); b.LevelMm != 7625 {
			t.Fatalf("step %d: wb_river_16 at %d mm", step, b.LevelMm)
		}
		if cutStep == 0 || cutStep == step {
			if lake.LevelMm > level {
				t.Fatalf("step %d: the lake rose from %d to %d mm before the cut", step, level, lake.LevelMm)
			}
			for _, b := range s.bundle.start.Water() {
				if b.ID == "wb_lake" || b.ID == "wb_river_11" || b.ID == "wb_river_08" {
					continue
				}
				if got := bodyOf(t, s, b.ID); got.LevelMm != b.LevelMm && !(downstream[b.ID] && got.LevelMm > b.LevelMm) {
					t.Fatalf("step %d: %s at %d mm before the cut", step, b.ID, got.LevelMm)
				}
			}
			r08 := bodyOf(t, s, "wb_river_08")
			if r08.LevelMm < 3625 {
				t.Fatalf("step %d: wb_river_08 fell to %d mm before the cut", step, r08.LevelMm)
			}
			if r08Peak.VolumeLiters == nil || r08.LevelMm > r08Peak.LevelMm {
				r08Peak = r08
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
			if flow == nil || lake.LevelMm != 5602 || len(lake.Falls) != 6 || !slices.Contains(lake.Falls, newFall) {
				t.Fatalf("step 1: the lake %s", jsonOf(t, lake))
			}
			if _, ok := s.liquids.index.slotOf("wb_river_11"); ok || !slices.Contains(flow.Water.Removed, "wb_river_11") {
				t.Fatalf("step 1: wb_river_11 stays; removed %v", flow.Water.Removed)
			}
		case 2:
			if lake.LevelMm >= 5602 {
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
	if basinStep == 0 || cutStep == 0 || lakeSplits != 2 {
		t.Fatalf("the lake split %d times: the basin at step %d, the cut at step %d", lakeSplits, basinStep, cutStep)
	}
	if lastFlow > 4000 {
		t.Fatalf("the last flow event came %d water steps after the dig", lastFlow)
	}
	t.Logf("wb_river_08's peak before the cut: %d mm, %d L", r08Peak.LevelMm, *r08Peak.VolumeLiters)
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
				if n := s.liquids.index.layers(lake)[27]; !midDrain && n > 0 && n < 3184 {
					midDrain = true
					// A cell counts only below the level (countsAt): at
					// 5500 mm y27 holds nothing and drains.
					if level := s.liquids.index.levelOf(lake); level > s.liquids.index.bottom(27) {
						t.Fatalf("step %d: the lake at %d mm keeps y27", step, level)
					}
					save(fmt.Sprintf("mid-drain, step %d, %d y27 cells", step, n))
				}
				if !cut && s.at(breachCut) == air {
					cut = true
					w := bodyOf(t, s, "wb_lake")
					arm := s.liquids.index.slotAt(breachDig)
					// The spring may have active pours at the cut. Check the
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
		case "compost":
			capacity, infiltration, drainage, nutrients, fill = 140, 7500, 1250, 100, 500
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
