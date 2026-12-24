package world

import (
	"math"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

func theBoat(s *State) *c.Entity {
	for _, id := range s.order {
		if e := s.entities[id]; e.Trade != nil {
			return e
		}
	}
	return nil
}

// minutes lets the finds go on for so long, and tells what came of it.
func minutes(t *testing.T, s *State, n int, until func() bool) (events []c.WorldEventPayload) {
	t.Helper()
	for range n {
		minute := c.Tick(FindSystem{}.Cadence(s))
		s.Tick = (s.Tick/minute + 1) * minute
		out := &StepOutput{}
		FindSystem{}.Step(s, out)
		if out.Err != nil {
			t.Fatal(out.Err)
		}
		for _, e := range out.Events {
			events = append(events, e.Payload)
		}
		if until() {
			return events
		}
	}
	return events
}

// A boat lands by the sea where nobody sees it, wants something, gives what it
// promised, leaves when nobody is near, and does not ask for that again.
func TestABoatTrades(t *testing.T) {
	s := islandState(t)
	who := s.entities[pickUpActor]
	who.Inventory.Items = nil
	rules := s.bundle.manifest.Finds.Trade
	said := minutes(t, s, 3000, func() bool { return theBoat(s) != nil })
	boat := theBoat(s)
	if boat == nil || !slices.ContainsFunc(said, func(p c.WorldEventPayload) bool {
		return p.EntityCreatedEvent != nil && p.EntityCreatedEvent.EntityID == boat.ID
	}) {
		t.Fatal("no boat has landed")
	}
	if s.creatureWithin(boat.Transform.Position, findsUnseen) || s.CelestialAt(s.Tick).SunElevationMilliDegrees < boatSun || s.Tick < s.ticksFor(rules.FirstMillis) {
		t.Fatalf("it landed before its eyes, by night or too early: %+v", boat)
	}
	if !s.hiddenPlacement(who, &boat.ID) {
		t.Error("a guessed ID reveals a boat beyond sight")
	}
	requireRestores(t, s, "a boat on the beach")
	order := rules.Orders[s.finds.Boat.Order-1]
	placeBeside(t, s, boat, 2.6)
	n := 0
	give := func(item c.Slug, q int64) c.ActionOutcome {
		n++
		o, _ := act(t, s, "cmd_trade"+strings.Repeat("0", 5-len(itoa(n)))+itoa(n), putIn(boat.ID, item, q))
		return o
	}
	giveItem(t, s, pickUpActor, "block.gravel", 1)
	if o := give("block.gravel", 1); o.ReasonCode == nil || *o.ReasonCode != c.ActionReasonCodeNotWanted {
		t.Errorf("gravel: %+v", o)
	}
	who.Inventory.Items = nil
	for i, w := range order.Wants {
		giveItem(t, s, pickUpActor, w.ItemType, w.Quantity+1)
		if o := give(w.ItemType, 1); o.Status != c.ActionStatusCompleted {
			t.Fatalf("one %s: %+v", w.ItemType, o)
		}
		requireRestores(t, s, "a boat that has got something")
		if w.Quantity > 1 {
			if o := give(w.ItemType, 64); o.Status != c.ActionStatusCompleted {
				t.Fatalf("the rest of the %s: %+v", w.ItemType, o)
			}
		}
		if got := itemCount(who.Inventory, w.ItemType); got != 1 {
			t.Errorf("it took more or less than %d %s: %d are left", w.Quantity, w.ItemType, got)
		}
		if done := len(boat.Trade.Wants) == 0; done != (i == len(order.Wants)-1) {
			t.Fatalf("after %s it wants %+v", w.ItemType, boat.Trade.Wants)
		}
	}
	for _, g := range order.Gives {
		if itemCount(who.Inventory, g.ItemType) != g.Quantity {
			t.Errorf("it gave %d %s, and promised %d", itemCount(who.Inventory, g.ItemType), g.ItemType, g.Quantity)
		}
	}
	// It does not leave before its eyes.
	if minutes(t, s, 120, func() bool { return theBoat(s) == nil }); theBoat(s) == nil {
		t.Fatal("it sailed away before its eyes")
	}
	s.entities[pickUpActor].Transform.Position = c.Vec3{X: 0, Y: 60, Z: -110}
	at := s.finds.Boat.Order - 1
	said = minutes(t, s, 5, func() bool { return theBoat(s) == nil })
	if theBoat(s) != nil || !slices.ContainsFunc(said, func(p c.WorldEventPayload) bool {
		return p.EntityRemovedEvent != nil && p.EntityRemovedEvent.Reason == c.EntityRemovalReasonSailedAway
	}) {
		t.Fatal("it has got everything, and stays")
	}
	if once := order.Once != nil && *order.Once; once != slices.Contains(s.finds.Boat.Done, at) {
		t.Errorf("an order that comes only once: %v, done %v", once, s.finds.Boat.Done)
	}
	requireRestores(t, s, "the boat is at sea")
	if minutes(t, s, 6000, func() bool { return theBoat(s) != nil }); theBoat(s) == nil {
		t.Fatal("it never came back")
	}
}

// What it has got it remembers, and comes back for the rest. When it gets
// nothing at all it asks for something else in the end.
func TestABoatRemembers(t *testing.T) {
	s := islandState(t)
	who := s.entities[pickUpActor]
	away := c.Vec3{X: 0, Y: 60, Z: -110}
	who.Transform.Position = away
	minutes(t, s, 3000, func() bool { return theBoat(s) != nil })
	boat := theBoat(s)
	if boat == nil {
		t.Fatal("no boat")
	}
	words, w := boat.Trade.Words, boat.Trade.Wants[0]
	who.Inventory.Items = nil
	giveItem(t, s, pickUpActor, w.ItemType, 1)
	placeBeside(t, s, boat, 2.6)
	if o, _ := act(t, s, "cmd_trade00001", putIn(boat.ID, w.ItemType, 1)); o.Status != c.ActionStatusCompleted {
		t.Fatalf("%+v", o)
	}
	s.entities[pickUpActor].Transform.Position = away
	next := func() *c.Entity {
		minutes(t, s, 6000, func() bool { return theBoat(s) == nil })
		minutes(t, s, 6000, func() bool { return theBoat(s) != nil })
		if theBoat(s) == nil {
			t.Fatal("it never came back")
		}
		return theBoat(s)
	}
	boat = next()
	if boat.Trade.Words != words || itemsOf(boat.Trade.Wants, w.ItemType) != w.Quantity-1 {
		t.Fatalf("it came back with %q and wants %+v", boat.Trade.Words, boat.Trade.Wants)
	}
	asked := map[string]bool{words: true}
	for visit := 1; visit <= 12; visit++ {
		w := next().Trade.Words
		if visit == boatVisits && w == words {
			t.Error("it asked for the same again after three empty visits")
		}
		asked[w] = true
	}
	if len(asked) < 3 {
		t.Errorf("in twelve visits it asked for %d things", len(asked))
	}
	if k := s.finds.Boat.Kept; s.finds.Boat.Order > 0 && rulesWords(s, s.finds.Boat.Order) != words && (len(k) != 1 || rulesWords(s, k[0].Order) != words || itemsOf(k[0].Wants, w.ItemType) != w.Quantity-1) {
		t.Errorf("it has forgotten what it had got: %+v", k)
	}
	requireRestores(t, s, "a boat with an old order")
}

func rulesWords(s *State, order int) string {
	return s.bundle.manifest.Finds.Trade.Orders[order-1].Words
}

func TestAnImpossibleBoat(t *testing.T) {
	s := islandState(t)
	s.entities[pickUpActor].Transform.Position = c.Vec3{X: 0, Y: 60, Z: -110}
	minutes(t, s, 3000, func() bool { return theBoat(s) != nil })
	good := copyEntity(*theBoat(s))
	s.Remove(good.ID)
	for name, change := range map[string]func(*c.Entity){
		"no trade":     func(e *c.Entity) { e.Trade = nil },
		"other words":  func(e *c.Entity) { e.Trade.Words = "Give me everything." },
		"another gift": func(e *c.Entity) { e.Trade.Gives[0].Quantity++ },
		"more wants":   func(e *c.Entity) { e.Trade.Wants[0].Quantity++ },
		"no wants":     func(e *c.Entity) { e.Trade.Wants = nil },
	} {
		e := copyEntity(good)
		change(&e)
		if s.Insert(e) == nil {
			t.Errorf("%s: it lies on the beach", name)
			s.Remove(e.ID)
		}
	}
	if err := s.Insert(good); err != nil {
		t.Error(err)
	}
	for name, change := range map[string]func(*c.TradeRules){
		"same board twice":       func(r *c.TradeRules) { r.Orders[1].Words = r.Orders[0].Words },
		"reuses a ruin":          func(r *c.TradeRules) { r.AssetID = s.bundle.manifest.Restorations[0].Stages[0].AssetID },
		"reward never fits":      func(r *c.TradeRules) { r.Orders[0].Gives = []c.ItemStack{stack("block.log", 10000)} },
		"it gives what it wants": func(r *c.TradeRules) { r.Orders[0].Gives = r.Orders[0].Wants },
		"an unknown thing":       func(r *c.TradeRules) { r.Orders[0].Wants = []c.ItemStack{stack("block.cheese", 1)} },
		"an unknown ground":      func(r *c.TradeRules) { r.Where = []c.BlockMaterialSlug{"cheese"} },
		"no order that comes again": func(r *c.TradeRules) {
			for i := range r.Orders {
				r.Orders[i].Once = new(true)
			}
		},
	} {
		b := *s.bundle
		finds, trade := *b.manifest.Finds, *b.manifest.Finds.Trade
		trade.Orders = slices.Clone(trade.Orders)
		finds.Trade = &trade
		change(&trade)
		if err := b.compileTrade(&finds); err == nil || !strings.Contains(err.Error(), "boat") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The stern is the -X end of the unrotated model. A boat must be able
// to slide straight back into the sea, whatever the turn or the shore.
func TestABoatFacesInland(t *testing.T) {
	s := islandState(t)
	s.entities[pickUpActor].Transform.Position = c.Vec3{X: 0, Y: 60, Z: -110}
	for range 12 {
		minutes(t, s, 6000, func() bool { return theBoat(s) != nil })
		e := theBoat(s)
		if e == nil {
			t.Fatal("no boat")
		}
		// Work from the published transform, independently of the placement code.
		spec := s.volume.Spec()
		p, yaw := e.Transform.Position, e.Transform.Yaw
		sea := false
		for d := 3.5; d <= 8.5; d++ {
			x := int((p.X-spec.Origin.X)/spec.BlockMeters - d*math.Cos(yaw))
			z := int((p.Z-spec.Origin.Z)/spec.BlockMeters + d*math.Sin(yaw))
			if _, b := s.liquids.index.top(x, z); b != 0 && s.liquids.index.kindOf(b) == c.WaterBodyKindSea {
				sea = true
				break
			}
		}
		if !sea {
			t.Fatalf("no sea behind the stern at %+v", e.Transform)
		}
		minutes(t, s, 3000, func() bool { return theBoat(s) == nil })
	}
}

func TestABoatRefusesImpossibleSaves(t *testing.T) {
	s := islandState(t)
	minutes(t, s, 3000, func() bool { return theBoat(s) != nil })
	if theBoat(s) == nil {
		t.Fatal("no boat")
	}
	for _, tc := range []struct {
		name   string
		change func(*boatState)
	}{
		{"wrong entity", func(b *boatState) { b.ID = pickUpActor }},
		{"missing boat", func(b *boatState) { b.ID = "" }},
		{"other board", func(b *boatState) { b.Wants = []c.ItemStack{} }},
		{"order both current and kept", func(b *boatState) { b.Kept = []keptOrder{{b.Order, b.Wants}} }},
		{"order already paid", func(b *boatState) { b.Done = []int{b.Order - 1} }},
		{"no order left to draw", func(b *boatState) {
			for i := range s.bundle.manifest.Finds.Trade.Orders {
				b.Done = append(b.Done, i)
			}
		}},
		{"bad delivery count", func(b *boatState) { b.Had = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := s.finds.clone()
			tc.change(f.Boat)
			if err := s.Clone().restoreFinds(savedFinds{Finds: []*findState{f}}); err == nil {
				t.Fatal("accepted damaged boat")
			}
		})
	}
}

// A full pack must not lose the final payment. Making room and retrying
// settles the order once, including after a restart between deliveries.
func TestABoatWaitsForRoom(t *testing.T) {
	s := islandState(t)
	minutes(t, s, 3000, func() bool { return theBoat(s) != nil })
	boat := theBoat(s)
	if boat == nil {
		t.Fatal("no boat")
	}
	placeBeside(t, s, boat, 2.6)
	who := s.entities[pickUpActor]
	who.Inventory.Items = nil
	for i, w := range slices.Clone(boat.Trade.Wants) {
		giveItem(t, s, who.ID, w.ItemType, w.Quantity+1)
		n := w.Quantity
		if len(boat.Trade.Wants) == 1 {
			n--
		}
		if n > 0 {
			o, _ := act(t, s, "cmd_part0000"+itoa(i), putIn(boat.ID, w.ItemType, n))
			requireOutcome(t, o, c.ActionStatusCompleted, "")
		}
	}
	w := boat.Trade.Wants[0]
	if len(boat.Trade.Wants) != 1 || w.Quantity != 1 {
		t.Fatal("expected one final delivery")
	}
	free := who.Inventory.Capacity - int64(len(who.Inventory.Items))
	giveItem(t, s, who.ID, "block.gravel", free*s.bundle.manifest.Inventory.MaxStack)
	before := slices.Clone(who.Inventory.Items)
	o, _ := act(t, s, "cmd_full00001", putIn(boat.ID, w.ItemType, 1))
	if o.ReasonCode == nil || *o.ReasonCode != c.ActionReasonCodeInventoryFull ||
		!slices.Equal(who.Inventory.Items, before) || !slices.Equal(boat.Trade.Wants, []c.ItemStack{w}) {
		t.Fatalf("failed payment changed the pack or board: %+v", o)
	}
	r := requireRestores(t, s, "one more thing to bring")
	for _, state := range []*State{s, r} {
		actor := state.entities[pickUpActor]
		if _, ok := state.transferItems(actor, []c.ItemStack{stack("block.gravel", state.bundle.manifest.Inventory.MaxStack)}, nil); !ok {
			t.Fatal("cannot make room")
		}
		o, _ := act(t, state, "cmd_retry0001", putIn(boat.ID, w.ItemType, 1))
		requireOutcome(t, o, c.ActionStatusCompleted, "")
		o, _ = act(t, state, "cmd_again0001", putIn(boat.ID, w.ItemType, 1))
		if o.ReasonCode == nil || *o.ReasonCode != c.ActionReasonCodeNotWanted {
			t.Fatalf("paid twice: %+v", o)
		}
		for _, g := range boat.Trade.Gives {
			if itemCount(actor.Inventory, g.ItemType) != g.Quantity {
				t.Fatalf("wrong reward for %s", g.ItemType)
			}
		}
		actor.Transform.Position = c.Vec3{X: 0, Y: 60, Z: -110}
		minutes(t, state, 6000, func() bool { return theBoat(state) == nil })
		minutes(t, state, 6000, func() bool { return theBoat(state) != nil })
	}
	if theBoat(s) == nil || hash(t, s) != hash(t, r) {
		t.Error("replaying the final payment changed the next visit")
	}
}
