package blocks

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
)

// A generation identifies the writer of a private chunk. Cloning revokes that
// generation. Both branches then detach only the chunks they actually edit.
type generation struct{ marker byte }
type chunk struct {
	owner                         *generation
	uniform                       uint16
	cells                         []uint16
	wet                           []byte
	revision                      c.EventCursor
	fingerprint, data, encodedWet string
}
type Volume struct {
	rules       c.BlockRules
	materials   []c.BlockMaterialSlug
	water       []c.WaterBody
	chunks      []*chunk
	nx, nz      int
	owner       *generation
	fingerprint string
}

var pristine = chunk{fingerprint: AirFingerprint(), data: EncodeRuns(make([]uint16, ChunkCells))}

func NewVolume(w c.BlockWorld, r c.BlockRules) (*Volume, error) {
	if err := ValidateRules(r); err != nil {
		return nil, err
	}
	if err := ValidateWorld(w, r); err != nil {
		return nil, err
	}
	if err := VerifyFingerprints(w); err != nil {
		return nil, err
	}
	nx, ny, nz, _ := volumeGrid(w.Volume)
	r.Materials = slices.Clone(r.Materials)
	v := &Volume{rules: r, materials: slices.Clone(w.Materials), water: copyWater(w.Water), chunks: make([]*chunk, nx*ny*nz), nx: int(nx), nz: int(nz)}
	for i := range v.chunks {
		v.chunks[i] = &pristine
	}
	err := walkChunks(w, func(src c.BlockChunk, cells []uint16, wet []byte) error {
		ch := &chunk{uniform: cells[0], wet: wet, revision: src.Revision, fingerprint: src.Fingerprint, data: src.Data}
		if src.Wet != nil {
			ch.encodedWet = *src.Wet
		}
		for _, m := range cells {
			if m != ch.uniform {
				ch.cells = cells
				break
			}
		}
		v.chunks[src.I] = ch
		return nil
	})
	return v, err
}
func copyWater(in []c.WaterBody) []c.WaterBody {
	out := slices.Clone(in)
	for i, b := range in {
		out[i].Falls = slices.Clone(b.Falls)
		out[i].Pending = slices.Clone(b.Pending)
		out[i].Holes = slices.Clone(b.Holes)
		if b.VolumeLiters != nil {
			n := *b.VolumeLiters
			out[i].VolumeLiters = &n
		}
		if b.InflowLitersPerTick != nil {
			n := *b.InflowLitersPerTick
			out[i].InflowLitersPerTick = &n
		}
	}
	return out
}
func (v *Volume) Clone() *Volume {
	if v.owner != nil {
		v.owner = nil
	}
	out := *v
	out.chunks = slices.Clone(v.chunks)
	return &out
}
func (v *Volume) Size() (int, int, int) {
	s := v.rules.Volume.Size
	return int(s.X), int(s.Y), int(s.Z)
}
func (v *Volume) ChunkCount() int { return len(v.chunks) }
func (v *Volume) Inside(x, y, z int) bool {
	w, h, d := v.Size()
	return x >= 0 && x < w && y >= 0 && y < h && z >= 0 && z < d
}
func (v *Volume) ChunkOf(x, y, z int) int           { return (x >> 4) + v.nx*((z>>4)+v.nz*(y>>4)) }
func (v *Volume) Spec() c.BlockVolumeSpec           { return v.rules.Volume }
func (v *Volume) Materials() []c.BlockMaterialSlug  { return slices.Clone(v.materials) }
func (v *Volume) Category(m uint16) c.BlockCategory { return v.rules.Materials[m].Category }
func (v *Volume) Water() []c.WaterBody              { return copyWater(v.water) }
func (v *Volume) At(x, y, z int) uint16 {
	ch := v.chunks[v.ChunkOf(x, y, z)]
	if ch.cells == nil {
		return ch.uniform
	}
	return ch.cells[CellIndex(x&15, y&15, z&15)]
}
func (v *Volume) Wet(x, y, z int) bool {
	ch := v.chunks[v.ChunkOf(x, y, z)]
	i := CellIndex(x&15, y&15, z&15)
	return ch.wet != nil && ch.wet[i/8]&(1<<uint(i%8)) != 0
}
func (v *Volume) owned(i int) *chunk {
	if v.owner == nil {
		v.owner = &generation{}
	}
	if ch := v.chunks[i]; ch.owner == v.owner {
		return ch
	}
	out := *v.chunks[i]
	out.owner = v.owner
	out.cells = slices.Clone(out.cells)
	out.wet = slices.Clone(out.wet)
	v.chunks[i] = &out
	return &out
}
func (ch *chunk) expanded() []uint16 {
	if ch.cells != nil {
		return ch.cells
	}
	cells := make([]uint16, ChunkCells)
	for i := range cells {
		cells[i] = ch.uniform
	}
	return cells
}
func (v *Volume) Set(x, y, z int, m uint16) bool {
	if !v.Inside(x, y, z) || int(m) >= len(v.materials) || v.At(x, y, z) == m {
		return false
	}
	ch := v.owned(v.ChunkOf(x, y, z))
	i := CellIndex(x&15, y&15, z&15)
	ch.cells = ch.expanded()
	ch.cells[i] = m
	ch.data = ""
	ch.fingerprint = ""
	v.fingerprint = ""
	if !v.rules.Materials[m].Wettable && ch.wet != nil {
		ch.wet[i/8] &^= 1 << uint(i%8)
		ch.encodedWet = ""
	}
	return true
}
func (v *Volume) SetWet(x, y, z int, wet bool) bool {
	if !v.Inside(x, y, z) || !v.rules.Materials[v.At(x, y, z)].Wettable || v.Wet(x, y, z) == wet {
		return false
	}
	ch := v.owned(v.ChunkOf(x, y, z))
	if ch.wet == nil {
		ch.wet = make([]byte, WetBytes)
	}
	i := CellIndex(x&15, y&15, z&15)
	ch.wet[i/8] ^= 1 << uint(i%8)
	ch.encodedWet = ""
	ch.fingerprint = ""
	v.fingerprint = ""
	return true
}

// SetWater replaces the body list with a copy of bodies and clears the cached
// terrain fingerprint, which covers the bodies. It validates nothing: the
// caller keeps the bodies consistent with the cells. Clones share the old
// list, which is never written in place.
func (v *Volume) SetWater(bodies []c.WaterBody) {
	v.water = copyWater(bodies)
	v.fingerprint = ""
}
func (v *Volume) ChunkRevision(i int) c.EventCursor { return v.chunks[i].revision }
func (v *Volume) SetChunkRevision(i int, rev c.EventCursor) {
	if v.ChunkRevision(i) != rev {
		v.owned(i).revision = rev
	}
}
func (v *Volume) ChunkFingerprint(i int) string {
	ch := v.chunks[i]
	if ch.fingerprint == "" {
		ch = v.owned(i)
		ch.fingerprint = ChunkFingerprint(ch.expanded(), ch.wet)
	}
	return ch.fingerprint
}

// Fingerprint covers only chunks and water (ADR 0012).
func (v *Volume) Fingerprint() string {
	if v.fingerprint == "" {
		fps := make([]string, len(v.chunks))
		for i := range fps {
			fps[i] = v.ChunkFingerprint(i)
		}
		v.fingerprint = terrainDigest(fps, v.water)
	}
	return v.fingerprint
}
func (v *Volume) encode(i int) c.BlockChunk {
	fp := v.ChunkFingerprint(i)
	ch := v.chunks[i]
	if ch.data == "" {
		ch = v.owned(i)
		ch.data = EncodeRuns(ch.expanded())
	}
	if ch.wet != nil && ch.encodedWet == "" {
		ch = v.owned(i)
		ch.encodedWet = EncodeWet(ch.wet)
		if ch.encodedWet == "" {
			ch.wet = nil
		}
	}
	out := c.BlockChunk{I: int64(i), Revision: ch.revision, Fingerprint: fp, Data: ch.data}
	if ch.encodedWet != "" {
		wet := ch.encodedWet
		out.Wet = &wet
	}
	return out
}
func (v *Volume) Chunks(indices []int) ([]c.BlockChunk, error) {
	out := []c.BlockChunk{}
	if indices == nil {
		for i, ch := range v.chunks {
			if ch.revision != 0 || v.ChunkFingerprint(i) != AirFingerprint() {
				out = append(out, v.encode(i))
			}
		}
		return out, nil
	}
	last := -1
	for _, i := range indices {
		if i <= last || i >= len(v.chunks) {
			return nil, fmt.Errorf("blocks: chunk %d out of range or not strictly ascending", i)
		}
		out = append(out, v.encode(i))
		last = i
	}
	return out, nil
}
func (v *Volume) Diff(start *Volume) []c.BlockChunk {
	out := []c.BlockChunk{}
	for i, ch := range v.chunks {
		if ch != start.chunks[i] && (ch.revision != start.ChunkRevision(i) || v.ChunkFingerprint(i) != start.ChunkFingerprint(i)) {
			out = append(out, v.encode(i))
		}
	}
	return out
}
func RestoreVolume(start *Volume, diff []c.BlockChunk, water []c.WaterBody) (*Volume, error) {
	// Reassemble in index order, including explicit air replacements, before
	// checking water connectivity and the claimed chunk fingerprints.
	last := int64(-1)
	for _, d := range diff {
		if d.I <= last || d.I >= int64(start.ChunkCount()) {
			return nil, fmt.Errorf("blocks: chunk %d out of range or not strictly ascending", d.I)
		}
		if _, err := c.Encode(d); err != nil {
			return nil, fmt.Errorf("blocks: chunk %d: %w", d.I, err)
		}
		last = d.I
	}
	for _, body := range water {
		if _, err := c.Encode(body); err != nil {
			return nil, fmt.Errorf("blocks: water body %q: %w", body.ID, err)
		}
	}
	full := c.BlockWorld{Format: 3, Volume: start.Spec(), Materials: start.materials, Water: water}
	fps := make([]string, start.ChunkCount())
	next := 0
	for i := range fps {
		var entry c.BlockChunk
		if next < len(diff) && diff[next].I == int64(i) {
			entry = diff[next]
			next++
		} else {
			if start.ChunkRevision(i) == 0 && start.ChunkFingerprint(i) == AirFingerprint() {
				continue
			}
			entry = start.encode(i)
		}
		full.Chunks = append(full.Chunks, entry)
		fps[i] = entry.Fingerprint
	}
	// Verify the encoded fingerprints before WorldFingerprint sees them.
	if err := ValidateWorld(full, start.rules); err != nil {
		return nil, err
	}
	full.Fingerprint = WorldFingerprint(fps, water, nil, nil, nil)
	if err := VerifyFingerprints(full); err != nil {
		return nil, err
	}
	v := start.Clone()
	v.water = copyWater(water)
	v.fingerprint = terrainDigest(fps, water)
	for _, d := range diff {
		cells, _ := DecodeRuns(d.Data, len(v.materials))
		ch := &chunk{data: d.Data, revision: d.Revision, fingerprint: d.Fingerprint, uniform: cells[0]}
		for _, m := range cells {
			if m != ch.uniform {
				ch.cells = cells
				break
			}
		}
		if d.Wet != nil {
			ch.encodedWet = *d.Wet
			ch.wet, _ = DecodeWet(*d.Wet)
		}
		v.chunks[d.I] = ch
	}
	return v, nil
}
