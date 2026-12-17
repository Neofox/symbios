package blocks_test

import (
	"fmt"
	"reflect"
	"strings"
	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
	"testing"
)

func island(t testing.TB) (*blocks.Volume, c.BlockWorld) {
	t.Helper()
	m, w := bt.Island(t)
	v, err := blocks.NewVolume(w, m.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	return v, w
}
func small(t *testing.T) *blocks.Volume {
	t.Helper()
	r := bt.Rules(64, 16, 16)
	w := bt.World(r, func(x, y, z int) uint16 {
		if y == 1 && x < 32 {
			return bt.Dirt
		}
		return bt.Air
	}, nil, nil)
	v, err := blocks.NewVolume(w, r)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestIslandVolumeRoundTrip(t *testing.T) {
	v, w := island(t)
	got, err := v.Chunks(nil)
	if fp := v.Fingerprint(); fp != "7a3dcd653039a932" {
		t.Fatalf("island terrain fingerprint = %s", fp)
	}
	if err != nil || !reflect.DeepEqual(got, w.Chunks) || !reflect.DeepEqual(v.Water(), w.Water) {
		t.Fatal("export round trip", err)
	}
}
func TestSetIsCopyOnWrite(t *testing.T) {
	v := small(t)
	before := v.Fingerprint()
	other := v.Clone()
	for _, x := range []int{1, 35} {
		i := v.ChunkOf(x, 0, 0)
		fp := v.ChunkFingerprint(i)
		other.Set(x, 0, 0, bt.Plank)
		if v.At(x, 0, 0) != 0 || v.ChunkFingerprint(i) != fp || other.ChunkFingerprint(i) == fp {
			t.Fatal(x)
		}
		other.Set(x, 0, 0, bt.Air)
	}
	if v.Fingerprint() != before || other.Fingerprint() != before {
		t.Fatal("revert")
	}
}
func TestParentDetachesAfterDirtyClone(t *testing.T) {
	parent := small(t)
	parent.Set(1, 0, 0, bt.Dirt)
	parent.SetWet(1, 0, 0, true)
	parent.SetChunkRevision(0, 3)
	child := parent.Clone()
	parent.Set(1, 0, 0, bt.Plank)
	parent.SetChunkRevision(0, 5)
	if child.At(1, 0, 0) != bt.Dirt || !child.Wet(1, 0, 0) || child.ChunkRevision(0) != 3 || child.Fingerprint() == parent.Fingerprint() {
		t.Fatal("parent changed clone")
	}
}
func TestOwnedChunkWritesInPlace(t *testing.T) {
	v := small(t).Clone()
	v.Set(1, 1, 1, bt.Air)
	if alloc := testing.AllocsPerRun(100, func() { v.Set(1, 1, 1, bt.Stone); v.Set(1, 1, 1, bt.Air) }); alloc != 0 {
		t.Fatal(alloc)
	}
}

var sink *blocks.Volume

func TestCloneSharesChunks(t *testing.T) {
	v, _ := island(t)
	r := testing.Benchmark(func(b *testing.B) {
		for b.Loop() {
			sink = v.Clone()
		}
	})
	if r.AllocedBytesPerOp() > 64<<10 {
		t.Fatal(r.MemString())
	}
}
func TestPartialChunks(t *testing.T) {
	v, _ := island(t)
	a, err := v.Chunks([]int{0, 17, 5119})
	if err != nil || len(a) != 3 || a[0].I != 0 || a[1].I != 17 || a[2].I != 5119 || a[2].Fingerprint != blocks.AirFingerprint() {
		t.Fatal("partial", err)
	}
	for _, bad := range [][]int{{5, 5}, {5, 4}, {5120}} {
		_, err := v.Chunks(bad)
		if err == nil || !strings.Contains(err.Error(), fmt.Sprint(bad[len(bad)-1])) {
			t.Fatal(bad, err)
		}
	}
}
func TestFullDownloadOmitsOnlyPristineAir(t *testing.T) {
	v := small(t)
	v.SetWet(31, 1, 0, true)
	v.SetChunkRevision(2, 3)
	a, err := v.Chunks(nil)
	if err != nil || len(a) != 3 || a[2].I != 2 || a[2].Fingerprint != blocks.AirFingerprint() {
		t.Fatal("wrong omission", err)
	}
}
func TestWetRules(t *testing.T) {
	v := small(t)
	v.Set(2, 1, 1, bt.Stone)
	if v.SetWet(2, 1, 1, true) {
		t.Fatal("island stone is dry")
	}
	fp := v.ChunkFingerprint(0)
	if !v.SetWet(1, 1, 1, true) || v.ChunkFingerprint(0) == fp || v.SetWet(1, 2, 1, true) {
		t.Fatal("wet rules")
	}
	v.Set(1, 1, 1, bt.Air)
	if v.Wet(1, 1, 1) {
		t.Fatal("still wet")
	}
}
func TestDiffAndRestore(t *testing.T) {
	v := small(t)
	o := v.Clone()
	o.Set(0, 0, 0, bt.Plank)
	// A one-cell pool on the dirt wets the dirt under it (contact wetness):
	// 100 L over one cell of layer 2 sit at 1400 mm (plan 5, I23).
	o.Set(16, 2, 0, bt.Water)
	o.SetWet(16, 1, 0, true)
	o.SetChunkRevision(2, 7)
	o.Set(48, 0, 0, bt.Stone)
	o.Set(48, 0, 0, 0)
	diff := o.Diff(v)
	if len(diff) != 3 || diff[0].I != 0 || diff[1].I != 1 || diff[2].I != 2 {
		t.Fatal(diff)
	}
	liters := blocks.LitersAt(0, []int32{0, 0, 1}, 1400)
	water := []c.WaterBody{{ID: "wb_pool", Kind: c.WaterBodyKindPool, Anchor: c.BlockPos{X: 16, Y: 2}, LevelMm: 1400, VolumeLiters: &liters, Falls: []c.WaterFall{}}}
	s, err := blocks.RestoreVolume(v, diff, water)
	if err != nil || s.ChunkRevision(2) != 7 || !s.Wet(16, 1, 0) || s.At(0, 0, 0) != bt.Plank || s.At(16, 2, 0) != bt.Water || !reflect.DeepEqual(s.Water(), water) {
		t.Fatal(err)
	}
	o.SetWater(water)
	if s.Fingerprint() != o.Fingerprint() {
		t.Fatal("restore did not preserve the terrain digest")
	}
	for i := range s.ChunkCount() {
		if s.ChunkFingerprint(i) != o.ChunkFingerprint(i) {
			t.Fatalf("chunk %d", i)
		}
	}
	// Without its water the wet dirt touches no liquid.
	if _, err := blocks.RestoreVolume(v, diff, nil); err == nil || !strings.Contains(err.Error(), "lies in no water body's region") {
		t.Fatal(err)
	}
}
func TestRestoreRejects(t *testing.T) {
	v := small(t)
	a, _ := v.Chunks([]int{0, 1})
	badRevision := a[0]
	badRevision.Revision = -1
	if _, err := blocks.RestoreVolume(v, []c.BlockChunk{badRevision}, nil); err == nil {
		t.Fatal("negative revision restored")
	}
	for _, tc := range []struct {
		idx  int
		diff []c.BlockChunk
	}{{0, []c.BlockChunk{{I: 0, Fingerprint: "0000000000000000", Data: a[0].Data}}}, {4, []c.BlockChunk{{I: 4}}}, {0, []c.BlockChunk{a[0], a[0]}}, {0, []c.BlockChunk{a[1], a[0]}}, {1, []c.BlockChunk{{I: 1, Data: "oops"}}}} {
		_, err := blocks.RestoreVolume(v, tc.diff, nil)
		if err == nil || !strings.Contains(err.Error(), fmt.Sprint(tc.idx)) {
			t.Fatal(tc, err)
		}
	}
	_, err := blocks.RestoreVolume(v, nil, []c.WaterBody{{ID: "wb_bad", Kind: c.WaterBodyKindSea}})
	if err == nil || !strings.Contains(err.Error(), "wb_bad") {
		t.Fatal(err)
	}
}

// TestSetWaterReplacesTheSlice: SetWater on a clone leaves the original's
// bodies and world fingerprint, keeps no alias of the caller's list, and
// recomputes the clone's fingerprint over the new bodies. It validates
// nothing: the first body's (wb_brook_02's) new level does not match its volume.
func TestSetWaterReplacesTheSlice(t *testing.T) {
	v, w := island(t)
	before, fp := v.Water(), v.Fingerprint()
	clone := v.Clone()
	bodies := clone.Water()
	if bodies[0].ID != "wb_brook_02" {
		t.Fatalf("the first body is %s", bodies[0].ID)
	}
	bodies[0].LevelMm += 500
	*bodies[0].VolumeLiters += 7
	bodies[0].Falls = bodies[0].Falls[:1]
	clone.SetWater(bodies)
	want := clone.Water()
	bodies[0].LevelMm, bodies[0].Falls[0].To = 0, "wb_sea" // the caller's list is not kept
	if !reflect.DeepEqual(v.Water(), before) || !reflect.DeepEqual(v.Water(), w.Water) || v.Fingerprint() != fp {
		t.Fatal("SetWater on a clone changed the original")
	}
	if got := clone.Water(); !reflect.DeepEqual(got, want) || got[0].LevelMm != before[0].LevelMm+500 || len(got[0].Falls) != 1 {
		t.Fatalf("the clone's bodies are %+v", got[0])
	}
	fps := make([]string, clone.ChunkCount())
	for i := range fps {
		fps[i] = clone.ChunkFingerprint(i)
	}
	if got := clone.Fingerprint(); clone.PublicFingerprint(nil, nil, nil) != blocks.WorldFingerprint(fps, want, nil, nil, nil) || got == fp {
		t.Fatalf("the clone's fingerprint %s was not recomputed (the original's is %s)", got, fp)
	}
}
func BenchmarkIslandNewVolume(b *testing.B) {
	m, w := bt.Island(b)
	for b.Loop() {
		var err error
		sink, err = blocks.NewVolume(w, m.Blocks)
		if err != nil {
			b.Fatal(err)
		}
	}
}
