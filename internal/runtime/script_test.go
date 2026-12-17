package runtime

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"symbios/generated/go/contracts"
)

// scriptIsland starts the island with a second creature, ent_000002, 4 m
// from ent_000001 along -z, on the ground there, 1 m below the spawn's.
func scriptIsland(t *testing.T, logs *bytes.Buffer) (*Runtime, *MemoryEventLog) {
	t.Helper()
	data, err := LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	second := data.Entities[0]
	second.ID = "ent_000002"
	second.Transform.Position.Z -= 4
	second.Transform.Position.Y -= 1
	data.Entities = append(data.Entities, second)
	cfg := Config{}
	if logs != nil {
		cfg.Logger = slog.New(slog.NewJSONHandler(logs, nil))
	}
	events := NewMemoryEventLog()
	r, err := New(cfg, data, nil, events)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return r, events
}

// scriptMove is a command file entry: observed at tick 0 and expiring at once.
func scriptMove(id contracts.CommandID, creature contracts.EntityID, x, y, z float64) contracts.ActionCommand {
	return contracts.ActionCommand{
		CommandID: id, WorldID: "wld_island", CreatureID: creature, Issuer: contracts.CommandIssuerTestScript,
		Action: contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &contracts.Vec3{X: x, Y: y, Z: z}}},
	}
}

// pumpTicks ticks and pumps as Run does, until the script is done.
func pumpTicks(t *testing.T, r *Runtime, script *CommandScript, ticks int) {
	t.Helper()
	for range ticks {
		if script.Done() {
			return
		}
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("script not done after %d ticks", ticks)
}

type statusAt struct {
	status contracts.ActionStatus
	tick   contracts.Tick
}

func statusHistory(t *testing.T, events *MemoryEventLog) map[contracts.CommandID][]statusAt {
	t.Helper()
	all, more, err := events.After(t.Context(), "wld_island", 0, 100000)
	if err != nil || more {
		t.Fatal(more, err)
	}
	history := map[contracts.CommandID][]statusAt{}
	for _, e := range all {
		if c := e.Payload.ActionStatusChangedEvent; c != nil {
			if c.ReasonCode != nil && *c.ReasonCode == contracts.ActionReasonCodeBusy {
				t.Fatalf("%s was busy at tick %d", c.CommandID, e.Tick)
			}
			history[c.CommandID] = append(history[c.CommandID], statusAt{c.Status, e.Tick})
		}
	}
	return history
}

func TestCommandScriptRunsSequentiallyPerCreature(t *testing.T) {
	r, events := scriptIsland(t, nil)
	first := scriptMove("cmd_script0001", "ent_000001", 1.5, 6.5, 2.5)
	other := scriptMove("cmd_script0002", "ent_000002", 1.5, 5.5, -1.5)
	second := scriptMove("cmd_script0003", "ent_000001", -0.5, 6.5, 2.5)
	script := NewCommandScript([]contracts.ActionCommand{first, other, second})
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Outcome(second.CommandID); ok {
		t.Fatal("second command submitted while the first was active")
	}
	if o, ok := r.Outcome(other.CommandID); !ok || o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("another creature's queue waited: %+v", o)
	}
	pumpTicks(t, r, script, 600)
	if len(script.Stopped()) != 0 {
		t.Fatalf("stopped: %+v", script.Stopped())
	}
	history := statusHistory(t, events)
	for _, c := range []contracts.ActionCommand{first, other, second} {
		h := history[c.CommandID]
		if len(h) != 3 || h[0].status != contracts.ActionStatusAccepted || h[1].status != contracts.ActionStatusRunning ||
			h[2].status != contracts.ActionStatusCompleted {
			t.Fatalf("%s lifecycle %v", c.CommandID, h)
		}
		if o, _ := r.Outcome(c.CommandID); o.Status != contracts.ActionStatusCompleted {
			t.Fatalf("%s outcome %+v", c.CommandID, o)
		}
	}
	if done, next := history[first.CommandID][2].tick, history[second.CommandID][0].tick; next != done {
		t.Fatalf("second accepted at tick %d; the first completed at tick %d", next, done)
	}
}

func TestCommandScriptStopsAfterAFailure(t *testing.T) {
	var logs bytes.Buffer
	r, _ := scriptIsland(t, &logs)
	// Open sea inside the volume: no standable cell is near it.
	lost := scriptMove("cmd_script0004", "ent_000001", -120, 1, -120)
	next := scriptMove("cmd_script0005", "ent_000001", 1.5, 6.5, 2.5)
	script := NewCommandScript([]contracts.ActionCommand{lost, next})
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	stopped := script.Stopped()
	if !script.Done() || len(stopped) != 1 || stopped[0].CommandID != lost.CommandID || stopped[0].Status != contracts.ActionStatusRejected ||
		stopped[0].ReasonCode == nil || *stopped[0].ReasonCode != contracts.ActionReasonCodePathNotFound {
		t.Fatalf("done %v, stopped %+v", script.Done(), stopped)
	}
	if _, ok := r.Outcome(next.CommandID); ok {
		t.Fatal("a command after the failure was submitted")
	}
	if strings.Contains(logs.String(), `"level":"ERROR"`) {
		t.Fatalf("stopped script logged an error: %s", logs.String())
	}
	var warned bool
	for line := range strings.SplitSeq(logs.String(), "\n") {
		warned = warned || strings.Contains(line, `"level":"WARN"`) && strings.Contains(line, string(lost.CommandID)) &&
			strings.Contains(line, string(contracts.ActionReasonCodePathNotFound))
	}
	if !warned {
		t.Fatalf("no warning names the command and reason: %s", logs.String())
	}
}

func TestCommandScriptRestampsWindows(t *testing.T) {
	r, _ := scriptIsland(t, nil)
	for range 37 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	walk := scriptMove("cmd_script0006", "ent_000001", 1.5, 6.5, 2.5)
	script := NewCommandScript([]contracts.ActionCommand{walk})
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if o, _ := r.Outcome(walk.CommandID); o.Status != contracts.ActionStatusAccepted || o.AppliedTick != 37 {
		t.Fatalf("restamped command: %+v", o)
	}
	r.mu.Lock()
	records := r.state.Commands.Records()
	r.mu.Unlock()
	if len(records) != 1 || records[0].Command.ObservedTick != 37 || records[0].Command.ExpiresAtTick != 37 {
		t.Fatalf("recorded windows: %+v", records)
	}
}

func TestRunCallsAfterTickOutsideTheLock(t *testing.T) {
	r, _ := scriptIsland(t, nil)
	r.cfg.TimeScale = 1000
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var ticks []contracts.Tick
	r.AfterTick(func(context.Context) error {
		ticks = append(ticks, r.Snapshot().Tick) // Snapshot takes the lock.
		if len(ticks) == 3 {
			cancel()
		}
		return nil
	})
	if err := r.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if len(ticks) != 3 || ticks[0] != 1 || ticks[1] != 2 || ticks[2] != 3 {
		t.Fatalf("hook saw ticks %v", ticks)
	}

	boom := errors.New("boom")
	r.AfterTick(func(context.Context) error { return boom })
	if err := r.Run(t.Context()); !errors.Is(err, boom) {
		t.Fatalf("hook error: %v", err)
	}
}

func TestRunSkipsAfterTickWhilePaused(t *testing.T) {
	r, _ := scriptIsland(t, nil)
	r.cfg.TimeScale = 1000
	if err := r.SetPaused(t.Context(), true, "test"); err != nil {
		t.Fatal(err)
	}
	calls := 0
	r.AfterTick(func(context.Context) error { calls++; return nil })
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if err := r.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if calls != 0 || r.Snapshot().Tick != 0 {
		t.Fatalf("paused run called the hook %d times", calls)
	}
}
