package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

type vegetationView struct {
	run     *vegetationRun
	pages   map[int64][]byte // immutable compressed generated pages, keyed by first sample index
	trace   []c.LabLineageEntry
	inspect func(c.LabVegetationSample) error // headless verification streams one sample at a time
}

func vegetationHandler(name, arm string, seed uint64, dir string) (http.Handler, error) {
	names, end := vegetationDesign(name)
	if len(names) == 0 || !slices.Contains(names, arm) {
		return nil, fmt.Errorf("unknown vegetation case or arm")
	}
	period := c.Tick(3000)
	var report c.LabReport
	if dir != "" {
		raw, err := os.ReadFile(filepath.Join(dir, "report.json"))
		if err != nil {
			return nil, err
		}
		report, err = c.Decode[c.LabReport](raw)
		if err != nil || report.Vegetation == nil {
			return nil, errors.New("invalid vegetation report")
		}
		end, period = report.DurationTicks, c.Tick(report.SampleEveryTicks)
	}
	a, err := prepareVegetation(name, arm, seed, end, period)
	if err != nil {
		return nil, err
	}
	a.dir = dir
	inputs := a.report.Vegetation.Inputs
	var preferred []c.BlockPos
	if a.in.Trace != nil {
		preferred = append(preferred, a.in.Trace.Support)
	}
	for _, r := range inputs.Regions {
		preferred = append(preferred, r.Supports...)
	}
	start, err := runtime.LoadLabStart(a.data, labPath(layoutAssets), preferred...)
	if err != nil {
		return nil, err
	}
	start.Experiment = a.report.Experiment
	v := &vegetationView{run: a}
	if dir != "" {
		if err = v.verify(report); err != nil {
			return nil, err
		}
		start.Checkpoints = report.Vegetation.CheckpointIndex.Checkpoints
		start.InputDigest = &report.Vegetation.InputDigest
		start.RunDigest = &report.Vegetation.RunDigest
	}
	fields := newFieldView(start, a.in)
	fields.vegetation = v
	return fields.handler(a.data)
}

func checkDigest(dir, name string, want c.LabDigest) error {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != string(want) {
		return fmt.Errorf("changed vegetation file %s", name)
	}
	return nil
}

func (v *vegetationView) verify(report c.LabReport) error {
	a := v.run
	got, want := report.Vegetation, a.report.Vegetation
	ix := got.CheckpointIndex
	raw, err := c.Encode(got.Inputs)
	if err != nil || digest(raw) != want.InputDigest || got.InputDigest != want.InputDigest || got.RunDigest != want.RunDigest ||
		ix.InputDigest != want.InputDigest || ix.RunDigest != want.RunDigest || report.ProtocolVersion != c.CurrentProtocolVersion ||
		report.Seed != a.report.Seed || report.BundleID != a.report.BundleID || report.Clock != a.report.Clock ||
		!reflect.DeepEqual(report.Experiment, a.report.Experiment) || !slices.Equal(report.Schedule, a.report.Schedule) ||
		!reflect.DeepEqual(report.Commands, got.Inputs.Commands) || !reflect.DeepEqual(report.Rain, got.Inputs.Rain) {
		return errors.New("vegetation experiment identity mismatch")
	}
	index, err := c.Encode(ix)
	if err != nil {
		return err
	}
	// Streaming sample callbacks rely on an authenticated opening state.
	refs := ix.Checkpoints
	if len(refs) == 0 || len(refs) != len(report.Checkpoints) || refs[0].Tick != 0 || refs[len(refs)-1].Tick != report.DurationTicks || refs[len(refs)-1].Hash != report.FinalHash {
		return errors.New("incomplete vegetation checkpoints")
	}
	ticks := map[c.Tick]bool{}
	for i, r := range refs {
		if r.File != checkpointName(r.Tick) || r.InputDigest != want.InputDigest || r.RunDigest != want.RunDigest ||
			report.Checkpoints[i] != (c.LabCheckpointRef{Tick: r.Tick, EventCursor: r.EventCursor, File: r.File, Hash: r.Hash}) ||
			i > 0 && (r.Tick <= refs[i-1].Tick || r.EventCursor < refs[i-1].EventCursor) {
			return errors.New("invalid vegetation checkpoint")
		}
		if err = checkDigest(a.dir, r.File, r.FileDigest); err != nil {
			return err
		}
		ticks[r.Tick] = true
	}
	for _, t := range want.Inputs.ComparisonTicks {
		if !ticks[t] {
			return errors.New("missing comparison checkpoint")
		}
	}
	files := strings.Fields("actions.jsonl budgets.csv causes.csv checkpoints.json events.sha256 inputs.json lineage.jsonl occupancy.csv owners.csv population.csv samples.jsonl transfers.csv")
	if len(got.Files) != len(files) {
		return errors.New("incomplete vegetation file list")
	}
	for i, file := range got.Files {
		if file.File != files[i] || file.File == "inputs.json" && file.Digest != want.InputDigest ||
			file.File == "checkpoints.json" && file.Digest != digest(index) ||
			file.File == "events.sha256" && file.Digest != digest([]byte(got.EventDigest+"\n")) {
			return errors.New("invalid vegetation file index")
		}
		if file.File == "samples.jsonl" {
			err = v.readSamples(file.Digest, ix.Checkpoints)
		} else if file.File == "lineage.jsonl" {
			err = v.readTrace(file.Digest)
		} else {
			err = checkDigest(a.dir, file.File, file.Digest)
		}
		if err != nil {
			return err
		}
	}
	for _, row := range v.trace {
		if !ticks[row.Tick] {
			return errors.New("missing lineage checkpoint")
		}
	}
	return nil
}

func (v *vegetationView) readTrace(sum c.LabDigest) error {
	raw, err := os.ReadFile(filepath.Join(v.run.dir, "lineage.jsonl"))
	if err != nil || digest(raw) != sum {
		return errors.New("invalid lineage file")
	}
	var last c.Tick
	for line := range bytes.Lines(raw) {
		row, err := c.Decode[c.LabLineageEntry](line)
		if err != nil || row.Tick < last || row.Tick > v.run.report.DurationTicks || v.run.in.Trace == nil {
			return errors.New("invalid lineage row")
		}
		v.trace = append(v.trace, row)
		last = row.Tick
	}
	if trace := v.run.in.Trace; trace != nil && (len(v.trace) == 0 || v.trace[0].Source != *trace) {
		return errors.New("wrong starting lineage")
	}
	return nil
}

// Validate and compress one page at a time. Later file edits cannot mix
// records from another export into a tab that already holds the run identity.
func (v *vegetationView) readSamples(sum c.LabDigest, refs []c.LabVegetationCheckpointRef) error {
	a := v.run
	f, err := os.Open(filepath.Join(a.dir, "samples.jsonl"))
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	scan := bufio.NewScanner(io.TeeReader(f, h))
	scan.Buffer(nil, 16<<20)
	v.pages = map[int64][]byte{}
	page := c.LabVegetationPage{RunDigest: a.in.RunDigest}
	slugs := slices.Sorted(maps.Keys(a.species))
	regions := []c.Slug{"global"}
	for _, region := range a.report.Vegetation.Inputs.Regions {
		regions = append(regions, region.Region)
	}
	next := c.Tick(0)
	last := c.Tick(-1)
	for scan.Scan() {
		s, err := c.Decode[c.LabVegetationSample](scan.Bytes())
		if err != nil || s.Tick <= last || s.Tick > next || s.Tick > a.report.DurationTicks || len(s.Regions) != len(regions) {
			return fmt.Errorf("invalid vegetation sample after %d", last)
		}
		if len(refs) > 0 && refs[0].Tick <= s.Tick {
			if refs[0].Tick != s.Tick {
				return fmt.Errorf("missing checkpoint sample at %d", refs[0].Tick)
			}
			refs = refs[1:]
		}
		for i, region := range s.Regions {
			if region.Region != regions[i] || len(region.Species) != len(slugs) {
				return fmt.Errorf("changed sample region at %d", s.Tick)
			}
			for j, sp := range region.Species {
				if sp.Species != slugs[j] || len(sp.Stages) != len(c.GrowthStageValues) {
					return fmt.Errorf("changed sample species at %d", s.Tick)
				}
				for k, stage := range sp.Stages {
					if stage.Stage != c.GrowthStageValues[k] {
						return fmt.Errorf("changed sample stage at %d", s.Tick)
					}
				}
			}
		}
		if s.Tick == next {
			next += c.Tick(a.report.SampleEveryTicks)
		}
		last = s.Tick
		if v.inspect != nil {
			if err := v.inspect(s); err != nil {
				return fmt.Errorf("tick %d: %w", s.Tick, err)
			}
			continue
		}
		page.Samples = append(page.Samples, s)
		if len(page.Samples) == 64 || last == a.report.DurationTicks {
			cursor := page.Cursor + int64(len(page.Samples))
			if last < a.report.DurationTicks {
				page.NextCursor = &cursor
			}
			raw, err := c.Encode(page)
			if err != nil {
				return err
			}
			var buf bytes.Buffer
			z := gzip.NewWriter(&buf)
			if _, err = z.Write(raw); err != nil {
				return err
			}
			if err = z.Close(); err != nil {
				return err
			}
			v.pages[page.Cursor] = buf.Bytes()
			page = c.LabVegetationPage{RunDigest: a.in.RunDigest, Cursor: cursor}
		}
	}
	if len(refs) > 0 || scan.Err() != nil || hex.EncodeToString(h.Sum(nil)) != string(sum) || last != a.report.DurationTicks {
		return errors.New("invalid vegetation sample file")
	}
	return nil
}

func (v *vegetationView) servePage(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	cursor, e := strconv.ParseInt(q.Get("cursor"), 10, 64)
	b, ok := v.pages[cursor]
	if err != nil || e != nil || !ok || len(q) != 2 || len(q["runDigest"]) != 1 || len(q["cursor"]) != 1 || q.Get("runDigest") != string(v.run.in.RunDigest) {
		http.Error(w, "wrong run or cursor", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Encoding", "gzip")
	w.Write(b)
}
