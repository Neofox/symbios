package contracts_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

func strs[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

func sameSet(t *testing.T, label string, a, b []string) {
	t.Helper()
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	if !slices.Equal(x, y) {
		t.Errorf("%s drifted:\n  %v\n  %v", label, x, y)
	}
}

func TestActionParamsCoverEveryActionKind(t *testing.T) {
	var kinds []string
	for _, k := range contracts.ActionKindValues {
		raw := []byte(`{"kind":"` + string(k) + `"}`)
		var p contracts.ActionParams
		// Decoding selects the variant; a missing variant reports "unknown kind".
		err := json.Unmarshal(raw, &p)
		if err != nil && bytes.Contains([]byte(err.Error()), []byte("unknown kind")) {
			t.Errorf("ActionParams has no variant for %s", k)
			continue
		}
		kinds = append(kinds, p.Kind())
	}
	sameSet(t, "ActionParams variants vs ActionKind", kinds, strs(contracts.ActionKindValues))
}

func TestIslandWorldData(t *testing.T) {
	raw, err := os.ReadFile("../../worlds/island/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := contracts.Decode[contracts.WorldManifest](raw)
	if err != nil {
		t.Fatalf("worlds/island/manifest.json: %v", err)
	}
	if m.ProtocolVersion != contracts.CurrentProtocolVersion {
		t.Errorf("manifest protocolVersion %s, contracts are %s", m.ProtocolVersion, contracts.CurrentProtocolVersion)
	}
	var declared []string
	for _, a := range m.Actions {
		declared = append(declared, string(a.Kind))
		// paramsContract must name the ActionParams variant selected by kind.
		var p contracts.ActionParams
		_ = json.Unmarshal([]byte(`{"kind":"`+string(a.Kind)+`"}`), &p)
		if got := setVariant(p); got != a.ParamsContract {
			t.Errorf("action %s: paramsContract %s, union variant is %s", a.Kind, a.ParamsContract, got)
		}
	}
	sameSet(t, "manifest actions vs ActionKind", declared, strs(contracts.ActionKindValues))
	items := make(map[contracts.Slug]bool)
	for _, row := range m.Workshop.Items {
		if items[row.ItemType] {
			t.Errorf("duplicate workshop item %s", row.ItemType)
		}
		items[row.ItemType] = true
	}
	for _, recipe := range m.Recipes {
		for _, stack := range slices.Concat(recipe.Inputs, recipe.Outputs) {
			if !items[stack.ItemType] {
				t.Errorf("%s references missing workshop item %s", recipe.RecipeID, stack.ItemType)
			}
		}
	}
	cell, voxel := m.Blocks.Volume.BlockMeters, m.Blocks.VoxelMeters
	if r := cell / voxel; r < 1 || r != float64(int(r)) {
		t.Errorf("blockMeters (%v) must be an integer multiple of voxelMeters (%v)", cell, voxel)
	}
	lo, hi, sz := m.Placement.Min, m.Placement.Max, m.Blocks.Volume.Size
	if lo.X < 0 || lo.Y < 0 || lo.Z < 0 || lo.X > hi.X || lo.Y > hi.Y || lo.Z > hi.Z || hi.X >= sz.X || hi.Y >= sz.Y || hi.Z >= sz.Z {
		t.Error("placement outside volume", m.Placement)
	}
	if m.Clock.BioStepMillis%m.Clock.StepMillis != 0 {
		t.Errorf("bioStepMillis must be a multiple of stepMillis")
	}

	raw, err = os.ReadFile("../../worlds/island/entities.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Entities []jsontext.Value `json:"entities"`
	}
	if err := json.Unmarshal(raw, &doc, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i, e := range doc.Entities {
		ent, err := contracts.Decode[contracts.Entity](e)
		if err != nil {
			t.Errorf("entities[%d]: %v", i, err)
			continue
		}
		if seen[string(ent.ID)] {
			t.Errorf("duplicate entity id %s", ent.ID)
		}
		seen[string(ent.ID)] = true
		if ent.Inventory != nil {
			for _, stack := range ent.Inventory.Items {
				if !items[stack.ItemType] {
					t.Errorf("%s carries missing workshop item %s", ent.ID, stack.ItemType)
				}
			}
		}
	}
}

// setVariant returns the type name of the single non-nil union field.
func setVariant(u any) string {
	v := reflect.ValueOf(u)
	for i := range v.NumField() {
		if !v.Field(i).IsNil() {
			return v.Type().Field(i).Name
		}
	}
	return ""
}

type streamExpectation struct {
	Result           string `json:"result"`
	Line             int    `json:"line"`
	Reason           string `json:"reason"`
	FinalRevision    int64  `json:"finalRevision"`
	FinalEventCursor int64  `json:"finalEventCursor"`
	Note             string `json:"note"`
}

// TestStreamFixtures validates every recorded message and checks producer-side
// continuity rules on the "ok" recordings: one epoch, deltas chained by
// baseRevision, gapless event sequence, heartbeats consistent with state.
// Consumer behaviour on bad streams is tested in packages/contracts.
func TestStreamFixtures(t *testing.T) {
	dir := "../../contracts/v1/fixtures/streams"
	raw, err := os.ReadFile(filepath.Join(dir, "expectations.json"))
	if err != nil {
		t.Fatal(err)
	}
	var exp map[string]streamExpectation
	if err := json.Unmarshal(raw, &exp); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if len(files) != len(exp) {
		t.Fatalf("%d stream fixtures but %d expectations", len(files), len(exp))
	}
	for _, path := range files {
		name := filepath.Base(path[:len(path)-len(".jsonl")])
		e, ok := exp[name]
		if !ok {
			t.Errorf("%s has no expectation", name)
			continue
		}
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			var msgs []contracts.StreamMessage
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 1<<20), 1<<20)
			for line := 1; sc.Scan(); line++ {
				m, err := contracts.Decode[contracts.StreamMessage](sc.Bytes())
				if err != nil {
					t.Fatalf("line %d: %v", line, err)
				}
				msgs = append(msgs, m)
			}
			if len(msgs) == 0 || msgs[0].HelloMessage == nil {
				t.Fatal("streams must start with hello")
			}
			if e.Result != "ok" {
				return
			}
			epoch := msgs[0].HelloMessage.Epoch
			var rev, cursor int64 = -1, 0
			for i, m := range msgs[1:] {
				switch {
				case m.SnapshotMessage != nil:
					s := m.SnapshotMessage.Snapshot
					if s.Epoch != epoch {
						t.Fatalf("message %d: snapshot epoch differs from hello", i+2)
					}
					rev, cursor = int64(s.Revision), int64(s.EventCursor)
				case m.DeltaMessage != nil:
					d := m.DeltaMessage.Delta
					if d.Epoch != epoch || int64(d.BaseRevision) != rev || d.Revision <= d.BaseRevision {
						t.Fatalf("message %d: delta %d/%d does not chain from revision %d", i+2, d.BaseRevision, d.Revision, rev)
					}
					rev = int64(d.Revision)
				case m.EventMessage != nil:
					if seq := int64(m.EventMessage.Event.Seq); seq != cursor+1 {
						t.Fatalf("message %d: event seq %d after cursor %d (gap)", i+2, seq, cursor)
					} else {
						cursor = seq
					}
				case m.HeartbeatMessage != nil:
					h := m.HeartbeatMessage
					if h.Epoch != epoch || int64(h.Revision) != rev || int64(h.EventCursor) != cursor {
						t.Fatalf("message %d: heartbeat (%d, %d) disagrees with state (%d, %d)", i+2, h.Revision, h.EventCursor, rev, cursor)
					}
				}
			}
			if rev != e.FinalRevision || cursor != e.FinalEventCursor {
				t.Fatalf("final revision/cursor %d/%d, want %d/%d", rev, cursor, e.FinalRevision, e.FinalEventCursor)
			}
		})
	}
}

func stack(item string, n int64) contracts.ItemStack {
	return contracts.ItemStack{ItemType: contracts.Slug(item), Quantity: n}
}

func slugs(in ...string) []contracts.Slug {
	out := make([]contracts.Slug, len(in))
	for i, s := range in {
		out[i] = contracts.Slug(s)
	}
	return out
}

// islandScenery is the island scenery table including the W4 species bindings.
func islandScenery() []contracts.SceneryKind {
	salvage := func(ms int64, items ...contracts.ItemStack) *contracts.SceneryClear {
		return &contracts.SceneryClear{DurationMillis: contracts.DurationMillis(ms), Yields: items}
	}
	clear := func(ms int64, item string, n int64) *contracts.SceneryClear {
		return salvage(ms, stack(item, n))
	}
	gather := func(ms int64, item string, n, uses int64) *contracts.SceneryGather {
		return &contracts.SceneryGather{DurationMillis: contracts.DurationMillis(ms), Yields: []contracts.ItemStack{stack(item, n)}, Uses: uses}
	}
	kind := func(k string, walk bool, c *contracts.SceneryClear, g *contracts.SceneryGather, assets ...string) contracts.SceneryKind {
		return contracts.SceneryKind{
			Kind: contracts.Slug(k), AssetIDs: slugs(assets...), BlocksWalking: walk, BlocksBuilding: true,
			Support: contracts.ScenerySupport("ground"), Clear: c, Gather: g,
		}
	}
	plant := func(name, species, asset string) contracts.SceneryKind {
		k := kind("scenery."+name, species != "shrub", nil, nil, "flora."+asset)
		slug := contracts.Slug("flora." + species)
		k.Species = &slug
		return k
	}
	crop := func(name, asset string) contracts.SceneryKind {
		k := kind("scenery."+name, false, nil, nil, asset)
		k.Species = new(contracts.Slug("flora." + name))
		return k
	}
	hive := crop("beehive_tree", "prop.beehive_tree")
	hive.BlocksWalking = true
	fence := kind("scenery.garden_fence", false, clear(3000, "furniture.fence", 1), nil, "prop.fence.garden")
	fence.BlocksBuilding = false
	return []contracts.SceneryKind{
		plant("shrub", "shrub", "shrub"),
		plant("pine_small", "pine", "pine.small"),
		plant("pine", "pine", "pine.tall"),
		plant("birch_small", "birch", "birch.small"),
		plant("birch", "birch", "birch"),
		plant("round_small", "round", "tree.round_small"),
		plant("round", "round", "tree.round"),
		plant("maple", "maple", "maple"),
		plant("apple", "apple", "apple_tree"),
		kind("scenery.boulder_small", false, clear(3000, "block.stone", 1), nil, "prop.boulder_small"),
		kind("scenery.driftwood", true, clear(3000, "block.log", 1), nil, "prop.driftwood"),
		kind("scenery.quarry", true, clear(9000, "block.gravel", 2), gather(4000, "block.stone", 1, 12), "prop.quarry_blocks"),
		kind("scenery.clay_mound", true, clear(9000, "block.dirt", 2), gather(4000, "block.clay", 1, 8), "prop.clay_mound"),
		kind("scenery.ore_vein", true, clear(9000, "block.gravel", 2), gather(6000, "block.ore", 1, 6), "prop.ore_vein"),
		plant("giant_mushroom", "giant_mushroom", "giant_mushroom"),
		kind("scenery.standing_stone", true, clear(18000, "block.cut_stone", 3), nil, "prop.standing_stone"),
		kind("scenery.standing_stone.fallen", true, clear(12000, "block.cut_stone", 2), nil, "prop.standing_stone.fallen"),
		kind("scenery.crystal_cluster", true, clear(10000, "block.stone", 2), gather(6000, "block.gemstone", 1, 2), "prop.crystal_cluster"),
		kind("scenery.signpost", true, clear(4500, "furniture.sign", 1), nil, "prop.signpost"),
		kind("scenery.shipwreck", true, salvage(27000, stack("block.plank", 6), stack("material.iron_ingot", 1), stack("material.rope", 2)), gather(7000, "curio.sea_chest", 1, 1), "prop.shipwreck"),
		kind("scenery.lantern_post", true, salvage(6000, stack("block.plank", 1), stack("furniture.lantern", 1)), nil, "prop.lantern_post"),
		kind("scenery.cave_mouth", true, salvage(24000, stack("block.gravel", 3), stack("block.stone", 5)), gather(6500, "block.coal", 1, 5), "prop.cave_mouth"),
		hive,
		kind("scenery.crate_stack", true, salvage(7500, stack("block.plank", 2), stack("material.rope", 1)), gather(3500, "curio.crate", 1, 2), "prop.crate_stack"),
		kind("scenery.woodpile", true, clear(4500, "material.twig", 3), gather(2500, "block.log", 1, 5), "prop.woodpile"),
		kind("scenery.stump_seat", true, clear(5000, "furniture.stool", 1), nil, "prop.stump_seat"),
		kind("scenery.potting_bench", false, salvage(8000, stack("furniture.flower_pot", 1), stack("furniture.table", 1)), gather(2500, "block.compost", 1, 3), "prop.potting_bench"),
		crop("flower_bank", "prop.flower_bank"),
		fence,
		crop("flax", "flora.flax"),
		crop("wheat", "flora.wheat"),
		crop("herb", "deco.flower_white"),
		crop("mushroom", "deco.mushroom"),
		// W2.2: the redesigned island places its oaks, berry bushes and plums
		// as scenery too.
		plant("oak", "oak", "oak_tree.large"),
		plant("berry", "berry", "berry_bush"),
		plant("plum", "plum", "plum"),
	}
}

func readIslandManifest(t *testing.T) contracts.WorldManifest {
	t.Helper()
	raw, err := os.ReadFile("../../worlds/island/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := contracts.Decode[contracts.WorldManifest](raw)
	if err != nil {
		t.Fatalf("worlds/island/manifest.json: %v", err)
	}
	return m
}

// TestIslandPlan4Data pins plan 4's world data: inventory rules, scenery kinds,
// the building recipes, the edit action definitions and the seed creature's slots.
func TestIslandPlan4Data(t *testing.T) {
	m := readIslandManifest(t)
	if m.Inventory.Slots != 16 || m.Inventory.MaxStack != 32 {
		t.Errorf("inventory %+v, want {16 32}", m.Inventory)
	}
	for _, k := range m.Scenery {
		if k.Species == nil && (k.Clear == nil || len(k.Clear.Yields) == 0) {
			t.Errorf("%s must be alive or recoverable, even after its last gather", k.Kind)
		}
	}
	want := islandScenery()
	if len(m.Scenery) != len(want) {
		t.Errorf("scenery has %d kinds, want %d", len(m.Scenery), len(want))
	}
	for i := range min(len(m.Scenery), len(want)) {
		if !reflect.DeepEqual(m.Scenery[i], want[i]) {
			t.Errorf("scenery[%d] = %+v, want %+v", i, m.Scenery[i], want[i])
		}
	}

	recipes := map[contracts.Slug]contracts.Recipe{}
	for _, r := range m.Recipes {
		recipes[r.RecipeID] = r
	}
	for id, io := range map[string][2]contracts.ItemStack{
		"recipe.plank":     {stack("block.log", 1), stack("block.plank", 4)},
		"recipe.cobble":    {stack("block.stone", 1), stack("block.cobble", 1)},
		"recipe.cut_stone": {stack("block.stone", 2), stack("block.cut_stone", 1)},
		"recipe.clay_tile": {stack("block.clay", 1), stack("block.clay_tile", 1)},
		"recipe.thatch":    {stack("material.reed", 2), stack("block.thatch", 1)},
	} {
		want := contracts.Recipe{
			RecipeID: contracts.Slug(id), Inputs: []contracts.ItemStack{io[0]}, Outputs: []contracts.ItemStack{io[1]}, DurationMillis: 2000,
		}
		if got, ok := recipes[want.RecipeID]; !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("recipe %s = %+v, want %+v", id, got, want)
		}
	}
	for _, r := range recipes {
		if slices.Contains(r.Outputs, stack("block.brick", 1)) && (r.StationAssetID == nil || *r.StationAssetID != "station.kiln" || r.FuelItemType == nil) {
			t.Errorf("unfired brick in %s", r.RecipeID)
		}
	}
	if _, ok := recipes["recipe.twig_stool"]; !ok {
		t.Error("recipe.twig_stool was dropped")
	}

	type def struct {
		target contracts.ActionTargetKind
		params string
		rangeM float64
		maxMs  int64
	}
	for kind, d := range map[contracts.ActionKind]def{
		"dig":         {"cell", "DigParams", 2.5, 30000},
		"build_block": {"cell", "BuildBlockParams", 2.5, 30000},
		"clear":       {"scenery", "ClearParams", 2.5, 30000},
		"gather":      {"entity_scenery_or_source", "GatherParams", 2.5, 60000},
		"craft":       {"optional_entity", "CraftParams", 2, 120000},
		"drink":       {"entity_item_or_source", "DrinkParams", 1.5, 30000},
		"water":       {"entity_or_cell", "WaterParams", 1.5, 20000},
		"plant":       {"cell", "PlantParams", 1.5, 30000},
		"rest":        {"optional_entity", "RestParams", 2, 3600000},
		"sleep":       {"optional_entity", "SleepParams", 2, 43200000},
		"place":       {"cell", "PlaceParams", 2, 30000},
		"pick_up":     {"entity", "PickUpParams", 2, 30000},
	} {
		i := slices.IndexFunc(m.Actions, func(a contracts.ActionDefinition) bool { return a.Kind == kind })
		if i < 0 {
			t.Errorf("no %s action definition", kind)
			continue
		}
		a := m.Actions[i]
		if a.Target != d.target || a.ParamsContract != d.params || a.RangeMeters != d.rangeM ||
			int64(a.MaxDurationMillis) != d.maxMs || !a.Interruptible || !a.Exclusive {
			t.Errorf("action %s = %+v, want %+v, interruptible and exclusive", kind, a, d)
		}
	}

	raw, err := os.ReadFile("../../worlds/island/entities.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Entities []contracts.Entity `json:"entities"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(doc.Entities, func(e contracts.Entity) bool { return e.ID == "ent_000001" })
	if i < 0 {
		t.Fatal("no seed creature ent_000001")
	}
	seed := doc.Entities[i]
	if seed.Inventory == nil || seed.Creature == nil || seed.Inventory.Capacity != 16 || seed.Creature.CarryCapacity != 16 {
		t.Errorf("seed creature inventory %+v, body %+v: want capacity == carryCapacity == 16", seed.Inventory, seed.Creature)
	}
}

// TestIslandPlan4SceneryCoversExport checks the scenery table against the
// installed catalog and export: every prop has exactly one kind whose
// blocksWalking is its asset's blocksNavigation, and ids follow export order.
func TestIslandPlan4SceneryCoversExport(t *testing.T) {
	m := readIslandManifest(t)
	raw, err := os.ReadFile("../../assets/runtime/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := contracts.Decode[contracts.AssetManifest](raw)
	if err != nil {
		t.Fatal(err)
	}
	blocks := map[contracts.Slug]bool{}
	for _, a := range catalog.Assets {
		blocks[a.AssetID] = a.BlocksNavigation
	}
	kindOf := map[contracts.Slug]contracts.SceneryKind{}
	for _, k := range m.Scenery {
		for _, a := range k.AssetIDs {
			if _, dup := kindOf[a]; dup {
				t.Errorf("asset %s is in two scenery kinds", a)
			}
			nav, ok := blocks[a]
			if !ok {
				t.Errorf("scenery %s names %s, which is not in the catalog", k.Kind, a)
			} else if nav != k.BlocksWalking {
				t.Errorf("scenery %s: blocksWalking %v, but %s has blocksNavigation %v", k.Kind, k.BlocksWalking, a, nav)
			}
			kindOf[a] = k
		}
	}

	f, err := os.Open("../../assets/runtime/world/island.blocks.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := io.ReadAll(g)
	if err != nil {
		t.Fatal(err)
	}
	world, err := contracts.Decode[contracts.BlockWorld](exported)
	if err != nil {
		t.Fatal(err)
	}
	if len(world.Props) != 1323 {
		t.Errorf("export has %d props, want 1323", len(world.Props))
	}
	// Scenery ids are stable (ADR 0012, scenery-ids.ts): each prop has its
	// ledger number, keyed by asset and exported x and z, in ascending order.
	// The ledger numbers 1365 keys densely; the 40 props stamped as blocks
	// and two flower banks replanted on level ground retired their old keys.
	var ledger struct {
		Next int            `json:"next"`
		IDs  map[string]int `json:"ids"`
	}
	b, err := os.ReadFile("../../assets/source/terrain/scenery-ids.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &ledger); err != nil {
		t.Fatal(err)
	}
	numbers := slices.Sorted(maps.Values(ledger.IDs))
	if ledger.Next != 1366 || len(numbers) != 1365 || numbers[0] != 1 || numbers[len(numbers)-1] != 1365 || len(slices.Compact(numbers)) != 1365 {
		t.Fatalf("ledger next %d, %d keys, not numbered 1 to 1365", ledger.Next, len(ledger.IDs))
	}
	metres := func(v float64) string { return strconv.FormatFloat(v+0, 'f', -1, 64) }
	used := map[int]bool{}
	blocking, prev := 0, 0
	for i, p := range world.Props {
		key := string(p.AssetID) + "@" + metres(p.X) + "," + metres(p.Z)
		n, ok := ledger.IDs[key]
		if want := contracts.SceneryID(fmt.Sprintf("scn_%06d", n)); !ok || p.ID != want || n <= prev {
			t.Fatalf("props[%d].id = %s, want the ledger's %s for %s, above %d", i, p.ID, want, key, prev)
		}
		prev = n
		used[n] = true
		k, ok := kindOf[p.AssetID]
		if !ok {
			t.Fatalf("props[%d] (%s) has no scenery kind", i, p.AssetID)
		}
		if k.BlocksWalking {
			blocking++
		}
	}
	if blocking != 935 {
		t.Errorf("%d blocking props, want 935", blocking)
	}
	retired := map[string]int{}
	for key, n := range ledger.IDs {
		if !used[n] {
			retired[strings.Split(key, "@")[0]]++
		}
	}
	if want := map[string]int{"prop.flower_bank": 2, "prop.boulder": 28, "prop.ruin_wall": 6, "prop.sea_stack": 3, "prop.ruined_arch": 1, "prop.stone_altar": 1, "prop.watchtower_ruin": 1}; !maps.Equal(retired, want) {
		t.Errorf("retired ids %v, want %v", retired, want)
	}
}

// TestIslandManifestFixtureIsInstalledManifest keeps the WorldManifest fixture
// a byte copy of the installed island manifest.
func TestIslandManifestFixtureIsInstalledManifest(t *testing.T) {
	installed, err := os.ReadFile("../../worlds/island/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(filepath.Join(fixtureRoot, "valid", "WorldManifest", "island.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(installed, fixture) {
		t.Fatal("contracts/v1/fixtures/valid/WorldManifest/island.json differs from worlds/island/manifest.json; copy it")
	}
}
