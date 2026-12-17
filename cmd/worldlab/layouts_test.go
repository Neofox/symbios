package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestW3Layouts(t *testing.T) {
	t.Chdir("../..")
	if _, err := loadLayout("unknown"); err == nil {
		t.Fatal("unknown layout selected a fallback")
	}
	for _, name := range []string{"hollow", "coast", "basins", "fieldlab", "island"} {
		t.Run(name, func(t *testing.T) {
			data, err := loadLayout(name)
			if err != nil {
				t.Fatal(err)
			}
			start, err := runtime.LoadLabStart(data, "assets/runtime")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := contracts.Encode(start); err != nil {
				t.Fatal(err)
			}
			m, w := data.Manifest, start.Blocks
			if start.BundleID != contracts.LabDigest(data.Bundle.ID()) || w.WorldID != m.WorldID || w.EventCursor != 0 || w.Epoch != nil {
				t.Fatal("wrong lab start identity")
			}
			if err := blocks.ValidateWorld(w, m.Blocks); err != nil {
				t.Fatal(err)
			}
			if err := blocks.VerifyFingerprints(w); err != nil {
				t.Fatal(err)
			}
			if name == "island" {
				if w.Fingerprint != "cde00b283b8974f4" {
					t.Fatal("installed world was substituted")
				}
				return
			}
			if w.WorldID == "wld_island" {
				t.Fatal("depends on installed world")
			}
			for _, b := range w.Water {
				if slices.Contains([]contracts.WaterBodyID{"wb_pond", "wb_lake", "wb_sea"}, b.ID) {
					t.Fatal("island body", b.ID)
				}
			}
			if name == "hollow" && (len(data.Entities) != 0 || len(w.Water) != 0 || len(w.Props) != 0) {
				t.Fatal("hollow must start empty")
			}
			if name == "basins" && (len(w.Water) < 2 || w.Volume.Size.X == w.Volume.Size.Z || w.Volume.Origin.X == 0) {
				t.Fatal("expected independent offset basins")
			}
			if name == "coast" && !slices.ContainsFunc(w.Water, func(b contracts.WaterBody) bool { return b.Kind == contracts.WaterBodyKindSea }) {
				t.Fatal("missing open coast")
			}
			s, err := world.NewState(data.Bundle, data.Entities)
			if err != nil {
				t.Fatal(err)
			}
			p := start.DefaultSupport
			if _, ok := s.FieldAt(world.Cell{X: int(p.X), Y: int(p.Y), Z: int(p.Z)}); !ok {
				t.Fatal("unsupported default probe", p)
			}
			for _, e := range data.Entities {
				if e.Kind == contracts.EntityKindFlora {
					if _, ok := s.RootAt(e.ID); !ok {
						t.Fatal("unsupported plant", e.ID)
					}
				}
				if e.Kind == contracts.EntityKindCreature {
					nav, err := s.Navigation()
					if err != nil {
						t.Fatal(err)
					}
					if c, ok := nav.CellAt(e.Transform.Position); !ok || !nav.Standable(c) {
						t.Fatal("invalid spawn", c)
					}
				}
			}
			if name == "fieldlab" {
				seed, _, err := runtime.LoadLabSeed("worlds/fieldlab")
				if len(m.Vegetation.Founders) != 5 || len(w.Plants) != 5 {
					t.Fatal("missing cloned founders")
				}
				for _, f := range m.Vegetation.Founders {
					e := s.Entity(contracts.EntityID(f.OwnerID))
					if e == nil || e.Kind != contracts.EntityKindFlora || f.Species != "flora.carrot" {
						t.Fatal(f)
					}
					r, ok := s.RootAt(e.ID)
					if !ok || blockPos(r.Support) != f.Support {
						t.Fatal("invalid cloned support", f)
					}
				}
				m.Vegetation.Founders = m.Vegetation.Founders[:1]
				if err != nil || !reflect.DeepEqual(m, seed) {
					t.Fatal("garden manifest drifted from its authored seed", err)
				}
				// Same catalog values with different bytes still identify a different bundle.
				dir := t.TempDir()
				raw, err := os.ReadFile("assets/runtime/manifest.json")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "manifest.json"), append(raw, ' '), 0600); err != nil {
					t.Fatal(err)
				}
				if _, err := runtime.LoadLabStart(data, dir); err == nil {
					t.Fatal("stale catalog accepted")
				}
				testPlayable(t, data)
				fresh, err := runtime.LoadLabStart(data, layoutAssets)
				if err != nil || fresh.Blocks.Fingerprint != w.Fingerprint || fresh.Blocks.Props[0].GathersLeft != nil {
					t.Fatal("trial changed the starting export", err)
				}
			}
		})
	}
}

// Each build spends the actual yield. Completion and the next admission
// deliberately coincide, so a stale inventory or early admission fails.
func testPlayable(t *testing.T, data runtime.WorldData) {
	t.Helper()
	var inputs runtime.LabInputs
	submit := func(action contracts.ActionParams) {
		tick := contracts.Tick(1 + 20*len(inputs.Commands))
		cmd := contracts.ActionCommand{
			WorldID: data.Manifest.WorldID, CreatureID: "ent_gardener", CommandID: contracts.CommandID(fmt.Sprintf("cmd_trial%04d", len(inputs.Commands))),
			Issuer: contracts.CommandIssuerTestScript, ObservedTick: tick, ExpiresAtTick: tick + 100, IssuedAtUnixMillis: 1_796_637_600_000, Action: action,
		}
		inputs.Commands = append(inputs.Commands, contracts.LabCommand{SubmitTick: tick, Command: cmd})
	}
	dig := func(p contracts.BlockPos) { submit(contracts.ActionParams{DigParams: &contracts.DigParams{Cell: p}}) }
	build := func(p contracts.BlockPos, item contracts.Slug) {
		submit(contracts.ActionParams{BuildBlockParams: &contracts.BuildBlockParams{Cell: p, ItemType: item}})
	}
	// Walk to the rim (14,5,12) to see into the low recess and back to
	// spawn for the raised one. Displaced soil water can fill the low
	// recess, so build before digging.
	submit(walkTo(-0.75, 0.5, -1.75))
	build(contracts.BlockPos{X: 13, Y: 3, Z: 12}, "block.plank")
	submit(walkTo(-0.25, 0.5, -3.25))
	build(contracts.BlockPos{X: 17, Y: 4, Z: 12}, "block.plank")
	for i, item := range []contracts.Slug{"block.loam", "block.peat", "block.gravel", "block.dirt"} {
		p := contracts.BlockPos{X: 13 + int64(i), Y: 4, Z: 10}
		if item == "block.dirt" {
			p.Z = 11
		}
		dig(p)
		if item == "block.dirt" {
			submit(contracts.ActionParams{CraftParams: &contracts.CraftParams{RecipeID: "recipe.pack_mud"}})
		}
		build(p, item)
	}
	submit(contracts.ActionParams{GatherParams: &contracts.GatherParams{SceneryID: new(contracts.SceneryID("scn_000001"))}})
	build(contracts.BlockPos{X: 17, Y: 4, Z: 10}, "block.compost")
	roof := contracts.BlockPos{X: 18, Y: 7, Z: 10}
	build(roof, "block.plank")
	dig(roof)
	build(contracts.BlockPos{X: 16, Y: 6, Z: 7}, "block.plank")
	dig(contracts.BlockPos{X: 15, Y: 4, Z: 7})
	var finished int
	var reached bool
	_, err := runtime.RunLabWithInputs(data, 400, func() time.Time { return time.Unix(1800000000, 0) }, inputs, func(s *world.State, events []contracts.WorldEvent) error {
		for _, e := range events {
			if a := e.Payload.ActionStatusChangedEvent; a != nil {
				switch a.Status {
				case contracts.ActionStatusCompleted:
					finished++
				case contracts.ActionStatusFailed, contracts.ActionStatusRejected:
					t.Fatalf("tick %d %s: %s %s", s.Tick, a.CommandID, a.Status, *a.ReasonCode)
				}
			}
		}
		if s.Tick == 400 {
			site, ok := s.FieldAt(world.Cell{X: 19, Y: 3, Z: 7})
			reached = ok && site.DepthMM > 0
			amended, ok := s.FieldAt(world.Cell{X: 18, Y: 4, Z: 10})
			if !ok || amended.Nutrients != 25 || s.WaterBudget().CompostNutrients != 25 {
				t.Fatal("litter did not fund the neighbouring bed", amended)
			}
			return s.CheckFieldBalances()
		}
		return nil
	})
	if err != nil || finished != len(inputs.Commands) || !reached {
		t.Fatal(err, finished, "actions, water reached bed:", reached)
	}
}

func TestW3BuildingApproaches(t *testing.T) {
	data, inputs, err := experimentFor("building", "")
	if err != nil {
		t.Fatal(err)
	}
	_, seed, err := runtime.LoadLabSeed(labPath("worlds/fieldlab"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = runtime.RunLabWithInputs(data, 100, func() time.Time { return time.Unix(0, 0) }, inputs, func(s *world.State, events []contracts.WorldEvent) error {
		for _, e := range events {
			if a := e.Payload.ActionStatusChangedEvent; a != nil && (a.Status == contracts.ActionStatusFailed || a.Status == contracts.ActionStatusRejected) {
				t.Fatalf("tick %d %s: %s %s", s.Tick, a.CommandID, a.Status, *a.ReasonCode)
			}
		}
		switch s.Tick {
		case 41:
			for _, at := range []world.Cell{{X: 13, Y: 3, Z: 12}, {X: 17, Y: 4, Z: 12}} {
				if g := s.LabGroundAt(at); g.Material != "plank" {
					t.Fatalf("expected plank at %v, got %+v", at, g)
				}
			}
		case 100:
			if got := s.Entity("ent_gardener").Transform.Position; got != seed[0].Transform.Position {
				t.Fatalf("gardener at %v, want the original flood observation point %v", got, seed[0].Transform.Position)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Each source can flow off its ledge, but its fixed head cannot annex
// the finite ponds across the valley.
func TestW3LayoutsBasinSources(t *testing.T) {
	t.Chdir("../..")
	data, err := loadLayout("basins")
	if err != nil {
		t.Fatal(err)
	}
	const until = 108000
	_, err = runtime.RunLab(data, until, func() time.Time { return time.Unix(1800000000, 0) }, func(s *world.State, _ []contracts.WorldEvent) error {
		if s.Tick == 5 && s.WaterBudget().SpringOutML != 10000 {
			t.Fatal("both spring heads must supply their own hollow", s.WaterBudget())
		}
		if s.Tick == until {
			if s.WaterBudget().FiniteML == 0 {
				t.Fatal("all finite ponds swallowed by fixed springs")
			}
			return s.CheckFieldBalances()
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A variant may remove a body before building a second export. Derive
// contact afresh, without leaking the first export's wet bits.
func TestW3LayoutsFreshContact(t *testing.T) {
	t.Chdir("../..")
	l, err := fieldLayout("coast")
	if err != nil {
		t.Fatal(err)
	}
	coast, err := l.build()
	if err != nil {
		t.Fatal(err)
	}
	for z := range 16 {
		for x := 28; x < 32; x++ {
			l.set(x, 4, z, "air")
		}
	}
	l.start.Water = nil
	closed, err := l.build()
	if err != nil {
		t.Fatal(err)
	}
	if closed.Bundle.ID() == coast.Bundle.ID() {
		t.Fatal("terrain change reused the bundle")
	}
}
