package main

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

// trapLand builds a 16 x 16 plain whose column tops come from height, with a
// two-column sea at x < 2 over a floor of top 1. The pool, when given, is a
// 2 x 2 body at (8,8) whose floor top is 2.
func trapLand(t *testing.T, height func(x, z int) int, pool bool) (*terrain, []contracts.WaterBody) {
	t.Helper()
	l, err := newTerrain("traps", 16, 16, contracts.Vec3{X: -4, Y: -2, Z: -4})
	if err != nil {
		t.Fatal(err)
	}
	for z := range 16 {
		for x := range 16 {
			h := 1
			if x >= 2 {
				h = height(x, z)
			}
			if pool && x >= 8 && x <= 9 && z >= 8 && z <= 9 {
				h = 2
			}
			l.column(x, h, z, "stone")
		}
	}
	l.water("wb_sea", contracts.WaterBodyKindSea, 0, 2, 0, 2, 16, 100)
	if pool {
		l.water("wb_pool", contracts.WaterBodyKindPool, 8, 3, 8, 2, 2, 500)
	}
	if l.err != nil {
		t.Fatal(l.err)
	}
	return l, l.start.Water
}

func TestTrapsFlagPit(t *testing.T) {
	l, bodies := trapLand(t, func(x, z int) int {
		if x == 8 && z == 8 {
			return 3 // one block below the plain
		}
		return 4
	}, false)
	r := findTraps(l.volume, bodies)
	if !slices.Equal(r.Columns, [][2]int{{8, 8}}) || len(r.Pools) != 0 {
		t.Fatalf("report = %+v", r)
	}
	if untrappedLand(l.volume, bodies)[[2]int{8, 8}] {
		t.Fatal("pit counted as untrapped land")
	}
}

func TestTrapsClosedHollow(t *testing.T) {
	l, bodies := trapLand(t, func(x, z int) int {
		if x >= 7 && x <= 9 && z >= 7 && z <= 9 {
			return 2
		}
		return 5
	}, false)
	r := findTraps(l.volume, bodies)
	if len(r.Columns) != 9 || r.Columns[0] != [2]int{7, 7} || r.Columns[8] != [2]int{9, 9} {
		t.Fatalf("columns = %v", r.Columns)
	}
	if again := findTraps(l.volume, bodies); !slices.Equal(again.Columns, r.Columns) {
		t.Fatal("report changed between runs")
	}
}

func TestTrapsStoneRim(t *testing.T) {
	// A stone ridge rings a low pit on a slope to the sea. The ridge is stone
	// only, so its top counts, and the pit is trapped until a ridge column
	// drops to the plain.
	ridge := func(notch int) func(x, z int) int {
		return func(x, z int) int {
			switch {
			case x == 8 && z == 8:
				return 3
			case x >= 7 && x <= 9 && z >= 7 && z <= 9:
				if x == 7 && z == 8 {
					return notch
				}
				return 5
			}
			return 3
		}
	}
	l, bodies := trapLand(t, ridge(5), false)
	if r := findTraps(l.volume, bodies); !slices.Equal(r.Columns, [][2]int{{8, 8}}) {
		t.Fatalf("closed ridge: columns = %v", r.Columns)
	}
	l, bodies = trapLand(t, ridge(3), false)
	if r := findTraps(l.volume, bodies); len(r.Columns) != 0 {
		t.Fatalf("notched ridge: columns = %v", r.Columns)
	}
}

func TestTrapsPoolNotch(t *testing.T) {
	// The plain is 6 high. A channel at height ch joins the pool's west rim
	// column (7,8) to the sea.
	channel := func(ch int) func(x, z int) int {
		return func(x, z int) int {
			if z == 8 && x <= 7 {
				return ch
			}
			return 6
		}
	}
	l, bodies := trapLand(t, channel(6), true)
	r := findTraps(l.volume, bodies)
	if len(r.Columns) != 0 || len(r.Pools) != 1 || r.Pools[0] != (poolTrap{Body: "wb_pool", OutletY: 6, BankY: 6}) {
		t.Fatalf("notch level with the bank: %+v", r)
	}
	l, bodies = trapLand(t, channel(5), true)
	if r = findTraps(l.volume, bodies); len(r.Columns) != 0 || len(r.Pools) != 0 {
		t.Fatalf("notch one layer below: %+v", r)
	}
	land := untrappedLand(l.volume, bodies)
	if land[[2]int{0, 0}] || land[[2]int{8, 8}] || !land[[2]int{7, 8}] || !land[[2]int{12, 12}] {
		t.Fatal("untrappedLand includes water columns or omits land")
	}
}

func TestTrapsOpenSlope(t *testing.T) {
	l, bodies := trapLand(t, func(x, z int) int { return 2 + x/2 }, false)
	if r := findTraps(l.volume, bodies); len(r.Columns) != 0 || len(r.Pools) != 0 || r.NoSea {
		t.Fatalf("report = %+v", r)
	}
	if n := len(untrappedLand(l.volume, bodies)); n != 14*16 {
		t.Fatalf("untrapped land = %d columns, want %d", n, 14*16)
	}
}

func TestTrapsNoSea(t *testing.T) {
	l, bodies := trapLand(t, func(x, z int) int { return 4 }, false)
	if r := findTraps(l.volume, bodies[:0]); !r.NoSea || r.clean() {
		t.Fatalf("report = %+v", r)
	}
}

// A notch two columns wide, one layer below the bank, drains the pool.
func TestTrapsWideNotch(t *testing.T) {
	l, bodies := trapLand(t, func(x, z int) int {
		if (z == 8 || z == 9) && x <= 7 {
			return 5
		}
		return 6
	}, true)
	if r := findTraps(l.volume, bodies); len(r.Columns) != 0 || len(r.Pools) != 0 {
		t.Fatalf("wide notch: %+v", r)
	}
}

// Two unconnected rim columns at the lowest level leave no notch below a bank.
func TestTrapsTwoSeparateLows(t *testing.T) {
	l, bodies := trapLand(t, func(x, z int) int {
		if (z == 8 && x <= 7) || (x == 10 && z == 9) {
			return 5
		}
		return 6
	}, true)
	r := findTraps(l.volume, bodies)
	if len(r.Pools) != 1 || r.Pools[0] != (poolTrap{Body: "wb_pool", OutletY: 5, BankY: 5}) {
		t.Fatalf("separate lows: %+v", r)
	}
}

// walledPit is the plain of top 2 with a ring of walls of top 6 round a
// 3 × 3 floor of top 2 at x, z 7–9. The ring's east column (10, 8) is a
// doorway under a lintel: ground up to sill, air above it through layer 4,
// stone at 5 and 6. With roof, a slab at layer 7 covers the floor's rows z 7
// and 8, and row z 9 stays open to the sky.
func walledPit(t *testing.T, sill int, roof bool) (*terrain, []contracts.WaterBody) {
	t.Helper()
	ring := func(x, z int) bool {
		return x >= 6 && x <= 10 && z >= 6 && z <= 10 && (x == 6 || x == 10 || z == 6 || z == 10)
	}
	l, bodies := trapLand(t, func(x, z int) int {
		if ring(x, z) {
			return 6
		}
		return 2
	}, false)
	for y := sill + 1; y <= 4; y++ {
		l.set(10, y, 8, "air")
	}
	if roof {
		for z := 7; z <= 8; z++ {
			for x := 7; x <= 9; x++ {
				l.set(x, 7, z, "stone")
			}
		}
	}
	if l.err != nil {
		t.Fatal(l.err)
	}
	return l, bodies
}

// Water on a walled floor leaves through a doorway at the floor's level,
// although a lintel over the doorway closes the ring column by column.
func TestTrapsDoorwayUnderLintel(t *testing.T) {
	l, bodies := walledPit(t, 2, false)
	if r := findTraps(l.volume, bodies); len(r.Columns) != 0 || len(r.Pools) != 0 {
		t.Fatalf("doorway at the floor: %+v", r)
	}
	if land := untrappedLand(l.volume, bodies); !land[[2]int{8, 8}] || !land[[2]int{10, 8}] {
		t.Fatal("the floor or the doorway counted as trapped land")
	}
	// A sill one layer above the floor closes the pit, overhang or not.
	l, bodies = walledPit(t, 3, false)
	if r := findTraps(l.volume, bodies); len(r.Columns) != 9 || r.Columns[0] != [2]int{7, 7} || r.Columns[8] != [2]int{9, 9} {
		t.Fatalf("doorway above the floor: columns = %v", r.Columns)
	}
}

// A pit under a roof, closed at its floor's level, still fails where the sky
// reaches its floor; with a doorway at the floor's level it drains.
func TestTrapsRoofedClosedPit(t *testing.T) {
	l, bodies := walledPit(t, 3, true)
	if r := findTraps(l.volume, bodies); !slices.Equal(r.Columns, [][2]int{{7, 9}, {8, 9}, {9, 9}}) {
		t.Fatalf("roofed, closed: columns = %v", r.Columns)
	}
	l, bodies = walledPit(t, 2, true)
	if r := findTraps(l.volume, bodies); len(r.Columns) != 0 {
		t.Fatalf("roofed, open at the floor: columns = %v", r.Columns)
	}
}
