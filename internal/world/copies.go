package world

import (
	"slices"

	"symbios/generated/go/contracts"
)

// Input commands and observer projections cross the world's mutation boundary.
func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func copyEntity(e contracts.Entity) contracts.Entity {
	e.Label = copyPtr(e.Label)
	e.Affordances = slices.Clone(e.Affordances)
	e.Creature = copyPtr(e.Creature)
	if c := e.Creature; c != nil {
		c.HeldItem = copyPtr(c.HeldItem)
		c.GazeTargetID = copyPtr(c.GazeTargetID)
		c.DozingSince = copyPtr(c.DozingSince)
		c.Wear = slices.Clone(c.Wear)
	}
	e.Animal = copyPtr(e.Animal)
	if a := e.Animal; a != nil {
		a.Name, a.Trust, a.Carries, a.After = copyPtr(a.Name), copyPtr(a.Trust), copyPtr(a.Carries), copyPtr(a.After)
	}
	e.Inventory = copyPtr(e.Inventory)
	if i := e.Inventory; i != nil {
		i.Items = slices.Clone(i.Items)
	}
	e.Resource = copyPtr(e.Resource)
	e.Growth = copyPtr(e.Growth)
	if g := e.Growth; g != nil {
		g.PlantedTick = copyPtr(g.PlantedTick)
	}
	e.Construction = copyPtr(e.Construction)
	e.PlacedItemType = copyPtr(e.PlacedItemType)
	e.Work = copyWork(e.Work)
	if e.Restoration != nil {
		e.Restoration = new(copyRestoration(*e.Restoration))
	}
	if e.Trade != nil {
		e.Trade = new(copyTrade(*e.Trade))
	}
	e.WaterBodyID = copyPtr(e.WaterBodyID)
	e.Job = copyPtr(e.Job)
	e.Activity = copyPtr(e.Activity)
	if a := e.Activity; a != nil {
		a.TargetEntityID = copyPtr(a.TargetEntityID)
		a.TargetPosition = copyPtr(a.TargetPosition)
		a.Tune, a.How = copyTune(a.Tune), copyPtr(a.How)
	}
	return e
}

func copyWork(w *contracts.Work) *contracts.Work {
	if w = copyPtr(w); w == nil {
		return nil
	}
	w.Title, w.Words, w.Picture, w.Pages = copyPtr(w.Title), copyPtr(w.Words), slices.Clone(w.Picture), slices.Clone(w.Pages)
	w.Shape = slices.Clone(w.Shape)
	for i := range w.Shape {
		w.Shape[i] = slices.Clone(w.Shape[i])
	}
	return w
}

func copyTune(t *contracts.Tune) *contracts.Tune {
	if t = copyPtr(t); t == nil {
		return nil
	}
	t.Title, t.Notes = copyPtr(t.Title), slices.Clone(t.Notes)
	for i := range t.Notes {
		t.Notes[i].Pitch = copyPtr(t.Notes[i].Pitch)
	}
	return t
}

func copyOutcome(o contracts.ActionOutcome) contracts.ActionOutcome {
	o.Phase = copyPtr(o.Phase)
	o.ReasonCode = copyPtr(o.ReasonCode)
	o.Message = copyPtr(o.Message)
	o.StartedTick = copyPtr(o.StartedTick)
	o.EndedTick = copyPtr(o.EndedTick)
	o.EventSeqs = slices.Clone(o.EventSeqs)
	return o
}

func copyCommand(c contracts.ActionCommand) contracts.ActionCommand {
	c.SupersedesCommandID = copyPtr(c.SupersedesCommandID)
	a := &c.Action
	a.MoveToParams = copyPtr(a.MoveToParams)
	if p := a.MoveToParams; p != nil {
		p.TargetEntityID = copyPtr(p.TargetEntityID)
		p.Position = copyPtr(p.Position)
		p.ArriveWithinMeters = copyPtr(p.ArriveWithinMeters)
	}
	a.InspectParams = copyPtr(a.InspectParams)
	a.GatherParams = copyPtr(a.GatherParams)
	if p := a.GatherParams; p != nil {
		p.Source = copyPtr(p.Source)
		p.ToolItemType = copyPtr(p.ToolItemType)
		p.TargetEntityID = copyPtr(p.TargetEntityID)
		p.SceneryID = copyPtr(p.SceneryID)
		p.ItemType = copyPtr(p.ItemType)
		p.MaxQuantity = copyPtr(p.MaxQuantity)
	}
	a.EatParams = copyPtr(a.EatParams)
	if p := a.EatParams; p != nil {
		p.ItemType = copyPtr(p.ItemType)
		p.TargetEntityID = copyPtr(p.TargetEntityID)
		p.SceneryID = copyPtr(p.SceneryID)
	}
	a.DrinkParams = copyPtr(a.DrinkParams)
	if p := a.DrinkParams; p != nil {
		p.Source = copyPtr(p.Source)
		p.ItemType = copyPtr(p.ItemType)
		p.TargetEntityID = copyPtr(p.TargetEntityID)
	}
	a.RestParams = copyPtr(a.RestParams)
	if p := a.RestParams; p != nil {
		p.TargetEntityID = copyPtr(p.TargetEntityID)
	}
	a.SleepParams = copyPtr(a.SleepParams)
	if p := a.SleepParams; p != nil {
		p.TargetEntityID = copyPtr(p.TargetEntityID)
		p.MaxDurationMillis = copyPtr(p.MaxDurationMillis)
	}
	a.PlantParams = copyPtr(a.PlantParams)
	a.WaterParams = copyPtr(a.WaterParams)
	if p := a.WaterParams; p != nil {
		p.Cell = copyPtr(p.Cell)
		p.TargetEntityID = copyPtr(p.TargetEntityID)
	}
	a.CraftParams = copyPtr(a.CraftParams)
	if p := a.CraftParams; p != nil {
		p.CollectLoadID = copyPtr(p.CollectLoadID)
		p.ToolItemType = copyPtr(p.ToolItemType)
		p.StationEntityID = copyPtr(p.StationEntityID)
	}
	a.PlaceParams = copyPtr(a.PlaceParams)
	a.WaitParams = copyPtr(a.WaitParams)
	a.DigParams = copyPtr(a.DigParams)
	if p := a.DigParams; p != nil {
		p.ToolItemType = copyPtr(p.ToolItemType)
	}
	a.BuildBlockParams = copyPtr(a.BuildBlockParams)
	a.ClearParams = copyPtr(a.ClearParams)
	if p := a.ClearParams; p != nil {
		p.ToolItemType = copyPtr(p.ToolItemType)
	}
	a.PickUpParams = copyPtr(a.PickUpParams)
	if a.InscribeParams = copyPtr(a.InscribeParams); a.InscribeParams != nil {
		a.InscribeParams.Work = *copyWork(&a.InscribeParams.Work)
	}
	if a.PlayParams = copyPtr(a.PlayParams); a.PlayParams != nil {
		a.PlayParams.Tune = *copyTune(&a.PlayParams.Tune)
	}
	a.PostLetterParams = copyPtr(a.PostLetterParams)
	a.FishParams = copyPtr(a.FishParams)
	a.BreakIceParams = copyPtr(a.BreakIceParams)
	a.PutInParams, a.TakeOutParams = copyPtr(a.PutInParams), copyPtr(a.TakeOutParams)
	if a.HandleAnimalParams = copyPtr(a.HandleAnimalParams); a.HandleAnimalParams != nil {
		a.HandleAnimalParams.ItemType, a.HandleAnimalParams.Name = copyPtr(a.HandleAnimalParams.ItemType), copyPtr(a.HandleAnimalParams.Name)
	}
	return c
}

// Clone isolates mutable tick state before a fallible event-log commit. The
// stand and exposure indices, static occupancy and scenery are shared: writers replace
// them (copy-on-write) and never write into them. The liquid state shares its
// index the same way and copies its saved fields. The command book is
// copy-on-write too, so a clone does not copy its kept commands.
// A weather sample shares its regional array and RNGs
// until RainSystem replaces its remainders or WeatherSystem replaces the
// sample and clones its streams.
func (s *State) Clone() *State {
	out := *s
	out.volume = s.volume.Clone()
	out.liquids = s.liquids.clone()
	out.fields = s.fields.clone()
	out.plants = s.plants.clone()
	out.Rand = s.Rand.clone()
	out.order = slices.Clone(s.order)
	out.entities = make(map[contracts.EntityID]*contracts.Entity, len(s.order))
	for _, id := range s.order {
		e := copyEntity(*s.entities[id])
		out.entities[id] = &e
	}
	out.Commands = s.Commands.clone()
	out.schedule = slices.Clone(s.schedule)
	out.resources = slices.Clone(s.resources)
	out.animals = slices.Clone(s.animals) // each stream is copied before a draw
	for i := range out.animals {
		out.animals[i].Tame = out.animals[i].Tame.clone()
	}
	out.minds = slices.Clone(s.minds)
	out.letters.Letters = slices.Clone(s.letters.Letters)
	out.finds = s.finds.clone()
	out.dueJobs = slices.Clone(s.dueJobs)
	out.actions = slices.Clone(s.actions)
	out.uncovered = slices.Clone(s.uncovered)
	for i, a := range s.actions {
		out.actions[i].DigMaterial = copyPtr(a.DigMaterial)
		out.actions[i].Harvest = copyPtr(a.Harvest)
		out.actions[i].Drink = copyPtr(a.Drink)
		if a.Move != nil {
			m := *a.Move
			m.Waypoints = slices.Clone(m.Waypoints)
			out.actions[i].Move = &m
		}
	}
	return &out
}
