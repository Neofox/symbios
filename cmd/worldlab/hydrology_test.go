package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestW3Experiments(t *testing.T) {
	out := filepath.Join(t.TempDir(), "irrigation")
	var progress bytes.Buffer
	for _, ticks := range []string{"1", "90071992547410"} { // too short, then > 2^53-1 simulated ms
		if err := run([]string{"hydrology", "-case", "irrigation", "-out", out, "-ticks", ticks}, &progress); err == nil {
			t.Fatalf("invalid duration %s accepted", ticks)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("invalid duration %s reserved the output directory: %v", ticks, err)
		}
	}
	if err := run([]string{"hydrology", "-case", "irrigation", "-out", out}, &progress); err != nil {
		t.Fatal(err)
	}
	for _, arm := range []string{"control", "treatment"} {
		raw, err := os.ReadFile(filepath.Join(out, arm, "report.json"))
		if err != nil {
			t.Fatal(err)
		}
		report, err := contracts.Decode[contracts.LabReport](raw)
		if err != nil {
			t.Fatal(err)
		}
		if !report.Passed || report.Water.ResidualMl != 0 || report.Nutrients.Residual != 0 || report.DurationTicks != 72000 {
			t.Fatal(report)
		}
	}
	if err := run([]string{"hydrology", "-case", "irrigation", "-out", out}, &progress); err == nil {
		t.Fatal("existing run overwritten")
	}
}

func TestW3Report(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delta world.LabTickReading
		want  string
	}{
		{"valid", world.LabTickReading{RootWaterML: 8, UptakeML: 8}, ""},
		{"deleted uptake credit", world.LabTickReading{RootWaterML: 8}, "root_water"},
		{"missing second water cell", world.LabTickReading{CapacityLimited: true, Delay: &world.LabCapacityDelay{Bed: world.Cell{X: 40, Y: 1, Z: 40}, OfferML: 160000, FundedML: 160000, FilmUL: 160000000, ProjectedDepthMM: 640, Bodies: 256}}, "capacity"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := trial{report: contracts.LabReport{Passed: true}}
			a.checkTick(2999, tc.delta)
			a.checkTick(3000, world.LabTickReading{UptakeML: tc.delta.UptakeML})
			got := a.report.FirstViolation
			if tc.want == "" {
				if got != nil || !a.report.Passed {
					t.Fatal(got)
				}
				return
			}
			t.Logf("corrupted passed=%t first=%+v", a.report.Passed, got)
			if got == nil || got.Tick != 2999 || got.Invariant != tc.want || a.report.Passed {
				t.Fatalf("corrupted trace passed or missing first failure: %+v", got)
			}
		})
	}
}

// The cover case asks whether an entity alone keeps rain off its ground, so
// an entity's footprint must cover the ground its probe reads.
func TestCoverProbeLiesUnderAnEntity(t *testing.T) {
	d, err := hydrologyCase("cover")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(d.sites, func(p probe) bool { return p.name == "entity" })
	if i < 0 {
		t.Fatal("no entity probe")
	}
	at := d.sites[i].at
	raw, err := os.ReadFile(labPath(layoutAssets + "/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := contracts.Decode[contracts.AssetManifest](raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, arm := range []string{"control", "treatment"} {
		data, _, err := experimentFor("cover", arm)
		if err != nil {
			t.Fatal(err)
		}
		v := data.Manifest.Blocks.Volume
		covers := 0
		for _, e := range data.Entities {
			j := slices.IndexFunc(catalog.Assets, func(a contracts.AssetDefinition) bool { return a.AssetID == e.AssetID })
			if j < 0 {
				t.Fatalf("%s: %s has no asset %s", arm, e.ID, e.AssetID)
			}
			// The kernel's own footprint box: turned 0, centred on the position.
			p, f := e.Transform.Position, catalog.Assets[j].Footprint
			x := (p.X-v.Origin.X)/v.BlockMeters - float64(at.X)
			y := (p.Y-v.Origin.Y)/v.BlockMeters - float64(at.Y)
			z := (p.Z-v.Origin.Z)/v.BlockMeters - float64(at.Z)
			if e.Kind == contracts.EntityKindStructure && y == 1 && math.Abs(x-0.5) < float64(f.Width)/2 && math.Abs(z-0.5) < float64(f.Depth)/2 {
				covers++
			}
		}
		if covers != 1 {
			t.Fatalf("%s: %d structure entities stand on the probed ground, want 1", arm, covers)
		}
	}
}

func TestW3NewlyFloodedFilm(t *testing.T) {
	t.Chdir("../..")
	d, in, e := experimentFor("wetland", "control")
	if e != nil {
		t.Fatal(e)
	}
	_, e = runtime.RunLabWithInputs(d, 219000, func() time.Time { return time.Unix(0, 0) }, in, func(s *world.State, _ []contracts.WorldEvent) error {
		if s.Tick == 219000 {
			g := s.LabGroundAt(world.Cell{X: 6, Y: 3, Z: 6})
			if g.Body == "" || g.PendingML >= 1000 || g.FilmML >= 1000 || s.WaterBudget().ResidualML != 0 {
				t.Fatalf("newly flooded bed does not settle its film into its own pool: %+v", g)
			}
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestW3ReportSamplePeriod(t *testing.T) {
	data, in, err := experimentFor("irrigation", "treatment")
	if err != nil {
		t.Fatal(err)
	}
	d, _ := hydrologyCase("irrigation")
	d.duration = 120
	d.compare = []contracts.Tick{21, 25, 60}
	var firstHash contracts.LabDigest
	var firstDigest string
	for _, period := range []contracts.Tick{1, 3000, 3000} {
		a := newTrial(d, "treatment", data, in, d.duration, period, t.TempDir())
		if e := a.run(data, in); e != nil {
			t.Fatal(e)
		}
		digest := hex.EncodeToString(a.events.Sum(nil))
		if firstHash != "" && (a.report.FinalHash != firstHash || digest != firstDigest) {
			t.Fatalf("sample period changed hash or digest")
		}
		firstHash, firstDigest = a.report.FinalHash, digest
		if a.report.Water.ResidualMl != 0 || a.report.Nutrients.Residual != 0 {
			t.Fatal("independent budget residual")
		}
		cp := a.checkpoints[25]
		i := slices.IndexFunc(a.report.Checkpoints, func(ref contracts.LabCheckpointRef) bool { return ref.Tick == 25 })
		if i < 0 || a.report.Checkpoints[i].File != "checkpoint-25.ckpt" {
			t.Fatal("missing binary checkpoint reference")
		}
		path := filepath.Join(a.dir, a.report.Checkpoints[i].File)
		raw, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(raw, cp.State) || !bytes.HasPrefix(raw, []byte("SYMB")) {
			t.Fatalf("binary checkpoint: %v", err)
		}
		sum, err := os.ReadFile(path + ".sha256")
		if err != nil || string(sum) != hex.EncodeToString(cp.Digest[:])+"\n" {
			t.Fatalf("checkpoint checksum: %v", err)
		}
		resumed := in
		resumed.Resume = cp
		tail := func(inputs runtime.LabInputs) (string, contracts.LabDigest) {
			h := sha256.New()
			var hash contracts.LabDigest
			_, e := runtime.RunLabWithInputs(data, d.duration, func() time.Time { return time.Unix(1800000000, 0) }, inputs, func(s *world.State, evs []contracts.WorldEvent) error {
				if s.Tick > 25 {
					for _, e := range evs {
						raw, err := contracts.Marshal(e)
						if err != nil {
							return err
						}
						h.Write(raw)
						h.Write([]byte{'\n'})
					}
				}
				if s.Tick == d.duration {
					v, err := s.Hash()
					hash = contracts.LabDigest(v)
					return err
				}
				return nil
			})
			if e != nil {
				t.Fatal(e)
			}
			return hex.EncodeToString(h.Sum(nil)), hash
		}
		x, h := tail(in)
		y, j := tail(resumed)
		if x != y || h != j || j != firstHash {
			t.Fatal("checkpoint continuation changed stamped events or state")
		}
	}
}

func TestW3ReportSameSite(t *testing.T) {
	l, e := newTerrain("cycle", 16, 16, contracts.Vec3{X: -4, Y: -2, Z: -4})
	if e != nil {
		t.Fatal(e)
	}
	for z := range 16 {
		for x := range 16 {
			l.column(x, 5, z, "stone")
		}
	}
	for x := 5; x <= 7; x++ {
		l.set(x, 5, 6, "air")
		l.set(x, 4, 6, "air")
		l.set(x, 3, 6, "gravel")
	}
	for i, p := range l.manifest.Soil.Profiles {
		if p.Material == "gravel" {
			l.manifest.Soil.Profiles[i].InitialFillPermille = 0
			l.manifest.Soil.Profiles[i].InfiltrationMmPerHour = 1000
			l.manifest.Soil.Profiles[i].CapacityMm = 10000
		}
	}
	l.entities = []contracts.Entity{l.seed[0]}
	l.entities[0].Transform.Position = l.feet(6, 6, 5)
	d, e := l.build()
	if e != nil {
		t.Fatal(e)
	}
	var in runtime.LabInputs
	for _, r := range contracts.WeatherRegionValues {
		rate := int64(0)
		if r == contracts.WeatherRegionNorthwest {
			rate = 240
		}
		for _, iv := range []contracts.LabRainInterval{{Region: r, EndTick: 3000, MmPerHour: rate}, {Region: r, StartTick: 3000, EndTick: 36000}, {Region: r, StartTick: 36000, EndTick: 39000, MmPerHour: rate}, {Region: r, StartTick: 39000, EndTick: 42000}} {
			in.Rain = append(in.Rain, iv)
		}
	}
	at := contracts.BlockPos{X: 6, Y: 4, Z: 6}
	commandAt(&in, l.manifest.WorldID, 3011, contracts.ActionParams{BuildBlockParams: &contracts.BuildBlockParams{Cell: at, ItemType: "block.plank"}})
	commandAt(&in, l.manifest.WorldID, 3051, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: at}})
	var ids []contracts.WaterBodyID
	var split, merge bool
	_, e = runtime.RunLabWithInputs(d, 42000, func() time.Time { return time.Unix(0, 0) }, in, func(s *world.State, evs []contracts.WorldEvent) error {
		for _, ev := range evs {
			if a := ev.Payload.ActionStatusChangedEvent; a != nil && (a.Status == "failed" || a.Status == "rejected") {
				t.Fatalf("action %s %v", a.Status, a.ReasonCode)
			}
			if b := ev.Payload.BlocksChangedEvent; b != nil && s.Tick >= 3031 && s.Tick < 36000 {
				if len(b.Water.Bodies) >= 2 {
					split = true
				}
				if split && len(b.Water.Removed) > 0 && s.Tick < 6000 {
					merge = true
				}
			}
		}
		if s.Tick == 0 || len(evs) > 0 {
			g := s.LabGroundAt(world.Cell{X: 7, Y: 3, Z: 6})
			if len(ids) == 0 || ids[len(ids)-1] != g.Body {
				ids = append(ids, g.Body)
				t.Log(s.Tick, g.Body, g.DepthMM)
			}
			if s.Tick == 0 || s.Tick%3000 == 0 {
				return s.CheckFieldBalances()
			}
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	if !split || !merge || len(ids) != 6 || ids[0] != "" || ids[1] == "" || ids[1] == ids[2] || ids[3] != ids[1] || ids[4] != "" || ids[5] == "" || slices.Contains(ids[1:4], ids[5]) {
		t.Fatalf("missing formation/split/merge/dry/rewet: %v split %v merge %v", ids, split, merge)
	}
}

func TestW3ExperimentsSeasonal(t *testing.T) {
	island, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"island", "basins"} {
		data, in, e := experimentFor(name, "")
		if e != nil {
			t.Fatal(e)
		}
		if data.Manifest.Seed != 20261207 || data.Manifest.Clock != island.Manifest.Clock || len(in.Rain) != 0 || len(in.Commands) != 0 || len(data.Entities) == 0 {
			t.Fatal("seasonal inputs differ", name)
		}
		for _, e := range data.Entities {
			if e.Kind == contracts.EntityKindCreature {
				t.Fatal("seasonal creature", name)
			}
		}
		d, e := hydrologyCase(name)
		if e != nil || d.duration != 51840000 || !slices.Contains(d.compare, contracts.Tick(19883743)) {
			t.Fatal("seasonal comparison windows", name, d)
		}
	}
}

func TestW3ReportDamagedKernelTrace(t *testing.T) {
	data, in, err := experimentFor("irrigation", "treatment")
	if err != nil {
		t.Fatal(err)
	}
	clean := trial{report: contracts.LabReport{Passed: true}}
	damaged := trial{report: contracts.LabReport{Passed: true, SampleEveryTicks: 10000}}
	_, err = runtime.RunLabWithInputs(data, 6000, func() time.Time { return time.Unix(1800000000, 0) }, in, func(s *world.State, _ []contracts.WorldEvent) error {
		got := s.LabTickReading()
		clean.checkTick(s.Tick, got)
		if s.Tick == 3000 {
			if got.RootWaterML < 1 {
				t.Fatal("test requires an actual withdrawal")
			}
			got.UptakeML--
		}
		damaged.checkTick(s.Tick, got)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	v := damaged.report.FirstViolation
	if !clean.report.Passed || damaged.report.Passed || v == nil || v.Tick != 3000 || v.Invariant != "root_water" {
		t.Fatalf("clean=%+v damaged=%+v", clean.report.FirstViolation, v)
	}
	t.Logf("deleted 1 mL at unsampled tick 3000: passed=%t %s", damaged.report.Passed, v.Detail)
}

func TestW3ReportCoverRemoval(t *testing.T) {
	for _, arm := range []string{"control", "treatment"} {
		d, in, e := experimentFor("cover", arm)
		if e != nil {
			t.Fatal(e)
		}
		var removed bool
		_, e = runtime.RunLabWithInputs(d, 72000, func() time.Time { return time.Unix(0, 0) }, in, func(s *world.State, events []contracts.WorldEvent) error {
			deck := s.LabGroundAt(world.Cell{X: 16, Y: 6, Z: 7})
			section := s.LabGroundAt(world.Cell{X: 16, Y: 3, Z: 7})
			if s.Tick == 18000 && (deck.Status != "ok" || deck.Material != "plank" || deck.Wet || section.DepthMM == 0) {
				t.Fatalf("covered section: %+v %+v", deck, section)
			}
			for _, ev := range events {
				if a := ev.Payload.ActionStatusChangedEvent; a != nil && a.Status == contracts.ActionStatusCompleted {
					for _, entry := range in.Commands {
						dig := entry.Command.Action.DigParams
						if entry.Command.CommandID == a.CommandID && dig != nil && dig.Cell == (contracts.BlockPos{X: 16, Y: 6, Z: 7}) && deck.Status == "unknown" && section.DepthMM > 0 && section.LightPermille > 0 {
							removed = true
						}
					}
				}
			}
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
		if !removed {
			t.Fatalf("%s deck was never legally removed over the flowing section", arm)
		}
	}
}

func TestW3ReportEarliestCaseEvidence(t *testing.T) {
	for _, name := range []string{"wetland", "sites"} {
		d, _ := hydrologyCase(name)
		data, in, e := experimentFor(name, "treatment")
		if e != nil {
			t.Fatal(e)
		}
		a := newTrial(d, "treatment", data, in, d.duration, 10000, t.TempDir())
		if e = a.run(data, in); e != nil {
			t.Fatal(e)
		}
		want := contracts.Tick(1234)
		if name == "wetland" {
			a.first["below_saturation"] = want
		} else {
			delete(a.first, "middle_visible")
			want = 0
		}
		a.evaluate()
		if v := a.report.FirstViolation; v == nil || v.Tick != want {
			t.Errorf("%s localized first failure at %+v, want %d", name, v, want)
		}
	}
}

func TestW3ReportTransientStocks(t *testing.T) {
	for _, tc := range []struct {
		name string
		tick world.LabTickReading
	}{
		{"soil water", world.LabTickReading{WaterResidualML: -1}},
		{"fraction", world.LabTickReading{WaterResidualUL: -1}},
		{"nutrient", world.LabTickReading{NutrientResidual: -1}},
	} {
		a := trial{report: contracts.LabReport{Passed: true, SampleEveryTicks: 10000}}
		a.checkTick(0, world.LabTickReading{})
		a.checkTick(4321, tc.tick)
		a.checkTick(4322, world.LabTickReading{})
		a.checkTick(10000, world.LabTickReading{})
		if a.report.Passed || a.report.FirstViolation.Tick != 4321 {
			t.Fatalf("%s transient not localized: %+v", tc.name, a.report.FirstViolation)
		}
	}
}

func TestW3ReportFloodContinuity(t *testing.T) {
	for _, name := range []string{"sites", "wetland"} {
		t.Run(name, func(t *testing.T) {
			testMissingSupport(t, name)
		})
	}
}

func testMissingSupport(t *testing.T, name string) {
	d, _ := hydrologyCase(name)
	data, in, e := experimentFor(name, "control")
	if e != nil {
		t.Fatal(e)
	}
	a := newTrial(d, "control", data, in, d.duration, 10000, t.TempDir())
	discard := csv.NewWriter(io.Discard)
	a.sites, a.regions, a.budgets, a.bodies = discard, discard, discard, discard
	target := &a.d.sites[0]
	replacement := contracts.BlockPos{Y: 1000}
	if name == "sites" {
		target = &a.d.sites[2] // briefly sample the dry west plot in place of the flooded east
		replacement = a.d.sites[0].at
	}
	original := target.at
	_, e = runtime.RunLabWithInputs(data, 100, func() time.Time { return time.Unix(0, 0) }, in, func(s *world.State, evs []contracts.WorldEvent) error {
		if s.Tick == 22 {
			target.at = replacement
		} else {
			target.at = original
		}
		return a.observe(s, evs)
	})
	if e != nil {
		t.Fatal(e)
	}
	if a.report.Passed || a.report.FirstViolation.Tick != 22 {
		t.Fatalf("intermediate loss of %s: %+v", target.name, a.report.FirstViolation)
	}
	if _, ok := a.first["empty"]; ok {
		t.Fatal("unavailable pond was recorded as empty")
	}
}

func runReportTrials(t *testing.T, name string) []*trial {
	t.Helper()
	d, err := hydrologyCase(name)
	if err != nil {
		t.Fatal(err)
	}
	var trials []*trial
	for _, arm := range arms(d) {
		data, in, e := experimentFor(d.name, arm)
		if e != nil {
			t.Fatal(e)
		}
		a := newTrial(d, arm, data, in, d.duration, 10000, t.TempDir())
		if e = a.run(data, in); e != nil {
			t.Fatal(e)
		}
		trials = append(trials, a)
	}
	return trials
}

func TestW3ReportDugBank(t *testing.T) {
	treatment := runReportTrials(t, "irrigation")[1]
	if !treatment.samples[0].Sites["bank"].Ground.Wet || treatment.samples[21].Sites["bank"].Ground.Status != "unknown" {
		t.Fatal("expected the dig to remove a wet bank at tick 21")
	}
	if tick, ok := treatment.first["bank_receded"]; ok {
		t.Fatalf("excavation reported as water recession at tick %d", tick)
	}
}

func TestW3ReportMissingGround(t *testing.T) {
	for _, tc := range []struct {
		name, site, status string
		tick               contracts.Tick
	}{
		{"wetland", "pond", "unknown", 216000},
		{"flood", "bank", "outside", 8640000},
		{"seams", "section", "unknown", 18021},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trials := runReportTrials(t, tc.name)
			for _, a := range trials {
				a.evaluate()
				if !a.report.Passed {
					t.Fatalf("intact trial: %+v", a.report.FirstViolation)
				}
				a.samples[tc.tick].Sites[tc.site] = reading{Ground: world.LabGround{Status: tc.status}}
				a.evaluate()
			}
			checked := trials[0]
			if tc.name == "seams" {
				// Matching gaps in both traces are not evidence of equivalent terrain.
				compareArms(trials[0], trials[1])
				checked = trials[1]
			}
			if v := checked.report.FirstViolation; v == nil || v.Tick != tc.tick {
				t.Fatalf("%s %s certified as measured ground: %+v", tc.status, tc.site, v)
			}
		})
	}
}

func TestW3ReportUnknownDeck(t *testing.T) {
	trials := runReportTrials(t, "cover")
	trials[0].samples[18000].Sites["deck"] = reading{Ground: world.LabGround{Status: "unknown"}}
	compareArms(trials[0], trials[1])
	v := trials[0].report.FirstViolation
	if v == nil || v.Invariant != "deck" || v.Tick != 18000 {
		t.Fatalf("unknown support certified as dry plank: %+v", v)
	}
}

// Block the only spill route. Even with the same storm the bank must
// stay dry. A shared flat rim would let rain bypass the saddle.
func TestFloodCatchmentIsolation(t *testing.T) {
	d, err := hydrologyCase("flood")
	if err != nil {
		t.Fatal(err)
	}
	_, in, err := experimentFor("flood", "")
	if err != nil {
		t.Fatal(err)
	}
	l, err := basinTrial("flood", "")
	if err != nil {
		t.Fatal(err)
	}
	saddle, bank := cellAt(d.sites[1].at), cellAt(d.sites[2].at)
	l.column(saddle.X, 7, saddle.Z, "stone")
	data, err := l.build()
	if err != nil {
		t.Fatal(err)
	}
	_, err = runtime.RunLabWithInputs(data, 18000, vegetationNow, in, func(s *world.State, _ []contracts.WorldEvent) error {
		if s.Tick%3000 == 0 {
			g := s.LabGroundAt(bank)
			if !g.HasSoil || g.Wet || g.FilmML != 0 || g.WaterML != 0 {
				t.Fatalf("tick %d: rain reached isolated bank: %+v", s.Tick, g)
			}
			if s.Tick == 18000 && s.WaterBudget().AdmittedRainML != 592000 {
				t.Fatal("missing storm")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// At the first allocation, before the storm can waterlog the plot, the
// ordinary fill must leave the plant nutrient-limited at equal water supply.
func TestMaterialsStartsNutrientLimited(t *testing.T) {
	d, err := hydrologyCase("materials")
	if err != nil {
		t.Fatal(err)
	}
	runArm := func(arm string) *trial {
		data, in, err := experimentFor(d.name, arm)
		if err != nil {
			t.Fatal(err)
		}
		a := newTrial(d, arm, data, in, d.duration, 3000, t.TempDir())
		if err := a.run(data, in); err != nil {
			t.Fatal(err)
		}
		a.evaluate()
		return a
	}
	control, compost := runArm("control"), runArm("treatment")
	a, b := control.samples[3000].Sites["garden"], compost.samples[3000].Sites["garden"]
	if a.Ground.WaterML != b.Ground.WaterML || a.Root.WaterUptakeML == 0 || a.Root.WaterUptakeML != b.Root.WaterUptakeML ||
		a.Root.LimitingFactor != "nutrients" || b.Root.LimitingFactor != "none" {
		t.Fatalf("first allocation: ordinary %+v, compost %+v", a, b)
	}
	compareArms(control, compost)
	if !control.report.Passed || !compost.report.Passed {
		t.Fatalf("materials: ordinary %+v, compost %+v", control.report.FirstViolation, compost.report.FirstViolation)
	}
}
