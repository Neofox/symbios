package world

import (
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func toolCatalog(m *c.WorldManifest, _ *c.AssetManifest) {
	m.Scenery[0].Gather = &c.SceneryGather{DurationMillis: 500, Uses: 2, Yields: []c.ItemStack{stack("material.sap", 1)}}
	m.Scenery[1].Gather.DurationMillis = 2001
	m.Recipes[0].ToolItemType = new(c.Slug("tool.knife"))
	m.Workshop.Tools = []c.ToolRule{
		{ItemType: "tool.knife", Uses: []c.ToolUse{
			{Action: "gather", Target: "material.sap", SpeedDivisor: 1, Required: true},
			{Action: "gather", Target: "material.reed", SpeedDivisor: 2},
		}},
		{ItemType: "tool.axe", Uses: []c.ToolUse{{Action: "clear", Target: "test.tree", SpeedDivisor: 2}}},
		{ItemType: "tool.pick", Uses: []c.ToolUse{
			{Action: "dig", Target: "stone", SpeedDivisor: 2},
			{Action: "dig", Target: "ore", SpeedDivisor: 2},
		}},
		{ItemType: "tool.spade", Uses: []c.ToolUse{{Action: "dig", Target: "dirt", SpeedDivisor: 2}}},
	}
	for _, tool := range m.Workshop.Tools {
		m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: tool.ItemType})
	}
}

func TestW6ToolTiming(t *testing.T) {
	const actor = "ent_000001"
	const tree, bush = "scn_000001", "scn_000002"
	t.Run("round milliseconds before ticks", func(t *testing.T) {
		s := workWorldWith(t, toolCatalog)
		setItems(t, s, actor, stack("tool.knife", 1))
		gotMS, why := s.toolDuration(s.Entity(actor), "gather", "material.reed", new(c.Slug("tool.knife")), 2001)
		if why != "" {
			t.Fatal(why)
		}
		if gotMS != 1001 || s.ticksFor(gotMS) != 11 {
			t.Fatal(gotMS)
		}
	})
	sap := gatherAction(tree)
	sap.GatherParams.ToolItemType = new(c.Slug("tool.knife"))
	reed := gatherAction(bush)
	reed.GatherParams.ToolItemType = new(c.Slug("tool.knife"))
	clear := clearAction(tree)
	clear.ClearParams.ToolItemType = new(c.Slug("tool.axe"))
	stone := digAction(9, 2, 7)
	stone.DigParams.ToolItemType = new(c.Slug("tool.pick"))
	dirt := digAction(9, 2, 9)
	dirt.DigParams.ToolItemType = new(c.Slug("tool.spade"))
	craft := craftAction("recipe.plank")
	craft.CraftParams.ToolItemType = new(c.Slug("tool.knife"))

	for _, tc := range []struct {
		name   string
		action c.ActionParams
		tool   c.Slug
		ticks  c.Tick
	}{
		{"tap", sap, "tool.knife", 5},
		{"cut", reed, "tool.knife", 11},
		{"fell", clear, "tool.axe", 5},
		{"mine", stone, "tool.pick", 30},
		{"excavate", dirt, "tool.spade", 10},
		{"retained craft", craft, "tool.knife", 20},
		{"bare hands despite knife", gatherAction(bush), "", 21},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := workWorldWith(t, toolCatalog)
			carried := tc.tool
			if carried == "" {
				carried = "tool.knife"
			}
			setItems(t, s, actor, stack("block.log", 1), stack(carried, 1))
			cmd := workCommand(s, "cmd_tooltime01", tc.action)
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
			if s.actions[0].DoneAt != tc.ticks || s.Entity(actor).Creature.HeldItem != nil {
				t.Fatalf("admission: %+v", s.actions[0])
			}
			steps := func(w *State) func() StepOutput {
				return scheduledSteps(t, w, WeatherSystem{}, RainSystem{}, SoilSystem{}, LiquidSystem{}, VegetationSystem{}, ResourceSystem{}, ActionSystem{})
			}
			step := steps(s)
			bad := s.Clone()
			bad.actions[0].DoneAt++
			rejectTimedSave(t, bad)
			step()
			if held := s.Entity(actor).Creature.HeldItem; (held == nil) != (tc.tool == "") || held != nil && *held != tc.tool {
				t.Fatalf("held %v, want %s", held, tc.tool)
			}
			r := requireRestores(t, s, "tool in hand")
			resume := steps(r)
			for s.Tick < tc.ticks {
				if !reflect.DeepEqual(step(), resume()) {
					t.Fatal("replay diverged", s.Tick)
				}
			}
			requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "completed", "")
			if s.Entity(actor).Creature.HeldItem != nil || itemCount(s.Entity(actor).Inventory, carried) != 1 || hash(t, s) != hash(t, r) {
				t.Fatal("tool or state mismatch", items(s, actor))
			}
		})
	}
	t.Run("ore uses the admitted material", func(t *testing.T) {
		s := workWorldWith(t, toolCatalog)
		setItems(t, s, actor, stack("tool.pick", 1))
		writeCell(s, Cell{9, 2, 7}, 15) // ore
		cmd := workCommand(s, "cmd_toolore01", stone)
		requireOutcome(t, runAction(t, s, cmd), "completed", "")
		if s.Tick != 40 || itemCount(s.Entity(actor).Inventory, "block.ore") != 1 {
			t.Fatal(s.Tick, items(s, actor))
		}
	})
	t.Run("a new plant stage changes base cost within the same tick", func(t *testing.T) {
		// Fruiting bark adds one millisecond. After axe and tick rounding,
		// the longest component takes four ticks in either stage.
		mature := harvestWorld(t).bundle.manifest
		s := workWorldWith(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
			toolCatalog(m, cat)
			m.Clock, m.Climate, m.Soil, m.Vegetation = mature.Clock, mature.Climate, mature.Soil, mature.Vegetation
			m.Scenery[0] = mature.Scenery[0]
			sp := &m.Vegetation.Species[0]
			m.Workshop.Tools[1].Uses[0].Target = sp.Slug
			sp.Yields[2].DurationMs = 601
			sp.Yields[3].DurationMs = 602
			sp.Yields[3].Stages = []c.GrowthStage{"fruiting"}
		})
		setItems(t, s, actor, stack("tool.axe", 1))
		cmd := workCommand(s, "cmd_costshift", clear)
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		stepActions(t, s)
		s.plants.Records[0].ProgressPermille = 1000
		requireSoilStep(t, s.vegetationStep(&StepOutput{}))
		s = requireRestores(t, s, "expired bark")
		if s.plants.Records[0].Stage != "mature" || s.actions[0].DoneAt != 4 {
			t.Fatal(s.plants.Records[0].Stage, s.actions[0])
		}
		for range 3 {
			stepActions(t, s)
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", "precondition_failed")
		if s.isCleared(0) || itemCount(s.Entity(actor).Inventory, "block.log") != 0 || s.Entity(actor).Creature.HeldItem != nil {
			t.Fatal("spent a changed price")
		}
	})
	t.Run("requires applicable selected and carried tool", func(t *testing.T) {
		s := workWorldWith(t, toolCatalog)
		cmd := workCommand(s, "cmd_noknife01", sap)
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "precondition_failed")
		setItems(t, s, actor, stack("tool.axe", 1), stack("tool.knife", 1))
		cmd = workCommand(s, "cmd_noknife02", gatherAction(tree))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "precondition_failed")
		cmd = workCommand(s, "cmd_badtool01", gatherAction(bush))
		cmd.Action.GatherParams.ToolItemType = new(c.Slug("tool.axe"))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "precondition_failed")
	})
	t.Run("change tools after admission", func(t *testing.T) {
		s := workWorldWith(t, toolCatalog)
		setItems(t, s, actor, stack("tool.knife", 1))
		cmd := workCommand(s, "cmd_toolcopy01", gatherAction(bush))
		cmd.Action.GatherParams.ToolItemType = new(c.Slug("tool.knife"))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		*cmd.Action.GatherParams.ToolItemType = "tool.axe"
		stepActions(t, s)
		if held := s.Entity(actor).Creature.HeldItem; held == nil || *held != "tool.knife" {
			t.Fatal("admitted tool changed")
		}
		setItems(t, s, actor, stack("tool.axe", 1))
		for range 10 {
			stepActions(t, s)
		}
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", "precondition_failed")
		if s.Entity(actor).Creature.HeldItem != nil || s.gathersLeft(1) != 2 {
			t.Fatal("tool retained in hand or stock changed")
		}
	})
	t.Run("lost tool before craft", func(t *testing.T) {
		s := workWorldWith(t, toolCatalog)
		setItems(t, s, actor, stack("block.log", 1), stack("tool.knife", 1))
		cmd := workCommand(s, "cmd_toolcraft", craft)
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		setItems(t, s, actor, stack("block.log", 1))
		out := stepActions(t, s)
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "failed", "unknown_target")
		if !slices.Equal(statuses(out), []c.ActionStatus{"failed"}) || len(out.Events) != 1 || s.Entity(actor).Creature.HeldItem != nil {
			t.Fatal("failed craft entered running or mutated state", out)
		}
	})
	t.Run("cancel clears held tool", func(t *testing.T) {
		s := workWorldWith(t, toolCatalog)
		setItems(t, s, actor, stack("tool.knife", 1))
		cmd := workCommand(s, "cmd_toolcancel", reed)
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		stepActions(t, s)
		next := workCommand(s, "cmd_toolother", gatherAction(bush))
		next.SupersedesCommandID = &cmd.CommandID
		requireOutcome(t, s.SubmitAction(next, &StepOutput{}), "accepted", "")
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "cancelled", "superseded")
		if s.Entity(actor).Creature.HeldItem != nil {
			t.Fatal("held tool after cancellation")
		}
	})
	t.Run("cleared target still has a verifiable cost", func(t *testing.T) {
		s := workWorldWith(t, toolCatalog)
		setItems(t, s, actor, stack("tool.knife", 1))
		cmd := workCommand(s, "cmd_toolstale", reed)
		bindTestKernel(t, s, ActionSystem{})
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		s.setScenery(1, sceneryState{Cleared: true})
		r := requireRestores(t, s, "lost target")
		stepActions(t, r)
		requireOutcome(t, outcomeOf(t, r, cmd.CommandID), "failed", "already_cleared")
		s.actions[0].DoneAt++
		rejectTimedSave(t, s)
	})
}

func rejectTimedSave(t *testing.T, s *State) {
	t.Helper()
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(raw, s.bundle); err == nil {
		t.Fatal("restored corrupt action")
	}
}

func TestW6LostPlantTiming(t *testing.T) {
	// A node elsewhere can offer the same item at the same price. The
	// founder identity still belongs to the plant after its retirement.
	tree := gatherTree(t)
	b, err := workBundle(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
		*m = tree.bundle.manifest
		m.ResourceSupplies = []c.ResourceSupply{{ItemType: "material.sap", DurationMillis: 700}}
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, tree.Entities())
	if err != nil {
		t.Fatal(err)
	}
	bindTestKernel(t, s, ActionSystem{})
	cmd := workCommand(s, "cmd_lostplant", gatherEntity("ent_000030", "material.sap", 1))
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	if !s.Remove("ent_000030") {
		t.Fatal("retiring founder")
	}
	r := requireRestores(t, s, "retired founder")
	stepActions(t, r)
	requireOutcome(t, outcomeOf(t, r, cmd.CommandID), "failed", "unknown_target")
	s.actions[0].Harvest.Species = ""
	rejectTimedSave(t, s)
}

func TestW6ToolAdmission(t *testing.T) {
	b, err := workBundle(t, toolCatalog)
	if err != nil {
		t.Fatal(err)
	}
	actor := workCreature("ent_000001", 8, 8)
	actor.Creature.HeldItem = new(c.Slug("tool.axe"))
	actor.Inventory.Items = []c.ItemStack{stack("tool.axe", 1), stack("tool.knife", 1)}
	opening, err := NewState(b, []c.Entity{actor})
	if err != nil {
		t.Fatal(err)
	}
	bindTestKernel(t, opening, ActionSystem{})
	t.Run("accepted gather", func(t *testing.T) {
		s := opening.Clone()
		bare := workCommand(s, "cmd_barehands", gatherAction("scn_000001"))
		requireOutcome(t, s.SubmitAction(bare, &StepOutput{}), "rejected", "precondition_failed")
		if held := s.Entity(actor.ID).Creature.HeldItem; held == nil || *held != "tool.axe" {
			t.Fatal("refusal changed the prior attachment")
		}
		cmd := workCommand(s, "cmd_handtool1", gatherAction("scn_000001"))
		cmd.Action.GatherParams.ToolItemType = new(c.Slug("tool.knife"))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		s = requireRestores(t, s, "accepted gather after idle attachment")
		if s.Entity(actor.ID).Creature.HeldItem != nil {
			t.Fatal("accepted action retained an earlier attachment")
		}
		stepActions(t, s)
		var out StepOutput
		if !s.SubmitAction(cmd, &out).Replayed || len(out.Events) != 0 {
			t.Fatal("expected a side-effect-free replay")
		}
		if held := s.Entity(actor.ID).Creature.HeldItem; held == nil || *held != "tool.knife" {
			t.Fatal("replay changed the active tool")
		}
	})
	t.Run("running walk", func(t *testing.T) {
		s := opening.Clone()
		cmd := workCommand(s, "cmd_walktool1", moveAction(4.25, 1.5, 7.25))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		stepActions(t, s)
		requireOutcome(t, outcomeOf(t, s, cmd.CommandID), "running", "")
		s = requireRestores(t, s, "running walk after idle attachment")
		if s.Entity(actor.ID).Creature.HeldItem != nil || !slices.Equal(items(s, actor.ID), actor.Inventory.Items) {
			t.Fatal("walk kept an attachment or spent an item")
		}
	})
}
