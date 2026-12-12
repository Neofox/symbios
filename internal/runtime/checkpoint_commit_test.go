package runtime

import (
	"context"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// checkpointLog keeps every checkpoint its memory log accepted, and whether
// the same commit carried a blocks_changed.
type checkpointLog struct {
	*MemoryEventLog
	kept []keptCheckpoint
}

type keptCheckpoint struct {
	Checkpoint
	stamped bool
}

func (l *checkpointLog) Commit(ctx context.Context, c Commit) error {
	if err := l.MemoryEventLog.Commit(ctx, c); err != nil {
		return err
	}
	if c.Checkpoint != nil {
		stamped := false
		for _, e := range c.Events {
			stamped = stamped || e.Payload.BlocksChangedEvent != nil
		}
		l.kept = append(l.kept, keptCheckpoint{Checkpoint: *c.Checkpoint, stamped: stamped})
	}
	return nil
}

// A checkpoint committed with the tick's events is taken after their stamps
// (D2, D4): during irrigation and a dig, with a period of 5 (the liquids'
// cadence), each one restores to the live state at its tick, block revisions
// and durable cursor included.
func TestCheckpointInAStampedCommitRestores(t *testing.T) {
	data := editWorld(t)
	cfg := stagedConfig()
	cfg.CheckpointEveryTicks = 5
	log := &checkpointLog{MemoryEventLog: NewMemoryEventLog()}
	r, err := New(cfg, data, []world.System{world.LiquidSystem{}}, log)
	if err != nil {
		t.Fatal(err)
	}
	// One litre over the plateau pool per step changes the committed
	// volume without overflowing it, even after all 40 checkpoints.
	if err := r.state.SetLiquidInputs([]world.LiquidInput{{
		ID: "irrigation", Material: "water", Area: world.ColumnArea{X0: 10, X1: 11, Z0: 10, Z1: 11}, MmPerStep: 1,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	script := NewCommandScript(editCommands())
	type live struct {
		hash   string
		blocks contracts.BlockSummary
		cursor contracts.EventCursor
	}
	at := map[contracts.Tick]live{}
	for range 200 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		if s := r.Snapshot(); s.Tick%5 == 0 {
			at[s.Tick] = live{hash: stateHash(t, r.state), blocks: s.Blocks, cursor: s.EventCursor}
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	stamped := 0
	for _, cp := range log.kept {
		if !cp.stamped {
			continue
		}
		stamped++
		want := at[cp.Tick]
		s, err := world.RestoreCheckpoint(cp.State, data.Bundle)
		if err != nil {
			t.Fatal(err)
		}
		if h := stateHash(t, s); h != want.hash || s.BlockSummary() != want.blocks || s.DurableCursor() != cp.EventCursor || cp.EventCursor != want.cursor {
			t.Fatalf("tick %d: restored blocks %+v, cursor %d (row %d); live blocks %+v, cursor %d; hash equal %v",
				cp.Tick, s.BlockSummary(), s.DurableCursor(), cp.EventCursor, want.blocks, want.cursor, h == want.hash)
		}
	}
	if stamped != 40 {
		t.Fatalf("%d checkpoints shared a commit with a blocks_changed, want 40", stamped)
	}
}
