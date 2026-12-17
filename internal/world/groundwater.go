package world

import (
	"cmp"
	"math/bits"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// One shallow water table per patch. A full reserve raises the head
// 1 m from its base, 0.9 m below the mean permeable bed elevation.
const (
	groundDepthMM    = 900
	capillaryReachMM = 250
	capillaryRate    = 2 * columnMLPerMM // mL/h per dry column
	seepRate         = 4 * columnMLPerMM // mL/h at a single outlet
)

// Keep every permeable support for seeps and sea contact. Only the
// lowest one in each column contributes to the mean bed elevation.
// The four-bit side masks prevent exchange through a solid bank.
type groundGeometry struct {
	baseMM int64
	beds   []Cell
	sides  [4]uint8 // cardinal order, same bit positions on opposite sides
}

func (s *State) indexGroundwater(p *fieldPatch) {
	if p.groundCapacityML == 0 {
		return
	}
	r := s.bundle.fields
	g := &p.ground
	var height, columns int64
	for _, a := range p.terrain {
		if a.zone == 0 || r.profiles[p.Zones[a.zone-1].material].DrainageMmPerHour == 0 {
			continue
		}
		c := a.bed
		n := len(g.beds)
		g.beds = append(g.beds, c)
		if n > 0 && g.beds[n-1].X == c.X && g.beds[n-1].Z == c.Z {
			continue
		}
		columns++
		height += int64(c.Y+1) * blocks.LayerMm
		x, z := (c.X+r.originX)&(patchSide-1), (c.Z+r.originZ)&(patchSide-1)
		if z == 0 {
			g.sides[0] |= 1 << x
		}
		if x == patchSide-1 {
			g.sides[1] |= 1 << z
		}
		if z == patchSide-1 {
			g.sides[2] |= 1 << x
		}
		if x == 0 {
			g.sides[3] |= 1 << z
		}
	}
	if columns > 0 {
		g.baseMM = s.liquids.index.bottom(0) + height/columns - groundDepthMM
	}
}

func (s *State) headMM(bed Cell) int64 {
	p, _ := s.fieldColumn(bed.X, bed.Z)
	if p == nil || len(p.ground.beds) == 0 {
		return 0
	}
	return p.headMM()
}

func (p *fieldPatch) headMM() int64 {
	// The 1,000 mm rise cancels the 1,000 µL/mL conversion.
	return p.ground.baseMM + (1000*p.GroundML+p.GroundRemainderUL)/p.groundCapacityML
}

// Even a long step must stop at the outlet. Each mm of head represents
// groundCapacityML µL. The maximum capacity is 40,000,000 mL.
func (p *fieldPatch) aboveML(outletMM int64) int64 {
	rise := min(1000, max(0, outletMM-p.ground.baseMM))
	return max(0, (1000*p.GroundML+p.GroundRemainderUL-rise*p.groundCapacityML)/1000)
}

// Fractional rate allowances belong to the patch. No water is credited
// until a whole mL moves. A blocked edge keeps its fraction across edits.
type groundRates struct {
	Edge  [4]int64 `json:"edge"`
	Coast int64    `json:"coast"`
	Seep  int64    `json:"seep"`
	Rise  int64    `json:"rise"`
}

func (r groundRates) valid() bool {
	for _, n := range [...]int64{r.Edge[0], r.Edge[1], r.Edge[2], r.Edge[3], r.Coast, r.Seep, r.Rise} {
		if n < 0 || n >= millisPerHour {
			return false
		}
	}
	return true
}

func groundAllowance(rate, dtMS int64, rest *int64) int64 {
	// Up to 16 columns × 250 mL/mm × 10,000 mm/h for at most 1 h.
	n := rate*dtMS + *rest
	*rest = n % millisPerHour
	return n / millisPerHour
}

func (s *State) recharge(p *fieldPatch, dtMS int64) {
	head := p.headMM()
	for i := range p.Zones {
		z := &p.Zones[i]
		if s.zoneFrozen(z) {
			continue // frozen ground keeps its water and its drainage fractions
		}
		carry := z.DrainageCarryML
		z.DrainageCarryML = 0
		rate := s.bundle.fields.profiles[z.material].DrainageMmPerHour
		excess := z.WaterML - z.capacityML/2
		if rate == 0 || excess <= 0 || p.spareGroundML() == 0 || head >= s.liquids.index.bottom(z.Bed.Y+1) {
			continue
		}
		allow := groundAllowance(rate*columnMLPerMM*int64(len(z.beds)), dtMS, &z.DrainageRemainder)
		ml := min(allow+carry, excess, p.spareGroundML())
		z.WaterML -= ml
		p.GroundML += ml
		s.fields.DrainageML += ml
	}
}

type groundGrant struct {
	from, to, side int // patch indices and donor's cardinal side
	ml             int64
}

// Scale a short, canonically ordered list to its shared limit. Using
// cumulative shares assigns the entire integer remainder deterministically.
func limitGround(grants []groundGrant, limit int64) {
	var total int64
	for _, g := range grants {
		total += g.ml
	}
	if total <= limit {
		return
	}
	var cumulative, used int64
	for i, g := range grants {
		cumulative += g.ml
		next := cumulative * limit / total
		grants[i].ml, used = next-used, next
	}
}

// Both donor and receiver limits use the post-drainage snapshot. Only
// rate fractions change during this pass. A lookup may find a sleeping
// receiver outside Active. A missing patch has no open face.
func (s *State) groundGrants(donors []int, dtMS int64, directions [4]int) []groundGrant {
	f := s.fields
	var grants []groundGrant
	for _, i := range donors {
		p := f.Patches[i]
		anchor := p.ground.beds[0]
		head := p.headMM()
		var shares [4]groundGrant
		for _, side := range directions {
			mask := p.ground.sides[side]
			if mask == 0 {
				continue
			}
			dir := cardinal[side]
			other := s.bundle.fields.patchKey(anchor.X+patchSide*dir.X, anchor.Z+patchSide*dir.Z)
			j, ok := f.patchIndex(other)
			if !ok {
				continue
			}
			q := f.Patches[j]
			width := bits.OnesCount8(mask & q.ground.sides[(side+2)%4])
			if width == 0 || q.spareGroundML() == 0 {
				continue
			}
			// One mL/h per mm of positive head per permeable face,
			// up to one litre per face per hour.
			diff := min(1000, head-q.headMM())
			if diff > 0 {
				ml := groundAllowance(diff*int64(width), dtMS, &p.GroundRates.Edge[side])
				shares[side] = groundGrant{i, j, side, ml}
			}
		}
		limitGround(shares[:], p.GroundML)
		for _, g := range shares {
			if g.ml > 0 {
				grants = append(grants, g)
			}
		}
	}
	slices.SortFunc(grants, func(a, b groundGrant) int {
		return cmp.Or(cmp.Compare(a.to, b.to), cmp.Compare(a.side, b.side))
	})
	for first := 0; first < len(grants); {
		end := first + 1
		for end < len(grants) && grants[end].to == grants[first].to {
			end++
		}
		limitGround(grants[first:end], f.Patches[grants[first].to].spareGroundML())
		first = end
	}
	return slices.DeleteFunc(grants, func(g groundGrant) bool { return g.ml == 0 })
}

// Standalone calls need the same receiving limits as the scheduled
// exchange. The latter reuses its existing pass and reservations.
func (s *State) exchangeGroundwater(dtMS int64) {
	if dtMS > 0 {
		s.beginSoilPass().exchangeGroundwater(dtMS)
	}
}

func (pass *soilPass) exchangeGroundwater(dtMS int64) {
	if pass.s.bundle.manifest.Soil.GroundwaterCapacityMm == 0 {
		return
	}
	for dtMS > millisPerHour {
		pass.exchangeGroundwater(millisPerHour)
		dtMS -= millisPerHour
	}
	pass.moveGroundwater(dtMS, [4]int{0, 1, 2, 3})
}

func (pass *soilPass) moveGroundwater(dtMS int64, directions [4]int) []groundGrant {
	s := pass.s
	f, x := s.fields, s.liquids.index
	donors := make([]int, 0, len(f.Active))
	for _, key := range f.Active {
		i, _ := f.patchIndex(key)
		if len(f.Patches[i].ground.beds) > 0 {
			// Own each donor once before changing rates or debiting it.
			p := f.editPatch(i)
			s.recharge(p, dtMS)
			if p.GroundML > 0 {
				donors = append(donors, i)
			}
		}
	}
	grants := s.groundGrants(donors, dtMS, directions)
	for _, g := range grants {
		f.Patches[g.from].GroundML -= g.ml
		f.GroundwaterExchangeML += g.ml
	}
	// No patch can spend its neighbours' incoming grants in this step.
	var sea bodySlot
	for _, e := range x.byID {
		if x.kindOf(e.slot) == contracts.WaterBodyKindSea && x.liquidOf(e.slot) == s.bundle.fields.water {
			sea = e.slot
			break
		}
	}
	for _, i := range donors {
		if p := f.Patches[i]; p.GroundML > 0 {
			s.releaseGroundwater(p, dtMS, sea, pass.receiving)
		}
	}
	var wake []patchKey
	for _, g := range grants {
		p := f.editPatch(g.to)
		p.GroundML += g.ml
		if _, ok := slices.BinarySearchFunc(f.Active, p.Key, comparePatch); !ok {
			wake = append(wake, p.Key)
		}
	}
	if len(wake) > 0 {
		f.Active = mergePatchKeys(f.Active, slices.Compact(wake))
	}
	return grants
}

func bordersSea(x *liquidIndex, p *fieldPatch, sea bodySlot) bool {
	for _, bed := range p.ground.beds {
		for _, d := range faces {
			if x.slotAt(Cell{bed.X + d.X, bed.Y + d.Y, bed.Z + d.Z}) == sea {
				return true
			}
		}
	}
	return false
}

func (s *State) releaseGroundwater(p *fieldPatch, dtMS int64, sea bodySlot, held map[Cell]int64) {
	f, x := s.fields, s.liquids.index
	if sea != 0 && p.headMM() > x.levelOf(sea) && bordersSea(x, p, sea) {
		rate := min(1000, p.headMM()-x.levelOf(sea))
		ml := min(groundAllowance(rate, dtMS, &p.GroundRates.Coast), p.aboveML(x.levelOf(sea)))
		p.GroundML -= ml
		f.GroundwaterToSeaML += ml
	}
	for i := range p.Zones {
		z := &p.Zones[i]
		need := min(spareWholeML(z.capacityML/2, z.WaterML, z.WaterRemainderUL), z.spareML()-held[z.Bed])
		if p.GroundML == 0 || need <= 0 || s.zoneFrozen(z) || p.headMM()+capillaryReachMM < x.bottom(z.Bed.Y+1) ||
			s.bundle.fields.profiles[z.material].DrainageMmPerHour == 0 {
			continue
		}
		allow := groundAllowance(capillaryRate*int64(len(z.beds)), dtMS, &p.GroundRates.Rise)
		ml := min(allow, need, p.GroundML)
		z.WaterML += ml
		p.GroundML -= ml
		f.CapillaryRiseML += ml
	}
	// Lowest open outlet, with ties in (z,x,y) order. Existing liquid
	// and film raise the outlet. Fixed bodies never receive a seep.
	var outlet Cell
	level := p.headMM()
	for _, bed := range p.ground.beds {
		h := x.bottom(bed.Y + 1)
		if h >= level {
			continue
		}
		if b := x.slotAt(Cell{bed.X, bed.Y + 1, bed.Z}); b != 0 {
			if fixedLevel(x.kindOf(b)) || x.liquidOf(b) != s.bundle.fields.water {
				continue
			}
			h = max(h, x.levelOf(b))
		}
		if i, ok := slices.BinarySearchFunc(p.Beds, bed, compareBalance); ok {
			h += p.Beds[i].FilmML / columnMLPerMM
		}
		if h < level {
			outlet, level = bed, h
		}
	}
	if level < p.headMM() {
		ml := min(groundAllowance(seepRate, dtMS, &p.GroundRates.Seep), p.aboveML(level))
		if ml > 0 {
			p.GroundML -= ml
			p.Beds = creditFilm(p.Beds, bedBalance{Bed: outlet, FilmML: ml})
			f.SeepageML += ml
		}
	}
}
