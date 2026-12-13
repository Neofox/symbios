package runtime_test

import (
	"context"
	"io/fs"
	"log/slog"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/store/filelog"
	"symbios/internal/world"
)

func TestW3WorkBoundsStaged(t *testing.T) {
	data := runtime.StormWorld(t)
	cfg := runtime.StagedConfig()
	cfg.CheckpointEveryTicks = 429
	cfg.Logger = slog.New(slog.DiscardHandler)
	log := runtime.NewMemoryEventLog()
	run, err := runtime.New(cfg, data, runtime.ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if err := run.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	var columns, visits, pageProbes int
	for tick := 1; tick <= 6435; tick++ {
		if err := run.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		w := runtime.StormState(run).FieldWork()
		if w.RouteVisits > 8192 {
			t.Fatalf("tick %d: %+v", tick, w)
		}
		pageProbes += w.WaterPageProbes
		columns += w.ColumnInspections
		visits += w.RouteVisits
	}
	if columns == 0 || pageProbes == 0 {
		t.Fatal("staged owner measurements never ran")
	}
	cp, ok, err := log.LatestCheckpoint(t.Context(), run.WorldID())
	if err != nil || !ok || cp.Tick != 6435 {
		t.Fatal(cp.Tick, ok, err)
	}
	recovered, err := runtime.Restore(t.Context(), cfg, data, runtime.ProductionSystems(), log)
	if err != nil || runtime.StateHash(t, run) != runtime.StateHash(t, recovered) {
		t.Fatal("restore divergence", err)
	}
	t.Logf("staged: %d column inspections, %d water-page probes, %d route visits, checkpoint %d bytes", columns, pageProbes, visits, len(cp.State))
}

// Private probes at different locations and periods read the same physical
// event history, including a continuation from the middle of the storm.
func TestW3WorkBoundsSampleSchedules(t *testing.T) {
	d := runtime.StormWorld(t)
	in := runtime.LabInputs{Rain: []contracts.LabRainInterval{{StartTick: 0, EndTick: 430, Region: "northwest", MmPerHour: 1000}}}
	const resume, end contracts.Tick = 431, 1300
	cp := new(runtime.LabCheckpoint)
	in.Checkpoints = map[contracts.Tick]*runtime.LabCheckpoint{resume: cp}
	trace := func(period contracts.Tick, x int) (string, []contracts.WorldEvent) {
		var h string
		var events []contracts.WorldEvent
		_, err := runtime.RunLabWithInputs(d, end, runtime.StagedConfig().Now, in, func(s *world.State, ev []contracts.WorldEvent) error {
			events = append(events, ev...)
			if s.Tick%period == 0 {
				before := s.FieldWork()
				s.LabGroundAt(world.Cell{X: x, Y: 2, Z: 3})
				s.LabRegions()
				s.LabTickReading()
				s.WaterBudget()
				if after := s.FieldWork(); after != before {
					t.Fatalf("observation changed work at %d: %+v -> %+v", s.Tick, before, after)
				}
			}
			if s.Tick == end {
				var err error
				h, err = s.Hash()
				return err
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return h, events
	}
	h, ev := trace(1, 3)
	h2, ev2 := trace(17, 9)
	if h != h2 || !reflect.DeepEqual(ev, ev2) {
		t.Fatal("sample schedule changed history")
	}
	in.Resume, in.Checkpoints = cp, nil
	hr, tail := trace(23, 6)
	i := slices.IndexFunc(ev, func(e contracts.WorldEvent) bool { return e.Tick > resume })
	if i < 0 || h != hr || !reflect.DeepEqual(ev[i:], tail) {
		t.Fatal("restored samples changed history")
	}
}

// Measure the installed production schedule and staged commit path. A file
// checkpoint every 600 ticks is the longest production setting. The cold
// start also writes tick zero. Close and reopen the log before validating it.
type workLog struct {
	runtime.EventLog
	writes, lastBytes int
	payloadBytes      int64
	writeTime         time.Duration
}

func (l *workLog) Commit(ctx context.Context, c runtime.Commit) error {
	start := time.Now()
	if err := l.EventLog.Commit(ctx, c); err != nil {
		return err
	}
	if c.Checkpoint != nil {
		l.writes++
		l.lastBytes = len(c.Checkpoint.State)
		l.payloadBytes += int64(l.lastBytes)
		l.writeTime += time.Since(start)
	}
	return nil
}

func BenchmarkW3CatchmentStaged(b *testing.B) {
	benchmarkCatchmentStaged(b, 600, false)
}

// The unoverridden runtime config exercises the operator default, including
// the installed creature. All cases write and reopen disposable file stores.
func BenchmarkW3CatchmentStagedDefault(b *testing.B) {
	benchmarkCatchmentStaged(b, 0, true)
}

// Keep the installed creature for a like-for-like comparison with the
// default. Use -benchtime=1199x to leave the longest possible replay tail.
func BenchmarkW4CatchmentStaged600(b *testing.B) {
	benchmarkCatchmentStaged(b, 600, true)
}

func benchmarkCatchmentStaged(b *testing.B, every int, inhabitants bool) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		b.Fatal(err)
	}
	if !inhabitants {
		data.Entities = slices.DeleteFunc(data.Entities, func(e contracts.Entity) bool { return e.Kind == contracts.EntityKindCreature })
	}
	dir := b.TempDir()
	open := func() *filelog.Log {
		l, err := filelog.Open(dir, data.Manifest.WorldID, filelog.Options{})
		if err != nil {
			b.Fatal(err)
		}
		return l
	}
	store := open()
	log := &workLog{EventLog: store}
	cfg := runtime.Config{Now: func() time.Time { return time.Unix(0, 0) }, Logger: slog.New(slog.DiscardHandler), CheckpointEveryTicks: every}
	r, err := runtime.New(cfg, data, runtime.ProductionSystems(), log)
	if err != nil {
		b.Fatal(err)
	}
	if err = r.Start(b.Context()); err != nil {
		b.Fatal(err)
	}
	if every == 0 {
		every = runtime.DefaultCheckpointEveryTicks
	}
	initialBytes := log.payloadBytes
	var elapsed time.Duration
	var durations []time.Duration
	var checkTime, backlog, peakBacklog time.Duration
	for b.Loop() {
		before := time.Now()
		if err = r.Tick(b.Context()); err != nil {
			b.Fatal(err)
		}
		d := time.Since(before)
		elapsed += d
		durations = append(durations, d)
		backlog = max(0, backlog+d-100*time.Millisecond)
		peakBacklog = max(peakBacklog, backlog)
		if len(durations)%every == 0 {
			checkTime += d
		}
	}
	// Force a durable event outside the timed loop. An idle final tick
	// otherwise need not be logged, so restart could resume earlier.
	if err := r.SetPaused(b.Context(), true, "benchmark"); err != nil {
		b.Fatal(err)
	}
	if err = store.Close(); err != nil {
		b.Fatal(err)
	}
	start := time.Now()
	store = open()
	defer store.Close()
	restored, err := runtime.Restore(b.Context(), cfg, data, runtime.ProductionSystems(), store)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(time.Since(start)), "open-restore-ns")
	want, err := r.StateHash()
	if err != nil {
		b.Fatal(err)
	}
	if got, err := restored.StateHash(); err != nil || got != want {
		b.Fatalf("restored hash %s, want %s: %v", got, want, err)
	}
	cp, ok, err := store.LatestCheckpoint(b.Context(), r.WorldID())
	if err != nil || !ok || int(cp.Tick) != b.N/every*every || log.writes != 1+b.N/every || len(cp.State) != log.lastBytes {
		b.Fatalf("checkpoint %d, bytes %d, writes %d, error %v", cp.Tick, len(cp.State), log.writes, err)
	}
	var storeBytes, retainedBytes int64
	files := 0
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		storeBytes += info.Size()
		if filepath.Base(filepath.Dir(path)) == "checkpoints" {
			files++
			retainedBytes += info.Size()
		}
		return nil
	})
	if err != nil || files != min(log.writes, filelog.DefaultCheckpointsKept) {
		b.Fatalf("retained %d checkpoint files: %v", files, err)
	}
	b.ReportMetric(float64(files), "retained-checkpoints")
	b.ReportMetric(float64(retainedBytes), "retained-checkpoint-B")
	b.ReportMetric(float64(storeBytes), "retained-store-B")
	b.ReportMetric(float64(every), "cadence-ticks")
	b.ReportMetric(float64(log.payloadBytes-initialBytes), "periodic-payload-B")
	b.ReportMetric(float64(b.N)/elapsed.Seconds(), "ticks/s")
	slices.Sort(durations)
	n := len(durations)
	b.ReportMetric(float64(durations[(n-1)/2]), "p50-ns")
	b.ReportMetric(float64(durations[(n*95+99)/100-1]), "p95-ns")
	b.ReportMetric(float64(durations[(n*99+99)/100-1]), "p99-ns")
	b.ReportMetric(float64(durations[n-1]), "max-ns")
	b.ReportMetric(float64(log.lastBytes), "checkpoint-B")
	b.ReportMetric(float64(log.writes), "checkpoints")
	b.ReportMetric(float64(log.writeTime.Nanoseconds())/float64(log.writes), "checkpoint-write-ns")
	if n >= every {
		b.ReportMetric(float64(checkTime.Nanoseconds())/float64(n/every), "checkpoint-tick-ns")
	}
	b.ReportMetric(float64(peakBacklog.Nanoseconds())/1e6, "peak-backlog-ms")
	b.ReportMetric(float64(backlog.Nanoseconds())/1e6, "end-backlog-ms")
}
