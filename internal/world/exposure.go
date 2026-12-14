package world

import (
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// An exposure page marks diggable blocks with an open face. Unlike a
// stand page it indexes the solid itself, regardless of headroom. Occupants
// and sight rays are checked against the live state at observation time.
func (b *Bundle) exposed(v *blocks.Volume, c Cell) bool {
	materials := b.manifest.Blocks.Materials
	if !materials[v.At(c.X, c.Y, c.Z)].Diggable {
		return false
	}
	for _, f := range faces {
		x, y, z := c.X+f.X, c.Y+f.Y, c.Z+f.Z
		if v.Inside(x, y, z) {
			m := v.At(x, y, z)
			if m == air || v.Category(m) == contracts.BlockCategoryFluid {
				return true
			}
		}
	}
	return false
}

func (b *Bundle) exposurePage(v *blocks.Volume, i int) *cellBits {
	if v.ChunkFingerprint(i) == blocks.AirFingerprint() {
		return nil
	}
	o := chunkOrigin(v, i)
	var page *cellBits
	for local := range blocks.ChunkCells {
		c := Cell{o.X + (local & 15), o.Y + (local >> 8), o.Z + ((local >> 4) & 15)}
		if b.exposed(v, c) {
			if page == nil {
				page = new(cellBits)
			}
			page.mark(local)
		}
	}
	return page
}

// A restored chunk can change a face in an unedited neighbouring chunk.
// Reuse all other opening pages, including on an unedited restore.
func (s *State) restoreExposure(chunks []contracts.BlockChunk) {
	s.exposure = s.bundle.startExposure
	if len(chunks) == 0 {
		return
	}
	v := s.volume
	rebuild := make([]bool, v.ChunkCount())
	for _, ch := range chunks {
		rebuild[ch.I] = true
		o := chunkOrigin(v, int(ch.I))
		for _, f := range faces {
			x, y, z := o.X+16*f.X, o.Y+16*f.Y, o.Z+16*f.Z
			if v.Inside(x, y, z) {
				rebuild[v.ChunkOf(x, y, z)] = true
			}
		}
	}
	s.exposure = slices.Clone(s.exposure)
	for i, dirty := range rebuild {
		if dirty {
			s.exposure[i] = s.bundle.exposurePage(v, i)
		}
	}
}

// Only the edited cell and its six neighbours can gain or lose exposure.
// Detach the page table on the first changed bit and each page at most once.
func (s *State) refreshExposure(c Cell) {
	v := s.volume
	var next []*cellBits
	refresh := func(p Cell) {
		if !v.Inside(p.X, p.Y, p.Z) {
			return
		}
		i, j := v.ChunkOf(p.X, p.Y, p.Z), localCell(p)
		before := s.exposure[i]
		if before.has(j) == s.bundle.exposed(v, p) {
			return
		}
		if next == nil {
			next = slices.Clone(s.exposure)
		}
		if next[i] == before {
			next[i] = new(cellBits)
			if before != nil {
				*next[i] = *before
			}
		}
		next[i][j>>6] ^= 1 << uint(j&63)
	}
	refresh(c)
	for _, f := range faces {
		refresh(Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z})
	}
	if next != nil {
		s.exposure = next
	}
}
