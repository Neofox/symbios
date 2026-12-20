package main

import (
	"compress/gzip"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func runHydrology(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("hydrology", flag.ContinueOnError)
	f.SetOutput(progress)
	name := f.String("case", "", "pulse, flood, wetland, heat, materials, cover, irrigation, sites, building, seams, island or basins")
	out := f.String("out", "", "new directory for the run")
	ticks := f.Int64("ticks", 0, "total ticks (defaults to the complete experiment)")
	period := f.Int64("sample-every", 3000, "CSV sample period; comparison ticks are always included")
	if e := f.Parse(args); e != nil {
		return e
	}
	d, e := hydrologyCase(*name)
	if e != nil {
		return e
	}
	explicit := false
	f.Visit(func(v *flag.Flag) {
		if v.Name == "ticks" {
			explicit = true
		}
	})
	if !explicit {
		*ticks = int64(d.duration)
	}
	if f.NArg() != 0 || *out == "" || *period < 1 || *period > 1<<53-1 || *ticks < int64(d.duration) {
		return fmt.Errorf("%s requires -out DIR, at least %d ticks and a positive sample period", d.name, d.duration)
	}
	var trials []*trial
	for i, arm := range arms(d) {
		data, in, e := experimentFor(*name, arm)
		if e != nil {
			return e
		}
		if contracts.Tick(*ticks) > labTickLimit(data.Manifest.Clock) {
			return fmt.Errorf("hydrology tick limit exceeds the simulated millisecond range")
		}
		// Reserve the run only after validating the duration against its clock.
		if i == 0 {
			if err := os.Mkdir(*out, 0755); err != nil {
				return err
			}
		}
		dir := *out
		if arm != "" {
			dir = filepath.Join(dir, arm)
			if e = os.Mkdir(dir, 0755); e != nil {
				return e
			}
		}
		a := newTrial(d, arm, data, in, contracts.Tick(*ticks), contracts.Tick(*period), dir)
		a.progress = progress
		if e = a.run(data, in); e != nil {
			return e
		}
		a.evaluate()
		trials = append(trials, a)
	}
	if d.name == "materials" {
		if e = measureMaterials(*out, trials[0]); e != nil {
			return e
		}
	}
	if d.name == "seams" {
		if e = measureBoundaries(*out, trials[0]); e != nil {
			return e
		}
	}
	if len(trials) == 2 {
		compareArms(trials[0], trials[1])
	}
	ok := true
	for _, a := range trials {
		if e = a.publish(); e != nil {
			return e
		}
		r := a.report
		if _, e = fmt.Fprintf(progress, "%s/%s ticks=%d rain=%d mL water residual=%d mL nutrients residual=%d peak finite=%d mL passed=%t\n", d.name, r.Experiment.Arm, r.DurationTicks, r.Water.AdmittedRainMl, r.Water.ResidualMl, r.Nutrients.Residual, a.peakFinite, r.Passed); e != nil {
			return e
		}
		if v := r.FirstViolation; v != nil {
			ok = false
			if _, e = fmt.Fprintf(progress, "tick %d %s: %s\n", v.Tick, v.Invariant, v.Detail); e != nil {
				return e
			}
		}
	}
	if len(trials) == 2 {
		if e = publishSummary(filepath.Join(*out, "comparison.json"), map[string]any{"case": d.name, "passed": ok, "control": trials[0].report.FirstViolation, "treatment": trials[1].report.FirstViolation}); e != nil {
			return e
		}
	}
	if !ok {
		return fmt.Errorf("unmet %s gate; see %s", d.name, *out)
	}
	return nil
}

func (a *trial) openTables() error {
	budgetHeader := strings.Fields("tick openingRemainderUl storedRemainderUl residualUl inundatedColumns peakInundatedColumns peakFiniteMl")
	budgetHeader = append(budgetHeader, flatRecord(contracts.LabWaterBudget{}, true, "")...)
	budgetHeader = append(budgetHeader, flatRecord(contracts.LabNutrientBudget{}, true, "nutrient_")...)
	for _, file := range []struct {
		name   string
		header []string
		dst    **csv.Writer
	}{{"sites.csv", siteHeader, &a.sites}, {"regions.csv", regionHeader, &a.regions}, {"budget.csv", budgetHeader, &a.budgets}, {"bodies.csv", strings.Fields("tick body kind anchorX anchorY anchorZ levelMm finiteLiters"), &a.bodies}} {
		if a.compressTables {
			file.name += ".gz"
		}
		f, e := os.OpenFile(filepath.Join(a.dir, file.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if e != nil {
			return e
		}
		var out io.Writer = f
		if a.compressTables {
			z := gzip.NewWriter(f)
			a.files = append(a.files, z) // close the gzip stream before its file
			out = z
		}
		a.files = append(a.files, f)
		*file.dst = csv.NewWriter(out)
		if e = (*file.dst).Write(file.header); e != nil {
			return e
		}
	}
	return nil
}

func (a *trial) closeTables() (err error) {
	for _, w := range []*csv.Writer{a.sites, a.regions, a.budgets, a.bodies} {
		if w != nil {
			w.Flush()
			err = errors.Join(err, w.Error())
		}
	}
	for _, f := range a.files {
		err = errors.Join(err, f.Close())
	}
	return err
}

func (a *trial) run(data runtime.WorldData, in runtime.LabInputs) (err error) {
	defer func() { err = errors.Join(err, a.closeTables()) }()
	if err := a.openTables(); err != nil {
		return err
	}
	checkpoint := a.d.checkpointTick()
	a.checkpoints[checkpoint] = &runtime.LabCheckpoint{}
	a.checkpoints[a.report.DurationTicks] = &runtime.LabCheckpoint{}
	in.Checkpoints = a.checkpoints
	now := func() time.Time { return time.Unix(1800000000, 0) }
	start := time.Now()
	sched, e := runtime.RunLabWithInputs(data, a.report.DurationTicks, now, in, a.observe)
	if e != nil {
		return e
	}
	elapsed := time.Since(start)
	a.stats["elapsedMilliseconds"] = elapsed.Milliseconds()
	a.report.TicksPerSecond = float64(a.report.DurationTicks) / elapsed.Seconds()
	for _, entry := range sched {
		a.report.Schedule = append(a.report.Schedule, contracts.LabLaw{Name: entry.Name, Version: int64(entry.Version), Cadence: int64(entry.Cadence), Phase: int64(entry.Phase)})
	}
	if a.d.name == "materials" {
		in.Resume = a.checkpoints[checkpoint]
		in.Checkpoints = nil
		_, e = runtime.RunLabWithInputs(data, a.report.DurationTicks, now, in, func(s *world.State, _ []contracts.WorldEvent) error {
			if s.Tick == checkpoint {
				p := a.d.sites[0]
				g := s.LabGroundAt(cellAt(p.at))
				if g.Nutrients != a.samples[checkpoint].Sites[p.name].Ground.Nutrients {
					a.fail(s.Tick, "restored_nutrients", "available nutrients changed on restore")
				}
			}
			if s.Tick == a.report.DurationTicks {
				h, e := s.Hash()
				if e != nil {
					return e
				}
				if contracts.LabDigest(h) != a.report.FinalHash {
					a.fail(s.Tick, "restored_hash", "continuation differs after nutrient depletion")
				}
			}
			return nil
		})
		if e != nil {
			return e
		}
	}
	return nil
}
func (a *trial) publish() error {
	raw, e := contracts.Encode(a.report)
	if e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(a.dir, "report.json"), append(raw, '\n'), 0644); e != nil {
		return e
	}
	return publishSummary(filepath.Join(a.dir, "measurements.json"), map[string]any{
		"eventDigest": hex.EncodeToString(a.events.Sum(nil)), "completedCommands": a.actions,
		"firstTicks": a.first, "metrics": a.stats, "peakFiniteMl": a.peakFinite,
		"peakInundatedM2": float64(a.peakArea) / 4, "peakWaitTicks": a.peakWait,
		"finalResidualUl": a.samples[a.report.DurationTicks].Budget.ResidualUL,
	})
}
func (a *trial) require(t contracts.Tick, ok bool, rule, detail string) {
	if !ok {
		a.fail(t, rule, "%s", detail)
	}
}

// Check the command itself. Rain can flood the section even if another
// action completed on schedule and the channel bank is still intact.
func (a *trial) checkChannelCut() *contracts.LabFailure {
	flow, flooded := a.first["section_inundated"]
	commands := a.report.Commands
	if len(commands) == 1 && len(a.actions) == 1 {
		cmd := commands[0]
		dig := cmd.Command.Action.DigParams
		completed := a.actions[cmd.Command.CommandID]
		if cmd.SubmitTick == 1 && dig != nil && dig.Cell == (contracts.BlockPos{X: 15, Y: 4, Z: 7}) &&
			completed == 21 && flooded && flow > completed && flow <= a.d.duration {
			return nil
		}
	}
	water := "no flow"
	if flooded {
		water = fmt.Sprintf("first flow tick %d", flow)
	}
	observed := fmt.Sprintf("%d completed actions, %s", len(a.actions), water)
	if len(commands) == 1 {
		cmd := commands[0]
		action := cmd.Command.Action.Kind()
		if dig := cmd.Command.Action.DigParams; dig != nil {
			action += fmt.Sprintf(" (%d,%d,%d)", dig.Cell.X, dig.Cell.Y, dig.Cell.Z)
		}
		observed += fmt.Sprintf(", %s submitted at tick %d", action, cmd.SubmitTick)
	} else if len(commands) > 1 {
		observed += fmt.Sprintf(", %d commands submitted", len(commands))
	}
	return &contracts.LabFailure{Rule: "channel_cut", Tick: a.d.duration, Observed: observed, Limit: "legal dig must precede downstream flow"}
}

func (a *trial) evaluate() {
	end := a.d.duration
	last, opening := a.samples[end], a.samples[0]
	b := last.Budget
	for _, cmd := range a.report.Commands {
		if _, ok := a.actions[cmd.Command.CommandID]; !ok {
			a.fail(min(end, cmd.Command.ExpiresAtTick), "action_completion", "missing completion of %s", cmd.Command.CommandID)
		}
	}
	a.require(end, a.peakWait <= a.soilEvery, "bounded_wait", "funded pool waited longer than one soil interval")
	switch a.d.name {
	case "pulse":
		pulse := a.samples[36000].Budget
		a.require(36000,
			pulse.AdmittedRainML == 512*250*40 &&
				pulse.ExcludedRainML == 0 &&
				pulse.SoilML > opening.Budget.SoilML &&
				pulse.RunoffML > 0 &&
				pulse.FiniteML > 0,
			"rain_pulse", "40 mm over 128 m² must feed soil, runoff and finite water")
		a.require(end,
			b.FiniteML+b.FilmML+b.TransitML == 0 &&
				b.SoilEvaporationML > pulse.SoilEvaporationML &&
				b.AdmittedRainML == pulse.AdmittedRainML &&
				b.InfiltrationML == pulse.InfiltrationML &&
				pulse.FiniteML+pulse.FilmML+pulse.TransitML == (b.FilmEvaporationML-pulse.FilmEvaporationML)+(b.OpenEvaporationML-pulse.OpenEvaporationML),
			"dry_down", "open and film evaporation must account for every mL after the storm")
	case "flood":
		saddleAt, saddle := a.first["saddle_inundated"]
		dampAt, damp := a.first["bank_damp_uptake"]
		flood := a.samples[18000]
		stone := flood.Sites["stone"].Ground
		bank := last.Sites["bank"].Ground
		seep := opening.Sites["seep"].Ground
		a.require(0, seep.Status == "ok" && seep.HasSoil && seep.WaterML == 0 && seep.WaterRemainderUL == 0,
			"dry_outlet", "the outlet must start with a measured dry soil bed")
		discharge := a.samples[87000]
		localFilm := discharge.Sites["seep"].Ground.FilmML
		a.require(87000, localFilm > 0 && localFilm == discharge.Budget.SeepageML,
			"groundwater_outlet", "first groundwater discharge must appear as film on the initially dry downstream bed")
		a.require(18000,
			saddle && saddleAt <= 18000 &&
				flood.Inundated > opening.Inundated &&
				stone.Wet &&
				!stone.HasSoil,
			"flood_saddle", "spill must wet the stone saddle and inundate new ground")
		a.require(end,
			damp && dampAt <= end &&
				bank.Status == "ok" && bank.HasSoil && !bank.Wet &&
				bank.WaterML == 0 && bank.WaterRemainderUL == 0 &&
				b.SeepageML > 0 &&
				last.Sites["seep"].Ground.WaterML > 0 &&
				last.Inundated < flood.Inundated,
			"receded_bank", "expected contact loss, subsequent root uptake, drying and discharge into the sheltered outlet")
	case "wetland":
		if a.report.Experiment.Arm == "control" {
			initial := opening.Sites["pond"].Ground
			a.require(0, initial.Status == "ok" && initial.Body != "", "initial_pond", "the draining pond must start with water")
			dry := a.samples[wetlandDryEnd]
			v := dry.Sites["pond"].Ground
			a.require(wetlandDryEnd, v.Status == "ok" && v.Body == "" && dry.Budget.FiniteML == 0,
				"empty_pond", "draining pond must lose its final cell on a known bed")
			a.require(end,
				last.Sites["pond"].Ground.Body != "" &&
					last.Sites["pond"].Ground.Body != initial.Body,
				"new_pool", "empty site must refill under a new body")
		}
		if a.report.Experiment.Arm == "treatment" {
			if dip, ok := a.first["below_saturation"]; ok {
				a.fail(dip, "retaining_wetland", "recharged bed fell below saturation during the dry window")
			}
			a.require(wetlandDryEnd,
				a.samples[wetlandDryEnd].Budget.SeepageML > 0,
				"retaining_wetland", "recharged bed must remain saturated during the dry window")
		}
	case "building":
		low, high := "low", "raised"
		for _, t := range []contracts.Tick{41, 3000, 9000, end} {
			s := a.samples[t].Sites
			l, h := s[low], s[high]
			switch t {
			case 41:
				a.require(t, l.Access && h.Access, "built_approaches", "both legally built approaches must be accessible")
			case 3000:
				a.require(t,
					l.Ground.DepthMM > 0 &&
						l.Ground.DepthMM <= 500 &&
						l.Access &&
						h.Access,
					"shallow_access", "one foot cell may contain water")
			case 9000:
				a.require(t, l.Ground.DepthMM > 500 && !l.Access && h.Access, "deep_access", "flood must block only the low approach")
			default:
				a.require(t, l.Access && h.Access && l.Ground.DepthMM <= 500, "recovered_access", "both approaches must reopen")
			}
		}
	case "sites":
		damp, dry := "middle", "west"
		if a.report.Experiment.Arm == "treatment" {
			damp, dry = dry, damp
		}
		s := last.Sites
		a.require(end,
			s[damp].Root.ConditionPermille > s[dry].Root.ConditionPermille &&
				s[damp].Root.ConditionPermille > s["east"].Root.ConditionPermille &&
				s["east"].Ground.DepthMM >= 125,
			"plant_sites", "damp plant must fare best under matched fertility and light")
		middle, visible := a.first["middle_visible"]
		a.require(0, visible && middle == 0, "initial_visibility", "middle plot must be visible at tick zero")
		west, visible := a.first["west_visible"]
		if visible && west < 81 {
			a.fail(west, "doorway", "west plot visible before doorway opened")
		}
		a.require(81, visible && west == 81,
			"doorway", "west plot must be hidden by the wall and revealed when the doorway opens")
		_, far := a.first["east_visible"]
		a.require(end, !far, "reach", "outside reach the flooded plot must not have a detailed soil band")
		_, ok := a.first["choose_"+damp]
		a.require(end, ok, "visible_choice", "selector did not observe the damp plot within reach")
	case "irrigation":
		if a.report.Experiment.Arm == "treatment" {
			// A rejected command may already be the trial's first violation.
			// Keep the requested diagnostic independent of that ordering.
			a.channelFailure = a.checkChannelCut()
			if f := a.channelFailure; f != nil {
				a.fail(f.Tick, f.Rule, "%s", f.Limit)
			}
		} else {
			_, flow := a.first["section_inundated"]
			a.require(end, len(a.actions) == 0 && !flow, "intact_bank", "the control must keep surface flow behind the bank")
		}
	case "seams":
		_, wet := a.first["section_inundated"]
		a.require(end,
			wet &&
				a.first["section_inundated"] >= 18021 &&
				last.Sites["section"].Ground.WaterML > 0,
			"seam_opening", "the sealed section must first receive water after a legal cut")
	case "island", "basins":
		a.require(end,
			a.report.Seed == 20261207 &&
				len(a.report.Rain) == 0 &&
				len(a.report.Commands) == 0,
			"seasonal_inputs", "seasonal comparisons require the unforced installed seed")
	}
}

func compareArms(c, t *trial) {
	end := c.d.duration
	ctrl, tr := c.samples[end], t.samples[end]
	same := slices.Equal(c.report.Rain, t.report.Rain) && c.report.Seed == t.report.Seed && c.report.Clock == t.report.Clock && c.report.DurationTicks == t.report.DurationTicks
	t.require(0, same, "matched_inputs", "seed, rain, clock and duration must match")
	switch c.d.name {
	case "irrigation":
		a, b := ctrl.Sites["plant"], tr.Sites["plant"]
		t.require(end,
			c.report.BundleID == t.report.BundleID &&
				tr.Budget.InfiltrationML > ctrl.Budget.InfiltrationML &&
				b.Ground.WaterML > a.Ground.WaterML &&
				b.WaterUptakeML > a.WaterUptakeML &&
				b.Root.ConditionPermille > a.Root.ConditionPermille,
			"irrigated_plant", "channel must increase infiltration, downstream moisture, root uptake and plant condition")
	case "materials":
		a, b := ctrl.Sites["garden"], tr.Sites["garden"]
		t.require(end,
			tr.Budget.CompostNutrients == 25 &&
				ctrl.Budget.CompostNutrients == 0 &&
				b.NutrientsTaken > a.NutrientsTaken &&
				b.Root.ConditionPermille > a.Root.ConditionPermille &&
				tr.Budget.DrainageML > 0 &&
				tr.Sites["peat"].Ground.WaterML > tr.Sites["gravel"].Ground.WaterML,
			"compost_dose", "one compost dose must improve nutrient uptake and condition; peat must retain more water than gravel")
	case "cover":
		before, roof := t.samples[41].Sites["garden"].Ground, t.samples[61].Sites["garden"].Ground
		t.require(61,
			before.RainReceiver &&
				!roof.RainReceiver &&
				before.WaterML == roof.WaterML &&
				before.WaterRemainderUL == roof.WaterRemainderUL,
			"roof_placement", "physical cover must change the rain receiver while preserving soil water")
		a, b := c.samples[18000].Sites, t.samples[18000].Sites
		t.require(18000,
			b["garden"].Ground.LightPermille == 0 &&
				a["garden"].Ground.LightPermille > 0 &&
				b["garden"].Ground.WaterML < a["garden"].Ground.WaterML &&
				b["garden"].Root.WaterRequestedML < a["garden"].Root.WaterRequestedML &&
				b["section"].Ground.DepthMM > 0,
			"cover", "roof must intercept rain and light; water must move below the dry deck")
		for _, arm := range []*trial{c, t} {
			covered := arm.samples[18000].Sites
			deck, below := covered["deck"].Ground, covered["section"].Ground
			arm.require(18000, deck.Status == "ok" && deck.Material == "plank" && !deck.Wet && deck.DepthMM == 0 && below.DepthMM > 0,
				"deck", "known dry plank must span a flooded section")
			open := arm.samples[42021].Sites
			arm.require(42021, open["deck"].Ground.Status == "unknown" && open["section"].Ground.Status == "ok" &&
				open["section"].Ground.DepthMM > 0 && open["section"].Ground.LightPermille > below.LightPermille,
				"deck_removed", "removing the plank must expose the still-flooded channel")
		}
		entity := b["entity"].Ground
		t.require(18000,
			entity.RainReceiver &&
				entity.LightPermille > 0 &&
				entity.WaterML > t.samples[0].Sites["entity"].Ground.WaterML,
			"entity_cover", "structure entity alone must leave its supporting ground exposed to actual rain")
		t.require(39000,
			t.samples[39000].Sites["garden"].Ground.LightPermille == c.samples[39000].Sites["garden"].Ground.LightPermille &&
				t.samples[39000].Sites["garden"].Root.WaterUptakeML > 0,
			"roof_removed", "light and root activity must return after removal")
	case "heat":
		a, b := c.samples[39000].Sites["garden"], t.samples[39000].Sites["garden"]
		t.require(39000,
			a.Ground.Material == b.Ground.Material &&
				a.Ground.WaterML == b.Ground.WaterML &&
				a.Ground.WaterRemainderUL == b.Ground.WaterRemainderUL &&
				a.Ground.LightPermille == b.Ground.LightPermille &&
				a.Ground.TempDeciC > b.Ground.TempDeciC &&
				a.Root.WaterUptakeML > b.Root.WaterUptakeML,
			"thermal_memory", "matched exposed beds must retain different temperatures and root responses")
		f, g := ctrl.Sites["garden"], tr.Sites["garden"]
		t.require(end,
			abs64(f.Ground.TempDeciC-g.Ground.TempDeciC) <= 1 &&
				f.Root.WaterRequestedML == g.Root.WaterRequestedML,
			"heat_convergence", "warmed beds must converge to within 0.1 C and equal demand")
		v, w := c.samples[36000].Sites, c.samples[0].Sites
		t.require(36000,
			v["dry"].Ground.TempDeciC-w["dry"].Ground.TempDeciC > v["wet"].Ground.TempDeciC-w["wet"].Ground.TempDeciC,
			"thermal_lag", "wet comparison bed must warm more slowly")
	case "seams":
		for _, tick := range ticksFor(c.d, end) {
			a, b := c.samples[tick], t.samples[tick]
			g, h := a.Sites["section"].Ground, b.Sites["section"].Ground
			t.require(tick,
				g.Status == "ok" && h.Status == "ok" &&
					g.FieldSample == h.FieldSample &&
					g.Material == h.Material &&
					g.Wet == h.Wet &&
					a.Budget == b.Budget,
				"translated_seam", "equivalent translated samples and all transfers must match")
		}
	}
}
func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// Exercise the physical volume edges beside the translated channel. Each
// layout gets its own identity, kernel, budget, CSVs and validated report.
func measureBoundaries(out string, parent *trial) error {
	for _, name := range []string{"hollow", "coast", "basins"} {
		d := design{name: "seams_" + name, duration: 36000, compare: []contracts.Tick{3000, 18000}}
		switch name {
		case "hollow":
			d.sites = []probe{site("bottom", 16, 3, 8, "")}
		case "coast":
			d.sites = []probe{site("shore", 27, 4, 7, ""), site("sea", 28, 3, 7, "")}
		case "basins":
			d.compare = append(d.compare, 5)
			d.sites = []probe{site("west", 15, 4, 4, ""), site("east", 35, 4, 4, "")}
		}
		data, e := loadLayout(name)
		if e != nil {
			return e
		}
		in := runtime.LabInputs{}
		rate := int64(40)
		if name == "coast" {
			rate = 160
		}
		forceRain(&in, 0, d.duration, rate)
		dir := filepath.Join(out, name)
		if e = os.Mkdir(dir, 0755); e != nil {
			return e
		}
		a := newTrial(d, "", data, in, d.duration, 3000, dir)
		if e = a.run(data, in); e != nil {
			return e
		}
		b := a.samples[d.duration]
		w := b.Budget
		switch name {
		case "hollow":
			a.require(d.duration,
				w.OpeningFiniteML == 0 &&
					w.FiniteML > 0 &&
					w.LiquidToSeaML == 0 &&
					w.SpringOutML == 0,
				"inland", "closed inland catchment must form its own finite pool")
		case "coast":
			a.require(d.duration,
				b.Sites["sea"].Ground.Body == "wb_tide" &&
					w.ExcludedRainML > 0 &&
					w.LiquidToSeaML+w.GroundwaterToSeaML > 0,
				"coast", "actual sea must exclude direct rain and receive boundary outflow")
		case "basins":
			a.require(d.duration,
				a.samples[5].Budget.SpringOutML == 10000 &&
					b.Sites["west"].Ground.Body != "" &&
					b.Sites["east"].Ground.Body != "" &&
					b.Sites["west"].Ground.Body != b.Sites["east"].Ground.Body,
				"two_sources", "two separate spring hollows must both fill")
		}
		if e = a.publish(); e != nil {
			return e
		}
		if v := a.report.FirstViolation; v != nil {
			parent.fail(v.Tick, v.Invariant, "%s: %s", name, v.Detail)
		}
	}
	return nil
}

// One isolated zone per material receives the same storm on the same
// terrain. Whole-world infiltration and drainage therefore measure just
// that material, without attributing a shared patch reserve three times.
func measureMaterials(out string, parent *trial) error {
	stocks := map[string]world.WaterBudget{}
	for _, slug := range []contracts.BlockMaterialSlug{"loam", "peat", "gravel"} {
		l, e := materialCatchment(slug)
		if e != nil {
			return e
		}
		d := design{name: "materials_" + string(slug), duration: 144000, compare: []contracts.Tick{36000, 72000}, sites: []probe{site("bed", 6, 3, 6, "")}}
		data, e := l.build()
		if e != nil {
			return e
		}
		var in runtime.LabInputs
		forceRain(&in, 0, 72000, 40)
		forceRain(&in, 72000, d.duration, 0)
		dir := filepath.Join(out, string(slug))
		if e = os.Mkdir(dir, 0755); e != nil {
			return e
		}
		a := newTrial(d, "", data, in, d.duration, 3000, dir)
		if e = a.run(data, in); e != nil {
			return e
		}
		b := a.samples[d.duration].Budget
		stocks[string(slug)] = b
		if e = a.publish(); e != nil {
			return e
		}
		if v := a.report.FirstViolation; v != nil {
			parent.fail(v.Tick, v.Invariant, "%s: %s", slug, v.Detail)
		}
		parent.stats[string(slug)+"RetainedMl"] = b.SoilML
		parent.stats[string(slug)+"RechargeMl"] = b.DrainageML
	}
	peat, loam, gravel := stocks["peat"], stocks["loam"], stocks["gravel"]
	parent.require(144000,
		peat.SoilML > gravel.SoilML &&
			loam.SoilML > gravel.SoilML &&
			gravel.DrainageML > loam.DrainageML &&
			loam.DrainageML > peat.DrainageML,
		"material_response", "identical catchments must retain and recharge according to their soil profiles")
	return nil
}
