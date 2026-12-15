package world

import (
	"encoding/binary"
	"fmt"
	"math"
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
					if prev < 0 && v > math.MaxInt64+prev || prev > 0 && v < math.MinInt64+prev {
						c.fail("column delta overflow")
						return
					}
					c.data = binary.AppendVarint(c.data, v-prev)
					prev = v
				}
				continue
			}
			for _, r := range page {
				d := c.signed(0)
				if d > 0 && prev > math.MaxInt64-d || d < 0 && prev < math.MinInt64-d {
					c.fail("column value overflow")
					return
				}
				prev += d
				*column(r) = prev
			}
		}
	}
}

// The writer uses the live patch directory and its immutable geometry.
// Rebuilding the whole volume on every save would be prohibitively costly.
// The reader reconstructs the same directory once from the restored volume.
func encodeFields(r *fieldRecord, s *State) ([]byte, error) {
	c := &recordCodec{room: maxEnvelopeBytes, data: make([]byte, 0, min(len(r.Patches), 1<<20)*48)}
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
	c.active(r)
	for _, p := range r.Patches {
		if c.err != nil {
			return
		}
		c.surfaces(p)
	}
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
		func(p *fieldPatch) *int64 { return &p.GroundRates.Coast },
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
	recordSlice(c, &p.Beds, "bed", n, 4)
	for i := range p.Beds {
		b := &p.Beds[i]
		if c.reading {
			j := c.unsigned(0)
			if j >= uint64(n) {
				c.fail("bed index %d out of range", j)
				return
			}
			b.Bed = p.terrain[j].bed
		} else {
			j, ok := slices.BinarySearchFunc(p.terrain, b.Bed, compareSurface)
			if !ok {
				c.fail("bed outside patch")
				return
			}
			c.unsigned(uint64(j))
		}
		c.film(b)
	}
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
		&r.AdmittedRainML, &r.ExcludedRainML, &r.SurfaceToSeaML, &r.SurfaceToSpringML,
		&r.GroundwaterToSeaML, &r.OpenEvaporationML, &r.FilmEvaporationML, &r.SoilEvaporationML,
		&r.UptakeML, &r.InfiltrationML, &r.DrainageML, &r.GroundwaterExchangeML, &r.CapillaryRiseML,
		&r.SeepageML, &r.RunoffML, &r.CompostNutrients, &r.UptakeNutrients, &r.ExcavatedNutrients)
	for i := range r.RainMM {
		c.values(&r.RainMM[i], &r.LastSoil[i].Air, &r.LastSoil[i].Light)
	}
	recordSlice(c, &r.Withdrawals, "withdrawal", cells, 5)
	for i := range r.Withdrawals {
		v := &r.Withdrawals[i]
		c.cell(&v.Source)
		c.values(&v.AbsorbML, &v.EvaporateML)
	}
	recordSlice(c, &r.OpenRates, "open rate", cells, 4)
	for i := range r.OpenRates {
		c.cell(&r.OpenRates[i].Base)
		c.values(&r.OpenRates[i].Remainder)
	}
	recordSlice(c, &r.PoolRain, "pool credit", maxLiquidBodies, 2)
	for i := range r.PoolRain {
		recordString(c, &r.PoolRain[i].Body)
		c.values(&r.PoolRain[i].ML)
	}
	recordSlice(c, &r.Floor, "floor film", columns, 4)
	for i := range r.Floor {
		c.cell(&r.Floor[i].Base)
		c.values(&r.Floor[i].ML)
	}
	recordSlice(c, &r.Pending, "pending site", cells, 6)
	for i := range r.Pending {
		c.cell(&r.Pending[i].Bed)
		c.film(&r.Pending[i])
	}
	recordSlice(c, &r.Buried, "buried stock", cells, 4)
	for i := range r.Buried {
		c.cell(&r.Buried[i].Bed)
		c.values(&r.Buried[i].Nutrients)
	}
	recordSlice(c, &r.Pools, "pool offer", cells, 5)
	for i := range r.Pools {
		v := &r.Pools[i]
		c.cell(&v.Bed)
		c.values(&v.ML, (*int64)(&v.Since))
	}
	q := &r.Surface
	// Both routed films and dry flats can be queued. A retry may leave a
	// consumed prefix until the next pass compacts it.
	recordSlice(c, &q.Seeds, "surface seed", cells*2+surfaceVisitLimit, 3)
	for i := range q.Seeds {
		c.cell(&q.Seeds[i])
	}
	c.index(&q.Cursor, len(q.Seeds))
	if !c.flag(q.Walk != nil) {
		return
	}
	if c.reading {
		q.Walk = new(surfaceWalk)
	}
	w := q.Walk
	c.index(&w.Level, c.height-1)
	recordSlice(c, (*[]Cell)(&w.Frontier), "surface frontier", columns, 3)
	for i := range w.Frontier {
		c.cell(&w.Frontier[i])
	}
	recordSlice(c, &w.Beds, "surface bed", columns-len(w.Frontier), 3)
	for i := range w.Beds {
		c.cell(&w.Beds[i])
	}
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
