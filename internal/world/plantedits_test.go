package world

import (
	"reflect"
	"testing"

	c "symbios/generated/go/contracts"
)

// A viable pair and one seed about to expire on the same face. The
// neighbouring face across the patch seam has its own stem and bank.
func plantBedWorld(t *testing.T, held ...c.ItemStack) *State {
	t.Helper()
	s := soilEditState(t, 500, map[Cell]c.BlockMaterialSlug{{15, 2, 6}: "dirt", {16, 2, 6}: "dirt"}, true, held...)
	sp := s.bundle.species["flora.carrot"]
	s.bundle.manifest.Vegetation.SeedLots = []c.SeedLot{
		{Species: sp.Slug, Support: blockPos(15, 2, 6), Count: 1, AgeMs: sp.ViabilityMs - 300000},
		{Species: sp.Slug, Support: blockPos(15, 2, 6), Count: 2, AgeMs: sp.stages["seed"].DurationMs},
		{Species: sp.Slug, Support: blockPos(16, 2, 6), Count: 4},
	}
	requireSoilStep(t, s.initPlants())
	return s
}

func TestW4PlantBed(t *testing.T) {
	s := plantBedWorld(t, stack("block.dirt", 1))
	sp := s.bundle.species["flora.carrot"]
	s.plants.Lots[1].SuitableMS = sp.stages["seed"].DurationMs
	soilAction(t, s, buildAction("block.dirt", 15, 3, 6))
	seedInterval(t, s)
	if len(s.plants.Records) != 1 || len(s.plants.Lots) != 2 || s.plants.Lots[0].Support != blockPos(15, 2, 6) || s.plants.Lots[0].AgeMs != sp.stages["seed"].DurationMs+300000 || len(s.plants.Litter) != 1 {
		t.Fatal("covered bank moved, germinated or failed to age", s.plants.Lots, s.plants.Litter)
	}
	requireSoilStep(t, s.decayLitter(sp.DecayMs))
	if l := s.plants.Litter[0]; l.Held != 1 || l.Mass != 0 || s.fields.ReturnedNutrients != 0 {
		t.Fatal(l)
	}
	before := mustHash(t, s)
	t.Run("excavate under deck", func(t *testing.T) {
		staged, restored := s.Clone(), requireRestores(t, s, "held beneath deck")
		var events StepOutput
		var after string
		for _, w := range []*State{staged, restored} {
			// Open a sight line to the side while the deck still covers the seeds.
			stampTerrain(t, w, cellWrite{C: Cell{15, 2, 7}, M: air})
			prior := w.plants.ExcavatedNutrients
			out := soilAction(t, w, digAction(15, 2, 6), stack("block.dirt", 1))
			report, err := w.plantBudget()
			excavatedDelta := w.plants.ExcavatedNutrients - prior
			var upperBedSeeds int64
			for _, l := range w.plants.Lots {
				if l.Support == blockPos(15, 3, 6) {
					upperBedSeeds += l.Count
				}
			}
			if excavatedDelta != 3 || upperBedSeeds != 0 {
				t.Fatal(report)
			}
			if err != nil || report.exports != (plantStock{4, 3}) || w.fields.ExcavatedNutrients != 0 || len(w.plants.Lots) != 1 || w.plants.Lots[0].Support != blockPos(16, 2, 6) || w.plants.Lots[0].Count != 4 || len(w.plants.Litter) != 0 {
				t.Fatal(report, err, w.plants.Lots)
			}
			tr := w.seedTransitions()
			if len(tr) != 1 || tr[0].cause != "excavation" || tr[0].source != s.plants.Lots[0].selection() || tr[0].count != 2 {
				t.Fatal(tr)
			}
			requireSoilStep(t, w.checkPlantBalance())
			requireRestores(t, w, "excavated under deck")
			if w == staged {
				events = out
				after = mustHash(t, w)
			} else if !reflect.DeepEqual(out, events) || after != mustHash(t, w) {
				t.Fatal("excavation diverged")
			}
			stepActions(t, w)
			if len(w.seedTransitions()) != 0 {
				t.Fatal("repeated excavation receipt")
			}
		}
	})
	t.Run("uncover", func(t *testing.T) {
		w := requireRestores(t, s, "before uncover")
		soilAction(t, w, digAction(15, 3, 6), stack("block.dirt", 1))
		for range 2 {
			requireSoilStep(t, w.decayLitter(1))
			sample, ok := w.FieldAt(Cell{15, 2, 6})
			if !ok || sample.Nutrients != 1 || w.fields.ReturnedNutrients != 1 || w.plants.ExcavatedNutrients != 0 || len(w.plants.Litter) != 0 || len(w.plants.Lots) != 2 {
				t.Fatal(sample, w.plants.Lots)
			}
			requireSoilStep(t, w.checkPlantBalance())
			w = requireRestores(t, w, "released held nutrients")
		}
	})
	if mustHash(t, s) != before {
		t.Fatal("staged edit mutated source")
	}
}

func TestW4PlantBedRejection(t *testing.T) {
	s := plantBedWorld(t, stack("block.loam", 1))
	for i, w := range []*State{s, requireRestores(t, s, "before refusal")} {
		for x, reason := range []c.ActionReasonCode{c.ActionReasonCodeInventoryFull, c.ActionReasonCodeWouldUnsupport} {
			before := worldHash(t, w)
			cmd := workCommand(w, []string{"cmd_fullslot", "cmd_livestem"}[x], digAction(int64(15+x), 2, 6))
			o := w.SubmitAction(cmd, &StepOutput{})
			if o.Status != c.ActionStatusRejected || o.ReasonCode == nil || *o.ReasonCode != reason || before != worldHash(t, w) || len(w.seedTransitions()) != 0 {
				t.Fatal(i, o)
			}
			requireSoilStep(t, w.checkPlantBalance())
		}
	}
}

func TestW4PlantBedSameTick(t *testing.T) {
	s := plantBedWorld(t)
	step := scheduledSteps(t, s, SoilSystem{}, VegetationSystem{}, ActionSystem{})
	bed := Cell{15, 2, 6}
	s.Tick = c.Tick((SoilSystem{}).Cadence(s)) - s.ticksFor(int64(*s.material(bed).DigMillis))
	cmd := workCommand(s, "cmd_sameinterval", digAction(15, 2, 6))
	if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != c.ActionStatusAccepted {
		t.Fatal(o)
	}
	for s.Tick < c.Tick((SoilSystem{}).Cadence(s)) {
		step()
	}
	tr := s.seedTransitions()
	if len(tr) != 2 || tr[0].cause != "expiry" || tr[0].source.Ordinal != 0 || tr[1].cause != "excavation" || tr[1].source.Ordinal != 1 || tr[1].count != 2 || s.plants.ExcavatedMass != 6 || s.plants.ExcavatedNutrients != 3 {
		t.Fatal(tr, s.plants.plantFlows)
	}
	requireSoilStep(t, s.checkPlantBalance())
	step()
	if len(s.seedTransitions()) != 0 {
		t.Fatal("stale vegetation or action receipt")
	}
}

func TestW4PlantBedOverflow(t *testing.T) {
	s := plantBedWorld(t)
	seedInterval(t, s)
	// The viable pair fits the export journal but the fresh litter does not.
	s.plants.ExportedNutrients = fieldLimit - 2
	before, pools := mustHash(t, s), s.plants.pools
	cmd := workCommand(s, "cmd_overflow", digAction(15, 2, 6))
	var out StepOutput
	a := activeAction{Kind: c.ActionKindDig, DigMaterial: new(s.volume.At(15, 2, 6))}
	a.completeDig(s, s.Entity(cmd.CreatureID), cmd, &out)
	if out.Err == nil || len(out.Events) != 0 || before != mustHash(t, s) || pools != s.plants.pools || len(s.seedTransitions()) != 1 {
		t.Fatal("partial excavation", out)
	}
}
