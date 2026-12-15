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
				a.use(cmd.Action, created, recipe)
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
func (a *workshopAudit) use(p c.ActionParams, created c.EntityID, recipe c.Slug) {
	switch {
	case p.PlaceParams != nil:
		switch recipe {
		case "recipe.stool":
			a.BenchStools = append(a.BenchStools, created)
		case "recipe.glued_stool":
			a.Facts["glued"]++
		}
	case p.BuildBlockParams != nil:
		switch recipe {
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
