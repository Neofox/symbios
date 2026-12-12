package main

import (
	"bytes"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// Recompute the file digest too. Corrupt rows must fail on substance.
func TestW4Verification(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "scale")
	if err := run([]string{"vegetation", "-case", "scale", "-seed", "20261211", "-out", dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"verify-vegetation", "-out", dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "dense")
	save := func(file string, raw []byte) {
		if err := os.WriteFile(filepath.Join(path, file), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	report := evidence(t, path, "report.json")
	t.Run("missing-opening", func(t *testing.T) {
		defer save("report.json", report)
		defer save("checkpoints.json", evidence(t, path, "checkpoints.json"))
		r, err := c.Decode[c.LabReport](report)
		if err != nil {
			t.Fatal(err)
		}
		ix := &r.Vegetation.CheckpointIndex
		ix.Checkpoints = ix.Checkpoints[1:]
		r.Checkpoints = r.Checkpoints[1:]
		index, err := c.Encode(*ix)
		if err != nil {
			t.Fatal(err)
		}
		save("checkpoints.json", index)
		for i, f := range r.Vegetation.Files {
			if f.File == "checkpoints.json" {
				r.Vegetation.Files[i].Digest = digest(index)
			}
		}
		changed, err := c.Encode(r)
		if err != nil {
			t.Fatal(err)
		}
		save("report.json", changed)
		if err := verifyVegetation(dir); err == nil || !strings.Contains(err.Error(), "incomplete vegetation checkpoints") {
			t.Fatalf("missing opening checkpoint: %v", err)
		}
	})
	for _, tc := range []struct {
		name, file string
		corrupt    func([][]byte) [][]byte
	}{
		{"fraction", "budgets.csv", func(rows [][]byte) [][]byte {
			rows[2] = bytes.Replace(rows[2], []byte(",0,0,"), []byte(",1,1,"), 1)
			return rows
		}},
		{"middle", "budgets.csv", func(rows [][]byte) [][]byte { return append(rows[:8], rows[9:]...) }},
		{"extinct", "population.csv", func(rows [][]byte) [][]byte {
			for i := len(rows) - 2; i > 0; i-- {
				f := bytes.Split(rows[i], []byte(","))
				if string(f[4]) != "0" {
					f[4] = []byte("0")
					f[5] = []byte("0")
					rows[i] = bytes.Join(f, []byte(","))
					break
				}
			}
			return rows
		}},
		{"seed", "causes.csv", func(rows [][]byte) [][]byte {
			return append(rows[:1], []byte("3000,release,scn_000001,flora.shrub,4,4,4,1,2,1,,3000,0,5,4,4,3000,0"), []byte{})
		}},
		{"gap", "occupancy.csv", func(rows [][]byte) [][]byte {
			rows[1] = bytes.Replace(rows[1], []byte(",4,"), []byte(",5,"), 1)
			return rows
		}},
		{"digest", "inputs.json", func(rows [][]byte) [][]byte { return rows }},
		{"saturation", "budgets.csv", func(rows [][]byte) [][]byte {
			rows[2] = bytes.Replace(rows[2], []byte(",false,"), []byte(",true,"), 1)
			return rows
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := evidence(t, path, tc.file)
			defer save(tc.file, raw)
			defer save("report.json", report)
			bad := bytes.Join(tc.corrupt(bytes.Split(raw, []byte("\n"))), []byte("\n"))
			save(tc.file, bad)
			r, err := c.Decode[c.LabReport](report)
			if err != nil {
				t.Fatal(err)
			}
			for i, f := range r.Vegetation.Files {
				if f.File == tc.file {
					r.Vegetation.Files[i].Digest = digest(bad)
				}
			}
			if tc.name == "digest" {
				r.Vegetation.InputDigest = r.Vegetation.RunDigest
			} else if bytes.Equal(raw, bad) {
				t.Fatal("no corruption")
			}
			changed, err := c.Encode(r)
			if err != nil {
				t.Fatal(err)
			}
			save("report.json", changed)
			if err := verifyVegetation(dir); err == nil {
				t.Fatal("accepted corrupt evidence")
			}
		})
	}
}

func TestW4VerificationInputs(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"plan", "pilot"} {
		args := []string{"vegetation", "-case", "scale", "-arm", "dense", "-seed", "20261211", "-out", filepath.Join(dir, n)}
		if n == "plan" {
			args = append(args, "-inputs-only")
		}
		if err := run(args, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	plan, pilot := filepath.Join(dir, "plan", "dense"), filepath.Join(dir, "pilot", "dense")
	if !bytes.Equal(evidence(t, plan, "inputs.json"), evidence(t, pilot, "inputs.json")) {
		t.Fatal("input drift")
	}
	if _, err := os.Stat(filepath.Join(plan, "report.json")); !os.IsNotExist(err) {
		t.Fatal("ran validation while freezing")
	}
	if verifyVegetation(filepath.Join(dir, "plan")) == nil {
		t.Fatal("accepted inputs alone")
	}
}

func TestW4MatchedScale(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "scale")
	if err := run([]string{"vegetation", "-case", "scale", "-seed", "20261211", "-out", dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"owners.csv", "population.csv", "transfers.csv", "occupancy.csv"} {
		if !bytes.Equal(evidence(t, filepath.Join(dir, "dense"), table), evidence(t, filepath.Join(dir, "expanded"), table)) {
			t.Errorf("expanded core differs in %s", table)
		}
	}
}

func TestW4VerificationSustained(t *testing.T) {
	// Isolated threshold checks complement the end-to-end corruption matrix.
	for _, caseName := range []string{"complete", "old-canopy", "late-canopy", "interrupted", "tie", "reversed", "no-overlap", "last-year", "shares"} {
		t.Run(caseName, func(t *testing.T) {
			p := newArmProof(c.LabReport{})
			p.firstPioneer = 30 * gardenDay
			p.firstTree = 90 * gardenDay
			p.overlap["flora.shrub"] = true
			p.overlap["flora.birch"] = caseName != "no-overlap"
			for d := c.Tick(1); d <= 180; d++ {
				cns := census{established: map[c.Slug]int64{"flora.shrub": 3, "flora.birch": 3}, stock: amount{m: 100}, plants: map[c.BlockPos]c.LabPlant{{X: 1}: {Species: "flora.shrub", Biomass: 5}, {X: 2}: {Species: "flora.birch", Biomass: 95}}}
				if d == 180 && caseName == "last-year" {
					cns.established["flora.birch"] = 2
				}
				if caseName == "shares" && d >= 150 {
					cns.stock.m++
				}
				if d >= 25 && d <= 29 {
					p.gap = gapDay{pioneer: 51, total: 100}
					if caseName == "tie" && d == 28 {
						p.gap.pioneer = 50
					}
				}
				start := c.Tick(90)
				if caseName == "reversed" {
					start = 10
				}
				if d >= start && d < start+5 {
					p.gap = gapDay{tree: 51, total: 100}
				}
				end := c.Tick(150)
				if caseName == "late-canopy" {
					end++
				}
				if d <= end && d > end-10 {
					p.gap.crowns = 16
					p.gap.fresh = 1
					if caseName == "old-canopy" {
						p.gap.fresh = 0
					}
					if caseName == "interrupted" && d == 146 {
						p.gap.crowns--
					}
				}
				p.daily(d, cns)
			}
			if err := p.forest(); (err == nil) != (caseName == "complete") {
				t.Fatalf("incorrect gate result %v", err)
			}
		})
	}
}

func TestW4VerificationActionTransitions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "products")
	if err := run([]string{"vegetation", "-case", "products", "-arm", "seed.oak-eligible", "-seed", "20261211", "-out", dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "seed.oak-eligible")
	r, err := prepareVegetation("products", "seed.oak-eligible", 20261211, 3000, 3000)
	if err != nil {
		t.Fatal(err)
	}
	r.dir = path
	report, err := c.Decode[c.LabReport](evidence(t, path, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	verify := func() {
		t.Helper()
		if _, err := verifyArm(r, report, nil); err != nil {
			t.Fatal(err)
		}
	}
	verify()
	for _, file := range []string{"actions.jsonl", "transfers.csv"} {
		t.Run(file, func(t *testing.T) {
			raw := evidence(t, path, file)
			var bad []byte
			if file == "actions.jsonl" {
				bad = bytes.Replace(raw, []byte("accepted"), []byte("running"), 1)
			} else {
				bad = append(bytes.Clone(raw), []byte("3000,stem,crop,transfer,1,1,0,1\n")...)
			}
			save := func(data []byte) {
				if err := os.WriteFile(filepath.Join(path, file), data, 0600); err != nil {
					t.Fatal(err)
				}
				for i, f := range report.Vegetation.Files {
					if f.File == file {
						report.Vegetation.Files[i].Digest = digest(data)
					}
				}
			}
			defer save(raw)
			save(bad)
			if _, err := verifyArm(r, report, nil); err == nil {
				t.Fatal("accepted corrupt evidence")
			}
		})
	}
}

func TestW4VerificationCoveredFaces(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "grove")
	if err := run([]string{"vegetation", "-case", "grove", "-arm", "flood", "-seed", "20261211", "-ticks", "181", "-out", dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "flood")
	r, err := prepareVegetation("grove", "flood", 20261211, 181, 3000)
	if err != nil {
		t.Fatal(err)
	}
	r.dir = path
	report, err := c.Decode[c.LabReport](evidence(t, path, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyArm(r, report, nil); err != nil {
		t.Fatal(err)
	}
}

func TestW4VerificationSummary(t *testing.T) {
	parent := t.TempDir()
	dir, file := filepath.Join(parent, "scale"), filepath.Join(parent, "daily.csv")
	if err := run([]string{"vegetation", "-case", "scale", "-seed", "20261211", "-out", dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	args := []string{"verify-vegetation", "-out", dir, "-csv", file}
	if err := run(args, io.Discard); err != nil {
		t.Fatal(err)
	}
	raw := evidence(t, parent, "daily.csv")
	if !bytes.Contains(raw, []byte("freshTreeFaces")) || !bytes.Contains(raw, []byte("scale,dense,0,0,global,flora.shrub,144,")) {
		t.Fatal("missing opening records")
	}
	if err := run(args, io.Discard); err == nil {
		t.Fatal("overwrote evidence")
	}
}

func TestW4VerificationSibling(t *testing.T) {
	r, err := prepareVegetation("lineage", "dry", 20261211, 6000, 3000)
	if err != nil {
		t.Fatal(err)
	}
	// The second sibling germinates. The selected seed moves right and expires.
	r.data.Manifest.Vegetation.SeedLots[0].Count = 2
	a := inspection{run: r, report: r.report, proof: newArmProof(r.report)}
	b := &a.receipts
	b.init(r)
	a.causes = &evidenceRows{reader: csv.NewReader(strings.NewReader("3000,germination,scn_000001,flora.carrot,18,4,10,1,2,1,,0,1,,,,,\n3000,remap,,flora.carrot,18,4,10,1,2,1,,0,0,18,4,10,0,1\n6000,expiry,,flora.carrot,18,4,10,1,2,1,,0,1,,,,,\n"))}
	a.causes.advance()
	b.gross = map[string]amount{"seed/stem": {2, 1}}
	if err := a.attribute(c.LabVegetationSample{Tick: 3000}); err != nil {
		t.Fatal(err)
	}
	b.gross = map[string]amount{"seed/litter": {2, 1}}
	if err := a.attribute(c.LabVegetationSample{Tick: 6000, Budget: c.LabVegetationBudget{LostViability: 1}}); err != nil {
		t.Fatal(err)
	}
	start := *r.in.Trace
	next := start
	next.Ordinal++
	lines := []c.LabLineageEntry{
		{Transition: "seed", Source: start, Support: &start.Support},
		{Transition: "remap", Tick: 3000, Source: start, Support: &start.Support, Offspring: &next},
		{Transition: "expiry", Tick: 6000, Source: next, Support: &next.Support},
	}
	if err := a.checkTrace(lines); err != nil {
		t.Fatal(err)
	}
	if err := a.checkTrace(lines[:1]); err == nil {
		t.Fatal("accepted missing remap and expiry")
	}
}

func TestW4VerificationFreshOwners(t *testing.T) {
	r, err := prepareVegetation("lineage", "dry", 20261211, 3000, 3000)
	if err != nil {
		t.Fatal(err)
	}
	a := inspection{run: r, report: r.report, proof: newArmProof(r.report)}
	a.receipts.init(r)
	a.receipts.gross = map[string]amount{"seed/stem": {2, 1}}
	a.causes = &evidenceRows{reader: csv.NewReader(strings.NewReader("3000,germination,scn_000002,flora.carrot,18,4,10,1,2,1,,0,0,,,,,\n"))}
	a.causes.advance()
	if err := a.attribute(c.LabVegetationSample{Tick: 3000}); err == nil {
		t.Fatal("accepted invented owner")
	}
}

func TestW4VerificationClippedLanding(t *testing.T) {
	from := c.BlockPos{X: 3, Y: 1, Z: 3}
	profile := c.SpeciesProfile{DispersalRadius: 2, Stages: []c.StageProfile{{Stage: "fruiting", Height: 2}}}
	block := func(p world.Cell) (bool, bool) { return true, p.Y == 1 || p == (world.Cell{X: 4, Y: 3, Z: 3}) }
	if !validLanding(profile, from, from, block) {
		t.Fatal("rejected seed striking adjacent wall at fruit height")
	}
	flat := func(p world.Cell) (bool, bool) { return true, p.Y <= 2 && p.X == 4 || p.Y == 1 }
	diagonal := func(p world.Cell) (bool, bool) { return true, p.Y == 1 || p == (world.Cell{X: 4, Y: 3, Z: 4}) }
	if !validLanding(profile, from, from, diagonal) {
		t.Fatal("rejected diagonal corner")
	}
	profile.DispersalRadius = 1
	other := from
	other.Y++
	far := from
	far.X += 1 << 32
	if validLanding(profile, from, from, flat) || validLanding(profile, from, from, diagonal) || validLanding(profile, from, other, block) || validLanding(profile, from, far, block) {
		t.Fatal("accepted impossible seed flight")
	}
}

func TestW4VerificationGroveOrder(t *testing.T) {
	for _, tc := range []struct {
		name string
		tree c.Tick
		want bool
	}{{"earlier", 90000, false}, {"simultaneous", 108000, false}, {"later", 900000, true}} {
		t.Run(tc.name, func(t *testing.T) {
			arms := map[string]*armProof{}
			for _, arm := range []string{"bank", "parents", "neither", "flood", "both"} {
				arms[arm] = newArmProof(c.LabReport{})
			}
			arms["bank"].firstTree, arms["parents"].firstTree = 1, 1
			p := arms["both"]
			p.recruit(&history{species: "flora.shrub", born: 108000}, []c.Slug{"gap"}, 181)
			p.recruit(&history{species: "flora.oak", born: tc.tree}, []c.Slug{"gap"}, 181)
			p.pioneer.firstEnd, p.tree.firstEnd, p.canopy.firstEnd = 6, 11, 25
			if err := verifyMatrix("grove", arms); (err == nil) != tc.want {
				t.Fatalf("wrong recruitment order verdict: %v", err)
			}
		})
	}
}
