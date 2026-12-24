package runtime

import (
	"fmt"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// What a mind is told of the world (ADR 0028, C6). The world's own view of a
// creature marks what can be eaten or drunk in three ways: eat and drink are
// offered only with something fit at hand, things carry an eat or drink
// affordance, and a berry is called food.berry. A mind has to find that out,
// so its view leaves all three out. It may always try. Its commands name
// things as it was told them, and are translated back.

const (
	foodPrefix  = "food."
	plainPrefix = "material."
)

// senses translates between a world's names and a mind's.
type senses struct {
	plain map[contracts.Slug]contracts.Slug // of every food.* item
	real  map[contracts.Slug]contracts.Slug // the other way
}

func newSenses(m contracts.WorldManifest) (senses, error) {
	s := senses{plain: map[contracts.Slug]contracts.Slug{}, real: map[contracts.Slug]contracts.Slug{}}
	for _, item := range m.Workshop.Items {
		if name, ok := strings.CutPrefix(string(item.ItemType), foodPrefix); ok {
			plain := contracts.Slug(plainPrefix + name)
			s.plain[item.ItemType], s.real[plain] = plain, item.ItemType
		}
	}
	for _, item := range m.Workshop.Items {
		if _, taken := s.real[item.ItemType]; taken {
			return s, fmt.Errorf("runtime: a mind could not tell %s from %s", item.ItemType, s.real[item.ItemType])
		}
	}
	return s, nil
}

func (s senses) name(item contracts.Slug) contracts.Slug {
	if plain, ok := s.plain[item]; ok {
		return plain
	}
	return item
}

func isMeal(k contracts.ActionKind) bool {
	return k == contracts.ActionKindEat || k == contracts.ActionKindDrink
}

func (s senses) stacks(in []contracts.ItemStack) []contracts.ItemStack {
	out := slices.Clone(in)
	for i := range out {
		out[i].ItemType = s.name(out[i].ItemType)
	}
	return out
}

func (s senses) products(in []contracts.PlantProduct) []contracts.PlantProduct {
	out := slices.Clone(in)
	for i := range out {
		out[i].ItemType = s.name(out[i].ItemType)
	}
	return out
}

func (s senses) items(in []contracts.Slug) []contracts.Slug {
	out := slices.Clone(in)
	for i := range out {
		out[i] = s.name(out[i])
	}
	slices.Sort(out)
	return out
}

func (s senses) trade(t contracts.Trade) contracts.Trade {
	t.Wants, t.Gives = s.stacks(t.Wants), s.stacks(t.Gives)
	return t
}

func (s senses) entity(e contracts.ObservedEntity) contracts.ObservedEntity {
	e.Affordances = slices.DeleteFunc(slices.Clone(e.Affordances), isMeal)
	e.Products = s.products(e.Products)
	if e.Holds != nil {
		e.Holds = s.stacks(e.Holds)
	}
	if e.Trade != nil {
		e.Trade = new(s.trade(*e.Trade))
	}
	e.Label = string(s.name(contracts.Slug(e.Label))) // an egg lies there as what it is
	if r := e.Resource; r != nil {
		seen := *r
		seen.ResourceType = s.name(r.ResourceType)
		e.Resource = &seen
	}
	if a := e.Animal; a != nil && (a.Carries != nil || a.After != nil) {
		seen := *a
		if a.Carries != nil {
			seen.Carries = new(s.name(*a.Carries))
		}
		if a.After != nil {
			after := *a.After
			after.ItemType = s.name(after.ItemType)
			seen.After = &after
		}
		e.Animal = &seen
	}
	return e
}

// see is the world's observation as a mind gets it. It shares no list it
// changes with o.
func (s senses) see(o contracts.Observation) contracts.Observation {
	if held := o.Self.Body.HeldItem; held != nil {
		o.Self.Body.HeldItem = new(s.name(*held))
	}
	if pack := o.Self.Inventory; pack != nil {
		seen := *pack
		seen.Items = s.stacks(pack.Items)
		o.Self.Inventory = &seen
	}
	o.VisibleEntities = slices.Clone(o.VisibleEntities)
	for i, e := range o.VisibleEntities {
		o.VisibleEntities[i] = s.entity(e)
	}
	o.Scenery = slices.Clone(o.Scenery)
	for i := range o.Scenery {
		o.Scenery[i].Products = s.products(o.Scenery[i].Products)
	}
	o.Blocks.Placeable = s.items(o.Blocks.Placeable)
	if w := o.Workshop; w != nil {
		seen := *w
		seen.Recipes = slices.Clone(w.Recipes)
		for i, r := range seen.Recipes {
			seen.Recipes[i].Inputs, seen.Recipes[i].Outputs = s.stacks(r.Inputs), s.stacks(r.Outputs)
		}
		seen.Tools, seen.Objects = s.items(w.Tools), s.items(w.Objects)
		o.Workshop = &seen
	}
	// Eating and drinking are always worth a try, in the contract's order.
	offers := make([]contracts.AvailableAction, 0, len(o.AvailableActions)+2)
	for _, kind := range contracts.ActionKindValues {
		if isMeal(kind) {
			offers = append(offers, contracts.AvailableAction{Kind: kind, TargetEntityIDs: []contracts.EntityID{}})
			continue
		}
		for _, a := range o.AvailableActions {
			if a.Kind == kind {
				offers = append(offers, a)
			}
		}
	}
	o.AvailableActions = offers
	return o
}

// hear is an event as a mind gets it.
func (s senses) hear(e contracts.WorldEvent) contracts.WorldEvent {
	if p := e.Payload.InventoryChangedEvent; p != nil {
		told := *p
		told.ItemType = s.name(p.ItemType)
		e.Payload.InventoryChangedEvent = &told
	}
	if p := e.Payload.InspectedEvent; p != nil {
		told := *p
		told.Entity = s.entity(p.Entity)
		e.Payload.InspectedEvent = &told
	}
	if p := e.Payload.AnimalDeedEvent; p != nil && p.ItemType != nil {
		told := *p
		told.ItemType = new(s.name(*p.ItemType))
		e.Payload.AnimalDeedEvent = &told
	}
	if p := e.Payload.TradedEvent; p != nil {
		told := *p
		told.Trade = s.trade(p.Trade)
		e.Payload.TradedEvent = &told
	}
	if p := e.Payload.FoodSpoiledEvent; p != nil {
		told := *p
		told.Spoiled = s.stacks(p.Spoiled)
		e.Payload.FoodSpoiledEvent = &told
	}
	if p := e.Payload.FishedEvent; p != nil && p.ItemType != nil {
		told := *p
		told.ItemType = new(s.name(*p.ItemType))
		e.Payload.FishedEvent = &told
	}
	return e
}

// mean is a mind's command in the world's names. A name the mind was not
// told, such as food.berry itself, is left as it is and marked unknown.
func (s senses) mean(cmd contracts.ActionCommand) (contracts.ActionCommand, bool) {
	known := true
	item := func(at **contracts.Slug) {
		if *at == nil {
			return
		}
		if _, hidden := s.plain[**at]; hidden {
			known = false
		} else if real, ok := s.real[**at]; ok {
			*at = &real
		}
	}
	one := func(name contracts.Slug) contracts.Slug {
		at := &name
		item(&at)
		return *at
	}
	a := &cmd.Action
	switch {
	case a.EatParams != nil:
		p := *a.EatParams
		item(&p.ItemType)
		a.EatParams = &p
	case a.DrinkParams != nil:
		p := *a.DrinkParams
		item(&p.ItemType)
		a.DrinkParams = &p
	case a.GatherParams != nil:
		p := *a.GatherParams
		item(&p.ItemType)
		a.GatherParams = &p
	case a.HandleAnimalParams != nil:
		p := *a.HandleAnimalParams
		item(&p.ItemType)
		a.HandleAnimalParams = &p
	case a.PlaceParams != nil:
		p := *a.PlaceParams
		p.ItemType = one(p.ItemType)
		a.PlaceParams = &p
	case a.PutInParams != nil:
		p := *a.PutInParams
		p.ItemType = one(p.ItemType)
		a.PutInParams = &p
	case a.TakeOutParams != nil:
		p := *a.TakeOutParams
		p.ItemType = one(p.ItemType)
		a.TakeOutParams = &p
	}
	return cmd, known
}

// See is what a creature's mind sees: Observe without the world's hints.
func (r *Runtime) See(creature contracts.EntityID) (contracts.Observation, error) {
	o, err := r.Observe(creature)
	if err != nil {
		return o, err
	}
	return r.senses.see(o), nil
}

// Hear is an event as the creature's mind is told it, and false when its body
// would not notice the event.
func (r *Runtime) Hear(e contracts.WorldEvent, creature contracts.EntityID) (contracts.WorldEvent, bool) {
	return r.senses.hear(e), noticed(e, creature)
}

// Mean is a mind's command in the world's names, and false when it uses a
// name that no mind was told.
func (r *Runtime) Mean(cmd contracts.ActionCommand) (contracts.ActionCommand, bool) {
	return r.senses.mean(cmd)
}
