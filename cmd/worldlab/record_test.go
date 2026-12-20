package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func irrigationPlan(t *testing.T, arm string) runPlan {
	t.Helper()
	p, err := buildRun(c.LabRunKey{Family: "hydrology", CaseID: "irrigation", Arm: arm, Seed: 20261211})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func recordedBytes(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestW7RecordIrrigation(t *testing.T) {
	for _, arm := range []string{"treatment", "control"} {
		t.Run(arm, func(t *testing.T) {
			p := irrigationPlan(t, arm)
			d, err := hydrologyCase("irrigation")
			if err != nil {
				t.Fatal(err)
			}
			native := newTrial(d, arm, p.data, p.in, d.duration, 3000, t.TempDir())
			if err := native.run(p.data, p.in); err != nil {
				t.Fatal(err)
			}
			var got *trial
			p.trial = &got
			dir := filepath.Join(t.TempDir(), "recording")
			index, err := recordRun(p, dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(dir, "history.jsonl")); !os.IsNotExist(err) {
				t.Fatal("uncompressed duplicate history")
			}
			if _, err := os.Stat(filepath.Join(dir, "history.jsonl.gz")); err != nil {
				t.Fatal(err)
			}
			if !index.Complete || index.Judgment != "unjudged" || index.Key.Seed != 20261211 || index.DurationTicks != 72000 ||
				!slices.Contains(index.ComparisonTicks, c.Tick(20)) || !slices.Contains(index.CheckpointTicks, c.Tick(100)) {
				t.Fatalf("wrong trial identity or timeline: %+v", index)
			}
			if !reflect.DeepEqual(got.first, native.first) || !reflect.DeepEqual(got.actions, native.actions) || !reflect.DeepEqual(got.samples[p.end], native.samples[p.end]) ||
				index.Checkpoints[len(index.Checkpoints)-1].Hash != native.report.FinalHash {
				t.Fatalf("different native readings, first=%v, actions=%v, final plant=%+v", got.first, got.actions, got.samples[p.end].Sites["plant"])
			}
			if arm == "treatment" && (got.actions["cmd_trial0000"] != 21 || got.first["section_inundated"] != 25) {
				t.Fatalf("missing cut or inundation: %v %v", got.actions, got.first)
			}
			for _, name := range []string{"sites.csv", "regions.csv", "budget.csv", "bodies.csv"} {
				r, err := gzip.NewReader(bytes.NewReader(recordedBytes(t, dir, name+".gz")))
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(r)
				if err != nil || r.Close() != nil {
					t.Fatalf("invalid compressed %s: %v", name, err)
				}
				if !bytes.Equal(data, recordedBytes(t, native.dir, name)) {
					t.Errorf("different %s", name)
				}
			}
			if arm == "control" && len(recordedBytes(t, dir, "commands.jsonl")) != 0 {
				t.Fatal("control must have an explicit empty command log")
			}
			if _, err := recordRun(p, dir); err == nil {
				t.Fatal("overwrote existing recording")
			}
		})
	}
}
