package world

import (
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func budgetLitter(t *testing.T) (*State, int64) {
	t.Helper()
	s := rootWorld(t, 500, 7, rootID)
	requireSoilStep(t, s.allocateRoots(3*s.Clock.DayLengthMillis/48))
	p := &s.plants.Records[0]
	if s.fields.UptakeNutrients != 3 {
		t.Fatal(p.RootSample)
	}
	sp := s.bundle.species[p.Species]
	crop := plantStock{6, 3}
	requireSoilStep(t, s.transferPlant(stemPool, cropPool, crop))
	p.Biomass -= 6
	p.NutrientReserve -= 3
	p.Products = []c.ItemStack{{ItemType: "seed.carrot", Quantity: 3}}
	requireSoilStep(t, s.checkPlantBalance())
	requireSoilStep(t, s.transferPlant(cropPool, seedPool, crop))
	p.Products = nil
	s.plants.Lots = []seedCohort{{SeedLot: c.SeedLot{Species: p.Species, Support: p.Support, Count: 3}}}
	requireSoilStep(t, s.checkPlantBalance())
	requireSoilStep(t, s.transferPlant(seedPool, offMapSeed, plantStock{2, 1}))
	s.plants.Lots[0].Count--
	requireSoilStep(t, s.transferPlant(seedPool, litterPool, plantStock{4, 2}))
	s.plants.Lots = nil
	s.plants.Litter = []plantLitter{{Species: p.Species, Support: p.Support, Mass: 4, Nutrients: 2}}
	requireSoilStep(t, s.checkPlantBalance())
	return s, sp.DecayMs
}

func TestW4PlantBudget(t *testing.T) {
	s, d := budgetLitter(t)
	before := mustHash(t, s)
	next := s.Clone()
	requireSoilStep(t, next.decayLitter(d/2))
	if mustHash(t, s) != before || next.fields.ReturnedNutrients != 1 || next.plants.DecomposedMass != 2 {
		t.Fatal("wrong halfway totals")
	}
	restored := requireRestores(t, next, "half decay")
	for _, w := range []*State{next, restored} {
		requireSoilStep(t, w.decayLitter(d-d/2-1))
		if l := w.plants.Litter[0]; l.Mass != 1 || l.Nutrients != 1 {
			t.Fatal(l)
		}
		requireSoilStep(t, w.decayLitter(1))
		requireSoilStep(t, w.decayLitter(1))
		balance, err := w.plantBudget()
		if err != nil {
			t.Fatal(err)
		}
		soil, exports, residual := balance.soil, balance.exports.nutrients, balance.nutrientResidual
		if soil != 6 || exports != 1 || residual != 0 {
			t.Fatal(balance)
		}
		if balance.massResidual != 0 || len(w.plants.Litter) != 0 || w.plants.DecomposedMass != 4 || w.LabTickReading().NutrientResidual != 0 {
			t.Fatal(balance)
		}
		requireSoilStep(t, w.CheckFieldBalances())
		requireSoilStep(t, w.checkPlantBalance())
	}
	if mustHash(t, next) != mustHash(t, restored) {
		t.Fatal("divergent decay")
	}
}

func TestW4PlantBudgetReject(t *testing.T) {
	s, d := budgetLitter(t)
	for _, f := range []func() error{
		func() error { return s.transferPlant(seedPool, offMapSeed, plantStock{2, 1}) },
		func() error { return s.transferPlant(production, stemPool, plantStock{fieldLimit, 0}) },
		func() error { return s.transferPlant(stemPool, respiration, plantStock{-1, 0}) },
		func() error { return s.decayLitter(-1) },
	} {
		before, pools := mustHash(t, s), s.plants.pools
		if f() == nil || before != mustHash(t, s) || pools != s.plants.pools {
			t.Fatal("failed transfer changed state")
		}
	}
	bad := s.Clone()
	bad.plants.detach()
	bad.plants.Litter[0].Mass++
	if bad.checkPlantBalance() == nil {
		t.Fatal("omitted transfer undetected")
	}
	s.fields.CompostNutrients = fieldLimit - 7 + 3
	if s.fields.fitsCompost(1) {
		t.Fatal("no room for compost")
	}
	before := mustHash(t, s)
	if err := s.decayLitter(d); err == nil || before != mustHash(t, s) {
		t.Fatal("overflow accepted", err)
	}
}

func TestW4PlantBudgetReturn(t *testing.T) {
	b := WaterBudget{AvailableNutrients: 6, fieldLedger: fieldLedger{OpeningNutrients: 7, UptakeNutrients: 3, ReturnedNutrients: 2}}
	b.closeIdentities()
	if b.NutrientResidual != 0 {
		t.Fatal(b.NutrientResidual)
	}
	b.CompostNutrients = fieldLimit - 6
	if b.fitsCompost(1) {
		t.Fatal("ignored return in stock room")
	}
}

func TestW4PlantBudgetCovered(t *testing.T) {
	s, d := budgetLitter(t)
	if !s.Remove(rootID) {
		t.Fatal("remove owner")
	}
	cover := Cell{1, 2, 1}
	stampTerrain(t, s, cellWrite{C: cover, M: bt.Plank})
	requireSoilStep(t, s.decayLitter(1))
	s = requireRestores(t, s, "covered carry")
	requireSoilStep(t, s.decayLitter(d))
	if l := s.plants.Litter[0]; l.Held != 2 || l.Mass != 0 || s.fields.ReturnedNutrients != 0 {
		t.Fatal(l)
	}
	s = requireRestores(t, s, "held under cover")
	stampTerrain(t, s, cellWrite{C: cover, M: air})
	requireSoilStep(t, s.decayLitter(1))
	if len(s.plants.Litter) != 0 || s.fields.ReturnedNutrients != 2 {
		t.Fatal("return not released")
	}
	requireSoilStep(t, s.checkPlantBalance())
	requireRestores(t, s, "uncovered return")
}

func TestW4PlantBudgetFlows(t *testing.T) {
	s, _ := budgetLitter(t)
	p := &s.plants.Records[0]
	requireSoilStep(t, s.transferPlant(production, stemPool, plantStock{3, 0}))
	p.Biomass += 3
	requireSoilStep(t, s.transferPlant(stemPool, respiration, plantStock{1, 0}))
	p.Biomass--
	requireSoilStep(t, s.transferPlant(stemPool, harvest, plantStock{2, 1}))
	p.Biomass -= 2
	p.NutrientReserve--
	requireSoilStep(t, s.transferPlant(litterPool, excavation, plantStock{4, 2}))
	s.plants.Litter = nil
	requireSoilStep(t, s.checkPlantBalance())
	restored := requireRestores(t, s, "harvest and excavation")
	f := restored.plants.plantFlows
	if f.ProducedMass != 3 || f.RespiredMass != 1 || f.HarvestedNutrients != 1 || f.ExcavatedMass != 4 || f.ExportedSeedMass != 2 || f.OnSiteSeedMass != 4 || f.OnSiteSeedNutrients != 2 {
		t.Fatal(f)
	}
	before := mustHash(t, s)
	bad := probe("missing", SystemSpec{})
	bad.emit = func(w *State, _ *StepOutput) { w.plants.ProducedMass++ }
	k, err := NewKernel(s, []System{bad})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = k.Step(s.Clone()); err == nil || mustHash(t, s) != before {
		t.Fatal("unbalanced edit accepted", err)
	}
}

func TestW4PlantBudgetLarge(t *testing.T) {
	l := plantLitter{Mass: fieldLimit, Nutrients: fieldLimit}
	const d = 129600000
	m, err := l.advance(d, d/2)
	if err != nil || m != fieldLimit/2 || l.Held != m || l.MassRemainder != d/2 {
		t.Fatal(l, m, err)
	}
	m, err = l.advance(d, d-1)
	if err != nil || m != fieldLimit/2+1 || l.Mass != 0 || l.Held != fieldLimit || l.NutrientRemainder != 0 {
		t.Fatal(l, m, err)
	}
}

func TestW4PlantBudgetCorruption(t *testing.T) {
	s, d := budgetLitter(t)
	requireSoilStep(t, s.decayLitter(d/2+1))
	for _, corrupt := range []func(*State){
		func(w *State) { w.plants.ExportedSeedMass-- },
		func(w *State) { w.plants.DecomposedMass++ },
		func(w *State) { w.fields.ReturnedNutrients-- },
		func(w *State) { w.plants.Litter[0].MassRemainder++ },
		func(w *State) { w.plants.Litter[0].Held = 2 },
	} {
		w := s.Clone()
		w.plants.detach()
		corrupt(w)
		raw, err := w.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = RestoreCheckpoint(raw, w.bundle); err == nil {
			t.Error("accepted corrupt budget")
		}
	}
}

func TestW4PlantBudgetPrematureReturn(t *testing.T) {
	s, d := budgetLitter(t)
	for _, age := range []int64{0, d / 2} {
		w := s.Clone()
		w.plants.detach()
		requireSoilStep(t, w.decayLitter(age))
		l := &w.plants.Litter[0]
		if l.NutrientRemainder != 0 || l.Held != 0 {
			t.Fatal(l)
		}
		l.Held = l.Nutrients
		raw, err := w.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = RestoreCheckpoint(raw, w.bundle); err == nil {
			t.Errorf("accepted %d held nutrients at age %d", l.Held, age)
		}
		before := mustHash(t, w)
		if w.decayLitter(1) == nil || before != mustHash(t, w) {
			t.Errorf("premature return at age %d", age)
		}
	}
}
