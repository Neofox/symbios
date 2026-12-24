package world

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func personalCatalog(m *c.WorldManifest, _ *c.AssetManifest) {
	m.Actions = append(m.Actions,
		c.ActionDefinition{Kind: "inspect", Target: "entity", RangeMeters: 2, MaxDurationMillis: 1000},
		c.ActionDefinition{Kind: "eat", Target: "entity_or_item", RangeMeters: 1.5, MaxDurationMillis: 2000},
		c.ActionDefinition{Kind: "drink", Target: "entity_item_or_source", RangeMeters: 1.5, MaxDurationMillis: 2000},
		c.ActionDefinition{Kind: "rest", Target: "optional_entity", RangeMeters: 2, MaxDurationMillis: 3600000, Interruptible: true},
		c.ActionDefinition{Kind: "sleep", Target: "optional_entity", RangeMeters: 2, MaxDurationMillis: 43200000, Interruptible: true},
		c.ActionDefinition{Kind: "wait", Target: "none", MaxDurationMillis: 600000, Interruptible: true})
	for i := range m.Workshop.Items {
		item := &m.Workshop.Items[i]
		if item.ItemType == "food.apple" {
			item.Edible = true
		}
		if item.ItemType == waterItem {
			item.Drinkable = new(true)
		}
	}
	m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: "food.juice", Drinkable: new(true)})
}

func personalWorld(t *testing.T) *State {
	t.Helper()
	s := workWorldWith(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
		drawCatalog(m, cat)
		personalCatalog(m, cat)
	})
	e := s.Entity("ent_000030")
	e.Kind, e.Affordances = c.EntityKindFurniture, []c.ActionKind{"inspect", "rest", "sleep"}
	return s
}

// servedTo is what the needs should be after a meal or a drink.
func (s *State) servedTo(cmd c.ActionCommand, n c.Needs) c.Needs {
	item, drinks := c.Slug(""), false
	if e := cmd.Action.EatParams; e != nil {
		id := e.TargetEntityID
		if id == nil {
			id = (*c.EntityID)(e.SceneryID)
		}
		if e.ItemType != nil {
			item = *e.ItemType
		} else if p, ok := s.plant(c.PlantKey(*id)); ok {
			item = s.bundle.mealOf(s.bundle.species[p.Species])
		}
	} else if d := cmd.Action.DrinkParams; d != nil {
		if drinks = true; d.ItemType != nil {
			item = *d.ItemType
		}
	}
	if i, ok := s.bundle.itemRule(item); ok {
		n.Satiety = min(1, math.Round((n.Satiety+float64(i.Nutrition)/1000)*1e6)/1e6)
	}
	if drinks {
		n.Hydration = min(1, math.Round((n.Hydration+0.25)*1e6)/1e6)
	}
	return n
}

func personalCheck(t *testing.T, s *State, cmd c.ActionCommand, opening c.Needs, out StepOutput, want c.ActionStatus) {
	t.Helper()
	actor := s.Entity(cmd.CreatureID)
	if want == c.ActionStatusCompleted {
		opening = s.servedTo(cmd, opening)
	}
	// Some minutes may have gone by, and a little of each need with them.
	n := actor.Creature.Needs
	if !near(n.Satiety, opening.Satiety) || !near(n.Hydration, opening.Hydration) || !near(n.Energy, opening.Energy) || actor.Creature.Asleep {
		t.Fatalf("%+v, want the needs %+v", actor.Creature, opening)
	}
	terminal := 0
	for _, d := range out.Events {
		wireDraft(t, s, d)
		if e := d.Payload.ActionStatusChangedEvent; e != nil && e.CommandID == cmd.CommandID && Terminal(e.Status) {
			if e.Status != want {
				t.Fatal(e)
			}
			terminal++
		}
	}
	if terminal != 1 {
		t.Fatal(eventsJSON(t, out.Events))
	}
	var retry StepOutput
	if o := s.SubmitAction(cmd, &retry); !o.Replayed || o.Status != want || len(retry.Events) > 0 {
		t.Fatal("replay", o, retry)
	}
}

func personalRun(t *testing.T, s *State, cmd c.ActionCommand, ticks c.Tick) StepOutput {
	t.Helper()
	actor := s.Entity(cmd.CreatureID)
	opening := actor.Creature.Needs
	if _, err := c.Encode(cmd); err != nil {
		t.Fatal(err)
	}
	var out StepOutput
	requireOutcome(t, s.SubmitAction(cmd, &out), "accepted", "")
	if actor.Creature.Asleep || s.actions[0].DoneAt != s.Tick+ticks {
		t.Fatal(actor, s.actions)
	}
	step := jobClockStep(t, s)
	for i := range ticks {
		v := step()
		if i != ticks-1 && actor.Creature.Asleep != (cmd.Action.SleepParams != nil) {
			t.Fatal(i, actor)
		}
		out.Events = append(out.Events, v.Events...)
	}
	if !slices.Equal(statuses(out), []c.ActionStatus{"accepted", "running", "completed"}) {
		t.Fatal(eventsJSON(t, out.Events))
	}
	personalCheck(t, s, cmd, opening, out, "completed")
	return out
}

func TestW6Personal(t *testing.T) {
	const id, seat = "ent_000001", "ent_000030"
	sit := new(c.EntityID(seat))
	sleep := func(ms int64) c.ActionParams {
		return c.ActionParams{SleepParams: &c.SleepParams{MaxDurationMillis: &ms}}
	}
	rest := func(ms int64) c.ActionParams { return c.ActionParams{RestParams: &c.RestParams{DurationMillis: ms}} }
	wait := func(ms int64) c.ActionParams { return c.ActionParams{WaitParams: &c.WaitParams{DurationMillis: ms}} }
	eat := func(item c.Slug) c.ActionParams { return c.ActionParams{EatParams: &c.EatParams{ItemType: &item}} }
	drink := func(item c.Slug) c.ActionParams { return c.ActionParams{DrinkParams: &c.DrinkParams{ItemType: &item}} }
	offers := func(s *State, kind c.ActionKind) bool {
		return slices.ContainsFunc(mustObserve(t, s, id).AvailableActions, func(a c.AvailableAction) bool { return a.Kind == kind })
	}

	t.Run("inspect current public projection", func(t *testing.T) {
		s := personalWorld(t)
		cmd := workCommand(s, "cmd_inspect01", c.ActionParams{InspectParams: &c.InspectParams{TargetEntityID: seat}})
		out := personalRun(t, s, cmd, 10)
		if len(out.Events) != 4 {
			t.Fatal(eventsJSON(t, out.Events))
		}
		d := out.Events[2]
		e := d.Payload.InspectedEvent
		if e == nil || !reflect.DeepEqual(e.Entity, mustObserve(t, s, id).VisibleEntities[0]) || !slices.Equal(d.SubjectIDs, []c.EntityID{seat}) || d.CorrelationID == nil || *d.CorrelationID != c.CorrelationID(cmd.CommandID) {
			t.Fatal(d)
		}
	})
	t.Run("absent servings", func(t *testing.T) {
		for _, tc := range []struct {
			known  c.Slug
			action func(c.Slug) c.ActionParams
		}{{"food.apple", eat}, {"food.juice", drink}} {
			t.Run(tc.action(tc.known).Kind(), func(t *testing.T) {
				s := personalWorld(t)
				for i, item := range []c.Slug{tc.known, "food.invented"} {
					cmd := workCommand(s, fmt.Sprintf("cmd_absent%02d", i), tc.action(item))
					if _, err := c.Encode(cmd); err != nil {
						t.Fatal(err)
					}
					if ms, why := (activeAction{}).admitPersonal(s, s.Entity(id), cmd); ms != 0 || why != "insufficient_resources" {
						t.Errorf("%s got %d ms and %s", item, ms, why)
					}
					requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "insufficient_resources")
				}
				// Restore validates the immutable requested item. Losing a
				// real serving after admission is an ordinary action failure.
				setItems(t, s, id, stack(tc.known, 1))
				cmd := workCommand(s, "cmd_lostportion", tc.action(tc.known))
				requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
				bindTestKernel(t, s, productionTestSystems()...)
				setItems(t, s, id)
				bad := s.Clone()
				bad.Commands.mut(cmd.CommandID).Command.Action = tc.action("food.invented")
				rejectTimedSave(t, bad)
				r := requireRestores(t, s, "lost serving")
				jobClockStep(t, r)()
				requireOutcome(t, outcomeOf(t, r, cmd.CommandID), "failed", "insufficient_resources")
			})
		}
	})
	t.Run("carried servings on dry ground", func(t *testing.T) {
		s := personalWorld(t)
		placeCreature(t, s, id, Cell{17, 3, 17})
		if offers(s, "drink") {
			t.Fatal("dry drink")
		}
		setItems(t, s, id, stack("food.apple", 1), stack("food.juice", 1))
		if !offers(s, "drink") || !offers(s, "eat") {
			t.Fatal("missing serving")
		}
		for _, p := range []c.ActionParams{eat("food.apple"), drink("food.juice")} {
			t.Run(p.Kind(), func(t *testing.T) {
				out := personalRun(t, s, workCommand(s, "cmd_serving"+p.Kind(), p), 20)
				if len(out.Events) != 4 || out.Events[2].Payload.InventoryChangedEvent.Delta != -1 || s.fields.ConsumedML != 0 {
					t.Fatal(eventsJSON(t, out.Events))
				}
			})
		}
		if len(items(s, id)) != 0 || offers(s, "drink") || offers(s, "eat") {
			t.Fatal("stale serving")
		}
	})
	t.Run("raw water once", func(t *testing.T) {
		s := personalWorld(t)
		personalRun(t, s, drawCommand(s, "cmd_towater1"), 20)
		personalRun(t, s, workCommand(s, "cmd_heldraw1", drink(waterItem)), 20)
		if b := s.WaterBudget(); b.DrawnML != 1000 || b.ConsumedML != 1000 || b.CarriedML != 0 || s.CheckFieldBalances() != nil {
			t.Fatal(b)
		}
		requireRestores(t, s, "consumed")
	})
	for _, tc := range []struct {
		name     string
		action   func(int64) c.ActionParams
		min, max int64
	}{
		{"rest", rest, 1000, 3600000}, {"sleep", sleep, 60000, 43200000}, {"wait", wait, 100, 600000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, ms := range []int64{tc.min, tc.min - 1, tc.min + 1, tc.max, tc.max + 1} {
				s := personalWorld(t)
				cmd := workCommand(s, "cmd_interval", tc.action(ms))
				if ms < tc.min || ms > tc.max {
					requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "invalid_params")
					continue
				}
				if ms == tc.min {
					personalRun(t, s, cmd, c.Tick(ms/100))
					continue
				}
				bindTestKernel(t, s, productionTestSystems()...)
				requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
				if s.actions[0].DoneAt != c.Tick((ms+99)/100) {
					t.Fatal(s.actions)
				}
				requireRestores(t, s, "duration boundary")
				s.actions[0].DoneAt--
				rejectTimedSave(t, s)
			}
		})
	}
	t.Run("eligible seat and lost shelter", func(t *testing.T) {
		s := personalWorld(t)
		p := rest(1000)
		p.RestParams.TargetEntityID = sit
		personalRun(t, s, workCommand(s, "cmd_restseat", p), 10)
		p = sleep(60000)
		p.SleepParams.TargetEntityID = sit
		cmd := workCommand(s, "cmd_atnight1", p)
		opening := s.Entity(id).Creature.Needs
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		step := jobClockStep(t, s)
		for range 599 {
			step()
		}
		if !s.Entity(id).Creature.Asleep || !s.Remove(seat) {
			t.Fatal("not sleeping or missing seat")
		}
		r := requireRestores(t, s, "lost bed")
		personalCheck(t, r, cmd, opening, jobClockStep(t, r)(), "failed")
	})
	t.Run("restore sleep and supersede", func(t *testing.T) {
		s := personalWorld(t)
		actor := s.Entity(id)
		opening := actor.Creature.Needs
		cmd := workCommand(s, "cmd_sleep001", c.ActionParams{SleepParams: &c.SleepParams{}})
		bindTestKernel(t, s, productionTestSystems()...)
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		if s.actions[0].DoneAt != 36000 || actor.Creature.Asleep {
			t.Fatal(s.actions)
		}
		bad := s.Clone()
		bad.Entity(id).Creature.Asleep = true
		rejectTimedSave(t, bad)
		jobClockStep(t, s)()
		if !actor.Creature.Asleep {
			t.Fatal(actor)
		}
		bad = s.Clone()
		bad.Entity(id).Creature.Asleep = false
		rejectTimedSave(t, bad)
		r := requireRestores(t, s, "asleep")
		jobClockStep(t, r)()
		unrelated := workCommand(r, "cmd_unrelated", wait(100))
		requireOutcome(t, r.SubmitAction(unrelated, &StepOutput{}), "rejected", "busy")
		invalid := workCommand(r, "cmd_badbreak", eat("food.apple"))
		invalid.SupersedesCommandID = &cmd.CommandID
		requireOutcome(t, r.SubmitAction(invalid, &StepOutput{}), "rejected", "insufficient_resources")
		if !r.Entity(id).Creature.Asleep || len(r.actions) != 1 || r.actions[0].CommandID != cmd.CommandID {
			t.Fatal("invalid wake")
		}
		valid := workCommand(r, "cmd_goodbreak", wait(100))
		valid.SupersedesCommandID = &cmd.CommandID
		var out StepOutput
		requireOutcome(t, r.SubmitAction(valid, &out), "accepted", "")
		if !slices.Equal(statuses(out), []c.ActionStatus{"cancelled", "accepted"}) {
			t.Fatal(out)
		}
		personalCheck(t, r, cmd, opening, out, "cancelled")
		personalCheck(t, r, valid, opening, jobClockStep(t, r)(), "completed")
		r.Entity(id).Creature.Asleep = true
		rejectTimedSave(t, r)
	})
	t.Run("ineligible", func(t *testing.T) {
		s := personalWorld(t)
		for i, p := range []c.ActionParams{
			{DrinkParams: &c.DrinkParams{TargetEntityID: sit}},
			{SleepParams: &c.SleepParams{TargetEntityID: new(c.EntityID("ent_000002"))}},
			eat("block.stone"), drink("food.apple"),
		} {
			if o := s.SubmitAction(workCommand(s, fmt.Sprintf("cmd_ineligible%d", i), p), &StepOutput{}); o.Status != "rejected" {
				t.Fatal(o)
			}
		}
	})
	t.Run("definition target kinds", func(t *testing.T) {
		// A definition that does not admit a selection refuses it, and
		// observation never offers it.
		for _, tc := range []struct {
			kind   c.ActionKind
			target c.ActionTargetKind
			params c.ActionParams
		}{
			{"sleep", "none", c.ActionParams{SleepParams: &c.SleepParams{TargetEntityID: new(c.EntityID("ent_000030"))}}},
			{"eat", "entity", eat("food.apple")},
			{"drink", "entity", drink("food.juice")},
			// An entity-only rest refuses to rest in place.
			{"rest", "entity", c.ActionParams{RestParams: &c.RestParams{}}},
		} {
			s := workWorldWith(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
				drawCatalog(m, cat)
				personalCatalog(m, cat)
				for i := range m.Actions {
					if m.Actions[i].Kind == tc.kind {
						m.Actions[i].Target = tc.target
					}
				}
			})
			e := s.Entity("ent_000030")
			e.Kind, e.Affordances = c.EntityKindFurniture, []c.ActionKind{"inspect", "rest", "sleep"}
			setItems(t, s, id, stack("food.apple", 1), stack("food.juice", 1))
			requireOutcome(t, s.SubmitAction(workCommand(s, "cmd_deftarget", tc.params), &StepOutput{}), "rejected", "invalid_params")
			if tc.target == "entity" && tc.kind == "rest" {
				continue
			}
			for _, a := range mustObserve(t, s, id).AvailableActions {
				if a.Kind == tc.kind && len(a.TargetEntityIDs) > 0 {
					t.Fatal(tc.kind, "offered entity targets", a)
				}
			}
		}
	})
	t.Run("paid berry and empty bush", func(t *testing.T) {
		s := islandState(t)
		placeCreature(t, s, id, Cell{280, 23, 285})
		p := c.ActionParams{EatParams: &c.EatParams{TargetEntityID: new(c.EntityID("ent_000010"))}}
		before := s.BlockSummary()
		var q testSeq
		for i := range 7 {
			cmd := workCommand(s, fmt.Sprintf("cmd_paidberry%d", i), p)
			out := personalRun(t, s, cmd, 20)
			q.commit(t, s, out)
			if i < 6 && s.BlockSummary() != before {
				t.Fatal("within-band revision", i)
			}
			if s.Entity("ent_000010").Resource.Quantity != int64(6-i) || itemCount(s.Entity(id).Inventory, "food.berry") != 3 {
				t.Fatal(i)
			}
			if i == 6 {
				edit := blocksChangedIn(t, out, "eat")
				if len(edit.Plants.Upserts) != 1 || edit.Plants.Upserts[0].OwnerID != "ent_000010" || s.BlockSummary() == before {
					t.Fatal(edit)
				}
			}
		}
		if m, n, _, err := s.LabHarvestBalance(); m != 14 || n != 7 || err != nil {
			t.Fatal(m, n, err)
		}
		// The eighth try finds an empty bush. It takes as long, and is not food.
		eighth := workCommand(s, "cmd_noeight1", p)
		requireOutcome(t, s.SubmitAction(eighth, &StepOutput{}), "accepted", "")
		step := jobClockStep(t, s)
		for range 20 {
			step()
		}
		requireOutcome(t, outcomeOf(t, s, eighth.CommandID), "failed", "not_food")
		if m, n, _, err := s.LabHarvestBalance(); m != 14 || n != 7 || err != nil {
			t.Fatal("a try that took something", m, n, err)
		}
		requireRestores(t, s, "eaten")
	})
	t.Run("full pack draw and soil claim", func(t *testing.T) {
		m, cat := drawInputs(t)
		personalCatalog(&m, &cat)
		w := workWater()
		w[0].VolumeLiters, w[0].LevelMm = new(int64(1)), 1004
		s := liquidTestState(t, m, cat, workBlock(nil), w, workCreature(id, 8, 8))
		setItems(t, s, id, fullStacks(16)...)
		source := c.WaterSource{BodyID: "wb_test", Cell: w[0].Anchor}
		cmd := workCommand(s, "cmd_drink001", c.ActionParams{DrinkParams: &c.DrinkParams{Source: &source}})
		held := s.Clone()
		if held.requestBedWater(Cell{8, 1, 10}, 1) != 1 {
			t.Fatal("no claim")
		}
		requireOutcome(t, held.SubmitAction(cmd, &StepOutput{}), "rejected", "depleted")
		if offers(held, "drink") || !offers(s, "drink") || !sameSelection(mustObserve(t, s, id).Water[0].Source, &source) {
			t.Fatal("drink eligibility")
		}
		out := personalRun(t, s, cmd, 20)
		if len(out.Events) != 5 || out.Events[2].Payload.BlocksChangedEvent.Cause != "drink" || out.Events[3].Payload.WaterTransferredEvent.Operation != "drink" {
			t.Fatal(eventsJSON(t, out.Events))
		}
		if b := s.WaterBudget(); b.DrawnML != 1000 || b.ConsumedML != 1000 || b.CarriedML != 0 || s.CheckFieldBalances() != nil || len(items(s, id)) != 16 {
			t.Fatal(b)
		}
		requireRestores(t, s, "direct drink")
	})
	t.Run("two visible bodies crossed", func(t *testing.T) {
		m, cat := drawInputs(t)
		personalCatalog(&m, &cat)
		w := append(workWater(), workWater()...)
		w[1].Anchor = blockPos(10, 2, 8)
		w[1].ID = "wb_twin"
		s := liquidTestState(t, m, cat, workBlock(map[Cell]uint16{{10, 2, 8}: bt.Water}), w, workCreature(id, 8, 8))
		visible := mustObserve(t, s, id).Water
		if len(visible) != 2 || visible[0].Source == nil || visible[1].Source == nil {
			t.Fatal(visible)
		}
		crossed := c.WaterSource{BodyID: visible[0].BodyID, Cell: visible[1].Nearest}
		for i, p := range []c.ActionParams{{GatherParams: &c.GatherParams{Source: &crossed}}, {DrinkParams: &c.DrinkParams{Source: &crossed}}} {
			requireOutcome(t, s.SubmitAction(workCommand(s, fmt.Sprintf("cmd_crossed%d", i), p), &StepOutput{}), "rejected", "unknown_target")
		}
	})

	t.Run("pond marker pins one visible cell", func(t *testing.T) {
		s := islandState(t)
		marker := s.Entity("ent_000014")
		if marker.WaterBodyID == nil || *marker.WaterBodyID != "wb_pond" {
			t.Fatal("unbound pond")
		}
		a := cellOf(bodyOf(t, s, "wb_pond").Anchor)
		placeCreature(t, s, id, Cell{a.X, a.Y + 1, a.Z})
		obs := mustObserve(t, s, id)
		pond := observedWaterOf(t, obs, "wb_pond")
		if !slices.ContainsFunc(obs.AvailableActions, func(a c.AvailableAction) bool {
			return a.Kind == "drink" && slices.Contains(a.TargetEntityIDs, marker.ID)
		}) {
			t.Fatal(obs.AvailableActions)
		}
		cmd := workCommand(s, "cmd_bythepond", c.ActionParams{DrinkParams: &c.DrinkParams{TargetEntityID: &marker.ID}})
		unbound := s.Clone()
		unbound.Entity(marker.ID).WaterBodyID = nil
		requireOutcome(t, unbound.SubmitAction(cmd, &StepOutput{}), "rejected", "unknown_target")
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		step := jobClockStep(t, s)
		step()
		actor := s.Entity(id)
		pos := blockCentreOf(s.volume.Spec(), pond.Nearest)
		if !sameSelection(actor.Activity.TargetPosition, &pos) || !sameSelection(actor.Activity.TargetEntityID, &marker.ID) {
			t.Fatal(actor.Activity)
		}
		r := requireRestores(t, s, "pond drink")
		for _, edit := range []func(*State){
			func(w *State) { w.actions[0].Drink = nil },
			func(w *State) { w.actions[0].Drink.BodyID = "wb_lake" },
			func(w *State) { w.actions[0].Drink.Cell.X++ },
			func(w *State) { w.Entity(id).Activity.TargetPosition = nil },
		} {
			bad := r.Clone()
			edit(bad)
			rejectTimedSave(t, bad)
		}
		// Another surface on this same pond stays reachable, but the chosen one is lost.
		for _, dx := range []int{-4, 4} {
			placeCreature(t, r, id, Cell{a.X + dx, a.Y + 1, a.Z})
			if offers(r, "drink") {
				break
			}
		}
		if !offers(r, "drink") {
			t.Fatal("need another reachable surface")
		}
		next, opening := jobClockStep(t, r), actor.Creature.Needs
		var done, failed StepOutput
		for range 19 {
			done, failed = step(), next()
		}
		personalCheck(t, r, cmd, opening, failed, "failed")
		personalCheck(t, s, cmd, opening, done, "completed")
		if r.fields.ConsumedML != 0 || s.fields.ConsumedML != 1000 {
			t.Fatal("wrong withdrawal")
		}
	})

	t.Run("hidden food cannot be guessed", func(t *testing.T) {
		s := islandState(t)
		placeCreature(t, s, id, Cell{419, 27, 201})
		for i, target := range []c.EntityID{"ent_000010", "ent_999999"} {
			p := c.ActionParams{EatParams: &c.EatParams{TargetEntityID: &target}}
			cmd := workCommand(s, fmt.Sprintf("cmd_fooddark%d", i), p)
			if ms, why := (activeAction{}).admitPersonal(s, s.Entity(id), cmd); ms != 0 || why != "unknown_target" {
				t.Fatal(ms, why)
			}
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "unknown_target")
		}
	})
	t.Run("latest inspection and jobs during sleep", func(t *testing.T) {
		s := personalWorld(t)
		placeCreature(t, s, id, Cell{14, 3, 17})
		putWorkshopObject(t, s, "ent_kiln", "test.kiln", Cell{15, 3, 19}, 0)
		setItems(t, s, id, stack("block.clay", 1), stack("block.coal", 1))
		inspect := c.ActionParams{InspectParams: &c.InspectParams{TargetEntityID: "ent_kiln"}}
		out := personalRun(t, s, workCommand(s, "cmd_idlelook", inspect), 10)
		if state := out.Events[2].Payload.InspectedEvent.Entity.StationState; state == nil || *state != "idle" {
			t.Fatal(state)
		}
		personalRun(t, s, jobLoad(s, "ent_kiln", "r.fire"), 20)
		cmd := workCommand(s, "cmd_sleeponce", sleep(120000))
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		step := jobClockStep(t, s)
		for range 1190 {
			step()
		}
		r := requireRestores(t, s, "sleep during job")
		next := jobClockStep(t, r)
		inspecting := s.Clone()
		look := workCommand(inspecting, "cmd_readylook", inspect)
		look.SupersedesCommandID = &cmd.CommandID
		requireOutcome(t, inspecting.SubmitAction(look, &StepOutput{}), "accepted", "")
		view := jobClockStep(t, inspecting)
		var seen StepOutput
		for range 10 {
			seen = view()
			out = step()
			if !reflect.DeepEqual(next(), out) {
				t.Fatal("divergent restart")
			}
		}
		if out.Events[0].Payload.StationJobChangedEvent.Transition != "ready" || s.Entity(id).Creature.Asleep || mustHash(t, s) != mustHash(t, r) {
			t.Fatal("lost job or sleep")
		}
		// Inspection started on a running kiln. The deadline precedes its final check.
		if len(seen.Events) != 3 || seen.Events[0].Payload.StationJobChangedEvent.Transition != "ready" {
			t.Fatal(seen)
		}
		v := seen.Events[1].Payload.InspectedEvent.Entity
		if v.StationState == nil || *v.StationState != "ready" {
			t.Fatal(v)
		}
	})
	t.Run("reach and sight checked before effects", func(t *testing.T) {
		s := personalWorld(t)
		s.Entity(id).Transform.Position = c.Vec3{X: 6, Y: 1.5, Z: 3}
		cmd := workCommand(s, "cmd_exactlook", c.ActionParams{InspectParams: &c.InspectParams{TargetEntityID: seat}})
		if ms, why := (activeAction{}).admitPersonal(s, s.Entity(id), cmd); why != "" || ms != 1000 {
			t.Fatal(ms, why)
		}
		s.Entity(id).Transform.Position.X += 0.0001
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "rejected", "target_out_of_range")
		s.Entity(id).Transform.Position.X = 6
		cmd.CommandID = "cmd_lostlook"
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
		step := jobClockStep(t, s)
		for range 9 {
			step()
		}
		s.editCell(Cell{7, 3, 6}, bt.Stone)
		out := step()
		if len(out.Events) != 1 {
			t.Fatal(eventsJSON(t, out.Events))
		}
		personalCheck(t, s, cmd, s.Entity(id).Creature.Needs, out, "failed")
	})
}
