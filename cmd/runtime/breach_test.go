package main

import (
	"encoding/json/v2"
	"log/slog"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
)

const breachScript = "../../scripts/examples/breach.json"

// restTicks is Task 8's rest: 120 water steps of 5 ticks with no flow event.
const restTicks = 120 * 5

// The installed laws leave the pond at 2622 mm over 229 cells, its dug bank
// included, and most spilling pools a litre or so short of their export
// volume. Six (brook 4, creek 7, rills b 2, b 3, d 2 and w 2) end full: soil
// law 6's first baseflow tops each up by a litre. The lake took wb_river_11 through the dug cell and drained to
// 5458 mm; at rest it is back at 5625 mm and spills into wb_f000010, the
// river's cells and the dug cell split off again, which falls into
// wb_river_08. wb_f000001 is the pool the drain formed at (456, 23, 153).
const breachEndBodies = `[
{"id":"wb_brook_02","kind":"pool","anchor":{"x":292,"y":17,"z":398},"levelMm":625,"volumeLiters":999,"falls":[{"at":{"x":292,"y":17,"z":413},"to":"wb_sea"},{"at":{"x":293,"y":17,"z":413},"to":"wb_sea"}]},
{"id":"wb_brook_04","kind":"pool","anchor":{"x":282,"y":19,"z":380},"levelMm":1625,"volumeLiters":3250,"falls":[{"at":{"x":292,"y":19,"z":397},"to":"wb_brook_02"},{"at":{"x":293,"y":19,"z":397},"to":"wb_brook_02"}]},
{"id":"wb_brook_05","kind":"pool","anchor":{"x":288,"y":20,"z":276},"levelMm":2125,"volumeLiters":15874,"falls":[{"at":{"x":282,"y":20,"z":379},"to":"wb_brook_04"},{"at":{"x":283,"y":20,"z":379},"to":"wb_brook_04"},{"at":{"x":284,"y":20,"z":379},"to":"wb_brook_04"},{"at":{"x":285,"y":20,"z":379},"to":"wb_brook_04"}]},
{"id":"wb_creek_07","kind":"pool","anchor":{"x":114,"y":22,"z":302},"levelMm":3125,"volumeLiters":16000,"falls":[{"at":{"x":98,"y":22,"z":369},"to":"wb_sea"},{"at":{"x":99,"y":22,"z":369},"to":"wb_sea"},{"at":{"x":100,"y":22,"z":369},"to":"wb_sea"},{"at":{"x":101,"y":22,"z":369},"to":"wb_sea"},{"at":{"x":102,"y":22,"z":369},"to":"wb_sea"},{"at":{"x":103,"y":22,"z":369},"to":"wb_sea"}]},
{"id":"wb_creek_08","kind":"pool","anchor":{"x":128,"y":23,"z":278},"levelMm":3625,"volumeLiters":5249,"falls":[{"at":{"x":114,"y":23,"z":301},"to":"wb_creek_07"},{"at":{"x":115,"y":23,"z":301},"to":"wb_creek_07"},{"at":{"x":116,"y":23,"z":301},"to":"wb_creek_07"},{"at":{"x":117,"y":23,"z":301},"to":"wb_creek_07"}]},
{"id":"wb_creek_09","kind":"pool","anchor":{"x":128,"y":24,"z":246},"levelMm":4125,"volumeLiters":5999,"falls":[{"at":{"x":128,"y":24,"z":277},"to":"wb_creek_08"},{"at":{"x":129,"y":24,"z":277},"to":"wb_creek_08"},{"at":{"x":130,"y":24,"z":277},"to":"wb_creek_08"},{"at":{"x":131,"y":24,"z":277},"to":"wb_creek_08"},{"at":{"x":132,"y":24,"z":277},"to":"wb_creek_08"},{"at":{"x":133,"y":24,"z":277},"to":"wb_creek_08"}]},
{"id":"wb_creek_10","kind":"pool","anchor":{"x":124,"y":25,"z":242},"levelMm":4625,"volumeLiters":1249,"falls":[{"at":{"x":128,"y":25,"z":245},"to":"wb_creek_09"},{"at":{"x":129,"y":25,"z":245},"to":"wb_creek_09"},{"at":{"x":130,"y":25,"z":245},"to":"wb_creek_09"},{"at":{"x":131,"y":25,"z":245},"to":"wb_creek_09"},{"at":{"x":132,"y":25,"z":245},"to":"wb_creek_09"},{"at":{"x":133,"y":25,"z":245},"to":"wb_creek_09"}]},
{"id":"wb_creek_14","kind":"pool","anchor":{"x":120,"y":29,"z":226},"levelMm":6625,"volumeLiters":2499,"falls":[{"at":{"x":123,"y":29,"z":242},"to":"wb_creek_10"},{"at":{"x":123,"y":29,"z":243},"to":"wb_creek_10"},{"at":{"x":123,"y":29,"z":244},"to":"wb_creek_10"},{"at":{"x":123,"y":29,"z":245},"to":"wb_creek_10"}]},
{"id":"wb_creek_15","kind":"pool","anchor":{"x":120,"y":30,"z":210},"levelMm":7125,"volumeLiters":1999,"falls":[{"at":{"x":120,"y":30,"z":225},"to":"wb_creek_14"},{"at":{"x":121,"y":30,"z":225},"to":"wb_creek_14"},{"at":{"x":122,"y":30,"z":225},"to":"wb_creek_14"},{"at":{"x":123,"y":30,"z":225},"to":"wb_creek_14"}]},
{"id":"wb_creek_16","kind":"pool","anchor":{"x":108,"y":31,"z":172},"levelMm":7625,"volumeLiters":7999,"falls":[{"at":{"x":120,"y":31,"z":209},"to":"wb_creek_15"},{"at":{"x":121,"y":31,"z":209},"to":"wb_creek_15"},{"at":{"x":122,"y":31,"z":209},"to":"wb_creek_15"},{"at":{"x":123,"y":31,"z":209},"to":"wb_creek_15"}]},
{"id":"wb_f000001","kind":"pool","anchor":{"x":456,"y":23,"z":153},"levelMm":3624,"volumeLiters":1236,"falls":[{"at":{"x":462,"y":23,"z":146},"to":"wb_sea"},{"at":{"x":463,"y":23,"z":146},"to":"wb_sea"},{"at":{"x":463,"y":23,"z":147},"to":"wb_sea"},{"at":{"x":464,"y":23,"z":148},"to":"wb_sea"},{"at":{"x":465,"y":23,"z":148},"to":"wb_sea"},{"at":{"x":465,"y":23,"z":149},"to":"wb_sea"}]},
{"id":"wb_f000010","kind":"pool","anchor":{"x":396,"y":25,"z":166},"levelMm":5125,"volumeLiters":27031,"falls":[{"at":{"x":425,"y":26,"z":166},"to":"wb_river_08"},{"at":{"x":425,"y":26,"z":167},"to":"wb_river_08"},{"at":{"x":425,"y":26,"z":168},"to":"wb_river_08"},{"at":{"x":425,"y":26,"z":169},"to":"wb_river_08"},{"at":{"x":425,"y":26,"z":170},"to":"wb_river_08"},{"at":{"x":425,"y":26,"z":171},"to":"wb_river_08"}]},
{"id":"wb_inlet_07","kind":"pool","anchor":{"x":280,"y":22,"z":220},"levelMm":3123,"volumeLiters":2096,"falls":[{"at":{"x":288,"y":22,"z":245},"to":"wb_pond"},{"at":{"x":289,"y":22,"z":245},"to":"wb_pond"}]},
{"id":"wb_lake","kind":"pool","anchor":{"x":348,"y":25,"z":154},"levelMm":5625,"volumeLiters":595969,"falls":[{"at":{"x":393,"y":27,"z":166},"to":"wb_f000010"},{"at":{"x":393,"y":27,"z":167},"to":"wb_f000010"},{"at":{"x":392,"y":27,"z":168},"to":"wb_f000010"},{"at":{"x":393,"y":27,"z":169},"to":"wb_f000010"},{"at":{"x":393,"y":27,"z":170},"to":"wb_f000010"},{"at":{"x":393,"y":27,"z":171},"to":"wb_f000010"}]},
{"id":"wb_pond","kind":"pool","anchor":{"x":286,"y":20,"z":266},"levelMm":2622,"volumeLiters":13116,"falls":[{"at":{"x":288,"y":21,"z":275},"to":"wb_brook_05"},{"at":{"x":289,"y":21,"z":275},"to":"wb_brook_05"},{"at":{"x":290,"y":21,"z":275},"to":"wb_brook_05"},{"at":{"x":291,"y":21,"z":275},"to":"wb_brook_05"}]},
{"id":"wb_rill_a_02","kind":"pool","anchor":{"x":462,"y":17,"z":286},"levelMm":625,"volumeLiters":1999,"falls":[{"at":{"x":477,"y":17,"z":286},"to":"wb_sea"},{"at":{"x":477,"y":17,"z":287},"to":"wb_sea"},{"at":{"x":477,"y":17,"z":288},"to":"wb_sea"},{"at":{"x":477,"y":17,"z":289},"to":"wb_sea"}]},
{"id":"wb_rill_a_03","kind":"pool","anchor":{"x":446,"y":18,"z":286},"levelMm":1125,"volumeLiters":1999,"falls":[{"at":{"x":461,"y":18,"z":286},"to":"wb_rill_a_02"},{"at":{"x":461,"y":18,"z":287},"to":"wb_rill_a_02"},{"at":{"x":461,"y":18,"z":288},"to":"wb_rill_a_02"},{"at":{"x":461,"y":18,"z":289},"to":"wb_rill_a_02"}]},
{"id":"wb_rill_a_04","kind":"pool","anchor":{"x":424,"y":19,"z":280},"levelMm":1625,"volumeLiters":1874,"falls":[{"at":{"x":445,"y":19,"z":286},"to":"wb_rill_a_03"},{"at":{"x":445,"y":19,"z":287},"to":"wb_rill_a_03"},{"at":{"x":445,"y":19,"z":288},"to":"wb_rill_a_03"},{"at":{"x":445,"y":19,"z":289},"to":"wb_rill_a_03"}]},
{"id":"wb_rill_b_02","kind":"pool","anchor":{"x":452,"y":17,"z":314},"levelMm":625,"volumeLiters":2000,"falls":[{"at":{"x":467,"y":17,"z":314},"to":"wb_sea"},{"at":{"x":467,"y":17,"z":315},"to":"wb_sea"},{"at":{"x":467,"y":17,"z":316},"to":"wb_sea"},{"at":{"x":467,"y":17,"z":317},"to":"wb_sea"}]},
{"id":"wb_rill_b_03","kind":"pool","anchor":{"x":450,"y":18,"z":314},"levelMm":1125,"volumeLiters":1125,"falls":[{"at":{"x":451,"y":18,"z":314},"to":"wb_rill_b_02"},{"at":{"x":451,"y":18,"z":315},"to":"wb_rill_b_02"},{"at":{"x":451,"y":18,"z":316},"to":"wb_rill_b_02"},{"at":{"x":451,"y":18,"z":317},"to":"wb_rill_b_02"}]},
{"id":"wb_rill_b_04","kind":"pool","anchor":{"x":428,"y":19,"z":324},"levelMm":1625,"volumeLiters":999,"falls":[{"at":{"x":443,"y":19,"z":324},"to":"wb_rill_b_03"},{"at":{"x":443,"y":19,"z":325},"to":"wb_rill_b_03"}]},
{"id":"wb_rill_c_02","kind":"pool","anchor":{"x":270,"y":17,"z":396},"levelMm":625,"volumeLiters":1749,"falls":[{"at":{"x":276,"y":17,"z":417},"to":"wb_sea"},{"at":{"x":277,"y":17,"z":417},"to":"wb_sea"}]},
{"id":"wb_rill_c_04","kind":"pool","anchor":{"x":270,"y":19,"z":380},"levelMm":1625,"volumeLiters":999,"falls":[{"at":{"x":270,"y":19,"z":395},"to":"wb_rill_c_02"},{"at":{"x":271,"y":19,"z":395},"to":"wb_rill_c_02"}]},
{"id":"wb_rill_d_02","kind":"pool","anchor":{"x":216,"y":17,"z":418},"levelMm":625,"volumeLiters":1000,"falls":[{"at":{"x":216,"y":17,"z":433},"to":"wb_sea"},{"at":{"x":217,"y":17,"z":433},"to":"wb_sea"}]},
{"id":"wb_rill_d_03","kind":"pool","anchor":{"x":208,"y":18,"z":398},"levelMm":1125,"volumeLiters":1749,"falls":[{"at":{"x":216,"y":18,"z":417},"to":"wb_rill_d_02"},{"at":{"x":217,"y":18,"z":417},"to":"wb_rill_d_02"}]},
{"id":"wb_rill_w_02","kind":"pool","anchor":{"x":48,"y":17,"z":328},"levelMm":625,"volumeLiters":1000,"falls":[{"at":{"x":48,"y":17,"z":328},"to":"wb_sea"},{"at":{"x":48,"y":17,"z":329},"to":"wb_sea"}]},
{"id":"wb_rill_w_03","kind":"pool","anchor":{"x":64,"y":18,"z":304},"levelMm":1125,"volumeLiters":1624,"falls":[{"at":{"x":64,"y":18,"z":328},"to":"wb_rill_w_02"},{"at":{"x":64,"y":18,"z":329},"to":"wb_rill_w_02"}]},
{"id":"wb_rim_16","kind":"pool","anchor":{"x":256,"y":31,"z":106},"levelMm":7623,"volumeLiters":986,"falls":[{"at":{"x":256,"y":31,"z":121},"to":"wb_lake"},{"at":{"x":257,"y":31,"z":121},"to":"wb_lake"}]},
{"id":"wb_rim_18","kind":"pool","anchor":{"x":222,"y":33,"z":78},"levelMm":8625,"volumeLiters":5357,"falls":[{"at":{"x":256,"y":33,"z":105},"to":"wb_rim_16"},{"at":{"x":257,"y":33,"z":105},"to":"wb_rim_16"}]},
{"id":"wb_rim_19","kind":"pool","anchor":{"x":208,"y":34,"z":86},"levelMm":9125,"volumeLiters":1624,"falls":[{"at":{"x":209,"y":34,"z":86},"to":"wb_rim_18"},{"at":{"x":209,"y":34,"z":87},"to":"wb_rim_18"}]},
{"id":"wb_river_02","kind":"pool","anchor":{"x":458,"y":16,"z":226},"levelMm":625,"volumeLiters":12500,"falls":[{"at":{"x":461,"y":17,"z":242},"to":"wb_sea"},{"at":{"x":461,"y":17,"z":243},"to":"wb_sea"},{"at":{"x":461,"y":17,"z":244},"to":"wb_sea"},{"at":{"x":461,"y":17,"z":245},"to":"wb_sea"},{"at":{"x":461,"y":17,"z":246},"to":"wb_sea"},{"at":{"x":461,"y":17,"z":247},"to":"wb_sea"}]},
{"id":"wb_river_04","kind":"pool","anchor":{"x":458,"y":18,"z":210},"levelMm":1625,"volumeLiters":8000,"falls":[{"at":{"x":458,"y":19,"z":223},"to":"wb_river_02"},{"at":{"x":459,"y":19,"z":223},"to":"wb_river_02"},{"at":{"x":460,"y":19,"z":223},"to":"wb_river_02"},{"at":{"x":461,"y":19,"z":223},"to":"wb_river_02"}]},
{"id":"wb_river_05","kind":"pool","anchor":{"x":440,"y":19,"z":202},"levelMm":2125,"volumeLiters":20000,"falls":[{"at":{"x":458,"y":20,"z":207},"to":"wb_river_04"},{"at":{"x":459,"y":20,"z":207},"to":"wb_river_04"},{"at":{"x":460,"y":20,"z":207},"to":"wb_river_04"},{"at":{"x":461,"y":20,"z":207},"to":"wb_river_04"}]},
{"id":"wb_river_07","kind":"pool","anchor":{"x":434,"y":21,"z":190},"levelMm":3125,"volumeLiters":10000,"falls":[{"at":{"x":437,"y":22,"z":202},"to":"wb_river_05"},{"at":{"x":437,"y":22,"z":203},"to":"wb_river_05"},{"at":{"x":437,"y":22,"z":204},"to":"wb_river_05"},{"at":{"x":437,"y":22,"z":205},"to":"wb_river_05"},{"at":{"x":437,"y":22,"z":206},"to":"wb_river_05"},{"at":{"x":437,"y":22,"z":207},"to":"wb_river_05"}]},
{"id":"wb_river_08","kind":"pool","anchor":{"x":428,"y":22,"z":166},"levelMm":3625,"volumeLiters":18750,"falls":[{"at":{"x":434,"y":23,"z":187},"to":"wb_river_07"},{"at":{"x":435,"y":23,"z":187},"to":"wb_river_07"},{"at":{"x":436,"y":23,"z":187},"to":"wb_river_07"},{"at":{"x":437,"y":23,"z":187},"to":"wb_river_07"}]},
{"id":"wb_river_16","kind":"spring","anchor":{"x":260,"y":30,"z":108},"levelMm":7625,"inflowLitersPerTick":40,"falls":[{"at":{"x":262,"y":31,"z":115},"to":"wb_lake"},{"at":{"x":263,"y":31,"z":115},"to":"wb_lake"},{"at":{"x":264,"y":31,"z":115},"to":"wb_lake"},{"at":{"x":265,"y":31,"z":115},"to":"wb_lake"},{"at":{"x":266,"y":31,"z":115},"to":"wb_lake"},{"at":{"x":267,"y":31,"z":115},"to":"wb_lake"}]},
{"id":"wb_sump_13","kind":"pool","anchor":{"x":230,"y":28,"z":98},"levelMm":6125,"volumeLiters":2499,"falls":[{"at":{"x":233,"y":28,"z":124},"to":"wb_lake"},{"at":{"x":233,"y":28,"z":125},"to":"wb_lake"}]}
]`

// TestBreachScriptCompletes (plan 5, Task 12): scripts/examples/breach.json
// runs on the installed island under runtime.ProductionSystems(). It breaches the
// pond (G3: dig the bank from the pond) and then the lake (G2: dig the
// pond_bed under the lake's fall cell from (394,28,165)). Every command
// completes; the pond ends at 2622 mm over 229 cells; a flow event shows the
// merged lake's fall into wb_river_08 and the lake at 5500 mm or less; the
// island comes to rest
// on the recorded end state; and the snapshot names the download.
func TestBreachScriptCompletes(t *testing.T) {
	cmds, err := loadCommands(breachScript)
	if err != nil {
		t.Fatal(err)
	}
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	log := runtime.NewMemoryEventLog()
	r, err := runtime.New(runtime.Config{CheckpointEveryTicks: 600, Logger: slog.New(slog.DiscardHandler)}, data, runtime.ProductionSystems(), log)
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
	// The merged lake's fall onto wb_river_08, once wb_river_11's lip.
	newFall := contracts.WaterFall{At: contracts.BlockPos{X: 425, Y: 26, Z: 166}, To: "wb_river_08"}
	var (
		cursor          contracts.EventSeq
		flows           int
		firstFlow       contracts.Tick
		lastFlow        contracts.Tick
		longestGap      contracts.Tick
		breachGap       contracts.Tick
		sawFall, sawLow bool
		lowest          = int64(5625)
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
		t.Fatal("the bodies at rest differ from the installed end state")
	}
	if n := cellsOf(t, full, contracts.BlockPos{X: 286, Y: 20, Z: 266}); n != 229 {
		t.Fatalf("wb_pond holds %d cells, want 229", n)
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
