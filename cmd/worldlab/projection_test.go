package main

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestW3FieldSocketDefaultSupport(t *testing.T) {
	l, err := newTerrain("sparse", 32, 16, contracts.Vec3{})
	if err != nil {
		t.Fatal(err)
	}
	for z := range 16 {
		for x := range 32 {
			l.set(x, 0, z, "air")
		}
	}
	one := contracts.BlockPos{X: 2, Y: 6, Z: 3}
	l.set(2, 6, 3, "stone")
	check := func(present bool) {
		t.Helper()
		data, err := l.build()
		if err != nil {
			t.Fatal(err)
		}
		start, err := runtime.LoadLabStart(data, labPath(layoutAssets))
		if err != nil {
			t.Fatal(err)
		}
		s, err := world.NewState(data.Bundle, data.Entities)
		if err != nil {
			t.Fatal(err)
		}
		g := s.LabGroundAt(cellAt(start.DefaultSupport))
		if present && (start.DefaultSupport != one || g.Status != "ok") || !present && g.Status != "unknown" {
			t.Fatalf("default %v, status %s, only support present = %v", start.DefaultSupport, g.Status, present)
		}
	}
	check(true)
	l.set(2, 6, 3, "air")
	check(false)
}

func TestW3FieldSocketProjectionIsReadOnly(t *testing.T) {
	data, inputs, err := experimentFor("cover", "treatment")
	if err != nil {
		t.Fatal(err)
	}
	start, err := runtime.LoadLabStart(data, labPath(layoutAssets))
	if err != nil {
		t.Fatal(err)
	}
	v := newFieldView(start, inputs)
	_, err = runtime.RunLabWithInputs(data, 18000, func() time.Time { return time.Unix(1800000000, 0) }, inputs, func(s *world.State, _ []contracts.WorldEvent) error {
		if s.Tick != 18000 {
			return nil
		}
		before, err := s.MarshalCheckpoint()
		if err != nil {
			return err
		}
		epoch := contracts.Epoch("ep_00000000000000000001")
		floor := world.Cell{X: 16, Y: 3, Z: 7}
		deck := world.Cell{X: 16, Y: 6, Z: 7}
		for _, bed := range []world.Cell{floor, deck} {
			f := v.sampleFrame(s, epoch, bed)
			r := f.Probe.LabProbeReading
			if r == nil || r.Sample.Support != blockPos(bed) || r.Sample.DepthMm != map[world.Cell]int64{floor: 134, deck: 0}[bed] {
				t.Fatalf("cover at %+v: %+v", bed, r)
			}
			if !slices.ContainsFunc(f.Tiles, func(tile contracts.LabSurface) bool {
				return tile.Support == blockPos(bed) && tile.DepthMm == r.Sample.DepthMm
			}) {
				t.Fatalf("selected surface missing from %d tiles", len(f.Tiles))
			}
			if _, err := contracts.Encode(f); err != nil {
				return err
			}
		}
		after, err := s.MarshalCheckpoint()
		if err != nil {
			return err
		}
		if !bytes.Equal(before, after) {
			t.Fatal("sampling changed checkpoint, cursors or random generator state")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestW3FieldSocketSelectedPlantBeyondCap(t *testing.T) {
	l, err := newTerrain("orchard", 96, 48, contracts.Vec3{X: -12, Y: -2, Z: 7})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 80 {
		x, z := 2+i%16*2, 2+i/16*2
		l.column(x, 2, z, "loam")
		l.plant(contracts.EntityID(fmt.Sprintf("ent_crop%03d", i)), x, 2, z)
	}
	for i, x := range []int{77, 79} {
		l.column(x, 3, 31, "loam")
		l.plant(contracts.EntityID(fmt.Sprintf("ent_remote%d", i)), x, 3, 31)
	}
	data, err := l.build()
	if err != nil {
		t.Fatal(err)
	}
	start, err := runtime.LoadLabStart(data, labPath(layoutAssets))
	if err != nil {
		t.Fatal(err)
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	v := newFieldView(start, runtime.LabInputs{})
	bed := world.Cell{X: 79, Y: 3, Z: 31}
	const epoch = "ep_00000000000000000001"
	f := v.sampleFrame(s, epoch, bed)
	if len(f.Plants) != 64 {
		t.Fatalf("projected %d plants", len(f.Plants))
	}
	for _, id := range []contracts.EntityID{"ent_remote0", "ent_remote1"} {
		root, ok := s.RootAt(id)
		if !ok {
			t.Fatalf("unrooted fixture %s", id)
		}
		if !slices.ContainsFunc(f.Plants, func(p contracts.LabPlant) bool {
			return p.OwnerID == contracts.PlantKey(id) && p.Support == blockPos(root.Support) && p.ConditionPermille == root.ConditionPermille
		}) {
			t.Errorf("missing selected or nearby plant %s", id)
		}
	}
	if f.Plants[0].OwnerID != "ent_remote1" {
		t.Fatal("selected owner is not first")
	}
	seen := map[contracts.PlantKey]bool{}
	for _, p := range f.Plants {
		if seen[p.OwnerID] {
			t.Fatal("duplicate plant")
		}
		seen[p.OwnerID] = true
	}
	f2 := v.sampleFrame(s, epoch, bed)
	if !slices.Equal(f.Plants, f2.Plants) {
		t.Fatal("paused projection changed")
	}
	if _, err := contracts.Encode(f); err != nil {
		t.Fatal(err)
	}
}

// The probe's soil carries the supporting bed's snowpack and the zone's frost.
func TestSurfaceAtSnowAndFrost(t *testing.T) {
	bed := world.Cell{X: 2, Y: 2, Z: 2}
	soil := world.FieldSample{HasSoil: true, WaterML: 10, CapacityML: 20}
	if s := surfaceAt(bed, world.LabGround{FieldSample: soil}).Soil; s == nil || s.SnowMm != 0 || s.Frozen {
		t.Fatalf("bare ground: %+v", s)
	}
	soil.SnowMM, soil.Frozen = 101, true
	if s := surfaceAt(bed, world.LabGround{FieldSample: soil}).Soil; s == nil || s.SnowMm != 101 || !s.Frozen {
		t.Fatalf("snowy frozen ground: %+v", s)
	}
	if s := surfaceAt(bed, world.LabGround{FieldSample: world.FieldSample{SnowMM: 5, Frozen: true}}).Soil; s != nil {
		t.Fatalf("a bed with no soil reported %+v", s)
	}
}
