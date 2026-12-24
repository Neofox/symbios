package world

import (
	"errors"
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// A boat that trades (ADR 0037). Now and then a small boat lies on the beach.
// It wants a few things and gives something for them, and nobody is ever seen
// in it. It comes and goes while no creature is near. What it has got it
// remembers, and it comes back for the rest: nothing that was brought is lost.

const (
	boatTries  = 4000 // places it looks at in one minute
	boatVisits = 3    // so often it asks in vain for the same
	boatLeaves = 20 * 60_000
	boatSun    = 2_000 // it lands by daylight only, in thousandths of a degree
)

// boatState is what the finds keep of the boat.
type boatState struct {
	// ID is the boat while it lies on the beach.
	ID c.EntityID `json:"id,omitzero"`
	// Next is when it comes, or when it leaves.
	Next c.Tick `json:"next"`
	// Order is what it asks for, by its place in the rules, and from one, so that
	// none is told from the first. Wants is what is missing, and Visits how often
	// it has asked for it in vain.
	Order  int           `json:"order,omitzero"`
	Wants  []c.ItemStack `json:"wants,omitzero"`
	Visits int           `json:"visits,omitzero"`
	// Had is how much was missing when it came the last time.
	Had int64 `json:"had,omitzero"`
	// Done are the orders that come only once and are over, ascending.
	Done []int `json:"done,omitzero"`
	// Kept is what is still missing of orders of which it has got a part, before
	// it asked for something else. It goes on with them when they come again.
	Kept []keptOrder `json:"kept,omitzero"`
}

type keptOrder struct {
	Order int           `json:"order"`
	Wants []c.ItemStack `json:"wants"`
}

func (b *boatState) clone() *boatState {
	if b == nil {
		return nil
	}
	n := *b
	n.Wants, n.Done, n.Kept = slices.Clone(b.Wants), slices.Clone(b.Done), slices.Clone(b.Kept)
	return &n
}

func (b *Bundle) compileTrade(rules *c.FindRules) error {
	t := rules.Trade
	if t == nil {
		return nil
	}
	asset, ok := b.assets[t.AssetID]
	_, ruin := b.restorations[t.AssetID]
	if !ok || !asset.blocks || ruin || slices.ContainsFunc(b.manifest.Workshop.Objects, func(o c.ObjectRule) bool { return o.AssetID == t.AssetID }) {
		return fmt.Errorf("world: the boat needs a model of its own that stands in the way")
	}
	for _, ground := range t.Where {
		if !slices.ContainsFunc(b.manifest.Blocks.Materials, func(m c.BlockMaterial) bool { return m.Slug == ground }) {
			return fmt.Errorf("world: the boat lands on the unknown ground %s", ground)
		}
	}
	lasting := false
	for i, o := range t.Orders {
		if slices.ContainsFunc(t.Orders[:i], func(prev c.TradeOrder) bool { return prev.Words == o.Words }) {
			return errors.New("world: each order of the boat needs distinct words")
		}
		for _, side := range [][]c.ItemStack{o.Wants, o.Gives} {
			if len(side) == 0 || !withinUnitLimit(side) {
				return fmt.Errorf("world: an order of the boat wants or gives nothing")
			}
			for k, w := range side {
				if _, ok := b.itemRule(w.ItemType); !ok || w.ItemType == waterItem || w.Quantity < 1 || k > 0 && side[k-1].ItemType >= w.ItemType {
					return fmt.Errorf("world: the boat trades %s, which is unknown or out of order", w.ItemType)
				}
			}
		}
		if slices.ContainsFunc(o.Wants, func(w c.ItemStack) bool { return itemsOf(o.Gives, w.ItemType) > 0 }) {
			return fmt.Errorf("world: the boat gives what it wants")
		}
		if !b.canCollectBatch(o.Gives) {
			return errors.New("world: the boat promises more than any pack can hold")
		}
		lasting = lasting || o.Once == nil || !*o.Once
	}
	if !lasting {
		return fmt.Errorf("world: the boat needs an order that comes again")
	}
	return nil
}

// checkTrade refuses a boat that could not have come.
func (b *Bundle) checkTrade(e *c.Entity) error {
	var rules *c.TradeRules
	if b.manifest.Finds != nil {
		rules = b.manifest.Finds.Trade
	}
	if boat := rules != nil && e.AssetID == rules.AssetID; boat != (e.Trade != nil) {
		return fmt.Errorf("world: %s disagrees with the rules on whether it trades", e.ID)
	} else if !boat {
		return nil
	}
	i := slices.IndexFunc(rules.Orders, func(o c.TradeOrder) bool { return o.Words == e.Trade.Words })
	if i < 0 || e.Kind != c.EntityKindStructure || e.Construction == nil || !slices.Equal(rules.Orders[i].Gives, e.Trade.Gives) || e.PlacedItemType != nil || e.Inventory != nil {
		return fmt.Errorf("world: %s offers what no order says", e.ID)
	}
	return checkWants(e.Trade.Wants, rules.Orders[i].Wants)
}

func checkWants(wants, all []c.ItemStack) error {
	if wants == nil {
		return errors.New("world: a boat without wants")
	}
	for k, w := range wants {
		if w.Quantity < 1 || itemsOf(all, w.ItemType) < w.Quantity || k > 0 && wants[k-1].ItemType >= w.ItemType {
			return errors.New("world: a boat wants what its order does not say")
		}
	}
	return nil
}

func unitsOf(stacks []c.ItemStack) int64 {
	n := int64(0)
	for _, s := range stacks {
		n += s.Quantity
	}
	return n
}

func (s *State) checkBoat(b *boatState) error {
	rules := s.bundle.manifest.Finds.Trade
	// Every boat on the beach has exactly one account in the finds.
	for _, id := range s.order {
		if s.entities[id].Trade != nil && (b == nil || b.ID != id) {
			return errors.New("world: unrecorded boat in the checkpoint")
		}
	}
	if b == nil {
		return nil
	}
	if rules == nil || b.Next <= 0 || b.Order < 0 || b.Order > len(rules.Orders) || b.Visits < 0 || b.Visits >= boatVisits {
		return errors.New("world: an impossible boat in the checkpoint")
	}
	for i, n := range b.Done {
		if n < 0 || n >= len(rules.Orders) || i > 0 && b.Done[i-1] >= n || rules.Orders[n].Once == nil || !*rules.Orders[n].Once {
			return errors.New("world: impossible completed orders of the boat in the checkpoint")
		}
	}
	for i, k := range b.Kept {
		if k.Order < 1 || k.Order > len(rules.Orders) || k.Order == b.Order || slices.Contains(b.Done, k.Order-1) ||
			len(k.Wants) == 0 || slices.Equal(k.Wants, rules.Orders[k.Order-1].Wants) ||
			slices.ContainsFunc(b.Kept[:i], func(o keptOrder) bool { return o.Order == k.Order }) {
			return errors.New("world: impossible orders kept by the boat in the checkpoint")
		}
		if err := checkWants(k.Wants, rules.Orders[k.Order-1].Wants); err != nil {
			return err
		}
	}
	if b.Order == 0 {
		if b.ID != "" || b.Wants != nil || b.Had != 0 || b.Visits != 0 {
			return errors.New("world: boat has deliveries but no order")
		}
		return nil
	}
	order := rules.Orders[b.Order-1]
	if err := checkWants(b.Wants, order.Wants); err != nil {
		return err
	}
	if slices.Contains(b.Done, b.Order-1) || b.Had <= 0 || b.Had > unitsOf(order.Wants) || b.Had < unitsOf(b.Wants) {
		return errors.New("world: impossible delivery count for the boat")
	}
	if b.ID == "" {
		if b.Had != unitsOf(b.Wants) {
			return errors.New("world: boat took a delivery at sea")
		}
		return nil
	}
	e := s.entities[b.ID]
	if e == nil || e.Trade == nil || e.Trade.Words != order.Words || !slices.Equal(e.Trade.Wants, b.Wants) {
		return errors.New("world: the boat and its board disagree in the checkpoint")
	}
	return nil
}

// Draw from the orders still open. After three fruitless visits, ask for
// something else if there is a choice. A partial payment survives the turn.
func (f *findState) chooseOrder(rules *c.TradeRules, skip int) {
	b := f.Boat
	var open []int
	for i := range rules.Orders {
		if i+1 != skip && !slices.Contains(b.Done, i) {
			open = append(open, i+1)
		}
	}
	b.Order = skip
	if len(open) > 0 {
		b.Order = open[f.RNG.IntN(len(open))]
	}
	b.Visits = 0
	b.Wants = slices.Clone(rules.Orders[b.Order-1].Wants)
	if i := slices.IndexFunc(b.Kept, func(k keptOrder) bool { return k.Order == b.Order }); i >= 0 {
		b.Wants = slices.Clone(b.Kept[i].Wants)
		b.Kept = slices.Delete(b.Kept, i, i+1)
		if len(b.Kept) == 0 {
			b.Kept = nil
		}
	}
	b.Had = unitsOf(b.Wants)
}

// trades lets the boat come and go, once a minute.
func (s *State) trades(rules *c.TradeRules, out *StepOutput) {
	f := s.finds
	if f.Boat == nil {
		f.Boat = &boatState{Next: s.Tick + s.ticksFor(rules.FirstMillis)}
		return
	}
	b := f.Boat
	if b.ID != "" {
		s.boatLeaves(rules, b, out)
		return
	}
	if s.Tick < b.Next || s.CelestialAt(s.Tick).SunElevationMilliDegrees < boatSun {
		return
	}
	if b.Order == 0 {
		f.chooseOrder(rules, 0)
	}
	s.boatLands(rules, b, out)
}

// boatLeaves takes the boat away when its time is over, or a while after it has
// got what it wanted, once nobody is near.
func (s *State) boatLeaves(rules *c.TradeRules, b *boatState, out *StepOutput) {
	e := s.entities[b.ID]
	if e != nil && (s.Tick < b.Next || s.creatureWithin(e.Transform.Position, findsUnseen) || !s.Remove(b.ID)) {
		return
	}
	if e != nil {
		out.Emit(EventDraft{SubjectIDs: []c.EntityID{b.ID}, Payload: c.WorldEventPayload{EntityRemovedEvent: &c.EntityRemovedEvent{EntityID: b.ID, Reason: c.EntityRemovalReasonSailedAway}}})
	}
	order := rules.Orders[b.Order-1]
	switch {
	case len(b.Wants) == 0:
		if order.Once != nil && *order.Once {
			i, _ := slices.BinarySearch(b.Done, b.Order-1)
			b.Done = slices.Insert(b.Done, i, b.Order-1)
		}
		b.Order, b.Wants, b.Visits, b.Had = 0, nil, 0, 0
	case unitsOf(b.Wants) < b.Had:
		b.Visits, b.Had = 0, unitsOf(b.Wants) // it got something this time
	default:
		if b.Visits++; b.Visits >= boatVisits { // it has understood
			if !slices.Equal(b.Wants, order.Wants) {
				b.Kept = append(slices.Clone(b.Kept), keptOrder{b.Order, b.Wants})
			}
			s.finds.chooseOrder(rules, b.Order)
		}
	}
	every := rules.EveryMillis
	if s.lit() {
		every = rules.LitMillis
	}
	n := int(s.ticksFor(every))
	b.ID, b.Next = "", s.Tick+c.Tick(n*3/4+s.finds.RNG.IntN(n/2+1)) // on average every
}

// boatLands looks for level ground by the sea where nobody sees it come. Its
// stern is to the water.
func (s *State) boatLands(rules *c.TradeRules, b *boatState, out *StepOutput) {
	rng := s.finds.RNG
	sx, _, sz := s.volume.Size()
	materials := s.volume.Materials()
	size := s.bundle.assets[rules.AssetID].size
	order := rules.Orders[b.Order-1]
	for range boatTries {
		x, z, turn := rng.IntN(sx), rng.IntN(sz), rng.IntN(4)
		_, col := s.fieldColumn(x, z)
		if len(col) == 0 {
			continue
		}
		bed := col[len(col)-1].bed
		if !slices.Contains(rules.Where, materials[s.volume.At(bed.X, bed.Y, bed.Z)]) {
			continue
		}
		con := &c.Construction{Anchor: posOf(Cell{bed.X, bed.Y + 1, bed.Z}), Footprint: size, Rotation: c.QuarterTurns(turn), State: c.ConstructionStateComplete, Progress: 1}
		e := c.Entity{Kind: c.EntityKindStructure, AssetID: rules.AssetID, Label: new(rules.Label), Transform: s.bundle.constructionTransform(con), Construction: con,
			Affordances: []c.ActionKind{c.ActionKindInspect, c.ActionKindPutIn}, Trade: &c.Trade{Words: order.Words, Wants: slices.Clone(b.Wants), Gives: slices.Clone(order.Gives)}}
		box, err := s.bundle.entityBox(e)
		allowed := s.bundle.placementBounds()
		if err != nil || !allowed.contains(box.min) || !allowed.contains(box.max) || s.creatureWithin(e.Transform.Position, findsUnseen) || !s.seaBehind(box, turn) || !s.level(box, rules.Where) || s.checkObstacles(box, "", false, false) != "" {
			continue
		}
		e.ID = s.findID()
		if s.Insert(e) != nil {
			continue
		}
		s.finds.Count++
		b.ID, b.Next = e.ID, s.Tick+s.ticksFor(rules.StaysMillis)
		out.Emit(EventDraft{SubjectIDs: []c.EntityID{e.ID}, Payload: c.WorldEventPayload{EntityCreatedEvent: &c.EntityCreatedEvent{EntityID: e.ID, Kind: e.Kind, AssetID: e.AssetID, Transform: e.Transform}}})
		return
	}
}

// The bow points along local +X. Look straight out from the stern,
// at most one hull length, so the boat can sail back the way it came.
func (s *State) seaBehind(box blockBox, turn int) bool {
	dir := [4]Cell{{X: -1}, {Z: 1}, {X: 1}, {Z: -1}}[turn]
	x, z := (box.min.X+box.max.X)/2, (box.min.Z+box.max.Z)/2
	switch turn {
	case 0:
		x = box.min.X
	case 1:
		z = box.max.Z
	case 2:
		x = box.max.X
	case 3:
		z = box.min.Z
	}
	length := max(box.max.X-box.min.X, box.max.Z-box.min.Z) + 1
	for d := 1; d <= length; d++ {
		cx, cz := x+dir.X*d, z+dir.Z*d
		if _, body := s.liquids.index.top(cx, cz); body != 0 {
			return s.liquids.index.kindOf(body) == c.WaterBodyKindSea
		}
	}
	return false
}

// level reports whether a box stands free on level ground of these materials.
func (s *State) level(box blockBox, where []c.BlockMaterialSlug) bool {
	materials := s.volume.Materials()
	base := box
	base.max.Y = box.min.Y
	return box.every(func(at Cell) bool { return s.at(at) == air }) && base.min.Y > 0 &&
		base.every(func(at Cell) bool { return slices.Contains(where, materials[s.volume.At(at.X, at.Y-1, at.Z)]) })
}

// planTrade works out what comes of bringing something to the boat. With the
// last thing it gives what it has, and there must be room for that.
func (s *State) planTrade(actor, e *c.Entity, item c.Slug, quantity int64) (left, pack []c.ItemStack, changes []c.InventoryChangedEvent, why c.ActionReasonCode) {
	n := min(quantity, itemsOf(e.Trade.Wants, item))
	if n == 0 {
		return nil, nil, nil, c.ActionReasonCodeNotWanted
	}
	brought := []c.ItemStack{{ItemType: item, Quantity: n}}
	left = slices.DeleteFunc(sumByType(slices.Clone(e.Trade.Wants), -1, brought), func(w c.ItemStack) bool { return w.Quantity == 0 })
	var gives []c.ItemStack
	if len(left) == 0 {
		left, gives = []c.ItemStack{}, slices.Clone(e.Trade.Gives)
	}
	pack, changes, why = s.planTransfer(actor, brought, gives)
	return left, pack, changes, why
}

func (s *State) completeTrade(actor, e *c.Entity, cmd c.ActionCommand, item c.Slug, quantity int64, out *StepOutput) c.ActionReasonCode {
	left, pack, changes, why := s.planTrade(actor, e, item, quantity)
	if why != "" {
		return why
	}
	s.commitInventory(actor, pack)
	t := *e.Trade
	t.Wants = left
	e.Trade = &t
	s.finds = s.finds.clone()
	if b := s.finds.Boat; b != nil && b.ID == e.ID {
		if b.Wants = slices.Clone(left); len(left) == 0 {
			b.Wants, b.Next = []c.ItemStack{}, min(b.Next, s.Tick+s.ticksFor(boatLeaves))
		}
	}
	s.emitInventory(out, cmd, changes)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{e.ID}, CorrelationID: new(c.CorrelationID(cmd.CommandID)),
		Payload: c.WorldEventPayload{TradedEvent: &c.TradedEvent{EntityID: e.ID, CreatureID: actor.ID, Trade: copyTrade(t), Done: len(left) == 0}}})
	return ""
}

func copyTrade(t c.Trade) c.Trade {
	t.Wants, t.Gives = append([]c.ItemStack{}, t.Wants...), append([]c.ItemStack{}, t.Gives...)
	return t
}
