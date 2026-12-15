package world

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// recipeDepth measures the longest chain of crafts, including all alternative
// producers. Raw supplies, harvests and passive uses are outside this graph.
// Only explicit outputs are products. A retained tool is a prerequisite.
func recipeDepth(rules c.WorkshopRules, recipes []c.Recipe) (int, error) {
	stationItem := make(map[c.Slug]c.Slug, len(rules.Stations))
	for _, station := range rules.Stations {
		stationItem[station.AssetID] = station.ItemType
	}
	ids := make([]c.Slug, 0, len(recipes))
	producers := make(map[c.Slug][]c.Slug)
	for _, r := range recipes {
		ids = append(ids, r.RecipeID)
		for _, out := range r.Outputs {
			producers[out.ItemType] = append(producers[out.ItemType], r.RecipeID)
		}
	}
	edges := make(map[c.Slug][]c.Slug, len(recipes))
	for _, r := range recipes {
		var deps []c.Slug
		for _, in := range r.Inputs {
			deps = append(deps, producers[in.ItemType]...)
		}
		if tool := r.ToolItemType; tool != nil {
			deps = append(deps, producers[*tool]...)
		}
		if asset := r.StationAssetID; asset != nil {
			deps = append(deps, producers[stationItem[*asset]]...)
		}
		slices.Sort(deps)
		edges[r.RecipeID] = slices.Compact(deps)
	}

	// Zero means unseen, -1 means visiting, positive values are final.
	depth := make(map[c.Slug]int, len(ids))
	var visit func(c.Slug) (int, error)
	visit = func(id c.Slug) (int, error) {
		if depth[id] < 0 {
			return 0, fmt.Errorf("world: recipe cycle through %s", id)
		}
		if depth[id] > 0 {
			return depth[id], nil
		}
		depth[id] = -1
		longest := 1
		for _, dep := range edges[id] {
			d, err := visit(dep)
			if err != nil {
				return 0, err
			}
			longest = max(longest, d+1)
		}
		if longest > 12 {
			return 0, fmt.Errorf("world: recipe %s exceeds 12 craft steps", id)
		}
		depth[id] = longest
		return longest, nil
	}
	slices.Sort(ids)
	longest := 0
	for _, id := range ids {
		d, err := visit(id)
		if err != nil {
			return 0, err
		}
		longest = max(longest, d)
	}
	return longest, nil
}
