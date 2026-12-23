package runtime

import (
	"errors"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

func doorConfig() Config {
	cfg := stagedConfig()
	cfg.Door = true
	return cfg
}

// visits is a mind that comes and goes: at each tick it lists, after that
// tick, it connects or leaves.
var visits = map[contracts.Tick]contracts.MindPresence{
	12: contracts.MindPresenceConnected, 41: contracts.MindPresenceAway, // dozes at 91
	133: contracts.MindPresenceConnected, 134: contracts.MindPresenceAway, 150: contracts.MindPresenceConnected,
	171: contracts.MindPresenceAway, // dozes at 221
}

func visitUntil(t *testing.T, r *Runtime, until contracts.Tick, hashes map[contracts.Tick]string) {
	t.Helper()
	for r.currentTick() < until {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if p, ok := visits[r.currentTick()]; ok {
			if err := r.SetMindPresence(t.Context(), "ent_000001", p); err != nil {
				t.Fatal(err)
			}
		}
		if hashes != nil {
			hashes[r.currentTick()] = stateHash(t, r.state)
		}
	}
}

func startDoor(t *testing.T, data WorldData, log EventLog) *Runtime {
	t.Helper()
	r, err := New(doorConfig(), data, ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return r
}

func dozingSince(r *Runtime) *contracts.Tick {
	return r.state.Entity("ent_000001").Creature.DozingSince
}

// A replay applies every coming and going again and dozes at the same ticks:
// wherever the process stops, the restored state is the one it had at that
// tick (proof 4).
func TestPresenceIsReplayed(t *testing.T) {
	data := editWorld(t)
	whole := startDoor(t, data, NewMemoryEventLog())
	hashes := map[contracts.Tick]string{0: stateHash(t, whole.state)}
	visitUntil(t, whole, 240, hashes)
	for _, stop := range []contracts.Tick{5, 12, 13, 41, 47, 91, 95, 133, 134, 152, 171, 221, 229} {
		log := NewMemoryEventLog()
		visitUntil(t, startDoor(t, data, log), stop, nil)
		again, err := Restore(t.Context(), doorConfig(), data, ProductionSystems(), log)
		if err != nil {
			t.Fatalf("stopped at %d: %v", stop, err)
		}
		at := again.currentTick()
		// The checkpoint may be of the visit's own tick, saved just before it.
		if got := stateHash(t, again.state); got != hashes[at] {
			t.Fatalf("stopped at %d: tick %d came back different", stop, at)
		}
	}
}

// A start of the world holds no connection. A body whose mind was there when
// the process died dozes afterwards, and a second restart agrees.
func TestARestartFindsEveryMindGone(t *testing.T) {
	data, log := editWorld(t), NewMemoryEventLog()
	visitUntil(t, startDoor(t, data, log), 20, nil) // connected since 12
	r, err := Restore(t.Context(), doorConfig(), data, ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	from := r.currentTick()
	hashes := map[contracts.Tick]string{}
	for r.currentTick() < from+60 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		hashes[r.currentTick()] = stateHash(t, r.state)
	}
	if since := dozingSince(r); since == nil || *since != from+50 {
		t.Fatalf("restarted at %d, dozing since %v", from, since)
	}
	// This restart replays from a checkpoint, over the second world_started.
	cps := log.checkpoints["wld_island"]
	log.checkpoints["wld_island"] = cps[:1]
	again, err := Restore(t.Context(), doorConfig(), data, ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if at := again.currentTick(); stateHash(t, again.state) != hashes[at] || dozingSince(again) == nil {
		t.Fatalf("tick %d came back different", at)
	}
}

func TestPresenceIsRefusedWithoutHarm(t *testing.T) {
	data, log := editWorld(t), NewMemoryEventLog()
	r := startDoor(t, data, log)
	before := log.Cursor("wld_island")
	for _, id := range []contracts.EntityID{"ent_999999", "ent_000020"} {
		if err := r.SetMindPresence(t.Context(), id, contracts.MindPresenceConnected); !errors.Is(err, world.ErrNoDoor) {
			t.Fatalf("%s: %v", id, err)
		}
	}
	if err := r.SetMindPresence(t.Context(), "ent_000001", contracts.MindPresenceAway); err != nil || log.Cursor("wld_island") != before {
		t.Fatalf("leaving twice wrote an event: %v", err)
	}
	if err := r.SetPaused(t.Context(), true, "test"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetMindPresence(t.Context(), "ent_000001", contracts.MindPresenceConnected); err != nil {
		t.Fatalf("a mind may connect while the world is paused: %v", err)
	}
	if err := r.SetPaused(t.Context(), false, "test"); err != nil {
		t.Fatal(err)
	}
	if err := r.Tick(t.Context()); err != nil {
		t.Fatalf("a refusal stopped the world: %v", err)
	}
}

// A world keeps what it began with.
func TestRestoreRefusesTheOtherKindOfWorld(t *testing.T) {
	data := editWorld(t)
	for _, door := range []bool{true, false} {
		cfg, log := stagedConfig(), NewMemoryEventLog()
		cfg.Door = door
		r, err := New(cfg, data, ProductionSystems(), log)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		cfg.Door = !door
		if _, err := Restore(t.Context(), cfg, data, ProductionSystems(), log); err == nil || !strings.Contains(err.Error(), "this world began") {
			t.Fatalf("door %v: %v", door, err)
		}
	}
}
