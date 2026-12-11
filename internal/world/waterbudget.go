package world

import "fmt"

// Every counter must fit the exact integer range in an experimental
// report. This leaves room for converting the entire field stock to µL,
// or adding all the (much smaller) ledger terms in mL.
const fieldLimit int64 = 1<<53 - 1

// fieldLedger holds cumulative field transfers. Only external sources and
// sinks enter the combined water identity. Internal transfers are diagnostics.
type fieldLedger struct {
	OpeningML             int64 `json:"openingMl"`
	OpeningRemainderUL    int64 `json:"openingRemainderUl"`
	OpeningNutrients      int64 `json:"openingNutrients"`
	AdmittedRainML        int64 `json:"admittedRainMl"`
	ExcludedRainML        int64 `json:"excludedRainMl"`
	GroundwaterToSeaML    int64 `json:"groundwaterToSeaMl"`
	OpenEvaporationML     int64 `json:"openEvaporationMl"`
	FilmEvaporationML     int64 `json:"filmEvaporationMl"`
	SoilEvaporationML     int64 `json:"soilEvaporationMl"`
	UptakeML              int64 `json:"uptakeMl"`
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
// of FilmML, which also includes unflushed land rain. TransitML counts
// atmospheric credits awaiting the liquid writer. Never include a pending
// withdrawal while the source still owns the water.
type WaterBudget struct {
	fieldLedger
	OpeningFiniteML, FiniteML, FilmML, SoilML, GroundwaterML, TransitML, CreditedFractionsML int64
	StoredML, StoredRemainderUL, PendingML, ResidualML, ResidualUL                           int64
	OtherInputsML, SpringOutML, SeaOutML, LiquidToSeaML, FieldInML, FieldOutML               int64
	AvailableNutrients, NutrientResidual                                                     int64
}

// WaterBudget sums the current stores independently of the ledger. Whole
// owner mL stay in their own store. Sum all credited µL before dividing
// once, retaining a possible final sub-mL residue even in the opening.
func (s *State) WaterBudget() WaterBudget {
	var b WaterBudget
	for _, w := range s.bundle.start.Water() {
		c := cellOf(w.Anchor)
		if w.VolumeLiters != nil && s.bundle.manifest.Blocks.Materials[s.bundle.start.At(c.X, c.Y, c.Z)].Slug == "water" {
			b.OpeningFiniteML += *w.VolumeLiters * 1000
		}
	}
	b.OpeningML = b.OpeningFiniteML
	b.FiniteML = s.FiniteLiquidLiters("water") * 1000
	l := s.LiquidLedger("water")
	b.OtherInputsML, b.SpringOutML = l.InputIn*1000, l.SpringOut*1000
	b.SeaOutML, b.LiquidToSeaML = l.SeaOut*1000, l.SeaIn*1000
	b.FieldInML, b.FieldOutML = l.FieldIn*1000, l.FieldOut*1000
	if f := s.fields; f != nil {
		b.fieldLedger = f.fieldLedger
		var ul int64
		for _, credit := range f.PoolRain {
			b.TransitML += credit.ML
		}
		for _, site := range f.Pending {
			b.PendingML += site.FilmML
			ul += site.FilmRemainderUL
		}
		b.FilmML = b.PendingML
		for _, p := range f.Patches {
			b.FilmML += s.patchRain(p, false)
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
	}
	b.StoredML = b.FiniteML + b.FilmML + b.SoilML + b.GroundwaterML + b.TransitML + b.CreditedFractionsML
	b.ResidualML = b.StoredML - b.OpeningML - b.AdmittedRainML - b.OtherInputsML - b.SpringOutML - b.SeaOutML +
		b.LiquidToSeaML + b.GroundwaterToSeaML + b.OpenEvaporationML + b.FilmEvaporationML + b.SoilEvaporationML + b.UptakeML
	b.ResidualUL = b.StoredRemainderUL - b.OpeningRemainderUL
	b.NutrientResidual = b.AvailableNutrients - b.OpeningNutrients - b.CompostNutrients + b.UptakeNutrients + b.ExcavatedNutrients
	return b
}

func (l fieldLedger) valid() bool {
	for _, n := range [...]int64{l.OpeningML, l.OpeningNutrients, l.AdmittedRainML, l.ExcludedRainML,
		l.GroundwaterToSeaML, l.OpenEvaporationML, l.FilmEvaporationML, l.SoilEvaporationML, l.UptakeML,
		l.InfiltrationML, l.DrainageML, l.GroundwaterExchangeML, l.CapillaryRiseML, l.SeepageML, l.RunoffML,
		l.CompostNutrients, l.UptakeNutrients, l.ExcavatedNutrients} {
		if n < 0 || n > fieldLimit {
			return false
		}
	}
	return l.OpeningRemainderUL >= 0 && l.OpeningRemainderUL < 1000
}

// CheckFieldBalances checks both identities. Moving water into a field
// can balance the combined budget even when a liquid entry is missing.
func (s *State) CheckFieldBalances() error {
	if s.fields != nil && !s.fields.fieldLedger.valid() {
		return fmt.Errorf("world: invalid field ledger")
	}
	l := s.LiquidLedger("water")
	const maxL = fieldLimit / 1000
	if l.SpringOut < -maxL || l.SpringOut > maxL {
		return fmt.Errorf("world: invalid field spring balance")
	}
	for _, n := range [...]int64{l.SeaIn, l.SeaOut, l.InputIn, l.FieldIn, l.FieldOut} {
		if n < 0 || n > maxL {
			return fmt.Errorf("world: invalid field liquid ledger")
		}
	}
	b := s.WaterBudget()
	if b.FiniteML != b.OpeningFiniteML+b.OtherInputsML+b.SpringOutML+b.SeaOutML-b.LiquidToSeaML+b.FieldInML-b.FieldOutML {
		return fmt.Errorf("world: field liquid ledger differs from finite water")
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
	if s.fields == nil || b == 0 || amount <= 0 || x.liquidOf(b) != s.bundle.fields.water || fixedLevel(x.kindOf(b)) {
		return 0
	}
	// VolumeLiters is bounded at 2^40 by the block contract.
	granted := min(amount, max(0, x.litersOf(b)*1000-held[b]))
	held[b] += granted
	return granted
}
