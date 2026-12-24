package mind

import (
	"testing"

	"symbios/generated/go/contracts"
)

func TestZZBarkOfADogWithAnAccent(t *testing.T) {
	m := New()
	if _, err := m.Take(Input{Birth: &Birth{Seed: 3, WorldID: "wld_island", CreatureID: "ent_000001"}}); err != nil {
		t.Fatal(err)
	}
	m.Tick = 100_000
	t.Logf("named accepts %q", named("Élan"))
	m.Known.Places["ent_find000001"] = &Place{Kind: "dog", Moves: true, Named: "Élan", Seen: 1000}
	if _, err := m.Save(); err != nil {
		t.Fatal("before", err)
	}
	m.sensed(contracts.AnimalDeedEvent{AnimalID: "ent_find000001", Deed: contracts.AnimalDeedBarked})
	t.Logf("%q", m.Inner.News)
	if _, err := m.Save(); err != nil {
		t.Errorf("a save after the bark: %v", err)
	}
}
