package world

import (
	"testing"

	"symbios/generated/go/contracts"
)

// A level synthetic island for isolating one malformed layer or edge at a time.
func flatInputs() (contracts.WorldManifest, contracts.TerrainData, contracts.AssetManifest) {
	m := contracts.WorldManifest{
		WorldID: "wld_test", Clock: contracts.ClockRules{StepMillis: 100, BioStepMillis: 1000, DayLengthMillis: 86400000},
		Spatial:   contracts.SpatialRules{GridWidth: 5, GridDepth: 5, CellSizeMeters: 1, HeightStepMeters: 0.5, VoxelSizeMeters: 0.0625},
		Placement: contracts.PlacementBounds{Min: grid(0, 0), Max: grid(3, 3), MaxHeightMeters: 24}, AssetManifestVersion: "1.0.0",
	}
	data := contracts.TerrainData{Version: 3, GridWidth: 5, GridDepth: 5, CellSizeMeters: 1, HeightStepMeters: 0.5,
		WorldGrid: contracts.TerrainWorldGrid{GridWidth: 5, GridDepth: 5}, SeaLevelMeters: 0.25,
		Heights: make([]int64, 25), Surface: make([]int64, 25)}
	for i := range data.Heights {
		data.Heights[i] = 2
	}
	catalog := contracts.AssetManifest{ManifestVersion: "1.0.0", VoxelSizeMeters: 0.0625, Assets: []contracts.AssetDefinition{
		{AssetID: "test.asset", Footprint: contracts.GridFootprint{Width: 2, Depth: 1}, BlocksNavigation: true},
	}}
	return m, data, catalog
}

func TestTerrainRejectsInvalidInputs(t *testing.T) {
	pond := contracts.TerrainPond{ID: "pond", LevelMeters: 0.9, Cells: []int64{12}}
	ramp := contracts.TerrainRamp{X: 1, Z: 1, Dir: "n"}
	bridge := contracts.TerrainBridge{X: 2, Z: 2, Dir: "e", Length: 1, Deck: 2}
	for _, tc := range []struct {
		name   string
		mutate func(*contracts.TerrainData)
	}{
		{"wrong version", func(d *contracts.TerrainData) { d.Version = 2 }},
		{"shifted elevation", func(d *contracts.TerrainData) { d.Origin.Y++ }},
		{"shifted grid", func(d *contracts.TerrainData) { d.WorldGrid.Origin.X++ }},
		{"grid width", func(d *contracts.TerrainData) { d.WorldGrid.GridWidth-- }},
		{"cell size", func(d *contracts.TerrainData) { d.CellSizeMeters *= 2 }},
		{"height units", func(d *contracts.TerrainData) { d.HeightStepMeters *= 2 }},
		{"short heights", func(d *contracts.TerrainData) { d.Heights = d.Heights[:24] }},
		{"short surface", func(d *contracts.TerrainData) { d.Surface = d.Surface[:24] }},
		{"invalid height", func(d *contracts.TerrainData) { d.Heights[0] = 97 }},
		{"invalid surface", func(d *contracts.TerrainData) { d.Surface[0] = 15 }},
		{"duplicate pond id", func(d *contracts.TerrainData) {
			d.Heights[12] = 1
			d.Ponds = []contracts.TerrainPond{pond, pond}
		}},
		{"overlapping water masks", func(d *contracts.TerrainData) {
			d.Heights[12] = 1
			d.Ponds = []contracts.TerrainPond{pond, {ID: "other", LevelMeters: 0.9, Cells: []int64{12}}}
		}},
		{"duplicate water cell", func(d *contracts.TerrainData) {
			d.Heights[12] = 1
			d.Ponds = []contracts.TerrainPond{{ID: "pond", LevelMeters: 0.9, Cells: []int64{12, 12}}}
		}},
		{"water outside grid", func(d *contracts.TerrainData) {
			d.Ponds = []contracts.TerrainPond{{ID: "pond", LevelMeters: 0.9, Cells: []int64{25}}}
		}},
		{"water above its bed required", func(d *contracts.TerrainData) { d.Ponds = []contracts.TerrainPond{pond} }},
		{"leaking pond", func(d *contracts.TerrainData) {
			d.Heights[12], d.Heights[13] = 1, 1
			d.Ponds = []contracts.TerrainPond{pond}
		}},
		{"ramp outside grid", func(d *contracts.TerrainData) { d.Ramps = []contracts.TerrainRamp{{X: 0, Z: 0, Dir: "w"}} }},
		{"ramp direction", func(d *contracts.TerrainData) { d.Ramps = []contracts.TerrainRamp{{X: 0, Z: 0, Dir: "up"}} }},
		{"ramp rise", func(d *contracts.TerrainData) { d.Ramps = []contracts.TerrainRamp{ramp} }},
		{"duplicate ramp", func(d *contracts.TerrainData) {
			d.Heights[1]++
			d.Ramps = []contracts.TerrainRamp{ramp, ramp}
		}},
		{"bridge bank outside grid", func(d *contracts.TerrainData) {
			d.Bridges = []contracts.TerrainBridge{{X: 0, Z: 1, Dir: "e", Length: 1, Deck: 2}}
		}},
		{"bridge bank level", func(d *contracts.TerrainData) {
			d.Heights[11]++
			d.Bridges = []contracts.TerrainBridge{bridge}
		}},
		{"bridge above its bed required", func(d *contracts.TerrainData) { d.Bridges = []contracts.TerrainBridge{bridge} }},
		{"overlapping decks", func(d *contracts.TerrainData) {
			d.Heights[12]--
			d.Bridges = []contracts.TerrainBridge{bridge, bridge}
		}},
		{"submerged bridge banks", func(d *contracts.TerrainData) {
			d.Heights[12]--
			d.SeaLevelMeters = 1.1
			d.Bridges = []contracts.TerrainBridge{bridge}
		}},
		{"unknown prop", func(d *contracts.TerrainData) { d.Props = []contracts.TerrainProp{{AssetID: "missing.prop"}} }},
		{"off-centre multi-cell blocker", func(d *contracts.TerrainData) {
			d.Props = []contracts.TerrainProp{{AssetID: "test.asset", X: 2.25, Z: 2.5}}
		}},
		{"blocker extends past grid", func(d *contracts.TerrainData) {
			d.Props = []contracts.TerrainProp{{AssetID: "test.asset", X: 0, Z: 2.5}}
		}},
		{"invalid prop pivot", func(d *contracts.TerrainData) {
			d.Props = []contracts.TerrainProp{{AssetID: "test.asset", X: 5, Z: 1}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, d, cat := flatInputs()
			tc.mutate(&d)
			if _, err := NewTerrain(m, d, cat, testBundleID); err == nil {
				t.Fatal("invalid terrain accepted")
			}
		})
	}
}

func TestTerrainCatalogAndBinding(t *testing.T) {
	m, d, cat := flatInputs()
	m.Spatial.VoxelSizeMeters, cat.VoxelSizeMeters = 0.2, 0.2
	if _, err := NewTerrain(m, d, cat, testBundleID); err != nil {
		t.Fatalf("five voxels per metre: %v", err)
	}
	if _, err := NewTerrain(m, d, cat, "invalid"); err == nil {
		t.Fatal("missing bundle identity accepted")
	}
	cat.VoxelSizeMeters *= 2
	if _, err := NewTerrain(m, d, cat, testBundleID); err == nil {
		t.Fatal("catalog voxel size mismatch accepted")
	}
	cat.VoxelSizeMeters = m.Spatial.VoxelSizeMeters
	cat.ManifestVersion = "2.0.0"
	if _, err := NewTerrain(m, d, cat, testBundleID); err == nil {
		t.Fatal("catalog version mismatch accepted")
	}
	cat.ManifestVersion = m.AssetManifestVersion
	cat.Assets = append(cat.Assets, cat.Assets[0])
	if _, err := NewTerrain(m, d, cat, testBundleID); err == nil {
		t.Fatal("duplicate catalog ID accepted")
	}
	cat.Assets = cat.Assets[:1]
	d.Heights[12] = 1
	d.Ponds = []contracts.TerrainPond{{ID: "pond", LevelMeters: 0.9, Cells: []int64{12}}}
	d.Bridges = []contracts.TerrainBridge{{X: 2, Z: 2, Dir: "n", Length: 1, Deck: 2}}
	s, nav := buildNavigation(t, m, d, cat, nil)
	m.Name = "different manifest"
	if _, err := NewStateWithTerrain(m, nil, nav.terrain); err == nil {
		t.Fatal("mismatched manifest accepted")
	}
	d.Heights[0] = 39
	d.Ponds[0].Cells[0] = 1
	cat.Assets[0].Footprint.Depth = 99
	if h, _ := nav.terrain.GroundHeight(0.1, 0.1); h != 1 || !nav.WithinPondRange(1.9, 2.5, "pond", 0.15) ||
		!nav.CanPlace("test.asset", grid(0, 0), 0) {
		t.Fatal("terrain retained mutable source inputs")
	}
	e := contracts.Entity{ID: "ent_test", AssetID: "test.asset", Construction: &contracts.Construction{
		Anchor: grid(2, 2), Footprint: contracts.GridFootprint{Width: 1, Depth: 1},
	}}
	if err := s.Insert(e); err == nil {
		t.Fatal("construction that truncates its catalog footprint accepted")
	}
}

func TestPlacementExcludesEveryTerrainLayer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*contracts.TerrainData)
	}{
		{"uneven", func(d *contracts.TerrainData) { d.Heights[7]++ }},
		{"submerged sea", func(d *contracts.TerrainData) { d.SeaLevelMeters = 1.25 }},
		{"path", func(d *contracts.TerrainData) { d.Surface[7] = 4 }},
		{"ramp", func(d *contracts.TerrainData) {
			d.Heights[2]++
			d.Ramps = []contracts.TerrainRamp{{X: 2, Z: 1, Dir: "n"}}
		}},
		{"pond", func(d *contracts.TerrainData) {
			for i := range d.Heights {
				d.Heights[i]++
			}
			d.Heights[6], d.Heights[7] = 2, 2
			d.Ponds = []contracts.TerrainPond{{ID: "pond", LevelMeters: 1.25, Cells: []int64{6, 7}}}
		}},
		{"deck", func(d *contracts.TerrainData) {
			d.Heights[7], d.Heights[6] = 1, 1
			d.Bridges = []contracts.TerrainBridge{{X: 2, Z: 1, Dir: "s", Length: 1, Deck: 2}}
		}},
		{"prop", func(d *contracts.TerrainData) {
			d.Props = []contracts.TerrainProp{{AssetID: "test.asset", X: 3, Z: 1.5}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, d, cat := flatInputs()
			tc.mutate(&d)
			_, nav := buildNavigation(t, m, d, cat, nil)
			if nav.CanPlace("test.asset", grid(1, 1), 0) {
				t.Fatal("obstructed placement accepted")
			}
		})
	}
}

func TestWaterAtOpenGridBoundary(t *testing.T) {
	m, d, cat := flatInputs()
	d.SeaLevelMeters = -3
	d.Heights[0] = -6
	d.Ponds = []contracts.TerrainPond{{ID: "edge", LevelMeters: 0.5, Cells: []int64{0}}}
	if _, err := NewTerrain(m, d, cat, testBundleID); err != nil {
		t.Fatalf("boundary pond with dry banks inside the grid: %v", err)
	}
}
