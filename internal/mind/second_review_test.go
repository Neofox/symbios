package mind

import (
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

func newborn(t *testing.T, seed uint64, at contracts.Tick) *Mind {
	t.Helper()
	m := New()
	if _, err := m.Take(Input{Birth: &Birth{Seed: seed, WorldID: "wld_island", CreatureID: "ent_000001"}}); err != nil {
		t.Fatal(err)
	}
	m.Tick = at
	return m
}

// A dog may have any name, and is told of by the name that it has.
func TestADogOfAnyName(t *testing.T) {
	for _, name := range []string{"Élan", "초코", "Moss", ""} {
		m := newborn(t, 3, 300_000)
		m.Known.Places["ent_find000001"] = &Place{Kind: "animal.dog", Named: name, Seen: 1}
		m.sensed(contracts.AnimalDeedEvent{AnimalID: "ent_find000001", Deed: contracts.AnimalDeedBarked})
		if name == "" {
			name = "the dog"
		}
		if news := strings.Join(m.Inner.News, " "); !strings.Contains(news, "Somewhere "+name+" barks.") {
			t.Errorf("it hears %q", news)
		}
		if _, err := m.Save(); err != nil {
			t.Errorf("with a dog called %s it cannot be saved: %v", name, err)
		}
	}
}

// When all chests that it knows are full it sets down the one that it carries,
// and without one it knows why it cannot put anything in.
func TestAllItsChestsAreFull(t *testing.T) {
	for _, spare := range []int64{0, 1} {
		m := newborn(t, 3, 1000)
		m.Known.Places["ent_chest"] = &Place{Kind: chest, Box: true, Inside: true, Store: []Stack{{"block.sand", 3}}, Seen: 1000}
		o := contracts.Observation{Tick: 1000, Workshop: &contracts.WorkshopView{Objects: []contracts.Slug{chest}}}
		o.Blocks.BlockMeters, o.Blocks.Cell = 0.5, contracts.BlockPos{X: 10, Y: 5, Z: 10}
		o.Self.Transform.Position = contracts.Vec3{X: 5.25, Y: 2.5, Z: 5.25}
		for x := range int64(20) {
			for z := range int64(20) {
				o.Blocks.Nearby = append(o.Blocks.Nearby, contracts.ObservedBlock{B: contracts.BlockPos{X: x, Y: 4, Z: z}, Material: "grass"})
			}
		}
		o.Self.Inventory = &contracts.Inventory{Capacity: 16, Items: []contracts.ItemStack{{ItemType: "block.stone", Quantity: 5}}}
		if spare > 0 {
			o.Self.Inventory.Items = append(o.Self.Inventory.Items, contracts.ItemStack{ItemType: chest, Quantity: spare})
		}
		s := Step{Do: DoPutIn, Kind: chest, Items: []string{"block.stone"}, By: SmallThought}
		how, why := m.stows(o, nil, &s, "", "")
		if spare > 0 && (how != acting || m.Doing.Command.Action.PlaceParams == nil) || spare == 0 && (how != stuck || why != "chest_full" || s.words() != "put stone into the chest") {
			t.Errorf("with %d more: %v, wanted to %s: %s", spare, how, s.words(), why.words())
		}
	}
}

// If the show is over before it has looked up, it still goes back to bed.
func TestItGoesBackToBedAfterNothing(t *testing.T) {
	for _, eave := range []bool{false, true} {
		m := newborn(t, 3, 300_000)
		m.Known.Places["ent_bed"] = &Place{Kind: "furniture.bed", Bed: true, Went: 1, Seen: m.Tick}
		m.Known.Places["ent_door"] = &Place{Kind: "furniture.door", At: contracts.Vec3{X: 3}, Seen: m.Tick}
		o := contracts.Observation{Tick: m.Tick}
		o.Environment.TimeOfDay = 0.9
		o.Environment.Phenomena = []contracts.Phenomenon{contracts.PhenomenonNorthernLights}
		o.Self.Warmth = &contracts.FeltWarmth{Roofed: new(true)}
		m.decide(o)
		if m.Doing.Idea.Verb != Wander {
			t.Fatalf("it does not get up: %s", m.Doing.Idea.Verb)
		}
		m.Doing, m.Tick, o.Tick = nil, m.Tick+100, o.Tick+100
		o.Self.Transform.Position = contracts.Vec3{X: 6}
		o.Self.Warmth = &contracts.FeltWarmth{Roofed: &eave}
		if !eave {
			o.Environment.Phenomena = nil
		}
		m.decide(o)
		if m.Doing.Idea.Verb != Home {
			t.Errorf("under an eave %v, six metres from its bed: %s, %s", eave, m.Doing.Idea.Verb, m.Doing.Idea.Why)
		}
	}
}

// It opens a bottle before it takes it along, whatever else there is to do.
func TestItReadsABottleFirst(t *testing.T) {
	read := 0
	for seed := range uint64(60) {
		m := newborn(t, seed, 100_000)
		m.Known.Rested, m.Known.Fed = m.Tick, m.Tick
		o := contracts.Observation{Tick: m.Tick}
		o.Self.Inventory = &contracts.Inventory{Capacity: 16}
		o.Environment.Daylight, o.Environment.TimeOfDay = 1, 0.4
		at := func(id, label string, x float64) contracts.ObservedEntity {
			return contracts.ObservedEntity{EntityID: contracts.EntityID(id), Kind: contracts.EntityKindStructure, Label: label, Position: contracts.Vec3{X: x}, DistanceMeters: x, Affordances: []contracts.ActionKind{contracts.ActionKindInspect, contracts.ActionKindPickUp}}
		}
		letter := at("ent_find000001", bottle, 1)
		letter.WorkTitle = new("Dear finder")
		o.VisibleEntities = []contracts.ObservedEntity{letter, at("ent_000050", "furniture.sundial", 1.2)}
		m.View = &o
		k := m.Known.kind(bottle, 1) // it has found one before
		k.Tried[Inspect], k.Times[Inspect], k.Met = Good, 1, 1
		for range 6 {
			m.Doing = nil
			m.Tick += 100
			o.Tick = m.Tick
			m.decide(o)
			d := m.Doing
			if d == nil {
				continue
			}
			m.Known.learn(d.Idea, Good, nil, m.Tick, 600)
			if d.Idea.Kind != bottle {
				continue
			}
			if d.Idea.Verb == PickUp {
				t.Errorf("creature %d takes the bottle along unread", seed)
			}
			if d.Idea.Verb == Inspect || d.Idea.Verb == PickUp {
				read++
				break
			}
		}
	}
	if read < 20 {
		t.Errorf("only %d of 60 came to it", read)
	}
}

// It never lays aside what the very step needs.
func TestItKeepsWhatTheStepNeeds(t *testing.T) {
	for _, tc := range []struct {
		s     Step
		holds []contracts.ItemStack
	}{
		{Step{Do: DoPaint, By: SmallThought}, []contracts.ItemStack{{ItemType: "block.plank", Quantity: 2}, {ItemType: "block.felt", Quantity: 1}}},
		{Step{Do: DoWrite, By: SmallThought}, []contracts.ItemStack{{ItemType: "block.plank", Quantity: 2}}},
		{Step{Do: DoFire, Kind: campfire, By: SmallThought}, []contracts.ItemStack{{ItemType: "block.log", Quantity: 3}}},
	} {
		m := newborn(t, 3, 1000)
		m.Known.Skills["recipe.easel"] = &Skill{Recipe: "recipe.easel", Makes: "furniture.easel", Needs: []Need{{"block.felt", 1}, {"block.plank", 2}}, Worked: 3}
		m.Known.Skills["recipe.sign"] = &Skill{Recipe: "recipe.sign", Makes: "furniture.sign", Needs: []Need{{"block.plank", 2}}, Worked: 3}
		o := contracts.Observation{Tick: m.Tick, Workshop: &contracts.WorkshopView{}}
		o.Blocks.BlockMeters, o.Blocks.Cell = 0.5, contracts.BlockPos{X: 10, Y: 5, Z: 10}
		o.Self.Transform.Position = contracts.Vec3{X: 5.25, Y: 2.5, Z: 5.25}
		for x := range int64(20) {
			for z := range int64(20) {
				o.Blocks.Nearby = append(o.Blocks.Nearby, contracts.ObservedBlock{B: contracts.BlockPos{X: x, Y: 4, Z: z}, Material: "grass"})
			}
		}
		pack := &contracts.Inventory{Capacity: int64(len(tc.holds)), Items: tc.holds}
		for _, h := range tc.holds {
			o.Blocks.Placeable = append(o.Blocks.Placeable, h.ItemType)
		}
		o.Self.Inventory = pack
		if s := tc.s; m.makesRoom(o, &s) {
			t.Errorf("to %s it lays aside %s", tc.s.words(), m.Doing.Idea.Kind)
		}
		// With something else in its pack that goes instead.
		pack.Capacity++
		pack.Items = append(pack.Items, contracts.ItemStack{ItemType: "block.sand", Quantity: 4})
		o.Blocks.Placeable = append(o.Blocks.Placeable, "block.sand")
		if s := tc.s; !m.makesRoom(o, &s) || m.Doing.Idea.Kind != "block.sand" {
			t.Errorf("to %s it does not lay aside the sand", tc.s.words())
		}
	}
}

// After a carving the blank stone in its pack no longer calls, and after three
// it wants to do something else. Some hours later all that is forgotten.
func TestAnItchRestsWhenItWasScratched(t *testing.T) {
	m := newborn(t, 3, 400_000)
	o := contracts.Observation{Tick: m.Tick}
	o.Self.Inventory = &contracts.Inventory{Capacity: 16, Items: []contracts.ItemStack{{ItemType: "furniture.carving", Quantity: 2}, {ItemType: "furniture.easel", Quantity: 1}}}
	itches := func() string { return strings.Join(m.itches(o, nil), "\n") }
	if all := itches(); !strings.Contains(all, "nobody has carved yet") || !strings.Contains(all, "an empty easel") {
		t.Errorf("at first: %s", all)
	}
	m.Inner.Works = []Opus{{m.Tick - 100, `carved a stone, "One"`}}
	if all := itches(); strings.Contains(all, "nobody has carved yet") || !strings.Contains(all, "an empty easel") || strings.Contains(all, "quite different") {
		t.Errorf("after one carving: %s", all)
	}
	m.Inner.Works = append(m.Inner.Works, Opus{m.Tick - 60, `carved a stone, "Two"`}, Opus{m.Tick - 20, `carved a stone, "Three"`})
	if all := itches(); !strings.Contains(all, "you have carved 3 times in a short while") {
		t.Errorf("after three carvings: %s", all)
	}
	m.Tick += 100_000
	if all := itches(); !strings.Contains(all, "nobody has carved yet") || strings.Contains(all, "quite different") {
		t.Errorf("hours later: %s", all)
	}
}

// Its mind counts on after a move to a younger island. The panel speaks of the
// island's own time everywhere, also of when a project began.
func TestThePanelTellsTheIslandsTime(t *testing.T) {
	m := newborn(t, 3, 50_000)
	m.Ahead = 40_000
	m.Inner.Project = &Project{Title: "A post", Why: "To talk.", Since: 48_000}
	m.Inner.Past = []Past{{Title: "A fire", Tick: 47_000, Finished: true}}
	p := m.Panel()
	if p.Tick != 10_000 || p.Project.Since != 8000 || p.PastProjects[0].Tick != 7000 {
		t.Errorf("at %d, a project since %d and one that ended at %d", p.Tick, p.Project.Since, p.PastProjects[0].Tick)
	}
}
