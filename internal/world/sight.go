package world

import (
	"math"

	"symbios/generated/go/contracts"
)

// The eyes are 22 fine voxels above the feet in the four-block body.
// Reach, vision range and distance ordering still use the feet.
func (s *State) eyePosition(feet contracts.Vec3) contracts.Vec3 {
	return eyePositionAt(s.volume.Spec(), feet)
}

func eyePositionAt(spec contracts.BlockVolumeSpec, feet contracts.Vec3) contracts.Vec3 {
	feet.Y = blockCoordinate(feet.Y, 2.75, spec.BlockMeters)
	return feet
}

// seesCell measures vision range from the feet to the cell centre, then
// traces sight from the eyes through air and fluid.
func (s *State) seesCell(actor *contracts.Entity, c Cell) bool {
	feet := actor.Transform.Position
	return blockInReach(feet, s.volume.Spec(), posOf(c), s.bundle.manifest.Perception.VisionRangeMeters) &&
		s.lineOfSight(s.eyePosition(feet), c)
}

// Solid targets are visible at any exposed, eye-facing face centre.
// For an entity or prop the target is the open cell at its base pivot.
func (s *State) lineOfSight(eye contracts.Vec3, target Cell) bool {
	v := s.volume
	if !v.Inside(target.X, target.Y, target.Z) {
		return false
	}
	if !s.solid(v.At(target.X, target.Y, target.Z)) {
		return s.sightRay(eye, target, Cell{})
	}
	for _, face := range faces {
		if s.sightRay(eye, target, face) {
			return true
		}
	}
	return false
}

func (s *State) visiblePivot(eye, pivot contracts.Vec3) bool {
	c, ok := cellAt(s.volume, pivot)
	return ok && s.sightRay(eye, c, Cell{})
}

// warmsThrough is visiblePivot for the warmth of a fire, which the shut things
// stop as well.
func (s *State) warmsThrough(eye, pivot contracts.Vec3, shut []blockBox) bool {
	c, ok := cellAt(s.volume, pivot)
	return ok && s.ray(eye, c, Cell{}, shut)
}

// Trace from the face back to the eye, starting in the adjacent voxel.
// A zero face starts at the centre of an air or fluid cell. Each crossing
// advances at least one axis by a block, so work is bounded by the sum of
// the three axis spans. Only the top of the volume opens onto sky.
func (s *State) sightRay(eye contracts.Vec3, target, face Cell) bool {
	return s.ray(eye, target, face, nil)
}

// ray is sightRay with some boxes more in its way.
func (s *State) ray(eye contracts.Vec3, target, face Cell, more []blockBox) bool {
	v := s.volume
	at := [3]int{target.X + face.X, target.Y + face.Y, target.Z + face.Z}
	if !v.Inside(at[0], at[1], at[2]) || s.solid(v.At(at[0], at[1], at[2])) {
		return false
	}

	// A ray aimed at a trunk's pivot can traverse that owner's own
	// cells. A plant and its supporting ground remain observable together
	// as in W3. A ray to anything beyond them still stops at the trunk.
	ix := s.plantSpace()
	blocked := func(p Cell) bool {
		if within(more, p) {
			return true
		}
		for _, i := range ix.stems[v.ChunkOf(p.X, p.Y, p.Z)] {
			box := ix.boxes[i]
			if !box.blocking || !box.contains(p) {
				continue
			}
			if face == (Cell{}) && box.contains(target) {
				continue
			}
			if target.Y+1 != box.min.Y || !box.contains(Cell{target.X, target.Y + 1, target.Z}) {
				return true
			}
		}
		return false
	}
	if blocked(Cell{at[0], at[1], at[2]}) {
		return false
	}

	// Quantize sub-cell movement once. With at most 4096 blocks per
	// axis plus eye height, the cross products below fit in 59 bits.
	const unit int64 = 1 << 16
	spec := v.Spec()
	relative := [3]float64{eye.X - spec.Origin.X, eye.Y - spec.Origin.Y, eye.Z - spec.Origin.Z}
	limit := [3]int64{spec.Size.X, spec.Size.Y + 3, spec.Size.Z}
	var step [3]int
	var next, span [3]int64
	for i, normal := range [3]int{face.X, face.Y, face.Z} {
		coord := relative[i] / spec.BlockMeters
		if !(coord >= 0 && coord < float64(limit[i])) {
			return false
		}
		start := int64(at[i])*unit + int64(1-normal)*(unit/2)
		delta := int64(math.Round(coord*float64(unit))) - start
		if normal != 0 && delta*int64(normal) <= 0 {
			return false // edge-on or facing away
		}
		step[i], span[i] = 1, delta
		if delta < 0 {
			step[i], span[i] = -1, -delta
		}
		next[i] = unit / 2
		if normal != 0 {
			next[i] = unit
		}
	}

	for {
		// Find the earliest crossing strictly before the eye. Compare
		// next/span as fractions so exact edge and corner ties survive.
		num, den := int64(1), int64(1)
		mask := 0
		for i := range 3 {
			if next[i] >= span[i] {
				continue
			}
			d := next[i]*den - span[i]*num
			if d < 0 {
				num, den, mask = next[i], span[i], 1<<i
			} else if d == 0 {
				mask |= 1 << i
			}
		}
		if mask == 0 {
			return true
		}
		// Test all nonempty subsets of the tied axes, including the
		// side cells that a diagonal step alone would miss.
		for subset := mask; subset != 0; subset = (subset - 1) & mask {
			x := at[0] + step[0]*(subset&1)
			y := at[1] + step[1]*(subset>>1&1)
			z := at[2] + step[2]*(subset>>2&1)
			if v.Inside(x, y, z) && (s.solid(v.At(x, y, z)) || blocked(Cell{x, y, z})) {
				return false
			}
		}
		for i := range 3 {
			if mask&(1<<i) != 0 {
				at[i] += step[i]
				next[i] += unit
			}
		}
	}
}
