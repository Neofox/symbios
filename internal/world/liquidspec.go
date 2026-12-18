package world

import "symbios/generated/go/contracts"

// liquidSpec is one liquid's rules, read from its material's liquid entry
// (plan 5, L1, L3). The liquid core reads every depth, head, cap and cadence
// from here and holds no value of its own.
type liquidSpec struct {
	Material    uint16
	Slug        contracts.BlockMaterialSlug
	MinDepthMm  int64 // a spread must leave at least this depth in the cell's layer (W2)
	SpillHeadMm int64 // the spill level is the lowest counted lip's layer bottom plus this (W3), none for a land sheet (law 10)
	Cap         int64 // litres one lip cell passes per step: lipLitersPerTick · stepTicks
	StepTicks   int
	Wets        bool
}

// liquidSpecs lists the rules' liquids, ascending by material ID. ValidateRules
// gives every fluid material, and only those, a liquid entry.
func liquidSpecs(r contracts.BlockRules) []liquidSpec {
	var out []liquidSpec
	for i, m := range r.Materials {
		if m.Category != contracts.BlockCategoryFluid || m.Liquid == nil {
			continue
		}
		l := m.Liquid
		out = append(out, liquidSpec{
			Material: uint16(i), Slug: m.Slug, MinDepthMm: l.MinDepthMm, SpillHeadMm: l.SpillHeadMm,
			Cap: l.LipLitersPerTick * l.StepTicks, StepTicks: int(l.StepTicks), Wets: l.Wets,
		})
	}
	return out
}

// specOf is the spec of liquid material m; ok is false when m is not a
// liquid.
func (b *Bundle) specOf(m uint16) (liquidSpec, bool) {
	for _, spec := range b.liquidSpecs {
		if spec.Material == m {
			return spec, true
		}
	}
	return liquidSpec{}, false
}
