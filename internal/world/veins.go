package world

import (
	"fmt"

	c "symbios/generated/go/contracts"
)

// Build a start list once per rule. Growth consults the live volume, so
// earlier veins take priority even when the next rule also names their host.
type veinBuilder struct {
	*geologyBuild
	rule           c.GeologyDeposit
	material       uint16
	hosts          [256]bool
	rng            *Rand
	seen           map[Cell]bool
	frontier, vein []Cell
}

func (g *geologyBuild) deposit(d c.GeologyDeposit) error {
	b := veinBuilder{geologyBuild: g, rule: d, material: g.ids[d.Material], rng: geologyRand(g.s.bundle.manifest.Geology.Seed, d.ID), seen: make(map[Cell]bool)}
	for _, host := range d.Hosts {
		b.hosts[g.ids[host]] = true
	}
	exposed, buried := b.starts()
	ix := g.s.liquids.index
	for n := int64(0); n < d.Count; n++ {
		open := n < d.ExposedCount
		candidates := buried
		if open {
			candidates = exposed
		}
		placed := false
		for attempt := int64(0); attempt < d.Attempts && len(candidates) > 0; attempt++ {
			i := b.rng.IntN(len(candidates))
			p := ix.cellAt(candidates[i])
			// Remove sampled starts in constant time. A failed start has
			// fewer than minSize reachable cells and cannot improve later.
			last := len(candidates) - 1
			candidates[i] = candidates[last]
			candidates = candidates[:last]
			if b.grow(p, open) {
				for _, cell := range b.vein {
					g.write(cell, b.material)
					g.reserve(cell)
				}
				placed = true
				break
			}
		}
		if open {
			exposed = candidates
		} else {
			buried = candidates
		}
		if !placed {
			return fmt.Errorf("world: geology %s: short %d of %d veins (exposed=%t, minimum size %d)", d.ID, d.Count-n, d.Count, open, d.MinSize)
		}
	}
	return nil
}

func bareGround(slug c.BlockMaterialSlug) bool {
	switch slug {
	case "dirt", "sand", "dune_sand", "clay", "stone", "rock", "loam", "gravel", "peat", "grey_clay", "red_clay", "limestone", "granite", "sandstone":
		return true
	}
	return false
}

func (b *veinBuilder) host(p Cell) bool {
	v := b.s.volume
	if !v.Inside(p.X, p.Y, p.Z) {
		return false
	}
	w, _, _ := v.Size()
	column := b.columns[p.X+w*p.Z]
	depth := int64(column.top) - int64(p.Y)
	if column.top <= 0 || p.Y < int(column.bottom) || depth < b.rule.MinDepth || depth > b.rule.MaxDepth {
		return false
	}
	mat := v.At(p.X, p.Y, p.Z)
	return b.hosts[mat] && !b.blocked(p) && (depth > 0 || bareGround(b.s.bundle.manifest.Blocks.Materials[mat].Slug))
}

// Exposed means at least one face adjoins air or fluid inside the world.
// Admission also reserves a one-cell gap from earlier veins of this material.
func (b *veinBuilder) candidate(p Cell) (exposed, ok bool) {
	if !b.host(p) {
		return false, false
	}
	v := b.s.volume
	for _, f := range faces {
		x, y, z := p.X+f.X, p.Y+f.Y, p.Z+f.Z
		if !v.Inside(x, y, z) {
			continue
		}
		m := v.At(x, y, z)
		if m == b.material {
			return false, false
		}
		if !b.s.solid(m) {
			exposed = true
		}
	}
	return exposed, true
}

func (b *veinBuilder) starts() (exposed, buried []int32) {
	ix := b.s.liquids.index
	for i, col := range b.columns {
		low := max(int(col.bottom), int(col.top)-int(b.rule.MaxDepth))
		for y := int(col.top) - int(b.rule.MinDepth); y >= low && col.top > 0; y-- {
			p := Cell{i % ix.sx, y, i / ix.sx}
			open, ok := b.candidate(p)
			if !ok {
				continue
			}
			if open && b.rule.ExposedCount > 0 {
				exposed = append(exposed, ix.index(p))
			}
			if !open && b.rule.ExposedCount < b.rule.Count {
				buried = append(buried, ix.index(p))
			}
		}
	}
	return exposed, buried
}

// Expand through a stable six-face frontier without touching the volume.
// Each accepted cell adds at most six candidates. A short frontier can
// still yield a whole vein when its size lies in the requested range.
func (b *veinBuilder) grow(start Cell, exposed bool) bool {
	if open, ok := b.candidate(start); !ok || open != exposed {
		return false
	}
	target := int(b.rule.MinSize) + b.rng.IntN(int(b.rule.MaxSize-b.rule.MinSize+1))
	clear(b.seen)
	b.seen[start] = true
	b.frontier = append(b.frontier[:0], start)
	b.vein = b.vein[:0]
	for len(b.frontier) > 0 {
		i := b.rng.IntN(len(b.frontier))
		p := b.frontier[i]
		last := len(b.frontier) - 1
		b.frontier[i] = b.frontier[last]
		b.frontier = b.frontier[:last]
		b.vein = append(b.vein, p)
		if len(b.vein) == target {
			break
		}
		for _, f := range faces {
			q := Cell{p.X + f.X, p.Y + f.Y, p.Z + f.Z}
			if b.seen[q] {
				continue
			}
			b.seen[q] = true
			if open, ok := b.candidate(q); ok && (exposed || !open) {
				b.frontier = append(b.frontier, q)
			}
		}
	}
	return len(b.vein) >= int(b.rule.MinSize)
}
