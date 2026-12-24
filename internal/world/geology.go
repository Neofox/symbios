package world

import (
	"fmt"
	"hash/fnv"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

func validateGeology(m c.WorldManifest) error {
	g := m.Geology
	if g == nil {
		return nil
	}
	// Validate Go-authored rules too. With the schema bounds the largest
	// work sum is 32 * 1024 * 4096 * 1024, safely within int64.
	if _, err := c.Encode(g); err != nil {
		return fmt.Errorf("world: geology: %w", err)
	}
	size := m.Blocks.Volume.Size
	ground := make(map[c.BlockMaterialSlug]bool)
	for _, mat := range m.Blocks.Materials {
		ground[mat.Slug] = mat.Category == c.BlockCategoryGround
	}
	checkGround := func(rule string, refs, excluded []c.BlockMaterialSlug) error {
		for i, r := range refs {
			if !ground[r] || slices.Contains(refs[:i], r) {
				return fmt.Errorf("world: geology %s: invalid or repeated ground %q", rule, r)
			}
			if slices.Contains(excluded, r) {
				return fmt.Errorf("world: geology %s: cannot use fixed surface %q", rule, r)
			}
		}
		return nil
	}
	if err := checkGround("fixedSurfaces", g.FixedSurfaces, nil); err != nil {
		return err
	}
	if err := checkGround("outcropSurfaces", g.OutcropSurfaces, g.FixedSurfaces); err != nil {
		return err
	}
	used := make(map[c.Slug]bool)
	check := func(id c.Slug, refs []c.BlockMaterialSlug) error {
		if used[id] {
			return fmt.Errorf("world: duplicate geology rule %s", id)
		}
		used[id] = true
		return checkGround(string(id), refs, g.FixedSurfaces)
	}
	for _, r := range g.Regions {
		if err := check(r.ID, r.Surfaces); err != nil {
			return err
		}
		if r.MinY > r.MaxY || r.MaxY >= size.Y || !ground[r.Base] {
			return fmt.Errorf("world: geology %s: invalid elevations or base %q", r.ID, r.Base)
		}
		for _, l := range r.Layers {
			if !ground[l.Material] || l.MinThickness > l.MaxThickness {
				return fmt.Errorf("world: geology %s: invalid layer %q", r.ID, l.Material)
			}
		}
	}
	var work int64
	for _, d := range g.Deposits {
		if err := check(d.ID, d.Hosts); err != nil {
			return err
		}
		if !ground[d.Material] || slices.Contains(d.Hosts, d.Material) ||
			d.MinDepth > d.MaxDepth || d.MaxDepth >= size.Y ||
			d.MinSize > d.MaxSize || d.ExposedCount > d.Count {
			return fmt.Errorf("world: geology %s: invalid deposit %q or bounds", d.ID, d.Material)
		}
		work += d.Count * d.Attempts * d.MaxSize
		if work > 16_000_000 {
			return fmt.Errorf("world: geology %s: deposit work exceeds 16000000", d.ID)
		}
	}
	var boxes []blockBox
	for i, b := range g.Protected {
		lo, hi := b.Min, b.Max
		if lo.X > hi.X || lo.Y > hi.Y || lo.Z > hi.Z ||
			lo.X < 0 || lo.Y < 0 || lo.Z < 0 ||
			hi.X >= size.X || hi.Y >= size.Y || hi.Z >= size.Z {
			return fmt.Errorf("world: geology: invalid protected box %d", i)
		}
		box := blockBox{min: cellOf(lo), max: cellOf(hi)}
		if slices.ContainsFunc(boxes, box.intersects) {
			return fmt.Errorf("world: geology: overlapping protected box %d", i)
		}
		boxes = append(boxes, box)
	}
	return nil
}

// GenerateGeology transforms an opening export offline. The scratch state
// supplies the very same rotated footprints and wet contacts as live edits.
// No state or random stream survives the build.
func GenerateGeology(m c.WorldManifest, catalog c.AssetManifest, template c.BlockWorld, entities []c.Entity) (c.BlockWorld, error) {
	if _, err := c.Encode(template); err != nil {
		return c.BlockWorld{}, err
	}
	b, err := openingBundle(m, catalog, template)
	if err != nil {
		return c.BlockWorld{}, err
	}
	s, err := NewState(b, entities)
	if err != nil {
		return c.BlockWorld{}, err
	}
	if !slices.EqualFunc(template.Plants, s.publicPlants(), samePublicPlant) {
		return c.BlockWorld{}, fmt.Errorf("world: geology: template does not match opening plants")
	}
	if m.Geology == nil {
		return template, nil
	}
	v := s.volume
	w, _, d := v.Size()
	g := geologyBuild{s: s, columns: make([]geologyColumn, w*d), reserved: make([]*cellBits, v.ChunkCount()), ids: make(map[c.BlockMaterialSlug]uint16)}
	for i, mat := range m.Blocks.Materials {
		g.ids[mat.Slug] = uint16(i)
	}
	for _, slug := range m.Geology.OutcropSurfaces {
		g.outcrops[g.ids[slug]] = true
	}
	if err := g.protect(); err != nil {
		return c.BlockWorld{}, err
	}
	g.layer()
	for _, rule := range m.Geology.Deposits {
		if err := g.deposit(rule); err != nil {
			return c.BlockWorld{}, err
		}
	}
	out := template
	out.Chunks, err = v.Chunks(nil)
	if err != nil {
		return c.BlockWorld{}, err
	}
	out.Fingerprint = v.PublicFingerprint(out.Props, out.Plants, nil)
	if _, err := c.Encode(out); err != nil {
		return c.BlockWorld{}, err
	}
	if _, err := blocks.NewVolume(out, m.Blocks); err != nil {
		return c.BlockWorld{}, err
	}
	return out, nil
}

type geologyBuild struct {
	s        *State
	columns  []geologyColumn
	reserved []*cellBits // explicit exclusions and previously committed veins
	ids      map[c.BlockMaterialSlug]uint16
	outcrops [256]bool // eligible depth-zero hosts by material index
}

// Only the uninterrupted ground below a matching surface participates.
// The zero value is inactive. Negative top marks a protected footprint.
type geologyColumn struct{ top, bottom int16 }

func (g *geologyBuild) reserve(p Cell) {
	idx := g.s.liquids.index.chunkOf(p)
	if g.reserved[idx] == nil {
		g.reserved[idx] = new(cellBits)
	}
	g.reserved[idx].mark(localCell(p))
}

func (g *geologyBuild) blocked(p Cell) bool {
	return g.reserved[g.s.liquids.index.chunkOf(p)].has(localCell(p))
}

func (g *geologyBuild) protect() error {
	s := g.s
	w, _, d := s.volume.Size()
	protect := func(box blockBox) {
		for z := max(0, box.min.Z); z <= min(d-1, box.max.Z); z++ {
			for x := max(0, box.min.X); x <= min(w-1, box.max.X); x++ {
				g.columns[x+w*z].top = -1
			}
		}
	}
	for _, box := range s.bundle.propBoxes {
		protect(box)
	}
	for _, id := range s.order {
		e := s.entities[id]
		// The current growth stage defines the occupied footprint of flora.
		// An animal walks off and protects nothing.
		// What can be built up again came later than the rock: it protects
		// nothing either, so the island beneath it stays the same.
		if e.Kind == c.EntityKindFlora || e.Kind == c.EntityKindAnimal || e.Restoration != nil {
			continue
		}
		box, err := s.bundle.entityBox(*e)
		if err != nil {
			return err
		}
		protect(box)
	}
	for _, box := range s.plantSpace().boxes {
		protect(box)
	}
	for _, lot := range s.bundle.manifest.Vegetation.SeedLots {
		g.reserve(cellOf(lot.Support))
	}
	for _, box := range s.bundle.manifest.Geology.Protected {
		blockBox{min: cellOf(box.Min), max: cellOf(box.Max)}.each(g.reserve)
	}
	return nil
}

// Only a change of wettable material can change contact: no write in
// this transform creates or removes a liquid. Set clears non-wettable bits.
func (g *geologyBuild) write(p Cell, mat uint16) {
	v := g.s.volume
	if v.Set(p.X, p.Y, p.Z, mat) && g.s.bundle.manifest.Blocks.Materials[mat].Wettable {
		v.SetWet(p.X, p.Y, p.Z, g.s.contactWet(p))
	}
}

func geologyRand(seed int64, id c.Slug) *Rand {
	h := fnv.New64a()
	h.Write([]byte(id))
	return NewRand(uint64(seed) ^ h.Sum64())
}

// A lattice point every 16 columns, including the far edge. The four
// weights sum to 256, bounding the weighted sum by 262144.
type thicknessGrid struct {
	stride int
	points []uint16
}

func thicknesses(rng *Rand, l c.GeologyLayer, w, d int) thicknessGrid {
	stride := w/16 + 1
	grid := thicknessGrid{stride, make([]uint16, stride*(d/16+1))}
	for i := range grid.points {
		grid.points[i] = uint16(int(l.MinThickness) + rng.IntN(int(l.MaxThickness-l.MinThickness+1)))
	}
	return grid
}

func (g thicknessGrid) at(x, z int) int {
	i := x/16 + g.stride*(z/16)
	u, v := x%16, z%16
	row := func(j int) int { return (16-u)*int(g.points[j]) + u*int(g.points[j+1]) }
	return ((16-v)*row(i) + v*row(i+g.stride) + 128) / 256
}

func (g *geologyBuild) layer() {
	s := g.s
	v := s.volume
	w, h, d := v.Size()
	m := s.bundle.manifest
	grids := make([][]thicknessGrid, len(m.Geology.Regions))
	for i := range g.columns {
		if g.columns[i].top < 0 {
			continue
		}
		x, z := i%w, i/w
		top := h - 1
		for top > 0 && v.At(x, top, z) == 0 {
			top--
		}
		mat := m.Blocks.Materials[v.At(x, top, z)]
		if top == 0 || mat.Category != c.BlockCategoryGround || slices.Contains(m.Geology.FixedSurfaces, mat.Slug) || g.shore(Cell{x, top, z}) {
			continue
		}
		for j, r := range m.Geology.Regions {
			if int64(top) < r.MinY || int64(top) > r.MaxY || !slices.Contains(r.Surfaces, mat.Slug) {
				continue
			}
			if grids[j] == nil {
				rng := geologyRand(m.Geology.Seed, r.ID)
				for _, l := range r.Layers {
					grids[j] = append(grids[j], thicknesses(rng, l, w, d))
				}
			}
			// Keep the cap. Only an explicit depth-zero deposit can change it.
			y := top - 1
			fill := func(n int, material uint16) {
				end := max(0, y-n)
				for ; y > end; y-- {
					if v.Category(v.At(x, y, z)) != c.BlockCategoryGround {
						return
					}
					p := Cell{x, y, z}
					if !g.blocked(p) {
						g.write(p, material)
					}
				}
			}
			for k, l := range r.Layers {
				fill(grids[j][k].at(x, z), g.ids[l.Material])
			}
			fill(y, g.ids[r.Base])
			g.columns[i] = geologyColumn{int16(top), int16(y + 1)}
			break
		}
	}
}

// Protect waterline columns even when the top is not wettable. A higher
// bank can still have a buried layer in contact with the pool.
func (g *geologyBuild) shore(p Cell) bool {
	v := g.s.volume
	for _, f := range cardinal {
		x, z := p.X+f.X, p.Z+f.Z
		for y := p.Y; y <= p.Y+1; y++ {
			if v.Inside(x, y, z) && v.Category(v.At(x, y, z)) == c.BlockCategoryFluid {
				return true
			}
		}
	}
	return false
}
