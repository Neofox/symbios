package world

import "symbios/generated/go/contracts"

// The water bodies whose level is fixed: the sea and the spring (plan 5, W4,
// I12, I32). They are the liquid system's boundary conditions, reached
// through a body's kind: the liquid core holds no water value and treats a
// body as finite unless these functions say otherwise. Their transfers are
// the ledger's springOut, seaIn and seaOut.

// fixedLevel reports whether a body of kind keeps its level whatever it
// gains or loses: the sea is infinite, and the spring creates its inflow.
// Every other body is finite and holds its volumeLiters.
func fixedLevel(kind contracts.WaterBodyKind) bool {
	return kind == contracts.WaterBodyKindSea || kind == contracts.WaterBodyKindSpring
}

// release is the litres a fixed-level body sends through its falls in one
// step, cap·lipCells at most, and enters them in the ledger (W4):
//   - the spring emits its inflow for the step's ticks, so inflow that cannot
//     leave is never created, and counts it in springOut;
//   - the sea releases a full lip cap per lip, counted in seaOut.
//
// Only a body with a fall releases; the caller checks.
func (l *liquidLedger) release(body contracts.WaterBody, spec liquidSpec, lipCells int64) int64 {
	switch body.Kind {
	case contracts.WaterBodyKindSpring:
		inflow := int64(0)
		if body.InflowLitersPerTick != nil {
			inflow = *body.InflowLitersPerTick
		}
		m := min(int64(spec.StepTicks)*inflow, spec.Cap*lipCells)
		l.SpringOut += m
		return m
	case contracts.WaterBodyKindSea:
		m := spec.Cap * lipCells
		l.SeaOut += m
		return m
	}
	return 0
}

// absorb takes liters falling into a fixed-level body of kind: the sea
// counts them in seaIn, and the spring takes them back from springOut (I12).
func (l *liquidLedger) absorb(kind contracts.WaterBodyKind, liters int64) {
	switch kind {
	case contracts.WaterBodyKindSea:
		l.SeaIn += liters
	case contracts.WaterBodyKindSpring:
		l.SpringOut -= liters
	}
}
