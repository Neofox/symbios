package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestW6WorkshopAudit(t *testing.T) {
	seed := c.LabTraceSelection{Species: "flora.wheat", Support: c.BlockPos{X: 258, Y: 17, Z: 272}, CohortTick: 30, Ordinal: 3}
	crop := workshopCrop{Origin: seed, Seed: seed, Watered: 60}
	remap := seed
	remap.Ordinal = 2
	target := remap
	target.Ordinal = 5
	crop.follow(world.SeedTransfer{Source: remap, Target: target, Count: 2, Cause: "remap"})
	if crop.Seed.Ordinal != 6 {
		t.Fatal(crop)
	}
	crop.follow(world.SeedTransfer{Source: crop.Seed, Owner: "scn_000052", Count: 1, Cause: "germination"})
	if crop.Owner != "scn_000052" {
		t.Fatal(crop)
	}
	crop.Harvest = "scn_000052"
	crop.Cleared = 12000
	crop.Stage = "mature"
	if !crop.paid() {
		t.Fatal("rejected paid crop")
	}
	crop.Harvest = "scn_000041"
	audit := workshopAudit{}
	audit.Crops = []workshopCrop{crop}
	if audit.finish() == nil {
		t.Fatal("accepted wild grain")
	}
	if !strings.Contains(audit.finish().Error(), "owner") {
		t.Fatal(audit.finish())
	}
	changes := []c.InventoryChangedEvent{
		{EntityID: islandWalker, ItemType: "material.glue", Delta: -1, QuantityAfter: 0},
		{EntityID: islandWalker, ItemType: "block.stone_wall", Delta: 1, QuantityAfter: 1},
	}
	price := stock{"material.glue": -1, "block.stone_wall": 1}
	opening := stock{"material.glue": 1}
	after, err := workshopPayment(opening, price, changes)
	if err != nil || after["block.stone_wall"] != 1 {
		t.Fatal(err, after)
	}
	if _, err := workshopPayment(opening, price, changes[1:]); err == nil {
		t.Fatal("deleted debit")
	}
	if _, err := workshopPayment(opening, price, append(changes, changes[1])); err == nil {
		t.Fatal("repeated credit")
	}
	second := slices.Clone(changes)
	second[0].QuantityAfter = -1
	second[1].QuantityAfter = 2
	if _, err := workshopPayment(after, price, second); err == nil {
		t.Fatal("reused glue")
	}
	job := c.StationJob{RecipeID: "recipe.brick_plank", LoadCommandID: "cmd_workload", LoadedTick: 40, DueTick: 640, State: "ready"}
	pickup := c.StationJobChangedEvent{RecipeID: job.RecipeID, StationEntityID: "ent_000002", LoadCommandID: job.LoadCommandID, Transition: "collected"}
	if !matchesBatch(job, pickup, 651) {
		t.Fatal("valid collection")
	}
	pickup.LoadCommandID = "cmd_workload2"
	if matchesBatch(job, pickup, 651) {
		t.Fatal("wrong load")
	}
	audit.Jobs = map[c.EntityID]c.StationJob{"ent_000002": job}
	audit.Facts = map[string]int64{}
	for _, tick := range []c.Tick{40, 640, 641} {
		audit.overlap(tick, c.ActionKindDig)
	}
	if audit.Facts["kiln_work"] > 0 {
		t.Fatal("credited work outside processing")
	}
	audit.overlap(639, c.ActionKindWait)
	if audit.Facts["kiln_work"] > 0 {
		t.Fatal("credited waiting")
	}
	audit.overlap(639, c.ActionKindDig)
	if audit.Facts["kiln_work"] != 1 {
		t.Fatal("missed busy-time overlap")
	}
}

func TestW6Window(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prefix.jsonl")
	inputs := workshopSmokeInputs(t)
	var raw bytes.Buffer
	for _, entry := range inputs.Commands {
		b, err := c.Encode(entry)
		if err != nil {
			t.Fatal(err)
		}
		raw.Write(b)
		raw.WriteByte('\n')
	}
	if err := os.WriteFile(path, raw.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "trip")
	args := []string{"workshop", "-seed", "20261207", "-commands", path, "-out", out}
	if err := run(args, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run(args, io.Discard); err == nil {
		t.Fatal("overwrote trial")
	}
	read, err := readWorkshop(out)
	if err != nil {
		t.Fatal(err)
	}
	if read.ticks[1] != 5429 || read.end != 5481 {
		t.Fatal(read.ticks)
	}
	suffixDigest := read.windows[2].events
	resumedDigest, err := read.resume(2)
	if err != nil {
		t.Fatal(err)
	}
	if resumedDigest != suffixDigest {
		t.Fatal(resumedDigest)
	}
	verify := []string{"verify-workshop", "-out", out}
	var log bytes.Buffer
	if err := run(append(verify, "-window", "1"), &log); err != nil || !strings.Contains(log.String(), "partial") {
		t.Fatal(err, log.String())
	}
	if err := run(verify, io.Discard); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatal("short prefix passed or failed before acceptance", err)
	}
	last := &read.in.Commands[len(read.in.Commands)-1].Command
	last.ExpiresAtTick++
	if _, err := read.resume(1); err == nil {
		t.Fatal("changed future command")
	}
	last.ExpiresAtTick--
	read.windows[2].hash = read.windows[0].hash
	if _, err := read.resume(2); err == nil {
		t.Fatal("changed closing hash")
	}
	for _, name := range []string{"events.jsonl", "commands.jsonl", "windows.csv", checkpointName(5429), checkpointName(5481), "lineage.csv", "transfers.csv", "observations.jsonl"} {
		p := filepath.Join(out, name)
		original, err := os.ReadFile(p)
		if err != nil || len(original) == 0 {
			t.Fatal(p, err)
		}
		if err := os.Truncate(p, int64(len(original)-1)); err != nil {
			t.Fatal(err)
		}
		if err := run(append(verify, "-window", "2"), io.Discard); err == nil {
			t.Fatalf("truncated %s", name)
		}
		if err := os.WriteFile(p, original, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// The geology walk gathers the ingredients on the installed island, then
// deliberately clears a wild wheat plant. It is a valid geology control,
// but the last three units must never be counted as planted grain.
func TestWorkshopWildCrop(t *testing.T) {
	d, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if err := cropTrip(d, 6480000, &log); err != nil {
		t.Fatal(err)
	}
	r := workshopRun{data: d}
	r.in.MeasureTransfers = true
	for line := range strings.SplitSeq(log.String(), "\n") {
		if !strings.HasPrefix(line, "{") {
			continue
		}
		cmd, err := c.Decode[c.LabCommand]([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		cmd.Command.ObservedTick = cmd.SubmitTick - 1
		r.in.Commands = append(r.in.Commands, cmd)
	}
	a := workshopAudit{run: &r}
	_, err = runtime.RunLabWithInputs(d, 2100, vegetationNow, r.in, a.visit)
	if err == nil || !strings.Contains(err.Error(), "wild crop owner") || a.WildFibre != 3 || a.Stock["seed.wheat"] != 4 || a.Stock["seed.flax"] != 4 || a.Stock["material.herb"] != 3 || a.Stock["material.mushroom"] != 3 {
		t.Fatal(err, a.Stock)
	}
}

func TestWorkshopPaidUses(t *testing.T) {
	var a workshopAudit
	a.Facts = map[string]int64{"recipe.glued_stool": 1, "sap": 2, "night_torch": 1}
	if a.verdicts()[11].ok {
		t.Fatal("unused glued stool")
	}
	a.Facts["recipe.stool"] = 1
	a.Facts["recipe.workbench"] = 1
	a.Facts["recipe.knife"] = 1
	a.Facts["rest"] = 1
	if a.verdicts()[0].ok {
		t.Fatal("rest was not linked to the bench stool")
	}
}

// Each strengthened chain needs its measured fact, not just its recipes.
func TestWorkshopMeasuredChains(t *testing.T) {
	for _, tc := range []struct {
		chain    int
		facts    map[string]int64
		measured string
	}{
		{2, map[string]int64{"recipe.wet_clay": 4, "recipe.fire_brick": 4, "recipe.brick_wall": 1, "build.block.brick_wall": 1}, "fired_wall"},
		{5, map[string]int64{"charcoal_window": 1}, "indoor_daylight"},
		{7, map[string]int64{"recipe.thatch_roof": 1, "sheltered": 1}, "roof_rain"},
	} {
		a := workshopAudit{}
		a.Facts = tc.facts
		if a.verdicts()[tc.chain-1].ok {
			t.Errorf("chain %d passed without %s", tc.chain, tc.measured)
		}
		a.Facts[tc.measured] = 1
		if !a.verdicts()[tc.chain-1].ok {
			t.Errorf("chain %d failed with %s", tc.chain, tc.measured)
		}
	}
	for _, kind := range []c.ActionParams{
		{MoveToParams: &c.MoveToParams{}}, {RestParams: &c.RestParams{}}, {SleepParams: &c.SleepParams{}},
		{WaitParams: &c.WaitParams{}}, {InspectParams: &c.InspectParams{}},
	} {
		if isWork(kind) {
			t.Errorf("%s counted as work", kind.Kind())
		}
	}
	if !isWork(c.ActionParams{CraftParams: &c.CraftParams{}}) {
		t.Error("craft is work")
	}
}
