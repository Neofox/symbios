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

// decodeBase64Strict decodes standard padded base64. It rejects whitespace,
// characters outside RFC 4648 section 4, missing or misplaced padding and
// non-zero trailing bits. (Go's own decoder silently skips line breaks, so the
// check is spelled out here and mirrored in TypeScript.)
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
	slices.SortStableFunc(bodies, func(a, b contracts.WaterBody) int { return strings.Compare(string(a.ID), string(b.ID)) })
	var buf bytes.Buffer
	for i, c := range chunks {
		if c == "" {
			c = airFingerprint
		}
		raw, err := hex.DecodeString(c)
		if err != nil || len(raw) != 8 || strings.ToLower(c) != c {
			panic(fmt.Sprintf(`blocks: chunk %d fingerprint "%s" is not 16 lowercase hex characters`, i, c))
		}
		buf.Write(raw)
	}
	int16s := func(xs ...int64) {
		for _, x := range xs {
			buf.Write(binary.LittleEndian.AppendUint16(nil, uint16(int16(x))))
		}
	}
	for _, b := range bodies {
		buf.WriteString(string(b.ID))
		buf.WriteByte(0)
		switch b.Kind {
		case contracts.WaterBodyKindSea:
			buf.WriteByte(0)
		case contracts.WaterBodyKindSpring:
			buf.WriteByte(1)
		default:
			buf.WriteByte(2)
		}
		int16s(b.Anchor.X, b.Anchor.Y, b.Anchor.Z)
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
			int16s(f.At.X, f.At.Y, f.At.Z)
			buf.WriteString(string(f.To))
			buf.WriteByte(0)
		}
	}
	return hash8(buf.Bytes())
}

// volumeGrid checks that the volume is cut into whole chunks of the codec's
// size and returns the number of chunks along each axis. Nothing is sized from
// the volume before this check.
func volumeGrid(v contracts.BlockVolumeSpec) (nx, ny, nz int64, err error) {
	if v.ChunkSize != ChunkSize {
		return 0, 0, 0, fmt.Errorf("blocks: volume chunkSize is %d, the codec fixes it at %d", v.ChunkSize, ChunkSize)
	}
	s := v.Size
	if s.X < 1 || s.Y < 1 || s.Z < 1 || s.X%ChunkSize != 0 || s.Y%ChunkSize != 0 || s.Z%ChunkSize != 0 {
		return 0, 0, 0, fmt.Errorf("blocks: volume size %dx%dx%d is not a positive multiple of chunkSize %d", s.X, s.Y, s.Z, ChunkSize)
	}
	return s.X / ChunkSize, s.Y / ChunkSize, s.Z / ChunkSize, nil
}

// walkChunks checks the chunk list (ascending, unique, in range, decodable)
// and calls visit for every chunk with its decoded values and wet bits (nil
// when dry).
func walkChunks(w contracts.BlockWorld, visit func(c contracts.BlockChunk, values []uint16, wet []byte) error) error {
	nx, ny, nz, err := volumeGrid(w.Volume)
	if err != nil {
		return err
	}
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

// maxBodies is the schema's bound on water bodies. Region labels rely on it.
const maxBodies = 256

// unassigned labels a water cell that no body's region holds yet.
const unassigned = 0xffff

// waterCells labels the water cells of the chunks that hold water: 0 for a
// cell that is not water, unassigned, or the index + 1 of the body whose
// region holds it. Omitted chunks and chunks without water have no labels.
type waterCells struct {
	size   contracts.BlockExtent
	nx, nz int64
	slot   []int32    // chunk index -> index into labels and chunks, or -1
	labels [][]uint16 // per chunk with water, by cell index
	chunks []int64    // the chunk index of each labels entry, ascending
}

// at returns the label of the cell at (x, y, z), which must lie inside the
// volume, or nil when its chunk holds no water.
func (g *waterCells) at(x, y, z int64) *uint16 {
	s := g.slot[(x>>4)+g.nx*((z>>4)+g.nz*(y>>4))]
	if s < 0 {
		return nil
	}
	return &g.labels[s][(x&15)+ChunkSize*((z&15)+ChunkSize*(y&15))]
}

// position is the block position of cell i of chunk c.
func (g *waterCells) position(c int64, i int) (x, y, z int64) {
	cx, cz, cy := c%g.nx, c/g.nx%g.nz, c/(g.nx*g.nz)
	return cx*ChunkSize + int64(i&15), cy*ChunkSize + int64(i>>8), cz*ChunkSize + int64(i>>4&15)
}

func inVolume(s contracts.BlockExtent, p contracts.BlockPos) bool {
	return p.X >= 0 && p.X < s.X && p.Y >= 0 && p.Y < s.Y && p.Z >= 0 && p.Z < s.Z
}

// sameVolume names the first field, in schema order, where the world's volume
// differs from the rules'.
func sameVolume(w, r contracts.BlockVolumeSpec) error {
	origin := func(o contracts.Vec3) string {
		return "(" + jsNumber(float64(o.X)) + "," + jsNumber(float64(o.Y)) + "," + jsNumber(float64(o.Z)) + ")"
	}
	size := func(s contracts.BlockExtent) string { return fmt.Sprintf("%dx%dx%d", s.X, s.Y, s.Z) }
	switch {
	case w.Origin != r.Origin:
		return fmt.Errorf("blocks: volume origin %s does not match the rules' origin %s", origin(w.Origin), origin(r.Origin))
	case w.BlockMeters != r.BlockMeters:
		return fmt.Errorf("blocks: volume blockMeters %s does not match the rules' blockMeters %s", jsNumber(w.BlockMeters), jsNumber(r.BlockMeters))
	case w.Size != r.Size:
		return fmt.Errorf("blocks: volume size %s does not match the rules' size %s", size(w.Size), size(r.Size))
	case w.ChunkSize != r.ChunkSize:
		return fmt.Errorf("blocks: volume chunkSize %d does not match the rules' chunkSize %d", w.ChunkSize, r.ChunkSize)
	}
	return nil
}

// ValidateWorld validates a full download against the rules, in this order
// (ADR 0012, "Decoding"):
//
//  1. The volume equals the rules', field by field: origin, blockMeters, size,
//     chunkSize. The material table equals the rules'.
//  2. The chunk list is ascending, unique, in range and decodable, and wet
//     bits are set only on cells whose material is wettable.
//  3. There are at most 256 bodies, the schema's bound. Then, per body in
//     order: its id is unique and ascending by bytes, and it is not a second
//     sea.
//  4. Kind fields: a sea has neither volumeLiters nor inflowLitersPerTick, a
//     spring has inflowLitersPerTick only, a pool has volumeLiters only.
//  5. Every anchor is a water cell (a cell whose material is fluid) inside the
//     volume.
//  6. Each body's region, the 6-connected component of water cells that
//     contains its anchor, holds no other body's anchor, and the anchor is its
//     smallest volume cell index.
//  7. Every water cell lies in a region.
//  8. Falls: to is another body, which exists and has a lower level; at is a
//     cell of this body's region; the list is strictly ascending in canonical
//     order.
//
// Fingerprints are checked by VerifyFingerprints.
func ValidateWorld(w contracts.BlockWorld, r contracts.BlockRules) error {
	if err := sameVolume(w.Volume, r.Volume); err != nil {
		return err
	}
	if len(w.Materials) != len(r.Materials) {
		return fmt.Errorf("blocks: materials has %d entries, the rules have %d", len(w.Materials), len(r.Materials))
	}
	fluid := make([]bool, len(r.Materials))
	wettable := make([]bool, len(r.Materials))
	for i, m := range w.Materials {
		if m != r.Materials[i].Slug {
			return fmt.Errorf(`blocks: materials[%d] is "%s", the rules say "%s"`, i, m, r.Materials[i].Slug)
		}
		fluid[i] = r.Materials[i].Category == contracts.BlockCategoryFluid
		wettable[i] = r.Materials[i].Wettable
	}

	// Chunks: decode, check wet bits, label water cells.
	nx, ny, nz, err := volumeGrid(w.Volume)
	if err != nil {
		return err
	}
	size := w.Volume.Size
	water := &waterCells{size: size, nx: nx, nz: nz, slot: make([]int32, nx*ny*nz)}
	for i := range water.slot {
		water.slot[i] = -1
	}
	err = walkChunks(w, func(c contracts.BlockChunk, values []uint16, wet []byte) error {
		for b, bits := range wet {
			for k := 0; bits != 0; k, bits = k+1, bits>>1 {
				if bits&1 == 0 {
					continue
				}
				if m := values[b<<3|k]; !wettable[m] {
					x, y, z := water.position(c.I, b<<3|k)
					return fmt.Errorf(`blocks: chunk %d: wet cell (%d,%d,%d) is "%s", which is not wettable`, c.I, x, y, z, w.Materials[m])
				}
			}
		}
		var labels []uint16
		for i, m := range values {
			if fluid[m] {
				if labels == nil {
					labels = make([]uint16, ChunkCells)
				}
				labels[i] = unassigned
			}
		}
		if labels != nil {
			water.slot[c.I] = int32(len(water.labels))
			water.labels = append(water.labels, labels)
			water.chunks = append(water.chunks, c.I)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// The body list.
	if len(w.Water) > maxBodies {
		return fmt.Errorf("blocks: water has %d bodies, more than %d", len(w.Water), maxBodies)
	}
	index := make(map[contracts.WaterBodyID]int, len(w.Water))
	sea := -1
	for i, b := range w.Water {
		if i > 0 {
			switch prev := w.Water[i-1].ID; {
			case b.ID == prev:
				return fmt.Errorf(`blocks: water body "%s": duplicate id`, b.ID)
			case b.ID < prev:
				return fmt.Errorf(`blocks: water body "%s" is out of order after "%s": bodies are ascending by id bytes`, b.ID, prev)
			}
		}
		if b.Kind == contracts.WaterBodyKindSea {
			if sea >= 0 {
				return fmt.Errorf(`blocks: water body "%s": a second sea after "%s"; at most one body is a sea`, b.ID, w.Water[sea].ID)
			}
			sea = i
		}
		index[b.ID] = i
	}

	// Kind fields.
	for _, b := range w.Water {
		wantVolume := b.Kind == contracts.WaterBodyKindPool
		wantInflow := b.Kind == contracts.WaterBodyKindSpring
		for _, f := range []struct {
			name      string
			has, want bool
		}{{"volumeLiters", b.VolumeLiters != nil, wantVolume}, {"inflowLitersPerTick", b.InflowLitersPerTick != nil, wantInflow}} {
			if f.has && !f.want {
				return fmt.Errorf(`blocks: water body "%s": kind %s forbids %s`, b.ID, b.Kind, f.name)
			}
			if !f.has && f.want {
				return fmt.Errorf(`blocks: water body "%s": kind %s requires %s`, b.ID, b.Kind, f.name)
			}
		}
	}

	// Anchors.
	for _, b := range w.Water {
		a := b.Anchor
		if !inVolume(size, a) {
			return fmt.Errorf(`blocks: water body "%s": anchor (%d,%d,%d) is outside the volume`, b.ID, a.X, a.Y, a.Z)
		}
		if l := water.at(a.X, a.Y, a.Z); l == nil || *l == 0 {
			return fmt.Errorf(`blocks: water body "%s": anchor (%d,%d,%d) is not a water cell`, b.ID, a.X, a.Y, a.Z)
		}
	}

	// Regions: a flood fill from each anchor over 6-adjacent water cells. A
	// region that reached an earlier body's anchor would have been refused at
	// that body, so every fill starts on an unassigned cell.
	steps := [6][3]int64{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}}
	var queue []int64
	for k, b := range w.Water {
		label := uint16(k + 1)
		a := b.Anchor
		start := a.X + size.X*(a.Z+size.Z*a.Y)
		*water.at(a.X, a.Y, a.Z) = label
		queue = append(queue[:0], start)
		least := start
		for head := 0; head < len(queue); head++ {
			p := queue[head]
			x, z, y := p%size.X, p/size.X%size.Z, p/(size.X*size.Z)
			for _, d := range steps {
				nx, ny, nz := x+d[0], y+d[1], z+d[2]
				if nx < 0 || ny < 0 || nz < 0 || nx >= size.X || ny >= size.Y || nz >= size.Z {
					continue
				}
				if l := water.at(nx, ny, nz); l != nil && *l == unassigned {
					*l = label
					q := nx + size.X*(nz+size.Z*ny)
					queue = append(queue, q)
					least = min(least, q)
				}
			}
		}
		for j, o := range w.Water {
			if j != k && *water.at(o.Anchor.X, o.Anchor.Y, o.Anchor.Z) == label {
				return fmt.Errorf(`blocks: water body "%s": its region holds the anchor of water body "%s"; bodies that touch are one body`, b.ID, o.ID)
			}
		}
		if least != start {
			x, z, y := least%size.X, least/size.X%size.Z, least/(size.X*size.Z)
			return fmt.Errorf(`blocks: water body "%s": anchor (%d,%d,%d) is not the smallest cell of its region; (%d,%d,%d) is`, b.ID, a.X, a.Y, a.Z, x, y, z)
		}
	}

	// No orphan water.
	for s, labels := range water.labels {
		for i, l := range labels {
			if l == unassigned {
				x, y, z := water.position(water.chunks[s], i)
				return fmt.Errorf("blocks: chunk %d: water cell (%d,%d,%d) lies in no water body's region", water.chunks[s], x, y, z)
			}
		}
	}

	// Falls.
	for k, b := range w.Water {
		label := uint16(k + 1)
		prevCell := int64(-1)
		prevTo := contracts.WaterBodyID("")
		for j, f := range b.Falls {
			if f.To == b.ID {
				return fmt.Errorf(`blocks: water body "%s": fall %d targets its own body`, b.ID, j)
			}
			t, ok := index[f.To]
			if !ok {
				return fmt.Errorf(`blocks: water body "%s": fall %d targets unknown body "%s"`, b.ID, j, f.To)
			}
			if level := w.Water[t].LevelMm; level >= b.LevelMm {
				return fmt.Errorf(`blocks: water body "%s": fall %d targets "%s" at %d mm, not below this body's %d mm`, b.ID, j, f.To, level, b.LevelMm)
			}
			at := f.At
			if !inVolume(size, at) {
				return fmt.Errorf(`blocks: water body "%s": fall %d at (%d,%d,%d) is outside the volume`, b.ID, j, at.X, at.Y, at.Z)
			}
			if l := water.at(at.X, at.Y, at.Z); l == nil || *l != label {
				return fmt.Errorf(`blocks: water body "%s": fall %d at (%d,%d,%d) is not a cell of this body's region`, b.ID, j, at.X, at.Y, at.Z)
			}
			cell := at.X + size.X*(at.Z+size.Z*at.Y)
			if j > 0 && cell == prevCell && f.To == prevTo {
				return fmt.Errorf(`blocks: water body "%s": fall %d duplicates fall %d`, b.ID, j, j-1)
			}
			if j > 0 && (cell < prevCell || (cell == prevCell && f.To < prevTo)) {
				return fmt.Errorf(`blocks: water body "%s": fall %d is not in canonical order (by cell of at, then by to)`, b.ID, j)
			}
			prevCell, prevTo = cell, f.To
		}
	}
	return nil
}

// VerifyFingerprints recomputes every chunk fingerprint and the world
// fingerprint of a full download. The volume is checked first; the error
// names the first mismatching chunk index, or "world".
func VerifyFingerprints(w contracts.BlockWorld) error {
	nx, ny, nz, err := volumeGrid(w.Volume)
	if err != nil {
		return err
	}
	chunks := make([]string, nx*ny*nz)
	err = walkChunks(w, func(c contracts.BlockChunk, values []uint16, wet []byte) error {
		got := ChunkFingerprint(values, wet)
		if got != c.Fingerprint {
			return fmt.Errorf(`blocks: chunk %d: fingerprint is "%s", recomputed "%s"`, c.I, c.Fingerprint, got)
		}
		chunks[c.I] = got
		return nil
	})
	if err != nil {
		return err
	}
	if got := WorldFingerprint(chunks, w.Water); got != w.Fingerprint {
		return fmt.Errorf(`blocks: world fingerprint is "%s", recomputed "%s"`, w.Fingerprint, got)
	}
	return nil
}
