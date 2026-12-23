package mind_test

import (
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// The tests here are about what an independent reviewer found when the creature
// had learned to build high, to make things of its own and to write letters.

func startsBuilding(title string, blocks map[string]string, layers [][]string) func(mind.Question) mind.Answer {
	return func(mind.Question) mind.Answer {
		return mind.Answer{Inwards: mind.Inwards{Project: &mind.Change{Do: "start", Title: title, Why: "It wants one.", Blocks: blocks, Drawing: layers}, Steps: []mind.Wish{{Do: mind.DoBuild}}}}
	}
}

// Whatever comes to its mind while it is up on its pile, it comes down first, and
// then goes where it wants to.
func TestItComesDownWhateverItThinks(t *testing.T) {
	t.Parallel()
	s := script(t, pack(stack("block.plank", 120)),
		startsBuilding("A mast", map[string]string{"P": "block.plank"}, repeat(12, "P")),
		steps(mind.Wish{Do: mind.DoExplore, What: "west", Count: 2}))
	s.delay = 5
	high := 0
	s.l.over = func() bool {
		high = max(high, len(s.l.mind.Known.Scaffold))
		return high > 0 && len(s.l.mind.Known.Scaffold) == 0 && s.l.wandered() >= 3
	}
	s.l.run(t, 9000)
	if high < 2 || len(s.l.mind.Known.Scaffold) != 0 || s.l.wandered() < 3 {
		t.Errorf("it was %d blocks up, stands on %d, and got away %d times", high, len(s.l.mind.Known.Scaffold), s.l.wandered())
	}
}

// wandered counts the walks that led somewhere.
func (l *life) wandered() int {
	n := 0
	for i, idea := range l.ideas {
		if idea.Verb == mind.Wander && strings.HasSuffix(l.ended[l.commands[i].CommandID], "completed") {
			n++
		}
	}
	return n
}

// What cannot hold it gives up soon, and solid things it finishes. Only the
// very middle of something solid and seven blocks wide is out of its reach.
func TestItDoesNotTryForEver(t *testing.T) {
	t.Parallel()
	stair := func(n int) [][]string {
		var out [][]string
		for y := range n {
			var layer []string
			for z := range n {
				if z < y {
					layer = append(layer, strings.Repeat(".", n))
				} else {
					layer = append(layer, strings.Repeat("P", n))
				}
			}
			out = append(out, layer)
		}
		return out
	}
	floating := append(repeat(6, "P..."), []string{"P..P"})
	for name, tc := range map[string]struct {
		drawing [][]string
		most    int // actions
		missing int
	}{
		"a floating block": {floating, 250, 1},
		"a stair":          {stair(5), 400, 0},
		"a big stair":      {stair(7), 1000, 2},
		"a solid block":    {repeat(5, "PPPPP", "PPPPP", "PPPPP"), 400, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			said := ""
			s := script(t, pack(stack("block.plank", 256)), startsBuilding(name, map[string]string{"P": "block.plank"}, tc.drawing),
				func(q mind.Question) mind.Answer {
					if heard(q, "build") {
						said = strings.Join(q.Scene.News, " ")
					}
					return goOn(q)
				})
			s.l.over = func() bool { return said != "" }
			s.l.run(t, 60000)
			laid, all := s.l.mind.Inner.Project.Building.Done()
			t.Logf("%d of %d blocks after %.1f minutes and %d actions", laid, all, float64(s.l.mind.Tick)/600, len(s.l.ideas))
			if len(s.l.ideas) > tc.most || len(s.l.mind.Known.Scaffold) != 0 || all-laid != tc.missing || strings.Contains(said, "stands as it was drawn") != (tc.missing == 0) {
				t.Errorf("after %d actions, on a pile of %d, it heard: %s", len(s.l.ideas), len(s.l.mind.Known.Scaffold), said)
			}
		})
	}
}

// A drawing is paid for. It asks for one only when it stands before what it is
// going to paint, and keeps it when it has the same idea again.
func TestADrawingIsNotWasted(t *testing.T) {
	t.Parallel()
	owl := says(mind.DoPaint, func(in *mind.Inwards) { in.Work = &mind.Piece{Title: "An owl", Words: "Asleep."} })
	drawings := func(carries []contracts.ItemStack, ticks contracts.Tick) (asked int, s *scripted) {
		s = script(t, carries, owl)
		s.draws = func(mind.Question) mind.Answer {
			asked++
			return mind.Answer{Thought: "There.", Inwards: mind.Inwards{Work: &mind.Piece{Picture: []string{"nn", "nn"}}}}
		}
		s.l.run(t, ticks)
		return asked, s
	}
	if asked, _ := drawings(nil, 9000); asked != 0 {
		t.Errorf("without an easel it asked for %d drawings", asked)
	}
	asked, s := drawings([]contracts.ItemStack{stack("furniture.easel", 1)}, 9000)
	if asked == 0 || asked > len(s.l.events)+1 {
		t.Errorf("it asked for %d drawings and painted %d pictures", asked, len(s.l.events))
	}
}

// What happened while it was about to draw, its next thought still hears.
func TestADrawingKeepsTheNews(t *testing.T) {
	t.Parallel()
	news, drawn := "", false
	s := script(t, []contracts.ItemStack{stack("furniture.easel", 1)},
		says(mind.DoPaint, func(in *mind.Inwards) { in.Work = &mind.Piece{Words: "Rain."} }),
		func(q mind.Question) mind.Answer { news = strings.Join(q.Scene.News, " "); return goOn(q) })
	s.draws = func(q mind.Question) mind.Answer {
		drawn = true
		return mind.Answer{Thought: "There.", Inwards: mind.Inwards{Work: &mind.Piece{Picture: []string{"cb"}}}}
	}
	s.l.visits = map[contracts.Tick][]contracts.NewLetter{70: letterFrom("Jo", "Hello")}
	s.l.over = func() bool { return news != "" }
	s.l.run(t, 6000)
	if !drawn || !strings.Contains(news, "bell of the letter box rings") {
		t.Errorf("drawn %t, and then it heard: %s", drawn, news)
	}
}

// On another island the bed that it had set down is not there. It sees that once.
func TestAnOldBedIsForgotten(t *testing.T) {
	t.Parallel()
	s := script(t, nil, func(q mind.Question) mind.Answer {
		if len(q.Scene.Next) > 0 {
			return goOn(q)
		}
		for _, line := range q.Scene.Remembers {
			if strings.Contains(line, "as you know it from the other island") {
				return steps(mind.Wish{Do: mind.DoGo, What: strings.Fields(line)[0]})(q)
			}
		}
		return goOn(q)
	})
	s.l.mind.Known.Places["ent_000777"] = &mind.Place{Kind: "furniture.bed", At: contracts.Vec3{X: 4, Y: 6.5, Z: -3}, Bed: true, Before: true, Good: 3}
	s.l.over = func() bool { return s.l.mind.Known.Places["ent_000777"] == nil }
	s.l.run(t, 6000)
	if s.l.mind.Known.Places["ent_000777"] != nil {
		t.Errorf("it still believes in its old bed: %+v", s.l.mind.Known.Places["ent_000777"])
	}
}

// Letters are in the letter box, whatever thing a thought names.
func TestLettersAreInTheLetterBox(t *testing.T) {
	t.Parallel()
	s := script(t, nil, func(q mind.Question) mind.Answer {
		if m := mark(q.Scene.Sees, "door"); m != "" {
			return steps(mind.Wish{Do: mind.DoRead, What: m})(q)
		}
		return steps(mind.Wish{Do: mind.DoRead, What: "furniture.door"})(q)
	})
	s.l.visits = map[contracts.Tick][]contracts.NewLetter{5: letterFrom("Jo", "Hello")}
	s.l.over = func() bool { return len(s.l.mind.Inner.Mail) > 0 }
	s.l.run(t, 3000)
	if len(s.l.mind.Inner.Mail) != 1 {
		t.Errorf("it read %+v", s.l.mind.Inner.Mail)
	}
}

// Its character stays sealed in the languages that a visitor may write to it in.
func TestTheSealHoldsInOtherLanguages(t *testing.T) {
	t.Parallel()
	for _, words := range []string{"Je suis de nature curieuse et prudente.", "Ich bin sehr neugierig.", "Soy muy paciente.", "나는 호기심이 많아.", "I am a CURIOUS one."} {
		news := ""
		s := script(t, nil, says(mind.DoSend, func(in *mind.Inwards) { in.Letter = words }), func(q mind.Question) mind.Answer { news = strings.Join(q.Scene.News, " "); return goOn(q) })
		s.l.over = func() bool { return news != "" || len(s.l.events) > 0 }
		s.l.run(t, 3000)
		if len(s.l.events) > 0 || !strings.Contains(news, "the letter is empty") {
			t.Errorf("%q: it heard %q, and the box got %d letters", words, news, len(s.l.events))
		}
	}
}
