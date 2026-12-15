package world

import (
	"bytes"
	"encoding/json/v2"
	"reflect"
	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world/ckpttest"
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
		stepActions(t, s)
	}
	if len(s.actions) != 1 {
		t.Fatal("no walk in progress")
	}
	// Dirt on the sea's surface water (1, 16, 1) is wet by contact (plan 5,
	// W8), which applyCells keeps, so the restored volume still validates.
	if s.volume.At(1, 16, 1) != bt.Water || s.volume.At(1, 17, 1) != bt.Air {
		t.Fatal("(1, 16, 1) is not the sea's surface")
	}
	if ch := writeCell(s, Cell{1, 17, 1}, bt.Dirt); len(ch) != 1 || !ch[0].Wet || !s.volume.Wet(1, 17, 1) {
		t.Fatalf("dirt on the sea is not wet: %+v", ch)
	}
	s.setChunkRevision(s.volume.ChunkOf(1, 17, 1), 3)
	s.setBlocksRevision(3)
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	// Keep the sparse block checkpoint bound separate from the installed
	// island's field and population records.
	fields, err := json.Marshal(s.savedFields())
	if err != nil {
		t.Fatal(err)
	}
	plants, err := json.Marshal(s.plants)
	if err != nil || len(raw)-len(fields)-len(plants) >= 128<<10 {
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
		if !reflect.DeepEqual(stepActions(t, s), stepActions(t, restored)) ||
			!reflect.DeepEqual(s.Entity(cmd.CreatureID), restored.Entity(cmd.CreatureID)) {
			t.Fatalf("diverged at tick %d", s.Tick)
		}
	}
	if hash(t, s) != hash(t, restored) {
		t.Fatal("restored walk changed state")
	}
}

// setWet sets one wet bit directly, bypassing contact wetness (W8): a test
// writes a state the engine never makes (the Task 4 review's Minor 7).
func (s *State) setWet(x, y, z int, wet bool) bool { return s.volume.SetWet(x, y, z, wet) }

func TestHashCoversBlocks(t *testing.T) {
	s := islandState(t)
	before := hash(t, s)
	writeCell(s, Cell{1, 78, 1}, bt.Dirt)
	dry := hash(t, s)
	if before == dry {
		t.Fatal("content omitted")
	}
	s.setWet(1, 78, 1, true)
	if hash(t, s) == dry {
		t.Fatal("wetness omitted")
	}
	s.setChunkRevision(s.volume.ChunkOf(1, 78, 1), 2)
	writeCell(s, Cell{1, 78, 1}, bt.Air)
	if hash(t, s) == before {
		t.Fatal("revision omitted")
	}
}
func TestCloneIsIndependentAndCheap(t *testing.T) {
	s := islandState(t)
	before := hash(t, s)
	copy := s.Clone()
	stepActions(t, copy)
	writeCell(copy, Cell{1, 78, 1}, bt.Dirt)
	if hash(t, s) != before {
		t.Fatal("original changed")
	}
	if n := bytesPerOp(20, func() { cloneSink = s.Clone() }); n >= 256<<10 {
		t.Fatalf("cloning the state allocates %d B/op", n)
	}
}
func TestRestoreRejects(t *testing.T) {
	s := islandState(t)
	writeCell(s, Cell{1, 78, 1}, bt.Dirt)
	cmd := readWorldJSON[[]c.ActionCommand](t, "../../scripts/examples/walk-to-oak.json")[0]
	s.SubmitAction(cmd, &StepOutput{})
	stepActions(t, s)
	raw, _ := s.MarshalCheckpoint()
	for _, edit := range []func(*checkpoint){func(c *checkpoint) { c.Version = 4 }, func(c *checkpoint) { c.Bundle = "other" }, func(c *checkpoint) { c.Actions = nil }, func(cp *checkpoint) { cp.Commands[0].Outcome.Status = c.ActionStatusRequested; cp.Actions = nil }, func(c *checkpoint) { c.Blocks.Chunks[0].Fingerprint = "0000000000000000" }} {
		cp := fixtureCheckpoint(t, raw)
		edit(&cp)
		bad := frameCheckpoint(t, raw, &cp)
		if _, err := RestoreCheckpoint(bad, s.bundle); err == nil {
			t.Fatal("corrupt checkpoint accepted")
		}
	}
}

func TestPlacementBoxMustFitVolume(t *testing.T) {
	m, w := bt.Island(t)
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	for _, change := range []func(*c.PlacementBounds){
		func(p *c.PlacementBounds) { p.Max.X = 512 }, func(p *c.PlacementBounds) { p.Min.Y = p.Max.Y + 1 },
	} {
		candidate := m
		change(&candidate.Placement)
		if _, err := NewBundle(candidate, cat, w, testBundleID); err == nil {
			t.Fatal("invalid placement accepted", candidate.Placement)
		}
	}
}
func TestConstructionLayerMatchesTransform(t *testing.T) {
	_, es := loadIsland(t)
	for i := range es {
		if es[i].Construction != nil {
			es[i].Transform.Position.Y = 1.5
			if _, err := NewState(islandBundle(t), es); err == nil {
				t.Fatal("inconsistent construction layer accepted")
			}
			return
		}
	}
	t.Fatal("missing construction")
}

func TestRestoreRequiresConsistentBlockRevision(t *testing.T) {
	s := islandState(t)
	s.setChunkRevision(0, 3)
	s.setBlocksRevision(3)
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	parts := ckpttest.Read(t, raw)
	key := []byte(`"revision":3,`)
	if !bytes.Contains(parts["blocks"], key) {
		t.Fatal("checkpoint missing block revision")
	}
	for _, replacement := range []string{"", `"revision":null,`, `"revision":2,`} {
		bad := ckpttest.Read(t, raw)
		bad["blocks"] = bytes.Replace(parts["blocks"], key, []byte(replacement), 1)
		if _, err := RestoreCheckpoint(bad.Frame(t), s.bundle); err == nil {
			t.Errorf("accepted corrupt summary %s", replacement)
		}
	}
}

func TestRestoreValidatesWireShapeOfChangedChunks(t *testing.T) {
	s := navFloor(t, 32)
	writeCell(s, Cell{17, 7, 1}, bt.Plank)
	s.setChunkRevision(1, 3)
	s.setBlocksRevision(3)
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"i", "revision"} {
		var doc map[string]any
		if err := json.Unmarshal(ckpttest.Read(t, raw)["blocks"], &doc); err != nil {
			t.Fatal(err)
		}
		chunk := doc["chunks"].([]any)[0].(map[string]any)
		delete(chunk, field)
		corrupt := patchCheckpoint(t, raw, "blocks", doc)
		if _, err := RestoreCheckpoint(corrupt, s.bundle); err == nil {
			t.Errorf("accepted diff missing %s", field)
		}
	}
}

func TestW3InitialExportLimit(t *testing.T) {
	m, cat := liquidTestInputs(t, 256, 256, 336, bt.Rules(256, 256, 336).Materials)
	for _, count := range []int{5120, 5121} {
		// 5,376 physical chunks. Only the nonempty entries count.
		w := bt.World(m.Blocks, func(x, y, z int) uint16 {
			if x%16 == 0 && y%16 == 0 && z%16 == 0 && x/16+16*(z/16+21*(y/16)) < count {
				return bt.Stone
			}
			return bt.Air
		}, nil, nil)
		w.WorldID = m.WorldID
		_, err := NewBundle(m, cat, w, testBundleID)
		if len(w.Chunks) != count || (err == nil) != (count == 5120) {
			t.Fatalf("%d exported chunks: %v", len(w.Chunks), err)
		}
	}
}
