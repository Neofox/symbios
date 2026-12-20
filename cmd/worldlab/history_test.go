package main

import (
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestW7History(t *testing.T) {
	p := w7Plan(t, c.LabRunKey{Family: "hydrology", CaseID: "irrigation", Arm: "treatment"})
	var ticks []c.Tick
	_, err := runtime.RunLabWithInputs(p.data, p.end, p.now, p.in, func(s *world.State, events []c.WorldEvent) error {
		if err := p.observeHistory(s, events); err != nil {
			return err
		}
		if s.Tick%p.period != 0 && !slices.Contains(p.samples, s.Tick) && s.Tick != p.end {
			return nil
		}
		ticks = append(ticks, s.Tick)
		row, err := sampleHistory(s, &p)
		if err != nil {
			return err
		}
		if _, err = c.Encode(row); err != nil {
			return err
		}
		if len(row.Environments) != 4 || len(row.Sites) != 3 || row.Tick != s.Tick || row.EventCursor != s.DurableCursor() {
			t.Fatalf("incomplete sample at %d", s.Tick)
		}
		plant := row.Sites[1]
		if s.Tick == 0 && (plant.Sample == nil || plant.Sample.Soil == nil || plant.Sample.Soil.WaterMl != 0 || plant.UptakeMl == nil || *plant.UptakeMl != 0) {
			t.Fatal("lost real zero")
		}
		if s.Tick == 21 && row.Sites[2].Sample != nil {
			t.Fatal("dug bank reported as present")
		}
		if s.Tick == 72000 && (plant.Plant == nil || plant.Plant.ConditionPermille != 687 || plant.Sample.Soil.WaterMl != 47608 || *plant.UptakeMl != 384) {
			t.Fatalf("downstream readings %v", plant)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ticks) != 30 || !slices.Equal(ticks[:7], []c.Tick{0, 1, 20, 21, 25, 100, 3000}) {
		t.Fatal(ticks)
	}
}

func TestW7HistorySampling(t *testing.T) {
	for _, key := range []c.LabRunKey{{Family: "hydrology", CaseID: "irrigation", Arm: "treatment"}, {Family: "vegetation", CaseID: "lineage", Arm: "seeded", Seed: 20261208}} {
		t.Run(key.CaseID, func(t *testing.T) {
			p := w7Plan(t, key)
			until := min(p.end, 6*gardenDay)
			sample := func(period c.Tick) (c.LabHistorySample, string) {
				var last c.LabHistorySample
				var hash string
				_, err := runtime.RunLabWithInputs(p.data, until, p.now, p.in, func(s *world.State, events []c.WorldEvent) error {
					if err := p.observeHistory(s, events); err != nil {
						return err
					}
					if s.Tick%period != 0 && s.Tick != until {
						return nil
					}
					v, err := sampleHistory(s, &p)
					if err != nil {
						return err
					}
					if v.Births < last.Births || v.Deaths < last.Deaths || v.Biomass != v.Budget.LiveMass {
						t.Fatalf("inconsistent population at %d", s.Tick)
					}
					last = v
					if s.Tick == until {
						h, err := s.Hash()
						hash = string(h)
						return err
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				return last, hash
			}
			a, ha := sample(3000)
			b, hb := sample(7001)
			if !reflect.DeepEqual(a, b) || ha != hb {
				t.Fatal("sampling changed trajectory or cumulative reading")
			}
			if key.CaseID == "lineage" && a.Births == 0 {
				t.Fatal("missing germination")
			}
		})
	}
}
