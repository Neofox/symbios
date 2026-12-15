package main

import (
	"log/slog"
	"math"
	"os"
	"reflect"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const digAndBuildScript = "../../scripts/examples/dig-and-build.json"

// The smoke's island script runs to the end on the installed island: it walks
// to the oak, gathers at the quarry, digs a stone, crafts cobble, clears a
// small tree, crafts planks and builds a 2 × 2 wall. Every command completes.
func TestDigAndBuildScriptCompletes(t *testing.T) {
	cmds, err := loadCommands(digAndBuildScript)
	if err != nil {
		t.Fatal(err)
	}
	oak, err := loadCommands("../../scripts/examples/walk-to-oak.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) < 2 || !reflect.DeepEqual(cmds[0], oak[0]) {
		t.Fatal("the script does not start with walk-to-oak's command, unchanged")
	}
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	log := runtime.NewMemoryEventLog()
	r, err := runtime.New(runtime.Config{Logger: slog.New(slog.DiscardHandler)}, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	script := runtime.NewCommandScript(cmds)
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	var arrival *contracts.Entity
	ticks := 0
	for ; ticks < 20_000 && !script.Done(); ticks++ {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		// The next pump sends the walker on to the quarry: read the oak
		// arrival now.
		if o, _ := r.Outcome(cmds[0].CommandID); arrival == nil && o.Status == contracts.ActionStatusCompleted {
			arrival = entity(t, r.Snapshot(), "ent_000001")
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	if !script.Done() || len(script.Stopped()) != 0 {
		t.Fatalf("after %d ticks: done %v, stopped %+v", ticks, script.Done(), script.Stopped())
	}
	for _, c := range cmds {
		if o, _ := r.Outcome(c.CommandID); o.Status != contracts.ActionStatusCompleted {
			t.Fatalf("%s: %+v", c.CommandID, o)
		}
	}

	// The oak walk arrives within its radius of the oak's footprint, idle,
	// as the smoke used to read it when the walk was the whole script.
	snap := r.Snapshot()
	oakTree := entity(t, snap, "ent_000011")
	if arrival == nil || arrival.Activity != nil {
		t.Fatalf("walker at the oak: %+v", arrival)
	}
	catalog, err := os.ReadFile("../../assets/runtime/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	assets, err := contracts.Decode[contracts.AssetManifest](catalog)
	if err != nil {
		t.Fatal(err)
	}
	var footprint contracts.GridFootprint
	for _, a := range assets.Assets {
		if a.AssetID == oakTree.AssetID {
			footprint = a.Footprint
		}
	}
	vol := data.Manifest.Blocks.Volume
	edge := func(at, pivot, origin float64, n int64) float64 {
		lo := origin + math.Floor((pivot-origin)/vol.BlockMeters-float64(n)/2+0.5)*vol.BlockMeters
		return max(0, lo-at, at-(lo+float64(n)*vol.BlockMeters))
	}
	p := arrival.Transform.Position
	d := math.Hypot(edge(p.X, oakTree.Transform.Position.X, vol.Origin.X, footprint.Width), edge(p.Z, oakTree.Transform.Position.Z, vol.Origin.Z, footprint.Depth))
	// The world stops the walk exactly on the 1.5 m radius; allow rounding.
	if footprint.Width == 0 || d > 1.5+1e-9 {
		t.Fatalf("the walker stopped %.3f m from the oak's footprint %+v", d, footprint)
	}

	// Every edit is one blocks_changed; count them by cause.
	events, more, err := log.After(t.Context(), "wld_island", 0, 1_000_000)
	if err != nil || more {
		t.Fatal(more, err)
	}
	causes := map[contracts.BlockChangeCause]int{}
	var last contracts.EventSeq
	for _, e := range events {
		if b := e.Payload.BlocksChangedEvent; b != nil {
			causes[b.Cause]++
			last = e.Seq
		}
	}
	for cause, least := range map[contracts.BlockChangeCause]int{
		contracts.BlockChangeCauseDig: 1, contracts.BlockChangeCauseGather: 2, contracts.BlockChangeCauseClear: 1, contracts.BlockChangeCauseBuild: 4,
	} {
		if causes[cause] < least {
			t.Fatalf("blocks_changed by cause %v, want at least %d %s", causes, least, cause)
		}
	}
	if snap.Blocks.Revision != contracts.EventCursor(last) {
		t.Fatalf("snapshot blocks revision %d, last blocks_changed %d", snap.Blocks.Revision, last)
	}
	walker := entity(t, snap, "ent_000001")
	if walker.Activity != nil {
		t.Fatalf("the walker is busy after the script: %+v", walker.Activity)
	}
	t.Logf("%d ticks; blocks_changed %v; oak arrival %.17g m; walker ends at %+v", ticks, causes, d, walker.Transform.Position)
}

func entity(t *testing.T, snap contracts.WorldSnapshot, id contracts.EntityID) *contracts.Entity {
	t.Helper()
	for i := range snap.Entities {
		if snap.Entities[i].ID == id {
			return &snap.Entities[i]
		}
	}
	t.Fatalf("no %s in the snapshot", id)
	return nil
}

// Use the same command pump as the file-store runtime. The file records
// sightings one tick before each Lab submission. The pump can submit at the
// previous completion, so it must shift the observation window every time.
func TestWorkshopScript(t *testing.T) {
	cmds, err := loadCommands("../../scripts/examples/workshop.json")
	if err != nil {
		t.Fatal(err)
	}
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	log := runtime.NewMemoryEventLog()
	r, err := runtime.New(runtime.Config{Logger: slog.New(slog.DiscardHandler), CheckpointEveryTicks: 600}, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	script := runtime.NewCommandScript(cmds)
	var tick contracts.Tick
	var placedID, seatID contracts.EntityID
	for i, cmd := range cmds {
		if p := cmd.Action.PlaceParams; p != nil && p.ItemType == "furniture.stool" {
			if i == 0 {
				t.Fatal("no previous action")
			}
			craft := cmds[i-1].Action.CraftParams
			if craft == nil || craft.RecipeID != "recipe.stool" || craft.StationEntityID == nil || *craft.StationEntityID != placedID {
				t.Fatal("stool did not use the new bench")
			}
			var knives, stools int64
			for _, stack := range entity(t, r.Snapshot(), cmd.CreatureID).Inventory.Items {
				switch stack.ItemType {
				case "tool.knife":
					knives += stack.Quantity
				case "furniture.stool":
					stools += stack.Quantity
				}
			}
			if placedID != "ent_000002" || knives != 1 || stools != 1 {
				t.Fatal(placedID, knives, stools)
			}
		}
		if err := script.Pump(ctx, r); err != nil {
			t.Fatal(err)
		}
		for {
			o, ok := r.Outcome(cmd.CommandID)
			if !ok || tick > 10_000 || world.Terminal(o.Status) && o.Status != contracts.ActionStatusCompleted {
				t.Fatalf("tick %d: %s did not complete: %+v", tick, cmd.CommandID, o)
			}
			if o.Status == contracts.ActionStatusCompleted {
				break
			}
			if err := r.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			tick++
		}
		if p := cmd.Action.PlaceParams; p != nil {
			events, more, err := log.After(ctx, cmd.WorldID, 0, 500)
			if err != nil || more {
				t.Fatal(more, err)
			}
			var id contracts.EntityID
			for _, e := range events {
				if v := e.Payload.EntityCreatedEvent; v != nil && e.CorrelationID != nil && *e.CorrelationID == contracts.CorrelationID(cmd.CommandID) {
					if v.AssetID != p.ItemType || id != "" || e.Tick != tick {
						t.Fatalf("unexpected creation at tick %d: %+v", tick, v)
					}
					id = v.EntityID
				}
			}
			built := entity(t, r.Snapshot(), id)
			if built.PlacedItemType == nil || *built.PlacedItemType != p.ItemType || built.Construction == nil || built.Construction.Anchor != p.Cell || built.Construction.State != "complete" {
				t.Fatalf("bad placement: %+v", built)
			}
			switch p.ItemType {
			case "station.workbench":
				placedID = id
			case "furniture.stool":
				seatID = id
			}
		}
		t.Logf("%s completed tick %d", cmd.CommandID, tick)
	}
	if err := script.Pump(ctx, r); err != nil || !script.Done() || len(script.Stopped()) != 0 {
		t.Fatal(err, script.Stopped())
	}
	rows, err := log.Admissions(ctx, "wld_island", 0)
	if err != nil || len(rows) != len(cmds) || len(rows) == 0 {
		t.Fatal(len(rows), err)
	}
	var start contracts.Tick
	for i, row := range rows {
		if row.Command.CommandID != cmds[i].CommandID || row.Command.ObservedTick != start || row.Command.ExpiresAtTick != start+1 {
			t.Fatalf("wrong admission at tick %d: %+v", start, row.Command)
		}
		start = row.Outcome.AppliedTick
	}
	rest := cmds[len(cmds)-1].Action.RestParams
	if seatID == "" || rest == nil || rest.TargetEntityID == nil || *rest.TargetEntityID != seatID {
		t.Fatal("did not rest on the new stool")
	}
}
