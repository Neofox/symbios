package main

import (
	"fmt"
	"maps"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// The world checkpoint holds stocks. Keep transient ecological receipts and
// site uptake separately so a resumed observer can start after the boundary.
type historyState struct {
	cadence c.Tick
	opening int64
	totals  c.LabVegetationBudget
	counts  map[populationKey]c.LabSpeciesPopulation
	members map[c.BlockPos][]c.Slug
	uptake  map[c.BlockPos]int64
	crowns  *world.LabCrowns
	targets map[c.CommandID]c.PlantKey
	owners  map[c.PlantKey]harvestOwner
}

func (h historyState) clone() historyState {
	// Region membership, target ids and the current crown geometry are immutable.
	h.owners = maps.Clone(h.owners)
	h.uptake = maps.Clone(h.uptake)
	h.counts = maps.Clone(h.counts)
	for k, v := range h.counts {
		v.Losses = slices.Clone(v.Losses)
		v.Harvest = slices.Clone(v.Harvest)
		h.counts[k] = v
	}
	return h
}

func (h *historyState) count(r c.LabVegetationTransfer) {
	record := func(region c.Slug) {
		k := populationKey{region, *r.Species}
		v := h.counts[k]
		world.CountLabReceipt(&v, r)
		h.counts[k] = v
	}
	record("global")
	for _, region := range h.members[*r.Support] {
		record(region)
	}
}

// Keep the last visible stock of only the scripted gather and clear
// targets. At completion a clear has already removed its owner.
type harvestOwner struct {
	species         c.Slug
	support         c.BlockPos
	mass, nutrients int64
}

func (h *historyState) trackTargets(commands []c.LabCommand) {
	h.targets = make(map[c.CommandID]c.PlantKey)
	h.owners = make(map[c.PlantKey]harvestOwner)
	for _, entry := range commands {
		var owner c.PlantKey
		a := entry.Command.Action
		switch {
		case a.ClearParams != nil:
			owner = c.PlantKey(a.ClearParams.SceneryID)
		case a.GatherParams != nil && a.GatherParams.SceneryID != nil:
			owner = c.PlantKey(*a.GatherParams.SceneryID)
		case a.GatherParams != nil && a.GatherParams.TargetEntityID != nil:
			owner = c.PlantKey(*a.GatherParams.TargetEntityID)
		default:
			continue
		}
		h.targets[entry.Command.CommandID] = owner
		h.owners[owner] = harvestOwner{}
	}
}

func (h *historyState) observeOwner(plant c.LabPlant, nutrients int64) {
	if _, tracked := h.owners[plant.OwnerID]; tracked {
		h.owners[plant.OwnerID] = harvestOwner{plant.Species, plant.Support, plant.Biomass, nutrients}
	}
}

func (h *historyState) harvest(act *c.ActionStatusChangedEvent, events []c.WorldEvent) {
	owner := h.owners[h.targets[act.CommandID]]
	if owner.species == "" {
		return // A resource node or a non-plant prop.
	}
	if act.Kind == "clear" {
		h.count(c.LabVegetationTransfer{Source: "live", Cause: "clear", Species: &owner.species, Support: &owner.support, Count: 1, Mass: owner.mass, Nutrients: owner.nutrients})
	}
	for _, e := range events {
		if item := e.Payload.InventoryChangedEvent; item != nil && item.Delta > 0 && e.CorrelationID != nil && c.CommandID(*e.CorrelationID) == act.CommandID {
			h.count(c.LabVegetationTransfer{Cause: "harvest", Species: &owner.species, Support: &owner.support, ItemType: &item.ItemType, Count: item.Delta})
		}
	}
}

// Observe every ecological step, even between samples. Receipts from a
// clear, sow or dig may also arrive at the end of an ordinary action tick.
func (p *runPlan) observeHistory(s *world.State, events []c.WorldEvent) error {
	h := &p.history
	if s.Tick == 0 {
		*h = historyState{cadence: c.Tick((world.SoilSystem{}).Cadence(s)), counts: map[populationKey]c.LabSpeciesPopulation{}, members: map[c.BlockPos][]c.Slug{}, uptake: map[c.BlockPos]int64{}}
		for _, r := range p.regions {
			for _, b := range r.Supports {
				h.members[b] = append(h.members[b], r.Region)
			}
		}
		for _, site := range p.sites {
			h.uptake[site.Support] = 0
		}
		h.trackTargets(p.in.Commands)
		s.LabPlants(func(plant c.LabPlant, n int64) {
			h.observeOwner(plant, n)
			if plant.Stage != "withered" {
				h.opening++
			}
		})
		return nil
	}
	soil := s.Tick%h.cadence == 0
	if !soil && len(events) == 0 {
		return nil
	}
	harvest := false
	for _, e := range events {
		if a := e.Payload.ActionStatusChangedEvent; a != nil && a.Status == "completed" && (a.Kind == "clear" || a.Kind == "gather") {
			h.harvest(a, events)
			harvest = true
		}
		if b := e.Payload.BlocksChangedEvent; b != nil && (b.Plants != nil || b.Cause == "dig" || b.Cause == "build") {
			h.crowns = nil
		}
	}
	if soil && len(p.sites) > 0 || (soil || harvest) && len(h.owners) > 0 {
		s.LabPlants(func(plant c.LabPlant, n int64) {
			h.observeOwner(plant, n)
			if _, ok := h.uptake[plant.Support]; ok && soil {
				h.uptake[plant.Support] += plant.WaterUptakeMl
			}
		})
	}
	if soil {
		s.LabPlantLosses(h.count)
		if err := s.LabBlockedExpansions(func(c.LabVegetationTransfer) error {
			h.totals.DeniedExpansions++
			return nil
		}); err != nil {
			return err
		}
	}
	return s.LabSeedReceipts(&h.totals, func(r c.LabVegetationTransfer, _ *c.LabTraceSelection) error {
		h.count(r)
		return nil
	})
}

func sampleHistory(s *world.State, p *runPlan) (c.LabHistorySample, error) {
	h := &p.history
	if h.cadence == 0 {
		if s.Tick != 0 {
			return c.LabHistorySample{}, fmt.Errorf("missing history opening at tick %d", s.Tick)
		}
		if err := p.observeHistory(s, nil); err != nil {
			return c.LabHistorySample{}, err
		}
	}
	if h.crowns == nil {
		h.crowns = s.LabCrowns()
	}
	w := s.WaterBudget()
	pop := s.LabPopulation(w, h.crowns, p.regions)
	b := &pop.Budget
	b.CapacityDenials = h.totals.CapacityDenials
	b.DeniedExpansions = h.totals.DeniedExpansions
	b.LostViability = h.totals.LostViability
	b.OffMapSeeds = h.totals.OffMapSeeds
	b.SurplusSeeds = h.totals.SurplusSeeds

	out := c.LabHistorySample{
		Tick: s.Tick, EventCursor: s.DurableCursor(), OpeningRemainderUl: w.OpeningRemainderUL, StoredRemainderUl: w.StoredRemainderUL,
		Budget: *b, Regions: pop.Regions, Biomass: b.LiveMass, Sites: make([]c.LabHistorySite, len(p.sites)),
	}
	out.Water, out.Nutrients = wireBudgets(w)
	for i, r := range pop.Regions {
		for j := range r.Species {
			sp := &r.Species[j]
			counters := h.counts[populationKey{r.Region, sp.Species}]
			sp.Births = counters.Births
			sp.Losses = append(sp.Losses, counters.Losses...)
			sp.Harvest = append(sp.Harvest, counters.Harvest...)
			if i == 0 {
				out.Births += sp.Births
				for _, stage := range sp.Stages {
					if stage.Stage != "seed" && stage.Stage != "withered" {
						out.Abundance += stage.Count
					}
				}
			}
		}
	}
	// Only germination adds a living stem. This counts both natural losses
	// and removals by an action, even when a replacement is born that tick.
	out.Deaths = h.opening + out.Births - out.Abundance
	if out.Deaths < 0 {
		return out, fmt.Errorf("unaccounted living stems at tick %d", s.Tick)
	}
	view := fieldView{inputs: p.in}
	for _, region := range c.WeatherRegionValues {
		env := view.probeWeather(s, region)
		if env.Region == nil || *env.Region != region {
			return out, fmt.Errorf("missing weather for %s at %d", region, s.Tick)
		}
		out.Environments = append(out.Environments, env)
	}
	for i, site := range p.sites {
		a := c.LabHistorySite{Name: site.Name, Support: site.Support}
		bed := cellAt(site.Support)
		if g := s.LabGroundAt(bed); g.Status == "ok" {
			a.Sample = new(surfaceAt(bed, g))
		}
		out.Sites[i] = a
	}
	if len(p.sites) > 0 {
		s.LabPlants(func(plant c.LabPlant, _ int64) {
			uptake, ok := h.uptake[plant.Support]
			if !ok {
				return
			}
			for i, site := range out.Sites {
				if site.Support == plant.Support && site.Sample != nil {
					out.Sites[i].Plant = new(plant)
					out.Sites[i].UptakeMl = new(uptake)
				}
			}
		})
	}
	return out, nil
}
