package main

import (
	"fmt"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestWorkshopYoungTree(t *testing.T) {
	d, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	r := workshopRun{data: d}
	r.in.MeasureTransfers = true
	// Same approach and small tree as scripts/examples/dig-and-build.json.
	actorCommandAt(&r.in, d.Manifest.WorldID, islandWalker, 1, walkTo(-13.25, 6.5, -61.25))
	actorCommandAt(&r.in, d.Manifest.WorldID, islandWalker, 2001, c.ActionParams{ClearParams: &c.ClearParams{SceneryID: "scn_000322"}})
	for i := range r.in.Commands {
		r.in.Commands[i].Command.ObservedTick--
	}
	a := workshopAudit{run: &r}
	_, err = runtime.RunLabWithInputs(d, 2100, vegetationNow, r.in, a.visit)
	if err != nil || a.Next != 2 || a.Stock["block.log"] != 2 || a.Stock["material.sapling"] != 1 {
		t.Fatal(err, a.Stock)
	}
}

// Exercise the FIFO accounting separately from action prices. The same
// multiset of outputs can have different funding depending on usage order.
func TestWorkshopProvenance(t *testing.T) {
	for _, used := range []bool{false, true} {
		t.Run(fmt.Sprintf("linked_%t", used), func(t *testing.T) {
			a := workshopAudit{run: &workshopRun{}}
			a.Stock = stock{}
			a.Sources = map[c.Slug][]int{}
			a.Facts = map[string]int64{}
			action := func(p c.ActionParams, input, output c.Slug) c.CommandID {
				id := c.CommandID(fmt.Sprintf("cmd_origin%04d", a.Next))
				cmd := c.ActionCommand{CommandID: id, Action: p}
				a.run.in.Commands = append(a.run.in.Commands, c.LabCommand{Command: cmd})
				var changes []c.InventoryChangedEvent
				if input != "" {
					changes = append(changes, c.InventoryChangedEvent{ItemType: input, Delta: -1})
				}
				if output != "" {
					changes = append(changes, c.InventoryChangedEvent{ItemType: output, Delta: 1})
				}
				if err := a.allocate(c.Tick(a.Next+1), cmd, changes, ""); err != nil {
					t.Fatal(err)
				}
				for _, x := range changes {
					a.Stock[x.ItemType] += x.Delta
				}
				a.Next++
				return id
			}
			fire := func(recipe, input, output c.Slug) {
				id := action(craftItem(recipe), input, "")
				p := craftItem(recipe)
				p.CraftParams.CollectLoadID = &id
				action(p, "", output)
				a.Facts[string(recipe)]++
			}
			order := []c.Slug{"recipe.glass_coal", "recipe.glass_charcoal"}
			if used {
				order[0], order[1] = order[1], order[0]
			}
			for _, r := range order {
				fire(r, "", "material.glass")
			}
			action(craftItem("recipe.window"), "material.glass", "furniture.window")
			action(c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: "furniture.window"}}, "furniture.window", "")
			a.Facts["place.furniture.window"] = 1
			a.Facts["indoor_daylight"] = 1
			if a.verdicts()[4].ok != used {
				t.Error("window funded by wrong glass")
			}

			dig := c.ActionParams{DigParams: &c.DigParams{}}
			action(dig, "", "block.iron_ore")
			action(craftItem("recipe.sort_ore"), "", "block.iron_ore")
			action(dig, "", "block.iron_ore")
			fuels := []c.Slug{"recipe.iron_ingot_coal", "recipe.iron_ingot_coal", "recipe.iron_ingot_charcoal"}
			if used {
				fuels[1], fuels[2] = fuels[2], fuels[1]
			}
			for _, r := range fuels {
				fire(r, "block.iron_ore", "material.iron_ingot")
			}
			action(craftItem("recipe.axe"), "material.iron_ingot", "tool.axe")
			action(craftItem("recipe.pick"), "material.iron_ingot", "tool.pick")
			for _, key := range []string{"direct_ore", "recipe.sort_ore", "recipe.pick", "recipe.axe", "pick_speed", "axe_speed"} {
				a.Facts[key] = 1
			}
			if a.verdicts()[5].ok != used {
				t.Error("tools funded by wrong ingots")
			}

			first := action(dig, "", "material.mud")
			last := action(dig, "", "material.mud")
			if !used {
				first = last
			}
			a.Mud = map[c.CommandID]c.CommandID{first: "cmd_irrigated"}
			action(craftItem("recipe.daub"), "material.mud", "material.daub")
			action(craftItem("recipe.wattle_wall"), "material.daub", "block.wattle_wall")
			action(c.ActionParams{BuildBlockParams: &c.BuildBlockParams{ItemType: "block.wattle_wall"}}, "block.wattle_wall", "")
			a.Facts["mud"], a.Facts["build.block.wattle_wall"] = 1, 1
			if a.verdicts()[13].ok != used {
				t.Error("wattle funded by wrong mud")
			}
		})
	}
}

func TestWorkshopMud(t *testing.T) {
	pos := c.BlockPos{X: 260, Y: 17, Z: 272}
	full := world.LabGround{Material: "tilled_soil", FieldSample: world.FieldSample{HasSoil: true, WaterML: 10000, CapacityML: 10000}}
	dry := full
	dry.WaterML--
	empty := world.LabGround{}
	for _, tc := range []struct {
		name         string
		after, later world.LabGround
		want         bool
	}{
		{"full", full, full, true},
		{"partial then rain", dry, full, false},
		{"dried", full, dry, false},
		{"replaced", full, empty, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var a workshopAudit
			a.measureBed(pos, tc.after, "cmd_irrigated")
			for _, reading := range []world.LabGround{tc.later, full} {
				a.FullBeds = slices.DeleteFunc(a.FullBeds, func(b workshopBed) bool { return !b.stillFull(reading) })
			}
			got := a.claimBed(pos, "tilled_soil")
			if (got == "cmd_irrigated") != tc.want || a.claimBed(pos, "tilled_soil") != "" {
				t.Fatal(got)
			}
		})
	}
}
