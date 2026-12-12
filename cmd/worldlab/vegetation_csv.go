package main

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

type vegetationFile struct {
	f   *os.File
	sum hash.Hash
	out *bufio.Writer
	csv *csv.Writer
}
type vegetationTables map[string]*vegetationFile

func (t *vegetationTables) open(dir string) error {
	*t = vegetationTables{}
	budgets := strings.Fields("tick openingRemainderUl storedRemainderUl storedMl surfaceToSpringMl surfaceToSeaMl plantVisits")
	budgets = append(budgets, flatRecord(c.LabWaterBudget{}, true, "water_")...)
	budgets = append(budgets, flatRecord(c.LabNutrientBudget{}, true, "soil_")...)
	budgets = append(budgets, flatRecord(c.LabVegetationBudget{}, true, "")...)
	for _, item := range []struct{ name, header string }{
		{"inputs.json", ""}, {"samples.jsonl", ""}, {"lineage.jsonl", ""}, {"actions.jsonl", ""}, {"checkpoints.json", ""}, {"events.sha256", ""},
		{"budgets.csv", strings.Join(budgets, " ")},
		{"population.csv", "tick region species stage count biomass"},
		{"occupancy.csv", "tick region x y z owner species stage biomass canopy treeCanopy crowns seeds litterMass litterNutrients depthMm"},
		{"owners.csv", "tick owner species stage x y z ageMs biomass nutrients condition light effectiveLight waterRequestedMl waterUptakeMl competingWaterMl nutrientsRequested nutrientsTaken competingNutrients limitingFactor submergedTicks"},
		{"transfers.csv", "tick source destination cause mass nutrients waterUl count"},
		{"causes.csv", "tick cause owner species x y z count mass nutrients itemType cohortTick ordinal targetX targetY targetZ targetTick targetOrdinal"},
	} {
		f, err := os.OpenFile(filepath.Join(dir, item.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		h := sha256.New()
		v := &vegetationFile{f: f, sum: h, out: bufio.NewWriterSize(io.MultiWriter(f, h), 65536)}
		(*t)[item.name] = v
		if item.header != "" {
			v.csv = csv.NewWriter(v.out)
			if err = v.csv.Write(strings.Fields(item.header)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t vegetationTables) close() error {
	var err error
	for _, v := range t {
		if v.f == nil {
			continue
		}
		if v.csv != nil {
			v.csv.Flush()
			err = errors.Join(err, v.csv.Error())
		}
		err = errors.Join(err, v.out.Flush(), v.f.Close())
		v.f = nil
	}
	return err
}
func (t vegetationTables) digests() []c.LabFileDigest {
	var out []c.LabFileDigest
	for name, v := range t {
		out = append(out, c.LabFileDigest{File: name, Digest: c.LabDigest(hex.EncodeToString(v.sum.Sum(nil)))})
	}
	slices.SortFunc(out, func(a, b c.LabFileDigest) int { return cmp.Compare(a.File, b.File) })
	return out
}
func (t vegetationTables) write(name string, b []byte) error {
	_, err := t[name].out.Write(b)
	return err
}
func (t vegetationTables) document(name string, v c.Contract) error {
	raw, err := c.Encode(v)
	if err != nil {
		return err
	}
	return t.write(name, raw)
}
func (t vegetationTables) line(name string, v c.Contract) error {
	if err := t.document(name, v); err != nil {
		return err
	}
	return t[name].out.WriteByte('\n')
}

func (a *vegetationRun) measure(s *world.State, events []c.WorldEvent, sample bool) error {
	t := s.Tick
	v := a.report.Vegetation
	if a.crowns == nil {
		a.crowns = s.LabCrowns()
	}
	w := s.WaterBudget()
	pop := s.LabPopulation(w, a.crowns, v.Inputs.Regions)
	b := &pop.Budget
	if b.WaterResidualMl != 0 || b.WaterResidualUl != 0 || b.MassResidual != 0 || b.NutrientResidual != 0 || pop.Nutrients.Residual != 0 {
		a.fail(t, nil, "balance", fmt.Sprintf("residuals %d/%d/%d/%d/%d", b.WaterResidualMl, b.WaterResidualUl, b.MassResidual, b.NutrientResidual, pop.Nutrients.Residual))
	}
	if a.counts == nil {
		a.counts = pop.Regions
	}
	if err := a.transfers(s, &pop, events); err != nil {
		return err
	}
	for i, r := range pop.Regions {
		for j := range r.Species {
			p := &r.Species[j]
			f := a.counts[i].Species[j]
			p.Births = f.Births
			p.Harvest = f.Harvest
			p.Losses = f.Losses
		}
	}
	if err := a.writeSupports(s, sample); err != nil {
		return err
	}
	b.DeniedExpansions = a.totals.DeniedExpansions
	b.CapacityDenials = a.totals.CapacityDenials
	b.LostViability = a.totals.LostViability
	b.OffMapSeeds = a.totals.OffMapSeeds
	b.SurplusSeeds = a.totals.SurplusSeeds
	a.previousBudget = *b
	a.priorNutrients = pop.Nutrients
	a.report.Water, a.report.Nutrients = wireBudgets(w)
	v.Budget = *b
	values := row(t, w.OpeningRemainderUL, w.StoredRemainderUL, w.StoredML, w.SurfaceToSpringML, w.SurfaceToSeaML, s.LabPlantVisits())
	values = append(values, flatRecord(a.report.Water, false, "")...)
	values = append(values, flatRecord(pop.Nutrients, false, "")...)
	values = append(values, flatRecord(*b, false, "")...)
	if err := a.tables["budgets.csv"].csv.Write(values); err != nil {
		return err
	}
	if !sample {
		return nil
	}
	if err := a.tables.line("samples.jsonl", pop); err != nil {
		return err
	}
	for _, r := range pop.Regions {
		for _, p := range r.Species {
			for _, st := range p.Stages {
				if err := a.tables["population.csv"].csv.Write(row(t, r.Region, p.Species, st.Stage, st.Count, st.Biomass)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (a *vegetationRun) writeSupports(s *world.State, sample bool) error {
	t := s.Tick
	daily := t%a.day == 0 || t >= a.offset && (t-a.offset)%a.day == 0 || t == a.report.DurationTicks
	detailed := !strings.HasPrefix(a.report.Experiment.CaseID, "forest-") && a.report.Experiment.CaseID != "grove"
	daily = daily || t <= a.offset && sample
	owners := map[c.BlockPos]c.LabPlant{}
	var err error
	s.LabPlants(func(p c.LabPlant, n int64) {
		if err != nil {
			return
		}
		b := p.Support
		owners[b] = p
		if t > 0 && t%a.cadence == 0 && p.LimitingFactor == "blocked" {
			a.totals.DeniedExpansions++
			err = a.cause(c.LabVegetationTransfer{Tick: t, Source: "stem", Destination: "stem", Cause: "blocked", OwnerID: &p.OwnerID, Support: &b, Species: &p.Species, Count: 1}, nil)
			if err != nil {
				return
			}
		}
		if daily || detailed {
			err = a.tables["owners.csv"].csv.Write(row(t, p.OwnerID, p.Species, p.Stage, b.X, b.Y, b.Z, p.AgeMs, p.Biomass, n, p.ConditionPermille, p.LightPermille, p.EffectiveLightPermille, p.WaterRequestedMl, p.WaterUptakeMl, p.CompetingWaterMl, p.NutrientsRequested, p.NutrientsTaken, p.CompetingNutrients, p.LimitingFactor, p.SubmergedTicks))
		}
	})
	if err != nil {
		return err
	}
	if !daily && (!sample || !detailed) {
		return nil
	}
	for _, r := range a.report.Vegetation.Inputs.Regions {
		for _, b := range r.Supports {
			crowns := a.crowns.At(b)
			p, ok := owners[b]
			o := c.LabOccupancy{Tick: t, Region: r.Region, Support: b, Biomass: p.Biomass, Canopy: len(crowns) > 0}
			if ok {
				o.OwnerID = &p.OwnerID
				o.Species = &p.Species
				o.Stage = &p.Stage
			}
			if _, err := c.Encode(o); err != nil {
				return err
			}
			probe := s.LabVegetationAt(b)
			var seeds int64
			for _, lot := range probe.Cohorts {
				seeds += lot.Count
			}
			g := s.LabGroundAt(cellAt(b))
			if err := a.tables["occupancy.csv"].csv.Write(row(t, r.Region, b.X, b.Y, b.Z, p.OwnerID, p.Species, p.Stage, p.Biomass, o.Canopy, slices.ContainsFunc(crowns, treeSpecies), fmt.Sprint(crowns), seeds, probe.LitterMass, probe.LitterNutrients, g.ExposureDepthMM())); err != nil {
				return err
			}
		}
	}
	return nil
}

// All actual debits appear once in transfers.csv. causes.csv attributes
// them to supports, owners, items and seed ordinals without double billing.
func (a *vegetationRun) transfers(s *world.State, pop *c.LabVegetationSample, events []c.WorldEvent) error {
	t := s.Tick
	b, n := pop.Budget, pop.Nutrients
	prev, soil := a.previousBudget, a.priorNutrients
	var debitMass, debitNutrients, harvestM, harvestN int64
	rows := s.LabDebits()
	add := func(src, dst, cause c.Slug, mass, nutrients, water int64) {
		if mass|nutrients|water != 0 {
			rows = append(rows, c.LabVegetationTransfer{Tick: t, Source: src, Destination: dst, Cause: cause, Mass: mass, Nutrients: nutrients, WaterUl: water})
		}
	}
	add("litter", "decay", "decay", b.DecomposedMass-prev.DecomposedMass, 0, 0)
	add("litter", "soil", "return", 0, n.Returned-soil.Returned, 0)
	add("soil", "stem", "uptake", 0, n.Uptake-soil.Uptake, a.previous.RootWaterML*1000)
	add("soil", "excavation", "dig", 0, n.ExcavationLoss-soil.ExcavationLoss, 0)
	add("compost", "soil", "build", 0, n.Compost-soil.Compost, 0)
	for _, x := range rows {
		if _, err := c.Encode(x); err != nil {
			return err
		}
		if x.Destination == "seed" {
			debitMass += x.Mass
			debitNutrients += x.Nutrients
		}
		if x.Source == "seed" {
			debitMass -= x.Mass
			debitNutrients -= x.Nutrients
		}
		if x.Destination == "harvest" {
			harvestM += x.Mass
			harvestN += x.Nutrients
		}
		if err := a.tables["transfers.csv"].csv.Write(row(t, x.Source, x.Destination, x.Cause, x.Mass, x.Nutrients, x.WaterUl, x.Count)); err != nil {
			return err
		}
	}
	if t > 0 && (prev.SeedMass+debitMass != b.SeedMass || prev.SeedNutrients+debitNutrients != b.SeedNutrients) {
		a.fail(t, nil, "seed_stock", "seed journal disagrees with bank")
	}
	var err error
	s.LabPlantLosses(func(x c.LabVegetationTransfer) {
		if err == nil {
			err = a.cause(x, nil)
		}
	})
	var gross seedDebits
	if err != nil {
		return err
	}
	err = s.LabSeedReceipts(&a.totals, func(r c.LabVegetationTransfer, target *c.LabTraceSelection) error {
		if r.Cause == "capacity" || r.Cause == "population_capacity" {
			where := r.Support
			if target != nil {
				where = &target.Support
			}
			a.fail(t, where, "capacity", string(r.Cause))
		}
		gross.observe(r)
		return a.cause(r, target)
	})
	if err != nil {
		return err
	}
	if !gross.matches(rows) {
		a.fail(t, nil, "seed_receipts", "seed ordinal receipts disagree with gross transfers")
	}
	return a.actionReceipts(t, events, harvestM, harvestN)
}

func (a *vegetationRun) actionReceipts(t c.Tick, events []c.WorldEvent, mass, nutrients int64) error {
	for _, e := range events {
		act := e.Payload.ActionStatusChangedEvent
		if act == nil || act.Status != "completed" && act.Status != "rejected" && act.Status != "failed" {
			continue
		}
		a.completed++
		arm := a.report.Experiment.Arm
		reject := a.report.Experiment.CaseID == "products" && !strings.HasSuffix(arm, "-eligible")
		if reject && act.Status != "rejected" || !reject && act.Status != "completed" {
			a.fail(t, nil, "action", fmt.Sprintf("%s %s", act.CommandID, act.Status))
		}
		if act.Status != "completed" || act.Kind != "clear" && act.Kind != "gather" {
			continue
		}
		var owner c.PlantKey
		for _, cmd := range a.in.Commands {
			if cmd.Command.CommandID == act.CommandID {
				p := cmd.Command.Action
				if p.ClearParams != nil {
					owner = c.PlantKey(p.ClearParams.SceneryID)
				} else {
					owner = c.PlantKey(*p.GatherParams.SceneryID)
				}
			}
		}
		for _, f := range a.data.Manifest.Vegetation.Founders {
			if f.OwnerID != owner {
				continue
			}
			r := c.LabVegetationTransfer{Tick: t, Source: "crop", Destination: "harvest", OwnerID: &owner, Species: &f.Species, Support: &f.Support, Cause: "harvest"}
			if act.Kind == "clear" {
				loss := r
				loss.Source = "live"
				loss.Destination = "litter"
				loss.Cause = "clear"
				loss.Count = 1
				loss.Mass, loss.Nutrients = f.Biomass, f.NutrientReserve
				for _, p := range f.Products {
					for _, y := range a.species[f.Species].Yields {
						if p.ItemType == y.ItemType {
							loss.Mass += p.Quantity * y.MassCost
							loss.Nutrients += p.Quantity * y.NutrientCost
						}
					}
				}
				if err := a.cause(loss, nil); err != nil {
					return err
				}
			}
			for _, item := range events {
				inv := item.Payload.InventoryChangedEvent
				if inv == nil || inv.Delta <= 0 || item.CorrelationID == nil || c.CommandID(*item.CorrelationID) != act.CommandID {
					continue
				}
				for _, y := range a.species[f.Species].Yields {
					if y.ItemType != inv.ItemType {
						continue
					}
					r.ItemType = &y.ItemType
					r.Count = inv.Delta
					r.Mass = r.Count * y.MassCost
					r.Nutrients = r.Count * y.NutrientCost
					mass -= r.Mass
					nutrients -= r.Nutrients
					if err := a.cause(r, nil); err != nil {
						return err
					}
				}
			}
		}
	}
	if mass != 0 || nutrients != 0 {
		a.fail(t, nil, "inventory", "inventory and harvest stock disagree")
	}
	return nil
}

func value[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}
func (a *vegetationRun) cause(r c.LabVegetationTransfer, target *c.LabTraceSelection) error {
	if _, err := c.Encode(r); err != nil {
		return err
	}
	if target != nil {
		if _, err := c.Encode(*target); err != nil {
			return err
		}
	}
	b := *r.Support
	values := row(r.Tick, r.Cause, value(r.OwnerID), *r.Species, b.X, b.Y, b.Z, r.Count, r.Mass, r.Nutrients, value(r.ItemType))
	if r.Lot != nil {
		values = append(values, row(r.Lot.CohortTick, r.Lot.Ordinal)...)
	} else {
		values = append(values, "", "")
	}
	if target != nil {
		pos := target.Support
		values = append(values, row(pos.X, pos.Y, pos.Z, target.CohortTick, target.Ordinal)...)
	} else {
		values = append(values, "", "", "", "", "")
	}
	if err := a.tables["causes.csv"].csv.Write(values); err != nil {
		return err
	}
	for i, region := range a.counts {
		if i > 0 && !slices.Contains(a.report.Vegetation.Inputs.Regions[i-1].Supports, b) {
			continue
		}
		for j := range region.Species {
			p := &region.Species[j]
			if p.Species != *r.Species {
				continue
			}
			world.CountLabReceipt(p, r)
		}
	}
	return nil
}

// Compare gross receipts by destination, since releasing then immediately
// losing a seed never changes the bank's closing balance.
type seedDebits map[c.Slug][2]int64

func (g *seedDebits) add(k c.Slug, m, n int64) {
	if *g == nil {
		*g = make(seedDebits)
	}
	total := (*g)[k]
	total[0] += m
	total[1] += n
	(*g)[k] = total
}
func (g *seedDebits) observe(x c.LabVegetationTransfer) {
	switch x.Cause {
	case "merge", "remap", "population_capacity":
		return
	}
	if x.Source == "crop" {
		g.add("seed", x.Mass, x.Nutrients)
	}
	if x.Destination != "seed" {
		g.add(x.Destination, x.Mass, x.Nutrients)
	}
}
func (g seedDebits) matches(rows []c.LabVegetationTransfer) bool {
	var expected seedDebits
	for _, x := range rows {
		if x.Source == "seed" || x.Destination == "seed" {
			expected.add(x.Destination, x.Mass, x.Nutrients)
		}
	}
	if len(expected) != len(g) {
		return false
	}
	for key, v := range expected {
		if g[key] != v {
			return false
		}
	}
	return true
}
