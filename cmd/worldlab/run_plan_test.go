package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func w7Plan(t *testing.T, key c.LabRunKey) runPlan {
	t.Helper()
	p, err := buildRun(key)
	if err != nil {
		t.Fatal(err)
	}
	if p.key.Seed != p.data.Manifest.Seed || p.key.Arm == "" || p.period != 3000 || p.end <= 0 {
		t.Fatalf("invalid plan %v period %d end %d", p.key, p.period, p.end)
	}
	return p
}

func TestW7PlanParity(t *testing.T) {
	t.Run("irrigation", func(t *testing.T) {
		for _, arm := range []string{"control", "treatment"} {
			p := w7Plan(t, c.LabRunKey{Family: "hydrology", CaseID: "irrigation", Arm: arm})
			d, in, err := experimentFor("irrigation", arm)
			if err != nil {
				t.Fatal(err)
			}
			if p.key.Seed != 20261211 || p.end != 72000 || !slices.Equal(p.samples, []c.Tick{1, 20, 21, 25, 100, 3000, 36000}) || !slices.Contains(p.checkpoints, 100) || len(p.sites) != 3 || p.sites[1].Support != bed(19, 3, 7) {
				t.Fatalf("irrigation settings %v %v %v %v", p.key, p.samples, p.checkpoints, p.sites)
			}
			checkW7Opening(t, p, d, in, vegetationNow, 100)
		}
	})
}

// Compare detached state, ordered events and lineage on the same schedule.
func checkW7Opening(t *testing.T, p runPlan, d runtime.WorldData, in runtime.LabInputs, now func() time.Time, until c.Tick) {
	t.Helper()
	if p.data.Bundle.ID() != d.Bundle.ID() || !reflect.DeepEqual(p.data.Entities, d.Entities) || !p.now().Equal(now()) ||
		!reflect.DeepEqual(p.in.Trace, in.Trace) || p.in.MeasureTransfers != in.MeasureTransfers || !slices.Equal(p.in.Rain, in.Rain) ||
		len(p.in.Commands) != len(in.Commands) || len(in.Commands) > 0 && !reflect.DeepEqual(p.in.Commands, in.Commands) {
		t.Fatal("opening, time or input lists differ")
	}
	type result struct {
		hash    string
		cursor  c.EventCursor
		events  []c.WorldEvent
		lineage []c.LabLineageEntry
	}
	run := func(d runtime.WorldData, in runtime.LabInputs, now func() time.Time) (r result) {
		in.OnLineage = func(rows []c.LabLineageEntry) error { r.lineage = append(r.lineage, rows...); return nil }
		_, err := runtime.RunLabWithInputs(d, until, now, in, func(s *world.State, events []c.WorldEvent) error {
			r.events = append(r.events, events...)
			if s.Tick == until {
				if p.key.Family == "workshop" && p.key.CaseID == "workshop" {
					kiln := s.Entity("ent_000005")
					if kiln == nil || kiln.Job == nil || kiln.Job.State != "running" || kiln.Job.DueTick != 72160 {
						t.Fatal("kiln is not processing the recorded batch")
					}
				}
				hash, err := s.Hash()
				r.hash, r.cursor = string(hash), s.DurableCursor()
				return err
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if !reflect.DeepEqual(run(d, in, now), run(p.data, p.in, p.now)) {
		t.Fatalf("diverged through %d", until)
	}
}

func TestW7PlanParityFamilies(t *testing.T) {
	t.Run("weather", func(t *testing.T) {
		p := w7Plan(t, c.LabRunKey{Family: "weather", CaseID: "island"})
		d, err := weatherWorld(labPath("worlds/island"), labPath(layoutAssets))
		if err != nil {
			t.Fatal(err)
		}
		if p.end != seasonalTicks || len(p.in.Commands) != 0 {
			t.Fatal(p.end)
		}
		checkW7Opening(t, p, d, runtime.LabInputs{}, func() time.Time { return time.Unix(0, 0) }, 5)
	})
	t.Run("hydrology-island", func(t *testing.T) {
		p := w7Plan(t, c.LabRunKey{Family: "hydrology", CaseID: "island"})
		d, in, err := experimentFor("island", "")
		if err != nil {
			t.Fatal(err)
		}
		if p.end != seasonalTicks || len(p.sites) == 0 || !slices.Contains(p.checkpoints, day47) {
			t.Fatal(p.end, p.sites)
		}
		checkW7Opening(t, p, d, in, vegetationNow, 5)
	})
	for _, key := range []c.LabRunKey{
		{Family: "vegetation", CaseID: "lineage", Arm: "seeded", Seed: 20261208},
		{Family: "vegetation", CaseID: "island", Arm: "single", Seed: 20261211},
		{Family: "vegetation", CaseID: "seasons", Arm: "single", Seed: 20261211},
	} {
		t.Run("vegetation-"+key.CaseID, func(t *testing.T) {
			p := w7Plan(t, key)
			_, duration := vegetationDesign(key.CaseID)
			native, err := prepareVegetation(key.CaseID, key.Arm, uint64(key.Seed), duration, 3000)
			if err != nil {
				t.Fatal(err)
			}
			if p.end != duration || key.CaseID == "island" && p.end != 180*gardenDay-gardenDay/4 || !reflect.DeepEqual(p.regions, native.report.Vegetation.Inputs.Regions) {
				t.Fatal(p.end)
			}
			until := c.Tick(5)
			if key.CaseID == "lineage" {
				if p.in.Trace == nil || !p.in.MeasureTransfers {
					t.Fatal("lost trace")
				}
				until = 6000
			}
			checkW7Opening(t, p, native.data, native.in, vegetationNow, until)
		})
	}
	t.Run("geology", func(t *testing.T) {
		p := w7Plan(t, c.LabRunKey{Family: "geology", CaseID: "scarcity"})
		native, err := scarcityTrip(20261207)
		if err != nil {
			t.Fatal(err)
		}
		checkW7Opening(t, p, native.data, native.inputs, vegetationNow, 605)
		for _, tc := range []struct {
			name, arm string
			end, mid  c.Tick
			commands  int
		}{
			{"gather", "island", 2000, 1020, 5}, {"gather", "nodes", 288020, 36000, 3}, {"crops", "single", 2900, 610, 10}, {"prospect", "single", 6491000, 3740, 23},
		} {
			q := w7Plan(t, c.LabRunKey{Family: "geology", CaseID: tc.name, Arm: tc.arm})
			if q.end != tc.end || !slices.Contains(q.checkpoints, tc.mid) || len(q.in.Commands) != tc.commands {
				t.Fatal(q.key, q.end, q.checkpoints, len(q.in.Commands))
			}
		}
		q := w7Plan(t, c.LabRunKey{Family: "geology", CaseID: "ecology", Arm: "peat-dig", Seed: 20261208})
		if len(q.in.Commands) != 1 || len(q.regions) == 0 || !slices.Contains(q.samples, 21) {
			t.Fatal("missing ground comparison")
		}
	})
	t.Run("workshop", func(t *testing.T) {
		r, err := prepareWorkshop(labPath("docs/superpowers/evidence/2026-12-15-w6/commands.jsonl"), "")
		if err != nil {
			t.Fatal(err)
		}
		p, err := buildWorkshopRun(r.in.Commands)
		if err != nil {
			t.Fatal(err)
		}
		if p.end != r.end || !slices.Contains(p.checkpoints, 72159) || !slices.Contains(p.checkpoints, 72160) {
			t.Fatal("missing running station or deadline", p.checkpoints)
		}
		checkW7Opening(t, p, r.data, r.in, vegetationNow, 71560)
		cmds := slices.Clone(r.in.Commands)
		cmds[0].Command.ObservedTick++
		if _, err := buildWorkshopRun(cmds); err == nil {
			t.Fatal("wrong observation accepted")
		}
		empty, err := buildWorkshopRun([]c.LabCommand{})
		if err != nil || len(empty.in.Commands) != 0 || !empty.in.MeasureTransfers {
			t.Fatal("lost explicit empty fork", err)
		}
	})
	t.Run("home", func(t *testing.T) {
		r, err := prepareTrip("home", labPath(tripCommands["home"]), "")
		if err != nil {
			t.Fatal(err)
		}
		p := w7Plan(t, c.LabRunKey{Family: "workshop", CaseID: "home", Arm: "single", Seed: workshopSeed})
		if p.key.CaseID != "home" || p.end != r.end || p.end != homeEnd || !slices.Equal(p.checkpoints, r.ticks) || p.workshop.input != r.input {
			t.Fatal("home plan drifts from the native trip", p.key, p.end, p.checkpoints)
		}
		forked, err := buildTripRun("home", r.in.Commands)
		if err != nil || forked.key != p.key || forked.workshop.input != r.input {
			t.Fatal("home fork drifts", err, forked.key)
		}
		// The two cases bind different identities over the same commands.
		other, err := buildTripRun("workshop", r.in.Commands)
		if err != nil || other.workshop.input == r.input {
			t.Fatal("home and workshop identities collide", err)
		}
		checkW7Opening(t, p, r.data, r.in, vegetationNow, r.ticks[1])
	})
}

func TestW7PlanRejectUnknown(t *testing.T) {
	for _, k := range []c.LabRunKey{{CaseID: "island"}, {Family: "weather", CaseID: "traps"}, {Family: "hydrology", CaseID: "irrigation"}, {Family: "hydrology", CaseID: "irrigation", Arm: "control", Seed: 1}, {Family: "vegetation", CaseID: "grove", Arm: "invalid"}, {Family: "geology", CaseID: "gather", Arm: "both"}, {Family: "workshop", CaseID: "workshop", Seed: 2}, {Family: "workshop", CaseID: "home", Arm: "pair"}, {Family: "workshop", CaseID: "cottage", Arm: "single"}} {
		if _, err := buildRun(k); err == nil {
			t.Fatalf("accepted %v", k)
		}
	}
}

func TestW7PlanNative(t *testing.T) {
	t.Run("vegetation", func(t *testing.T) {
		dir := t.TempDir()
		p := w7Plan(t, c.LabRunKey{Family: "vegetation", CaseID: "products", Arm: "material.wheat-eligible", Seed: 20261208})
		p.nativeDir = filepath.Join(dir, "native")
		recording := filepath.Join(dir, "recording")
		index, err := recordRun(p, recording)
		if err != nil {
			t.Fatal(err)
		}
		native := p.vegetation.report
		if _, err := verifyArm(p.vegetation, native, nil); err != nil {
			t.Fatal(err)
		}
		if !native.Passed || native.FinalHash != index.Checkpoints[len(index.Checkpoints)-1].Hash || native.Vegetation.EventDigest != index.EventDigest {
			t.Fatal("native verifier drift", native.FirstViolation)
		}
		if err := replayRun(recording, filepath.Join(dir, "replay")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(p.nativeDir, "run.json")); !os.IsNotExist(err) {
			t.Fatal("mixed native and W7 files")
		}
		raw := bytes.TrimSpace(evidence(t, p.nativeDir, "samples.jsonl"))
		rows := bytes.Split(raw, []byte("\n"))
		last, err := c.Decode[c.LabVegetationSample](rows[len(rows)-1])
		if err != nil {
			t.Fatal(err)
		}
		if err := walkHistory(recording, func(h c.LabHistorySample) error {
			if h.Tick == last.Tick && (!reflect.DeepEqual(h.Regions, last.Regions) || h.Budget != last.Budget) {
				t.Error("different closing population or budget")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("workshop", func(t *testing.T) {
		dir := t.TempDir()
		p, err := buildWorkshopRun(workshopSmokeInputs(t).Commands)
		if err != nil {
			t.Fatal(err)
		}
		p.nativeDir = filepath.Join(dir, "native")
		index, err := recordRun(p, filepath.Join(dir, "recording"))
		if err != nil {
			t.Fatal(err)
		}
		r, err := readWorkshop(p.nativeDir)
		if err != nil {
			t.Fatal(err)
		}
		if r.windows[len(r.windows)-1].hash != index.Checkpoints[len(index.Checkpoints)-1].Hash {
			t.Fatal("different closing workshop state")
		}
		if _, err := r.resume(1); err != nil {
			t.Fatal(err)
		}
	})
	// The suite's home row, through the runner's own path: the W7 recording
	// drives the native home trial, which verify-home then judges.
	t.Run("home", func(t *testing.T) {
		i := slices.IndexFunc(fullChecks(), func(v suiteCase) bool { return v.key.Family == "workshop" && v.key.CaseID == "home" })
		if i < 0 {
			t.Fatal("no home row")
		}
		v := fullChecks()[i]
		row := c.LabSuiteRow{Key: v.key, DurationTicks: v.ticks, Directory: v.dir, Checks: v.checks, Reproducibility: "untested", Judgment: "unjudged", Failures: []c.LabFailure{}}
		var proof bytes.Buffer
		s := &suiteRunner{root: t.TempDir(), log: &proof}
		index, err := s.native(&row)
		if err := s.finish(&row, index, err); err != nil {
			t.Fatal(err)
		}
		if row.Error != nil || !row.Complete || row.Judgment != "passed" || row.Reproducibility != "passed" || suiteExit(c.LabSuite{Rows: []c.LabSuiteRow{row}}) != 0 {
			t.Fatal("home row failed", row, proof.String())
		}
		if !bytes.Contains(proof.Bytes(), []byte("verified 8 home milestones")) || !bytes.Contains(proof.Bytes(), []byte(index.Checkpoints[len(index.Checkpoints)-1].Hash)) {
			t.Fatal("native home verifier drift", proof.String())
		}
		if err := replayRun(s.path(&row), filepath.Join(t.TempDir(), "replay")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("geology", func(t *testing.T) {
		dir := t.TempDir()
		p := w7Plan(t, c.LabRunKey{Family: "geology", CaseID: "gather", Arm: "nodes"})
		var proof bytes.Buffer
		p.nativeDir, p.log = filepath.Join(dir, "native"), &proof
		index, err := recordRun(p, filepath.Join(dir, "recording"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(proof.Bytes(), []byte("verified end=288020")) || !bytes.Contains(proof.Bytes(), []byte(index.Checkpoints[len(index.Checkpoints)-1].Hash)) {
			t.Fatal("geology proof missing")
		}
	})
}
