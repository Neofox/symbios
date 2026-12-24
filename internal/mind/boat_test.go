package mind

import (
	"testing"

	"symbios/generated/go/contracts"
)

func TestTheBoatIsKnownForOneVisit(t *testing.T) {
	m := newborn(t, 3, 100_000)
	o := contracts.Observation{Tick: m.Tick, Workshop: &contracts.WorkshopView{}}
	level(&o)
	o.Self.Inventory = &contracts.Inventory{Capacity: 16}
	o.VisibleEntities = []contracts.ObservedEntity{{EntityID: "ent_boat2", Label: boat, Position: o.Self.Transform.Position, Trade: &contracts.Trade{
		Words: "We need charts.", Wants: []contracts.ItemStack{{ItemType: "material.paper", Quantity: 10}}, Gives: []contracts.ItemStack{{ItemType: "furniture.globe", Quantity: 1}},
	}}}
	m.Known.Places["ent_boat1"] = &Place{Kind: boat, At: contracts.Vec3{X: 100}, Stages: 1, Gives: []Stack{{"material.glass", 6}}}
	m.Known.glimpse(o, m.Tick)
	if m.Known.Places["ent_boat1"] != nil {
		t.Error("the boat appears on two beaches")
	}
	_, _, names := m.scene(o, &pending{})
	q := Asking{Names: names}
	if q.named("paper", DoGet) != "material.paper" || q.named("globe", DoGet) != "furniture.globe" {
		t.Error("cannot name what the board asks for or offers")
	}
	p := m.Known.Places["ent_boat2"]
	if p == nil {
		t.Fatal("no boat in sight")
	}
	p.Stage = p.Stages
	if _, why := m.restores(o, nil, &Step{Do: DoTrade, Thing: "ent_boat2"}, "", ""); why != "it_has_all" {
		t.Errorf("paid boat: %q", why)
	}
	m.Known.leave()
	if m.Known.Places["ent_boat2"] != nil {
		t.Error("the boat followed it to another island")
	}
}
