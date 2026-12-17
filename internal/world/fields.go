package world

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// A 2 m patch covers at most sixteen 0.5 m columns (ADR 0012).
const (
	patchSide           = 4
	columnMLPerMM int64 = 250
)

// FieldSample gives the zone's totals, the patch's groundwater and the
// measurements local to a single supporting cell.
type FieldSample struct {
	PendingML, PendingDepthMM                            int64
	WaitTicks                                            contracts.Tick
	HasSoil                                              bool
	WaterML, CapacityML, GroundML                        int64
	TempDeciC, Nutrients                                 int64
	LightPermille, DepthMM, FilmML                       int64
	WaterRemainderUL, GroundRemainderUL, FilmRemainderUL int64
	// SnowMM is the snowpack resting on the bed in whole millimetres of water
	// (snow not yet applied to the bed is not counted); Frozen is the zone's
	// frozen state (zoneFrozen), false for a bed with no soil.
	SnowMM int64
	Frozen bool
}

// ExposureDepthMM includes waiting films for roots and shading. DepthMM
// itself remains the committed geometry used for liquid observations.
func (f FieldSample) ExposureDepthMM() int64 {
	return f.DepthMM + f.FilmML/columnMLPerMM
}

type fieldRules struct {
	water            uint16
	originX, originZ int                     // signed block coordinates of the volume's first column
	profiles         []contracts.SoilProfile // resolved once, indexed by material
}

func (b *Bundle) compileFields() error {
	m := b.manifest
	// json/v2 encodes a nil slice as []. Require an explicit profile list
	// so a zero-value SoilRules cannot stand in for a missing configuration.
	if m.Soil.Profiles == nil {
		return fmt.Errorf("world: soil profiles are required")
	}
	// Check even manifests built directly in Go. Axes <=4096 make the size
	// product safe. Capacity <=10,000 mm and fill <=1,000 keep the largest
	// opening product at 16 * 250 * 10,000 * 1,000, well within int64.
	v := m.Blocks.Volume
	for _, rule := range []contracts.Contract{v, m.Clock, m.Climate, m.Soil} {
		if _, err := contracts.Encode(rule); err != nil {
			return fmt.Errorf("world: soil: %w", err)
		}
	}
	if v.Size.X*v.Size.Y*v.Size.Z > 1<<31 {
		return fmt.Errorf("world: soil volume exceeds signed liquid cell indices")
	}
	if len(m.Blocks.Materials) > 256 {
		return fmt.Errorf("world: at most 256 soil materials")
	}
	ids := make(map[contracts.BlockMaterialSlug]int, len(m.Blocks.Materials))
	for i, mat := range m.Blocks.Materials {
		ids[mat.Slug] = i
	}
	if i, ok := ids["water"]; !ok || m.Blocks.Materials[i].Category != contracts.BlockCategoryFluid {
		return fmt.Errorf("world: soil requires liquid water")
	}
	rules := &fieldRules{
		water:    uint16(ids["water"]),
		originX:  int(math.Floor(v.Origin.X / v.BlockMeters)),
		originZ:  int(math.Floor(v.Origin.Z / v.BlockMeters)),
		profiles: make([]contracts.SoilProfile, len(m.Blocks.Materials)),
	}
	for _, profile := range m.Soil.Profiles {
		i, ok := ids[profile.Material]
		if !ok {
			return fmt.Errorf("world: unknown soil material %q", profile.Material)
		}
		category := m.Blocks.Materials[i].Category
		if category == contracts.BlockCategoryAir || category == contracts.BlockCategoryFluid {
			return fmt.Errorf("world: soil requires a solid support, got %q", profile.Material)
		}
		if rules.profiles[i].Material != "" {
			return fmt.Errorf("world: duplicate soil profile %q", profile.Material)
		}
		rules.profiles[i] = profile
	}
	b.fields = rules
	return nil
}

// Patch identity is independent of the volume's width and local zero.
// Arithmetic right shift floors signed coordinates, including at -1.
type patchKey struct {
	ChunkX int `json:"cx"`
	ChunkZ int `json:"cz"`
	Offset int `json:"offset"` // z then x within the chunk
}

func (r *fieldRules) patchKey(x, z int) patchKey {
	x, z = x+r.originX, z+r.originZ
	return patchKey{x >> 4, z >> 4, (z&15)/patchSide*(blocks.ChunkSize/patchSide) + (x&15)/patchSide}
}

func comparePatch(a, b patchKey) int {
	return cmp.Or(cmp.Compare(a.ChunkZ, b.ChunkZ), cmp.Compare(a.ChunkX, b.ChunkX), cmp.Compare(a.Offset, b.Offset))
}

// Both the sorted bed lists and the runoff frontier use (z, x, y).
func bedLess(a, b Cell) bool {
	if a.Z != b.Z {
		return a.Z < b.Z
	}
	if a.X != b.X {
		return a.X < b.X
	}
	return a.Y < b.Y
}

func compareBed(a, b Cell) int {
	if a == b {
		return 0
	}
	if bedLess(a, b) {
		return -1
	}
	return 1
}

func (s *State) fieldSupport(c Cell) bool {
	v := s.volume
	return v.Inside(c.X, c.Y, c.Z) && s.solid(v.At(c.X, c.Y, c.Z)) &&
		(!v.Inside(c.X, c.Y+1, c.Z) || !s.solid(v.At(c.X, c.Y+1, c.Z)))
}

// fieldGeometry reconstructs membership from the current solids alone. The
// opening balances are applied separately and never during restore or edits.
func (s *State) fieldGeometry() []*fieldPatch {
	rules := s.bundle.fields
	w, _, d := s.volume.Size()
	var patches []*fieldPatch
	for z := -(rules.originZ & (patchSide - 1)); z < d; z += patchSide {
		for x := -(rules.originX & (patchSide - 1)); x < w; x += patchSide {
			if p := s.patchGeometry(x, z); p != nil {
				patches = append(patches, p)
			}
		}
	}
	slices.SortFunc(patches, func(a, b *fieldPatch) int { return comparePatch(a.Key, b.Key) })
	return patches
}

// Each horizontal flood is confined to one patch, level, material and
// weather region. Encounter seeds in (z,x,y) order so the first bed in a
// component is its stable key. A deck never counts its column twice.
func (s *State) patchGeometry(x0, z0 int) *fieldPatch {
	rules := s.bundle.fields
	w, h, d := s.volume.Size()
	p := &fieldPatch{Key: rules.patchKey(x0, z0)}
	seen := make(map[Cell]bool)
	var columns int64
	for z := max(z0, 0); z < min(z0+patchSide, d); z++ {
		for x := max(x0, 0); x < min(x0+patchSide, w); x++ {
			covered := false
			for y := 0; y < h; y++ {
				c := Cell{x, y, z}
				if !s.fieldSupport(c) {
					continue
				}
				covered = true
				p.terrain = append(p.terrain, s.indexSurface(c))
				mat := s.volume.At(x, y, z)
				profile := rules.profiles[mat]
				if profile.CapacityMm == 0 || seen[c] {
					continue
				}
				p.Zones = append(p.Zones, s.connectedZone(c, p.Key, mat, seen))
			}
			if covered {
				columns++
			}
		}
	}
	if columns == 0 {
		return nil
	}
	for i := range p.Zones {
		z := &p.Zones[i]
		for _, c := range z.beds {
			j, _ := slices.BinarySearchFunc(p.terrain, c, compareSurface)
			p.terrain[j].zone = i + 1
			if !p.sheltered(j) {
				z.exposed++
			}
		}
	}
	p.fullColumns = columns == patchSide*patchSide && len(p.terrain) == patchSide*patchSide
	p.groundCapacityML = columns * columnMLPerMM * s.bundle.manifest.Soil.GroundwaterCapacityMm
	s.indexGroundwater(p)
	return p
}

func (s *State) connectedZone(seed Cell, key patchKey, mat uint16, seen map[Cell]bool) fieldZone {
	region := s.weatherRegionAt(seed.X, seed.Z)
	beds := []Cell{seed}
	seen[seed] = true
	for i := 0; i < len(beds); i++ {
		for _, off := range cardinal {
			n := Cell{beds[i].X + off.X, seed.Y, beds[i].Z + off.Z}
			if seen[n] || s.bundle.fields.patchKey(n.X, n.Z) != key || !s.fieldSupport(n) ||
				s.volume.At(n.X, n.Y, n.Z) != mat || s.weatherRegionAt(n.X, n.Z) != region {
				continue
			}
			seen[n] = true
			beds = append(beds, n)
		}
	}
	slices.SortFunc(beds, compareBed)
	profile := s.bundle.fields.profiles[mat]
	return fieldZone{Bed: seed, beds: beds, material: mat, region: slices.Index(weatherRegions[:], region),
		capacityML: int64(len(beds)) * columnMLPerMM * profile.CapacityMm}
}

// A permille of a millilitre is a microlitre. Keep the credited fraction
// on its owner, separate from rate remainders that have not moved water.
func openingFill(capacityML, fillPermille int64) (wholeML, remainderUL int64) {
	ul := capacityML * fillPermille
	return ul / 1000, ul % 1000
}

func (s *State) initFields() {
	soil := s.bundle.manifest.Soil
	f := &fieldState{}
	f.Patches = s.fieldGeometry()
	for _, p := range f.Patches {
		p.GroundML, p.GroundRemainderUL = openingFill(p.groundCapacityML, soil.GroundwaterInitialFillPermille)
		for i := range p.Zones {
			z := &p.Zones[i]
			profile := s.bundle.fields.profiles[z.material]
			z.WaterML, z.WaterRemainderUL = openingFill(z.capacityML, profile.InitialFillPermille)
			z.TempDeciC = int64(s.weather.Regions[z.region].TemperatureDeciC)
			z.Nutrients = int64(len(z.beds)) * profile.Nutrients
		}
		if len(p.Zones) > 0 || p.GroundML > 0 || p.GroundRemainderUL > 0 {
			f.Active = append(f.Active, p.Key)
		}
	}
	s.fields = f
	s.indexFields()
	open := s.WaterBudget()
	f.OpeningML, f.OpeningRemainderUL = open.StoredML, open.StoredRemainderUL
	f.OpeningCarriedML = open.CarriedML
	f.OpeningNutrients = open.AvailableNutrients
}

func (p *fieldPatch) zoneAt(bed Cell) *fieldZone {
	if i, ok := slices.BinarySearchFunc(p.terrain, bed, compareSurface); ok && p.terrain[i].zone > 0 {
		return &p.Zones[p.terrain[i].zone-1]
	}
	return nil
}

// FieldAt samples a supporting solid, including a non-soil surface.
// Air, liquid and buried blocks have no sample.
func (s *State) FieldAt(bed Cell) (FieldSample, bool) {
	p, column := s.fieldColumn(bed.X, bed.Z)
	j, ok := slices.BinarySearchFunc(column, bed, compareSurface)
	if !ok {
		return FieldSample{}, false
	}
	out := FieldSample{GroundML: p.GroundML, GroundRemainderUL: p.GroundRemainderUL,
		DepthMM: s.liquids.index.bedDepthMM(bed, s.bundle.fields.water)}
	if j == len(column)-1 {
		if top, _ := s.liquids.index.top(bed.X, bed.Z); top < bed.Y {
			out.FilmML = s.fields.rainML(p, column[j].region)
		}
		// Water transmits direct light. Only a higher solid screens it.
		sky := s.CelestialAt(s.Tick)
		r := &s.weather.Regions[column[j].region]
		out.LightPermille = int64(r.transmittedLight(sky)) / 4000
	}
	if zone := column[j].zone; zone != 0 {
		z := &p.Zones[zone-1]
		out.HasSoil = true
		out.WaterRemainderUL = z.WaterRemainderUL
		out.WaterML, out.CapacityML, out.Nutrients, out.TempDeciC = z.WaterML, z.capacityML, z.Nutrients, z.TempDeciC
		out.Frozen = s.zoneFrozen(z)
	}
	if j, ok := slices.BinarySearchFunc(p.Snow, bed, compareSnow); ok {
		out.SnowMM = p.Snow[j].ML / columnMLPerMM
	}
	if j, ok := slices.BinarySearchFunc(p.Beds, bed, compareBalance); ok {
		out.FilmML += p.Beds[j].FilmML
		out.FilmRemainderUL = p.Beds[j].FilmRemainderUL
		if k, ok := slices.BinarySearchFunc(s.fields.Pools, bed, compareOffer); ok {
			offer := s.fields.Pools[k]
			out.PendingML = min(offer.ML, p.Beds[j].FilmML)
			out.PendingDepthMM = out.PendingML / columnMLPerMM
			out.WaitTicks = s.Tick - offer.Since
		}
	}
	return out, true
}
