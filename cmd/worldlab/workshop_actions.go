package main

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

func matchesBatch(j c.StationJob, event c.StationJobChangedEvent, t c.Tick) bool {
	if j.RecipeID != event.RecipeID || j.LoadCommandID != event.LoadCommandID {
		return false
	}
	switch event.Transition {
	case "ready":
		return j.State == "running" && t == j.DueTick
	case "collected":
		return j.State == "ready" && t > j.DueTick
	case "loaded":
		return j.State == "running" && t == j.LoadedTick
	}
	return false
}

func (a *workshopAudit) ready(s *world.State, e c.WorldEvent, j c.StationJobChangedEvent) error {
	job := a.Jobs[j.StationEntityID]
	if !matchesBatch(job, j, s.Tick) || e.ActorID != nil || e.CorrelationID == nil || *e.CorrelationID != c.CorrelationID(job.LoadCommandID) || !slices.Equal(e.SubjectIDs, []c.EntityID{j.StationEntityID}) {
		return errors.New("incorrect autonomous readiness")
	}
	job.State = "ready"
	station := s.Entity(j.StationEntityID)
	if station == nil || station.Job == nil || *station.Job != job {
		return errors.New("station not ready")
	}
	a.Jobs[j.StationEntityID] = job
	a.out.csv("jobs", s.Tick, j.Transition, j.StationEntityID, job.RecipeID, job.LoadCommandID, job.LoadedTick, job.DueTick, "", "")
	return nil
}

// Idle intervals, travel, rest and sleep do not establish concurrent work.
func (a *workshopAudit) overlap(t c.Tick, kind c.ActionKind) {
	switch kind {
	case "move_to", "rest", "sleep", "wait", "inspect":
		return
	}
	for _, station := range slices.Sorted(maps.Keys(a.Jobs)) {
		job := a.Jobs[station]
		if job.LoadedTick < t && t < job.DueTick {
			key := "kiln_work"
			if job.RecipeID == "recipe.fermented_drink" {
				key = "still_work"
			}
			a.Facts[key]++
			a.out.csv("jobs", t, "work", station, job.RecipeID, job.LoadCommandID, job.LoadedTick, job.DueTick, a.Seen, kind)
		}
	}
}

func (a *workshopAudit) craft(s *world.State, entry c.LabCommand, x workshopTransaction, delta stock) error {
	cmd := entry.Command
	p := cmd.Action.CraftParams
	recipes := a.run.data.Manifest.Recipes
	i := slices.IndexFunc(recipes, func(v c.Recipe) bool { return v.RecipeID == p.RecipeID })
	if i < 0 {
		return fmt.Errorf("unknown recipe %s", p.RecipeID)
	}
	recipe := recipes[i]
	var station *c.Entity
	if p.StationEntityID != nil {
		station = s.Entity(*p.StationEntityID)
		if recipe.StationAssetID == nil || station == nil || station.AssetID != *recipe.StationAssetID || station.PlacedItemType == nil || a.Placed[station.ID] != *station.PlacedItemType {
			return errors.New("wrong workshop station")
		}
	} else if recipe.StationAssetID != nil {
		return errors.New("missing workshop station")
	}
	collect := p.CollectLoadID != nil
	duration := int64(recipe.DurationMillis)
	if collect {
		duration = 1000
	}
	if s.Tick-entry.SubmitTick != c.Tick((duration+99)/100) {
		return errors.New("wrong craft duration")
	}
	if recipe.ProcessMillis != nil {
		if x.job == nil || station == nil || x.job.StationEntityID != station.ID {
			return errors.New("missing station transfer")
		}
		old, busy := a.Jobs[station.ID]
		if collect {
			if !busy || *p.CollectLoadID != old.LoadCommandID || old.RecipeID != p.RecipeID || x.job.Transition != "collected" || !matchesBatch(old, *x.job, s.Tick) || station.Job != nil {
				return errors.New("wrong collection")
			}
			delete(a.Jobs, station.ID)
			a.out.csv("jobs", s.Tick, x.job.Transition, station.ID, old.RecipeID, old.LoadCommandID, old.LoadedTick, old.DueTick, cmd.CommandID, p.Kind)
		} else {
			job := c.StationJob{RecipeID: p.RecipeID, LoadCommandID: cmd.CommandID, LoadedTick: s.Tick, DueTick: s.Tick + c.Tick((*recipe.ProcessMillis+99)/100), State: "running"}
			if busy || station.Job == nil || *station.Job != job || x.job.Transition != "loaded" || !matchesBatch(job, *x.job, s.Tick) {
				return errors.New("wrong station load")
			}
			a.Jobs[station.ID] = job
			a.out.csv("jobs", s.Tick, x.job.Transition, station.ID, job.RecipeID, job.LoadCommandID, job.LoadedTick, job.DueTick, cmd.CommandID, p.Kind)
		}
	} else if collect || x.job != nil {
		return errors.New("unexpected station job")
	}
	if !collect {
		for _, input := range recipe.Inputs {
			if input.Quantity > a.Stock[input.ItemType] {
				return fmt.Errorf("unfunded %s", input.ItemType)
			}
			delta[input.ItemType] -= input.Quantity
			if input.ItemType == "material.flax_fibre" && a.WildFibre > 0 {
				if p.RecipeID != "recipe.flax_rope" || a.WildFibre < input.Quantity {
					return errors.New("wild fibre used outside rope")
				}
				a.WildFibre -= input.Quantity
			}
		}
		a.Consumed -= 1000 * delta["material.water"]
	}
	if collect || recipe.ProcessMillis == nil {
		for _, output := range recipe.Outputs {
			delta[output.ItemType] += output.Quantity
		}
		a.Facts[string(p.RecipeID)]++
	}
	return nil
}

func (a *workshopAudit) place(s *world.State, p c.PlaceParams, creation *c.EntityCreatedEvent) error {
	if creation == nil {
		return errors.New("missing object creation")
	}
	e := s.Entity(creation.EntityID)
	if e == nil || e.PlacedItemType == nil || *e.PlacedItemType != p.ItemType || e.Construction == nil || e.Construction.State != "complete" || e.Construction.Anchor != p.Cell || e.Construction.Rotation != p.Rotation || e.AssetID != creation.AssetID || e.Kind != creation.Kind || e.Transform != creation.Transform || a.Placed[e.ID] != "" {
		return errors.New("placed object mismatch")
	}
	a.Placed[e.ID] = p.ItemType
	a.Facts["place."+string(p.ItemType)]++
	return nil
}

// A pick-up removes one placed object, the trip's own or an opening one,
// and credits exactly its item.
func (a *workshopAudit) pickUp(s *world.State, p c.PickUpParams, removed *c.EntityRemovedEvent, delta stock) error {
	id := p.TargetEntityID
	item := a.Placed[id]
	if item == "" {
		for _, e := range a.run.data.Entities {
			if e.ID == id && e.PlacedItemType != nil && !slices.Contains(a.Lifted, id) {
				item = *e.PlacedItemType
			}
		}
	}
	if item == "" || removed.EntityID != id || removed.Reason != c.EntityRemovalReasonPickedUp || s.Entity(id) != nil {
		return errors.New("wrong pick-up")
	}
	if a.Placed[id] != "" {
		delete(a.Placed, id)
	} else {
		a.Lifted = append(a.Lifted, id)
	}
	delta[item] = 1
	a.Facts["pick_up."+string(item)]++
	return nil
}

func workshopCell(pos c.BlockPos) world.Cell {
	return world.Cell{X: int(pos.X), Y: int(pos.Y), Z: int(pos.Z)}
}

func (a *workshopAudit) block(s *world.State, entry c.LabCommand, x workshopTransaction, delta stock) error {
	p := entry.Command.Action
	if x.edit == nil || len(x.edit.Changes) != 1 {
		return errors.New("missing block transfer")
	}
	cell := x.edit.Changes[0]
	if b := p.BuildBlockParams; b != nil {
		if x.edit.Cause != "build" || cell.B != b.Cell || "block."+string(cell.To) != string(b.ItemType) {
			return errors.New("wrong building payment")
		}
		delta[b.ItemType] = -1
		a.Facts["build."+string(b.ItemType)]++
		switch b.ItemType {
		case "block.thatch_roof":
			probe := s.LabTerrainProbe()
			at := workshopCell(b.Cell)
			for at.Y--; at.Y >= 0; at.Y-- {
				if !probe(at).Solid {
					continue
				}
				bed := s.LabGroundAt(at)
				if at.Y+1 < int(b.Cell.Y) && bed.HasSoil && !bed.RainReceiver && s.LabGroundAt(workshopCell(b.Cell)).RainReceiver {
					a.Facts["sheltered"]++
					a.Roofs = append(a.Roofs, b.Cell)
					a.RoofWater = append(a.RoofWater, 0)
				}
				break
			}
		}
		return nil
	}
	d := p.DigParams
	if x.edit.Cause != "dig" || cell.B != d.Cell || cell.To != "air" || !slices.ContainsFunc(a.Sight.Blocks.Nearby, func(b c.ObservedBlock) bool { return b.B == d.Cell && b.Material == cell.From }) {
		return errors.New("wrong dig transfer")
	}
	m := a.run.data.Manifest
	for _, b := range m.Blocks.Materials {
		if b.Slug != cell.From || b.Yields == nil {
			continue
		}
		item := *b.Yields
		if a.Saturated && slices.ContainsFunc(m.Soil.Profiles, func(p c.SoilProfile) bool { return p.Material == b.Slug && p.MudEligible }) {
			item = "material.mud"
		}
		delta[item] = 1
		if water := a.claimBed(d.Cell, cell.From); water != "" && item == "material.mud" {
			if a.Mud == nil {
				a.Mud = map[c.CommandID]c.CommandID{}
			}
			a.Mud[entry.Command.CommandID] = water
			a.out.csv("beds", s.Tick, water, d.Cell, "", "", entry.Command.CommandID)
		}
		if item == "block.stone_wall" {
			a.recoverWall(d.Cell)
		}
		if d.ToolItemType != nil && *d.ToolItemType == "tool.pick" && b.DigMillis != nil && s.Tick-entry.SubmitTick == c.Tick((int64(*b.DigMillis)+199)/200) {
			a.Facts["pick_speed"]++
		}
		return nil
	}
	return errors.New("unpriced dig")
}

func (a *workshopAudit) draw(s *world.State, p c.ActionParams, x workshopTransaction, delta stock) error {
	var body c.WaterBodyID
	op := c.WaterTransferOperationDraw
	if p.GatherParams != nil {
		body = p.GatherParams.Source.BodyID
		delta["material.water"] = 1
	} else {
		op = "drink"
		if d := p.DrinkParams; d.Source != nil {
			body = d.Source.BodyID
		} else if d.TargetEntityID != nil {
			if e := s.Entity(*d.TargetEntityID); e != nil && e.WaterBodyID != nil {
				body = *e.WaterBodyID
			}
		}
		a.Consumed += 1000
	}
	if x.water == nil || x.water.BodyID == nil || *x.water.BodyID != body || x.water.AmountMl != 1000 || x.water.Operation != op || x.edit == nil || x.edit.Cause != c.BlockChangeCause(p.Kind()) || !(slices.ContainsFunc(x.edit.Water.Bodies, func(w c.WaterBody) bool { return w.ID == body }) || slices.Contains(x.edit.Water.Removed, body)) {
		return errors.New("missing finite water draw")
	}
	a.Drawn += 1000
	return nil
}

func (a *workshopAudit) complete(s *world.State, entry c.LabCommand, x workshopTransaction, last c.EventSeq) error {
	cmd := entry.Command
	p := cmd.Action
	kind := c.ActionKind(p.Kind())
	draw := p.GatherParams != nil && p.GatherParams.Source != nil || p.DrinkParams != nil && p.DrinkParams.ItemType == nil
	harvest := p.GatherParams != nil && !draw || p.ClearParams != nil || p.EatParams != nil && p.EatParams.ItemType == nil
	if (x.created != nil) != (p.PlaceParams != nil) || (x.removed != nil) != (p.PickUpParams != nil) || (x.inspected != nil) != (p.InspectParams != nil) || (x.water != nil) != (draw || p.WaterParams != nil) || (x.sow != nil || x.added.Count > 0) != (p.PlantParams != nil) ||
		x.job != nil && p.CraftParams == nil || x.harvest.Count > 0 && !harvest || x.edit != nil && !harvest && !draw && p.DigParams == nil && p.BuildBlockParams == nil {
		return errors.New("unrelated action effects")
	}
	delta := stock{}
	var err error
	var owner c.PlantKey
	var created, station c.EntityID
	var recipe c.Slug
	var load c.CommandID
	var block c.BlockChangeCause
	a.overlap(s.Tick, kind)
	switch {
	case draw:
		err = a.draw(s, p, x, delta)
	case harvest:
		owner, err = a.harvest(s, entry, x, delta)
	case p.CraftParams != nil:
		q := p.CraftParams
		recipe = q.RecipeID
		if q.StationEntityID != nil {
			station = *q.StationEntityID
		}
		if x.job != nil {
			load = x.job.LoadCommandID
		}
		err = a.craft(s, entry, x, delta)
	case p.PlaceParams != nil:
		created = x.created.EntityID
		err = a.place(s, *p.PlaceParams, x.created)
		delta[p.PlaceParams.ItemType] = -1
	case p.PickUpParams != nil:
		err = a.pickUp(s, *p.PickUpParams, x.removed, delta)
	case p.DigParams != nil || p.BuildBlockParams != nil:
		err = a.block(s, entry, x, delta)
	case p.PlantParams != nil:
		err = a.sow(s, *p.PlantParams, x)
		delta[p.PlantParams.ItemType] = -1
	case p.WaterParams != nil:
		err = a.irrigate(s, *p.WaterParams, x)
		delta["material.water"] = -1
	case p.DrinkParams != nil:
		item := *p.DrinkParams.ItemType
		delta[item] = -1
		if item == "material.water" {
			a.Consumed += 1000
		}
		a.Facts["drink."+string(item)]++
	case p.EatParams != nil && p.EatParams.ItemType != nil:
		item := *p.EatParams.ItemType
		delta[item] = -1
		a.Facts["eat."+string(item)]++
	case p.RestParams != nil:
		if id := p.RestParams.TargetEntityID; id != nil && slices.Contains(a.BenchStools, *id) {
			a.Facts["bench_rest"]++
		}
	case p.SleepParams != nil:
		a.Facts["sleep"]++
	case p.InspectParams != nil:
		if x.inspected.Entity.EntityID != p.InspectParams.TargetEntityID {
			return errors.New("wrong inspection")
		}
	case p.WaitParams != nil || p.MoveToParams != nil:
	default:
		return fmt.Errorf("unsupported workshop action %s", kind)
	}
	if err != nil {
		return err
	}
	if x.edit != nil {
		block = x.edit.Cause
	}
	after, err := workshopPayment(a.Stock, delta, x.changes)
	if err != nil {
		return err
	}
	if err := a.allocate(s.Tick, cmd, x.changes, created); err != nil {
		return err
	}
	a.Stock = after
	if err = a.inventory(s); err != nil {
		return err
	}
	if err = a.water(s.LabTickReading()); err != nil {
		return err
	}
	actor := s.Entity(islandWalker)
	if want := a.needs(s, cmd.Action); !nearNeeds(actor.Creature.Needs, want) || actor.Creature.Asleep {
		return fmt.Errorf("unexpected needs or sleep change: %+v, want %+v", actor.Creature.Needs, want)
	}
	a.out.csv("actions", cmd.CommandID, kind, entry.SubmitTick, s.Tick, a.First, last, actor.Transform.Position, delta, after, carried(actor), len(actor.Inventory.Items), actor.Inventory.Capacity, a.Sight.Workshop.LightPermille, a.Sight.Environment.Daylight, created, recipe, station, load, block, owner)
	for _, v := range x.changes {
		a.out.csv("transfers", s.Tick, "action", islandWalker, 1, "", "", cmd.CommandID, v.ItemType, v.Delta)
	}
	return nil
}

type workshopVerdict struct {
	name string
	ok   bool
}

func (a *workshopAudit) verdicts() []workshopVerdict {
	f := a.Facts
	return []workshopVerdict{
		{"bench stool and rest", f["recipe.knife"] > 0 && f["recipe.workbench"] > 0 && f["recipe.stool"] > 0 && f["bench_rest"] > 0},
		{"four fired bricks in a wall", f["recipe.wet_clay"] >= 4 && f["recipe.fire_brick"]+f["recipe.brick_plank"] >= 4 && f["recipe.brick_wall"] > 0 && f["fired_wall"] > 0},
		{"separate mortar payments", f["recipe.mortar"] >= 2 && f["recipe.stone_wall"] > 0 && f["recipe.brick_wall"] > 0},
		{"stone wall recovered", f["recipe.cobble"] >= 2 && f["recipe.stone_wall"] > 0 && f["redig"] > 0},
		{"charcoal glass window", f["charcoal_window"] > 0 && f["indoor_daylight"] > 0},
		{"ore, fuel and both iron tools", a.ironTools() && f["pick_speed"] > 0 && f["axe_speed"] > 0},
		{"thatch roof over a bed", f["recipe.thatch_roof"] > 0 && f["sheltered"] > 0 && f["roof_rain"] > 0},
		{"planted flax and bag capacity", f["flora.flax"] >= 2 && f["recipe.bag"] > 0 && a.PeakBefore <= 16 && a.Peak > 16},
		{"both ropes for mill, bag and roof", f["used.recipe.flax_rope"] > 0 && f["used.recipe.reed_rope"] > 0 && f["recipe.mill"] > 0 && f["recipe.bag"] > 0 && f["recipe.thatch_roof"] > 0},
		{"planted wheat to bread eaten", f["flora.wheat"] > 0 && f["recipe.flour"] > 0 && f["eat.food.bread"] > 0},
		{"fermentation, other work and drink", f["recipe.fermented_drink"] > 0 && f["still_work"] > 0 && f["drink.food.fermented_drink"] > 0},
		{"paid sap, torch and glue", f["sap"] >= 2 && f["night_torch"] > 0 && f["glued"] > 0},
		{"dyed hanging and plank", f["place.material.dyed_cloth"] > 0 && f["build.block.dyed_plank"] > 0},
		{"irrigated mud to wattle", f["irrigated_wall"] > 0},
	}
}

func (a *workshopAudit) finish() error {
	for _, p := range a.Crops {
		if p.Harvest != "" && !p.paid() {
			return errors.New("harvest owner mismatch")
		}
	}
	if len(a.Jobs) > 0 || a.Status != "" {
		return errors.New("missing collection or completed action")
	}
	var missing []string
	for i, v := range a.verdicts() {
		if !v.ok {
			missing = append(missing, fmt.Sprintf("%d %s", i+1, v.name))
		}
	}
	if a.Facts["kiln_work"] == 0 {
		missing = append(missing, "work during firing")
	}
	if a.Facts["sleep"] == 0 {
		missing = append(missing, "sleep")
	}
	if len(missing) > 0 {
		return judgeError("workshop_chains", fmt.Errorf("missing workshop proof: %s", strings.Join(missing, ", ")))
	}
	return nil
}

// needs works out by itself what a body should miss once an action has ended:
// what it missed at the start, what the minutes since then took, and what it ate
// or drank (ADR 0032). It shares nothing with the kernel but the law.
func (a *workshopAudit) needs(s *world.State, p c.ActionParams) c.Needs {
	n := a.Sight.Self.Body.Needs
	const minute = 600 // ticks
	minutes := float64(s.Tick/minute - a.Sight.Tick/minute)
	food, water, energy := -0.10, -0.14, -0.12 // an hour
	switch {
	case p.SleepParams != nil:
		food, water, energy = -0.04, -0.05, 0.20
	case p.RestParams != nil:
		energy = 0.03
	}
	clamp := func(x float64) float64 { return min(1, max(0, x)) }
	n.Satiety, n.Hydration, n.Energy = clamp(n.Satiety+food*minutes/60), clamp(n.Hydration+water*minutes/60), clamp(n.Energy+energy*minutes/60)
	var item c.Slug
	switch {
	case p.EatParams != nil && p.EatParams.ItemType != nil:
		item = *p.EatParams.ItemType
	case p.DrinkParams != nil:
		if n.Hydration = clamp(n.Hydration + 0.25); p.DrinkParams.ItemType != nil {
			item = *p.DrinkParams.ItemType
		}
	}
	for _, rule := range a.run.data.Manifest.Workshop.Items {
		if rule.ItemType == item {
			n.Satiety = clamp(n.Satiety + float64(rule.Nutrition)/1000)
		}
	}
	return n
}

// nearNeeds allows for the one minute in which an action begins or ends.
func nearNeeds(a, b c.Needs) bool {
	near := func(x, y float64) bool { return math.Abs(x-y) < 0.006 }
	return near(a.Satiety, b.Satiety) && near(a.Hydration, b.Hydration) && near(a.Energy, b.Energy)
}
