package world

import (
	"fmt"

	"symbios/generated/go/contracts"
)

// Every counter must fit the exact integer range in an experimental
// report. This leaves room for converting the entire field stock to µL,
// or adding all the (much smaller) ledger terms in mL.
const fieldLimit int64 = 1<<53 - 1

// fieldLedger holds cumulative field transfers. Only external sources and
// sinks enter the combined water identity. Internal transfers are diagnostics.
type fieldLedger struct {
	OpeningCarriedML      int64 `json:"openingCarriedMl"`
	ConsumedML            int64 `json:"consumedMl"`
	IrrigatedML           int64 `json:"irrigatedMl"`
	ReturnedNutrients     int64 `json:"returnedNutrients"`
	OpeningML             int64 `json:"openingMl"`
	OpeningRemainderUL    int64 `json:"openingRemainderUl"`
	OpeningNutrients      int64 `json:"openingNutrients"`
	AdmittedRainML        int64 `json:"admittedRainMl"`
	ExcludedRainML        int64 `json:"excludedRainMl"`
	AdmittedSnowML        int64 `json:"admittedSnowMl"`
	ExcludedSnowML        int64 `json:"excludedSnowMl"`
	MeltML                int64 `json:"meltMl"` // snow returned to film, an internal transfer
	SurfaceToSeaML        int64 `json:"surfaceToSeaMl"`
	SurfaceToSpringML     int64 `json:"surfaceToSpringMl"`
	GroundwaterToSeaML    int64 `json:"groundwaterToSeaMl"`
	GroundwaterToBodyML   int64 `json:"groundwaterToBodyMl"` // baseflow into finite pools, an internal transfer
	OpenEvaporationML     int64 `json:"openEvaporationMl"`
	FilmEvaporationML     int64 `json:"filmEvaporationMl"`
	SoilEvaporationML     int64 `json:"soilEvaporationMl"`
	UptakeML              int64 `json:"uptakeMl"`
	TranspirationML       int64 `json:"transpirationMl"` // drawn by canopies beyond growth; leaves the world
	InfiltrationML        int64 `json:"infiltrationMl"`
	DrainageML            int64 `json:"drainageMl"`
	GroundwaterExchangeML int64 `json:"groundwaterExchangeMl"`
	CapillaryRiseML       int64 `json:"capillaryRiseMl"`
	SeepageML             int64 `json:"seepageMl"`
	RunoffML              int64 `json:"runoffMl"`
	CompostNutrients      int64 `json:"compostNutrients"`
	UptakeNutrients       int64 `json:"uptakeNutrients"`
	ExcavatedNutrients    int64 `json:"excavatedNutrients"`
}

// WaterBudget is a read-only accounting snapshot. PendingML is a subset
// of FilmML, which also includes unflushed land rain. SnowML is the
// snowpack, including unflushed land snow. TransitML counts pool credits
// awaiting the liquid writer: rain and snow on pools, and baseflow into
// them. Never include a pending withdrawal
// while the source still owns the water.
type WaterBudget struct {
	MaxWaitTicks    contracts.Tick
	CapacityLimited bool
	fieldLedger
	CarriedML, DrawnML                                                                       int64
	OpeningFiniteML, FiniteML, FilmML, SoilML, GroundwaterML, TransitML, CreditedFractionsML int64
	SnowML                                                                                   int64
	StoredML, StoredRemainderUL, PendingML, ResidualML, ResidualUL                           int64
	OtherInputsML, SpringOutML, SeaOutML, LiquidToSeaML, FieldInML, FieldOutML               int64
	AvailableNutrients, NutrientResidual                                                     int64
}

func (s *State) openingFiniteLiters(slug contracts.BlockMaterialSlug) int64 {
	var liters int64
	for _, w := range s.bundle.start.Water() {
		c := cellOf(w.Anchor)
		if w.VolumeLiters != nil && s.bundle.manifest.Blocks.Materials[s.bundle.start.At(c.X, c.Y, c.Z)].Slug == slug {
			liters += *w.VolumeLiters
		}
	}
	return liters
}

// Inventory is a separate physical store. Recount every owner's actual
// stacks at audit and recovery, independent of the transfer counters.
// At most maxEntities × maxInventoryUnits litres are held.
func (s *State) carriedWaterML() int64 {
	var liters int64
	for _, id := range s.order {
		liters += itemCount(s.entities[id].Inventory, waterItem)
	}
	return liters * 1000
}

// WaterBudget sums the current stores independently of the ledger. Whole
// owner mL stay in their own store. Sum all credited µL before dividing
// once, retaining a possible final sub-mL residue even in the opening.
func (s *State) WaterBudget() WaterBudget {
	var b WaterBudget
	b.OpeningFiniteML = s.openingFiniteLiters("water") * 1000
	b.CarriedML = s.carriedWaterML()
	b.FiniteML = s.FiniteLiquidLiters("water") * 1000
	l := s.LiquidLedger("water")
	b.setLiquidTransfers(l)
	f := s.fields
	b.fieldLedger = f.fieldLedger
	b.LiquidToSeaML += f.SurfaceToSeaML
	b.SpringOutML -= f.SurfaceToSpringML
	var ul int64
	for _, credit := range f.PoolRain {
		b.TransitML += credit.ML
	}
	for _, site := range f.Pending {
		b.PendingML += site.FilmML
		ul += site.FilmRemainderUL
	}
	b.FilmML = b.PendingML
	for _, site := range f.Floor {
		b.FilmML += site.ML
	}
	// Stock held under a cover is still soil at its site.
	for _, site := range f.Buried {
		b.AvailableNutrients += site.Nutrients
	}
	// Offers are holds on supported films. Count their waiting
	// volume only in the diagnostic, never a second time in storage.
	for _, offer := range f.Pools {
		b.PendingML += offer.ML
	}
	age, delay := s.poolWait()
	b.MaxWaitTicks, b.CapacityLimited = age, delay != nil
	for _, p := range f.Patches {
		b.FilmML += s.patchRain(p, false)
		b.SnowML += s.patchSnow(p, false)
		for _, site := range p.Snow {
			b.SnowML += site.ML
		}
		b.GroundwaterML += p.GroundML
		ul += p.GroundRemainderUL
		for _, z := range p.Zones {
			b.SoilML += z.WaterML
			b.AvailableNutrients += z.Nutrients
			ul += z.WaterRemainderUL
		}
		for _, site := range p.Beds {
			b.FilmML += site.FilmML
			ul += site.FilmRemainderUL
		}
	}
	b.CreditedFractionsML, b.StoredRemainderUL = ul/1000, ul%1000
	b.StoredML = b.CarriedML + b.FiniteML + b.FilmML + b.SnowML + b.SoilML + b.GroundwaterML + b.TransitML + b.CreditedFractionsML
	b.closeIdentities()
	return b
}

func (b *WaterBudget) setLiquidTransfers(l liquidLedger) {
	b.OtherInputsML, b.SpringOutML = l.InputIn*1000, l.SpringOut*1000
	b.SeaOutML, b.LiquidToSeaML = l.SeaOut*1000, l.SeaIn*1000
	b.DrawnML = l.DrawOut * 1000
	b.FieldInML, b.FieldOutML = l.FieldIn*1000, l.FieldOut*1000
}

func (b *WaterBudget) closeIdentities() {
	b.ResidualML = b.StoredML - b.OpeningML - b.AdmittedRainML - b.AdmittedSnowML - b.OtherInputsML - b.SpringOutML - b.SeaOutML +
		b.LiquidToSeaML + b.GroundwaterToSeaML + b.OpenEvaporationML + b.FilmEvaporationML + b.SoilEvaporationML + b.UptakeML + b.TranspirationML + b.ConsumedML
	b.ResidualUL = b.StoredRemainderUL - b.OpeningRemainderUL
	b.NutrientResidual = b.AvailableNutrients - b.OpeningNutrients - b.CompostNutrients - b.ReturnedNutrients + b.UptakeNutrients + b.ExcavatedNutrients
}

// The checkpoint bounds both the cumulative input and the combined
// available and excavated stock. Repartitioning preserves their sum.
func (l fieldLedger) soilStock() int64 {
	return l.OpeningNutrients + l.CompostNutrients + l.ReturnedNutrients - l.UptakeNutrients
}

// Catalog recipes have at most one stack of each item and at most
// 10,000 units in total.
func waterAmountML(items []contracts.ItemStack) int64 {
	for _, item := range items {
		if item.ItemType == waterItem {
			return item.Quantity * 1000
		}
	}
	return 0
}

func (l fieldLedger) fitsConsumption(ml int64) bool {
	return ml >= 0 && ml <= fieldLimit-l.ConsumedML
}

func (l fieldLedger) fitsCompost(units int64) bool {
	return units >= 0 && units <= fieldLimit-l.CompostNutrients && units <= fieldLimit-l.soilStock()
}

func (l fieldLedger) valid() bool {
	if l.OpeningCarriedML > maxEntities*maxInventoryUnits*1000 || l.OpeningCarriedML > l.OpeningML {
		return false
	}
	for _, n := range [...]int64{l.OpeningCarriedML, l.ConsumedML, l.IrrigatedML} {
		if n < 0 || n > fieldLimit || n%1000 != 0 {
			return false
		}
	}
	for _, n := range [...]int64{l.OpeningML, l.OpeningNutrients, l.AdmittedRainML, l.ExcludedRainML, l.AdmittedSnowML, l.ExcludedSnowML, l.MeltML,
		l.SurfaceToSeaML, l.SurfaceToSpringML, l.GroundwaterToSeaML, l.GroundwaterToBodyML, l.OpenEvaporationML, l.FilmEvaporationML, l.SoilEvaporationML, l.UptakeML, l.TranspirationML,
		l.InfiltrationML, l.DrainageML, l.GroundwaterExchangeML, l.CapillaryRiseML, l.SeepageML, l.RunoffML,
		l.CompostNutrients, l.ReturnedNutrients, l.UptakeNutrients, l.ExcavatedNutrients} {
		if n < 0 || n > fieldLimit {
			return false
		}
	}
	return l.OpeningRemainderUL >= 0 && l.OpeningRemainderUL < 1000
}

// CheckFieldBalances checks the finite, carried and combined identities.
// Moving water into a field can balance the combined budget even when a
// liquid entry is missing.
func (s *State) CheckFieldBalances() error {
	if !s.fields.fieldLedger.valid() {
		return fmt.Errorf("world: invalid field ledger")
	}
	for i, spec := range s.bundle.liquidSpecs {
		l := s.liquids.runs[i].ledger
		if !l.valid() || spec.Material != s.bundle.fields.water && (l.DrawOut != 0 || l.FieldIn != 0 || l.FieldOut != 0) {
			return fmt.Errorf("world: invalid field liquid ledger for %s", spec.Slug)
		}
		// Other fluids have no field transfers and are absent from WaterBudget.
		if spec.Material != s.bundle.fields.water &&
			s.FiniteLiquidLiters(spec.Slug) != s.openingFiniteLiters(spec.Slug)+l.InputIn+l.SpringOut+l.SeaOut-l.SeaIn {
			return fmt.Errorf("world: liquid ledger differs from finite %s", spec.Slug)
		}
	}
	l := s.LiquidLedger("water")
	b := s.WaterBudget()
	if b.FiniteML != b.OpeningFiniteML+1000*(l.InputIn+l.SpringOut+l.SeaOut-l.SeaIn+l.FieldIn-l.FieldOut-l.DrawOut) {
		return fmt.Errorf("world: field liquid ledger differs from finite water")
	}
	if b.StoredML > fieldLimit || b.CarriedML != b.OpeningCarriedML+b.DrawnML-b.ConsumedML-b.IrrigatedML {
		return fmt.Errorf("world: invalid stored or carried water")
	}
	if b.ResidualML != 0 || b.ResidualUL != 0 {
		return fmt.Errorf("world: field water residual %d mL, %d µL", b.ResidualML, b.ResidualUL)
	}
	if b.NutrientResidual != 0 {
		return fmt.Errorf("world: field nutrient residual %d", b.NutrientResidual)
	}
	return nil
}

// fieldReservations is temporary scratch for one ordered pass. Replay
// existing requests into it before making new requests. Only those
// requests survive a checkpoint. Never retain slots across topology edits.
type fieldReservations [maxLiquidBodies + 1]int64

func (s *State) reserveLiquidML(held *fieldReservations, b bodySlot, amount int64) int64 {
	x := s.liquids.index
	if b == 0 || amount <= 0 || x.liquidOf(b) != s.bundle.fields.water || fixedLevel(x.kindOf(b)) {
		return 0
	}
	// VolumeLiters is bounded at 2^40 by the block contract.
	granted := min(amount, max(0, x.litersOf(b)*1000-held[b]))
	held[b] += granted
	return granted
}

// A withdrawal stays at its source until the liquid writer accepts it.
// Source is the actual liquid cell, so a merge or split follows the cell's
// new owner without persisting a slot. Absorption credits the bed directly
// below it. Evaporation draws from the surface of a column.
type fieldWithdrawal struct {
	Source      Cell  `json:"source"`
	AbsorbML    int64 `json:"absorbMl"`
	EvaporateML int64 `json:"evaporateMl"`
}

// Replay pending withdrawals once per allocation pass, oldest first.
// The two maps are lookups only. Newly accepted amounts coalesce in
// place, bounding the queue by the number of liquid cells.
type soilPass struct {
	s         *State
	held      fieldReservations
	receiving map[Cell]int64  // reserved capacity by zone key
	requests  map[int32]int32 // index in Withdrawals by volume cell index
}

func (z *fieldZone) spareML() int64 {
	return spareWholeML(z.capacityML, z.WaterML, z.WaterRemainderUL)
}

func (p *fieldPatch) spareGroundML() int64 {
	return spareWholeML(p.groundCapacityML, p.GroundML, p.GroundRemainderUL)
}

func spareWholeML(capacity, stored, remainderUL int64) int64 {
	room := capacity - stored
	if remainderUL != 0 {
		room--
	}
	return room
}

func (s *State) beginSoilPass() *soilPass {
	p := &soilPass{s: s, receiving: make(map[Cell]int64)}
	f := s.fields
	if len(f.Withdrawals) == 0 {
		return p
	}
	f.detach()
	old := f.Withdrawals
	f.Withdrawals = old[:0]
	for _, w := range old {
		if w.AbsorbML > 0 {
			p.requestBedWater(Cell{w.Source.X, w.Source.Y - 1, w.Source.Z}, w.AbsorbML)
		}
		if w.EvaporateML > 0 {
			p.reserve(w.Source, nil, w.EvaporateML)
		}
	}
	return p
}

// requestBedWater handles a single caller outside a soil exchange. The
// scheduled law shares one pass across all beds and open surfaces.
func (s *State) requestBedWater(bed Cell, ml int64) int64 {
	if ml <= 0 {
		return 0
	}
	return s.beginSoilPass().requestBedWater(bed, ml)
}

func (p *soilPass) requestBedWater(bed Cell, ml int64) int64 {
	patch, _ := p.s.fieldColumn(bed.X, bed.Z)
	if patch == nil {
		return 0
	}
	z := patch.zoneAt(bed)
	if z == nil {
		return 0
	}
	return p.reserve(Cell{bed.X, bed.Y + 1, bed.Z}, z, ml)
}

func (p *soilPass) reserve(source Cell, z *fieldZone, ml int64) int64 {
	if z != nil {
		ml = min(ml, z.spareML()-p.receiving[z.Bed])
	}
	s := p.s
	ml = s.reserveLiquidML(&p.held, s.liquids.index.slotAt(source), ml)
	if ml == 0 {
		return 0
	}
	f := s.fields
	f.detach()
	// Only a liquid cell can get a grant. The volume fits signed cell
	// indices and there is at most one entry per cell. Size the lookup
	// on the first grant so an idle pass never allocates it.
	if p.requests == nil {
		p.requests = make(map[int32]int32, cap(f.Withdrawals))
	}
	key := s.liquids.index.index(source)
	i, ok := p.requests[key]
	if !ok {
		i = int32(len(f.Withdrawals))
		p.requests[key] = i
		f.Withdrawals = append(f.Withdrawals, fieldWithdrawal{Source: source})
	}
	if z == nil {
		f.Withdrawals[i].EvaporateML += ml
	} else {
		f.Withdrawals[i].AbsorbML += ml
		p.receiving[z.Bed] += ml
	}
	return ml
}
