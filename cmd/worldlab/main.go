// Command worldlab runs isolated headless experiments against the installed
// laws. It takes all paths explicitly and never opens an operator store.
package main

import (
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		if len(os.Args) > 1 && slices.Contains([]string{"record", "replay", "fork", "compare", "suite"}, os.Args[1]) && !errors.Is(err, errUnmet) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

// Both reports and streams must represent simulated milliseconds exactly.
func labTickLimit(clock contracts.ClockRules) contracts.Tick {
	return contracts.Tick((1<<53 - 1) / clock.StepMillis)
}

func run(args []string, progress io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "record", "replay", "fork", "compare":
			return runExperiment(args, progress)
		case "suite":
			return runSuite(args[1:], progress)
		}
	}
	if len(args) > 0 && (args[0] == "workshop" || args[0] == "verify-workshop") {
		return runWorkshop(args, progress)
	}
	if len(args) > 0 && (args[0] == "home" || args[0] == "verify-home") {
		return runHome(args, progress)
	}
	if len(args) > 0 && (args[0] == "life" || args[0] == "verify-life") {
		return lifeCommand(args[1:], progress, args[0] == "verify-life")
	}
	if len(args) > 0 && args[0] == "questions" {
		return questionsCommand(args[1:], progress)
	}
	if len(args) > 0 && args[0] == "geology" {
		return runGeology(args[1:], progress)
	}
	if len(args) > 0 && args[0] == "verify-vegetation" {
		f := flag.NewFlagSet("verify-vegetation", flag.ContinueOnError)
		f.SetOutput(progress)
		dir := f.String("out", "", "run directory")
		csvPath := f.String("csv", "", "optional new file for independently checked daily metrics")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		if *dir == "" || f.NArg() != 0 {
			return errors.New("verify-vegetation requires -out DIR")
		}
		if *csvPath == "" {
			return verifyVegetation(*dir)
		}
		return writeVerification(*dir, *csvPath)
	}
	if len(args) > 0 && args[0] == "vegetation" {
		return runVegetation(args[1:], progress)
	}
	if len(args) > 0 && args[0] == "verify-seasons" {
		return runVerifySeasons(args[1:], progress)
	}
	if len(args) > 0 && args[0] == "verify-island" {
		return runVerifyIsland(args[1:], progress)
	}
	if len(args) > 0 && args[0] == "hydrology" {
		return runHydrology(args[1:], progress)
	}
	if len(args) > 0 && args[0] == "traps" {
		return runTraps(args[1:], progress)
	}
	if len(args) > 0 && args[0] == "climate" {
		return runClimate(args[1:], progress)
	}
	if len(args) > 0 && args[0] == "season-probe" {
		return runSeasonProbe(args[1:], progress)
	}
	if len(args) > 0 && args[0] == "view" {
		return view(args[1:], progress)
	}
	if len(args) < 1 || args[0] != "weather" {
		return errors.New("usage: worldlab record|replay|fork|compare|suite -h | worldlab workshop -seed 20261207 -commands FILE -out DIR | worldlab verify-workshop -out DIR [-window N] | worldlab home -survey -seed 20261207 -out DIR | worldlab home -seed 20261207 -commands FILE -out DIR | worldlab verify-home -out DIR [-window N] | worldlab life -seed N -hours N -out DIR | worldlab verify-life -out DIR | worldlab geology -case prospect|gather|crops|scarcity|ecology -seed N | worldlab verify-vegetation -out DIR | worldlab vegetation -case NAME -seed N -out DIR | worldlab hydrology -case NAME -out DIR | worldlab traps -world DIR|-case NAME | worldlab climate -world DIR -seed N -years N -out FILE | worldlab season-probe -case seasons -seed N -days N -out FILE [-gates FILE] | worldlab verify-seasons -out DIR [-repeat DIR2] | worldlab verify-island -out DIR [-repeat DIR2] | worldlab view | worldlab weather -ticks N -sample-every N -csv FILE -summary FILE")
	}
	f := flag.NewFlagSet("weather", flag.ContinueOnError)
	f.SetOutput(progress)
	ticks := f.Int64("ticks", 100000, "number of fixed simulation ticks")
	period := f.Int64("sample-every", 3000, "CSV sample period in ticks (also samples start and end)")
	progressEvery := f.Int64("progress-every", 100000, "progress period in ticks on stderr (0 disables)")
	worldDir := f.String("world", "worlds/island", "installed world directory")
	assets := f.String("assets", "assets/runtime", "installed asset directory")
	csvPath := f.String("csv", "weather.csv", "new file for regional samples")
	summaryPath := f.String("summary", "weather.json", "new file for the completed run summary")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 || *ticks < 0 || *period <= 0 || *progressEvery < 0 {
		return errors.New("weather requires nonnegative tick and progress limits and a positive sample period")
	}
	data, err := weatherWorld(*worldDir, *assets)
	if err != nil {
		return err
	}
	if contracts.Tick(*ticks) > labTickLimit(data.Manifest.Clock) {
		return errors.New("weather tick limit exceeds the simulated millisecond range")
	}

	samples, err := os.OpenFile(*csvPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return err
	}
	// Check after opening the CSV so aliases for the same new path also
	// conflict. Before simulation the empty file can be rolled back.
	if err := checkSummaryPath(*summaryPath); err != nil {
		return errors.Join(err, samples.Close(), os.Remove(*csvPath))
	}
	lab := weatherExperiment{
		ticks: contracts.Tick(*ticks), period: contracts.Tick(*period), progressEvery: contracts.Tick(*progressEvery),
		writer: csv.NewWriter(samples), progress: progress, start: time.Now(),
	}
	report, runErr := lab.measure(data)
	if err := errors.Join(runErr, samples.Close()); err != nil {
		return err
	}
	return publishSummary(*summaryPath, report)
}

func weatherWorld(worldDir, assets string) (runtime.WorldData, error) {
	data, err := runtime.LoadLabWorld(worldDir, assets)
	if err != nil {
		return runtime.WorldData{}, err
	}
	// Preserve every installed entity but the creature and the animals, which
	// change nothing in a climate (ADR 0027).
	data.Entities = slices.DeleteFunc(data.Entities, func(e contracts.Entity) bool {
		return e.Kind == contracts.EntityKindCreature || e.Kind == contracts.EntityKindAnimal
	})
	return data, nil
}

func checkSummaryPath(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return &os.PathError{Op: "create summary", Path: path, Err: os.ErrExist}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(path)
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("summary directory %s is not a directory", dir)
	}
	return nil
}

// Publish only a fully written and closed summary. A hard link in the same
// directory appears atomically and refuses to replace a competing output.
func publishSummary(path string, report map[string]any) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".worldlab-summary-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.Remove(tmp.Name())) }()
	err = json.MarshalWrite(tmp, report, json.Deterministic(true))
	if err == nil {
		_, err = tmp.WriteString("\n")
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Link(tmp.Name(), path)
}

func (lab *weatherExperiment) measure(data runtime.WorldData) (map[string]any, error) {
	if err := lab.writer.Write([]string{"tick", "simMillis", "region", "dayFraction", "yearFraction", "clearDaylight", "daylight", "temperatureC", "humidityPct", "rainMmPerHour", "cloudCover", "windMPS", "condition", "springOut", "seaIn", "seaOut", "inputIn"}); err != nil {
		return nil, err
	}
	// Identical input ticks have identical wall stamps across lab invocations.
	schedule, err := runtime.RunLab(data, lab.ticks, func() time.Time { return time.Unix(0, 0) }, lab.observe)
	if err != nil {
		return nil, err
	}
	elapsed := time.Since(lab.start).Seconds()
	report := lab.result
	report["seed"], report["bundle"] = data.Manifest.Seed, data.Bundle.ID()
	report["clock"], report["climate"] = data.Manifest.Clock, data.Manifest.Climate
	report["schedule"], report["initialEntities"] = schedule, len(data.Entities)
	report["elapsedSeconds"], report["ticksPerSecond"] = elapsed, float64(lab.ticks)/elapsed
	return report, nil
}

type weatherExperiment struct {
	ticks, period, progressEvery contracts.Tick
	writer                       *csv.Writer
	progress                     io.Writer
	start                        time.Time
	initialLiters                int64
	result                       map[string]any
}

func (lab *weatherExperiment) observe(s *world.State, _ []contracts.WorldEvent) error {
	if s.Tick%lab.period == 0 || s.Tick == lab.ticks {
		// The finite ledger includes both directions of liquid/field
		// transfer. The combined balance counts each external source
		// and sink once, including natural rain on dry ground.
		if err := s.CheckFieldBalances(); err != nil {
			return fmt.Errorf("weather: tick %d: %w", s.Tick, err)
		}
		if err := writeSample(lab.writer, s); err != nil {
			return err
		}
		lab.writer.Flush()
		if err := lab.writer.Error(); err != nil {
			return err
		}
	}
	if lab.progressEvery > 0 && s.Tick > 0 && (s.Tick%lab.progressEvery == 0 || s.Tick == lab.ticks) {
		elapsed := time.Since(lab.start)
		if _, err := fmt.Fprintf(lab.progress, "tick=%d total=%d elapsed=%s ticksPerSecond=%.0f events=%d inputLiters=%d\n",
			s.Tick, lab.ticks, elapsed.Round(time.Millisecond), float64(s.Tick)/elapsed.Seconds(), s.DurableCursor(), s.LiquidLedger("water").InputIn); err != nil {
			return err
		}
	}
	if s.Tick == 0 {
		lab.initialLiters = s.FiniteLiquidLiters("water")
	}
	if s.Tick != lab.ticks {
		return nil
	}
	finalLiters := s.FiniteLiquidLiters("water")
	ledger := s.LiquidLedger("water")
	budget := s.WaterBudget()
	hash, err := s.Hash()
	if err != nil {
		return err
	}
	lab.result = map[string]any{
		"ticks": s.Tick, "sampleEveryTicks": lab.period, "events": s.DurableCursor(), "waterLedger": ledger,
		"admittedRainMl": budget.AdmittedRainML, "excludedRainMl": budget.ExcludedRainML,
		"waterResidualMl": budget.ResidualML, "waterResidualUl": budget.ResidualUL,
		"initialFiniteLiters": lab.initialLiters, "finalFiniteLiters": finalLiters, "finalHash": hash,
		"checkpointCount": 0, "storeBytes": 0,
	}
	return nil
}

func writeSample(w *csv.Writer, s *world.State) error {
	sky := s.CelestialAt(s.Tick)
	number := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	ledger := s.LiquidLedger("water")
	for _, region := range contracts.WeatherRegionValues {
		env, ok := s.EnvironmentForRegion(region)
		if !ok || env.SeasonalCondition == nil {
			return fmt.Errorf("weather: missing sample for %s", region)
		}
		values := make(map[contracts.EnvironmentVariable]float64, len(env.Variables))
		for _, v := range env.Variables {
			values[v.Variable] = v.Value
		}
		row := []string{strconv.FormatInt(int64(s.Tick), 10), strconv.FormatInt(int64(s.SimMillis()), 10), string(region),
			number(sky.DayFraction), number(sky.YearFraction), number(float64(sky.ClearDaylightPermille) / 1000), number(env.Daylight)}
		for _, key := range []contracts.EnvironmentVariable{contracts.EnvironmentVariableAirTemperature, contracts.EnvironmentVariableHumidity,
			contracts.EnvironmentVariablePrecipitationRate, contracts.EnvironmentVariableCloudCover, contracts.EnvironmentVariableWindSpeed} {
			v, ok := values[key]
			if !ok {
				return fmt.Errorf("weather: missing %s for %s", key, region)
			}
			row = append(row, number(v))
		}
		row = append(row, string(*env.SeasonalCondition), strconv.FormatInt(ledger.SpringOut, 10), strconv.FormatInt(ledger.SeaIn, 10), strconv.FormatInt(ledger.SeaOut, 10), strconv.FormatInt(ledger.InputIn, 10))
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return nil
}
