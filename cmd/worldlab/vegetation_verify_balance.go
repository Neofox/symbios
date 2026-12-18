package main

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"

	c "symbios/generated/go/contracts"
)

// Quantities in the two ledgers are at most 2^53-1. Every identity sums
// a fixed small number of terms, below the signed 64-bit limit.
type amount struct{ m, n int64 }

func (x amount) add(y amount) amount { return amount{x.m + y.m, x.n + y.n} }
func (x amount) sub(y amount) amount { return amount{x.m - y.m, x.n - y.n} }

func (a *inspection) balances(s c.LabVegetationSample) error {
	b, n := s.Budget, s.Nutrients
	p, soil := a.previous.Budget, a.previous.Nutrients
	q := a.budgets
	if !q.at(s.Tick) {
		return fmt.Errorf("missing budget")
	}
	var w c.LabWaterBudget
	v := reflect.ValueOf(&w).Elem()
	for i := range v.NumField() {
		f := v.Field(i)
		raw := q.fields[7+i]
		if f.Kind() == reflect.Bool {
			if raw != "false" {
				return fmt.Errorf("capacity delay")
			}
			continue
		}
		x, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || x < -(1<<53-1) || x > 1<<53-1 || strconv.FormatInt(x, 10) != raw {
			return fmt.Errorf("bad water quantity")
		}
		f.SetInt(x)
	}
	if _, err := c.Encode(w); err != nil {
		return err
	}
	if !slices.Equal(q.fields[7+v.NumField():], append(flatRecord(n, false, ""), flatRecord(b, false, "")...)) {
		return fmt.Errorf("budget/sample mismatch")
	}
	if s.Tick == 0 {
		a.openingFinite = w.FiniteMl
		a.openingFraction = q.number(1)
		if b.AddedMass != 0 || b.AddedNutrients != 0 || b.OpeningMass != b.LiveMass+b.LitterMass+b.SeedMass || b.OpeningLiveNutrients != b.LiveNutrients || b.OpeningSeedNutrients != b.SeedNutrients || b.OpeningLitterNutrients != b.LitterNutrients || n.Opening != n.Available {
			return fmt.Errorf("opening stock")
		}
		p, soil = b, n
		a.water = w
	}
	if w.OpeningCarriedMl != a.water.OpeningCarriedMl || w.OpeningMl != a.water.OpeningMl || n.Opening != soil.Opening || b.OpeningMass != p.OpeningMass || b.OpeningLiveNutrients != p.OpeningLiveNutrients || b.OpeningSeedNutrients != p.OpeningSeedNutrients || b.OpeningLitterNutrients != p.OpeningLitterNutrients {
		return fmt.Errorf("opening stock drift")
	}
	// Raw water is drawn in whole litres. A direct drink counts as both
	// a draw and consumption. A transfer to a bed stays in combined stock.
	if w.OpeningCarriedMl > w.OpeningMl || w.OpeningCarriedMl%1000 != 0 || w.CarriedMl%1000 != 0 ||
		w.DrawnMl%1000 != 0 || w.ConsumedMl%1000 != 0 || w.IrrigatedMl%1000 != 0 ||
		w.DrawnMl < a.water.DrawnMl || w.ConsumedMl < a.water.ConsumedMl || w.IrrigatedMl < a.water.IrrigatedMl ||
		s.Tick == 0 && (w.DrawnMl != 0 || w.ConsumedMl != 0 || w.IrrigatedMl != 0) ||
		w.CarriedMl != w.OpeningCarriedMl+w.DrawnMl-w.ConsumedMl-w.IrrigatedMl {
		return fmt.Errorf("carried water stock")
	}
	stored := w.CarriedMl + w.FiniteMl + w.FilmMl + w.SnowMl + w.GroundwaterMl + w.SoilMl + w.TransitMl + w.CreditedFractionsMl
	net := w.OtherInputsMl + w.SpringOutMl + w.SeaOutMl - w.LiquidToSeaMl
	finiteNet := net + q.number(4) + q.number(5) + w.FieldInMl - w.FieldOutMl - w.DrawnMl
	if q.number(1) != a.openingFraction || q.number(1) != q.number(2) || q.number(1) >= 1000 || stored != q.number(3) || w.FiniteMl != a.openingFinite+finiteNet ||
		stored+w.ConsumedMl+w.GroundwaterToSeaMl+w.OpenEvaporationMl+w.SoilEvaporationMl+w.FilmEvaporationMl+w.UptakeMl+w.TranspirationMl != w.OpeningMl+w.AdmittedRainMl+w.AdmittedSnowMl+net ||
		w.ResidualMl != 0 || b.WaterResidualMl != 0 || b.WaterResidualUl != 0 {
		return fmt.Errorf("water stock")
	}
	if n.Available+n.ExcavationLoss+n.Uptake != n.Opening+n.Compost+n.Returned || n.Residual != 0 || n.Returned != b.ReturnedNutrients ||
		n.Available+b.LiveNutrients+b.LitterNutrients+b.SeedNutrients+b.HarvestedNutrients+b.ExcavatedNutrients+b.ExportedSeedNutrients+n.ExcavationLoss != n.Opening+n.Compost+b.OpeningLiveNutrients+b.OpeningSeedNutrients+b.OpeningLitterNutrients+b.AddedNutrients || b.NutrientResidual != 0 {
		return fmt.Errorf("nutrient stock")
	}
	if b.LiveMass+b.SeedMass+b.LitterMass+b.ExportedSeedMass+b.ExcavatedMass+b.HarvestedMass+b.RespiredMass+b.DecomposedMass != b.OpeningMass+b.ProducedMass+b.AddedMass || b.MassResidual != 0 {
		return fmt.Errorf("mass stock")
	}
	if b.CapacityDenials != 0 {
		return fmt.Errorf("technical saturation")
	}
	visits := q.number(6)
	if a.report.Experiment.CaseID == "scale" {
		if s.Tick > 0 && s.Tick%a.run.cadence == 0 {
			if visits != 2*a.proof.openingOwners {
				return fmt.Errorf("unmatched active work")
			}
			a.proof.visits += visits
		} else if visits != 0 {
			return fmt.Errorf("quiet tick work")
		}
	}
	q.advance()
	if q.err != nil {
		return q.err
	}

	// Gross account pairs are unique per interval. Check the uncommon
	// paths (a seed lost in the same interval, a debit to a reserved crop)
	// separately so offsetting errors cannot pass a net-only comparison.
	events := map[string]amount{}
	var seedCount int64
	for q := a.transfers; q.at(s.Tick); q.advance() {
		key := q.fields[1] + "/" + q.fields[2]
		if _, dup := events[key]; dup {
			return fmt.Errorf("repeated transfer %s", key)
		}
		x := amount{q.number(4), q.number(5)}
		water, count := q.number(6), q.number(7)
		reason := "transfer"
		switch key {
		case "inventory/seed", "stem/crop", "crop/litter", "stem/litter", "crop/harvest", "crop/seed", "seed/stem", "seed/litter", "seed/off_map", "seed/excavation", "production/stem", "stem/respiration":
		case "litter/decay":
			reason = "decay"
		case "litter/soil":
			reason = "return"
		case "soil/stem":
			reason = "uptake"
		case "soil/excavation":
			reason = "dig"
		case "compost/soil":
			reason = "build"
		default:
			return fmt.Errorf("unknown transfer %s", key)
		}
		if q.fields[3] != reason || (reason == "transfer") != (count > 0) || key != "soil/stem" && water > 0 || key == "soil/stem" && water != (w.UptakeMl-a.water.UptakeMl)*1000 {
			return fmt.Errorf("invalid transfer %s", key)
		}
		events[key] = x
		if key == "inventory/seed" {
			seedCount = count
		}
	}
	// Every completed seed debit is consumed by exactly one sow receipt
	// in attribute. Future debits are already indexed but not yet due.
	for k := range a.sown {
		if k.CohortTick == s.Tick {
			seedCount--
		}
	}
	if seedCount != 0 {
		return fmt.Errorf("sow receipt count")
	}
	if w.UptakeMl != a.water.UptakeMl {
		if _, ok := events["soil/stem"]; !ok {
			return fmt.Errorf("missing water uptake")
		}
	}
	for key, want := range map[string]amount{
		"inventory/seed":   {b.AddedMass - p.AddedMass, b.AddedNutrients - p.AddedNutrients},
		"production/stem":  {b.ProducedMass - p.ProducedMass, 0},
		"stem/respiration": {b.RespiredMass - p.RespiredMass, 0},
		"litter/decay":     {b.DecomposedMass - p.DecomposedMass, 0},
		"litter/soil":      {0, n.Returned - soil.Returned},
		"soil/stem":        {0, n.Uptake - soil.Uptake},
		"soil/excavation":  {0, n.ExcavationLoss - soil.ExcavationLoss},
		"compost/soil":     {0, n.Compost - soil.Compost},
		"crop/harvest":     {b.HarvestedMass - p.HarvestedMass, b.HarvestedNutrients - p.HarvestedNutrients},
		"seed/off_map":     {b.ExportedSeedMass - p.ExportedSeedMass, b.ExportedSeedNutrients - p.ExportedSeedNutrients},
		"seed/excavation":  {b.ExcavatedMass - p.ExcavatedMass, b.ExcavatedNutrients - p.ExcavatedNutrients},
	} {
		if events[key] != want {
			return fmt.Errorf("unmatched %s", key)
		}
	}
	litter := events["stem/litter"].add(events["crop/litter"]).add(events["seed/litter"]).sub(events["litter/soil"]).sub(events["litter/decay"])
	seed := events["crop/seed"].add(events["inventory/seed"]).sub(events["seed/stem"]).sub(events["seed/litter"]).sub(events["seed/off_map"]).sub(events["seed/excavation"])
	if litter != (amount{b.LitterMass - p.LitterMass, b.LitterNutrients - p.LitterNutrients}) || seed != (amount{b.SeedMass - p.SeedMass, b.SeedNutrients - p.SeedNutrients}) {
		return fmt.Errorf("unmatched seed or litter transfer")
	}
	a.crop = a.crop.add(events["stem/crop"]).sub(events["crop/litter"]).sub(events["crop/seed"]).sub(events["crop/harvest"])
	if a.crop.m < 0 || a.crop.n < 0 || a.crop.m > b.LiveMass || a.crop.n > b.LiveNutrients {
		return fmt.Errorf("crop reserve exceeds live stock")
	}
	a.receipts.gross = events
	a.water = w
	return nil
}
