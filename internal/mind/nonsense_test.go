package mind_test

import (
	"encoding/json/v2"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// The tests here are about models that say what no one expects, and about what
// an independent reviewer found when the thoughts began to lead.

// scripted is a made-up model that has its thoughts in a given order, and the
// last one again and again.
type scripted struct {
	l     *life
	turns []func(q mind.Question) mind.Answer
	n     int
	asked map[mind.Layer]int
	delay contracts.Tick
	draws func(q mind.Question) mind.Answer // what it works out when it begins to paint, carve or build
}

func (s *scripted) think(q mind.Question) (mind.Answer, contracts.Tick) {
	if s.asked == nil {
		s.asked = map[mind.Layer]int{}
	}
	s.asked[q.Layer]++
	if q.Layer == mind.Judgement {
		a := mind.Answer{Judged: map[string]mind.Judged{}}
		for _, j := range q.Judge {
			a.Judged[j.Name] = mind.Judged{Permille: 500}
		}
		return a, 10
	}
	delay := max(s.delay, 50)
	if q.About == mind.Drawing && s.draws != nil {
		return s.draws(q), delay
	}
	if q.About != mind.Musing {
		return mind.Answer{Thought: "Hm."}, delay
	}
	a := s.turns[min(s.n, len(s.turns)-1)](q)
	s.n++
	if a.Thought == "" {
		a.Thought = "Now this."
	}
	return a, delay
}

func script(t *testing.T, carries []contracts.ItemStack, turns ...func(q mind.Question) mind.Answer) *scripted {
	t.Helper()
	s := &scripted{turns: turns}
	s.l = newLife(t, mind.Birth{Seed: 3}, true, s.think)
	slices.SortFunc(carries, func(a, b contracts.ItemStack) int { return strings.Compare(string(a.ItemType), string(b.ItemType)) })
	s.l.carries = carries
	return s
}

func stack(item string, n int64) contracts.ItemStack {
	return contracts.ItemStack{ItemType: contracts.Slug(item), Quantity: n}
}

func steps(w ...mind.Wish) func(mind.Question) mind.Answer {
	return func(mind.Question) mind.Answer { return mind.Answer{Inwards: mind.Inwards{Steps: w}} }
}

func goOn(mind.Question) mind.Answer { return mind.Answer{Inwards: mind.Inwards{KeepOn: true}} }

func heard(q mind.Question, sub string) bool {
	return slices.ContainsFunc(q.Scene.News, func(n string) bool { return strings.Contains(n, sub) })
}

func draws(title, item string, layers ...[]string) *mind.Change {
	return &mind.Change{Do: "start", Title: title, Why: "It wants to.", Blocks: map[string]string{"P": item}, Drawing: layers}
}

func (l *life) standing(item string) []contracts.BlockPos {
	var out []contracts.BlockPos
	for at, is := range l.blocks {
		if is == item {
			out = append(out, at)
		}
	}
	return out
}

// What it has sown is a place of its own and no thing in sight. Whatever a model
// wants to do with it, the mind lives on.
func TestWhatItSowedIsNoThing(t *testing.T) {
	t.Parallel()
	for _, do := range []mind.Deed{mind.DoEat, mind.DoDrink, mind.DoGet, mind.DoFell, mind.DoPickUp, mind.DoFollow, mind.DoRest, mind.DoLook, mind.DoWater} {
		t.Run(string(do), func(t *testing.T) {
			t.Parallel()
			s := script(t, nil,
				steps(mind.Wish{Do: mind.DoPlant, What: "carrot seed"}, mind.Wish{Do: mind.DoExplore, What: "east", Count: 1}),
				func(q mind.Question) mind.Answer {
					m := mark(q.Scene.Remembers, "where you planted")
					if m == "" {
						t.Errorf("it does not remember where it planted: %v", q.Scene.Remembers)
					}
					return steps(mind.Wish{Do: do, What: m})(q)
				}, goOn)
			s.l.over = func() bool { return s.n >= 4 }
			s.l.run(t, 6000)
		})
	}
}

// Whatever it draws, it finds a way out: also when it closes a wall round
// itself, has ended the project, and no thought comes any more.
func TestItGetsOutOfWhatItBuilds(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"finish", "keep", "finish, and no model", "keep, and no model"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			ring := []string{"PPP", "P.P", "PPP"}
			var stood, out contracts.Tick
			var from contracts.Vec3
			var s *scripted
			s = script(t, []contracts.ItemStack{stack("block.plank", 16)},
				func(mind.Question) mind.Answer {
					return mind.Answer{Inwards: mind.Inwards{Project: draws("A ring", "block.plank", ring, ring), Steps: []mind.Wish{{Do: mind.DoBuild}}}}
				},
				func(q mind.Question) mind.Answer {
					a := steps(mind.Wish{Do: mind.DoExplore, What: []string{"north", "east", "south", "west"}[s.n%4], Count: 3})(q)
					if stood == 0 && heard(q, "stands as it was drawn") {
						stood, from = s.l.mind.Tick, s.l.mind.View.Self.Transform.Position
						if strings.HasPrefix(how, "finish") {
							a.Inwards.Project = &mind.Change{Do: "finish"}
						}
					} else if stood == 0 {
						a.Inwards = mind.Inwards{KeepOn: true, Steps: []mind.Wish{{Do: mind.DoBuild}}}
					}
					return a
				})
			s.l.Think = func(q mind.Question) (mind.Answer, contracts.Tick) {
				if stood > 0 && strings.HasSuffix(how, "no model") {
					return mind.Answer{Failed: "off"}, 10
				}
				return s.think(q)
			}
			s.l.over = func() bool {
				if v := s.l.mind.View; stood > 0 && v != nil && abs(v.Self.Transform.Position.X-from.X)+abs(v.Self.Transform.Position.Z-from.Z) > 4 {
					out = s.l.mind.Tick
				}
				return out > 0
			}
			s.l.run(t, 36000)
			if stood == 0 || len(s.l.standing("block.plank")) == 0 {
				t.Fatalf("the ring never stood: %v", s.l.mind.Inner.News)
			}
			t.Logf("out after %.1f min", float64(out-stood)/600)
			if out == 0 || out-stood > 6000 {
				t.Errorf("it stood at %.1f min, and at %.1f min it got out (0: never)", float64(stood)/600, float64(out)/600)
			}
		})
	}
}

// A second storey stands on the first.
func TestARedrawnWallStaysWhereItIs(t *testing.T) {
	t.Parallel()
	row := []string{"PPPP"}
	s := script(t, []contracts.ItemStack{stack("block.plank", 16)},
		func(mind.Question) mind.Answer {
			return mind.Answer{Inwards: mind.Inwards{Project: draws("A wall", "block.plank", row), Steps: []mind.Wish{{Do: mind.DoBuild}}}}
		},
		func(mind.Question) mind.Answer {
			more := draws("A wall", "block.plank", row, row)
			more.Do = "update"
			return mind.Answer{Inwards: mind.Inwards{Project: more, Steps: []mind.Wish{{Do: mind.DoBuild}}}}
		},
		// And with a gap in it: what it laid itself it takes out again.
		func(mind.Question) mind.Answer {
			gap := draws("A wall", "block.plank", []string{"P..P"}, []string{"P..P"})
			gap.Do = "update"
			return mind.Answer{Inwards: mind.Inwards{Project: gap, Steps: []mind.Wish{{Do: mind.DoBuild}}}}
		}, goOn)
	counts := []int{}
	s.l.over = func() bool {
		for len(counts) < s.n-1 {
			counts = append(counts, len(s.l.standing("block.plank")))
		}
		return s.n >= 5
	}
	s.l.run(t, 18000)
	if len(counts) < 3 || counts[0] != 4 || counts[1] != 8 || counts[2] != 4 {
		t.Errorf("of its planks %v stood after each drawing, and it should be 4, 8 and 4", counts)
	}
	for _, at := range s.l.standing("block.plank") {
		if site := *s.l.mind.Inner.Project.Building.Site; at.Z != site.Z || at.X != site.X && at.X != site.X+3 {
			t.Errorf("a plank stands at %v, and its wall at %v", at, site)
		}
	}
}

// What cannot hold is not said to stand.
func TestACloudDoesNotStand(t *testing.T) {
	t.Parallel()
	said := ""
	s := script(t, []contracts.ItemStack{stack("block.plank", 16)},
		func(mind.Question) mind.Answer {
			return mind.Answer{Inwards: mind.Inwards{Project: draws("A cloud", "block.plank", []string{"..", ".."}, []string{"..", ".."}, []string{"PP", "PP"}), Steps: []mind.Wish{{Do: mind.DoBuild}}}}
		},
		func(q mind.Question) mind.Answer { said = strings.Join(q.Scene.News, " "); return goOn(q) })
	s.l.over = func() bool { return said != "" }
	s.l.run(t, 18000)
	if n := len(s.l.standing("block.plank")); n != 0 || strings.Contains(said, "stands as it was drawn") || !strings.Contains(said, "4 of its blocks could not be laid") {
		t.Errorf("%d planks hang in the air, and it heard: %s", n, said)
	}
	for id, p := range s.l.mind.Known.Places {
		if p.Is == "building" {
			t.Errorf("it remembers a building at %s that is not there", id)
		}
	}
}

// It takes no sand from its own wall of sand, also when the project is long over.
func TestItsOwnWallIsNoQuarry(t *testing.T) {
	t.Parallel()
	s := script(t, []contracts.ItemStack{stack("block.sand", 6)},
		func(mind.Question) mind.Answer {
			return mind.Answer{Inwards: mind.Inwards{Project: draws("A wall of sand", "block.sand", []string{"PPP"}, []string{"PPP"}), Steps: []mind.Wish{{Do: mind.DoBuild}}}}
		},
		func(mind.Question) mind.Answer {
			return mind.Answer{Inwards: mind.Inwards{Project: &mind.Change{Do: "finish"}, Steps: []mind.Wish{{Do: mind.DoDig, What: "sand", Count: 4}}}}
		}, goOn)
	s.l.over = func() bool { return s.n >= 4 }
	s.l.run(t, 18000)
	if n := len(s.l.standing("block.sand")); n != 6 {
		t.Errorf("of 6 blocks of its wall %d are left", n)
	}
}

// A kiln that is at work says nothing about other things. They are tried once
// it is free.
func TestABusyKilnSaysNothing(t *testing.T) {
	t.Parallel()
	s := script(t, []contracts.ItemStack{stack("block.sand", 4), stack("material.charcoal", 4), stack("material.twig", 5), stack("material.wet_clay", 2), stack("station.kiln", 1)},
		steps(mind.Wish{Do: mind.DoSetDown, What: "station.kiln"},
			mind.Wish{Do: mind.DoTry, What: "station.kiln", Items: []string{"material.wet_clay", "material.twig"}},
			mind.Wish{Do: mind.DoTry, What: "station.kiln", Items: []string{"block.sand", "material.charcoal"}}), goOn)
	s.l.over = func() bool { return did(s.l, mind.Make, "material.glass") > 0 }
	s.l.run(t, 12000)
	if did(s.l, mind.Make, "block.brick") == 0 || did(s.l, mind.Make, "material.glass") == 0 || s.l.mind.Thinking.Wrong[mind.SmallThought] > 0 {
		t.Errorf("brick %d, glass %d, wrong %v, for nothing %v", did(s.l, mind.Make, "block.brick"), did(s.l, mind.Make, "material.glass"), s.l.mind.Thinking.Wrong, s.l.mind.Known.Bygone)
	}
}

// When it breaks off a long rest for something that cannot be, its body still
// rests. It knows that, and nothing after that fails for it.
func TestItKnowsThatItsBodyIsBusy(t *testing.T) {
	t.Parallel()
	s := script(t, []contracts.ItemStack{stack("block.log", 1), stack("food.berry", 1)},
		steps(mind.Wish{Do: mind.DoRest, Count: 10}),
		steps(mind.Wish{Do: mind.DoWater, What: "north"}, mind.Wish{Do: mind.DoGet, What: "t1"}, mind.Wish{Do: mind.DoExplore, What: "east", Count: 1}, mind.Wish{Do: mind.DoEat, What: "berry"}), goOn)
	s.delay = 150
	s.l.over = func() bool { return s.n >= 4 }
	s.l.run(t, 12000)
	for how, n := range s.l.came {
		if strings.Contains(how, "busy") {
			t.Errorf("%s ×%d", how, n)
		}
	}
}

// The night does not count for how long a step took.
func TestTheNightDoesNotCount(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("lives through a night")
	}
	late := []string{}
	s := script(t, nil, func(q mind.Question) mind.Answer {
		for _, n := range q.Scene.News {
			if strings.Contains(n, "too long") {
				late = append(late, n)
			}
		}
		if len(q.Scene.Next) > 0 {
			return goOn(q)
		}
		return steps(mind.Wish{Do: mind.DoRest, Count: 5}, mind.Wish{Do: mind.DoExplore, Count: 5}, mind.Wish{Do: mind.DoRest, Count: 5})(q)
	})
	s.l.run(t, 13*36000)
	if len(late) > 0 {
		t.Errorf("it heard %q", late)
	}
}

// Its thoughts keep a pace, however short its wishes are: about 36 an hour, and
// a few more when much happens at once. A model costs money each time.
func TestItsThoughtsKeepAPace(t *testing.T) {
	t.Parallel()
	turn, silent := 0, 0
	s := script(t, nil, func(q mind.Question) mind.Answer {
		if q.About != mind.Musing {
			return steps()(q)
		}
		turn++
		if q.Scene.Silent != silent {
			t.Errorf("thought %d: it has been silent for %d thoughts, and is told %d", turn, silent, q.Scene.Silent)
		}
		silent++
		a := steps(mind.Wish{Do: mind.DoExplore, What: []string{"north", "east", "south", "west"}[turn%4], Count: 1})(q)
		a.Inwards.Ponder = "What is all this for?"
		if turn%3 == 0 {
			a.Inwards.Said, silent = "Hello, sea!", 0
		}
		return a
	})
	const hours = 3
	s.l.run(t, hours*36000)
	if n := s.asked[mind.SmallThought]; n > 80*hours+5 || n < 45*hours || s.asked[mind.DeepThought] > 8 {
		t.Errorf("in %d hours it asked for %d small thoughts and %d deep ones", hours, n, s.asked[mind.DeepThought])
	}
}

// It does not hop from foot to foot. Beside the sea, where no water can be drawn,
// it once set out for the same shore hundreds of times.
func TestItGetsSomewhere(t *testing.T) {
	t.Parallel()
	s := script(t, nil, func(q mind.Question) mind.Answer {
		if m := mark(q.Scene.Sees, "sea (water)"); m != "" {
			return steps(mind.Wish{Do: mind.DoGet, What: "material.water", Count: 5}, mind.Wish{Do: mind.DoGet, What: m, Count: 2})(q)
		}
		return steps(mind.Wish{Do: mind.DoExplore, What: "east", Count: 5})(q)
	})
	s.l.run(t, 2*36000)
	row, most, same := 0, 0, ""
	for i, idea := range s.l.ideas {
		walk := string(idea.Verb) + " " + idea.Thing
		if row++; walk != same || idea.Verb != mind.GoTo && idea.Verb != mind.Return || i == 0 {
			row, same = 1, walk
		}
		most = max(most, row)
	}
	if n := len(s.l.ideas); most > 4 || n > 2*900 {
		t.Errorf("in two hours it did %d things, and set out for one place %d times in a row", n, most)
	}
}

// The same answer gives the same mind, also when more than one thing is wrong
// with it.
func TestTwoFaultsInADrawing(t *testing.T) {
	t.Parallel()
	first := ""
	for range 60 {
		m := mind.New()
		if _, err := m.Take(mind.Input{Birth: &mind.Birth{WorldID: "wld_island", CreatureID: "ent_000001", Seed: 1}}); err != nil {
			t.Fatal(err)
		}
		m.Thinking.Asking = &mind.Asking{ID: "req_1", Layer: mind.SmallThought, About: mind.Musing, Names: []string{"block.plank"}}
		c := &mind.Change{Do: "start", Title: "A house", Blocks: map[string]string{"B": "block.brick", "G": "block.glass", "X": "block.moon"}, Drawing: [][]string{{"BGX"}}}
		if _, err := m.Take(mind.Input{Answer: &mind.Answer{ID: "req_1", Thought: "A house!", Inwards: mind.Inwards{Project: c}}}); err != nil {
			t.Fatal(err)
		}
		if raw := save(t, m); first == "" {
			first = raw
		} else if raw != first {
			t.Fatal("the same inputs gave another mind")
		}
	}
}

// Whatever a model says, the mind lives on, its panel keeps to its contract, and
// its record, lived again with a save and a load now and then, is the same life.
func TestWhateverAModelSays(t *testing.T) {
	t.Parallel()
	deeds := []mind.Deed{mind.DoGo, mind.DoExplore, mind.DoLook, mind.DoWatch, mind.DoFollow, mind.DoEat, mind.DoDrink, mind.DoGet, mind.DoDig, mind.DoFell, mind.DoBuild, mind.DoSetDown, mind.DoPickUp, mind.DoPlant, mind.DoWater, mind.DoMake, mind.DoTry, mind.DoRest, "fly"}
	odd := []string{"", "north", "southwest", "t99", "p0", "block.*", "kiln", "ground.sand", "sand", "<img src=x onerror=alert(1)>", "\u202eabc", "ground.", "block.", "the oak", "station.kiln", "material.water", "water", "🦊🦊", strings.Repeat("x", 480)}
	for seed := range uint64(8) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(seed, 99))
			var l *life
			var said []string
			var lastSteps []mind.Wish
			pick := func(q mind.Question) string {
				var pool []string
				for _, lines := range [][]string{q.Scene.Sees, q.Scene.Remembers} {
					for _, line := range lines {
						m, _, _ := strings.Cut(line, " ")
						pool = append(pool, m)
					}
				}
				if a := l.mind.Thinking.Asking; a != nil {
					pool = append(pool, a.Names...)
				}
				if r.IntN(8) == 0 || len(pool) == 0 {
					return odd[r.IntN(len(odd))]
				}
				return pool[r.IntN(len(pool))]
			}
			think := func(q mind.Question) (mind.Answer, contracts.Tick) {
				a := mind.Answer{Micros: 100}
				if q.Layer == mind.Judgement {
					a.Judged = map[string]mind.Judged{}
					for _, j := range q.Judge {
						a.Judged[j.Name] = mind.Judged{Permille: r.IntN(1001)}
					}
					return a, contracts.Tick(r.IntN(40))
				}
				if r.IntN(12) == 0 {
					return mind.Answer{Failed: []string{"off", "late", "unusable", "refused", "busy", "error"}[r.IntN(6)], Micros: int64(r.IntN(2))}, contracts.Tick(r.IntN(100))
				}
				a.Thought = "Thought " + odd[r.IntN(len(odd))]
				in := &a.Inwards
				in.KeepOn, in.Said, in.Mood, in.Name = r.IntN(4) == 0, odd[r.IntN(len(odd))], odd[r.IntN(len(odd))], odd[r.IntN(len(odd))]
				in.Remember, in.Ponder = odd[r.IntN(len(odd))], odd[r.IntN(len(odd))]
				for range r.IntN(9) {
					in.Memos = append(in.Memos, odd[r.IntN(len(odd))])
				}
				for range r.IntN(9) {
					w := mind.Wish{Do: deeds[r.IntN(len(deeds))], What: pick(q), Count: []int64{0, 1, 2, 5, 1000}[r.IntN(5)]}
					for range r.IntN(5) {
						w.Items = append(w.Items, pick(q))
					}
					in.Steps = append(in.Steps, w)
				}
				lastSteps = in.Steps
				if r.IntN(6) == 0 {
					c := &mind.Change{Do: []string{"start", "update", "finish", "drop", "start"}[r.IntN(5)], Title: []string{"kiln", "station.kiln", "water.pond", "A house. Mine", "", "food.berry", "🦊"}[r.IntN(7)], Why: "x"}
					for range r.IntN(11) {
						c.Steps = append(c.Steps, mind.Milestone{Text: odd[r.IntN(len(odd))], Done: r.IntN(2) == 0})
					}
					if r.IntN(3) > 0 {
						blocks := []string{"block.dirt", "block.log", "block.sand", "block.plank", "block.stone", "block.nothing"}
						c.Blocks = map[string]string{"A": blocks[r.IntN(6)], "B": blocks[r.IntN(6)]}
						for range r.IntN(7) {
							var layer []string
							for range r.IntN(12) {
								row := ""
								for range r.IntN(12) {
									row += []string{"A", ".", " ", "B", "."}[r.IntN(5)]
								}
								layer = append(layer, row)
							}
							c.Drawing = append(c.Drawing, layer)
						}
					}
					in.Project = c
				}
				for range r.IntN(4) {
					a.Guesses = append(a.Guesses, mind.Guess{Says: []mind.Saying{mind.Food, mind.NotFood, mind.Gives, mind.Together, mind.Returns, "x"}[r.IntN(6)], Kind: pick(q), Items: []string{pick(q), pick(q)}[:r.IntN(3)]})
				}
				return a, contracts.Tick(r.IntN(80))
			}
			l = newLife(t, mind.Birth{Seed: seed}, true, think)
			l.Write = func(in mind.Input) error {
				raw, err := json.Marshal(in, json.Deterministic(true))
				if err != nil {
					return err
				}
				var as mind.Input
				if err := json.Unmarshal(raw, &as); err != nil {
					return err
				}
				l.inputs = append(l.inputs, as) // as the journal has it
				return nil
			}
			checked := 0
			l.over = func() bool {
				if l.mind.Tick%50 == 0 {
					p := l.mind.Panel()
					p.Models = contracts.PanelModels{On: true}
					if _, err := contracts.Encode(p); err != nil && len(said) < 5 {
						said = append(said, fmt.Sprintf("panel at %d: %v", l.mind.Tick, err))
					}
					checked++
				}
				return false
			}
			defer func() {
				if e := recover(); e != nil {
					t.Errorf("it died of %v after %d inputs, with the last steps %+v", e, len(l.inputs), lastSteps)
				}
			}()
			l.run(t, 2*36000)
			for how, n := range l.came {
				if strings.Contains(how, "busy") {
					t.Errorf("%s ×%d", how, n)
				}
			}
			for _, s := range said {
				t.Errorf("%s", s)
			}
			// Lived again, and with a save and a load now and then.
			whole, cut := mind.New(), mind.New()
			for i, in := range l.inputs {
				raw, err := json.Marshal(in, json.Deterministic(true))
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range []*mind.Mind{whole, cut} {
					var own mind.Input
					if err := json.Unmarshal(raw, &own); err != nil {
						t.Fatal(err)
					}
					if _, err := m.Take(own); err != nil {
						t.Fatal(err)
					}
				}
				if i%211 == 210 {
					a, b := save(t, whole), save(t, cut)
					if a != b {
						at := 0
						for at < min(len(a), len(b)) && a[at] == b[at] {
							at++
						}
						t.Errorf("input %d: a restart changed it: ...%q against ...%q", i, a[max(0, at-120):min(len(a), at+60)], b[max(0, at-120):min(len(b), at+60)])
						return
					}
					again, err := mind.Load([]byte(b))
					if err != nil {
						t.Fatal(err)
					}
					cut = again
				}
			}
			if a, b := save(t, whole), save(t, l.mind); a != b {
				at := 0
				for at < min(len(a), len(b)) && a[at] == b[at] {
					at++
				}
				t.Errorf("lived again it is another mind: ...%q against ...%q", a[max(0, at-300):min(len(a), at+200)], b[max(0, at-300):min(len(b), at+200)])
			}
			bad := map[string]int{}
			for how, n := range l.came {
				if strings.Contains(how, "rejected") && !strings.Contains(how, "path_not_found") && !strings.Contains(how, "unknown_target") {
					bad[how] = n
				}
			}
			t.Logf("%d inputs, %d panels, %v asked, walled %d, places %d squares %d, refused %v", len(l.inputs), checked, l.mind.Thinking.Asked, l.mind.Known.Walled, len(l.mind.Known.Places), len(l.been), bad)
		})
	}
}

// It can shut itself in with furniture as well as with walls. Then it picks up
// what is in its way.
func TestItGetsOutOfItsFurniture(t *testing.T) {
	t.Parallel()
	all := []string{"furniture.table", "furniture.shelf", "furniture.sundial", "furniture.telescope", "furniture.bell", "furniture.scarecrow", "furniture.flag", "furniture.birdhouse", "furniture.chair", "furniture.vase", "furniture.wind_chime"}
	var carries []contracts.ItemStack
	var down []mind.Wish
	for _, f := range all {
		carries = append(carries, stack(f, 1))
	}
	for range 3 {
		for _, f := range all {
			down = append(down, mind.Wish{Do: mind.DoSetDown, What: f})
		}
	}
	for _, seed := range []uint64{3, 5, 8} {
		s := script(t, carries, steps(down[:12]...), steps(append(down[:0:0], mind.Wish{Do: mind.DoExplore, What: "south", Count: 3})...), goOn)
		s.l = newLife(t, mind.Birth{Seed: seed}, true, s.think)
		s.l.carries = carries
		s.l.run(t, 30_000)
		if s.l.path < 60 {
			t.Errorf("creature %d went only %.0f m in fifty minutes: %s", seed, s.l.path, verbs(s.l))
		}
	}
}

// It can mean something that it has seen and that is not in sight now.
func TestItMeansWhatItRemembers(t *testing.T) {
	t.Parallel()
	kind, news := "", ""
	s := script(t, nil, steps(mind.Wish{Do: mind.DoExplore, What: "east", Count: 4}), steps(mind.Wish{Do: mind.DoExplore, What: "south", Count: 3}),
		func(q mind.Question) mind.Answer {
			return mind.Answer{Inwards: mind.Inwards{Steps: []mind.Wish{{Do: mind.DoLook, What: kind}, {Do: mind.DoLook, What: "the unicorns"}}}}
		},
		func(q mind.Question) mind.Answer { news += strings.Join(q.Scene.News, "\n"); return goOn(q) })
	s.l.over = func() bool {
		if s.n == 2 && s.l.mind.View != nil {
			// Something that it has seen standing, and does not see now.
			sight := map[string]bool{}
			for _, o := range s.l.mind.View.Scenery {
				sight[string(o.Kind)] = true
				if o.Looks != nil {
					_, name, _ := strings.Cut(string(*o.Looks), ".")
					sight["scenery."+name] = true
				}
			}
			kind = ""
			for _, p := range s.l.mind.Known.Places {
				name, ok := strings.CutPrefix(p.Kind, "scenery.")
				if ok && !sight[p.Kind] && !strings.ContainsAny(name, "_.") && !slices.Contains([]string{"round", "apple", "plum"}, name) && (kind == "" || name < kind) {
					kind = name
				}
			}
		}
		return s.n >= 6
	}
	s.l.run(t, 30_000)
	if kind == "" {
		t.Skip("it saw all that it knows")
	}
	if strings.Contains(news, "look at "+kind+", but you do not know") || !strings.Contains(news, "look at the unicorns, but you do not know what that is") {
		t.Errorf("it wanted to look at %q and heard %s", kind, news)
	}
}

// It can look at the sky, at the ground and in a direction, though none of
// these is a thing.
func TestItLooksAtWhatIsNoThing(t *testing.T) {
	t.Parallel()
	news := ""
	s := script(t, nil, steps(mind.Wish{Do: mind.DoLook, What: "the sky"}, mind.Wish{Do: mind.DoWatch, What: "stars", Count: 2}, mind.Wish{Do: mind.DoLook, What: "north"}, mind.Wish{Do: mind.DoLook, What: "ground.grass"}, mind.Wish{Do: mind.DoGo, What: "ground.grass"}, mind.Wish{Do: mind.DoLook, What: "the unicorn"}),
		func(q mind.Question) mind.Answer { news += strings.Join(q.Scene.News, "\n"); return goOn(q) })
	s.l.over = func() bool { return s.n >= 4 }
	s.l.run(t, 6000)
	for _, want := range []string{"look at the sky: done", "watch the sky: done", "explore to the north: done", "look at the grass: done", "go to the grass: done", "look at the unicorn, but you do not know what that is"} {
		if !strings.Contains(news, want) {
			t.Errorf("it was not told %q: %s", want, news)
		}
	}
	if s.l.came["wait completed"] < 4 {
		t.Errorf("%s: %v", verbs(s.l), s.l.came)
	}
}
