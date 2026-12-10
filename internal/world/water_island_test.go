package world

import (
	"strings"
	"testing"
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
// pond breach and the enclosed pit, digs included.
func TestWaterIsConserved(t *testing.T) {
	for _, c := range []struct {
		name string
		feet Cell
		digs []Cell
	}{
		{"pond bank", Cell{277, 16, 266}, []Cell{{277, 16, 265}}},
		{"enclosed pit", Cell{269, 28, 114}, []Cell{{268, 26, 114}, {268, 27, 114}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := islandState(t)
			checked := ledgerChecked{t: t, start: finiteLiters(s)}
			placeCreature(t, s, "ent_000001", c.feet)
			for _, d := range c.digs {
				digCell(t, s, checked, "ent_000001", d)
			}
			for range 50 {
				s.Step([]System{checked, ActionSystem{}})
			}
			if s.LiquidLedger("water").SpringOut == 0 {
				t.Fatal("the spring never ran")
			}
		})
	}
}

// ledgerChecked is the liquid system followed by the ledger identity.
type ledgerChecked struct {
	t     testing.TB
	start int64
}

func (ledgerChecked) Name() string { return "liquids" }
func (c ledgerChecked) Step(s *State, out *StepOutput) {
	LiquidSystem{}.Step(s, out)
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
	probe := &costProbe{l: LiquidSystem{countReads: true}}
	var out StepOutput
	for {
		out = s.Step([]System{probe, ActionSystem{}})
		if s.Tick%5 == 0 {
			break
		}
	}
	t.Logf("the step cost %+v", probe.cost)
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
	l    LiquidSystem
	cost liquidCost
}

func (p *costProbe) Name() string { return p.l.Name() }
func (p *costProbe) Step(s *State, out *StepOutput) {
	if c := p.l.step(s, out); s.Tick%5 == 0 {
		p.cost = c
	}
}
