package world

import (
	"bytes"
	"slices"
	"testing"
)

func TestWithdrawalQueueReuse(t *testing.T) {
	s := damWorld(t, "pool")
	left, right := Cell{1, 4, 1}, Cell{2, 4, 1}
	queue := func(s *State, a, b Cell) {
		t.Helper()
		pass := s.beginSoilPass()
		pass.reserve(a, nil, 300)
		pass.reserve(b, nil, 600)
		pass.reserve(a, nil, 100)
		want := []fieldWithdrawal{{Source: a, EvaporateML: 400}, {Source: b, EvaporateML: 600}}
		if !slices.Equal(s.fields.Withdrawals, want) {
			t.Fatalf("withdrawals %+v, want %+v", s.fields.Withdrawals, want)
		}
	}
	queue(s, left, right)
	pending := s.Clone()
	fieldWaterStep(t, s, LiquidSystem{})
	if len(s.fields.Withdrawals) != 0 || cap(s.fields.Withdrawals) < 2 {
		t.Fatal("settlement did not retain the empty queue")
	}
	restored := requireRestores(t, s, "settled withdrawals")
	warm, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	cold, err := restored.MarshalCheckpoint()
	if err != nil || !bytes.Equal(warm, cold) {
		t.Fatalf("empty queue changed checkpoint bytes: %v", err)
	}
	queue(s, right, left)
	if pending.fields.Withdrawals[0].Source != left {
		t.Fatal("reused a clone's pending queue")
	}
	queue(restored, right, left)
	if hash(t, s) != hash(t, restored) {
		t.Fatal("empty queue capacity changed reservation order")
	}
	fieldWaterStep(t, s, LiquidSystem{})
	fieldWaterStep(t, restored, LiquidSystem{})
	if hash(t, s) != hash(t, restored) || s.WaterBudget().OpenEvaporationML != 2000 {
		t.Fatal("settlements diverged")
	}
	fork := s.Clone()
	fork.fields.detach()
	if cap(fork.fields.Withdrawals) != 0 {
		t.Fatal("clone kept the empty queue's backing storage")
	}
}

// Reserve and settle 1 mL per surface cell in the west basin. Use a
// whole-litre total so no fractional change accumulates between passes.
func BenchmarkSoilWithdrawals(b *testing.B) {
	s := damWorld(b, "pool")
	tick := s.newLiquidTick(liquidLimits{})
	run := s.runOf(s.bundle.fields.water)
	tick.load()
	b.ReportAllocs()
	for b.Loop() {
		pass := s.beginSoilPass()
		for z := 1; z <= 50; z++ {
			for x := 1; x <= 20; x++ {
				pass.reserve(Cell{x, 4, z}, nil, 1)
			}
		}
		if len(s.fields.Withdrawals) != 1000 {
			b.Fatal("missing withdrawals")
		}
		tick.settleBodies(run)
		tick.load()
	}
}
