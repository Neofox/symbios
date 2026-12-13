package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

type stageKey struct {
	populationKey
	stage c.GrowthStage
}

type census struct {
	stages      map[stageKey]amount // count and biomass
	plants      map[c.BlockPos]c.LabPlant
	crowns      map[c.BlockPos][]c.Slug
	fresh       map[c.BlockPos]bool
	established map[c.Slug]int64
	stock       amount
}

func (a *inspection) populationRows(s c.LabVegetationSample, restored *world.State) error {
	t := s.Tick
	name := a.report.Experiment.CaseID
	daily := t%a.run.day == 0 || t >= a.run.offset && (t-a.run.offset)%a.run.day == 0 || t <= a.run.offset || t == a.report.DurationTicks
	detail := daily || (!strings.HasPrefix(name, "forest-") && name != "grove")
	b := &a.receipts
	var cns census
	if detail {
		cns = census{map[stageKey]amount{}, map[c.BlockPos]c.LabPlant{}, map[c.BlockPos][]c.Slug{}, map[c.BlockPos]bool{}, map[c.Slug]int64{}, amount{}}
		if err := a.ownerRows(s, &cns, restored); err != nil {
			return err
		}
	}
	var liveMass, seedMass, seedN int64
	for i, r := range s.Regions {
		var faces map[c.Slug]int64
		if i > 0 && detail {
			var err error
			faces, err = a.occupancyRows(s, &cns, i, restored)
			if err != nil {
				return err
			}
		}
		for _, sp := range r.Species {
			key := populationKey{r.Region, sp.Species}
			want := b.population(key)
			if want.Seeds != sp.Seeds || want.Births != sp.Births || !slices.Equal(want.Harvest, sp.Harvest) || !slices.Equal(want.Losses, sp.Losses) || faces != nil && faces[sp.Species] != sp.CanopyFaces {
				return fmt.Errorf("unmatched receipts or crown area for %v", key)
			}
			profile := a.run.species[sp.Species]
			var living int64
			for _, stage := range sp.Stages {
				q := a.population
				if !q.at(t) || q.fields[1] != string(r.Region) || q.fields[2] != string(sp.Species) || q.fields[3] != string(stage.Stage) || q.number(4) != stage.Count || q.number(5) != stage.Biomass {
					return fmt.Errorf("invalid population for %v/%s", key, stage.Stage)
				}
				q.advance()
				if stage.Stage == "seed" {
					if stage.Count != sp.Seeds || stage.Count > 32768*1024 || stage.Biomass != sp.Seeds*profile.SeedMass {
						return fmt.Errorf("bank mismatch")
					}
					if i == 0 {
						seedMass += stage.Biomass
						seedN += stage.Count * profile.SeedNutrients
					}
					continue
				}
				if detail && cns.stages[stageKey{key, stage.Stage}] != (amount{stage.Count, stage.Biomass}) {
					return fmt.Errorf("unmatched owners for %v/%s", key, stage.Stage)
				}
				if stage.Stage == "withered" {
					if stage.Biomass != 0 {
						return fmt.Errorf("withered biomass")
					}
					continue
				}
				living += stage.Count
				if i == 0 {
					liveMass += stage.Biomass
				}
			}
			if b.previousLiving[key] > 0 && living == 0 {
				b.extinctions[key]++
			}
			b.previousLiving[key] = living
			if living != b.living[key] {
				return fmt.Errorf("unlinked stems in %v", key)
			}
		}
	}
	if liveMass != s.Budget.LiveMass || seedMass != s.Budget.SeedMass || seedN != s.Budget.SeedNutrients {
		return fmt.Errorf("population stock")
	}
	if daily && t >= a.run.offset && (t-a.run.offset)%a.run.day == 0 {
		d := (t - a.run.offset) / a.run.day
		g := a.proof.gap
		if d > 0 {
			a.proof.daily(d, cns)
		} else {
			a.proof.gap = gapDay{}
		}
		if a.daily != nil {
			return a.writeDay(s, cns, g, d)
		}
	}
	return nil
}

// Check the owner identities and stages at every detailed tick. At every
// checkpoint also compare them with independently restored private records.
func (a *inspection) ownerRows(s c.LabVegetationSample, cns *census, restored *world.State) error {
	b, t := &a.receipts, s.Tick
	type ownerStock struct {
		plant     c.LabPlant
		nutrients int64
	}
	var actual []ownerStock
	if restored != nil {
		// A covered bed can hold dormant seed without receiving a crown.
		// Terrain-changing actions are pinned comparisons.
		a.exposed = map[c.BlockPos]bool{}
		for face := range b.members {
			a.exposed[face] = restored.LabExposedSoil(cellAt(face))
		}
		restored.LabPlants(func(p c.LabPlant, nutrients int64) {
			actual = append(actual, ownerStock{p, nutrients})
		})
	}
	for q := a.owners; q.at(t); q.advance() {
		p := c.LabPlant{OwnerID: c.PlantKey(q.fields[1]), Species: c.Slug(q.fields[2]), Stage: c.GrowthStage(q.fields[3]), Support: q.pos(4), AgeMs: q.number(7), Biomass: q.number(8), ConditionPermille: q.number(10), LightPermille: q.number(11), EffectiveLightPermille: q.number(12), WaterRequestedMl: q.number(13), WaterUptakeMl: q.number(14), CompetingWaterMl: q.number(15), NutrientsRequested: q.number(16), NutrientsTaken: q.number(17), CompetingNutrients: q.number(18), LimitingFactor: c.Slug(q.fields[19]), SubmergedTicks: c.Tick(q.number(20))}
		nutrients := q.number(9)
		if restored != nil {
			if len(actual) == 0 || (ownerStock{p, nutrients}) != actual[0] {
				return fmt.Errorf("restored owner mismatch %s", p.OwnerID)
			}
			actual = actual[1:]
		}
		stage := slices.Index(c.GrowthStageValues, p.Stage)
		profile, ok := a.run.species[p.Species]
		if !ok || stage <= 0 || p.ConditionPermille > 1000 || p.EffectiveLightPermille > p.LightPermille || p.LightPermille > 1000 || p.WaterUptakeMl > p.WaterRequestedMl || p.NutrientsTaken > p.NutrientsRequested {
			return fmt.Errorf("invalid stem")
		}
		pos, id := p.Support, p.OwnerID
		if _, dup := cns.plants[pos]; dup {
			return fmt.Errorf("two stems at %v", pos)
		}
		cns.plants[pos] = p
		cns.stock = cns.stock.add(amount{p.Biomass, nutrients})
		if t == 0 {
			if b.owners[id] != nil {
				return fmt.Errorf("duplicate opening owner")
			}
			b.owners[id] = &history{pos: pos, species: p.Species}
			b.regions(pos, p.Species, func(key populationKey) { b.living[key]++ })
			a.proof.openingOwners++
		}
		h := b.owners[id]
		if h == nil || pos != h.pos || p.Species != h.species || (h.dead > 0) != (p.Stage == "withered") || h.death == "clear" {
			return fmt.Errorf("unlinked owner %s", id)
		}
		if t > 0 && t%a.run.cadence == 0 && (p.LimitingFactor == "blocked") != b.blocked[id] {
			return fmt.Errorf("unobserved denial")
		}
		if b.trace != nil && b.trace.owner == id && p.Stage != h.stage && p.Stage != "withered" {
			b.trace.record(t, c.Slug(p.Stage), nil)
		}
		h.stage = p.Stage
		b.regions(pos, p.Species, func(key populationKey) {
			k := stageKey{key, p.Stage}
			cns.stages[k] = cns.stages[k].add(amount{1, p.Biomass})
		})
		if p.Stage == "withered" {
			continue
		}
		if h.parent != "" && p.Stage != "sprout" {
			cns.established[p.Species]++
			if b.owners[h.parent].dead == 0 {
				a.proof.overlap[p.Species] = true
			}
		}
		if a.report.Experiment.CaseID == "competition" {
			a.proof.contest(t, p)
		}
		// Only the fixed comparison faces matter for the local crown union.
		st := profile.Stages[stage]
		if st.ShadePermille == 0 {
			continue
		}
		fresh := treeSpecies(p.Species) && h.born > a.run.offset && slices.Contains(b.members[pos], c.Slug("gap"))
		a.addCrown(cns, p, st, fresh)
	}
	if t == 0 {
		// All exported scenery IDs, including landmarks without roots, are
		// unavailable to recruits. Only species-bound props may have a stem.
		blocks, err := restored.BlockWorld(nil)
		if err != nil {
			return err
		}
		assets := map[c.Slug]c.Slug{}
		for _, kind := range a.run.data.Manifest.Scenery {
			if kind.Species != nil {
				for _, asset := range kind.AssetIDs {
					assets[asset] = *kind.Species
				}
			}
		}
		for _, prop := range blocks.Props {
			id := c.PlantKey(prop.ID)
			sp := assets[prop.AssetID]
			h := b.owners[id]
			if (sp == "") != (h == nil) || h != nil && h.species != sp {
				return fmt.Errorf("opening role mismatch for %s", id)
			}
			n, err := strconv.ParseInt(strings.TrimPrefix(string(id), "scn_"), 10, 64)
			if err != nil {
				return err
			}
			b.nextOrdinal = max(b.nextOrdinal, n+1)
		}
	}
	if len(actual) > 0 || cns.stock != (amount{s.Budget.LiveMass, s.Budget.LiveNutrients}) {
		return fmt.Errorf("owners inconsistent with live stock")
	}
	return nil
}

func (a *inspection) occupancyRows(s c.LabVegetationSample, cns *census, i int, restored *world.State) (map[c.Slug]int64, error) {
	r := s.Regions[i]
	counts := map[c.Slug]int64{}
	var canopy int64
	faces := a.run.report.Vegetation.Inputs.Regions[i-1].Supports
	if int64(len(faces)) != r.EligibleFaces {
		return nil, fmt.Errorf("changed %s denominator", r.Region)
	}
	for _, pos := range faces {
		q := a.occupancy
		if !q.at(s.Tick) || q.fields[1] != string(r.Region) || q.pos(2) != pos {
			return nil, fmt.Errorf("missing support %v in %s", pos, r.Region)
		}
		p := cns.plants[pos]
		species := cns.crowns[pos]
		tree := slices.ContainsFunc(species, treeSpecies)
		if q.fields[5] != string(p.OwnerID) || q.fields[6] != string(p.Species) || q.fields[7] != string(p.Stage) || q.number(8) != p.Biomass || q.fields[9] != strconv.FormatBool(len(species) > 0) || q.fields[10] != strconv.FormatBool(tree) || q.fields[11] != fmt.Sprint(species) || q.number(12) != a.receipts.seedlings[pos] {
			return nil, fmt.Errorf("support mismatch at %v, expected %s crowns %v, got %v", pos, p.OwnerID, species, q.fields)
		}
		mass, n, depth := q.number(13), q.number(14), q.number(15)
		if restored != nil {
			probe := restored.LabVegetationAt(pos)
			ground := restored.LabGroundAt(cellAt(pos))
			if probe.LitterMass != mass || probe.LitterNutrients != n || ground.ExposureDepthMM() != depth {
				return nil, fmt.Errorf("restored litter or flood level at %v", pos)
			}
		}
		if len(species) > 0 {
			canopy++
		}
		for _, sp := range species {
			counts[sp]++
		}
		if r.Region == "gap" {
			if s.Tick == a.run.offset && p.OwnerID != "" {
				return nil, fmt.Errorf("occupied opening gap")
			}
			if s.Tick >= a.run.offset && (s.Tick-a.run.offset)%gardenDay == 0 {
				a.proof.face(p, tree, cns.fresh[pos], depth)
			}
		}
		q.advance()
	}
	if canopy != r.CanopyFaces {
		return nil, fmt.Errorf("canopy union")
	}
	return counts, nil
}

func (a *inspection) addCrown(cns *census, p c.LabPlant, st c.StageProfile, fresh bool) {
	if len(a.receipts.members) == 0 {
		return
	}
	// A source outside the fixed regions can shade into them. Cache
	// its sky exposure only until the next restored terrain snapshot.
	open, known := a.exposed[p.Support]
	if !known {
		bed := cellAt(p.Support)
		open = a.terrain(bed).Solid
		for open {
			bed.Y++
			above := a.terrain(bed)
			if !above.Inside {
				break
			}
			open = !above.Solid
		}
		a.exposed[p.Support] = open
	}
	if !open {
		return
	}
	for face := range a.receipts.members {
		dx, dz := p.Support.X-face.X, p.Support.Z-face.Z
		if !a.exposed[face] || dx*dx+dz*dz > st.CanopyRadius*st.CanopyRadius || face.Y >= p.Support.Y+st.Height {
			continue
		}
		if !slices.Contains(cns.crowns[face], p.Species) {
			cns.crowns[face] = append(cns.crowns[face], p.Species)
		}
		if fresh {
			cns.fresh[face] = true
		}
	}
}
