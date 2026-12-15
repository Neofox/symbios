package world

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func gatherEntity(id c.EntityID, item c.Slug, max int64) c.ActionParams {
	g := &c.GatherParams{TargetEntityID: &id}
	if item != "" {
		g.ItemType = &item
	}
	if max != 0 {
		g.MaxQuantity = &max
	}
	return c.ActionParams{GatherParams: g}
}

// Only one fruit remains. Two of the four sap units must stay for clear.
func gatherTree(t *testing.T) *State {
	t.Helper()
	tree := workCrate()
	tree.Kind = "flora"
	tree.Affordances = []c.ActionKind{"gather"}
	tree.Resource = &c.ResourceNode{ResourceType: "material.sap", Quantity: 4, MaxQuantity: 5}
	b, err := workBundle(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
		m.Soil.Profiles = []c.SoilProfile{{Material: "stone", CapacityMm: 100, InitialFillPermille: 500}}
		seedTestPlants(t, m, []c.Entity{tree})
		sp := &m.Vegetation.Species[0]
		sp.SeedsPerRelease = 0
		sp.Yields = []c.PlantYield{
			{ItemType: "material.sap", Mode: "gather", Stages: []c.GrowthStage{"fruiting", "mature"}, Quantity: 5, DurationMs: 700, MassCost: 3, NutrientCost: 1, ClearReserve: &c.PlantClearReserve{Quantity: 2, DurationMs: 1000}},
			{ItemType: "food.nut", Mode: "gather", Stages: []c.GrowthStage{"fruiting"}, Quantity: 2, DurationMs: 500, MassCost: 2, NutrientCost: 1},
		}
		f := &m.Vegetation.Founders[0]
		f.Stage = "fruiting"
		f.Products = []c.ItemStack{stack("material.sap", 4), stack("food.nut", 1)}
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, []c.Entity{tree, workCreature("ent_000001", 8, 8), workCreature("ent_000002", 9, 8)})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func gatherTargets(obs c.Observation) []c.EntityID {
	for _, a := range obs.AvailableActions {
		if a.Kind == "gather" {
			return a.TargetEntityIDs
		}
	}
	return nil
}

func TestW5GatherNamed(t *testing.T) {
	const id, actor = "ent_000030", "ent_000001"
	s := gatherTree(t)
	before := s.Clone()
	obs := mustObserve(t, s, actor)
	i := slices.IndexFunc(obs.VisibleEntities, func(e c.ObservedEntity) bool { return e.EntityID == id })
	if i < 0 {
		t.Fatal("missing tree")
	}
	e := obs.VisibleEntities[i]
	offers := []c.PlantProduct{{ItemType: "food.nut", Fill: "partial"}, {ItemType: "material.sap", Fill: "full"}}
	if e.Gatherable == nil || !*e.Gatherable || !slices.Equal(e.Products, offers) || !slices.Equal(gatherTargets(obs), []c.EntityID{id}) {
		t.Errorf("wrong visible offers: %+v, %v", e, gatherTargets(obs))
	}
	pick := func(key string, item c.Slug, n int64) c.ActionCommand {
		return workCommand(s, key, gatherEntity(id, item, n))
	}
	requireOutcome(t, s.SubmitAction(pick("cmd_noselect1", "", 0), &StepOutput{}), "rejected", "invalid_params")
	requireOutcome(t, s.SubmitAction(pick("cmd_wrongitem", "block.log", 0), &StepOutput{}), "rejected", "not_gatherable")
	fruit := pick("cmd_lastfruit", "food.nut", 100)
	requireOutcome(t, s.SubmitAction(fruit, &StepOutput{}), "accepted", "")
	stepActions(t, s)
	fork := requireRestores(t, s, "mid fruit")
	var out StepOutput
	for range 4 {
		out = stepActions(t, s)
		if !reflect.DeepEqual(out, stepActions(t, fork)) {
			t.Fatal("different drafts on restore")
		}
	}
	requireOutcome(t, outcomeOf(t, s, fruit.CommandID), "completed", "")
	if len(out.Events) != 3 || out.Events[0].Payload.BlocksChangedEvent == nil {
		t.Fatal(out)
	}
	batch := out.Events[0].Payload.BlocksChangedEvent
	offers[0].Fill = "empty"
	if batch.Cause != "gather" || len(batch.Scenery) != 0 || batch.Plants == nil || len(batch.Plants.Upserts) != 1 ||
		batch.Plants.Upserts[0].OwnerID != id || !slices.Equal(batch.Plants.Upserts[0].Products, offers) {
		t.Fatal(batch)
	}
	if got := out.Events[1].Payload.InventoryChangedEvent; got == nil || *got != change("food.nut", 1, 1) {
		t.Fatal(got)
	}
	for _, d := range out.Events {
		wireDraft(t, s, d)
		if d.ActorID == nil || *d.ActorID != actor || d.CorrelationID == nil || *d.CorrelationID != c.CorrelationID(fruit.CommandID) {
			t.Fatal(d)
		}
	}
	if s.Entity(id).Resource.Quantity != 4 || s.plants.HarvestedMass != 2 || s.plants.HarvestedNutrients != 1 || hash(t, s) != hash(t, fork) {
		t.Fatal("wrong secondary debit or replay")
	}
	requireOutcome(t, s.SubmitAction(pick("cmd_noselect2", "", 0), &StepOutput{}), "rejected", "invalid_params")
	requireSameRefusal(t, s, gatherEntity(id, "food.nut", 0), gatherEntity(id, "food.unknown", 0), "not_gatherable")
	sap := pick("cmd_tapsap001", "material.sap", 100)
	requireOutcome(t, runAction(t, s, sap), "completed", "")
	if s.Tick != 12 || s.Entity(id).Resource.Quantity != 2 || s.plants.Records[0].quantity("material.sap") != 2 ||
		s.plants.HarvestedMass != 8 || s.plants.HarvestedNutrients != 3 ||
		!slices.Equal(items(s, actor), []c.ItemStack{stack("food.nut", 1), stack("material.sap", 2)}) {
		t.Fatal(s.Tick, items(s, actor), s.plants.Records, s.plants.plantFlows)
	}
	requireSoilStep(t, s.checkPlantBalance())
	if s.plants.pools[stemPool] != before.plants.pools[stemPool] || before.Entity(id).Resource.Quantity != 4 || before.plants.HarvestedMass != 0 || before.plants.Records[0].quantity("food.nut") != 1 {
		t.Fatal("spent stem stock or mutated clone")
	}
	s = requireRestores(t, s, "tapped")
	var duplicate StepOutput
	if !s.SubmitAction(sap, &duplicate).Replayed || len(duplicate.Events) != 0 || len(gatherTargets(mustObserve(t, s, actor))) != 0 {
		t.Fatal("duplicate event or advertised reserve")
	}
	requireSameRefusal(t, s, gatherEntity(id, "material.sap", 1), gatherEntity(id, "material.unknown", 1), "not_gatherable")
}

func TestRestoreGatherTiming(t *testing.T) {
	s := gatherTree(t)
	cmd := workCommand(s, "cmd_picktime1", gatherEntity("ent_000030", "food.nut", 1))
	stepActions(t, s) // The observation predates admission by one tick.
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	stepActions(t, s)
	requireRestores(t, s, "running gather")

	for _, tc := range []struct {
		name   string
		change func(*State)
	}{
		{"shifted admission and completion", func(r *State) {
			// Keep the promised duration and the original command start.
			r.actions[0].AcceptedAt--
			r.actions[0].DoneAt--
		}},
		{"due at checkpoint", func(r *State) { r.Tick = r.actions[0].DoneAt }},
		{"overdue at checkpoint", func(r *State) { r.Tick = r.actions[0].DoneAt + 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := s.Clone()
			tc.change(r)
			raw, err := r.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := RestoreCheckpoint(raw, r.bundle); err == nil || err.Error() != "world: invalid gather timing for "+string(cmd.CommandID) {
				t.Fatalf("expected gather timing refusal, got %v", err)
			}
		})
	}
}

func TestW5GatherRecheck(t *testing.T) {
	const id, actor = "ent_000030", "ent_000001"
	for _, tc := range []struct {
		name   string
		change func(*State)
		reason c.ActionReasonCode
	}{
		{"full stack", func(s *State) {
			setItems(t, s, actor, append([]c.ItemStack{stack("material.sap", 31)}, fullStacks(15)...)...)
		}, "inventory_full"},
		{"occlusion", func(s *State) {
			for y := 3; y < 7; y++ {
				writeCell(s, Cell{7, y, 7}, bt.Plank)
				writeCell(s, Cell{8, y, 7}, bt.Plank)
			}
		}, "unknown_target"},
		{"reach", func(s *State) { placeCreature(t, s, actor, Cell{20, 3, 8}) }, "target_out_of_range"},
		{"affordance", func(s *State) { s.Entity(id).Affordances = nil }, "not_gatherable"},
		{"death", func(s *State) { requireSoilStep(t, s.wither(&s.plants.Records[0], "age")) }, "depleted"},
		{"retired", func(s *State) { s.Remove(id) }, "unknown_target"},
	} {
		for _, at := range []string{"admit", "start", "commit"} {
			t.Run(tc.name+"/"+at, func(t *testing.T) {
				s := gatherTree(t)
				cmd := workCommand(s, "cmd_recheck01", gatherEntity(id, "material.sap", 2))
				if at != "admit" {
					requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
					if at == "commit" {
						stepActions(t, s)
					}
				}
				tc.change(s)
				held, pools, flows := slices.Clone(items(s, actor)), s.plants.pools, s.plants.plantFlows
				if at == "admit" {
					if tc.name == "death" {
						requireSameRefusal(t, s, cmd.Action, gatherEntity(id, "material.unknown", 2), "not_gatherable")
					} else {
						requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", tc.reason)
					}
				} else {
					n := 1
					if at == "commit" {
						n = 6
					}
					for range n {
						stepActions(t, s)
					}
					requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", tc.reason)
				}
				if !slices.Equal(held, items(s, actor)) || pools != s.plants.pools || flows != s.plants.plantFlows {
					t.Fatal("failed operation transferred stock")
				}
			})
		}
	}
}

func TestW5GatherContention(t *testing.T) {
	s := gatherTree(t)
	a := workCommand(s, "cmd_firstpick", gatherEntity("ent_000030", "food.nut", 0))
	b := a
	b.CommandID, b.CreatureID = "cmd_laterpick", "ent_000002"
	for _, cmd := range []c.ActionCommand{b, a} {
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	}
	for range 5 {
		stepActions(t, s)
	}
	requireOutcome(t, outcomeOf(t, s, a.CommandID), "completed", "")
	requireOutcome(t, outcomeOf(t, s, b.CommandID), "failed", "depleted")
	if !slices.Equal(items(s, a.CreatureID), []c.ItemStack{stack("food.nut", 1)}) || len(items(s, b.CreatureID)) != 0 || s.plants.HarvestedMass != 2 || s.plants.HarvestedNutrients != 1 {
		t.Fatal("double credit")
	}
	tap := workCommand(s, "cmd_abortpick", gatherEntity("ent_000030", "material.sap", 1))
	requireOutcome(t, s.SubmitAction(tap, &StepOutput{}), "accepted", "")
	stepActions(t, s)
	other := workCommand(s, "cmd_abortwith", gatherAction("scn_000002"))
	other.SupersedesCommandID = &tap.CommandID
	requireOutcome(t, runAction(t, s, other), "completed", "")
	requireOutcome(t, outcomeOf(t, s, tap.CommandID), "cancelled", "superseded")
	if s.Entity("ent_000030").Resource.Quantity != 4 || s.plants.HarvestedMass != 2 || itemCount(s.Entity(a.CreatureID).Inventory, "material.sap") != 0 {
		t.Fatal("charged cancelled harvest")
	}
}

func TestW5GatherNodes(t *testing.T) {
	const actor, id = "ent_000001", "ent_000030"
	for _, rate := range []float64{0, 0.5} {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			n := logNode(id, rate)
			n.Resource.Quantity = 2
			s := nodeWorld(t, 100, n, workCreature(actor, 8, 8))
			before := s.BlockSummary()
			cmd := workCommand(s, "cmd_takenode1", gatherEntity(id, "", 0))
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
			stepActions(t, s)
			if act := s.Entity(actor).Activity; act == nil || act.TargetPosition == nil || *act.TargetPosition != n.Transform.Position {
				t.Fatal("missing node activity", act)
			}
			for range 11 {
				stepActions(t, s)
			}
			if s.Entity(id).Resource.Quantity != 2 || len(items(s, actor)) != 0 {
				t.Fatal("early transfer")
			}
			out := stepActions(t, s)
			if len(out.Events) != 3 {
				t.Fatal(out)
			}
			debit, credit := out.Events[0].Payload.ResourceChangedEvent, out.Events[1].Payload.InventoryChangedEvent
			if debit == nil || *debit != (c.ResourceChangedEvent{EntityID: id, ResourceType: "block.log", Delta: -1, QuantityAfter: 1}) ||
				credit == nil || *credit != change("block.log", 1, 1) || !slices.Equal(out.Events[0].SubjectIDs, []c.EntityID{id}) {
				t.Fatal(debit, credit, out.Events[0].SubjectIDs)
			}
			for _, d := range out.Events {
				wireDraft(t, s, d)
				if d.ActorID == nil || *d.ActorID != actor || d.CorrelationID == nil || *d.CorrelationID != c.CorrelationID(cmd.CommandID) {
					t.Fatal(d)
				}
			}
			s = requireRestores(t, s, "node transfer")
			if !s.SubmitAction(cmd, &StepOutput{}).Replayed {
				t.Fatal("lost duplicate")
			}
			requireOutcome(t, runAction(t, s, workCommand(s, "cmd_takenode2", gatherEntity(id, "block.log", 100))), "completed", "")
			if s.Entity(id).Resource.Quantity != 0 || !slices.Equal(items(s, actor), []c.ItemStack{stack("block.log", 2)}) || s.BlockSummary() != before || len(gatherTargets(mustObserve(t, s, actor))) != 0 {
				t.Fatal("incorrect node exhaustion")
			}
			requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_takenode3", gatherEntity(id, "", 0)), &StepOutput{}), "rejected", "depleted")
		})
	}
}

func TestW5GatherVisibility(t *testing.T) {
	const actor = "ent_000001"
	var nodes []c.Entity
	nodes = append(nodes, workCreature(actor, 8, 8))
	for i := range 40 {
		n := logNode(c.EntityID(fmt.Sprintf("ent_%06d", 100-i)), 0)
		n.AssetID = "test.bush"
		n.Transform.Position = c.Vec3{X: 5 + float64(i)/100, Y: 1.5, Z: 4.25}
		if i != 1 {
			n.Resource.Quantity = 1
		}
		nodes = append(nodes, n)
	}
	s := nodeWorld(t, 100, nodes...)
	s.bundle.manifest.Perception.MaxVisibleEntities = 36
	obs := mustObserve(t, s, actor)
	if ids := gatherTargets(obs); len(ids) != 32 || ids[0] != "ent_000100" || ids[1] != "ent_000098" || ids[31] != "ent_000068" {
		t.Fatal("target order, filtering or cap", ids)
	}
	s.bundle.manifest.Perception.MaxVisibleEntities = 2
	if ids := gatherTargets(mustObserve(t, s, actor)); !slices.Equal(ids, []c.EntityID{"ent_000100"}) {
		t.Fatal("target outside observation", ids)
	}
	setItems(t, s, actor, fullStacks(16)...)
	if ids := gatherTargets(mustObserve(t, s, actor)); len(ids) != 0 {
		t.Fatal("no capacity", ids)
	}
}

func TestW5GatherIsland(t *testing.T) {
	s := islandState(t)
	nav, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id   c.EntityID
		item c.Slug
		feet Cell
		left int64
	}{
		{"ent_000010", "food.berry", Cell{265, 18, 252}, 6},
		{"ent_000011", "material.twig", Cell{245, 19, 243}, 19},
	} {
		if !nav.Standable(tc.feet) {
			t.Errorf("invalid test position %v", tc.feet)
		}
		placeCreature(t, s, "ent_000001", tc.feet)
		obs := mustObserve(t, s, "ent_000001")
		if !slices.Contains(gatherTargets(obs), tc.id) {
			t.Errorf("missing %s from %v", tc.id, gatherTargets(obs))
		}
		cmd := workCommand(s, "cmd_island"+string(tc.id[4:]), gatherEntity(tc.id, tc.item, 0))
		requireOutcome(t, runAction(t, s, cmd), "completed", "")
		if s.Entity(tc.id).Resource.Quantity != tc.left {
			t.Fatal(s.Entity(tc.id).Resource)
		}
	}
	requireSoilStep(t, s.checkPlantBalance())
}

func TestW5GatherScenery(t *testing.T) {
	s := harvestWorld(t)
	cmd := workCommand(s, "cmd_selectsap", pickProduct("scn_000001", "material.sap"))
	requireOutcome(t, runAction(t, s, cmd), "completed", "")
	if s.plants.Records[0].quantity("material.sap") != 2 || s.plants.HarvestedMass != 3 || s.plants.HarvestedNutrients != 1 || len(s.scenery) != 0 {
		t.Fatal("wrong scenery owner")
	}
	g := gatherAction("scn_000002")
	g.GatherParams.MaxQuantity = new(int64(100))
	requireOutcome(t, runAction(t, s, workCommand(s, "cmd_takeone01", g)), "completed", "")
	if s.gathersLeft(1) != 1 || !slices.Equal(items(s, "ent_000001"), []c.ItemStack{stack("material.reed", 1), stack("material.sap", 1)}) {
		t.Fatal("static use granted a batch")
	}
	g.GatherParams.TargetEntityID = new(c.EntityID("ent_000001"))
	requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_ambiguous", g), &StepOutput{}), "rejected", "invalid_params")
}

func TestW5GatherAuthorship(t *testing.T) {
	for _, clear := range []bool{false, true} {
		if err := bundleError(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
			tree := workCrate()
			tree.Kind, tree.AssetID = "flora", "test.bush"
			m.Soil.Profiles = []c.SoilProfile{{Material: "stone", CapacityMm: 100}}
			seedTestPlants(t, m, []c.Entity{tree})
			m.Scenery[1].Species = &m.Vegetation.Species[0].Slug
			if clear {
				m.Scenery[1].Gather = nil
			} else {
				m.Scenery[1].Clear = nil
			}
		}); err == nil {
			t.Errorf("accepted species with static yield, clear=%v", clear)
		}
	}
	for _, edit := range []func(*c.SceneryGather){
		func(g *c.SceneryGather) { g.Yields[0].Quantity = 2 },
		func(g *c.SceneryGather) { g.Yields = append(g.Yields, stack("block.log", 1)) },
		func(g *c.SceneryGather) { g.DurationMillis = 0 },
		func(g *c.SceneryGather) { g.Uses = 0 },
	} {
		if err := bundleError(t, func(m *c.WorldManifest, _ *c.AssetManifest) { edit(m.Scenery[1].Gather) }); err == nil {
			t.Error("invalid static gather accepted")
		}
	}
}
