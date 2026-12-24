package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

const (
	waterItem               c.Slug = "material.water"
	processingLoadMillis           = 2000
	processingCollectMillis        = 1000
	heatUnitMillis                 = 60000
)

// The private manifest owns all slices and defines publication order. These
// indexes are for lookup only, never for selecting a recipe, station or tool.
type workshopCatalog struct {
	items          map[c.Slug]c.ItemRule
	recipes        map[c.Slug]c.Recipe
	objects        map[c.Slug]c.ObjectRule
	stations       map[c.Slug]c.StationRule // by placed item
	stationByAsset map[c.Slug]c.StationRule // by recipe requirement
	toolGroups     map[toolTarget]toolGroup
}

// Dig names a material (stone), gather a product (material.sap), clear a
// species or static scenery kind, and craft a recipe ID. All tools offered
// for a target agree whether bare hands are allowed.
type toolTarget struct {
	action c.ActionKind
	target c.Slug
}

type toolGroup struct {
	required bool
	divisors map[c.Slug]int64 // retained item -> speed divisor
}

func (b *Bundle) itemRule(item c.Slug) (c.ItemRule, bool) {
	r, ok := b.workshop.items[item]
	return r, ok
}

func (b *Bundle) recipeByID(id c.Slug) (c.Recipe, bool) {
	r, ok := b.workshop.recipes[id]
	return r, ok
}

// maxRecipes bounds the catalog. What one creature can make at once is far less:
// an observation offers 128 at most.
const maxRecipes = 256

func (b *Bundle) compileWorkshop() error {
	if def, ok := b.manifestDefinition(c.ActionKindPlant); ok && (def.Target != c.ActionTargetKindCell || def.MaxDurationMillis < gardenMillis) {
		return fmt.Errorf("world: invalid plant target or duration")
	}
	if def, ok := b.manifestDefinition(c.ActionKindWater); ok && (def.Target != c.ActionTargetKindEntityOrCell && def.Target != c.ActionTargetKindEntity || def.MaxDurationMillis < gardenMillis) {
		return fmt.Errorf("world: invalid water target or duration")
	}
	if def, ok := b.manifestDefinition(c.ActionKindPickUp); ok && (def.Target != c.ActionTargetKindEntity || def.MaxDurationMillis < pickUpMillis) {
		return fmt.Errorf("world: invalid pick_up target or duration")
	}
	for kind, want := range map[c.ActionKind]struct {
		target c.ActionTargetKind
		millis int64
	}{
		c.ActionKindInscribe:   {c.ActionTargetKindEntity, maxInscribeMillis},
		c.ActionKindPlay:       {c.ActionTargetKindNone, maxTuneMillis},
		c.ActionKindPostLetter: {c.ActionTargetKindEntity, maxPostMillis},
	} {
		if def, ok := b.manifestDefinition(kind); ok && (def.Target != want.target || int64(def.MaxDurationMillis) < want.millis) {
			return fmt.Errorf("world: an action to create has a wrong target or duration")
		}
	}
	rules := b.manifest.Workshop
	if rules.Items == nil || rules.Tools == nil || rules.Stations == nil || rules.Objects == nil {
		return fmt.Errorf("world: explicit workshop arrays required")
	}
	if _, err := c.Encode(rules); err != nil {
		return fmt.Errorf("world: workshop: %w", err)
	}
	if len(b.manifest.Recipes) > maxRecipes {
		return fmt.Errorf("world: at most %d recipes", maxRecipes)
	}
	w := &b.workshop
	w.items = make(map[c.Slug]c.ItemRule, len(rules.Items))
	for _, item := range rules.Items {
		if _, dup := b.itemRule(item.ItemType); dup {
			return fmt.Errorf("world: duplicate workshop item %s", item.ItemType)
		}
		if item.ItemType == waterItem && item.Edible {
			return fmt.Errorf("world: raw water is not food")
		}
		if err := b.checkSowing(item); err != nil {
			return err
		}
		w.items[item.ItemType] = item
	}
	targets, err := b.workshopSources()
	if err != nil {
		return err
	}
	if err := b.compileFishing(rules); err != nil {
		return err
	}
	if err := b.compileObjects(rules); err != nil {
		return err
	}
	w.recipes = make(map[c.Slug]c.Recipe, len(b.manifest.Recipes))
	craft, ok := b.manifestDefinition(c.ActionKindCraft)
	for _, r := range b.manifest.Recipes {
		if _, dup := b.recipeByID(r.RecipeID); dup {
			return fmt.Errorf("world: duplicate recipe %s", r.RecipeID)
		}
		if !ok || r.DurationMillis > craft.MaxDurationMillis {
			return fmt.Errorf("world: recipe %s outside craft duration", r.RecipeID)
		}
		// A paid batch must be collectible under the same craft deadline.
		// Only the time between loading and collection is station work.
		if r.ProcessMillis != nil && (r.DurationMillis != processingLoadMillis || processingCollectMillis > craft.MaxDurationMillis) {
			return fmt.Errorf("world: recipe %s requires a %d ms load and %d ms collection", r.RecipeID, processingLoadMillis, processingCollectMillis)
		}
		if err := b.checkRecipe(r); err != nil {
			return fmt.Errorf("world: recipe %s: %w", r.RecipeID, err)
		}
		w.recipes[r.RecipeID] = r
		targets[toolTarget{c.ActionKindCraft, r.RecipeID}] = true
	}
	if err := b.compileTools(rules.Tools, targets); err != nil {
		return err
	}
	_, err = recipeDepth(rules, b.manifest.Recipes)
	return err
}

func (b *Bundle) checkSowing(item c.ItemRule) error {
	if item.SeedSpecies == nil {
		if item.SowingSoils != nil {
			return fmt.Errorf("world: sowing soils without species for %s", item.ItemType)
		}
		return nil
	}
	sp := b.species[*item.SeedSpecies]
	if sp == nil {
		return fmt.Errorf("world: unknown seed species %s", *item.SeedSpecies)
	}
	if y := sp.yields[item.ItemType]; y == nil || !y.Seed || y.Mode != c.PlantYieldModeGather {
		return fmt.Errorf("world: %s is not a harvestable seed of %s", item.ItemType, sp.Slug)
	}
	for _, soil := range item.SowingSoils {
		if !slices.Contains(sp.AllowedSoils, soil) {
			return fmt.Errorf("world: invalid sowing soil %s for %s", soil, item.ItemType)
		}
	}
	return nil
}

// Check every potential inventory source, even when a given export contains
// none of it. Dispersal-only products never enter inventory. Raw water can
// come only from debiting a liquid body, never from a generic yield or node.
func (b *Bundle) workshopSources() (map[toolTarget]bool, error) {
	targets := make(map[toolTarget]bool)
	yield := func(item c.Slug) error {
		if _, ok := b.itemRule(item); !ok || item == waterItem {
			return fmt.Errorf("world: invalid workshop yield %s", item)
		}
		return nil
	}
	for i, mat := range b.manifest.Blocks.Materials {
		if mat.Placeable {
			item := c.Slug("block." + mat.Slug)
			if _, ok := b.itemRule(item); !ok {
				return nil, fmt.Errorf("world: missing placeable item %s", item)
			}
		}
		if mat.Diggable {
			targets[toolTarget{c.ActionKindDig, c.Slug(mat.Slug)}] = true
			if err := yield(*mat.Yields); err != nil {
				return nil, err
			}
			if wet, ok := saturatedDigYield(b.fields.profiles[i]); ok {
				if err := yield(wet); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, kind := range b.manifest.Scenery {
		if g := kind.Gather; g != nil {
			item := g.Yields[0].ItemType // initScenery requires exactly one
			if err := yield(item); err != nil {
				return nil, err
			}
			targets[toolTarget{c.ActionKindGather, item}] = true
		}
		if clear := kind.Clear; clear != nil {
			targets[toolTarget{c.ActionKindClear, kind.Kind}] = true
			for _, out := range clear.Yields {
				if err := yield(out.ItemType); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, sp := range b.manifest.Vegetation.Species {
		for _, y := range sp.Yields {
			if y.Mode == c.PlantYieldModeDisperse {
				continue
			}
			if err := yield(y.ItemType); err != nil {
				return nil, err
			}
			if y.Mode == c.PlantYieldModeGather {
				targets[toolTarget{c.ActionKindGather, y.ItemType}] = true
			}
			if y.Mode == c.PlantYieldModeClear || y.ClearReserve != nil {
				targets[toolTarget{c.ActionKindClear, sp.Slug}] = true
			}
		}
	}
	for _, supply := range b.manifest.ResourceSupplies {
		// compileSupplies already checks the ground-yield renewal prohibition.
		if err := yield(supply.ItemType); err != nil {
			return nil, err
		}
		targets[toolTarget{c.ActionKindGather, supply.ItemType}] = true
	}
	return targets, nil
}

func (b *Bundle) compileObjects(rules c.WorkshopRules) error {
	w := &b.workshop
	w.objects = make(map[c.Slug]c.ObjectRule, len(rules.Objects))
	for _, obj := range rules.Objects {
		_, item := b.itemRule(obj.ItemType)
		_, dup := w.objects[obj.ItemType]
		asset, model := b.assets[obj.AssetID]
		if obj.ItemType == waterItem || !item || dup || !model || asset.size.Width < 1 || asset.size.Depth < 1 || asset.top <= 0 {
			return fmt.Errorf("world: invalid or duplicate object %s with asset %s", obj.ItemType, obj.AssetID)
		}
		switch obj.Kind {
		case c.EntityKindFurniture, c.EntityKindStructure, c.EntityKindProp:
		default:
			return fmt.Errorf("world: invalid placed object kind %s", obj.Kind)
		}
		for _, kind := range obj.Affordances {
			switch kind {
			case c.ActionKindInspect, c.ActionKindCraft, c.ActionKindRest, c.ActionKindSleep, c.ActionKindInscribe, c.ActionKindPostLetter, c.ActionKindPutIn, c.ActionKindTakeOut:
			default:
				return fmt.Errorf("world: placed object %s cannot offer %s", obj.ItemType, kind)
			}
		}
		if slices.Contains(obj.Affordances, c.ActionKindInscribe) != (len(obj.Bears) > 0) ||
			slices.Contains(obj.Affordances, c.ActionKindPostLetter) != (obj.LetterBox != nil && *obj.LetterBox) ||
			slices.Contains(obj.Affordances, c.ActionKindPutIn) != (obj.Slots != nil) || slices.Contains(obj.Affordances, c.ActionKindTakeOut) != (obj.Slots != nil) {
			return fmt.Errorf("world: object %s offers what it cannot bear or take in", obj.ItemType)
		}
		if (obj.LightPermille == nil) != (obj.LightRadiusMm == nil) {
			return fmt.Errorf("world: incomplete light for %s", obj.ItemType)
		}
		if !b.checkClimbable(obj, asset) {
			return fmt.Errorf("world: climbable object %s needs a walk-through asset of exactly one block", obj.ItemType)
		}
		w.objects[obj.ItemType] = obj
	}
	w.stations = make(map[c.Slug]c.StationRule, len(rules.Stations))
	w.stationByAsset = make(map[c.Slug]c.StationRule, len(rules.Stations))
	for _, station := range rules.Stations {
		_, dup := w.stations[station.ItemType]
		_, shared := w.stationByAsset[station.AssetID]
		obj, ok := w.objects[station.ItemType]
		if dup || shared || !ok || obj.AssetID != station.AssetID || !slices.Contains(obj.Affordances, c.ActionKindCraft) {
			return fmt.Errorf("world: invalid or duplicate station %s with asset %s", station.ItemType, station.AssetID)
		}
		if !b.assets[station.AssetID].blocks {
			return fmt.Errorf("world: station %s must block navigation", station.ItemType)
		}
		if station.Mode == c.StationModeHandsOn && station.HeatLimit > 0 || station.RestrictedAir && station.HeatLimit == 0 {
			return fmt.Errorf("world: invalid heat capability for %s", station.ItemType)
		}
		w.stations[station.ItemType] = station
		w.stationByAsset[station.AssetID] = station
	}
	for _, obj := range rules.Objects {
		if _, station := w.stations[obj.ItemType]; !station && slices.Contains(obj.Affordances, c.ActionKindCraft) {
			return fmt.Errorf("world: object %s offers craft without a station", obj.ItemType)
		}
	}
	return nil
}

func (b *Bundle) compileTools(tools []c.ToolRule, targets map[toolTarget]bool) error {
	groups := make(map[toolTarget]toolGroup)
	seen := make(map[c.Slug]bool, len(tools))
	for _, tool := range tools {
		if _, ok := b.itemRule(tool.ItemType); !ok || seen[tool.ItemType] {
			return fmt.Errorf("world: unknown or duplicate tool %s", tool.ItemType)
		}
		seen[tool.ItemType] = true
		for _, use := range tool.Uses {
			key := toolTarget{use.Action, use.Target}
			if _, ok := b.manifestDefinition(use.Action); !ok || !targets[key] {
				return fmt.Errorf("world: invalid use of %s for %s %s", tool.ItemType, use.Action, use.Target)
			}
			if use.Action == c.ActionKindCraft {
				r, _ := b.recipeByID(use.Target)
				if r.ProcessMillis != nil && use.SpeedDivisor != 1 {
					return fmt.Errorf("world: tool %s cannot shorten the fixed load for %s", tool.ItemType, r.RecipeID)
				}
				if use.Required != (r.ToolItemType != nil) || r.ToolItemType != nil && *r.ToolItemType != tool.ItemType {
					return fmt.Errorf("world: tool %s conflicts with recipe %s", tool.ItemType, r.RecipeID)
				}
			}
			g, exists := groups[key]
			if !exists {
				g = toolGroup{required: use.Required, divisors: make(map[c.Slug]int64)}
				groups[key] = g
			}
			if g.required != use.Required || g.divisors[tool.ItemType] != 0 {
				return fmt.Errorf("world: conflicting tool uses for %s %s", use.Action, use.Target)
			}
			g.divisors[tool.ItemType] = use.SpeedDivisor
		}
	}
	// Recipe.ToolItemType alone requires retention. No duplicate speed rule
	// naming that particular recipe ID is needed for an ordinary-speed use.
	for _, r := range b.manifest.Recipes {
		key := toolTarget{c.ActionKindCraft, r.RecipeID}
		if tool := r.ToolItemType; tool != nil {
			if !seen[*tool] {
				return fmt.Errorf("world: unknown tool %s for recipe %s", *tool, r.RecipeID)
			}
			if _, ok := groups[key]; !ok {
				groups[key] = toolGroup{required: true, divisors: map[c.Slug]int64{*tool: 1}}
			}
		}
		for _, in := range r.Inputs {
			if groups[key].divisors[in.ItemType] != 0 {
				return fmt.Errorf("world: recipe %s consumes retained tool %s", r.RecipeID, in.ItemType)
			}
		}
	}
	b.workshop.toolGroups = groups
	return nil
}

func (b *Bundle) checkRecipe(r c.Recipe) error {
	if _, err := c.Encode(r); err != nil {
		return err
	}
	for _, side := range [][]c.ItemStack{r.Inputs, r.Outputs} {
		var total int64
		for i, st := range side {
			_, known := b.itemRule(st.ItemType)
			if !known || slices.ContainsFunc(side[:i], func(prev c.ItemStack) bool { return prev.ItemType == st.ItemType }) {
				return fmt.Errorf("unknown or duplicate item %s", st.ItemType)
			}
			total += st.Quantity // schema caps each side at 8 × 10,000
		}
		if total > 10000 {
			return fmt.Errorf("batch exceeds 10000 units")
		}
	}
	for _, out := range r.Outputs {
		if out.ItemType == waterItem {
			return fmt.Errorf("cannot produce raw water")
		}
	}
	var station c.StationRule
	if asset := r.StationAssetID; asset != nil {
		var ok bool
		if station, ok = b.workshop.stationByAsset[*asset]; !ok {
			return fmt.Errorf("unknown station asset %s", *asset)
		}
	}
	if (station.Mode == c.StationModeProcessing) != (r.ProcessMillis != nil) {
		return fmt.Errorf("processing time must match station mode")
	}
	if r.ProcessMillis != nil && !b.canCollectBatch(r.Outputs) {
		return fmt.Errorf("cannot collect processing outputs in any legal pack")
	}
	var heat, fuelPoints int64
	if r.HeatRequired != nil {
		heat = *r.HeatRequired
	}
	if heat > station.HeatLimit || (heat > 0) != (r.FuelItemType != nil) {
		return fmt.Errorf("heat requires station capacity and one explicit fuel")
	}
	if r.RestrictedAir != nil && *r.RestrictedAir && (heat == 0 || !station.RestrictedAir) {
		return fmt.Errorf("restricted air unavailable")
	}
	for _, in := range r.Inputs {
		if r.FuelItemType != nil && in.ItemType == *r.FuelItemType {
			fuel, _ := b.itemRule(in.ItemType)
			if fuel.Heat < heat {
				return fmt.Errorf("insufficient heat from %s", in.ItemType)
			}
			fuelPoints = fuel.Fuel * in.Quantity // bounded by 1000 × 10,000
		}
	}
	if fuelPoints < 2*heat {
		return fmt.Errorf("insufficient fuel for %d heat", heat)
	}
	// Each heat unit costs two fuel points and lasts one minute, or longer in a stove.
	burns := fuelPoints / 2 * heatUnitMillis
	if station.BurnsLonger != nil {
		burns *= *station.BurnsLonger
	}
	if heat > 0 && *r.ProcessMillis != burns {
		return fmt.Errorf("%d fuel points heat %d ms, not %d", fuelPoints, burns, *r.ProcessMillis)
	}
	return nil
}
