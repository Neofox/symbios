package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	save := func(path, file string, raw []byte) {
		if err := os.WriteFile(filepath.Join(path, file), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	report := evidence(t, path, "report.json")
	t.Run("missing-opening", func(t *testing.T) {
		defer save(path, "report.json", report)
		defer save(path, "checkpoints.json", evidence(t, path, "checkpoints.json"))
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
		save(path, "checkpoints.json", index)
		for i, f := range r.Vegetation.Files {
			if f.File == "checkpoints.json" {
				r.Vegetation.Files[i].Digest = digest(index)
			}
		}
		changed, err := c.Encode(r)
		if err != nil {
			t.Fatal(err)
		}
		save(path, "report.json", changed)
		if err := verifyVegetation(dir); err == nil || !strings.Contains(err.Error(), "incomplete vegetation checkpoints") {
			t.Fatalf("missing opening checkpoint: %v", err)
		}
	})
	for _, tc := range []struct {
		name, file string
		corrupt    func([][]byte) [][]byte
	}{
		{"owner nutrients", "owners.csv", func(rows [][]byte) [][]byte {
			// Redistribute stock between opening owners without changing the total.
			for i, delta := range []int{-1, 1} {
				f := bytes.Split(rows[i+1], []byte(","))
				n, err := strconv.Atoi(string(f[9]))
				if err != nil || n < 1 || string(f[0]) != "0" {
					t.Fatal("expected opening nutrient stock")
				}
				f[9] = []byte(strconv.Itoa(n + delta))
				rows[i+1] = bytes.Join(f, []byte(","))
			}
			return rows
		}},
		{"irrigation", "budgets.csv", func(rows [][]byte) [][]byte {
			names := strings.Split(string(rows[0]), ",")
			fields := bytes.Split(rows[2], []byte(","))
			i := slices.Index(names, "water_irrigatedMl")
			if i < 0 {
				t.Fatal("missing irrigation counter")
			}
			fields[i] = []byte("1000")
			rows[2] = bytes.Join(fields, []byte(","))
			return rows
		}},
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
			path, report := path, report
			if tc.file == "owners.csv" || tc.name == "irrigation" {
				// Avoid the dense/expanded byte comparison masking a missed checkpoint mismatch.
				path = filepath.Join(dir, "sparse")
				report = evidence(t, path, "report.json")
			}
			raw := evidence(t, path, tc.file)
			defer save(path, tc.file, raw)
			defer save(path, "report.json", report)
			bad := bytes.Join(tc.corrupt(bytes.Split(raw, []byte("\n"))), []byte("\n"))
			save(path, tc.file, bad)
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
			save(path, "report.json", changed)
			if err := verifyVegetation(dir); err == nil {
				t.Fatal("accepted corrupt evidence")
			} else if tc.name == "irrigation" && !strings.Contains(err.Error(), "water stock") {
				t.Fatal(err)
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
	for _, tc := range []struct{ name, file, from, to string }{
		{"transition", "actions.jsonl", "accepted", "running"},
		{"actor", "actions.jsonl", `"actorId":"ent_gardener"`, `"actorId":"ent_other"`},
		{"sim-time", "actions.jsonl", `"simMillis":100,`, `"simMillis":0,`},
		{"before-cursor", "actions.jsonl", `"seq":2,`, `"seq":1,`},
		{"after-cursor", "actions.jsonl", `"seq":6,`, `"seq":7,`},
		{"issuer", "actions.jsonl", "test_script", "admin"},
		{"quantity", "actions.jsonl", `"quantityAfter":4`, `"quantityAfter":0`},
		{"transfer", "transfers.csv", "", "3000,stem,crop,transfer,1,1,0,1\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := tc.file
			raw := evidence(t, path, file)
			bad := bytes.Replace(raw, []byte(tc.from), []byte(tc.to), 1)
			if tc.from == "" {
				bad = append(bytes.Clone(raw), tc.to...)
			}
			if bytes.Equal(raw, bad) {
				t.Fatal("no corruption")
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
	if err := b.init(r); err != nil {
		t.Fatal(err)
	}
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
	if err := a.receipts.init(r); err != nil {
		t.Fatal(err)
	}
	a.receipts.gross = map[string]amount{"seed/stem": {2, 1}}
	a.causes = &evidenceRows{reader: csv.NewReader(strings.NewReader("3000,germination,scn_000002,flora.carrot,18,4,10,1,2,1,,0,0,,,,,\n"))}
	a.causes.advance()
	if err := a.attribute(c.LabVegetationSample{Tick: 3000}); err == nil {
		t.Fatal("accepted invented owner")
	}
}

func TestW4VerificationClippedLanding(t *testing.T) {
	from := c.BlockPos{X: 3, Y: 1, Z: 3}
	profile := c.SpeciesProfile{AllowedSoils: []c.BlockMaterialSlug{"grass"}, DispersalRadius: 2, Stages: []c.StageProfile{{Stage: "fruiting", Height: 2}}}
	block := func(p world.Cell) world.LabTerrainCell {
		return world.LabTerrainCell{Inside: true, Solid: p.Y == 1 || p == (world.Cell{X: 4, Y: 3, Z: 3}), Soil: "grass"}
	}
	if !validLanding(profile, from, from, block) {
		t.Fatal("rejected seed striking adjacent wall at fruit height")
	}
	flat := func(p world.Cell) world.LabTerrainCell {
		return world.LabTerrainCell{Inside: true, Solid: p.Y <= 2 && p.X == 4 || p.Y == 1, Soil: "grass"}
	}
	diagonal := func(p world.Cell) world.LabTerrainCell {
		return world.LabTerrainCell{Inside: true, Solid: p.Y == 1 || p == (world.Cell{X: 4, Y: 3, Z: 4}), Soil: "grass"}
	}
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

func TestW4VerificationSeedFlight(t *testing.T) {
	from := bed(3, 1, 3)
	profile := c.SpeciesProfile{AllowedSoils: []c.BlockMaterialSlug{"grass"}, DispersalRadius: 3, Stages: []c.StageProfile{{Stage: "fruiting", Height: 2}}}
	wall := func(p world.Cell) world.LabTerrainCell {
		return world.LabTerrainCell{Inside: true, Solid: p.Y == 1 || p.Y == 3 && p.X == 4, Soil: "grass"}
	}
	if validLanding(profile, from, bed(5, 1, 3), wall) {
		t.Error("accepted flight through continuous wall at fruit height")
	}

	// The direct diagonal hits the north face at a corner. The legal
	// (2,-1) draw moves east then north and clips just before its last step.
	corner := func(p world.Cell) world.LabTerrainCell {
		return world.LabTerrainCell{Inside: true, Solid: p.Y == 1 || p.Y == 3 && p.Z == 2 && (p.X == 3 || p.X == 5), Soil: "grass"}
	}
	if !validLanding(profile, from, bed(4, 1, 2), corner) {
		t.Error("rejected clipped flight that reaches a blocked diagonal")
	}
	profile.DispersalRadius = 2
	if validLanding(profile, from, bed(4, 1, 2), corner) {
		t.Error("accepted blocked diagonal with no legal longer draw")
	}
}

func TestW4VerificationSeedLoss(t *testing.T) {
	// Fruit at (14,6,8) over a flat grass bed. With a width of 16
	// and radius two, only the due-east draw can cross the boundary.
	wall := []world.Cell{{X: 15, Y: 6, Z: 8}}
	cover := []world.Cell{{X: 14, Y: 5, Z: 8}}
	// A diagonal cannot reach this stone. The longer (2,-1) draw
	// clips against the second wall and drops onto it.
	corner := []world.Cell{{X: 14, Y: 6, Z: 7}, {X: 16, Y: 6, Z: 7}, {X: 15, Y: 5, Z: 7}}
	for _, tc := range []struct {
		name, cause string
		width       int
		radius      int64
		stone       []world.Cell
		valid       bool
	}{
		{"inland", "off_map", 32, 2, nil, false},
		{"edge", "off_map", 16, 2, nil, true},
		{"short", "off_map", 16, 1, nil, false},
		{"wall", "off_map", 16, 2, wall, false},
		{"covered source", "off_map", 16, 2, cover, false},
		{"no launch", "placement", 16, 2, cover, true},
		{"all grass", "placement", 32, 2, nil, false},
		{"exit is not litter", "placement", 16, 2, nil, false},
		{"wall returns to grass", "placement", 16, 2, wall, false},
		{"stone above grass", "placement", 32, 2, []world.Cell{{X: 15, Y: 5, Z: 8}}, true},
		{"blocked stone", "placement", 32, 2, corner, false},
		{"clipped onto stone", "placement", 32, 3, corner, true},
		{"zero radius", "placement", 32, 0, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sp := c.SpeciesProfile{AllowedSoils: []c.BlockMaterialSlug{"grass"}, DispersalRadius: tc.radius,
				Stages: []c.StageProfile{{Stage: "fruiting", Height: 2}}, SeedsPerRelease: 1, SeedMass: 2, SeedNutrients: 1}
			r := &vegetationRun{species: map[c.Slug]c.SpeciesProfile{"flora.oak": sp}}
			a := inspection{run: r, proof: newArmProof(r.report)}
			a.terrain = func(p world.Cell) world.LabTerrainCell {
				if p.X < 0 || p.X >= tc.width || p.Z < 0 || p.Z >= 16 || p.Y < 0 || p.Y >= 16 {
					return world.LabTerrainCell{}
				}
				if slices.Contains(tc.stone, p) {
					return world.LabTerrainCell{Inside: true, Solid: true}
				}
				return world.LabTerrainCell{Inside: true, Solid: p.Y == 4, Soil: "grass"}
			}
			b := &a.receipts
			b.owners = map[c.PlantKey]*history{"scn_000001": {species: "flora.oak", pos: bed(14, 4, 8), stage: "fruiting"}}
			b.counts = map[populationKey]*c.LabSpeciesPopulation{}
			b.gross = map[string]amount{"crop/seed": {2, 1}}
			sample := c.LabVegetationSample{Tick: 3000}
			if tc.cause == "off_map" {
				b.gross["seed/off_map"] = amount{2, 1}
				sample.Budget.OffMapSeeds = 1
			} else {
				b.gross["seed/litter"] = amount{2, 1}
				sample.Budget.SurplusSeeds = 1
			}
			row := "3000," + tc.cause + ",scn_000001,flora.oak,14,4,8,1,2,1,,3000,0,,,,,\n"
			a.causes = &evidenceRows{reader: csv.NewReader(strings.NewReader(row))}
			a.causes.advance()
			if err := a.attribute(sample); (err == nil) != tc.valid {
				t.Fatalf("%s receipt: want valid=%v, got %v", tc.cause, tc.valid, err)
			}
		})
	}
}

// Growth cannot carry spare time across a stage change. At 1000 ms
// per interval these four stages require 2 + 1 + 1 + 2 intervals.
// The last daily census may still show a sprout when seeds arrive.
func TestW4VerificationReleaseAge(t *testing.T) {
	sp := c.SpeciesProfile{AllowedSoils: []c.BlockMaterialSlug{"grass"}, DispersalRadius: 2,
		Stages: []c.StageProfile{
			{Stage: "seed", DurationMs: 5000}, {Stage: "sprout", DurationMs: 1001},
			{Stage: "young", DurationMs: 1000}, {Stage: "mature", DurationMs: 1000},
			{Stage: "fruiting", Height: 2, DurationMs: 1001}, {Stage: "withered", DurationMs: 5000},
		}, SeedsPerRelease: 1, SeedMass: 2, SeedNutrients: 1}
	r := &vegetationRun{cadence: 10, species: map[c.Slug]c.SpeciesProfile{"flora.oak": sp}}
	r.report.Clock.StepMillis = 100
	for _, cause := range []string{"release", "placement", "off_map"} {
		for _, born := range []c.Tick{0, 2940, 2950, 3000} {
			t.Run(cause+"/born-"+strconv.Itoa(int(born)), func(t *testing.T) {
				a := inspection{run: r, report: r.report, proof: newArmProof(r.report)}
				a.terrain = func(p world.Cell) world.LabTerrainCell {
					if p.X >= 16 {
						return world.LabTerrainCell{}
					}
					if p.X == 15 {
						return world.LabTerrainCell{Inside: true, Solid: p.Y == 4}
					}
					return world.LabTerrainCell{Inside: true, Solid: p.Y == 4, Soil: "grass"}
				}
				b := &a.receipts
				b.owners = map[c.PlantKey]*history{"scn_000001": {species: "flora.oak", pos: bed(14, 4, 8), born: born, stage: "sprout"}}
				b.counts = map[populationKey]*c.LabSpeciesPopulation{}
				b.gross = map[string]amount{"crop/seed": {2, 1}}
				sample := c.LabVegetationSample{Tick: 3000}
				target := ",,,,"
				switch cause {
				case "off_map":
					b.gross["seed/off_map"] = amount{2, 1}
					sample.Budget.OffMapSeeds = 1
				case "placement":
					b.gross["seed/litter"] = amount{2, 1}
					sample.Budget.SurplusSeeds = 1
				case "release":
					var manifest c.WorldManifest
					manifest.Blocks.Volume.BlockMeters = 0.5
					if err := b.openingSeeds(manifest); err != nil {
						t.Fatal(err)
					}
					target = "13,4,8,3000,0"
				}
				row := "3000," + cause + ",scn_000001,flora.oak,14,4,8,1,2,1,,3000,0," + target + "\n"
				a.causes = &evidenceRows{reader: csv.NewReader(strings.NewReader(row))}
				a.causes.advance()
				if err := a.attribute(sample); (err == nil) != (born <= 2940) {
					t.Fatalf("unexpected release verdict: %v", err)
				}
			})
		}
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

func TestW4VerificationRehashedLanding(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "products")
	const arm = "seed.oak-untouched"
	if err := run([]string{"vegetation", "-case", "products", "-arm", arm, "-seed", "20261211", "-out", dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, arm)
	r, err := prepareVegetation("products", arm, 20261211, 3000, 3000)
	if err != nil {
		t.Fatal(err)
	}
	r.dir = path
	report, err := c.Decode[c.LabReport](evidence(t, path, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = verifyArm(r, report, nil); err != nil {
		t.Fatal(err)
	}
	raw := evidence(t, path, "causes.csv")
	for _, height := range []string{"3", "5", "9999"} {
		t.Run(height, func(t *testing.T) {
			bad := bytes.Replace(raw, []byte(",12,4,16,3000,0"), []byte(",12,"+height+",16,3000,0"), 1)
			if bytes.Equal(raw, bad) {
				t.Fatal("missing release")
			}
			if err := os.WriteFile(filepath.Join(path, "causes.csv"), bad, 0600); err != nil {
				t.Fatal(err)
			}
			for i, f := range report.Vegetation.Files {
				if f.File == "causes.csv" {
					report.Vegetation.Files[i].Digest = digest(bad)
				}
			}
			if _, err := verifyArm(r, report, nil); err == nil || !strings.Contains(err.Error(), "invalid landing") {
				t.Fatalf("invalid seed support: %v", err)
			}
		})
	}
}

func TestW4VerificationSeedLimits(t *testing.T) {
	r, err := prepareVegetation("products", "seed.oak-untouched", 20261211, 3000, 3000)
	if err != nil {
		t.Fatal(err)
	}
	// Negative fractional origin puts x=9..12 and z=15..18 in one W3 patch.
	v := &r.data.Manifest.Blocks.Volume
	v.Origin.X, v.Origin.Z = -v.BlockMeters/2, v.BlockMeters
	for _, kind := range []string{"support", "cohorts", "patch"} {
		t.Run(kind, func(t *testing.T) {
			a := inspection{run: r, report: r.report, proof: newArmProof(r.report)}
			a.terrain = func(p world.Cell) world.LabTerrainCell {
				return world.LabTerrainCell{Inside: true, Solid: p.Y == 4 || p.Y == 1, Soil: "grass"}
			}
			b := &a.receipts
			if err := b.init(r); err != nil {
				t.Fatal(err)
			}
			b.owners["scn_000001"] = &history{species: "flora.oak", pos: c.BlockPos{X: 16, Y: 4, Z: 16}}
			b.gross = map[string]amount{"crop/seed": {2, 1}}
			var last c.LabTraceSelection
			fill := func(x, y, z int64, tick c.Tick, n int64) {
				for i := range n {
					last = c.LabTraceSelection{Support: c.BlockPos{X: x, Y: y, Z: z}, Species: "flora.oak", CohortTick: tick, Ordinal: i}
					if err := b.addSeed(last, seedOwner{}); err != nil {
						t.Fatal(err)
					}
				}
			}
			switch kind {
			case "support":
				fill(12, 4, 16, 0, 64)
			case "cohorts":
				for i := range 16 {
					fill(12, 4, 16, c.Tick(i), 1)
				}
			case "patch":
				// Independent lower supports fill the same patch, leaving the target bed empty.
				for z := int64(15); z <= 18; z++ {
					for x := int64(9); x <= 12; x++ {
						fill(x, 1, z, 0, 64)
					}
				}
			}
			arrival := func() error {
				a.causes = &evidenceRows{reader: csv.NewReader(strings.NewReader("3000,release,scn_000001,flora.oak,16,4,16,1,2,1,,3000,0,12,4,16,3000,0\n"))}
				a.causes.advance()
				return a.attribute(c.LabVegetationSample{Tick: 3000})
			}
			if err := arrival(); err == nil || !strings.Contains(err.Error(), "seed capacity") {
				t.Fatalf("silent %s overflow: %v", kind, err)
			}
			b.removeSeed(last)
			if err := arrival(); err != nil {
				t.Fatalf("vacated slot: %v", err)
			}
		})
	}
}

func TestW4VerificationOpeningSeedAges(t *testing.T) {
	r, err := prepareVegetation("lineage", "dry", 20261211, 6000, 3000)
	if err != nil {
		t.Fatal(err)
	}
	lot := r.data.Manifest.Vegetation.SeedLots[0]
	lot.AgeMs = 0
	lots := []c.SeedLot{lot}
	for age := int64(1); age <= 15; age++ {
		lot.AgeMs = age
		lots = append(lots, lot)
	}
	// Same-age opening seeds share a cohort even when split into separate rows.
	r.data.Manifest.Vegetation.SeedLots = append(lots, lot)
	var b receiptBook
	if err := b.init(r); err != nil {
		t.Fatal(err)
	}
	key := c.LabTraceSelection{Support: lot.Support, Species: lot.Species}
	if b.cohorts[lot.Support] != 16 || b.seedlings[lot.Support] != 17 || b.seeds[key].openingAge != 15 {
		t.Fatal("opening ages or ordinals lost")
	}
	b.removeSeed(key)
	next := key
	next.CohortTick = 3000
	if err := b.addSeed(next, seedOwner{}); err == nil {
		t.Fatal("vacated cohort with a surviving sibling")
	}
	key.Ordinal++
	b.removeSeed(key)
	if err := b.addSeed(next, seedOwner{}); err != nil {
		t.Fatal(err)
	}
	next.Ordinal++
	if err := b.addSeed(next, seedOwner{}); err != nil {
		t.Fatal("rejected merge into the sixteenth cohort", err)
	}
	next.Ordinal += 2
	if err := b.addSeed(next, seedOwner{}); err == nil {
		t.Fatal("accepted a gap in the release ordinal range")
	}
}

func TestW4VerificationRoofedCrown(t *testing.T) {
	// A tree outside the measured faces can shade its neighbour, but
	// only while the source itself has a clear path to the sky.
	source, face := bed(1, 1, 1), bed(2, 1, 1)
	p := c.LabPlant{Support: source, Species: "flora.oak"}
	stage := c.StageProfile{Height: 2, CanopyRadius: 1, ShadePermille: 500}
	for _, roof := range []bool{true, false} {
		a := inspection{exposed: map[c.BlockPos]bool{face: true}}
		a.receipts.members = map[c.BlockPos][]c.Slug{face: {"gap"}}
		a.terrain = func(b world.Cell) world.LabTerrainCell {
			return world.LabTerrainCell{Inside: b.Y < 6, Solid: b.Y == 1 || roof && b.X == 1 && b.Y == 4}
		}
		cns := census{crowns: map[c.BlockPos][]c.Slug{}, fresh: map[c.BlockPos]bool{}}
		a.addCrown(&cns, p, stage, true)
		if (len(cns.crowns[face]) > 0) == roof || cns.fresh[face] == roof {
			t.Errorf("roof %t, unexpected crown %v, fresh %v", roof, cns.crowns, cns.fresh)
		}
	}
}

func TestW4VerificationIndependentForestFailures(t *testing.T) {
	p := newArmProof(c.LabReport{})
	err := p.forest()
	if err == nil || !strings.Contains(err.Error(), "failed succession") || !strings.Contains(err.Error(), "insufficient established species") {
		t.Fatalf("missing forest diagnostic: %v", err)
	}
}

func TestW6WaterReport(t *testing.T) {
	var b world.WaterBudget
	b.OpeningCarriedML, b.CarriedML, b.DrawnML, b.ConsumedML, b.IrrigatedML = 1000, 2000, 8000, 3000, 4000
	w, _ := wireBudgets(b)
	if w.OpeningCarriedMl != 1000 || w.CarriedMl != 2000 || w.DrawnMl != 8000 || w.ConsumedMl != 3000 || w.IrrigatedMl != 4000 {
		t.Fatal(w)
	}
}

// Match the recorded budget and sample in every case. An error in one
// addition must still fail the independent physical stock identities.
func TestW6GardenBudget(t *testing.T) {
	for _, tc := range []struct {
		mass, nutrients int64
		count           string
		why             string
	}{
		{2, 1, "1", ""}, {1, 1, "1", "mass stock"}, {2, 2, "1", "nutrient stock"}, {2, 1, "2", "sow receipt count"},
	} {
		sample := c.LabVegetationSample{Tick: 20, Budget: c.LabVegetationBudget{AddedMass: tc.mass, AddedNutrients: tc.nutrients, SeedMass: 2, SeedNutrients: 1}}
		values := row(20, 0, 0, 0, 0, 0, 0)
		values = append(values, flatRecord(c.LabWaterBudget{}, false, "")...)
		values = append(values, flatRecord(sample.Nutrients, false, "")...)
		values = append(values, flatRecord(sample.Budget, false, "")...)
		a := inspection{budgets: &evidenceRows{reader: csv.NewReader(strings.NewReader("")), tick: 20, fields: values}, transfers: &evidenceRows{reader: csv.NewReader(strings.NewReader("20,inventory,seed,transfer,2,1,0," + tc.count + "\n"))}}
		a.sown = map[c.LabTraceSelection]bool{{CohortTick: 20}: true, {CohortTick: 40}: true}
		a.transfers.advance()
		if err := a.balances(sample); err == nil && tc.why != "" || err != nil && err.Error() != tc.why {
			t.Fatal(tc, err)
		}
	}
}

func TestW6GardenReceipt(t *testing.T) {
	r, err := prepareVegetation("lineage", "dry", 20261211, 6000, 3000)
	if err != nil {
		t.Fatal(err)
	}
	key := c.LabTraceSelection{Species: "flora.carrot", Support: c.BlockPos{X: 18, Y: 4, Z: 10}, CohortTick: 3000}
	for _, paid := range []bool{true, false} {
		a := inspection{run: r, report: r.report, proof: newArmProof(r.report), sown: map[c.LabTraceSelection]bool{key: paid}}
		if err := a.receipts.init(r); err != nil {
			t.Fatal(err)
		}
		a.receipts.gross = map[string]amount{"inventory/seed": {2, 1}}
		a.causes = &evidenceRows{reader: csv.NewReader(strings.NewReader("3000,sow,,flora.carrot,18,4,10,1,2,1,,3000,0,18,4,10,3000,0\n"))}
		a.causes.advance()
		err := a.attribute(c.LabVegetationSample{Tick: 3000})
		if (err == nil) != paid {
			t.Fatal(paid, err)
		}
		if _, ok := a.receipts.seeds[key]; ok != paid || a.sown[key] {
			t.Fatal("receipt did not consume exactly one debit")
		}
	}
}

func TestW7LineageEvidencePrecedesJudgment(t *testing.T) {
	proof := func() *armProof {
		return newArmProof(c.LabReport{FinalHash: "initial", Vegetation: &c.LabVegetationResult{
			Files: []c.LabFileDigest{{File: "events.sha256", Digest: "matching"}},
		}})
	}
	for _, mismatch := range []string{"state", "files", "none"} {
		t.Run(mismatch, func(t *testing.T) {
			x, y := proof(), proof()
			x.lifecycle = errors.New("missing lifecycle")
			switch mismatch {
			case "state":
				y.report.FinalHash = "changed"
			case "files":
				y.report.Vegetation.Files[0].Digest = "changed"
			}
			err := verifyMatrix("lineage", map[string]*armProof{"seeded": x, "untracked": y})
			if mismatch == "none" {
				if !hasJudgment(err) || !errors.Is(err, x.lifecycle) {
					t.Fatal("expected lifecycle judgment", err)
				}
			} else if err == nil || hasJudgment(err) || errors.Is(err, x.lifecycle) {
				t.Fatal("expected a replay error before the lifecycle judgment", err)
			}
		})
	}
}
