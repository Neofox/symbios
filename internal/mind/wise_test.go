package mind_test

import (
	"slices"
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// wise is a made-up model. At a glance it knows some fruit, and is not sure of
// most things. Its thoughts want simple things of what they are told, have a
// few ideas of what goes together, and are wrong about mushrooms. Its answers
// take as long as real ones may.
type wise struct {
	asked []mind.Question
	hear  func(mind.Question)
	turn  int
	keeps bool // it finishes no project
	// off is a layer that never answers.
	off map[mind.Layer]string
}

func (w *wise) think(q mind.Question) (mind.Answer, contracts.Tick) {
	w.asked = append(w.asked, q)
	if w.hear != nil {
		w.hear(q)
	}
	if why := w.off[q.Layer]; why != "" {
		return mind.Answer{Failed: why, Micros: 0}, 20
	}
	a := mind.Answer{Micros: 100}
	if q.Layer == mind.Judgement {
		a.Judged = map[string]mind.Judged{}
		for _, j := range q.Judge {
			kind, food := strings.CutPrefix(j.Name, "food ")
			switch {
			case !food:
				a.Judged[j.Name] = mind.Judged{Permille: 700}
			case strings.HasSuffix(kind, ".plum") || strings.HasSuffix(kind, ".apple"):
				a.Judged[j.Name] = mind.Judged{Permille: 960}
			case strings.HasPrefix(kind, "furniture.") || strings.HasPrefix(kind, "tool."):
				a.Judged[j.Name] = mind.Judged{Permille: 20}
			default:
				a.Judged[j.Name] = mind.Judged{Permille: 500}
			}
		}
		return a, 10
	}
	if q.Layer == mind.DeepThought {
		a.Thought, a.Micros = "Some things might go together.", 90_000
		if q.About == mind.DayOver {
			a.Thought, a.Inwards.Memos = "Hard things are not to be eaten.", []string{"Hard things are not food.", "The pond is good to drink."}
			a.Guesses = []mind.Guess{{Says: mind.NotFood, Kind: "block.*"}}
			return a, 300
		}
		for _, pair := range [][]string{{"block.stone", "material.twig"}, {"material.reed", "material.twig"}, {"material.resin", "material.twig"}, {"material.rope", "block.thatch"}, {"block.moon", "material.twig"}} {
			a.Guesses = append(a.Guesses, mind.Guess{Says: mind.Together, Items: pair})
		}
		return a, 600
	}
	w.turn++
	a.Micros, a.Inwards = 2500, w.wants(q.Scene)
	a.Thought = []string{"What is that over there?", "This could become something.", "I like it here.", "On I go."}[w.turn%4]
	if w.turn%3 == 0 {
		a.Inwards.Said = "Good morning, oak!"
	}
	if w.turn == 2 {
		a.Inwards.Name = "Moss"
	}
	if w.turn%40 == 5 {
		a.Inwards.Ponder = "What goes together?"
	}
	for _, h := range q.Scene.Holds {
		if _, item, _ := strings.Cut(h, " "); strings.HasSuffix(item, "mushroom") {
			a.Guesses = append(a.Guesses, mind.Guess{Says: mind.Food, Kind: item})
		}
	}
	return a, 40
}

// wants is what a simple mind would want: what is new, what can be made, what
// there is to take, and to see more.
func (w *wise) wants(s *mind.Scene) mind.Inwards {
	in := mind.Inwards{Mood: "content"}
	step := func(do mind.Deed, what string, count int64, items ...string) {
		in.Steps = append(in.Steps, mind.Wish{Do: do, What: what, Count: count, Items: items})
	}
	for _, o := range s.Offers {
		if item, _, _ := strings.Cut(o, " of "); strings.Contains(o, "never made") && len(in.Steps) < 2 {
			step(mind.DoMake, item, 1)
		}
	}
	if all := tastes(s, 1); len(all) > 1 {
		in.Steps = append(in.Steps, all[0])
	}
	if all := tries(s, 9); len(all) > 1 && w.turn%3 == 0 {
		in.Steps = append(in.Steps, all[w.turn/3%(len(all)-1)]) // not the same idea all day
	}
	if m := mark(s.Sees, "to take"); m != "" && w.turn%2 == 0 {
		step(mind.DoGet, m, 3)
	}
	if m := mark(s.Sees, "can be felled"); m != "" && w.turn%3 == 0 {
		step(mind.DoFell, m, 1)
	}
	if m := mark(s.Sees, "new to you"); m != "" {
		step(mind.DoLook, m, 1)
	}
	if w.turn%5 == 0 {
		if m := mark(s.Sees, "animal"); m != "" {
			step(mind.DoWatch, m, 2)
		}
	}
	if w.turn%4 == 0 && len(s.Holds) > 0 {
		_, item, _ := strings.Cut(s.Holds[w.turn/4%len(s.Holds)], " ")
		if !slices.Contains(s.NotFood, strings.SplitN(item, ".", 2)[1]) {
			step(mind.DoEat, item, 1)
		}
	}
	if w.turn%7 == 0 {
		step(mind.DoDrink, "pond", 1)
	}
	if s.Project == nil && w.turn%6 == 1 {
		in.Project = &mind.Change{Do: "start", Title: "Know the island", Why: "It is there.", Steps: []mind.Milestone{{Text: "go round it"}}}
	} else if s.Project != nil && w.turn%30 == 0 && !w.keeps {
		in.Project = &mind.Change{Do: "finish"}
	}
	step(mind.DoExplore, []string{"", "north", "", "west", "", "south", "", "east"}[w.turn%8], 3)
	// It is asked for eight to twelve steps, so that they last until the next
	// thought.
	for i, m := range []string{mark(s.Remembers, ""), mark(s.Sees, "plant")} {
		if m != "" && i == w.turn%2 {
			step(mind.DoLook, m, 1)
		}
	}
	// What it can make already it makes again now and then.
	if n := len(s.Makes); n > 0 && w.turn%3 == 1 {
		item, _, _ := strings.Cut(s.Makes[w.turn%n], ":")
		step(mind.DoMake, item, 1)
	}
	step(mind.DoExplore, []string{"east", "", "north", "", "west", "", "south", ""}[w.turn%8], 4)
	return in
}
