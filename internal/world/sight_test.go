package world

import (
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func TestW3Occlusion(t *testing.T) {
	// Feet at (15,3,8). The closer western bush, litter and two soils
	// lie behind a wall. The two further loam beds are exactly tied.
	var plants []contracts.Entity
	for _, b := range []struct {
		id contracts.EntityID
		x  int
	}{{"ent_east", 20}, {"ent_west", 12}} {
		plants = append(plants, contracts.Entity{ID: b.id, Kind: contracts.EntityKindFlora, AssetID: "flora.berry_bush",
			Transform: contracts.Transform{Position: feetCentre(Cell{b.x, 3, 8})}})
	}
	s := soilEditWithPlants(t, 500, map[Cell]contracts.BlockMaterialSlug{
		{12, 2, 8}: "loam", {12, 2, 9}: "peat",
		{20, 2, 8}: "loam", {15, 2, 13}: "loam",
	}, false, plants)

	var wall, door, closeDoor []cellWrite
	for z := 6; z <= 11; z++ {
		for y := 3; y <= 6; y++ {
			c := Cell{14, y, z}
			w := cellWrite{C: c, M: bt.Plank}
			wall = append(wall, w)
			if (z == 8 || z == 9) && y < 6 {
				door = append(door, cellWrite{C: c, M: air})
				closeDoor = append(closeDoor, w)
			}
		}
	}
	stampTerrain(t, s, wall...)
	check := func(open bool) contracts.Observation {
		t.Helper()
		obs := mustObserve(t, s, "ent_000001")
		want := []contracts.EntityID{"ent_east"}
		nearest := blockPos(20, 2, 8)
		if open {
			want = []contracts.EntityID{"ent_west", "ent_east"}
			nearest = blockPos(12, 2, 8)
		}
		var ids []contracts.EntityID
		for _, e := range obs.VisibleEntities {
			ids = append(ids, e.EntityID)
			if e.PlantCondition == nil || *e.PlantCondition != contracts.PlantConditionHealthy {
				t.Errorf("posture missing on %s", e.EntityID)
			}
		}
		if !slices.Equal(ids, want) || !slices.ContainsFunc(obs.AvailableActions, func(a contracts.AvailableAction) bool {
			return a.Kind == contracts.ActionKindMoveTo && slices.Equal(a.TargetEntityIDs, want)
		}) {
			t.Errorf("open=%v: visible %v and actions %v, want %v", open, ids, obs.AvailableActions, want)
		}
		if slices.Contains(sceneryIDs(obs), "scn_000001") != open {
			t.Errorf("open=%v: scenery %v", open, sceneryIDs(obs))
		}
		if !slices.Contains(obs.Blocks.Nearest, contracts.NearestMaterial{Material: "loam", B: nearest}) ||
			slices.Contains(obs.Blocks.Nearest, contracts.NearestMaterial{Material: "peat", B: blockPos(12, 2, 9)}) != open {
			t.Errorf("open=%v: nearest %v", open, obs.Blocks.Nearest)
		}
		for _, m := range []contracts.BlockMaterialSlug{"loam", "peat"} {
			i := slices.IndexFunc(obs.Blocks.Nearby, func(b contracts.ObservedBlock) bool { return b.Material == m })
			if (i >= 0) != open || i >= 0 && obs.Blocks.Nearby[i].GroundCondition == nil {
				t.Errorf("open=%v: nearby %s at index %d", open, m, i)
			}
		}
		return obs
	}
	before := check(false)
	stampTerrain(t, s, door...)
	open := check(true)
	restored := requireRestores(t, s, "open doorway")
	if !reflect.DeepEqual(open, mustObserve(t, restored, "ent_000001")) {
		t.Fatal("a restored doorway changed the view")
	}
	stampTerrain(t, s, closeDoor...)
	if !reflect.DeepEqual(before, check(false)) {
		t.Fatal("closing the door failed to restore the original view")
	}
	s.bundle.manifest.Perception.MaxVisibleEntities = 1
	check(false)
}

func TestW3OcclusionEdges(t *testing.T) {
	s := observeWorld(t)
	eye := blockCentre(s, blockPos(8, 5, 8))
	outside := contracts.Vec3{X: -1, Y: eye.Y, Z: eye.Z}
	if s.lineOfSight(outside, Cell{8, 5, 8}) || s.lineOfSight(eye, Cell{-1, 5, 8}) {
		t.Error("ray crossed the volume boundary")
	}
	for _, tc := range []struct {
		target, blocker Cell
	}{
		{Cell{12, 5, 12}, Cell{9, 5, 8}},
		{Cell{12, 5, 12}, Cell{8, 5, 9}},
		{Cell{4, 5, 4}, Cell{7, 5, 8}},
		{Cell{12, 9, 12}, Cell{9, 6, 8}},
		{Cell{12, 9, 12}, Cell{8, 5, 9}},
	} {
		if !s.lineOfSight(eye, tc.target) {
			t.Fatalf("unobstructed target %v hidden", tc.target)
		}
		stampTerrain(t, s, cellWrite{C: tc.blocker, M: bt.Plank})
		if s.lineOfSight(eye, tc.target) {
			t.Errorf("ray to %v leaked at %v", tc.target, tc.blocker)
		}
		stampTerrain(t, s, cellWrite{C: tc.blocker, M: air})
	}

	// At head height the exposed side can be seen even when a second
	// block covers the top. The target cannot occlude its own face.
	target := Cell{12, 5, 8}
	stampTerrain(t, s, cellWrite{C: target, M: bt.Stone}, cellWrite{C: Cell{12, 6, 8}, M: bt.Plank})
	if !s.lineOfSight(eye, target) {
		t.Fatal("exposed side hidden")
	}
	stampTerrain(t, s, cellWrite{C: Cell{11, 5, 8}, M: bt.Plank})
	if s.lineOfSight(eye, target) {
		t.Fatal("saw through an opaque neighbour")
	}
}

// The floor at layer 15 is in range, but the index records the feet at
// layer 16 on the next page. Its underside is visible from below.
func TestW3OcclusionChunkSeam(t *testing.T) {
	s := observeWorld(t)
	s.bundle.manifest.Perception.VisionRangeMeters = 6.5
	stampTerrain(t, s, cellWrite{C: Cell{10, 15, 8}, M: bt.Plank})
	o := mustObserve(t, s, "ent_000001")
	if !slices.Contains(o.Blocks.Nearest, contracts.NearestMaterial{B: blockPos(10, 15, 8), Material: "plank"}) {
		t.Fatalf("missing floor on chunk seam: %v", o.Blocks.Nearest)
	}
}

func TestW3OcclusionHidesMoistureOnVisibleSide(t *testing.T) {
	bed := Cell{19, 4, 8}
	s := soilEditState(t, 500, map[Cell]contracts.BlockMaterialSlug{bed: "loam"}, false)
	check := func(covered bool) {
		t.Helper()
		if f, ok := s.FieldAt(bed); !ok || !f.HasSoil || f.WaterML*2 != f.CapacityML {
			t.Fatalf("expected a damp bed, got %+v", f)
		}
		for _, b := range mustObserve(t, s, "ent_000001").Blocks.Nearby {
			if b.B == posOf(bed) {
				if covered && b.GroundCondition != nil || !covered && (b.GroundCondition == nil || *b.GroundCondition != contracts.GroundConditionDamp) {
					t.Fatalf("visible side with covered=%t: %+v", covered, b)
				}
				return
			}
		}
		t.Fatal("side face should remain in sight")
	}
	check(false)
	// This overhang screens the top face from the eye without touching
	// the bed or obscuring the lower ray to the west face.
	stampTerrain(t, s, cellWrite{C: Cell{18, 5, 8}, M: bt.Plank})
	check(true)
}
