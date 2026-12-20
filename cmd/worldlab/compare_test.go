package main

import (
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7CompareCursorAndInputs(t *testing.T) {
	r := c.LabRun{Checkpoints: []c.LabVegetationCheckpointRef{{Tick: 0}, {Tick: 25, EventCursor: 4}}, CumulativeEventDigests: []c.LabDigest{"a", "b"}}
	other := r
	other.Checkpoints = []c.LabVegetationCheckpointRef{{Tick: 0}, {Tick: 25, EventCursor: 3}}
	d := compareEvidence(r, other, true)
	if d.Equal || d.FirstDifference == nil || d.FirstDifference.Component != "cursor" || d.FirstDifference.EndTick != 25 {
		t.Fatal(d)
	}
	other = r
	other.Metrics.ElapsedMillis = 130
	if !compareEvidence(r, other, true).Equal {
		t.Fatal("machine speed changed verdict")
	}
	other.EntitiesDigest = "changed"
	if compareEvidence(r, other, true).Equal {
		t.Fatal("opening entities changed")
	}
}
func TestW7CompareGaps(t *testing.T) {
	a := c.LabHistorySample{Tick: 20, Sites: []c.LabHistorySite{{Name: "bed", Sample: &c.LabSurface{Soil: &c.LabSoil{}}}}}
	b := a
	b.Sites = []c.LabHistorySite{{Name: "bed", Support: c.BlockPos{Y: 1}, Sample: &c.LabSurface{Soil: &c.LabSoil{WaterMl: 23}}}}
	points := comparisonPoints(20, &a, &b)
	matched := 0
	for _, p := range points {
		if p.Metric == "water" && p.Subject == "bed" {
			matched++
			if p.Support == nil || (p.Left == nil) == (p.Right == nil) || p.Left != nil && *p.Left != 0 || p.Right != nil && *p.Right != 23 {
				t.Fatal(p)
			}
		}
	}
	if matched != 2 {
		t.Fatalf("expected disjoint samples on two storeys, got %d", matched)
	}
}
