package world

import (
	"slices"
	"testing"
)

// Terrain edits shift the sorted records but never rewrite the hints shared
// with a sibling. Missing keys must still return the exact insertion point.
func TestPatchDirectory(t *testing.T) {
	var probes []patchKey
	f := &fieldState{}
	for z := -2; z <= 1; z++ {
		for x := -3; x <= 1; x++ {
			for offset := range 16 {
				key := patchKey{x, z, offset}
				probes = append(probes, key)
				if z >= -1 && z <= 0 && x >= -2 && x <= 0 {
					f.Patches = append(f.Patches, &fieldPatch{Key: key})
				}
			}
		}
	}
	check := func(f *fieldState) {
		t.Helper()
		for _, key := range probes {
			want := 0
			for want < len(f.Patches) && comparePatch(f.Patches[want].Key, key) < 0 {
				want++
			}
			found := want < len(f.Patches) && f.Patches[want].Key == key
			if i, ok := f.patchIndex(key); i != want || ok != found {
				t.Fatalf("key %v: got (%d, %t), want (%d, %t)", key, i, ok, want, found)
			}
		}
	}
	check(f) // restore validates the record before indexing it
	f.indexPatchDirectory()
	check(f)
	edited := f.clone()
	edited.detach()
	edited.Patches = slices.Delete(edited.Patches, 3, 9)
	check(edited)
	edited.indexPatchDirectory()
	check(edited)
	edited.Patches = slices.Insert(edited.Patches, 0, &fieldPatch{Key: probes[0]})
	check(edited)
	check(f)
	edited.Patches = []*fieldPatch{edited.Patches[0], {Key: probes[len(probes)-1]}}
	edited.indexPatchDirectory()
	check(edited)
	edited.Patches = nil
	edited.indexPatchDirectory()
	check(edited)
}

// Visit the installed patch keys in the same sorted order as a soil pass.
func BenchmarkPatchIndexIsland(b *testing.B) {
	f := islandState(b).fields
	keys := make([]patchKey, len(f.Patches))
	for i, p := range f.Patches {
		keys[i] = p.Key
	}
	for b.Loop() {
		for i, key := range keys {
			if got, ok := f.patchIndex(key); !ok || got != i {
				b.Fatal(key, got, ok)
			}
		}
	}
	b.ReportMetric(float64(len(keys)), "lookups/op")
}
