package main

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	c "symbios/generated/go/contracts"
)

func replayRun(dir, out string) error {
	return replayPhysical(dir, out, nil)
}

func replayPhysical(dir, out string, result **trial) error {
	p, r, err := loadRun(dir)
	if err != nil {
		return err
	}
	p.trial = result
	_, err = writeRun(p, out, &recordedRun{dir, r})
	return err
}

// For an explicit scientific replay, collect the prefix once in a separate
// observer. Only the resumed kernel contributes its suffix. No duplicate CSV.
func diagnosticTrial(p runPlan, d design) *trial {
	t := newTrial(d, p.key.Arm, p.data, p.in, p.end, p.period, "")
	discard := csv.NewWriter(io.Discard)
	t.sites, t.regions, t.budgets, t.bodies = discard, discard, discard, discard
	return t
}

// A cold prefix supplies the observer's cumulative counters. The kernel
// continuation always comes from the original authenticated checkpoint file.
func verifyResume(dir string) error {
	p, r, err := loadRun(dir)
	if err != nil {
		return err
	}
	in, err := freezeRun(&p)
	if err != nil {
		return err
	}
	a := newPass(p, &in, &recordedRun{dir, r})
	if err := a.run(r.CheckpointTicks[a.restore]); err != nil {
		return err
	}
	return a.resume()
}

func (a *runPass) resume() error {
	r := a.source.index
	ref := r.Checkpoints[a.restore]
	p := a.p
	cp, err := runCheckpoints(p, a.source.dir, r).readCheckpoint(a.source.dir, ref)
	if err != nil {
		return err
	}
	p.in.Resume, p.history = cp, a.saved
	b := newPass(p, &r, a.source)
	b.previous, b.next, b.skipRows = ref.Tick, a.restore+1, a.skipRows
	b.sample, _ = slices.BinarySearch(p.samples, ref.Tick+1)
	b.trial = a.resumeTrial
	if err := b.run(p.end); err != nil {
		return err
	}
	if b.trial != nil {
		a.trial.evaluate()
		b.trial.evaluate()
		if !maps.Equal(a.trial.actions, b.trial.actions) || !maps.Equal(a.trial.first, b.trial.first) ||
			!reflect.DeepEqual(a.trial.report.FirstViolation, b.trial.report.FirstViolation) ||
			!reflect.DeepEqual(a.trial.channelFailure, b.trial.channelFailure) {
			return errors.New("checkpoint replay changed action, flow or judgment")
		}
	}
	return nil
}

// Verify the original run through the cut. The child starts cold with its
// own inputs and must match this proof before stepping beyond it.
func verifiedPrefix(p runPlan, dir string, index c.LabRun, at c.Tick) (*c.LabFork, error) {
	if at < 0 || at > p.end {
		return nil, fmt.Errorf("invalid prefix tick %d", at)
	}
	r, err := freezeRun(&p)
	if err != nil {
		return nil, err
	}
	if index.RunDigest != r.RunDigest || index.InputDigest != r.InputDigest {
		return nil, errors.New("parent opening or schedule differs")
	}
	a := newPass(p, &r, &recordedRun{dir, index})
	a.proof = &c.LabFork{CutTick: at}
	// Capture the proof at T, then authenticate the complete interval
	// containing T against its recorded state, cursor and event digest.
	i, _ := slices.BinarySearch(index.CheckpointTicks, at)
	if i == len(index.CheckpointTicks) {
		return nil, errors.New("no recorded checkpoint covering the cut")
	}
	if err := a.run(index.CheckpointTicks[i]); err != nil {
		return nil, err
	}
	return a.proof, nil
}

func historyScanner(f io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 32<<20)
	return scanner
}

func walkHistory(dir string, visit func(c.LabHistorySample) error) error {
	f, err := os.Open(filepath.Join(dir, "history.jsonl"))
	if err != nil {
		return err
	}
	defer f.Close()
	s := historyScanner(f)
	for s.Scan() {
		row, err := c.Decode[c.LabHistorySample](s.Bytes())
		if err != nil {
			return err
		}
		if err := visit(row); err != nil {
			return err
		}
	}
	return s.Err()
}

// Rebuild with the recorded lists. In particular, workshop replay never
// opens the original command script. The ancestry proof is self-contained.
func loadRun(dir string) (runPlan, c.LabRun, error) {
	var p runPlan
	var r c.LabRun
	f, err := os.Open(filepath.Join(dir, "run.json"))
	if err != nil {
		return p, r, err
	}
	defer f.Close()
	const maxIndex = 64 << 20
	raw, err := io.ReadAll(io.LimitReader(f, maxIndex+1))
	if err != nil || len(raw) > maxIndex {
		return p, r, fmt.Errorf("invalid recording index in %s", dir)
	}
	r, err = c.Decode[c.LabRun](raw)
	if err != nil {
		return p, r, fmt.Errorf("invalid recording: %w", err)
	}
	if !r.Complete {
		return p, r, errors.New("incomplete recording")
	}
	if d, err := evidenceDigest(r); err != nil || d != r.EvidenceDigest {
		return p, r, errors.New("recording index digest mismatch")
	}
	if err := verifyFiles(dir, r); err != nil {
		return p, r, err
	}
	commands, err := readSuffix[c.LabCommand](filepath.Join(dir, "commands.jsonl"))
	if err != nil || !reflect.DeepEqual(commands, r.Commands) {
		return p, r, errors.New("local command log differs from frozen inputs")
	}
	if r.Key.Family == "workshop" {
		p, err = buildWorkshopRun(commands)
		if r.Fork != nil {
			// Edited commands can remove a named site. Preserve the original
			// observations and fixed horizon even with an empty suffix.
			p.sites = r.Sites
		}
	} else {
		p, err = buildRun(r.Key)
	}
	if err != nil {
		return p, r, err
	}
	p.in.Commands, p.in.Rain, p.parent = commands, r.Rain, r.Fork
	p.end, p.period = r.DurationTicks, c.Tick(r.SampleEveryTicks)
	p.samples, p.checkpoints = r.ComparisonTicks, r.CheckpointTicks
	want, err := freezeRun(&p)
	if err != nil {
		return p, r, err
	}
	if want.InputDigest != r.InputDigest || want.RunDigest != r.RunDigest ||
		want.ProtocolVersion != r.ProtocolVersion || want.CheckpointVersion != r.CheckpointVersion ||
		want.Key != r.Key || want.BundleID != r.BundleID || want.EntitiesDigest != r.EntitiesDigest ||
		want.Clock != r.Clock || want.EventTime != r.EventTime || want.MeasureTransfers != r.MeasureTransfers ||
		!reflect.DeepEqual(want.Trace, r.Trace) || !slices.Equal(want.Schedule, r.Schedule) ||
		!slices.Equal(want.ComparisonTicks, r.ComparisonTicks) || !slices.Equal(want.CheckpointTicks, r.CheckpointTicks) ||
		!slices.Equal(want.Sites, r.Sites) || !reflect.DeepEqual(want.Regions, r.Regions) {
		return p, r, errors.New("opening, inputs or schedule differ from recorded run")
	}
	return p, r, verifyHistory(dir, r)
}

// Use only fixed filenames, including checkpoint names derived from ticks.
// A file path embedded in a recording never selects a file to read.
func verifyFiles(dir string, r c.LabRun) error {
	n := len(r.CheckpointTicks)
	if n == 0 || len(r.Checkpoints) != n || len(r.EventDigests) != n || len(r.CumulativeEventDigests) != n ||
		r.CumulativeEventDigests[n-1] != r.EventDigest {
		return errors.New("incomplete checkpoint or event index")
	}
	if r.Trace == nil {
		if r.LineageDigest != nil || len(r.LineageDigests)+len(r.CumulativeLineageDigests) != 0 {
			return errors.New("unexpected lineage without a trace")
		}
	} else if r.LineageDigest == nil || len(r.LineageDigests) != n || len(r.CumulativeLineageDigests) != n ||
		*r.LineageDigest != r.CumulativeLineageDigests[n-1] {
		return errors.New("incomplete lineage index")
	}
	for i, ref := range r.Checkpoints {
		name := checkpointName(ref.Tick)
		if ref.Tick != r.CheckpointTicks[i] || ref.InputDigest != r.InputDigest || ref.RunDigest != r.RunDigest ||
			ref.File != name || i > 0 && ref.EventCursor < r.Checkpoints[i-1].EventCursor {
			return fmt.Errorf("invalid checkpoint %d", ref.Tick)
		}
		if d, err := fileDigest(dir, name); err != nil || d != ref.FileDigest {
			return fmt.Errorf("missing or corrupt checkpoint %d", ref.Tick)
		}
	}
	files := runFiles(r.Key.Family)
	if len(files) != len(r.Files) {
		return errors.New("incomplete evidence index")
	}
	for i, name := range files {
		d := r.Files[i]
		if d.File != name || name == "history.jsonl" && d.Digest != r.HistoryDigest ||
			name == "lineage.jsonl" && (r.Trace == nil && d.Digest != digest(nil) || r.Trace != nil && d.Digest != *r.LineageDigest) {
			return fmt.Errorf("invalid %s reference", name)
		}
		if got, err := fileDigest(dir, name); err != nil || got != d.Digest {
			return fmt.Errorf("missing or corrupt %s", name)
		}
	}
	return nil
}

// Both the verifier and the viewer enumerate the union of periodic samples
// and explicitly requested ticks. The history file has already been verified
// before the viewer builds its random-access index.
func nextHistoryTick(r c.LabRun, t c.Tick, named int) (c.Tick, int) {
	period := c.Tick(r.SampleEveryTicks)
	next := (t/period + 1) * period
	if named < len(r.ComparisonTicks) && t == r.ComparisonTicks[named] {
		named++
	}
	if named < len(r.ComparisonTicks) {
		next = min(next, r.ComparisonTicks[named])
	}
	return next, named
}

func verifyHistory(dir string, r c.LabRun) error {
	var count int64
	var cursor c.EventCursor
	var next c.Tick
	named, cp := 0, 0
	if err := walkHistory(dir, func(s c.LabHistorySample) error {
		if s.Tick != next || s.Tick > r.DurationTicks || s.EventCursor < cursor || len(s.Sites) != len(r.Sites) {
			return fmt.Errorf("invalid history at tick %d, expected %d", s.Tick, next)
		}
		for i, site := range s.Sites {
			if site.Name != r.Sites[i].Name || site.Support != r.Sites[i].Support {
				return fmt.Errorf("changed history site at tick %d", s.Tick)
			}
		}
		for cp < len(r.Checkpoints) && r.Checkpoints[cp].Tick < s.Tick {
			cp++
		}
		if cp < len(r.Checkpoints) && r.Checkpoints[cp].Tick == s.Tick && s.EventCursor != r.Checkpoints[cp].EventCursor {
			return fmt.Errorf("history cursor differs at tick %d", s.Tick)
		}
		count++
		cursor = s.EventCursor
		next, named = nextHistoryTick(r, s.Tick, named)
		return nil
	}); err != nil {
		return err
	}
	if count != r.HistoryCount || next <= r.DurationTicks || named < len(r.ComparisonTicks) {
		return fmt.Errorf("incomplete history, %d samples", count)
	}
	return nil
}
