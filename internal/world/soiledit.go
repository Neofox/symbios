package world

import (
	"cmp"
	"slices"

	"symbios/generated/go/contracts"
)

// Only a positive-capacity profile can form a soil bed and saturate.
func saturatedDigYield(profile contracts.SoilProfile) (contracts.Slug, bool) {
	return "material.mud", profile.MudEligible && profile.CapacityMm > 0
}

// Digging takes a material, never the site's water. Only an exposed
// support has a zone. Contact wetness is independent of saturation.
func (s *State) digYieldAt(c Cell, m contracts.BlockMaterial) []contracts.ItemStack {
	item := *m.Yields
	if wet, ok := saturatedDigYield(s.bundle.fields.profiles[s.at(c)]); ok {
		if bed, ok := s.FieldAt(c); ok && bed.HasSoil && bed.WaterML == bed.CapacityML {
			item = wet
		}
	}
	return []contracts.ItemStack{{ItemType: item, Quantity: 1}}
}

// An amendment needs a receiving bed. Check this before taking the
// item, even for a buried placement or a profile without its own soil.
func (s *State) canAmend(c Cell, m uint16) bool {
	p := s.bundle.fields.profiles[m]
	if p.CompostDose == 0 {
		return true
	}
	if !s.fields.fitsCompost(p.CompostDose) {
		return false
	}
	if p.CapacityMm > 0 && (!s.volume.Inside(c.X, c.Y+1, c.Z) || !s.solid(s.volume.At(c.X, c.Y+1, c.Z))) {
		return true
	}
	return len(s.amendmentNeighbours(c)) > 0
}

// The face below the placement is buried by the new solid and cannot
// receive a share. Every other adjacent surface stays exposed. Recompute
// after the write because the new bed may join two neighbouring zones.
func (s *State) amendmentNeighbours(c Cell) []zoneIndex {
	var zones []zoneIndex
	for _, off := range faces {
		if off.Y < 0 {
			continue
		}
		if z, ok := s.zoneIndexAt(Cell{c.X + off.X, c.Y + off.Y, c.Z + off.Z}); ok {
			zones = append(zones, z)
		}
	}
	slices.SortFunc(zones, func(a, b zoneIndex) int {
		return cmp.Or(cmp.Compare(a.patch, b.patch), cmp.Compare(a.zone, b.zone))
	})
	return slices.Compact(zones)
}

// Apply a single dose to the final terrain, equally per distinct zone.
// bedShare gives each indivisible leftover to an earlier zone key.
func (s *State) applyAmendment(c Cell, units int64) {
	if units == 0 {
		return
	}
	zones := s.amendmentNeighbours(c)
	if len(zones) == 0 {
		own, ok := s.zoneIndexAt(c)
		if !ok {
			panic("world: accepted amendment without a receiving bed")
		}
		zones = append(zones, own)
	}
	for i, z := range zones {
		p := s.fields.editPatch(z.patch)
		p.Zones[z.zone].Nutrients += bedShare(units, i, len(zones))
	}
	s.fields.CompostNutrients += units
}
