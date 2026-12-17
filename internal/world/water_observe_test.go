package world

import (
	"cmp"
	"math"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

func waterIDs(obs contracts.Observation) []contracts.WaterBodyID {
	var ids []contracts.WaterBodyID
	for _, w := range obs.Water {
		ids = append(ids, w.BodyID)
	}
	return ids
}

func observedWaterOf(t testing.TB, obs contracts.Observation, id contracts.WaterBodyID) contracts.ObservedWater {
	t.Helper()
	for _, w := range obs.Water {
		if w.BodyID == id {
			return w
		}
	}
	t.Fatalf("%s is not in water %v", id, waterIDs(obs))
	return contracts.ObservedWater{}
}

func TestObserveListsNearbyWater(t *testing.T) {
	s := observeWorld(t)
	obs := mustObserve(t, s, "ent_000001")
	spec := s.volume.Spec()
	from := s.Entity("ent_000001").Transform.Position
	centre := blockCentreOf(spec, contracts.BlockPos{X: 8, Y: 2, Z: 10})
	want := []contracts.ObservedWater{{BodyID: "wb_test", Kind: contracts.WaterBodyKindPool, LevelMm: 1400, Flowing: false,
		Nearest: contracts.BlockPos{X: 8, Y: 2, Z: 10}, DistanceMeters: math.Round(math.Sqrt(dist2(from, centre))*100) / 100, CellsInRange: 1}}
	if !slices.Equal(obs.Water, want) {
		t.Fatalf("water %+v, want %+v", obs.Water, want)
	}
}

// TestObserveListsOnlyWater (I32): slurry is a liquid too, but only water is
// listed.
func TestObserveListsOnlyWater(t *testing.T) {
	s := slurryWorld(t)
	island, _ := loadIsland(t)
	s.bundle.manifest.Perception = island.Perception // the slurry world's own vision range is zero
	obs := mustObserve(t, s, "ent_000001")
	if ids := waterIDs(obs); !slices.Equal(ids, []contracts.WaterBodyID{"wb_water"}) {
		t.Fatalf("water lists %v, want only wb_water", ids)
	}
}

// topCellsWithin counts, by a scan of every cell of body id, its top water
// cells with positive depth visible within 18 m of from.
func topCellsWithin(t testing.TB, s *State, id contracts.WaterBodyID, from contracts.Vec3) int64 {
	t.Helper()
	x := s.liquids.index
	b, ok := x.slotOf(id)
	if !ok {
		t.Fatalf("no body %s", id)
	}
	spec := s.volume.Spec()
	vision := s.bundle.manifest.Perception.VisionRangeMeters
	cells, _ := x.cellsOf(b)
	var n int64
	for _, i := range cells {
		c := x.cellAt(i)
		top := true
		for y := c.Y + 1; y < x.sy; y++ {
			if x.slotAt(Cell{c.X, y, c.Z}) != 0 {
				top = false
				break
			}
		}
		if top && x.bottom(c.Y) < x.levelOf(b) && s.lineOfSight(s.eyePosition(from), c) && dist2(from, blockCentreOf(spec, contracts.BlockPos{X: int64(c.X), Y: int64(c.Y), Z: int64(c.Z)})) <= float64(vision*vision) {
			n++
		}
	}
	return n
}

func TestObserveWaterOnTheIsland(t *testing.T) {
	check := func(t *testing.T, obs contracts.Observation) {
		t.Helper()
		if len(obs.Water) > 8 {
			t.Fatalf("%d entries", len(obs.Water))
		}
		if !slices.IsSortedFunc(obs.Water, func(a, b contracts.ObservedWater) int {
			return cmp.Or(cmp.Compare(a.DistanceMeters, b.DistanceMeters), cmp.Compare(a.BodyID, b.BodyID))
		}) {
			t.Fatalf("water not sorted by distance, then ID: %+v", obs.Water)
		}
	}
	t.Run("pond", func(t *testing.T) {
		s := islandState(t)
		pond := bodyOf(t, s, "wb_pond")
		a := cellOf(pond.Anchor)
		placeCreature(t, s, "ent_000001", Cell{a.X, a.Y + 1, a.Z})
		obs := mustObserve(t, s, "ent_000001")
		check(t, obs)
		// The pond spills into wb_brook_05, so it flows.
		if len(obs.Water) == 0 || obs.Water[0].BodyID != "wb_pond" || !obs.Water[0].Flowing {
			t.Fatalf("water %+v, want wb_pond first, flowing", obs.Water)
		}
		if want := topCellsWithin(t, s, "wb_pond", s.Entity("ent_000001").Transform.Position); obs.Water[0].CellsInRange != want || want < 2 {
			t.Fatalf("cellsInRange %d, want %d", obs.Water[0].CellsInRange, want)
		}
	})
	t.Run("lake", func(t *testing.T) {
		s := islandState(t)
		placeCreature(t, s, "ent_000001", breachFeet)
		obs := mustObserve(t, s, "ent_000001")
		check(t, obs)
		if lake := observedWaterOf(t, obs, "wb_lake"); !lake.Flowing || lake.Kind != contracts.WaterBodyKindPool {
			t.Fatalf("lake %+v, want flowing", lake)
		}
		if want := topCellsWithin(t, s, "wb_lake", s.Entity("ent_000001").Transform.Position); observedWaterOf(t, obs, "wb_lake").CellsInRange != want {
			t.Fatalf("lake cellsInRange %d, want %d", observedWaterOf(t, obs, "wb_lake").CellsInRange, want)
		}
	})
	t.Run("after G2", func(t *testing.T) {
		s := islandState(t)
		placeCreature(t, s, "ent_000001", breachFeet)
		mustObserve(t, s, "ent_000001")
		digCell(t, s, LiquidSystem{}, "ent_000001", breachDig)
		flowed := false
		for i := 0; i < 40 && !flowed; i++ {
			for _, d := range stepLiquids(t, s).Events {
				if e := d.Payload.BlocksChangedEvent; e != nil && e.Cause == contracts.BlockChangeCauseFlow {
					flowed = true
				}
			}
		}
		if !flowed {
			t.Fatal("no flow event within 40 ticks of the dig")
		}
		obs := mustObserve(t, s, "ent_000001")
		check(t, obs)
		// The lake took wb_river_11 and its falls into wb_river_08.
		if !slices.Contains(bodyOf(t, s, "wb_lake").Falls, contracts.WaterFall{At: blockPos(425, 26, 166), To: "wb_river_08"}) {
			t.Fatalf("the dig gave the lake no fall at (425,26,166): %+v", bodyOf(t, s, "wb_lake").Falls)
		}
		// wb_river_08 is out of sight; the lake beside the creature now
		// holds the river's cells and flows on through its falls.
		if lake := observedWaterOf(t, obs, "wb_lake"); !lake.Flowing || lake.CellsInRange != topCellsWithin(t, s, "wb_lake", s.Entity("ent_000001").Transform.Position) {
			t.Fatalf("lake %+v, want flowing", lake)
		}
	})
}

func TestW6ObservationWater(t *testing.T) {
	const id = "ent_000001"
	s := personalWorld(t)
	def, ok := s.actionDefinition(contracts.ActionKindDrink)
	if !ok || def.RangeMeters != 1.5 {
		t.Fatal(def)
	}
	// At a full pack the visible cell is still a source for immediate drinking.
	setItems(t, s, id, fullStacks(16)...)
	obs := mustObserve(t, s, id)
	w := observedWaterOf(t, obs, "wb_test")
	if _, ok := actionTargets(obs, "drink"); !ok || w.Source == nil || w.Source.BodyID != w.BodyID || w.Source.Cell != w.Nearest {
		t.Fatal(w, obs.AvailableActions)
	}
	// Move just outside reach. The displayed 1.50 m is not sufficient
	// for a drink, even though there would be a draw at 2.5 m.
	s.Entity(id).Transform.Position.Z = 5.25 - math.Sqrt(1.501*1.501-0.25*0.25)
	obs = mustObserve(t, s, id)
	w = observedWaterOf(t, obs, "wb_test")
	if _, ok := actionTargets(obs, "drink"); ok || w.DistanceMeters != 1.5 || w.Source != nil {
		t.Fatal(w, obs.AvailableActions)
	}
	setItems(t, s, id)
	obs = mustObserve(t, s, id)
	if _, ok := actionTargets(obs, "drink"); ok || observedWaterOf(t, obs, "wb_test").Source == nil {
		t.Fatal(obs.Water, obs.AvailableActions)
	}
	setItems(t, s, id, stack("food.juice", 1))
	if _, ok := actionTargets(mustObserve(t, s, id), "drink"); !ok {
		t.Fatal("no drink with held serving")
	}
}
