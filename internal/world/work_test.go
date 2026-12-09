package world

import (
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// workWorld is a 32³ volume at the origin with 0.5 m blocks: bedrock at y0,
// dirt at y1 and stone at y2, air above. It defines the island's move_to and
// the five plan 4 kinds, the island inventory rules and three recipes, and
// holds two empty-handed creatures standing on the stone.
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
	s, err := NewState(b, []contracts.Entity{workCreature("ent_000001", 8, 8), workCreature("ent_000002", 12, 8)})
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
	island, _ := loadIsland(t)
	m, cat := flatInputs(32)
	m.Placement = contracts.PlacementBounds{Min: contracts.BlockPos{X: 1, Y: 1, Z: 1}, Max: contracts.BlockPos{X: 30, Y: 8, Z: 30}}
	m.Inventory = contracts.InventoryRules{Slots: 16, MaxStack: 32}
	for _, def := range island.Actions {
		switch def.Kind {
		case contracts.ActionKindMoveTo, contracts.ActionKindDig, contracts.ActionKindBuildBlock,
			contracts.ActionKindClear, contracts.ActionKindGather, contracts.ActionKindCraft:
			m.Actions = append(m.Actions, def)
		}
	}
	bench := contracts.Slug("test.bench")
	m.Recipes = []contracts.Recipe{
		{RecipeID: "recipe.plank", Inputs: []contracts.ItemStack{{ItemType: "block.log", Quantity: 1}}, Outputs: []contracts.ItemStack{{ItemType: "block.plank", Quantity: 4}}, DurationMillis: 2000},
		{RecipeID: "recipe.cobble", Inputs: []contracts.ItemStack{{ItemType: "block.stone", Quantity: 1}}, Outputs: []contracts.ItemStack{{ItemType: "block.cobble", Quantity: 1}}, DurationMillis: 2000},
		{RecipeID: "recipe.station_test", Inputs: []contracts.ItemStack{{ItemType: "block.log", Quantity: 1}}, Outputs: []contracts.ItemStack{{ItemType: "block.plank", Quantity: 1}}, DurationMillis: 2000, StationAssetID: &bench},
	}
	cat.Assets = append(cat.Assets,
		contracts.AssetDefinition{AssetID: "creature.test", Footprint: contracts.GridFootprint{Width: 2, Depth: 2}},
		contracts.AssetDefinition{AssetID: bench, Footprint: contracts.GridFootprint{Width: 4, Depth: 4}, BlocksNavigation: true, BoundsMeters: contracts.AABB{Max: contracts.Vec3{Y: 1}}},
	)
	if edit != nil {
		edit(&m, &cat)
	}
	w := bt.World(m.Blocks, func(x, y, z int) uint16 {
		switch y {
		case 0:
			return bt.Bedrock
		case 1:
			return bt.Dirt
		case 2:
			return bt.Stone
		}
		return bt.Air
	}, nil, nil)
	w.WorldID = m.WorldID
	return NewBundle(m, cat, w, testBundleID)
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

func stepWork(s *State) StepOutput { return s.Step([]System{ActionSystem{}}) }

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
