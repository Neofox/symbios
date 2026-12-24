package mind_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// withBoat is the island with a boat on the beach, which wants the first of the
// orders, and with the creature some steps from it.
func withBoat(orders ...contracts.TradeOrder) func() (runtime.WorldData, error) {
	return func() (runtime.WorldData, error) {
		data, err := relaid(func(m *contracts.WorldManifest) {
			finds, trade := *m.Finds, *m.Finds.Trade
			trade.Orders, trade.FirstMillis = orders, 60_000
			finds.Trade, m.Finds = &trade, &finds
		})
		if err != nil {
			return data, err
		}
		s, err := world.NewState(data.Bundle, data.Entities)
		if err != nil {
			return data, err
		}
		var boat *contracts.Entity
		for n := 1; boat == nil && n < 2000; n++ {
			s.Tick = contracts.Tick(600 * n)
			(world.FindSystem{}).Step(s, &world.StepOutput{})
			s.Each(func(e *contracts.Entity) {
				if e.Trade != nil {
					boat = e
				}
			})
		}
		nav, err := s.Navigation()
		if err != nil || boat == nil {
			return data, err
		}
		data.Entities = append(slices.Clone(data.Entities), *boat)
		spec := data.Manifest.Blocks.Volume
		at := boat.Transform.Position
		for r := 5; r < 12; r++ {
			for a := range 24 {
				p := contracts.Vec3{X: at.X + float64(r)*math.Cos(float64(a)*math.Pi/12), Y: at.Y, Z: at.Z + float64(r)*math.Sin(float64(a)*math.Pi/12)}
				c := world.Cell{X: int((p.X - spec.Origin.X) / spec.BlockMeters), Y: int((p.Y - spec.Origin.Y) / spec.BlockMeters), Z: int((p.Z - spec.Origin.Z) / spec.BlockMeters)}
				if !nav.Standable(c) {
					continue
				}
				for i, e := range data.Entities {
					if e.ID == "ent_000001" {
						e.Transform.Position = nav.Centre(c)
						data.Entities[i] = e
					}
				}
				return data, nil
			}
		}
		return data, err
	}
}

// It reads the board, gets what is missing, brings it, and hears what it got.
func TestItTradesWithTheBoat(t *testing.T) {
	t.Parallel()
	var sees, news, itches []string
	hear := func(next func(mind.Question) mind.Answer) func(mind.Question) mind.Answer {
		return func(q mind.Question) mind.Answer {
			sees, news, itches = append(sees, q.Scene.Sees...), append(news, q.Scene.News...), append(itches, q.Scene.Itches...)
			return next(q)
		}
	}
	trade := steps(mind.Wish{Do: mind.DoTrade})
	s := script(t, []contracts.ItemStack{stack("block.log", 2), stack("food.bread", 1)}, hear(trade), hear(trade), hear(goOn), hear(goOn))
	s.l.where = withBoat(contracts.TradeOrder{Words: "Our deck has a hole. For planks and a loaf you get the clock.", Wants: []contracts.ItemStack{stack("block.plank", 6), stack("food.bread", 1)}, Gives: []contracts.ItemStack{stack("furniture.ship_clock", 1)}})
	s.l.over = func() bool { return s.n >= 4 }
	s.l.run(t, 30_000)
	told := strings.Join(news, "\n")
	if all := strings.Join(sees, "\n"); !strings.Contains(all, "on its board stands: \"Our deck has a hole. For planks and a loaf you get the clock.\". It still wants 6 block.plank and 1 material.bread, and gives 1 furniture.ship_clock for that") {
		t.Errorf("it does not read the board:\n%s", all)
	}
	if !strings.Contains(strings.Join(itches, "\n"), "a little boat lies on the beach and wants 6 block.plank and 1 material.bread") {
		t.Errorf("its fingers do not itch for it:\n%s", strings.Join(itches, "\n"))
	}
	if !strings.Contains(told, "now it is yours: 1 furniture.ship_clock") || has(s.l, "furniture.ship_clock") != 1 || has(s.l, "material.bread") != 0 {
		t.Errorf("%d clocks, and it heard:\n%s\n%v", has(s.l, "furniture.ship_clock"), told, s.l.came)
	}
	if !slices.ContainsFunc(s.l.mind.Known.Moments, func(m mind.Moment) bool { return m.Verb == "traded" }) {
		t.Error("it does not remember it")
	}
}

// What it cannot get it says, and without a boat it says that.
func TestNoBoatAndNoBread(t *testing.T) {
	t.Parallel()
	var news []string
	trade := func(q mind.Question) mind.Answer {
		news = append(news, q.Scene.News...)
		return steps(mind.Wish{Do: mind.DoTrade})(q)
	}
	s := script(t, nil, trade, trade, trade)
	s.l.over = func() bool { return s.n >= 3 }
	s.l.run(t, 6_000)
	if told := strings.Join(news, "\n"); !strings.Contains(told, "it knows of no boat on the beach") {
		t.Errorf("without a boat it heard:\n%s", told)
	}
	news = nil
	s = script(t, nil, trade, trade, trade)
	s.l.where = withBoat(contracts.TradeOrder{Words: "Bread!", Wants: []contracts.ItemStack{stack("food.bread", 6)}, Gives: []contracts.ItemStack{stack("furniture.gramophone", 1)}})
	s.l.over = func() bool { return s.n >= 3 }
	s.l.run(t, 12_000)
	if told := strings.Join(news, "\n"); !strings.Contains(told, "bread") || strings.Contains(told, "food.bread") {
		t.Errorf("with a boat it heard:\n%s", told)
	}
}
