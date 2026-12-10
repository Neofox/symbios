package blocks

import (
	"fmt"
	"math"

	contracts "symbios/generated/go/contracts"
)

// The units of a liquid body (plan 5, W1, I4, I28). They belong to the 0.5 m
// block, not to a liquid: a layer is 500 mm, a full block holds 125 L, and
// 1 mm over a 0.25 m² cell is 0.25 L. ValidateRules refuses a fluid in a
// volume of any other block size, so this integer arithmetic never meets
// another edge. The TypeScript twin in packages/contracts/src/blocks.ts
// implements the same formulas, and block-vectors.json pins both.
const (
	// LayerMm is the height of one layer of blocks in millimetres.
	LayerMm = 500
	// BlockLiters is the volume of one block in litres.
	BlockLiters = 125
)

// liquidBlockMeters is the only block edge a volume with a fluid may have.
const liquidBlockMeters = 0.5

// BaseMm is the world y, in millimetres, of the bottom of layer 0:
// round(1000 · origin.y), halves rounded up as JavaScript's Math.round does.
// Layer y's bottom is BaseMm + LayerMm·y.
func BaseMm(v contracts.BlockVolumeSpec) int64 {
	// The conversion rounds the product, so it is never fused with what
	// follows (Go may fuse x*y + z), and comparing the fraction rather than
	// adding 0.5 matches Math.round on every input.
	x := float64(1000 * v.Origin.Y)
	r := math.Floor(x)
	if x-r >= 0.5 {
		r++
	}
	return int64(r)
}

// FloorDiv divides rounding toward negative infinity, as Math.floor does.
func FloorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// LevelOf is the level, in millimetres, of liters spread over a region whose
// cells per layer are counts (counts[y] cells in layer y). The lower layers
// fill first; the top layer t holds the rest:
//
//	level = bottom(t) + round_half_up(4·(V − 125·cellsBelow(t)) / cells(t))
//
// where t is the lowest layer the volume does not overfill, or the highest
// layer with cells, so a level may rise above the region's top. Layers without
// cells do not count. counts must hold at least one cell; with none, LevelOf
// returns baseMm.
func LevelOf(baseMm int64, counts []int32, liters int64) int64 {
	top := -1
	for y := len(counts) - 1; y >= 0; y-- {
		if counts[y] > 0 {
			top = y
			break
		}
	}
	below := int64(0)
	for y := 0; y <= top; y++ {
		n := int64(counts[y])
		if n <= 0 {
			continue
		}
		if liters <= below+BlockLiters*n || y == top {
			return baseMm + LayerMm*int64(y) + FloorDiv(8*(liters-below)+n, 2*n)
		}
		below += BlockLiters * n
	}
	return baseMm
}

// LitersAt is the inverse of LevelOf: the litres a region holds at levelMm.
// Each layer's cells hold the depth of the level above the layer's bottom,
// between 0 and 500 mm, except the highest layer with cells, which is not
// capped. The sum, in millimetres over 0.25 m² cells, is divided by 4 once
// per body, rounded half up.
func LitersAt(baseMm int64, counts []int32, levelMm int64) int64 {
	top := -1
	for y := len(counts) - 1; y >= 0; y-- {
		if counts[y] > 0 {
			top = y
			break
		}
	}
	x := int64(0)
	for y := 0; y <= top; y++ {
		n := int64(counts[y])
		if n <= 0 {
			continue
		}
		d := max(levelMm-(baseMm+LayerMm*int64(y)), 0)
		if y != top {
			d = min(d, LayerMm)
		}
		x += n * d
	}
	return FloorDiv(x+2, 4)
}

// checkLiquid checks material i's liquid rules (plan 5, L1, I27, I28): a fluid
// has them and nothing else does, its spill head lies between its minimum
// depth and the block edge, and its volume is cut into 0.5 m blocks.
func checkLiquid(i int, m contracts.BlockMaterial, v contracts.BlockVolumeSpec) error {
	fluid := m.Category == contracts.BlockCategoryFluid
	switch {
	case fluid && m.Liquid == nil:
		return fmt.Errorf(`blocks: material %d ("%s") is fluid and has no liquid rules`, i, m.Slug)
	case !fluid && m.Liquid != nil:
		return fmt.Errorf(`blocks: material %d ("%s") is %s and cannot have liquid rules`, i, m.Slug, m.Category)
	case !fluid:
		return nil
	}
	l := m.Liquid
	if l.SpillHeadMm < l.MinDepthMm {
		return fmt.Errorf(`blocks: material %d ("%s"): liquid spillHeadMm %d is below its minDepthMm %d`, i, m.Slug, l.SpillHeadMm, l.MinDepthMm)
	}
	if l.SpillHeadMm > LayerMm {
		return fmt.Errorf(`blocks: material %d ("%s"): liquid spillHeadMm %d is above the block edge of %d mm`, i, m.Slug, l.SpillHeadMm, LayerMm)
	}
	if v.BlockMeters != liquidBlockMeters {
		return fmt.Errorf(`blocks: material %d ("%s") is fluid in a volume of blockMeters %s; liquids need blockMeters %s`, i, m.Slug, jsNumber(v.BlockMeters), jsNumber(liquidBlockMeters))
	}
	return nil
}
