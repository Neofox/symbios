package world

import (
	"cmp"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// The liquid system (plan 5, W3, W9, L3). Each liquid steps on the ticks that
// are multiples of its stepTicks, in ascending material ID, and moves that
// many ticks' worth of litres. A step runs, per liquid due:
//
//	0 inputs: each input of the liquid adds its litres to the finite bodies
//	  under its area (R1, liquidinput.go), then fields exchange with
//	  finite bodies and offer new pools to phase 3 (liquidfields.go);
//	1 spill: every body with counted lips, and the spring, upstream first,
//	  pours what lies above its spill level through its falls (the spill law,
//	  liquidspill.go);
//	2 level: each body whose volume changed takes its level from LevelOf; a
//	  layer change schedules scans (I16), a rise re-queues its depth waiters;
//	  a fall whose target is no longer lower closes and sends its lips back
//	  to the dirty set (closeFalls, liquidspill.go);
//	3 dirty cells: the scans and the creature and cap waiters join the dirty
//	  set, which the dirty-cell rule pops under the tick's write and chunk
//	  budgets (liquidpass.go);
//	4 split: the searches of the liquid's bodies with seeds resolve, under
//	  the tick's visit budget (liquidsplit.go);
//
// and then, once for the tick, 5 emit: one blocks_changed, cause flow, when a
// cell or a body changed (liquidcommit.go). When the field water stepped, 6
// ice: a creature whose ice went from under it moves off, the pools' ice
// advances, and one blocks_changed, cause ice, carries the bodies that froze
// or thawed and no cell (ice.go). The body list is written only when a body differs
// from the tick's start, so a steady state writes nothing and keeps the world
// fingerprint. Every depth, head, cap and cadence comes from the liquidSpec;
// the sea and the spring are reached through their kind (waterbounds.go). The
// saved liquid state is in liquidstate.go, the liquid index in liquidindex*.go.

// LiquidSystem steps every liquid of the bundle. Its zero value uses W9's
// budgets; tests lower them (I14).
type LiquidSystem struct {
	limits     liquidLimits
	countReads bool
}

// liquidCost is what one step did: the writes admitted, the chunks its
// changes touch, and the split visits spent (W9). CellReads, set only when
// the step is counted (LiquidSystem.countReads), mixes two units: the
// distinct volume cells its dirty passes read (State.at), plus the liquid
// index slots their scans and merges read (cellsIn, cellsOf). It leaves out
// the traces of phase 1 and the commit (fallsAt), pourShare, dropLip's scan of
// the bodies' lips, and the split search, whose visits count in Visits: those
// are bounded by the falls, the lips or the visit budget (the Task 6 review's
// Minor 11).
type liquidCost struct{ CellReads, Writes, Chunks, Visits int }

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

// Spec declares the liquids after rain and soil in the kernel: they read the blocks, their
// own state and inputs, the creatures' feet and the regions' air, and write fields, cells
// and bodies, and the creatures they move off thawing or sinking ice (law 9).
// Its Phase must stay 0: Step gates each liquid on tick % StepTicks itself,
// so any other phase would leave the kernel stepping it only on ticks where
// no liquid is due, and the water would stop.
func (LiquidSystem) Spec() SystemSpec {
	return SystemSpec{Version: 10, After: []string{"rain", "soil"},
		Reads:  []Facet{FacetBlocks, FacetLiquids, FacetLiquidInputs, FacetEntities, FacetFields, FacetWeather},
		Writes: []Facet{FacetBlocks, FacetLiquids, FacetFields, FacetEntities},
		Emits:  []string{"blocks_changed"}}
}

// Cadence is the gcd of the bundle's liquids' stepTicks (I38): the system
// does nothing on a tick that is not its multiple, and the kernel steps it
// only on those. It is 0 for a bundle with no liquid, which never steps.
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
// (creature and cap), of the body cells its scans add, and of the cell each
// open split group visits next.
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
		for _, sp := range run.splits {
			for _, g := range sp.Groups {
				if len(g.Queue) > 0 {
					chunks = append(chunks, x.chunkOf(x.cellAt(int32(g.Queue[0]))))
				}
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

func (l LiquidSystem) step(s *State, out *StepOutput) liquidCost {
	specs := s.bundle.liquidSpecs
	var due []int
	for k, spec := range specs {
		if int64(s.Tick)%int64(spec.StepTicks) == 0 {
			due = append(due, k)
		}
	}
	if len(due) == 0 {
		return liquidCost{}
	}
	t := s.newLiquidTick(l.limits.orDefaults())
	ice := s.ice
	// The creatures stand still through the step: their feet are read once.
	s.liquids.feet = s.creatureFeet()
	if l.countReads {
		t.reads = &liquidReads{}
	}
	defer func() { s.liquids.feet = nil }()
	for _, k := range due {
		spec, run := specs[k], &s.liquids.runs[k]
		t.levelPhases(spec, run)
		t.dirtyPass(spec, run)
		t.splitPass(spec, run)
	}
	t.changes = t.batch.finish()
	t.rename()
	cost := t.cost()
	w := s.tickFieldWork()
	w.LiquidWrites += cost.Writes
	w.TouchedChunks += len(t.touched)
	w.SplitVisits += cost.Visits
	if t.commit(due) || len(t.changes) > 0 {
		e := s.blocksChanged(contracts.BlockChangeCauseFlow, t.changes, nil)
		e.Water = s.bodyChange(t.before)
		if len(e.Changes) > 0 || len(e.Water.Bodies) > 0 || len(e.Water.Removed) > 0 {
			emitFlow(out, e)
		}
	}
	for _, k := range due {
		if spec := specs[k]; spec.Material == s.bundle.fields.water {
			s.relocateDropped(ice)
			s.emitIce(out, s.stepIce(int64(spec.StepTicks)*s.StepMillis, t.batch.refreshed))
			s.liftEmbedded()
		}
	}
	return cost
}

// emitIce drafts one blocks_changed, cause ice, carrying the full body of
// each of changed, the bodies that froze or thawed or whose holes changed, and no cell.
func (s *State) emitIce(out *StepOutput, changed []contracts.WaterBodyID) {
	if len(changed) == 0 {
		return
	}
	emitFlow(out, s.iceChanged(changed))
}

// iceChanged is that event.
func (s *State) iceChanged(changed []contracts.WaterBodyID) contracts.BlocksChangedEvent {
	e := s.blocksChanged(contracts.BlockChangeCauseIce, nil, nil)
	for _, w := range s.volume.Water() {
		if slices.Contains(changed, w.ID) {
			e.Water.Bodies = append(e.Water.Bodies, w)
		}
	}
	return e
}

// levelPhases runs phases 0–2 of liquid spec: its inputs, its spill, its
// bodies' levels and the falls that closed. Tests stop a step here
// (stepBeforeThePass).
func (t *liquidTick) levelPhases(spec liquidSpec, run *liquidRun) {
	// A published fall always leads to a strictly lower body of this
	// material (I7). Without a change in level or geometry through phase
	// 2 none can close. The dirty and split passes still run, and commit
	// checks any closures caused by those later writes.
	revision := t.s.liquids.index.spillRevision
	t.load()
	t.addInputs(spec, run)
	t.settleFields(spec, run)
	t.spill(spec, run)
	t.relevel(spec, run)
	if t.s.liquids.index.spillRevision != revision {
		t.closeFalls(spec, run)
	}
}

// liquidTick is one tick's work across the liquids due on it.
type liquidTick struct {
	s      *State
	limits liquidLimits
	before []contracts.WaterBody // read-only opening snapshot in ID order
	liters []int64               // by slot − 1: a finite body's litres in phases 0–2 of the liquid stepping
	batch  *cellBatch            // the tick's cell writes, finished once (W11)
	writes int                   // the writes admitted (W9)
	pools  []poolOffer           // offers needing a new cell in this liquid's dirty pass
	visits int                   // the split visits spent (W9)
	// Litres already sent through falls or poured at dry landings this
	// step. Use IDs because a merge may free and reuse a slot.
	released map[contracts.WaterBodyID]spillUse
	// Where each of those releases went, in the order sent. A merge
	// subtracts what one side sent the other: it never left the union.
	transfers []spillTransfer
	touched   []int                                           // ascending: the chunks the admitted writes can touch (W9)
	merged    map[contracts.WaterBodyID]contracts.WaterBodyID // absorbed → survivor, this tick (W5)
	changes   []contracts.BlockCellChange
	// reads, when the step is counted, collects the cells its dirty passes
	// read, and slotReads the liquid index slots their scans and merges read.
	reads     *liquidReads
	slotReads int
}

// liquidReads collects the cells a counted step reads (liquidCost).
type liquidReads struct{ cells []int32 }

func (s *State) newLiquidTick(limits liquidLimits) *liquidTick {
	x := s.liquids.index
	if s.liquids.opening == nil {
		s.liquids.opening = s.volume.Water()
	}
	t := &liquidTick{s: s, limits: limits, before: s.liquids.opening, batch: s.newCellBatch(), merged: map[contracts.WaterBodyID]contracts.WaterBodyID{},
		released: map[contracts.WaterBodyID]spillUse{}}
	for _, w := range t.before {
		b, ok := x.slotOf(w.ID)
		if !ok {
			panic(fmt.Sprintf("world: body %s is not in the liquid index", w.ID))
		}
		// W5's start-of-step volume; a body formed in the step starts at 0.
		x.setStart(b, x.litersOf(b))
	}
	return t
}

// load copies every body's litres for phases 0–2 of the next liquid. A pass
// of an earlier liquid in the tick may have added or freed slots.
func (t *liquidTick) load() {
	x := t.s.liquids.index
	t.liters = make([]int64, len(x.bodies))
	for k, body := range x.bodies {
		if body != nil {
			t.liters[k] = body.liters
		}
	}
}

// prior is body id's entry in the body list as the tick began.
func (t *liquidTick) prior(id contracts.WaterBodyID) (contracts.WaterBody, bool) {
	i, found := slices.BinarySearchFunc(t.before, id, func(w contracts.WaterBody, id contracts.WaterBodyID) int { return cmp.Compare(w.ID, id) })
	if !found {
		return contracts.WaterBody{}, false
	}
	return t.before[i], true
}

// mustPrior is prior for a body that the tick did not form.
func (t *liquidTick) mustPrior(id contracts.WaterBodyID) contracts.WaterBody {
	w, ok := t.prior(id)
	if !ok {
		panic(fmt.Sprintf("world: body %s formed in this tick has no start", id))
	}
	return w
}

// startLevel is body b's level as the tick began (I15); a body formed in the
// tick counts from its level now.
func (t *liquidTick) startLevel(b bodySlot) int64 {
	x := t.s.liquids.index
	if w, ok := t.prior(x.idOf(b)); ok {
		return w.LevelMm
	}
	return x.levelOf(b)
}

// cost is what the tick did: its writes, the chunks its changes touch, and,
// when counted, the distinct cells its dirty passes read plus the index slots
// their scans and merges read.
func (t *liquidTick) cost() liquidCost {
	x := t.s.liquids.index
	chunks := make([]int, 0, len(t.changes))
	for _, ch := range t.changes {
		chunks = append(chunks, x.chunkOf(cellOf(ch.B)))
	}
	slices.Sort(chunks)
	c := liquidCost{Writes: t.writes, Chunks: len(slices.Compact(chunks)), Visits: t.visits}
	if r := t.reads; r != nil {
		slices.Sort(r.cells)
		c.CellReads = len(slices.Compact(r.cells)) + t.slotReads
	}
	return c
}
