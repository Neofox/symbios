package journal

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

func birth() mind.Input {
	return mind.Input{Birth: &mind.Birth{WorldID: "wld_island", CreatureID: "ent_000001", Seed: 4}}
}

func heard(tick contracts.Tick) mind.Input {
	return mind.Input{Reply: &contracts.MindReply{MindHeard: &contracts.MindHeard{Events: []contracts.WorldEvent{}, Cursor: contracts.EventCursor(tick), Tick: tick, SavedTick: tick}}}
}

// liveOn writes and takes inputs from tick from up to tick to.
func liveOn(t *testing.T, j *Journal, m *mind.Mind, from, to contracts.Tick) {
	t.Helper()
	for tick := from; tick <= to; tick++ {
		in := heard(tick)
		if tick == 0 {
			in = birth()
		}
		if err := j.Append(in); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Take(in); err != nil {
			t.Fatal(err)
		}
	}
}

func open(t *testing.T, dir string) (*Journal, *mind.Mind) {
	t.Helper()
	j, m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	return j, m
}

func bytesOf(t *testing.T, m *mind.Mind) string {
	t.Helper()
	raw, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestALifeComesBack(t *testing.T) {
	dir := t.TempDir()
	j, m := open(t, dir)
	liveOn(t, j, m, 0, 30)
	if err := j.Save(m); err != nil {
		t.Fatal(err)
	}
	liveOn(t, j, m, 31, 60)
	if err := j.Save(m); err != nil {
		t.Fatal(err)
	}
	if err := j.Save(m); err != nil { // nothing new: nothing to do
		t.Fatal(err)
	}
	liveOn(t, j, m, 61, 70)
	if err := j.Save(m); err != nil {
		t.Fatal(err)
	}
	liveOn(t, j, m, 71, 75)
	want := bytesOf(t, m)
	_ = j.Close()
	j, again := open(t, dir)
	if bytesOf(t, again) != want || again.Tick != 75 {
		t.Fatal("another mind came back")
	}
	if saves, _ := numbered(dir, "mind-", ".json"); len(saves) != 2 || saves[1] != 71 {
		t.Fatalf("saves %v", saves)
	}
	// The whole life can be lived again from birth.
	relived := mind.New()
	if err := Relive(dir, func(in mind.Input) error { _, err := relived.Take(in); return err }); err != nil {
		t.Fatal(err)
	}
	if bytesOf(t, relived) != want {
		t.Fatal("relived, it was another life")
	}
	liveOn(t, j, again, 76, 77)
}

// A crash can cut the last line short, or stop Save between any two files.
func TestACrashLeavesAWholeLife(t *testing.T) {
	dir := t.TempDir()
	j, m := open(t, dir)
	liveOn(t, j, m, 0, 20)
	want := bytesOf(t, m)
	_ = j.Close()
	name := filepath.Join(dir, "life-0.jsonl")
	f, err := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"n":22,"in":{"los`); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	j, again := open(t, dir)
	if bytesOf(t, again) != want {
		t.Fatal("a cut line changed the mind")
	}
	liveOn(t, j, again, 21, 21)
	before, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Save(again); err != nil {
		t.Fatal(err)
	}
	want = bytesOf(t, again)
	_ = j.Close()
	// Stopped after packing, before the original was removed.
	if err := os.WriteFile(name, before, 0o600); err != nil {
		t.Fatal(err)
	}
	j, again = open(t, dir)
	if bytesOf(t, again) != want {
		t.Fatal("a file kept twice changed the mind")
	}
	n := 0
	if err := Relive(dir, func(mind.Input) error { n++; return nil }); err != nil || n != 22 {
		t.Fatalf("relived %d inputs of 22: %v", n, err)
	}
	// Stopped after the mind was saved, before the new file: Open makes it.
	_ = j.Close()
	if err := os.Remove(filepath.Join(dir, "life-22.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, again = open(t, dir); bytesOf(t, again) != want {
		t.Fatal("a missing new file changed the mind")
	}
}

func TestDamageIsRefused(t *testing.T) {
	for name, damage := range map[string]func(dir string) error{
		"a line changed": func(dir string) error {
			name := filepath.Join(dir, "life-0.jsonl")
			raw, err := os.ReadFile(name)
			if err != nil {
				return err
			}
			return os.WriteFile(name, []byte(strings.Replace(string(raw), `"n":5`, `"n":6`, 1)), 0o600)
		},
		"a line that is no input": func(dir string) error {
			f, err := os.OpenFile(filepath.Join(dir, "life-0.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			_, err = f.WriteString("{}\n")
			return errors.Join(err, f.Close())
		},
		"another version": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "mind-11.json"), []byte(`{"version":99}`), 0o600)
		},
	} {
		dir := t.TempDir()
		j, m := open(t, dir)
		liveOn(t, j, m, 0, 10)
		_ = j.Close()
		if err := damage(dir); err != nil {
			t.Fatal(err)
		}
		if j, _, err := Open(dir); err == nil {
			_ = j.Close()
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestOneMindLivesALife(t *testing.T) {
	dir := t.TempDir()
	open(t, dir)
	if _, _, err := Open(dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("two programs in one life: %v", err)
	}
}
