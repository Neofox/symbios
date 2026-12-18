package world

import (
	"encoding/binary"
	"fmt"
	"hash/crc64"
	"reflect"
	"slices"

	"symbios/internal/blocks"
)

// Volume dimensions are chunk-aligned. Saturate before multiplying:
// every encoded entry uses at least one byte, even on the largest map.
func checkpointCells(v *blocks.Volume) int {
	return min(v.ChunkCount(), maxEnvelopeBytes/blocks.ChunkCells) * blocks.ChunkCells
}

// The two numeric sections share one schema in both directions. On write
// the record is read-only. On read all destinations belong to a fresh state.
// An error stops consumption, including subsequent length-based allocations.
type recordCodec struct {
	data                 []byte
	reading              bool
	err                  error
	room                 int
	width, height, depth int
}

func newRecordReader(data []byte, s *State) *recordCodec {
	w, h, d := s.volume.Size()
	return &recordCodec{data: data, reading: true, room: maxEnvelopeBytes, width: w, height: h, depth: d}
}

func (c *recordCodec) finish() error {
	if c.err == nil && c.reading && len(c.data) != 0 {
		return fmt.Errorf("trailing bytes in record")
	}
	return c.err
}

func (c *recordCodec) fail(format string, args ...any) {
	if c.err == nil {
		c.err = fmt.Errorf(format, args...)
	}
}

func (c *recordCodec) unsigned(v uint64) uint64 {
	if c.err != nil {
		return 0
	}
	if !c.reading {
		c.data = binary.AppendUvarint(c.data, v)
		return v
	}
	n, size := envelopeUint(c.data)
	if size == 0 {
		c.fail("invalid varint (overflow, truncation or overlong encoding)")
		return 0
	}
	c.data = c.data[size:]
	return n
}

// Zigzag is bijective over the entire int64 domain, including MinInt64.
func (c *recordCodec) signed(v int64) int64 {
	if !c.reading {
		c.data = binary.AppendVarint(c.data, v)
		return v
	}
	n := c.unsigned(0)
	return int64(n>>1) ^ -int64(n&1)
}

func (c *recordCodec) values(values ...*int64) {
	for _, v := range values {
		if c.reading {
			*v = c.signed(0)
		} else {
			c.signed(*v)
		}
	}
}

// Check against the installed geometry, actual bytes remaining (at least
// minBytes per entry), and an aggregate allocation budget before narrowing.
func (c *recordCodec) count(name string, n, limit, minBytes int) int {
	v := c.unsigned(uint64(n))
	if limit < 0 || v > uint64(limit) || c.reading && v > uint64(len(c.data)/minBytes) {
		c.fail("invalid %s count %d", name, v)
		return 0
	}
	return int(v)
}

func recordSlice[T any](c *recordCodec, dst *[]T, name string, limit, minBytes int) {
	n := c.count(name, len(*dst), limit, minBytes)
	if c.err != nil || n == 0 {
		return
	}
	size := int(reflect.TypeFor[T]().Size())
	if n > c.room/size {
		c.fail("%s count exceeds allocation limit", name)
		return
	}
	c.room -= n * size
	if c.reading {
		*dst = make([]T, n)
	}
}

func recordString[T ~string](c *recordCodec, v *T) {
	// Slugs have at most five 32-byte components and four dots. All
	// other IDs, stages and factors in these two records are shorter.
	n := c.count("string byte", len(*v), 164, 1)
	if c.reading {
		*v = T(c.data[:n])
		c.data = c.data[n:]
	} else {
		c.data = append(c.data, *v...)
	}
}

func (c *recordCodec) flag(on bool) bool {
	var value uint64
	if on {
		value = 1
	}
	n := c.unsigned(value)
	if n > 1 {
		c.fail("invalid flag %d", n)
	}
	return n == 1
}

func (c *recordCodec) cell(v *Cell) {
	if !c.reading {
		c.unsigned(uint64(v.X))
		c.unsigned(uint64(v.Y))
		c.unsigned(uint64(v.Z))
		return
	}
	x, y, z := c.unsigned(0), c.unsigned(0), c.unsigned(0)
	if x >= uint64(c.width) || y >= uint64(c.height) || z >= uint64(c.depth) {
		c.fail("bed outside volume")
		return
	}
	*v = Cell{int(x), int(y), int(z)}
}

// Deltas wrap, so every pair of int64 values has one and decoding is exact.
func wrapDelta(v, prev int64) int64 { return int64(uint64(v) - uint64(prev)) }
func wrapAdd(prev, d int64) int64   { return int64(uint64(prev) + uint64(d)) }

// cellColumn codes a list of cells as deltas of their volume index, in list
// order. Sorted and clustered lists then take about a byte a cell.
func (c *recordCodec) cellColumn(n int, at func(int) *Cell) {
	w, d := int64(c.width), int64(c.depth)
	size := w * d * int64(c.height)
	var prev int64
	for i := range n {
		if c.err != nil {
			return
		}
		v := at(i)
		if !c.reading {
			if v.X < 0 || v.X >= c.width || v.Y < 0 || v.Y >= c.height || v.Z < 0 || v.Z >= c.depth {
				c.fail("cell outside volume")
				return
			}
			idx := int64(v.X) + w*(int64(v.Z)+d*int64(v.Y))
			c.signed(wrapDelta(idx, prev))
			prev = idx
			continue
		}
		prev = wrapAdd(prev, c.signed(0))
		if prev < 0 || prev >= size {
			c.fail("cell outside volume")
			return
		}
		*v = Cell{int(prev % w), int(prev / (w * d)), int(prev / w % d)}
	}
}

// runs codes values as (length, value) pairs. Adjacent runs differ, so
// the encoding is canonical.
func (c *recordCodec) runs(values []int64) {
	n := len(values)
	for i := 0; i < n && c.err == nil; {
		if c.reading {
			run, v := c.unsigned(0), c.signed(0)
			if run == 0 || run > uint64(n-i) || i > 0 && values[i-1] == v {
				c.fail("invalid run")
				return
			}
			for range run {
				values[i] = v
				i++
			}
			continue
		}
		j := i + 1
		for j < n && values[j] == values[i] {
			j++
		}
		c.unsigned(uint64(j - i))
		c.signed(values[i])
		i = j
	}
}

// bedColumns codes the beds of every patch together. The terrain index
// restarts in each patch. Index deltas, routing and remainders are mostly
// constant and go as runs, films as deltas.
func (c *recordCodec) bedColumns(patches []*fieldPatch) {
	var beds []*bedBalance
	var terrain [][]fieldSurface
	for _, p := range patches {
		for i := range p.Beds {
			beds = append(beds, &p.Beds[i])
			terrain = append(terrain, p.terrain)
		}
	}
	n := len(beds)
	index, routing, remainder := make([]int64, n), make([]int64, n), make([]int64, n)
	if !c.reading {
		prev := -1
		for k, b := range beds {
			if k == 0 || &terrain[k][0] != &terrain[k-1][0] {
				prev = -1
			}
			j, ok := slices.BinarySearchFunc(terrain[k], b.Bed, compareSurface)
			if !ok {
				c.fail("bed outside patch")
				return
			}
			index[k], prev = int64(j-prev), j
			if b.Routing {
				routing[k] = 1
			}
			remainder[k] = b.FilmRemainderUL
		}
	}
	c.runs(index)
	c.runs(routing)
	c.runs(remainder)
	var film int64
	for _, b := range beds {
		if c.reading {
			film = wrapAdd(film, c.signed(0))
			b.FilmML = film
			continue
		}
		c.signed(wrapDelta(b.FilmML, film))
		film = b.FilmML
	}
	if !c.reading || c.err != nil {
		return
	}
	prev := -1
	for k, b := range beds {
		if k == 0 || &terrain[k][0] != &terrain[k-1][0] {
			prev = -1
		}
		j, ok := nextTerrainIndex(prev, index[k], len(terrain[k]))
		if !ok {
			c.fail("bed index delta %d out of range after %d", index[k], prev)
			return
		}
		if routing[k] > 1 || routing[k] < 0 {
			c.fail("invalid bed %d", k)
			return
		}
		prev = j
		b.Bed, b.Routing, b.FilmRemainderUL = terrain[k][j].bed, routing[k] == 1, remainder[k]
	}
}

// nextTerrainIndex is prev + delta, the next index of a patch's ascending
// terrain list of n surfaces, when it lies in (prev, n). The delta comes from
// a checkpoint, so it is bounded before the addition, which could otherwise
// wrap int64 into a negative index.
func nextTerrainIndex(prev int, delta int64, n int) (int, bool) {
	if delta < 1 || delta >= int64(n-prev) {
		return 0, false
	}
	return prev + int(delta), true
}

// snowColumns codes the snowpack of every patch after the zones. The
// per-patch counts and applied snow depths are mostly constant and go as
// runs, followed, in a world with winter, by the published cover levels (a
// world without winter has none), then terrain index deltas and melt remainders as runs and snow as
// deltas, like the bed columns.
func (c *recordCodec) snowColumns(patches []*fieldPatch, winter bool) {
	counts := make([]int64, len(patches))
	var applied [4][]int64
	for r := range applied {
		applied[r] = make([]int64, len(patches))
	}
	cover := make([]int64, len(patches))
	if !c.reading {
		for i, p := range patches {
			counts[i] = int64(len(p.Snow))
			cover[i] = int64(p.CoverLevel)
			for r := range applied {
				applied[r][i] = p.AppliedSnowMM[r]
			}
		}
	}
	c.runs(counts)
	for r := range applied {
		c.runs(applied[r])
	}
	if winter {
		c.runs(cover)
	}
	if c.err != nil {
		return
	}
	if c.reading {
		for i, p := range patches {
			if cover[i] < 0 || cover[i] > 2 {
				c.fail("invalid snow cover level %d", cover[i])
				return
			}
			p.CoverLevel = uint8(cover[i])
		}
		// Each snow bed has at least one byte in the snow column.
		total := 0
		for i, p := range patches {
			n := counts[i]
			if n < 0 || n > int64(len(p.terrain)) || int(n) > len(c.data)-total {
				c.fail("invalid snow bed count %d", n)
				return
			}
			total += int(n)
			for r := range applied {
				p.AppliedSnowMM[r] = applied[r][i]
			}
		}
		size := int(reflect.TypeFor[bedSnow]().Size())
		if total > c.room/size {
			c.fail("snow bed count exceeds allocation limit")
			return
		}
		c.room -= total * size
		for i, p := range patches {
			if counts[i] > 0 {
				p.Snow = make([]bedSnow, counts[i])
			}
		}
	}
	var beds []*bedSnow
	var terrain [][]fieldSurface
	for _, p := range patches {
		for i := range p.Snow {
			beds = append(beds, &p.Snow[i])
			terrain = append(terrain, p.terrain)
		}
	}
	n := len(beds)
	index, remainder := make([]int64, n), make([]int64, n)
	if !c.reading {
		prev := -1
		for k, b := range beds {
			if k == 0 || &terrain[k][0] != &terrain[k-1][0] {
				prev = -1
			}
			j, ok := slices.BinarySearchFunc(terrain[k], b.Bed, compareSurface)
			if !ok {
				c.fail("snow outside patch")
				return
			}
			index[k], prev = int64(j-prev), j
			remainder[k] = b.MeltRemainder
		}
	}
	c.runs(index)
	c.runs(remainder)
	var ml int64
	for _, b := range beds {
		if c.reading {
			ml = wrapAdd(ml, c.signed(0))
			b.ML = ml
			continue
		}
		c.signed(wrapDelta(b.ML, ml))
		ml = b.ML
	}
	if !c.reading || c.err != nil {
		return
	}
	prev := -1
	for k, b := range beds {
		if k == 0 || &terrain[k][0] != &terrain[k-1][0] {
			prev = -1
		}
		j, ok := nextTerrainIndex(prev, index[k], len(terrain[k]))
		if !ok {
			c.fail("snow index delta %d out of range after %d", index[k], prev)
			return
		}
		prev = j
		b.Bed, b.MeltRemainder = terrain[k][j].bed, remainder[k]
	}
}

// geometryDigest covers each patch's key and terrain size and each zone's
// bed and size, in directory order.
func geometryDigest(patches []*fieldPatch) uint64 {
	h := crc64.New(crc64.MakeTable(crc64.ECMA))
	var b []byte
	for _, p := range patches {
		b = binary.AppendVarint(b[:0], int64(p.Key.ChunkX))
		b = binary.AppendVarint(b, int64(p.Key.ChunkZ))
		b = binary.AppendVarint(b, int64(p.Key.Offset))
		b = binary.AppendUvarint(b, uint64(len(p.terrain)))
		for _, z := range p.Zones {
			b = binary.AppendUvarint(b, uint64(z.Bed.X))
			b = binary.AppendUvarint(b, uint64(z.Bed.Y))
			b = binary.AppendUvarint(b, uint64(z.Bed.Z))
			b = binary.AppendUvarint(b, uint64(len(z.beds)))
		}
		h.Write(b)
	}
	return h.Sum64()
}

// Delta-code each numeric column in ascending record order. Small pages
// keep the working set local even for a directory of scattered patches.
func recordColumns[T any](c *recordCodec, rows []*T, columns ...func(*T) *int64) {
	for page := range slices.Chunk(rows, 512) {
		for _, column := range columns {
			var prev int64
			if c.err != nil {
				return
			}
			if !c.reading {
				for _, r := range page {
					v := *column(r)
					c.data = binary.AppendVarint(c.data, wrapDelta(v, prev))
					prev = v
				}
				continue
			}
			for _, r := range page {
				prev = wrapAdd(prev, c.signed(0))
				*column(r) = prev
			}
		}
	}
}

// The writer uses the live patch directory and its immutable geometry.
// Rebuilding the whole volume on every save would be prohibitively costly.
// The reader reconstructs the same directory once from the restored volume.
func encodeFields(r *fieldRecord, s *State) ([]byte, error) {
	w, h, d := s.volume.Size()
	c := &recordCodec{room: maxEnvelopeBytes, data: make([]byte, 0, min(len(r.Patches), 1<<20)*48), width: w, height: h, depth: d}
	c.fields(r, s)
	return c.data, c.finish()
}

func decodeFields(data []byte, s *State) (*fieldRecord, error) {
	c := newRecordReader(data, s)
	r := new(fieldRecord)
	c.fields(r, s)
	return r, c.finish()
}

func (c *recordCodec) fields(r *fieldRecord, s *State) {
	w, _, d := s.volume.Size()
	// The first patch may start before the volume's origin.
	rules := s.bundle.fields
	nx := (w + (rules.originX & (patchSide - 1)) + patchSide - 1) / patchSide
	nz := (d + (rules.originZ & (patchSide - 1)) + patchSide - 1) / patchSide
	n := c.count("patch", len(r.Patches), nx*nz, 17)
	if c.err != nil {
		return
	}
	if c.reading {
		r.Patches = s.fieldGeometry()
	}
	if len(r.Patches) != n {
		c.fail("invalid patch count %d, want %d", n, len(r.Patches))
		return
	}
	zones := make([]*fieldZone, 0, n)
	for i, p := range r.Patches {
		if p == nil || len(p.terrain) == 0 || i > 0 && comparePatch(r.Patches[i-1].Key, p.Key) >= 0 {
			c.fail("invalid patch %d", i)
			return
		}
		if !c.reading {
			bed := p.terrain[0].bed
			if rules.patchKey(bed.X, bed.Z) != p.Key {
				c.fail("invalid patch key %d", i)
				return
			}
		}
		if c.unsigned(uint64(len(p.Zones))) != uint64(len(p.Zones)) {
			c.fail("wrong zone count in patch %d", i)
			return
		}
		if c.reading && len(p.Zones) > len(c.data)/9-len(zones) {
			c.fail("zone count exceeds remaining bytes")
			return
		}
		for j := range p.Zones {
			z := &p.Zones[j]
			if len(z.beds) == 0 || z.Bed != z.beds[0] {
				c.fail("invalid zone bed in patch %d", i)
				return
			}
			zones = append(zones, z)
		}
	}
	// The reader rebuilds the directory from the restored volume. The
	// writer's digest of its live directory must match it.
	if digest := geometryDigest(r.Patches); c.unsigned(digest) != digest {
		c.fail("field geometry differs from the restored volume")
		return
	}
	c.active(r)
	for _, p := range r.Patches {
		if c.err != nil {
			return
		}
		c.surfaces(p)
	}
	c.bedColumns(r.Patches)
	recordColumns(c, r.Patches,
		func(p *fieldPatch) *int64 { return &p.AppliedMM[0] },
		func(p *fieldPatch) *int64 { return &p.AppliedMM[1] },
		func(p *fieldPatch) *int64 { return &p.AppliedMM[2] },
		func(p *fieldPatch) *int64 { return &p.AppliedMM[3] },
		func(p *fieldPatch) *int64 { return &p.GroundML },
		func(p *fieldPatch) *int64 { return &p.GroundRemainderUL },
		func(p *fieldPatch) *int64 { return &p.GroundRates.Edge[0] },
		func(p *fieldPatch) *int64 { return &p.GroundRates.Edge[1] },
		func(p *fieldPatch) *int64 { return &p.GroundRates.Edge[2] },
		func(p *fieldPatch) *int64 { return &p.GroundRates.Edge[3] },
		func(p *fieldPatch) *int64 { return &p.GroundRates.Base },
		func(p *fieldPatch) *int64 { return &p.GroundRates.Seep },
		func(p *fieldPatch) *int64 { return &p.GroundRates.Rise },
	)
	recordColumns(c, zones,
		func(z *fieldZone) *int64 { return &z.WaterML },
		func(z *fieldZone) *int64 { return &z.WaterRemainderUL },
		func(z *fieldZone) *int64 { return &z.TempDeciC },
		func(z *fieldZone) *int64 { return &z.HeatRemainder },
		func(z *fieldZone) *int64 { return &z.Nutrients },
		func(z *fieldZone) *int64 { return &z.InfiltrationRemainder },
		func(z *fieldZone) *int64 { return &z.DrainageRemainder },
		func(z *fieldZone) *int64 { return &z.InfiltrationCarryML },
		func(z *fieldZone) *int64 { return &z.DrainageCarryML },
	)
	c.snowColumns(r.Patches, s.bundle.manifest.Climate.Winter.Enabled)
	c.fieldWork(r, checkpointCells(s.volume), w*d)
}

func (c *recordCodec) active(r *fieldRecord) {
	n := len(r.Patches)
	all := c.flag(len(r.Active) == n)
	size := (n + 7) / 8
	var mask []byte
	if !all {
		if c.count("active bitset byte", size, size, 1) != size {
			c.fail("invalid active bitset length")
			return
		}
		if c.reading {
			mask, c.data = c.data[:size], c.data[size:]
			if n%8 != 0 && mask[size-1]>>(n%8) != 0 {
				c.fail("nonzero active bitset padding")
				return
			}
		} else {
			mask = make([]byte, size)
		}
	}
	next := 0
	for i, p := range r.Patches {
		bit := byte(1) << (i % 8)
		if c.reading {
			if all || mask[i/8]&bit != 0 {
				r.Active = append(r.Active, p.Key)
			}
		} else if next < len(r.Active) && r.Active[next] == p.Key {
			if !all {
				mask[i/8] |= bit
			}
			next++
		}
	}
	if c.reading {
		if !all && len(r.Active) == n {
			c.fail("noncanonical all-active bitset")
		}
	} else if next != len(r.Active) {
		c.fail("invalid active patch order")
	} else {
		c.data = append(c.data, mask...)
	}
}

func (c *recordCodec) film(v *bedBalance) {
	if on := c.flag(v.Routing); c.reading {
		v.Routing = on
	}
	c.values(&v.FilmML, &v.FilmRemainderUL)
}

func (c *recordCodec) surfaces(p *fieldPatch) {
	n := len(p.terrain)
	// bedColumns writes the beds of every patch after the last one. Its
	// film column has at least one byte for each bed.
	recordSlice(c, &p.Beds, "bed", n, 1)
	recordSlice(c, &p.DryFlats, "dry flat", n, 1)
	if len(p.DryFlats) != 0 && len(p.DryFlats) != n {
		c.fail("invalid dry flat area")
		return
	}
	for j, v := range p.DryFlats {
		mark := c.unsigned(uint64(v))
		if mark > uint64(flatQueued) {
			c.fail("invalid dry flat work")
			return
		}
		if c.reading {
			p.DryFlats[j] = dryFlat(mark)
		}
	}
	// Zero means absent. Otherwise the runs must cover the entire patch,
	// never another bed, and adjacent runs must be distinct.
	if !c.flag(len(p.Evaporation) != 0) {
		return
	}
	if n > c.room/8 {
		c.fail("evaporation area exceeds allocation limit")
		return
	}
	c.room -= n * 8
	if c.reading {
		for len(p.Evaporation) < n {
			run := c.unsigned(0)
			value := c.signed(0)
			at := len(p.Evaporation)
			if run == 0 || run > uint64(n-at) || at > 0 && p.Evaporation[at-1] == value {
				c.fail("invalid evaporation run")
				return
			}
			if at == 0 {
				p.Evaporation = make([]int64, 0, n)
			}
			for range run {
				p.Evaporation = append(p.Evaporation, value)
			}
		}
		return
	}
	if len(p.Evaporation) != n {
		c.fail("invalid evaporation area")
		return
	}
	for i := 0; i < n; {
		j := i + 1
		for j < n && p.Evaporation[j] == p.Evaporation[i] {
			j++
		}
		c.unsigned(uint64(j - i))
		c.signed(p.Evaporation[i])
		i = j
	}
}

func (c *recordCodec) index(v *int, limit int) {
	n := c.unsigned(uint64(*v))
	if c.reading && n > uint64(limit) {
		c.fail("index %d exceeds %d", n, limit)
		return
	}
	if c.reading {
		*v = int(n)
	}
}

func (c *recordCodec) fieldWork(r *fieldRecord, cells, columns int) {
	c.values(&r.ReturnedNutrients, &r.OpeningML, &r.OpeningRemainderUL, &r.OpeningNutrients,
		&r.OpeningCarriedML, &r.ConsumedML, &r.IrrigatedML,
		&r.AdmittedRainML, &r.ExcludedRainML, &r.AdmittedSnowML, &r.ExcludedSnowML, &r.MeltML, &r.SurfaceToSeaML, &r.SurfaceToSpringML,
		&r.GroundwaterToSeaML, &r.GroundwaterToBodyML, &r.OpenEvaporationML, &r.FilmEvaporationML, &r.SoilEvaporationML,
		&r.UptakeML, &r.TranspirationML, &r.InfiltrationML, &r.DrainageML, &r.GroundwaterExchangeML, &r.CapillaryRiseML,
		&r.SeepageML, &r.RunoffML, &r.CompostNutrients, &r.UptakeNutrients, &r.ExcavatedNutrients)
	for i := range r.RainMM {
		c.values(&r.RainMM[i], &r.SnowMM[i], &r.LastSoil[i].Air, &r.LastSoil[i].Light)
	}
	recordSlice(c, &r.Withdrawals, "withdrawal", cells, 3)
	c.cellColumn(len(r.Withdrawals), func(i int) *Cell { return &r.Withdrawals[i].Source })
	for i := range r.Withdrawals {
		c.values(&r.Withdrawals[i].AbsorbML, &r.Withdrawals[i].EvaporateML)
	}
	recordSlice(c, &r.OpenRates, "open rate", cells, 2)
	c.cellColumn(len(r.OpenRates), func(i int) *Cell { return &r.OpenRates[i].Base })
	for i := range r.OpenRates {
		c.values(&r.OpenRates[i].Remainder)
	}
	recordSlice(c, &r.PoolRain, "pool credit", maxLiquidBodies, 2)
	for i := range r.PoolRain {
		recordString(c, &r.PoolRain[i].Body)
		c.values(&r.PoolRain[i].ML)
	}
	recordSlice(c, &r.Floor, "floor film", columns, 2)
	c.cellColumn(len(r.Floor), func(i int) *Cell { return &r.Floor[i].Base })
	for i := range r.Floor {
		c.values(&r.Floor[i].ML)
	}
	recordSlice(c, &r.Pending, "pending site", cells, 4)
	c.cellColumn(len(r.Pending), func(i int) *Cell { return &r.Pending[i].Bed })
	for i := range r.Pending {
		c.film(&r.Pending[i])
	}
	recordSlice(c, &r.Buried, "buried stock", cells, 2)
	c.cellColumn(len(r.Buried), func(i int) *Cell { return &r.Buried[i].Bed })
	for i := range r.Buried {
		c.values(&r.Buried[i].Nutrients)
	}
	recordSlice(c, &r.Pools, "pool offer", cells, 3)
	c.cellColumn(len(r.Pools), func(i int) *Cell { return &r.Pools[i].Bed })
	for i := range r.Pools {
		c.values(&r.Pools[i].ML, (*int64)(&r.Pools[i].Since))
	}
	q := &r.Surface
	// Both routed films and dry flats can be queued. A retry may leave a
	// consumed prefix until the next pass compacts it.
	recordSlice(c, &q.Seeds, "surface seed", cells*2+surfaceVisitLimit, 1)
	c.cellColumn(len(q.Seeds), func(i int) *Cell { return &q.Seeds[i] })
	c.index(&q.Cursor, len(q.Seeds))
	if !c.flag(q.Walk != nil) {
		return
	}
	if c.reading {
		q.Walk = new(surfaceWalk)
	}
	w := q.Walk
	c.index(&w.Level, c.height-1)
	recordSlice(c, (*[]Cell)(&w.Frontier), "surface frontier", columns, 1)
	c.cellColumn(len(w.Frontier), func(i int) *Cell { return &w.Frontier[i] })
	recordSlice(c, &w.Beds, "surface bed", columns-len(w.Frontier), 1)
	c.cellColumn(len(w.Beds), func(i int) *Cell { return &w.Beds[i] })
	for _, site := range []**Cell{&w.Outlet, &w.Open} {
		if c.flag(*site != nil) {
			if c.reading {
				*site = new(Cell)
			}
			c.cell(*site)
		}
	}
	c.values(&w.ML)
	c.index(&w.Donor, len(w.Beds))
	c.index(&w.Receiver, len(w.Beds))
}
