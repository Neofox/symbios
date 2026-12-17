package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func evidence(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestW4Cases(t *testing.T) {
	for _, name := range []string{"lineage", "competition", "geometry", "grove", "products", "forest-island", "forest-basins"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), name)
			end := "6001"
			if name == "products" {
				end = "2999"
			}
			requested, _ := strconv.ParseInt(end, 10, 64)
			args := []string{"vegetation", "-case", name, "-seed", "20261211", "-ticks", end, "-sample-every", "6000", "-out", dir}
			if err := run(args, io.Discard); err != nil {
				t.Fatal(err)
			}
			if err := run(args, io.Discard); err == nil {
				t.Fatal("overwrote evidence")
			}
			arms, err := os.ReadDir(dir)
			if err != nil || len(arms) == 0 {
				t.Fatal(arms, err)
			}
			for _, arm := range arms {
				path := filepath.Join(dir, arm.Name())
				r, err := c.Decode[c.LabReport](evidence(t, path, "report.json"))
				if err != nil || r.Vegetation == nil || r.Vegetation.Complete || r.Passed || r.FirstViolation != nil {
					t.Fatal(path, err, r.FirstViolation)
				}
				if name == "forest-island" || name == "forest-basins" {
					if slices.Contains(r.Vegetation.Inputs.Roster, "ent_gardener") || len(r.Commands)+len(r.Rain) > 0 || len(r.Vegetation.Inputs.Regions[0].Supports) != 64 {
						t.Fatal(path)
					}
				}
				rows, err := csv.NewReader(bytes.NewReader(evidence(t, path, "budgets.csv"))).ReadAll()
				if err != nil || len(rows) < 5 || rows[len(rows)-1][0] != end {
					t.Fatal(path, err, len(rows))
				}
				lines := bytes.Split(bytes.TrimSpace(evidence(t, path, "samples.jsonl")), []byte("\n"))
				for i, line := range lines {
					row, err := c.Decode[c.LabVegetationSample](line)
					if err != nil || row.Budget.MassResidual != 0 || row.Budget.NutrientResidual != 0 || row.Nutrients.Residual != 0 || row.Budget.WaterResidualUl != 0 || row.Budget.WaterResidualMl != 0 {
						t.Fatal(path, err, row)
					}
					if i == 0 && row.Tick != 0 || i == len(lines)-1 && row.Tick != c.Tick(requested) {
						t.Fatal(row.Tick)
					}
					var counted int64
					for _, sp := range row.Regions[0].Species {
						for _, stage := range sp.Stages {
							if stage.Stage != "seed" {
								counted += stage.Biomass
							}
							if arm.Name() == "empty" && stage.Count != 0 {
								t.Fatal(row)
							}
						}
					}
					if counted != row.Budget.LiveMass {
						t.Fatal(row)
					}
				}
			}
		})
	}
}

func TestW4CasesKernel(t *testing.T) {
	for _, name := range []string{"lineage", "competition", "geometry", "grove", "forest-island", "forest-basins", "scale"} {
		names, _ := vegetationDesign(name)
		for _, arm := range names {
			t.Run(name+"/"+arm, func(t *testing.T) {
				d, in, err := vegetationCase(name, arm, 20261211)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range d.Entities {
					if (name == "forest-island" || name == "forest-basins") && e.Kind == "creature" {
						t.Fatal(e)
					}
				}
				end := c.Tick(3000)
				if name == "geometry" {
					end = 75000
				}
				var completed int
				_, err = runtime.RunLabWithInputs(d, end, func() time.Time { return time.Unix(1800000000, 0) }, in, func(s *world.State, events []c.WorldEvent) error {
					for _, ev := range events {
						if a := ev.Payload.ActionStatusChangedEvent; a != nil {
							if a.ReasonCode != nil {
								t.Fatal(s.Tick, a.Status, *a.ReasonCode)
							}
							if a.Status == "completed" {
								completed++
								t.Log(s.Tick, a.Kind)
							}
						}
					}
					if s.Tick == end {
						sample := s.VegetationSample()
						if name == "forest-island" || name == "forest-basins" {
							regions, err := vegetationRegions(name, arm, d, s)
							if err != nil {
								t.Fatal(err)
							}
							t.Log(regions[0].Supports[0])
						}
						if _, err := c.Encode(sample); err != nil {
							t.Fatal(err)
						}
						if sample.Tick != end || sample.Budget.MassResidual != 0 || sample.Budget.NutrientResidual != 0 {
							t.Fatal(sample)
						}
					}
					return nil
				})
				if err != nil || completed != len(in.Commands) {
					t.Fatal(err, completed, len(in.Commands))
				}
			})
		}
	}
}

func TestW4CasesReceipts(t *testing.T) {
	d, in, err := vegetationCase("geometry", "edge", 20261211)
	if err != nil {
		t.Fatal(err)
	}
	in.MeasureTransfers = true
	_, err = runtime.RunLabWithInputs(d, 3000, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		if s.Tick != 3000 {
			return nil
		}
		var got, missing seedDebits
		missed := false
		s.VisitSeedTransfers(func(x world.SeedTransfer) {
			if x.Cause != "placement" && x.Cause != "off_map" {
				t.Fatal(x)
			}
			dest := c.Slug("off_map")
			if x.Cause == "placement" {
				dest = "litter"
			}
			row := c.LabVegetationTransfer{Source: "crop", Destination: dest, Cause: x.Cause, Mass: x.Count * 2, Nutrients: x.Count}
			got.observe(row)
			if !missed {
				missed = true
				return
			}
			missing.observe(row)
		})
		sample := s.VegetationSample()
		if sample.Budget.OffMapSeeds != 2 || sample.Budget.SurplusSeeds != 2 {
			t.Fatal("missing intermediate losses", sample.Budget)
		}
		if sample.Budget.SeedMass != 0 || !got.matches(s.LabDebits()) || missing.matches(s.LabDebits()) {
			t.Fatal(got, missing, s.LabDebits())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestW4CasesReplay(t *testing.T) {
	const end = 510000
	dir := t.TempDir()
	record := func(path string) *vegetationRun {
		a, err := prepareVegetation("lineage", "seeded", 20261211, end, 24000)
		if err != nil {
			t.Fatal(err)
		}
		a.dir = filepath.Join(dir, path)
		if err = a.record(); err != nil || a.report.FirstViolation != nil {
			t.Fatal(err, a.report.FirstViolation)
		}
		return a
	}
	a, b := record("a"), record("b")
	v := a.report.Vegetation
	for _, f := range v.Files {
		first := evidence(t, a.dir, f.File)
		if digest(first) != f.Digest || !bytes.Equal(first, evidence(t, b.dir, f.File)) {
			t.Fatal(f)
		}
	}
	refs := v.CheckpointIndex.Checkpoints
	for _, ref := range refs {
		if !bytes.Equal(evidence(t, a.dir, ref.File), evidence(t, b.dir, ref.File)) {
			t.Fatal(ref.File)
		}
	}
	if len(refs) < 4 || refs[2].Tick != gardenDay {
		t.Fatal(refs)
	}
	ref := refs[2]
	cp, err := a.loadCheckpoint(a.dir, ref)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"hash", "cursor", "tick", "file", "run", "digest", "inputs"} {
		bad := ref
		switch field {
		case "hash":
			bad.Hash = digest(nil)
		case "cursor":
			bad.EventCursor++
		case "tick":
			bad.Tick++
		case "file":
			bad.File = "../escape"
		case "run":
			bad.RunDigest = digest(nil)
		case "digest":
			bad.FileDigest = digest(nil)
		case "inputs":
			bad.InputDigest = digest(nil)
		}
		if _, err := a.loadCheckpoint(a.dir, bad); err == nil {
			t.Fatal("accepted changed " + field)
		}
	}
	var replayed bytes.Buffer
	compare := func(in runtime.LabInputs) string {
		all, tail := sha256.New(), sha256.New()
		var events int
		_, err := runtime.RunLabWithInputs(a.data, end, vegetationNow, in, func(s *world.State, rows []c.WorldEvent) error {
			for _, e := range rows {
				if err := digestEvent(all, e); err != nil {
					return err
				}
				if s.Tick > ref.Tick {
					events++
					if err := digestEvent(tail, e); err != nil {
						return err
					}
				}
			}
			if s.Tick == end {
				h, err := s.Hash()
				if err != nil || c.LabDigest(h) != a.report.FinalHash {
					t.Fatal(h, err)
				}
			}
			return nil
		})
		if err != nil || events == 0 {
			t.Fatal(err, events)
		}
		if in.Resume == nil && fmt.Sprintf("%x", all.Sum(nil)) != string(v.EventDigest) {
			t.Fatal("instrumentation changed history")
		}
		return fmt.Sprintf("%x", tail.Sum(nil))
	}
	want := compare(runtime.LabInputs{Rain: a.in.Rain})
	in := a.in
	in.Resume = cp
	in.Checkpoints = nil
	in.OnLineage = func(rows []c.LabLineageEntry) error {
		for _, r := range rows {
			raw, err := c.Encode(r)
			if err != nil {
				return err
			}
			replayed.Write(append(raw, '\n'))
		}
		return nil
	}
	if got := compare(in); got != want || replayed.Len() == 0 || !bytes.HasSuffix(evidence(t, a.dir, "lineage.jsonl"), replayed.Bytes()) {
		t.Fatal("resume diverged", replayed.String())
	}
	in.RunDigest = digest(nil)
	if _, err := runtime.RunLabWithInputs(a.data, end, vegetationNow, in, nil); err == nil {
		t.Fatal("accepted another run")
	}
}

func TestW4CasesInvalid(t *testing.T) {
	for _, args := range [][]string{{"-arm", "missing"}, {"-ticks", "-1"}, {"-sample-every", "0"}, {"-seed", "9007199254740992"}} {
		dir := filepath.Join(t.TempDir(), "out")
		if err := runVegetation(append([]string{"-case", "lineage", "-out", dir, "-seed", "20261211"}, args...), io.Discard); err == nil {
			t.Fatal(args)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal(dir, err)
		}
	}
}

// An ice edit (liquids law 9) is a world change, like flow: off the soil
// cadence it takes no sample, so the recording gets no budgets row there
// and verify-vegetation expects no comparison.
func TestVegetationIceEditTakesNoSample(t *testing.T) {
	a, err := prepareVegetation("seasons", "single", 20261207, gardenDay, 3000)
	if err != nil {
		t.Fatal(err)
	}
	a.dir = t.TempDir()
	if err = a.tables.open(a.dir); err != nil {
		t.Fatal(err)
	}
	a.events = sha256.New()
	_, err = runtime.RunLabWithInputs(a.data, 2, vegetationNow, a.in, func(s *world.State, events []c.WorldEvent) error {
		if s.Tick == 1 {
			pond := slices.IndexFunc(s.LabWaterBodies(), func(b c.WaterBody) bool { return b.ID == "wb_pond" })
			if pond < 0 {
				return fmt.Errorf("no pond")
			}
			events = append(events, c.WorldEvent{Seq: c.EventSeq(s.DurableCursor() + 1), WorldID: seasonsWorld, Tick: s.Tick, SimMillis: c.SimMillis(int64(s.Tick) * s.StepMillis),
				SubjectIDs: []c.EntityID{}, Payload: c.WorldEventPayload{BlocksChangedEvent: &c.BlocksChangedEvent{Cause: c.BlockChangeCauseIce,
					Changes: []c.BlockCellChange{}, Chunks: []c.BlockChunkStamp{}, Scenery: []c.SceneryChange{},
					Water: c.WaterChange{Bodies: s.LabWaterBodies()[pond : pond+1], Removed: []c.WaterBodyID{}}}}})
		}
		return a.visit(s, events)
	})
	if err = errors.Join(err, a.tables.close()); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(evidence(t, a.dir, "budgets.csv"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var ticks []string
	for _, r := range rows[1:] {
		ticks = append(ticks, r[0])
	}
	if !slices.Equal(ticks, []string{"0"}) || a.report.FirstViolation != nil {
		t.Fatalf("sampled ticks %v, violation %+v", ticks, a.report.FirstViolation)
	}
}
