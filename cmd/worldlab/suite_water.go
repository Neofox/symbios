package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

func waterChecks() []suiteCase {
	rows := []suiteCase{{c.LabRunKey{Family: "weather", CaseID: "island", Arm: "single", Seed: 20261207}, seasonalTicks, "weather/island", []string{"two years", "regional seasons", "clouds", "rain", "balance", "repeat", "restore"}}}
	for _, name := range []string{"pulse", "flood", "wetland", "heat", "materials", "cover", "irrigation", "sites", "building", "seams", "island", "basins"} {
		d, _ := hydrologyCase(name)
		seed := int64(20261211)
		if name == "island" || name == "basins" {
			seed = 20261207
		}
		for _, arm := range arms(d) {
			key := c.LabRunKey{Family: "hydrology", CaseID: name, Arm: wireArm(arm), Seed: seed}
			rows = append(rows, suiteCase{key, d.duration, "water/" + name + "/" + key.Arm, []string{"native gate", "balance", "repeat", "restore", "sampling"}})
		}
	}
	return rows
}

type climateWindow struct {
	n, sun int
	temp   float64
}
type weatherCheck struct {
	seasons           [2][4][4]climateWindow
	clouds, rain      [2][4]bool
	admitted          [2]bool
	last, lastField   int64
	fractional, storm bool
}

// Use the actual island calendar, including the six-hour opening offset.
// Windows cover two complete 60-day traversals and include the end in the ledger only.
func (k *weatherCheck) observe(s *world.State, _ []c.WorldEvent) error {
	if s.Tick == 54000 {
		for _, region := range s.LabRegions() {
			if region.ID == c.WeatherRegionSoutheast && region.RainRemainder > 0 && region.RainRemainder < 3600000 {
				k.fractional = true
			}
		}
	}
	if s.Tick == 54250 {
		budget := s.WaterBudget()
		k.storm = k.fractional && budget.AdmittedRainML > k.last && budget.OtherInputsML == 0
	}
	if s.Tick%3000 != 0 {
		return nil
	}
	if err := s.CheckFieldBalances(); err != nil {
		return err
	}
	if s.Tick == seasonalTicks {
		return nil
	}
	year := int(s.Tick / (60 * gardenDay))
	if year >= 2 {
		return fmt.Errorf("weather exceeded two years")
	}
	sky := s.CelestialAt(s.Tick)
	season := int(sky.YearFraction*4) % 4
	for i, region := range c.WeatherRegionValues {
		env, ok := s.EnvironmentForRegion(region)
		if !ok {
			return fmt.Errorf("missing %s at %d", region, s.Tick)
		}
		w := &k.seasons[year][i][season]
		if sky.ClearDaylightPermille > 0 {
			w.sun++
			if float64(env.Daylight)*1000 < float64(sky.ClearDaylightPermille) {
				k.clouds[year][i] = true
			}
		}
		for _, v := range env.Variables {
			switch v.Variable {
			case c.EnvironmentVariableAirTemperature:
				w.temp += v.Value
				w.n++
			case c.EnvironmentVariablePrecipitationRate:
				if v.Value > 0 {
					k.rain[year][i] = true
				}
			}
		}
	}
	budget := s.WaterBudget()
	if budget.AdmittedRainML > k.last && budget.FieldInML > k.lastField {
		k.admitted[year] = true
	}
	k.last, k.lastField = budget.AdmittedRainML, budget.FieldInML
	return nil
}

func (k *weatherCheck) judge(row *c.LabSuiteRow) {
	if !k.storm {
		failed(row, c.LabFailure{Rule: "storm", Tick: 54250, StartTick: new(c.Tick(54000)), Observed: fmt.Sprintf("fractional rain %t, admitted pulse %t", k.fractional, k.storm), Limit: "fractional southeast credit followed by admitted rain"})
	}
	for year, regions := range k.seasons {
		for i, windows := range regions {
			summer, winter := windows[1], windows[3]
			ok := k.admitted[year] && k.rain[year][i] && k.clouds[year][i]
			for _, w := range windows {
				ok = ok && w.n == int(15*gardenDay/3000)
			}
			if !ok || summer.temp <= winter.temp || summer.sun <= winter.sun {
				failed(row, c.LabFailure{Rule: "regional_seasons", Observed: fmt.Sprintf("%s year %d: temperatures summed %.2f/%.2f, sunlit samples %d/%d, complete with rain, transfers and clouds %t", c.WeatherRegionValues[i], year+1, summer.temp, winter.temp, summer.sun, winter.sun, ok), Limit: "complete seasons, summer warmer and longer than winter, precipitation, finite inflow and cloud attenuation", Tick: c.Tick(year+1) * 60 * gardenDay})
			}
		}
	}
}

type controlTrial struct {
	row   *c.LabSuiteRow
	trial *trial
}

func (s *suiteRunner) water(row *c.LabSuiteRow, prior *controlTrial) (c.LabRun, error) {
	p, err := buildRun(row.Key)
	if err != nil {
		return c.LabRun{}, err
	}
	var weather weatherCheck
	var a *trial
	if p.key.Family == "weather" {
		p.observe = weather.observe
	} else {
		p.trial = &a
	}
	dir := s.path(row)
	index, err := recordRun(p, dir)
	if err != nil {
		return index, err
	}
	repeat := filepath.Join(s.root, "repeat", row.Directory)
	if err = os.MkdirAll(filepath.Dir(repeat), 0700); err != nil {
		return index, err
	}
	if err = replayRun(dir, repeat); err != nil {
		return index, err
	}
	row.Reproducibility = "passed"
	if p.key.Family == "weather" {
		weather.judge(row)
		return index, nil
	}
	a.evaluate()
	aux := filepath.Join(s.root, "native", p.key.CaseID)
	if err = os.MkdirAll(aux, 0700); err != nil {
		return index, err
	}
	switch p.key.CaseID {
	case "materials":
		if p.key.Arm == "control" {
			err = measureMaterials(aux, a)
		}
	case "seams":
		if p.key.Arm == "control" {
			err = measureBoundaries(aux, a)
		}
	}
	if err != nil {
		return index, err
	}
	if p.key.Arm == "control" {
		*prior = controlTrial{row, a}
	}
	if p.key.Arm == "treatment" {
		if prior.trial == nil || prior.trial.d.name != p.key.CaseID {
			return index, errors.New("missing matched control")
		}
		compareArms(prior.trial, a)
		// Some paired criteria (notably the deck) judge both arms.
		prior.row.Failures = []c.LabFailure{}
		copyViolation(prior.row, prior.trial)
		*prior = controlTrial{}
	}
	copyViolation(row, a)
	// The repeat proves 3,000. A native pass at 6,000 must preserve events too.
	return index, checkSampling(p, a, index, filepath.Join(aux, "sample-"+p.key.Arm))
}
func checkSampling(p runPlan, a *trial, index c.LabRun, dir string) error {
	d, err := hydrologyCase(p.key.CaseID)
	if err != nil {
		return err
	}
	alt := newTrial(d, p.key.Arm, p.data, p.in, p.end, 6000, dir)
	alt.compressTables = true
	if err = os.Mkdir(alt.dir, 0700); err != nil {
		return err
	}
	if err = alt.run(p.data, p.in); err != nil {
		return err
	}
	if alt.report.FinalHash != index.Checkpoints[len(index.Checkpoints)-1].Hash || hex.EncodeToString(alt.events.Sum(nil)) != hex.EncodeToString(a.events.Sum(nil)) {
		return errors.New("sampling changes the trajectory")
	}
	return nil
}
