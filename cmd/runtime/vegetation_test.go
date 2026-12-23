package main

import (
	"log/slog"
	"testing"

	"symbios/internal/runtime"
)

func TestW4ScheduleInstalled(t *testing.T) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Clock.StepMillis != 100 {
		t.Fatal(data.Manifest.Clock)
	}
	cmds, err := loadCommands("../../scripts/examples/walk-to-oak.json")
	if err != nil {
		t.Fatal(err)
	}
	log := runtime.NewMemoryEventLog()
	r, err := startWorld(t.Context(), config{checkpointEvery: 600, commandFile: "a script"}, slog.New(slog.DiscardHandler), data, log)
	if err != nil {
		t.Fatal(err)
	}
	script := runtime.NewCommandScript(cmds)
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	for range 3000 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	if !script.Done() || len(script.Stopped()) > 0 {
		t.Fatal(script.Stopped())
	}
	restored, err := runtime.Restore(t.Context(), runtime.Config{}, data, runtime.ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.StateHash()
	if err != nil {
		t.Fatal(err)
	}
	b, err := restored.StateHash()
	if err != nil || a != b {
		t.Fatal(a, b, err)
	}
}
