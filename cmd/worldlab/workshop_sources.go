package main

import (
	"errors"
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// Inventory stacks are fungible. Assign debits to the oldest available
// units, recording which earlier action paid for every unit exactly once.
// An index of −1 denotes opening stock. No item IDs enter the simulation.
func (a *workshopAudit) allocate(t c.Tick, cmd c.ActionCommand, changes []c.InventoryChangedEvent, created c.EntityID) error {
	for _, v := range changes {
		lots := a.Sources[v.ItemType]
		if len(lots) != int(a.Stock[v.ItemType]) {
			return fmt.Errorf("unattributed stock of %s", v.ItemType)
		}
		if v.Delta > 0 {
			for range v.Delta {
				lots = append(lots, a.Next)
			}
		} else {
			for remaining := -v.Delta; remaining > 0; {
				if len(lots) == 0 {
					return errors.New("reused output")
				}
				i := lots[0]
				var n int64
				for n < remaining && int(n) < len(lots) && lots[n] == i {
					n++
				}
				var id c.CommandID
				var recipe c.Slug
				if i >= 0 {
					if i >= a.Next {
						return errors.New("future payment")
					}
					source := a.run.in.Commands[i].Command
					id = source.CommandID
					if p := source.Action.CraftParams; p != nil {
						recipe = p.RecipeID
					}
				}
				a.out.csv("sources", t, cmd.CommandID, v.ItemType, n, id, recipe)
				if a.Units == nil {
					a.Units = map[c.CommandID]map[c.Slug][]int{}
				}
				if a.Units[cmd.CommandID] == nil {
					a.Units[cmd.CommandID] = map[c.Slug][]int{}
				}
				for range n {
					a.Units[cmd.CommandID][v.ItemType] = append(a.Units[cmd.CommandID][v.ItemType], i)
				}
				// Multi-unit payments remain in sources.csv. For the single
				// units with alternative sources, retain the exact upstream
				// command in the replay cursor too.
				if v.Delta == -1 && i >= 0 {
					if a.Funding == nil {
						a.Funding = map[c.CommandID]map[c.Slug]int{}
					}
					if a.Funding[cmd.CommandID] == nil {
						a.Funding[cmd.CommandID] = map[c.Slug]int{}
					}
					a.Funding[cmd.CommandID][v.ItemType] = i
				}
				a.use(cmd, created, recipe)
				lots = lots[n:]
				remaining -= n
			}
		}
		if len(lots) == 0 {
			delete(a.Sources, v.ItemType)
		} else {
			a.Sources[v.ItemType] = lots
		}
	}
	return nil
}

// Distinguish the two wall bindings and three stool recipes at actual
// use, even when the pack held more than one of the same product.
func (a *workshopAudit) use(cmd c.ActionCommand, created c.EntityID, recipe c.Slug) {
	p := cmd.Action
	switch {
	case p.PlaceParams != nil:
		switch recipe {
		case "recipe.window":
			window := a.source(cmd, "furniture.window")
			glass := a.source(window, "material.glass").Action.CraftParams
			if glass != nil && glass.RecipeID == "recipe.glass_charcoal" && glass.CollectLoadID != nil {
				a.Facts["charcoal_window"]++
				a.CharcoalWindows = append(a.CharcoalWindows, created)
			}
		case "recipe.stool":
			a.BenchStools = append(a.BenchStools, created)
		case "recipe.glued_stool":
			a.Facts["glued"]++
		}
	case p.BuildBlockParams != nil:
		switch recipe {
		case "recipe.wattle_wall":
			wall := a.source(cmd, "block.wattle_wall")
			daub := a.source(wall, "material.daub")
			mud := a.source(daub, "material.mud")
			if a.Mud[mud.CommandID] != "" {
				a.Facts["irrigated_wall"]++
			}
		case "recipe.brick_wall":
			// Each of the wall's bricks came out of a kiln.
			wall := a.source(cmd, "block.brick_wall")
			fired := 0
			for _, i := range a.Units[wall.CommandID]["block.brick"] {
				if i < 0 || i >= len(a.run.in.Commands) {
					continue
				}
				q := a.run.in.Commands[i].Command.Action.CraftParams
				if q != nil && q.CollectLoadID != nil && (q.RecipeID == "recipe.fire_brick" || q.RecipeID == "recipe.brick_plank") {
					fired++
				}
			}
			if fired >= 4 {
				a.Facts["fired_wall"]++
			}
		case "recipe.stone_wall":
			a.StoneWalls = append(a.StoneWalls, p.BuildBlockParams.Cell)
		case "recipe.glued_stone_wall":
			a.Facts["glued"]++
		}
	case p.CraftParams != nil:
		if recipe == "recipe.flax_rope" || recipe == "recipe.reed_rope" {
			a.Facts["used."+string(recipe)]++
		}
	}
}

func (a *workshopAudit) recoverWall(cell c.BlockPos) {
	if i := slices.Index(a.StoneWalls, cell); i >= 0 {
		a.StoneWalls = slices.Delete(a.StoneWalls, i, i+1)
		a.Facts["redig"]++
	}
}

// A collection credits the product, but only its witnessed load paid
// the ingredients. Follow that link rather than any matching recipe.
func (a *workshopAudit) source(cmd c.ActionCommand, item c.Slug) c.ActionCommand {
	id := cmd.CommandID
	if p := cmd.Action.CraftParams; p != nil && p.CollectLoadID != nil {
		id = *p.CollectLoadID
	}
	if i, ok := a.Funding[id][item]; ok && i >= 0 && i < len(a.run.in.Commands) {
		return a.run.in.Commands[i].Command
	}
	return c.ActionCommand{}
}

func (a *workshopAudit) ironTools() bool {
	// Tools are retained. Attribute each demonstrated speedup to the
	// oldest carried tool of its kind, consistently with FIFO debits.
	var coal, charcoal, sorted, direct bool
	for _, item := range []c.Slug{"tool.axe", "tool.pick"} {
		lots := a.Sources[item]
		if len(lots) == 0 || lots[0] < 0 || lots[0] >= len(a.run.in.Commands) {
			return false
		}
		tool := a.run.in.Commands[lots[0]].Command
		ingot := a.source(tool, "material.iron_ingot")
		p := ingot.Action.CraftParams
		if p == nil || p.CollectLoadID == nil {
			return false
		}
		coal = coal || p.RecipeID == "recipe.iron_ingot_coal"
		charcoal = charcoal || p.RecipeID == "recipe.iron_ingot_charcoal"
		ore := a.source(ingot, "block.iron_ore").Action
		sorted = sorted || ore.CraftParams != nil && ore.CraftParams.RecipeID == "recipe.sort_ore"
		direct = direct || ore.DigParams != nil
	}
	return coal && charcoal && sorted && direct
}
