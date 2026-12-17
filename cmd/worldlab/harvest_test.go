package main

import (
	"slices"
	"testing"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func runHarvest(t *testing.T, d runtime.WorldData, in runtime.LabInputs, ticks c.Tick, want ...c.ActionReasonCode) *world.State {
	t.Helper()
	var final *world.State
	_, err := runtime.RunLabWithInputs(d, ticks, func() time.Time { return time.Unix(1796637600, 0) }, in, func(s *world.State, events []c.WorldEvent) error {
		for _, e := range events {
			a := e.Payload.ActionStatusChangedEvent
			if a == nil || (a.Status != "completed" && a.Status != "failed" && a.Status != "rejected") {
				continue
			}
			if len(want) == 0 || (want[0] == "" && a.Status != "completed") || (want[0] != "" && (a.Status != "rejected" || a.ReasonCode == nil || *a.ReasonCode != want[0])) {
				t.Fatalf("unexpected outcome %+v, wanted %v", a, want)
			}
			want = want[1:]
		}
		final = s
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(want) > 0 {
		t.Fatalf("missing %d terminal events", len(want))
	}
	return final
}

func held(s *world.State, item c.Slug) int64 {
	var n int64
	for _, v := range s.Entity("ent_gardener").Inventory.Items {
		if v.ItemType == item {
			n += v.Quantity
		}
	}
	return n
}

func TestW4Products(t *testing.T) {
	for _, row := range []struct {
		item                   c.Slug
		count, mass, nutrients int64
	}{
		{"seed.carrot", 4, 8, 4}, {"seed.wheat", 4, 8, 4}, {"seed.flax", 4, 8, 4},
		{"material.wheat", 3, 6, 3}, {"material.flax_fibre", 3, 6, 3},
		{"material.reed", 3, 6, 3}, {"seed.berry", 3, 6, 3}, {"food.berry", 12, 24, 12},
		{"material.herb", 3, 6, 3}, {"material.mushroom", 3, 6, 3},
		{"seed.oak", 4, 8, 4}, {"food.nut", 3, 6, 3}, {"material.sap", 2, 4, 2},
		{"seed.apple", 4, 8, 4}, {"food.apple", 5, 10, 5}, {"food.plum", 5, 10, 5},
		{"material.resin", 2, 4, 2}, {"material.sapling", 1, 10, 3},
		{"block.log", 4, 18, 5}, {"material.bark", 1, 18, 5}, {"material.twig", 20, 40, 20},
	} {
		item := row.item
		for _, arm := range []string{"eligible", "immature", "depleted", "inventory-full"} {
			t.Run(string(item)+"/"+arm, func(t *testing.T) {
				d, in, err := harvestTrial(item, arm)
				if err != nil {
					t.Fatal(err)
				}
				if len(in.Commands) != 1 {
					t.Fatal("missing trial command")
				}
				commandAt(&in, d.Manifest.WorldID, 101, in.Commands[0].Command.Action)
				// A fresh guess cannot distinguish a hidden harvest from an unknown one.
				first, repeat := c.ActionReasonCode(""), c.ActionReasonCodeNotGatherable
				if in.Commands[0].Command.Action.ClearParams != nil {
					repeat = c.ActionReasonCodeAlreadyCleared
				}
				if arm == "inventory-full" {
					first, repeat = c.ActionReasonCodeInventoryFull, c.ActionReasonCodeInventoryFull
				}
				if arm == "depleted" || arm == "immature" {
					if in.Commands[0].Command.Action.ClearParams != nil {
						repeat = c.ActionReasonCodeNotClearable
					}
					first = repeat
				}
				s := runHarvest(t, d, in, 201, first, repeat)
				delta := held(s, item)
				m, n, _, err := s.LabHarvestBalance()
				var expected, mass, nutrients int64
				if arm == "eligible" {
					expected, mass, nutrients = row.count, row.mass, row.nutrients
				}
				balanced := err == nil && m == mass && n == nutrients
				if delta != expected || !balanced {
					t.Fatal(item, delta, m, n, err)
				}
				if arm == "eligible" && in.Commands[0].Command.Action.GatherParams != nil {
					obs, err := world.Observe(s, "ent_gardener")
					if err != nil || len(obs.Scenery) != 1 {
						t.Fatal(obs.Scenery, err)
					}
					target := obs.Scenery[0]
					has := func(slug c.Slug) bool {
						return slices.ContainsFunc(target.Products, func(p c.PlantProduct) bool { return p.ItemType == slug })
					}
					if has(item) || item == "material.reed" && (!target.Clearable || target.Gatherable) || item == "material.sap" && !has("food.nut") || item == "food.nut" && !has("material.sap") {
						t.Fatal(item, target)
					}
				}
				if item == "material.sapling" && arm == "eligible" && held(s, "block.log") != 2 {
					t.Fatal("young tree bundle")
				}
			})
		}
	}
}

func TestW4ProductsReed(t *testing.T) {
	for _, gather := range []bool{false, true} {
		d, in, err := harvestTrial("material.reed", "eligible")
		if err != nil {
			t.Fatal(err)
		}
		expected := int64(2)
		if gather {
			expected += 3
		} else {
			in.Commands = nil
		}
		clear := c.ActionParams{ClearParams: &c.ClearParams{Kind: "clear", SceneryID: harvestID}}
		commandAt(&in, d.Manifest.WorldID, 41, clear)
		commandAt(&in, d.Manifest.WorldID, 91, clear)
		want := []c.ActionReasonCode{"", "already_cleared"}
		if gather {
			want = append([]c.ActionReasonCode{""}, want...)
		}
		s := runHarvest(t, d, in, 150, want...)
		m, n, _, err := s.LabHarvestBalance()
		if err != nil || held(s, "material.reed") != expected || m != 2*expected || n != expected {
			t.Fatal(gather, held(s, "material.reed"), m, n, err)
		}
	}
}

func TestW4ProductsSeedRelease(t *testing.T) {
	for _, item := range []c.Slug{"seed.carrot", "seed.flax", "seed.wheat", "seed.apple", "seed.berry", "seed.oak", "food.nut", "material.sap"} {
		t.Run(string(item), func(t *testing.T) {
			counts := map[string]int64{}
			for _, arm := range []string{"eligible", "untouched"} {
				d, in, err := harvestTrial(item, arm)
				if err != nil {
					t.Fatal(err)
				}
				s := runHarvest(t, d, in, 3000, make([]c.ActionReasonCode, len(in.Commands))...)
				_, _, counts[arm], err = s.LabHarvestBalance()
				if err != nil {
					t.Fatal(err)
				}
			}
			expected := int64(0)
			if item == "food.nut" || item == "material.sap" {
				expected = counts["untouched"]
			}
			if counts["untouched"] <= 0 || counts["eligible"] != expected {
				t.Fatal(counts)
			}
		})
	}
}

func TestW4PrivateSeeds(t *testing.T) {
	for _, item := range []c.Slug{"material.reed", "material.resin"} {
		t.Run(string(item), func(t *testing.T) {
			data, _, err := harvestTrial(item, "untouched")
			if err != nil {
				t.Fatal(err)
			}
			start, err := runtime.LoadLabStart(data, labPath(layoutAssets))
			if err != nil {
				t.Fatal(err)
			}
			f := &data.Manifest.Vegetation.Founders[0]
			var stock c.PlantYield
			for _, sp := range data.Manifest.Vegetation.Species {
				if sp.Slug != f.Species {
					continue
				}
				for _, y := range sp.Yields {
					if y.Seed {
						stock = y
					}
				}
			}
			if stock.Mode != "disperse" {
				t.Fatal("no private seed reserve", f.Species)
			}
			f.Stage = "fruiting"
			f.Products = append(f.Products, c.ItemStack{ItemType: stock.ItemType, Quantity: stock.Quantity})
			p, err := world.OpeningPlant(data.Manifest.Vegetation, *f, start.Blocks.Props[0].AssetID, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range p.Products {
				if v.ItemType == stock.ItemType {
					t.Fatal("public reserve")
				}
			}
			start.Blocks.Plants = []c.PublicPlant{p}
			chunks := make([]string, start.Blocks.Volume.Size.X*start.Blocks.Volume.Size.Y*start.Blocks.Volume.Size.Z/blocks.ChunkCells)
			for _, ch := range start.Blocks.Chunks {
				chunks[ch.I] = ch.Fingerprint
			}
			start.Blocks.Fingerprint = blocks.WorldFingerprint(chunks, start.Blocks.Water, start.Blocks.Props, start.Blocks.Plants, nil)
			d, err := runtime.NewLabWorld(data.Manifest, data.Entities, start.Blocks, labPath(layoutAssets))
			if err != nil {
				t.Fatal(err)
			}
			s := runHarvest(t, d, runtime.LabInputs{}, 0)
			o, err := world.Observe(s, "ent_gardener")
			if err != nil || len(o.Scenery) != 1 || len(o.Scenery[0].Products) != 1 || o.Scenery[0].Products[0].ItemType != item {
				t.Fatal(o.Scenery, err)
			}
			var in runtime.LabInputs
			commandAt(&in, d.Manifest.WorldID, 1, c.ActionParams{GatherParams: &c.GatherParams{SceneryID: new(harvestID), ItemType: &stock.ItemType}})
			s = runHarvest(t, d, in, 3000, c.ActionReasonCodeNotGatherable)
			mass, n, seeds, err := s.LabHarvestBalance()
			if err != nil || mass+n != 0 || seeds != stock.Quantity {
				t.Fatal(mass, n, seeds, err)
			}
		})
	}
}
