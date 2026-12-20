package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7ReplayIntegrity(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "source")
	p := irrigationPlan(t, "treatment")
	index, err := recordRun(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	modify := func(t *testing.T, name string, data []byte) {
		t.Helper()
		path := filepath.Join(dir, name)
		old := recordedBytes(t, dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.WriteFile(path, old, 0600); err != nil {
				t.Fatal(err)
			}
		})
	}
	rewrite := func(t *testing.T, change func(*c.LabRun)) {
		t.Helper()
		r, err := c.Decode[c.LabRun](recordedBytes(t, dir, "run.json"))
		if err != nil {
			t.Fatal(err)
		}
		change(&r)
		b, err := c.Encode(r)
		if err != nil {
			t.Fatal(err)
		}
		modify(t, "run.json", b)
	}
	for name, change := range map[string]func(*c.LabRun){
		"opening":    func(r *c.LabRun) { r.EntitiesDigest = digest(nil) },
		"cursor":     func(r *c.LabRun) { r.Checkpoints[1].EventCursor++ },
		"schedule":   func(r *c.LabRun) { r.Schedule[0].Version++ },
		"completion": func(r *c.LabRun) { r.Complete = false },
	} {
		t.Run(name, func(t *testing.T) {
			rewrite(t, change)
			if err := replayRun(dir, filepath.Join(root, name)); err == nil {
				t.Fatalf("accepted changed %s", name)
			}
		})
	}
	for _, name := range []string{checkpointName(100), "history.jsonl", "commands.jsonl", "sites.csv"} {
		t.Run(name, func(t *testing.T) {
			original := recordedBytes(t, dir, name)
			original[len(original)/2] ^= 1
			modify(t, name, original)
			if err := replayRun(dir, filepath.Join(root, name)); err == nil {
				t.Fatalf("accepted corrupt %s", name)
			}
		})
	}
	t.Run("missing", func(t *testing.T) {
		path := filepath.Join(dir, "history.jsonl")
		if err := os.Rename(path, path+".moved"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := loadRun(dir); err == nil {
			t.Fatal("loaded incomplete recording")
		}
		if err := os.Rename(path+".moved", path); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("entities differ but bundle matches", func(t *testing.T) {
		q := irrigationPlan(t, "treatment")
		q.data.Entities[0].Transform.Position.X += .125
		if _, err := verifiedPrefix(q, dir, index, 0); err == nil {
			t.Fatal("accepted a different roster under the same bundle")
		}
	})
	t.Run("cut inside divergent interval", func(t *testing.T) {
		bad := index
		bad.EventDigests = append([]c.LabDigest(nil), index.EventDigests...)
		for i, tick := range bad.CheckpointTicks {
			if tick == 25 {
				bad.EventDigests[i] = digest([]byte("different order"))
			}
		}
		if _, err := verifiedPrefix(p, dir, bad, 23); err == nil || !strings.Contains(err.Error(), "21..25") {
			t.Fatalf("unauthenticated prefix at 23: %v", err)
		}
	})
	t.Run("event order", func(t *testing.T) {
		rewrite(t, func(r *c.LabRun) {
			r.EventDigests[1] = digest([]byte("different order"))
			r.EvidenceDigest, err = evidenceDigest(*r)
			if err != nil {
				t.Fatal(err)
			}
		})
		err := replayRun(dir, filepath.Join(root, "changed"))
		if err == nil || !strings.Contains(err.Error(), "0..1") || !strings.Contains(err.Error(), "event") {
			t.Fatalf("missing first interval diagnostic: %v", err)
		}
	})
	t.Run("machine measurements", func(t *testing.T) {
		rewrite(t, func(r *c.LabRun) { r.Metrics.ElapsedMillis++ })
		out := filepath.Join(root, "repeat")
		if err := replayRun(dir, out); err != nil {
			t.Fatal(err)
		}
		if _, r, err := loadRun(out); err != nil || r.EvidenceDigest != index.EvidenceDigest {
			t.Fatalf("repeated evidence mismatch: %v", err)
		}
		if err := replayRun(dir, out); err == nil {
			t.Fatal("overwrote replay")
		}
	})
}

func TestW7ReplayLineageBetweenCheckpoints(t *testing.T) {
	p, err := buildRun(c.LabRunKey{Family: "vegetation", CaseID: "lineage", Arm: "seeded", Seed: 20261208})
	if err != nil {
		t.Fatal(err)
	}
	p.end, p.samples, p.checkpoints, p.in.Rain = 6000, nil, nil, nil
	forceRain(&p.in, 0, p.end, 1)
	root := t.TempDir()
	dir := filepath.Join(root, "parent")
	r, err := recordRun(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.CheckpointTicks) != 3 || r.CheckpointTicks[1] != 3000 || r.LineageDigest == nil {
		t.Fatal("missing trace or midpoint")
	}
	const cut = 3003
	proof, err := verifiedPrefix(p, dir, r, cut)
	if err != nil || proof.LineageDigest == nil || proof.CutTick != cut {
		t.Fatalf("missing proof: %v", err)
	}
	child, err := editedPlan(p, cut, forkEdits{rain: []c.LabRainInterval{}})
	if err != nil {
		t.Fatal(err)
	}
	proof.Edited = true
	child.parent = proof
	path := filepath.Join(root, "child")
	if _, err := recordRun(child, path); err != nil {
		t.Fatal(err)
	}
	if err := replayRun(path, filepath.Join(root, "repeat")); err != nil {
		t.Fatal(err)
	}
	for _, component := range []string{"trace", "cursor", "events"} {
		t.Run(component, func(t *testing.T) {
			bad := *proof
			switch component {
			case "trace":
				bad.LineageDigest = new(digest(nil))
			case "cursor":
				bad.EventCursor++
			case "events":
				bad.EventDigest = digest(nil)
			}
			child.parent = &bad
			out := filepath.Join(root, component)
			if _, err := recordRun(child, out); err == nil || !strings.Contains(err.Error(), "prefix") {
				t.Fatalf("accepted invalid %s proof: %v", component, err)
			}
			if _, err := os.Stat(filepath.Join(out, "run.json")); !os.IsNotExist(err) {
				t.Fatal("published incomplete recording")
			}
		})
	}
}
