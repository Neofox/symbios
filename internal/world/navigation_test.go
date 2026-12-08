package world

import (
	"bytes"
	"encoding/json/v2"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

const testBundleID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func readWorldJSON[T any](t testing.TB, path string) T {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var data T
	if err = json.Unmarshal(raw, &data, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	return data
}

func loadTerrainInputs(t testing.TB) (contracts.WorldManifest, contracts.TerrainData, contracts.AssetManifest, []contracts.Entity) {
	t.Helper()
	m, entities := loadIsland(t)
	data := readWorldJSON[contracts.TerrainData](t, "../../assets/runtime/terrain/island.json")
	catalog := readWorldJSON[contracts.AssetManifest](t, "../../assets/runtime/manifest.json")
	return m, data, catalog, entities
}

func buildNavigation(t testing.TB, m contracts.WorldManifest, data contracts.TerrainData, catalog contracts.AssetManifest, entities []contracts.Entity) (*State, *Navigation) {
	t.Helper()
	var start contracts.BlockWorld
	if m.WorldID == "wld_island" {
		_, start = bt.Island(t)
	} else {
		m.Blocks = bt.Rules(16, 16, 16)
		start = bt.World(m.Blocks, nil, nil, nil)
		start.WorldID = m.WorldID
	}
	terrain, err := NewBundle(m, data, catalog, start, testBundleID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(terrain, entities)
	if err != nil {
		t.Fatal(err)
	}
	nav, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	return s, nav
}

func grid(x, z int64) contracts.GridCoord { return contracts.GridCoord{X: x, Z: z} }

func TestIslandRoutes(t *testing.T) {
	m, data, catalog, entities := loadTerrainInputs(t)
	state, nav := buildNavigation(t, m, data, catalog, entities)
	spawn := state.Entity("ent_000001").Transform.Position
	start, ok := nav.terrain.CellAt(spawn.X, spawn.Z)
	if !ok || start != grid(128, 130) {
		t.Fatalf("spawn cell = %v, %v", start, ok)
	}
	t.Run("named site areas", func(t *testing.T) {
		sites := readWorldJSON[[]struct {
			ID string  `json:"id"`
			X  float64 `json:"x"`
			Z  float64 `json:"z"`
			R  float64 `json:"r"`
		}](t, "../../assets/source/terrain/island-sites.json")
		if len(sites) != 14 {
			t.Fatalf("reference sites = %d", len(sites))
		}
		for _, site := range sites {
			// Choose a reachable cell centre anywhere in the actual authored disc.
			// Site centres can be covered by their landmark's solid footprint.
			var hasLand, reachable bool
			for i := range data.Heights {
				c := nav.terrain.coord(i)
				x := data.Origin.X + (float64(c.X)+0.5)*data.CellSizeMeters
				z := data.Origin.Z + (float64(c.Z)+0.5)*data.CellSizeMeters
				if math.Hypot(x-site.X, z-site.Z) > site.R || !nav.Passable(c) {
					continue
				}
				hasLand = true
				path := nav.Route(start, c)
				if len(path) == 0 {
					continue
				}
				if path[0] != start || path[len(path)-1] != c {
					t.Fatalf("%s: wrong route endpoints", site.ID)
				}
				for i := 1; i < len(path); i++ {
					if !nav.CanStep(path[i-1], path[i]) {
						t.Fatalf("%s: invalid edge %v -> %v", site.ID, path[i-1], path[i])
					}
				}
				t.Logf("%s reached at (%d,%d) in %d steps", site.ID, c.X, c.Z, len(path)-1)
				reachable = true
				break
			}
			if !hasLand {
				t.Errorf("%s contains no passable cells", site.ID)
			}
			if !reachable {
				t.Logf("%s has no route from spawn", site.ID)
			}
			if reachable != (site.ID != "lake_islet") {
				t.Errorf("%s reachable = %v", site.ID, reachable)
			}
		}
	})
	t.Run("action endpoints", func(t *testing.T) {
		for _, target := range []contracts.Vec3{{X: -5.6, Z: -6.6}, {X: 7.6, Z: 5.4}, {X: 4.5, Z: -2.45}, {X: -10, Z: 7.4}} {
			path := nav.RouteToPoint(spawn, target)
			if len(path) == 0 || path[0] != spawn {
				t.Fatalf("could not route from spawn to %v", target)
			}
			h, ok := nav.WalkHeight(target.X, target.Z)
			target.Y = h
			if !ok || path[len(path)-1] != target {
				t.Errorf("route endpoint = %v, want %v", path[len(path)-1], target)
			}
		}
		oak := state.Entity("ent_000011").Transform.Position
		for _, a := range m.Actions {
			switch a.Kind {
			case contracts.ActionKindGather:
				if math.Hypot(-5.6-oak.X, -6.6-oak.Z) > a.RangeMeters || math.Hypot(-5.5-oak.X, -6.5-oak.Z) <= a.RangeMeters {
					t.Fatal("oak approach must preserve its sub-cell gather range")
				}
			case contracts.ActionKindDrink:
				if !nav.WithinPondRange(7.6, 5.4, "pond", a.RangeMeters) ||
					nav.WithinPondRange(7.6, 5.4, "lake", a.RangeMeters) || nav.WithinPondRange(8.5, 6.5, "pond", a.RangeMeters) {
					t.Fatal("only the dry bank within range of the actual pond should allow drinking")
				}
			}
		}
		for _, c := range []contracts.GridCoord{grid(132, 124), grid(121, 119), grid(122, 120), grid(118, 136), grid(117, 139), grid(136, 134)} {
			if nav.Passable(c) || nav.Route(start, c) != nil {
				t.Errorf("reached blocked seed footprint or submerged pond at %v", c)
			}
		}
	})
	t.Run("static blockers", func(t *testing.T) {
		for _, c := range []contracts.GridCoord{grid(69, 59), grid(69, 60), grid(69, 61), grid(113, 145)} {
			if !nav.terrain.cells[nav.terrain.index(c)].blocked || nav.Passable(c) {
				t.Errorf("missing ruin wall or off-centre tree at %v", c)
			}
		}
		for _, c := range []contracts.GridCoord{grid(68, 60), grid(113, 144)} {
			if nav.terrain.cells[nav.terrain.index(c)].blocked {
				t.Errorf("static footprint extends into %v", c)
			}
		}
	})
	t.Run("placement", func(t *testing.T) {
		for _, tc := range []struct {
			asset contracts.Slug
			at    contracts.GridCoord
			turns contracts.QuarterTurns
			fits  bool
		}{
			{"structure.cabin.small", grid(150, 185), 0, true},
			{"structure.cabin.small", grid(116, 136), 0, false},
			{"structure.cabin.small", grid(112, 140), 0, true},
			{"structure.cabin.small", grid(112, 140), 1, false},
			{"structure.cabin.small", grid(64, 41), 0, false},
			{"prop.driftwood", grid(64, 41), 0, true},
		} {
			if got := nav.CanPlace(tc.asset, tc.at, tc.turns); got != tc.fits {
				t.Errorf("placement %s at %v r%d = %v", tc.asset, tc.at, tc.turns, got)
			}
		}
	})
}

func TestIslandWalkingAndGroundHeights(t *testing.T) {
	m, data, catalog, entities := loadTerrainInputs(t)
	_, nav := buildNavigation(t, m, data, catalog, entities)
	if h, ok := nav.terrain.GroundHeight(68.5, -35.5); !ok || h != 5.5 {
		t.Fatalf("riverbed = %v, %v", h, ok)
	}
	if h, ok := nav.WalkHeight(68.5, -35.5); !ok || h != 6 {
		t.Fatalf("deck = %v, %v", h, ok)
	}
	for z := int64(91); z < 97; z++ {
		a, b := grid(196, z), grid(196, z+1)
		if !nav.CanStep(a, b) || !nav.CanStep(b, a) {
			t.Fatalf("bridge crossing missing at %d", z)
		}
	}
	low, high, cliff := grid(132, 131), grid(131, 131), grid(131, 132)
	if !nav.CanStep(low, high) || !nav.CanStep(high, low) || nav.CanStep(high, cliff) || nav.CanStep(cliff, high) {
		t.Fatal("west ramp or adjacent cliff has incorrect connectivity")
	}
	checked := map[contracts.TerrainDir]bool{}
	for _, r := range data.Ramps {
		if checked[r.Dir] {
			continue
		}
		checked[r.Dir] = true
		base := data.Origin.Y + float64(data.Heights[r.Z*data.GridWidth+r.X])*data.HeightStepMeters
		for tile := range 4 {
			tread := tile
			if r.Dir == "w" || r.Dir == "n" {
				tread = 3 - tile
			}
			want := base + float64(tread+1)*data.HeightStepMeters/4
			for _, within := range []float64{0, 0.125} {
				along := float64(tile)/4 + within
				fx, fz := 0.125, along
				if r.Dir == "e" || r.Dir == "w" {
					fx, fz = along, 0.125
				}
				h, ok := nav.terrain.GroundHeight(data.Origin.X+(float64(r.X)+fx)*data.CellSizeMeters, data.Origin.Z+(float64(r.Z)+fz)*data.CellSizeMeters)
				if !ok || h != want {
					t.Fatalf("ramp %s tile %d fraction %g: got %g want %g", r.Dir, tile, within, h, want)
				}
			}
		}
	}
	if len(checked) != 4 {
		t.Fatal("missing reference ramps")
	}
	// A flush, dry bank isolates the deck axis rule. The spawn edit tests sea-level
	// classification independently of any pond mask.
	data.Heights[92*data.GridWidth+197] = 12
	data.Heights[130*data.GridWidth+128] = 0
	_, modified := buildNavigation(t, m, data, catalog, entities)
	deck, side, spawn := grid(196, 92), grid(197, 92), grid(128, 130)
	if !modified.Passable(side) || modified.CanStep(side, deck) || modified.CanStep(deck, side) || modified.Passable(spawn) {
		t.Fatal("bridge side-bank or non-pond sea-level classification failed")
	}
	data.SeaLevelMeters = 0
	_, atSea := buildNavigation(t, m, data, catalog, entities)
	if !atSea.Passable(spawn) {
		t.Fatal("dry non-pond ground level with sea should be walkable")
	}
}

func TestGroundAgreesWithRecordedFixtures(t *testing.T) {
	m, data, catalog, entities := loadTerrainInputs(t)
	_, nav := buildNavigation(t, m, data, catalog, entities)
	const root = "../../contracts/v1/fixtures"
	snap := readWorldJSON[contracts.WorldSnapshot](t, root+"/valid/WorldSnapshot/island-midmorning.json")
	for _, e := range snap.Entities {
		p := e.Transform.Position
		height, ok := nav.terrain.GroundHeight(p.X, p.Z)
		if e.Kind == contracts.EntityKindWater {
			// The water entity is anchored at the highest bank touching the pivot.
			for _, dx := range []float64{-0.01, 0.01} {
				for _, dz := range []float64{-0.01, 0.01} {
					at, _ := nav.terrain.GroundHeight(p.X+dx, p.Z+dz)
					height = max(height, at)
				}
			}
		}
		if !ok || height != p.Y {
			t.Errorf("entity %s ground = %v, want %v", e.ID, height, p.Y)
		}
	}
	files, err := filepath.Glob(root + "/streams/*.jsonl")
	if err != nil || len(files) == 0 {
		t.Fatalf("stream fixtures: %v", err)
	}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for line := range bytes.SplitSeq(bytes.TrimSpace(raw), []byte("\n")) {
			msg, err := contracts.Decode[contracts.StreamMessage](line)
			if err != nil {
				t.Fatal(err)
			}
			if msg.DeltaMessage == nil {
				continue
			}
			for _, pose := range msg.DeltaMessage.Delta.Poses {
				p := pose.Transform.Position
				if h, ok := nav.terrain.GroundHeight(p.X, p.Z); !ok || math.Abs(h-p.Y) > 1e-6 {
					t.Errorf("%s pose %s at %v, ground %g", path, pose.EntityID, p, h)
				}
			}
		}
	}
}

func TestDynamicFootprintsFollowEntityChanges(t *testing.T) {
	m, data, catalog, entities := loadTerrainInputs(t)
	s, first := buildNavigation(t, m, data, catalog, entities)
	for _, tc := range []struct {
		id contracts.EntityID
		n  int
	}{{"ent_000010", 1}, {"ent_000011", 4}, {"ent_000020", 20}} {
		f, err := first.terrain.entityFootprint(*s.Entity(tc.id))
		if err != nil {
			t.Fatal(err)
		}
		if int(f.size.Width*f.size.Depth) != tc.n {
			t.Fatalf("%s footprint %v, want %d cells", tc.id, f, tc.n)
		}
		for c := range f.cells {
			if first.Passable(c) {
				t.Fatalf("%s footprint %v is passable", tc.id, c)
			}
		}
	}
	cabin := s.Entity("ent_000020")
	original := *cabin.Construction
	cabin.Transform.Position = contracts.Vec3{} // anchor wins, even for a stale renderer transform
	cabin.Construction.Anchor = grid(150, 185)
	cabin.Construction.Rotation = 1
	next, err := s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	if !first.Passable(grid(154, 185)) || next.Passable(grid(154, 185)) || !next.Passable(original.Anchor) {
		t.Fatal("rotated construction did not move its occupancy independently of the original snapshot")
	}
	// A nonblocking constructed asset reserves its cells for placement.
	if !s.Remove(cabin.ID) {
		t.Fatal("missing cabin")
	}
	furniture := *s.Entity("ent_000031")
	furniture.ID = s.NewEntityID()
	furniture.Construction = &contracts.Construction{Anchor: grid(150, 185), Footprint: contracts.GridFootprint{Width: 1, Depth: 1}}
	if err := s.Insert(furniture); err != nil {
		t.Fatal(err)
	}
	next, err = s.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	if !next.Passable(grid(150, 185)) || next.CanPlace("structure.cabin.small", grid(150, 185), 0) {
		t.Fatal("nonblocking construction should reserve its placement")
	}
	furniture.ID = s.NewEntityID()
	furniture.AssetID = "unknown.asset"
	if err := s.Insert(furniture); err == nil || s.Entity(furniture.ID) != nil {
		t.Fatal("invalid entity insert was accepted or partially applied")
	}
	s.Entity("ent_000031").AssetID = "missing.asset"
	if _, err := s.Navigation(); err == nil {
		t.Fatal("invalid live mutation should fail navigation")
	}
}

func TestCardinalRouteTieBreakAndBounds(t *testing.T) {
	m, data, catalog := flatInputs()
	_, nav := buildNavigation(t, m, data, catalog, nil)
	start := grid(1, 1)
	want := []contracts.GridCoord{start, grid(1, 0), grid(2, 0)}
	if got := nav.Route(start, grid(2, 0)); !slices.Equal(got, want) {
		t.Fatalf("north-first tie-break: %v", got)
	}
	if got := nav.Route(start, start); !slices.Equal(got, []contracts.GridCoord{start}) {
		t.Fatalf("route to self: %v", got)
	}
	for _, c := range []contracts.GridCoord{grid(-1, 0), grid(0, -1), grid(5, 0), grid(0, 5)} {
		if nav.Passable(c) || nav.Route(start, c) != nil || nav.CanStep(c, start) {
			t.Fatalf("out-of-grid cell %v traversable", c)
		}
	}
	if nav.CanStep(start, grid(0, 0)) || nav.CanStep(start, start) {
		t.Fatal("non-cardinal step")
	}
	if cell, ok := nav.terrain.CellAt(1, math.Nextafter(1, 0)); !ok || cell != grid(1, 0) {
		t.Fatalf("half-open cell boundary = %v, %v", cell, ok)
	}
	if nav.CanPlace("test.asset", grid(3, 1), 0) || !nav.CanPlace("test.asset", grid(3, 1), 1) {
		t.Fatal("rotation must check the inclusive bounds over every footprint cell")
	}
}
