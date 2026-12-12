package blocks

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"testing"
	"time"

	"symbios/generated/go/contracts"
)

// bestOf runs fn three times and returns the fastest duration, so a cold first
// pass does not decide a timing gate.
func bestOf(t *testing.T, fn func() error) time.Duration {
	t.Helper()
	best := time.Duration(1<<62 - 1)
	for i := 0; i < 3; i++ {
		start := time.Now()
		if err := fn(); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d < best {
			best = d
		}
	}
	return best
}

// TestIslandExportAgrees is the plan 1 gate: Go loads the TypeScript-made
// island export, validates it strictly and recomputes every fingerprint.
func TestIslandExportAgrees(t *testing.T) {
	gz, err := os.ReadFile("../../assets/runtime/world/island.blocks.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	manifestRaw, err := os.ReadFile("../../worlds/island/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := contracts.Decode[contracts.WorldManifest](manifestRaw)
	if err != nil {
		t.Fatal(err)
	}
	rules := manifest.Blocks
	if err := ValidateRules(rules); err != nil {
		t.Fatal(err)
	}

	var world contracts.BlockWorld
	decodeValidate := bestOf(t, func() error {
		w, err := contracts.Decode[contracts.BlockWorld](raw)
		if err != nil {
			return err
		}
		world = w
		return ValidateWorld(w, rules)
	})
	verify := bestOf(t, func() error { return VerifyFingerprints(world) })

	nx, ny, nz, err := volumeGrid(world.Volume)
	if err != nil {
		t.Fatal(err)
	}
	nChunks := nx * ny * nz
	t.Logf("gzip size: %d bytes", len(gz))
	t.Logf("json size: %d bytes", len(raw))
	t.Logf("chunks present: %d, omitted: %d", len(world.Chunks), nChunks-int64(len(world.Chunks)))
	t.Logf("go decode+validate (best of 3): %v", decodeValidate)
	t.Logf("go verify fingerprints (best of 3): %v", verify)
	t.Logf("world fingerprint (export): %s", world.Fingerprint)

	// Recompute the world fingerprint independently and compare to the export's.
	fps := make([]string, nChunks)
	if err := walkChunks(world, func(c contracts.BlockChunk, values []uint16, wet []byte) error {
		fps[c.I] = ChunkFingerprint(values, wet)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got := WorldFingerprint(fps, world.Water, world.Props, world.Plants)
	t.Logf("world fingerprint (go recomputed): %s", got)
	if got != world.Fingerprint {
		t.Fatalf("go world fingerprint %s != export %s", got, world.Fingerprint)
	}

	if len(gz) > 2*1024*1024 {
		t.Errorf("gzip size %d exceeds 2 MB", len(gz))
	}
	if decodeValidate > 150*time.Millisecond {
		t.Errorf("go decode+validate %v exceeds 150 ms", decodeValidate)
	}
}
