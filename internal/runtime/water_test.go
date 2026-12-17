package runtime

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// The runtime under the liquid system (plan 5, Task 8): the liquids run
// before the actions (W9), and a flow event commits and is stamped as an
// edit is (W11).

// pondFeet and pondBank are G3's pond breach: ent_000001 wades at the
// pond's west edge at pondFeet and digs the bank cell pondBank below and
// east of it.
var (
	pondFeet = contracts.BlockPos{X: 284, Y: 21, Z: 266}
	pondBank = contracts.BlockPos{X: 285, Y: 20, Z: 266}
)

const pondDigID = contracts.CommandID("cmd_pondbank01")

func TestWithActionsRunsLiquidsFirst(t *testing.T) {
	var names []string
	for _, s := range withActions([]world.System{world.LiquidSystem{}}) {
		names = append(names, s.Name())
	}
	if !slices.Equal(names, []string{"liquids", "actions"}) {
		t.Fatalf("systems %v, want [liquids actions]", names)
	}
}

// TestFlowEventsAreStamped (W9, W11, G3): the pond bank dig runs through a
// CommandScript on a runtime that steps [LiquidSystem, ActionSystem]. The
// water step after it commits one flow event, after the dig's events, and
// stamps it as an edit: each chunk it lists, the snapshot's block revision
// and the full download's chunks carry its seq, and the snapshot's block
// fingerprint is the download's. Every committed event and every stream
// frame validates.
func TestFlowEventsAreStamped(t *testing.T) {
	log := NewMemoryEventLog()
	r, err := New(stagedConfig(), waterIsland(t, pondFeet), []world.System{world.LiquidSystem{}}, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	sub := r.Subscribe(4096)
	defer sub.Close()
	dig := contracts.ActionCommand{CommandID: pondDigID, WorldID: "wld_island", CreatureID: "ent_000001",
		Issuer: contracts.CommandIssuerTestScript, IssuedAtUnixMillis: stagedWallMilli,
		Action: contracts.ActionParams{DigParams: &contracts.DigParams{Cell: pondBank}}}
	script := NewCommandScript([]contracts.ActionCommand{dig})
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	var flow *contracts.WorldEvent
	for tick := 0; flow == nil; tick++ {
		if tick > 300 {
			t.Fatal("no flow event in 300 ticks")
		}
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		for _, e := range committed(t, log) {
			if p := e.Payload.BlocksChangedEvent; p != nil && p.Cause == contracts.BlockChangeCauseFlow {
				flow = &e
				break
			}
		}
	}
	if o, _ := r.Outcome(pondDigID); o.Status != contracts.ActionStatusCompleted {
		t.Fatalf("the dig: %+v", o)
	}
	events := committed(t, log)
	digEvent := blocksChangedOf(t, events, pondDigID)
	if flow.Seq <= digEvent.Seq || flow.ActorID != nil || flow.CorrelationID != nil || len(flow.SubjectIDs) != 0 {
		t.Fatalf("flow event %+v after dig seq %d", flow, digEvent.Seq)
	}
	for _, e := range events {
		if _, err := contracts.Encode(e); err != nil {
			t.Fatalf("event %d violates its contract: %v", e.Seq, err)
		}
	}
	p := flow.Payload.BlocksChangedEvent
	if len(p.Changes) == 0 || p.Changes[0].B != pondBank || p.Changes[0].Body == nil || *p.Changes[0].Body != "wb_pond" || len(p.Chunks) == 0 {
		t.Fatalf("flow payload %+v", p)
	}
	for _, ch := range p.Chunks {
		requireStamped(t, r, flow.Seq, int(ch.C))
	}
	frames := 0
	for drained := false; !drained; {
		select {
		case <-sub.Dropped():
			t.Fatal("the subscription was dropped")
		case f := <-sub.Frames():
			if _, err := f.JSON(); err != nil {
				t.Fatalf("frame %s violates its contract: %v", f.Message.Type(), err)
			}
			frames++
		default:
			drained = true
		}
	}
	if frames < 2 {
		t.Fatalf("%d frames", frames)
	}
}
