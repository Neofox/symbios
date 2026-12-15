package main

import (
	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
	"testing"
)

func TestForestResume(t *testing.T) {
	arm, err := prepareVegetation("forest-island", "single", 20261207, 180*gardenDay, 3000)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("format=%d inputs=%s", world.CheckpointVersion, arm.report.Vegetation.InputDigest)
	in := arm.in
	var last string
	for d := c.Tick(0); d < 180; d++ {
		end := (d + 1) * gardenDay
		cp := new(runtime.LabCheckpoint)
		in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{end: cp}
		_, err = runtime.RunLabWithInputs(arm.data, end, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
			switch s.Tick {
			case d * gardenDay, end:
				h, e := s.Hash()
				if e != nil {
					return e
				}
				if s.Tick == d*gardenDay && s.Tick != 0 {
					if h != last {
						t.Fatalf("day %d after restart got %s instead of %s", d, h, last)
					}
				} else {
					t.Logf("dawn,%d,%s,%d", s.Tick, h, s.DurableCursor())
				}
				last = h
			case d*gardenDay + 108000:
				if s.TimeOfDay() != 0.5 {
					t.Fatal("noon moved")
				}
				for _, b := range []world.Cell{{X: 249, Y: 19, Z: 315}, {X: 249, Y: 19, Z: 317}, {X: 255, Y: 19, Z: 315}, {X: 255, Y: 19, Z: 317}} {
					open, actual := s.TrialLightAt(b)
					if open < 0 || actual < 0 {
						t.Fatal("missing field")
					}
					t.Logf("noon,%d,%d,%d,%d,%d,%d", d, s.Tick, b.X, b.Z, open, actual)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("bytes,%d,%d", end, len(cp.State))
		in.Resume = cp
	}
	in.Checkpoints = nil
	_, err = runtime.RunLabWithInputs(arm.data, 180*gardenDay, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		h, e := s.Hash()
		if e != nil {
			return e
		}
		if h != last || s.Tick != 180*gardenDay {
			t.Fatalf("day 180 hash %s at %d", h, s.Tick)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
