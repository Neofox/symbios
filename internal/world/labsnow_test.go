package world

import (
	"testing"

	bt "symbios/internal/blocks/blockstest"
)

// TestLabGroundSnowAndFrost reads the snowpack of the supporting bed in whole
// millimetres of water and the zone's frozen state, as the lab probe sends
// them. A bed without snow reads zero, winter off never reads frozen, and a
// neighbouring bed's snow is its own.
func TestLabGroundSnowAndFrost(t *testing.T) {
	bed, other := Cell{2, 2, 2}, Cell{3, 2, 2}
	fill := func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 1:
			return bt.Stone
		case y == 2 && z == 2 && (x == 2 || x == 3):
			return bt.Dirt
		}
		return air
	}
	build := func(winter bool) *State {
		m, cat := fieldTestInputs(t)
		m.Climate.Winter.Enabled = winter
		m.Blocks.Volume.Origin = winterOrigin
		return liquidTestState(t, m, cat, fill, nil)
	}
	s := build(true)
	g := s.LabGroundAt(bed)
	if g.Status != "ok" || !g.HasSoil || g.SnowMM != 0 || g.Frozen {
		t.Fatalf("bare thawed ground: %+v", g)
	}
	// 101.2 mm of water: the reading is whole millimetres.
	pileSnow(t, s, bed, 25_300)
	g = s.LabGroundAt(bed)
	if g.SnowMM != 101 {
		t.Fatalf("snow %d mm, want 101", g.SnowMM)
	}
	if s.LabGroundAt(other).SnowMM != 0 {
		t.Fatal("snow read on a neighbouring bed")
	}
	zone := terrainPatch(t, s, bed).zoneAt(bed)
	zone.TempDeciC = 0
	if !s.LabGroundAt(bed).Frozen {
		t.Fatal("a zone at 0 °C reads thawed")
	}
	zone.TempDeciC = 1
	if s.LabGroundAt(bed).Frozen {
		t.Fatal("a zone above 0 °C reads frozen")
	}
	zone.TempDeciC = -40
	off := build(false)
	pileSnow(t, off, bed, 25_300)
	offZone := terrainPatch(t, off, bed).zoneAt(bed)
	offZone.TempDeciC = -40
	if g := off.LabGroundAt(bed); g.Frozen || g.SnowMM != 101 {
		t.Fatalf("winter off: frozen %v, snow %d mm", g.Frozen, g.SnowMM)
	}
	// The sample is a read: it changes no state.
	h := mustHash(t, s)
	s.LabGroundAt(bed)
	if mustHash(t, s) != h {
		t.Fatal("LabGroundAt changed its state")
	}
}
