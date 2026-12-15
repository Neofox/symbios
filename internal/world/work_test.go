package world

import (
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// workWorld is a 32³ volume at the origin with 0.5 m blocks: bedrock at y0,
// dirt at y1 and stone at y2, air above (see workBlock). A one-cell pool
// wb_test replaces the stone at (8, 2, 10) and wets the dirt (8, 1, 10) under
// it, and a dry dirt cell replaces the stone at (9, 2, 9) (plan 5, I23). It
// defines the island's move_to and the five plan 4 kinds,
// the island inventory rules and three recipes, and holds two empty-handed
// creatures standing on the stone and a crate ent_000030, a 2 × 2 blocker
// whose box is (6..7, 3, 5..6). Four scenery props stand on the stone (see
// workProps).
func workWorld(t testing.TB) *State {
	t.Helper()
	return workWorldWith(t, nil)
}

// workWorldWith lets a test edit the manifest and catalog before the bundle is
// built.
func workWorldWith(t testing.TB, edit func(*contracts.WorldManifest, *contracts.AssetManifest)) *State {
	t.Helper()
	b, err := workBundle(t, edit)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, []contracts.Entity{workCreature("ent_000001", 8, 8), workCreature("ent_000002", 12, 8), workCrate()})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// bundleError is the error NewBundle gives for an edited work world.
func bundleError(t testing.TB, edit func(*contracts.WorldManifest, *contracts.AssetManifest)) error {
	t.Helper()
	_, err := workBundle(t, edit)
	return err
}

func workBundle(t testing.TB, edit func(*contracts.WorldManifest, *contracts.AssetManifest)) (*Bundle, error) {
	t.Helper()
	return workBundleProps(t, edit, nil)
}

// workProps are the work world's scenery, each box in blocks:
//   - scn_000001, a tree, (5..6, 3..4, 8..9), clearable for two logs;
//   - scn_000002, a bush, (10..11, 3, 8..9), clearable and gatherable twice;
//   - scn_000003, a rock, (24..25, 3..4, 24..25), neither;
//   - scn_000004, a second bush, (24..25, 3, 8..9), out of ent_000001's reach.
func workProps() []contracts.StaticProp {
	return []contracts.StaticProp{
		{ID: "scn_000001", AssetID: "test.tree", X: 3, Y: 1.5, Z: 4.5},
		{ID: "scn_000002", AssetID: "test.bush", X: 5.5, Y: 1.5, Z: 4.5},
		{ID: "scn_000003", AssetID: "test.rock", X: 12.5, Y: 1.5, Z: 12.5},
		{ID: "scn_000004", AssetID: "test.bush", X: 12.5, Y: 1.5, Z: 4.5},
	}
}

// workBundleProps also lets a test edit the props of the block export.
func workBundleProps(t testing.TB, edit func(*contracts.WorldManifest, *contracts.AssetManifest), props func([]contracts.StaticProp) []contracts.StaticProp) (*Bundle, error) {
	t.Helper()
	island, _ := loadIsland(t)
	m, cat := flatInputs(32)
	m.Perception = island.Perception
	m.Placement = contracts.PlacementBounds{Min: contracts.BlockPos{X: 1, Y: 1, Z: 1}, Max: contracts.BlockPos{X: 30, Y: 8, Z: 30}}
	m.Inventory = contracts.InventoryRules{Slots: 16, MaxStack: 32}
	for _, def := range island.Actions {
		switch def.Kind {
		case contracts.ActionKindMoveTo, contracts.ActionKindDig, contracts.ActionKindBuildBlock,
			contracts.ActionKindClear, contracts.ActionKindGather, contracts.ActionKindCraft:
			if def.Kind == contracts.ActionKindCraft {
				def.RangeMeters = 2
			}
			m.Actions = append(m.Actions, def)
		}
	}
	bench := contracts.Slug("test.bench")
	// This world uses the island's block palette but has its own scenery and bench.
	m.Workshop.Items = nil
	for _, item := range island.Workshop.Items {
		if strings.HasPrefix(string(item.ItemType), "block.") || item.ItemType == "material.reed" {
			m.Workshop.Items = append(m.Workshop.Items, item)
		}
	}
	for _, item := range []contracts.Slug{bench, "block.grass", "food.apple", "food.nut", "material.sap", "material.bark", "material.mud", "seed.carrot"} {
		m.Workshop.Items = append(m.Workshop.Items, contracts.ItemRule{ItemType: item})
	}
	for _, filler := range fullStacks(64) {
		m.Workshop.Items = append(m.Workshop.Items, contracts.ItemRule{ItemType: filler.ItemType})
	}
	m.Workshop.Stations = []contracts.StationRule{{ItemType: bench, AssetID: bench, Mode: contracts.StationModeHandsOn}}
	m.Workshop.Objects = []contracts.ObjectRule{{
		ItemType: bench, AssetID: bench, Kind: contracts.EntityKindFurniture,
		Affordances: []contracts.ActionKind{contracts.ActionKindCraft},
	}}
	m.Recipes = []contracts.Recipe{
		{RecipeID: "recipe.plank", Inputs: []contracts.ItemStack{{ItemType: "block.log", Quantity: 1}}, Outputs: []contracts.ItemStack{{ItemType: "block.plank", Quantity: 4}}, DurationMillis: 2000},
		{RecipeID: "recipe.cobble", Inputs: []contracts.ItemStack{{ItemType: "block.stone", Quantity: 1}}, Outputs: []contracts.ItemStack{{ItemType: "block.cobble", Quantity: 1}}, DurationMillis: 2000},
		{RecipeID: "recipe.station_test", Inputs: []contracts.ItemStack{{ItemType: "block.log", Quantity: 1}}, Outputs: []contracts.ItemStack{{ItemType: "block.plank", Quantity: 1}}, DurationMillis: 2000, StationAssetID: &bench},
	}
	cat.Assets = append(cat.Assets,
		contracts.AssetDefinition{AssetID: "creature.test", Footprint: contracts.GridFootprint{Width: 2, Depth: 2}},
		contracts.AssetDefinition{AssetID: bench, Footprint: contracts.GridFootprint{Width: 4, Depth: 4}, BlocksNavigation: true, BoundsMeters: contracts.AABB{Max: contracts.Vec3{Y: 1}}},
		contracts.AssetDefinition{AssetID: "test.tree", Footprint: contracts.GridFootprint{Width: 2, Depth: 2}, BlocksNavigation: true, BoundsMeters: contracts.AABB{Max: contracts.Vec3{Y: 1}}},
		contracts.AssetDefinition{AssetID: "test.bush", Footprint: contracts.GridFootprint{Width: 2, Depth: 2}, BoundsMeters: contracts.AABB{Max: contracts.Vec3{Y: 0.5}}},
		contracts.AssetDefinition{AssetID: "test.rock", Footprint: contracts.GridFootprint{Width: 2, Depth: 2}, BlocksNavigation: true, BoundsMeters: contracts.AABB{Max: contracts.Vec3{Y: 1}}},
		contracts.AssetDefinition{AssetID: "test.crate", Footprint: contracts.GridFootprint{Width: 2, Depth: 2}, BlocksNavigation: true, BoundsMeters: contracts.AABB{Max: contracts.Vec3{Y: 0.5}}},
	)
	reeds := []contracts.ItemStack{{ItemType: "material.reed", Quantity: 1}}
	m.Scenery = []contracts.SceneryKind{
		{Kind: "test.tree", AssetIDs: []contracts.Slug{"test.tree"}, BlocksWalking: true, BlocksBuilding: true, Support: contracts.ScenerySupportGround,
			Clear: &contracts.SceneryClear{DurationMillis: 1000, Yields: []contracts.ItemStack{{ItemType: "block.log", Quantity: 2}}}},
		{Kind: "test.bush", AssetIDs: []contracts.Slug{"test.bush"}, BlocksBuilding: true, Support: contracts.ScenerySupportGround,
			Clear:  &contracts.SceneryClear{DurationMillis: 500, Yields: reeds},
			Gather: &contracts.SceneryGather{DurationMillis: 500, Yields: reeds, Uses: 2}},
		{Kind: "test.rock", AssetIDs: []contracts.Slug{"test.rock"}, BlocksWalking: true, BlocksBuilding: true, Support: contracts.ScenerySupportGround},
	}
	if edit != nil {
		edit(&m, &cat)
	}
	w := bt.World(m.Blocks, workBlock(nil), workWet(m.Blocks, nil), workWater())
	w.WorldID = m.WorldID
	w.Props = workProps()
	if props != nil {
		w.Props = props(w.Props)
	}
	if blocks.ValidateWorld(w, m.Blocks) == nil {
		bt.Reseal(&w)
	}
	return NewBundle(m, cat, w, testBundleID)
}

// workBlock fills the work world, with edits over it by cell.
func workBlock(edits map[Cell]uint16) func(x, y, z int) uint16 {
	return func(x, y, z int) uint16 {
		if m, ok := edits[Cell{x, y, z}]; ok {
			return m
		}
		switch {
		case x == 8 && y == 2 && z == 10:
			return bt.Water
		case x == 9 && y == 2 && z == 9:
			return bt.Dirt
		}
		switch y {
		case 0:
			return bt.Bedrock
		case 1:
			return bt.Dirt
		case 2:
			return bt.Stone
		}
		return bt.Air
	}
}

// workWet is contact wetness (plan 5, W8) over the work world with edits:
// a wettable cell is wet when a face-neighbour holds water. Unedited, only
// the dirt (8, 1, 10) under the pool is wet.
func workWet(r contracts.BlockRules, edits map[Cell]uint16) func(x, y, z int) bool {
	return bt.ContactWet(r, workBlock(edits))
}

// workWater is the pool wb_test: the one water cell (8, 2, 10), holding
// 100 L at 1400 mm (a one-cell pool's level is its bottom + 4·V, I23).
func workWater() []contracts.WaterBody {
	liters := blocks.LitersAt(0, []int32{0, 0, 1}, 1400)
	return []contracts.WaterBody{{ID: "wb_test", Kind: contracts.WaterBodyKindPool, Anchor: contracts.BlockPos{X: 8, Y: 2, Z: 10},
		LevelMm: 1400, VolumeLiters: &liters, Falls: []contracts.WaterFall{}}}
}

// workCrate is ent_000030, a blocking 2 × 2 crate on the stone with box
// (6..7, 3, 5..6).
func workCrate() contracts.Entity {
	return contracts.Entity{ID: "ent_000030", Kind: contracts.EntityKindProp, AssetID: "test.crate",
		Transform: contracts.Transform{Position: contracts.Vec3{X: 3.5, Y: 1.5, Z: 3}}}
}

// workCreature stands on the stone with its feet in cell (x, 3, z).
func workCreature(id contracts.EntityID, x, z int) contracts.Entity {
	return contracts.Entity{ID: id, Kind: contracts.EntityKindCreature, AssetID: "creature.test",
		Transform: contracts.Transform{Position: contracts.Vec3{X: (float64(x) + 0.5) * 0.5, Y: 1.5, Z: (float64(z) + 0.5) * 0.5}},
		Creature: &contracts.CreatureBody{Species: "creature.test", Needs: contracts.Needs{Satiety: 1, Hydration: 1, Energy: 1, Health: 1},
			MaxSpeedMetersPerSecond: 1.4, CarryCapacity: 16},
		Inventory: &contracts.Inventory{Capacity: 16, Items: []contracts.ItemStack{}},
	}
}

// workCommand is a command for ent_000001 observed at the current tick.
func workCommand(s *State, id string, action contracts.ActionParams) contracts.ActionCommand {
	return contracts.ActionCommand{
		CommandID: contracts.CommandID(id), WorldID: s.WorldID, CreatureID: "ent_000001", Issuer: contracts.CommandIssuerTestScript,
		ObservedTick: s.Tick, ExpiresAtTick: s.Tick + 10, Action: action,
	}
}

func craftAction(recipe contracts.Slug) contracts.ActionParams {
	return contracts.ActionParams{CraftParams: &contracts.CraftParams{RecipeID: recipe}}
}

func stepActions(t testing.TB, s *State) StepOutput {
	t.Helper()
	return scheduledSteps(t, s, ActionSystem{})()
}

// stepLiquids schedules liquids before actions for one tick
// (plan 5, W9): a dig is answered at the next water step.
func stepLiquids(t testing.TB, s *State) StepOutput {
	t.Helper()
	return scheduledSteps(t, s, LiquidSystem{}, ActionSystem{})()
}

// placeCreature stands creature id with its feet in cell feet: the centre of
// the column, at the bottom of the cell, in any world's volume.
func placeCreature(t testing.TB, s *State, id contracts.EntityID, feet Cell) {
	t.Helper()
	e := s.Entity(id)
	if e == nil || e.Kind != contracts.EntityKindCreature {
		t.Fatalf("%s is not a creature", id)
	}
	spec := s.volume.Spec()
	e.Transform.Position = contracts.Vec3{
		X: spec.Origin.X + (float64(feet.X)+0.5)*spec.BlockMeters,
		Y: spec.Origin.Y + float64(feet.Y)*spec.BlockMeters,
		Z: spec.Origin.Z + (float64(feet.Z)+0.5)*spec.BlockMeters,
	}
	if got, ok := cellAt(s.volume, e.Transform.Position); !ok || got != feet {
		t.Fatalf("%s stands in %v, want %v", id, got, feet)
	}
}

// wireDraft checks a draft against the WorldEvent contract, as the runtime
// does when it commits it.
func wireDraft(t testing.TB, s *State, d EventDraft) {
	t.Helper()
	subjects := d.SubjectIDs
	if subjects == nil {
		subjects = []contracts.EntityID{}
	}
	e := contracts.WorldEvent{Seq: 1, WorldID: s.WorldID, Tick: s.Tick, SimMillis: s.SimMillis(), WallUnixMillis: 1,
		ActorID: d.ActorID, SubjectIDs: subjects, CorrelationID: d.CorrelationID, Payload: d.Payload}
	if _, err := contracts.Encode(e); err != nil {
		t.Fatalf("draft %+v failed wire validation: %v", d, err)
	}
}

func setItems(t testing.TB, s *State, id contracts.EntityID, items ...contracts.ItemStack) {
	t.Helper()
	s.Entity(id).Inventory.Items = items
}

func items(s *State, id contracts.EntityID) []contracts.ItemStack {
	return s.Entity(id).Inventory.Items
}
