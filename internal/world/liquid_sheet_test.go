package world

import (
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// sheetWorld is a liquidWorld (spill head 375 mm) where a pour makes a sheet
// on the land (liquids law 10), along the row z = 10:
//   - wb_s is the column (4,3,10)–(4,4,10) on the stone (4,2,10), at 2200 mm
//     (175 L), walled at y3 and y4; the stone (5,3,10) east of it is the
//     cell a test digs, which makes it a lip over (5,2,10);
//   - the terrace (5,2,10)–(6,2,10) is air at the opening over the stone of
//     y1, walled at z 9 and z 11;
//   - wb_low is the basin x 7–8, z 9–11 at y1 (6 cells at 625 mm, 187 L), so
//     the air (7,2,10) over it is the terrace's lip;
//   - with dam, (7,2,10) is stone instead, and the terrace has no lip;
//   - with puddle, (6,2,10) is the pool wb_pud at the opening, at 1152 mm
//     (38 L).
//
// Dug, wb_s keeps its head: it falls to 94 L at 1876 mm, its spill level
// rounded up to the litre, and pours the rest, 81 L, onto (5,2,10), where it
// spreads over the terrace, 162 mm deep, below the head.
func sheetWorld(t *testing.T, dam, puddle bool) *State {
	t.Helper()
	cells := map[Cell]uint16{{4, 2, 10}: bt.Stone, {4, 3, 10}: bt.Water, {4, 4, 10}: bt.Water}
	for _, c := range []Cell{{3, 3, 10}, {3, 4, 10}, {4, 3, 9}, {4, 3, 11}, {4, 4, 9}, {4, 4, 11}, {5, 3, 10}, {5, 4, 10}} {
		cells[c] = bt.Stone
	}
	for x := 5; x <= 8; x++ {
		cells[Cell{x, 2, 9}], cells[Cell{x, 2, 11}] = bt.Stone, bt.Stone
	}
	for x := 7; x <= 8; x++ {
		for z := 9; z <= 11; z++ {
			cells[Cell{x, 1, z}] = bt.Water
		}
	}
	bodies := []contracts.WaterBody{pool("wb_low", Cell{7, 1, 10}, nil, []int32{0, 6}, 625)}
	if dam {
		cells[Cell{7, 2, 10}] = bt.Stone
	}
	if puddle {
		cells[Cell{6, 2, 10}] = bt.Water
		bodies = append(bodies, pool("wb_pud", Cell{6, 2, 10}, nil, []int32{0, 0, 1}, 1152))
	}
	bodies = append(bodies, pool("wb_s", Cell{4, 3, 10}, nil, []int32{0, 0, 0, 1, 1}, 2200))
	return liquidWorld(t, cells, bodies)
}

// formedBodies is the IDs of the bodies the liquid step formed.
func formedBodies(s *State) []contracts.WaterBodyID {
	var out []contracts.WaterBodyID
	for _, b := range s.volume.Water() {
		if strings.HasPrefix(string(b.ID), "wb_f") {
			out = append(out, b.ID)
		}
	}
	return out
}

func stepWater(t *testing.T, s *State, steps int) {
	t.Helper()
	for range steps {
		stepToWater(t, s)
	}
}

// TestLandSheetPoursOffItsLip (liquids law 10): water wb_s pours onto dry
// ground forms a sheet one layer deep in cells that were air at the opening.
// Its spill head is none: from its lip over wb_low it pours everything above
// the lip's layer bottom, so it empties into wb_low, which ends with all
// 81 L. wb_s, water at the opening, keeps its head.
func TestLandSheetPoursOffItsLip(t *testing.T) {
	s := sheetWorld(t, false, false)
	start, low := finiteLiters(s), litersOf(t, s, "wb_low")
	clearCell(t, s, Cell{5, 3, 10})
	stepWater(t, s, 20)
	if b := bodyOf(t, s, "wb_s"); b.LevelMm != 1876 || *b.VolumeLiters != 94 {
		t.Fatalf("wb_s ends at %d mm, want 94 L at its spill level", b.LevelMm)
	}
	if f := formedBodies(s); len(f) != 0 {
		t.Fatalf("the sheet still stands: %v", f)
	}
	for _, c := range []Cell{{5, 2, 10}, {6, 2, 10}} {
		if s.volume.At(c.X, c.Y, c.Z) != air {
			t.Fatalf("%v is still water", c)
		}
	}
	if got, want := litersOf(t, s, "wb_low"), start-litersOf(t, s, "wb_s"); got != want || got != low+81 {
		t.Fatalf("wb_low holds %d L, want %d (%d + 81)", got, want, low)
	}
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the sheet's pour")
	requireRestores(t, s, "the sheet's pour")
}

// TestSheetWithOpeningWaterKeepsItsHead (the all-or-nothing ruling): the
// pour lands beside wb_pud, water at the opening at the terrace's lip, and
// merges into it. One of the merged body's cells held water at the opening,
// so it keeps its 375 mm head and holds every litre: nothing reaches wb_low.
func TestSheetWithOpeningWaterKeepsItsHead(t *testing.T) {
	s := sheetWorld(t, false, true)
	start, low, pud := finiteLiters(s), litersOf(t, s, "wb_low"), litersOf(t, s, "wb_pud")
	clearCell(t, s, Cell{5, 3, 10})
	stepWater(t, s, 20)
	if f := formedBodies(s); len(f) != 0 {
		t.Fatalf("formed bodies %v, want the pour merged into wb_pud", f)
	}
	if got := litersOf(t, s, "wb_low"); got != low {
		t.Fatalf("wb_low holds %d L, want %d: the mixed sheet poured", got, low)
	}
	requirePool(t, s, "wb_pud", pud+81, 1238, map[int]int32{2: 2})
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the mixed sheet")
	requireRestores(t, s, "the mixed sheet")
}

// TestFrozenLandSheetPours (law 9 with law 10): behind a dam the sheet has
// no lip and stands. Frozen, then given a lip by digging the dam, it pours
// everything above the lip's layer bottom, as a frozen pool's water keeps
// flowing beneath its ice.
func TestFrozenLandSheetPours(t *testing.T) {
	s := sheetWorld(t, true, false)
	start, low := finiteLiters(s), litersOf(t, s, "wb_low")
	clearCell(t, s, Cell{5, 3, 10})
	stepWater(t, s, 10)
	f := formedBodies(s)
	if len(f) != 1 {
		t.Fatalf("formed bodies %v, want the sheet behind the dam", f)
	}
	requirePool(t, s, f[0], 81, 1162, map[int]int32{2: 2})
	s.liquids.Ice = []bodyIce{{Body: f[0], Frozen: true}}
	clearCell(t, s, Cell{7, 2, 10})
	stepWater(t, s, 10)
	if got := formedBodies(s); len(got) != 0 {
		t.Fatalf("the frozen sheet still stands: %v", got)
	}
	if got := litersOf(t, s, "wb_low"); got != low+81 {
		t.Fatalf("wb_low holds %d L, want %d", got, low+81)
	}
	if len(s.liquids.Ice) != 0 {
		t.Fatalf("ice left for a removed body: %+v", s.liquids.Ice)
	}
	requireLedger(t, s, start)
	requireIndexMatchesABuild(t, s, "the frozen sheet's pour")
	requireRestores(t, s, "the frozen sheet's pour")
}

// TestLandSheetClass pins which bodies are land sheets (law 10): water put
// in cells the way the liquid step puts it, in a world whose ground is the
// stone of y1, with one more stone at (12,2,10), and whose pool wb_o, at
// (20,2,20), held water at the opening.
// Only a finite body whose cells all lie in one layer, every one air at the
// opening, is one; a single cell otherwise keeps the whole body's head.
func TestLandSheetClass(t *testing.T) {
	for _, tc := range []struct {
		name  string
		id    contracts.WaterBodyID
		kind  contracts.WaterBodyKind
		cells []Cell
		want  bool
	}{
		{"one layer on the ground", "wb_f000001", contracts.WaterBodyKindPool, []Cell{{10, 2, 10}, {11, 2, 10}}, true},
		{"a named body on the ground", "wb_x", contracts.WaterBodyKindPool, []Cell{{10, 2, 10}}, true},
		{"two layers", "wb_f000001", contracts.WaterBodyKindPool, []Cell{{10, 2, 10}, {10, 3, 10}}, false},
		{"in cells dug from the ground", "wb_f000001", contracts.WaterBodyKindPool, []Cell{{10, 1, 10}, {11, 1, 10}}, false},
		{"one cell dug from a stone", "wb_f000001", contracts.WaterBodyKindPool, []Cell{{10, 2, 10}, {11, 2, 10}, {12, 2, 10}}, false},
		{"spread from opening water", "wb_o", contracts.WaterBodyKindPool, []Cell{{21, 2, 20}}, false},
		{"a sea on the ground", "wb_sea", contracts.WaterBodyKindSea, []Cell{{10, 2, 10}}, false},
		{"a spring on the ground", "wb_spring", contracts.WaterBodyKindSpring, []Cell{{10, 2, 10}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := liquidWorld(t, map[Cell]uint16{{20, 2, 20}: bt.Water, {12, 2, 10}: bt.Stone}, []contracts.WaterBody{
				pool("wb_o", Cell{20, 2, 20}, nil, []int32{0, 0, 1}, 1152),
			})
			x := s.liquids.index
			b, ok := x.slotOf(tc.id)
			if !ok {
				b = x.addBody(tc.id, tc.kind, bt.Water, 1200, 1, tc.cells[0])
			}
			for _, c := range tc.cells {
				if !s.volume.Set(c.X, c.Y, c.Z, bt.Water) {
					t.Fatalf("volume write at %v", c)
				}
				x.setSlot(c, b)
			}
			if got := s.landSheet(b); got != tc.want {
				t.Fatalf("landSheet = %v, want %v", got, tc.want)
			}
			if got, want := s.spillHead(b, 375), map[bool]int64{true: 0, false: 375}[tc.want]; got != want {
				t.Fatalf("spillHead = %d, want %d", got, want)
			}
		})
	}
}
