package world

import (
	"fmt"
	"math"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func handle(id c.EntityID, how c.AnimalHandling, item, name string) c.ActionParams {
	p := &c.HandleAnimalParams{TargetEntityID: id, How: how}
	if item != "" {
		p.ItemType = new(c.Slug(item))
	}
	if name != "" {
		p.Name = &name
	}
	return c.ActionParams{HandleAnimalParams: p}
}

// dogState is the island at mid-morning with a dog some metres from the creature.
func dogState(t *testing.T, meters float64) (*State, *animalMind, *c.Entity) {
	t.Helper()
	s := islandState(t)
	s.Tick = 72_000 // two hours after dawn
	who := s.Entity(pickUpActor)
	n, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	h := herd{s: s, creatures: []*c.Entity{who}}
	m := &animalMind{RNG: NewRand(7)}
	for range 400 {
		at, ok := h.spotNear(m, who.Transform.Position, meters)
		if !ok {
			continue
		}
		if d := math.Sqrt(dist2(at, who.Transform.Position)); d < meters*0.8 || d > meters*1.2 {
			continue
		}
		if path, why := planWalk(n, at, walkTarget{Position: who.Transform.Position, MinX: who.Transform.Position.X, MaxX: who.Transform.Position.X, MinZ: who.Transform.Position.Z, MaxZ: who.Transform.Position.Z}, 1); why != "" || len(path) == 0 {
			continue
		}
		strange := c.AnimalTrustStrange
		id, next := s.freeEntityID()
		if err := s.Insert(c.Entity{ID: id, Kind: c.EntityKindAnimal, AssetID: "animal.dog", Label: new("dog"), Transform: c.Transform{Position: at},
			Affordances: []c.ActionKind{c.ActionKindInspect, c.ActionKindHandleAnimal}, Animal: &c.AnimalBody{Species: "animal.dog", Mode: c.AnimalModeWatch, Trust: &strange}}); err != nil {
			t.Fatal(err)
		}
		s.nextEntity = next
		i, _ := s.animalIndex(id)
		return s, &s.animals[i], s.entities[id]
	}
	t.Fatal("no place for the dog")
	return nil, nil, nil
}

// live runs only the animals for a while and returns their deeds.
func liveOn(t *testing.T, s *State, ticks int, each func()) []c.AnimalDeedEvent {
	t.Helper()
	var deeds []c.AnimalDeedEvent
	for range ticks {
		out := &StepOutput{}
		s.Tick++
		AnimalSystem{}.Step(s, out)
		if out.Err != nil {
			t.Fatal(out.Err)
		}
		for _, d := range out.Events {
			if e := d.Payload.AnimalDeedEvent; e != nil {
				deeds = append(deeds, *e)
			}
		}
		if each != nil {
			each()
		}
	}
	return deeds
}

func did(deeds []c.AnimalDeedEvent, what c.AnimalDeed) int {
	n := 0
	for _, d := range deeds {
		if d.Deed == what {
			n++
		}
	}
	return n
}

func apart(a, b *c.Entity) float64 {
	return math.Sqrt(dist2(a.Transform.Position, b.Transform.Position))
}

// A stray comes ashore on a morning, once, and not before the creature's eyes.
func TestADogComesAshore(t *testing.T) {
	s := islandState(t)
	var came []c.Tick
	var id c.EntityID
	day := s.Clock.DayLengthMillis / s.StepMillis
	for minute := range 4 * 720 {
		out := &StepOutput{}
		s.Tick = c.Tick((minute + 1) * 600)
		FindSystem{}.Step(s, out)
		for _, d := range out.Events {
			if e := d.Payload.AnimalDeedEvent; e != nil && e.Deed == c.AnimalDeedCameAshore {
				came, id = append(came, s.Tick), e.AnimalID
			}
		}
	}
	if len(came) != 1 {
		t.Fatalf("it came %d times: %v", len(came), came)
	}
	e := s.Entity(id)
	// The world begins at six in the morning. By ten the morning is over.
	if hour := math.Mod(6+24*float64(int64(came[0])%day)/float64(day), 24); e.Animal.Species != "animal.dog" || came[0] < 36_000 || hour < 5 || hour > 10 || s.creatureWithin(e.Transform.Position, findsUnseen) {
		t.Errorf("it came at %d as %+v at %v", came[0], e.Animal, e.Transform.Position)
	}
	if *e.Animal.Trust != c.AnimalTrustStrange || *e.Label != "dog" {
		t.Errorf("it is %+v", e)
	}
	requireRestores(t, s, "a stray has come")
}

// While it is strange it keeps its distance, comes along all the same, and runs
// from one who walks up to it.
func TestAStrangeDogKeepsItsDistance(t *testing.T) {
	s, m, e := dogState(t, 14)
	who := s.Entity(pickUpActor)
	nearest, farthest := 100.0, 0.0
	liveOn(t, s, 6000, func() { d := apart(who, e); nearest, farthest = min(nearest, d), max(farthest, d) })
	t.Logf("in ten minutes it was from %.1f to %.1f m away, trust %d", nearest, farthest, m.Tame.Trust)
	if nearest < 6 || farthest > 24 {
		t.Errorf("it was from %.1f to %.1f m away", nearest, farthest)
	}
	if m.Tame.Trust < 10 || m.Tame.Trust > 25 {
		t.Errorf("ten calm minutes gave it %d", m.Tame.Trust)
	}
	// Somebody walks up to it.
	before := m.Tame.Trust
	placeBeside(t, s, e, 4)
	who = s.entities[pickUpActor]
	who.Activity = &c.Activity{Kind: c.ActionKindMoveTo}
	who.Transform.Yaw = math.Atan2(e.Transform.Position.X-who.Transform.Position.X, e.Transform.Position.Z-who.Transform.Position.Z)
	liveOn(t, s, 60, nil)
	if apart(s.entities[pickUpActor], e) < 6 || m.Tame.Trust >= before {
		t.Errorf("it stayed at %.1f m, with trust %d after %d", apart(s.entities[pickUpActor], e), m.Tame.Trust, before)
	}
	s.entities[pickUpActor].Activity = nil
	requireRestores(t, s, "a frightened dog")
}

// placeBeside puts the creature some metres from an entity, where it can stand.
func placeBeside(t *testing.T, s *State, e *c.Entity, meters float64) {
	t.Helper()
	h := herd{s: s, creatures: []*c.Entity{s.entities[pickUpActor]}}
	m := &animalMind{RNG: NewRand(11)}
	for range 400 {
		if at, ok := h.spotNear(m, e.Transform.Position, meters); ok && math.Abs(math.Sqrt(dist2(at, e.Transform.Position))-meters) < 0.6 {
			s.entities[pickUpActor].Transform.Position = at
			return
		}
	}
	t.Fatal("no place beside it")
}

// Food, calm, touch and play make a friend of it within a few days, and a friend
// follows, sleeps beside one and brings things.
func TestADogBecomesAFriend(t *testing.T) {
	s, m, e := dogState(t, 12)
	k, err := NewKernel(s, []System{AnimalSystem{}, ActionSystem{}})
	if err != nil {
		t.Fatal(err)
	}
	var deeds []c.AnimalDeedEvent
	n := 0
	run := func(ticks int) {
		for range ticks {
			out, err := k.Step(s)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range out.Events {
				if e := d.Payload.AnimalDeedEvent; e != nil {
					deeds = append(deeds, *e)
				}
			}
		}
	}
	do := func(p c.ActionParams) c.ActionOutcome {
		n++
		cmd := workCommand(s, fmt.Sprintf("cmd_dog%05d", n), p)
		o := s.SubmitAction(cmd, &StepOutput{})
		run(60)
		if r := s.Commands.record(cmd.CommandID); r != nil {
			o = r.Outcome
		}
		return o
	}
	if o := do(handle(m.ID, c.AnimalHandlingStroke, "", "")); o.Status != c.ActionStatusRejected {
		t.Errorf("stroking from afar: %+v", o)
	}
	stage, steps := *e.Animal.Trust, []string{}
	for round := 0; *e.Animal.Trust != c.AnimalTrustFriend && round < 60; round++ {
		giveItem(t, s, pickUpActor, "food.fish", 1)
		cmd := workCommand(s, fmt.Sprintf("cmd_fed%05d", round), handle(m.ID, c.AnimalHandlingFeed, "food.fish", ""))
		o := s.SubmitAction(cmd, &StepOutput{})
		run(10)
		if a := s.entities[pickUpActor].Activity; o.Status == c.ActionStatusRunning && (a == nil || a.How == nil || *a.How != c.AnimalHandlingFeed || *s.entities[pickUpActor].Creature.HeldItem != "food.fish") {
			t.Fatalf("while it throws: %+v", a)
		}
		run(6)
		o = s.Commands.record(cmd.CommandID).Outcome
		if a := e.Animal.After; o.Status == c.ActionStatusCompleted && (a == nil || a.ItemType != "food.fish") {
			t.Errorf("the fish does not lie there: %+v", e.Animal)
		}
		run(1200)
		if *e.Animal.Trust != c.AnimalTrustStrange {
			do(handle(m.ID, c.AnimalHandlingCall, "", ""))
			run(200)
			if apart(s.Entity(pickUpActor), e) < touchWithin {
				do(handle(m.ID, c.AnimalHandlingStroke, "", ""))
			}
			giveItem(t, s, pickUpActor, "material.twig", 1)
			do(handle(m.ID, c.AnimalHandlingThrow, "material.twig", ""))
			run(600)
		}
		run(12_000 - 1200) // twenty minutes from one meal to the next
		if *e.Animal.Trust != stage {
			stage = *e.Animal.Trust
			steps = append(steps, fmt.Sprintf("%s after %d meals and %.1f hours", stage, round+1, float64(s.Tick-72_000)/36_000))
		}
		if round < 3 && o.Status != c.ActionStatusCompleted {
			t.Errorf("feeding it: %+v", o)
		}
	}
	t.Log(steps, "ate", did(deeds, c.AnimalDeedAte), "came", did(deeds, c.AnimalDeedCame), "enjoyed", did(deeds, c.AnimalDeedEnjoyed), "fetched", did(deeds, c.AnimalDeedFetched), "brought", did(deeds, c.AnimalDeedBrought))
	if e.Animal.After != nil {
		t.Errorf("something still lies there for it: %+v", e.Animal.After)
	}
	if stage != c.AnimalTrustFriend || did(deeds, c.AnimalDeedAte) == 0 || did(deeds, c.AnimalDeedEnjoyed) == 0 || did(deeds, c.AnimalDeedFetched) == 0 || did(deeds, c.AnimalDeedGrewCloser) != 2 {
		t.Fatalf("it is %s: %v", stage, deeds)
	}
	if o := do(handle(m.ID, c.AnimalHandlingName, "", "Moss")); o.Status != c.ActionStatusCompleted || *e.Animal.Name != "Moss" {
		t.Errorf("naming it: %+v, %+v", o, e.Animal)
	}
	r := requireRestores(t, s, "a friend")
	if *r.Entity(m.ID).Animal.Name != "Moss" {
		t.Error("the restart took its name")
	}
	// It follows.
	who := s.Entity(pickUpActor)
	from := who.Transform.Position
	far := 0
	for i := range 40 {
		to := c.Vec3{X: from.X + 6*math.Cos(float64(i)/3), Y: from.Y, Z: from.Z + 6*math.Sin(float64(i)/3)}
		do(c.ActionParams{MoveToParams: &c.MoveToParams{Position: &to, ArriveWithinMeters: new(1.5)}})
		if apart(s.Entity(pickUpActor), e) > 9 {
			far++
		}
	}
	if far > 6 {
		t.Errorf("a friend was left behind %d times of 40", far)
	}
}

// A friend brings something now and then while one is busy, lies down beside one
// who rests, and sleeps beside one who sleeps.
func TestWhatAFriendDoes(t *testing.T) {
	s, m, e := dogState(t, 5)
	friend := c.AnimalTrustFriend
	m.Tame.Trust, m.Tame.Best, e.Animal.Trust = 900, 900, &friend
	who := s.entities[pickUpActor]
	who.Activity = &c.Activity{Kind: c.ActionKindDig} // busy where it stands
	before := len(who.Inventory.Items)
	deeds := liveOn(t, s, 3*36_000, nil)
	n := did(deeds, c.AnimalDeedBrought)
	t.Logf("in three hours it brought %d things and barked %d times", n, did(deeds, c.AnimalDeedBarked))
	if n < 1 || n > 3 || len(who.Inventory.Items) == before && itemCount(who.Inventory, "material.twig") == 0 {
		t.Errorf("it brought %d things: %v", n, items(s, pickUpActor))
	}
	who.Activity = &c.Activity{Kind: c.ActionKindRest}
	beside := 0
	liveOn(t, s, 6000, func() {
		if e.Animal.Mode == c.AnimalModeRest && apart(who, e) < 3 {
			beside++
		}
	})
	if beside < 3000 {
		t.Errorf("it lay beside it for %d of 6000 ticks, and is %s at %.1f m", beside, e.Animal.Mode, apart(who, e))
	}
	s.Tick = 72_000 + 432_000 - 180_000 // the dead of night
	who.Activity, who.Creature.Asleep = &c.Activity{Kind: c.ActionKindSleep}, true
	liveOn(t, s, 1500, nil)
	if e.Animal.Mode != c.AnimalModeSleep || apart(who, e) > 3.2 {
		t.Errorf("at night it is %s at %.1f m", e.Animal.Mode, apart(who, e))
	}
}

// What it must not do with an animal is refused, and nothing is spent.
func TestDealingWithAnimals(t *testing.T) {
	s, m, _ := dogState(t, 9)
	giveItem(t, s, pickUpActor, "block.stone", 1)
	giveItem(t, s, pickUpActor, "food.fish", 1)
	giveItem(t, s, pickUpActor, "material.twig", 1)
	sheep := s.order[slices.IndexFunc(s.order, func(id c.EntityID) bool {
		a := s.entities[id].Animal
		return a != nil && a.Species == "animal.sheep"
	})]
	for i, tc := range []struct {
		p    c.ActionParams
		want c.ActionReasonCode
	}{
		{handle("ent_999999", c.AnimalHandlingCall, "", ""), c.ActionReasonCodeUnknownTarget},
		{handle(sheep, c.AnimalHandlingCall, "", ""), c.ActionReasonCodeNotTame},
		{handle(m.ID, c.AnimalHandlingFeed, "", ""), c.ActionReasonCodeInvalidParams},
		{handle(m.ID, c.AnimalHandlingName, "", " "), c.ActionReasonCodeInvalidParams},
		{handle(m.ID, c.AnimalHandlingFeed, "block.stone", ""), c.ActionReasonCodeNotFood},
		{handle(m.ID, c.AnimalHandlingFeed, "food.bread", ""), c.ActionReasonCodeInsufficientResources},
		{handle(m.ID, c.AnimalHandlingThrow, "material.twig", ""), c.ActionReasonCodeShy},
		{handle(m.ID, c.AnimalHandlingStroke, "", ""), c.ActionReasonCodeTargetOutOfRange},
	} {
		refused(t, s, fmt.Sprintf("cmd_no%06d", i), tc.p, tc.want)
	}
	if itemCount(s.Entity(pickUpActor).Inventory, "food.fish") != 1 || itemCount(s.Entity(pickUpActor).Inventory, "material.twig") != 1 {
		t.Error("something was spent")
	}
}

// Two islands with the same seed have the same dog, tick for tick.
func TestADogIsDeterministic(t *testing.T) {
	a, ma, ea := dogState(t, 12)
	b, _, eb := dogState(t, 12)
	ma.Tame.Trust, ma.Tame.Best = 800, 800
	friend := c.AnimalTrustFriend
	ea.Animal.Trust = &friend
	i, _ := b.animalIndex(eb.ID)
	b.animals[i].Tame.Trust, b.animals[i].Tame.Best = 800, 800
	eb.Animal.Trust = copyPtr(&friend)
	liveOn(t, a, 5000, nil)
	liveOn(t, b, 2500, nil)
	b = b.Clone()
	liveOn(t, b, 2500, nil)
	if mustHash(t, a) != mustHash(t, b) {
		t.Error("the two islands differ")
	}
	requireRestores(t, a, "a dog at large")
}

// It wades through shallow water after its friend, and does not jump back to
// the bank for ever.
func TestADogWades(t *testing.T) {
	s, m, e := dogState(t, 12)
	friend := c.AnimalTrustFriend
	m.Tame.Trust, m.Tame.Best, e.Animal.Trust = 900, 900, &friend
	who := s.Entity(pickUpActor)
	n, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	r := NewRand(5)
	width, _, depth := s.volume.Size()
	dry := func(p Cell) bool { return s.volume.At(p.X, p.Y, p.Z) == 0 }
	top := func(x, z int) (Cell, bool) {
		_, col := s.fieldColumn(x, z)
		if len(col) == 0 {
			return Cell{}, false
		}
		b := col[len(col)-1].bed
		p := Cell{b.X, b.Y + 1, b.Z}
		return p, n.Standable(p) && dry(p)
	}
	fords := 0
	for tries := 0; fords < 3 && tries < 4000; tries++ {
		x, z := r.IntN(width), r.IntN(depth)
		a, ok := top(x, z)
		b, too := top(x+r.IntN(41)-20, z+r.IntN(41)-20)
		if !ok || !too || a == b {
			continue
		}
		to := n.Centre(b)
		path, why := planWalk(n, n.Centre(a), walkTarget{Position: to, MinX: to.X, MaxX: to.X, MinZ: to.Z, MaxZ: to.Z}, 1.5)
		wet := 0
		for _, p := range path {
			if q, _ := n.CellAt(p); !dry(q) {
				wet++
			}
		}
		if why != "" || wet < 2 {
			continue
		}
		fords++
		who.Transform.Position, e.Transform.Position = to, n.Centre(a)
		m.Tame.Path, m.Tame.Errand, m.Tame.Next, m.Until = []c.Vec3{}, noErrand, 0, 0
		jumps, last := 0, e.Transform.Position
		liveOn(t, s, 1500, func() {
			if math.Sqrt(dist2(last, e.Transform.Position)) > 0.45 {
				jumps++
			}
			last = e.Transform.Position
		})
		if far := apart(who, e); far > 5 || jumps > 20 {
			t.Errorf("a way of %d steps, %d of them wet: still %.1f m apart, after %d jumps", len(path), wet, far, jumps)
		}
	}
	if fords < 3 {
		t.Fatalf("only %d fords", fords)
	}
}

// One who walks away from a strange dog that eats does not frighten it, and one
// who walks up to it does. Of a meal far off a creature does not learn.
func TestWalkingAwayIsNoChase(t *testing.T) {
	for _, up := range []bool{false, true} {
		s, m, e := dogState(t, 8)
		m.Tame.Trust, m.Tame.Best = 100, 100
		who := s.entities[pickUpActor]
		giveItem(t, s, pickUpActor, "food.fish", 1)
		if why := completeHandling(s, who, workCommand(s, "cmd_feed00001", handle(m.ID, c.AnimalHandlingFeed, "food.fish", "")), &StepOutput{}); why != "" {
			t.Fatal(why)
		}
		for i := 0; i < 600 && m.Tame.Errand != eating; i++ {
			liveOn(t, s, 1, nil)
		}
		dx, dz, d := who.Transform.Position.X-e.Transform.Position.X, who.Transform.Position.Z-e.Transform.Position.Z, apart(who, e)
		if up {
			dx, dz = -dx, -dz
		}
		who.Activity, who.Transform.Yaw = &c.Activity{Kind: c.ActionKindMoveTo}, math.Atan2(dx, dz)
		pace := 0.12
		if up {
			pace = 0.02
		}
		deeds := liveOn(t, s, 100, func() {
			who.Transform.Position.X += pace * dx / d
			who.Transform.Position.Z += pace * dz / d
		})
		if ate := did(deeds, c.AnimalDeedAte); (ate == 1) == up || (m.Tame.Trust < 100) != up {
			t.Errorf("walks up to it %v: it ate %d times, and its trust is %d", up, ate, m.Tame.Trust)
		}
	}
	s, m, e := dogState(t, 8)
	who := s.entities[pickUpActor]
	giveItem(t, s, pickUpActor, "food.fish", 1)
	if why := completeHandling(s, who, workCommand(s, "cmd_feed00001", handle(m.ID, c.AnimalHandlingFeed, "food.fish", "")), &StepOutput{}); why != "" {
		t.Fatal(why)
	}
	m.Tame.Errand, m.Tame.Path, e.Transform.Position = eating, []c.Vec3{}, m.Tame.Spot
	m.Until = s.Tick + 5
	who.Transform.Position.X += 60
	m.Tame.Trust, m.Tame.Best = 299, 299 // the meal makes it get used to the creature
	deeds := liveOn(t, s, 10, nil)
	for _, d := range deeds {
		if d.CreatureID != nil {
			t.Errorf("sixty metres away a creature learns that it %s", d.Deed)
		}
	}
	if did(deeds, c.AnimalDeedAte) != 1 || did(deeds, c.AnimalDeedGrewCloser) != 1 {
		t.Errorf("it did %v", deeds)
	}
}
