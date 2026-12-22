package main

import (
	"fmt"
	"io"
	"slices"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// One plan is one kernel trajectory. The native family owns its opening,
// admission rules, clock and checkpoints. Samples are additional observations
// besides the opening, every period and the end.
type runPlan struct {
	recordOptions
	key                  c.LabRunKey
	data                 runtime.WorldData
	in                   runtime.LabInputs
	now                  func() time.Time
	end, period          c.Tick
	sites                []c.LabSite
	regions              []c.LabComparisonRegion
	samples, checkpoints []c.Tick

	trip       *trip
	vegetation *vegetationRun
	workshop   *workshopRun
	history    historyState
}

func buildRun(key c.LabRunKey) (runPlan, error) {
	if key.Seed < 0 || key.Seed > 1<<53-1 {
		return runPlan{}, fmt.Errorf("invalid seed %d", key.Seed)
	}
	if key.Arm == "" {
		key.Arm = "single"
	}
	switch key.Family {
	case "retention":
		return buildRetention(key)
	case "vegetation":
		_, duration := vegetationDesign(key.CaseID)
		r, err := prepareVegetation(key.CaseID, key.Arm, uint64(key.Seed), duration, 3000)
		if err != nil {
			return runPlan{}, err
		}
		return vegetationPlan(key, r), nil
	case "geology":
		return geologyPlan(key)
	case "workshop":
		// Each case reads its own committed commands: the W6 workshop or
		// the plan 6 home trip.
		path, ok := tripCommands[key.CaseID]
		if !ok || key.Arm != "single" || key.Seed != 0 && key.Seed != workshopSeed {
			return runPlan{}, fmt.Errorf("invalid workshop run %v", key)
		}
		r, err := prepareTrip(key.CaseID, labPath(path), "")
		if err != nil {
			return runPlan{}, err
		}
		return workshopPlan(r), nil
	case "weather", "hydrology":
		return waterPlan(key)
	default:
		return runPlan{}, fmt.Errorf("unknown family %q", key.Family)
	}
}

func waterPlan(key c.LabRunKey) (runPlan, error) {
	p := runPlan{key: key, period: 3000, now: vegetationNow}
	if key.Family == "weather" {
		if key.CaseID != "island" || key.Arm != "single" {
			return runPlan{}, fmt.Errorf("invalid weather experiment %v", key)
		}
		data, err := weatherWorld(labPath("worlds/island"), labPath(layoutAssets))
		if err != nil {
			return runPlan{}, err
		}
		p.data, p.end, p.now = data, seasonalTicks, func() time.Time { return time.Unix(0, 0) }
		// Save the fractional southeast rain credit before the first pulse.
		p.checkpoints = []c.Tick{54000, 54250}
	} else {
		d, err := hydrologyCase(key.CaseID)
		if err != nil {
			return runPlan{}, err
		}
		arm := key.Arm
		if arm == "single" {
			arm = ""
		}
		p.data, p.in, err = experimentFor(key.CaseID, arm)
		if err != nil {
			return runPlan{}, err
		}
		p.end = d.duration
		p.samples = slices.Clone(d.compare)
		if d.name == "irrigation" {
			p.samples = append(p.samples, 20)
		}
		slices.Sort(p.samples)
		p.samples = slices.Compact(p.samples)
		p.checkpoints = []c.Tick{d.checkpointTick()}
		// initSites also discovers the island's named roots and pool beds.
		a := newTrial(d, arm, p.data, p.in, p.end, p.period, "")
		_, err = runtime.RunLabWithInputs(p.data, 0, p.now, p.in, func(s *world.State, _ []c.WorldEvent) error {
			a.initSites(s)
			return nil
		})
		if err != nil {
			return runPlan{}, err
		}
		p.sites = a.report.Sites
	}
	if key.Seed != 0 && key.Seed != p.data.Manifest.Seed {
		return runPlan{}, fmt.Errorf("fixed seed %d required for %s/%s", p.data.Manifest.Seed, key.Family, key.CaseID)
	}
	p.key.Seed = p.data.Manifest.Seed
	return p, nil
}

func (d design) checkpointTick() c.Tick {
	switch d.name {
	case "materials", "pulse":
		return 36000
	case "island", "basins":
		return day47
	default:
		return d.compare[len(d.compare)/2]
	}
}

func vegetationPlan(key c.LabRunKey, r *vegetationRun) runPlan {
	inputs := r.report.Vegetation.Inputs
	p := runPlan{key: key, data: r.data, in: r.in, now: vegetationNow, end: r.report.DurationTicks, period: c.Tick(r.report.SampleEveryTicks),
		regions: inputs.Regions, samples: slices.Clone(inputs.ComparisonTicks), checkpoints: slices.Clone(inputs.ComparisonTicks), vegetation: r}
	if r.in.Trace != nil {
		p.sites = []c.LabSite{{Name: "seed", Support: r.in.Trace.Support}}
	}
	return p
}

func geologyPlan(key c.LabRunKey) (runPlan, error) {
	if key.CaseID == "ecology" {
		index := slices.Index(groundArms[:], key.Arm)
		if index < 0 {
			return runPlan{}, fmt.Errorf("invalid ground arm %q", key.Arm)
		}
		arms, err := groundPlans(uint64(key.Seed), groundEnd)
		if err != nil {
			return runPlan{}, err
		}
		return vegetationPlan(key, arms[index]), nil
	}
	if key.Seed == 0 {
		key.Seed = workshopSeed
	}
	var t *trip
	var err error
	switch {
	case key.CaseID == "scarcity" && key.Arm == "single":
		t, err = scarcityTrip(key.Seed)
	case key.CaseID == "gather" && key.Arm == "nodes":
		t, err = nodeGather(key.Seed)
	case key.CaseID == "gather" && key.Arm == "island", (key.CaseID == "prospect" || key.CaseID == "crops") && key.Arm == "single":
		data, e := geologyIsland(key.Seed, key.CaseID, io.Discard)
		if e != nil {
			return runPlan{}, e
		}
		season := c.Tick(data.Manifest.Clock.DayLengthMillis * data.Manifest.Climate.YearLengthDays / (4 * data.Manifest.Clock.StepMillis))
		switch key.CaseID {
		case "gather":
			t = islandGather(data)
		case "prospect":
			t, err = prospectTrip(data, season, io.Discard)
		case "crops":
			t, err = planCrops(data, season, io.Discard)
		}
	default:
		return runPlan{}, fmt.Errorf("invalid geology trip %s/%s", key.CaseID, key.Arm)
	}
	if err != nil {
		return runPlan{}, err
	}
	p := runPlan{key: key, data: t.data, in: t.inputs, now: vegetationNow, end: t.end, period: 3000,
		samples: []c.Tick{t.checkpoint}, checkpoints: []c.Tick{t.checkpoint}, trip: t}
	p.sites = commandSites(t.inputs.Commands)
	return p, nil
}

func buildWorkshopRun(commands []c.LabCommand) (runPlan, error) {
	return buildTripRun("workshop", commands)
}

// Only the caller opens a log. Copy and validate the complete command
// payload, including nested action pointers, before building the opening.
func buildTripRun(trip string, commands []c.LabCommand) (runPlan, error) {
	if err := validateWorkshopLog(commands); err != nil {
		return runPlan{}, err
	}
	frozen := make([]c.LabCommand, len(commands))
	for i, entry := range commands {
		b, err := c.Marshal(entry)
		if err != nil {
			return runPlan{}, err
		}
		frozen[i], err = c.Decode[c.LabCommand](b)
		if err != nil {
			return runPlan{}, fmt.Errorf("workshop command %d: %w", i+1, err)
		}
	}
	r, err := prepareTripCommands(trip, frozen, "")
	if err != nil {
		return runPlan{}, err
	}
	return workshopPlan(r), nil
}

func workshopPlan(r *workshopRun) runPlan {
	key := c.LabRunKey{Family: "workshop", CaseID: r.trip, Arm: "single", Seed: r.data.Manifest.Seed}
	return runPlan{key: key, data: r.data, in: r.in, now: vegetationNow, end: r.end, period: 3000,
		samples: slices.Clone(r.ticks), checkpoints: slices.Clone(r.ticks), sites: commandSites(r.in.Commands), workshop: r}
}

// The support of a seed or placed object lies one cell below its base.
// Keep the first name when multiple commands visit the same exact bed.
func commandSites(commands []c.LabCommand) []c.LabSite {
	var sites []c.LabSite
	seen := map[c.BlockPos]bool{}
	for _, entry := range commands {
		a := entry.Command.Action
		var b c.BlockPos
		switch {
		case a.DigParams != nil:
			b = a.DigParams.Cell
		case a.BuildBlockParams != nil:
			b = a.BuildBlockParams.Cell
		case a.WaterParams != nil && a.WaterParams.Cell != nil:
			b = *a.WaterParams.Cell
		case a.PlantParams != nil:
			b = a.PlantParams.Cell
			b.Y--
		case a.PlaceParams != nil:
			b = a.PlaceParams.Cell
			b.Y--
		default:
			continue
		}
		if b.Y >= 0 && !seen[b] {
			sites = append(sites, c.LabSite{Name: string(entry.Command.CommandID), Support: b})
			seen[b] = true
		}
	}
	return sites
}
