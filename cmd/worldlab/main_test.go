package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"flag"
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
	if bytes.Contains(b, []byte(`"soilEnabled"`)) {
		t.Fatal("obsolete soilEnabled flag in weather report")
	}
	var report struct {
		Seed, Ticks, InitialEntities, InitialFiniteLiters, FinalFiniteLiters, Events int64
		FinalHash, Bundle                                                            string
		WaterResidualMl, WaterResidualUl                                             *int64
		Schedule                                                                     []world.ScheduleEntry
		ElapsedSeconds, TicksPerSecond                                               float64
	}
	if err := json.Unmarshal(b, &report, json.MatchCaseInsensitiveNames(true)); err != nil {
		t.Fatal(err)
	}
	data, err := weatherWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	trace := newWeatherTrace(t, data)
	trace.advance(t, 3100)
	budget := trace.state.WaterBudget()
	if report.Ticks != 3100 || report.Seed != 20261207 || report.InitialEntities != 14 || report.InitialFiniteLiters <= 0 ||
		report.InitialFiniteLiters*1000 != budget.OpeningFiniteML || report.FinalFiniteLiters*1000 != budget.FiniteML || budget.FieldOutML <= 0 ||
		report.WaterResidualMl == nil || *report.WaterResidualMl != 0 || report.WaterResidualUl == nil || *report.WaterResidualUl != 0 ||
		report.Events != int64(trace.state.DurableCursor()) || report.FinalHash != trace.hash(t) || report.Bundle != data.Bundle.ID() ||
		!slices.Equal(report.Schedule, trace.kernel.Schedule()) || report.ElapsedSeconds <= 0 || report.TicksPerSecond <= 0 {
		t.Fatalf("unexpected weather report %+v", report)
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
	data, err := runtime.LoadLabWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	data.Entities = slices.DeleteFunc(data.Entities, func(e contracts.Entity) bool { return e.Kind == contracts.EntityKindCreature })
	// First southeast pulse. A rain credit alone need not draft a flow.
	const stormTick = 54250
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
			if len(s.LiquidInputs()) != 0 || s.LiquidLedger("water").InputIn != 0 {
				t.Fatalf("weather created an external source at tick %d", s.Tick)
			}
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
				if budget := s.WaterBudget(); budget.AdmittedRainML <= 0 || budget.OtherInputsML != 0 ||
					lab.result["admittedRainMl"] != budget.AdmittedRainML || lab.result["excludedRainMl"] != budget.ExcludedRainML {
					t.Fatal("storm did not credit the fields", budget)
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
	const checkpointPeriod = 600
	const checkpoint = stormTick / checkpointPeriod * checkpointPeriod
	trace := newWeatherTrace(t, data)
	trace.advance(t, checkpoint)
	wantCursor, wantHash := trace.state.DurableCursor(), trace.hash(t)
	// A restart resumes at the last durable tick, even when the
	// experiment continues through an event-free tail.
	resume := max(contracts.Tick(checkpoint), first.events[len(first.events)-1].Tick)
	trace.advance(t, resume)
	resumeHash, resumeCursor := trace.hash(t), trace.state.DurableCursor()
	trace.advance(t, stormTick)
	if first.hash != trace.hash(t) || trace.state.DurableCursor() != contracts.EventCursor(len(first.events)) {
		t.Fatalf("lab differs from kernel at %d", stormTick)
	}

	ctx := t.Context()
	dir := t.TempDir()
	log, err := filelog.Open(dir, data.Manifest.WorldID, filelog.Options{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := runtime.Config{Now: clock, CheckpointEveryTicks: checkpointPeriod}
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
	hash, err := rt.StateHash()
	if err != nil || hash != first.hash {
		t.Fatalf("durable hash %s, lab hash %s: %v", hash, first.hash, err)
	}
	snap := rt.Snapshot()
	if snap.Tick != stormTick || snap.EventCursor != trace.state.DurableCursor() ||
		!reflect.DeepEqual(snap.Environment, first.regional) || !reflect.DeepEqual(snap.Blocks, first.blocks) {
		t.Fatalf("durable snapshot differs at tick %d", snap.Tick)
	}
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
	if err != nil || !ok || cp.Tick != checkpoint || cp.EventCursor != wantCursor {
		t.Fatalf("file checkpoint tick %d cursor %d: %v", cp.Tick, cp.EventCursor, err)
	}
	saved, err := world.RestoreCheckpoint(cp.State, data.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	if h, err := saved.Hash(); err != nil || h != wantHash {
		t.Fatalf("checkpoint hash %s, expected %s: %v", h, wantHash, err)
	}
	restored, err := runtime.Restore(ctx, cfg, data, runtime.ProductionSystems(), reopened)
	if err != nil {
		t.Fatal(err)
	}
	if snap := restored.Snapshot(); snap.Tick != resume || snap.EventCursor != resumeCursor {
		t.Fatalf("resume tick %d, cursor %d, expected %d/%d", snap.Tick, snap.EventCursor, resume, resumeCursor)
	}
	if h, err := restored.StateHash(); err != nil || h != resumeHash {
		t.Fatalf("replayed hash %s, expected %s: %v", h, resumeHash, err)
	}
}

// A direct kernel trace has no runtime log, sampler or socket. Count the
// cold start and stamp the kernel's world drafts independently of RunLab.
type weatherTrace struct {
	state  *world.State
	kernel *world.Kernel
}

func newWeatherTrace(t *testing.T, data runtime.WorldData) weatherTrace {
	t.Helper()
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	k, err := world.NewKernel(s, append(runtime.ProductionSystems(), world.ActionSystem{}))
	if err != nil {
		t.Fatal(err)
	}
	s.SetDurableCursor(1)
	return weatherTrace{s, k}
}

func (trace weatherTrace) advance(t *testing.T, target contracts.Tick) []contracts.WorldEvent {
	t.Helper()
	s := trace.state
	var events []contracts.WorldEvent
	for s.Tick < target {
		out, err := trace.kernel.Step(s)
		if err != nil {
			t.Fatal(err)
		}
		for _, draft := range out.Events {
			// The W2.2 island has seasons: its ice, leaf and snow cover
			// changes are stamped as the runtime stamps them.
			seq := contracts.EventSeq(s.DurableCursor() + 1)
			switch flow, snow := draft.Payload.BlocksChangedEvent, draft.Payload.SnowCoverChangedEvent; {
			case flow != nil && slices.Contains([]contracts.BlockChangeCause{contracts.BlockChangeCauseFlow, contracts.BlockChangeCauseIce, contracts.BlockChangeCauseVegetation}, flow.Cause):
				if err := s.StampBlocks(seq, flow); err != nil {
					t.Fatal(err)
				}
			case snow != nil:
				if err := s.StampSnow(seq); err != nil {
					t.Fatal(err)
				}
			default:
				t.Fatalf("unexpected weather event at %d", s.Tick)
			}
			s.SetDurableCursor(contracts.EventCursor(seq))
			events = append(events, contracts.WorldEvent{Seq: seq, Tick: s.Tick, Payload: draft.Payload})
		}
	}
	return events
}

func (trace weatherTrace) hash(t *testing.T) string {
	t.Helper()
	h, err := trace.state.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHydrologyUsage(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"hydrology", "-h"}, &out); !errors.Is(err, flag.ErrHelp) || !strings.Contains(out.String(), "-sample-every") {
		t.Fatal(err, out.String())
	}
}

func TestWorkshopCLI(t *testing.T) {
	for _, args := range [][]string{{"workshop"}, {"verify-workshop"}, {"verify-workshop", "-out", "x", "-window", "0"}, {"workshop", "-commands", "x", "-out", "y", "-seed", "42"}} {
		if run(args, io.Discard) == nil {
			t.Fatal(args)
		}
	}
	cmds := workshopSmokeInputs(t).Commands
	for _, test := range []struct {
		name   string
		change func(*contracts.LabCommand)
	}{
		{"zero", func(x *contracts.LabCommand) { x.SubmitTick = 0 }},
		{"duplicate", func(x *contracts.LabCommand) { x.Command.CommandID = cmds[1].Command.CommandID }},
		{"unordered", func(x *contracts.LabCommand) {
			x.SubmitTick = cmds[1].SubmitTick + 1
			x.Command.ObservedTick = x.SubmitTick - 1
		}},
		{"wrong sighting", func(x *contracts.LabCommand) { x.Command.ObservedTick++ }},
		{"invalid", func(x *contracts.LabCommand) { x.Command.CommandID = "bad" }},
	} {
		entries := slices.Clone(cmds)
		test.change(&entries[0])
		var raw bytes.Buffer
		for _, entry := range entries {
			b, err := contracts.Marshal(entry)
			if err != nil {
				t.Fatal(err)
			}
			raw.Write(b)
			raw.WriteByte('\n')
		}
		if _, err := workshopCommands(&raw); err == nil {
			t.Fatal(test.name)
		}
	}
}
