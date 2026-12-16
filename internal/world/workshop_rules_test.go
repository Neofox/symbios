package world

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

// A cold bench (from workBundleProps), a hot processing station and a
// retained tool. The two assembly steps and the firing are independent of
// the installed recipes.
func catalogExample(m *c.WorldManifest, _ *c.AssetManifest) {
	w := &m.Workshop
	w.Items = append(w.Items, c.ItemRule{ItemType: "test.kiln"}, c.ItemRule{ItemType: "tool.chisel"}, c.ItemRule{ItemType: "material.water"})
	w.Objects = append(w.Objects, c.ObjectRule{ItemType: "test.kiln", AssetID: "test.rock", Kind: "structure", Affordances: []c.ActionKind{"inspect", "craft"}})
	w.Stations = append(w.Stations, c.StationRule{ItemType: "test.kiln", AssetID: "test.rock", Mode: "processing", HeatLimit: 2, RestrictedAir: true})
	w.Tools = []c.ToolRule{{ItemType: "tool.chisel", Uses: []c.ToolUse{
		{Action: "dig", Target: "stone", SpeedDivisor: 2},
		{Action: "gather", Target: "material.reed", SpeedDivisor: 1, Required: true},
		{Action: "clear", Target: "test.tree", SpeedDivisor: 2},
	}}}
	m.Recipes = []c.Recipe{
		{RecipeID: "r.chisel", DurationMillis: 15, Inputs: []c.ItemStack{stack("block.stone", 1)}, Outputs: []c.ItemStack{stack("tool.chisel", 1)}},
		{RecipeID: "r.shell", DurationMillis: 2000, Inputs: []c.ItemStack{stack("block.clay", 2)}, Outputs: []c.ItemStack{stack("test.kiln", 1)}, ToolItemType: ptr(c.Slug("tool.chisel"))},
		{RecipeID: "r.fire", DurationMillis: 2000, StationAssetID: ptr(c.Slug("test.rock")), ProcessMillis: ptr(int64(120000)),
			FuelItemType: ptr(c.Slug("block.coal")), HeatRequired: ptr(int64(2)), RestrictedAir: ptr(true),
			Inputs: []c.ItemStack{stack("block.clay", 1), stack("block.coal", 1)}, Outputs: []c.ItemStack{stack("block.brick", 1)}},
	}
}

func TestW6Catalog(t *testing.T) {
	t.Run("field items also yielded by blocks", func(t *testing.T) {
		m, _ := flatInputs(32)
		m.Blocks.Materials[0].Yields = ptr(c.Slug("material.mud"))
		m.Blocks.Materials[1].Yields = ptr(c.Slug("seed.carrot"))
		items := flatWorkshop(m.Blocks).Items
		for _, slug := range []c.Slug{"material.mud", "seed.carrot"} {
			count := 0
			for _, item := range items {
				if item.ItemType == slug {
					count++
				}
			}
			if count != 1 {
				t.Errorf("got %d entries for %s", count, slug)
			}
		}
	})
	t.Run("tool and station count once on a path", func(t *testing.T) {
		b, err := workBundle(t, catalogExample)
		if err != nil {
			t.Fatal(err)
		}
		depth, err := recipeDepth(b.manifest.Workshop, b.manifest.Recipes)
		if err != nil || depth != 3 {
			t.Fatal(depth, err)
		}
	})
	t.Run("cyclic kiln", func(t *testing.T) {
		err := bundleError(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
			catalogExample(m, cat)
			m.Recipes[1].Inputs = []c.ItemStack{stack("block.brick", 1)}
			// Even a legal alternative cannot hide this cycle.
			m.Recipes = append(m.Recipes, c.Recipe{RecipeID: "r.alternative", DurationMillis: 100,
				Inputs: []c.ItemStack{stack("block.stone", 1)}, Outputs: []c.ItemStack{stack("block.brick", 1)}})
		})
		if err == nil {
			t.Fatal("accepted cyclic kiln")
		}
		if !strings.Contains(err.Error(), "cycle") {
			t.Fatal(err)
		}
	})
	t.Run("tool requires itself", func(t *testing.T) {
		err := bundleError(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
			catalogExample(m, cat)
			m.Recipes[0].ToolItemType = ptr(c.Slug("tool.chisel"))
		})
		if err == nil || !strings.Contains(err.Error(), "cycle") {
			t.Fatalf("self-dependent tool: %v", err)
		}
	})
	t.Run("longest path", func(t *testing.T) {
		chain := func(n int) func(*c.WorldManifest, *c.AssetManifest) {
			return func(m *c.WorldManifest, _ *c.AssetManifest) {
				m.Recipes = nil
				from := c.Slug("block.stone")
				for i := range n {
					item := c.Slug(fmt.Sprintf("part.p%02d", i))
					m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: item})
					m.Recipes = append(m.Recipes, c.Recipe{RecipeID: "make." + item, DurationMillis: 1,
						Inputs: []c.ItemStack{stack(from, 1)}, Outputs: []c.ItemStack{stack(item, 1)}})
					from = item
				}
				// A shorter route to the penultimate item sorts before the long route.
				shortcut := m.Recipes[n-2]
				shortcut.RecipeID = "a.shortcut"
				shortcut.Inputs = []c.ItemStack{stack("block.stone", 1)}
				m.Recipes = append(m.Recipes, shortcut)
				slices.Reverse(m.Recipes)
			}
		}
		b, err := workBundle(t, chain(12))
		if err != nil {
			t.Fatal(err)
		}
		depth, err := recipeDepth(b.manifest.Workshop, b.manifest.Recipes)
		if err != nil {
			t.Fatal(err)
		}
		if depth != 12 {
			t.Fatal(depth)
		}
		if err := bundleError(t, chain(13)); err == nil {
			t.Fatal("accepted 13 craft steps")
		}
	})
	t.Run("renamed recipe", func(t *testing.T) {
		b, err := workBundle(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
			catalogExample(m, cat)
			other := m.Recipes[1]
			other.RecipeID = "another.id"
			m.Recipes = append(m.Recipes, other)
		})
		if err != nil {
			t.Fatal(err)
		}
		r, ok := b.recipeByID("another.id")
		r.RecipeID = "r.shell"
		if !ok || !reflect.DeepEqual(r, b.manifest.Recipes[1]) {
			t.Fatalf("renamed recipe changed: %+v", r)
		}
		for _, id := range []c.Slug{"r.shell", "another.id"} {
			g := b.workshop.toolGroups[toolTarget{c.ActionKindCraft, id}]
			if !g.required || g.divisors["tool.chisel"] != 1 {
				t.Fatalf("%s lost its retained tool", id)
			}
		}
		if _, ok := b.recipeByID("unknown"); ok {
			t.Fatal("found nonexistent recipe")
		}
		if item, ok := b.itemRule("block.coal"); !ok || item.Fuel != 4 {
			t.Fatal(item)
		}
	})
	t.Run("renamed hand craft has identical results", func(t *testing.T) {
		run := func(id c.Slug) []c.InventoryChangedEvent {
			s := workWorldWith(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
				other := m.Recipes[0]
				other.RecipeID = "another.id"
				m.Recipes = append(m.Recipes, other)
			})
			setItems(t, s, "ent_000001", stack("block.log", 1))
			cmd := workCommand(s, "cmd_rename001", craftAction(id))
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), c.ActionStatusAccepted, "")
			var out StepOutput
			for range 20 {
				out = stepActions(t, s)
			}
			requireOutcome(t, outcomeOf(t, s, cmd.CommandID), c.ActionStatusCompleted, "")
			return inventoryDrafts(out)
		}
		if a, b := run("recipe.plank"), run("another.id"); len(a) != 2 || !slices.Equal(a, b) {
			t.Fatal(a, b)
		}
	})
	t.Run("explicit tool groups", func(t *testing.T) {
		b, err := workBundle(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
			catalogExample(m, cat)
			m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: "tool.knife"})
			m.Workshop.Tools = append(m.Workshop.Tools, c.ToolRule{ItemType: "tool.knife", Uses: []c.ToolUse{
				{Action: "gather", Target: "material.reed", SpeedDivisor: 2, Required: true},
				{Action: "craft", Target: "r.chisel", SpeedDivisor: 3},
			}})
		})
		if err != nil {
			t.Fatal(err)
		}
		g := b.workshop.toolGroups[toolTarget{c.ActionKindGather, "material.reed"}]
		if !g.required || g.divisors["tool.chisel"] != 1 || g.divisors["tool.knife"] != 2 {
			t.Fatal("lost a tool choice")
		}
		g = b.workshop.toolGroups[toolTarget{c.ActionKindCraft, "r.chisel"}]
		if g.required || g.divisors["tool.knife"] != 3 {
			t.Fatal("lost optional speed factor")
		}
	})
	t.Run("processing deadlines", func(t *testing.T) {
		for _, tc := range []struct {
			name            string
			processing      bool
			actor, deadline c.DurationMillis
			wantOK          bool
		}{
			{"short hand and bench work", false, 500, 500, true},
			{"pickup exceeds deadline", true, 500, 500, false},
			{"shortened load", true, 1999, 2000, false},
			{"extended load", true, 2001, 3000, false},
			{"load exceeds deadline", true, 2000, 1999, false},
			{"load at deadline", true, 2000, 2000, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				err := bundleError(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
					if tc.processing {
						catalogExample(m, cat)
					}
					for i := range m.Recipes {
						m.Recipes[i].DurationMillis = 500
						if m.Recipes[i].ProcessMillis != nil {
							m.Recipes[i].DurationMillis = tc.actor
						}
					}
					for i := range m.Actions {
						if m.Actions[i].Kind == c.ActionKindCraft {
							m.Actions[i].MaxDurationMillis = tc.deadline
						}
					}
				})
				if (err == nil) != tc.wantOK {
					t.Fatalf("actor %d ms, deadline %d ms: %v", tc.actor, tc.deadline, err)
				}
			})
		}
	})
	t.Run("cold processing and a decorative copy", func(t *testing.T) {
		b, err := workBundle(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
			catalogExample(m, cat)
			m.Workshop.Stations[1].HeatLimit = 0
			m.Workshop.Stations[1].RestrictedAir = false
			r := &m.Recipes[2]
			r.Inputs = r.Inputs[:1]
			r.HeatRequired, r.FuelItemType, r.RestrictedAir = nil, nil, nil
			r.ProcessMillis = ptr(int64(43200000))
			m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: "test.model"})
			m.Workshop.Objects = append(m.Workshop.Objects, c.ObjectRule{ItemType: "test.model", AssetID: "test.rock", Kind: "prop", Affordances: []c.ActionKind{"inspect"}})
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := b.workshop.stations["test.model"]; ok {
			t.Fatal("decorative copy acquired station capability")
		}
	})
	t.Run("sowing soils refine eligible seed beds", func(t *testing.T) {
		for _, soil := range []c.BlockMaterialSlug{"stone", "dirt"} {
			err := bundleError(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
				m.Soil.Profiles = []c.SoilProfile{{Material: "stone", CapacityMm: 100}}
				seedTestPlants(t, m, nil)
				for i := range m.Vegetation.Species[0].Stages {
					m.Vegetation.Species[0].Stages[i].Assets = []c.Slug{"test.tree"}
				}
				for i := range m.Workshop.Items {
					item := &m.Workshop.Items[i]
					if item.ItemType == "seed.carrot" {
						item.SeedSpecies = ptr(c.Slug("flora.carrot"))
						item.SowingSoils = []c.BlockMaterialSlug{soil}
					}
				}
			})
			if (err == nil) != (soil == "stone") {
				t.Fatalf("%s: %v", soil, err)
			}
		}
	})
	for _, tc := range []struct {
		name string
		edit func(*c.WorldManifest)
	}{
		{"missing table", func(m *c.WorldManifest) { m.Workshop.Tools = nil; m.Recipes[1].ToolItemType = nil }},
		{"duplicate item", func(m *c.WorldManifest) { m.Workshop.Items = append(m.Workshop.Items, m.Workshop.Items[0]) }},
		{"unknown seed species", func(m *c.WorldManifest) { m.Workshop.Items[0].SeedSpecies = ptr(c.Slug("missing")) }},
		{"unbound soil", func(m *c.WorldManifest) { m.Workshop.Items[0].SowingSoils = []c.BlockMaterialSlug{"stone"} }},
		{"missing item", func(m *c.WorldManifest) {
			m.Workshop.Items = slices.DeleteFunc(m.Workshop.Items, func(item c.ItemRule) bool { return item.ItemType == "block.dirt" })
		}},
		{"missing scenery yield", func(m *c.WorldManifest) { m.Scenery[0].Clear.Yields[0].ItemType = "missing" }},
		{"zero stack limit", func(m *c.WorldManifest) { m.Workshop.Items[0].StackLimit = ptr(int64(0)) }},
		{"unknown supply", func(m *c.WorldManifest) {
			m.ResourceSupplies = []c.ResourceSupply{{ItemType: "missing", DurationMillis: 1}}
		}},
		{"finite supply", func(m *c.WorldManifest) {
			m.ResourceSupplies = []c.ResourceSupply{{ItemType: "block.coal", Renewable: true, DurationMillis: 1}}
		}},
		{"water supply", func(m *c.WorldManifest) {
			m.ResourceSupplies = []c.ResourceSupply{{ItemType: "material.water", DurationMillis: 1}}
		}},
		{"duplicate tool", func(m *c.WorldManifest) { m.Workshop.Tools = append(m.Workshop.Tools, m.Workshop.Tools[0]) }},
		{"wrong tool target", func(m *c.WorldManifest) { m.Workshop.Tools[0].Uses[0].Target = "material.reed" }},
		{"wrong tool action", func(m *c.WorldManifest) { m.Workshop.Tools[0].Uses[0].Action = "eat" }},
		{"duplicate use", func(m *c.WorldManifest) { u := &m.Workshop.Tools[0].Uses; *u = append(*u, (*u)[0]) }},
		{"contradictory use", func(m *c.WorldManifest) {
			m.Workshop.Tools = append(m.Workshop.Tools, c.ToolRule{ItemType: "block.log", Uses: []c.ToolUse{{Action: "gather", Target: "material.reed", SpeedDivisor: 2}}})
		}},
		{"optional tool consumed", func(m *c.WorldManifest) {
			m.Workshop.Tools[0].Uses = append(m.Workshop.Tools[0].Uses, c.ToolUse{Action: "craft", Target: "r.fire", SpeedDivisor: 1})
			m.Recipes[2].Inputs[0] = stack("tool.chisel", 1)
		}},
		{"unbound requirement", func(m *c.WorldManifest) {
			m.Workshop.Tools[0].Uses = append(m.Workshop.Tools[0].Uses, c.ToolUse{Action: "craft", Target: "r.fire", SpeedDivisor: 1, Required: true})
		}},
		{"unknown asset", func(m *c.WorldManifest) {
			m.Workshop.Objects[1].AssetID = "unknown"
			m.Workshop.Stations[1].AssetID = "unknown"
		}},
		{"shared station asset", func(m *c.WorldManifest) {
			m.Workshop.Objects[1].AssetID = "test.bench"
			m.Workshop.Stations[1].AssetID = "test.bench"
		}},
		{"no station object", func(m *c.WorldManifest) { m.Workshop.Objects = m.Workshop.Objects[:1] }},
		{"station model mismatch", func(m *c.WorldManifest) { m.Workshop.Objects[1].AssetID = "test.bush" }},
		{"no craft affordance", func(m *c.WorldManifest) { m.Workshop.Objects[1].Affordances = []c.ActionKind{"inspect"} }},
		{"impossible affordance", func(m *c.WorldManifest) { m.Workshop.Objects[1].Affordances = []c.ActionKind{"gather", "craft"} }},
		{"bad kind", func(m *c.WorldManifest) { m.Workshop.Objects[0].Kind = "creature" }},
		{"unpaired light", func(m *c.WorldManifest) { m.Workshop.Objects[0].LightPermille = ptr(int64(20)) }},
		{"light radius", func(m *c.WorldManifest) {
			m.Workshop.Objects[0].LightPermille, m.Workshop.Objects[0].LightRadiusMm = ptr(int64(20)), ptr(int64(3001))
		}},
		{"duplicate recipe", func(m *c.WorldManifest) { m.Recipes[0].RecipeID = "r.shell" }},
		{"duplicate input", func(m *c.WorldManifest) { r := &m.Recipes[2]; r.Inputs = append(r.Inputs, r.Inputs[1]) }},
		{"duplicate output", func(m *c.WorldManifest) { r := &m.Recipes[2]; r.Outputs = append(r.Outputs, r.Outputs[0]) }},
		{"free output", func(m *c.WorldManifest) { m.Recipes[0].Inputs = nil }},
		{"no output", func(m *c.WorldManifest) { m.Recipes[0].Outputs = nil }},
		{"unknown input", func(m *c.WorldManifest) { m.Recipes[0].Inputs[0].ItemType = "missing" }},
		{"unknown output", func(m *c.WorldManifest) { m.Recipes[0].Outputs[0].ItemType = "missing" }},
		{"raw water", func(m *c.WorldManifest) { m.Recipes[0].Outputs[0].ItemType = "material.water" }},
		{"unknown tool", func(m *c.WorldManifest) { m.Recipes[1].ToolItemType = ptr(c.Slug("block.log")) }},
		{"consumed tool", func(m *c.WorldManifest) { m.Recipes[1].Inputs[0].ItemType = "tool.chisel" }},
		{"unknown station", func(m *c.WorldManifest) { m.Recipes[2].StationAssetID = ptr(c.Slug("test.tree")) }},
		{"actor duration", func(m *c.WorldManifest) { m.Recipes[2].DurationMillis = 120001 }},
		{"accelerated load", func(m *c.WorldManifest) {
			m.Workshop.Tools[0].Uses = append(m.Workshop.Tools[0].Uses, c.ToolUse{Action: "craft", Target: "r.fire", SpeedDivisor: 2})
		}},
		{"processing duration", func(m *c.WorldManifest) { m.Recipes[2].ProcessMillis = ptr(int64(43200001)) }},
		{"no processing duration", func(m *c.WorldManifest) { m.Recipes[2].ProcessMillis = nil }},
		{"cold processing on bench", func(m *c.WorldManifest) {
			m.Recipes[0].StationAssetID = ptr(c.Slug("test.bench"))
			m.Recipes[0].ProcessMillis = ptr(int64(1))
		}},
		{"fuel on bench", func(m *c.WorldManifest) {
			m.Recipes[2].StationAssetID = ptr(c.Slug("test.bench"))
			m.Recipes[2].ProcessMillis = nil
		}},
		{"station heat", func(m *c.WorldManifest) { m.Workshop.Stations[1].HeatLimit = 1 }},
		{"air control", func(m *c.WorldManifest) { m.Workshop.Stations[1].RestrictedAir = false }},
		{"no fuel", func(m *c.WorldManifest) { m.Recipes[2].FuelItemType = nil }},
		{"absent fuel", func(m *c.WorldManifest) { m.Recipes[2].FuelItemType = ptr(c.Slug("block.plank")) }},
		{"low fuel", func(m *c.WorldManifest) {
			for i := range m.Workshop.Items {
				if m.Workshop.Items[i].ItemType == "block.coal" {
					m.Workshop.Items[i].Fuel = 3
				}
			}
		}},
		{"low heat", func(m *c.WorldManifest) {
			m.Recipes[2].Inputs[1] = stack("block.plank", 2)
			m.Recipes[2].FuelItemType = ptr(c.Slug("block.plank"))
		}},
		{"fuel outlasts process", func(m *c.WorldManifest) { *m.Recipes[2].ProcessMillis -= 1 }},
		{"process outlasts fuel", func(m *c.WorldManifest) { *m.Recipes[2].ProcessMillis += heatUnitMillis }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bundleError(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
				catalogExample(m, cat)
				tc.edit(m)
			})
			if err == nil {
				t.Fatal("invalid catalog accepted")
			}
		})
	}
}

func TestW6CollectibleBatches(t *testing.T) {
	for _, tc := range []struct {
		name                                 string
		quantity, limit, maxStack, selfBonus int64
		extraBonuses                         []int64
		fits                                 bool
	}{
		{"hard stack cap", 65, 1, 32, 63, nil, false},
		{"own bonus at hard cap", 64, 1, 32, 63, nil, true},
		{"base slots", 17, 1, 32, 0, nil, false},
		{"manifest stack limit", 33, 100, 2, 0, nil, false},
		{"bag needs its own slot", 18, 1, 32, 0, []int64{2}, false},
		{"bag gives one net slot", 17, 1, 32, 0, []int64{2}, true},
		{"two different bags", 20, 1, 32, 0, []int64{3, 3}, true},
		{"same bag never counted twice", 19, 1, 32, 2, nil, false},
		{"choose largest bonus first", 63, 1, 32, 0, []int64{2, 48}, true},
		{"bag exceeds slot ceiling", 64, 1, 32, 0, []int64{63}, false},
		{"bag exceeds unit ceiling", 10000, 500, 500, 0, []int64{8}, false},
		{"bag fills last unit", 9999, 500, 500, 0, []int64{8}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bundleError(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
				catalogExample(m, cat)
				m.Inventory.MaxStack = tc.maxStack
				result := c.ItemRule{ItemType: "test.result", StackLimit: &tc.limit}
				if tc.selfBonus != 0 {
					result.SlotBonus = &tc.selfBonus
				}
				m.Workshop.Items = append(m.Workshop.Items, result)
				for i, n := range tc.extraBonuses {
					m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: c.Slug(fmt.Sprintf("test.bag%d", i)), SlotBonus: &n})
				}
				m.Recipes[2].Outputs = []c.ItemStack{stack(result.ItemType, tc.quantity)}
			})
			if (err == nil) != tc.fits || err != nil && !strings.Contains(err.Error(), "cannot collect") {
				t.Fatalf("collectible=%t, got %v", tc.fits, err)
			}
		})
	}
}
