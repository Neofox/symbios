package mind

import (
	"math"
	"strings"

	"symbios/generated/go/contracts"
)

// Ice (ADR 0033): closed ice keeps it from the water. With something hard it
// breaks a hole, and there it drinks, draws water and fishes.

const (
	DoIce Deed = "break_ice"

	BreakIce Verb = "break_ice"
)

const (
	icedFar    = 10_000 // how much farther open water may be, in centimetres, before it breaks ice instead
	underFeet  = 0.75   // metres: this near to its own middle is under its feet
	aStepAside = 3      // blocks
)

// breakers are what it takes to the ice, the best first.
var breakers = []string{"tool.pick", "tool.axe", "tool.spade", "tool.knife", "block.granite", "block.stone", "block.ore", "block.iron_ore", "block.coal",
	"block.cut_stone", "block.limestone", "block.sandstone", "block.cobble", "block.brick"}

// iced says that closed ice lies on a water.
func (t *thing) iced() bool {
	return t.water != nil && t.water.Frozen != nil && t.water.Hole == nil
}

// open is the cell of a water from which one can drink.
func (t *thing) open() contracts.BlockPos {
	if t.water.Hole != nil {
		return *t.water.Hole
	}
	return t.water.Nearest
}

// breaker is what it would break ice with, or nothing.
func breaker(o contracts.Observation) string {
	for _, item := range breakers {
		if held(o, item) > 0 {
			return item
		}
	}
	return ""
}

// icedOver says that a remembered water had ice on it a while ago.
func (m *Mind) icedOver(p *Place) bool { return p.Ice > 0 && m.Tick-p.Ice < m.ticks(iceLasts) }

// breaksOpen breaks a hole into the ice that it stands at, and gets something
// hard first if it has nothing.
func (m *Mind) breaksOpen(o contracts.Observation, seen []thing, s *Step, t *thing) (outcome, Result) {
	item := breaker(o)
	if item == "" {
		for _, stone := range []string{"block.stone", "block.cobble"} {
			if how, _ := m.obtain(o, seen, s, stone, 1, 0); how == acting {
				return how, ""
			}
		}
		return stuck, "nothing_hard"
	}
	cell, me := t.water.Nearest, o.Self.Transform.Position
	if p := middle(o, cell); math.Abs(p.X-me.X) < underFeet && math.Abs(p.Z-me.Z) < underFeet {
		// It stands on the ice. It breaks it a step away, now here and now there.
		way := [4][2]int64{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}[s.Tries%4]
		cell.X, cell.Z = cell.X+aStepAside*way[0], cell.Z+aStepAside*way[1]
	}
	return m.act(s, Idea{Verb: BreakIce, Thing: t.id, Kind: t.kind, Why: "There is ice on it."},
		contracts.ActionParams{BreakIceParams: &contracts.BreakIceParams{ItemType: contracts.Slug(item), Source: contracts.WaterSource{BodyID: t.water.BodyID, Cell: cell}}}, o), ""
}

// breaks goes to a frozen water and breaks a hole.
func (m *Mind) breaks(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if last == BreakIce && came == Good {
		return done, "there_is_a_hole"
	}
	if s.Thing == "" {
		near := math.MaxInt
		weigh := func(id, kind string, cm int) {
			if m.Known.Avoid[id] <= m.Tick && (cm < near || cm == near && id < s.Thing) {
				s.Thing, s.Kind, near = id, kind, cm
			}
		}
		for i := range seen {
			if t := &seen[i]; t.iced() {
				weigh(t.id, t.kind, t.cm)
			}
		}
		if s.Thing == "" {
			for id, p := range m.Known.Places { // in any order: the nearest is the nearest
				if strings.HasPrefix(p.Kind, "water.") && m.icedOver(p) {
					weigh(id, p.Kind, distance(o.Self.Transform.Position, p.At))
				}
			}
		}
		if s.Thing == "" {
			return stuck, "no_ice"
		}
	}
	t, how, why := m.reach(o, seen, s, last, came)
	switch {
	case t == nil:
		return how, why
	case t.water != nil && t.water.Hole != nil:
		return done, "there_is_a_hole"
	case !t.iced():
		return stuck, "no_ice"
	}
	return m.breaksOpen(o, seen, s, t)
}

// nearestDraw is the water to draw from: the nearest, but open water before ice.
func (m *Mind) nearestDraw(seen []thing) *thing {
	var best *thing
	far := func(t *thing) int {
		if t.iced() {
			return t.cm + icedFar
		}
		return t.cm
	}
	for i := range seen {
		if t := &seen[i]; t.water != nil && m.Known.Avoid[t.id] <= m.Tick && (best == nil || far(t) < far(best)) {
			best = t
		}
	}
	return best
}

// onIt says that rain or snow falls on it, or that a roof keeps it off.
func onIt(w contracts.FeltWarmth, falls string) string {
	yes := func(b *bool) bool { return b != nil && *b }
	switch {
	case falls == "":
		return ""
	case yes(w.RainedOn):
		return "The " + falls + " falls on you"
	case yes(w.Roofed):
		return "No " + falls + " reaches you here"
	}
	return ""
}
