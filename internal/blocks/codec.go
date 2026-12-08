package blocks

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	contracts "symbios/generated/go/contracts"
)

// The chunk codec and fingerprints of ADR 0012. The byte layouts there are
// normative; the TypeScript twin in packages/contracts/src/blocks.ts
// implements the same text, and both are pinned by
// tests/contracts/testdata/block-vectors.json.
//
// Decoders accept exactly what the encoders produce. They reject; they never
// repair.

const (
	// ChunkSize is the edge of a chunk in blocks.
	ChunkSize = 16
	// ChunkCells is the number of cells in a chunk.
	ChunkCells = ChunkSize * ChunkSize * ChunkSize
	// WetBytes is the size of a packed wet bitset: cell i is bit i&7
	// (least significant first) of byte i>>3.
	WetBytes = ChunkCells / 8
)

// CellIndex is the index of cell (x, y, z) in a chunk: x fastest, then z,
// then y. Each argument must be in [0, ChunkSize).
func CellIndex(x, y, z int) int { return x + ChunkSize*(z+ChunkSize*y) }

// EncodeRuns run-encodes a chunk's material indices as base64 of little-endian
// uint16 (material, count) pairs. It panics unless len(values) == ChunkCells.
func EncodeRuns(values []uint16) string {
	if len(values) != ChunkCells {
		panic(fmt.Sprintf("blocks: EncodeRuns wants %d values, got %d", ChunkCells, len(values)))
	}
	return encodePairs(len(values), func(i int) uint16 { return values[i] })
}

func encodePairs(n int, at func(i int) uint16) string {
	var raw []byte
	for i := 0; i < n; {
		v := at(i)
		j := i + 1
		for j < n && at(j) == v {
			j++
		}
		raw = binary.LittleEndian.AppendUint16(raw, v)
		raw = binary.LittleEndian.AppendUint16(raw, uint16(j-i))
		i = j
	}
	return encodeBase64(raw)
}

const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

func encodeBase64(raw []byte) string {
	var sb strings.Builder
	for i := 0; i < len(raw); i += 3 {
		var b [3]byte
		n := copy(b[:], raw[i:])
		sb.WriteByte(alphabet[b[0]>>2])
		sb.WriteByte(alphabet[(b[0]&3)<<4|b[1]>>4])
		if n > 1 {
			sb.WriteByte(alphabet[(b[1]&15)<<2|b[2]>>6])
		} else {
			sb.WriteByte('=')
		}
		if n > 2 {
			sb.WriteByte(alphabet[b[2]&63])
		} else {
			sb.WriteByte('=')
		}
	}
	return sb.String()
}

// decodeBase64Strict decodes standard padded base64. It rejects whitespace,
// characters outside RFC 4648 section 4, missing or misplaced padding and
// non-zero trailing bits. (Go's own decoder silently skips line breaks, so the
// check is spelled out here and mirrored in TypeScript.)
// alphabetValue maps a byte to its 6-bit value, or -1 outside the alphabet.
var alphabetValue = func() (t [256]int8) {
	for i := range t {
		t[i] = -1
	}
	for i := 0; i < len(alphabet); i++ {
		t[alphabet[i]] = int8(i)
	}
	return t
}()

func decodeBase64Strict(s string) ([]byte, error) {
	val := &alphabetValue
	pad := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f':
			return nil, fmt.Errorf("base64 contains whitespace at offset %d", i)
		case c == '=':
			pad++
		case val[c] < 0:
			return nil, fmt.Errorf("base64 character at offset %d is outside the standard alphabet", i)
		case pad > 0:
			return nil, fmt.Errorf("base64 padding is malformed: data after '=' at offset %d", i)
		}
	}
	if len(s)%4 != 0 {
		return nil, fmt.Errorf("base64 length %d is not a multiple of 4 (padding required)", len(s))
	}
	if pad > 2 {
		return nil, fmt.Errorf("base64 padding is malformed: %d '=' characters", pad)
	}
	data := s[:len(s)-pad]
	out := make([]byte, 0, len(s)/4*3)
	for i := 0; i < len(data); i += 4 {
		var group uint32
		n := 0
		for k := i; k < i+4 && k < len(data); k++ {
			group = group<<6 | uint32(val[data[k]])
			n++
		}
		group <<= 6 * uint(4-n)
		switch n {
		case 4:
			out = append(out, byte(group>>16), byte(group>>8), byte(group))
		case 3:
			if group&0xff != 0 {
				return nil, fmt.Errorf("base64 trailing bits are not zero")
			}
			out = append(out, byte(group>>16), byte(group>>8))
		case 2:
			if group&0xffff != 0 {
				return nil, fmt.Errorf("base64 trailing bits are not zero")
			}
			out = append(out, byte(group>>16))
		default:
			return nil, fmt.Errorf("base64 padding is malformed: data length %d", len(data))
		}
	}
	return out, nil
}

type runPair struct{ value, count int }

// decodePairs decodes the run structure shared by chunk data and wet strings.
// valueErr reports a value that is out of range, or nil if it is fine.
func decodePairs(s string, valueErr func(v int) error) ([]runPair, error) {
	if s == "" {
		return nil, fmt.Errorf("empty run data")
	}
	raw, err := decodeBase64Strict(s)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || len(raw)%4 != 0 {
		return nil, fmt.Errorf("decoded length %d is not a non-zero multiple of 4", len(raw))
	}
	pairs := make([]runPair, 0, len(raw)/4)
	sum := 0
	for i := 0; i < len(raw); i += 4 {
		v := int(binary.LittleEndian.Uint16(raw[i:]))
		c := int(binary.LittleEndian.Uint16(raw[i+2:]))
		n := i / 4
		if c == 0 {
			return nil, fmt.Errorf("run %d has a zero count", n)
		}
		if n > 0 && pairs[n-1].value == v {
			return nil, fmt.Errorf("run %d repeats material %d of the previous run", n, v)
		}
		if err := valueErr(v); err != nil {
			return nil, fmt.Errorf("run %d: %w", n, err)
		}
		pairs = append(pairs, runPair{v, c})
		sum += c
	}
	if sum != ChunkCells {
		return nil, fmt.Errorf("run counts sum to %d, want %d", sum, ChunkCells)
	}
	return pairs, nil
}

// DecodeRuns decodes a chunk's run-encoded material indices. materials is the
// length of the material table; every index must be below it.
func DecodeRuns(s string, materials int) ([]uint16, error) {
	pairs, err := decodePairs(s, func(v int) error {
		if v >= materials {
			return fmt.Errorf("material %d is outside the table of %d", v, materials)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]uint16, 0, ChunkCells)
	for _, p := range pairs {
		for k := 0; k < p.count; k++ {
			out = append(out, uint16(p.value))
		}
	}
	return out, nil
}

// EncodeWet run-encodes a packed wet bitset (WetBytes bytes). It returns ""
// when every bit is zero: a dry chunk omits wet. It panics unless
// len(bits) == WetBytes.
func EncodeWet(bits []byte) string {
	if len(bits) != WetBytes {
		panic(fmt.Sprintf("blocks: EncodeWet wants %d bytes, got %d", WetBytes, len(bits)))
	}
	if !slicesAnyNonZero(bits) {
		return ""
	}
	return encodePairs(ChunkCells, func(i int) uint16 { return uint16(bits[i>>3]>>(uint(i)&7)) & 1 })
}

func slicesAnyNonZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return true
		}
	}
	return false
}

// DecodeWet decodes a wet string to the packed WetBytes bitset. The string is
// never empty and never encodes an all-dry chunk (a dry chunk omits wet).
func DecodeWet(s string) ([]byte, error) {
	if s == "" {
		return nil, fmt.Errorf("wet is empty; a dry chunk omits wet")
	}
	pairs, err := decodePairs(s, func(v int) error {
		if v > 1 {
			return fmt.Errorf("wet value %d is not 0 or 1", v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	bits := make([]byte, WetBytes)
	i := 0
	for _, p := range pairs {
		if p.value == 1 {
			for k := 0; k < p.count; k++ {
				bits[(i+k)>>3] |= 1 << (uint(i+k) & 7)
			}
		}
		i += p.count
	}
	if !slicesAnyNonZero(bits) {
		return nil, fmt.Errorf("wet is all dry; a dry chunk omits wet")
	}
	return bits, nil
}

func hash8(parts ...[]byte) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// ChunkFingerprint is the first 8 bytes, as 16 lowercase hex characters, of
// SHA-256 over the 4,096 little-endian uint16 material indices followed by the
// 512 packed wet bytes. wet may be nil, meaning dry. It panics unless
// len(values) == ChunkCells and wet is nil or WetBytes long.
func ChunkFingerprint(values []uint16, wet []byte) string {
	if len(values) != ChunkCells {
		panic(fmt.Sprintf("blocks: ChunkFingerprint wants %d values, got %d", ChunkCells, len(values)))
	}
	if wet == nil {
		wet = make([]byte, WetBytes)
	}
	if len(wet) != WetBytes {
		panic(fmt.Sprintf("blocks: ChunkFingerprint wants %d wet bytes, got %d", WetBytes, len(wet)))
	}
	raw := make([]byte, 0, ChunkCells*2)
	for _, v := range values {
		raw = binary.LittleEndian.AppendUint16(raw, v)
	}
	return hash8(raw, wet)
}

var airFingerprint = ChunkFingerprint(make([]uint16, ChunkCells), nil)

// AirFingerprint is the fingerprint of an all-air, dry chunk.
func AirFingerprint() string { return airFingerprint }

// WorldFingerprint is the world fingerprint of ADR 0012. chunks has one entry
// per chunk index of the volume, ascending; "" stands for an omitted chunk.
// Every other entry must be 16 lowercase hex characters (it panics
// otherwise). bodies are hashed in ascending id byte order, whatever order they
// are given in (the caller's slice is not modified).
func WorldFingerprint(chunks []string, bodies []contracts.WaterBody) string {
	bodies = slices.Clone(bodies)
	slices.SortStableFunc(bodies, func(a, b contracts.WaterBody) int { return strings.Compare(a.ID, b.ID) })
	var buf bytes.Buffer
	for i, c := range chunks {
		if c == "" {
			c = airFingerprint
		}
		raw, err := hex.DecodeString(c)
		if err != nil || len(raw) != 8 || strings.ToLower(c) != c {
			panic(fmt.Sprintf("blocks: chunk %d fingerprint %q is not 16 lowercase hex characters", i, c))
		}
		buf.Write(raw)
	}
	for _, b := range bodies {
		buf.WriteString(b.ID)
		buf.WriteByte(0)
		switch b.Kind {
		case contracts.WaterBodyKindSea:
			buf.WriteByte(0)
		case contracts.WaterBodyKindSpring:
			buf.WriteByte(1)
		default:
			buf.WriteByte(2)
		}
		buf.Write(binary.LittleEndian.AppendUint32(nil, uint32(int32(b.LevelMm))))
		volume := int64(-1)
		if b.VolumeLiters != nil {
			volume = *b.VolumeLiters
		}
		buf.Write(binary.LittleEndian.AppendUint64(nil, uint64(volume)))
		inflow := int64(-1)
		if b.InflowLitersPerTick != nil {
			inflow = *b.InflowLitersPerTick
		}
		buf.Write(binary.LittleEndian.AppendUint32(nil, uint32(int32(inflow))))
		buf.Write(binary.LittleEndian.AppendUint16(nil, uint16(len(b.Falls))))
		for _, f := range b.Falls {
			for _, c := range []int64{f.At.X, f.At.Y, f.At.Z} {
				buf.Write(binary.LittleEndian.AppendUint16(nil, uint16(int16(c))))
			}
			buf.WriteString(f.To)
			buf.WriteByte(0)
		}
	}
	return hash8(buf.Bytes())
}

// chunkGrid is the number of chunks along each axis of the volume.
func chunkGrid(v contracts.BlockVolumeSpec) (nx, ny, nz int64) {
	return v.Size.X / v.ChunkSize, v.Size.Y / v.ChunkSize, v.Size.Z / v.ChunkSize
}

// walkChunks checks the chunk list (ascending, unique, in range, decodable)
// and calls visit for every chunk with its decoded values and wet bits (nil
// when dry).
func walkChunks(w contracts.BlockWorld, visit func(c contracts.BlockChunk, values []uint16, wet []byte) error) error {
	if w.Volume.ChunkSize != ChunkSize {
		return fmt.Errorf("blocks: volume chunkSize is %d, the codec fixes it at %d", w.Volume.ChunkSize, ChunkSize)
	}
	nx, ny, nz := chunkGrid(w.Volume)
	count := nx * ny * nz
	prev := int64(-1)
	for _, c := range w.Chunks {
		switch {
		case c.I < 0 || c.I >= count:
			return fmt.Errorf("blocks: chunk %d: index is outside the chunk range [0, %d)", c.I, count)
		case c.I == prev:
			return fmt.Errorf("blocks: chunk %d: duplicate index", c.I)
		case c.I < prev:
			return fmt.Errorf("blocks: chunk %d: index is not ascending (follows chunk %d)", c.I, prev)
		}
		prev = c.I
		values, err := DecodeRuns(c.Data, len(w.Materials))
		if err != nil {
			return fmt.Errorf("blocks: chunk %d: data: %w", c.I, err)
		}
		var wet []byte
		if c.Wet != nil {
			if wet, err = DecodeWet(*c.Wet); err != nil {
				return fmt.Errorf("blocks: chunk %d: wet: %w", c.I, err)
			}
		}
		if visit != nil {
			if err := visit(c, values, wet); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateWorld validates a full download against the rules: the volume and
// material table must equal the rules', the chunk list must be ascending,
// unique, in range and decodable, water bodies must be unique, ascending by id
// bytes, with fall targets that exist, fall positions inside the volume and
// falls strictly ascending in canonical order (no duplicates). Fingerprints are checked by VerifyFingerprints.
func ValidateWorld(w contracts.BlockWorld, r contracts.BlockRules) error {
	if w.Volume != r.Volume {
		return fmt.Errorf("blocks: volume %+v does not match the rules' volume %+v", w.Volume, r.Volume)
	}
	if len(w.Materials) != len(r.Materials) {
		return fmt.Errorf("blocks: materials has %d entries, the rules have %d", len(w.Materials), len(r.Materials))
	}
	for i, m := range w.Materials {
		if m != r.Materials[i].Slug {
			return fmt.Errorf("blocks: materials[%d] is %q, the rules say %q", i, m, r.Materials[i].Slug)
		}
	}
	if err := walkChunks(w, nil); err != nil {
		return err
	}
	ids := make(map[string]bool, len(w.Water))
	for _, b := range w.Water {
		ids[b.ID] = true
	}
	size := w.Volume.Size
	for i, b := range w.Water {
		if i > 0 {
			switch prev := w.Water[i-1].ID; {
			case b.ID == prev:
				return fmt.Errorf("blocks: water body %q: duplicate id", b.ID)
			case b.ID < prev:
				return fmt.Errorf("blocks: water body %q is out of order after %q: bodies are ascending by id bytes", b.ID, prev)
			}
		}
		prevCell := int64(-1)
		prevTo := ""
		for j, f := range b.Falls {
			if !ids[f.To] {
				return fmt.Errorf("blocks: water body %q: fall %d targets unknown body %q", b.ID, j, f.To)
			}
			at := f.At
			if at.X < 0 || at.X >= size.X || at.Y < 0 || at.Y >= size.Y || at.Z < 0 || at.Z >= size.Z {
				return fmt.Errorf("blocks: water body %q: fall %d at (%d,%d,%d) is outside the volume", b.ID, j, at.X, at.Y, at.Z)
			}
			cell := at.X + size.X*(at.Z+size.Z*at.Y)
			if j > 0 && cell == prevCell && f.To == prevTo {
				return fmt.Errorf("blocks: water body %q: fall %d duplicates fall %d", b.ID, j, j-1)
			}
			if j > 0 && (cell < prevCell || (cell == prevCell && f.To < prevTo)) {
				return fmt.Errorf("blocks: water body %q: fall %d is not in canonical order (by cell of at, then by to)", b.ID, j)
			}
			prevCell, prevTo = cell, f.To
		}
	}
	return nil
}

// VerifyFingerprints recomputes every chunk fingerprint and the world
// fingerprint of a full download. The error names the first mismatching chunk
// index, or "world".
func VerifyFingerprints(w contracts.BlockWorld) error {
	if w.Volume.ChunkSize != ChunkSize {
		return fmt.Errorf("blocks: volume chunkSize is %d, the codec fixes it at %d", w.Volume.ChunkSize, ChunkSize)
	}
	nx, ny, nz := chunkGrid(w.Volume)
	chunks := make([]string, nx*ny*nz)
	err := walkChunks(w, func(c contracts.BlockChunk, values []uint16, wet []byte) error {
		got := ChunkFingerprint(values, wet)
		if got != c.Fingerprint {
			return fmt.Errorf("blocks: chunk %d: fingerprint is %q, recomputed %q", c.I, c.Fingerprint, got)
		}
		chunks[c.I] = got
		return nil
	})
	if err != nil {
		return err
	}
	if got := WorldFingerprint(chunks, w.Water); got != w.Fingerprint {
		return fmt.Errorf("blocks: world fingerprint is %q, recomputed %q", w.Fingerprint, got)
	}
	return nil
}
