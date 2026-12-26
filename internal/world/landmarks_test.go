package world

import (
	"fmt"
	"math"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

const landmarkActor = "ent_000001"

// Find an approach to every authored pivot, including the ones inside
// blocking footprints. Search the actual movement graph once from spawn.
func islandApproaches(t *testing.T, s *State) map[c.SceneryID]Cell {
	t.Helper()
	nav := blockNav(t, s)
	actor := s.Entity(landmarkActor)
	spawn, ok := s.feetOf(actor)
	if !ok {
		t.Fatal("missing spawn")
	}
	columns := map[[2]int][]Cell{}
	nav.routeToAny(spawn, func(at Cell) bool {
		key := [2]int{at.X, at.Z}
		columns[key] = append(columns[key], at)
		return false
	})
	gather, _ := s.actionDefinition(c.ActionKindGather)
	clear, _ := s.actionDefinition(c.ActionKindClear)
	pad := int(math.Ceil(max(gather.RangeMeters, clear.RangeMeters) / s.volume.Spec().BlockMeters))
	spots := map[c.SceneryID]Cell{}
	from := actor.Transform.Position
	defer func() { actor.Transform.Position = from }()
	direct := map[c.Slug]bool{}
	for i, prop := range s.bundle.props {
		o, why := s.sceneryOwner(prop.ID)
		if why != "" {
			t.Fatal(prop.ID, why)
		}
		approach := func(at Cell) bool {
			actor.Transform.Position = nav.Centre(at)
			if !s.inHarvestReach(actor.Transform.Position, c.ActionKindGather, o.box) || !s.inHarvestReach(actor.Transform.Position, c.ActionKindClear, o.box) {
				return false
			}
			seen, _ := s.observedScenery(actor)
			if slices.ContainsFunc(seen, func(sc c.ObservedScenery) bool { return sc.ID == prop.ID }) {
				spots[prop.ID] = at
				return true
			}
			return false
		}
		find := func(spawnOnly bool) bool {
			for z := o.box.min.Z - pad; z <= o.box.max.Z+pad; z++ {
				for x := o.box.min.X - pad; x <= o.box.max.X+pad; x++ {
					if spawnOnly {
						if slices.ContainsFunc(columns[[2]int{x, z}], approach) {
							return true
						}
						continue
					}
					for y := o.box.min.Y - pad; y <= o.box.max.Y+pad; y++ {
						at := Cell{x, y, z}
						if nav.Standable(at) && approach(at) {
							return true
						}
					}
				}
			}
			return false
		}
		kind := s.bundle.sceneryKind(i)
		if find(true) {
			direct[kind.Kind] = true
			continue
		}
		if !find(false) {
			t.Errorf("%s %s at %v has no standable spot", prop.ID, prop.AssetID, o.box)
		} else if kind.Gather != nil || prop.AssetID == "prop.beehive_tree" || prop.AssetID == "prop.flower_bank" || prop.AssetID == "flora.giant_mushroom" {
			t.Errorf("%s needs a route from spawn", prop.ID)
		}
	}
	for i := range s.bundle.props {
		if kind := s.bundle.sceneryKind(i); !direct[kind.Kind] {
			t.Errorf("no route from spawn to %s", kind.Kind)
		}
	}
	return spots
}

func TestLandmarkApproaches(t *testing.T) {
	s := islandState(t)
	spots := islandApproaches(t, s)
	checked := map[c.Slug]bool{}
	for i, prop := range s.bundle.props {
		kind := s.bundle.sceneryKind(i)
		if kind.Species != nil {
			if p, ok := s.plant(c.PlantKey(prop.ID)); !ok || p.Species != *kind.Species {
				t.Errorf("no living plant at %s", prop.ID)
			}
			continue
		}
		if kind.Clear == nil || len(kind.Clear.Yields) == 0 {
			t.Errorf("no salvage for %s %s", prop.ID, prop.AssetID)
			continue
		}
		at, ok := spots[prop.ID]
		if !ok {
			continue
		}
		if !checked[kind.Kind] {
			checked[kind.Kind] = true
			t.Run(string(kind.Kind), func(t *testing.T) { testIslandSalvage(t, s.Clone(), i, at) })
		}
		placeCreature(t, s, landmarkActor, at)
		actor := s.Entity(landmarkActor)
		if _, why := s.checkScenery(actor, workCommand(s, "cmd_dismantle", clearAction(prop.ID))); why != "" {
			t.Errorf("%s not clearable from %v: %s", prop.ID, at, why)
		}
		if g := kind.Gather; g != nil {
			cmd := workCommand(s, "cmd_gatherprop", pickProduct(prop.ID, g.Yields[0].ItemType))
			if _, why := (activeAction{}).checkGather(s, actor, cmd); why != "" {
				t.Errorf("%s not gatherable from %v: %s", prop.ID, at, why)
			}
		}
	}
	t.Logf("%d visible prop pivots with a standable approach", len(spots))
}

// Depletion exhausts only the loose supplies. Clearing once recovers
// the structure, and neither a repeated command nor a new one pays again.
func testIslandSalvage(t *testing.T, s *State, i int, at Cell) {
	prop := s.bundle.props[i]
	k := s.bundle.sceneryKind(i)
	placeCreature(t, s, landmarkActor, at)
	setItems(t, s, landmarkActor, []c.ItemStack{}...)
	watch := func() c.ObservedScenery {
		return observedScenery(t, mustObserve(t, s, landmarkActor), prop.ID)
	}
	wreck := prop.AssetID == "prop.shipwreck"
	if wreck {
		setItems(t, s, landmarkActor, fullStacks(16)...)
		if sc := watch(); sc.Gatherable || sc.Clearable || len(sc.Products) != 1 {
			t.Fatalf("wrong offers with a full pack: %+v", sc)
		}
		for n, action := range []c.ActionParams{gatherAction(prop.ID), clearAction(prop.ID)} {
			cmd := workCommand(s, fmt.Sprintf("cmd_packfull%d", n), action)
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "inventory_full")
		}
		if len(s.scenery) != 0 || !slices.Equal(items(s, landmarkActor), fullStacks(16)) {
			t.Fatal("failed salvage changed stock or pack")
		}
		setItems(t, s, landmarkActor, []c.ItemStack{}...)
	}
	var live *State
	var want []c.ItemStack
	if g := k.Gather; g != nil {
		item := g.Yields[0].ItemType
		for n := int64(0); n < g.Uses; n++ {
			fill := c.ResourceFillFull
			if 5*(g.Uses-n) <= 3*g.Uses {
				fill = c.ResourceFillPartial
			}
			sc := watch()
			if !sc.Gatherable || !sc.Clearable || !slices.Equal(sc.Products, []c.PlantProduct{{ItemType: item, Fill: fill}}) {
				t.Fatalf("wrong offer after %d gathers: %+v", n, sc)
			}
			cmd := workCommand(s, fmt.Sprintf("cmd_loosestock%02d", n), pickProduct(prop.ID, item))
			cmd.Action.GatherParams.MaxQuantity = new(int64(100))
			requireOutcome(t, runAction(t, s, cmd), "completed", "")
			want = []c.ItemStack{stack(item, n+1)}
			if s.gathersLeft(i) != g.Uses-n-1 || !slices.Equal(items(s, landmarkActor), want) {
				t.Fatal("a gather must spend and pay one unit", s.sceneryOf(i), items(s, landmarkActor))
			}
		}
		if sc := watch(); sc.Gatherable || !sc.Clearable || len(sc.Products) != 0 {
			t.Fatal("spent deposit", sc)
		}
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_exhausted", gatherAction(prop.ID)), &StepOutput{}), "rejected", "depleted")
		if wreck {
			live = s
			s = requireRestores(t, s, "spent wreck")
		}
	}
	cmd := workCommand(s, "cmd_dismantle", clearAction(prop.ID))
	ticks := s.ticksFor(int64(k.Clear.DurationMillis))
	runRecipeAction(t, s, scheduledSteps(t, s, ActionSystem{}), cmd, ticks)
	if wreck {
		runRecipeAction(t, live, scheduledSteps(t, live, ActionSystem{}), cmd, ticks)
		if hash(t, live) != hash(t, s) {
			t.Fatal("salvage diverged after restart")
		}
		s = requireRestores(t, s, "salvaged wreck")
	}
	var replay StepOutput
	if !s.SubmitAction(cmd, &replay).Replayed || len(replay.Events) != 0 {
		t.Fatal("duplicate clear emitted another action")
	}
	requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_destroyagain", clearAction(prop.ID)), &StepOutput{}), "rejected", "already_cleared")
	requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_takeagain", gatherAction(prop.ID)), &StepOutput{}), "rejected", "already_cleared")
	want = sumByType(want, 1, k.Clear.Yields)
	if !s.isCleared(i) || slices.Contains(sceneryIDs(mustObserve(t, s, landmarkActor)), prop.ID) || !slices.Equal(items(s, landmarkActor), want) {
		t.Fatalf("wrong salvage %s: %+v got %v, want %v", prop.ID, s.sceneryOf(i), items(s, landmarkActor), want)
	}
}

func TestLandmarkGrowth(t *testing.T) {
	s := islandState(t)
	spots := islandApproaches(t, s)
	type crop struct {
		item  c.Slug
		stock int64
	}
	wants := map[c.Slug]crop{
		"flora.beehive_tree":   {"food.honeycomb", 4},
		"flora.flower_bank":    {"material.herb", 3},
		"flora.giant_mushroom": {"material.mushroom", 3},
	}
	start := s.Entity(landmarkActor).Transform.Position
	var harvested []c.PlantKey
	for _, p := range s.plants.Records {
		want, ok := wants[p.Species]
		if !ok {
			continue
		}
		id := c.SceneryID(p.ID)
		placeCreature(t, s, landmarkActor, spots[id])
		sc := observedScenery(t, mustObserve(t, s, landmarkActor), id)
		if !sc.Gatherable || !sc.Clearable || !slices.Equal(sc.Products, []c.PlantProduct{{ItemType: want.item, Fill: c.ResourceFillFull}}) {
			t.Fatalf("%s: wrong opening offers %+v", p.ID, sc)
		}
		before := itemCount(s.Entity(landmarkActor).Inventory, want.item)
		g := pickProduct(id, want.item)
		g.GatherParams.MaxQuantity = new(int64(100))
		cmd := workCommand(s, "cmd_harvest"+string(id[4:]), g)
		requireOutcome(t, runAction(t, s, cmd), "completed", "")
		after, _ := s.plant(p.ID)
		if after.quantity(want.item) != 0 || itemCount(s.Entity(landmarkActor).Inventory, want.item) != before+want.stock {
			t.Fatalf("%s: wrong stock or harvest %v %v", p.ID, after.Products, items(s, landmarkActor))
		}
		if sc := observedScenery(t, mustObserve(t, s, landmarkActor), id); len(sc.Products) != 0 || sc.Gatherable || !sc.Clearable {
			t.Fatal("offer after depletion", sc)
		}
		if want.item == "food.honeycomb" {
			testIslandHive(t, s.Clone(), id)
		}
		harvested = append(harvested, p.ID)
	}
	if len(harvested) != 9 {
		t.Fatalf("found %d living landmarks", len(harvested))
	}
	s.Entity(landmarkActor).Transform.Position = start
	requireSoilStep(t, s.checkPlantBalance())
	// Hold the opening beds cold through a few short-day intervals, then
	// give them warm spring soil and lengthening days. Allocation and
	// vegetation run on their own cadence without editing stage or stock.
	dormancyDay(s, 40)
	dormancyAir(s, 40)
	for range 4 {
		dormancyInterval(t, s)
	}
	for _, id := range harvested {
		p, _ := s.plant(id)
		if !p.Dormant || p.ProgressPermille != 500 || p.quantity(wants[p.Species].item) != 0 || p.Bare != (p.Species == "flora.beehive_tree") {
			t.Fatalf("winter growth %s %s %+v", p.ID, p.Species, p)
		}
	}
	dormancyDay(s, 62)
	dormancyAir(s, 200)
	for i := range s.fields.Patches {
		patch := s.fields.editPatch(i)
		for j := range patch.Zones {
			patch.Zones[j].TempDeciC = 200
		}
	}
	for range 6 * dormancyDayIntervals(s) {
		dormancyInterval(t, s)
	}
	for _, id := range harvested {
		p, ok := s.plant(id)
		if !ok {
			t.Fatalf("lost %s before renewal", id)
		}
		want := wants[p.Species]
		if p.Dormant || p.Bare || p.quantity(want.item) != want.stock {
			t.Errorf("%s failed to renew: stage %s, progress %d, limitation %s, products %v", p.ID, p.Stage, p.ProgressPermille, p.LimitingFactor, p.Products)
		}
	}
}

// The same tree can instead be felled for its prepaid timber. Neither
// eating a comb nor cutting down the tree can mint another harvest.
func testIslandHive(t *testing.T, s *State, id c.SceneryID) {
	actor := s.Entity(landmarkActor)
	actor.Creature.Needs.Satiety = 0.2
	eat := workCommand(s, "cmd_tastecomb", eatItem("food.honeycomb"))
	requireOutcome(t, runAction(t, s, eat), "completed", "")
	if !near(actor.Creature.Needs.Satiety, 0.38) || itemCount(actor.Inventory, "food.honeycomb") != 3 {
		t.Fatal("missing meal", actor.Creature.Needs, actor.Inventory)
	}
	clear := workCommand(s, "cmd_fellhive", clearAction(id))
	runRecipeAction(t, s, scheduledSteps(t, s, ActionSystem{}), clear, 140)
	s = requireRestores(t, s, "felled hive")
	inv := s.Entity(landmarkActor).Inventory
	if _, ok := s.plant(c.PlantKey(id)); ok || itemCount(inv, "food.honeycomb") != 3 || itemCount(inv, "block.log") != 4 || itemCount(inv, "material.bark") != 1 {
		t.Fatal("wrong hive salvage", inv)
	}
	requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_takecomb", gatherAction(id)), &StepOutput{}), "rejected", "already_cleared")
	requireSoilStep(t, s.checkPlantBalance())
}
