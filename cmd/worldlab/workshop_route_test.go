package main

import (
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const routeDir = "docs/superpowers/evidence/2026-12-15-w6/"

func frozenRoute(t *testing.T) []c.LabCommand {
	t.Helper()
	f, err := os.Open(labPath(routeDir + "commands.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	commands, err := workshopCommands(f)
	if err != nil {
		t.Fatal(err)
	}
	return commands
}

// The index is a quick link check against the committed input. Only
// verify-workshop proves transfers, owners and checkpoint replay.
func TestW6RouteCoverage(t *testing.T) {
	commands := frozenRoute(t)
	file, err := os.Open(labPath(routeDir + "chains.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	table, err := csv.NewReader(file).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := "chain observed command submitted completed seqFirst seqLast plantedOwner origin slots capacity kind recipe station load created owner delta paidBy lightPermille daylight"
	if len(table) != len(commands)+1 || !slices.Equal(table[0], strings.Fields(want)) {
		t.Fatal("route index length or columns")
	}
	rows := table[1:]
	number := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Check the three recruit IDs against the sow-to-clear records.
	// Holding their owner column fixed catches a substituted wild clear.
	byID := map[string]c.LabCommand{}
	for _, e := range commands {
		byID[string(e.Command.CommandID)] = e
	}
	check := func(rows [][]string) (map[int]bool, int) {
		verdicts := map[int]bool{}
		owners := map[c.SceneryID]bool{}
		for _, row := range rows {
			n := number(row[0])
			entry, ok := byID[row[2]]
			a := entry.Command.Action
			if !ok || n < 1 || n > 14 || int(entry.SubmitTick) != number(row[3]) || a.Kind() != row[11] || number(row[4]) <= number(row[3]) || number(row[6]) < number(row[5]) {
				return nil, 0
			}
			if prev, ok := verdicts[n]; ok && !prev {
				return nil, 0
			}
			verdicts[n] = row[1] == "true"
			if row[7] != "" {
				p := a.ClearParams
				species := map[int]string{8: "flora.flax", 10: "flora.wheat"}[n]
				if p == nil || row[7] != string(p.SceneryID) || row[7] != row[16] || owners[p.SceneryID] || species == "" || !strings.Contains(row[8], species) {
					return nil, 0
				}
				owners[p.SceneryID] = true
			}
		}
		if len(owners) != 3 {
			return nil, 0
		}
		passed := 0
		for _, v := range verdicts {
			if v {
				passed++
			}
		}
		return verdicts, passed
	}
	verdicts, passed := check(rows)
	if len(verdicts) != 14 || passed != 14 {
		t.Fatal(verdicts)
	}

	var lastWildTick, peakSlotsBeforeBag, peakSlots int
	var wild, crop string
	var less [][]string
	capacity := 16
	wildItems := map[c.Slug]bool{}
	for i, row := range rows {
		entry := commands[i]
		a := entry.Command.Action
		if string(entry.Command.CommandID) != row[2] {
			t.Fatal("missing or out-of-order command", row)
		}
		if p := a.CraftParams; p != nil {
			if string(p.RecipeID) != row[12] {
				t.Fatal("wrong recipe", row)
			}
			if p.RecipeID == "recipe.bag" {
				capacity = 24
			}
		}
		if number(row[10]) != capacity {
			t.Fatal("wrong capacity", row)
		}
		if row[0] != "14" {
			less = append(less, row)
		}
		if row[7] != "" {
			crop = row[2]
		}
		if row[8] == "wild" {
			lastWildTick = max(lastWildTick, number(row[4]))
			if a.ClearParams != nil {
				wild = row[2]
			}
			if p := a.GatherParams; p != nil && p.ItemType != nil {
				wildItems[*p.ItemType] = true
			}
		}
		if capacity == 16 {
			peakSlotsBeforeBag = max(peakSlotsBeforeBag, number(row[9]))
		}
		peakSlots = max(peakSlots, number(row[9]))
	}
	for _, item := range []c.Slug{"material.mushroom", "material.herb", "seed.flax", "seed.wheat"} {
		if !wildItems[item] {
			t.Fatal("missing wild", item)
		}
	}
	if lastWildTick >= 864000 || peakSlotsBeforeBag > 16 {
		t.Fatal(lastWildTick, peakSlotsBeforeBag)
	}
	if peakSlots <= 16 || wild == "" || crop == "" {
		t.Fatal(peakSlots, wild, crop)
	}
	if _, n := check(less); n == 14 {
		t.Fatal("missing chain passed")
	}
	changed := byID[crop]
	changed.Command.Action = byID[wild].Command.Action
	byID[crop] = changed
	if _, n := check(rows); n == 14 {
		t.Fatal("wild harvest passed")
	}
}

func TestW6Survey(t *testing.T) {
	if err := runWorkshop([]string{"workshop", "-survey", "-seed", "20261207", "-commands", "input", "-out", t.TempDir()}, io.Discard); err == nil || !strings.Contains(err.Error(), "no command file") {
		t.Fatal(err)
	}
	d, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	if err := surveyWorkshop(d, 1, io.Discard); err == nil {
		t.Fatal("wrong seed")
	}
	// Exercise the real scout up to the garden without a multi-day run.
	limit := &routePrefix{want: frozenRoute(t)[:32]}
	if err := surveyWorkshop(d, workshopSeed, limit); !errors.Is(err, io.ErrShortWrite) || len(limit.want) != 0 {
		t.Fatal(err, len(limit.want))
	}
}

type routePrefix struct{ want []c.LabCommand }

func (w *routePrefix) Write(b []byte) (int, error) {
	if len(w.want) == 0 {
		return 0, nil
	}
	raw, err := c.Encode(w.want[0])
	if err != nil {
		return 0, err
	}
	if string(b) != string(raw)+"\n" {
		return 0, fmt.Errorf("wrong survey command %s", b)
	}
	w.want = w.want[1:]
	return len(b), nil
}

// Fork the opening just before the first charcoal pickup. The two hand
// crafts below fill the last two slots without spending the final log.
// Split that log into an existing stack to free one slot for the retry.
func TestW6BlockedPickup(t *testing.T) {
	entries := frozenRoute(t)
	index := slices.IndexFunc(entries, func(entry c.LabCommand) bool {
		p := entry.Command.Action.CraftParams
		return p != nil && p.RecipeID == "recipe.charcoal_twig" && p.CollectLoadID != nil
	})
	if index < 1 {
		t.Fatal("missing charcoal pickup")
	}
	d, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	in := runtime.LabInputs{Commands: slices.Clone(entries[:index])}
	pick := entries[index]
	station := *pick.Command.Action.CraftParams.StationEntityID
	start := pick.SubmitTick
	add := func(tick c.Tick, p c.ActionParams) c.CommandID {
		actorCommandAt(&in, d.Manifest.WorldID, islandWalker, tick, p)
		cmd := &in.Commands[len(in.Commands)-1].Command
		cmd.ObservedTick--
		return cmd.CommandID
	}
	add(start, craftItem("recipe.thatch"))
	add(start+21, craftItem("recipe.cobble"))
	blocked := add(start+42, pick.Command.Action)
	add(start+43, craftItem("recipe.plank"))
	retry := add(start+64, pick.Command.Action)
	end := start + 74
	cp := new(runtime.LabCheckpoint)
	in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{start + 41: cp}
	replay := func() string {
		h := sha256.New()
		var hash string
		_, err := runtime.RunLabWithInputs(d, end, vegetationNow, in, func(s *world.State, events []c.WorldEvent) error {
			if s.Tick <= start+41 {
				return nil
			}
			for _, e := range events {
				if err := digestEvent(h, e); err != nil {
					return err
				}
			}
			job := s.Entity(station).Job
			switch s.Tick {
			case start + 42:
				outcome, ok := s.Commands.Outcome(blocked)
				if !ok || outcome.Status != "rejected" || outcome.ReasonCode == nil || *outcome.ReasonCode != "inventory_full" || job == nil || job.State != "ready" || job.LoadCommandID != *pick.Command.Action.CraftParams.CollectLoadID {
					t.Fatalf("blocked %v, station %v", outcome, job)
				}
			case end:
				outcome, ok := s.Commands.Outcome(retry)
				if !ok || outcome.Status != "completed" || job != nil || carried(s.Entity(islandWalker))["material.charcoal"] != 1 {
					t.Fatalf("retry %v, station %v", outcome, job)
				}
				state, err := s.Hash()
				if err != nil {
					return err
				}
				hash = fmt.Sprintf("%s %d %x", state, s.DurableCursor(), h.Sum(nil))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return hash
	}
	cold := replay()
	in.Checkpoints = nil
	in.Resume = cp
	if cold == "" || cold != replay() {
		t.Fatal("blocked pickup replay mismatch")
	}
	t.Logf("before refusal %d, blocked %d, retry completes %d, hash cursor events %s", start+41, start+42, end, cold)
}
