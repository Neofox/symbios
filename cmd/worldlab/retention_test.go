package main

import (
	"reflect"
	"slices"
	"testing"
)

func TestW7Retention(t *testing.T) {
	for _, rate := range []int64{20, 40} {
		control, e := retentionPlan(rate, 8)
		if e != nil {
			t.Fatal(e)
		}
		slow, e := retentionPlan(rate, 2)
		if e != nil {
			t.Fatal(e)
		}
		if control.data.Bundle.ID() == slow.data.Bundle.ID() || control.data.Manifest.Seed != slow.data.Manifest.Seed || !slices.Equal(control.in.Rain, slow.in.Rain) || len(control.in.Rain) != 8 || control.in.Rain[0].MmPerHour != rate || control.in.Rain[4].StartTick != 72000 || control.in.Rain[4].MmPerHour != 0 {
			t.Fatalf("invalid trial %v", rate)
		}
		a, b := control.data.Manifest.Soil.Profiles, slow.data.Manifest.Soil.Profiles
		for i, p := range a {
			if p.Material == "loam" {
				if p.DrainageMmPerHour != 8 {
					t.Fatal(p)
				}
				p.DrainageMmPerHour = 2
			}
			if !reflect.DeepEqual(p, b[i]) {
				t.Fatal(p, b[i])
			}
		}
	}
	if _, err := retentionPlan(30, 8); err == nil {
		t.Fatal("unexpected rate")
	}
}
