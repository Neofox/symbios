package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"os"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// The Lab sees the same actions as CommandScript, with the one tick
// between sighting and admission retained.
func workshopSmokeInputs(t *testing.T) runtime.LabInputs {
	t.Helper()
	raw, err := os.ReadFile(labPath("scripts/examples/workshop.json"))
	if err != nil {
		t.Fatal(err)
	}
	var records []jsontext.Value
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatal(err)
	}
	if len(records) == 0 {
		t.Fatal("empty workshop script")
	}
	var in runtime.LabInputs
	for _, record := range records {
		cmd, err := c.Decode[c.ActionCommand](record)
		if err != nil {
			t.Fatal(err)
		}
		in.Commands = append(in.Commands, c.LabCommand{SubmitTick: cmd.ObservedTick + 1, Command: cmd})
	}
	return in
}

// Gate work on the creature's own view at submit−1. Distant walking
// coordinates come from the survey. Each target must be offered on arrival.
func workshopOffered(o c.Observation, a c.ActionParams) bool {
	switch {
	case a.MoveToParams != nil:
		return true
	case a.GatherParams != nil && a.GatherParams.SceneryID != nil:
		return slices.ContainsFunc(o.Scenery, func(v c.ObservedScenery) bool {
			return v.ID == *a.GatherParams.SceneryID && v.Kind == "scenery.quarry" && v.Gatherable
		})
	case a.ClearParams != nil:
		return slices.ContainsFunc(o.Scenery, func(v c.ObservedScenery) bool {
			return v.ID == a.ClearParams.SceneryID && v.Kind == "scenery.driftwood" && v.Clearable
		})
	case a.CraftParams != nil && o.Workshop != nil:
		p := a.CraftParams
		return slices.ContainsFunc(o.Workshop.Recipes, func(v c.RecipeOffer) bool {
			if p.RecipeID != v.RecipeID || !reflect.DeepEqual(p.ToolItemType, v.ToolItemType) {
				return false
			}
			if p.StationEntityID == nil {
				return len(v.StationEntityIDs) == 0
			}
			return slices.Contains(v.StationEntityIDs, *p.StationEntityID)
		})
	case a.PlaceParams != nil && o.Workshop != nil:
		return slices.Contains(o.Workshop.Objects, a.PlaceParams.ItemType)
	case a.GatherParams != nil || a.RestParams != nil:
		var target *c.EntityID
		if a.RestParams != nil {
			target = a.RestParams.TargetEntityID
		} else {
			target = a.GatherParams.TargetEntityID
		}
		return target != nil && slices.ContainsFunc(o.AvailableActions, func(v c.AvailableAction) bool {
			return v.Kind == c.ActionKind(a.Kind()) && slices.Contains(v.TargetEntityIDs, *target)
		})
	}
	return false
}

func TestWorkshopSmoke(t *testing.T) {
	in := workshopSmokeInputs(t)
	data, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	end := in.Commands[len(in.Commands)-1].SubmitTick + 10
	// Each transfer, including the retained knife, must match the actual
	// balance after the action. Making the six-twig stool alone cannot pass.
	want := map[c.CommandID]stock{
		"cmd_worktwigs":    {"material.twig": 3},
		"cmd_workstone":    {"block.stone": 1},
		"cmd_workloga":     {"block.log": 1},
		"cmd_worklogb":     {"block.log": 1},
		"cmd_workknife":    {"block.stone": -1, "material.twig": -1, "tool.knife": 1},
		"cmd_workplanka":   {"block.log": -1, "block.plank": 4},
		"cmd_workplankb":   {"block.log": -1, "block.plank": 4},
		"cmd_workbench":    {"block.plank": -4, "station.workbench": 1},
		"cmd_worksetbench": {"station.workbench": -1},
		"cmd_workstool":    {"block.plank": -4, "material.twig": -2, "furniture.stool": 1},
		"cmd_worksetstool": {"furniture.stool": -1},
	}
	balance := stock{"food.berry": 3, "seed.carrot": 2}
	next := 0
	_, err = runtime.RunLabWithInputs(data, end, vegetationNow, in, func(s *world.State, events []c.WorldEvent) error {
		got := stock{}
		for _, e := range events {
			if v := e.Payload.InventoryChangedEvent; v != nil {
				if v.EntityID != islandWalker || e.CorrelationID == nil || next >= len(in.Commands) || *e.CorrelationID != c.CorrelationID(in.Commands[next].Command.CommandID) ||
					got[v.ItemType] != 0 || v.QuantityAfter != balance[v.ItemType]+v.Delta {
					t.Fatalf("bad inventory change at %d: %+v", s.Tick, v)
				}
				got[v.ItemType] = v.Delta
				balance[v.ItemType] = v.QuantityAfter
				if v.QuantityAfter == 0 {
					delete(balance, v.ItemType)
				}
			}
			if v := e.Payload.ActionStatusChangedEvent; v != nil && world.Terminal(v.Status) {
				if next >= len(in.Commands) || v.CommandID != in.Commands[next].Command.CommandID || v.Status != "completed" ||
					!maps.Equal(got, want[v.CommandID]) || !maps.Equal(balance, carried(s.Entity(islandWalker))) {
					t.Fatalf("tick %d: %+v, delta %v, inventory %v", s.Tick, v, got, balance)
				}
				delete(want, v.CommandID)
				got = stock{}
				next++
			}
		}
		if next < len(in.Commands) && in.Commands[next].SubmitTick == s.Tick+1 {
			cmd := in.Commands[next].Command
			o, err := world.Observe(s, islandWalker)
			if err != nil || o.Tick != cmd.ObservedTick || !workshopOffered(o, cmd.Action) {
				t.Fatalf("tick %d: no offer for %s: %v", s.Tick, cmd.CommandID, err)
			}
		}
		if len(got) != 0 {
			t.Fatal("transfer before completion", got)
		}
		return nil
	})
	if err != nil || next != len(in.Commands) || len(want) != 0 {
		t.Fatal(err, next, want)
	}

	// Change one prerequisite per trial. The refusal must leave the pack untouched.
	for _, tc := range []struct {
		name         string
		skip, reject c.CommandID
		change       func(*c.CraftParams)
	}{
		{"missing knife", "cmd_workknife", "cmd_workbench", nil},
		{"bare hands", "", "cmd_workbench", func(p *c.CraftParams) { p.ToolItemType = nil }},
		{"wrong station", "", "cmd_workstool", func(p *c.CraftParams) { p.StationEntityID = new(c.EntityID(islandWalker)) }},
		{"no bench", "cmd_worksetbench", "cmd_workstool", nil},
		{"no station ID", "", "cmd_workstool", func(p *c.CraftParams) { p.StationEntityID = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := workshopSmokeInputs(t)
			in.Commands = slices.DeleteFunc(in.Commands, func(e c.LabCommand) bool { return e.Command.CommandID == tc.skip })
			idx := slices.IndexFunc(in.Commands, func(e c.LabCommand) bool { return e.Command.CommandID == tc.reject })
			if idx < 0 {
				t.Fatal("missing command", tc.reject)
			}
			entry := &in.Commands[idx]
			if tc.change != nil {
				tc.change(entry.Command.Action.CraftParams)
			}
			var before stock
			_, err := runtime.RunLabWithInputs(data, entry.SubmitTick, vegetationNow, in, func(s *world.State, events []c.WorldEvent) error {
				for _, e := range events {
					if v := e.Payload.ActionStatusChangedEvent; v != nil && world.Terminal(v.Status) && v.CommandID != tc.reject && v.Status != "completed" {
						t.Fatalf("earlier failure at tick %d: %+v", s.Tick, v)
					}
				}
				if s.Tick == entry.SubmitTick-1 {
					before = carried(s.Entity(islandWalker))
				}
				if s.Tick == entry.SubmitTick {
					o, ok := s.Commands.Outcome(tc.reject)
					if !ok || o.Status != "rejected" || o.ReasonCode == nil || *o.ReasonCode != "unknown_target" || !maps.Equal(before, carried(s.Entity(islandWalker))) {
						t.Fatalf("expected clean rejection, got %+v", o)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
