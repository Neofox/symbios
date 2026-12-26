package mind

import (
	"testing"

	c "symbios/generated/go/contracts"
)

// Before it has learned about a source, distance conceals what it holds.
// Once learned, a visible source is worth a visit just like a remembered one.
func TestWalksBackForWhatItSaw(t *testing.T) {
	m := New()
	m.born(Birth{Seed: 17})
	const item = "material.honeycomb"
	o := c.Observation{Tick: 100, Scenery: []c.ObservedScenery{{
		ID: "scn_000033", Kind: "scenery.beehive_tree", Stage: new(c.GrowthStageMature),
		Position: c.Vec3{X: 8},
	}}}
	o.Self.Inventory = &c.Inventory{Capacity: 16}
	m.Tick = o.Tick
	m.Known.glimpse(o, o.Tick)
	if m.offering(things(o), item) != nil {
		t.Fatal("knew what the tree held from afar")
	}

	o.Tick++
	o.Self.Transform.Position.X = 6
	hive := &o.Scenery[0]
	hive.Products, hive.Gatherable, hive.Clearable = []c.PlantProduct{{ItemType: item}}, true, true
	m.Tick = o.Tick
	m.Known.glimpse(o, o.Tick)
	m.Known.Beside = string(hive.ID)
	m.Known.learn(Idea{Verb: Gather, Thing: string(hive.ID), Kind: string(hive.Kind)}, Good, []Stack{{item, 1}}, o.Tick, 5)
	o.Tick++
	o.Self.Activity = &c.Activity{Kind: c.ActionKindMoveTo}
	o.Self.Transform.Position.X = 0
	hive.Products, hive.Gatherable, hive.Clearable = nil, false, false
	m.Tick = o.Tick
	m.Known.glimpse(o, o.Tick)
	if p := m.Known.Places[string(hive.ID)]; p.Bared || p.Stood == nil || p.Stood.X != 6 {
		t.Fatal("distance made it think the tree bare or forget where it stood")
	}
	o.Self.Activity = nil
	m.Known.learn(Idea{Verb: Wander}, Good, nil, o.Tick, 5)
	step := &Step{Do: DoGet, Kind: item, Count: 1}
	if !m.pluck(o, things(o), step, item) || m.Doing.Idea.Verb != GoTo || m.Doing.Idea.Thing != string(hive.ID) {
		t.Fatal("did not walk towards the visible source")
	}
	o.Tick++
	o.Self.Transform.Position.X = 6
	m.Tick = o.Tick
	m.Known.glimpse(o, o.Tick)
	o.Self.Transform.Position.X = 0
	if m.offering(things(o), item) != nil {
		t.Fatal("walked back to a tree just seen bare")
	}
}

func TestAnOakNeedsTheRightTool(t *testing.T) {
	o := c.Observation{Scenery: []c.ObservedScenery{{
		ID: "scn_000001", Kind: "flora.oak", Stage: new(c.GrowthStageMature), Clearable: true, Gatherable: true,
		Products: []c.PlantProduct{{ItemType: "material.sap"}, {ItemType: "material.twig"}},
	}}}
	o.Self.Inventory = &c.Inventory{Capacity: 16, Items: []c.ItemStack{
		{ItemType: "tool.knife", Quantity: 1}, {ItemType: "tool.axe", Quantity: 1},
	}}
	tree := things(o)[0]
	if p := tree.harvest(o, []string{"material.sap"}); p == nil || p.ToolItemType == nil || *p.ToolItemType != "tool.knife" {
		t.Fatal("tried to collect sap without a knife")
	}
	if p := tree.harvest(o, []string{"material.twig"}); p == nil || p.ToolItemType != nil || *p.ItemType != "material.twig" {
		t.Fatal("tried to use a knife for a twig")
	}
	if p := tree.harvest(o, []string{"material.nut"}); p != nil {
		t.Fatal("took something else in place of a nut")
	}
	if p := tree.felling(o).ClearParams; p.ToolItemType == nil || *p.ToolItemType != "tool.axe" {
		t.Fatal("left its axe in the pack for a naturally grown oak")
	}
}

// Automatic supply gathering and the choice of a building site must leave
// a productive tree and a wreck alone. Deliberate clearing remains possible.
func TestItSparesWhatCouldBeGathered(t *testing.T) {
	for _, sc := range []c.ObservedScenery{
		{ID: "scn_000033", Kind: "scenery.beehive_tree", Stage: new(c.GrowthStageMature), Products: []c.PlantProduct{{ItemType: "material.honeycomb"}}},
		{ID: "scn_000045", Kind: "scenery.shipwreck", Products: []c.PlantProduct{{ItemType: "curio.sea_chest"}}},
	} {
		m := New()
		m.born(Birth{Seed: 17})
		sc.Gatherable, sc.Clearable = true, true
		o := c.Observation{Tick: 100, Blocks: c.ObservedBlocks{BlockMeters: 0.5}, Scenery: []c.ObservedScenery{sc}}
		m.Tick = o.Tick
		m.Known.glimpse(o, o.Tick)
		m.Known.saw(string(sc.Kind), Fells, "block.plank", true, o.Tick)
		if m.quarry(o, things(o), &Step{Do: DoGet}, "block.plank") {
			t.Errorf("took apart %s to fetch planks", sc.Kind)
		}
		b := &Building{Site: &c.BlockPos{}, Layers: [][]string{{"P"}}}
		if !m.occupied(o, b) {
			t.Errorf("chose to build over %s", sc.Kind)
		}
		if how, _ := m.fell(o, things(o), &Step{Do: DoFell, Thing: string(sc.ID)}, "", ""); how != acting || m.Doing.Command.Action.ClearParams == nil {
			t.Errorf("could not deliberately take down %s", sc.Kind)
		}
	}
}

// Knowing that a post contains planks is not a decision to tear it down.
func TestItOnlyQuarriesLooseMaterials(t *testing.T) {
	for _, tc := range []struct {
		kind, item string
		loose      bool
	}{
		{"scenery.lantern_post", "block.plank", false},
		{"scenery.shipwreck", "block.plank", false},
		{"scenery.boulder_small", "block.stone", true},
		{"scenery.driftwood", "block.log", true},
	} {
		m := New()
		m.born(Birth{Seed: 17})
		o := c.Observation{Tick: 100, Scenery: []c.ObservedScenery{{ID: "scn_000033", Kind: c.Slug(tc.kind), Clearable: true}}}
		m.Tick = o.Tick
		m.Known.glimpse(o, o.Tick)
		m.Known.saw(tc.kind, Fells, tc.item, true, o.Tick)
		if m.quarry(o, things(o), &Step{Do: DoGet}, tc.item) != tc.loose {
			t.Errorf("wrong automatic clearing decision for %s", tc.kind)
		}
		if m.revisit(o, nil, &Step{Do: DoGet}, tc.item) != tc.loose {
			t.Errorf("wrong return trip for %s", tc.kind)
		}
	}
}

func TestGatheringReachIsNotEatingReach(t *testing.T) {
	m := New()
	m.born(Birth{Seed: 17})
	o := c.Observation{Scenery: []c.ObservedScenery{{
		ID: "scn_000033", Kind: "scenery.beehive_tree", Stage: new(c.GrowthStageMature),
		Position: c.Vec3{X: 2.25}, Gatherable: true, Products: []c.PlantProduct{{ItemType: "material.honeycomb"}},
	}}}
	o.Self.Inventory = &c.Inventory{Capacity: 16}
	pick := false
	m.about(o, things(o)[0], func(_ int, i Idea, _ c.ActionParams) {
		if i.Verb == Eat {
			t.Error("tried a bite from outside eating range")
		}
		pick = pick || i.Verb == Gather
	})
	if !pick {
		t.Error("ignored the comb in reach")
	}
}

func TestRoomForEverythingInACrate(t *testing.T) {
	m := New()
	m.born(Birth{Seed: 17})
	crate := c.ItemStack{ItemType: "curio.crate", Quantity: 1}
	plank := c.ItemStack{ItemType: "block.plank", Quantity: 1}
	o := c.Observation{Workshop: &c.WorkshopView{Recipes: []c.RecipeOffer{{
		RecipeID: "recipe.open_crate", Inputs: []c.ItemStack{crate},
		Outputs: []c.ItemStack{plank, {ItemType: "material.glass", Quantity: 2}, {ItemType: "material.rope", Quantity: 1}},
	}}}}
	o.Self.Inventory = &c.Inventory{Capacity: 2, Items: []c.ItemStack{crate, plank}}
	for _, enough := range []bool{false, true} {
		makeIt := false
		m.makings(o, func(_ int, i Idea, _ c.ActionParams) { makeIt = makeIt || i.Verb == Make })
		if makeIt != enough {
			t.Errorf("with %d free places, would open the crate: %v", spare(o), makeIt)
		}
		o.Self.Inventory.Capacity++
	}
}

// A long look at a hive from afar leaves it ready to gather the honey
// when it gets there. It does not start the same wait all over again.
func TestTimeWatchingALandmarkCountsWhenItGetsThere(t *testing.T) {
	m := New()
	m.born(Birth{Seed: 17})
	o := c.Observation{Tick: 100, Scenery: []c.ObservedScenery{{
		ID: "scn_000033", Kind: "scenery.beehive_tree", Position: c.Vec3{X: 8},
	}}}
	o.Self.Inventory = &c.Inventory{Capacity: 16}
	m.Tick = o.Tick
	m.Known.glimpse(o, o.Tick)
	hive := things(o)[0]
	look := Idea{Verb: Watch, Thing: hive.id, Kind: hive.kind}
	for elapsed := 0; elapsed < 28*m.Character.Patient; elapsed += 4000 {
		m.Tick += m.ticks(4000)
		m.Known.learn(look, Good, nil, m.Tick, 5)
	}
	m.Known.learn(Idea{Verb: GoTo, Thing: hive.id, Kind: hive.kind}, Good, nil, m.Tick, 5)
	o.Tick = m.Tick
	o.Self.Transform.Position.X = 6
	o.Scenery[0].Products = []c.PlantProduct{{ItemType: "material.honeycomb"}}
	o.Scenery[0].Gatherable = true
	m.Known.glimpse(o, o.Tick)
	gather := false
	m.about(o, things(o)[0], func(_ int, i Idea, _ c.ActionParams) {
		if i.Verb == Stay {
			t.Error("forgot how long it had watched the hive")
		}
		gather = gather || i.Verb == Gather
	})
	if !gather {
		t.Error("did not consider gathering the honey")
	}
}

// A reachable wreck can fill most of the gap to its distant middle. The
// ground still shows under it, so set things down on the clear side.
func TestSetDownAwayFromAWideLandmark(t *testing.T) {
	m := New()
	m.born(Birth{Seed: 17})
	o := c.Observation{Scenery: []c.ObservedScenery{{
		ID: "scn_000045", Kind: "scenery.shipwreck", Position: c.Vec3{X: 1.25, Y: 0.5, Z: 4.25}, Clearable: true,
	}}}
	o.Blocks.BlockMeters = 0.5
	o.Blocks.Cell = c.BlockPos{X: 14, Y: 1, Z: 8}
	o.Self.Transform.Position = c.Vec3{X: 7.25, Y: 0.5, Z: 4.25}
	for _, x := range []int64{12, 16} {
		o.Blocks.Nearby = append(o.Blocks.Nearby, c.ObservedBlock{B: c.BlockPos{X: x, Z: 8}, Material: "sand"})
	}
	if spots := m.openSpots(o, 1, 1); len(spots) != 1 || spots[0].X != 16 {
		t.Errorf("thought it could set things down at %v", spots)
	}
}
