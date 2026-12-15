package world

import (
	"slices"
	c "symbios/generated/go/contracts"
	"testing"
	"time"
)

func TestCandidateCheckpoints(t *testing.T) {
	s := islandState(t)
	k, err := NewKernel(s, []System{WeatherSystem{}, RainSystem{}, SoilSystem{}, LiquidSystem{}, VegetationSystem{}, ResourceSystem{}, ActionSystem{}})
	if err != nil {
		t.Fatal(err)
	}
	var q testSeq
	for _, tick := range []c.Tick{0, 3001, 12000} {
		for s.Tick < tick {
			out, err := k.Step(s)
			if err != nil {
				t.Fatal(err)
			}
			q.commit(t, s, out)
			s.SetDurableCursor(c.EventCursor(q.last))
		}
		before, err := s.Hash()
		if err != nil {
			t.Fatal(err)
		}
		cp, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		var times []time.Duration
		for range 5 {
			start := time.Now()
			b, err := s.MarshalCheckpoint()
			times = append(times, time.Since(start))
			if err != nil || len(b) != len(cp) {
				t.Fatalf("size=%d %v", len(b), err)
			}
		}
		slices.Sort(times)
		t.Logf("format=%d tick=%d state=%s bytes=%d median=%s", CheckpointVersion, tick, before, len(cp), times[2])
		other, err := RestoreCheckpoint(cp, s.bundle)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := other.Hash(); err != nil || got != before {
			t.Fatalf("restored=%s err=%v", got, err)
		}
	}
}
