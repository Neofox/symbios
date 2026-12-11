package main

import (
	"bytes"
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
	v := fieldView{start: start, inputs: inputs}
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
			if r == nil || r.Sample.Support != blockPos(bed) || r.Sample.DepthMm != map[world.Cell]int64{floor: 143, deck: 0}[bed] {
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
