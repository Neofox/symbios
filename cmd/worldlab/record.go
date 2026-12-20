package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Optional in-process destinations for a native trial. Replay always uses the
// frozen inputs, never a script path or an operator store.
type recordOptions struct {
	parent    *c.LabFork
	trial     **trial
	nativeDir string
	log       io.Writer
	observe   func(*world.State, []c.WorldEvent) error
}

func recordRun(p runPlan, dir string) (c.LabRun, error) {
	return writeRun(p, dir, nil)
}

// Evidence identity excludes the host measurements and its own checksum.
func evidenceDigest(r c.LabRun) (c.LabDigest, error) {
	r.EvidenceDigest, r.Metrics = "", c.LabRunMetrics{}
	return recordDigest(r)
}

func recordDigest(v any) (c.LabDigest, error) {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	return digest(b), nil
}

// Pin the opening, including the ordered entity payloads outside the bundle,
// and the actual production schedule. Obtain it from the kernel, even for a
// zero-tick recording. No observer is allowed to mutate the input lists.
func freezeRun(p *runPlan) (c.LabRun, error) {
	var r c.LabRun
	clock := p.data.Manifest.Clock
	if clock.StepMillis != 100 || p.end < 0 || p.end > labTickLimit(clock) || p.period < 1 || p.period > labTickLimit(clock) ||
		p.key.Seed != p.data.Manifest.Seed || p.in.Resume != nil || p.parent != nil && (p.parent.CutTick < 0 || p.parent.CutTick > p.end) {
		return r, errors.New("invalid laboratory opening, duration, sample period or fork")
	}
	if _, err := c.Encode(p.key); err != nil {
		return r, err
	}
	for _, cmd := range p.in.Commands {
		if cmd.SubmitTick > p.end || cmd.Command.WorldID != p.data.Manifest.WorldID {
			return r, fmt.Errorf("command %s outside trial", cmd.Command.CommandID)
		}
	}
	for _, rain := range p.in.Rain {
		if rain.EndTick > p.end {
			return r, fmt.Errorf("rain exceeds trial at %d", rain.EndTick)
		}
	}
	p.in.Checkpoints, p.in.OnLineage = nil, nil
	sched, err := runtime.RunLabWithInputs(p.data, 0, p.now, p.in, func(*world.State, []c.WorldEvent) error { return nil })
	if err != nil {
		return r, err
	}
	start, err := clockStart(clock)
	if err != nil {
		return r, err
	}
	day := c.Tick(clock.DayLengthMillis / clock.StepMillis)
	if day <= 0 || p.end/day > 4096 {
		return r, errors.New("daily checkpoints exceed recording limit")
	}
	p.samples = append(slices.Clone(p.samples), 0, p.end)
	slices.Sort(p.samples)
	p.samples = slices.Compact(p.samples)
	p.checkpoints = append(slices.Clone(p.checkpoints), p.samples...)
	for t := day - start; t < p.end; t += day {
		p.checkpoints = append(p.checkpoints, t)
	}
	slices.Sort(p.checkpoints)
	p.checkpoints = slices.Compact(p.checkpoints)
	if len(p.checkpoints) == 2 && p.end >= 2 {
		p.checkpoints = []c.Tick{0, p.end / 2, p.end}
	}
	if len(p.checkpoints) > 4096 || p.checkpoints[0] < 0 || p.checkpoints[len(p.checkpoints)-1] > p.end {
		return r, errors.New("invalid checkpoint or observation schedule")
	}

	entities, err := recordDigest(p.data.Entities)
	if err != nil {
		return r, err
	}
	r = c.LabRun{
		ProtocolVersion: c.CurrentProtocolVersion, CheckpointVersion: world.CheckpointVersion,
		Key: p.key, BundleID: c.LabDigest(p.data.Bundle.ID()), EntitiesDigest: entities,
		Clock: clock, EventTime: c.UnixMillis(p.now().UnixMilli()), MeasureTransfers: p.in.MeasureTransfers, Trace: p.in.Trace,
		DurationTicks: p.end, SampleEveryTicks: int64(p.period), ComparisonTicks: p.samples, CheckpointTicks: p.checkpoints,
		Commands: append([]c.LabCommand{}, p.in.Commands...), Rain: append([]c.LabRainInterval{}, p.in.Rain...),
		Sites: append([]c.LabSite{}, p.sites...), Regions: append([]c.LabComparisonRegion{}, p.regions...), Fork: p.parent,
	}
	for _, entry := range sched {
		r.Schedule = append(r.Schedule, c.LabLaw{Name: entry.Name, Version: int64(entry.Version), Cadence: int64(entry.Cadence), Phase: int64(entry.Phase)})
	}
	// Only the input fields above participate in the input digest. RunDigest
	// also identifies the exact roster under the native vegetation convention.
	r.InputDigest, err = recordDigest(r)
	if err != nil {
		return r, err
	}
	r.RunDigest, err = vegetationRunDigest(r.InputDigest, p.data.Entities)
	// Unedited vegetation and workshop runs share the native kernel capture.
	// Their original runtime checkpoint identity is also independently checked.
	if p.parent != nil || p.vegetation == nil && p.workshop == nil || p.in.RunDigest == "" {
		p.in.RunDigest = r.RunDigest
	}
	return r, err
}

// The checkpoint codec and its size bounds are shared with vegetation.
// W7 references bind the enclosing run even for native kernel captures.
func runCheckpoints(p runPlan, dir string, r c.LabRun) *vegetationRun {
	return &vegetationRun{data: p.data, in: p.in, dir: dir, report: c.LabReport{
		DurationTicks: r.DurationTicks, Vegetation: &c.LabVegetationResult{
			InputDigest: r.InputDigest, RunDigest: r.RunDigest,
			CheckpointIndex: c.LabCheckpointIndex{InputDigest: r.InputDigest, RunDigest: r.RunDigest},
		},
	}}
}

func runFiles(family c.LabFamily) []string {
	names := []string{"commands.jsonl", historyFile, "lineage.jsonl"}
	if family == "hydrology" {
		names = append(names, "sites.csv.gz", "regions.csv.gz", "budget.csv.gz", "bodies.csv.gz")
	}
	return names
}

func fileDigest(dir, name string) (c.LabDigest, error) {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hashDigest(h), nil
}

// Run, flush all streams and (when replaying) prove the restored suffix
// before publishing the sole completion marker.
func writeRun(p runPlan, dir string, source *recordedRun) (c.LabRun, error) {
	start := time.Now()
	r, err := freezeRun(&p)
	if err != nil {
		return c.LabRun{}, err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return c.LabRun{}, err
	}
	a := newPass(p, &r, source)
	a.store = runCheckpoints(p, dir, r)
	if err := a.record(dir); err != nil {
		return c.LabRun{}, err
	}
	r.Checkpoints = a.store.report.Vegetation.CheckpointIndex.Checkpoints
	r.EventDigest = hashDigest(a.events.Hash)
	if p.in.Trace != nil {
		r.LineageDigest = new(hashDigest(a.trace.Hash))
	}
	for _, name := range runFiles(p.key.Family) {
		sum, err := fileDigest(dir, name)
		if err != nil {
			return c.LabRun{}, err
		}
		if name == historyFile {
			r.HistoryDigest = sum
		}
		r.Files = append(r.Files, c.LabFileDigest{File: name, Digest: sum})
	}
	r.Complete, r.Judgment = true, "unjudged"
	r.EvidenceDigest, err = evidenceDigest(r)
	if err != nil {
		return c.LabRun{}, err
	}
	if source != nil {
		if r.EvidenceDigest != source.index.EvidenceDigest {
			return c.LabRun{}, errors.New("cold replay: final evidence differs")
		}
		if err := a.resume(); err != nil {
			return c.LabRun{}, fmt.Errorf("checkpoint replay: %w", err)
		}
	} else if p.parent != nil {
		// A valid prefix alone says nothing about the edited future. Check
		// the child's own inputs and checkpoints before marking it complete.
		counters := r
		counters.HistoryCount = 0
		check := newPass(p, &counters, &recordedRun{dir, r})
		if err := check.run(p.end); err != nil {
			return c.LabRun{}, fmt.Errorf("fork cold replay: %w", err)
		}
		if err := check.resume(); err != nil {
			return c.LabRun{}, fmt.Errorf("fork checkpoint replay: %w", err)
		}
	}
	r.Metrics.ElapsedMillis = time.Since(start).Milliseconds()
	if err := publishRun(dir, &r); err != nil {
		return c.LabRun{}, err
	}
	if p.trial != nil {
		*p.trial = a.trial
	}
	return r, nil
}

func (a *runPass) record(dir string) (err error) {
	a.tables = vegetationTables{}
	defer func() { err = errors.Join(err, a.tables.close()) }()
	history, err := os.OpenFile(filepath.Join(dir, historyFile), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	a.historyOut = &historyWriter{out: history}
	defer func() { err = errors.Join(err, a.historyOut.close(), history.Close()) }()
	for _, name := range []string{"commands.jsonl", "lineage.jsonl"} {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		a.tables[name] = &vegetationFile{f: f, out: bufio.NewWriterSize(f, 65536)}
	}
	p := a.p
	for _, cmd := range p.in.Commands {
		if err := a.tables.line("commands.jsonl", cmd); err != nil {
			return err
		}
	}
	if p.key.Family == "hydrology" {
		d, e := hydrologyCase(p.key.CaseID)
		if e != nil {
			return e
		}
		a.trial = newTrial(d, p.key.Arm, p.data, p.in, p.end, p.period, dir)
		a.trial.compressTables = true
		if a.source != nil && p.trial != nil {
			a.resumeTrial = diagnosticTrial(p, d)
		}
		defer func() { err = errors.Join(err, a.trial.closeTables()) }()
		if err := a.trial.openTables(); err != nil {
			return err
		}
	}
	return a.run(p.end)
}

func publishRun(dir string, r *c.LabRun) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var size int64
	for _, entry := range files {
		info, err := entry.Info()
		if err != nil {
			return err
		}
		size += info.Size()
	}
	// Include the index itself. Its length can change at a decimal boundary.
	for {
		b, err := c.Encode(*r)
		if err != nil {
			return err
		}
		total := size + int64(len(b)) + 1
		if r.Metrics.Bytes == total {
			return writeEvidence(filepath.Join(dir, "run.json"), append(b, '\n'))
		}
		r.Metrics.Bytes = total
	}
}
