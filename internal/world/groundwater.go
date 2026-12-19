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

	// baseflowRate is the baseflow conductance (soil law 6): each seepage
	// face passes 4 mL/h per mm of head above the receiving body's level,
	// counted up to 1,000 mm, so at most 4 L/h per face. A bank patch with
	// four faces carries the island's mean drainage, about 800 mL/h per land
	// patch, at 50 mm of head. Calibrated on the island (W2.2, Task 3c);
	// see docs/superpowers/evidence/2026-12-18-island/calibration.md.
	baseflowRate = 4
)

// Keep every permeable support for seeps and seepage faces. Only the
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
	Edge [4]int64 `json:"edge"`
	Base int64    `json:"base"` // baseflow, shared by every receiving body
	Seep int64    `json:"seep"`
	Rise int64    `json:"rise"`
}

func (r groundRates) valid() bool {
	for _, n := range [...]int64{r.Edge[0], r.Edge[1], r.Edge[2], r.Edge[3], r.Base, r.Seep, r.Rise} {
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
	f := s.fields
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
	var land []bool
	if len(donors) > 0 {
		land = s.landBodies()
	}
	for _, i := range donors {
		if p := f.Patches[i]; p.GroundML > 0 {
			s.releaseGroundwater(p, dtMS, pass.receiving, land)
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

// landBodies marks, by slot, each body that stands on land: one with a cell
// that was air at the opening resting on a solid cell. A pond or a stream
// that has spilled over its banks, or a sheet that rain poured on the
// ground, stands on land. A lake risen inside its banks does not, as its new
// cells rest on its own water, nor a channel widened or deepened into cells
// dug out of the ground, which were solid at the opening. Chunks the liquid
// index still shares with the opening's are unchanged and skipped.
func (s *State) landBodies() []bool {
	x, start, opening := s.liquids.index, s.bundle.liquidStart, s.bundle.start
	out := make([]bool, len(x.bodies)+1)
	for i, ch := range x.chunks {
		if ch == nil || ch == start.chunks[i] {
			continue
		}
		base := start.chunks[i]
		cx, cz, cy := i%x.nx*blocks.ChunkSize, i/x.nx%x.nz*blocks.ChunkSize, i/(x.nx*x.nz)*blocks.ChunkSize
		for k, b := range &ch.slots {
			if b == 0 || out[b] || base != nil && base.slots[k] != 0 {
				continue
			}
			c := Cell{cx + k%blocks.ChunkSize, cy + k/(blocks.ChunkSize*blocks.ChunkSize), cz + k/blocks.ChunkSize%blocks.ChunkSize}
			if c.Y > 0 && opening.At(c.X, c.Y, c.Z) == air && x.slotAt(Cell{c.X, c.Y - 1, c.Z}) == 0 && s.volume.At(c.X, c.Y-1, c.Z) != air {
				out[b] = true
			}
		}
	}
	return out
}

// baseflowReceiver is one body that a patch's seepage faces touch.
type baseflowReceiver struct {
	slot        bodySlot
	faces, rate int64
}

// seepageFaces lists the bodies the patch can discharge into, in body ID
// order. A seepage face is a permeable bed's side face against a cell of a
// field-water pool or the sea whose level lies below the bed's top. A sheet
// lying on the beds has its level above their tops, so it never receives.
// No body that stands on land (landBodies) receives through any face, so
// baseflow never feeds a flood: not a sheet rain poured on the step below a
// riser, which touches the riser's beds as a channel touches its bank, nor
// a pond spilled over its banks. A channel dug wider or deeper is still
// incised and receives. A body's name plays no part: a channel that
// dried or split and refilled under a formed ID (wb_f…) drains its banks
// again. Springs, whose level is fixed, and frozen pools, whose waterline is
// ice, receive nothing either. Bodies at or above the head are left out.
func (s *State) seepageFaces(p *fieldPatch, head int64, land []bool) []baseflowReceiver {
	x := s.liquids.index
	var out []baseflowReceiver
	for _, bed := range p.ground.beds {
		top := x.bottom(bed.Y + 1)
		for _, d := range cardinal {
			b := x.slotAt(Cell{bed.X + d.X, bed.Y, bed.Z + d.Z})
			if b == 0 || x.levelOf(b) >= top || x.levelOf(b) >= head || x.liquidOf(b) != s.bundle.fields.water ||
				x.kindOf(b) == contracts.WaterBodyKindSpring || land[b] || s.bodyFrozen(x.idOf(b)) {
				continue
			}
			if i := slices.IndexFunc(out, func(r baseflowReceiver) bool { return r.slot == b }); i >= 0 {
				out[i].faces++
			} else {
				out = append(out, baseflowReceiver{slot: b, faces: 1})
			}
		}
	}
	slices.SortFunc(out, func(a, b baseflowReceiver) int { return cmp.Compare(x.idOf(a.slot), x.idOf(b.slot)) })
	return out
}

// baseflow discharges groundwater through the patch's seepage faces. The
// head before any debit sets each body's rate: baseflowRate per face per mm
// above its level, up to 1,000 mm. The patch's one allowance is shared by
// rate in body ID order, using cumulative shares, and each share is capped
// by the water above its body's level, so the head never falls below a
// receiving level. The sea takes its share out of the world. A pool's share
// waits in transit and joins it at the next water step, like rain on it.
func (s *State) baseflow(p *fieldPatch, dtMS int64, land []bool) {
	head := p.headMM()
	receivers := s.seepageFaces(p, head, land)
	if len(receivers) == 0 {
		return
	}
	f, x := s.fields, s.liquids.index
	var total int64
	for i := range receivers {
		r := &receivers[i]
		r.rate = baseflowRate * r.faces * min(1000, head-x.levelOf(r.slot))
		total += r.rate
	}
	allow := groundAllowance(total, dtMS, &p.GroundRates.Base)
	var cumulative, used int64
	for _, r := range receivers {
		cumulative += r.rate
		next := cumulative * allow / total
		ml := min(next-used, p.aboveML(x.levelOf(r.slot)))
		used = next
		if ml <= 0 {
			continue
		}
		p.GroundML -= ml
		if x.kindOf(r.slot) == contracts.WaterBodyKindSea {
			f.GroundwaterToSeaML += ml
			continue
		}
		f.detach()
		f.creditPool(x.idOf(r.slot), ml)
		f.GroundwaterToBodyML += ml
	}
}

// seepOutlet is the patch's lowest open outlet below its head, with ties in
// (z,x,y) order, and the outlet's level. Existing liquid and film raise an
// outlet. Fixed bodies never receive a seep. With no outlet the level is
// the head itself.
func (s *State) seepOutlet(p *fieldPatch) (Cell, int64) {
	x := s.liquids.index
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
	return outlet, level
}

func (s *State) releaseGroundwater(p *fieldPatch, dtMS int64, held map[Cell]int64, land []bool) {
	f, x := s.fields, s.liquids.index
	s.baseflow(p, dtMS, land)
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
	if outlet, level := s.seepOutlet(p); level < p.headMM() {
		ml := min(groundAllowance(seepRate, dtMS, &p.GroundRates.Seep), p.aboveML(level))
		if ml > 0 {
			p.GroundML -= ml
			p.Beds = creditFilm(p.Beds, bedBalance{Bed: outlet, FilmML: ml})
			f.SeepageML += ml
		}
	}
}
