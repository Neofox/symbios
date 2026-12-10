// Package blocks holds the pure rules of the block volume. It obeys the same
// import ban as internal/world (see deps_test.go): no clock, randomness, I/O
// or network.
package blocks

import (
	"fmt"
	"math"

	contracts "symbios/generated/go/contracts"
)

// ValidateRules checks the cross-field invariants that the schema cannot
// express. A schema-valid rule set that fails here is still refused.
//
//   - Index 0 is air: its slug is "air", its category is air, and no other
//     material has category air.
//   - Slugs are unique.
//   - Exactly one material is bedrock.
//   - At least one material is fluid: a liquid, whose cells are the water
//     cells of a world (plan 5, L1, I27).
//   - Only ground and building materials may be diggable, placeable or
//     wettable.
//   - A diggable material has digMillis and yields.
//   - A fluid has liquid rules and no other material does; its spillHeadMm
//     lies in [minDepthMm, 500], and its volume has 0.5 m blocks (I28).
//   - chunkSize is 16, the codec's chunk edge.
//   - Every volume axis is divisible by chunkSize.
func ValidateRules(r contracts.BlockRules) error {
	ratio := r.Volume.BlockMeters / r.VoxelMeters
	if ratio < 1 || math.IsInf(ratio, 0) || ratio != math.Trunc(ratio) {
		return fmt.Errorf("blocks: block edge must fit a whole number of fine voxels")
	}
	if len(r.Materials) == 0 {
		return fmt.Errorf("blocks: no materials")
	}
	if first := r.Materials[0]; first.Slug != "air" || first.Category != contracts.BlockCategoryAir {
		return fmt.Errorf(`blocks: material 0 must be air (slug "%s", category "%s")`, first.Slug, first.Category)
	}
	seen := make(map[contracts.BlockMaterialSlug]int, len(r.Materials))
	bedrock, fluid := 0, 0
	for i, m := range r.Materials {
		if j, dup := seen[m.Slug]; dup {
			return fmt.Errorf(`blocks: material %d repeats slug "%s" of material %d`, i, m.Slug, j)
		}
		seen[m.Slug] = i
		switch m.Category {
		case contracts.BlockCategoryAir:
			if i != 0 {
				return fmt.Errorf(`blocks: material %d ("%s") has category air; only index 0 may`, i, m.Slug)
			}
		case contracts.BlockCategoryBedrock:
			bedrock++
		case contracts.BlockCategoryFluid:
			fluid++
		}
		editable := m.Category == contracts.BlockCategoryGround || m.Category == contracts.BlockCategoryBuilding
		if m.Diggable && !editable {
			return fmt.Errorf(`blocks: material %d ("%s") is %s and cannot be diggable`, i, m.Slug, m.Category)
		}
		if m.Placeable && !editable {
			return fmt.Errorf(`blocks: material %d ("%s") is %s and cannot be placeable`, i, m.Slug, m.Category)
		}
		if m.Wettable && !editable {
			return fmt.Errorf(`blocks: material %d ("%s") is %s and cannot be wettable`, i, m.Slug, m.Category)
		}
		if m.Diggable && m.DigMillis == nil {
			return fmt.Errorf(`blocks: diggable material %d ("%s") has no digMillis`, i, m.Slug)
		}
		if m.Diggable && m.Yields == nil {
			return fmt.Errorf(`blocks: diggable material %d ("%s") has no yields`, i, m.Slug)
		}
		if err := checkLiquid(i, m, r.Volume); err != nil {
			return err
		}
	}
	if bedrock != 1 {
		return fmt.Errorf("blocks: want exactly one bedrock material, have %d", bedrock)
	}
	if fluid < 1 {
		return fmt.Errorf("blocks: want at least one fluid material, have %d", fluid)
	}
	c := r.Volume.ChunkSize
	if c != ChunkSize {
		return fmt.Errorf("blocks: chunkSize is %d, the codec fixes it at %d", c, ChunkSize)
	}
	s := r.Volume.Size
	if s.X%c != 0 || s.Y%c != 0 || s.Z%c != 0 {
		return fmt.Errorf("blocks: size %dx%dx%d is not divisible by chunkSize %d", s.X, s.Y, s.Z, c)
	}
	return nil
}
