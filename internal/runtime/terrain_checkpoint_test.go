package runtime

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

func coldState(t *testing.T, data WorldData) *world.State {
	t.Helper()
	s, err := world.NewStateWithTerrain(data.Manifest, data.Entities, data.Terrain)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func stateHash(t *testing.T, s *world.State) string {
	t.Helper()
	h, err := s.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestIslandRoutesContinueAcrossCheckpoint(t *testing.T) {
	data, err := LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	state := coldState(t, data)
	goal := contracts.GridCoord{X: 118, Z: 135} // outside the cabin door
	route := func(s *world.State) []contracts.GridCoord {
		t.Helper()
		p := s.Entity("ent_000001").Transform.Position
		from, ok := data.Terrain.CellAt(p.X, p.Z)
		if !ok {
			t.Fatalf("creature outside terrain: %+v", p)
		}
		nav, err := s.Navigation()
		if err != nil {
			t.Fatal(err)
		}
		path := nav.Route(from, goal)
		if len(path) == 0 || path[0] != from || path[len(path)-1] != goal {
			t.Fatalf("cannot reach porch from %+v: %v", from, path)
		}
		return path
	}
	step := func(s *world.State) {
		t.Helper()
		path := route(s)
		if len(path) < 2 {
			t.Fatal("already at the porch")
		}
		cell, grid := path[1], data.Manifest.Spatial
		x := grid.Origin.X + (float64(cell.X)+0.5)*grid.CellSizeMeters
		z := grid.Origin.Z + (float64(cell.Z)+0.5)*grid.CellSizeMeters
		y, ok := data.Terrain.GroundHeight(x, z)
		if !ok {
			t.Fatal("route stepped outside the terrain")
		}
		s.Entity("ent_000001").Transform.Position = contracts.Vec3{X: x, Y: y, Z: z}
		s.Step(nil)
	}
	for range 4 {
		step(state)
	}
	cp, err := state.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := world.RestoreCheckpointWithTerrain(cp, data.Terrain)
	if err != nil {
		t.Fatal(err)
	}
	for {
		path := route(state)
		if !slices.Equal(path, route(resumed)) {
			t.Fatal("restoring mid-route changed the remaining path")
		}
		if len(path) == 1 {
			break
		}
		step(state)
		step(resumed)
	}
	if stateHash(t, state) != stateHash(t, resumed) {
		t.Fatal("route continuation changed the final state hash")
	}
}

func TestCheckpointRequiresOriginalTerrainBundle(t *testing.T) {
	worldDir, assetDir := installedIsland(t)
	data, err := LoadWorld(worldDir, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	initial := coldState(t, data)
	cp, err := initial.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := world.RestoreCheckpoint(cp); err == nil {
		t.Fatal("terrain checkpoint opened without its bundle")
	}

	// Edit an installed manifest without changing its decoded values.
	path := filepath.Join(worldDir, "manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	edited, err := LoadWorld(worldDir, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	if stateHash(t, initial) == stateHash(t, coldState(t, edited)) {
		t.Fatal("state hash ignored a changed bundle")
	}
	if _, err := world.RestoreCheckpointWithTerrain(cp, edited.Terrain); err == nil {
		t.Fatal("checkpoint opened with a different bundle")
	}
	if _, err := world.RestoreCheckpointWithTerrain(cp, nil); err == nil {
		t.Fatal("missing install silently opened a terrain checkpoint")
	}
	legacy, err := world.NewState(data.Manifest, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	v1, err := legacy.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(v1, []byte("terrainBundle")) {
		t.Fatal("legacy checkpoint unexpectedly recorded terrain")
	}
	if _, err := world.RestoreCheckpoint(v1); err != nil {
		t.Fatalf("legacy state round trip: %v", err)
	}
	if _, err := world.RestoreCheckpointWithTerrain(v1, data.Terrain); err == nil {
		t.Fatal("version 1 was assigned terrain provenance it never recorded")
	}
}
