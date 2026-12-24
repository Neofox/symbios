package world

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func soilEditManifest(t *testing.T, fill int64) contracts.WorldManifest {
	t.Helper()
	m, _ := loadIsland(t)
	m.WorldID = "wld_soil"
	m.Vegetation = contracts.VegetationConfig{Species: []contracts.SpeciesProfile{}, Founders: []contracts.PlantFounder{}, SeedLots: []contracts.SeedLot{}}
	m.Geology = nil
	m.Blocks = bt.Rules(48, 16, 16)
	m.Placement = contracts.PlacementBounds{Min: blockPos(1, 1, 1), Max: blockPos(46, 14, 14)}
	m.Clock.StartTimeOfDay = 0.5
	bt.W6Climate(t, &m)
	m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
	m.Inventory.Slots = 1
	m.Soil = contracts.SoilRules{GroundwaterCapacityMm: 200, Profiles: []contracts.SoilProfile{
		{Material: "dirt", CapacityMm: 100, InfiltrationMmPerHour: 20, InitialFillPermille: 500},
		{Material: "loam", CapacityMm: 100, InfiltrationMmPerHour: 24, DrainageMmPerHour: 8, InitialFillPermille: fill, Nutrients: 7, MudEligible: true},
		{Material: "peat", CapacityMm: 160, InfiltrationMmPerHour: 16, DrainageMmPerHour: 2, InitialFillPermille: fill, Nutrients: 11, MudEligible: true},
		{Material: "gravel", CapacityMm: 40, InfiltrationMmPerHour: 80, DrainageMmPerHour: 24, InitialFillPermille: fill, Nutrients: 2},
		{Material: "compost", CapacityMm: 100, InfiltrationMmPerHour: 20, CompostDose: 25},
	}}
	for _, name := range []contracts.BlockMaterialSlug{"peat", "gravel", "loam", "compost"} {
		mat := m.Blocks.Materials[bt.Dirt]
		mat.Slug = name
		if name != "compost" {
			mat.Yields = ptr(contracts.Slug("block." + name))
		}
		if i := slices.IndexFunc(m.Blocks.Materials, func(a contracts.BlockMaterial) bool { return a.Slug == name }); i >= 0 {
			m.Blocks.Materials[i] = mat
		} else {
			m.Blocks.Materials = append(m.Blocks.Materials, mat)
		}
	}
	m.Workshop = flatWorkshop(m.Blocks) // includes the artificial compost block
	m.ResourceSupplies = nil            // nothing here carries wool
	m.Finds, m.Animals = nil, nil       // and nothing washes ashore or lives
	m.Restorations, m.Workshop.Spoiled = nil, nil
	m.Recipes = []contracts.Recipe{{RecipeID: "recipe.pack_mud", DurationMillis: 2000,
		Inputs: []contracts.ItemStack{stack("material.mud", 1)}, Outputs: []contracts.ItemStack{stack("block.dirt", 1)}}}
	m.Scenery = []contracts.SceneryKind{{Kind: "scenery.litter", AssetIDs: []contracts.Slug{"deco.fern"}, Support: contracts.ScenerySupportGround,
		Gather: &contracts.SceneryGather{Uses: 1, DurationMillis: 2000, Yields: []contracts.ItemStack{stack("block.compost", 1)}}}}
	return m
}

// One slot, so a change of yield can invalidate a dig.
func soilActor(id contracts.EntityID, feet Cell, held ...contracts.ItemStack) contracts.Entity {
	actor := creatureAt(id, feet, held...)
	actor.AssetID, actor.Creature.Species = "creature.prototype", "creature.prototype"
	actor.Inventory.Capacity, actor.Creature.CarryCapacity = 1, 1
	return actor
}

// The edit site (15,2,6) touches the next chunk at x=16. The actor
// stands on (15,2,8), in reach of the site and the litter.
func soilEditState(t *testing.T, fill int64, terrain map[Cell]contracts.BlockMaterialSlug, plant bool, held ...contracts.ItemStack) *State {
	t.Helper()
	return soilEditWithPlants(t, fill, terrain, plant, nil, held...)
}

func soilEditWithPlants(t *testing.T, fill int64, terrain map[Cell]contracts.BlockMaterialSlug, plant bool, extra []contracts.Entity, held ...contracts.ItemStack) *State {
	t.Helper()
	m := soilEditManifest(t, fill)
	material := make(map[contracts.BlockMaterialSlug]uint16)
	for i, mat := range m.Blocks.Materials {
		material[mat.Slug] = uint16(i)
	}
	block := func(x, y, z int) uint16 {
		if name, ok := terrain[Cell{x, y, z}]; ok {
			i, found := material[name]
			if !found {
				t.Fatal(name)
			}
			return i
		}
		if y == 0 {
			return bt.Bedrock
		}
		if y <= 2 {
			return bt.Stone
		}
		return air
	}
	var water []contracts.WaterBody
	if terrain[Cell{14, 2, 6}] == "water" {
		water = []contracts.WaterBody{{ID: "wb_test", Kind: contracts.WaterBodyKindPool, Anchor: blockPos(14, 2, 6), LevelMm: 1400, VolumeLiters: ptr(int64(100)), Falls: []contracts.WaterFall{}}}
	}
	w := bt.World(m.Blocks, block, bt.ContactWet(m.Blocks, block), water)
	w.WorldID = m.WorldID
	w.Props = []contracts.StaticProp{{ID: "scn_000001", AssetID: "deco.fern", X: 6.5, Y: 1.5, Z: 4.5}}
	bt.Reseal(&w)
	entities := []contracts.Entity{soilActor("ent_000001", Cell{15, 3, 8}, held...)}
	if plant {
		entities = append(entities, contracts.Entity{ID: rootID, Kind: contracts.EntityKindFlora, AssetID: "flora.carrot", Transform: contracts.Transform{Position: feetCentre(Cell{16, 3, 6})}})
	}
	entities = append(entities, extra...)
	if plant || len(extra) > 0 {
		seedTestPlants(t, &m, entities)
	}
	for _, e := range entities {
		if _, err := contracts.Encode(e); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []contracts.Contract{m, w} {
		if _, err := contracts.Encode(v); err != nil {
			t.Fatal(err)
		}
	}
	cat := readWorldJSON[contracts.AssetManifest](t, "../../assets/runtime/manifest.json")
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

func soilAction(t *testing.T, s *State, action contracts.ActionParams, want ...contracts.ItemStack) StepOutput {
	t.Helper()
	cmd := workCommand(s, fmt.Sprintf("cmd_soil%08d", s.Tick), action)
	if _, err := contracts.Encode(cmd); err != nil {
		t.Fatal(err)
	}
	o, out := finishWork(t, s, cmd)
	if got := items(s, cmd.CreatureID); o.Status != contracts.ActionStatusCompleted || !slices.Equal(got, want) {
		t.Fatalf("%s: %s, inventory %v, want %v", o.Kind, o.Status, got, want)
	}
	for _, d := range out.Events {
		wireDraft(t, s, d)
		if e := d.Payload.BlocksChangedEvent; e != nil {
			if err := s.StampBlocks(contracts.EventSeq(s.BlocksRevision()+1), e); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestW3SoilInventory(t *testing.T) {
	for _, tc := range []struct {
		name               string
		material           contracts.BlockMaterialSlug
		fill, water, stock int64
		want               contracts.Slug
	}{
		{"dry loam", "loam", 0, 0, 7, "block.loam"},
		{"dry peat", "peat", 0, 0, 11, "block.peat"},
		{"dry gravel", "gravel", 0, 0, 2, "block.gravel"},
		{"saturated loam", "loam", 1000, 25000, 7, "material.mud"},
		{"saturated peat", "peat", 1000, 40000, 11, "material.mud"},
		{"ineligible gravel", "gravel", 1000, 10000, 2, "block.gravel"},
		{"contact below saturation", "loam", 999, 24975, 7, "block.loam"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Cell{15, 2, 6}
			terrain := map[Cell]contracts.BlockMaterialSlug{c: tc.material}
			if tc.fill == 999 {
				terrain[Cell{14, 2, 6}] = "water"
			}
			s := soilEditState(t, tc.fill, terrain, false)
			if s.volume.Wet(c.X, c.Y, c.Z) != (tc.fill == 999) {
				t.Fatal("wrong contact fixture")
			}
			soilAction(t, s, digAction(15, 2, 6), stack(tc.want, 1))
			floor, ok := s.FieldAt(Cell{15, 1, 6})
			if b := s.WaterBudget(); !ok || floor.FilmML != tc.water || b.ExcavatedNutrients != tc.stock || b.AvailableNutrients != 0 {
				t.Fatalf("floor %+v, budget %+v", floor, b)
			}
			item := tc.want
			if item == "material.mud" {
				item = "block.dirt"
				soilAction(t, s, craftAction("recipe.pack_mud"), stack(item, 1))
			}
			for i := range 3 {
				if i > 0 {
					soilAction(t, s, digAction(15, 2, 6), stack(item, 1))
				}
				soilAction(t, s, buildAction(item, 15, 2, 6))
				bed, ok := s.FieldAt(c)
				if !ok || !bed.HasSoil || contracts.Slug("block."+s.material(c).Slug) != item || bed.WaterML != 0 || bed.FilmML != tc.water || bed.Nutrients != 0 || s.WaterBudget().ExcavatedNutrients != tc.stock {
					t.Fatalf("rebuild %d: %+v %+v", i, bed, s.WaterBudget())
				}
			}
			requireRestores(t, s, "repeated soil edits")
		})
	}
}

func TestW3DigDries(t *testing.T) {
	s := soilEditState(t, 1000, map[Cell]contracts.BlockMaterialSlug{{15, 2, 6}: "loam"}, false, stack("material.mud", 1))
	k, err := NewKernel(s, []System{WeatherSystem{}, RainSystem{}, SoilSystem{}, LiquidSystem{}, ActionSystem{}})
	if err != nil {
		t.Fatal(err)
	}
	advance := func(until contracts.Tick) StepOutput {
		var out StepOutput
		for s.Tick < until {
			out, err = k.Step(s)
			if err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	// Start on saturated loam at 2999, before soil dries it at 3000.
	advance(2998)
	cmd := workCommand(s, "cmd_soildries", digAction(15, 2, 6))
	if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("saturated dig refused: %+v", o)
	}
	done := s.actions[0].DoneAt
	advance(2999)
	requireOutcome(t, outcomeOf(t, s, cmd.CommandID), contracts.ActionStatusRunning, "")
	advance(done - 1)
	bed, _ := s.FieldAt(Cell{15, 2, 6})
	if bed.WaterML >= bed.CapacityML {
		t.Fatal("scheduled soil exchange did not dry the target")
	}
	before := s.BlockSummary()
	fields, inv := jsonOf(t, s.savedFields()), slices.Clone(items(s, cmd.CreatureID))
	out := advance(done)
	o := outcomeOf(t, s, cmd.CommandID)
	if o.Status != contracts.ActionStatusFailed || o.ReasonCode == nil || *o.ReasonCode != contracts.ActionReasonCodeInventoryFull ||
		s.BlockSummary() != before || fields != jsonOf(t, s.savedFields()) || !slices.Equal(inv, items(s, cmd.CreatureID)) || len(out.Events) != 1 || out.Events[0].Payload.ActionStatusChangedEvent == nil {
		t.Fatalf("failed dry dig changed the world: %+v, drafts %+v", o, out)
	}
}

func TestW3Compost(t *testing.T) {
	// North and west meet around a corner. East is a second zone
	// across a chunk seam. The southern wall shields the fourth bed.
	terrain := map[Cell]contracts.BlockMaterialSlug{{15, 2, 6}: "air", {15, 2, 5}: "dirt", {14, 2, 5}: "dirt", {14, 2, 6}: "dirt", {16, 2, 6}: "dirt", {15, 2, 8}: "dirt"}
	s := soilEditState(t, 500, terrain, true)
	soilAction(t, s, gatherAction("scn_000001"), stack("block.compost", 1))
	for _, tc := range []struct {
		action contracts.ActionParams
		reason contracts.ActionReasonCode
	}{
		{gatherAction("scn_000001"), contracts.ActionReasonCodeDepleted},
		{digAction(16, 2, 6), contracts.ActionReasonCodeWouldUnsupport},
		{buildAction("block.compost", 16, 3, 6), contracts.ActionReasonCodePlacementBlocked},
	} {
		before := worldHash(t, s)
		o := s.SubmitAction(workCommand(s, fmt.Sprintf("cmd_reject%08d", s.Commands.size), tc.action), &StepOutput{})
		if o.Status != contracts.ActionStatusRejected || o.ReasonCode == nil || *o.ReasonCode != tc.reason || before != worldHash(t, s) {
			t.Fatalf("refusal: %+v, want %s", o, tc.reason)
		}
	}
	original := mustHash(t, s)
	staged, restored := s.Clone(), requireRestores(t, s, "litter gathered")
	build := buildAction("block.compost", 15, 2, 6)
	left, right := soilAction(t, staged, build), soilAction(t, restored, build)
	if !reflect.DeepEqual(left, right) || mustHash(t, staged) != mustHash(t, restored) || mustHash(t, s) != original {
		t.Fatal("staged or restored amendment diverged")
	}
	for _, tc := range []struct {
		bed  Cell
		want int64
	}{
		{Cell{15, 2, 5}, 13}, {Cell{14, 2, 6}, 13}, {Cell{16, 2, 6}, 12},
		{Cell{15, 2, 6}, 0}, {Cell{15, 2, 8}, 0},
	} {
		if sample, ok := staged.FieldAt(tc.bed); !ok || !sample.HasSoil || sample.Nutrients != tc.want {
			t.Errorf("bed %v: %+v, want %d nutrients", tc.bed, sample, tc.want)
		}
	}
	if b := staged.WaterBudget(); b.CompostNutrients != 25 || b.AvailableNutrients != 25 {
		t.Fatalf("dose %+v", b)
	}
	soilAction(t, staged, digAction(15, 2, 6), stack("block.dirt", 1))
	soilAction(t, staged, buildAction("block.dirt", 15, 2, 6))
	if b := staged.WaterBudget(); b.CompostNutrients != 25 || b.AvailableNutrients != 25 {
		t.Fatal(b)
	}
}

func TestW3CompostZoneOrder(t *testing.T) {
	// A stone corner keeps two beds in the same patch disconnected.
	// North precedes west in zone order even though the west face is
	// visited first. Run the complete script twice from the same seed.
	run := func() (string, []StepOutput) {
		s := soilEditState(t, 500, map[Cell]contracts.BlockMaterialSlug{
			{15, 2, 6}: "air", {15, 2, 5}: "dirt", {14, 2, 6}: "dirt",
		}, false)
		gather := soilAction(t, s, gatherAction("scn_000001"), stack("block.compost", 1))
		build := soilAction(t, s, buildAction("block.compost", 15, 2, 6))
		north, _ := s.FieldAt(Cell{15, 2, 5})
		west, _ := s.FieldAt(Cell{14, 2, 6})
		if north.Nutrients != 13 || west.Nutrients != 12 {
			t.Fatalf("north %+v, west %+v", north, west)
		}
		return mustHash(t, s), []StepOutput{gather, build}
	}
	a, left := run()
	b, right := run()
	if a != b || !reflect.DeepEqual(left, right) {
		t.Fatal("identical inputs gave different amendments or drafts")
	}
}

func TestW3CompostSupports(t *testing.T) {
	// Leave the south face open and stand far enough back to see the
	// centre of the cavity under the upper bed.
	gather := func(t *testing.T, below, above contracts.BlockMaterialSlug) *State {
		t.Helper()
		s := soilEditState(t, 0, map[Cell]contracts.BlockMaterialSlug{
			{15, 2, 6}: "air", {15, 1, 6}: below, {15, 3, 6}: above, {15, 2, 7}: "air",
		}, false)
		placeCreature(t, s, "ent_000001", Cell{15, 3, 10})
		soilAction(t, s, gatherAction("scn_000001"), stack("block.compost", 1))
		return s
	}
	for _, tc := range []struct {
		name         string
		below, above contracts.BlockMaterialSlug
		receiver     Cell
		left, loss   int64
	}{
		{"isolated", "stone", "air", Cell{15, 2, 6}, 0, 25},
		{"soil beneath", "loam", "air", Cell{15, 2, 6}, 32, 0},
		{"upper face", "stone", "dirt", Cell{15, 3, 6}, 25, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := gather(t, tc.below, tc.above)
			soilAction(t, s, buildAction("block.compost", 15, 2, 6))
			if got, ok := s.FieldAt(tc.receiver); !ok || got.Nutrients != 25+s.WaterBudget().OpeningNutrients {
				t.Fatalf("dose failed at %v: %+v", tc.receiver, got)
			}
			for range 3 {
				soilAction(t, s, digAction(15, 2, 6), stack("block.dirt", 1))
				soilAction(t, s, buildAction("block.dirt", 15, 2, 6))
				b := s.WaterBudget()
				if b.CompostNutrients != 25 || b.AvailableNutrients != tc.left || b.ExcavatedNutrients != tc.loss {
					t.Fatalf("reused amendment or lost supported nutrients: %+v", b)
				}
			}
			requireRestores(t, s, "repeated excavation")
		})
	}
	t.Run("no receiving soil under a solid", func(t *testing.T) {
		s := gather(t, "stone", "stone")
		before := worldHash(t, s)
		o := s.SubmitAction(workCommand(s, "cmd_buriedsoil", buildAction("block.compost", 15, 2, 6)), &StepOutput{})
		if o.Status != contracts.ActionStatusRejected || o.ReasonCode == nil || *o.ReasonCode != contracts.ActionReasonCodePlacementBlocked || before != worldHash(t, s) {
			t.Fatalf("buried placement: %+v", o)
		}
	})
}

func TestW3CompostUptake(t *testing.T) {
	// The two identically watered beds start depleted. Both builds
	// consume a single stack and take the same time.
	run := func(amend bool) (*State, RootSample) {
		s := soilEditState(t, 500, map[Cell]contracts.BlockMaterialSlug{{15, 2, 6}: "air", {16, 2, 6}: "dirt", {13, 2, 6}: "dirt"}, true)
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		if before, ok := s.RootAt(rootID); !ok || before.LimitingFactor != "nutrients" || before.NutrientsTaken != 0 {
			t.Fatal(before)
		}
		if amend {
			soilAction(t, s, gatherAction("scn_000001"), stack("block.compost", 1))
			soilAction(t, s, buildAction("block.compost", 15, 2, 6))
		} else {
			soilAction(t, s, digAction(13, 2, 6), stack("block.dirt", 1))
			soilAction(t, s, buildAction("block.dirt", 15, 2, 6))
		}
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		got, ok := s.RootAt(rootID)
		if !ok {
			t.Fatal("lost root")
		}
		return s, got
	}
	plain, a := run(false)
	rich, b := run(true)
	if a.NutrientsTaken != 0 || b.NutrientsTaken <= 0 || b.ConditionPermille <= a.ConditionPermille || b.WaterUptakeML != a.WaterUptakeML || rich.WaterBudget().CompostNutrients != 25 ||
		plain.WaterBudget().CompostNutrients != 0 {
		t.Fatalf("plain %+v, compost %+v", a, b)
	}
	r := requireRestores(t, rich, "compost uptake")
	for _, s := range []*State{rich, r} {
		requireSoilStep(t, s.exchangeSoil(millisPerHour))
	}
	if mustHash(t, rich) != mustHash(t, r) || r.WaterBudget().CompostNutrients != 25 || r.WaterBudget().UptakeNutrients <= b.NutrientsTaken {
		t.Fatal("amendment changed after restart")
	}
}

// Chunks 336 and 337 are directly above supports at the seam. Leave
// both empty, or start 336 with a single diggable block.
func soilExportState(t *testing.T, count int, singleBlock bool) *State {
	t.Helper()
	m := soilEditManifest(t, 0)
	m.Blocks.Volume.Size = contracts.BlockExtent{X: 256, Y: 256, Z: 336}
	m.Placement.Max = blockPos(254, 254, 334)
	cat := readWorldJSON[contracts.AssetManifest](t, "../../assets/runtime/manifest.json")
	compost := stack("block.compost", 1)
	first := soilActor("ent_000001", Cell{15, 16, 3}, compost)
	limit := count + 2
	if singleBlock {
		first.Inventory.Items = []contracts.ItemStack{}
		limit--
	}
	return liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if singleBlock && x == 15 && y == 16 && z == 2 {
			return bt.Dirt
		}
		if y == 15 && x >= 14 && x <= 16 && (z == 2 || z == 3) {
			return bt.Stone
		}
		if x%16 == 0 && z%16 == 0 && y%16 == 0 {
			i := x/16 + 16*(z/16+21*(y/16))
			if i < limit && i != 336 && i != 337 {
				return bt.Stone
			}
		}
		return air
	}, nil, first, soilActor("ent_000002", Cell{16, 16, 3}, compost))
}

// Two actors competing for the last export slot can both start. Only the
// lower ID's build may finish. Bare air in a new chunk becomes unbuildable,
// but the guard must still allow edits inside an exported chunk.
func TestW3SoilExportPressure(t *testing.T) {
	s := soilExportState(t, 5119, false)
	first := workCommand(s, "cmd_firstslot", buildAction("block.compost", 15, 16, 2))
	last := workCommand(s, "cmd_otherslot", buildAction("block.compost", 16, 16, 2))
	last.CreatureID = "ent_000002"
	for _, cmd := range []contracts.ActionCommand{last, first} {
		if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
			t.Fatal(o)
		}
	}
	var out StepOutput
	for len(s.actions) > 0 {
		out = stepActions(t, s)
	}
	got := outcomeOf(t, s, last.CommandID)
	if outcomeOf(t, s, first.CommandID).Status != contracts.ActionStatusCompleted || got.Status != contracts.ActionStatusFailed || got.ReasonCode == nil || *got.ReasonCode != contracts.ActionReasonCodePlacementBlocked {
		t.Fatalf("last slot contended: %+v", got)
	}
	if err := s.StampBlocks(1, blocksChangedIn(t, out, contracts.BlockChangeCauseBuild)); err != nil {
		t.Fatal(err)
	}
	chunks, err := s.BlockChunks(nil)
	if err != nil || len(chunks) != 5120 || s.at(Cell{16, 16, 2}) != air || len(items(s, first.CreatureID)) != 0 || !slices.Equal(items(s, last.CreatureID), []contracts.ItemStack{stack("block.compost", 1)}) ||
		len(inventoryDrafts(out)) != 1 || s.WaterBudget().CompostNutrients != 25 {
		t.Fatalf("rejected build mutated state: chunks %d, err %v, drafts %+v", len(chunks), err, out)
	}
	s = requireRestores(t, s, "solid export pressure")
	before := worldHash(t, s)
	last.CommandID = "cmd_retryfull"
	last.ObservedTick, last.ExpiresAtTick = s.Tick, s.Tick+10
	o := s.SubmitAction(last, &StepOutput{})
	if o.Status != contracts.ActionStatusRejected || o.ReasonCode == nil || *o.ReasonCode != contracts.ActionReasonCodePlacementBlocked || before != worldHash(t, s) {
		t.Fatalf("full export admission: %+v", o)
	}
	last.CommandID = "cmd_samechunk"
	last.Action = buildAction("block.compost", 14, 16, 2)
	if o := runAction(t, s, last); o.Status != contracts.ActionStatusCompleted || s.WaterBudget().CompostNutrients != 50 {
		t.Fatal("existing chunk refused", o)
	}
	if err := s.CheckFieldBalances(); err != nil {
		t.Fatal(err)
	}
}

func TestW3SoilExportSameTick(t *testing.T) {
	for _, count := range []int{5119, 5120} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			s := soilExportState(t, count, true)
			dig := workCommand(s, "cmd_diglastone", digAction(15, 16, 2))
			build := workCommand(s, "cmd_movesoil", buildAction("block.compost", 14, 16, 2))
			build.CreatureID = "ent_000002"
			for _, cmd := range []contracts.ActionCommand{build, dig} {
				if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
					t.Fatal(o)
				}
			}
			var out StepOutput
			for range 20 {
				out = stepActions(t, s)
			}
			if d, b := outcomeOf(t, s, dig.CommandID), outcomeOf(t, s, build.CommandID); d.Status != contracts.ActionStatusCompleted || b.Status != contracts.ActionStatusCompleted {
				t.Fatalf("same chunk, same tick: dig %s, build %s", d.Status, b.Status)
			}
			// Only now do the event revisions become available to the world.
			var seq testSeq
			seq.commit(t, s, out)
			if chunks, err := s.BlockChunks(nil); err != nil || len(chunks) != count {
				t.Fatalf("got %d exported chunks, want %d: %v", len(chunks), count, err)
			}
			restored := requireRestores(t, s, "same-tick dig and build")
			next := workCommand(s, "cmd_nextchunk", buildAction("block.dirt", 16, 16, 2))
			a, b := s.SubmitAction(next, &StepOutput{}), restored.SubmitAction(next, &StepOutput{})
			if !reflect.DeepEqual(a, b) || mustHash(t, s) != mustHash(t, restored) {
				t.Fatalf("new chunk after %d exports: live %s, restored %s", count, a.Status, b.Status)
			}
			if count == 5119 && a.Status != contracts.ActionStatusAccepted || count == 5120 && (a.Status != contracts.ActionStatusRejected || a.ReasonCode == nil || *a.ReasonCode != contracts.ActionReasonCodePlacementBlocked) {
				t.Fatalf("new chunk after %d exports: %+v", count, a)
			}
		})
	}
}

func TestW3SoilPlots(t *testing.T) {
	// Equal one-cell saturated plots under the same forcing, with the
	// same empty reserve. Measure retention and early recharge at 5 min.
	plot := func(name contracts.BlockMaterialSlug, fill int64) FieldSample {
		c := Cell{15, 2, 6}
		s := soilEditState(t, fill, map[Cell]contracts.BlockMaterialSlug{c: name}, false)
		requireSoilStep(t, s.exchangeSoil(weatherIntervalMillis))
		if err := s.CheckFieldBalances(); err != nil {
			t.Fatal(err)
		}
		got, ok := s.FieldAt(c)
		if !ok || got.GroundML != s.WaterBudget().DrainageML {
			t.Fatal(got)
		}
		return got
	}
	peat, loam, gravel := plot("peat", 1000), plot("loam", 1000), plot("gravel", 1000)
	if !(peat.WaterML > loam.WaterML && loam.WaterML > gravel.WaterML && gravel.GroundML > loam.GroundML && loam.GroundML > peat.GroundML && peat.GroundML > 0) {
		t.Fatalf("peat %+v, loam %+v, gravel %+v", peat, loam, gravel)
	}
	// Start both plots with 10 L. Only the gravel has already begun
	// recharging its reserve. The loam retains more for roots.
	matched := plot("loam", 400)
	if matched.GroundML != 0 || matched.WaterML <= gravel.WaterML {
		t.Fatalf("equal water: loam %+v, gravel %+v", matched, gravel)
	}
}
