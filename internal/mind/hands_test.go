package mind_test

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// goal is something a made-up model wants until it is reached.
type goal struct {
	name string
	// want is what it asks for in the moment it is told of.
	want func(s *mind.Scene) []mind.Wish
	done func(l *life) bool
	most int // thoughts it may take
}

// willed is a made-up model that wants one goal after the other.
type willed struct {
	l     *life
	goals []goal
	at    int
	tries int
	log   func(string, ...any)
	fails []string
	took  map[string]contracts.Tick
	from  contracts.Tick
	draw  *mind.Change
}

func (w *willed) think(q mind.Question) (mind.Answer, contracts.Tick) {
	a := mind.Answer{Micros: 100}
	if q.Layer == mind.Judgement {
		a.Judged = map[string]mind.Judged{}
		for _, j := range q.Judge {
			a.Judged[j.Name] = mind.Judged{Permille: 500}
		}
		return a, 10
	}
	a.Thought = "Now this."
	if q.About != mind.Musing {
		return a, 50
	}
	for w.at < len(w.goals) {
		g := w.goals[w.at]
		if g.done(w.l) {
			w.log("%6.1f min  reached: %s, in %d thoughts", float64(w.l.mind.Tick)/600, g.name, w.tries)
			w.took[g.name] = w.l.mind.Tick - w.from
		} else if w.tries >= g.most {
			w.log("%6.1f min  NOT reached: %s; %v; pack %v; ground %v", float64(w.l.mind.Tick)/600, g.name, q.Scene.News, q.Scene.Holds, q.Scene.Ground)
			w.fails = append(w.fails, g.name)
		} else {
			break
		}
		w.at, w.tries, w.from = w.at+1, 0, w.l.mind.Tick
	}
	if w.at == len(w.goals) {
		return a, 30
	}
	if len(q.Scene.Next) > 0 {
		a.Inwards.KeepOn = true
		return a, 30
	}
	g := w.goals[w.at]
	w.tries++
	a.Inwards.Steps = g.want(q.Scene)
	if g.name == "a small building" && w.tries == 1 {
		a.Inwards.Project = w.draw
	}
	w.log("%6.1f min  %s: %v <- %v", float64(w.l.mind.Tick)/600, g.name, a.Inwards.Steps, q.Scene.News)
	return a, 30
}

// mark finds the first line that has all the words, and returns its mark.
func mark(lines []string, words ...string) string {
	for _, line := range lines {
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(line, w) }) {
			m, _, _ := strings.Cut(line, " ")
			return m
		}
	}
	return ""
}

var number = regexp.MustCompile(`^\d+`)

func carries(s *mind.Scene, item string) int {
	for _, h := range s.Holds {
		if n, name, _ := strings.Cut(h, " "); name == item {
			var count int
			fmt.Sscan(n, &count)
			return count
		}
	}
	return 0
}

func has(l *life, item string) int64 {
	if l.mind.View == nil || l.mind.View.Self.Inventory == nil {
		return 0
	}
	n := int64(0)
	for _, i := range l.mind.View.Self.Inventory.Items {
		if string(i.ItemType) == item {
			n += i.Quantity
		}
	}
	return n
}

// did counts what it did, by verb and kind.
func did(l *life, verb mind.Verb, kind string) int {
	n := 0
	for name, k := range l.mind.Known.Kinds {
		if kind == "" || name == kind {
			n += k.Well[verb]
		}
	}
	return n
}

func explore(way string) []mind.Wish { return []mind.Wish{{Do: mind.DoExplore, What: way, Count: 2}} }

// Proof 14: the hands can do everything the world offers. A made-up model
// wants each deed in turn, on the real island.
func TestItsHandsCanDoIt(t *testing.T) {
	t.Parallel()
	for _, seed := range []uint64{3, 5, 8, 13} {
		t.Run(fmt.Sprint("creature ", seed), func(t *testing.T) {
			t.Parallel()
			itsHandsCanDoIt(t, seed)
		})
	}
}

func itsHandsCanDoIt(t *testing.T, seed uint64) {
	// It looks round in ever wider circles, and does not try the same twice when
	// it has just failed.
	n := 0
	search := func() []mind.Wish {
		n++
		return []mind.Wish{{Do: mind.DoExplore, What: []string{"", "east", "", "south", "", "west", "", "north"}[n%8], Count: int64(2 + n/8)}}
	}
	failed := func(s *mind.Scene) bool {
		return slices.ContainsFunc(s.News, func(n string) bool { return strings.Contains(n, "did not work") })
	}
	seeing := func(words []string, then func(mark string) []mind.Wish) func(*mind.Scene) []mind.Wish {
		return func(s *mind.Scene) []mind.Wish {
			for _, lines := range [][]string{s.Sees, s.Remembers} {
				if m := mark(lines, words...); m != "" && !failed(s) {
					return then(m)
				}
			}
			return search()
		}
	}
	ground := func(name string, count int64) func(*mind.Scene) []mind.Wish {
		return func(s *mind.Scene) []mind.Wish {
			if !failed(s) && slices.ContainsFunc(s.Ground, func(g string) bool { return strings.HasPrefix(g, name+",") }) {
				return []mind.Wish{{Do: mind.DoDig, What: name, Count: count}}
			}
			return search()
		}
	}
	// Young trees give saplings, and those are twigs.
	twigs := func(want int64) func(*mind.Scene) []mind.Wish {
		return func(s *mind.Scene) []mind.Wish {
			if carries(s, "material.sapling") >= int(want+1)/2 {
				return []mind.Wish{{Do: mind.DoMake, What: "material.twig", Count: want}}
			}
			return seeing([]string{"small", "young"}, func(m string) []mind.Wish { return []mind.Wish{{Do: mind.DoFell, What: m}} })(s)
		}
	}
	simply := func(all ...mind.Wish) func(*mind.Scene) []mind.Wish {
		return func(*mind.Scene) []mind.Wish { return all }
	}
	w := &willed{took: map[string]contracts.Tick{}, log: func(string, ...any) {}}
	if os.Getenv("MIND_LOG") != "" {
		w.log = t.Logf
	}
	w.draw = &mind.Change{Do: "start", Title: "A small shelter", Why: "To try it.", Steps: []mind.Milestone{{Text: "lay the blocks"}}, Blocks: map[string]string{"P": "block.plank"},
		Drawing: [][]string{{"PPPP", "P..P", "P..P", "PP.P"}, {"PPPP", "P..P", "P..P", "PP.P"}, {"PPPP", "P..P", "P..P", "PP.P"}, {"PPPP", "P..P", "P..P", "PP.P"}, {"PPPP", "PPPP", "PPPP", "PPPP"}}}
	w.goals = []goal{
		{"plant a seed", simply(mind.Wish{Do: mind.DoPlant, What: "carrot seed", Count: 1}), func(l *life) bool { return did(l, mind.Plant, "seed.carrot") > 0 }, 3},
		{"draw water", simply(mind.Wish{Do: mind.DoGet, What: "material.water", Count: 2}), func(l *life) bool { return has(l, "material.water") >= 2 }, 3},
		{"water it", func(s *mind.Scene) []mind.Wish {
			return []mind.Wish{{Do: mind.DoWater, What: mark(s.Remembers, "where you planted")}}
		}, func(l *life) bool { return did(l, mind.Water, "") > 0 }, 3},
		{"eat a berry", simply(mind.Wish{Do: mind.DoEat, What: "berry"}), func(l *life) bool { return did(l, mind.Eat, "material.berry") > 0 }, 2},
		{"drink from the pond", seeing([]string{"(water)", "pool"}, func(m string) []mind.Wish { return []mind.Wish{{Do: mind.DoDrink, What: m}} }), func(l *life) bool { return did(l, mind.Drink, "") > 0 }, 20},
		{"take something from one plant", seeing([]string{"to take"}, func(m string) []mind.Wish { return []mind.Wish{{Do: mind.DoGet, What: m}} }), func(l *life) bool { return did(l, mind.Gather, "") > 0 }, 10},
		{"look at something", seeing([]string{"new to you"}, func(m string) []mind.Wish { return []mind.Wish{{Do: mind.DoLook, What: m}} }), func(l *life) bool { return did(l, mind.GoTo, "") > 0 }, 6},
		{"follow an animal", seeing([]string{"animal"}, func(m string) []mind.Wish { return []mind.Wish{{Do: mind.DoFollow, What: m, Count: 2}} }), func(l *life) bool {
			return slices.ContainsFunc(l.ideas, func(i mind.Idea) bool { return i.Verb == mind.Follow })
		}, 40},
		{"rest", simply(mind.Wish{Do: mind.DoRest, Count: 1}), func(l *life) bool { return l.mind.Known.Rested > w.from }, 2},
		{"fell a tree", seeing([]string{"pine"}, func(m string) []mind.Wish { return []mind.Wish{{Do: mind.DoFell, What: m}} }), func(l *life) bool { return has(l, "block.log") >= 3 }, 30},
		{"make planks", simply(mind.Wish{Do: mind.DoMake, What: "block.plank", Count: 8}), func(l *life) bool { return has(l, "block.plank") >= 8 }, 3},
		{"dig stone", ground("stone", 6), func(l *life) bool { return has(l, "block.stone") >= 6 }, 40},
		{"get twigs", twigs(1), func(l *life) bool { return has(l, "material.twig") >= 1 }, 30},
		{"make a knife", simply(mind.Wish{Do: mind.DoTry, Items: []string{"block.stone", "material.twig"}}), func(l *life) bool { return has(l, "tool.knife") > 0 }, 3},
		{"make a workbench", simply(mind.Wish{Do: mind.DoMake, What: "station.workbench"}), func(l *life) bool { return did(l, mind.Make, "station.workbench") > 0 }, 3},
		{"set it down", simply(mind.Wish{Do: mind.DoSetDown, What: "station.workbench"}), func(l *life) bool { return did(l, mind.SetDown, "station.workbench") > 0 }, 4},
		{"make a spade at the workbench", simply(mind.Wish{Do: mind.DoTry, What: "station.workbench", Items: []string{"block.stone", "block.plank"}}), func(l *life) bool { return has(l, "tool.spade") > 0 }, 5},
		{"make a stool", func(s *mind.Scene) []mind.Wish {
			if slices.ContainsFunc(s.Offers, func(o string) bool { return strings.HasPrefix(o, "furniture.stool ") }) {
				return []mind.Wish{{Do: mind.DoMake, What: "furniture.stool"}}
			}
			// Eight things come of planks and twigs, and it makes each of them once.
			// They fill its pack, so it sets some of them down.
			if len(s.Holds) >= 14 {
				for _, h := range s.Holds {
					if _, item, _ := strings.Cut(h, " "); strings.HasPrefix(item, "furniture.") {
						return []mind.Wish{{Do: mind.DoSetDown, What: item}}
					}
				}
			}
			if carries(s, "material.twig") < 2 {
				return twigs(2)(s)
			}
			return []mind.Wish{{Do: mind.DoTry, What: "station.workbench", Items: []string{"block.plank", "material.twig"}}}
		}, func(l *life) bool { return has(l, "furniture.stool") > 0 }, 50},
		{"set it down too", simply(mind.Wish{Do: mind.DoSetDown, What: "furniture.stool"}), func(l *life) bool { return did(l, mind.SetDown, "furniture.stool") > 0 }, 3},
		{"sit on it", seeing([]string{"stool"}, func(m string) []mind.Wish { return []mind.Wish{{Do: mind.DoRest, What: m, Count: 1}} }), func(l *life) bool { return l.mind.Known.Rested > w.from }, 3},
		{"pick it up again", seeing([]string{"stool"}, func(m string) []mind.Wish { return []mind.Wish{{Do: mind.DoPickUp, What: m}} }), func(l *life) bool { return did(l, mind.PickUp, "") > 0 }, 3},
		{"empty its pack", func(s *mind.Scene) []mind.Wish {
			// All that it made of planks and twigs fills it.
			var out []mind.Wish
			for _, h := range s.Holds {
				if _, item, _ := strings.Cut(h, " "); strings.HasPrefix(item, "furniture.") || item == "station.loom" {
					out = append(out, mind.Wish{Do: mind.DoSetDown, What: item})
				}
			}
			return append(out, mind.Wish{Do: mind.DoExplore, Count: 1})
		}, func(l *life) bool { return l.mind.View != nil && len(l.mind.View.Self.Inventory.Items) <= 11 }, 8},
		{"dig clay", func(s *mind.Scene) []mind.Wish {
			// The clay lies south of the cottage, 28 m from where it woke. This is a
			// test of its hands, and not of whether it finds that.
			if w.tries > 1 && w.l.mind.View != nil && !slices.ContainsFunc(s.Ground, func(g string) bool { return strings.HasPrefix(g, "clay,") }) {
				from := w.l.mind.View.Self.Transform.Position
				way := ""
				if from.Z > 34 {
					way = "north"
				} else if from.Z < 22 {
					way = "south"
				}
				if from.X > 13 {
					way += "west"
				} else if from.X < 1 {
					way += "east"
				}
				return []mind.Wish{{Do: mind.DoExplore, What: way, Count: 1}}
			}
			return ground("clay", 6)(s)
		}, func(l *life) bool { return has(l, "block.clay") >= 6 }, 40},
		{"make a kiln", simply(mind.Wish{Do: mind.DoTry, What: "station.workbench", Items: []string{"block.stone", "block.clay"}}), func(l *life) bool { return did(l, mind.Make, "station.kiln") > 0 }, 5},
		{"set the kiln down", simply(mind.Wish{Do: mind.DoSetDown, What: "station.kiln"}), func(l *life) bool { return did(l, mind.SetDown, "station.kiln") > 0 }, 4},
		{"wet clay", simply(mind.Wish{Do: mind.DoTry, Items: []string{"block.clay", "material.water"}}), func(l *life) bool { return did(l, mind.Make, "material.wet_clay") > 0 }, 4},
		{"get more twigs", twigs(4), func(l *life) bool { return has(l, "material.twig") >= 4 }, 30},
		{"fire a brick", func(s *mind.Scene) []mind.Wish {
			if len(s.Making) > 0 {
				return []mind.Wish{{Do: mind.DoGet, What: "block.brick"}}
			}
			return []mind.Wish{{Do: mind.DoTry, What: "station.kiln", Items: []string{"material.wet_clay", "material.twig"}}}
		}, func(l *life) bool { return has(l, "block.brick") > 0 }, 6},
		{"a small building", simply(mind.Wish{Do: mind.DoBuild}), func(l *life) bool { return stands(l) }, 6},
	}
	l := newLife(t, mind.Birth{Seed: seed}, true, w.think)
	w.l = l
	// This is a test of its hands. It takes no breaks.
	l.over = func() bool {
		l.mind.Inner.Break = 1 << 40
		return w.at == len(w.goals) || os.Getenv("MIND_LOG") != "" && len(w.fails) > 2
	}
	l.run(t, 11*36000)
	if os.Getenv("MIND_LOG") == "2" {
		n := 0
		for _, in := range l.inputs {
			if in.Reply == nil || in.Reply.MindSeen == nil {
				continue
			}
			o := in.Reply.MindSeen.Observation
			if n++; o.Tick > 10*600 && (n%40 == 0 || o.Tick > 20180 && o.Tick < 20260) {
				up := []string{}
				for _, b := range o.Blocks.Nearby {
					if b.B.Y >= o.Blocks.Cell.Y {
						up = append(up, fmt.Sprintf("%d,%d,%d", b.B.X-o.Blocks.Cell.X, b.B.Y-o.Blocks.Cell.Y, b.B.Z-o.Blocks.Cell.Z))
					}
				}
				t.Logf("seen %.1f at %v cell %v above ground: %v", float64(o.Tick)/600, o.Self.Transform.Position, o.Blocks.Cell, up)
			}
		}
		if p := l.mind.Inner.Project; p != nil && p.Building.Site != nil {
			grid := map[contracts.BlockPos]string{}
			for _, in := range l.inputs {
				if in.Reply != nil && in.Reply.MindSeen != nil {
					for _, b := range in.Reply.MindSeen.Observation.Blocks.Nearby {
						grid[b.B] = string(b.Material)[:1]
					}
				}
			}
			at := *p.Building.Site
			for y := at.Y + 5; y >= at.Y-3; y-- {
				for z := at.Z - 3; z < at.Z+7; z++ {
					row := ""
					for x := at.X - 3; x < at.X+7; x++ {
						c := grid[contracts.BlockPos{X: x, Y: y, Z: z}]
						if c == "" {
							c = "."
						}
						row += c
					}
					t.Logf("grid y%+d z%+d %s", y-at.Y, z-at.Z, row)
				}
			}
		}
		if p := l.mind.Inner.Project; p != nil {
			t.Logf("building at %v: %s", p.Building.Site, p.Building.Laid)
		}
	}
	if os.Getenv("MIND_LOG") != "" {
		for i, idea := range l.ideas {
			t.Logf("deed %6.1f min  %-10s %-26s %-28s layer %d  %s  %s", float64(l.since[i])/600, idea.Verb, idea.Kind, idea.Thing, idea.Layer, l.ended[l.commands[i].CommandID], idea.Why)
		}
	}
	t.Logf("%d thoughts asked, ended %v", l.mind.Thinking.Asked, l.came)
	for name, ticks := range w.took {
		t.Logf("%-32s %5.1f min", name, float64(ticks)/600)
	}
	if w.at < len(w.goals) {
		w.fails = append(w.fails, "and what came after "+w.goals[w.at].name)
	}
	for _, f := range w.fails {
		t.Errorf("not done: %s", f)
	}
	if t.Failed() {
		return
	}
	// The world has the building as it was drawn, every block of it, and nothing
	// where the drawing has a room.
	b := l.mind.Inner.Project.Building
	for y, layer := range b.Layers {
		for z, row := range layer {
			for x, mark := range row {
				at := contracts.BlockPos{X: b.Site.X + int64(x), Y: b.Site.Y + int64(y), Z: b.Site.Z + int64(z)}
				switch is := l.blocks[at]; {
				case mark == '.' && is != "" && is != "block.air":
					t.Errorf("%s stands in the room at %v", is, at)
				case mark != '.' && is != b.Blocks[string(mark)]:
					t.Errorf("the block at %d,%d,%d is missing", x, y, z)
				}
			}
		}
	}
}

func stands(l *life) bool {
	p := l.mind.Inner.Project
	if p == nil || p.Building == nil || p.Building.Site == nil {
		return false
	}
	for _, place := range l.mind.Known.Places {
		if place.Own && place.Is == "building" {
			return true
		}
	}
	return false
}
