package main

import (
	"fmt"
	"io"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Scout the four wild ingredients with movement alone: the herb beside the
// kitchen garden, the mushroom ring on the north slope, then the flax and
// wheat patches on the way back. Only the bounded observation can supply a
// target. Keep the two seed plants for the subsequent clears.
func cropTrip(d runtime.WorldData, season c.Tick, log io.Writer) error {
	t, err := planCrops(d, season, log)
	if err != nil {
		return err
	}
	return t.prove(log)
}

func planCrops(d runtime.WorldData, season c.Tick, log io.Writer) (*trip, error) {
	stops := []struct {
		depart, survey c.Tick
		move           c.ActionParams
		gather         c.Slug
		quantity       int64
		clear          c.Slug
	}{
		{1, 600, walkTo(5.25, 5, 7.25), "material.herb", 3, ""},
		{701, 1500, walkTo(12.25, 8.5, -51.75), "material.mushroom", 3, ""},
		{1601, 2100, walkTo(16.25, 5.5, -27.75), "seed.flax", 4, "material.flax_fibre"},
		{2301, 2700, walkTo(18.25, 6.5, -21.75), "seed.wheat", 4, "material.wheat"},
	}
	t := trip{data: d, actor: islandWalker, checkpoint: 610, end: 2900, crops: map[c.CommandID]c.Slug{}}
	if t.end >= season {
		return nil, fmt.Errorf("crop walk ends outside first season")
	}
	t.inputs.MeasureTransfers = true
	var scout runtime.LabInputs
	for _, stop := range stops {
		actorCommandAt(&scout, d.Manifest.WorldID, t.actor, stop.depart, stop.move)
	}
	next := 0
	_, err := runtime.RunLabWithInputs(d, stops[len(stops)-1].survey, vegetationNow, scout, func(s *world.State, _ []c.WorldEvent) error {
		stop := stops[next]
		if s.Tick != stop.survey {
			return nil
		}
		obs, err := world.Observe(s, t.actor)
		if err != nil {
			return err
		}
		for _, p := range obs.Scenery {
			if !offersCrop(p, stop.gather) || stop.clear != "" && !p.Clearable {
				continue
			}
			if _, err := fmt.Fprintf(log, "survey tick=%d owner=%s feet=%v gather=%s clearable=%t\n", obs.Tick, p.ID, obs.Blocks.Cell, stop.gather, p.Clearable); err != nil {
				return err
			}
			t.add(stop.depart, stop.move, nil)
			gather := c.GatherParams{SceneryID: &p.ID, ItemType: &stop.gather, MaxQuantity: &stop.quantity}
			t.crop(stop.survey+1, c.ActionParams{GatherParams: &gather}, stop.gather, stop.quantity)
			if stop.clear != "" {
				t.crop(stop.survey+101, c.ActionParams{ClearParams: &c.ClearParams{SceneryID: p.ID}}, stop.clear, 3)
			}
			next++
			return nil
		}
		return fmt.Errorf("no visible %s in reach at %v", stop.gather, obs.Self.Transform.Position)
	})
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func offersCrop(p c.ObservedScenery, item c.Slug) bool {
	return p.Gatherable && slices.Contains(p.Products, c.PlantProduct{ItemType: item, Fill: "full"})
}

func (t *trip) crop(tick c.Tick, p c.ActionParams, item c.Slug, qty int64) {
	t.add(tick, p, stock{item: qty})
	cmd := &t.inputs.Commands[len(t.inputs.Commands)-1].Command
	cmd.ObservedTick = tick - 1
	t.crops[cmd.CommandID] = item
}

type cropReading struct {
	id           c.SceneryID
	species      c.Slug
	support      c.BlockPos
	live, litter amount
}

// Measure the owner's prepaid crop plus stem, and separately the litter
// at its own bed. A clear removes the owner but leaves the stem as litter.
func readCrop(s *world.State, id c.SceneryID, support c.BlockPos) cropReading {
	r := cropReading{id: id, support: support}
	s.LabPlants(func(p c.LabPlant, nutrients int64) {
		if p.OwnerID == c.PlantKey(id) {
			r.species, r.support, r.live = p.Species, p.Support, amount{p.Biomass, nutrients}
		}
	})
	b := s.LabVegetationAt(r.support)
	r.litter = amount{b.LitterMass, b.LitterNutrients}
	return r
}

func (a *audit) observeCrop(s *world.State, cmd c.ActionCommand, item c.Slug) error {
	if cmd.ObservedTick != s.Tick {
		return fmt.Errorf("wrong observation tick for %s", cmd.CommandID)
	}
	obs, err := world.Observe(s, a.actor)
	if err != nil {
		return err
	}
	for _, p := range obs.Scenery {
		if g := cmd.Action.GatherParams; g != nil {
			if g.SceneryID == nil || *g.SceneryID != p.ID || g.ItemType == nil || *g.ItemType != item || !offersCrop(p, item) {
				continue
			}
		} else if q := cmd.Action.ClearParams; q == nil || q.SceneryID != p.ID || !p.Clearable {
			continue
		}
		a.crop = readCrop(s, p.ID, c.BlockPos{})
		fmt.Fprintf(a.log, "sighting tick=%d owner=%s feet=%v %s %s\n", obs.Tick, p.ID, obs.Blocks.Cell, cmd.Action.Kind(), item)
		return nil
	}
	return fmt.Errorf("no pre-command sighting for %s", cmd.CommandID)
}

func checkCropTransfers(s *world.State, events []c.WorldEvent) error {
	var credits, debits int64
	for _, e := range events {
		if e.Payload.InventoryChangedEvent != nil {
			credits++
		}
	}
	for _, r := range s.LabDebits() {
		if r.Destination == "harvest" {
			debits += r.Count
		}
	}
	if debits != credits || credits > 1 {
		return fmt.Errorf("crop debits=%d inventory credits=%d", debits, credits)
	}
	return nil
}

func (a *audit) checkCrop(s *world.State, action c.ActionParams, edit *c.BlocksChangedEvent, item c.Slug, n int64) error {
	old := a.crop
	key := c.PlantKey(old.id)
	if edit == nil || edit.Plants == nil || edit.Cause != c.BlockChangeCause(action.Kind()) {
		return fmt.Errorf("missing plant edit for %s", old.id)
	}
	after := readCrop(s, old.id, old.support)
	litter := after.litter.sub(old.litter)
	if action.ClearParams != nil {
		if after.species != "" || !slices.Equal(edit.Plants.Removed, []c.PlantKey{key}) ||
			!slices.Equal(edit.Scenery, []c.SceneryChange{{ID: old.id, Cleared: true}}) {
			return fmt.Errorf("wrong plant cleared for %s", old.id)
		}
	} else {
		up := edit.Plants.Upserts
		if after.species != old.species || after.support != old.support || litter != (amount{}) ||
			len(up) != 1 || up[0].OwnerID != key || !slices.Contains(up[0].Products, c.PlantProduct{ItemType: item, Fill: "empty"}) {
			return fmt.Errorf("wrong gather debit for %s", old.id)
		}
	}
	loss := old.live.sub(after.live).sub(litter)
	var cost amount
	for _, sp := range a.data.Manifest.Vegetation.Species {
		if sp.Slug != old.species {
			continue
		}
		for _, y := range sp.Yields {
			if y.ItemType == item && y.Mode == c.PlantYieldMode(action.Kind()) {
				cost = amount{n * y.MassCost, n * y.NutrientCost}
			}
		}
	}
	if cost == (amount{}) || loss != cost || !slices.ContainsFunc(s.LabDebits(), func(r c.LabVegetationTransfer) bool {
		return r.Source == "crop" && r.Destination == "harvest" && r.Count == 1 && r.Mass == cost.m && r.Nutrients == cost.n
	}) {
		return fmt.Errorf("%s debit %v does not match %s cost %v", old.id, loss, item, cost)
	}
	fmt.Fprintf(a.log, "debit owner=%s item=%s quantity=%d mass=%d nutrients=%d litter=%v\n", old.id, item, n, loss.m, loss.n, litter)
	return nil
}
