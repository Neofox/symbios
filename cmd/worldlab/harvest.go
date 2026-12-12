package main

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const harvestID c.SceneryID = "scn_000001"

func harvestTrial(product c.Slug, arm string) (runtime.WorldData, runtime.LabInputs, error) {
	return harvestWithSeed(product, arm, 20261211)
}
func harvestWithSeed(product c.Slug, arm string, seed int64) (runtime.WorldData, runtime.LabInputs, error) {
	var zero runtime.WorldData
	var in runtime.LabInputs
	l, err := newPlot("harvest", 32, 32, 32, c.Vec3{X: 3, Y: -2, Z: -12})
	if err != nil {
		return zero, in, err
	}
	m := &l.manifest
	m.Seed = seed
	var sp *c.SpeciesProfile
	var stage c.GrowthStage
	for _, source := range harvestSources {
		if slices.Contains(source.items, product) {
			stage = source.stage
			for i := range m.Vegetation.Species {
				if m.Vegetation.Species[i].Slug == source.species {
					sp = &m.Vegetation.Species[i]
					break
				}
			}
			break
		}
	}
	if sp == nil || !slices.ContainsFunc(sp.Yields, func(y c.PlantYield) bool { return y.ItemType == product && slices.Contains(y.Stages, stage) }) {
		return zero, in, fmt.Errorf("missing producer for %s", product)
	}
	actor := l.seed[0]
	switch arm {
	case "eligible", "untouched", "depleted":
	case "immature":
		stage = "sprout"
	case "inventory-full":
		actor.Inventory.Items = []c.ItemStack{}
		for range actor.Inventory.Capacity {
			actor.Inventory.Items = append(actor.Inventory.Items, c.ItemStack{ItemType: "block.plank", Quantity: m.Inventory.MaxStack})
		}
	default:
		return zero, in, fmt.Errorf("unknown harvest arm %q", arm)
	}
	// Translate a flat garden bed with headroom for the tallest tree.
	for z := range 32 {
		for x := range 32 {
			l.column(x, 4, z, "grass")
		}
	}
	actor.Transform.Position = l.feet(12, 5, 16)
	l.entities = []c.Entity{actor}
	index := slices.IndexFunc(sp.Stages, func(st c.StageProfile) bool { return st.Stage == stage })
	if index < 0 {
		return zero, in, fmt.Errorf("missing %s stage on %s", stage, sp.Slug)
	}
	st := sp.Stages[index]
	asset := st.Assets[0]
	pos := l.feet(16, 5, 16)
	l.start.Props = []c.StaticProp{{ID: harvestID, AssetID: asset, X: pos.X, Y: pos.Y, Z: pos.Z}}
	// The crop is in its last permille so that a matched control reaches
	// seed release on the first soil interval after the action.
	f := c.PlantFounder{OwnerID: c.PlantKey(harvestID), Species: sp.Slug, Support: c.BlockPos{X: 16, Y: 4, Z: 16}, Stage: stage,
		AgeMs: 216000000, ConditionPermille: 900, ProgressPermille: 999,
		Biomass: 36, NutrientReserve: 12, Products: []c.ItemStack{}}
	for _, y := range sp.Yields {
		if y.ItemType == product && arm != "untouched" {
			a := c.ActionParams{ClearParams: &c.ClearParams{Kind: "clear", SceneryID: harvestID}}
			if y.Mode == "gather" {
				a = c.ActionParams{GatherParams: &c.GatherParams{Kind: "gather", SceneryID: new(harvestID), ItemType: &product, MaxQuantity: &y.Quantity}}
			}
			commandAt(&in, m.WorldID, 1, a)
		}
		if !slices.Contains(y.Stages, stage) {
			continue
		}
		qty := y.Quantity
		if st.Opening != nil {
			for _, stock := range st.Opening.Products {
				if stock.ItemType == y.ItemType {
					qty = stock.Quantity
				}
			}
		}
		if arm != "depleted" {
			f.Products = append(f.Products, c.ItemStack{ItemType: y.ItemType, Quantity: qty})
		}
	}
	p, err := world.OpeningPlant(m.Vegetation, f, asset, 0)
	if err != nil {
		return zero, in, err
	}
	l.start.Plants = []c.PublicPlant{p}
	m.Vegetation.Founders = []c.PlantFounder{f}
	d, err := l.build()
	return d, in, err
}
