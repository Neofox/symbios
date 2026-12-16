package world

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func actionTargets(obs c.Observation, kind c.ActionKind) ([]c.EntityID, bool) {
	for _, a := range obs.AvailableActions {
		if a.Kind == kind {
			return a.TargetEntityIDs, true
		}
	}
	return nil, false
}

func TestW6Observation(t *testing.T) {
	const actor = "ent_000001"
	viewOf := func(t *testing.T, obs c.Observation) *c.WorkshopView {
		t.Helper()
		if obs.Workshop == nil {
			t.Fatal("missing workshop choices")
		}
		return obs.Workshop
	}
	t.Run("group by recipe and rank before rounding", func(t *testing.T) {
		s := stationCraftWorld(t)
		putWorkshopObject(t, s, "ent_aaa", "test.kiln", Cell{12, 3, 19}, 0)
		setItems(t, s, actor, stack("block.clay", 2), stack("block.coal", 1), stack("test.tile", 2), stack("tool.chisel", 1))
		// Both kilns report the same centimetres. Moving just east of
		// the midpoint makes the lexically later one closer.
		for _, tc := range []struct {
			x    float64
			want []c.EntityID
		}{
			{7.25, []c.EntityID{"ent_aaa", "ent_kiln"}},
			{7.2501, []c.EntityID{"ent_kiln", "ent_aaa"}},
		} {
			s.Entity(actor).Transform.Position.X = tc.x
			obs := mustObserve(t, s, actor)
			view := viewOf(t, obs)
			if view.LightPermille != s.workLight(s.Entity(actor)) || !slices.Equal(view.Tools, []c.Slug{"tool.chisel"}) || !slices.Equal(view.Objects, []c.Slug{"test.tile"}) {
				t.Fatal(view)
			}
			if len(view.Recipes) != 3 {
				t.Fatal(view)
			}
			for i, id := range []c.Slug{"r.copy", "r.fire", "r.shell"} {
				offer := view.Recipes[i]
				recipe, _ := s.recipe(id)
				if offer.RecipeID != id || !slices.Equal(offer.Inputs, recipe.Inputs) || !slices.Equal(offer.Outputs, recipe.Outputs) || offer.ToolItemType == nil || *offer.ToolItemType != "tool.chisel" {
					t.Fatal(offer)
				}
				if i < 2 && !slices.Equal(offer.StationEntityIDs, tc.want) || i == 2 && len(offer.StationEntityIDs) != 0 {
					t.Fatal(offer)
				}
			}
			if got, ok := actionTargets(obs, "craft"); !ok || !slices.Equal(got, tc.want) {
				t.Fatal(got, ok)
			}
			again := mustObserve(t, s, actor)
			view.Recipes[0].Inputs[0].Quantity++
			view.Recipes[0].Outputs[0].Quantity++
			*view.Recipes[0].ToolItemType = "tool.other"
			view.Recipes[0].StationEntityIDs[0] = "ent_other"
			view.Tools[0], view.Objects[0] = "tool.other", "test.other"
			if !reflect.DeepEqual(again, mustObserve(t, s, actor)) {
				t.Fatal("workshop shares state")
			}
		}
	})
	for _, test := range []string{"hidden", "33rd", "missing input", "missing tool", "reserved"} {
		t.Run(test, func(t *testing.T) {
			s := stationCraftWorld(t)
			setItems(t, s, actor, stack("block.log", 1), stack("tool.chisel", 1))
			switch test {
			case "hidden":
				for y := 3; y <= 6; y++ {
					writeCell(s, Cell{15, y, 16}, bt.Stone)
					writeCell(s, Cell{14, y, 16}, bt.Stone)
				}
			case "33rd":
				// The second creature is closer than the bench. Add 31
				// closer pivots to move it just beyond the island cap.
				for i := range 31 {
					if err := s.Insert(c.Entity{ID: c.EntityID(fmt.Sprintf("ent_view%02d", i)), Kind: "prop", AssetID: "test.bush", Transform: c.Transform{Position: c.Vec3{X: 7.25 + float64(i)/100, Y: 1.5, Z: 8.6}}}); err != nil {
						t.Fatal(err)
					}
				}
				if got := s.visibleEntities(*s.Entity(actor)); len(got) != 32 {
					t.Fatal(len(got))
				}
				s.bundle.manifest.Perception.MaxVisibleEntities++
				if got := s.visibleEntities(*s.Entity(actor)); len(got) != 33 || got[32].EntityID != "ent_bench" {
					t.Fatal(got)
				}
				s.bundle.manifest.Perception.MaxVisibleEntities--
			case "missing input":
				setItems(t, s, actor, stack("tool.chisel", 1))
			case "missing tool":
				setItems(t, s, actor, stack("block.log", 1))
			case "reserved":
				requireOutcome(t, s.SubmitAction(stationCommand(s, "cmd_second01", "ent_000002", "ent_bench", "recipe.station_test", ""), &StepOutput{}), "accepted", "")
			}
			obs := mustObserve(t, s, actor)
			if view := viewOf(t, obs); len(view.Recipes) != 0 || len(view.Pickups) != 0 {
				t.Fatal(view)
			}
			if _, ok := actionTargets(obs, "craft"); ok {
				t.Fatal("offered hidden craft")
			}
			refuse := func(id string, recipe c.Slug) c.ActionOutcome {
				cmd := stationCommand(s, id, actor, "ent_bench", recipe, "")
				out := s.SubmitAction(cmd, &StepOutput{})
				requireOutcome(t, out, "rejected", "unknown_target")
				out.CommandID = ""
				return out
			}
			if test == "hidden" || test == "33rd" {
				walk := func(id c.EntityID) c.ActionParams {
					return c.ActionParams{MoveToParams: &c.MoveToParams{TargetEntityID: &id}}
				}
				t.Run("gather", func(t *testing.T) {
					requireSameRefusal(t, s, gatherEntity("ent_bench", "", 0), gatherEntity("ent_unknown", "", 0), "unknown_target")
				})
				t.Run("walk", func(t *testing.T) {
					requireSameRefusal(t, s, walk("ent_bench"), walk("ent_unknown"), "unknown_target")
				})
			}
			refusalHidden := refuse("cmd_hidden01", "recipe.station_test")
			refusalUnknown := refuse("cmd_unknown1", "recipe.unknown")
			if !reflect.DeepEqual(refusalHidden, refusalUnknown) {
				t.Fatal("disclosed recipe")
			}
		})
	}
	t.Run("paid pickup", func(t *testing.T) {
		s := stationCraftWorld(t)
		setItems(t, s, actor, stack("block.clay", 1), stack("block.coal", 1), stack("tool.chisel", 1))
		load := stationCommand(s, "cmd_fire0001", actor, "ent_kiln", "r.fire", "")
		requireOutcome(t, s.SubmitAction(load, &StepOutput{}), "accepted", "")
		step := jobClockStep(t, s)
		for range 20 {
			step()
		}
		setItems(t, s, actor)
		if view := viewOf(t, mustObserve(t, s, actor)); len(view.Recipes)+len(view.Pickups) != 0 {
			t.Fatal(view)
		}
		for range 1200 {
			step()
		}
		obs := mustObserve(t, s, actor)
		view := viewOf(t, obs)
		offers, pickups := view.Recipes, view.Pickups
		if len(offers) != 0 || len(pickups) != 1 {
			t.Fatal(view)
		}
		if pickups[0] != (c.ReadyPickup{StationEntityID: "ent_kiln", RecipeID: "r.fire", LoadCommandID: load.CommandID}) {
			t.Fatal(pickups)
		}
		if ids, ok := actionTargets(obs, "craft"); !ok || !slices.Equal(ids, []c.EntityID{"ent_kiln"}) {
			t.Fatal(ids, ok)
		}
		pickups[0].LoadCommandID = "cmd_other001"
		if again := mustObserve(t, s, actor); again.Workshop.Pickups[0].LoadCommandID != load.CommandID {
			t.Fatal("shared pickup")
		}
		// Capacity can block the transfer without hiding the paid batch.
		setItems(t, s, actor, fullStacks(16)...)
		blocked := mustObserve(t, s, actor)
		if _, ok := actionTargets(blocked, "craft"); ok || len(blocked.Workshop.Pickups) != 1 || blocked.Workshop.Pickups[0].LoadCommandID != load.CommandID {
			t.Fatal(blocked.Workshop, blocked.AvailableActions)
		}
		pickup := stationCommand(s, "cmd_fullpack", actor, "ent_kiln", "r.fire", load.CommandID)
		requireOutcome(t, s.SubmitAction(pickup, &StepOutput{}), "rejected", "inventory_full")
		if job := s.Entity("ent_kiln").Job; job == nil || job.State != "ready" || job.LoadCommandID != load.CommandID {
			t.Fatal(job)
		}
		setItems(t, s, actor)
		s.bundle.manifest.Perception.MaxVisibleEntities = 1
		if view := viewOf(t, mustObserve(t, s, actor)); len(view.Pickups) != 0 {
			t.Fatal(view)
		}
	})
	t.Run("stationless light and capacity", func(t *testing.T) {
		s := lightWorld(t, 0, 0)
		setItems(t, s, actor, stack("block.log", 2))
		dark := viewOf(t, mustObserve(t, s, actor))
		if dark.LightPermille >= 100 || len(dark.Recipes) != 0 {
			t.Fatal(dark)
		}
		putWorkshopObject(t, s, "ent_torch", "test.torch", Cell{12, 3, 14}, 0)
		lit := mustObserve(t, s, actor)
		view := viewOf(t, lit)
		if ids, ok := actionTargets(lit, "craft"); !ok || len(ids) > 0 || view.LightPermille != 300 || len(view.Recipes) != 1 || view.Recipes[0].RecipeID != "recipe.plank" || len(view.Recipes[0].StationEntityIDs) != 0 {
			t.Fatal(view, lit.AvailableActions)
		}
		// A full pack blocks the transfer but leaves the recipe known, as
		// admission's inventory_full refusal reveals.
		setItems(t, s, actor, append([]c.ItemStack{stack("block.log", 2)}, fullStacks(15)...)...)
		full := mustObserve(t, s, actor)
		if view := viewOf(t, full); len(view.Recipes) != 1 || view.Recipes[0].RecipeID != "recipe.plank" {
			t.Fatal(view)
		}
		if _, ok := actionTargets(full, "craft"); ok {
			t.Fatal("blocked recipe made craft available", full.AvailableActions)
		}
		cmd := workCommand(s, "cmd_fullplank", craftAction("recipe.plank"))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "inventory_full")
	})
	t.Run("required harvest tool", func(t *testing.T) {
		s := workWorldWith(t, toolCatalog)
		obs := mustObserve(t, s, actor)
		if observedScenery(t, obs, "scn_000001").Gatherable {
			t.Fatal("offered tapping without knife")
		}
		setItems(t, s, actor, stack("tool.knife", 1))
		obs = mustObserve(t, s, actor)
		if !observedScenery(t, obs, "scn_000001").Gatherable || !slices.Equal(viewOf(t, obs).Tools, []c.Slug{"tool.knife"}) {
			t.Fatal(obs.Scenery, obs.Workshop)
		}
	})
}

// A larger lab visibility cap must not overflow the per-offer station
// list. Rank stations once even when every recipe can use every bench.
func catalogLimitWorld(t testing.TB) *State {
	const actor = "ent_000001"
	s := workWorldWith(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
		m.Perception.MaxVisibleEntities = 64
		for i := range cat.Assets {
			if a := &cat.Assets[i]; a.AssetID == "test.bench" {
				a.Footprint = c.GridFootprint{Width: 1, Depth: 1}
			}
		}
		bench := m.Recipes[2]
		m.Recipes = nil
		for i := range 128 {
			bench.RecipeID = c.Slug(fmt.Sprintf("r.bench%03d", 127-i))
			m.Recipes = append(m.Recipes, bench)
		}
	})
	placeCreature(t, s, actor, Cell{16, 3, 16})
	setItems(t, s, actor, stack("block.log", 1))
	for x := 13; x <= 19; x++ {
		for z := 13; z <= 19; z++ {
			if x != 16 || z != 16 {
				putWorkshopObject(t, s, c.EntityID(fmt.Sprintf("ent_bench%d%d", x, z)), "test.bench", Cell{x, 3, z}, 0)
			}
		}
	}
	return s
}

func TestW6ObservationCatalogLimit(t *testing.T) {
	const actor = "ent_000001"
	s := catalogLimitWorld(t)
	obs := mustObserve(t, s, actor)
	ids, ok := actionTargets(obs, "craft")
	if !ok || len(ids) != 32 || len(obs.Workshop.Recipes) != 128 {
		t.Fatal(obs.AvailableActions)
	}
	for i, id := range ids {
		if id != obs.VisibleEntities[i].EntityID {
			t.Fatal(id, obs.VisibleEntities[i])
		}
	}
	for i, r := range obs.Workshop.Recipes {
		if r.RecipeID != c.Slug(fmt.Sprintf("r.bench%03d", i)) || !slices.Equal(r.StationEntityIDs, ids) {
			t.Fatal(i, r)
		}
	}

	// Planning the same inventory transfer for every station/recipe
	// pair allocates at least once per pair. Reuse the sorted station
	// list, then plan one transfer per recipe.
	e := s.Entity(actor)
	visible := s.visibleEntities(*e)
	if allocs := testing.AllocsPerRun(3, func() { s.workshopView(e, visible) }); allocs >= 128*32 {
		t.Errorf("workshop view allocated %.0f times for 128 recipes at 32 stations", allocs)
	}

	// Every offer excludes the reserved station. The actual command
	// must still pass its own rechecks at start and completion.
	cmd := workCommand(s, "cmd_busybench", craftAction("r.bench000"))
	cmd.Action.CraftParams.StationEntityID = &ids[0]
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	checkReserved := func() {
		t.Helper()
		reserved := mustObserve(t, s, actor)
		next, ok := actionTargets(reserved, "craft")
		if !ok || len(next) != 32 || next[31] != obs.VisibleEntities[32].EntityID || !slices.Equal(next[:31], ids[1:]) || len(reserved.Workshop.Recipes) != 128 {
			t.Fatal(next)
		}
		for _, offer := range reserved.Workshop.Recipes {
			if !slices.Equal(offer.StationEntityIDs, next) {
				t.Fatal(offer)
			}
		}
	}
	checkReserved()
	stepActions(t, s)
	checkReserved()
	for range 19 {
		stepActions(t, s)
	}
	requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "completed", "")
}

func BenchmarkW6WorkshopCatalog(b *testing.B) {
	s := catalogLimitWorld(b)
	actor := s.Entity("ent_000001")
	visible := s.visibleEntities(*actor)
	b.ReportAllocs()
	for b.Loop() {
		s.workshopView(actor, visible)
	}
}
