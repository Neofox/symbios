package world

import (
	"encoding/json/v2"
	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"sync"
	"testing"
)

var islandOnce sync.Once
var installed *Bundle

func islandBundle(t testing.TB) *Bundle {
	t.Helper()
	islandOnce.Do(func() {
		cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
		m, w := bt.Island(t)
		var err error
		installed, err = NewBundle(m, cat, w, testBundleID)
		if err != nil {
			t.Fatal(err)
		}
	})
	return installed
}
func islandState(t testing.TB) *State {
	t.Helper()
	_, entities := loadIsland(t)
	s, err := NewState(islandBundle(t), entities)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func TestCheckpointCarriesBlockChangesMidWalk(t *testing.T) {
	s := islandState(t)
	cmd := readWorldJSON[[]c.ActionCommand](t, "../../scripts/examples/walk-to-oak.json")[0]
	s.SubmitAction(cmd, &StepOutput{})
	for range 10 {
		stepWalk(s)
	}
	if len(s.moves) != 1 {
		t.Fatal("no walk in progress")
	}
	s.setBlock(1, 78, 1, bt.Dirt)
	s.setWet(1, 78, 1, true)
	s.setChunkRevision(s.volume.ChunkOf(1, 78, 1), 3)
	s.setBlocksRevision(3)
	raw, err := s.MarshalCheckpoint()
	if err != nil || len(raw) >= 128<<10 {
		t.Fatal(len(raw), err)
	}
	restored, err := RestoreCheckpoint(raw, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	if restored.BlocksRevision() != 3 || restored.BlocksFingerprint() != s.BlocksFingerprint() {
		t.Fatal("fingerprint lost")
	}
	for range 50 {
		stepWalk(s)
		stepWalk(restored)
		if hash(t, s) != hash(t, restored) {
			t.Fatalf("diverged at tick %d", s.Tick)
		}
	}
}
func TestHashCoversBlocks(t *testing.T) {
	s := islandState(t)
	before := hash(t, s)
	s.setBlock(1, 78, 1, bt.Dirt)
	dry := hash(t, s)
	if before == dry {
		t.Fatal("content omitted")
	}
	s.setWet(1, 78, 1, true)
	if hash(t, s) == dry {
		t.Fatal("wetness omitted")
	}
	s.setChunkRevision(s.volume.ChunkOf(1, 78, 1), 2)
	s.setBlock(1, 78, 1, bt.Air)
	if hash(t, s) == before {
		t.Fatal("revision omitted")
	}
}
func TestCloneIsIndependentAndCheap(t *testing.T) {
	s := islandState(t)
	before := hash(t, s)
	copy := s.Clone()
	stepWalk(copy)
	copy.setBlock(1, 78, 1, bt.Dirt)
	if hash(t, s) != before {
		t.Fatal("original changed")
	}
	r := testing.Benchmark(func(b *testing.B) {
		for b.Loop() {
			_ = s.Clone()
		}
	})
	if r.AllocedBytesPerOp() >= 256<<10 {
		t.Fatal(r.MemString())
	}
}
func TestRestoreRejects(t *testing.T) {
	s := islandState(t)
	s.setBlock(1, 78, 1, bt.Dirt)
	cmd := readWorldJSON[[]c.ActionCommand](t, "../../scripts/examples/walk-to-oak.json")[0]
	s.SubmitAction(cmd, &StepOutput{})
	stepWalk(s)
	raw, _ := s.MarshalCheckpoint()
	for _, edit := range []func(*checkpoint){func(c *checkpoint) { c.Version = 4 }, func(c *checkpoint) { c.Bundle = "other" }, func(c *checkpoint) { c.Moves = nil }, func(cp *checkpoint) { cp.Commands[0].Outcome.Status = c.ActionStatusRequested; cp.Moves = nil }, func(c *checkpoint) { c.Blocks.Chunks[0].Fingerprint = "0000000000000000" }} {
		var cp checkpoint
		if err := json.Unmarshal(raw, &cp); err != nil {
			t.Fatal(err)
		}
		edit(&cp)
		bad, _ := json.Marshal(cp)
		if _, err := RestoreCheckpoint(bad, s.bundle); err == nil {
			t.Fatal("corrupt checkpoint accepted")
		}
	}
}
