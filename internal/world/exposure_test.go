package world

import (
	"cmp"
	"fmt"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// Scan in volume order and sort all visible cells before deduplication.
// This shares only the sight law, not the candidate index or ranking pass.
func bruteNearest(s *State, feet contracts.Vec3) []contracts.NearestMaterial {
	w, h, d := s.volume.Size()
	eye := s.eyePosition(feet)
	vision := s.bundle.manifest.Perception.VisionRangeMeters
	var cells []contracts.NearestMaterial
	distance := func(b contracts.BlockPos) float64 {
		p := blockCentre(s, b)
		x, y, z := feet.X-p.X, feet.Y-p.Y, feet.Z-p.Z
		return x*x + y*y + z*z
	}
	for y := range h {
		for z := range d {
			for x := range w {
				c := Cell{x, y, z}
				m := s.material(c)
				if m.Diggable && distance(posOf(c)) <= vision*vision && s.lineOfSight(eye, c) {
					cells = append(cells, contracts.NearestMaterial{Material: m.Slug, B: posOf(c)})
				}
			}
		}
	}
	slices.SortStableFunc(cells, func(a, b contracts.NearestMaterial) int { return cmp.Compare(distance(a.B), distance(b.B)) })
	seen := map[contracts.BlockMaterialSlug]bool{}
	out := []contracts.NearestMaterial{}
	for _, m := range cells {
		if !seen[m.Material] {
			seen[m.Material] = true
			out = append(out, m)
			if len(out) == 32 {
				break
			}
		}
	}
	slices.SortFunc(out, func(a, b contracts.NearestMaterial) int { return cmp.Compare(a.Material, b.Material) })
	return out
}

func TestW5Exposure(t *testing.T) {
	check := func(t *testing.T, s *State) []contracts.NearestMaterial {
		t.Helper()
		obs := mustObserve(t, s, "ent_000001")
		got := obs.Blocks.Nearest
		if want := bruteNearest(s, obs.Self.Transform.Position); !slices.Equal(got, want) {
			t.Errorf("nearest %v, brute force %v", got, want)
		}
		return got
	}
	t.Run("cliff and wet cut across chunk edge", func(t *testing.T) {
		// Only the west face of the peat can open. The viewer stands
		// in x=15 and sees the loam only from the side. Gravel is
		// visible through the pool.
		wall := Cell{15, 5, 6}
		seam := contracts.NearestMaterial{Material: "peat", B: blockPos(16, 5, 6)}
		s := soilEditState(t, 500, map[Cell]contracts.BlockMaterialSlug{
			wall: "loam", {15, 6, 6}: "stone", {16, 5, 6}: "peat",
			{17, 5, 6}: "stone", {16, 6, 6}: "stone", {16, 4, 6}: "stone", {16, 5, 5}: "stone", {16, 5, 7}: "stone",
			{14, 2, 6}: "water", {14, 1, 6}: "gravel",
		}, false)
		placeCreature(t, s, "ent_000001", Cell{15, 3, 7})
		before := check(t, s)
		if slices.Contains(before, seam) || !slices.Contains(before, contracts.NearestMaterial{Material: "loam", B: posOf(wall)}) ||
			!slices.Contains(before, contracts.NearestMaterial{Material: "gravel", B: blockPos(14, 1, 6)}) {
			t.Fatalf("opening cliff and pool %v", before)
		}
		fork := s.Clone()
		soilAction(t, fork, digAction(15, 5, 6), stack("block.loam", 1))
		for _, r := range []*State{fork, requireRestores(t, fork, "open seam")} {
			if !slices.Contains(check(t, r), seam) {
				t.Fatal("newly exposed peat missing")
			}
		}
		if !slices.Equal(check(t, s), before) {
			t.Fatal("fork exposed original")
		}
		open := fork.Clone()
		soilAction(t, fork, buildAction("block.loam", 15, 5, 6))
		peat := Cell{16, 5, 6}
		page, bit := fork.volume.ChunkOf(peat.X, peat.Y, peat.Z), localCell(peat)
		if fork.exposure[page].has(bit) || !open.exposure[page].has(bit) {
			t.Fatal("only the open fork should index the exposed peat")
		}
		if !slices.Equal(check(t, fork), before) || !slices.Contains(check(t, open), seam) {
			t.Fatal("resealing changed the open fork")
		}
	})
	t.Run("wet cut", func(t *testing.T) {
		s := soilEditState(t, 500, map[Cell]contracts.BlockMaterialSlug{
			{14, 2, 6}: "water", {15, 2, 6}: "loam", {16, 2, 6}: "peat", {16, 3, 6}: "stone",
		}, false)
		if !s.volume.Wet(15, 2, 6) {
			t.Fatal("expected wet face")
		}
		seam := contracts.NearestMaterial{Material: "peat", B: blockPos(16, 2, 6)}
		if slices.Contains(check(t, s), seam) {
			t.Fatal("buried peat visible")
		}
		soilAction(t, s, digAction(15, 2, 6), stack("block.loam", 1))
		for _, w := range []*State{s, s.Clone(), requireRestores(t, s, "wet seam")} {
			if !slices.Contains(check(t, w), seam) {
				t.Fatal("cut did not expose peat")
			}
			requireSoilClosed(t, w, 7)
		}
	})
	t.Run("closest 32 before slug order", func(t *testing.T) {
		m, cat := liquidTestInputs(t, 32, 16, 32, bt.Rules(32, 16, 32).Materials)
		base := len(m.Blocks.Materials)
		for i := range 33 {
			mat := m.Blocks.Materials[bt.Stone]
			mat.Slug = contracts.BlockMaterialSlug(fmt.Sprintf("rock_%02d", i))
			mat.Yields = ptr(contracts.Slug("block." + mat.Slug))
			m.Blocks.Materials = append(m.Blocks.Materials, mat)
			m.Workshop.Items = append(m.Workshop.Items, contracts.ItemRule{ItemType: *mat.Yields})
		}
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if y == 0 {
				return bt.Bedrock
			}
			if y != 1 {
				return bt.Air
			}
			if z == 16 && x == 16 {
				return uint16(base + 32)
			}
			if z == 14 {
				return uint16(base + x)
			}
			return bt.Bedrock
		}, nil, creatureAt("ent_000001", Cell{16, 2, 16}))
		got := check(t, s)
		if len(got) != 32 || got[31].Material != "rock_32" || got[0].Material != "rock_01" {
			t.Fatalf("nearest %v", got)
		}
	})
}

func TestW5Dig(t *testing.T) {
	t.Run("buried materials", func(t *testing.T) {
		for _, mat := range []uint16{bt.Dirt, bt.Stone, bt.Bedrock} {
			s := workWorld(t)
			if mat != bt.Dirt {
				stampTerrain(t, s, cellWrite{C: Cell{9, 1, 7}, M: mat})
			}
			cmd := workCommand(s, "cmd_buried01", digAction(9, 1, 7))
			o := s.SubmitAction(cmd, &StepOutput{})
			if o.Status != contracts.ActionStatusRejected || o.ReasonCode == nil || *o.ReasonCode != contracts.ActionReasonCodeUnknownTarget {
				t.Errorf("buried %d: %s %v, want uniform refusal", mat, o.Status, o.ReasonCode)
			}
		}
	})
	t.Run("out of vision but within reach", func(t *testing.T) {
		s := workWorldWith(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Perception.VisionRangeMeters = 1 })
		nearby := mustObserve(t, s, "ent_000001").Blocks.Nearby
		if slices.ContainsFunc(nearby, func(b contracts.ObservedBlock) bool { return b.B == blockPos(11, 2, 7) }) {
			t.Error("nearby revealed a block beyond the one-metre vision range")
		}
		if !slices.ContainsFunc(nearby, func(b contracts.ObservedBlock) bool { return b.B == blockPos(9, 2, 8) && b.Material == "stone" }) {
			t.Error("nearby omitted the visible stone beside the creature")
		}
		c := workCommand(s, "cmd_shortsight", digAction(11, 2, 7))
		requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusRejected, contracts.ActionReasonCodeUnknownTarget)
	})
	t.Run("just beyond the vision boundary", func(t *testing.T) {
		b, err := workBundle(t, func(m *contracts.WorldManifest, _ *contracts.AssetManifest) { m.Perception.VisionRangeMeters = 1 })
		if err != nil {
			t.Fatal(err)
		}
		// The squared distance to the stone centre (2.25, 1.25, 2.25) is
		// 1.0000000000000002 with separate rounding. A fused sum can give 1.
		actor := workCreature("ent_000001", 4, 2)
		actor.Transform.Position = contracts.Vec3{X: 2.2485, Y: 1.5, Z: 1.2817553253438467}
		s, err := NewState(b, []contracts.Entity{actor})
		if err != nil {
			t.Fatal(err)
		}
		nearby := mustObserve(t, s, actor.ID).Blocks.Nearby
		if slices.ContainsFunc(nearby, func(b contracts.ObservedBlock) bool { return b.B == blockPos(4, 2, 4) }) {
			t.Error("nearby revealed the stone just beyond the vision boundary")
		}
		c := workCommand(s, "cmd_edgevision", digAction(4, 2, 4))
		requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusRejected, contracts.ActionReasonCodeUnknownTarget)
	})
	t.Run("underwater", func(t *testing.T) {
		s := workWorld(t)
		placeCreature(t, s, "ent_000001", Cell{8, 3, 9})
		soilAction(t, s, digAction(8, 1, 10), stack("block.dirt", 1))
		requireSoilClosed(t, requireRestores(t, s, "wet floor removed"), 0)
	})
	t.Run("repeated cover", func(t *testing.T) {
		bed := Cell{15, 2, 6}
		s := soilEditState(t, 500, map[Cell]contracts.BlockMaterialSlug{bed: "loam", {14, 2, 6}: "water"}, false, stack("block.stone", 1))
		for range 3 {
			soilAction(t, s, buildAction("block.stone", 15, 3, 6))
			requireSoilClosed(t, s, 0)
			s = requireRestores(t, s, "covered loam")
			soilAction(t, s, digAction(15, 3, 6), stack("block.stone", 1))
			requireSoilClosed(t, s, 0)
			if zoneNutrients(t, s, bed) != 7 {
				t.Fatal("loam nutrient stock changed")
			}
		}
	})
	for _, at := range []int{0, 1} {
		t.Run(fmt.Sprintf("lost sight after %d ticks", at), func(t *testing.T) {
			s := workWorld(t)
			c := workCommand(s, "cmd_screen01", digAction(9, 2, 7))
			requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
			for range at {
				stepActions(t, s)
			}
			stampTerrain(t, s, cellWrite{C: Cell{9, 3, 7}, M: bt.Plank})
			if at == 1 {
				for s.Tick < 59 {
					stepActions(t, s)
				}
			}
			out := stepActions(t, s)
			requireOutcome(t, outcomeOf(t, s, c.CommandID), contracts.ActionStatusFailed, contracts.ActionReasonCodeUnknownTarget)
			if len(out.Events) != 1 || len(items(s, c.CreatureID)) != 0 || s.volume.At(9, 2, 7) != bt.Stone {
				t.Fatal("obscured dig had effects")
			}
		})
	}
	t.Run("same tick replacement", func(t *testing.T) {
		// Builders start together. The dirt is ready at tick 20.
		// At tick 60 actor 1 digs it, 2 finishes building stone in
		// the opening, then 3 must not mine that stone for 20 ticks.
		s := workWorld(t)
		if err := s.insertEntity(workCreature("ent_000003", 10, 6)); err != nil {
			t.Fatal(err)
		}
		submit := func(id, actor string, p contracts.ActionParams) {
			c := workCommand(s, id, p)
			c.CreatureID = contracts.EntityID(actor)
			requireOutcome(t, s.SubmitAction(c, &StepOutput{}), contracts.ActionStatusAccepted, "")
		}
		setItems(t, s, "ent_000001", stack("block.dirt", 1))
		setItems(t, s, "ent_000002", stack("block.stone", 1))
		submit("cmd_soft0001", "ent_000001", buildAction("block.dirt", 10, 3, 7))
		submit("cmd_hard0002", "ent_000002", buildAction("block.stone", 10, 3, 7))
		for s.Tick < 40 {
			stepActions(t, s)
		}
		submit("cmd_first001", "ent_000001", digAction(10, 3, 7))
		submit("cmd_later003", "ent_000003", digAction(10, 3, 7))
		for s.Tick < 59 {
			stepActions(t, s)
		}
		for _, w := range []*State{s, s.Clone(), requireRestores(t, s, "competing digs")} {
			stepActions(t, w)
			requireOutcome(t, outcomeOf(t, w, "cmd_first001"), contracts.ActionStatusCompleted, "")
			requireOutcome(t, outcomeOf(t, w, "cmd_hard0002"), contracts.ActionStatusCompleted, "")
			requireOutcome(t, outcomeOf(t, w, "cmd_later003"), contracts.ActionStatusFailed, contracts.ActionReasonCodePreconditionFailed)
			if w.volume.At(10, 3, 7) != bt.Stone || len(items(w, "ent_000003")) != 0 {
				t.Fatal("stole replacement")
			}
			if hash(t, w) != hash(t, s) {
				t.Fatal("divergent completion")
			}
		}
	})
}
