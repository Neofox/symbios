package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
)

type window struct{ consecutive, firstEnd c.Tick }

func (w *window) observe(ok bool, d, length c.Tick) {
	if !ok {
		w.consecutive = 0
		return
	}
	w.consecutive++
	if w.consecutive == length && w.firstEnd == 0 {
		w.firstEnd = d
	}
}

type gapDay struct {
	pioneer, tree, total, crowns, fresh, flood int64
}
type grant struct{ demand, got, competing int64 }
type armProof struct {
	lifecycle                           error
	report                              c.LabReport
	causes, harvest                     map[c.Slug]int64
	openingOwners, visits               int64
	grants                              []grant
	light, effective                    int64
	stage                               c.GrowthStage
	firstBirth, firstPioneer, firstTree c.Tick
	gapBirths, floodDays                int64
	pioneer, tree, canopy               window
	gap                                 gapDay
	year2, year3, shares                map[c.Slug]int64
	overlap                             map[c.Slug]bool
}

func newArmProof(report c.LabReport) *armProof {
	return &armProof{report: report, causes: map[c.Slug]int64{}, harvest: map[c.Slug]int64{}, shares: map[c.Slug]int64{}, overlap: map[c.Slug]bool{}}
}

func pioneer(sp c.Slug) bool { return sp == "flora.shrub" || sp == "flora.berry" }

func (p *armProof) recruit(h *history, regions []c.Slug, offset c.Tick) {
	if p.firstBirth == 0 {
		p.firstBirth = h.born
	}
	if !slices.Contains(regions, c.Slug("gap")) || h.born <= offset {
		return
	}
	p.gapBirths++
	if pioneer(h.species) && p.firstPioneer == 0 {
		p.firstPioneer = h.born - offset
	}
	if treeSpecies(h.species) && p.firstTree == 0 {
		p.firstTree = h.born - offset
	}
}

func (p *armProof) face(plant c.LabPlant, tree, fresh bool, depth int64) {
	if tree {
		p.gap.crowns++
	}
	if fresh {
		p.gap.fresh++
	}
	if depth >= 125 {
		p.gap.flood++
	}
	if plant.Stage == "withered" {
		return
	}
	p.gap.total += plant.Biomass
	if treeSpecies(plant.Species) {
		p.gap.tree += plant.Biomass
	}
	if pioneer(plant.Species) {
		p.gap.pioneer += plant.Biomass
	}
}

func (p *armProof) daily(d c.Tick, cns census) {
	g := p.gap
	p.gap = gapDay{}
	if g.flood >= 32 {
		p.floodDays++
	}
	p.canopy.observe(g.crowns >= 16 && g.fresh > 0, d, 10)
	p.pioneer.observe(2*g.pioneer > g.total, d, 5)
	p.tree.observe(p.pioneer.firstEnd != 0 && 2*g.tree > g.total, d, 5)
	if d == 120 {
		p.year2 = cns.established
	}
	if d == 180 {
		p.year3 = cns.established
	}
	if d <= 120 || cns.stock.m == 0 {
		return
	}
	mass := map[c.Slug]int64{}
	for _, v := range cns.plants {
		mass[v.Species] += v.Biomass
	}
	for sp, m := range mass {
		if 20*m >= cns.stock.m {
			p.shares[sp]++
		}
	}
}

func (p *armProof) contest(t c.Tick, v c.LabPlant) {
	arm := p.report.Experiment.Arm
	switch {
	case strings.HasPrefix(arm, "water-") && t == 9000:
		p.grants = append(p.grants, grant{v.WaterRequestedMl, v.WaterUptakeMl, v.CompetingWaterMl})
	case strings.HasPrefix(arm, "nutrients-") && t == 27000:
		p.grants = append(p.grants, grant{v.NutrientsRequested, v.NutrientsTaken, v.CompetingNutrients})
	case t == 9000 && v.Support.X == 9:
		p.light, p.effective, p.stage = v.LightPermille, v.EffectiveLightPermille, v.Stage
	}
}

func (p *armProof) succession() error {
	if p.firstPioneer == 0 || p.firstPioneer > 30*gardenDay || p.firstTree == 0 || p.firstTree > 90*gardenDay || p.canopy.firstEnd == 0 || p.canopy.firstEnd > 150 || p.pioneer.firstEnd == 0 || p.tree.firstEnd == 0 {
		return fmt.Errorf("failed succession, pioneer/tree ticks %d/%d, sustained cover and majorities end days %d/%d/%d", p.firstPioneer, p.firstTree, p.canopy.firstEnd, p.pioneer.firstEnd, p.tree.firstEnd)
	}
	return nil
}

func (p *armProof) forest() error {
	// A failed gap transition can coincide with a separate failure
	// to establish multiple generations across the whole stand.
	err := judgeError("succession", p.succession())
	sustained, coexist := 0, 0
	for sp, ok := range p.overlap {
		if ok && p.year2[sp] >= 3 && p.year3[sp] >= 3 {
			sustained++
		}
	}
	for _, days := range p.shares {
		if days >= 30 {
			coexist++
		}
	}
	if sustained < 2 || coexist < 2 {
		return errors.Join(err, judgeError("establishment", fmt.Errorf("insufficient established species %d, sustained shares %d", sustained, coexist)))
	}
	return err
}

func matchFiles(x, y *armProof, tables ...string) bool {
	for i, f := range x.report.Vegetation.Files {
		if slices.Contains(tables, f.File) && f != y.report.Vegetation.Files[i] {
			return false
		}
	}
	return true
}

func verifyMatrix(name string, arms map[string]*armProof) error {
	// Tracing must leave the underlying run unchanged, even when a
	// descendant never reaches the required lifecycle stage.
	if name == "lineage" {
		x, y := arms["seeded"], arms["untracked"]
		if x.report.FinalHash != y.report.FinalHash || !matchFiles(x, y, "actions.jsonl", "budgets.csv", "causes.csv", "events.sha256", "occupancy.csv", "owners.csv", "population.csv", "samples.jsonl", "transfers.csv") {
			return fmt.Errorf("lineage replay mismatch between seeded and untracked arms")
		}
	}
	return judgeError(name, judgeMatrix(name, arms))
}

func judgeMatrix(name string, arms map[string]*armProof) error {
	switch name {
	case "forest-island", "forest-basins":
		return arms["single"].forest()
	case "grove":
		both, flood := arms["both"], arms["flood"]
		if arms["bank"].firstTree == 0 || arms["parents"].firstTree == 0 || arms["neither"].causes["germination"] != 0 {
			return fmt.Errorf("source controls")
		}
		if flood.gapBirths >= both.gapBirths && flood.floodDays < both.floodDays+10 {
			return fmt.Errorf("no flooding effect")
		}
		if both.firstTree <= both.firstPioneer {
			return fmt.Errorf("grove tree recruitment must follow pioneers, pioneer/tree ticks %d/%d", both.firstPioneer, both.firstTree)
		}
		return both.succession()
	case "scale":
		x, y := arms["dense"], arms["expanded"]
		if arms["sparse"].openingOwners != 9 || x.openingOwners != 144 || x.visits != y.visits || x.visits <= arms["sparse"].visits || !matchFiles(x, y, "owners.csv", "causes.csv", "transfers.csv", "population.csv", "occupancy.csv") {
			return fmt.Errorf("unequal local work or ecology")
		}
	case "lineage":
		x := arms["seeded"]
		if x.lifecycle != nil {
			return x.lifecycle
		}
		if x.causes["expiry"] == 0 || x.report.Nutrients.Returned == 0 || arms["empty"].causes["germination"] > 0 || arms["dry"].causes["drought"] == 0 {
			return fmt.Errorf("lineage control mismatch")
		}
	case "competition":
		for _, prefix := range []string{"water-", "nutrients-"} {
			single, pair, rev := arms[prefix+"single"].grants, arms[prefix+"shared"].grants, arms[prefix+"swapped"].grants
			if len(single) != 1 || len(pair) != 2 || single[0].competing != 0 || single[0].got <= pair[0].got || pair[0].demand != single[0].demand || pair[0].competing != pair[1].demand || pair[0] != pair[1] || !slices.Equal(pair, rev) {
				return fmt.Errorf("missing %s competition", prefix)
			}
		}
		x, y, z := arms["open"], arms["shade"], arms["blocked"]
		if x.light != y.light || x.effective != x.light || y.effective >= x.effective || z.causes["blocked"] == 0 || x.causes["blocked"] != 0 || z.stage != "young" || x.stage != "mature" {
			return fmt.Errorf("light or area controls")
		}
	case "geometry":
		base := arms["base"]
		for _, n := range []string{"base", "shift", "turn"} {
			p := arms[n]
			if p.causes["germination"] != 1 || p.firstBirth != base.firstBirth || p.report.Vegetation.Budget != base.report.Vegetation.Budget {
				return fmt.Errorf("transformed habitat %s", n)
			}
		}
		if arms["bare"].causes["germination"] != 0 || arms["deck"].causes["excavation"] != 1 || arms["deck"].causes["germination"] != 1 || arms["deck"].firstBirth <= base.firstBirth || arms["burial"].causes["excavation"] != 2 || arms["burial"].causes["germination"] != 0 || arms["edge"].causes["off_map"] == 0 {
			return fmt.Errorf("geometry control")
		}
	case "products":
		for arm, p := range arms {
			item, suffix, _ := strings.Cut(arm, "-")
			if (suffix == "eligible") != (p.harvest[c.Slug(item)] > 0) || suffix != "eligible" && len(p.harvest) > 0 {
				return fmt.Errorf("invalid harvest %s", arm)
			}
			if suffix == "eligible" && strings.HasPrefix(item, "seed.") && (p.causes["release"] > 0 || arms[item+"-untouched"].causes["release"] == 0) {
				return fmt.Errorf("unobserved seed debit for %s", item)
			}
		}
	default:
		return fmt.Errorf("unrecognised experiment %s", name)
	}
	return nil
}
