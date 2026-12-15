package world

import (
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestSeedArrivalOrder(t *testing.T) {
	s := seedWorld(t)
	var older, arrivals []seedCohort
	for i := range int64(64) {
		pos := blockPos(4+i%8, 1, 4+i/8)
		for _, species := range []c.Slug{"a", "b"} {
			lot := seedCohort{SeedLot: c.SeedLot{Species: species, Count: 1, Support: pos}}
			arrivals = append(arrivals, lot)
			if i%3 == 0 {
				continue
			}
			for age := range int64(3) {
				lot.AgeMs = age + 1
				older = append(older, lot)
			}
		}
	}
	slices.SortFunc(older, s.compareSeeds)
	slices.Reverse(arrivals)
	for _, n := range []int{0, 1, 17, len(older)} {
		for _, m := range []int{0, 1, 7, len(arrivals)} {
			got := slices.Concat(older[:n], arrivals[:m])
			want := slices.Clone(got)
			slices.SortFunc(want, s.compareSeeds)
			s.orderArrivals(got, n)
			if !slices.Equal(got, want) {
				t.Fatalf("%d old, %d new: order differs from a full sort", n, m)
			}
		}
	}
}

func TestRootUpdateKeepsGeometry(t *testing.T) {
	s := rootWorld(t, 500, 10, rootID)
	space, mask := s.plantSpace(), s.plantMask()
	s.BlocksFingerprint()
	fork := s.Clone()
	if err := fork.allocateRoots(300000); err != nil {
		t.Fatal(err)
	}
	if fork.publicFingerprint != "" || fork.plants.space != space || fork.plants.mask != mask {
		t.Fatal("root update changed geometry or kept a stale fingerprint")
	}
	if err := fork.vegetationStep(&StepOutput{}); err != nil {
		t.Fatal(err)
	}
	if fork.plants.space != nil || fork.plants.mask != nil || s.plants.space != space || s.plants.mask != mask {
		t.Fatal("vegetation must invalidate geometry only on its own branch")
	}
}
