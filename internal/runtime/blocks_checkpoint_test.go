package runtime

import (
	"encoding/json/v2"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

func coldState(t *testing.T, data WorldData) *world.State {
	t.Helper()
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func stateHash(t *testing.T, s *world.State) string {
	t.Helper()
	h, err := s.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestIslandOakWalkOnBlocks(t *testing.T) {
	data, err := LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../scripts/examples/walk-to-oak.json")
	if err != nil {
		t.Fatal(err)
	}
	var cmds []contracts.ActionCommand
	if err = json.Unmarshal(raw, &cmds); err != nil {
		t.Fatal(err)
	}
	first, second := coldState(t, data), coldState(t, data)
	cmd := cmds[0]
	var resumed *world.State
	for _, s := range []*world.State{first, second} {
		if o := s.SubmitAction(cmd, &world.StepOutput{}); o.Status != contracts.ActionStatusAccepted {
			t.Fatal(o)
		}
	}
	for tick := 1; tick <= 600; tick++ {
		for _, s := range []*world.State{first, second, resumed} {
			if s != nil {
				s.Step([]world.System{world.ActionSystem{}})
			}
		}
		if stateHash(t, first) != stateHash(t, second) || resumed != nil && stateHash(t, first) != stateHash(t, resumed) {
			t.Fatalf("diverged at tick %d", tick)
		}
		if tick == 20 {
			cp, err := first.MarshalCheckpoint()
			if err != nil {
				t.Fatal(err)
			}
			resumed, err = world.RestoreCheckpoint(cp, data.Bundle)
			if err != nil {
				t.Fatal(err)
			}
		}
		o, _ := first.Commands.Outcome(cmd.CommandID)
		if world.Terminal(o.Status) {
			p := first.Entity(cmd.CreatureID).Transform.Position
			dist := math.Hypot(max(-7-p.X, 0, p.X+5), max(-9-p.Z, 0, p.Z+7))
			if o.Status != contracts.ActionStatusCompleted || dist > 1.5 || resumed == nil {
				t.Fatal(o.Status, p, dist)
			}
			return
		}
	}
	t.Fatal("did not reach oak in 600 ticks")
}

// editTick is one tick of a staged run, read after its tick and pump.
type editTick struct {
	hash   string
	blocks contracts.BlockSummary
	chunk  contracts.EventCursor // stagedChunk's revision
}

func readEditTick(t *testing.T, r *Runtime) editTick {
	t.Helper()
	return editTick{hash: stateHash(t, r.state), blocks: r.Snapshot().Blocks, chunk: chunkRevision(t, r.state, stagedChunk)}
}

// editCheckpoint is a checkpoint taken after tick and before its pump, with
// the event log's length then.
type editCheckpoint struct {
	tick   contracts.Tick
	data   []byte
	cursor int
}

// restoredRuntime resumes cp on data: a runtime whose log holds the first
// cursor events of from and whose state is cp restored. It does not Start:
// its log already holds world_started.
func restoredRuntime(t *testing.T, data WorldData, from []contracts.WorldEvent, cp editCheckpoint) (*Runtime, *MemoryEventLog) {
	t.Helper()
	log := NewMemoryEventLog()
	log.events["wld_island"] = slices.Clone(from[:cp.cursor])
	r, err := New(stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if r.state, err = world.RestoreCheckpoint(cp.data, data.Bundle); err != nil {
		t.Fatal(err)
	}
	return r, log
}

// Review focus 1: the staged dig and build through a CommandScript, resumed
// from checkpoints taken mid-dig, between the two, mid-build and after, keep
// the cold run's hash, stamped revisions and events on every tick. A fresh
// script resumes by replaying the commands it already submitted.
func TestIslandEditsRestoreContinuity(t *testing.T) {
	data := stagedIsland(t)
	const tail = 20 // ticks run after the script finishes
	cold, coldLog := stagedRuntime(t, data)
	script := NewCommandScript(stagedCommands())
	if err := script.Pump(t.Context(), cold); err != nil {
		t.Fatal(err)
	}
	ticks := map[contracts.Tick]editTick{}
	checkpoints := map[contracts.Tick]editCheckpoint{}
	var digDone, buildAt, buildDone, last contracts.Tick
	for left := tail; left > 0; {
		if err := cold.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		tick := cold.state.Tick
		cp, err := cold.state.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		checkpoints[tick] = editCheckpoint{tick: tick, data: cp, cursor: int(coldLog.Cursor("wld_island"))}
		if o, _ := cold.Outcome(stagedDigID); digDone == 0 && o.Status == contracts.ActionStatusCompleted {
			digDone = tick
		}
		if o, _ := cold.Outcome(stagedBuildID); buildDone == 0 && o.Status == contracts.ActionStatusCompleted {
			buildDone = tick
		}
		if err := script.Pump(t.Context(), cold); err != nil {
			t.Fatal(err)
		}
		if o, ok := cold.Outcome(stagedBuildID); buildAt == 0 && ok {
			buildAt = o.AppliedTick
		}
		ticks[tick] = readEditTick(t, cold)
		if script.Done() {
			left--
		}
		if tick > 400 {
			t.Fatal("the staged script did not finish")
		}
		last = tick
	}
	coldEvents := committed(t, coldLog)
	if digDone == 0 || buildAt != digDone || buildDone <= buildAt {
		t.Fatalf("dig done %d, build applied %d, done %d", digDone, buildAt, buildDone)
	}
	if final := ticks[last]; final.blocks.Revision == 0 || final.chunk != final.blocks.Revision {
		t.Fatalf("the cold run ended unstamped: %+v", final)
	}

	for _, at := range []struct {
		name string
		tick contracts.Tick
	}{
		{"mid-dig", digDone / 2},
		{"between", digDone},
		{"mid-build", (buildAt + buildDone) / 2},
		{"after", buildDone},
	} {
		t.Run(at.name, func(t *testing.T) {
			r, log := restoredRuntime(t, data, coldEvents, checkpoints[at.tick])
			script := NewCommandScript(stagedCommands())
			for tick := at.tick; ; tick++ {
				if tick > at.tick {
					if err := r.Tick(t.Context()); err != nil {
						t.Fatal(err)
					}
				}
				if err := script.Pump(t.Context(), r); err != nil {
					t.Fatal(err)
				}
				if got := readEditTick(t, r); got != ticks[tick] {
					t.Fatalf("tick %d: resumed %+v, cold %+v", tick, got, ticks[tick])
				}
				if tick == last {
					break
				}
			}
			if got := committed(t, log); !reflect.DeepEqual(got, coldEvents) {
				t.Fatalf("resumed run committed %d events, cold %d, or they differ", len(got), len(coldEvents))
			}
		})
	}

	// A seq the log assigns below the stamped revision fails the commit: here a
	// resumed runtime whose log lost the events before its checkpoint.
	stale := checkpoints[(buildAt+buildDone)/2]
	stale.cursor = 0
	r, _ := restoredRuntime(t, data, coldEvents, stale)
	for tick := stale.tick + 1; tick < buildDone; tick++ {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatalf("tick %d: %v", tick, err)
		}
	}
	if err := r.Tick(t.Context()); err == nil || !strings.Contains(err.Error(), "not above the block revision") {
		t.Fatalf("the build's stale seq committed: %v", err)
	}
}

func TestCheckpointRequiresOriginalBundle(t *testing.T) {
	worldDir, assetDir := installedIsland(t)
	data, err := LoadWorld(worldDir, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	initial := coldState(t, data)
	cp, err := initial.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := world.RestoreCheckpoint(cp, nil); err == nil {
		t.Fatal("terrain checkpoint opened without its bundle")
	}

	// Edit an installed manifest without changing its decoded values.
	path := filepath.Join(worldDir, "manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	edited, err := LoadWorld(worldDir, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	if stateHash(t, initial) == stateHash(t, coldState(t, edited)) {
		t.Fatal("state hash ignored a changed bundle")
	}
	if _, err := world.RestoreCheckpoint(cp, edited.Bundle); err == nil {
		t.Fatal("checkpoint opened with a different bundle")
	}
	if _, err := world.RestoreCheckpoint(cp, nil); err == nil {
		t.Fatal("missing install silently opened a terrain checkpoint")
	}
}
