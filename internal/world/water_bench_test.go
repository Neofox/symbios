package world

import "testing"

// BenchmarkIslandBreachWaterStep (G6): one water step of the lake breach at
// its first drain step, the spill pass plus 256 drain writes, from a clone
// of the state one tick before it. Timings are measured on the M1 Max and
// not established on the M2.
func BenchmarkIslandBreachWaterStep(b *testing.B) {
	s := islandState(b)
	breach(b, s, LiquidSystem{})
	start := mustSlot(b, s, "wb_lake")
	k := bindTestKernel(b, s, LiquidSystem{}, ActionSystem{})
	var before *State
	for s.liquids.index.layers(start)[27] == 3332 {
		if s.Tick > 2000 {
			b.Fatal("the lake never drained")
		}
		if (s.Tick+1)%5 == 0 {
			before = s.Clone()
		}
		if _, err := k.Step(s); err != nil {
			b.Fatal(err)
		}
	}
	if n := s.liquids.index.layers(start)[27]; n != 3332-256 {
		b.Fatalf("the first drain step left %d y27 cells", n)
	}
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		c := before.Clone()
		b.StartTimer()
		if _, err := k.Step(c); err != nil {
			b.Fatal(err)
		}
	}
}
