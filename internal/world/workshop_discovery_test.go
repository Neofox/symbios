package world

import (
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// Run the same command on two independent copies so that the ID, tick and
// inventory are identical. A guess must not reveal even a different timing.
func requireSameRefusal(t *testing.T, s *State, hidden, unknown c.ActionParams, why c.ActionReasonCode) {
	t.Helper()
	refuse := func(p c.ActionParams) c.ActionOutcome {
		t.Helper()
		w := s.Clone()
		cmd := workCommand(w, "cmd_guess001", p)
		if _, err := c.Encode(cmd); err != nil {
			t.Fatal(err)
		}
		var out StepOutput
		o := w.SubmitAction(cmd, &out)
		requireOutcome(t, o, "rejected", why)
		if worldHash(t, w) != worldHash(t, s) || len(out.Events) != 1 ||
			!slices.Equal(statuses(out), []c.ActionStatus{"rejected"}) {
			t.Fatal("guess produced side effects", out)
		}
		return o
	}
	if !reflect.DeepEqual(refuse(hidden), refuse(unknown)) {
		t.Fatal("guesses had different outcomes")
	}
}

func TestW6Discovery(t *testing.T) {
	const actor = "ent_000001"
	t.Run("unheld station", func(t *testing.T) {
		s, _ := placementWorld(t)
		setItems(t, s, actor)
		place := func(item c.Slug, at c.BlockPos) c.ActionParams {
			return c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: item, Cell: at}}
		}
		// Only the hidden bench's far edge crosses the placement bounds.
		placeCreature(t, s, actor, Cell{29, 3, 13})
		for _, at := range []c.BlockPos{blockPos(30, 3, 13), blockPos(29, 3, 13)} {
			requireSameRefusal(t, s, place("test.bench", at), place("test.unknown", at), "insufficient_resources")
		}
		outside := blockPos(31, 3, 13)
		requireSameRefusal(t, s, place("test.bench", outside), place("test.unknown", outside), "out_of_bounds")
		for y := 3; y < 7; y++ {
			writeCell(s, Cell{28, y, 13}, bt.Stone)
		}
		hidden := blockPos(27, 3, 13)
		requireSameRefusal(t, s, place("test.bench", hidden), place("test.unknown", hidden), "unknown_target")
		requireSameRefusal(t, s, buildAction("block.plank", 27, 3, 13), buildAction("block.unknown", 27, 3, 13), "unknown_target")
		far := blockPos(12, 3, 13)
		requireSameRefusal(t, s, place("test.bench", far), place("test.unknown", far), "target_out_of_range")
	})
	t.Run("unheld block", func(t *testing.T) {
		s := workWorld(t)
		requireSameRefusal(t, s, buildAction("block.plank", 9, 3, 7), buildAction("block.unknown", 9, 3, 7), "insufficient_resources")
	})
	t.Run("unheld seed", func(t *testing.T) {
		s := gardenWorld(t, 500)
		setItems(t, s, actor, stack(waterItem, 2))
		sow := func(item c.Slug) c.ActionParams {
			return c.ActionParams{PlantParams: &c.PlantParams{ItemType: item, Cell: blockPos(8, 3, 8)}}
		}
		requireSameRefusal(t, s, sow("seed.flax"), sow("seed.unknown"), "insufficient_resources")
		placeCreature(t, s, actor, Cell{8, 3, 5})
		requireSameRefusal(t, s, sow("seed.flax"), sow("seed.unknown"), "target_out_of_range")
	})
	t.Run("product outside visible list", func(t *testing.T) {
		s := gatherTree(t)
		s.bundle.manifest.Perception.MaxVisibleEntities = 1
		requireSameRefusal(t, s, gatherEntity("ent_000030", "food.nut", 1), gatherEntity("ent_000030", "food.unknown", 1), "not_gatherable")
	})
	t.Run("harvest with required tool", func(t *testing.T) {
		plants := harvestWorld(t)
		s := workWorldWith(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
			*m = plants.bundle.manifest
			m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: "tool.knife"})
			m.Workshop.Tools = []c.ToolRule{{ItemType: "tool.knife", Uses: []c.ToolUse{{Action: "gather", Target: "material.sap", SpeedDivisor: 1, Required: true}}}}
		})
		const tree = "scn_000001"
		sap, unknown := pickProduct(tree, "material.sap"), pickProduct(tree, "material.unknown")
		for _, full := range []bool{false, true} {
			if full {
				setItems(t, s, actor, fullStacks(16)...)
			}
			if slices.ContainsFunc(observedScenery(t, mustObserve(t, s, actor), tree).Products, func(p c.PlantProduct) bool { return p.ItemType == "material.sap" }) {
				t.Fatal("sap visible without knife")
			}
			sap.GatherParams.ToolItemType, unknown.GatherParams.ToolItemType = nil, nil
			requireSameRefusal(t, s, sap, unknown, "not_gatherable")
			sap.GatherParams.ToolItemType, unknown.GatherParams.ToolItemType = ptr(c.Slug("tool.knife")), ptr(c.Slug("tool.knife"))
			requireSameRefusal(t, s, sap, unknown, "not_gatherable")
		}
		setItems(t, s, actor, append(fullStacks(15), stack("tool.knife", 1))...)
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_knownsap", sap), &StepOutput{}), "rejected", "inventory_full")
		setItems(t, s, actor, stack("tool.knife", 1))
		requireOutcome(t, runAction(t, s, workCommand(s, "cmd_takepaid", sap)), "completed", "")
	})
	t.Run("omitted product behind a tool", func(t *testing.T) {
		// A sap prop needs a knife. Without one, a request that names no
		// product must refuse exactly like an unknown product, whatever
		// stock remains.
		s := workWorldWith(t, toolCatalog)
		const sapProp = "scn_000001"
		omitted, unknown := gatherAction(sapProp), pickProduct(sapProp, "material.unknown")
		requireSameRefusal(t, s, omitted, unknown, "not_gatherable")
		s.scenery = append(s.scenery, sceneryState{ID: sapProp, GathersLeft: new(int64(0))})
		requireSameRefusal(t, s, omitted, unknown, "not_gatherable")

		// On a plant, products behind a missing tool do not make an
		// omitted request ambiguous. Only the nut remains.
		plants := harvestWorld(t)
		w := workWorldWith(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
			*m = plants.bundle.manifest
			m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: "tool.knife"})
			m.Workshop.Tools = []c.ToolRule{{ItemType: "tool.knife", Uses: []c.ToolUse{{Action: "gather", Target: "material.sap", SpeedDivisor: 1, Required: true}}}}
		})
		const tree = "scn_000001"
		requireOutcome(t, w.SubmitAction(workCommand(w, "cmd_nutonly1", gatherAction(tree)), &StepOutput{}), "accepted", "")
		stepActions(t, w)
		restored := requireRestores(t, w, "mid nut")
		for len(w.actions) > 0 {
			if !reflect.DeepEqual(stepActions(t, w), stepActions(t, restored)) {
				t.Fatal("diverged")
			}
		}
		requireOutcome(t, outcomeOf(t, w, "cmd_nutonly1"), "completed", "")
		if !slices.Equal(items(w, actor), []c.ItemStack{stack("food.nut", 1)}) {
			t.Fatal("omitted request took", items(w, actor))
		}
		setItems(t, w, actor, stack("tool.knife", 1))
		requireOutcome(t, w.SubmitAction(workCommand(w, "cmd_bothseen", gatherAction(tree)), &StepOutput{}), "rejected", "invalid_params")

		// A node whose supply needs a knife refuses an omitted product and
		// an unknown one alike.
		b, err := workBundle(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
			m.ResourceSupplies = []c.ResourceSupply{{ItemType: "block.log", DurationMillis: 1250, Renewable: true}}
			m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: "tool.knife"})
			m.Workshop.Tools = []c.ToolRule{{ItemType: "tool.knife", Uses: []c.ToolUse{{Action: "gather", Target: "block.log", SpeedDivisor: 1, Required: true}}}}
		})
		if err != nil {
			t.Fatal(err)
		}
		node := logNode("ent_000004", 0)
		node.Resource.Quantity = 2
		n, err := NewState(b, []c.Entity{workCreature(actor, 8, 8), node})
		if err != nil {
			t.Fatal(err)
		}
		requireSameRefusal(t, n, gatherEntity("ent_000004", "", 0), gatherEntity("ent_000004", "food.unknown", 0), "not_gatherable")
		n.Entity("ent_000004").Resource.Quantity = 0
		requireSameRefusal(t, n, gatherEntity("ent_000004", "", 0), gatherEntity("ent_000004", "food.unknown", 0), "not_gatherable")
	})
	t.Run("ordinary landmark and admitted walk", func(t *testing.T) {
		s := stationCraftWorld(t)
		walk := func(id c.EntityID) c.ActionParams {
			return c.ActionParams{MoveToParams: &c.MoveToParams{TargetEntityID: &id}}
		}
		placeCreature(t, s, actor, Cell{13, 3, 9})
		cmd := workCommand(s, "cmd_walkwork", walk("ent_bench"))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		step := jobClockStep(t, s)
		step()
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "running", "")
		// Lose sight after starting. A nearer visible entity now displaces
		// the destination from the capped list.
		s.bundle.manifest.Perception.MaxVisibleEntities = 1
		placeCreature(t, s, "ent_000002", Cell{14, 3, 9})
		if visible := s.visibleEntities(*s.Entity(actor)); len(visible) != 1 || visible[0].EntityID != "ent_000002" {
			t.Fatal(visible)
		}
		for range 60 {
			step()
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "completed", "")
		requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_landmark", walk("ent_000030")), &StepOutput{}), "accepted", "")
	})
}
