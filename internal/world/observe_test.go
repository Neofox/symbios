package world

import (
	"bytes"
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// observeWorld is workWorld with the island's perception rules: an 18 m
// vision range and at most 32 visible entities.
func observeWorld(t testing.TB) *State {
	t.Helper()
	island, _ := loadIsland(t)
	return workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Perception = island.Perception })
}

// On the flat work world every solid at y=2 has a visible top. Its only
// other exposed block, the pool bed at (8,1,10), is hidden by the lip:
// the ray to its top centre crosses z=10 before clearing y=3.
func exposedInReach(s *State, from contracts.Vec3, r float64) []contracts.ObservedBlock {
	w, _, d := s.volume.Size()
	spec := s.volume.Spec()
	type ranked struct {
		block contracts.ObservedBlock
		dist  float64
		index int
	}
	var all []ranked
	const y = 2
	for z := range d {
		for x := range w {
			c := Cell{x, y, z}
			switch s.material(c).Category {
			case contracts.BlockCategoryGround, contracts.BlockCategoryBuilding, contracts.BlockCategoryBedrock:
			default:
				continue
			}
			p := contracts.BlockPos{X: int64(x), Y: int64(y), Z: int64(z)}
			if !blockInReach(from, spec, p, r) {
				continue
			}
			centre := blockCentreOf(spec, p)
			dx, dy, dz := centre.X-from.X, centre.Y-from.Y, centre.Z-from.Z
			all = append(all, ranked{contracts.ObservedBlock{B: p, Material: s.material(c).Slug}, dx*dx + dy*dy + dz*dz, x + w*(z+d*y)})
		}
	}
	slices.SortFunc(all, func(a, b ranked) int { return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(a.index, b.index)) })
	out := []contracts.ObservedBlock{}
	for _, r := range all[:min(len(all), 64)] {
		out = append(out, r.block)
	}
	return out
}

func sceneryIDs(obs contracts.Observation) []contracts.SceneryID {
	var ids []contracts.SceneryID
	for _, sc := range obs.Scenery {
		ids = append(ids, sc.ID)
	}
	return ids
}

func observedScenery(t testing.TB, obs contracts.Observation, id contracts.SceneryID) contracts.ObservedScenery {
	t.Helper()
	for _, sc := range obs.Scenery {
		if sc.ID == id {
			return sc
		}
	}
	t.Fatalf("%s is not in scenery %v", id, sceneryIDs(obs))
	return contracts.ObservedScenery{}
}

func mustObserve(t testing.TB, s *State, id contracts.EntityID) contracts.Observation {
	t.Helper()
	obs, err := Observe(s, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := contracts.Encode(obs); err != nil {
		t.Fatalf("observation violates its contract: %v", err)
	}
	return obs
}

// Hidden ecology can change without giving the creature new sensory evidence.
// The creature stands where TestW5GatherIsland picks berries: the spawn does
// not see the bush on the redesigned island.
func TestObserveHiddenEcology(t *testing.T) {
	s := islandState(t)
	placeCreature(t, s, "ent_000001", Cell{280, 23, 285})
	bush := s.Entity("ent_000010")
	before := mustObserve(t, s, "ent_000001")
	if !slices.ContainsFunc(before.VisibleEntities, func(e contracts.ObservedEntity) bool {
		return e.EntityID == bush.ID && e.Resource != nil && e.Growth != nil
	}) {
		t.Fatal("the fruiting berry bush must be visible")
	}
	bush.Resource.RegenPerHour++
	after := mustObserve(t, s, "ent_000001")
	if !reflect.DeepEqual(before, after) {
		t.Fatal("changing only the hidden regeneration rate changed the observation")
	}
	planted := contracts.Tick(0)
	bush.Growth.PlantedTick = &planted
	bush.Growth.Progress = 0.75
	bush.Resource.Quantity *= 2
	bush.Resource.MaxQuantity *= 2
	if !reflect.DeepEqual(before, mustObserve(t, s, "ent_000001")) {
		t.Fatal("same appearance exposed hidden growth timing or exact resource counts")
	}
}

func TestObservedResourceFill(t *testing.T) {
	for _, tc := range []struct {
		quantity int64
		want     contracts.ResourceFill
	}{
		{0, contracts.ResourceFillEmpty},
		{1, contracts.ResourceFillPartial},
		{6, contracts.ResourceFillPartial},
		{7, contracts.ResourceFillFull},
		{10, contracts.ResourceFillFull},
	} {
		r := contracts.ResourceNode{ResourceType: "food.berry", MaxQuantity: 10, Quantity: tc.quantity}
		got := observedResource(&r)
		if got.ResourceType != r.ResourceType || got.Fill != tc.want {
			t.Errorf("%d berries: got %+v, want %s %s", tc.quantity, got, r.ResourceType, tc.want)
		}
	}
}

func TestObserveProjectsBlocksAndScenery(t *testing.T) {
	s := observeWorld(t)
	setItems(t, s, "ent_000001", stack("block.ore", 1), stack("block.stone", 2), stack("food.apple", 1))
	obs := mustObserve(t, s, "ent_000001")
	wantEnv, ok := s.EnvironmentForRegion(contracts.WeatherRegionNorthwest)

	if obs.WorldID != s.WorldID || obs.CreatureID != "ent_000001" || obs.Tick != s.Tick || obs.SimMillis != s.SimMillis() ||
		!ok || !reflect.DeepEqual(obs.Environment, wantEnv) {
		t.Fatalf("header %s %s %d %d %+v", obs.WorldID, obs.CreatureID, obs.Tick, obs.SimMillis, obs.Environment)
	}

	b := obs.Blocks
	if b.Origin != (contracts.Vec3{}) || b.BlockMeters != 0.5 || b.Cell != blockPos(8, 3, 8) {
		t.Fatalf("origin %+v, blockMeters %v, cell %+v", b.Origin, b.BlockMeters, b.Cell)
	}
	if !slices.Equal(b.Placeable, []contracts.Slug{"block.stone"}) {
		t.Fatalf("placeable %v, want [block.stone]: ore is not placeable and food is no block", b.Placeable)
	}
	actor := s.Entity("ent_000001")
	if want := exposedInReach(s, actor.Transform.Position, 2.5); !slices.Equal(b.Nearby, want) {
		t.Fatalf("nearby\n got %v\nwant %v", b.Nearby, want)
	}
	if len(b.Nearby) != 64 || b.Nearby[0] != (contracts.ObservedBlock{B: blockPos(8, 2, 8), Material: "stone"}) {
		t.Fatalf("nearby has %d entries, first %+v; want 64 (68 visible), the support cell first", len(b.Nearby), b.Nearby[0])
	}
	// The dirt at (9, 2, 9) is the nearest dirt that a creature can stand
	// on; bedrock and water are not diggable.
	wantNearest := []contracts.NearestMaterial{{Material: "dirt", B: blockPos(9, 2, 9)}, {Material: "stone", B: blockPos(8, 2, 8)}}
	if !slices.Equal(b.Nearest, wantNearest) {
		t.Fatalf("nearest %v, want %v", b.Nearest, wantNearest)
	}

	// scn_000001 and scn_000002 are equally far, so the ID breaks the tie.
	if got, want := sceneryIDs(obs), []contracts.SceneryID{"scn_000001", "scn_000002", "scn_000004", "scn_000003"}; !slices.Equal(got, want) {
		t.Fatalf("scenery %v, want %v", got, want)
	}
	wantScenery := map[contracts.SceneryID]contracts.ObservedScenery{
		"scn_000001": {ID: "scn_000001", Kind: "test.tree", Position: contracts.Vec3{X: 3, Y: 1.5, Z: 4.5}, Clearable: true},
		"scn_000002": {ID: "scn_000002", Kind: "test.bush", Position: contracts.Vec3{X: 5.5, Y: 1.5, Z: 4.5}, Clearable: true, Gatherable: true,
			Products: []contracts.PlantProduct{{ItemType: "material.reed", Fill: contracts.ResourceFillFull}}},
		// A visible prop outside reach offers no interaction.
		"scn_000004": {ID: "scn_000004", Kind: "test.bush", Position: contracts.Vec3{X: 12.5, Y: 1.5, Z: 4.5}},
		"scn_000003": {ID: "scn_000003", Kind: "test.rock", Position: contracts.Vec3{X: 12.5, Y: 1.5, Z: 12.5}},
	}
	for id, want := range wantScenery {
		if got := observedScenery(t, obs, id); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %+v, want %+v", id, got, want)
		}
	}

	if !reflect.DeepEqual(*obs.Self.Inventory, *actor.Inventory) || obs.Self.Transform != actor.Transform ||
		!reflect.DeepEqual(obs.Self.Body, *actor.Creature) || obs.Self.Activity != nil {
		t.Fatalf("self %+v", obs.Self)
	}
	obs.Self.Inventory.Items[0].Quantity = 9
	if actor.Inventory.Items[0].Quantity == 9 {
		t.Fatal("the observation shares the live inventory")
	}

	// The crate is 1.46 m away and ent_000002 2 m; neither has a label.
	wantVisible := []contracts.ObservedEntity{
		{EntityID: "ent_000030", Kind: contracts.EntityKindProp, Label: "test.crate", Position: contracts.Vec3{X: 3.5, Y: 1.5, Z: 3}, DistanceMeters: 1.46, Affordances: []contracts.ActionKind{}},
		{EntityID: "ent_000002", Kind: contracts.EntityKindCreature, Label: "creature.test", Position: contracts.Vec3{X: 6.25, Y: 1.5, Z: 4.25}, DistanceMeters: 2, Affordances: []contracts.ActionKind{}},
	}
	if !reflect.DeepEqual(obs.VisibleEntities, wantVisible) {
		t.Fatalf("visible %+v", obs.VisibleEntities)
	}
	targets := []contracts.EntityID{"ent_000030", "ent_000002"}
	wantActions := []contracts.AvailableAction{{Kind: contracts.ActionKindMoveTo, TargetEntityIDs: targets}}
	for _, k := range []contracts.ActionKind{contracts.ActionKindGather, contracts.ActionKindCraft, contracts.ActionKindDig, contracts.ActionKindBuildBlock, contracts.ActionKindClear} {
		wantActions = append(wantActions, contracts.AvailableAction{Kind: k, TargetEntityIDs: []contracts.EntityID{}})
	}
	if !reflect.DeepEqual(obs.AvailableActions, wantActions) {
		t.Fatalf("available %+v", obs.AvailableActions)
	}
	if obs.RecentEvents == nil || len(obs.RecentEvents) != 0 || obs.KnownPlaces == nil || len(obs.KnownPlaces) != 0 {
		t.Fatalf("recentEvents %v, knownPlaces %v: want []", obs.RecentEvents, obs.KnownPlaces)
	}

	// A depleted bush stays in sight, no longer gatherable. A cleared prop is
	// never listed, whatever gathers it has left.
	s.setScenery(1, sceneryState{GathersLeft: ptr(int64(0))})
	s.setScenery(3, sceneryState{Cleared: true, GathersLeft: ptr(int64(1))})
	s.setScenery(0, sceneryState{Cleared: true})
	obs = mustObserve(t, s, "ent_000001")
	if got, want := sceneryIDs(obs), []contracts.SceneryID{"scn_000002", "scn_000003"}; !slices.Equal(got, want) {
		t.Fatalf("scenery after clearing %v, want %v", got, want)
	}
	if got := observedScenery(t, obs, "scn_000002"); !got.Clearable || got.Gatherable {
		t.Fatalf("depleted bush %+v: want clearable, not gatherable", got)
	}
}

func TestObserveStaticGatherTools(t *testing.T) {
	s := workWorldWith(t, toolCatalog)
	const actor = "ent_000001"
	tree := func() contracts.ObservedScenery {
		return observedScenery(t, mustObserve(t, s, actor), "scn_000001")
	}
	if got := tree(); got.Gatherable || len(got.Products) != 0 {
		t.Fatalf("revealed sap without a knife: %+v", got)
	}
	setItems(t, s, actor, stack("tool.knife", 1))
	want := []contracts.PlantProduct{{ItemType: "material.sap", Fill: contracts.ResourceFillFull}}
	if got := tree(); !got.Gatherable || !slices.Equal(got.Products, want) {
		t.Fatalf("missing sap with a knife: %+v", got)
	}
}

func TestObserveRefusesWhatCannotObserve(t *testing.T) {
	s := observeWorld(t)
	for _, id := range []contracts.EntityID{"ent_000099", "ent_000030"} {
		if _, err := Observe(s, id); err == nil {
			t.Fatalf("observed %s", id)
		}
	}
	s.Entity("ent_000001").Transform.Position.Y = -1
	if _, err := Observe(s, "ent_000001"); err == nil {
		t.Fatal("observed from outside the volume")
	}
}

// Cost spots on the island: the spawn, beside the quarry scn_000038 (where
// dig-and-build.json gathers), and on a cliff edge with at least 4.5 m of air
// beside it and water in view, the one nearest the spawn. Each is a standable
// feet cell; re-scouted for the redesigned island (W2.2).
var (
	spawnSpot  = Cell{257, 29, 261}
	quarrySpot = Cell{238, 29, 101}
	cliffSpot  = Cell{205, 40, 131}
)

func TestObserveCostIsBounded(t *testing.T) {
	s := islandState(t)
	nav := blockNav(t, s)
	for _, spot := range []struct {
		name string
		at   Cell
	}{{"spawn", spawnSpot}, {"quarry", quarrySpot}, {"cliff", cliffSpot}} {
		if !nav.Standable(spot.at) {
			t.Fatalf("%s %v is not standable", spot.name, spot.at)
		}
		spec := s.volume.Spec()
		s.Entity("ent_000001").Transform.Position = contracts.Vec3{X: spec.Origin.X + (float64(spot.at.X)+0.5)*spec.BlockMeters,
			Y: spec.Origin.Y + float64(spot.at.Y)*spec.BlockMeters, Z: spec.Origin.Z + (float64(spot.at.Z)+0.5)*spec.BlockMeters}
		obs, cost, err := observe(s, "ent_000001")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := contracts.Encode(obs); err != nil {
			t.Fatalf("%s: %v", spot.name, err)
		}
		t.Logf("%s %v: %+v; nearby %d, nearest %d, scenery %d, visible %d", spot.name, spot.at, cost,
			len(obs.Blocks.Nearby), len(obs.Blocks.Nearest), len(obs.Scenery), len(obs.VisibleEntities))
		if cost.CellReads < 1 || cost.CellReads > 1331 || cost.Pages < 1 || cost.Pages > 180 || cost.Props < 1 || cost.Props > len(s.bundle.props) || cost.WaterColumns < 1 || cost.WaterColumns > 5329 {
			t.Fatalf("%s: cost %+v; want at most 1331 cell reads, 180 pages, %d props and 5329 water columns", spot.name, cost, len(s.bundle.props))
		}
		switch spot.name {
		case "quarry":
			if !slices.ContainsFunc(obs.Scenery, func(sc contracts.ObservedScenery) bool { return sc.ID == "scn_000038" && sc.Kind == "scenery.quarry" }) {
				t.Fatalf("quarry spot sees %v", sceneryIDs(obs))
			}
		case "cliff":
			drop := false
			for _, f := range cardinal {
				x, z, open := spot.at.X+f.X, spot.at.Z+f.Z, 0
				for y := spot.at.Y; y >= 0 && s.volume.At(x, y, z) == air; y-- {
					open++
				}
				drop = drop || open >= 9
			}
			if !drop {
				t.Fatalf("cliff spot %v has no 4.5 m drop beside it", spot.at)
			}
		}
	}
}

// observedState is the work world after a dig, a clear and two gathers, with
// a second dig in flight.
func observedState(t testing.TB) *State {
	t.Helper()
	s := observeWorld(t)
	for _, c := range []contracts.ActionCommand{
		workCommand(s, "cmd_obsdig01", digAction(9, 2, 7)),
		workCommand(s, "cmd_obsclear01", clearAction("scn_000001")),
		workCommand(s, "cmd_obsgather01", gatherAction("scn_000002")),
		workCommand(s, "cmd_obsgather02", gatherAction("scn_000002")),
	} {
		c.ObservedTick, c.ExpiresAtTick = s.Tick, s.Tick+10
		if o, _ := finishWork(t, s, c); o.Status != contracts.ActionStatusCompleted {
			t.Fatalf("%s: %+v", c.CommandID, o)
		}
	}
	if o := s.SubmitAction(workCommand(s, "cmd_obsdig02", digAction(7, 2, 8)), &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("second dig: %+v", o)
	}
	for range 5 {
		stepActions(t, s)
	}
	return s
}

func TestObserveIsDeterministic(t *testing.T) {
	encode := func(s *State) []byte {
		t.Helper()
		raw, err := contracts.Encode(mustObserve(t, s, "ent_000001"))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	s := observedState(t)
	obs := mustObserve(t, s, "ent_000001")
	if obs.Self.Activity == nil || slices.Contains(sceneryIDs(obs), "scn_000001") || observedScenery(t, obs, "scn_000002").Gatherable {
		t.Fatalf("the edits did not land: activity %+v, scenery %+v", obs.Self.Activity, obs.Scenery)
	}
	want := encode(s)
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	for name, other := range map[string]*State{"again": s, "rerun": observedState(t), "clone": s.Clone(), "restored": restored} {
		if got := encode(other); !bytes.Equal(got, want) {
			t.Fatalf("%s observation differs\n got %s\nwant %s", name, got, want)
		}
	}
}

// BenchmarkObserveSight covers flat, built-up and steep terrain with the
// installed perception bounds. Exclude setup and contract serialization.
func BenchmarkObserveSight(b *testing.B) {
	s := islandState(b)
	for _, spot := range []struct {
		name string
		at   Cell
	}{{"spawn", spawnSpot}, {"quarry", quarrySpot}, {"cliff", cliffSpot}} {
		b.Run(spot.name, func(b *testing.B) {
			placeCreature(b, s, "ent_000001", spot.at)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Observe(s, "ent_000001"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// A selector only knows the nearby blocks in the generated contract.
func chooseDampSite(obs contracts.Observation) (contracts.BlockPos, bool) {
	for _, b := range obs.Blocks.Nearby {
		if b.GroundCondition != nil && *b.GroundCondition == contracts.GroundConditionDamp {
			return b.B, true
		}
	}
	return contracts.BlockPos{}, false
}

func TestW3GroundChoice(t *testing.T) {
	for _, x := range []int64{13, 17} {
		damp, dry := blockPos(x, 2, 8), blockPos(30-x, 2, 8)
		s := soilEditState(t, 500, map[Cell]contracts.BlockMaterialSlug{
			cellOf(damp): "loam", cellOf(dry): "loam",
			{15, 2, 6}: "dirt", {14, 2, 6}: "water", {14, 1, 6}: "dirt", {20, 2, 8}: "gravel",
		}, false)
		placeCreature(t, s, "ent_000001", Cell{15, 3, 7})
		// Fill one bed from the dry plot. Drain the flooded bed to the
		// aquifer. The two sites still have the same material and nutrients.
		z := terrainPatch(t, s, cellOf(dry)).zoneAt(cellOf(dry))
		saturated := Cell{15, 2, 6}
		terrainPatch(t, s, saturated).zoneAt(saturated).WaterML += z.WaterML
		z.WaterML = 0
		flooded := Cell{14, 1, 6}
		p := terrainPatch(t, s, flooded)
		p.GroundML += p.zoneAt(flooded).WaterML
		p.zoneAt(flooded).WaterML = 0
		other := s.Clone()
		a := terrainPatch(t, other, cellOf(damp))
		b := terrainPatch(t, other, cellOf(dry))
		a.zoneAt(cellOf(damp)).Nutrients--
		b.zoneAt(cellOf(dry)).Nutrients++
		a.GroundML++
		terrainPatch(t, other, flooded).GroundML--
		for _, state := range []*State{s, other} {
			if err := state.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		}
		obsA, obsB := mustObserve(t, s, "ent_000001"), mustObserve(t, other, "ent_000001")
		if !reflect.DeepEqual(obsA, obsB) {
			t.Fatal("hidden aquifer or nutrient balances leaked")
		}
		if got, ok := chooseDampSite(obsA); !ok || got != damp {
			t.Errorf("damp choice %v (%v), want %v", got, ok, damp)
		}
		for _, want := range []struct {
			pos  contracts.BlockPos
			band contracts.GroundCondition
		}{
			{damp, contracts.GroundConditionDamp}, {dry, contracts.GroundConditionDry},
			{blockPos(15, 2, 6), contracts.GroundConditionSaturated},
			{blockPos(14, 1, 6), contracts.GroundConditionStandingWater},
		} {
			if !slices.ContainsFunc(obsA.Blocks.Nearby, func(b contracts.ObservedBlock) bool {
				return b.B == want.pos && b.GroundCondition != nil && *b.GroundCondition == want.band
			}) {
				t.Errorf("%v missing %s", want.pos, want.band)
			}
		}
		// Gravel is visible just beyond reach.
		far := blockPos(20, 2, 8)
		if !slices.Contains(obsA.Blocks.Nearest, contracts.NearestMaterial{B: far, Material: "gravel"}) ||
			slices.ContainsFunc(obsA.Blocks.Nearby, func(b contracts.ObservedBlock) bool { return b.B == far }) {
			t.Fatal("out-of-reach gravel must have a location only")
		}
	}
}

func TestW3GroundChoicePlantStress(t *testing.T) {
	s := soilEditState(t, 0, map[Cell]contracts.BlockMaterialSlug{{16, 2, 6}: "loam"}, true)
	for _, tc := range []struct {
		hours int64
		want  contracts.PlantCondition
	}{{0, contracts.PlantConditionHealthy}, {1, contracts.PlantConditionDrooping}, {3, contracts.PlantConditionWilted}} {
		requireSoilStep(t, s.allocateRoots(tc.hours*millisPerHour))
		obs := mustObserve(t, s, "ent_000001")
		if !slices.ContainsFunc(obs.VisibleEntities, func(e contracts.ObservedEntity) bool {
			return e.EntityID == rootID && e.PlantCondition != nil && *e.PlantCondition == tc.want
		}) {
			t.Errorf("after another %d h of drought: want %s, got %v", tc.hours, tc.want, obs.VisibleEntities)
		}
	}
}

func TestW6ObservationBounds(t *testing.T) {
	island, _ := loadIsland(t)
	p := island.Perception
	if p.VisionRangeMeters != 18 || p.MaxVisibleEntities != 32 || p.MaxKnownPlaces != 32 || p.MaxRecentEvents != 16 ||
		maxObservedWater != 8 || maxObservedScenery != 16 || maxNearbyBlocks != 64 || maxNearestBlocks != 32 {
		t.Fatal(p)
	}
	var all []contracts.ItemStack
	s := workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) {
		for i := range 64 {
			mat := m.Blocks.Materials[bt.Stone]
			mat.Slug = contracts.BlockMaterialSlug(fmt.Sprintf("tile_%02d", i))
			item := contracts.Slug("block." + mat.Slug)
			mat.Yields = &item
			m.Blocks.Materials = append(m.Blocks.Materials, mat)
			m.Workshop.Items = append(m.Workshop.Items, contracts.ItemRule{ItemType: item, SlotBonus: new(int64(1))})
			all = append(all, stack(item, 1))
		}
	})
	e := s.Entity("ent_000001")
	s.commitInventory(e, all)
	obs := mustObserve(t, s, e.ID)
	if len(obs.Blocks.Placeable) != 64 || !slices.IsSorted(obs.Blocks.Placeable) || obs.Blocks.Placeable[63] != "block.tile_63" {
		t.Fatal(obs.Blocks.Placeable)
	}
}
