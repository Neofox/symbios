package runtime

import (
	"maps"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// TestDigsAndBuildsFromWhatItSees ends plan 4's fixture chain (S3). Go wrote
// the staged observation (TestDigAndBuildObservationFixture). Here it runs the
// two actions that a mind can read off it, in order, on the staged island.
func TestDigsAndBuildsFromWhatItSees(t *testing.T) {
	actions := []contracts.ActionParams{
		{DigParams: &contracts.DigParams{Cell: stagedDig}},
		{BuildBlockParams: &contracts.BuildBlockParams{ItemType: "block.stone", Cell: stagedBuild}},
	}
	ids := []contracts.CommandID{"cmd_00000000000000000000000101", "cmd_00000000000000000000000102"}
	cmds := make([]contracts.ActionCommand, len(actions))
	for i, action := range actions {
		cmds[i] = contracts.ActionCommand{CommandID: ids[i], WorldID: "wld_island", CreatureID: "ent_000001",
			Issuer: contracts.CommandIssuerMind, IssuedAtUnixMillis: stagedWallMilli, Action: action}
	}

	r, log := stagedRuntime(t, stagedIsland(t))
	inventory := slices.Clone(r.state.Entity("ent_000001").Inventory.Items)
	before := r.Snapshot().Blocks
	sub := r.Subscribe(64)
	defer sub.Close()
	frames := 0
	drain := func() {
		t.Helper()
		for {
			select {
			case <-sub.Dropped():
				t.Fatal("the subscription was dropped")
			case f := <-sub.Frames():
				if _, err := f.JSON(); err != nil {
					t.Fatalf("frame %s violates its contract: %v", f.Message.Type(), err)
				}
				frames++
				continue
			default:
			}
			return
		}
	}
	// A blocks_changed stamps its chunks with its seq when it commits; read
	// them before a later edit to the same chunk restamps them.
	stamped := map[contracts.EventSeq]bool{}
	checkStamps := func() {
		t.Helper()
		for _, e := range committed(t, log) {
			b := e.Payload.BlocksChangedEvent
			if b == nil || stamped[e.Seq] {
				continue
			}
			stamped[e.Seq] = true
			for _, ch := range b.Chunks {
				if got := chunkRevision(t, r.state, int(ch.C)); got != contracts.EventCursor(e.Seq) {
					t.Fatalf("chunk %d revision %d after blocks_changed %d", ch.C, got, e.Seq)
				}
			}
		}
	}
	script := NewCommandScript(cmds)
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	drain()
	ticks := 0
	for ; ticks < 300 && !script.Done(); ticks++ {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		drain()
		checkStamps()
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		drain()
	}
	if !script.Done() {
		t.Fatal("the proposal's commands did not finish in 300 ticks")
	}
	for _, c := range cmds {
		if o, _ := r.Outcome(c.CommandID); o.Status != contracts.ActionStatusCompleted {
			t.Fatalf("%s: %+v", c.CommandID, o)
		}
	}
	events := committed(t, log)
	// A snapshot, then one delta per tick and per admission, and every event
	// after world_started.
	if want := 1 + ticks + len(cmds) + len(events) - 1; len(stamped) != 2 || frames != want {
		t.Fatalf("%d blocks_changed stamped; %d frames read, want %d", len(stamped), frames, want)
	}

	full, err := r.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	v, err := blocks.NewVolume(full, r.manifest.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	slug := func(p contracts.BlockPos) contracts.BlockMaterialSlug {
		return v.Materials()[v.At(int(p.X), int(p.Y), int(p.Z))]
	}
	if slug(stagedDig) != "air" || slug(stagedBuild) != "stone" {
		t.Fatalf("staged dig %s, staged build %s; want air and stone", slug(stagedDig), slug(stagedBuild))
	}
	if got := r.state.Entity("ent_000001").Inventory.Items; !slices.Equal(got, inventory) {
		t.Fatalf("inventory %v, want the start's %v", got, inventory)
	}
	if after := r.Snapshot().Blocks; after.Fingerprint == before.Fingerprint {
		t.Fatalf("the world fingerprint did not move from %s", before.Fingerprint)
	}

	for _, e := range events {
		if _, err := contracts.Encode(e); err != nil {
			t.Fatalf("event %d violates its contract: %v", e.Seq, err)
		}
	}
	// Per command: blocks_changed, then inventory_changed, then completed,
	// each from the mind.
	var build contracts.EventSeq
	for _, c := range cmds {
		var edit, items, done contracts.EventSeq
		for _, e := range events {
			if e.CorrelationID == nil || *e.CorrelationID != contracts.CorrelationID(c.CommandID) {
				continue
			}
			switch p := e.Payload; {
			case p.BlocksChangedEvent != nil:
				edit = e.Seq
			case p.InventoryChangedEvent != nil:
				items = e.Seq
			case p.ActionStatusChangedEvent != nil:
				if p.ActionStatusChangedEvent.Issuer != contracts.CommandIssuerMind {
					t.Fatalf("%s status from %s", c.CommandID, p.ActionStatusChangedEvent.Issuer)
				}
				if p.ActionStatusChangedEvent.Status == contracts.ActionStatusCompleted {
					done = e.Seq
				}
			}
		}
		if edit == 0 || !(edit < items && items < done) {
			t.Fatalf("%s: blocks_changed %d, inventory_changed %d, completed %d", c.CommandID, edit, items, done)
		}
		build = edit
	}
	requireStamped(t, r, build, stagedChunk)
	t.Logf("%d ticks, %d frames, %d events; blocks_changed %v", ticks, frames, len(events), slices.Sorted(maps.Keys(stamped)))
}
