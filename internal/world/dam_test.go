package world

import (
	"fmt"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

// The dam (plan 5, W6, W7b, G4, review focus 1): a build into the channel
// between two basins cuts one body in two across a chunk boundary, and the
// split search turns the smaller basin into a new body two water steps later.

// slurryMaterial is L4's second liquid: it spreads only to 250 mm, spills
// 250 mm over its lip, passes 50 L per lip per tick, steps every 10 ticks
// and wets nothing.
func slurryMaterial() contracts.BlockMaterial {
	return contracts.BlockMaterial{Slug: "test_slurry", Category: contracts.BlockCategoryFluid,
		Liquid: &contracts.LiquidRules{MinDepthMm: 250, SpillHeadMm: 250, LipLitersPerTick: 50, StepTicks: 10, Wets: false}}
}

// liquidTestInputs is a manifest and catalog for a sx × sy × sz volume at the
// origin with 0.5 m blocks and the given materials: the island's dig and
// build_block, 16 slots of 32, placement over the volume less a 1-block rim,
// and the creature asset.
func liquidTestInputs(t testing.TB, sx, sy, sz int, materials []contracts.BlockMaterial) (contracts.WorldManifest, contracts.AssetManifest) {
	t.Helper()
	island, _ := loadIsland(t)
	m, cat := flatInputs(16)
	m.Perception = island.Perception
	m.Blocks = bt.Rules(sx, sy, sz)
	m.Blocks.Materials = materials
	m.Placement = contracts.PlacementBounds{Min: contracts.BlockPos{X: 1, Y: 1, Z: 1}, Max: contracts.BlockPos{X: int64(sx - 2), Y: int64(sy - 2), Z: int64(sz - 2)}}
	for _, def := range island.Actions {
		if def.Kind == contracts.ActionKindDig || def.Kind == contracts.ActionKindBuildBlock {
			m.Actions = append(m.Actions, def)
		}
	}
	cat.Assets = append(cat.Assets, contracts.AssetDefinition{AssetID: "creature.test", Footprint: contracts.GridFootprint{Width: 2, Depth: 2}})
	return m, cat
}

// creatureAt is creature id standing with its feet in cell feet, carrying
// held.
func creatureAt(id contracts.EntityID, feet Cell, held ...contracts.ItemStack) contracts.Entity {
	e := workCreature(id, feet.X, feet.Z)
	e.Transform.Position.Y = float64(feet.Y) * 0.5
	e.Inventory.Items = append([]contracts.ItemStack{}, held...)
	return e
}

// liquidState builds a state over fill with contact wetness and the given
// bodies and entities.
func liquidTestState(t testing.TB, m contracts.WorldManifest, cat contracts.AssetManifest, fill func(x, y, z int) uint16,
	bodies []contracts.WaterBody, entities ...contracts.Entity) *State {
	t.Helper()
	w := bt.World(m.Blocks, fill, bt.ContactWet(m.Blocks, fill), bodies)
	w.WorldID = m.WorldID
	b, err := NewBundle(m, cat, w, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, entities)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The dam world's cells.
var (
	damCell    = Cell{32, 4, 32}
	damFeet    = Cell{32, 5, 31}
	damAnchor  = Cell{1, 2, 1}
	damWest    = Cell{31, 4, 32} // the dam's west face-neighbour, basin W's seed
	damEast    = Cell{33, 4, 32} // its east face-neighbour, basin E's seed
	damLevel   = int64(2375)
	damTotal   = int64(1226531) // LitersAt(2375) over both basins and the channel
	damEastL   = int64(608188)  // LitersAt(2375) over basin E and x 33
	damWestL   = int64(618343)  // the remainder
	damEastMin = Cell{34, 2, 1} // basin E's smallest cell, the formed body's anchor
)

// inDamBasin reports whether column (x, z) lies in basin W (x 1–29, z 1–62)
// or basin E (x 34–62, z 1–61).
func inDamBasin(x, z int) bool {
	return (x >= 1 && x <= 29 && z >= 1 && z <= 62) || (x >= 34 && x <= 62 && z >= 1 && z <= 61)
}

// damWorld is a 64 × 16 × 64 volume at the origin with 0.5 m blocks: y0
// bedrock, y1–y4 stone, air above. Basin W (x 1–29, z 1–62) and basin E
// (x 34–62, z 1–61), both y 2–4, are joined by a channel at y4, z 32,
// x 30–33, which crosses the chunk edge between x 31 and 32. One body at
// 2375 mm anchored at (1,2,1) fills them:
//   - "pool": wb_pool of water, its volume from LitersAt;
//   - "sea": wb_sea, the sea;
//   - "spring": wb_spring, a spring of 40 L a tick with no lip to emit through;
//   - "slurry": wb_pool of test_slurry, with the rules holding both liquids.
//
// ent_000001 stands at (32,5,31) carrying 2 block.stone.
func damWorld(t testing.TB, variant string) *State {
	t.Helper()
	materials := bt.Rules(1, 1, 1).Materials
	liquid := bt.Water
	if variant == "slurry" {
		liquid = uint16(len(materials))
		materials = append(materials, slurryMaterial())
	}
	m, cat := liquidTestInputs(t, 64, 16, 64, materials)
	fill := func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y >= 5:
			return bt.Air
		case y >= 2 && inDamBasin(x, z), y == 4 && z == 32 && x >= 30 && x <= 33:
			return liquid
		}
		return bt.Stone
	}
	counts := []int32{0, 0, 29*62 + 29*61, 29*62 + 29*61, 29*62 + 29*61 + 4}
	var body contracts.WaterBody
	switch variant {
	case "pool", "slurry":
		body = pool("wb_pool", damAnchor, nil, counts, damLevel)
		if *body.VolumeLiters != damTotal {
			t.Fatalf("the dam pool holds %d L", *body.VolumeLiters)
		}
	case "sea":
		body = contracts.WaterBody{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: posOf(damAnchor), LevelMm: damLevel, Falls: []contracts.WaterFall{}}
	case "spring":
		inflow := int64(40)
		body = contracts.WaterBody{ID: "wb_spring", Kind: contracts.WaterBodyKindSpring, Anchor: posOf(damAnchor), LevelMm: damLevel,
			InflowLitersPerTick: &inflow, Falls: []contracts.WaterFall{}}
	default:
		t.Fatalf("no dam variant %q", variant)
	}
	return liquidTestState(t, m, cat, fill, []contracts.WaterBody{body}, creatureAt("ent_000001", damFeet, stack("block.stone", 2)))
}

// buildCell has creature id build item at cell c, stepping [l, ActionSystem]
// until the build is terminal, and returns the drafts of the tick that
// completed it.
func buildCell(t testing.TB, s *State, l System, id contracts.EntityID, c Cell, item contracts.Slug) StepOutput {
	t.Helper()
	cmd := contracts.ActionCommand{
		CommandID: contracts.CommandID(fmt.Sprintf("cmd_build%03d%03d%03d%06d", c.X, c.Y, c.Z, s.Tick)), WorldID: s.WorldID, CreatureID: id,
		Issuer: contracts.CommandIssuerTestScript, ObservedTick: s.Tick, ExpiresAtTick: s.Tick + 10, Action: buildAction(item, int64(c.X), int64(c.Y), int64(c.Z)),
	}
	if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("build %v: %+v", c, o)
	}
	step := scheduledSteps(t, s, l, ActionSystem{})
	for range 400 {
		out := step()
		if o, _ := s.Commands.Outcome(cmd.CommandID); Terminal(o.Status) {
			if o.Status != contracts.ActionStatusCompleted {
				t.Fatalf("build %v: %+v", c, o)
			}
			return out
		}
	}
	t.Fatalf("build %v did not finish", c)
	return StepOutput{}
}

func positions(cells ...Cell) []contracts.BlockPos {
	out := make([]contracts.BlockPos, len(cells))
	for i, c := range cells {
		out[i] = posOf(c)
	}
	return out
}

// requireReachableOrPending is the Task 10 ruling: every body's cells are
// reachable from its anchor, or its entry in the body list names pending
// seeds. No step disconnects part of a body silently.
func requireReachableOrPending(t testing.TB, s *State, after string) {
	t.Helper()
	x := s.liquids.index
	for _, w := range s.volume.Water() {
		b := mustSlot(t, s, w.ID)
		total := 0
		for _, n := range x.layers(b) {
			total += int(n)
		}
		seen := map[int32]bool{x.index(cellOf(w.Anchor)): true}
		queue := []Cell{cellOf(w.Anchor)}
		for len(queue) > 0 {
			c := queue[0]
			queue = queue[1:]
			for _, f := range faces {
				n := Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}
				if x.slotAt(n) == b && !seen[x.index(n)] {
					seen[x.index(n)] = true
					queue = append(queue, n)
				}
			}
		}
		if len(seen) != total && len(w.Pending) == 0 {
			t.Fatalf("%s: %s reaches %d of its %d cells from its anchor and lists no pending seed", after, w.ID, len(seen), total)
		}
	}
}

// damBuild builds the dam with the default liquid system and returns the
// build's blocks_changed.
func damBuild(t testing.TB, s *State, l LiquidSystem) *contracts.BlocksChangedEvent {
	t.Helper()
	return blocksChangedIn(t, buildCell(t, s, l, "ent_000001", damCell, "block.stone"), contracts.BlockChangeCauseBuild)
}

// TestDamSplitsThePoolAcrossAChunkBoundary (W6, W7b, B1, I4): the dam's
// build event replaces wb_pool with the two seeds on either side of the dam,
// its volume and its level. The first water step spends its 8,192 visits and
// publishes nothing; the second finds basin E exhausted first, at about
// 10,617 visits, and publishes it as wb_f000001 with LitersAt at the common
// 2375 mm, wb_pool keeping basin W, the remainder and its anchor, with no
// cell change. The ledger identity holds throughout.
func TestDamSplitsThePoolAcrossAChunkBoundary(t *testing.T) {
	s := damWorld(t, "pool")
	if x := s.liquids.index; x.chunkOf(damWest) == x.chunkOf(damEast) {
		t.Fatal("the channel does not cross a chunk edge")
	}
	start := finiteLiters(s)
	e := damBuild(t, s, LiquidSystem{})
	if want := (contracts.BlockCellChange{B: posOf(damCell), From: "water", To: "stone"}); len(e.Changes) != 1 || e.Changes[0] != want {
		t.Fatalf("changes %s", jsonOf(t, e.Changes))
	}
	total := damTotal
	want := contracts.WaterBody{ID: "wb_pool", Kind: contracts.WaterBodyKindPool, Anchor: posOf(damAnchor), LevelMm: damLevel, VolumeLiters: &total,
		Falls: []contracts.WaterFall{}, Pending: positions(damWest, damEast)}
	if jsonOf(t, e.Water.Bodies) != jsonOf(t, []contracts.WaterBody{want}) || len(e.Water.Removed) != 0 {
		t.Fatalf("water %s, want %s", jsonOf(t, e.Water), jsonOf(t, want))
	}
	if counts := s.liquids.index.layers(mustSlot(t, s, "wb_pool")); blocks.LevelOf(0, counts, damTotal) != damLevel {
		t.Fatalf("the level is not LevelOf over %v", counts)
	}
	requireReachableOrPending(t, s, "the build")
	requireRestores(t, s, "the build")

	noBlocksChanged(t, stepToWater(t, s))
	requireLedger(t, s, start)
	if splits := s.liquids.runs[0].splits; len(splits) != 1 || splits[0].Body != "wb_pool" || len(splits[0].Groups) != 2 {
		t.Fatalf("after one step the search is %+v", splits)
	}
	requireRestores(t, s, "the first step")

	e = flowOf(t, s, stepToWater(t, s))
	east, west := damEastL, damWestL
	wantBodies := []contracts.WaterBody{
		{ID: "wb_f000001", Kind: contracts.WaterBodyKindPool, Anchor: posOf(damEastMin), LevelMm: damLevel, VolumeLiters: &east, Falls: []contracts.WaterFall{}},
		{ID: "wb_pool", Kind: contracts.WaterBodyKindPool, Anchor: posOf(damAnchor), LevelMm: damLevel, VolumeLiters: &west, Falls: []contracts.WaterFall{}},
	}
	if len(e.Changes) != 0 || len(e.Chunks) != 0 || jsonOf(t, e.Water.Bodies) != jsonOf(t, wantBodies) || len(e.Water.Removed) != 0 {
		t.Fatalf("the split event %s, want bodies %s", jsonOf(t, e), jsonOf(t, wantBodies))
	}
	if east+west != damTotal || len(s.liquids.runs[0].splits) != 0 || s.liquids.nextBody != 2 {
		t.Fatalf("splits %+v, next body %d", s.liquids.runs[0].splits, s.liquids.nextBody)
	}
	requireLedger(t, s, start)
	requireReachableOrPending(t, s, "the split")
	requireIndexMatchesABuild(t, s, "the split")
	requireRestores(t, s, "the split")
	for range 3 {
		noBlocksChanged(t, stepToWater(t, s))
	}
}

// TestDamSplitVisits (W6, W9): the search finds basin E exhausted at its
// turn after 10,617 visits, 8,192 in the first step and 2,425 in the
// second: round-robin from basin W's seed, each basin has taken 5,308 visits
// and basin W one more when basin E's turn finds its queue empty.
func TestDamSplitVisits(t *testing.T) {
	s := damWorld(t, "pool")
	damBuild(t, s, LiquidSystem{})
	probe := &costProbe{}
	step := scheduledSteps(t, s, probe, ActionSystem{})
	var visits []int
	for len(visits) < 2 {
		if step(); s.Tick%5 == 0 {
			visits = append(visits, probe.cost.Visits)
		}
	}
	if !slices.Equal(visits, []int{8192, 2425}) {
		t.Fatalf("visits %v, want [8192 2425]", visits)
	}
	if _, ok := s.liquids.index.slotOf("wb_f000001"); !ok {
		t.Fatal("no split")
	}
}

// TestSeaSplitCountsSeaOut (W4, W6): the dam cuts basin E off the sea. It
// becomes wb_f000001 holding LitersAt at the sea's 2375 mm, seaOut grows by
// exactly that, and wb_sea keeps basin W and its anchor.
func TestSeaSplitCountsSeaOut(t *testing.T) {
	s := damWorld(t, "sea")
	e := damBuild(t, s, LiquidSystem{})
	if len(e.Water.Bodies) != 1 || e.Water.Bodies[0].ID != "wb_sea" || !slices.Equal(e.Water.Bodies[0].Pending, positions(damWest, damEast)) {
		t.Fatalf("water %s", jsonOf(t, e.Water))
	}
	requireRestores(t, s, "the build")
	noBlocksChanged(t, stepToWater(t, s))
	e = flowOf(t, s, stepToWater(t, s))
	east := damEastL
	wantBodies := []contracts.WaterBody{
		{ID: "wb_f000001", Kind: contracts.WaterBodyKindPool, Anchor: posOf(damEastMin), LevelMm: damLevel, VolumeLiters: &east, Falls: []contracts.WaterFall{}},
		{ID: "wb_sea", Kind: contracts.WaterBodyKindSea, Anchor: posOf(damAnchor), LevelMm: damLevel, Falls: []contracts.WaterFall{}},
	}
	if jsonOf(t, e.Water.Bodies) != jsonOf(t, wantBodies) {
		t.Fatalf("water %s, want %s", jsonOf(t, e.Water.Bodies), jsonOf(t, wantBodies))
	}
	if l := s.LiquidLedger("water"); l != (liquidLedger{SeaOut: damEastL}) {
		t.Fatalf("ledger %+v", l)
	}
	requireLedger(t, s, 0)
	requireIndexMatchesABuild(t, s, "the sea split")
	requireRestores(t, s, "the sea split")
}

// damScript runs the dam with l from the build's admission to two water
// steps after the split, saving after every tick. Each checkpoint must
// validate and restore with the same hash, and the restored run, stepped in
// lockstep with the straight run for horizon ticks (or to the end when
// horizon is 0), must draft the same events and hash alike every tick. It
// returns the tick that published the split.
func damScript(t *testing.T, l LiquidSystem, horizon int) contracts.Tick {
	t.Helper()
	s := damWorld(t, "pool")
	start := finiteLiters(s)
	cmd := workCommand(s, "cmd_dam0000001", buildAction("block.stone", int64(damCell.X), int64(damCell.Y), int64(damCell.Z)))
	if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("the dam build: %+v", o)
	}
	systems := []System{l, ActionSystem{}}
	step := scheduledSteps(t, s, systems...)
	type follower struct {
		step func() StepOutput
		s    *State
		left int
	}
	var followers []follower
	var split contracts.Tick
	stepsAfter := -1
	for stepsAfter < 2 {
		if s.Tick > 4000 {
			t.Fatal("the dam never split")
		}
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		r, err := RestoreCheckpoint(raw, s.bundle)
		if err != nil {
			t.Fatalf("tick %d: restore: %v", s.Tick, err)
		}
		if hash(t, r) != hash(t, s) {
			t.Fatalf("tick %d: the restored hash differs", s.Tick)
		}
		followers = append(followers, follower{scheduledSteps(t, r, systems...), r, horizon})
		out := eventsJSON(t, step().Events)
		kept := followers[:0]
		for _, f := range followers {
			if got := eventsJSON(t, f.step().Events); got != out || hash(t, f.s) != hash(t, s) {
				t.Fatalf("tick %d: a run restored %d ticks earlier differs:\n%s\n%s", s.Tick, horizon-f.left+1, out, got)
			}
			if f.left--; horizon == 0 || f.left > 0 {
				kept = append(kept, f)
			}
		}
		followers = kept
		requireLedger(t, s, start)
		requireReachableOrPending(t, s, fmt.Sprintf("tick %d", s.Tick))
		if _, ok := s.liquids.index.slotOf("wb_f000001"); ok && split == 0 {
			split = s.Tick
		}
		if split != 0 && s.Tick%5 == 0 {
			stepsAfter++
		}
	}
	return split
}

// TestDamScriptCheckpointsEveryTick (W7b, G4, review focus 1): a save after
// every tick of the dam, from the build's admission to two water steps after
// the split, validates, restores, and continues exactly as the straight run.
// With 64 visits a step the split publishes later, and every save while the
// search is open restores too.
func TestDamScriptCheckpointsEveryTick(t *testing.T) {
	quick := damScript(t, LiquidSystem{}, 0)
	if testing.Short() {
		t.Skip("the 64-visit dam takes some 850 ticks")
	}
	slow := damScript(t, LiquidSystem{limits: liquidLimits{Visits: 64}}, 6)
	if slow <= quick {
		t.Fatalf("with 64 visits the split published at tick %d, by default at %d", slow, quick)
	}
}
