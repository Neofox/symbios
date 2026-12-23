package live

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/mind/journal"
	"symbios/internal/mind/link"
	"symbios/internal/runtime"
)

// spends lives in the place until its world has come to a tick.
func (p *place) spends(m *mind.Mind, j Journal, move bool, until contracts.Tick) error {
	p.t.Helper()
	ctx, stop := context.WithTimeout(p.t.Context(), 40*time.Second)
	defer stop()
	go func() {
		for ctx.Err() == nil {
			if now, _ := p.rt.Progress(); now.Tick >= until {
				stop()
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
	l := Life{Mind: m, Journal: j, URL: "http://" + p.addr, Key: key, Log: slog.New(slog.DiscardHandler), Move: move, pause: time.Millisecond}
	return l.Run(ctx)
}

// Proof 13: when the world starts over, it stays away until somebody moves it.
// Then it is the same creature with the same memories. It is not sure of what it
// knew of places and rules, does not count on what stayed behind, and hears the
// new world from its first event on.
func TestItMovesWithoutLosingItself(t *testing.T) {
	p, dir := newPlace(t), t.TempDir()
	p.crash() // and again, slowly
	p.step, p.log = 3*time.Millisecond, runtime.NewMemoryEventLog()
	p.start()
	m, j, err := Begin(dir, mind.Birth{WorldID: "wld_island", CreatureID: "ent_000001", Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.spends(m, j, false, 3000); err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(m, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	var was mind.Mind
	if err := json.Unmarshal(before, &was); err != nil {
		t.Fatal(err)
	}
	if len(was.Known.Kinds) < 5 || len(was.Known.Places) < 5 || len(was.Known.Moments) < 5 {
		ended, _ := p.verdicts()
		t.Fatalf("it has lived too little: %d kinds, %d places, %d moments; it did %+v, and the world says %v at tick %d", len(was.Known.Kinds), len(was.Known.Places), len(was.Known.Moments), m.Lately, ended, m.Tick)
	}

	// Another world runs in its place.
	p.crash()
	old := p.rt.Beginning()
	p.log = runtime.NewMemoryEventLog()
	p.start()
	if err := p.spends(m, j, false, 100); !errors.Is(err, link.ErrRefused) || !errors.Is(err, link.ErrOtherWorld) {
		t.Fatalf("it was let into the other world: %v", err)
	}
	if after, _ := json.Marshal(m, json.Deterministic(true)); m.Beginning == nil || *m.Beginning != old || string(after) != string(before) {
		t.Error("being refused changed it")
	}

	if err := p.spends(m, j, true, 2500); err != nil {
		t.Fatal(err)
	}
	if m.Beginning == nil || *m.Beginning != p.rt.Beginning() || m.Moving || m.Cursor == 0 {
		t.Fatalf("it did not arrive: %+v, cursor %d", m.Beginning, m.Cursor)
	}
	if m.Character != was.Character || m.Birth.Seed != was.Birth.Seed || m.Inner.Name != was.Inner.Name {
		t.Error("it is somebody else")
	}
	for name, kind := range was.Known.Kinds {
		if now := m.Known.Kinds[name]; now == nil || now.First != kind.First || now.Met < kind.Met {
			t.Errorf("it knew %s, and knows it no more", name)
		}
	}
	if missing := slices.DeleteFunc(slices.Collect(maps.Keys(was.Known.Skills)), func(id string) bool { return m.Known.Skills[id] != nil }); len(missing) > 0 {
		t.Errorf("it has unlearned %v", missing)
	}
	i := slices.IndexFunc(m.Known.Moments, func(e mind.Moment) bool { return e.Verb == "moved" })
	if i < 0 || !reflect.DeepEqual(m.Known.Moments[:i], was.Known.Moments) || i == len(m.Known.Moments)-1 {
		t.Errorf("of %d moments it kept %d, and it lived %d since", len(was.Known.Moments), i, len(m.Known.Moments)-1-i)
	}
	// Its own time goes on, and the time of day is that of the world.
	day := contracts.Tick(43_200_000 / m.StepMS)
	if m.Ahead%day != 0 || m.Ahead <= was.Tick || m.Ahead > was.Tick+day || m.Tick < m.Ahead+1500 {
		t.Errorf("its clock went from %d to %d, %d ahead of the world", was.Tick, m.Tick, m.Ahead)
	}
	// It saw some of the old places again. Of the others it is not sure.
	again, unsure := 0, 0
	for id, place := range was.Known.Places {
		switch now := m.Known.Places[id]; {
		case place.Own || place.Moves:
		case now == nil:
		case now.Before:
			unsure++
		default:
			again++
		}
	}
	if again == 0 || unsure == 0 {
		t.Errorf("it saw %d places again and is unsure of %d", again, unsure)
	}
	// The world refused nothing for a wrong time, and has never heard of the past.
	ended, _ := p.verdicts()
	if len(ended) < 5 {
		t.Errorf("it did %d things in the new world", len(ended))
	}
	if panel := m.Panel(); panel.Tick > 4000 || slices.ContainsFunc(panel.Remembers, func(r contracts.PanelMemory) bool { return r.Tick < 0 || r.Tick > panel.Tick }) {
		t.Errorf("its panel tells the wrong time: %d", panel.Tick)
	}

	// Lived again from the record, it is the same.
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	twin := mind.New()
	if err := journal.Relive(dir, func(in mind.Input) error { _, err := twin.Take(in); return err }); err != nil {
		t.Fatal(err)
	}
	a, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	b, err := twin.Save()
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Error("lived again from the record, it is another")
	}
}
