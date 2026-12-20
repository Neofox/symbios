package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Hash each canonical event once into both streams. The interval stream
// restarts after each checkpoint, including the opening admission batch.
type intervalHash struct {
	hash.Hash
	part hash.Hash
}

func (h intervalHash) Write(b []byte) (int, error) {
	h.part.Write(b)
	return h.Hash.Write(b)
}

func hashDigest(h hash.Hash) c.LabDigest { return c.LabDigest(hex.EncodeToString(h.Sum(nil))) }

type recordedRun struct {
	dir   string
	index c.LabRun
}

// The same visitor writes a recording, checks a prefix, and checks a
// checkpoint continuation. Only the writer has a store and output tables.
type runPass struct {
	p           runPlan
	index       *c.LabRun
	store       *vegetationRun
	trial       *trial
	resumeTrial *trial
	tables      vegetationTables

	source        *recordedRun
	rows          *bufio.Scanner
	events, trace intervalHash
	next, sample  int
	previous      c.Tick
	restore       int
	saved         historyState
	skipRows      int64
	proof         *c.LabFork
}

func newPass(p runPlan, r *c.LabRun, source *recordedRun) *runPass {
	a := &runPass{p: p, index: r, source: source, events: intervalHash{sha256.New(), sha256.New()}, trace: intervalHash{sha256.New(), sha256.New()}}
	if len(r.CheckpointTicks) > 2 {
		a.restore = 1
		if r.Key.Family == "hydrology" {
			if d, err := hydrologyCase(r.Key.CaseID); err == nil {
				if i, ok := slices.BinarySearch(r.CheckpointTicks, d.checkpointTick()); ok && i > 0 && i < len(r.CheckpointTicks)-1 {
					a.restore = i
				}
			}
		}
	}
	return a
}

func (a *runPass) run(end c.Tick) error {
	p := &a.p
	in := p.in
	if a.source != nil {
		f, err := os.Open(filepath.Join(a.source.dir, "history.jsonl"))
		if err != nil {
			return err
		}
		defer f.Close()
		a.rows = historyScanner(f)
		for range a.skipRows {
			if !a.rows.Scan() {
				return errors.New("missing history before checkpoint")
			}
		}
	}
	in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{}
	for _, t := range a.index.CheckpointTicks[a.next:] {
		if t <= end {
			in.Checkpoints[t] = &runtime.LabCheckpoint{}
		}
	}
	// The private trace cursor is outside the state hash. Capture it even
	// when a cut lies between scheduled checkpoints, without publishing an
	// additional checkpoint or splitting the recorded event interval.
	if in.Trace != nil && in.Resume == nil {
		for _, proof := range []*c.LabFork{p.parent, a.proof} {
			if proof != nil && proof.CutTick <= end && in.Checkpoints[proof.CutTick] == nil {
				in.Checkpoints[proof.CutTick] = &runtime.LabCheckpoint{}
			}
		}
	}
	in.OnLineage = a.lineage
	visit := func(s *world.State, events []c.WorldEvent) error {
		if cp := in.Checkpoints[s.Tick]; cp != nil {
			delete(in.Checkpoints, s.Tick)
			return a.visit(s, events, cp)
		}
		return a.visit(s, events, nil)
	}
	var sched []world.ScheduleEntry
	var err error
	if a.store != nil && a.source == nil && p.nativeDir != "" {
		sched, err = p.runNative(p.nativeDir, p.log, in, visit)
	} else {
		sched, err = runtime.RunLabWithInputs(p.data, end, p.now, in, visit)
	}
	if err != nil {
		return err
	}
	if len(sched) != len(a.index.Schedule) || len(in.Checkpoints) != 0 {
		return errors.New("incomplete kernel schedule or checkpoints")
	}
	for i, e := range sched {
		if a.index.Schedule[i] != (c.LabLaw{Name: e.Name, Version: int64(e.Version), Cadence: int64(e.Cadence), Phase: int64(e.Phase)}) {
			return fmt.Errorf("kernel schedule changed at %s", e.Name)
		}
	}
	if a.rows != nil && end == p.end {
		if a.rows.Scan() {
			return errors.New("trailing history after end tick")
		}
		return a.rows.Err()
	}
	return nil
}

func (a *runPass) lineage(rows []c.LabLineageEntry) error {
	for _, entry := range rows {
		raw, err := c.Encode(entry)
		if err != nil {
			return err
		}
		raw = append(raw, '\n')
		a.trace.Write(raw)
		if a.tables != nil {
			if err := a.tables.write("lineage.jsonl", raw); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *runPass) visit(s *world.State, events []c.WorldEvent, cp *runtime.LabCheckpoint) error {
	p := &a.p
	t := s.Tick
	if p.in.Resume != nil && t == a.previous {
		// The restored state already includes admissions, observations and
		// stamped events through this tick. Never count it a second time.
		if len(events) != 0 {
			return fmt.Errorf("restored checkpoint %d emitted events", t)
		}
		return sameCheckpoint(s, a.source.index.Checkpoints[a.restore])
	}
	if a.trial != nil {
		if err := a.trial.observe(s, events); err != nil {
			return err
		}
	}
	if a.resumeTrial != nil && t <= a.index.CheckpointTicks[a.restore] {
		if err := a.resumeTrial.observe(s, events); err != nil {
			return err
		}
	}
	if p.observe != nil && a.store != nil && a.source == nil {
		if err := p.observe(s, events); err != nil {
			return err
		}
	}
	if err := p.observeHistory(s, events); err != nil {
		return err
	}
	for _, event := range events {
		if err := digestEvent(a.events, event); err != nil {
			return err
		}
	}
	named := a.sample < len(p.samples) && t == p.samples[a.sample]
	if named {
		a.sample++
	}
	if named || t%p.period == 0 {
		if err := a.history(s); err != nil {
			return err
		}
	}
	if p.in.Resume == nil && (a.proof != nil && t == a.proof.CutTick || p.parent != nil && t == p.parent.CutTick) {
		if err := a.prefix(s, cp); err != nil {
			return err
		}
	}
	if cp != nil && a.next < len(a.index.CheckpointTicks) && a.index.CheckpointTicks[a.next] == t {
		return a.checkpoint(s, cp)
	}
	return nil
}

func (a *runPass) history(s *world.State) error {
	row, err := sampleHistory(s, &a.p)
	if err != nil {
		return err
	}
	b := row.Budget
	if b.WaterResidualMl != 0 || b.WaterResidualUl != 0 || b.MassResidual != 0 || b.NutrientResidual != 0 ||
		row.Water.ResidualMl != 0 || row.Nutrients.Residual != 0 {
		return fmt.Errorf("tick %d: water, nutrient or biomass balance failed", s.Tick)
	}
	raw, err := c.Encode(row)
	if err != nil {
		return fmt.Errorf("tick %d: invalid history: %w", s.Tick, err)
	}
	if a.rows != nil && (!a.rows.Scan() || !bytes.Equal(a.rows.Bytes(), raw)) {
		return fmt.Errorf("interval %d..%d: history differs", a.previous, s.Tick)
	}
	if a.tables != nil {
		if err := a.tables.write("history.jsonl", append(raw, '\n')); err != nil {
			return err
		}
	}
	a.index.HistoryCount++
	return nil
}

func (a *runPass) prefix(s *world.State, cp *runtime.LabCheckpoint) error {
	h, err := s.Hash()
	if err != nil {
		return err
	}
	proof := c.LabFork{CutTick: s.Tick, Hash: c.LabDigest(h), EventCursor: s.DurableCursor(), EventDigest: hashDigest(a.events)}
	if a.p.in.Trace != nil {
		if cp == nil || cp.Trace == nil {
			return fmt.Errorf("missing lineage cursor at fork tick %d", s.Tick)
		}
		trace, err := recordDigest([]any{hashDigest(a.trace), cp.Trace})
		if err != nil {
			return err
		}
		proof.LineageDigest = &trace
	}
	if parent := a.p.parent; parent != nil && parent.CutTick == s.Tick {
		proof.ParentDigest, proof.Edited = parent.ParentDigest, parent.Edited
		if !reflect.DeepEqual(proof, *parent) {
			return fmt.Errorf("fork prefix differs at tick %d", s.Tick)
		}
	}
	if a.proof != nil && a.proof.CutTick == s.Tick {
		proof.ParentDigest, proof.Edited = a.source.index.RunDigest, false
		*a.proof = proof
	}
	return nil
}

func (a *runPass) checkpoint(s *world.State, cp *runtime.LabCheckpoint) error {
	r := a.index
	i := a.next
	if i >= len(r.CheckpointTicks) || s.Tick != r.CheckpointTicks[i] {
		return fmt.Errorf("unexpected checkpoint %d", s.Tick)
	}
	events, cumulative := hashDigest(a.events.part), hashDigest(a.events)
	trace, total := hashDigest(a.trace.part), hashDigest(a.trace)
	if a.source != nil {
		want := &a.source.index
		ref := want.Checkpoints[i]
		cold := a.p.in.Resume == nil
		var mismatch string
		switch {
		case s.DurableCursor() != ref.EventCursor:
			mismatch = "event cursor"
		case events != want.EventDigests[i] || cold && cumulative != want.CumulativeEventDigests[i]:
			mismatch = "event digest"
		case r.Trace != nil && (trace != want.LineageDigests[i] || cold && total != want.CumulativeLineageDigests[i]):
			mismatch = "lineage digest"
		case sameCheckpoint(s, ref) != nil:
			mismatch = "state hash"
		}
		if mismatch != "" {
			return fmt.Errorf("interval %d..%d: %s differs", a.previous, s.Tick, mismatch)
		}
		if i == a.restore && cold {
			a.saved, a.skipRows = a.p.history.clone(), r.HistoryCount
		}
	}
	if a.store != nil {
		if err := a.store.checkpoint(s, cp); err != nil {
			return err
		}
		if a.source != nil && a.store.report.Vegetation.CheckpointIndex.Checkpoints[i] != a.source.index.Checkpoints[i] {
			return fmt.Errorf("interval %d..%d: checkpoint bytes differ", a.previous, s.Tick)
		}
		r.EventDigests = append(r.EventDigests, events)
		r.CumulativeEventDigests = append(r.CumulativeEventDigests, cumulative)
		if r.Trace != nil {
			r.LineageDigests = append(r.LineageDigests, trace)
			r.CumulativeLineageDigests = append(r.CumulativeLineageDigests, total)
		}
		var m goruntime.MemStats
		goruntime.ReadMemStats(&m)
		r.Metrics.PeakHeapBytes = max(r.Metrics.PeakHeapBytes, int64(m.HeapAlloc))
	}
	a.events.part.Reset()
	a.trace.part.Reset()
	a.previous, a.next = s.Tick, i+1
	return nil
}
