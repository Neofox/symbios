package world

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// The liquid system (plan 5, W3, W9, L3). Each liquid steps on the ticks that
// are multiples of its stepTicks, in ascending material ID, and moves that
// many ticks' worth of litres. A step runs, per liquid due:
//
//	0 inputs: each input of the liquid adds its litres to the finite bodies
//	  under its area (R1, liquidinput.go);
//	1 spill: every body with counted lips, and the spring, upstream first,
//	  pours what lies above its spill level through its falls (the spill law);
//	2 level: each body whose volume changed takes its level from LevelOf; a
//	  layer change schedules scans (I16), a rise re-queues its depth waiters;
//	3 dirty cells and 4 split: Tasks 6 and 7. Until then the dirty set, the
//	  waiters and the scans are only recorded;
//
// and then, once for the tick, 5 emit: one blocks_changed, cause flow, when a
// cell or a body changed. The body list is written only when a body differs
// from the tick's start, so a steady state writes nothing and keeps the world
// fingerprint. Every depth, head, cap and cadence comes from the liquidSpec;
// the sea and the spring are reached through their kind (waterbounds.go).

// LiquidSystem steps every liquid of the bundle. Its zero value uses W9's
// budgets; tests lower them (I14).
type LiquidSystem struct {
	limits liquidLimits
}

// liquidLimits are the per-tick budgets the liquids due on a tick share
// (W9, I31). A zero field takes W9's value.
type liquidLimits struct {
	Writes, Chunks, Visits int
}

// orDefaults is l with each zero field set to W9's budget: 256 cell writes,
// 192 touched chunks and 8,192 split visits per tick.
func (l liquidLimits) orDefaults() liquidLimits {
	if l.Writes == 0 {
		l.Writes = 256
	}
	if l.Chunks == 0 {
		l.Chunks = 192
	}
	if l.Visits == 0 {
		l.Visits = 8192
	}
	return l
}

func (LiquidSystem) Name() string { return "liquids" }

// Cadence is the gcd of the bundle's liquids' stepTicks (I38): the system
// does nothing on a tick that is not its multiple. It is 0 for a bundle with
// no liquid, which never steps.
func (LiquidSystem) Cadence(s *State) int {
	g := 0
	for _, spec := range s.bundle.liquidSpecs {
		a, b := g, spec.StepTicks
		for b != 0 {
			a, b = b, a%b
		}
		g = a
	}
	return g
}

// Dirty lists, ascending, the chunks the next step reads first: those of
// every liquid's dirty cells, of the waiters it rechecks on every step
// (creature and cap), and of the body cells its scans add.
func (LiquidSystem) Dirty(s *State) []int {
	x := s.liquids.index
	var chunks []int
	for _, run := range s.liquids.runs {
		for _, i := range run.dirty {
			chunks = append(chunks, x.chunkOf(x.cellAt(i)))
		}
		for _, w := range run.waiting {
			if w.Reason != reasonDepth {
				chunks = append(chunks, x.chunkOf(x.cellAt(int32(w.Cell))))
			}
		}
		for _, sc := range run.scans {
			b, ok := x.slotOf(sc.Body)
			if !ok {
				continue
			}
			for _, ch := range x.chunksOf(b) {
				if int(ch.Chunk)/(x.nx*x.nz) == int(sc.Layer)/blocks.ChunkSize {
					chunks = append(chunks, int(ch.Chunk))
				}
			}
		}
	}
	slices.Sort(chunks)
	return slices.Compact(chunks)
}

// Step runs one tick of the liquids due on it.
func (l LiquidSystem) Step(s *State, out *StepOutput) { l.step(s, out) }

func (l LiquidSystem) step(s *State, out *StepOutput) {
	specs := s.bundle.liquidSpecs
	var due []int
	for k, spec := range specs {
		if int64(s.Tick)%int64(spec.StepTicks) == 0 {
			due = append(due, k)
		}
	}
	if len(due) == 0 {
		return
	}
	t := s.newLiquidTick()
	for _, k := range due {
		spec, run := specs[k], &s.liquids.runs[k]
		t.addInputs(spec, run)
		t.spill(spec, run)
		t.relevel(spec, run)
		// Phase 3, the dirty-cell rule, and phase 4, the split searches, come
		// with Tasks 6 and 7 under l.limits.
	}
	if !t.commit(due) && len(t.changes) == 0 {
		return
	}
	e := s.blocksChanged(contracts.BlockChangeCauseFlow, t.changes, nil)
	e.Water = s.bodyChange(t.before)
	if len(e.Changes) == 0 && len(e.Water.Bodies) == 0 && len(e.Water.Removed) == 0 {
		return
	}
	emitFlow(out, e)
}

// liquidTick is one tick's work across the liquids due on it.
type liquidTick struct {
	s       *State
	before  []contracts.WaterBody // the body list as the tick began, ascending by ID
	row     []int                 // by slot − 1: the body's index in before, or −1
	liters  []int64               // by slot − 1: a finite body's litres now
	changes []contracts.BlockCellChange
}

func (s *State) newLiquidTick() *liquidTick {
	x := s.liquids.index
	t := &liquidTick{s: s, before: s.volume.Water(), row: make([]int, len(x.bodies)), liters: make([]int64, len(x.bodies))}
	for k, body := range x.bodies {
		t.row[k] = -1
		if body != nil {
			t.liters[k] = body.liters
		}
	}
	for i, w := range t.before {
		b, ok := x.slotOf(w.ID)
		if !ok {
			panic(fmt.Sprintf("world: body %s is not in the liquid index", w.ID))
		}
		t.row[b-1] = i
	}
	return t
}

// spillPlan is a body's counted lips shared across its falls (W3, I6, I15).
type spillPlan struct {
	falls    []contracts.WaterFall // fallsOf, in canonical order
	lips     []int64               // per fall: the counted lips that count toward it
	lipCells int64                 // the counted lips
	spill    int64                 // the spill level, when lipCells > 0
}

// planSpill shares body b's counted lips across its falls: each lip counts
// once, toward the first fall whose at is one of its face-neighbours (I6);
// a lip beside no fall's at counts toward the first fall.
func (s *State) planSpill(b bodySlot) spillPlan {
	x := s.liquids.index
	p := spillPlan{falls: s.fallsOf(b)}
	p.lips = make([]int64, len(p.falls))
	for _, i := range x.lips(b) {
		c := x.cellAt(i)
		if !x.counted(b, c) {
			continue
		}
		p.lipCells++
		if len(p.falls) > 0 {
			j := slices.IndexFunc(p.falls, func(f contracts.WaterFall) bool { return touches(cellOf(f.At), c) })
			p.lips[max(j, 0)]++
		}
	}
	p.spill, _ = s.spillLevel(b)
	return p
}

// shares splits m litres across the plan's falls: ⌊m · lips / lipCells⌋ to
// each fall after the first, and the rest to the first.
func (p spillPlan) shares(m int64) []int64 {
	out := make([]int64, len(p.falls))
	if len(out) == 0 || p.lipCells == 0 {
		return out
	}
	out[0] = m
	for j := 1; j < len(out); j++ {
		out[j] = m * p.lips[j] / p.lipCells
		out[0] -= out[j]
	}
	return out
}

func touches(a, b Cell) bool {
	d := abs(a.X-b.X) + abs(a.Y-b.Y) + abs(a.Z-b.Z)
	return d == 1
}

func abs(n int) int { return max(n, -n) }

// spill is phase 1: every body of the liquid with counted lips, and every
// spring, in descending start-of-step level, then ascending ID, so the
// spring's water crosses the whole chain in one step. A finite body pours
// what lies above its spill level, at most cap per counted lip; a
// fixed-level body releases what waterbounds gives. Each fall takes its share
// (I6). A body with counted lips and no fall pours at its landing in the
// dirty-cell pass (I8, Task 6), not here.
func (t *liquidTick) spill(spec liquidSpec, run *liquidRun) {
	s, x := t.s, t.s.liquids.index
	var order []bodySlot
	for _, e := range x.byID {
		if b := e.slot; x.liquidOf(b) == spec.Material && (len(x.lips(b)) > 0 || x.kindOf(b) == contracts.WaterBodyKindSpring) {
			order = append(order, b)
		}
	}
	// byID is ascending, so the stable sort keeps equal levels by ID.
	slices.SortStableFunc(order, func(a, b bodySlot) int { return cmp.Compare(x.levelOf(b), x.levelOf(a)) })
	for _, b := range order {
		p := s.planSpill(b)
		if p.lipCells == 0 || len(p.falls) == 0 {
			continue
		}
		var m int64
		if fixedLevel(x.kindOf(b)) {
			m = run.ledger.release(t.before[t.row[b-1]], spec, p.lipCells)
		} else {
			m = min(t.liters[b-1]-blocks.LitersAt(x.baseMm, x.layers(b), p.spill), spec.Cap*p.lipCells)
			if m <= 0 {
				continue
			}
			t.liters[b-1] -= m
		}
		for j, share := range p.shares(m) {
			if share == 0 {
				continue
			}
			d, ok := x.slotOf(p.falls[j].To)
			if !ok {
				panic(fmt.Sprintf("world: %s falls into %s, which the liquid index does not hold", x.idOf(b), p.falls[j].To))
			}
			if fixedLevel(x.kindOf(d)) {
				run.ledger.absorb(x.kindOf(d), share)
			} else {
				t.liters[d-1] += share
			}
		}
	}
}

// relevel is phase 2: each finite body of the liquid whose volume changed in
// the step takes the level LevelOf gives over its layers, in the liquid
// index at once, so the dirty pass classifies against it. A move to another
// layer schedules a scan of every layer from the old to the new (I16), and a
// rise sends the body's depth waiters back to the dirty set (I11).
func (t *liquidTick) relevel(spec liquidSpec, run *liquidRun) {
	x := t.s.liquids.index
	for _, e := range x.byID {
		b := e.slot
		if x.liquidOf(b) != spec.Material || fixedLevel(x.kindOf(b)) || t.liters[b-1] == x.litersOf(b) {
			continue
		}
		old, level := x.levelOf(b), blocks.LevelOf(x.baseMm, x.layers(b), t.liters[b-1])
		x.setBody(b, x.kindOf(b), level, t.liters[b-1])
		if lo, hi := x.layerOf(old), x.layerOf(level); lo != hi {
			run.scan(x.idOf(b), min(lo, hi), max(lo, hi))
		}
		if level > old {
			run.requeueDepth(x, b)
		}
	}
}

// commit writes the body list once for the tick, and only when a body of a
// liquid that stepped differs from the tick's start: its level and litres
// from the liquid index, and its falls from the lips counted at its level as
// the step began, as the spill counted them (I15), into bodies strictly lower
// than it now (I7). A fall that carried water this step is published with
// it, and closes on the next step. It reports whether it wrote.
func (t *liquidTick) commit(due []int) bool {
	s, x := t.s, t.s.liquids.index
	stepped := func(m uint16) bool {
		return slices.ContainsFunc(due, func(k int) bool { return s.bundle.liquidSpecs[k].Material == m })
	}
	after := slices.Clone(t.before)
	changed := false
	for i := range after {
		w := &after[i]
		b, _ := x.slotOf(w.ID)
		if !stepped(x.liquidOf(b)) {
			continue
		}
		if !fixedLevel(w.Kind) {
			liters := x.litersOf(b)
			w.LevelMm, w.VolumeLiters = x.levelOf(b), &liters
		}
		w.Falls = s.fallsAt(b, t.before[i].LevelMm)
		changed = changed || !sameBody(*w, t.before[i])
	}
	if changed {
		s.setWater(after)
	}
	return changed
}

// sameBody reports whether a and b agree on every field the world
// fingerprint covers.
func sameBody(a, b contracts.WaterBody) bool {
	value := func(p *int64) int64 {
		if p == nil {
			return -1
		}
		return *p
	}
	return a.ID == b.ID && a.Kind == b.Kind && a.Anchor == b.Anchor && a.LevelMm == b.LevelMm &&
		value(a.VolumeLiters) == value(b.VolumeLiters) && value(a.InflowLitersPerTick) == value(b.InflowLitersPerTick) &&
		slices.Equal(a.Falls, b.Falls) && slices.Equal(a.Pending, b.Pending)
}

// bodyChange is a flow event's water: the full body of each body whose
// fingerprinted fields differ from before, or which before lacks, ascending
// by ID, and the IDs before lists that are gone. Both lists are ascending by
// ID, as the body list always is.
func (s *State) bodyChange(before []contracts.WaterBody) contracts.WaterChange {
	ch := contracts.WaterChange{Bodies: []contracts.WaterBody{}, Removed: []contracts.WaterBodyID{}}
	i := 0
	for _, b := range s.volume.Water() {
		for i < len(before) && before[i].ID < b.ID {
			ch.Removed = append(ch.Removed, before[i].ID)
			i++
		}
		if i < len(before) && before[i].ID == b.ID {
			if !sameBody(before[i], b) {
				ch.Bodies = append(ch.Bodies, b)
			}
			i++
			continue
		}
		ch.Bodies = append(ch.Bodies, b)
	}
	for ; i < len(before); i++ {
		ch.Removed = append(ch.Removed, before[i].ID)
	}
	return ch
}

// emitFlow drafts a flow event (W11): no actor, no correlation, no subject.
// The runtime stamps it as it stamps an edit.
func emitFlow(out *StepOutput, e contracts.BlocksChangedEvent) {
	out.Emit(EventDraft{SubjectIDs: []contracts.EntityID{}, Payload: contracts.WorldEventPayload{BlocksChangedEvent: &e}})
}

// layerOf is the layer holding a level's surface: the highest whose bottom
// lies below it, within the volume.
func (x *liquidIndex) layerOf(level int64) int {
	d := level - x.baseMm - 1
	y := d / blocks.LayerMm
	if d < 0 && d%blocks.LayerMm != 0 {
		y--
	}
	return int(min(max(y, 0), int64(x.sy-1)))
}

// beside reports whether a face-neighbour of c is a cell of body b.
func (x *liquidIndex) beside(c Cell, b bodySlot) bool {
	for _, f := range faces {
		if x.slotAt(Cell{c.X + f.X, c.Y + f.Y, c.Z + f.Z}) == b {
			return true
		}
	}
	return false
}

// The liquid state (W14, W15, I30): the derived index, and per liquid the
// saved fields of checkpoint v7, with the inputs and the next body number.

// liquidState is the State's liquid simulation. Clone copies it, sharing the
// index copy-on-write and copying the rest.
type liquidState struct {
	index    *liquidIndex
	runs     []liquidRun   // one per liquid, as the bundle's liquidSpecs
	inputs   []LiquidInput // ascending by ID (R1)
	nextBody uint64        // the number of the next wb_f body
}

// liquidRun is one liquid's saved work.
type liquidRun struct {
	dirty   []int32      // volume cell indices, ascending and unique
	waiting []liquidWait // ascending by cell
	scans   []liquidScan // ascending by body, then layer
	ledger  liquidLedger
}

// liquidLedger is one liquid's cumulative transfers across its boundary
// (W4, R1). Per liquid, after every step, the finite bodies hold their
// litres at tick zero + SpringOut − SeaIn + SeaOut + InputIn.
type liquidLedger struct {
	SpringOut int64 `json:"springOut"`
	SeaIn     int64 `json:"seaIn"`
	SeaOut    int64 `json:"seaOut"`
	InputIn   int64 `json:"inputIn"`
}

type waitReason string

// The three reasons a frontier cell waits (I11).
const (
	reasonCreature waitReason = "creature" // a creature's body cell; rechecked every step
	reasonDepth    waitReason = "depth"    // below the minimum depth; rechecked when the body rises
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
	for _, e := range index.byID {
		if n, err := strconv.ParseUint(strings.TrimPrefix(string(e.id), "wb_f"), 10, 64); err == nil && strings.HasPrefix(string(e.id), "wb_f") {
			l.nextBody = max(l.nextBody, n+1)
		}
	}
	return l
}

func (l *liquidState) clone() *liquidState {
	out := &liquidState{index: l.index.clone(), runs: slices.Clone(l.runs), inputs: slices.Clone(l.inputs), nextBody: l.nextBody}
	for i := range out.runs {
		r := &out.runs[i]
		r.dirty, r.waiting, r.scans = slices.Clone(r.dirty), slices.Clone(r.waiting), slices.Clone(r.scans)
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

// requeueDepth sends every depth waiter beside body b back to the dirty set.
func (r *liquidRun) requeueDepth(x *liquidIndex, b bodySlot) {
	var back []int32
	r.waiting = slices.DeleteFunc(r.waiting, func(w liquidWait) bool {
		if w.Reason != reasonDepth || !x.beside(x.cellAt(int32(w.Cell)), b) {
			return false
		}
		back = append(back, int32(w.Cell))
		return true
	})
	r.dirty = mergeSorted(r.dirty, back)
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

// savedLiquid is one liquid's entry in checkpoint v7 and in the hash (W15,
// I30, M8): its saved work and each of its bodies' lips.
type savedLiquid struct {
	Material contracts.BlockMaterialSlug `json:"material"`
	Dirty    []int64                     `json:"dirty"`
	Waiting  []liquidWait                `json:"waiting"`
	Scans    []liquidScan                `json:"scans"`
	Lips     []savedLips                 `json:"lips"`
	Ledger   liquidLedger                `json:"ledger"`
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
		saved := savedLiquid{Material: spec.Slug, Dirty: make([]int64, len(run.dirty)), Waiting: slices.Clone(run.waiting),
			Scans: slices.Clone(run.scans), Lips: []savedLips{}, Ledger: run.ledger}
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
		if !ascending(in.Dirty) {
			return fmt.Errorf("world: checkpoint %s dirty cells are not ascending volume indices", spec.Slug)
		}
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
		run.ledger = in.Ledger
	}
	if err := s.checkInputs(inputs); err != nil {
		return fmt.Errorf("world: checkpoint inputs: %w", err)
	}
	for i := 1; i < len(inputs); i++ {
		if inputs[i-1].ID >= inputs[i].ID {
			return fmt.Errorf("world: checkpoint inputs are not ascending by ID")
		}
	}
	if nextBody < 1 {
		return fmt.Errorf("world: checkpoint next body number %d is not positive", nextBody)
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
	s.liquids.runs, s.liquids.nextBody = runs, nextBody
	if len(inputs) > 0 {
		s.liquids.inputs = slices.Clone(inputs)
	}
	return nil
}
