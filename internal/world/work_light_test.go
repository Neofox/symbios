package world

import (
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func lightCatalog(m *c.WorldManifest, cat *c.AssetManifest) {
	placementCatalog(m, cat)
	m.Recipes[0].MinLightPermille = ptr(int64(100))
	for _, obj := range []c.ObjectRule{
		{ItemType: "test.window", TransmissionPermille: ptr(int64(500))},
		{ItemType: "test.torch", LightPermille: ptr(int64(300)), LightRadiusMm: ptr(int64(3000))},
		{ItemType: "test.candle", LightPermille: ptr(int64(150)), LightRadiusMm: ptr(int64(1500))},
	} {
		obj.AssetID, obj.Kind, obj.Affordances = "test.tile", "prop", []c.ActionKind{}
		m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: obj.ItemType})
		m.Workshop.Objects = append(m.Workshop.Objects, obj)
	}
}

func lightWorld(t *testing.T, start, latitude float64) *State {
	t.Helper()
	s := workWorldWith(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
		lightCatalog(m, cat)
		m.Clock.StartTimeOfDay = start
		m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = latitude, 0
	})
	s.weather.Regions[0].CloudPermille = 800 // noon at the equator gives 400 per mille
	placeCreature(t, s, "ent_000001", Cell{12, 3, 12})
	bindTestKernel(t, s, productionTestSystems()...)
	return s
}

func TestW6WorkLight(t *testing.T) {
	const id = "ent_000001"
	s := lightWorld(t, 0.5, 0)
	actor := s.Entity(id)
	if n := s.workLight(actor); n != 400 {
		t.Fatal(n)
	}
	writeCell(s, Cell{12, 7, 12}, bt.Stone)
	if n := s.workLight(actor); n != 0 {
		t.Fatal("shelter", n)
	}
	putWorkshopObject(t, s, "ent_window", "test.window", Cell{12, 3, 14}, 0)
	day := s.workLight(actor)
	r := roundTrip(t, s)
	if n := r.workLight(r.Entity(id)); n != day {
		t.Fatal("restored window", n)
	}
	dark := lightWorld(t, 0, 0)
	writeCell(dark, Cell{12, 7, 12}, bt.Stone)
	putWorkshopObject(t, dark, "ent_window", "test.window", Cell{12, 3, 14}, 0)
	night := dark.workLight(dark.Entity(id))
	plant := dark.plantLight(Cell{12, 2, 12}, 1, "")
	putWorkshopObject(t, dark, "ent_candle", "test.candle", Cell{9, 3, 12}, 0)
	if n := dark.workLight(dark.Entity(id)); n != 150 {
		t.Fatal(n)
	}
	putWorkshopObject(t, dark, "ent_torch", "test.torch", Cell{18, 3, 12}, 0)
	lit := dark.workLight(dark.Entity(id))
	if day != 200 || night != 0 || lit != 300 {
		t.Fatal(day, night, lit)
	}
	if dark.plantLight(Cell{12, 2, 12}, 1, "") != plant {
		t.Fatal("light entered plant model")
	}
	restored := roundTrip(t, dark)
	if n := restored.workLight(restored.Entity(id)); n != lit {
		t.Fatal("restored torch", n)
	}
	for y := 3; y <= 6; y++ {
		writeCell(dark, Cell{14, y, 12}, bt.Stone)
	}
	if n := dark.workLight(dark.Entity(id)); n != 150 {
		t.Fatal("torch behind wall", n)
	}
	placeCreature(t, dark, id, Cell{13, 3, 12})
	if n := dark.workLight(dark.Entity(id)); n != 0 {
		t.Fatal("candle beyond reach", n)
	}
	placeCreature(t, restored, id, Cell{11, 3, 12})
	if n := restored.workLight(restored.Entity(id)); n != 150 {
		t.Fatal("torch beyond reach", n)
	}
	t.Run("oriented pane", func(t *testing.T) {
		for turns, offset := range []Cell{{Z: 1}, {X: 1}, {Z: -1}, {X: -1}} {
			w := lightWorld(t, 0.5, 0)
			e := w.Entity(id)
			writeCell(w, Cell{12, 7, 12}, bt.Stone)
			pos := Cell{12 + 2*offset.X, 3, 12 + 2*offset.Z}
			putWorkshopObject(t, w, "ent_window", "test.window", pos, c.QuarterTurns(turns))
			if n := w.workLight(e); n != 200 {
				t.Fatal(turns, n)
			}
			outside := Cell{pos.X + offset.X, 7, pos.Z + offset.Z}
			writeCell(w, outside, bt.Stone)
			if n := w.workLight(e); n != 0 {
				t.Fatal("covered exterior", turns, n)
			}
			writeCell(w, outside, air)
			for y := 3; y <= 6; y++ {
				writeCell(w, Cell{12 + offset.X, y, 12 + offset.Z}, bt.Stone)
			}
			if n := w.workLight(e); n != 0 {
				t.Fatal("wall", turns, n)
			}
			// Work from the opposite side with an open exterior column
			// on both sides of the pane.
			for y := 3; y <= 6; y++ {
				writeCell(w, Cell{12 + offset.X, y, 12 + offset.Z}, air)
			}
			back := Cell{outside.X + offset.X, 3, outside.Z + offset.Z}
			writeCell(w, Cell{back.X, 7, back.Z}, bt.Stone)
			placeCreature(t, w, id, back)
			if n := w.workLight(e); n != 0 {
				t.Fatal("wrong side", turns, n)
			}
		}
	})
	t.Run("exterior region and window radius", func(t *testing.T) {
		w := lightWorld(t, 0.5, 0)
		w.weather.Regions[1].CloudPermille = 0
		placeCreature(t, w, id, Cell{9, 3, 13})
		writeCell(w, Cell{9, 7, 13}, bt.Stone)
		putWorkshopObject(t, w, "ent_window", "test.window", Cell{15, 3, 13}, 1)
		e := w.Entity(id)
		if n := w.workLight(e); n != 500 {
			t.Fatal(n)
		}
		placeCreature(t, w, id, Cell{8, 3, 13})
		writeCell(w, Cell{8, 7, 13}, bt.Stone)
		if n := w.workLight(e); n != 0 {
			t.Fatal(n)
		}
	})
	t.Run("opaque stem", func(t *testing.T) {
		tree := gatherTree(t)
		b, err := workBundle(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
			*m = tree.bundle.manifest
			lightCatalog(m, cat)
		})
		if err != nil {
			t.Fatal(err)
		}
		w, err := NewState(b, tree.Entities())
		if err != nil {
			t.Fatal(err)
		}
		placeCreature(t, w, id, Cell{7, 3, 8})
		putWorkshopObject(t, w, "ent_torch", "test.torch", Cell{7, 3, 4}, 0)
		if n := w.workLight(w.Entity(id)); n != 0 {
			t.Fatal("through stem", n)
		}
		if !w.Remove("ent_000030") || w.workLight(w.Entity(id)) != 300 {
			t.Fatal("clear ray")
		}
	})
	t.Run("threshold and recheck", func(t *testing.T) {
		w := lightWorld(t, 0.5, 60)
		step := jobClockStep(t, w)
		e := w.Entity(id)
		setItems(t, w, id, stack("block.log", 1))
		writeCell(w, Cell{12, 7, 12}, bt.Stone)
		putWorkshopObject(t, w, "ent_window", "test.window", Cell{12, 3, 14}, 0)
		cmd := workCommand(w, "cmd_finework", craftAction("recipe.plank"))
		w.weather.Regions[0].CloudPermille = 805
		if n := w.workLight(e); n != 99 {
			t.Fatal(n)
		}
		if ms, why := admitCraft(w, e, cmd); ms != 0 || why != "unknown_target" {
			t.Fatal(ms, why)
		}
		w.weather.Regions[0].CloudPermille = 800
		if n := w.workLight(e); n != 100 {
			t.Fatal(n)
		}
		requireOutcome(t, w.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		for range 19 {
			step()
		}
		w.weather.Regions[0].CloudPermille = 805
		resumed := roundTrip(t, w)
		if n := resumed.workLight(resumed.Entity(id)); n != 99 {
			t.Fatal(n)
		}
		for _, state := range []*State{w, resumed} {
			out := jobClockStep(t, state)()
			requireOutcome(t, outcomeOf(t, state, cmd.CommandID), "failed", "unknown_target")
			if len(out.Events) != 1 || !slices.Equal(items(state, id), []c.ItemStack{stack("block.log", 1)}) {
				t.Fatal(out)
			}
		}
	})
}
