package mind

import (
	"fmt"
	"strings"

	"symbios/generated/go/contracts"
)

// What wants looking after (C24): tools that wear out, food that goes off, and
// something old that can be built up again. Its hands see to the simple part:
// they bring what it can get and make. What it lacks its thoughts hear of.

const (
	DoRestore Deed = "restore"

	lighthouse = "old lighthouse"
	egg        = "material.egg"
	chart      = "curio.map"
	treasure   = "curio.treasure_box"
	seaChest   = "curio.sea_chest"

	// restoreActs is how many actions one spell of building up takes at most.
	restoreActs = 400
	// wornFrom is from how few further uses on a tool is as good as worn out.
	wornFrom = 6
)

// boxes hold something, and are opened in the hands.
var boxes = []string{treasure, seaChest, "curio.crate"}

// wants says what an old thing still takes, in the words of its marks.
func wants(stacks []Stack) string {
	var parts []string
	for _, s := range stacks {
		parts = append(parts, fmt.Sprintf("%d %s", s.Count, s.Item))
	}
	if n := len(parts); n > 1 {
		return strings.Join(parts[:n-1], ", ") + " and " + parts[n-1]
	}
	return strings.Join(parts, "")
}

// ruin says how far something old is built up again.
func ruin(r contracts.Restoration) string {
	if r.Stage >= r.Stages {
		return ", built up again, and by night it shines"
	}
	how := "a ruin that somebody could build up again"
	if r.Stage > 0 {
		how = fmt.Sprintf("%d of %d parts are built up again", r.Stage, r.Stages)
	}
	return ", " + how + "; for the next part it takes " + wants(stacksOf(r.Wants))
}

func stacksOf(all []contracts.ItemStack) []Stack {
	var out []Stack
	for _, i := range all {
		out = append(out, Stack{string(i.ItemType), i.Quantity})
	}
	return out
}

// restores goes on with building something old up again: it gets what is
// wanted, as far as it knows how, brings it there, and is done when a part of
// it is. What it cannot get it says.
func (m *Mind) restores(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if p := m.Known.Places[s.Thing]; p == nil || p.Stages == 0 {
		id, p := m.nearest(o, func(_ string, p *Place) bool { return p.Stages > 0 && p.Stage < p.Stages })
		if p == nil {
			return stuck, "nothing_to_restore"
		}
		s.Thing, s.Kind = id, p.Kind
	}
	p := m.Known.Places[s.Thing]
	if last == PutIn {
		if came != Good && came != Result(contracts.ActionReasonCodeTargetOutOfRange) {
			return stuck, came
		}
		s.Walks, s.Tries = 0, 0
	}
	if s.Got == 0 { // counted from one, so that stage zero is told from none
		s.Got = p.Stage + 1
	}
	if p.Stage >= s.Got {
		return done, Result(fmt.Sprintf("part:%d/%d", p.Stage, p.Stages))
	}
	if p.Stage >= p.Stages {
		return done, "it_stands"
	}
	missing := ""
	for _, w := range p.Wants {
		if want := min(w.Count, mostAtOnce); held(o, w.Item) < want && (last != PutIn || held(o, w.Item) == 0) {
			if how, _ := m.obtain(o, seen, s, w.Item, want, 0); how == acting {
				return acting, ""
			}
			if held(o, w.Item) == 0 && missing == "" {
				missing = w.Item
			}
		}
	}
	for _, w := range p.Wants {
		n := min(held(o, w.Item), w.Count, mostAtOnce)
		if n == 0 {
			continue
		}
		if s.Spot != s.Thing {
			last, came = "", "" // it has only just picked up what it brings
		}
		t, how, why := m.reach(o, seen, s, last, came)
		if t == nil {
			return how, why
		}
		if t.entity == nil || t.entity.Restoration == nil {
			return stuck, Gone
		}
		return m.act(s, Idea{Verb: PutIn, Thing: t.id, Kind: t.kind, Why: "It brings " + plain(w.Item) + " for the " + plain(t.kind) + "."},
			contracts.ActionParams{PutInParams: &contracts.PutInParams{TargetEntityID: t.entity.EntityID, ItemType: contracts.Slug(w.Item), Quantity: n}}, o), ""
	}
	if p.Hint != "" {
		m.heard("What one can still see on the %s: %s", plain(p.Kind), p.Hint)
	}
	m.Known.Avoid["restore "+s.Thing] = m.Tick + m.ticks(2*3_600_000) // its fingers let go of it for a while
	return stuck, Result("lacks:" + missing)
}

// brought takes in how an old thing stands after it has brought something.
func (m *Mind) brought(e contracts.RestorationEvent) {
	p := m.Known.Places[string(e.EntityID)]
	if p == nil {
		return
	}
	if p.Stage != e.Restoration.Stage {
		p.Hint = ""
	}
	p.Stage, p.Stages, p.Wants = e.Restoration.Stage, e.Restoration.Stages, stacksOf(e.Restoration.Wants)
	name := plain(p.Kind)
	switch {
	case e.Done && p.Stage >= p.Stages:
		m.heard("The %s stands again. All of it. By night it will shine far out over the sea, and you did that.", name)
		m.Known.remember(Moment{Tick: m.Tick, Verb: "restored", Kind: p.Kind, Thing: string(e.EntityID), Came: Good, Weight: 1000})
		m.Inner.Urged = true
	case e.Done:
		m.heard("Part %d of %d of the %s stands again. For the next one it takes %s.", p.Stage, p.Stages, name, wants(p.Wants))
		m.Known.remember(Moment{Tick: m.Tick, Verb: "restored", Kind: p.Kind, Thing: string(e.EntityID), Came: Good, Weight: 900})
		m.Inner.Urged = true
	}
}

// wornOut hears that a tool is gone.
func (m *Mind) wornOut(item string) {
	m.heard("Your %s is worn out. It broke in your hands, and there is nothing left of it.", plain(item))
	m.Known.remember(Moment{Tick: m.Tick, Verb: "worn_out", Kind: item, Came: Good, Weight: 300})
	m.Inner.Urged = true
}

// spoiled hears what went off in its pack, and remembers that such things do.
func (m *Mind) spoiled(all []contracts.ItemStack) {
	var parts []string
	for _, s := range all {
		m.Known.kind(string(s.ItemType), m.Tick).Fades = true
		parts = append(parts, fmt.Sprintf("%d %s", s.Quantity, s.ItemType))
	}
	m.heard("In the night some of what you carry has gone off: %s. Now it is only scraps.", strings.Join(parts, ", "))
}

// upkeep is what wants looking after, for its fingers to itch.
func (m *Mind) upkeep(o contracts.Observation) []string {
	var out []string
	for _, w := range o.Self.Body.Wear {
		if left := w.Lasts - w.Used; left <= wornFrom && held(o, string(w.ItemType)) == 1 {
			out = append(out, fmt.Sprintf("your %s is nearly worn out, and will do %d more times at most", plain(string(w.ItemType)), left))
		}
	}
	if o.Self.Inventory != nil {
		n := int64(0)
		for _, i := range o.Self.Inventory.Items {
			if k := m.Known.Kinds[string(i.ItemType)]; k != nil && k.Fades {
				n += i.Quantity
			}
		}
		if n >= 6 {
			out = append(out, fmt.Sprintf("you carry %d fresh things that will go off, and things that are dried, salted or boiled down keep", n))
		}
	}
	for _, box := range boxes {
		if held(o, box) > 0 {
			out = append(out, "you carry a "+plain(box)+" that nobody has opened yet")
		}
	}
	if n := len(m.Known.Charts); n > 0 {
		out = append(out, "you have not followed the map yet on which stands: "+m.Known.Charts[n-1])
	}
	if id, p := m.nearest(o, func(_ string, p *Place) bool { return p.Stages > 0 && p.Stage < p.Stages }); p != nil && id != "" {
		have := ""
		for _, w := range p.Wants {
			if n := held(o, w.Item); n > 0 {
				have = fmt.Sprintf(", and you carry %d %s", n, w.Item)
				break
			}
		}
		if have != "" || m.Known.Avoid["restore "+id] <= m.Tick {
			out = append(out, "the "+plain(p.Kind)+" still waits for "+wants(p.Wants)+have)
		}
	}
	return out
}
