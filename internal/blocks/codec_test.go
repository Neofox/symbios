package blocks

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"regexp"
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
	Name             string                    `json:"name"`
	World            json.RawMessage           `json:"world"`
	RulesVolume      contracts.BlockVolumeSpec `json:"rulesVolume"`
	ExtraMaterials   []contracts.BlockMaterial `json:"extraMaterials"`
	ChunkFingerprint []string                  `json:"chunkFingerprints"`
	WorldFingerprint string                    `json:"worldFingerprint"`
	Omitted          []int                     `json:"omitted"`
}

// fingerprintCase is hashed without validation: its bodies need not fit a
// world (a volume >= 2^32 L).
type fingerprintCase struct {
	Name              string                 `json:"name"`
	ChunkFingerprints []string               `json:"chunkFingerprints"`
	Water             []contracts.WaterBody  `json:"water"`
	Snow              []contracts.SnowColumn `json:"snow"`
	WorldFingerprint  string                 `json:"worldFingerprint"`
}

type levelCase struct {
	Name          string  `json:"name"`
	BaseMm        int64   `json:"baseMm"`
	Counts        []int32 `json:"counts"`
	Liters        int64   `json:"liters"`
	LevelMm       int64   `json:"levelMm"`
	LitersAtLevel int64   `json:"litersAtLevel"`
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
	Name           string                    `json:"name"`
	Want           string                    `json:"want"`
	World          json.RawMessage           `json:"world"`
	RulesVolume    contracts.BlockVolumeSpec `json:"rulesVolume"`
	ExtraMaterials []contracts.BlockMaterial `json:"extraMaterials"`
	SchemaInvalid  bool                      `json:"schemaInvalid"`
}

type rejectedFingerprints struct {
	Name  string          `json:"name"`
	Want  string          `json:"want"`
	World json.RawMessage `json:"world"`
}

type numberText struct {
	Value float64 `json:"value"`
	Text  string  `json:"text"`
}

type vectors struct {
	NumberTexts      []numberText `json:"numberTexts"`
	AirFingerprint   string       `json:"airFingerprint"`
	ChunkCases       []chunkCase
	WorldCases       []worldCase
	FingerprintCases []fingerprintCase
	LevelCases       []levelCase
	Tiny             struct {
		ChunkFingerprints []string `json:"chunkFingerprints"`
		WorldFingerprint  string   `json:"worldFingerprint"`
	} `json:"tiny"`
	RejectedRuns         []rejectedRun
	RejectedWet          []rejectedWet
	RejectedWorlds       []rejectedWorld
	RejectedFingerprints []rejectedFingerprints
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

// rulesWith is the island's rules with the given volume: every world uses the
// manifest's material table, with a case's extra materials appended. The rules
// themselves must be valid.
func rulesWith(t *testing.T, volume contracts.BlockVolumeSpec, extra ...contracts.BlockMaterial) contracts.BlockRules {
	t.Helper()
	r := islandRules(t)
	r.Volume = volume
	r.Materials = append(r.Materials, extra...)
	if err := ValidateRules(r); err != nil {
		t.Fatalf("vector rules: %v", err)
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

// world decodes a rejected world: with schema validation, unless it breaks the
// schema on purpose.
func (c rejectedWorld) world(t *testing.T) contracts.BlockWorld {
	t.Helper()
	if !c.SchemaInvalid {
		return decodeWorld(t, c.World)
	}
	var w contracts.BlockWorld
	if err := json.Unmarshal(c.World, &w); err != nil {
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
			if err := ValidateWorld(w, rulesWith(t, c.RulesVolume, c.ExtraMaterials...)); err != nil {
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
			if got := WorldFingerprint(chunks, w.Water, w.Props, w.Plants, w.Snow); got != c.WorldFingerprint {
				t.Fatalf("WorldFingerprint = %s, want %s", got, c.WorldFingerprint)
			}
		})
	}
	if len(v.FingerprintCases) == 0 || len(v.LevelCases) == 0 {
		t.Fatal("the vectors carry no fingerprint or level cases")
	}
	for _, c := range v.FingerprintCases {
		t.Run("fingerprint/"+c.Name, func(t *testing.T) {
			if got := WorldFingerprint(c.ChunkFingerprints, c.Water, nil, nil, c.Snow); got != c.WorldFingerprint {
				t.Fatalf("WorldFingerprint = %s, want %s", got, c.WorldFingerprint)
			}
		})
	}
	for _, c := range v.LevelCases {
		t.Run("level/"+c.Name, func(t *testing.T) {
			if got := LevelOf(c.BaseMm, c.Counts, c.Liters); got != c.LevelMm {
				t.Errorf("LevelOf = %d, want %d", got, c.LevelMm)
			}
			if got := LitersAt(c.BaseMm, c.Counts, c.LevelMm); got != c.LitersAtLevel {
				t.Errorf("LitersAt = %d, want %d", got, c.LitersAtLevel)
			}
		})
	}
}

// tiny.json is a coherent small world on the island's material table: its
// tests use the island rules with tiny's own volume.
func TestTinyFixtureVerifies(t *testing.T) {
	v := loadVectors(t)
	data, err := os.ReadFile("../../contracts/v1/fixtures/valid/BlockWorld/tiny.json")
	if err != nil {
		t.Fatal(err)
	}
	w := decodeWorld(t, data)
	if err := ValidateWorld(w, rulesWith(t, w.Volume)); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFingerprints(w); err != nil {
		t.Fatal(err)
	}
	if w.Fingerprint != v.Tiny.WorldFingerprint {
		t.Fatalf("tiny world fingerprint %s, vectors say %s", w.Fingerprint, v.Tiny.WorldFingerprint)
	}
	if len(w.Chunks) != len(v.Tiny.ChunkFingerprints) {
		t.Fatalf("tiny has %d chunks, vectors say %d", len(w.Chunks), len(v.Tiny.ChunkFingerprints))
	}
	wet := false
	for i, c := range w.Chunks {
		if c.Fingerprint != v.Tiny.ChunkFingerprints[i] {
			t.Fatalf("tiny chunk %d fingerprint %s, vectors say %s", c.I, c.Fingerprint, v.Tiny.ChunkFingerprints[i])
		}
		if c.Revision != 0 {
			t.Fatalf("tiny chunk %d has revision %d, a starting world has 0", c.I, c.Revision)
		}
		wet = wet || c.Wet != nil
	}
	kinds := map[contracts.WaterBodyKind]int{}
	falls := 0
	for _, b := range w.Water {
		kinds[b.Kind]++
		falls += len(b.Falls)
	}
	if w.EventCursor != 0 || !wet || falls == 0 || kinds[contracts.WaterBodyKindSea] != 1 || kinds[contracts.WaterBodyKindSpring] == 0 || kinds[contracts.WaterBodyKindPool] == 0 {
		t.Fatalf("tiny is not a starting world with a sea, a spring, a pool, a fall and wet cells: cursor %d, kinds %v, falls %d, wet %v", w.EventCursor, kinds, falls, wet)
	}
}

// mustSay checks the full message: Go and TypeScript print the same text.
func mustSay(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("accepted; want the error %q", want)
	}
	if err.Error() != want {
		t.Fatalf("error %q, want %q", err, want)
	}
}

// The standard library ignores CR and LF independently, even in strict mode.
func TestRejectsBase64LineBreaks(t *testing.T) {
	for _, sep := range []string{"\r", "\n"} {
		_, err := DecodeWet("AQAA" + sep + "EA==")
		mustSay(t, err, "base64 contains whitespace at offset 4")
	}
}

func TestRejectsNonCanonical(t *testing.T) {
	v := loadVectors(t)
	for _, c := range v.RejectedRuns {
		t.Run("runs/"+c.Name, func(t *testing.T) {
			_, err := DecodeRuns(c.Data, c.Materials)
			mustSay(t, err, c.Want)
		})
	}
	for _, c := range v.RejectedWet {
		t.Run("wet/"+c.Name, func(t *testing.T) {
			_, err := DecodeWet(c.Wet)
			mustSay(t, err, c.Want)
		})
	}
	for _, c := range v.RejectedWorlds {
		t.Run("world/"+c.Name, func(t *testing.T) {
			mustSay(t, ValidateWorld(c.world(t), rulesWith(t, c.RulesVolume, c.ExtraMaterials...)), "blocks: "+c.Want)
		})
	}
	// Some of these volumes break the schema on purpose; VerifyFingerprints
	// must refuse them on its own, so they are decoded without validation.
	for _, c := range v.RejectedFingerprints {
		t.Run("fingerprints/"+c.Name, func(t *testing.T) {
			var w contracts.BlockWorld
			if err := json.Unmarshal(c.World, &w); err != nil {
				t.Fatal(err)
			}
			mustSay(t, VerifyFingerprints(w), "blocks: "+c.Want)
		})
	}
}

// Every world error names its subject: a chunk index, a body id, or the rules
// it disagrees with.
func TestWorldErrorsNameTheirSubject(t *testing.T) {
	v := loadVectors(t)
	chunk := regexp.MustCompile(`chunk \d+`)
	for _, c := range v.RejectedWorlds {
		err := ValidateWorld(c.world(t), rulesWith(t, c.RulesVolume, c.ExtraMaterials...))
		if err == nil {
			t.Errorf("%s: accepted", c.Name)
			continue
		}
		switch msg := err.Error(); {
		case chunk.MatchString(c.Want):
			if !chunk.MatchString(msg) {
				t.Errorf("%s: error %q does not name a chunk", c.Name, msg)
			}
		case strings.Contains(c.Want, `water body "`):
			if !strings.Contains(msg, `water body "wb_`) {
				t.Errorf("%s: error %q does not name a body", c.Name, msg)
			}
		case strings.HasPrefix(c.Want, "snow["):
			if !strings.Contains(msg, "snow[") {
				t.Errorf("%s: error %q does not name a snow patch", c.Name, msg)
			}
		case !strings.Contains(c.Want, "the rules"):
			t.Errorf("%s: want %q names no chunk, body, snow patch or rules", c.Name, c.Want)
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
	bad.Water = slices.Clone(w.Water)
	bad.Water[0].Anchor.Z++
	if err := VerifyFingerprints(bad); err == nil || !strings.Contains(err.Error(), "world") {
		t.Fatalf("tampered anchor: error %v does not name the world", err)
	}
}

// The schema already refuses negative numbers, so the vectors cannot carry
// them. The codec must still refuse them on its own.
func TestRejectsNegativeIndices(t *testing.T) {
	v := loadVectors(t)
	w := decodeWorld(t, v.WorldCases[0].World)
	rules := rulesWith(t, w.Volume)

	bad := w
	bad.Chunks = slices.Clone(w.Chunks)
	bad.Chunks[0].I = -1
	mustSay(t, ValidateWorld(bad, rules), "blocks: chunk -1: index is outside the chunk range [0, 4)")

	bad = w
	bad.Water = slices.Clone(w.Water)
	bad.Water[0].Falls = slices.Clone(w.Water[0].Falls)
	bad.Water[0].Falls[0].At.Z = -1
	mustSay(t, ValidateWorld(bad, rules), `blocks: water body "wb_pool": fall 0 at (5,8,-1) is outside the volume`)

	bad = w
	bad.Water = slices.Clone(w.Water)
	bad.Water[0].Anchor.X = -1
	mustSay(t, ValidateWorld(bad, rules), `blocks: water body "wb_pool": anchor (-1,8,16) is outside the volume`)
}

func TestWorldFingerprintIgnoresBodyOrder(t *testing.T) {
	v := loadVectors(t)
	c := v.WorldCases[1]
	w := decodeWorld(t, c.World)
	chunks := slices.Clone(c.ChunkFingerprint)
	want := WorldFingerprint(chunks, w.Water, w.Props, w.Plants, nil)
	if want != c.WorldFingerprint {
		t.Fatalf("sorted bodies: %s, want %s", want, c.WorldFingerprint)
	}
	shuffled := slices.Clone(w.Water)
	slices.Reverse(shuffled)
	shuffled[0], shuffled[1] = shuffled[1], shuffled[0]
	if got := WorldFingerprint(chunks, shuffled, w.Props, w.Plants, nil); got != want {
		t.Fatalf("shuffled bodies: %s, want %s", got, want)
	}
	if shuffled[0].ID == w.Water[0].ID && shuffled[1].ID == w.Water[1].ID && shuffled[2].ID == w.Water[2].ID {
		t.Fatal("test did not shuffle")
	}
}

// The pending seeds follow the falls in the fingerprint (plan 5, I17): one
// seed more changes it, and an empty list hashes its zero count, so it differs
// from plan 4's bytes, which ended at the falls.
func TestWorldFingerprintCoversPending(t *testing.T) {
	v := loadVectors(t)
	c := v.WorldCases[0]
	w := decodeWorld(t, c.World)
	chunks := slices.Clone(c.ChunkFingerprint)
	none := WorldFingerprint(chunks, w.Water, w.Props, w.Plants, nil)
	seeded := slices.Clone(w.Water)
	seeded[0].Pending = []contracts.BlockPos{{X: 6, Y: 8, Z: 17}}
	one := WorldFingerprint(chunks, seeded, w.Props, w.Plants, nil)
	if one == none {
		t.Fatal("a pending seed does not change the fingerprint")
	}
	seeded[0].Pending = []contracts.BlockPos{{X: 6, Y: 8, Z: 18}}
	if WorldFingerprint(chunks, seeded, w.Props, w.Plants, nil) == one {
		t.Fatal("another seed hashes the same")
	}
	if plan4 := plan4Fingerprint(chunks, w.Water); terrainDigest(chunks, w.Water) == plan4 {
		t.Fatalf("an empty pending list hashes as plan 4's bytes, %s", plan4)
	}
}

// plan4Fingerprint is pinned to a value plan 4 produced (the Task 2 review's
// Minor 1): over tiny.json, with its chunks and water as shipped, plan 4's world
// fingerprint was 7deea757ff5ba750. Without the pin, a drifted copy would make
// TestWorldFingerprintCoversPending pass for a trivial reason.
func TestPlan4FingerprintIsPinned(t *testing.T) {
	data, err := os.ReadFile("../../contracts/v1/fixtures/valid/BlockWorld/tiny.json")
	if err != nil {
		t.Fatal(err)
	}
	w := decodeWorld(t, data)
	nx, ny, nz, err := volumeGrid(w.Volume)
	if err != nil {
		t.Fatal(err)
	}
	chunks := make([]string, nx*ny*nz)
	for _, c := range w.Chunks {
		chunks[c.I] = c.Fingerprint
	}
	if got := plan4Fingerprint(chunks, w.Water); got != "7deea757ff5ba750" {
		t.Fatalf("plan 4's fingerprint of tiny.json is %s, want 7deea757ff5ba750", got)
	}
}

// plan4Fingerprint is the world fingerprint as plan 4 hashed it: each body
// ends at its falls, with no pending count.
func plan4Fingerprint(chunks []string, bodies []contracts.WaterBody) string {
	var buf []byte
	for _, f := range chunks {
		if f == "" {
			f = AirFingerprint()
		}
		raw, _ := hex.DecodeString(f)
		buf = append(buf, raw...)
	}
	i16 := func(xs ...int64) {
		for _, x := range xs {
			buf = binary.LittleEndian.AppendUint16(buf, uint16(int16(x)))
		}
	}
	for _, b := range bodies {
		buf = append(append(buf, b.ID...), 0, map[contracts.WaterBodyKind]byte{contracts.WaterBodyKindSea: 0, contracts.WaterBodyKindSpring: 1, contracts.WaterBodyKindPool: 2}[b.Kind])
		i16(b.Anchor.X, b.Anchor.Y, b.Anchor.Z)
		buf = binary.LittleEndian.AppendUint32(buf, uint32(int32(b.LevelMm)))
		volume, inflow := int64(-1), int64(-1)
		if b.VolumeLiters != nil {
			volume = *b.VolumeLiters
		}
		if b.InflowLitersPerTick != nil {
			inflow = *b.InflowLitersPerTick
		}
		buf = binary.LittleEndian.AppendUint64(buf, uint64(volume))
		buf = binary.LittleEndian.AppendUint32(buf, uint32(int32(inflow)))
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(b.Falls)))
		for _, f := range b.Falls {
			i16(f.At.X, f.At.Y, f.At.Z)
			buf = append(append(buf, f.To...), 0)
		}
	}
	return hash8(buf)
}

// The schema bounds water at 256 bodies, so the vectors cannot carry more. The
// region labels rely on the bound, so the codec checks it on its own.
func TestRejectsMoreThan256Bodies(t *testing.T) {
	v := loadVectors(t)
	w := decodeWorld(t, v.WorldCases[0].World)
	for len(w.Water) <= maxBodies {
		w.Water = append(w.Water, w.Water[0])
	}
	mustSay(t, ValidateWorld(w, rulesWith(t, w.Volume)), "blocks: water has 257 bodies, more than 256")
}

// Messages print numbers as JavaScript's String(n) does, so both languages
// print the same text.
func TestNumbersPrintAsJavaScriptDoes(t *testing.T) {
	v := loadVectors(t)
	if len(v.NumberTexts) == 0 {
		t.Fatal("no numberTexts in the vectors")
	}
	for _, c := range v.NumberTexts {
		if got := jsNumber(c.Value); got != c.Text {
			t.Errorf("jsNumber(%v) = %q, JavaScript prints %q", c.Value, got, c.Text)
		}
	}
}

// TestFingerprintSnowParity pins the format 3 fingerprint of a snowy world with
// a frozen body against the independent generator, and shows that the snow list
// and the frozen flag each change it. The TypeScript codec reads the same
// vectors.
func TestFingerprintSnowParity(t *testing.T) {
	v := loadVectors(t)
	var snowy, bare, thawed, holed *fingerprintCase
	for i, c := range v.FingerprintCases {
		switch {
		case strings.HasPrefix(c.Name, "snow patches and a frozen body"):
			snowy = &v.FingerprintCases[i]
		case strings.HasPrefix(c.Name, "the same chunks and bodies without snow"):
			bare = &v.FingerprintCases[i]
		case strings.HasPrefix(c.Name, "the same chunks, snow and bodies with the pool thawed"):
			thawed = &v.FingerprintCases[i]
		case strings.HasPrefix(c.Name, "the same chunks, snow and bodies with two holes in the ice"):
			holed = &v.FingerprintCases[i]
		}
	}
	if snowy == nil || bare == nil || thawed == nil || holed == nil || len(snowy.Snow) != 4 {
		t.Fatal("the vectors lack the snow fingerprint cases")
	}
	frozen := 0
	for _, b := range snowy.Water {
		if b.Frozen != nil && *b.Frozen {
			frozen++
		}
	}
	if frozen != 1 {
		t.Fatalf("%d frozen bodies in the snowy case, want 1", frozen)
	}
	got := WorldFingerprint(snowy.ChunkFingerprints, snowy.Water, nil, nil, snowy.Snow)
	if got != snowy.WorldFingerprint {
		t.Fatalf("snowy world fingerprint %s, want %s", got, snowy.WorldFingerprint)
	}
	if WorldFingerprint(bare.ChunkFingerprints, bare.Water, nil, nil, nil) != bare.WorldFingerprint ||
		WorldFingerprint(holed.ChunkFingerprints, holed.Water, nil, nil, holed.Snow) != holed.WorldFingerprint ||
		WorldFingerprint(thawed.ChunkFingerprints, thawed.Water, nil, nil, thawed.Snow) != thawed.WorldFingerprint {
		t.Fatal("a derived fingerprint differs from the vector")
	}
	if got == bare.WorldFingerprint || got == thawed.WorldFingerprint || bare.WorldFingerprint == thawed.WorldFingerprint {
		t.Fatal("snow and the frozen flag must each change the fingerprint")
	}
	snowy.Snow[0].Level = 2
	if WorldFingerprint(snowy.ChunkFingerprints, snowy.Water, nil, nil, snowy.Snow) == got {
		t.Fatal("a patch level does not change the fingerprint")
	}
}

// TestFingerprintBareParity pins the format 3 fingerprint of a bare plant and
// of the same plant in leaf against the independent generator: the bare flag
// is one byte per plant, so it alone changes the fingerprint. The TypeScript
// codec reads the same vectors.
func TestFingerprintBareParity(t *testing.T) {
	v := loadVectors(t)
	var bare, leafed *worldCase
	for i, c := range v.WorldCases {
		switch c.Name {
		case "format 3 a bare plant":
			bare = &v.WorldCases[i]
		case "format 3 the same plant in leaf":
			leafed = &v.WorldCases[i]
		}
	}
	if bare == nil || leafed == nil {
		t.Fatal("the vectors lack the bare plant cases")
	}
	var w, l contracts.BlockWorld
	if err := json.Unmarshal(bare.World, &w); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(leafed.World, &l); err != nil {
		t.Fatal(err)
	}
	if len(w.Plants) != 1 || w.Plants[0].Bare == nil || !*w.Plants[0].Bare || len(l.Plants) != 1 || l.Plants[0].Bare != nil {
		t.Fatal("the bare cases do not hold one plant, bare and in leaf")
	}
	got := WorldFingerprint(bare.ChunkFingerprint, w.Water, w.Props, w.Plants, nil)
	if got != bare.WorldFingerprint || got != w.Fingerprint {
		t.Fatalf("bare plant world fingerprint %s, want %s", got, bare.WorldFingerprint)
	}
	if WorldFingerprint(leafed.ChunkFingerprint, l.Water, l.Props, l.Plants, nil) != leafed.WorldFingerprint {
		t.Fatal("the leafed plant's fingerprint differs from the vector")
	}
	if bare.WorldFingerprint == leafed.WorldFingerprint {
		t.Fatal("the bare flag must change the fingerprint")
	}
	w.Plants[0].Bare = nil
	if WorldFingerprint(bare.ChunkFingerprint, w.Water, w.Props, w.Plants, nil) != leafed.WorldFingerprint {
		t.Fatal("clearing bare does not give the leafed fingerprint")
	}
}

// A world with no snow and no frozen body hashes to the value the TypeScript
// codec pins for it, whether the chunk is omitted or empty.
func TestFingerprintEmptyWorldParity(t *testing.T) {
	if got := WorldFingerprint([]string{""}, nil, nil, nil, nil); got != "01ade049a80376cb" {
		t.Fatalf("empty world fingerprint %s", got)
	}
}
