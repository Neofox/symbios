package runtime

import (
	"encoding/json/v2"
	"errors"
	"fmt"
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
	type walk struct {
		s *world.State
		k *world.Kernel
	}
	var runs []walk
	bind := func(s *world.State) {
		t.Helper()
		k, err := newKernel(s, ProductionSystems())
		if err != nil {
			t.Fatal(err)
		}
		runs = append(runs, walk{s, k})
	}
	for _, s := range []*world.State{first, second} {
		bind(s)
		if o := s.SubmitAction(cmd, &world.StepOutput{}); o.Status != contracts.ActionStatusAccepted {
			t.Fatal(o)
		}
	}
	for tick := 1; tick <= 600; tick++ {
		var want world.StepOutput
		for i, run := range runs {
			got, err := run.k.Step(run.s)
			if err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				want = got
			} else if !reflect.DeepEqual(got, want) ||
				!reflect.DeepEqual(run.s.Entity(cmd.CreatureID), first.Entity(cmd.CreatureID)) {
				t.Fatalf("walk diverged at tick %d", tick)
			}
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
			bind(resumed)
		}
		o, _ := first.Commands.Outcome(cmd.CommandID)
		if world.Terminal(o.Status) {
			p := first.Entity(cmd.CreatureID).Transform.Position
			dist := math.Hypot(max(-7-p.X, 0, p.X+5), max(-9-p.Z, 0, p.Z+7))
			if o.Status != contracts.ActionStatusCompleted || dist > 1.5 || resumed == nil {
				t.Fatal(o.Status, p, dist)
			}
			if h := stateHash(t, first); h != stateHash(t, second) || h != stateHash(t, resumed) {
				t.Fatalf("walk state diverged at tick %d", tick)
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
	chunk  contracts.EventCursor // the plateau chunk revision
}

func readEditTick(t *testing.T, r *Runtime) editTick {
	t.Helper()
	return editTick{hash: stateHash(t, r.state), blocks: r.Snapshot().Blocks, chunk: chunkRevision(t, r.state, 0)}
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
// its log already holds world_started. Its kernel is built on the restored
// state, as Restore builds it, so a changed schedule is refused.
func restoredRuntime(t *testing.T, data WorldData, from []contracts.WorldEvent, cp editCheckpoint) (*Runtime, *MemoryEventLog) {
	t.Helper()
	log := NewMemoryEventLog()
	log.events["wld_island"] = slices.Clone(from[:cp.cursor])
	cfg, err := prepare(stagedConfig(), data)
	if err != nil {
		t.Fatal(err)
	}
	s, err := world.RestoreCheckpoint(cp.data, data.Bundle)
	if err != nil {
		t.Fatal(err)
	}
	r, err := build(cfg, data, nil, log, s)
	if err != nil {
		t.Fatal(err)
	}
	return r, log
}

// coldEdits is the staged dig and build run cold through a CommandScript,
// read on every tick, with a checkpoint taken after each tick.
type coldEdits struct {
	data                              WorldData
	events                            []contracts.WorldEvent
	ticks                             map[contracts.Tick]editTick
	checkpoints                       map[contracts.Tick]editCheckpoint
	digDone, buildAt, buildDone, last contracts.Tick
}

func runColdEdits(t *testing.T) coldEdits {
	t.Helper()
	data := editWorld(t)
	const tail = 20 // ticks run after the script finishes
	cold, coldLog := stagedRuntime(t, data)
	script := NewCommandScript(editCommands())
	if err := script.Pump(t.Context(), cold); err != nil {
		t.Fatal(err)
	}
	run := coldEdits{data: data, ticks: map[contracts.Tick]editTick{}, checkpoints: map[contracts.Tick]editCheckpoint{}}
	for left := tail; left > 0; {
		if err := cold.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		tick := cold.state.Tick
		cp, err := cold.state.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		run.checkpoints[tick] = editCheckpoint{tick: tick, data: cp, cursor: int(coldLog.Cursor("wld_island"))}
		if o, _ := cold.Outcome(stagedDigID); run.digDone == 0 && o.Status == contracts.ActionStatusCompleted {
			run.digDone = tick
		}
		if o, _ := cold.Outcome(stagedBuildID); run.buildDone == 0 && o.Status == contracts.ActionStatusCompleted {
			run.buildDone = tick
		}
		if err := script.Pump(t.Context(), cold); err != nil {
			t.Fatal(err)
		}
		if o, ok := cold.Outcome(stagedBuildID); run.buildAt == 0 && ok {
			run.buildAt = o.AppliedTick
		}
		run.ticks[tick] = readEditTick(t, cold)
		if script.Done() {
			left--
		}
		if tick > 400 {
			t.Fatal("the staged script did not finish")
		}
		run.last = tick
	}
	run.events = committed(t, coldLog)
	if run.digDone == 0 || run.buildAt != run.digDone || run.buildDone <= run.buildAt {
		t.Fatalf("dig done %d, build applied %d, done %d", run.digDone, run.buildAt, run.buildDone)
	}
	if final := run.ticks[run.last]; final.blocks.Revision == 0 || final.chunk != final.blocks.Revision {
		t.Fatalf("the cold run ended unstamped: %+v", final)
	}
	return run
}

// Review focus 1: the staged dig and build through a CommandScript, resumed
// from checkpoints taken mid-dig, between the two, mid-build and after, keep
// the cold run's hash, stamped revisions and events on every tick. A fresh
// script resumes by replaying the commands it already submitted.
func TestEditsRestoreContinuity(t *testing.T) {
	cold := runColdEdits(t)
	for _, at := range []struct {
		name string
		tick contracts.Tick
	}{
		{"mid-dig", cold.digDone / 2},
		{"between", cold.digDone},
		{"mid-build", (cold.buildAt + cold.buildDone) / 2},
		{"after", cold.buildDone},
	} {
		t.Run(at.name, func(t *testing.T) {
			r, log := restoredRuntime(t, cold.data, cold.events, cold.checkpoints[at.tick])
			script := NewCommandScript(editCommands())
			for tick := at.tick; ; tick++ {
				if tick > at.tick {
					if err := r.Tick(t.Context()); err != nil {
						t.Fatal(err)
					}
				}
				if err := script.Pump(t.Context(), r); err != nil {
					t.Fatal(err)
				}
				if got := readEditTick(t, r); got != cold.ticks[tick] {
					t.Fatalf("tick %d: resumed %+v, cold %+v", tick, got, cold.ticks[tick])
				}
				if tick == cold.last {
					break
				}
			}
			if got := committed(t, log); !reflect.DeepEqual(got, cold.events) {
				t.Fatalf("resumed run committed %d events, cold %d, or they differ", len(got), len(cold.events))
			}
		})
	}
}

// D2 (plan 4 carry): the runtime stamps blocks before anything is written, so
// a seq below the stamped revision fails the tick with nothing committed. Here
// a resumed runtime's log lost the events before its checkpoint. A stamp
// failure is a commit failure: the runtime stops (pre-flight M9).
func TestStampFailureWritesNothing(t *testing.T) {
	cold := runColdEdits(t)
	stale := cold.checkpoints[(cold.buildAt+cold.buildDone)/2]
	stale.cursor = 0
	r, log := restoredRuntime(t, cold.data, cold.events, stale)
	for tick := stale.tick + 1; tick < cold.buildDone; tick++ {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatalf("tick %d: %v", tick, err)
		}
	}
	cursor, events := log.Cursor("wld_island"), committed(t, log)
	snap := r.Snapshot()
	err := r.Tick(t.Context())
	if err == nil || !strings.Contains(err.Error(), "not above the block revision") || !strings.Contains(err.Error(), fmt.Sprintf("tick %d", cold.buildDone)) {
		t.Fatalf("the build's stale seq committed: %v", err)
	}
	if c := log.Cursor("wld_island"); c != cursor || !reflect.DeepEqual(committed(t, log), events) {
		t.Fatalf("a failed stamp wrote: cursor %d, was %d", c, cursor)
	}
	if got := r.Snapshot(); got.Tick != snap.Tick || got.Revision != snap.Revision || got.Blocks != snap.Blocks {
		t.Fatalf("a failed stamp published tick %d revision %d, was %d, %d", got.Tick, got.Revision, snap.Tick, snap.Revision)
	}
	if err := r.Tick(t.Context()); !errors.Is(err, ErrRuntimeFailed) {
		t.Fatalf("tick after a failed stamp: %v", err)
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
