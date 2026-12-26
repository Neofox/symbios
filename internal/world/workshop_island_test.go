package world

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// Keep the price list independent of the authored file. Compare the complete
// recipe, including actor time and the absence of undeclared prerequisites.
func islandPrices() []c.Recipe {
	var prices []c.Recipe
	one := func(item c.Slug) c.ItemStack { return stack(item, 1) }
	add := func(name, station c.Slug, product c.ItemStack, inputs ...c.ItemStack) *c.Recipe {
		r := c.Recipe{RecipeID: "recipe." + name, Inputs: inputs, Outputs: []c.ItemStack{product}, DurationMillis: 2000}
		if station != "" {
			r.StationAssetID = &station
		}
		prices = append(prices, r)
		return &prices[len(prices)-1]
	}
	const bench, loom, kiln = "station.workbench", "station.loom", "station.kiln"
	plank, log, stone, clay := one("block.plank"), one("block.log"), one("block.stone"), one("block.clay")
	water, rope, glue := one("material.water"), one("material.rope"), one("material.glue")
	sand, mortar := one("block.sand"), one("material.mortar")
	fibre, thread, sap := one("material.flax_fibre"), one("material.thread"), one("material.sap")
	dye, cloth := one("material.dye"), one("material.cloth")
	planks, twigs, cobble := stack("block.plank", 4), stack("material.twig", 2), stack("block.cobble", 2)

	add("knife", "", one("tool.knife"), stone, one("material.twig"))
	// What takes words, a picture, a shape, a letter or a breath is made by hand.
	add("sign", "", one("furniture.sign"), plank, twigs)
	add("easel", "", one("furniture.easel"), plank, twigs, dye).DurationMillis = 3000
	add("carving", "", one("furniture.carving"), stack("block.stone", 2)).DurationMillis = 3000
	add("clay_carving", "", one("furniture.carving"), stack("block.clay", 2)).DurationMillis = 3000
	add("letter_box", "", one("furniture.letter_box"), stack("block.plank", 2), one("material.twig")).DurationMillis = 3000
	add("flute", "", one("tool.flute"), stack("material.reed", 2), one("material.resin")).DurationMillis = 3000
	add("rod", "", one("tool.rod"), twigs, one("material.rope")).DurationMillis = 3000
	fire := c.Slug("station.campfire")
	add("campfire", "", one(fire), stack("block.cobble", 3), twigs).DurationMillis = 4000
	workbench := add("workbench", "", one(bench), planks)
	workbench.ToolItemType, workbench.DurationMillis = ptr(c.Slug("tool.knife")), 5000
	add("kiln", bench, one(kiln), stack("block.stone", 2), stack("block.clay", 2)).DurationMillis = 5000
	add("loom", bench, one(loom), planks, twigs).DurationMillis = 5000
	add("mill", bench, one("station.mill"), stack("block.stone", 2), stack("block.plank", 2), rope).DurationMillis = 5000
	add("still", bench, one("station.still"), stack("block.clay", 2), stack("block.plank", 2)).DurationMillis = 5000
	add("spade", bench, one("tool.spade"), stone, plank).DurationMillis = 4000
	for _, tool := range []c.Slug{"axe", "pick"} {
		add(tool, bench, one("tool."+tool), one("material.iron_ingot"), plank).DurationMillis = 4000
	}
	// 1–6, including both independent bindings and the older hand work.
	add("twig_stool", "", one("furniture.stool"), stack("material.twig", 6)).DurationMillis = 90000
	add("plank", "", planks, log)
	add("stool", bench, one("furniture.stool"), planks, twigs)
	add("glued_stool", bench, one("furniture.stool"), planks, glue)
	add("ladder", "", stack("furniture.ladder", 4), stack("block.plank", 2), rope).DurationMillis = 4000
	add("wet_clay", "", one("material.wet_clay"), clay, water)
	add("brick_wall", "", one("block.brick_wall"), stack("block.brick", 4), mortar)
	add("mortar", "", mortar, sand, clay, water)
	add("mortar_grey", "", mortar, sand, one("block.grey_clay"), water)
	add("mortar_red", "", mortar, sand, one("block.red_clay"), water)
	add("cobble", "", one("block.cobble"), stone)
	add("stone_wall", "", one("block.stone_wall"), cobble, mortar)
	add("glued_stone_wall", "", one("block.stone_wall"), cobble, glue)
	add("window", bench, one("furniture.window"), one("material.glass"), plank).MinLightPermille = ptr(int64(100))
	add("sort_ore", "", one("block.iron_ore"), one("block.ore"))
	// The furniture of a home: what the cottage opens with can be made again.
	iron, reed := one("material.iron_ingot"), func(n int64) c.ItemStack { return stack("material.reed", n) }
	add("table", bench, one("furniture.table"), planks, twigs).DurationMillis = 4000
	bed := add("bed", bench, one("furniture.bed"), planks, stack("material.cloth", 2), reed(4))
	bed.DurationMillis, bed.MinLightPermille = 5000, ptr(int64(100))
	add("door", bench, one("furniture.door"), planks, iron).DurationMillis = 5000
	lantern := add("lantern", bench, one("furniture.lantern"), one("material.glass"), iron, one("material.candle"))
	lantern.DurationMillis, lantern.MinLightPermille = 4000, ptr(int64(100))
	// An open fire of three woods, and what cooks on it. Two points of fuel burn
	// for a minute, and little charcoal is left.
	fired := func(id c.Slug, out c.ItemStack, fuel c.Slug, minutes int64, inputs ...c.ItemStack) {
		r := add(id, fire, out, inputs...)
		r.HeatRequired, r.ProcessMillis, r.FuelItemType = ptr(int64(1)), ptr(minutes*60000), &fuel
	}
	fired("fire_twig", one("material.charcoal"), "material.twig", 4, stack("material.twig", 8))
	fired("fire_plank", one("material.charcoal"), "block.plank", 6, stack("block.plank", 6))
	fired("fire_log", one("material.charcoal"), "block.log", 12, stack("block.log", 3))
	add("stove", "", one("station.stove"), stack("block.cobble", 6), stack("material.wet_clay", 2)).DurationMillis = 5000
	for i, fuel := range []c.ItemStack{stack("material.twig", 8), stack("block.plank", 6), stack("block.log", 3)} {
		// The same wood as in a campfire, and it burns eight times longer.
		fired([]c.Slug{"stove_twig", "stove_plank", "stove_log"}[i], one("material.charcoal"), fuel.ItemType, []int64{32, 48, 96}[i], fuel)
		prices[len(prices)-1].StationAssetID = ptr(c.Slug("station.stove"))
	}
	fired("campfire_soup", one("food.mushroom_soup"), "material.twig", 1, stack("material.mushroom", 2), one("material.herb"), water, twigs)
	fired("campfire_tea", one("food.herb_tea"), "material.twig", 1, one("material.herb"), water, twigs)
	for _, fuel := range []c.ItemStack{twigs, plank} {
		suffix := c.Slug("_twig")
		if fuel == plank {
			suffix = "_plank"
		}
		low := func(name c.Slug, out c.ItemStack, inputs ...c.ItemStack) *c.Recipe {
			r := add(name+suffix, kiln, out, append(inputs, fuel)...)
			r.HeatRequired, r.ProcessMillis, r.FuelItemType = ptr(int64(1)), ptr(int64(60000)), ptr(fuel.ItemType)
			return r
		}
		brick := low("brick", one("block.brick"), one("material.wet_clay"))
		if fuel == twigs {
			brick.RecipeID = "recipe.fire_brick"
			brick.RestrictedAir = ptr(false)
		}
		low("charcoal", one("material.charcoal"), log).RestrictedAir = ptr(true)
		low("bread", one("food.bread"), one("material.flour"), water)
		low("glue", glue, sap)
		herb, flour := one("material.herb"), one("material.flour")
		low("mushroom_soup", one("food.mushroom_soup"), stack("material.mushroom", 2), herb, water)
		low("herb_tea", one("food.herb_tea"), herb, water)
		low("grilled_fish", one("food.grilled_fish"), one("food.fish")).StationAssetID = &fire
		low("berry_pie", one("food.pie"), flour, stack("food.berry", 3))
		low("apple_pie", one("food.pie"), flour, stack("food.apple", 2))
		low("plum_pie", one("food.pie"), flour, stack("food.plum", 2))
	}
	for _, fuel := range []c.ItemStack{one("material.charcoal"), one("block.coal")} {
		suffix := c.Slug("_charcoal")
		if fuel.ItemType == "block.coal" {
			suffix = "_coal"
		}
		high := func(name c.Slug, product, input c.ItemStack) {
			r := add(name+suffix, kiln, product, input, fuel)
			r.HeatRequired, r.ProcessMillis, r.FuelItemType = ptr(int64(2)), ptr(int64(120000)), ptr(fuel.ItemType)
		}
		high("glass", one("material.glass"), sand)
		high("iron_ingot", one("material.iron_ingot"), one("block.iron_ore"))
	}
	// 7–14.
	add("thatch", "", one("block.thatch"), stack("material.reed", 2))
	add("thatch_roof", "", one("block.thatch_roof"), stack("block.thatch", 4), rope)
	add("thread", loom, thread, fibre)
	add("yarn", loom, stack("material.thread", 2), one("material.wool"))
	add("cloth", loom, cloth, thread).MinLightPermille = ptr(int64(100))
	add("bag", loom, one("item.bag"), stack("material.cloth", 2), rope)
	add("flax_rope", "", rope, stack("material.flax_fibre", 3))
	add("reed_rope", "", rope, stack("material.reed", 3))
	add("flour", "station.mill", one("material.flour"), one("material.wheat"))
	add("juice", "", one("food.juice"), stack("food.berry", 3), water)
	add("fermented_drink", "station.still", one("food.fermented_drink"), one("food.juice")).ProcessMillis = ptr(int64(43200000))
	add("torch", "", one("material.torch"), sap, fibre)
	add("dye", "", stack("material.dye", 2), one("material.mushroom"), one("material.herb"))
	add("dyed_cloth", bench, one("material.dyed_cloth"), cloth, dye)
	add("dyed_plank", bench, one("block.dyed_plank"), plank, dye)
	add("felt", "", one("block.felt"), one("material.wool"))
	add("dyed_felt", bench, one("block.dyed_felt"), one("block.felt"), dye)
	add("daub", "", one("material.daub"), one("material.mud"), one("material.reed"))
	add("wattle_wall", "", one("block.wattle_wall"), one("material.daub"), plank)

	add("cut_stone", "", one("block.cut_stone"), stack("block.stone", 2))
	add("clay_tile", "", one("block.clay_tile"), clay)
	add("iron_mosaic", "", one("block.iron_mosaic"), one("block.iron_ore"), one("block.cut_stone"))
	add("paper", bench, one("material.paper"), one("material.bark"), water)
	add("print", bench, one("furniture.print"), one("material.paper"), dye)
	add("candle", bench, one("material.candle"), one("material.resin"), thread)
	add("twigs", "", twigs, one("material.sapling"))
	// Six colours from what grows and lies about, and three blocks in each.
	colour := func(name c.Slug, n int64, from ...c.ItemStack) {
		add(name, "", stack("material."+name, n), append(from, water)...)
	}
	colour("dye_red", 2, stack("food.berry", 2))
	colour("dye_blue", 2, stack("food.plum", 2))
	colour("dye_yellow", 2, one("material.wheat"))
	colour("dye_green", 2, stack("material.herb", 2))
	colour("dye_black", 3, one("material.charcoal"))
	colour("dye_white", 3, one("block.limestone"))
	add("dye_yellow_sulfur", "", stack("material.dye_yellow", 3), one("block.sulfur"), water)
	add("dye_white_salt", "", stack("material.dye_white", 3), one("block.salt"), water)
	for _, name := range []c.Slug{"red", "blue", "yellow", "green", "black", "white"} {
		for _, block := range [][2]c.Slug{{"_plank", "block.plank"}, {"_felt", "block.felt"}, {"_tile", "block.clay_tile"}} {
			if name != "yellow" || block[0] != "_tile" { // that one is made with sulfur
				add(name+block[0], "", stack("block."+name+block[0], 4), stack(block[1], 4), one("material.dye_"+name))
			}
		}
	}
	// Things for a home, and for looking and listening.
	twig, felt := one("material.twig"), one("block.felt")
	thing := func(name, station c.Slug, inputs ...c.ItemStack) *c.Recipe {
		return add(name, station, one("furniture."+name), inputs...)
	}
	thing("chest", "", stack("block.plank", 6), rope)
	thing("chair", "", stack("block.plank", 3), twigs)
	thing("shelf", "", stack("block.plank", 3), twig)
	thing("rug", "", felt, rope)
	thing("flower_pot", "", clay, one("block.loam"), one("material.herb"))
	thing("flag", "", cloth, twigs)
	thing("scarecrow", "", stack("block.thatch", 2), stack("material.twig", 4))
	thing("birdhouse", "", stack("block.plank", 3), one("block.thatch"))
	thing("wind_chime", "", stack("curio.shell", 3), rope, twig)
	thing("sundial", "", stack("block.cut_stone", 2), twig)
	thing("glass_lamp", "", stack("curio.sea_glass", 2), one("material.candle"), twig)
	thing("book", "", stack("material.paper", 3), thread)
	thing("bell", bench, stack("material.iron_ingot", 2), rope)
	thing("telescope", bench, stack("material.glass", 2), iron, stack("block.plank", 2))
	add("drum", "", one("tool.drum"), log, cloth, rope)
	add("drum_felt", "", one("tool.drum"), log, felt, rope)
	fired("vase", one("furniture.vase"), "material.twig", 1, stack("material.wet_clay", 2), twigs)
	prices[len(prices)-1].StationAssetID = ptr(c.Slug(kiln))
	fired("jam", one("food.jam"), "material.twig", 1, stack("food.berry", 3), twigs)
	fired("plum_jam", one("food.jam"), "material.twig", 1, stack("food.plum", 3), twigs)
	fired("baked_apple", one("food.baked_apple"), "material.twig", 1, one("food.apple"), twigs)
	fired("fish_soup", one("food.fish_soup"), "material.twig", 1, one("food.fish"), one("material.herb"), water, twigs)
	fired("pancake", one("food.pancake"), "material.twig", 1, one("material.flour"), water, twigs)
	add("salad", "", one("food.salad"), stack("material.herb", 2), one("food.nut"))
	add("driftwood_twigs", "", stack("material.twig", 3), one("curio.driftwood"))
	add("pine_nuts", "", one("food.nut"), stack("curio.pine_cone", 2))
	add("salted_nut", "", one("food.salted_nut"), one("block.salt"), one("food.nut"))
	add("yellow_tile", "", one("block.yellow_tile"), one("block.sulfur"), one("block.clay_tile"))
	// What an egg is good for, what keeps, what scraps become, and what is in a box.
	twig, berry, egg, fish, coin := one("material.twig"), stack("food.berry", 2), stack("food.egg", 2), stack("food.fish", 2), c.Slug("curio.old_coin")
	overFire := func(name c.Slug, millis int64, product c.ItemStack, inputs ...c.ItemStack) {
		r := add(name, fire, product, inputs...)
		r.FuelItemType, r.HeatRequired, r.ProcessMillis = &twig.ItemType, new(int64(1)), &millis
	}
	comb := one("food.honeycomb")
	add("beeswax_candle", "", one("material.candle"), comb, thread).DurationMillis = 3000
	overFire("honey_cake", 120_000, one("food.cake"), one("food.egg"), comb, stack("material.flour", 2), stack("material.twig", 4))
	overFire("fried_egg", 60_000, one("food.fried_egg"), one("food.egg"), twigs)
	overFire("omelette", 60_000, one("food.omelette"), egg, one("material.herb"), one("material.mushroom"), twigs)
	overFire("cake", 120_000, one("food.cake"), berry, egg, stack("material.flour", 2), stack("material.twig", 4))
	overFire("dried_fish", 120_000, stack("food.dried_fish", 2), one("block.salt"), fish, stack("material.twig", 4))
	overFire("dried_berry", 60_000, stack("food.dried_berry", 4), stack("food.berry", 4), twigs)
	add("compost", "", one("block.compost"), stack("material.scraps", 4))
	add("compost_plants", "", one("block.compost"), stack("material.bark", 3), stack("material.herb", 3))
	add("fence", "", stack("furniture.fence", 2), plank, twigs)
	open := func(name, box c.Slug, holds ...c.ItemStack) {
		r := add(name, "", holds[0], one(box))
		r.Outputs, r.DurationMillis = holds, 3000
	}
	open("open_treasure_box", "curio.treasure_box", one("block.gemstone"), one("curio.figurine"), stack(coin, 4))
	open("open_sea_chest", "curio.sea_chest", one("curio.compass"), stack(coin, 6), stack("material.glass", 2))
	open("open_crate", "curio.crate", planks, stack("material.glass", 2), one("material.iron_ingot"), rope)
	return prices
}

func TestW6IslandCatalog(t *testing.T) {
	m, opening := bt.Island(t)
	prices := islandPrices()
	if len(m.Recipes) != len(prices) {
		t.Errorf("%d recipes, want %d", len(m.Recipes), len(prices))
	}
	for _, r := range m.Recipes {
		if r.StationAssetID == nil && slices.Contains(r.Outputs, stack("block.brick", 1)) {
			t.Error("direct hand brick")
		}
	}
	for _, want := range prices {
		i := slices.IndexFunc(m.Recipes, func(r c.Recipe) bool { return r.RecipeID == want.RecipeID })
		if i < 0 {
			t.Errorf("missing %s", want.RecipeID)
		} else if !reflect.DeepEqual(m.Recipes[i], want) {
			t.Errorf("%s price: %+v, want %+v", want.RecipeID, m.Recipes[i], want)
		}
	}
	t.Run("station must obstruct navigation", func(t *testing.T) {
		if err := bundleError(t, func(_ *c.WorldManifest, cat *c.AssetManifest) {
			for i := range cat.Assets {
				if cat.Assets[i].AssetID == "test.bench" {
					cat.Assets[i].BlocksNavigation = false
				}
			}
		}); err == nil {
			t.Fatal("accepted a walk-through station")
		}
	})
	auditIslandUses(t, m, opening)
	b := islandBundle(t)
	for _, id := range []c.Slug{"recipe.fire_brick", "recipe.brick_plank"} {
		r, _ := b.recipeByID(id)
		r.Inputs = r.Inputs[:1]
		if b.checkRecipe(r) == nil {
			t.Error("accepted missing fuel", id)
		}
	}
	bad := slices.Clone(m.Recipes)
	for i, r := range bad {
		if r.RecipeID == "recipe.kiln" {
			bad[i].Inputs = []c.ItemStack{stack("block.brick", 1)}
		}
	}
	if _, err := recipeDepth(m.Workshop, bad); err == nil {
		t.Fatal("accepted kiln requiring fired bricks")
	}
}

// This is a structural audit, not a claim about travel, available quantities,
// growth or time. Only count seasonal products of species actually present.
func auditIslandUses(t *testing.T, m c.WorldManifest, opening c.BlockWorld) {
	t.Helper()
	_, entities := loadIsland(t)
	raw := map[c.Slug]bool{}
	for _, e := range entities {
		if e.Creature != nil && e.Inventory != nil {
			if !slices.Equal(e.Inventory.Items, []c.ItemStack{stack("food.berry", 3), stack("seed.carrot", 2)}) || e.Inventory.Capacity != 16 {
				t.Fatal(e.Inventory)
			}
			for _, x := range e.Inventory.Items {
				raw[x.ItemType] = true
			}
		}
		// An opening object (the cottage's door, windows, bed, table and
		// lantern) is a raw source of its item: pick_up returns it to the pack.
		if e.PlacedItemType != nil && slices.ContainsFunc(m.Actions, func(a c.ActionDefinition) bool { return a.Kind == c.ActionKindPickUp }) {
			raw[*e.PlacedItemType] = true
		}
		if e.Animal != nil && e.Resource != nil && slices.Contains(e.Affordances, c.ActionKindGather) {
			raw[e.Resource.ResourceType] = true
		}
		if e.WaterBodyID != nil && *e.WaterBodyID == "wb_pond" && slices.Contains(e.Affordances, c.ActionKindDrink) {
			for _, w := range opening.Water {
				if w.ID == *e.WaterBodyID && w.Kind == "pool" && w.VolumeLiters != nil && *w.VolumeLiters > 0 &&
					slices.ContainsFunc(m.Actions, func(a c.ActionDefinition) bool {
						return a.Kind == "gather" && a.Target == "entity_scenery_or_source" && a.RangeMeters == 2.5
					}) {
					raw[waterItem] = true
				}
			}
		}
	}
	present := map[c.BlockMaterialSlug]bool{}
	for _, ch := range opening.Chunks {
		cells, err := blocks.DecodeRuns(ch.Data, len(opening.Materials))
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range cells {
			present[opening.Materials[i]] = true
		}
	}
	useful := map[c.Slug]bool{}
	for _, mat := range m.Blocks.Materials {
		if mat.Placeable {
			useful[c.Slug("block."+mat.Slug)] = true
		}
		if present[mat.Slug] && mat.Diggable {
			raw[*mat.Yields] = true
		}
	}
	for _, profile := range m.Soil.Profiles {
		if profile.MudEligible && profile.CapacityMm > 0 && present[profile.Material] && raw[waterItem] {
			raw["material.mud"] = true
		}
	}
	for _, prop := range opening.Props {
		if prop.Cleared != nil && *prop.Cleared {
			continue
		}
		for _, kind := range m.Scenery {
			if !slices.Contains(kind.AssetIDs, prop.AssetID) {
				continue
			}
			if g := kind.Gather; g != nil && g.Uses > 0 && (prop.GathersLeft == nil || *prop.GathersLeft > 0) {
				for _, x := range g.Yields {
					raw[x.ItemType] = true
				}
			}
			if k := kind.Clear; k != nil {
				for _, x := range k.Yields {
					raw[x.ItemType] = true
				}
			}
		}
	}
	if m.Finds != nil {
		for _, k := range m.Finds.Kinds {
			raw[k.ItemType] = true
		}
		for _, b := range m.Finds.Buried {
			raw[b.ItemType] = true
		}
	}
	for _, a := range m.Animals {
		if a.Lays != nil {
			raw[a.Lays.ItemType] = true
		}
	}
	if m.Workshop.Spoiled != nil {
		raw[*m.Workshop.Spoiled] = true
	}
	// Do not treat a projected empty product as a prepaid harvest. Pin the
	// four yields that require a later harvest window on the named founders.
	founders := map[c.Slug]c.PlantKey{"flora.berry": "ent_000010", "flora.oak": "ent_000011"}
	seasonal := map[c.Slug]c.Slug{"seed.berry": "flora.berry", "seed.oak": "flora.oak", "food.nut": "flora.oak", "material.sap": "flora.oak"}
	for _, sp := range m.Vegetation.Species {
		for _, y := range sp.Yields {
			if y.Mode == "disperse" {
				continue
			}
			for _, p := range opening.Plants {
				if p.Species != sp.Slug {
					continue
				}
				if slices.ContainsFunc(p.Products, func(x c.PlantProduct) bool { return x.ItemType == y.ItemType && x.Fill != "empty" }) ||
					(seasonal[y.ItemType] == sp.Slug && p.OwnerID == founders[sp.Slug] && slices.Contains(y.Stages, c.GrowthStageFruiting)) {
					raw[y.ItemType] = true
					break
				}
			}
			if y.Seed {
				i := slices.IndexFunc(m.Workshop.Items, func(x c.ItemRule) bool { return x.ItemType == y.ItemType })
				if i < 0 {
					t.Fatalf("missing seed row %s", y.ItemType)
				}
				item := m.Workshop.Items[i]
				soils := sp.AllowedSoils
				if y.ItemType == "seed.wheat" || y.ItemType == "seed.flax" {
					soils = item.SowingSoils
					if !slices.Equal(soils, []c.BlockMaterialSlug{"tilled_soil"}) {
						t.Errorf("wrong beds for %s", item.ItemType)
					}
				} else if len(item.SowingSoils) != 0 {
					t.Errorf("unexpected restriction for %s", item.ItemType)
				}
				useful[y.ItemType] = item.SeedSpecies != nil && *item.SeedSpecies == sp.Slug && slices.ContainsFunc(soils, func(soil c.BlockMaterialSlug) bool { return present[soil] })
			}
		}
	}
	required := map[c.Slug]c.Slug{}
	for _, tool := range m.Workshop.Tools {
		useful[tool.ItemType] = len(tool.Uses) > 0
		for _, u := range tool.Uses {
			if u.Action == "gather" && u.Required {
				required[u.Target] = tool.ItemType
			}
		}
	}
	stationItem := map[c.Slug]c.Slug{}
	for _, s := range m.Workshop.Stations {
		stationItem[s.AssetID] = s.ItemType
	}
	for _, obj := range m.Workshop.Objects {
		useful[obj.ItemType] = true
	}
	for _, item := range m.Workshop.Items {
		if item.Edible || item.Drinkable != nil && *item.Drinkable || item.SlotBonus != nil || item.Instrument != nil && *item.Instrument || item.Rod != nil && *item.Rod {
			useful[item.ItemType] = true
		}
	}
	// Forward closure includes the item consumed to place each station
	// and the tool needed to obtain an otherwise inaccessible raw product.
	closure := func(sources map[c.Slug]bool, orders []c.TradeOrder) map[c.Slug]bool {
		have := map[c.Slug]bool{}
		for {
			n := len(have)
			for item := range sources {
				if required[item] == "" || have[required[item]] {
					have[item] = true
				}
			}
			for _, r := range m.Recipes {
				if r.ToolItemType != nil && !have[*r.ToolItemType] || r.StationAssetID != nil && !have[stationItem[*r.StationAssetID]] {
					continue
				}
				if slices.ContainsFunc(r.Inputs, func(x c.ItemStack) bool { return !have[x.ItemType] }) {
					continue
				}
				for _, out := range r.Outputs {
					have[out.ItemType] = true
				}
			}
			for _, order := range orders {
				if !slices.ContainsFunc(order.Wants, func(x c.ItemStack) bool { return !have[x.ItemType] }) {
					for _, g := range order.Gives {
						have[g.ItemType] = true
					}
				}
			}
			if f := m.Workshop.Fishing; f != nil && have["tool.rod"] {
				for _, catch := range f.Catches {
					have[catch.ItemType] = true
				}
			}
			if len(have) == n {
				return have
			}
		}
	}
	orders := m.Finds.Trade.Orders
	local := closure(raw, nil)
	for _, order := range orders {
		for _, w := range order.Wants {
			if !local[w.ItemType] {
				t.Errorf("boat asks for %s which the island cannot supply", w.ItemType)
			}
		}
	}
	have := closure(raw, orders)
	// Follow each intermediate to a real sink. An ingredient in a chain
	// ending in an unused result is itself a dead end.
	for {
		n := len(useful)
		for _, r := range m.Recipes {
			if slices.ContainsFunc(r.Outputs, func(x c.ItemStack) bool { return useful[x.ItemType] }) {
				for _, in := range r.Inputs {
					useful[in.ItemType] = true
				}
			}
		}
		if len(useful) == n {
			break
		}
	}
	var deadEnds []c.Slug
	for _, item := range m.Workshop.Items {
		if !have[item.ItemType] || !useful[item.ItemType] {
			deadEnds = append(deadEnds, item.ItemType)
		}
	}
	stations, tools := len(m.Workshop.Stations), len(m.Workshop.Tools)
	if stations != 7 || tools != 4 || len(deadEnds) != 0 {
		t.Fatal(stations, tools, deadEnds)
	}
	missing := maps.Clone(raw)
	delete(missing, "block.stone")
	delete(missing, "curio.sea_chest") // what somebody else once made is no way round it
	delete(missing, "curio.crate")
	// Without a boat, the workshop must still need its bootstrap stone.
	broken := closure(missing, nil)
	if !closure(missing, orders)["material.glass"] {
		t.Error("the boat did not supply glass for apples")
	}
	if broken["tool.knife"] || broken["station.workbench"] || broken["material.sap"] || broken["material.glass"] {
		t.Error("missing bootstrap stone was not detected")
	}
	// These endpoints serve visual expression: jewel and mosaic inlays,
	// coloured roof tiles and planks, a textile hanging and a paper print.
	for _, id := range []c.Slug{"block.gemstone", "block.iron_mosaic", "block.yellow_tile", "block.dyed_plank", "block.dyed_felt", "material.dyed_cloth", "furniture.print",
		"furniture.sign", "furniture.easel", "furniture.carving", "furniture.letter_box", "tool.flute"} {
		if !have[id] || !useful[id] {
			t.Errorf("cannot display %s", id)
		}
	}
}

func TestW6IslandEffects(t *testing.T) {
	b := islandBundle(t)
	for _, effect := range []struct {
		action         c.ActionKind
		target, tool   c.Slug
		bare, equipped int64
	}{
		{"craft", "recipe.workbench", "tool.knife", 0, 2000},
		{"gather", "material.sap", "tool.knife", 0, 2000},
		{"gather", "material.reed", "tool.knife", 2000, 1000},
		{"clear", "flora.pine", "tool.axe", 2000, 1000},
		{"clear", "flora.beehive_tree", "tool.axe", 2000, 1000},
		{"dig", "dirt", "tool.spade", 2000, 1000},
		{"dig", "stone", "tool.pick", 2000, 1000},
		{"dig", "ore", "tool.pick", 2000, 1000},
		{"dig", "iron_ore", "tool.pick", 2000, 1000},
	} {
		if b.toolMillis(effect.action, effect.target, nil, 2000) != effect.bare ||
			b.toolMillis(effect.action, effect.target, &effect.tool, 2000) != effect.equipped {
			t.Error("tool timing", effect)
		}
	}
	w := b.workshop
	for item, points := range map[c.Slug]int64{"material.twig": 1, "block.plank": 2, "block.coal": 4, "material.charcoal": 4} {
		if w.items[item].Fuel != points {
			t.Error(item, "fuel", w.items[item].Fuel)
		}
	}
	if kiln := w.stations["station.kiln"]; kiln.HeatLimit != 2 || !kiln.RestrictedAir {
		t.Error(kiln)
	}
	bag := w.items["item.bag"]
	if bag.SlotBonus == nil || *bag.SlotBonus != 8 || bag.StackLimit == nil || *bag.StackLimit != 1 {
		t.Error(bag)
	}
	for _, food := range []c.Slug{"food.apple", "food.berry", "food.nut", "food.salted_nut", "food.bread", "food.mushroom_soup", "food.pie", "food.honeycomb", "food.cake"} {
		if !w.items[food].Edible {
			t.Error("inedible", food)
		}
	}
	for item, limit := range map[c.Slug]int64{"food.juice": 4, "food.herb_tea": 4, "food.fermented_drink": 32} {
		drink := w.items[item]
		if drink.Drinkable == nil || !*drink.Drinkable || drink.StackLimit == nil || *drink.StackLimit != limit {
			t.Error(drink)
		}
	}
	for item, light := range map[c.Slug]int64{"material.torch": 300, "material.candle": 150} {
		lamp := w.objects[item]
		if lamp.LightPermille == nil || *lamp.LightPermille != light || lamp.LightRadiusMm == nil || *lamp.LightRadiusMm != light*10 {
			t.Error(lamp)
		}
	}
	if window := w.objects["furniture.window"]; window.TransmissionPermille == nil || *window.TransmissionPermille != 500 {
		t.Error(window)
	}
}

func TestW6IslandPlacements(t *testing.T) {
	s := islandState(t)
	const id = "ent_000001"
	actor := s.Entity(id)
	feet, ok := s.feetOf(actor)
	if !ok || !blockNav(t, s).Standable(feet) {
		t.Fatal("illegal spawn", feet)
	}
	for _, obj := range s.bundle.manifest.Workshop.Objects {
		// Blocking objects only: a walk-through object such as the ladder
		// has its own support rule (ladder_test.go).
		if !s.bundle.assets[obj.AssetID].blocks {
			continue
		}
		t.Run(string(obj.ItemType), func(t *testing.T) {
			// Isolate geometry from inventory. The scripted trip separately
			// pays for each object. Here the real starting position must work.
			for turn := range 4 {
				w := s.Clone()
				setItems(t, w, id, stack(obj.ItemType, 1))
				a := w.Entity(id)
				var p c.PlaceParams
				found := false
				for z := feet.Z - 3; z <= feet.Z+3 && !found; z++ {
					for x := feet.X - 3; x <= feet.X+3; x++ {
						p = c.PlaceParams{ItemType: obj.ItemType, Cell: posOf(Cell{x, feet.Y, z}), Rotation: c.QuarterTurns(turn)}
						if _, why := w.planPlacement(a, p); why == "" {
							found = true
							break
						}
					}
				}
				if !found {
					t.Fatalf("no legal placement from spawn for quarter turn %d", turn)
				}
				cmd := workCommand(w, "cmd_place001", c.ActionParams{PlaceParams: &p})
				o, _ := finishWork(t, w, cmd)
				requireOutcome(t, o, "completed", "")
				e := w.Entity("ent_000002")
				if e == nil || e.AssetID != obj.AssetID || e.Construction == nil || e.Construction.Rotation != p.Rotation || len(items(w, id)) != 0 {
					t.Fatal("placement", e)
				}
				box, err := w.bundle.entityBox(*e)
				if err != nil || !box.blocking {
					t.Fatal("nonblocking object", e, err)
				}
				nav := blockNav(t, w)
				if !box.every(func(c Cell) bool { return c.Y != box.min.Y || !nav.Standable(c) }) {
					t.Fatal("walkable footprint", box)
				}
				if slices.Contains(obj.Affordances, c.ActionKindCraft) && w.craftStations(a, w.visibleEntities(*a), "")[e.ID] == nil {
					t.Fatal("inaccessible after placement", p)
				}
			}
		})
	}
}

func TestW6IslandMaterials(t *testing.T) {
	b := islandBundle(t)
	m := b.manifest
	for i, ms := range []int64{5000, 6000, 1500, 2000, 2000, 3000} {
		mat := m.Blocks.Materials[40+i]
		item := c.Slug("block." + mat.Slug)
		if mat.Category != "building" || !mat.Diggable || !mat.Placeable || mat.Yields == nil || *mat.Yields != item || mat.DigMillis == nil || int64(*mat.DigMillis) != ms {
			t.Fatal(mat)
		}
		if mat.Slug == "brick_wall" || mat.Slug == "stone_wall" || mat.Slug == "wattle_wall" {
			if b.workshop.items[item].Hardness*1000 != ms {
				t.Fatal(item, "hardness differs from dig time")
			}
		}
	}
	plank, dyed := b.workshop.items["block.plank"], b.workshop.items["block.dyed_plank"]
	dyed.ItemType = plank.ItemType
	if !reflect.DeepEqual(plank, dyed) {
		t.Fatal("dyed plank changed properties", plank, dyed)
	}
	cloth, hanging := b.workshop.items["material.cloth"], b.workshop.items["material.dyed_cloth"]
	hanging.ItemType = cloth.ItemType
	if !reflect.DeepEqual(cloth, hanging) || b.workshop.objects["material.dyed_cloth"].AssetID != "furniture.hanging" {
		t.Fatal("dyed cloth", hanging)
	}

	t.Run("shelter and runoff", func(t *testing.T) {
		// Neighbouring beds share the same rain and daylight. An air gap
		// preserves the soil below the thatch. The next exchange can route
		// the water off the roof to the lower, open support.
		m, cat := fieldTestInputs(t)
		m.Clock.StartTimeOfDay = 0.5
		roofID := slices.IndexFunc(m.Blocks.Materials, func(x c.BlockMaterial) bool { return x.Slug == "thatch_roof" })
		if roofID < 0 {
			t.Fatal("missing roof")
		}
		bed, roof, open := Cell{1, 1, 1}, Cell{1, 4, 1}, Cell{2, 1, 1}
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			at := Cell{x, y, z}
			switch at {
			case bed, open:
				return bt.Dirt
			case roof:
				return uint16(roofID)
			}
			return bt.Air
		}, nil)
		for i := range s.weather.Regions {
			s.weather.Regions[i].HumidityPermille = 1000
		}
		if r, ok := s.rainSurface(1, 1); !ok || r != roof {
			t.Fatal(r, ok)
		}
		shaded, _ := s.FieldAt(bed)
		sunny, _ := s.FieldAt(open)
		if shaded.LightPermille != 0 || sunny.LightPermille == 0 || !shaded.HasSoil {
			t.Fatal(shaded, sunny)
		}
		s.admitRain(c.WeatherRegionNorthwest, 4)
		s.flushRain()
		if runoffFilm(t, s, bed) != 0 || runoffFilm(t, s, roof) != 1000 || runoffFilm(t, s, open) != 1000 {
			t.Fatal(s.WaterBudget())
		}
		requireSoilStep(t, s.exchangeSoil(300000))
		runoffFinish(t, s, 8192)
		budget := s.WaterBudget()
		if runoffFilm(t, s, roof) != 0 || runoffFilm(t, s, open) <= 1000 || budget.AdmittedRainML != 2000 || budget.ResidualML != 0 {
			t.Fatal(runoffFilm(t, s, roof), runoffFilm(t, s, open), budget)
		}
	})
}
