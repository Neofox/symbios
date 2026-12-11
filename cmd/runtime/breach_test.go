package main

import (
	"encoding/json/v2"
	"log/slog"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/blocks/blockstest"
	"symbios/internal/runtime"
)

const breachScript = "../../scripts/examples/breach.json"

// restTicks is Task 8's rest: 120 water steps of 5 ticks with no flow event.
const restTicks = 120 * 5

// breachEndBodies is the liquid law 2 end state for G2 on the island
// (TestBreachOpensAWaterfall's log; the Task 5 weather report), every body but
// the sea, with the pond at G3's breached 370 mm: wb_lake back at 5875 mm
// with 9 falls and 187 L short of the export, and the dug cell its own body
// wb_f000006, fed by the lake and falling into wb_river_03.
const breachEndBodies = `[
{"id":"wb_f000006","kind":"pool","anchor":{"x":419,"y":26,"z":202},"levelMm":5376,"volumeLiters":94,"falls":[{"at":{"x":419,"y":26,"z":202},"to":"wb_river_03"}]},
{"id":"wb_lake","kind":"pool","anchor":{"x":348,"y":25,"z":154},"levelMm":5875,"volumeLiters":750188,"falls":[{"at":{"x":418,"y":27,"z":202},"to":"wb_f000006"},{"at":{"x":418,"y":27,"z":203},"to":"wb_river_03"},{"at":{"x":419,"y":27,"z":203},"to":"wb_f000006"},{"at":{"x":419,"y":27,"z":203},"to":"wb_river_03"},{"at":{"x":417,"y":27,"z":204},"to":"wb_river_03"},{"at":{"x":417,"y":27,"z":205},"to":"wb_river_03"},{"at":{"x":417,"y":27,"z":206},"to":"wb_river_03"},{"at":{"x":416,"y":27,"z":207},"to":"wb_river_03"},{"at":{"x":417,"y":27,"z":207},"to":"wb_river_03"}]},
{"id":"wb_pond","kind":"pool","anchor":{"x":274,"y":16,"z":266},"levelMm":370,"volumeLiters":6750,"falls":[]},
{"id":"wb_river_02","kind":"pool","anchor":{"x":444,"y":17,"z":222},"levelMm":875,"volumeLiters":21750,"falls":[{"at":{"x":461,"y":17,"z":234},"to":"wb_sea"},{"at":{"x":461,"y":17,"z":235},"to":"wb_sea"},{"at":{"x":461,"y":17,"z":236},"to":"wb_sea"},{"at":{"x":460,"y":17,"z":237},"to":"wb_sea"},{"at":{"x":461,"y":17,"z":237},"to":"wb_sea"},{"at":{"x":459,"y":17,"z":238},"to":"wb_sea"},{"at":{"x":458,"y":17,"z":239},"to":"wb_sea"},{"at":{"x":459,"y":17,"z":239},"to":"wb_sea"},{"at":{"x":457,"y":17,"z":240},"to":"wb_sea"},{"at":{"x":456,"y":17,"z":241},"to":"wb_sea"},{"at":{"x":457,"y":17,"z":241},"to":"wb_sea"}]},
{"id":"wb_river_03","kind":"pool","anchor":{"x":420,"y":18,"z":202},"levelMm":1375,"volumeLiters":25875,"falls":[{"at":{"x":444,"y":18,"z":221},"to":"wb_river_02"},{"at":{"x":445,"y":18,"z":221},"to":"wb_river_02"},{"at":{"x":443,"y":18,"z":222},"to":"wb_river_02"},{"at":{"x":442,"y":18,"z":223},"to":"wb_river_02"},{"at":{"x":443,"y":18,"z":223},"to":"wb_river_02"},{"at":{"x":441,"y":18,"z":224},"to":"wb_river_02"},{"at":{"x":441,"y":18,"z":225},"to":"wb_river_02"},{"at":{"x":441,"y":18,"z":226},"to":"wb_river_02"},{"at":{"x":440,"y":18,"z":227},"to":"wb_river_02"},{"at":{"x":441,"y":18,"z":227},"to":"wb_river_02"}]},
{"id":"wb_river_13","kind":"pool","anchor":{"x":268,"y":28,"z":114},"levelMm":6375,"volumeLiters":10125,"falls":[{"at":{"x":275,"y":28,"z":124},"to":"wb_lake"},{"at":{"x":274,"y":28,"z":125},"to":"wb_lake"},{"at":{"x":275,"y":28,"z":125},"to":"wb_lake"},{"at":{"x":273,"y":28,"z":126},"to":"wb_lake"},{"at":{"x":273,"y":28,"z":127},"to":"wb_lake"}]},
{"id":"wb_river_16","kind":"spring","anchor":{"x":260,"y":31,"z":110},"levelMm":7875,"inflowLitersPerTick":40,"falls":[{"at":{"x":268,"y":31,"z":113},"to":"wb_river_13"},{"at":{"x":269,"y":31,"z":113},"to":"wb_river_13"},{"at":{"x":267,"y":31,"z":114},"to":"wb_river_13"},{"at":{"x":266,"y":31,"z":115},"to":"wb_river_13"},{"at":{"x":267,"y":31,"z":115},"to":"wb_river_13"},{"at":{"x":265,"y":31,"z":116},"to":"wb_river_13"},{"at":{"x":262,"y":31,"z":117},"to":"wb_river_13"},{"at":{"x":263,"y":31,"z":117},"to":"wb_river_13"},{"at":{"x":264,"y":31,"z":117},"to":"wb_river_13"},{"at":{"x":265,"y":31,"z":117},"to":"wb_river_13"},{"at":{"x":261,"y":31,"z":118},"to":"wb_river_13"},{"at":{"x":260,"y":31,"z":119},"to":"wb_river_13"},{"at":{"x":261,"y":31,"z":119},"to":"wb_river_13"}]}
]`

// TestBreachScriptCompletes (plan 5, Task 12): scripts/examples/breach.json
// runs on the installed island under productionSystems(). It breaches the
// pond (G3: dig the bank from the pond) and then the lake (G2: dig the
// pond_bed under the lake's edge from (419,27,201)). Every command
// completes; the pond ends at 370 mm over 73 cells; a flow event shows the
// lake's new fall and the lake at 5500 mm or less; the island comes to rest
// on the recorded end state; and the snapshot names the download.
func TestBreachScriptCompletes(t *testing.T) {
	cmds, err := loadCommands(breachScript)
	if err != nil {
		t.Fatal(err)
	}
	data, err := runtime.LoadWorld(blockstest.LegacyIslandDir(t), "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	log := runtime.NewMemoryEventLog()
	r, err := runtime.New(runtime.Config{Logger: slog.New(slog.DiscardHandler)}, data, productionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	start, err := r.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	script := runtime.NewCommandScript(cmds)
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	newFall := contracts.WaterFall{At: contracts.BlockPos{X: 419, Y: 26, Z: 202}, To: "wb_river_03"}
	var (
		cursor          contracts.EventSeq
		flows           int
		firstFlow       contracts.Tick
		lastFlow        contracts.Tick
		longestGap      contracts.Tick
		breachGap       contracts.Tick
		sawFall, sawLow bool
		lowest          = int64(5875)
	)
	ticks := 0
	for ; ticks < 30_000; ticks++ {
		if script.Done() && flows > 0 && sawLow && int(r.Snapshot().Tick-lastFlow) >= restTicks {
			break
		}
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		events, _, err := log.After(t.Context(), "wld_island", contracts.EventCursor(cursor), 1_000_000)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			cursor = e.Seq
			p := e.Payload.BlocksChangedEvent
			if p == nil || p.Cause != contracts.BlockChangeCauseFlow {
				continue
			}
			if flows == 0 {
				firstFlow = e.Tick
			} else {
				gap := e.Tick - lastFlow
				longestGap = max(longestGap, gap)
				if sawFall {
					breachGap = max(breachGap, gap)
				}
			}
			flows++
			lastFlow = e.Tick
			for _, b := range p.Water.Bodies {
				if b.ID != "wb_lake" {
					continue
				}
				sawFall = sawFall || slices.Contains(b.Falls, newFall)
				if sawFall && b.LevelMm <= 5500 {
					sawLow = true
				}
				lowest = min(lowest, b.LevelMm)
			}
		}
	}
	if !script.Done() || len(script.Stopped()) != 0 {
		t.Fatalf("after %d ticks: done %v, stopped %+v", ticks, script.Done(), script.Stopped())
	}
	for _, c := range cmds {
		if o, _ := r.Outcome(c.CommandID); o.Status != contracts.ActionStatusCompleted {
			t.Fatalf("%s (%s): %+v", c.CommandID, c.Action.Kind(), o)
		}
	}
	if flows == 0 || !sawFall || !sawLow {
		t.Fatalf("%d flow events; the new fall seen %v; the lake at 5500 mm or less %v (lowest %d)", flows, sawFall, sawLow, lowest)
	}
	if rest := int(r.Snapshot().Tick - lastFlow); rest < restTicks {
		t.Fatalf("not at rest after %d ticks: the last flow event was at tick %d", ticks, lastFlow)
	}
	// The live check calls the island at rest after 5 s with no flow event
	// (200 ticks at time scale 4), once the script is done: no gap after the
	// lake's breach may come near it.
	if breachGap >= 200 {
		t.Fatalf("a gap of %d ticks between flow events after the lake's breach", breachGap)
	}
	t.Logf("%d ticks; %d flow events, ticks %d..%d, longest gap %d ticks (%d after the lake's breach); lake lowest %d mm",
		ticks, flows, firstFlow, lastFlow, longestGap, breachGap, lowest)

	full, err := r.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	if snap := r.Snapshot(); snap.Blocks.Fingerprint != full.Fingerprint {
		t.Fatalf("snapshot fingerprint %s, download %s", snap.Blocks.Fingerprint, full.Fingerprint)
	}
	var want []contracts.WaterBody
	if err := json.Unmarshal([]byte(breachEndBodies), &want); err != nil {
		t.Fatal(err)
	}
	var got []contracts.WaterBody
	for _, b := range full.Water {
		if b.Kind == contracts.WaterBodyKindSea {
			if i := slices.IndexFunc(start.Water, func(s contracts.WaterBody) bool { return s.ID == b.ID }); i < 0 || jsonString(t, start.Water[i]) != jsonString(t, b) {
				t.Fatalf("the sea changed: %s", jsonString(t, b))
			}
			continue
		}
		got = append(got, b)
	}
	if jsonString(t, got) != jsonString(t, want) {
		for _, b := range got {
			t.Logf("end: %s", jsonString(t, b))
		}
		t.Fatal("the bodies at rest differ from the liquid law 2 end state")
	}
	if n := cellsOf(t, full, contracts.BlockPos{X: 274, Y: 16, Z: 266}); n != 73 {
		t.Fatalf("wb_pond holds %d cells, want 73", n)
	}
}

func jsonString(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// cellsOf counts the face-connected cells of the anchor's material from
// anchor in w's chunks.
func cellsOf(t *testing.T, w contracts.BlockWorld, anchor contracts.BlockPos) int {
	t.Helper()
	size := w.Volume.Size
	nx, nz := int(size.X)/blocks.ChunkSize, int(size.Z)/blocks.ChunkSize
	chunks := map[int64]contracts.BlockChunk{}
	for _, c := range w.Chunks {
		chunks[c.I] = c
	}
	decoded := map[int64][]uint16{}
	at := func(p contracts.BlockPos) uint16 {
		if p.X < 0 || p.Y < 0 || p.Z < 0 || p.X >= size.X || p.Y >= size.Y || p.Z >= size.Z {
			return 0
		}
		i := int64(int(p.X>>4) + nx*(int(p.Z>>4)+nz*int(p.Y>>4)))
		cells, ok := decoded[i]
		if !ok {
			if c, present := chunks[i]; present {
				var err error
				if cells, err = blocks.DecodeRuns(c.Data, len(w.Materials)); err != nil {
					t.Fatal(err)
				}
			}
			decoded[i] = cells
		}
		if cells == nil {
			return 0
		}
		return cells[blocks.CellIndex(int(p.X&15), int(p.Y&15), int(p.Z&15))]
	}
	m := at(anchor)
	if m == 0 {
		t.Fatalf("the anchor %+v is air", anchor)
	}
	seen := map[contracts.BlockPos]bool{anchor: true}
	queue := []contracts.BlockPos{anchor}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, d := range [6][3]int64{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
			q := contracts.BlockPos{X: p.X + d[0], Y: p.Y + d[1], Z: p.Z + d[2]}
			if !seen[q] && at(q) == m {
				seen[q] = true
				queue = append(queue, q)
			}
		}
	}
	return len(seen)
}
