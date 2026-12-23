package main

import (
	"errors"
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

type workshopCrop struct {
	Origin, Seed     c.LabTraceSelection
	Owner, Harvest   c.PlantKey
	Stage            c.GrowthStage
	Watered, Cleared c.Tick
	Lost             bool
}

func (p *workshopCrop) paid() bool {
	return !p.Lost && p.Owner != "" && p.Owner == p.Harvest && p.Origin.Species == p.Seed.Species &&
		p.Origin.CohortTick < p.Watered && p.Watered < p.Cleared && (p.Stage == "mature" || p.Stage == "fruiting")
}

// Remap only moves the overlapping ordinal. A merge is descriptive and
// natural releases use a different namespace, even on this very support.
func (p *workshopCrop) follow(t world.SeedTransfer) {
	if p.Owner != "" || p.Lost || t.Parent != "" || !t.Contains(p.Seed) {
		return
	}
	switch t.Cause {
	case "remap":
		next := t.Target
		next.Ordinal += p.Seed.Ordinal - t.Source.Ordinal
		p.Seed = next
	case "germination":
		p.Owner = t.Owner
	case "excavation", "expiry":
		p.Lost = true
	}
}

func (a *workshopAudit) lineage(t c.Tick, cause c.Slug, p workshopCrop) {
	a.out.csv("lineage", t, cause, p.Origin, p.Seed, p.Owner, p.Watered, p.Cleared, p.Stage)
}

func (a *workshopAudit) transfers(s *world.State, x *workshopTransaction) error {
	var duplicate bool
	s.VisitSeedTransfers(func(t world.SeedTransfer) {
		if t.Cause == "sow" {
			duplicate = x.sow != nil
			x.sow = &t
			return
		}
		for i, p := range a.Crops {
			a.Crops[i].follow(t)
			if p != a.Crops[i] {
				a.lineage(s.Tick, t.Cause, a.Crops[i])
			}
		}
	})
	if duplicate {
		return errors.New("multiple sowings in one action")
	}
	for _, debit := range s.LabDebits() {
		a.out.csv("transfers", s.Tick, debit.Source, debit.Destination, debit.Count, debit.Mass, debit.Nutrients, "", "", "")
		if debit.Source == "inventory" {
			x.added = debit
		}
		if debit.Destination == "harvest" {
			x.harvest = debit
		}
	}
	if s.Tick%3000 == 0 {
		for i := range a.Crops {
			p := &a.Crops[i]
			if p.Owner == "" || p.Cleared != 0 || p.Lost {
				continue
			}
			if stage, _ := s.LineageStage(p.Owner); stage != "" && stage != p.Stage {
				p.Stage = stage
				a.lineage(s.Tick, "stage", *p)
			}
		}
	}
	return nil
}

func (a *workshopAudit) sow(s *world.State, p c.PlantParams, x workshopTransaction) error {
	bed := p.Cell
	bed.Y--
	m := a.run.data.Manifest
	var species c.Slug
	for _, item := range m.Workshop.Items {
		if item.ItemType == p.ItemType && item.SeedSpecies != nil {
			species = *item.SeedSpecies
		}
	}
	seed := c.LabTraceSelection{Species: species, Support: bed, CohortTick: s.Tick}
	if x.sow == nil || x.sow.Count != 1 || x.sow.Source != seed || x.sow.Target != seed || x.sow.Parent != "" || x.sow.Owner != "" || !s.HasSeed(seed) {
		return fmt.Errorf("missing or ambiguous sow receipt at %v", bed)
	}
	if x.added.Count != 1 || x.added.Destination != "seed" || !slices.ContainsFunc(m.Vegetation.Species, func(sp c.SpeciesProfile) bool {
		return sp.Slug == species && x.added.Mass == sp.SeedMass && x.added.Nutrients == sp.SeedNutrients
	}) {
		return errors.New("missing paid seed transfer")
	}
	crop := workshopCrop{Origin: seed, Seed: seed}
	a.Crops = append(a.Crops, crop)
	a.lineage(s.Tick, "sow", crop)
	return nil
}

func (a *workshopAudit) irrigate(s *world.State, p c.WaterParams, x workshopTransaction) error {
	var bed c.BlockPos
	if p.Cell != nil {
		bed = *p.Cell
	} else if p.TargetEntityID != nil {
		plant, ok := s.LabPlantAt(*p.TargetEntityID)
		if !ok {
			return errors.New("missing irrigated plant")
		}
		bed = plant.Support
	}
	if x.water == nil || x.water.Operation != "irrigate" || x.water.BodyID != nil || x.water.AmountMl != 1000 || x.water.Bed == nil || *x.water.Bed != bed {
		return errors.New("missing bed transfer")
	}
	a.Irrigated += 1000
	ground := s.LabGroundAt(workshopCell(bed))
	a.out.csv("beds", s.Tick, a.Seen, bed, ground.WaterML, ground.CapacityML, "")
	a.measureBed(bed, ground, a.Seen)
	for i := range a.Crops {
		p := &a.Crops[i]
		if p.Cleared == 0 && !p.Lost && p.Seed.Support == bed && s.Tick > p.Origin.CohortTick {
			p.Watered = s.Tick
			a.lineage(s.Tick, "irrigate", *p)
		}
	}
	return nil
}

func (a *workshopAudit) harvestCrop(t c.Tick, owner c.PlantKey, species c.Slug, stage c.GrowthStage, delta stock) error {
	if species != "flora.wheat" && species != "flora.flax" {
		return nil
	}
	for i := range a.Crops {
		p := &a.Crops[i]
		if p.Owner != owner {
			continue
		}
		if p.Cleared != 0 || p.Seed.Species != species || a.WildFibre != 0 {
			return errors.New("duplicate, untracked or mixed crop")
		}
		p.Harvest, p.Cleared, p.Stage = owner, t, stage
		if !p.paid() {
			return fmt.Errorf("unpaid or immature crop %v", *p)
		}
		a.lineage(t, "clear", *p)
		a.Facts[string(species)] += delta["material.flax_fibre"] + delta["material.wheat"]
		return nil
	}
	if species == "flora.wheat" || t >= 864000 || a.Facts["flora.flax"] != 0 {
		return fmt.Errorf("wild crop owner %s", owner)
	}
	a.WildFibre += delta["material.flax_fibre"]
	return nil
}

func (a *workshopAudit) harvest(s *world.State, entry c.LabCommand, x workshopTransaction, delta stock) (c.PlantKey, error) {
	p := entry.Command.Action
	var owner c.PlantKey
	var item, kind, species c.Slug
	var stage c.GrowthStage
	var tool *c.Slug
	limit := int64(1)
	switch {
	case p.ClearParams != nil:
		owner = c.PlantKey(p.ClearParams.SceneryID)
		tool = p.ClearParams.ToolItemType
	case p.GatherParams != nil:
		g := p.GatherParams
		tool = g.ToolItemType
		if g.ItemType != nil {
			item = *g.ItemType
		}
		if g.MaxQuantity != nil {
			limit = *g.MaxQuantity
		}
		if g.SceneryID != nil {
			owner = c.PlantKey(*g.SceneryID)
		} else if g.TargetEntityID != nil {
			owner = c.PlantKey(*g.TargetEntityID)
		}
	case p.EatParams != nil && p.EatParams.TargetEntityID != nil:
		owner = c.PlantKey(*p.EatParams.TargetEntityID)
	case p.EatParams != nil && p.EatParams.SceneryID != nil:
		owner = c.PlantKey(*p.EatParams.SceneryID)
	}
	for _, v := range a.Sight.Scenery {
		if c.PlantKey(v.ID) == owner {
			kind = v.Kind
			if v.Stage != nil {
				stage = *v.Stage
			}
		}
	}
	m := a.run.data.Manifest
	for _, sc := range m.Scenery {
		if sc.Kind != kind {
			continue
		}
		if sc.Species == nil {
			return owner, a.scenery(entry.Command.Action, sc, c.SceneryID(owner), x, delta)
		}
		species = *sc.Species
	}
	if species == "" && kind != "" {
		species = kind
	}
	if kind == "" {
		plant, ok := s.LabPlantAt(c.EntityID(owner))
		if !ok {
			return owner, fmt.Errorf("missing plant %s", owner)
		}
		species, stage = plant.Species, plant.Stage
	}
	if x.edit != nil {
		if x.edit.Plants == nil || len(x.edit.Changes) != 0 || x.edit.Cause != c.BlockChangeCause(p.Kind()) {
			return owner, errors.New("unrelated plant edit")
		}
		if p.ClearParams == nil && (len(x.edit.Plants.Upserts) != 1 || x.edit.Plants.Upserts[0].OwnerID != owner) {
			return owner, errors.New("wrong gather owner")
		}
	}
	clear := p.ClearParams != nil
	if clear {
		if x.edit == nil || !slices.Equal(x.edit.Plants.Removed, []c.PlantKey{owner}) || len(x.edit.Scenery) > 0 && !slices.Equal(x.edit.Scenery, []c.SceneryChange{{ID: c.SceneryID(owner), Cleared: true}}) {
			return owner, errors.New("missing clear edit")
		}
	}
	var mass, nutrients, count, duration int64
	for _, sp := range m.Vegetation.Species {
		if sp.Slug != species {
			continue
		}
		for _, y := range sp.Yields {
			if !slices.Contains(y.Stages, stage) {
				continue
			}
			var qty int64
			switch {
			case clear && (y.Mode == "clear" || y.ClearReserve != nil):
				// Opening and grown stocks can be below the profile cap.
				// Reprice the actual structural portion and require the
				// physical debits and the owner's net loss to agree below.
				i := slices.IndexFunc(x.changes, func(change c.InventoryChangedEvent) bool { return change.ItemType == y.ItemType })
				if i < 0 {
					continue
				}
				qty = x.changes[i].Delta
				cap := y.Quantity
				if y.ClearReserve != nil {
					cap = min(cap, y.ClearReserve.Quantity)
				}
				if qty <= 0 || qty > cap {
					return owner, fmt.Errorf("clear quantity %d outside 1..%d for %s", qty, cap, y.ItemType)
				}
			case !clear && y.Mode == "gather" && (item == "" || y.ItemType == item):
				if p.EatParams != nil {
					if !slices.ContainsFunc(m.Workshop.Items, func(i c.ItemRule) bool { return i.ItemType == y.ItemType && i.Edible }) {
						continue
					}
					qty = 1
				} else {
					if len(x.changes) != 1 || x.changes[0].ItemType != y.ItemType {
						continue
					}
					qty = x.changes[0].Delta
					if qty <= 0 || qty > min(y.Quantity, limit) {
						return owner, errors.New("impossible plant quantity")
					}
				}
			default:
				continue
			}
			if p.EatParams == nil {
				delta[y.ItemType] = qty
			}
			count++
			mass += qty * y.MassCost
			nutrients += qty * y.NutrientCost
			duration = max(duration, y.DurationMs)
			if slices.Contains([]c.Slug{"seed.flax", "seed.wheat", "material.mushroom", "material.herb"}, y.ItemType) && s.Tick >= 864000 {
				return owner, errors.New("late wild ingredient")
			}
			if y.ItemType == "material.sap" {
				if tool == nil || *tool != "tool.knife" || owner != "ent_000011" {
					return owner, errors.New("unpaid sap")
				}
				a.Facts["sap"] += qty
			}
			a.out.csv("transfers", s.Tick, owner, "harvest", 1, qty*y.MassCost, qty*y.NutrientCost, entry.Command.CommandID, y.ItemType, qty)
		}
	}
	if count == 0 || x.harvest.Source != "crop" || x.harvest.Count != count || x.harvest.Mass != mass || x.harvest.Nutrients != nutrients {
		return owner, fmt.Errorf("harvest receipt for %s: %+v, expected %d / %d / %d", owner, x.harvest, count, mass, nutrients)
	}
	if err := a.ownerLoss(s, entry, owner, amount{mass, nutrients}); err != nil {
		return owner, err
	}
	a.HarvestMass += mass
	a.HarvestNutrients += nutrients
	if clear {
		if tool != nil && *tool == "tool.axe" && s.Tick-entry.SubmitTick == c.Tick((duration+199)/200) {
			a.Facts["axe_speed"]++
		}
		if err := a.harvestCrop(s.Tick, owner, species, stage, delta); err != nil {
			return owner, err
		}
	}
	return owner, nil
}

func (a *workshopAudit) scenery(p c.ActionParams, sc c.SceneryKind, id c.SceneryID, x workshopTransaction, delta stock) error {
	if x.edit == nil || len(x.edit.Scenery) != 1 || x.edit.Cause != c.BlockChangeCause(p.Kind()) || len(x.edit.Changes) != 0 || x.harvest.Count != 0 {
		return errors.New("missing scenery payment")
	}
	var yield []c.ItemStack
	want := c.SceneryChange{ID: id}
	switch {
	case p.ClearParams != nil && sc.Clear != nil:
		want.Cleared = true
		yield = sc.Clear.Yields
	case p.GatherParams != nil && sc.Gather != nil:
		a.Uses[id]++
		want.GathersLeft = sc.Gather.Uses - a.Uses[id]
		yield = sc.Gather.Yields
	default:
		return errors.New("no scenery yield")
	}
	if x.edit.Scenery[0] != want || want.GathersLeft < 0 {
		return errors.New("incorrect scenery debit")
	}
	for _, stack := range yield {
		delta[stack.ItemType] = stack.Quantity
	}
	return nil
}

// The public oak resource counts twigs. Measure the owner's prepaid
// biomass and the litter at its support independently of that display.
func (a *workshopAudit) observeOwner(s *world.State, p c.ActionParams) {
	var id c.SceneryID
	switch {
	case p.GatherParams != nil:
		g := p.GatherParams
		if g.SceneryID != nil {
			id = *g.SceneryID
		}
		if g.TargetEntityID != nil {
			id = c.SceneryID(*g.TargetEntityID)
		}
	case p.ClearParams != nil:
		id = p.ClearParams.SceneryID
	case p.EatParams != nil && p.EatParams.TargetEntityID != nil:
		id = c.SceneryID(*p.EatParams.TargetEntityID)
	case p.EatParams != nil && p.EatParams.SceneryID != nil:
		id = *p.EatParams.SceneryID
	}
	if id == "" {
		return
	}
	r := readCrop(s, id, c.BlockPos{})
	a.PriorOwner, a.PriorBed = c.PlantKey(id), r.support
	a.PriorMass, a.PriorNutrients = r.live.m, r.live.n
	a.PriorLitterMass, a.PriorLitterNutrients = r.litter.m, r.litter.n
}

func (a *workshopAudit) ownerLoss(s *world.State, entry c.LabCommand, owner c.PlantKey, paid amount) error {
	if a.PriorOwner != owner {
		return errors.New("wrong harvest owner")
	}
	for _, p := range a.Crops {
		if p.Owner == owner && p.Seed.Support != a.PriorBed {
			return errors.New("recruit changed supports")
		}
	}
	after := readCrop(s, c.SceneryID(owner), a.PriorBed)
	if (after.species == "") != (entry.Command.Action.ClearParams != nil) || after.support != a.PriorBed {
		return errors.New("wrong surviving owner")
	}
	// Growth and litter decay on the vegetation step can alter both
	// balances. In that case the exact gross receipt remains authoritative.
	if entry.Command.ObservedTick/3000 == s.Tick/3000 {
		before := amount{a.PriorMass, a.PriorNutrients}
		litter := after.litter.sub(amount{a.PriorLitterMass, a.PriorLitterNutrients})
		if loss := before.sub(after.live).sub(litter); loss != paid {
			return fmt.Errorf("owner %s lost %v, receipt %v", owner, loss, paid)
		}
	}
	return nil
}

type workshopBed struct {
	Cell       c.BlockPos
	Material   c.BlockMaterialSlug
	Irrigation c.CommandID
}

func (b workshopBed) stillFull(g world.LabGround) bool {
	return g.HasSoil && g.CapacityML > 0 && g.WaterML == g.CapacityML && g.Material == b.Material
}

// A later natural refill cannot resurrect this evidence. Only the
// measurement on an actual irrigation completion may create a claim.
func (a *workshopAudit) measureBed(cell c.BlockPos, g world.LabGround, id c.CommandID) {
	a.claimBed(cell, g.Material)
	b := workshopBed{cell, g.Material, id}
	if id != "" && b.stillFull(g) {
		a.FullBeds = append(a.FullBeds, b)
	}
}

func (a *workshopAudit) claimBed(cell c.BlockPos, material c.BlockMaterialSlug) c.CommandID {
	for i, b := range a.FullBeds {
		if b.Cell != cell {
			continue
		}
		a.FullBeds = slices.Delete(a.FullBeds, i, i+1)
		if b.Material == material {
			return b.Irrigation
		}
		break
	}
	return ""
}
