package main

import (
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// lotGate names the first settleGrowth gate holding a lot, then splits the
// lots that pass every bed gate by the kernel's own habitat test, and
// bedHolds tests each bed condition on its own, so a wet bed still shows
// whether it is also cold.
func TestLotGate(t *testing.T) {
	sp := c.SpeciesProfile{FloodDepthMm: 125, Stages: []c.StageProfile{{
		Stage: "seed", DurationMs: 21_600_000,
		MinLightPermille: 180, MaxLightPermille: 1000,
		MinMoisturePermille: 200, MaxMoisturePermille: 900,
		MinTemperatureDeciC: 120, MaxTemperatureDeciC: 320,
	}}}
	bed := func(fill, deciC, light int64) world.LabGround {
		var g world.LabGround
		g.HasSoil, g.CapacityML, g.WaterML, g.TempDeciC, g.LightPermille = true, 1000, fill, deciC, light
		return g
	}
	whole := seasonLot{SuitableMS: 21_600_000}
	gate := func(name string) int { return slices.Index(lotGates, name) }
	for _, tc := range []struct {
		name     string
		lot      seasonLot
		ground   world.LabGround
		occupied bool
		habitat  bool
		want     string
		holds    [4]bool // dry, wet, cold, hot
	}{
		{"no soil", whole, world.LabGround{}, false, true, "nosoil", [4]bool{}},
		{"flood", whole, func() world.LabGround { g := bed(500, 150, 700); g.DepthMM = 125; return g }(), false, true, "flood", [4]bool{}},
		{"dark", whole, bed(500, 150, 100), false, true, "dark", [4]bool{}},
		{"dry", whole, bed(150, 150, 700), false, true, "dry", [4]bool{true, false, false, false}},
		{"wet and cold", whole, bed(950, 50, 700), false, true, "wet", [4]bool{false, true, true, false}},
		{"cold", whole, bed(500, 119, 700), false, true, "cold", [4]bool{false, false, true, false}},
		{"hot", whole, bed(500, 321, 700), false, true, "hot", [4]bool{false, false, false, true}},
		{"accruing", seasonLot{SuitableMS: 300_000}, bed(500, 150, 700), false, true, "accruing", [4]bool{}},
		{"occupied", whole, bed(500, 150, 700), true, true, "occupied", [4]bool{}},
		{"blocked", whole, bed(500, 150, 700), false, false, "blocked", [4]bool{}},
		{"ready", whole, bed(500, 150, 700), false, true, "ready", [4]bool{}},
	} {
		if got := lotGate(sp, tc.lot, tc.ground, tc.occupied, tc.habitat); got != gate(tc.want) {
			t.Errorf("%s: gate %d, want %s", tc.name, got, tc.want)
		}
		if got := bedHolds(sp.Stages[0], tc.ground); tc.ground.HasSoil && got != tc.holds {
			t.Errorf("%s: holds %v, want %v", tc.name, got, tc.holds)
		}
	}
}
