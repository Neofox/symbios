package world

import (
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

// A water marker must name a body the starting export has: a drink at a
// marker that names none is rejected unknown_target.
func TestNewStateRefusesWaterMarkerNamingMissingBody(t *testing.T) {
	b := islandBundle(t)
	_, entities := loadIsland(t)
	bodies := b.start.Water()
	if len(bodies) == 0 {
		t.Fatal("the starting export has no water bodies")
	}
	var marker *c.Entity
	for i := range entities {
		if entities[i].WaterBodyID != nil {
			marker = &entities[i]
			break
		}
	}
	if marker == nil {
		t.Fatal("the island has no water marker")
	}
	with := func(id c.WaterBodyID) []c.Entity {
		out := make([]c.Entity, 0, len(entities))
		for _, e := range entities {
			if e.ID == marker.ID {
				id := id
				e.WaterBodyID = &id
			}
			out = append(out, e)
		}
		return out
	}
	if _, err := NewState(b, with(bodies[0].ID)); err != nil {
		t.Fatalf("a marker naming %s, which the export has, was refused: %v", bodies[0].ID, err)
	}
	_, err := NewState(b, with("wb_nowhere"))
	if err == nil {
		t.Fatal("a water marker naming a missing body loaded")
	}
	want := "world: water marker " + string(marker.ID) + " names body wb_nowhere, which the export lacks"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not contain %q", err, want)
	}
}
