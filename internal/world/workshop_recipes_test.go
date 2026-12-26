package world

import (
	"cmp"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// Keep the installed catalog, models, clock and action laws. A small bare
// floor lets the production kernel run the full day of fermentation too.
func TestW6IslandRecipeActions(t *testing.T) {
	m, entities := loadIsland(t)
	flat, _ := flatInputs(32)
	m.Geology = nil
	m.Blocks.Volume, m.Placement = flat.Blocks.Volume, flat.Placement
	m.Vegetation.Founders, m.Vegetation.SeedLots = []c.PlantFounder{}, []c.SeedLot{}
	m.Clock.StartTimeOfDay = 0.5
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	b, err := NewBundle(m, cat, bt.World(m.Blocks, workBlock(nil), workWet(m.Blocks, nil), workWater()), testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	actor := entities[0]
	actor.Transform.Position = feetCentre(Cell{14, 3, 13})
	for _, r := range islandPrices() {
		t.Run(string(r.RecipeID), func(t *testing.T) {
			// A separate opening pack makes raw water part of the budget.
			// Each price in this table fits one stack per item.
			newWorld := func(held []c.ItemStack) *State {
				t.Helper()
				e := copyEntity(actor)
				e.Inventory.Items = held
				s, err := NewState(b, []c.Entity{e})
				if err != nil {
					t.Fatal(err)
				}
				if r.StationAssetID != nil {
					putWorkshopObject(t, s, "ent_station", *r.StationAssetID, Cell{14, 3, 15}, 0)
				}
				return s
			}
			p := c.CraftParams{RecipeID: r.RecipeID, ToolItemType: r.ToolItemType}
			if r.StationAssetID != nil {
				p.StationEntityID = ptr(c.EntityID("ent_station"))
			}
			var tool []c.ItemStack
			if r.ToolItemType != nil {
				tool = []c.ItemStack{stack(*r.ToolItemType, 1)}
			}
			ordered := func(batch []c.ItemStack) []c.ItemStack {
				v := slices.Concat(batch, tool)
				slices.SortFunc(v, func(a, b c.ItemStack) int { return cmp.Compare(a.ItemType, b.ItemType) })
				return v
			}
			opening := ordered(r.Inputs)
			// Withhold one unit of each input in turn, including fuel and
			// the retained tool. No command may start or reveal its price.
			for i := range opening {
				short := slices.Clone(opening)
				short[i].Quantity--
				if short[i].Quantity == 0 {
					short = slices.Delete(short, i, i+1)
				}
				other := p
				other.RecipeID = "recipe.unknown"
				requireSameRefusal(t, newWorld(short), c.ActionParams{CraftParams: &p}, c.ActionParams{CraftParams: &other}, "unknown_target")
			}
			s := newWorld(opening)
			step := jobClockStep(t, s)
			load := workCommand(s, "cmd_recipe01", c.ActionParams{CraftParams: &p})
			out := runRecipeAction(t, s, step, load, c.Tick((r.DurationMillis+99)/100))
			if r.ProcessMillis != nil {
				collectRecipeBatch(t, s, step, load, r, out, tool)
			} else if got := inventoryDrafts(out); !slices.Equal(got, recipeChanges(r.Inputs, r.Outputs)) {
				t.Fatal("wrong transfer", got)
			}
			if want := ordered(r.Outputs); !slices.Equal(items(s, actor.ID), want) {
				t.Fatalf("got %v, want %v", items(s, actor.ID), want)
			}
			if want := itemCount(&c.Inventory{Items: r.Inputs}, waterItem) * 1000; s.fields.ConsumedML != want {
				t.Fatalf("consumed %d mL, want %d", s.fields.ConsumedML, want)
			}
			if r.RecipeID == "recipe.honey_cake" {
				body := s.Entity(actor.ID).Creature
				body.Needs.Satiety = 0.2
				meal := workCommand(s, "cmd_eathoneycake", eatItem("food.cake"))
				runRecipeAction(t, s, step, meal, 20)
				if body.Needs.Satiety <= 0.2 || len(items(s, actor.ID)) != 0 {
					t.Fatal("the cooked cake did not feed the creature")
				}
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func runRecipeAction(t *testing.T, s *State, step func() StepOutput, cmd c.ActionCommand, ticks c.Tick) StepOutput {
	t.Helper()
	if _, err := c.Encode(cmd); err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(items(s, cmd.CreatureID))
	start := s.Tick
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	if len(s.actions) != 1 || s.actions[0].DoneAt != start+ticks {
		t.Fatal("admitted duration", s.actions, ticks)
	}
	for range ticks - 1 {
		step()
	}
	requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "running", "")
	if !slices.Equal(items(s, cmd.CreatureID), before) {
		t.Fatal("transfer before completion")
	}
	out := step()
	o := outcomeOf(t, s, cmd.CommandID)
	requireOutcome(t, o, "completed", "")
	if o.StartedTick == nil || *o.StartedTick != start+1 || o.EndedTick == nil || *o.EndedTick != start+ticks {
		t.Fatal("incorrect timing", o)
	}
	return out
}

func recipeChanges(inputs, outputs []c.ItemStack) []c.InventoryChangedEvent {
	var changes []c.InventoryChangedEvent
	for _, item := range inputs {
		changes = append(changes, change(item.ItemType, -item.Quantity, 0))
	}
	for _, item := range outputs {
		changes = append(changes, change(item.ItemType, item.Quantity, item.Quantity))
	}
	slices.SortFunc(changes, func(a, b c.InventoryChangedEvent) int { return cmp.Compare(a.ItemType, b.ItemType) })
	return changes
}

func collectRecipeBatch(t *testing.T, s *State, step func() StepOutput, load c.ActionCommand, r c.Recipe, out StepOutput, retained []c.ItemStack) {
	t.Helper()
	checkCraftEvents(t, s, out, load, load.CommandID, "loaded", recipeChanges(r.Inputs, nil)...)
	station := s.Entity(*load.Action.CraftParams.StationEntityID)
	due := s.Tick + c.Tick((*r.ProcessMillis+99)/100)
	want := c.StationJob{RecipeID: r.RecipeID, LoadCommandID: load.CommandID, LoadedTick: s.Tick, DueTick: due, State: "running"}
	check := func() {
		t.Helper()
		if station.Job == nil || *station.Job != want || !slices.Equal(items(s, load.CreatureID), retained) {
			t.Fatalf("tick %d job %v, want %v, held %v", s.Tick, station.Job, want, items(s, load.CreatureID))
		}
	}
	check()
	for s.Tick+1 < due {
		step()
	}
	check()
	ready := step()
	want.State = "ready"
	check()
	if !slices.ContainsFunc(ready.Events, func(d EventDraft) bool {
		e := d.Payload.StationJobChangedEvent
		return e != nil && e.Transition == "ready" && e.LoadCommandID == load.CommandID && e.RecipeID == r.RecipeID && e.StationEntityID == station.ID
	}) {
		t.Fatal("missing readiness event", s.Tick)
	}
	collect := stationCommand(s, "cmd_pickup01", load.CreatureID, station.ID, r.RecipeID, load.CommandID)
	pickup := runRecipeAction(t, s, step, collect, 10)
	checkCraftEvents(t, s, pickup, collect, load.CommandID, "collected", recipeChanges(nil, r.Outputs)...)
	if station.Job != nil {
		t.Fatal("batch still available after pickup")
	}
}
