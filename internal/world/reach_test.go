package world

import (
	"math"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestReachRoundsEachSquare(t *testing.T) {
	t.Run("nearest corner", func(t *testing.T) {
		spec := c.BlockVolumeSpec{BlockMeters: 0.5}
		// Feet are below the low corner on every axis. Use explicit FMA
		// to find boundary cases even on machines that don't fuse by default.
		witnesses := 0
		for i := 2; i <= 5; i++ {
			corner := Cell{i, 2, i}
			box := blockBox{min: corner, max: corner}
			for x := 1; x < 10; x++ {
				for z := 1; z < 10; z++ {
					feet := c.Vec3{X: float64(x) / 10, Y: 0.5, Z: float64(z) / 10}
					dx, dy, dz := float64(i)/2-feet.X, 1-feet.Y, float64(i)/2-feet.Z
					separate := float64(dx*dx) + float64(dy*dy) + float64(dz*dz)
					fused := math.FMA(dx, dx, math.FMA(dy, dy, float64(dz*dz)))
					r := math.Sqrt(separate)
					want := separate <= float64(r*r)
					if (fused <= float64(r*r)) != want {
						witnesses++
						if got := boxInReach(feet, spec, box, r); got != want {
							t.Fatalf("feet %v, box %v, r %g: got %t, want %t (separate %g, fused %g)", feet, box, r, got, want, separate, fused)
						}
					}
				}
			}
		}
		if witnesses == 0 {
			t.Fatal("no rounding boundary in search grid")
		}
	})

	// On a decimal grid, fusing the offset into the origin changes the
	// centre and puts a point on the exact edge outside the box.
	spec := c.BlockVolumeSpec{Origin: c.Vec3{X: -1}, BlockMeters: 0.1}
	t.Run("centre", func(t *testing.T) {
		want := spec.Origin.X + float64(10.5*spec.BlockMeters)
		if got := blockCentreOf(spec, c.BlockPos{X: 10}).X; got != want {
			t.Fatalf("centre %g, want %g", got, want)
		}
	})
	t.Run("both box edges", func(t *testing.T) {
		box := blockBox{min: Cell{X: 10}, max: Cell{X: 10}}
		for _, i := range []float64{10, 11} {
			x := spec.Origin.X + float64(i*spec.BlockMeters)
			if !boxInReach(c.Vec3{X: x}, spec, box, 0) {
				t.Errorf("point on edge %g is outside the box", x)
			}
		}
	})
	t.Run("eye", func(t *testing.T) {
		feet := c.Vec3{Y: -0.25}
		want := feet.Y + float64(2.75*spec.BlockMeters)
		if got := eyePositionAt(spec, feet).Y; got != want {
			t.Fatalf("eye height %g, want %g", got, want)
		}
	})
	t.Run("walking position", func(t *testing.T) {
		a, b := -0.25, 0.15
		for i := 1; i < 10; i++ {
			f := float64(i) / 10
			if got, want := walkLerp(a, b, f), a+float64(f*(b-a)); got != want {
				t.Fatalf("walk at fraction %g: position %g, want %g", f, got, want)
			}
		}
	})
}
