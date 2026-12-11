package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/store/filelog"
	"symbios/internal/world"
)

func TestWeatherCLI(t *testing.T) {
	dir := t.TempDir()
	operator := filepath.Join(dir, "operator")
	t.Setenv("SYMBIOS_STORE", "postgres")
	t.Setenv("SYMBIOS_DATABASE_URL", "invalid operator URL")
	t.Setenv("SYMBIOS_STORE_DIR", operator)
	t.Setenv("SYMBIOS_COMMAND_FILE", filepath.Join(operator, "commands.json"))
	t.Setenv("SYMBIOS_CHECKPOINT_EVERY_TICKS", "invalid operator period")
	samples, summary := filepath.Join(dir, "samples.csv"), filepath.Join(dir, "summary.json")
	args := []string{"weather", "-world", "../../worlds/island", "-assets", "../../assets/runtime",
		"-ticks", "3100", "-sample-every", "3000", "-progress-every", "3000", "-csv", samples, "-summary", summary}
	var progress bytes.Buffer
	if err := run(args, &progress); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"3000", "3100"} {
		if !strings.Contains(progress.String(), "tick="+n+" total=3100 ") {
			t.Fatalf("missing progress at tick %s: %s", n, progress.String())
		}
	}
	if _, err := os.Stat(operator); !os.IsNotExist(err) {
		t.Fatalf("operator directory: %v", err)
	}
	b, err := os.ReadFile(samples)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if err != nil || len(rows) != 13 {
		t.Fatalf("CSV has %d rows: %v", len(rows), err)
	}
	for i, tick := range []string{"0", "3000", "3100"} {
		for j, region := range contracts.WeatherRegionValues {
			row := rows[1+4*i+j]
			if row[0] != tick || row[2] != string(region) || len(row) != len(rows[0]) {
				t.Fatal(row)
			}
		}
	}
	b, err = os.ReadFile(summary)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Seed, Ticks, InitialEntities, InitialFiniteLiters, FinalFiniteLiters, Events int64
		FinalHash, Bundle                                                            string
		Schedule                                                                     []world.ScheduleEntry
		ElapsedSeconds, TicksPerSecond                                               float64
	}
	if err := json.Unmarshal(b, &report, json.MatchCaseInsensitiveNames(true)); err != nil {
		t.Fatal(err)
	}
	if report.Ticks != 3100 || report.Seed != 20261207 || report.InitialEntities != 5 || report.InitialFiniteLiters <= 0 ||
		report.InitialFiniteLiters != report.FinalFiniteLiters || report.Events != 1 || len(report.FinalHash) != 64 || len(report.Bundle) != 64 ||
		len(report.Schedule) != 4 || report.ElapsedSeconds <= 0 || report.TicksPerSecond <= 0 {
		t.Fatal(report)
	}
	if err := run(args, io.Discard); err == nil {
		t.Fatal("overwrote the outputs of an existing experiment")
	}
}

type progressFunc func([]byte) (int, error)

func (f progressFunc) Write(p []byte) (int, error) { return f(p) }

func TestWeatherSummaryPublication(t *testing.T) {
	dir := t.TempDir()
	summary := filepath.Join(dir, "report.json")
	args := func(csv string) []string {
		return []string{"weather", "-world", "../../worlds/island", "-assets", "../../assets/runtime",
			"-ticks", "2", "-sample-every", "1", "-progress-every", "1", "-csv", filepath.Join(dir, csv), "-summary", summary}
	}
	interrupted := errors.New("simulated progress output failure")
	fail := progressFunc(func([]byte) (int, error) { return 0, interrupted })
	if err := run(args("partial.csv"), fail); !errors.Is(err, interrupted) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(summary); !os.IsNotExist(err) {
		t.Fatalf("failed experiment published the summary: %v", err)
	}
	partial, err := os.ReadFile(filepath.Join(dir, "partial.csv"))
	if err != nil || !bytes.Contains(partial, []byte("1,100,northwest,")) {
		t.Fatalf("partial observations missing: %s: %v", partial, err)
	}
	// A competing writer wins the name after preflight, during this retry.
	other := []byte("another run")
	first := true
	compete := progressFunc(func(p []byte) (int, error) {
		if first {
			first = false
			if err := os.WriteFile(summary, other, 0600); err != nil {
				return 0, err
			}
		}
		return len(p), nil
	})
	if err := run(args("retry.csv"), compete); !errors.Is(err, os.ErrExist) {
		t.Fatalf("summary publication should lose to another writer: %v", err)
	}
	// A third invocation should detect the occupied name before simulating.
	if err := run(args("conflict.csv"), fail); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected preflight conflict: %v", err)
	}
	contents, err := os.ReadFile(summary)
	if err != nil || !bytes.Equal(contents, other) {
		t.Fatalf("overwrote competing summary: %s: %v", contents, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatalf("left a temporary file or empty CSV: %v: %v", entries, err)
	}
}

func TestFailedSummaryEncodingLeavesNoReport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "summary.json")
	if err := publishSummary(path, map[string]any{"invalid": func() {}}); err == nil {
		t.Fatal("serialization of an unsupported value succeeded")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed encoding left output: %v: %v", entries, err)
	}
}

func TestWeatherRejectsBadLimits(t *testing.T) {
	for _, args := range [][]string{{}, {"other"}, {"weather", "-ticks", "-2"}, {"weather", "-sample-every", "0"}, {"weather", "-progress-every", "-1"}, {"weather", "extra"}} {
		if err := run(args, io.Discard); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

func TestWeatherSamplingAndDurableStormParity(t *testing.T) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	data.Entities = slices.DeleteFunc(data.Entities, func(e contracts.Entity) bool { return e.Kind == contracts.EntityKindCreature })
	// First actual pulse over the southeast pond, between file checkpoints.
	const stormTick = 45115
	clock := func() time.Time { return time.Unix(12345, 0) }
	type observation struct {
		events   []contracts.WorldEvent
		hash     string
		blocks   contracts.BlockSummary
		regional contracts.Environment
	}
	stream := func(period contracts.Tick) observation {
		t.Helper()
		var got observation
		lab := weatherExperiment{ticks: stormTick, period: period, writer: csv.NewWriter(io.Discard)}
		var visits int
		_, err := runtime.RunLab(data, stormTick, clock, func(s *world.State, events []contracts.WorldEvent) error {
			if int(s.Tick) != visits {
				t.Fatalf("expected tick %d, received %d", visits, s.Tick)
			}
			visits++
			for _, e := range events {
				// The callback owns no event memory. Validate and detach for comparisons.
				raw, err := contracts.Encode(e)
				if err != nil {
					return err
				}
				detached, err := contracts.Decode[contracts.WorldEvent](raw)
				if err != nil {
					return err
				}
				got.events = append(got.events, detached)
			}
			if err := lab.observe(s, events); err != nil {
				return err
			}
			if s.Tick == stormTick {
				got.hash = lab.result["finalHash"].(string)
				got.blocks, got.regional = s.BlockSummary(), s.WorldEnvironment()
				if s.LiquidLedger("water").InputIn <= 0 {
					t.Fatal("storm did not credit finite water")
				}
			}
			return nil
		})
		if err != nil || visits != stormTick+1 {
			t.Fatalf("visited %d ticks: %v", visits, err)
		}
		return got
	}
	first, second := stream(3000), stream(771)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("sample period changed the stamped event stream or final state")
	}
	if len(first.events) < 2 {
		t.Fatalf("storm produced only %d events", len(first.events))
	}
	last := first.events[len(first.events)-1]
	if last.Payload.BlocksChangedEvent == nil || last.Payload.BlocksChangedEvent.Cause != contracts.BlockChangeCauseFlow ||
		last.Tick != stormTick || first.blocks.Revision != contracts.EventCursor(last.Seq) {
		t.Fatal("missing stamped storm flow", last, first.blocks)
	}

	ctx := t.Context()
	dir := t.TempDir()
	log, err := filelog.Open(dir, data.Manifest.WorldID, filelog.Options{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := runtime.Config{Now: clock, CheckpointEveryTicks: 600}
	rt, err := runtime.New(cfg, data, runtime.ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(ctx); err != nil {
		t.Fatal(err)
	}
	for range stormTick {
		if err := rt.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	check := func(rt *runtime.Runtime) {
		t.Helper()
		hash, err := rt.StateHash()
		if err != nil || hash != first.hash {
			t.Fatalf("durable hash %s, lab hash %s: %v", hash, first.hash, err)
		}
		snap := rt.Snapshot()
		if snap.Tick != stormTick || snap.EventCursor != contracts.EventCursor(last.Seq) ||
			!reflect.DeepEqual(snap.Environment, first.regional) || !reflect.DeepEqual(snap.Blocks, first.blocks) {
			t.Fatalf("durable snapshot differs at tick %d", snap.Tick)
		}
	}
	check(rt)
	durable, more, err := log.After(ctx, data.Manifest.WorldID, 0, len(first.events))
	if err != nil || more || len(durable) != len(first.events) {
		t.Fatalf("file event count %d, more %t: %v", len(durable), more, err)
	}
	// Each online process announces a fresh observer epoch; every other field,
	// including wall/simulated time, sequence, event payload and block stamps, agrees.
	if durable[0].Payload.WorldStartedEvent.Epoch != rt.Epoch() {
		t.Fatal("durable cold start omitted its epoch")
	}
	durable[0].Payload.WorldStartedEvent.Epoch = first.events[0].Payload.WorldStartedEvent.Epoch
	for i, event := range durable {
		actual, err := contracts.Encode(event)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := contracts.Encode(first.events[i])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(actual, expected) {
			t.Fatalf("durable event %d: %s; lab: %s", i, actual, expected)
		}
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := filelog.Open(dir, data.Manifest.WorldID, filelog.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	cp, ok, err := reopened.LatestCheckpoint(ctx, data.Manifest.WorldID)
	if err != nil || !ok || cp.Tick != 45000 || cp.EventCursor >= contracts.EventCursor(last.Seq) {
		t.Fatalf("expected a file checkpoint preceding the storm event: tick %d cursor %d: %v", cp.Tick, cp.EventCursor, err)
	}
	restored, err := runtime.Restore(ctx, cfg, data, runtime.ProductionSystems(), reopened)
	if err != nil {
		t.Fatal(err)
	}
	check(restored)
}
