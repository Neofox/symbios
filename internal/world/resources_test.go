package world

import (
	"encoding/json/v2"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/world/ckpttest"
)

func logNode(id c.EntityID, rate float64) c.Entity {
	e := workCrate()
	e.ID, e.Kind = id, c.EntityKindResourceNode
	e.Affordances = []c.ActionKind{c.ActionKindGather}
	e.Resource = &c.ResourceNode{ResourceType: "block.log", MaxQuantity: 2, RegenPerHour: rate}
	return e
}

func nodeWorld(t *testing.T, step int64, nodes ...c.Entity) *State {
	t.Helper()
	b, err := workBundle(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
		m.Clock.StepMillis = step
		m.ResourceSupplies = []c.ResourceSupply{
			{ItemType: "block.log", DurationMillis: 1250, Renewable: true},
			{ItemType: "block.ore", DurationMillis: 700},
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, nodes)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestW5Resources(t *testing.T) {
	const a, b = "ent_000004", "ent_000007"
	t.Run("invalid supplies", func(t *testing.T) {
		log := c.ResourceSupply{ItemType: "block.log", DurationMillis: 501}
		for _, rules := range [][]c.ResourceSupply{
			{log, log}, {{ItemType: "block.log"}}, {{ItemType: "block.log", DurationMillis: 60001}},
		} {
			if bundleError(t, func(m *c.WorldManifest, _ *c.AssetManifest) { m.ResourceSupplies = rules }) == nil {
				t.Errorf("accepted invalid supplies %+v", rules)
			}
		}
		if bundleError(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
			m.ResourceSupplies = []c.ResourceSupply{log}
			for i := range m.Actions {
				if m.Actions[i].Kind == c.ActionKindGather {
					m.Actions[i].MaxDurationMillis = 500
				}
			}
		}) == nil {
			t.Fatal("accepted supply longer than gather maximum")
		}
	})
	t.Run("only ground dig yields are finite without geology", func(t *testing.T) {
		for _, item := range []c.Slug{
			"block.ore", "block.salt", "block.sulfur", "block.coal", "block.iron_ore", "block.gemstone",
			"block.gravel", "block.stone", "block.dirt", "material.mud", "block.log",
		} {
			err := bundleError(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
				m.Geology = nil
				m.Soil.Profiles = []c.SoilProfile{{Material: "dirt", CapacityMm: 100, MudEligible: true}}
				m.ResourceSupplies = []c.ResourceSupply{{ItemType: item, DurationMillis: 500, Renewable: true}}
			})
			if item == "block.log" {
				if err != nil {
					t.Errorf("renewable building yield: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), string(item)+" cannot renew") {
				t.Errorf("expected renewal refusal for %s, got %v", item, err)
			}
		}
	})
	t.Run("renewal follows the actual yields", func(t *testing.T) {
		for _, item := range []c.Slug{"material.concentrate", "block.ore", "material.mud"} {
			err := bundleError(t, func(m *c.WorldManifest, _ *c.AssetManifest) {
				m.Workshop.Items = append(m.Workshop.Items, c.ItemRule{ItemType: "material.concentrate"})
				for i, mat := range m.Blocks.Materials {
					if mat.Slug == "ore" {
						m.Blocks.Materials[i].Yields = ptr(c.Slug("material.concentrate"))
					}
				}
				m.Soil.Profiles = []c.SoilProfile{
					{Material: "dirt", MudEligible: true}, // Zero capacity means no soil bed.
					{Material: "stone", CapacityMm: 100},
					{Material: "log", CapacityMm: 100, MudEligible: true}, // Building material.
				}
				m.ResourceSupplies = []c.ResourceSupply{{ItemType: item, DurationMillis: 500, Renewable: true}}
			})
			if (err != nil) != (item == "material.concentrate") {
				t.Errorf("renewable %s with remapped ore and no muddy ground: %v", item, err)
			}
		}
	})
	t.Run("invalid nodes", func(t *testing.T) {
		s := nodeWorld(t, 100)
		before := mustHash(t, s)
		for _, tc := range []struct {
			name string
			edit func(*c.Entity)
		}{
			{"missing", func(e *c.Entity) { e.Resource = nil }},
			{"wrong kind", func(e *c.Entity) { e.Kind = c.EntityKindProp }},
			{"no gather", func(e *c.Entity) { e.Affordances = nil }},
			{"growth", func(e *c.Entity) { e.Growth = &c.Growth{Stage: c.GrowthStageYoung} }},
			{"undeclared", func(e *c.Entity) { e.Resource.ResourceType = "block.dirt" }},
			{"mineral", func(e *c.Entity) { e.Resource.ResourceType = "block.ore" }},
			{"empty capacity", func(e *c.Entity) { e.Resource.MaxQuantity = 0 }},
			{"over capacity", func(e *c.Entity) { e.Resource.Quantity = 3 }},
			{"too large", func(e *c.Entity) { e.Resource.MaxQuantity = 10001 }},
			{"negative", func(e *c.Entity) { e.Resource.Quantity = -1 }},
			{"negative rate", func(e *c.Entity) { e.Resource.RegenPerHour = -0.001 }},
			{"high rate", func(e *c.Entity) { e.Resource.RegenPerHour = 1000.001 }},
			{"off grid", func(e *c.Entity) { e.Resource.RegenPerHour = 0.0001 }},
			{"near grid", func(e *c.Entity) { e.Resource.RegenPerHour = math.Nextafter(0.5, 1) }},
		} {
			e := logNode(a, 0.5)
			tc.edit(&e)
			if _, err := NewState(s.bundle, []c.Entity{e}); err == nil {
				t.Errorf("accepted %s at opening", tc.name)
			}
			if err := s.Insert(e); err == nil || mustHash(t, s) != before {
				t.Fatalf("insert admitted %s or changed state", tc.name)
			}
		}
	})
	t.Run("simulated time, restart and ordered credits", func(t *testing.T) {
		var reference []EventDraft
		for _, ms := range []int64{100, 1000} {
			ore := logNode("ent_000009", 0)
			ore.Resource.ResourceType = "block.ore"
			s := nodeWorld(t, ms, ore, logNode(b, 0.5), logNode("ent_000003", 0))
			if err := s.Insert(logNode(a, 0.5)); err != nil {
				t.Fatal(err)
			}
			before := s.BlockSummary()
			k := bindTestKernel(t, s, ResourceSystem{})
			for range 7_200_000/ms - 1 {
				if out, err := k.Step(s); err != nil || len(out.Events) != 0 {
					t.Fatalf("premature renewal at %d ms: %v, %v", s.SimMillis(), out.Events, err)
				}
			}
			if int64(s.SimMillis()) != 7_200_000-ms || s.Entity(a).Resource.Quantity != 0 {
				t.Fatal("half-rate node credited early")
			}
			resumed, fork := requireRestores(t, s, "fractional carry"), s.Clone()
			original := mustHash(t, s)
			for _, run := range []*State{fork, resumed, s} {
				events := scheduledSteps(t, run, ResourceSystem{})().Events
				if len(events) != 2 || run.BlockSummary() != before {
					t.Fatalf("renewal moved terrain or gave %d events", len(events))
				}
				for i, id := range []c.EntityID{a, b} {
					d := events[i]
					wireDraft(t, run, d)
					r := d.Payload.ResourceChangedEvent
					if r == nil || r.EntityID != id || r.ResourceType != "block.log" || r.Delta != 1 || r.QuantityAfter != 1 ||
						run.Entity(id).Resource.Quantity != 1 || !slices.Equal(d.SubjectIDs, []c.EntityID{id}) || d.ActorID != nil || d.CorrelationID != nil {
						t.Fatalf("bad event %d: %+v, %+v", i, d, r)
					}
				}
				if run.Entity(ore.ID).Resource.Quantity != 0 || run.Entity("ent_000003").Resource.Quantity != 0 {
					t.Fatal("finite node refilled")
				}
				if run != s && mustHash(t, s) != original {
					t.Fatal("renewal leaked into original")
				}
				if reference == nil {
					reference = events
				}
				if !reflect.DeepEqual(reference, events) || mustHash(t, fork) != mustHash(t, run) {
					t.Fatal("step size, restart or fork changed renewal")
				}
			}
		}
	})
	t.Run("milli rate", func(t *testing.T) {
		s := nodeWorld(t, 1000, logNode(a, 0.001))
		k := bindTestKernel(t, s, ResourceSystem{})
		for range 3_599_999 {
			if out, err := k.Step(s); err != nil || len(out.Events) != 0 {
				t.Fatalf("early event at tick %d: %v, %v", s.Tick, out.Events, err)
			}
		}
		if out, err := k.Step(s); err != nil || len(out.Events) != 1 || s.Entity(a).Resource.Quantity != 1 {
			t.Fatal("lost thousandth", err, out.Events)
		}
	})
	t.Run("fraction survives below capacity", func(t *testing.T) {
		s := nodeWorld(t, 250, logNode(a, 1000))
		step := scheduledSteps(t, s, ResourceSystem{})
		// The first item lands at 3,750 ms. Its 150 ms surplus advances
		// the second credit to 7,250 ms, one tick before a reset would.
		var ticks []c.Tick
		for range 29 {
			if len(step().Events) > 0 {
				ticks = append(ticks, s.Tick)
			}
		}
		if !slices.Equal(ticks, []c.Tick{15, 29}) || s.Entity(a).Resource.Quantity != 2 {
			t.Fatal("lost fractional surplus", ticks)
		}
	})
	t.Run("overflow aborts tick", func(t *testing.T) {
		s := nodeWorld(t, 100, logNode(a, 1000))
		k := bindTestKernel(t, s, ResourceSystem{})
		s.StepMillis = math.MaxInt64
		if out, err := k.Step(s); err == nil || len(out.Events) != 0 {
			t.Fatal("accepted overflow", out)
		}
	})
	t.Run("full, withdrawn and reinserted", func(t *testing.T) {
		e := logNode(a, 1000)
		e.Resource.Quantity = 1
		s := nodeWorld(t, 1000, e)
		step := scheduledSteps(t, s, ResourceSystem{})
		check := func(events int, stock int64) {
			t.Helper()
			if out := step(); len(out.Events) != events || s.Entity(a).Resource.Quantity != stock {
				t.Fatalf("tick %d: events %v, stock %d", s.Tick, out.Events, s.Entity(a).Resource.Quantity)
			}
		}
		for range 3 {
			check(0, 1)
		}
		check(1, 2) // 400 ms of overshoot must be discarded.
		requireRestores(t, s, "just full")
		for range 10 {
			check(0, 2)
		}
		s.Entity(a).Resource.Quantity--
		for range 3 {
			check(0, 1)
		}
		if !s.Remove(a) || s.Insert(e) != nil {
			t.Fatal("could not replace node")
		}
		for range 3 {
			check(0, 1)
		}
		check(1, 2)
		s.Entity(a).Resource.Quantity = 0
		for range 3 {
			check(0, 0)
		}
		check(1, 1)
		for range 3 {
			check(0, 1)
		}
		check(1, 2)
	})
	t.Run("plant stock stays with vegetation", func(t *testing.T) {
		s := islandState(t)
		berry := s.Entity("ent_000010")
		if out := scheduledSteps(t, s, ResourceSystem{})(); len(out.Events) != 0 || berry.Resource.Quantity != 7 {
			t.Fatal("resource law changed plant stock")
		}
		entities := s.Entities()
		entities[1].Resource.RegenPerHour = 0.5
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(patchCheckpoint(t, raw, "entities", entities), s.bundle); err == nil {
			t.Fatal("accepted renewable plant")
		}
	})
	t.Run("bounded offer", func(t *testing.T) {
		e := logNode(a, 1.001)
		e.Resource.Quantity = 2
		s := nodeWorld(t, 100, e, logNode(b, 0))
		before := mustHash(t, s)
		for _, tc := range []struct {
			id          c.EntityID
			item        c.Slug
			limit, want int64
			why         c.ActionReasonCode
		}{
			{a, "", 0, 1, ""},
			{a, "block.log", 1, 1, ""},
			{a, "block.log", 5, 2, ""},
			{a, "block.ore", 2, 0, c.ActionReasonCodeNotGatherable},
			{a, "", -1, 0, c.ActionReasonCodeInvalidParams},
			{b, "", 1, 0, c.ActionReasonCodeDepleted},
			{"ent_absent", "", 0, 0, c.ActionReasonCodeUnknownTarget},
		} {
			got, ms, why := s.resourceOffer(tc.id, tc.item, tc.limit)
			if why != tc.why || why == "" && (got != stack("block.log", tc.want) || ms != 1250) ||
				why != "" && (got != (c.ItemStack{}) || ms != 0) || mustHash(t, s) != before {
				t.Fatalf("%+v: got %+v %d %q or mutated stock", tc, got, ms, why)
			}
		}
		s.Entity(a).Affordances = nil
		if _, _, why := s.resourceOffer(a, "", 0); why != c.ActionReasonCodeNotGatherable {
			t.Fatal("offered without gather")
		}
	})
	t.Run("corrupt checkpoints", func(t *testing.T) {
		full := logNode(b, 1)
		full.Resource.Quantity = 2
		s := nodeWorld(t, 100, logNode(a, 0.5), full)
		scheduledSteps(t, s, ResourceSystem{})()
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		var carries []map[string]any
		section := ckpttest.Read(t, raw)["resourceCarries"]
		if err := json.Unmarshal(section, &carries); err != nil || len(carries) != 2 {
			t.Fatal("expected both renewable owners", err)
		}
		for _, tc := range []struct {
			name   string
			change func([]map[string]any) any
		}{
			{"missing", func(r []map[string]any) any { return r[:1] }},
			{"null", func(r []map[string]any) any { return nil }},
			{"order", func(r []map[string]any) any { slices.Reverse(r); return r }},
			{"wrong owner", func(r []map[string]any) any { r[0]["id"] = "ent_000001"; return r }},
			{"duplicate", func(r []map[string]any) any { r[1] = r[0]; return r }},
			{"negative", func(r []map[string]any) any { r[0]["carry"] = -1; return r }},
			{"range", func(r []map[string]any) any { r[0]["carry"] = 3_600_000_000; return r }},
			{"full", func(r []map[string]any) any { r[1]["carry"] = 1; return r }},
			{"missing zero", func(r []map[string]any) any { delete(r[1], "carry"); return r }},
			{"null zero", func(r []map[string]any) any { r[1]["carry"] = nil; return r }},
		} {
			carries = nil
			if err := json.Unmarshal(section, &carries); err != nil {
				t.Fatal(err)
			}
			bad := patchCheckpoint(t, raw, "resourceCarries", tc.change(carries))
			if _, err := RestoreCheckpoint(bad, s.bundle); err == nil {
				t.Error("accepted", tc.name)
			}
		}
		other := nodeWorld(t, 100, logNode(a, 0.5), full)
		other.Tick = s.Tick
		if mustHash(t, s) == mustHash(t, other) {
			t.Fatal("hash omits carry")
		}
	})
}
