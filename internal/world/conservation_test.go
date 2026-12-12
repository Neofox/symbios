package world

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// conservationScript is TestMaterialsAreConserved's work world script, one
// queue per creature. ent_000001 digs the stone at (10, 2, 7), clears the
// tree, crafts planks, gathers the bush twice, digs two more stones, crafts
// two cobble, builds the cobble into two of its holes and three planks, builds
// its last plank into the pool's (9, 2, 10) (W7b), then asks for a third
// cobble it no longer has (refused, insufficient_resources).
// ent_000002 digs the same stone in the same tick: both are admitted, and
// ent_000002's dig fails at completion (not_diggable) once the cell is air.
func conservationScript() editScript {
	return editScript{
		"ent_000001": {
			digAction(10, 2, 7),
			clearAction("scn_000001"),
			craftAction("recipe.plank"),
			gatherAction("scn_000002"),
			gatherAction("scn_000002"),
			digAction(9, 2, 7),
			digAction(7, 2, 7),
			craftAction("recipe.cobble"),
			craftAction("recipe.cobble"),
			buildAction("block.cobble", 10, 2, 7),
			buildAction("block.cobble", 9, 2, 7),
			buildAction("block.plank", 10, 3, 7),
			buildAction("block.plank", 9, 3, 7),
			buildAction("block.plank", 8, 3, 7),
			buildAction("block.plank", 9, 2, 10),
			buildAction("block.cobble", 7, 2, 7),
		},
		"ent_000002": {
			digAction(10, 2, 7),
		},
	}
}

// scriptedRun is what runScripted saw: every command it submitted, in order,
// and every draft, in commit order.
type scriptedRun struct {
	order  []contracts.CommandID
	cmds   map[contracts.CommandID]contracts.ActionCommand
	drafts []EventDraft
}

// runScripted submits each creature's next action in the tick after its last
// one is terminal, in ascending creature order, until every queue is done. It
// fails if that takes more than ticks steps.
func runScripted(t *testing.T, s *State, sc editScript, ticks int) scriptedRun {
	t.Helper()
	creatures := slices.Sorted(maps.Keys(sc))
	run := scriptedRun{cmds: map[contracts.CommandID]contracts.ActionCommand{}}
	next := map[contracts.EntityID]int{}
	current := map[contracts.EntityID]contracts.CommandID{}
	for range ticks {
		var submitted StepOutput
		for _, id := range creatures {
			if cmd, ok := current[id]; ok {
				if o, _ := s.Commands.Outcome(cmd); !Terminal(o.Status) {
					continue
				}
				delete(current, id)
			}
			if next[id] == len(sc[id]) {
				continue
			}
			c := workCommand(s, fmt.Sprintf("cmd_conserve%03d", len(run.order)+1), sc[id][next[id]])
			c.CreatureID = id
			next[id]++
			current[id] = c.CommandID
			run.cmds[c.CommandID] = c
			run.order = append(run.order, c.CommandID)
			s.SubmitAction(c, &submitted)
		}
		run.drafts = append(run.drafts, submitted.Events...)
		busy := false
		for _, id := range creatures {
			if cmd, ok := current[id]; ok {
				if o, _ := s.Commands.Outcome(cmd); !Terminal(o.Status) {
					busy = true
				}
			}
			busy = busy || next[id] < len(sc[id])
		}
		if !busy {
			return run
		}
		run.drafts = append(run.drafts, stepActions(t, s).Events...)
	}
	t.Fatalf("the script did not finish in %d ticks", ticks)
	return run
}

// materialCounts scans the whole volume and counts its cells by material.
func materialCounts(s *State) map[contracts.BlockMaterialSlug]int {
	counts := map[contracts.BlockMaterialSlug]int{}
	w, h, d := s.volume.Size()
	for y := range h {
		for z := range d {
			for x := range w {
				counts[s.material(Cell{x, y, z}).Slug]++
			}
		}
	}
	return counts
}

// held is what each creature carries, by item type.
func held(s *State) map[contracts.EntityID]map[contracts.Slug]int64 {
	out := map[contracts.EntityID]map[contracts.Slug]int64{}
	for _, id := range []contracts.EntityID{"ent_000001", "ent_000002"} {
		out[id] = map[contracts.Slug]int64{}
		for _, it := range s.Entity(id).Inventory.Items {
			out[id][it.ItemType] += it.Quantity
		}
	}
	return out
}

// netOf sums item stacks by type, with sign.
func netOf(into map[contracts.Slug]int64, sign int64, stacks []contracts.ItemStack) map[contracts.Slug]int64 {
	for _, it := range stacks {
		into[it.ItemType] += sign * it.Quantity
		if into[it.ItemType] == 0 {
			delete(into, it.ItemType)
		}
	}
	return into
}

// A creature's materials are only ever moved, never made or lost: every
// inventory delta, cell change and scenery change of a mixed two-creature
// script, read from the drafts alone, balances against the world data, the
// inventories and a scan of the whole volume.
func TestMaterialsAreConserved(t *testing.T) {
	s := workWorld(t)
	// wb_test gains (9, 2, 10), which the script builds a plank into: 2
	// cells, 100 L at 1200 mm.
	b := mustSlot(t, s, "wb_test")
	s.applyCells([]cellWrite{{C: Cell{9, 2, 10}, M: bt.Water, Body: b}})
	bodies := s.volume.Water()
	bodies[0].LevelMm = blocks.LevelOf(0, s.liquids.index.layers(b), *bodies[0].VolumeLiters)
	s.setWater(bodies)
	requireRestores(t, s, "the two-cell pool")
	start := s.Clone()
	volumes := map[contracts.WaterBodyID]int64{}
	for _, w := range start.volume.Water() {
		volumes[w.ID] = *w.VolumeLiters
	}
	run := runScripted(t, s, conservationScript(), 2000)

	// The accountant's static data: materials, scenery kinds and recipes.
	materials := s.bundle.manifest.Blocks.Materials
	slugOf := func(m uint16) contracts.BlockMaterialSlug { return materials[m].Slug }
	materialBySlug := map[contracts.BlockMaterialSlug]contracts.BlockMaterial{}
	for _, m := range materials {
		materialBySlug[m.Slug] = m
	}
	kindOf := func(id contracts.SceneryID) *contracts.SceneryKind {
		i, ok := s.bundle.propIndex(id)
		if !ok {
			t.Fatalf("drafts name unknown scenery %s", id)
		}
		return s.bundle.sceneryKind(i)
	}
	gathersLeft := map[contracts.SceneryID]int64{}
	for i, p := range start.bundle.props {
		gathersLeft[p.ID] = start.gathersLeft(i)
	}

	// Group the drafts by command. Every draft is valid on the wire and names
	// a command this test submitted.
	type ledger struct {
		statuses  []contracts.ActionStatus
		reason    contracts.ActionReasonCode
		edits     []*contracts.BlocksChangedEvent
		inventory []contracts.InventoryChangedEvent
		other     int
	}
	books := map[contracts.CommandID]*ledger{}
	for _, id := range run.order {
		books[id] = &ledger{}
	}
	for _, d := range run.drafts {
		wireDraft(t, s, d)
		if d.CorrelationID == nil {
			t.Fatalf("uncorrelated draft %+v", d.Payload)
		}
		b := books[contracts.CommandID(*d.CorrelationID)]
		if b == nil {
			t.Fatalf("draft correlated with unknown command %s", *d.CorrelationID)
		}
		switch p := d.Payload; {
		case p.ActionStatusChangedEvent != nil:
			b.statuses = append(b.statuses, p.ActionStatusChangedEvent.Status)
			if p.ActionStatusChangedEvent.ReasonCode != nil {
				b.reason = *p.ActionStatusChangedEvent.ReasonCode
			}
		case p.BlocksChangedEvent != nil:
			b.edits = append(b.edits, p.BlocksChangedEvent)
		case p.InventoryChangedEvent != nil:
			b.inventory = append(b.inventory, *p.InventoryChangedEvent)
		default:
			b.other++
		}
	}

	// The script ran as written: ent_000001's 14 commands completed, its last
	// build was refused for want of cobble, and ent_000002's dig failed when
	// ent_000001 dug the stone first.
	completed := map[contracts.ActionKind]int{}
	var refused, failed []contracts.CommandID
	for _, id := range run.order {
		b, cmd := books[id], run.cmds[id]
		final := b.statuses[len(b.statuses)-1]
		switch final {
		case contracts.ActionStatusCompleted:
			completed[contracts.ActionKind(cmd.Action.Kind())]++
		case contracts.ActionStatusRejected:
			refused = append(refused, id)
			if cmd.CreatureID != "ent_000001" || b.reason != contracts.ActionReasonCodeInsufficientResources || cmd.Action.BuildBlockParams == nil {
				t.Fatalf("%s refused with %q: %+v", id, b.reason, cmd)
			}
		case contracts.ActionStatusFailed:
			failed = append(failed, id)
			if cmd.CreatureID != "ent_000002" || b.reason != contracts.ActionReasonCodeNotDiggable || cmd.Action.DigParams == nil {
				t.Fatalf("%s failed with %q: %+v", id, b.reason, cmd)
			}
		default:
			t.Fatalf("%s ended %s", id, final)
		}
	}
	wantKinds := map[contracts.ActionKind]int{contracts.ActionKindDig: 3, contracts.ActionKindBuildBlock: 6, contracts.ActionKindClear: 1,
		contracts.ActionKindGather: 2, contracts.ActionKindCraft: 3}
	if !maps.Equal(completed, wantKinds) || len(refused) != 1 || len(failed) != 1 {
		t.Fatalf("completed %v, refused %v, failed %v", completed, refused, failed)
	}

	// 2 and 4: each command balances, and a refused or failed one drafted
	// nothing but its statuses.
	delta := map[contracts.EntityID]map[contracts.Slug]int64{"ent_000001": {}, "ent_000002": {}}
	after := held(start)
	cells := map[contracts.BlockMaterialSlug]int{}
	builds, digs, displaced := map[contracts.BlockMaterialSlug]int{}, map[contracts.BlockMaterialSlug]int{}, map[contracts.BlockMaterialSlug]int{}
	for _, id := range run.order {
		b, cmd := books[id], run.cmds[id]
		if b.other != 0 {
			t.Fatalf("%s drafted %d unexpected events", id, b.other)
		}
		got := map[contracts.Slug]int64{}
		for _, c := range b.inventory {
			if c.EntityID != cmd.CreatureID {
				t.Fatalf("%s changed %s's inventory: %+v", id, c.EntityID, c)
			}
			after[c.EntityID][c.ItemType] += c.Delta
			if c.QuantityAfter != after[c.EntityID][c.ItemType] {
				t.Fatalf("%s: %s after %d, the running count is %d", id, c.ItemType, c.QuantityAfter, after[c.EntityID][c.ItemType])
			}
			delta[c.EntityID][c.ItemType] += c.Delta
			netOf(got, 1, []contracts.ItemStack{{ItemType: c.ItemType, Quantity: c.Delta}})
		}
		if b.statuses[len(b.statuses)-1] != contracts.ActionStatusCompleted {
			if len(b.edits) != 0 || len(b.inventory) != 0 {
				t.Fatalf("%s ended %s but drafted %d edits and %d inventory changes", id, b.statuses[len(b.statuses)-1], len(b.edits), len(b.inventory))
			}
			continue
		}
		want := map[contracts.Slug]int64{}
		var edit *contracts.BlocksChangedEvent
		if kind := contracts.ActionKind(cmd.Action.Kind()); kind == contracts.ActionKindCraft {
			if len(b.edits) != 0 {
				t.Fatalf("craft %s drafted blocks_changed", id)
			}
		} else if len(b.edits) != 1 {
			t.Fatalf("%s %s drafted %d blocks_changed", kind, id, len(b.edits))
		} else {
			edit = b.edits[0]
			for _, ch := range edit.Changes[min(1, len(edit.Changes)):] {
				if ch.From != ch.To || ch.Body != nil {
					t.Fatalf("%s: change %+v after the edit's own is not wet-only", id, ch)
				}
			}
			for _, ch := range edit.Changes {
				cells[ch.To]++
				cells[ch.From]--
			}
		}
		switch p := cmd.Action; {
		case p.DigParams != nil:
			// m → air, plus the yield of m.
			if edit.Cause != contracts.BlockChangeCauseDig || len(edit.Changes) != 1 || len(edit.Scenery) != 0 ||
				edit.Changes[0].B != p.DigParams.Cell || edit.Changes[0].To != "air" {
				t.Fatalf("dig %s: %+v", id, edit)
			}
			m := materialBySlug[edit.Changes[0].From]
			if !m.Diggable {
				t.Fatalf("dig %s took undiggable %s", id, m.Slug)
			}
			netOf(want, 1, []contracts.ItemStack{{ItemType: *m.Yields, Quantity: 1}})
			digs[m.Slug]++
		case p.BuildBlockParams != nil:
			// air → m, or a liquid → m, which replaces the liquid's body with
			// the same volume (W7b); plus −1 block.m.
			m, ok := materialForItem(s.bundle.manifest.Blocks, p.BuildBlockParams.ItemType)
			if !ok || edit.Cause != contracts.BlockChangeCauseBuild || len(edit.Changes) == 0 || len(edit.Scenery) != 0 ||
				edit.Changes[0].B != p.BuildBlockParams.Cell || edit.Changes[0].To != slugOf(m) || edit.Changes[0].Body != nil {
				t.Fatalf("build %s: %+v", id, edit)
			}
			switch from := edit.Changes[0].From; {
			case from == "air":
				if len(edit.Water.Bodies) != 0 || len(edit.Water.Removed) != 0 {
					t.Fatalf("build %s moved water: %+v", id, edit.Water)
				}
			case materialBySlug[from].Category == contracts.BlockCategoryFluid:
				displaced[from]++
				if w := edit.Water; len(w.Bodies) != 1 || len(w.Removed) != 0 || w.Bodies[0].VolumeLiters == nil || *w.Bodies[0].VolumeLiters != volumes[w.Bodies[0].ID] {
					t.Fatalf("build %s into %s changed the volume: %+v (was %v)", id, from, w, volumes)
				}
			default:
				t.Fatalf("build %s over %s", id, from)
			}
			netOf(want, -1, []contracts.ItemStack{{ItemType: p.BuildBlockParams.ItemType, Quantity: 1}})
			builds[slugOf(m)]++
		case p.ClearParams != nil:
			// The kind's clear yields; no cell moves.
			sc := p.ClearParams.SceneryID
			if edit.Cause != contracts.BlockChangeCauseClear || len(edit.Changes) != 0 ||
				len(edit.Scenery) != 1 || edit.Scenery[0] != (contracts.SceneryChange{ID: sc, Cleared: true, GathersLeft: gathersLeft[sc]}) {
				t.Fatalf("clear %s: %+v", id, edit)
			}
			netOf(want, 1, kindOf(sc).Clear.Yields)
		case p.GatherParams != nil:
			// The kind's gather yields, with gathersLeft one lower.
			sc := *p.GatherParams.SceneryID
			gathersLeft[sc]--
			if edit.Cause != contracts.BlockChangeCauseGather || len(edit.Changes) != 0 ||
				len(edit.Scenery) != 1 || edit.Scenery[0] != (contracts.SceneryChange{ID: sc, GathersLeft: gathersLeft[sc]}) {
				t.Fatalf("gather %s: %+v (gathersLeft %d expected)", id, edit, gathersLeft[sc])
			}
			netOf(want, 1, kindOf(sc).Gather.Yields)
		case p.CraftParams != nil:
			// Outputs minus inputs.
			r, ok := s.recipe(p.CraftParams.RecipeID)
			if !ok {
				t.Fatalf("craft %s: no recipe %s", id, p.CraftParams.RecipeID)
			}
			netOf(netOf(want, 1, r.Outputs), -1, r.Inputs)
		default:
			t.Fatalf("unexpected command %+v", cmd)
		}
		if !maps.Equal(got, want) {
			t.Fatalf("%s %s moved items %v, want %v", cmd.Action.Kind(), id, got, want)
		}
	}

	// 1: per creature and item type, the deltas sum to the end count minus
	// the start count.
	before, end := held(start), held(s)
	for _, creature := range []contracts.EntityID{"ent_000001", "ent_000002"} {
		for _, item := range slices.Sorted(maps.Keys(mergeKeys(before[creature], end[creature], delta[creature]))) {
			if got, want := delta[creature][item], end[creature][item]-before[creature][item]; got != want {
				t.Fatalf("%s %s: deltas sum to %d, the inventory moved %d", creature, item, got, want)
			}
		}
	}
	wantHeld := map[contracts.Slug]int64{"block.log": 1, "material.reed": 2, "block.stone": 1}
	if !maps.Equal(end["ent_000001"], wantHeld) || len(end["ent_000002"]) != 0 {
		t.Fatalf("held %v and %v, want %v and nothing", end["ent_000001"], end["ent_000002"], wantHeld)
	}

	// 3: per material, the volume's cell count moved by the drafted changes,
	// which are builds minus digs.
	was, now := materialCounts(start), materialCounts(s)
	for _, m := range materials {
		moved := now[m.Slug] - was[m.Slug]
		if moved != cells[m.Slug] {
			t.Fatalf("%s: %d cells moved, the drafts changed %d", m.Slug, moved, cells[m.Slug])
		}
		if m.Slug != "air" && moved != builds[m.Slug]-digs[m.Slug]-displaced[m.Slug] {
			t.Fatalf("%s: %d cells moved, %d builds, %d digs and %d displaced", m.Slug, moved, builds[m.Slug], digs[m.Slug], displaced[m.Slug])
		}
	}
	wantCells := map[contracts.BlockMaterialSlug]int{"stone": -3, "cobble": 2, "plank": 4, "air": -2, "water": -1}
	for _, m := range materials {
		if moved := now[m.Slug] - was[m.Slug]; moved != wantCells[m.Slug] {
			t.Fatalf("%s: %d cells moved, want %d", m.Slug, moved, wantCells[m.Slug])
		}
	}
}

// mergeKeys is the union of the maps' keys.
func mergeKeys(ms ...map[contracts.Slug]int64) map[contracts.Slug]bool {
	keys := map[contracts.Slug]bool{}
	for _, m := range ms {
		for k := range m {
			keys[k] = true
		}
	}
	return keys
}
