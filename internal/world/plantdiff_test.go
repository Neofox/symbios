package world

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

func TestW4PlantDiffActions(t *testing.T) {
	for _, id := range []c.SceneryID{"scn_000001", "scn_1000000"} {
		t.Run(string(id), func(t *testing.T) {
			s := harvestWorld(t)
			if id != "scn_000001" {
				s.setScenery(0, sceneryState{Cleared: true})
				s.plants.Records[0].ID = c.PlantKey(id)
				s.invalidateProjection()
			}
			var q testSeq
			before := s.BlockSummary()
			o, out := finishWork(t, s, workCommand(s, "cmd_tapfirst", pickProduct(id, "material.sap")))
			requireOutcome(t, o, "completed", "")
			q.commit(t, s, out)
			if s.BlockSummary() != before {
				t.Fatal("unchanged full band advanced summary")
			}
			_, out = finishWork(t, s, workCommand(s, "cmd_tapagain", pickProduct(id, "material.sap")))
			e := blocksChangedIn(t, out, "gather")
			if e.Plants == nil || !reflect.DeepEqual(e.Plants.Upserts, s.publicPlants()) || len(e.Scenery) != 0 {
				t.Fatalf("gather %+v", e)
			}
			q.commit(t, s, out)
			if s.BlockSummary().Fingerprint == before.Fingerprint {
				t.Fatal("stale gather")
			}
			out = StepOutput{}
			requireSoilStep(t, s.vegetationStep(&out))
			if len(out.Events) != 0 {
				t.Fatal("repeated action or private progress", out)
			}
			_, out = finishWork(t, s, workCommand(s, "cmd_cutafter", clearAction(id)))
			e = blocksChangedIn(t, out, "clear")
			if e.Plants == nil || !reflect.DeepEqual(e.Plants.Removed, []c.PlantKey{c.PlantKey(id)}) || (len(e.Scenery) == 1) != (id == "scn_000001") {
				t.Fatalf("clear %+v", e)
			}
			q.commit(t, s, out)
			w, err := s.BlockWorld(nil)
			if err != nil || len(w.Plants) != 0 || blocks.VerifyFingerprints(w) != nil {
				t.Fatal("stale clear", err)
			}
		})
	}
}

func TestW4PlantDiffRoot(t *testing.T) {
	s := harvestWorld(t)
	s.Tick = c.Tick((SoilSystem{}).Cadence(s))
	p := &s.plants.Records[0]
	p.ConditionPermille = 600
	// Drain the free reserve as well as the bed. Prepaid products
	// cannot sustain growth or prevent a condition band crossing.
	requireSoilStep(t, s.depositLitter(stemPool, p.Support, p.Species, plantStock{nutrients: p.NutrientReserve}))
	p.NutrientReserve = 0
	z, _ := s.fieldColumn(int(p.Support.X), int(p.Support.Z))
	z.zoneAt(cellOf(p.Support)).Nutrients = 0
	var out StepOutput
	SoilSystem{}.Step(s, &out)
	requireSoilStep(t, out.Err)
	if s.plants.Records[0].ConditionPermille >= 600 {
		t.Fatal("fixture did not cross condition band")
	}
	VegetationSystem{}.Step(s, &out)
	requireSoilStep(t, out.Err)
	if e := blocksChangedIn(t, out, "vegetation"); e.Plants == nil || !reflect.DeepEqual(e.Plants.Upserts, s.publicPlants()) {
		t.Fatal(e)
	}
}

func TestW4PlantDiff(t *testing.T) {
	s := harvestWorld(t)
	// Exercise the numeric suffix boundary and both kinds of disappearance.
	for i := range 64 {
		p := s.plants.Records[0]
		p.ID = c.PlantKey(fmt.Sprintf("scn_%06d", 999938+i))
		s.plants.Records = append(s.plants.Records, p)
	}
	s.invalidateProjection()
	w, err := s.BlockWorld(nil)
	requireSoilStep(t, err)
	out := StepOutput{openingPlants: w.Plants}
	flow := s.blocksChanged("flow", nil, nil)
	emitFlow(&out, flow)
	s.setScenery(0, sceneryState{Cleared: true})
	s.removePlant("scn_000001")
	s.removePlant("scn_1000001")
	for i := range s.plants.Records {
		s.plants.Records[i].ConditionPermille = 200
	}
	requireSoilStep(t, s.emitPlantChanges(&out))
	requireSoilStep(t, s.StampBlocks(5, &flow))
	parts := out.Events[1:]
	if len(parts) != 2 {
		t.Fatalf("got %d parts", len(parts))
	}
	first, last := parts[0].Payload.BlocksChangedEvent, parts[1].Payload.BlocksChangedEvent
	firstCount, lastCount := len(first.Plants.Upserts)+len(first.Plants.Removed), len(last.Plants.Upserts)+len(last.Plants.Removed)
	if len(parts) != 2 || firstCount != 64 || lastCount != 1 {
		t.Fatal(parts)
	}
	if len(first.Scenery) != 1 || !first.Scenery[0].Cleared || len(last.Scenery) != 0 || first.Plants.Part != 0 || last.Plants.Part != 1 || last.Plants.Parts != 2 || len(first.Plants.Upserts) != 63 {
		t.Fatal(first, last)
	}
	if s.StampBlocks(6, last) == nil {
		t.Fatal("missing prefix")
	}
	bad := *first
	edit := *first.Plants
	edit.Upserts = slices.Clone(edit.Upserts)
	slices.Reverse(edit.Upserts)
	bad.Plants = &edit
	if s.StampBlocks(6, &bad) == nil {
		t.Fatal("unsorted")
	}
	requireSoilStep(t, s.StampBlocks(6, first))
	if _, err := s.MarshalCheckpoint(); err == nil {
		t.Fatal("checkpoint saved a partial batch")
	}
	bad = *last
	edit = *last.Plants
	edit.Removed = []c.PlantKey{"scn_1000000"}
	bad.Plants = &edit
	if s.StampBlocks(7, &flow) == nil || s.StampSnow(7) == nil || s.StampBlocks(8, last) == nil || s.StampBlocks(7, &bad) == nil || s.BlocksRevision() != 5 {
		t.Fatal("published broken sequence")
	}
	requireSoilStep(t, s.StampBlocks(7, last))
	if rev, chunk := revisions(t, s, 0); rev != 7 || chunk != 0 {
		t.Fatal(rev, chunk)
	}
	reconstructPlants(t, s, w, parts)
}

func reconstructPlants(t *testing.T, s *State, w c.BlockWorld, parts []EventDraft) {
	t.Helper()
	for _, d := range parts {
		b := d.Payload.BlocksChangedEvent
		for _, id := range b.Plants.Removed {
			w.Plants = slices.DeleteFunc(w.Plants, func(p c.PublicPlant) bool { return p.OwnerID == id })
		}
		for _, p := range b.Plants.Upserts {
			i, found := slices.BinarySearchFunc(w.Plants, p.OwnerID, func(old c.PublicPlant, key c.PlantKey) int { return blocks.ComparePlantKeys(old.OwnerID, key) })
			if found {
				w.Plants[i] = p
			} else {
				w.Plants = slices.Insert(w.Plants, i, p)
			}
		}
		for _, sc := range b.Scenery {
			w.Props[0].Cleared = &sc.Cleared
		}
	}
	w.Fingerprint = s.BlocksFingerprint()
	requireSoilStep(t, blocks.VerifyFingerprints(w))
	for _, indices := range [][]int{nil, {0}} {
		fresh, err := s.BlockWorld(indices)
		requireSoilStep(t, err)
		if fresh.Fingerprint != w.Fingerprint || !reflect.DeepEqual(fresh.Plants, w.Plants) || !reflect.DeepEqual(fresh.Props, w.Props) {
			t.Fatal("download mismatch")
		}
	}
}

// The same owner can change again when actions run later in this tick.
func TestW4PlantDiffClearAfterGrowth(t *testing.T) {
	s := harvestWorld(t)
	id := c.SceneryID("scn_000001")
	cmd := workCommand(s, "cmd_cutgrove", clearAction(id))
	out := StepOutput{openingPlants: s.publicPlants()}
	s.plants.Records[0].ConditionPermille = 200
	s.invalidateProjection()
	requireSoilStep(t, s.emitPlantChanges(&out))
	if why := completeScenery(s, s.entities[cmd.CreatureID], cmd, &out); why != "" {
		t.Fatal(why)
	}
	growth, cut := blocksChangedIn(t, out, "vegetation"), blocksChangedIn(t, out, "clear")
	if out.Events[0].Payload.BlocksChangedEvent != growth || out.Events[1].Payload.BlocksChangedEvent != cut || growth.Plants.Upserts[0].Condition != "wilted" || cut.Plants.Removed[0] != c.PlantKey(id) {
		t.Fatal(out)
	}
	var q testSeq
	q.commit(t, s, out)
	if s.BlocksRevision() != 2 || s.PlantBatchPending() {
		t.Fatal(s.BlockSummary())
	}
	if s.StampBlocks(4, growth) == nil {
		t.Fatal("second vegetation batch in a tick")
	}
}

func TestW4PlantDiffNamed(t *testing.T) {
	s := rootWorld(t, 500, 100, rootID)
	p := &s.plants.Records[0]
	p.AgeMS = s.bundle.species[p.Species].MaxAgeMs - 1
	var q testSeq
	for _, retiring := range []bool{false, true} {
		s.Tick += c.Tick((VegetationSystem{}).Cadence(s))
		if retiring {
			s.plants.Records[0].ProgressPermille = 999
		}
		var out StepOutput
		requireSoilStep(t, s.vegetationStep(&out))
		e := blocksChangedIn(t, out, "vegetation")
		q.commit(t, s, out)
		w, err := s.BlockWorld(nil)
		requireSoilStep(t, err)
		requireSoilStep(t, blocks.VerifyFingerprints(w))
		if retiring {
			if !slices.Equal(e.Plants.Removed, []c.PlantKey{c.PlantKey(rootID)}) || s.Entity(rootID) != nil || len(w.Plants) != 0 {
				t.Fatal("named owner still present")
			}
		} else {
			owner := s.Entity(rootID)
			if !reflect.DeepEqual(e.Plants.Upserts, w.Plants) || owner.Growth.Stage != w.Plants[0].Stage || owner.AssetID != w.Plants[0].AssetID {
				t.Fatal("named projection diverged")
			}
		}
	}
}

func TestW4PlantDiffRecruit(t *testing.T) {
	s := seedWorld(t, c.SeedLot{Support: blockPos(8, 1, 8), Count: 1})
	w, err := s.BlockWorld(nil)
	requireSoilStep(t, err)
	l := &s.plants.Lots[0]
	l.SuitableMS = s.bundle.species[l.Species].stages["seed"].DurationMs - 300000
	l.AgeMs = l.SuitableMS
	s.Tick += c.Tick((SoilSystem{}).Cadence(s))
	s.sampleSeedBeds()
	var out StepOutput
	requireSoilStep(t, s.vegetationStep(&out))
	var q testSeq
	q.commit(t, s, out)
	if len(out.Events) != 1 || len(w.Plants) != 0 || len(s.publicPlants()) != 1 || s.BlocksFingerprint() == w.Fingerprint {
		t.Fatal("missing birth or stale digest")
	}
	reconstructPlants(t, s, w, out.Events)
}

func TestW6EatAfterVegetation(t *testing.T) {
	s := islandState(t)
	const berry = "ent_000010"
	placeCreature(t, s, "ent_000001", Cell{280, 23, 285})
	if _, err := s.gatherPlant(berry, "food.berry", 6); err != nil {
		t.Fatal(err)
	}
	p := c.ActionParams{EatParams: &c.EatParams{TargetEntityID: new(c.EntityID(berry))}}
	cmd := workCommand(s, "cmd_eatbatch", p)
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	step := scheduledSteps(t, s, ActionSystem{})
	for range 19 {
		step()
	}
	// Simulate a vegetation batch just before the last berry is eaten.
	out := StepOutput{openingPlants: s.publicPlants()}
	plant, _ := s.plant(berry)
	plant.ConditionPermille = 200
	s.invalidateProjection()
	requireSoilStep(t, s.emitPlantChanges(&out))
	out.Events = append(out.Events, step().Events...)
	growth, eat := blocksChangedIn(t, out, "vegetation"), blocksChangedIn(t, out, "eat")
	if out.Events[0].Payload.BlocksChangedEvent != growth || out.Events[1].Payload.BlocksChangedEvent != eat || len(eat.Plants.Upserts) != 1 || eat.Plants.Upserts[0].Condition != "wilted" {
		t.Fatal(eventsJSON(t, out.Events))
	}
	requireSoilStep(t, s.StampBlocks(1, growth))
	for _, edit := range []func(*c.BlocksChangedEvent){
		func(e *c.BlocksChangedEvent) { e.Plants = nil },
		func(e *c.BlocksChangedEvent) { e.Plants.Parts = 2 },
		func(e *c.BlocksChangedEvent) { e.Plants.Upserts = nil; e.Plants.Removed = []c.PlantKey{berry} },
		func(e *c.BlocksChangedEvent) { e.Plants.Upserts[0].OwnerID = "scn_000001" },
		func(e *c.BlocksChangedEvent) { e.Plants.Upserts = append(e.Plants.Upserts, s.publicPlants()[1]) },
		func(e *c.BlocksChangedEvent) { e.Water.Removed = []c.WaterBodyID{"wb_pond"} },
	} {
		bad := *eat
		bad.Plants = new(*eat.Plants)
		bad.Plants.Upserts = slices.Clone(bad.Plants.Upserts)
		edit(&bad)
		if s.StampBlocks(2, &bad) == nil || s.BlocksRevision() != 1 || s.PlantBatchPending() {
			t.Fatal("invalid eat crossed batch boundary", bad.Plants)
		}
	}
	requireSoilStep(t, s.StampBlocks(2, eat))
	if s.BlocksRevision() != 2 || s.Entity(berry).Resource.Quantity != 0 || s.StampBlocks(3, growth) == nil {
		t.Fatal("unexpected publication order")
	}
}
