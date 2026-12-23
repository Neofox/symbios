package db_test

import (
	"errors"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/mind/budget"
	"symbios/internal/mind/budget/budgettest"
	"symbios/internal/mind/db"
	"symbios/internal/store"
	"symbios/internal/store/storetest"
)

func open(t *testing.T, url string) *db.DB {
	t.Helper()
	d, err := db.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func TestSpendingConformance(t *testing.T) {
	budgettest.Run(t, func(t *testing.T) budget.Store { return open(t, storetest.URL(t)).Spending() })
}

// The mind refuses the world's own database, which would show it the island.
func TestItRefusesTheWorldsDatabase(t *testing.T) {
	url := storetest.URL(t)
	pool, err := store.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := store.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Open(t.Context(), url); !errors.Is(err, db.ErrWorld) {
		t.Fatalf("opened the world's database: %v", err)
	}
}

func birth(seed uint64) mind.Input {
	return mind.Input{Birth: &mind.Birth{WorldID: "wld_island", CreatureID: "ent_000001", Seed: seed}}
}

func tick(n int) mind.Input {
	return mind.Input{Reply: &contracts.MindReply{MindHeard: &contracts.MindHeard{Events: []contracts.WorldEvent{}, Cursor: 1, Tick: contracts.Tick(n), SavedTick: contracts.Tick(n)}}}
}

// A life goes on where it was, whenever its program died: after an input was
// stored, or after a save. Nobody else can live it meanwhile.
func TestALifeGoesOnFromTheDatabase(t *testing.T) {
	d := open(t, storetest.URL(t))
	l, m, err := d.OpenLife(t.Context(), "first")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.OpenLife(t.Context(), "first"); !errors.Is(err, db.ErrLocked) {
		t.Fatalf("two minds in one life: %v", err)
	}
	other, _, err := d.OpenLife(t.Context(), "second")
	if err != nil {
		t.Fatalf("another life is another's: %v", err)
	}
	defer other.Close()
	take := func(in mind.Input) {
		t.Helper()
		if err := l.Append(in); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Take(in); err != nil {
			t.Fatal(err)
		}
	}
	state := func(m *mind.Mind) string {
		t.Helper()
		raw, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	take(birth(7))
	n := 0
	for round := range 4 {
		for range 5 {
			n++
			take(tick(n))
		}
		if round%2 == 1 { // die right after a save, or with inputs since
			if err := l.Save(m); err != nil {
				t.Fatal(err)
			}
		}
		if err := l.Save(&mind.Mind{}); err == nil {
			t.Fatal("saved a mind of another life")
		}
		want := state(m)
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		if err := l.Append(tick(n)); err == nil {
			t.Fatal("wrote after its lock was gone")
		}
		if l, m, err = d.OpenLife(t.Context(), "first"); err != nil {
			t.Fatal(err)
		}
		if got := state(m); got != want {
			t.Fatalf("round %d: another mind came back", round)
		}
	}
	again := mind.New()
	if err := d.Relive(t.Context(), "first", func(in mind.Input) error { _, err := again.Take(in); return err }); err != nil {
		t.Fatal(err)
	}
	if state(again) != state(m) || again.Inputs != int64(n+1) {
		t.Fatalf("lived again, it was another life of %d inputs", again.Inputs)
	}
	_ = l.Close()
}
