package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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
	if err := run([]string{"hydrology", "-case", "irrigation", "-out", out, "-ticks", "1"}, &progress); err == nil {
		t.Fatal("truncated gate accepted")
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
