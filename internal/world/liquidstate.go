package world

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// The liquid state (W14, W15, I30): the derived index, and per liquid the
// saved fields of checkpoint v7, with the inputs and the next body number.

// liquidState is the State's liquid simulation. Clone copies it, sharing the
// index copy-on-write and copying the rest.
type liquidState struct {
	exportedChunks   int          // derived exported chunk membership
	unstampedExports map[int]bool // chunk membership across batches until the first stamp
	index            *liquidIndex
	runs             []liquidRun   // one per liquid, as the bundle's liquidSpecs
	inputs           []LiquidInput // ascending by ID (R1)
	nextBody         uint64        // the number of the next wb_f body
	// Ice is the pools' ice state (liquids law 9, ice.go), ascending by
	// body. It is replaced whole, never written in place.
	Ice []bodyIce
	// Holes are the open cells in it (ADR 0033, icehole.go), replaced whole too.
	Holes []iceHole

	// Immutable copy of the committed bodies, including their falls.
	// Shared across steps and forks until setWater replaces the list.
	opening []contracts.WaterBody

	// Set only while a liquid step runs, never cloned or saved:
	feet  []Cell       // the creatures' body bases (creatureFeet)
	reads *liquidReads // the cells a counted step reads
	pass  *liquidPass  // the dirty pass running
}

// liquidRun is one liquid's saved work.
type liquidRun struct {
	poolDenied bool                    // a funded pool missed its turn on the last eligible step
	denied     []contracts.WaterBodyID // unserved bodies, oldest denial first
	dirty      []int32                 // volume cell indices, ascending and unique
	waiting    []liquidWait            // ascending by cell
	scans      []liquidScan            // ascending by body, then layer
	splits     []splitState            // the open searches, ascending by body (W6)
	ledger     liquidLedger
}

// liquidLedger is one liquid's cumulative transfers across its boundary
// (W4, R1). Per liquid, after every step, the finite bodies hold their
// litres at tick zero + SpringOut − SeaIn + SeaOut + InputIn
// + FieldIn − FieldOut − DrawOut. Only committed whole litres cross this boundary.
type liquidLedger struct {
	SpringOut int64 `json:"springOut"`
	SeaIn     int64 `json:"seaIn"`
	SeaOut    int64 `json:"seaOut"`
	InputIn   int64 `json:"inputIn"`
	FieldIn   int64 `json:"fieldIn"`
	FieldOut  int64 `json:"fieldOut"`
	DrawOut   int64 `json:"drawOut"`
}

func (l *liquidLedger) UnmarshalJSON(data []byte) error {
	type wire liquidLedger
	return decodeCompleteRecord(data, (*wire)(l), "liquid")
}

// Every material's whole-litre counters must fit the exact mL range.
const maxLedgerLiters = fieldLimit / 1000

func (l liquidLedger) valid() bool {
	if l.SpringOut < -maxLedgerLiters || l.SpringOut > maxLedgerLiters {
		return false
	}
	for _, n := range [...]int64{l.SeaIn, l.SeaOut, l.InputIn, l.FieldIn, l.FieldOut, l.DrawOut} {
		if n < 0 || n > maxLedgerLiters {
			return false
		}
	}
	return true
}

type waitReason string

// The three reasons a frontier cell waits (I11).
const (
	reasonCreature waitReason = "creature" // a creature's body cell; rechecked every step
	reasonDepth    waitReason = "depth"    // below the minimum depth; rechecked on gain or a change of claimant
	reasonCap      waitReason = "cap"      // 256 bodies or 64 seeds; rechecked every step
)

type liquidWait struct {
	Cell   int64      `json:"cell"`
	Reason waitReason `json:"reason"`
}

type liquidScan struct {
	Body  contracts.WaterBodyID `json:"body"`
	Layer int64                 `json:"layer"`
}

func compareScan(a, b liquidScan) int {
	return cmp.Or(cmp.Compare(a.Body, b.Body), cmp.Compare(a.Layer, b.Layer))
}

// newLiquidState starts the bundle's liquids over index: nothing dirty, no
// input, an empty ledger, and the next wb_f number past any the bodies hold.
func newLiquidState(b *Bundle, index *liquidIndex) *liquidState {
	l := &liquidState{index: index, runs: make([]liquidRun, len(b.liquidSpecs)), nextBody: 1}
	l.exportedChunks = countExportedChunks(b.start)
	for _, e := range index.byID {
		if n, ok := formedNumber(e.id); ok {
			l.nextBody = max(l.nextBody, n+1)
		}
	}
	return l
}

func (l *liquidState) clone() *liquidState {
	out := &liquidState{opening: l.opening, exportedChunks: l.exportedChunks, index: l.index.clone(), runs: slices.Clone(l.runs), inputs: slices.Clone(l.inputs), nextBody: l.nextBody,
		Ice: slices.Clone(l.Ice), Holes: slices.Clone(l.Holes)}
	if len(l.unstampedExports) > 0 {
		out.unstampedExports = maps.Clone(l.unstampedExports)
	}
	for i := range out.runs {
		r := &out.runs[i]
		r.denied = slices.Clone(r.denied)
		r.dirty, r.waiting, r.scans = slices.Clone(r.dirty), slices.Clone(r.waiting), slices.Clone(r.scans)
		if r.splits != nil {
			splits := make([]splitState, len(r.splits))
			for j, sp := range r.splits {
				splits[j] = sp.clone()
			}
			r.splits = splits
		}
	}
	return out
}

// markDirty adds cells, volume indices in any order, to every liquid's dirty
// set: liquids step on different ticks, and one's pass must not consume
// another's work (I30).
func (l *liquidState) markDirty(cells []int32) {
	if len(cells) == 0 {
		return
	}
	slices.Sort(cells)
	cells = slices.Compact(cells)
	for i := range l.runs {
		l.runs[i].dirty = mergeSorted(l.runs[i].dirty, cells)
	}
}

// mergeSorted is the ascending union of two ascending, unique lists, in a new
// slice when b adds a cell.
func mergeSorted(a, b []int32) []int32 {
	if len(b) == 0 {
		return a
	}
	out := make([]int32, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case j == len(b) || (i < len(a) && a[i] < b[j]):
			out = append(out, a[i])
			i++
		case i == len(a) || b[j] < a[i]:
			out = append(out, b[j])
			j++
		default:
			out = append(out, a[i])
			i, j = i+1, j+1
		}
	}
	return out
}

// scan schedules the scan of body's layers lo to hi (I16).
func (r *liquidRun) scan(body contracts.WaterBodyID, lo, hi int) {
	for y := lo; y <= hi; y++ {
		sc := liquidScan{Body: body, Layer: int64(y)}
		if i, found := slices.BinarySearchFunc(r.scans, sc, compareScan); !found {
			r.scans = slices.Insert(r.scans, i, sc)
		}
	}
}

// takeDepth returns adjacent depth waiters in order. After a pure loss of head
// only another claimant can now spread into a previously shallow cell.
func (r *liquidRun) takeDepth(s *State, b bodySlot, otherClaimantOnly bool) []int32 {
	x := s.liquids.index
	var back []int32
	r.waiting = slices.DeleteFunc(r.waiting, func(w liquidWait) bool {
		if w.Reason != reasonDepth || !x.beside(x.cellAt(int32(w.Cell)), b) {
			return false
		}
		if otherClaimantOnly {
			claim := s.claimant(x.cellAt(int32(w.Cell)), x.liquidOf(b))
			if claim == 0 || claim == b {
				return false
			}
		}
		back = append(back, int32(w.Cell))
		return true
	})
	return back
}

// LiquidLedger is the ledger of the liquid whose material is slug, or an
// empty one when the bundle has no such liquid.
func (s *State) LiquidLedger(slug contracts.BlockMaterialSlug) liquidLedger {
	for k, spec := range s.bundle.liquidSpecs {
		if spec.Slug == slug {
			return s.liquids.runs[k].ledger
		}
	}
	return liquidLedger{}
}

// FiniteLiquidLiters sums the authoritative volumes of finite bodies of the
// requested material, independently of the boundary-transfer ledger.
func (s *State) FiniteLiquidLiters(slug contracts.BlockMaterialSlug) int64 {
	var liters int64
	for _, b := range s.volume.Water() {
		if b.VolumeLiters != nil && s.material(cellOf(b.Anchor)).Slug == slug {
			liters += *b.VolumeLiters
		}
	}
	return liters
}

// savedLiquid is one liquid's entry in checkpoint v7 and in the hash (W15,
// I30, M8): its saved work, its open split searches and each of its bodies'
// lips. The field water's entry carries the pools' ice, absent without any.
type savedLiquid struct {
	PoolDenied bool                        `json:"poolDenied,omitempty"`
	Denied     []contracts.WaterBodyID     `json:"denied,omitempty"`
	Material   contracts.BlockMaterialSlug `json:"material"`
	Dirty      []int64                     `json:"dirty"`
	Waiting    []liquidWait                `json:"waiting"`
	Scans      []liquidScan                `json:"scans"`
	Lips       []savedLips                 `json:"lips"`
	Splits     []splitState                `json:"splits"`
	Ledger     *liquidLedger               `json:"ledger"`
	Ice        []bodyIce                   `json:"ice,omitempty"`
	Holes      []iceHole                   `json:"holes,omitempty"`
}

// savedLips is one body's lips, ascending volume indices. A body without lips
// has no entry.
type savedLips struct {
	Body  contracts.WaterBodyID `json:"body"`
	Cells []int64               `json:"cells"`
}

// savedLiquids is the liquid state as checkpoint v7 saves it and Hash hashes
// it, one entry per liquid, ascending by material ID.
func (s *State) savedLiquids() []savedLiquid {
	x := s.liquids.index
	out := make([]savedLiquid, len(s.liquids.runs))
	for k, spec := range s.bundle.liquidSpecs {
		run := s.liquids.runs[k]
		saved := savedLiquid{PoolDenied: run.poolDenied, Material: spec.Slug, Denied: slices.Clone(run.denied), Dirty: make([]int64, len(run.dirty)), Waiting: slices.Clone(run.waiting),
			Scans: slices.Clone(run.scans), Lips: []savedLips{}, Splits: []splitState{}, Ledger: &run.ledger}
		if spec.Material == s.bundle.fields.water {
			saved.Ice, saved.Holes = slices.Clone(s.liquids.Ice), slices.Clone(s.liquids.Holes)
		}
		for _, sp := range run.splits {
			saved.Splits = append(saved.Splits, sp.clone())
		}
		for i, c := range run.dirty {
			saved.Dirty[i] = int64(c)
		}
		for _, e := range x.byID {
			lips := x.lips(e.slot)
			if x.liquidOf(e.slot) != spec.Material || len(lips) == 0 {
				continue
			}
			cells := make([]int64, len(lips))
			for i, c := range lips {
				cells[i] = int64(c)
			}
			saved.Lips = append(saved.Lips, savedLips{Body: e.id, Cells: cells})
		}
		out[k] = saved
	}
	return out
}

// restoreLiquids installs a checkpoint's liquid state over the restored
// index: the saved work of each liquid, each body's saved lips (M8), the
// inputs and the next body number. It refuses a state it could not have
// saved.
func (s *State) restoreLiquids(saved []savedLiquid, inputs []LiquidInput, nextBody uint64) error {
	x, specs := s.liquids.index, s.bundle.liquidSpecs
	if len(saved) != len(specs) {
		return fmt.Errorf("world: checkpoint has %d liquids, the bundle %d", len(saved), len(specs))
	}
	cells := int64(x.sx) * int64(x.sy) * int64(x.sz)
	ascending := func(list []int64) bool {
		for i, c := range list {
			if c < 0 || c >= cells || (i > 0 && c <= list[i-1]) {
				return false
			}
		}
		return true
	}
	body := func(id contracts.WaterBodyID, m uint16) (bodySlot, bool) {
		b, ok := x.slotOf(id)
		return b, ok && x.liquidOf(b) == m
	}
	runs := make([]liquidRun, len(specs))
	for k, spec := range specs {
		in, run := saved[k], &runs[k]
		if in.Material != spec.Slug {
			return fmt.Errorf("world: checkpoint liquid %d is %s, the bundle's %s", k, in.Material, spec.Slug)
		}
		// The encoder writes [] even when idle. Missing work can silently
		// change the next flow step without changing the current volume.
		if in.Dirty == nil || in.Waiting == nil || in.Scans == nil || in.Lips == nil || in.Splits == nil {
			return fmt.Errorf("world: checkpoint %s requires dirty, waiting, scans, lips and splits lists", spec.Slug)
		}
		if !ascending(in.Dirty) {
			return fmt.Errorf("world: checkpoint %s dirty cells are not ascending volume indices", spec.Slug)
		}
		if len(in.Denied) > maxLiquidBodies {
			return fmt.Errorf("world: checkpoint %s has too many denied bodies", spec.Slug)
		}
		for j, id := range in.Denied {
			if _, ok := body(id, spec.Material); !ok || slices.Contains(in.Denied[:j], id) {
				return fmt.Errorf("world: checkpoint %s denied body %s is unknown or repeated", spec.Slug, id)
			}
		}
		if in.PoolDenied && (spec.Material != s.bundle.fields.water) {
			return fmt.Errorf("world: invalid pool admission debt for %s", spec.Slug)
		}
		if len(in.Ice)+len(in.Holes) > 0 && spec.Material != s.bundle.fields.water {
			return fmt.Errorf("world: checkpoint %s holds ice, which only the fields' liquid forms", spec.Slug)
		}
		run.poolDenied = in.PoolDenied
		run.denied = slices.Clone(in.Denied)
		for i, w := range in.Waiting {
			if w.Cell < 0 || w.Cell >= cells || (i > 0 && w.Cell <= in.Waiting[i-1].Cell) ||
				(w.Reason != reasonCreature && w.Reason != reasonDepth && w.Reason != reasonCap) {
				return fmt.Errorf("world: checkpoint %s waiting cell %d (%s) is out of order or unknown", spec.Slug, w.Cell, w.Reason)
			}
		}
		for i, sc := range in.Scans {
			if _, ok := body(sc.Body, spec.Material); !ok || sc.Layer < 0 || sc.Layer >= int64(x.sy) || (i > 0 && compareScan(in.Scans[i-1], sc) >= 0) {
				return fmt.Errorf("world: checkpoint %s scan %+v is out of order or names no body of the liquid", spec.Slug, sc)
			}
		}
		for i, lips := range in.Lips {
			if _, ok := body(lips.Body, spec.Material); !ok || len(lips.Cells) == 0 || !ascending(lips.Cells) || (i > 0 && in.Lips[i-1].Body >= lips.Body) {
				return fmt.Errorf("world: checkpoint %s lips of %s are out of order or name no body of the liquid", spec.Slug, lips.Body)
			}
		}
		for _, c := range in.Dirty {
			run.dirty = append(run.dirty, int32(c))
		}
		if len(in.Waiting) > 0 {
			run.waiting = slices.Clone(in.Waiting)
		}
		if len(in.Scans) > 0 {
			run.scans = slices.Clone(in.Scans)
		}
		if in.Ledger == nil || !in.Ledger.valid() ||
			((spec.Material != s.bundle.fields.water) && (in.Ledger.FieldIn != 0 || in.Ledger.FieldOut != 0 || in.Ledger.DrawOut != 0)) {
			return fmt.Errorf("world: invalid checkpoint liquid ledger for %s", spec.Slug)
		}
		run.ledger = *in.Ledger
		if err := s.checkSplits(spec, in.Splits); err != nil {
			return err
		}
		for _, sp := range in.Splits {
			run.splits = append(run.splits, sp.clone())
		}
	}
	if err := s.checkInputValues(inputs); err != nil {
		return fmt.Errorf("world: checkpoint inputs: %w", err)
	}
	for i := 1; i < len(inputs); i++ {
		if inputs[i-1].ID >= inputs[i].ID {
			return fmt.Errorf("world: checkpoint inputs are not ascending by ID")
		}
	}
	// The next wb_f number lies past every wb_f body the checkpoint holds:
	// newLiquidState's floor (the Task 5 review's Minor 4).
	if nextBody < s.liquids.nextBody {
		return fmt.Errorf("world: checkpoint next body number %d is not past its bodies' (%d)", nextBody, s.liquids.nextBody)
	}
	for k := range specs {
		for _, lips := range saved[k].Lips {
			b, _ := x.slotOf(lips.Body)
			cells := make([]int32, len(lips.Cells))
			for i, c := range lips.Cells {
				cells[i] = int32(c)
			}
			x.setLips(b, cells)
		}
	}
	s.liquids.exportedChunks = countExportedChunks(s.volume)
	if s.liquids.exportedChunks > maxExportedChunks {
		return fmt.Errorf("world: checkpoint exceeds the block export limit")
	}
	var ice []bodyIce
	var holes []iceHole
	for k, spec := range specs {
		if spec.Material == s.bundle.fields.water {
			ice, holes = saved[k].Ice, saved[k].Holes
		}
	}
	if err := s.checkIce(ice); err != nil {
		return err
	}
	if len(ice) > 0 {
		s.liquids.Ice = slices.Clone(ice)
	}
	if err := s.checkHoles(holes); err != nil {
		return err
	}
	if len(holes) > 0 {
		s.liquids.Holes = slices.Clone(holes)
	}
	s.liquids.runs, s.liquids.nextBody = runs, nextBody
	if len(inputs) > 0 {
		s.liquids.inputs = slices.Clone(inputs)
	}
	return nil
}

// A sparse world may have more physical chunks than a full download
// can include. Count once at load or restore. Even empty chunks remain
// exported after their first stamped write.
const maxExportedChunks = 5120

func countExportedChunks(v *blocks.Volume) int {
	n := 0
	for i := range v.ChunkCount() {
		if v.ChunkRevision(i) != 0 || v.ChunkFingerprint(i) != blocks.AirFingerprint() {
			n++
		}
	}
	return n
}
