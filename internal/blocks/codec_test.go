package blocks

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	contracts "symbios/generated/go/contracts"
)

type chunkCase struct {
	Name        string   `json:"name"`
	Materials   int      `json:"materials"`
	Runs        [][2]int `json:"runs"`
	WetSet      []int    `json:"wetSet"`
	Data        string   `json:"data"`
	Wet         string   `json:"wet"`
	Fingerprint string   `json:"fingerprint"`
}

type worldCase struct {
	Name             string          `json:"name"`
	World            json.RawMessage `json:"world"`
	ChunkFingerprint []string        `json:"chunkFingerprints"`
	WorldFingerprint string          `json:"worldFingerprint"`
	Omitted          []int           `json:"omitted"`
}

type rejectedRun struct {
	Name      string `json:"name"`
	Data      string `json:"data"`
	Materials int    `json:"materials"`
	Want      string `json:"want"`
}

type rejectedWet struct {
	Name string `json:"name"`
	Wet  string `json:"wet"`
	Want string `json:"want"`
}

type rejectedWorld struct {
	Name           string          `json:"name"`
	Want           string          `json:"want"`
	World          json.RawMessage `json:"world"`
	RulesVolume    json.RawMessage `json:"rulesVolume"`
	RulesMaterials []string        `json:"rulesMaterials"`
}

type vectors struct {
	AirFingerprint string `json:"airFingerprint"`
	ChunkCases     []chunkCase
	WorldCases     []worldCase
	Tiny           struct {
		ChunkFingerprints []string `json:"chunkFingerprints"`
		WorldFingerprint  string   `json:"worldFingerprint"`
	} `json:"tiny"`
	RejectedRuns   []rejectedRun
	RejectedWet    []rejectedWet
	RejectedWorlds []rejectedWorld
}

func loadVectors(t *testing.T) vectors {
	t.Helper()
	data, err := os.ReadFile("../../tests/contracts/testdata/block-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func expandRuns(runs [][2]int) []uint16 {
	var out []uint16
	for _, r := range runs {
		for k := 0; k < r[1]; k++ {
			out = append(out, uint16(r[0]))
		}
	}
	return out
}

func wetFromSet(set []int) []byte {
	b := make([]byte, WetBytes)
	for _, i := range set {
		b[i>>3] |= 1 << (i & 7)
	}
	return b
}

// rulesFor builds rules whose volume and material slugs are the given ones.
func rulesFor(volume contracts.BlockVolumeSpec, slugs []string) contracts.BlockRules {
	r := contracts.BlockRules{Volume: volume}
	for i, s := range slugs {
		m := contracts.BlockMaterial{Slug: contracts.BlockMaterialSlug(s), Category: contracts.BlockCategoryGround}
		switch {
		case i == 0:
			m.Category = contracts.BlockCategoryAir
		case s == "bedrock":
			m.Category = contracts.BlockCategoryBedrock
		}
		r.Materials = append(r.Materials, m)
	}
	return r
}

func decodeWorld(t *testing.T, raw json.RawMessage) contracts.BlockWorld {
	t.Helper()
	w, err := contracts.Decode[contracts.BlockWorld](raw)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestVectors(t *testing.T) {
	v := loadVectors(t)
	if got := AirFingerprint(); got != v.AirFingerprint {
		t.Fatalf("AirFingerprint = %s, want %s", got, v.AirFingerprint)
	}
	for _, c := range v.ChunkCases {
		t.Run(c.Name, func(t *testing.T) {
			values := expandRuns(c.Runs)
			wet := wetFromSet(c.WetSet)
			if got := EncodeRuns(values); got != c.Data {
				t.Fatalf("EncodeRuns = %q, want %q", got, c.Data)
			}
			back, err := DecodeRuns(c.Data, c.Materials)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(back, values) {
				t.Fatal("DecodeRuns did not round-trip")
			}
			if got := EncodeWet(wet); got != c.Wet {
				t.Fatalf("EncodeWet = %q, want %q", got, c.Wet)
			}
			if c.Wet != "" {
				bits, err := DecodeWet(c.Wet)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(bits, wet) {
					t.Fatal("DecodeWet did not round-trip")
				}
			}
			if got := ChunkFingerprint(values, wet); got != c.Fingerprint {
				t.Fatalf("ChunkFingerprint = %s, want %s", got, c.Fingerprint)
			}
			if len(c.WetSet) == 0 {
				if got := ChunkFingerprint(values, nil); got != c.Fingerprint {
					t.Fatalf("ChunkFingerprint(nil wet) = %s, want %s", got, c.Fingerprint)
				}
			}
		})
	}
	for _, c := range v.WorldCases {
		t.Run(c.Name, func(t *testing.T) {
			w := decodeWorld(t, c.World)
			if err := ValidateWorld(w, rulesFor(w.Volume, slugsOf(w))); err != nil {
				t.Fatal(err)
			}
			if err := VerifyFingerprints(w); err != nil {
				t.Fatal(err)
			}
			chunks := make([]string, len(c.ChunkFingerprint))
			for _, ch := range w.Chunks {
				chunks[ch.I] = ch.Fingerprint
			}
			for _, i := range c.Omitted {
				if chunks[i] != "" {
					t.Fatalf("chunk %d should be omitted", i)
				}
			}
			for i, want := range c.ChunkFingerprint {
				if chunks[i] != want {
					t.Fatalf("chunk %d fingerprint = %q, want %q", i, chunks[i], want)
				}
			}
			if got := WorldFingerprint(chunks, w.Water); got != c.WorldFingerprint {
				t.Fatalf("WorldFingerprint = %s, want %s", got, c.WorldFingerprint)
			}
		})
	}
}

func slugsOf(w contracts.BlockWorld) []string {
	out := make([]string, len(w.Materials))
	for i, m := range w.Materials {
		out[i] = string(m)
	}
	return out
}

func TestTinyFixtureVerifies(t *testing.T) {
	v := loadVectors(t)
	data, err := os.ReadFile("../../contracts/v1/fixtures/valid/BlockWorld/tiny.json")
	if err != nil {
		t.Fatal(err)
	}
	w := decodeWorld(t, data)
	if err := ValidateWorld(w, rulesFor(w.Volume, slugsOf(w))); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFingerprints(w); err != nil {
		t.Fatal(err)
	}
	if w.Fingerprint != v.Tiny.WorldFingerprint {
		t.Fatalf("tiny world fingerprint %s, vectors say %s", w.Fingerprint, v.Tiny.WorldFingerprint)
	}
	for i, c := range w.Chunks {
		if c.Fingerprint != v.Tiny.ChunkFingerprints[i] {
			t.Fatalf("tiny chunk %d fingerprint %s, vectors say %s", c.I, c.Fingerprint, v.Tiny.ChunkFingerprints[i])
		}
	}
}

func TestRejectsNonCanonical(t *testing.T) {
	v := loadVectors(t)
	mustContain := func(t *testing.T, err error, want string) {
		t.Helper()
		if err == nil {
			t.Fatalf("accepted; want an error containing %q", want)
		}
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
	for _, c := range v.RejectedRuns {
		t.Run("runs/"+c.Name, func(t *testing.T) {
			_, err := DecodeRuns(c.Data, c.Materials)
			mustContain(t, err, c.Want)
		})
	}
	for _, c := range v.RejectedWet {
		t.Run("wet/"+c.Name, func(t *testing.T) {
			_, err := DecodeWet(c.Wet)
			mustContain(t, err, c.Want)
		})
	}
	for _, c := range v.RejectedWorlds {
		t.Run("world/"+c.Name, func(t *testing.T) {
			w := decodeWorld(t, c.World)
			var vol contracts.BlockVolumeSpec
			if err := json.Unmarshal(c.RulesVolume, &vol); err != nil {
				t.Fatal(err)
			}
			err := ValidateWorld(w, rulesFor(vol, c.RulesMaterials))
			mustContain(t, err, c.Want)
		})
	}
}

// Every rejected chunk error names the chunk; every body error names the body.
func TestWorldErrorsNameTheirSubject(t *testing.T) {
	v := loadVectors(t)
	for _, c := range v.RejectedWorlds {
		if !strings.HasPrefix(c.Name, "chunk with") {
			continue
		}
		w := decodeWorld(t, c.World)
		var vol contracts.BlockVolumeSpec
		_ = json.Unmarshal(c.RulesVolume, &vol)
		err := ValidateWorld(w, rulesFor(vol, c.RulesMaterials))
		if err == nil || !strings.Contains(err.Error(), "chunk ") {
			t.Errorf("%s: error %v does not name a chunk", c.Name, err)
		}
	}
}

func TestEmptyWetIsDry(t *testing.T) {
	zeros := make([]byte, WetBytes)
	if got := EncodeWet(zeros); got != "" {
		t.Fatalf("EncodeWet(all zero) = %q, want empty", got)
	}
	values := expandRuns([][2]int{{1, 256}, {2, 768}, {0, 3072}})
	if ChunkFingerprint(values, nil) != ChunkFingerprint(values, zeros) {
		t.Fatal("nil wet and all-zero wet must fingerprint the same")
	}
}

func TestCellIndex(t *testing.T) {
	for _, tc := range []struct{ x, y, z, want int }{{0, 0, 0, 0}, {1, 0, 0, 1}, {0, 0, 1, 16}, {0, 1, 0, 256}, {15, 15, 15, 4095}, {3, 2, 5, 3 + 16*(5+16*2)}} {
		if got := CellIndex(tc.x, tc.y, tc.z); got != tc.want {
			t.Errorf("CellIndex(%d,%d,%d) = %d, want %d", tc.x, tc.y, tc.z, got, tc.want)
		}
	}
}

func TestVerifyFingerprintsNamesTheMismatch(t *testing.T) {
	v := loadVectors(t)
	w := decodeWorld(t, v.WorldCases[0].World)
	bad := w
	bad.Chunks = slices.Clone(w.Chunks)
	bad.Chunks[1].Fingerprint = "0000000000000000"
	err := VerifyFingerprints(bad)
	if err == nil || !strings.Contains(err.Error(), "chunk 2") {
		t.Fatalf("tampered chunk: error %v does not name chunk 2", err)
	}
	bad = w
	bad.Fingerprint = "0000000000000000"
	err = VerifyFingerprints(bad)
	if err == nil || !strings.Contains(err.Error(), "world") {
		t.Fatalf("tampered world: error %v does not name the world", err)
	}
	bad = w
	bad.Water = slices.Clone(w.Water)
	bad.Water[0].LevelMm++
	if err := VerifyFingerprints(bad); err == nil || !strings.Contains(err.Error(), "world") {
		t.Fatalf("tampered body: error %v does not name the world", err)
	}
}

// The schema already refuses negative numbers, so the vectors cannot carry
// them. The codec must still refuse them on its own.
func TestRejectsNegativeIndices(t *testing.T) {
	v := loadVectors(t)
	w := decodeWorld(t, v.WorldCases[0].World)
	rules := rulesFor(w.Volume, slugsOf(w))

	bad := w
	bad.Chunks = slices.Clone(w.Chunks)
	bad.Chunks[0].I = -1
	if err := ValidateWorld(bad, rules); err == nil || !strings.Contains(err.Error(), "chunk range") {
		t.Fatalf("negative chunk index: got %v", err)
	}

	bad = w
	bad.Water = slices.Clone(w.Water)
	bad.Water[0].Falls = slices.Clone(w.Water[0].Falls)
	bad.Water[0].Falls[0].At.Z = -1
	if err := ValidateWorld(bad, rules); err == nil || !strings.Contains(err.Error(), "outside the volume") {
		t.Fatalf("negative fall position: got %v", err)
	}
}

func TestWorldFingerprintIgnoresBodyOrder(t *testing.T) {
	v := loadVectors(t)
	w := decodeWorld(t, v.WorldCases[1].World)
	chunks := make([]string, len(v.WorldCases[1].ChunkFingerprint))
	want := WorldFingerprint(chunks, w.Water)
	if want != v.WorldCases[1].WorldFingerprint {
		t.Fatalf("sorted bodies: %s, want %s", want, v.WorldCases[1].WorldFingerprint)
	}
	shuffled := slices.Clone(w.Water)
	slices.Reverse(shuffled)
	shuffled[0], shuffled[1] = shuffled[1], shuffled[0]
	if got := WorldFingerprint(chunks, shuffled); got != want {
		t.Fatalf("shuffled bodies: %s, want %s", got, want)
	}
	if shuffled[0].ID == w.Water[0].ID && shuffled[1].ID == w.Water[1].ID && shuffled[2].ID == w.Water[2].ID {
		t.Fatal("test did not shuffle")
	}
}

func TestVerifyFingerprintsGuardsChunkSize(t *testing.T) {
	v := loadVectors(t)
	for _, size := range []int64{0, 48} {
		w := decodeWorld(t, v.WorldCases[0].World)
		w.Volume.ChunkSize = size
		err := VerifyFingerprints(w)
		if err == nil || !strings.Contains(err.Error(), "chunkSize") {
			t.Fatalf("chunkSize %d: got %v", size, err)
		}
	}
}
