package runtime

import (
	"encoding/json/v2"
	"math"
	"os"
	"path/filepath"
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
				s.Step([]world.System{world.MovementSystem{}})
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
