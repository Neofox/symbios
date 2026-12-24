package world

import (
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

const lighthouse = c.EntityID("ent_lighthouse")

// bring puts something into the old lighthouse.
func bring(t *testing.T, s *State, id string, item c.Slug, n int64) c.ActionOutcome {
	t.Helper()
	o, _ := act(t, s, id, c.ActionParams{PutInParams: &c.PutInParams{TargetEntityID: lighthouse, ItemType: item, Quantity: n}})
	return o
}

// The old lighthouse takes what it wants and no more, stage by stage, until it
// shines. Every state on the way can be saved.
func TestTheLighthouseIsRestored(t *testing.T) {
	s := islandState(t)
	light := s.entities[lighthouse]
	if light == nil || light.Restoration == nil || s.lit() {
		t.Fatalf("%+v", light)
	}
	placeBeside(t, s, light, 2.2)
	stages := s.bundle.manifest.Restorations[0].Stages
	n := 0
	for i, st := range stages[:len(stages)-1] {
		if light.AssetID != st.AssetID || light.Restoration.Stage != int64(i) {
			t.Fatalf("at stage %d it is %s: %+v", i, light.AssetID, light.Restoration)
		}
		for k, w := range st.Wants {
			who := s.entities[pickUpActor]
			who.Inventory.Items = nil
			giveItem(t, s, pickUpActor, w.ItemType, w.Quantity+2)
			for _, much := range []int64{1, 32} {
				n++
				if o := bring(t, s, "cmd_bring"+strings.Repeat("0", 5-len(itoa(n)))+itoa(n), w.ItemType, min(much, itemCount(who.Inventory, w.ItemType))); o.Status != c.ActionStatusCompleted {
					if itemsOf(light.Restoration.Wants, w.ItemType) == 0 && *o.ReasonCode == c.ActionReasonCodeNotWanted {
						continue
					}
					t.Fatalf("%s: %+v %v", w.ItemType, o, light.Restoration)
				}
			}
			if got := itemCount(s.entities[pickUpActor].Inventory, w.ItemType); got != 2 {
				t.Errorf("it took more or less than %d %s: %d are left", w.Quantity, w.ItemType, got)
			}
			if k == 0 {
				requireRestores(t, s, "lighthouse")
			}
		}
	}
	if light.AssetID != "landmark.lighthouse" || light.Restoration.Stage != 4 || len(light.Restoration.Wants) != 0 || !s.lit() {
		t.Fatalf("it is %s: %+v", light.AssetID, light.Restoration)
	}
	giveItem(t, s, pickUpActor, "block.cobble", 1)
	if o := bring(t, s, "cmd_bring99999", "block.cobble", 1); o.ReasonCode == nil || *o.ReasonCode != c.ActionReasonCodeNotWanted {
		t.Errorf("a finished one: %+v", o)
	}
	requireRestores(t, s, "a lit island")
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// An entity cannot be at a stage, or want something, that the rules do not know.
func TestAnImpossibleRestoration(t *testing.T) {
	s := islandState(t)
	for name, spoil := range map[string]func(*c.Entity){
		"another stage": func(e *c.Entity) { e.Restoration.Stage = 2 },
		"too much":      func(e *c.Entity) { e.Restoration.Wants[0].Quantity = 25 },
		"nothing left":  func(e *c.Entity) { e.Restoration.Wants = []c.ItemStack{} },
		"no state":      func(e *c.Entity) { e.Restoration = nil },
	} {
		e := copyEntity(*s.entities[lighthouse])
		spoil(&e)
		if s.bundle.checkRestoration(&e) == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}

// Seven maps are found once each, and where each leads something lies from
// then on, near the spot, until it is taken. A crate comes only by the light.
func TestMapsLeadToSomething(t *testing.T) {
	s := islandState(t)
	who := s.entities[pickUpActor]
	who.Transform.Position = c.Vec3{X: 0, Y: 60, Z: -110} // out of the way
	rules := *s.bundle.manifest.Finds
	maps, boxes := map[string]c.EntityID{}, map[c.EntityID]c.Entity{}
	s.finds.Lying = nil
	all := 0
	for range 4000 {
		out := &StepOutput{}
		s.finds = s.finds.clone()
		s.finds.Lying = nil
		if !s.washAshore(&rules, out) {
			continue
		}
		all++
		for _, e := range out.Events {
			p := e.Payload.EntityCreatedEvent
			if p == nil {
				continue
			}
			thing := *s.entities[p.EntityID]
			switch thing.AssetID {
			case "curio.map":
				if at, twice := maps[*thing.Work.Words]; twice {
					t.Fatalf("the map %s was found before", at)
				}
				maps[*thing.Work.Words] = p.EntityID
				s.Remove(p.EntityID)
			case "curio.treasure_box", "curio.sea_chest":
				boxes[p.EntityID] = thing
			case "curio.crate":
				t.Fatal("a crate without a light")
			default:
				s.Remove(p.EntityID)
			}
		}
	}
	if len(maps) != len(rules.Buried) || len(boxes) != len(rules.Buried) || len(s.finds.Maps) != len(rules.Buried) {
		t.Fatalf("of %d finds %d maps and %d boxes, want %d each", all, len(maps), len(boxes), len(rules.Buried))
	}
	for _, b := range rules.Buried {
		near := false
		for _, e := range boxes {
			near = near || e.AssetID == b.ItemType && dist2(e.Transform.Position, c.Vec3{X: b.X, Y: e.Transform.Position.Y, Z: b.Z}) <= (b.WithinMeters+1)*(b.WithinMeters+1)
		}
		if !near {
			t.Errorf("nothing lies where this leads: %s", b.Words)
		}
	}
	requireRestores(t, s, "all maps found")
	// By the light crates come.
	e := s.entities[lighthouse]
	e.AssetID, e.Restoration = "landmark.lighthouse", &c.Restoration{Stage: 4, Stages: 4, Wants: []c.ItemStack{}}
	crates := 0
	for range 200 {
		out := &StepOutput{}
		s.finds = s.finds.clone()
		s.finds.Lying = nil
		if s.washAshore(&rules, out) && out.Events[0].Payload.EntityCreatedEvent.AssetID == "curio.crate" {
			crates++
		}
		for _, e := range out.Events {
			if p := e.Payload.EntityCreatedEvent; p != nil {
				s.Remove(p.EntityID)
			}
		}
	}
	if crates < 20 {
		t.Errorf("by the light %d crates of 200 finds", crates)
	}
}
