package mind

// What the third review found.

import (
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

func level(o *contracts.Observation) {
	o.Blocks.BlockMeters, o.Blocks.Cell = 0.5, contracts.BlockPos{X: 10, Y: 5, Z: 10}
	o.Self.Transform.Position = contracts.Vec3{X: 5.25, Y: 2.5, Z: 5.25}
	for x := range int64(20) {
		for z := range int64(20) {
			o.Blocks.Nearby = append(o.Blocks.Nearby, contracts.ObservedBlock{B: contracts.BlockPos{X: x, Y: 4, Z: z}, Material: "grass"})
		}
	}
}

// It builds up the lighthouse, its pack is full, and it holds the last three stones for it.
func TestItKeepsWhatItBringsForTheLighthouse(t *testing.T) {
	m := newborn(t, 3, 100_000)
	m.Known.Places["ent_lighthouse"] = &Place{Kind: "old lighthouse", Stage: 1, Stages: 4, Wants: []Stack{{"block.cut_stone", 3}, {"material.mortar", 4}}, Seen: m.Tick}
	o := contracts.Observation{Tick: m.Tick, Workshop: &contracts.WorkshopView{}}
	level(&o)
	o.Blocks.Placeable = []contracts.Slug{"block.cut_stone"}
	o.Self.Inventory = &contracts.Inventory{Capacity: 2, Items: []contracts.ItemStack{{ItemType: "block.cut_stone", Quantity: 3}, {ItemType: "material.bark", Quantity: 9}}}
	s := Step{Do: DoRestore, Kind: "old lighthouse", Thing: "ent_lighthouse", By: SmallThought}
	if m.makesRoom(o, &s) {
		t.Errorf("it lays aside %+v", *m.Doing.Command.Action.BuildBlockParams)
	}
}

// What the panel says while it builds the lighthouse up.
func TestThePanelSaysWhatItBuildsUp(t *testing.T) {
	now, was := Idea{Verb: PutIn, Kind: "old lighthouse"}.now(), Moment{Verb: PutIn, Kind: "old lighthouse", Came: Good}.words()
	if now != "builds up the old lighthouse again" || was != "It brought something to build up the old lighthouse." {
		t.Errorf("%q and %q", now, was)
	}
}

// It stands 1.7 m from its kiln, and something hides it. It goes round, and
// comes to stand 2.3 m from it, where it sees it.
func TestItGoesToItsKilnFromTheOtherSide(t *testing.T) {
	m := newborn(t, 3, 100_000)
	m.Known.Places["ent_kiln"] = &Place{Kind: "station.kiln", At: contracts.Vec3{X: 6.9, Y: 2.5, Z: 5.25}, Seen: m.Tick}
	m.Known.Skills["recipe.kiln"] = &Skill{Recipe: "recipe.kiln", Makes: "station.kiln", Needs: []Need{{"block.stone", 2}, {"block.clay", 2}}, Station: "", Worked: 2}
	o := contracts.Observation{Tick: m.Tick, Workshop: &contracts.WorkshopView{}}
	level(&o)
	o.Self.Inventory = &contracts.Inventory{Capacity: 16, Items: []contracts.ItemStack{{ItemType: "block.stone", Quantity: 9}, {ItemType: "block.clay", Quantity: 9}}}
	s := &Step{Do: DoMake, Kind: "block.brick", By: SmallThought}
	how, why := m.toStation(o, nil, s, "station.kiln", 0)
	p := m.Doing.Command.Action.MoveToParams
	if how != acting || p.Position.X < 8 {
		t.Fatalf("it does not go round: %d %q %+v", how, why, *p.Position)
	}
	// There it stands, within 0.8 m of that spot, and sees the kiln again.
	m.Doing, m.Tick, o.Tick = nil, m.Tick+100, o.Tick+100
	o.Self.Transform.Position = contracts.Vec3{X: p.Position.X + 0.7, Y: 2.5, Z: 5.25}
	idle := contracts.ObservedStationStateIdle
	o.VisibleEntities = []contracts.ObservedEntity{{EntityID: "ent_kiln", Label: "station.kiln", Position: contracts.Vec3{X: 6.9, Y: 2.5, Z: 5.25}, DistanceMeters: o.Self.Transform.Position.X - 6.9, StationState: &idle}}
	s.Last, s.Came, s.Spot = Return, Good, "ent_kiln"
	o.Workshop = &contracts.WorkshopView{Recipes: []contracts.RecipeOffer{{RecipeID: "recipe.kiln", Inputs: []contracts.ItemStack{{ItemType: "block.clay", Quantity: 2}, {ItemType: "block.stone", Quantity: 2}}, Outputs: []contracts.ItemStack{{ItemType: "station.kiln", Quantity: 1}}, StationEntityIDs: []contracts.EntityID{}}}}
	how, why = m.toStation(o, things(o), s, "station.kiln", 0)
	if m.Doing == nil || m.Doing.Idea.Verb != GoTo || m.Doing.Idea.Thing != "ent_kiln" {
		t.Errorf("it sees its kiln, and then: %d %q %+v", how, why, m.Doing)
	}
}

// Of flour and water it has one each, and there is no more water.
func TestThereIsNoMoreWater(t *testing.T) {
	m := newborn(t, 3, 100_000)
	g := Guess{Says: Together, Items: []string{"material.reed", "material.water"}}
	m.Known.Hunches[g.name()] = &Hunch{Guess: g, Since: m.Tick}
	m.Known.Plan = &Plan{Together: g.name(), Began: m.Tick}
	o := contracts.Observation{Tick: m.Tick, Workshop: &contracts.WorkshopView{}}
	o.Self.Inventory = &contracts.Inventory{Capacity: 16, Items: []contracts.ItemStack{{ItemType: "material.reed", Quantity: 9}, {ItemType: "material.water", Quantity: 1}}}
	how, why := m.together(o, nil, m.Known.Plan)
	if how != stuck || strings.Contains(string(why), "scarce:e") || strings.Contains(why.words(), "e_to_find") {
		t.Errorf("%d %q: %s", how, why, why.words())
	}
}

// Its kiln stands against a wall, and a block hides it from where it stands. The way round fails.
func TestAHiddenKilnIsStillItsKiln(t *testing.T) {
	m := newborn(t, 3, 100_000)
	m.Known.Places["ent_kiln"] = &Place{Kind: "station.kiln", At: contracts.Vec3{X: 6.9, Y: 2.5, Z: 5.25}, Seen: m.Tick, Went: 1}
	m.Known.Skills["recipe.kiln"] = &Skill{Recipe: "recipe.kiln", Makes: "station.kiln", Needs: []Need{{"block.stone", 2}, {"block.clay", 2}}, Worked: 2}
	o := contracts.Observation{Tick: m.Tick, Workshop: &contracts.WorkshopView{Recipes: []contracts.RecipeOffer{{RecipeID: "recipe.kiln", Outputs: []contracts.ItemStack{{ItemType: "station.kiln", Quantity: 1}}, StationEntityIDs: []contracts.EntityID{}}}}}
	level(&o)
	o.Self.Inventory = &contracts.Inventory{Capacity: 16, Items: []contracts.ItemStack{{ItemType: "block.stone", Quantity: 9}, {ItemType: "block.clay", Quantity: 9}}}
	m.Inner.Steps = []Step{{Do: DoMake, Kind: "block.brick", Count: 1, By: SmallThought}}
	s := &m.Inner.Steps[0]
	m.toStation(o, nil, s, "station.kiln", 0)
	m.finish(contracts.ActionStatusRejected, new(contracts.ActionReasonCodePathNotFound))
	m.Tick, o.Tick = m.Tick+10, o.Tick+10
	m.Doing = nil
	if how, why := m.toStation(o, nil, s, "station.kiln", 0); how != stuck || m.Doing != nil {
		t.Errorf("it has a kiln, and then: %d %q %+v", how, why, m.Doing)
	}
}

// For the lighthouse it has just dug the sand that goes into the mortar.
func TestItKeepsTheSandForTheMortar(t *testing.T) {
	m := newborn(t, 3, 100_000)
	m.Known.Skills["recipe.mortar"] = &Skill{Recipe: "recipe.mortar", Makes: "material.mortar", Needs: []Need{{"block.clay", 1}, {"block.sand", 1}, {"material.water", 1}}, Worked: 2}
	m.Known.Places["ent_lighthouse"] = &Place{Kind: "old lighthouse", Stages: 4, Wants: []Stack{{"material.mortar", 3}}, Seen: m.Tick}
	o := contracts.Observation{Tick: m.Tick, Workshop: &contracts.WorkshopView{}}
	level(&o)
	o.Blocks.Placeable = []contracts.Slug{"block.sand"}
	o.Self.Inventory = &contracts.Inventory{Capacity: 2, Items: []contracts.ItemStack{{ItemType: "block.sand", Quantity: 1}, {ItemType: "material.bark", Quantity: 9}}}
	for _, s := range []Step{{Do: DoRestore, Kind: "old lighthouse", Thing: "ent_lighthouse"}, {Do: DoMake, Kind: "material.mortar"}} {
		m.Doing = nil
		if m.makesRoom(o, &s) {
			t.Errorf("%s: it lays the sand aside", s.Do)
		}
	}
}

// It has two maps to follow, and a full pack makes it set down a box that it carries.
func TestItsOwnBoxTakesNoMap(t *testing.T) {
	m := newborn(t, 3, 100_000)
	m.Known.Charts = []string{"by the oak", "by the ship"}
	o := contracts.Observation{Tick: m.Tick}
	o.VisibleEntities = []contracts.ObservedEntity{{EntityID: "ent_000200", Label: treasure, Kind: contracts.EntityKindStructure, DistanceMeters: 1, Position: contracts.Vec3{X: 1}}}
	m.Known.glimpse(o, m.Tick) // the one that it has just set down itself
	if len(m.Known.Charts) != 2 {
		t.Errorf("maps left: %q", m.Known.Charts)
	}
}
