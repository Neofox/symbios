package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// Only value data owned by this trial can cross a checkpoint. The input
// list, output handles and callbacks always come from the current run.
type workshopLedger struct {
	Sources                                                          map[c.Slug][]int
	BenchStools                                                      []c.EntityID
	PriorOwner                                                       c.PlantKey
	PriorBed                                                         c.BlockPos
	PriorMass, PriorNutrients, PriorLitterMass, PriorLitterNutrients int64
	Cursor                                                           c.EventCursor
	Next                                                             int
	Status                                                           c.ActionStatus
	Saturated                                                        bool
	First                                                            c.EventSeq
	Seen                                                             c.CommandID
	Sight                                                            c.Observation
	Stock                                                            stock
	PeakBefore, Peak                                                 int
	Jobs                                                             map[c.EntityID]c.StationJob
	Placed                                                           map[c.EntityID]c.Slug
	Lifted                                                           []c.EntityID `json:",omitzero"` // opening objects picked up
	Uses                                                             map[c.SceneryID]int64
	Crops                                                            []workshopCrop
	Facts                                                            map[string]int64
	Drawn, Irrigated, Consumed                                       int64
	HarvestMass, HarvestNutrients                                    int64
	WildFibre                                                        int64
	StoneWalls                                                       []c.BlockPos
	Funding                                                          map[c.CommandID]map[c.Slug]int
	Units                                                            map[c.CommandID]map[c.Slug][]int
	Roofs                                                            []c.BlockPos
	CharcoalWindows                                                  []c.EntityID
	RoofWater                                                        []int64
	Mud                                                              map[c.CommandID]c.CommandID
	FullBeds                                                         []workshopBed
}

type workshopAudit struct {
	workshopLedger
	run *workshopRun
	out *workshopEvidence
	// completed, when set, sees each command the audit has accepted as
	// completed, with its effects. A case adds its own proof there.
	completed func(*world.State, c.LabCommand, workshopTransaction) error
}

func (a *workshopAudit) headers() {
	a.out.csv("beds", "tick", "irrigation", "bed", "waterAfterMl", "capacityMl", "mudDig")
	a.out.csv("sources", "tick", "command", "item", "quantity", "sourceCommand", "sourceRecipe")
	a.out.csv("jobs", "tick", "transition", "station", "recipe", "load", "loaded", "due", "command", "kind")
	a.out.csv("actions", "command", "kind", "submitted", "completed", "seqFirst", "seqLast", "feet", "delta", "expected", "actual", "slots", "capacity", "lightPermille", "daylight", "created", "recipe", "station", "load", "block", "owner")
	a.out.csv("transfers", "tick", "source", "destination", "count", "mass", "nutrients", "command", "item", "units")
	a.out.csv("lineage", "tick", "cause", "origin", "seed", "owner", "watered", "cleared", "stage")
	a.out.csv("budgets", "tick", "drawnMl", "carriedMl", "consumedMl", "irrigatedMl", "waterResidualMl", "waterResidualUl", "nutrientResidual", "harvestMass", "harvestNutrients", "bank")
}

func (a *workshopAudit) inventory(s *world.State) error {
	e := s.Entity(islandWalker)
	if e == nil || e.Inventory == nil || e.Creature == nil || !maps.Equal(a.Stock, carried(e)) {
		return fmt.Errorf("inventory differs from expected %v", a.Stock)
	}
	var stacks []c.ItemStack
	m := a.run.data.Manifest
	capacity := m.Inventory.Slots
	for _, item := range slices.Sorted(maps.Keys(a.Stock)) {
		maxStack := m.Inventory.MaxStack
		for _, rule := range m.Workshop.Items {
			if rule.ItemType != item {
				continue
			}
			if rule.StackLimit != nil {
				maxStack = min(maxStack, *rule.StackLimit)
			}
			if rule.SlotBonus != nil {
				capacity += *rule.SlotBonus
			}
		}
		for left := a.Stock[item]; left > 0; left -= maxStack {
			stacks = append(stacks, c.ItemStack{ItemType: item, Quantity: min(left, maxStack)})
		}
	}
	if capacity != e.Inventory.Capacity || capacity != e.Creature.CarryCapacity || int64(len(stacks)) > capacity || !slices.Equal(stacks, e.Inventory.Items) {
		return errors.New("incorrect capacity or canonical stacks")
	}
	if a.Stock["item.bag"] == 0 {
		a.PeakBefore = max(a.PeakBefore, len(stacks))
	}
	a.Peak = max(a.Peak, len(stacks))
	return nil
}

func workshopPayment(before, expected stock, changes []c.InventoryChangedEvent) (stock, error) {
	after := maps.Clone(before)
	seen := stock{}
	for _, v := range changes {
		item := v.ItemType
		if v.EntityID != islandWalker || seen[item] != 0 || v.Delta == 0 || v.Delta != expected[item] || v.QuantityAfter != before[item]+v.Delta || v.QuantityAfter < 0 {
			return nil, fmt.Errorf("invalid transfer %+v with %v, expected %v", v, before, expected)
		}
		seen[item] = v.Delta
		after[item] = v.QuantityAfter
		if after[item] == 0 {
			delete(after, item)
		}
	}
	if !maps.Equal(expected, seen) {
		return nil, fmt.Errorf("missing payment: %v, expected %v", seen, expected)
	}
	return after, nil
}

func (a *workshopAudit) budget(s *world.State) error {
	if err := s.CheckFieldBalances(); err != nil {
		return err
	}
	mass, n, seeds, err := s.LabHarvestBalance()
	if err != nil {
		return err
	}
	w := s.LabTickReading()
	a.out.csv("budgets", s.Tick, w.DrawnML, w.CarriedML, w.ConsumedML, w.IrrigatedML, w.WaterResidualML, w.WaterResidualUL, w.NutrientResidual, mass, n, seeds)
	if w.WaterResidualML != 0 || w.WaterResidualUL != 0 || w.NutrientResidual != 0 || mass != a.HarvestMass || n != a.HarvestNutrients {
		return errors.New("field or plant imbalance")
	}
	return a.water(w)
}

func (a *workshopAudit) water(w world.LabTickReading) error {
	if w.WaterResidualML != 0 || w.WaterResidualUL != 0 || w.NutrientResidual != 0 || w.OpeningCarriedML != 0 || w.DrawnML != a.Drawn || w.IrrigatedML != a.Irrigated || w.ConsumedML != a.Consumed || w.CarriedML != 1000*a.Stock["material.water"] || w.CarriedML != a.Drawn-a.Irrigated-a.Consumed {
		return fmt.Errorf("water mismatch drawn=%d irrigated=%d consumed=%d carried=%d", a.Drawn, a.Irrigated, a.Consumed, w.CarriedML)
	}
	return nil
}

// All private gross transfers, as well as action events, live for just
// one tick. A terminal result must close the entire transaction that tick.
type workshopTransaction struct {
	changes        []c.InventoryChangedEvent
	edit           *c.BlocksChangedEvent
	created        *c.EntityCreatedEvent
	removed        *c.EntityRemovedEvent
	job            *c.StationJobChangedEvent
	water          *c.WaterTransferredEvent
	inspected      *c.InspectedEvent
	sow            *world.SeedTransfer
	added, harvest c.LabVegetationTransfer
}

func (x *workshopTransaction) empty() bool {
	return len(x.changes) == 0 && x.edit == nil && x.created == nil && x.removed == nil && x.job == nil && x.water == nil && x.inspected == nil && x.sow == nil && x.added.Count == 0 && x.harvest.Count == 0
}

func (a *workshopAudit) visit(s *world.State, events []c.WorldEvent) error {
	if s.Tick == 0 {
		a.Stock = stock{"food.berry": 3, "seed.carrot": 2}
		a.Sources = map[c.Slug][]int{"food.berry": {-1, -1, -1}, "seed.carrot": {-1, -1}}
		a.Facts = map[string]int64{}
		a.Placed = map[c.EntityID]c.Slug{}
		a.Jobs = map[c.EntityID]c.StationJob{}
		a.Uses = map[c.SceneryID]int64{}
		if err := a.inventory(s); err != nil {
			return err
		}
	}
	a.shelter(s)
	var x workshopTransaction
	if err := a.transfers(s, &x); err != nil {
		return err
	}
	commands := a.run.in.Commands
	for _, event := range events {
		a.Cursor++
		if event.Tick != s.Tick || c.EventCursor(event.Seq) != a.Cursor || event.WorldID != s.WorldID || event.SimMillis != s.SimMillis() {
			return fmt.Errorf("event gap at %d", a.Cursor)
		}
		p := event.Payload
		if j := p.StationJobChangedEvent; j != nil && j.Transition == "ready" {
			if err := a.ready(s, event, *j); err != nil {
				return err
			}
			continue
		}
		if event.CorrelationID == nil {
			if event.ActorID != nil || p.InventoryChangedEvent != nil || p.EntityCreatedEvent != nil || p.EntityRemovedEvent != nil || p.StationJobChangedEvent != nil || p.WaterTransferredEvent != nil || p.ActionStatusChangedEvent != nil || p.InspectedEvent != nil {
				return errors.New("uncorrelated action")
			}
			continue
		}
		if a.Next >= len(commands) {
			return errors.New("unexpected action")
		}
		entry := commands[a.Next]
		cmd := entry.Command
		if event.ActorID == nil || *event.ActorID != islandWalker || *event.CorrelationID != c.CorrelationID(cmd.CommandID) || a.Seen != cmd.CommandID {
			return fmt.Errorf("wrong actor, sighting or correlation for %s", cmd.CommandID)
		}
		if v := p.ActionStatusChangedEvent; v != nil {
			if v.Kind != c.ActionKind(cmd.Action.Kind()) || v.CommandID != cmd.CommandID || v.Issuer != cmd.Issuer || v.ReasonCode != nil {
				return fmt.Errorf("unexpected result for %s: %s %v", cmd.CommandID, v.Status, v.ReasonCode)
			}
			switch {
			case a.Status == "" && v.Status == "accepted" && s.Tick == entry.SubmitTick:
				a.Status, a.First = v.Status, event.Seq
			case a.Status == "accepted" && v.Status == "running" && s.Tick == entry.SubmitTick+1:
				a.Status = v.Status
			case a.Status == "running" && v.Status == "completed":
				if err := a.complete(s, entry, x, event.Seq); err != nil {
					return fmt.Errorf("%s: %w", cmd.CommandID, err)
				}
				if a.completed != nil {
					if err := a.completed(s, entry, x); err != nil {
						return fmt.Errorf("%s: %w", cmd.CommandID, err)
					}
				}
				a.Next++
				a.Status, a.Seen, a.Sight = "", "", c.Observation{}
				x = workshopTransaction{}
			default:
				return fmt.Errorf("invalid transition %s to %s for %s", a.Status, v.Status, cmd.CommandID)
			}
			continue
		}
		if a.Status != "running" {
			return errors.New("action effect outside running interval")
		}
		switch {
		case p.InventoryChangedEvent != nil:
			x.changes = append(x.changes, *p.InventoryChangedEvent)
		case p.BlocksChangedEvent != nil && x.edit == nil:
			x.edit = p.BlocksChangedEvent
		case p.EntityCreatedEvent != nil && x.created == nil:
			x.created = p.EntityCreatedEvent
		case p.EntityRemovedEvent != nil && x.removed == nil:
			x.removed = p.EntityRemovedEvent
		case p.StationJobChangedEvent != nil && x.job == nil:
			x.job = p.StationJobChangedEvent
			if !slices.Equal(event.SubjectIDs, []c.EntityID{x.job.StationEntityID}) {
				return errors.New("wrong station subject")
			}
		case p.WaterTransferredEvent != nil && x.water == nil:
			x.water = p.WaterTransferredEvent
		case p.InspectedEvent != nil && x.inspected == nil:
			x.inspected = p.InspectedEvent
		default:
			return fmt.Errorf("unexpected or repeated %s", p.Type())
		}
	}
	if !x.empty() || s.DurableCursor() != a.Cursor {
		return errors.New("effect without completion or missing event")
	}
	// Only freshly saturated soils need watching. Drop the proof as
	// soon as a bed dries, is buried or changes material.
	if len(a.FullBeds) > 0 && (s.Tick%5 == 0 || len(events) > 0) {
		a.FullBeds = slices.DeleteFunc(a.FullBeds, func(b workshopBed) bool {
			return !b.stillFull(s.LabGroundAt(workshopCell(b.Cell)))
		})
	}
	if s.Tick%3000 == 0 {
		if err := a.water(s.LabTickReading()); err != nil {
			return err
		}
	}
	if a.Next < len(commands) && commands[a.Next].SubmitTick == s.Tick+1 {
		if err := a.observe(s, commands[a.Next].Command); err != nil {
			return err
		}
	}
	return nil
}

func (a *workshopAudit) observe(s *world.State, cmd c.ActionCommand) error {
	o, err := world.Observe(s, islandWalker)
	if err != nil {
		return err
	}
	if err = a.out.contract("observations", o); err != nil {
		return err
	}
	if o.Tick != cmd.ObservedTick || !offeredWorkshop(o, cmd.Action) {
		return fmt.Errorf("no sighting for %s %s at %v, slots %d", cmd.CommandID, cmd.Action.Kind(), o.Blocks.Cell, len(o.Self.Inventory.Items))
	}
	a.Sight, a.Seen = o, cmd.CommandID
	a.observeOwner(s, cmd.Action)
	if p := cmd.Action.DigParams; p != nil {
		ground := s.LabGroundAt(workshopCell(p.Cell))
		a.Saturated = ground.HasSoil && ground.WaterML == ground.CapacityML
	}
	// Night work by torchlight, not travel or rest.
	if a.Facts["place.material.torch"] > 0 && o.Environment.Daylight == 0 && o.Workshop.LightPermille == 300 && isWork(cmd.Action) {
		a.Facts["night_torch"]++
	}
	// Indoors by day, the charcoal-glass window alone sets the work light:
	// no torch or other pane is brighter.
	if o.Environment.Daylight > 0 {
		for _, w := range a.CharcoalWindows {
			if light := s.LabWindowLight(islandWalker, w); light > 0 && o.Workshop.LightPermille == light {
				a.Facts["indoor_daylight"]++
				break
			}
		}
	}
	return nil
}

func offeredWorkshop(o c.Observation, p c.ActionParams) bool {
	kind := c.ActionKind(p.Kind())
	index := slices.IndexFunc(o.AvailableActions, func(x c.AvailableAction) bool { return x.Kind == kind })
	if index < 0 || o.Workshop == nil {
		return false
	}
	target := func(id *c.EntityID) bool {
		return id == nil || slices.Contains(o.AvailableActions[index].TargetEntityIDs, *id)
	}
	nearby := func(pos c.BlockPos) bool {
		return slices.ContainsFunc(o.Blocks.Nearby, func(b c.ObservedBlock) bool { return b.B == pos })
	}
	source := func(w *c.WaterSource) bool {
		return w == nil || slices.ContainsFunc(o.Water, func(v c.ObservedWater) bool { return v.Source != nil && *v.Source == *w })
	}
	tool := func(t *c.Slug) bool { return t == nil || slices.Contains(o.Workshop.Tools, *t) }
	product := func(offers []c.PlantProduct, item *c.Slug) bool {
		return item == nil || len(offers) == 0 || slices.ContainsFunc(offers, func(x c.PlantProduct) bool { return x.ItemType == *item && x.Fill != "empty" })
	}
	switch {
	case p.MoveToParams != nil:
		return target(p.MoveToParams.TargetEntityID)
	case p.GatherParams != nil:
		g := p.GatherParams
		if !tool(g.ToolItemType) || !source(g.Source) {
			return false
		}
		if g.SceneryID != nil {
			return slices.ContainsFunc(o.Scenery, func(x c.ObservedScenery) bool {
				return x.ID == *g.SceneryID && x.Gatherable && product(x.Products, g.ItemType)
			})
		}
		if g.TargetEntityID != nil {
			return target(g.TargetEntityID) && slices.ContainsFunc(o.VisibleEntities, func(x c.ObservedEntity) bool {
				return x.EntityID == *g.TargetEntityID && product(x.Products, g.ItemType)
			})
		}
		return g.Source != nil
	case p.InspectParams != nil:
		return target(&p.InspectParams.TargetEntityID)
	case p.PickUpParams != nil:
		return target(&p.PickUpParams.TargetEntityID)
	case p.ClearParams != nil:
		return tool(p.ClearParams.ToolItemType) && slices.ContainsFunc(o.Scenery, func(x c.ObservedScenery) bool { return x.ID == p.ClearParams.SceneryID && x.Clearable })
	case p.DigParams != nil:
		return tool(p.DigParams.ToolItemType) && nearby(p.DigParams.Cell)
	case p.BuildBlockParams != nil:
		return slices.Contains(o.Blocks.Placeable, p.BuildBlockParams.ItemType)
	case p.PlaceParams != nil:
		return slices.Contains(o.Workshop.Objects, p.PlaceParams.ItemType)
	case p.PlantParams != nil:
		bed := p.PlantParams.Cell
		bed.Y--
		return nearby(bed)
	case p.WaterParams != nil:
		return target(p.WaterParams.TargetEntityID) && (p.WaterParams.Cell == nil || nearby(*p.WaterParams.Cell))
	case p.RestParams != nil:
		return target(p.RestParams.TargetEntityID)
	case p.SleepParams != nil:
		return target(p.SleepParams.TargetEntityID)
	case p.EatParams != nil:
		return target(p.EatParams.TargetEntityID)
	case p.DrinkParams != nil:
		return target(p.DrinkParams.TargetEntityID) && source(p.DrinkParams.Source)
	case p.WaitParams != nil:
		return true
	case p.CraftParams != nil:
		q := p.CraftParams
		if q.CollectLoadID != nil {
			return q.StationEntityID != nil && slices.Contains(o.Workshop.Pickups, c.ReadyPickup{StationEntityID: *q.StationEntityID, RecipeID: q.RecipeID, LoadCommandID: *q.CollectLoadID})
		}
		return slices.ContainsFunc(o.Workshop.Recipes, func(r c.RecipeOffer) bool {
			if q.RecipeID != r.RecipeID || (q.ToolItemType == nil) != (r.ToolItemType == nil) || q.ToolItemType != nil && *q.ToolItemType != *r.ToolItemType {
				return false
			}
			return q.StationEntityID == nil && len(r.StationEntityIDs) == 0 || q.StationEntityID != nil && slices.Contains(r.StationEntityIDs, *q.StationEntityID)
		})
	}
	return false
}

// The roof must take rain that would have reached the bed: while it rains
// on the roof's region, water arrives on the roof and the bed below is no
// rain receiver.
func (a *workshopAudit) shelter(s *world.State) {
	probe := s.LabTerrainProbe()
	for i := 0; i < len(a.Roofs); i++ {
		roof := workshopCell(a.Roofs[i])
		top := s.LabGroundAt(roof)
		water := (top.FilmML+top.PendingML)*1000 + top.FilmRemainderUL
		before := a.RoofWater[i]
		a.RoofWater[i] = water
		env, ok := s.EnvironmentForRegion(top.Region)
		if !ok || !raining(env) || water <= before || !top.RainReceiver {
			continue
		}
		at := roof
		for at.Y--; at.Y >= 0 && !probe(at).Solid; at.Y-- {
		}
		if at.Y >= 0 && !s.LabGroundAt(at).RainReceiver {
			a.Facts["roof_rain"]++
			a.Roofs = slices.Delete(a.Roofs, i, i+1)
			a.RoofWater = slices.Delete(a.RoofWater, i, i+1)
			i--
		}
	}
}

func raining(env c.Environment) bool {
	return slices.ContainsFunc(env.Variables, func(v c.EnvironmentValue) bool {
		return v.Variable == c.EnvironmentVariablePrecipitationRate && v.Value > 0
	})
}

// Work changes the world or the pack. Travel, rest and inspection do not.
func isWork(p c.ActionParams) bool {
	switch c.ActionKind(p.Kind()) {
	case "move_to", "rest", "sleep", "wait", "inspect":
		return false
	}
	return true
}
