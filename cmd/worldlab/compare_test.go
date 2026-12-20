package main

import (
	"reflect"
	"strings"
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

func TestW7ComparePlantCondition(t *testing.T) {
	// Exercise the longest legal site, species and owner without overflowing
	// the comparison subject or collapsing distinct suffixes.
	name := strings.Repeat("a/", 40)
	species := c.Slug(strings.Repeat(strings.Repeat("s", 32)+".", 4) + strings.Repeat("s", 31))
	owner := c.PlantKey("ent_" + strings.Repeat("a", 39))
	bed := c.BlockPos{X: 3, Y: 2, Z: 1}
	sample := func(sp c.Slug, id c.PlantKey, value int64) *c.LabHistorySample {
		site := c.LabHistorySite{
			Name: name, Support: bed, Sample: &c.LabSurface{Support: bed, Material: "soil"}, UptakeMl: new(value),
			Plant: &c.LabPlant{Support: bed, Species: sp, OwnerID: id, Stage: "mature", LimitingFactor: "water", ConditionPermille: value},
		}
		if _, err := c.Encode(site); err != nil {
			t.Fatal(err)
		}
		return &c.LabHistorySample{Tick: 20, Sites: []c.LabHistorySite{site}}
	}
	a := sample(species+"x", owner+"1", 0)
	for _, tc := range []struct {
		name string
		b    *c.LabHistorySample
		same bool
	}{
		{"same plant", sample(species+"x", owner+"1", 500), true},
		{"different owner", sample(species+"x", owner+"2", 500), false},
		{"different species", sample(species+"y", owner+"1", 500), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []c.LabComparisonPoint
			for _, p := range comparisonPoints(20, a, tc.b) {
				if p.Metric == "condition" || p.Metric == "uptake" {
					if _, err := c.Encode(p); err != nil {
						t.Fatal(err)
					}
					got = append(got, p)
				}
			}
			want := []c.LabComparisonPoint{
				{Tick: 20, Subject: name, Support: &bed, Metric: "condition", Unit: "permille", Left: new(0.0)},
				{Tick: 20, Subject: name, Support: &bed, Metric: "uptake", Unit: "mL", Left: new(0.0), Right: new(500.0)},
			}
			if tc.same {
				want[0].Right = new(500.0)
			} else {
				want = append(want, c.LabComparisonPoint{Tick: 20, Subject: name, Support: &bed, Metric: "condition", Unit: "permille", Right: new(500.0)})
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}
