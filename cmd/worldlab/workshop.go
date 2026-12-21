package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const workshopSeed = 20261207

// The scripted trials of the workshop family, by case: the W6 workshop and
// the plan 6 home trip. Each case has its own frozen commands, scout and
// audit, and shares the recorder, checkpoints and verifier below.
var tripCommands = map[string]string{
	"workshop": "docs/superpowers/evidence/2026-12-15-w6/commands.jsonl",
	"home":     "docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl",
}

func runWorkshop(args []string, log io.Writer) error { return runTrip("workshop", args, log) }

// runTrip serves one case's three forms: TRIP -survey, TRIP -commands and
// verify-TRIP.
func runTrip(trip string, args []string, log io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("missing %s subcommand", trip)
	}
	verify := args[0] == "verify-"+trip
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	f.SetOutput(log)
	var dir, path string
	var seed uint64
	var window int
	var survey bool
	f.StringVar(&dir, "out", "", "private trial directory")
	if verify {
		f.IntVar(&window, "window", -1, "only replay this 1-based interval (partial)")
	} else {
		f.Uint64Var(&seed, "seed", 0, "installed island seed")
		f.BoolVar(&survey, "survey", false, "survey a fresh island and freeze commands")
		f.StringVar(&path, "commands", "", "ordered LabCommand JSONL")
	}
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 || dir == "" {
		return fmt.Errorf("%s requires -out DIR", trip)
	}
	if verify {
		partial := false
		f.Visit(func(v *flag.Flag) {
			if v.Name == "window" {
				partial = true
			}
		})
		if partial && window < 1 {
			return errors.New("window number must be positive")
		}
		r, err := readTrip(trip, dir)
		if err != nil {
			return err
		}
		if partial {
			sum, err := r.resume(window)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(log, "partial window %d (%d,%d] events=%s\n", window, r.ticks[window-1], r.ticks[window], sum)
			return err
		}
		a, err := r.run(false, log)
		if err != nil {
			return err
		}
		for i := 1; i < len(r.windows); i++ {
			if _, err := r.resume(i); err != nil {
				return fmt.Errorf("window %d: %w", i, err)
			}
		}
		if err := a.finish(); err != nil {
			return err
		}
		proof := "14 chains"
		if trip == "home" {
			proof = fmt.Sprintf("%d home milestones", len(homeMilestones))
		}
		_, err = fmt.Fprintf(log, "verified %s from spawn, %d windows, cursor=%d hash=%s\n", proof, len(r.windows)-1, a.ledger().Cursor, r.windows[len(r.windows)-1].hash)
		return err
	}
	if survey {
		if seed != workshopSeed || path != "" {
			return errors.New("survey requires -seed 20261207 and no command file")
		}
		d, err := loadLayout("island")
		if err != nil {
			return err
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		path = filepath.Join(dir, "commands.jsonl")
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		survey := surveyWorkshop
		if trip == "home" {
			survey = surveyHome
		}
		if err = errors.Join(survey(d, seed, file), file.Close()); err != nil {
			return err
		}
		r, err := prepareTrip(trip, path, dir)
		if err != nil {
			return err
		}
		var table bytes.Buffer
		for _, tick := range r.ticks {
			fmt.Fprintln(&table, tick)
		}
		if err = os.WriteFile(filepath.Join(dir, "boundaries.txt"), table.Bytes(), 0600); err != nil {
			return err
		}
		_, err = fmt.Fprintf(log, "surveyed %d commands, %d windows (unverified)\n", len(r.in.Commands), len(r.ticks)-1)
		return err
	}
	if seed != workshopSeed || path == "" {
		return fmt.Errorf("%s requires -seed 20261207 -commands FILE", trip)
	}
	r, err := prepareTrip(trip, path, dir)
	if err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	if _, err := r.run(true, log); err != nil {
		return err
	}
	_, err = fmt.Fprintf(log, "recorded %d commands through %d, %d windows, run=%s (unverified)\n", len(r.in.Commands), r.end, len(r.ticks)-1, r.in.RunDigest)
	return err
}

func workshopCommands(reader io.Reader) ([]c.LabCommand, error) {
	var commands []c.LabCommand
	scan := bufio.NewScanner(reader)
	for scan.Scan() {
		if len(commands) == 4096 {
			return nil, errors.New("more than 4096 commands")
		}
		e, err := c.Decode[c.LabCommand](scan.Bytes())
		if err != nil {
			return nil, fmt.Errorf("command %d: %w", len(commands)+1, err)
		}
		commands = append(commands, e)
	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	if len(commands) == 0 {
		return nil, errors.New("empty command list")
	}
	return commands, validateWorkshopLog(commands)
}

func validateWorkshopLog(commands []c.LabCommand) error {
	if len(commands) > 4096 {
		return errors.New("more than 4096 commands")
	}
	seen := map[c.CommandID]bool{}
	var previous c.Tick
	for _, e := range commands {
		cmd := e.Command
		if seen[cmd.CommandID] || e.SubmitTick <= previous || cmd.ObservedTick != e.SubmitTick-1 || cmd.CreatureID != islandWalker || cmd.WorldID != "wld_island" {
			return fmt.Errorf("duplicate, unordered or incorrectly observed command %s", cmd.CommandID)
		}
		previous = e.SubmitTick
		seen[cmd.CommandID] = true
	}
	return nil
}

type workshopRun struct {
	trip     string       // the case: workshop or home
	home     *homeOpening // the home audit's opening, derived once
	data     runtime.WorldData
	dir      string
	in       runtime.LabInputs
	end      c.Tick
	ticks    []c.Tick
	windows  []workshopWindow
	schedule []world.ScheduleEntry
	input    c.LabDigest
}

func prepareWorkshop(path, dir string) (*workshopRun, error) {
	return prepareTrip("workshop", path, dir)
}

func prepareTrip(trip, path, dir string) (*workshopRun, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	commands, err := workshopCommands(file)
	if err = errors.Join(err, file.Close()); err != nil {
		return nil, err
	}
	return prepareTripCommands(trip, commands, dir)
}

// A W7 fork can remove the entire suffix. The native workshop CLI still
// requires a nonempty script. Replay pins the parent's original end tick.
func prepareTripCommands(trip string, commands []c.LabCommand, dir string) (*workshopRun, error) {
	if _, ok := tripCommands[trip]; !ok {
		return nil, fmt.Errorf("unknown workshop case %q", trip)
	}
	d, err := loadLayout("island")
	if err != nil {
		return nil, err
	}
	var last c.Tick
	if len(commands) != 0 {
		last = commands[len(commands)-1].SubmitTick
	}
	if d.Manifest.Seed != workshopSeed || d.Manifest.Clock.StepMillis != 100 || last > labTickLimit(d.Manifest.Clock)-10 {
		return nil, errors.New("invalid workshop seed, clock or end tick")
	}
	r := &workshopRun{trip: trip, data: d, dir: dir, end: last + 10}
	r.in = runtime.LabInputs{Commands: commands, MeasureTransfers: true}
	r.schedule, err = runtime.RunLab(d, 0, vegetationNow, func(*world.State, []c.WorldEvent) error { return nil })
	if err != nil {
		return nil, err
	}
	identity := []any{d.Bundle.ID(), d.Manifest.Seed, d.Manifest.Clock, r.schedule, r.end, nil, commands, r.in.Rain, r.in.MeasureTransfers}
	if trip == "home" {
		r.ticks = homeBoundaries(commands, r.end)
		// A home trial also binds its case, so neither verifier accepts
		// the other's directory.
		identity = append(identity, trip)
	} else {
		r.ticks = workshopBoundaries(commands, d.Manifest, r.end)
	}
	identity[5] = r.ticks
	// Measurement sites are the commanded cells, sow supports and object
	// anchors. Bind the complete ordered commands, even beyond a replay cut.
	raw, err := json.Marshal(identity, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	r.input = digest(raw)
	r.in.RunDigest, err = vegetationRunDigest(r.input, d.Entities)
	return r, err
}

// Freeze before entering the kernel. Choose representative in-flight
// actions, plus exact processing deadlines and daily access for the viewer.
// No result of an action is inferred from the presence of a boundary.
func workshopBoundaries(commands []c.LabCommand, m c.WorldManifest, end c.Tick) []c.Tick {
	cuts := []c.Tick{0, end}
	for t := c.Tick(gardenDay); t < end && len(cuts) < 128; t += gardenDay {
		cuts = append(cuts, t)
	}
	seen := map[c.Slug]bool{}
	for i, entry := range commands {
		a, t := entry.Command.Action, entry.SubmitTick
		var key c.Slug
		var at []c.Tick
		switch {
		case a.CraftParams != nil:
			p := a.CraftParams
			if p.CollectLoadID != nil {
				continue
			}
			if seen["material.torch"] {
				cuts = append(cuts, t-1)
			}
			if p.RecipeID == "recipe.stool" {
				key, at = "bench", []c.Tick{t + 10}
			}
			for _, r := range m.Recipes {
				if r.RecipeID == p.RecipeID && r.ProcessMillis != nil {
					loaded := t + c.Tick((int64(r.DurationMillis)+99)/100)
					due := loaded + c.Tick((*r.ProcessMillis+99)/100)
					key, at = *r.StationAssetID, []c.Tick{t + 10, loaded, due - 1, due}
				}
			}
		case a.PlantParams != nil:
			seen[a.PlantParams.ItemType] = true
			cuts = append(cuts, t+10, t+20)
		case a.WaterParams != nil:
			key, at = "irrigation", []c.Tick{t + 10, t + 20}
			if i > 0 && commands[i-1].Command.Action.PlantParams != nil {
				cuts = append(cuts, t+10, t+20)
			}
		case a.SleepParams != nil:
			key, at = "sleep", []c.Tick{t + 1}
		case a.ClearParams != nil && (seen["seed.flax"] || seen["seed.wheat"]):
			// A clear may harvest a recruit. Only the transfer journal
			// knows which ones did. Include each candidate mid-action.
			cuts = append(cuts, t+1)
			if i+1 < len(commands) {
				cuts = append(cuts, commands[i+1].Command.ObservedTick)
			}
		case a.BuildBlockParams != nil && a.BuildBlockParams.ItemType == "block.thatch_roof":
			cuts = append(cuts, t)
		case a.PlaceParams != nil && (a.PlaceParams.ItemType == "material.torch" || a.PlaceParams.ItemType == "furniture.window"):
			key, at = a.PlaceParams.ItemType, []c.Tick{t + 30}
		}
		if key != "" && !seen[key] {
			cuts = append(cuts, at...)
			seen[key] = true
		}
	}
	slices.Sort(cuts)
	return slices.DeleteFunc(slices.Compact(cuts), func(t c.Tick) bool { return t > end })
}

var workshopFiles = []string{"commands.jsonl", "events.jsonl", "observations.jsonl", "actions.csv", "sources.csv", "jobs.csv", "beds.csv", "transfers.csv", "lineage.csv", "budgets.csv", "windows.csv", "chains.csv", "trial.csv"}

// A cold verification produces the same bytes into hashers, never writing
// to the recording. The manifest is published last, after all streams close.
type workshopEvidence struct {
	sums    map[string]hash.Hash
	out     map[string]io.Writer
	handles []*os.File
	err     error
}

func (e *workshopEvidence) open(dir string, record bool) error {
	e.sums = map[string]hash.Hash{}
	e.out = map[string]io.Writer{}
	for _, name := range workshopFiles {
		h := sha256.New()
		e.sums[name] = h
		e.out[name] = h
		if record {
			f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			e.handles = append(e.handles, f)
			e.out[name] = io.MultiWriter(f, h)
		}
	}
	return nil
}
func (e *workshopEvidence) close() error {
	for _, f := range e.handles {
		e.err = errors.Join(e.err, f.Close())
	}
	e.handles = nil
	return e.err
}
func (e *workshopEvidence) csv(name string, values ...any) {
	if e == nil || e.err != nil {
		return
	}
	w := csv.NewWriter(e.out[name+".csv"])
	e.err = w.Write(row(values...))
	w.Flush()
	if e.err == nil {
		e.err = w.Error()
	}
}
func (e *workshopEvidence) contract(name string, v c.Contract) error {
	raw, err := c.Encode(v)
	if err == nil && e != nil {
		_, err = e.out[name+".jsonl"].Write(append(raw, '\n'))
	}
	return err
}

func (e *workshopEvidence) manifest() []byte {
	var b bytes.Buffer
	for _, name := range workshopFiles {
		fmt.Fprintf(&b, "%x  %s\n", e.sums[name].Sum(nil), name)
	}
	return b.Bytes()
}

func checkWorkshopFiles(dir string, e *workshopEvidence) error {
	recorded, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return err
	}
	if !bytes.Equal(recorded, e.manifest()) {
		return errors.New("workshop evidence digest mismatch")
	}
	return nil
}
