package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

// Play the example as the operator would, with every command submitted
// immediately after its predecessor. A hidden target, broken route or
// unaffordable recipe stops this queue before recovery.
func TestW5Prospect(t *testing.T) {
	raw, err := os.ReadFile(labPath("scripts/examples/prospect.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatal(err)
	}
	var commands []c.ActionCommand
	for _, raw := range entries {
		cmd, err := c.Decode[c.ActionCommand](raw)
		if err != nil {
			t.Fatal(err)
		}
		commands = append(commands, cmd)
	}
	d, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the complete Lab proof with just the seasonal pause omitted.
	// The installed CLI always waits a quarter year. The interactive script
	// omits only the refused gather and the final return from that proof.
	var log bytes.Buffer
	if err := prospect(d, 0, &log); err != nil {
		t.Fatalf("%s: %v", log.String(), err)
	}
	var lab []c.LabCommand
	sightings := map[c.BlockPos]c.Tick{}
	for _, line := range strings.Split(log.String(), "\n") {
		if strings.HasPrefix(line, "sighting ") {
			var pos, feet c.BlockPos
			var mat string
			var tick c.Tick
			if _, err := fmt.Sscanf(line, "sighting tick=%d feet={%d %d %d} %s {%d %d %d}", &tick, &feet.X, &feet.Y, &feet.Z, &mat, &pos.X, &pos.Y, &pos.Z); err != nil {
				t.Fatal(err)
			}
			sightings[pos] = tick
		}
		if !strings.HasPrefix(line, "{") {
			continue
		}
		entry, err := c.Decode[c.LabCommand]([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		if dig := entry.Command.Action.DigParams; dig != nil {
			if tick, ok := sightings[dig.Cell]; !ok || tick != entry.Command.ObservedTick || tick >= entry.SubmitTick {
				t.Fatal("dig without earlier sighting", entry)
			}
		}
		lab = append(lab, entry)
	}
	if len(lab) != 23 || len(commands) != 21 || len(sightings) != 5 {
		t.Fatal("incomplete trip", len(lab), len(commands), len(sightings))
	}
	for i, cmd := range commands {
		j := i
		if i >= 13 {
			j++
		}
		if !reflect.DeepEqual(cmd.Action, lab[j].Command.Action) {
			t.Fatalf("script command %d differs from observed walk", i)
		}
	}
	for _, summary := range []string{"scn_000037 remaining=0", "scn_000041 remaining=10", "air=5", "verified end=11000"} {
		if !strings.Contains(log.String(), summary) {
			t.Errorf("missing proof: %s", summary)
		}
	}
	r, err := runtime.New(runtime.Config{CheckpointEveryTicks: 600}, d, nil, runtime.NewMemoryEventLog())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	script := runtime.NewCommandScript(commands)
	for i := 0; !script.Done() && i < 10000; i++ {
		if i > 0 {
			if err := r.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	if !script.Done() || len(script.Stopped()) > 0 {
		t.Fatalf("unfinished walk or refusal: %+v", script.Stopped())
	}
	obs, err := r.Observe("ent_000001")
	if err != nil {
		t.Fatal(err)
	}
	got := map[c.Slug]int64{}
	for _, item := range obs.Self.Inventory.Items {
		got[item.ItemType] += item.Quantity
	}
	want := map[c.Slug]int64{"food.berry": 3, "seed.carrot": 2, "block.coal": 1, "block.ore": 5, "block.iron_ore": 3, "block.iron_mosaic": 1}
	if !maps.Equal(got, want) {
		t.Fatalf("unexpected inventory after recovery: %v", got)
	}
}

func TestProspectChecksEverySighting(t *testing.T) {
	// Use the small oak plot with a complete prospect cut near the walker.
	l, err := scarcityPlot(20261207)
	if err != nil {
		t.Fatal(err)
	}
	l.manifest.WorldID, l.start.WorldID = "wld_prospect", "wld_prospect"
	l.manifest.Geology = nil
	l.set(9, 12, 14, "coal")
	for x := 10; x <= 12; x++ {
		l.set(x, 12, 16, "iron_ore")
	}
	d, err := l.build()
	if err != nil {
		t.Fatal(err)
	}
	// The one-cell walks finish on ticks 65 and 405. The preceding coal
	// sighting must not count for either subsequent command.
	for _, tc := range []struct {
		name                 string
		dig, gather, skipped c.Tick
	}{
		{"dig on arrival", 65, 407, 65},
		{"dig", 66, 407, 66},
		{"entity gather on arrival", 67, 405, 405},
		{"entity gather", 67, 406, 406},
		{"replay", 67, 407, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := trip{data: d, actor: islandWalker, checkpoint: 66, end: 450}
			tr.dig(1, c.ObservedBlock{B: bed(9, 12, 14), Material: "coal"})
			tr.add(60, walkTo(-2.25, 4, -0.75), nil)
			for i := range 3 {
				tr.dig(tc.dig+100*c.Tick(i), c.ObservedBlock{B: bed(10+i, 12, 16), Material: "iron_ore"})
			}
			tr.add(400, walkTo(-2.75, 4, -0.75), nil)
			tr.add(tc.gather, harvestEntity(oak, twig, 1), stock{twig: 1})
			err := tr.prove(io.Discard)
			if tc.skipped == 0 {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			want := fmt.Sprintf("tick %d: no pre-command sighting", tc.skipped)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("got %v, want %q", err, want)
			}
		})
	}
}

func TestW5GatherTrip(t *testing.T) {
	var log bytes.Buffer
	if err := run([]string{"geology", "-case", "gather", "-seed", "20261207"}, &log); err != nil {
		t.Fatalf("%s: %v", log.String(), err)
	}
	for _, want := range []string{
		"food.berry +1 = 4", "material.twig +6 = 6", "material.twig -6 = 0", "furniture.stool +1 = 1",
		"tick=72000 ent_driftwood +1 = 1", "tick=144000 ent_driftwood +1 = 2", "block.log +2 = 3",
		"tick=288010 ent_driftwood +1 = 1", "ent_finite depleted",
	} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("missing %s in %s", want, log.String())
		}
	}
}

// Counting three iron digs alone would admit a partly buried seam and
// three equally productive digs at disconnected surface deposits.
func TestW5ProspectRejectsFalseDepletion(t *testing.T) {
	for _, fault := range []string{"buried neighbour", "separate deposit", "duplicate"} {
		t.Run(fault, func(t *testing.T) {
			picks := []c.ObservedBlock{
				{B: bed(7, 8, 1), Material: "coal"},
				{B: bed(15, 8, 1), Material: "iron_ore"},
				{B: bed(16, 8, 1), Material: "iron_ore"},
				{B: bed(17, 8, 1), Material: "iron_ore"},
			}
			d := deposits{cells: map[c.BlockPos]c.BlockMaterialSlug{}}
			switch fault {
			case "buried neighbour":
				d.cells[bed(16, 7, 1)] = "iron_ore"
			case "separate deposit":
				picks[3].B = bed(18, 8, 1)
			case "duplicate":
				picks[3] = picks[1]
			}
			for _, pick := range picks {
				d.cells[pick.B] = pick.Material
			}
			if err := d.subtractCut(picks, io.Discard); err == nil {
				t.Fatal("accepted false depletion")
			}
		})
	}
}
