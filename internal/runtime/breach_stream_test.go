package runtime

import (
	"bufio"
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// The recorded stream breach-the-lake (plan 5, Task 12; I20, I25): plan 5's
// G2 lake breach, run from Go and written as a contract stream fixture after
// island-walk's opening.

const (
	breachStreamPath = "../../contracts/v1/fixtures/streams/breach-the-lake.jsonl"
	islandWalkPath   = "../../contracts/v1/fixtures/streams/island-walk.jsonl"
	breachDigID      = contracts.CommandID("cmd_breachthelake01")
	// breachFirstSeq is the seq the dig's admission takes: island-walk's
	// snapshot holds events to 41.
	breachFirstSeq = 42
	// breachLeadTicks is how long after the snapshot the dig is admitted:
	// a replay at rate 10 gives the viewer 6 s to draw the island first.
	breachLeadTicks = 600
	// breachHeartbeatTicks is the hello's 2 s heartbeat interval at 100 ms steps.
	breachHeartbeatTicks = 20
	// breachFlows is how many flow events the stream holds: the merge,
	// then two level drops (I24, I25).
	breachFlows = 3
)

// breachFeet and breachDig are G2's lake breach (internal/world's
// water_island_test.go): ent_000001 stands on the lake's east bank at
// breachFeet and digs the pond_bed breachDig under the lake's fall cell,
// beside wb_river_11. The lake takes the river and drains through the
// river's falls into wb_river_08.
var (
	breachFeet = contracts.BlockPos{X: 394, Y: 28, Z: 165}
	breachDig  = contracts.BlockPos{X: 393, Y: 26, Z: 168}
	// breachFall is one of the merged lake's falls, the river's old lips
	// onto wb_river_08.
	breachFall = contracts.WaterFall{At: contracts.BlockPos{X: 425, Y: 26, Z: 166}, To: "wb_river_08"}
)

// TestBreachTheLakeStream records G2 on the installed island with the
// digger placed at breachFeet, from the dig's admission through the third
// flow event, and writes it after island-walk's hello and snapshot (lines
// 1–2). The run's committed events are renumbered from 42, which restamps
// every chunk they list (State.StampBlocks stamps a chunk with its event's
// seq), and retimed to start breachLeadTicks after the snapshot tick with
// their spacing kept. A heartbeat every 20 ticks after the snapshot, and one
// after the last event, carries the runtime's block summary at that tick,
// its revision renumbered. With SYMBIOS_WRITE_FIXTURES=1 it rewrites the
// committed .jsonl; otherwise the output must equal it byte for byte.
func TestBreachTheLakeStream(t *testing.T) {
	base := readLines(t, islandWalkPath)
	hello, err := contracts.Decode[contracts.StreamMessage]([]byte(base[0]))
	if err != nil || hello.HelloMessage == nil {
		t.Fatalf("island-walk line 1: %v", err)
	}
	opening, err := contracts.Decode[contracts.StreamMessage]([]byte(base[1]))
	if err != nil || opening.SnapshotMessage == nil {
		t.Fatalf("island-walk line 2: %v", err)
	}
	h, snap := hello.HelloMessage, opening.SnapshotMessage.Snapshot
	if snap.EventCursor != breachFirstSeq-1 {
		t.Fatalf("island-walk's snapshot holds events to %d", snap.EventCursor)
	}

	log := NewMemoryEventLog()
	r, err := New(stagedConfig(), waterIsland(t, breachFeet), []world.System{world.LiquidSystem{}}, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := r.Snapshot().Blocks; got != snap.Blocks {
		t.Fatalf("the runtime starts at blocks %+v, island-walk's snapshot names %+v", got, snap.Blocks)
	}
	dig := contracts.ActionCommand{CommandID: breachDigID, WorldID: "wld_island", CreatureID: "ent_000001",
		Issuer: contracts.CommandIssuerTestScript, IssuedAtUnixMillis: stagedWallMilli,
		Action: contracts.ActionParams{DigParams: &contracts.DigParams{Cell: breachDig}}}
	script := NewCommandScript([]contracts.ActionCommand{dig})
	before := r.Snapshot().Blocks
	// The runtime's block summary at the end of each tick of the run; the
	// admission commits in the starting tick, before any edit.
	summaries := map[contracts.Tick]contracts.BlockSummary{r.Snapshot().Tick: before}
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	var events []contracts.WorldEvent
	flows := 0
	for flows < breachFlows {
		if r.Snapshot().Tick > 300 {
			t.Fatalf("%d flow events by tick %d", flows, r.Snapshot().Tick)
		}
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		s := r.Snapshot()
		summaries[s.Tick] = s.Blocks
		flows = 0
		events = committed(t, log)
		for _, e := range events {
			if p := e.Payload.BlocksChangedEvent; p != nil && p.Cause == contracts.BlockChangeCauseFlow {
				flows++
			}
		}
	}
	// From the dig's admission through the third flow event.
	first := -1
	for i, e := range events {
		if p := e.Payload.ActionStatusChangedEvent; p != nil && p.CommandID == breachDigID && p.Status == contracts.ActionStatusAccepted {
			first = i
			break
		}
	}
	if first < 0 {
		t.Fatal("no admission of the dig")
	}
	last, flows := first, 0
	for i := first; i < len(events) && flows < breachFlows; i++ {
		if p := events[i].Payload.BlocksChangedEvent; p != nil && p.Cause == contracts.BlockChangeCauseFlow {
			flows++
			last = i
		}
	}
	run := events[first : last+1]
	if o, _ := r.Outcome(breachDigID); o.Status != contracts.ActionStatusCompleted {
		t.Fatalf("the dig: %+v", o)
	}
	requireBreachRun(t, run)

	seqShift := int64(breachFirstSeq) - int64(run[0].Seq)
	startTick := snap.Tick + breachLeadTicks
	tickShift := int64(startTick) - int64(run[0].Tick)
	at := func(tick contracts.Tick) (contracts.SimMillis, contracts.UnixMillis) {
		after := int64(tick) - int64(snap.Tick)
		return contracts.SimMillis(int64(tick) * int64(h.StepMillis)), snap.WallUnixMillis + contracts.UnixMillis(after*int64(h.StepMillis))
	}
	renumber := func(b contracts.BlockSummary) contracts.BlockSummary {
		if b.Revision != 0 {
			b.Revision = contracts.EventCursor(int64(b.Revision) + seqShift)
		}
		return b
	}
	// The runtime's summary at new tick n: the end of the run's tick n − tickShift,
	// or the summary before the dig for a tick before the run.
	summaryAt := func(n contracts.Tick) contracts.BlockSummary {
		old := contracts.Tick(int64(n) - tickShift)
		if int64(n)-tickShift < int64(run[0].Tick) {
			return before
		}
		s, ok := summaries[old]
		if !ok {
			t.Fatalf("no runtime summary at tick %d", old)
		}
		return renumber(s)
	}

	out := []string{base[0], base[1]}
	cursor := snap.EventCursor
	heartbeat := func(tick contracts.Tick) {
		_, wall := at(tick)
		out = append(out, line(t, contracts.StreamMessage{HeartbeatMessage: &contracts.HeartbeatMessage{
			ServerUnixMillis: wall, Epoch: h.Epoch, Tick: tick, Revision: snap.Revision, EventCursor: cursor, Blocks: summaryAt(tick),
		}}))
	}
	next := snap.Tick + breachHeartbeatTicks
	var lastBeat contracts.Tick
	for _, e := range run {
		e.Seq = contracts.EventSeq(int64(e.Seq) + seqShift)
		e.Tick = contracts.Tick(int64(e.Tick) + tickShift)
		e.SimMillis, e.WallUnixMillis = at(e.Tick)
		for ; next < e.Tick; next += breachHeartbeatTicks {
			heartbeat(next)
			lastBeat = next
		}
		out = append(out, line(t, contracts.StreamMessage{EventMessage: &contracts.EventMessage{Event: e}}))
		cursor = contracts.EventCursor(e.Seq)
	}
	end := contracts.Tick(int64(run[len(run)-1].Tick) + tickShift)
	for ; next <= end; next += breachHeartbeatTicks {
		heartbeat(next)
		lastBeat = next
	}
	if lastBeat != end {
		heartbeat(end)
	}
	// The last heartbeat names the runtime's state at the end of the run.
	if got, want := summaryAt(end), renumber(r.Snapshot().Blocks); got != want {
		t.Fatalf("the final heartbeat names %+v, the runtime ended at %+v", got, want)
	}
	full, err := r.BlockWorld(nil)
	if err != nil || full.Fingerprint != r.Snapshot().Blocks.Fingerprint {
		t.Fatalf("the download's fingerprint %s, the snapshot's %s (%v)", full.Fingerprint, r.Snapshot().Blocks.Fingerprint, err)
	}

	data := []byte(strings.Join(out, "\n") + "\n")
	if os.Getenv("SYMBIOS_WRITE_FIXTURES") == "1" {
		if err := os.WriteFile(breachStreamPath, data, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s: %d lines, %d bytes; events %d..%d; final revision %d, cursor %d",
			breachStreamPath, len(out), len(data), breachFirstSeq, cursor, snap.Revision, cursor)
		return
	}
	committed, err := os.ReadFile(breachStreamPath)
	if err != nil {
		t.Fatalf("%v (record with SYMBIOS_WRITE_FIXTURES=1)", err)
	}
	if !bytes.Equal(committed, data) {
		t.Fatalf("%s differs from the recorded run (rewrite with SYMBIOS_WRITE_FIXTURES=1, then make gen)", breachStreamPath)
	}
}

// requireBreachRun checks the recorded run is G2's opening: the dig's
// admission, its blocks_changed, then the merge of wb_river_11 into wb_lake
// and two level drops of wb_lake, each a flow event with no actor.
func requireBreachRun(t *testing.T, run []contracts.WorldEvent) {
	t.Helper()
	var flows []*contracts.BlocksChangedEvent
	digs := 0
	for _, e := range run {
		p := e.Payload.BlocksChangedEvent
		if p == nil {
			continue
		}
		switch p.Cause {
		case contracts.BlockChangeCauseDig:
			digs++
			if len(p.Changes) != 1 || p.Changes[0].B != breachDig || p.Changes[0].To != "air" {
				t.Fatalf("the dig changes %+v", p.Changes)
			}
		case contracts.BlockChangeCauseFlow:
			if e.ActorID != nil || e.CorrelationID != nil || len(e.SubjectIDs) != 0 {
				t.Fatalf("flow event %d has an actor, correlation or subjects", e.Seq)
			}
			flows = append(flows, p)
		}
	}
	if digs != 1 || len(flows) != breachFlows {
		t.Fatalf("%d digs and %d flow events", digs, len(flows))
	}
	lake := func(p *contracts.BlocksChangedEvent) contracts.WaterBody {
		for _, b := range p.Water.Bodies {
			if b.ID == "wb_lake" {
				return b
			}
		}
		t.Fatalf("a flow event does not replace wb_lake: %+v", p.Water)
		return contracts.WaterBody{}
	}
	opened := lake(flows[0])
	merged := slices.ContainsFunc(flows[0].Water.Removed, func(id contracts.WaterBodyID) bool { return id == "wb_river_11" })
	if len(flows[0].Changes) == 0 || flows[0].Changes[0].B != breachDig || opened.LevelMm != 5602 || !containsFall(opened.Falls, breachFall) || !merged {
		t.Fatalf("the first flow event: changes %+v, wb_lake %+v, removed %v", flows[0].Changes, opened, flows[0].Water.Removed)
	}
	level := opened.LevelMm
	for k, p := range flows[1:] {
		b := lake(p)
		if b.LevelMm >= level || !containsFall(b.Falls, breachFall) {
			t.Fatalf("flow event %d: wb_lake at %d mm after %d, falls %+v", k+2, b.LevelMm, level, b.Falls)
		}
		level = b.LevelMm
	}
}

func containsFall(falls []contracts.WaterFall, f contracts.WaterFall) bool {
	for _, g := range falls {
		if g == f {
			return true
		}
	}
	return false
}

// line is m as one compact, validated line of a stream fixture.
func line(t *testing.T, m contracts.StreamMessage) string {
	t.Helper()
	data, err := contracts.Encode(m)
	if err != nil {
		t.Fatalf("%s violates its contract: %v", m.Type(), err)
	}
	return string(data)
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
