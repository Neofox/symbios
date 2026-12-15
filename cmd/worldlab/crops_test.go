package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestCropIngredientWalk(t *testing.T) {
	var log bytes.Buffer
	if err := run([]string{"geology", "-case", "crops", "-seed", "20261207"}, &log); err != nil {
		t.Fatalf("%s: %v", log.String(), err)
	}

	// Read the frozen commands back independently. Every harvest needs
	// both a discovery and a fresh sighting of that very plant.
	survey := map[c.SceneryID]c.Tick{}
	seen := map[c.SceneryID]c.Tick{}
	want := stock{"material.mushroom": 3, "material.herb": 3, "seed.flax": 4, "material.flax_fibre": 3, "seed.wheat": 4, "material.wheat": 3}
	debits := stock{}
	var owner c.SceneryID
	var cmd c.ActionCommand
	var walks int
	var end c.Tick
	var frozen runtime.LabInputs
	for line := range strings.SplitSeq(log.String(), "\n") {
		switch {
		case strings.HasPrefix(line, "survey "), strings.HasPrefix(line, "sighting "):
			var phase string
			var tick c.Tick
			var id c.SceneryID
			if _, err := fmt.Sscanf(line, "%s tick=%d owner=%s", &phase, &tick, &id); err != nil {
				t.Fatal(err)
			}
			if phase == "survey" {
				survey[id] = tick
			} else {
				seen[id] = tick
			}
		case strings.HasPrefix(line, "{"):
			entry, err := c.Decode[c.LabCommand]([]byte(line))
			if err != nil {
				t.Fatal(err)
			}
			frozen.Commands = append(frozen.Commands, entry)
			cmd = entry.Command
			if cmd.CreatureID != islandWalker || owner != "" {
				t.Fatal("wrong actor or missing debit", entry)
			}
			switch a := cmd.Action; {
			case a.MoveToParams != nil:
				walks++
				continue
			case a.GatherParams != nil && a.GatherParams.SceneryID != nil:
				owner = *a.GatherParams.SceneryID
			case a.ClearParams != nil:
				owner = a.ClearParams.SceneryID
			default:
				t.Fatal("unexpected action", entry)
			}
			if survey[owner] == 0 || survey[owner] >= entry.SubmitTick || seen[owner] != entry.SubmitTick-1 || seen[owner] != cmd.ObservedTick {
				t.Fatal("harvest without sighting", entry)
			}
		case strings.HasPrefix(line, "debit "):
			var id c.SceneryID
			var item c.Slug
			var qty int64
			if _, err := fmt.Sscanf(line, "debit owner=%s item=%s quantity=%d", &id, &item, &qty); err != nil {
				t.Fatal(err)
			}
			if id != owner || debits[item] != 0 || qty != want[item] || qty == 0 {
				t.Fatal("wrong plant, duplicate or incorrect debit", line)
			}
			if g := cmd.Action.GatherParams; g != nil && (g.ItemType == nil || *g.ItemType != item) {
				t.Fatal("wrong gather product", line)
			}
			debits[item], owner = qty, ""
		case strings.HasPrefix(line, "verified "):
			if _, err := fmt.Sscanf(line, "verified end=%d", &end); err != nil {
				t.Fatal(err)
			}
		}
	}
	if walks != 4 || owner != "" || len(survey) != 4 || !maps.Equal(debits, want) || end == 0 || end >= 6_480_000 || !strings.Contains(log.String(), "resume=true checkpoint=") {
		t.Fatalf("incomplete walk or replay:\n%s", log.String())
	}

	// Cold replay of the decoded command log supplements the mid-gather
	// checkpoint replay in trip.prove. Compare every event from tick zero.
	d, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	_, err = runtime.RunLabWithInputs(d, end, vegetationNow, frozen, func(s *world.State, events []c.WorldEvent) error {
		for _, e := range events {
			if err := digestEvent(h, e); err != nil {
				return err
			}
		}
		if s.Tick == end {
			hash, err := s.Hash()
			if err != nil {
				return err
			}
			if !strings.Contains(log.String(), fmt.Sprintf("events=%x\n", h.Sum(nil))) || !strings.Contains(log.String(), fmt.Sprintf("cursor=%d hash=%s ", s.DurableCursor(), hash)) {
				t.Fatal("cold replay differs from audited walk")
			}
			items := carried(s.Entity(islandWalker))
			for item, n := range want {
				if items[item] != n {
					t.Errorf("missing %s in final inventory %v", item, items)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The small World Lab plot has both products on one fruiting plant.
// A correct inventory alone must not pass with a missing sighting, an
// unmeasured harvest or an inconsistent reading from the cleared owner.
func TestCropAudit(t *testing.T) {
	d, in, err := harvestTrial("seed.flax", "eligible")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, want string }{
		{"control", ""},
		{"stale", "wrong observation tick"},
		{"skipped", "no pre-command sighting"},
		{"no receipts", "crop debits=0 inventory credits=1"},
		{"wrong owner balance", "does not match material.flax_fibre"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := trip{data: d, actor: "ent_gardener", crops: map[c.CommandID]c.Slug{}}
			tr.inputs.MeasureTransfers = tc.name != "no receipts"
			tr.crop(1, in.Commands[0].Command.Action, "seed.flax", 4)
			clear := c.Tick(101)
			if tc.name == "skipped" {
				clear = 22 // the gather completes on tick 21
			}
			tr.crop(clear, c.ActionParams{ClearParams: &c.ClearParams{SceneryID: harvestID}}, "material.flax_fibre", 3)
			if tc.name == "stale" {
				tr.inputs.Commands[1].Command.ObservedTick--
			}
			a := audit{trip: &tr, log: io.Discard}
			_, err := runtime.RunLabWithInputs(d, 140, vegetationNow, tr.inputs, func(s *world.State, events []c.WorldEvent) error {
				if tc.name == "wrong owner balance" && s.Tick == clear {
					a.crop.live.m++
				}
				return a.visit(s, events)
			})
			if tc.want == "" {
				if err != nil || a.next != 2 {
					t.Fatal("control", a.next, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
}
