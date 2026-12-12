package main

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

type populationKey struct {
	region, species c.Slug
}
type history struct {
	pos        c.BlockPos
	species    c.Slug
	parent     c.PlantKey
	born, dead c.Tick
	stage      c.GrowthStage
	death      c.Slug
}
type receiptBook struct {
	nextOrdinal                             int64
	immigrants, extinctions, previousLiving map[populationKey]int64
	gross                                   map[string]amount
	members                                 map[c.BlockPos][]c.Slug
	seeds                                   map[c.LabTraceSelection]c.PlantKey
	seedlings                               map[c.BlockPos]int64
	owners                                  map[c.PlantKey]*history
	counts                                  map[populationKey]*c.LabSpeciesPopulation
	living                                  map[populationKey]int64
	blocked                                 map[c.PlantKey]bool
	trace                                   *evidenceTrace
}

func (b *receiptBook) init(r *vegetationRun) {
	b.nextOrdinal = 1
	b.immigrants = map[populationKey]int64{}
	b.extinctions = map[populationKey]int64{}
	b.previousLiving = map[populationKey]int64{}
	b.members = map[c.BlockPos][]c.Slug{}
	b.seeds = map[c.LabTraceSelection]c.PlantKey{}
	b.seedlings = map[c.BlockPos]int64{}
	b.owners = map[c.PlantKey]*history{}
	b.counts = map[populationKey]*c.LabSpeciesPopulation{}
	b.living = map[populationKey]int64{}
	b.blocked = map[c.PlantKey]bool{}
	if r.in.Trace != nil {
		b.trace = &evidenceTrace{lot: *r.in.Trace}
		b.trace.record(0, "seed", nil)
	}
	for _, region := range r.report.Vegetation.Inputs.Regions {
		for _, p := range region.Supports {
			b.members[p] = append(b.members[p], region.Region)
		}
	}
	for _, lot := range r.data.Manifest.Vegetation.SeedLots {
		for i := range lot.Count {
			b.seed(c.LabTraceSelection{Species: lot.Species, Support: lot.Support, Ordinal: i}, "", 1)
		}
	}
}

func (b *receiptBook) regions(pos c.BlockPos, species c.Slug, fn func(populationKey)) {
	fn(populationKey{"global", species})
	for _, region := range b.members[pos] {
		fn(populationKey{region, species})
	}
}

func (b *receiptBook) population(k populationKey) *c.LabSpeciesPopulation {
	if b.counts[k] == nil {
		b.counts[k] = &c.LabSpeciesPopulation{}
	}
	return b.counts[k]
}
func (b *receiptBook) seed(k c.LabTraceSelection, parent c.PlantKey, delta int64) {
	if delta > 0 {
		b.seeds[k] = parent
	} else {
		delete(b.seeds, k)
	}
	b.seedlings[k.Support] += delta
	b.regions(k.Support, k.Species, func(key populationKey) { b.population(key).Seeds += delta })
}

// Recover one designated chain from stock receipts and observed stages.
// Follow the selected ordinal even when its sibling germinates first.
type evidenceTrace struct {
	lot           c.LabTraceSelection
	parent, owner c.PlantKey
	lines         []c.LabLineageEntry
}

func (t *evidenceTrace) record(tick c.Tick, kind c.Slug, next *c.LabTraceSelection) {
	e := c.LabLineageEntry{Tick: tick, Transition: kind, Source: t.lot, Support: new(t.lot.Support), Offspring: next}
	if t.owner != "" {
		e.OwnerID = new(t.owner)
	}
	if t.parent != "" {
		e.ParentID = new(t.parent)
		if kind == "germination" {
			e.OffspringID = new(t.owner)
		}
	}
	t.lines = append(t.lines, e)
}

func (t *evidenceTrace) transfer(tick c.Tick, kind c.Slug, x passage) {
	if t.owner != "" {
		if x.owner != t.owner {
			return
		}
		switch kind {
		case "release":
			t.record(tick, kind, &x.to)
			t.lot, t.parent, t.owner = x.to, t.owner, ""
		case "placement", "off_map":
			t.record(tick, kind, nil)
		}
		return
	}
	if kind == "merge" && x.owner == t.parent {
		x.from = x.to
	}
	offset := t.lot.Ordinal - x.from.Ordinal
	x.from.Ordinal = t.lot.Ordinal
	if offset < 0 || offset >= x.n || t.lot != x.from {
		return
	}
	switch kind {
	case "merge", "expiry", "excavation":
		t.record(tick, kind, nil)
	case "germination":
		t.owner = x.owner
		t.record(tick, kind, nil)
	case "remap":
		x.to.Ordinal += offset
		t.record(tick, kind, &x.to)
		t.lot = x.to
	}
}

func (a *inspection) checkTrace(lines []c.LabLineageEntry) error {
	trace := a.receipts.trace
	if trace == nil {
		if len(lines) > 0 {
			return fmt.Errorf("unexpected trace")
		}
		return nil
	}
	if !reflect.DeepEqual(trace.lines, lines) {
		return fmt.Errorf("incomplete or incorrect lineage")
	}
	if a.report.Experiment.Arm != "seeded" {
		return nil
	}
	var stages []string
	var origin c.BlockPos
	for _, e := range lines {
		switch e.Transition {
		case "seed", "merge", "remap", "placement", "off_map":
			continue
		case "release":
			if strings.Join(stages, " ") != "germination sprout young mature fruiting withered annual" {
				return fmt.Errorf("missing lifecycle")
			}
			if e.ParentID == nil {
				origin = *e.Support
			} else if *e.Support != origin {
				return nil
			}
			stages = nil
		default:
			stages = append(stages, string(e.Transition))
		}
	}
	return fmt.Errorf("no traced fertile descendant on another support")
}

type passage struct {
	from, to c.LabTraceSelection
	owner    c.PlantKey
	n        int64
}

// Seed counts alone cannot distinguish a second debit of the same child
// from the legitimate germination of a sibling. Follow individual ordinals
// through both merging on arrival and compaction after a birth.
func (a *inspection) attribute(s c.LabVegetationSample) error {
	b := &a.receipts
	clear(b.blocked)
	counter := a.previous.Budget
	byAccount := map[string]amount{}
	emitted := map[c.PlantKey]int64{}
	var merge, remap passage
	for q := a.causes; q.at(s.Tick); q.advance() {
		kind, id, sp := c.Slug(q.fields[1]), c.PlantKey(q.fields[2]), c.Slug(q.fields[3])
		pos, n := q.pos(4), q.number(7)
		x := amount{q.number(8), q.number(9)}
		item := c.Slug(q.fields[10])
		p, ok := a.run.species[sp]
		if !ok || n == 0 || n > 64 {
			return fmt.Errorf("invalid receipt for %s", sp)
		}
		h := b.owners[id]
		if id != "" && kind != "germination" && (h == nil || h.pos != pos || h.species != sp || h.dead > 0 && h.dead < s.Tick) {
			return fmt.Errorf("invalid %s owner %s", kind, id)
		}
		var from, to c.LabTraceSelection
		seed := q.fields[11] != ""
		if seed {
			from = c.LabTraceSelection{Species: sp, Support: pos, CohortTick: c.Tick(q.number(11)), Ordinal: q.number(12)}
			if x != (amount{p.SeedMass * n, p.SeedNutrients * n}) || from.Ordinal+n > 64 {
				return fmt.Errorf("incorrect seed cost or range")
			}
		} else if q.fields[12] != "" {
			return fmt.Errorf("spurious ordinal")
		}
		if q.fields[13] != "" {
			to = c.LabTraceSelection{Species: sp, Support: q.pos(13), CohortTick: c.Tick(q.number(16)), Ordinal: q.number(17)}
		} else if strings.Join(q.fields[14:], "") != "" {
			return fmt.Errorf("invalid target")
		}
		if (kind == "harvest") != (item != "") || seed != slices.Contains([]c.Slug{"germination", "expiry", "release", "merge", "remap", "off_map", "placement", "excavation"}, kind) || (to.Species != "") != (kind == "release" || kind == "merge" || kind == "remap") {
			return fmt.Errorf("wrong fields for %s", kind)
		}
		if (merge.n > 0) != (kind == "merge") || (remap.n > 0) != (kind == "remap") {
			return fmt.Errorf("missing seed transition")
		}
		if seed && b.trace != nil {
			b.trace.transfer(s.Tick, kind, passage{from, to, id, n})
		}
		a.proof.causes[kind] += n
		bill := func(key string) { byAccount[key] = byAccount[key].add(x) }
		loss := false
		switch kind {
		case "release", "off_map", "placement":
			if h == nil || from.CohortTick != s.Tick || emitted[id] != from.Ordinal || from.Ordinal+n > p.SeedsPerRelease {
				return fmt.Errorf("invalid release from %s", id)
			}
			emitted[id] += n
			bill("crop/seed")
			if kind == "off_map" {
				bill("seed/off_map")
				counter.OffMapSeeds += n
				loss = true
				break
			}
			if kind == "placement" {
				bill("seed/litter")
				counter.SurplusSeeds += n
				loss = true
				break
			}
			if !validLanding(p, pos, to.Support, a.terrain) || to.CohortTick != s.Tick || to.Ordinal+n > 64 {
				return fmt.Errorf("invalid landing")
			}
			merge = passage{from, to, id, n}
			if to.Ordinal == 0 {
				merge.from.Ordinal++
				merge.to.Ordinal++
				merge.n--
			}
			for range n {
				if _, exists := b.seeds[to]; exists {
					return fmt.Errorf("duplicate seed")
				}
				b.seed(to, id, 1)
				to.Ordinal++
			}
		case "merge":
			if merge != (passage{from, to, id, n}) {
				return fmt.Errorf("incorrect merge")
			}
			merge = passage{}
		case "remap":
			if remap != (passage{from, to, id, n}) {
				return fmt.Errorf("incorrect remap")
			}
			remap = passage{}
			from.Ordinal += n
			for range n {
				to := from
				from.Ordinal--
				parent, ok := b.seeds[from]
				if !ok {
					return fmt.Errorf("remap of missing sibling")
				}
				delete(b.seeds, from)
				b.seeds[to] = parent
			}
		case "germination", "expiry", "excavation":
			for range n {
				parent, ok := b.seeds[from]
				if !ok {
					return fmt.Errorf("no source for %s", kind)
				}
				if kind == "germination" {
					if n != 1 || h != nil || string(id) != fmt.Sprintf("scn_%06d", b.nextOrdinal) {
						return fmt.Errorf("reused or missing offspring")
					}
					b.nextOrdinal++
					h = &history{pos: pos, species: sp, parent: parent, born: s.Tick}
					b.owners[id] = h
					first := from
					for first.Ordinal > 0 {
						prior := first
						prior.Ordinal--
						if _, ok := b.seeds[prior]; !ok {
							break
						}
						first = prior
					}
					next := first
					next.Ordinal++
					remap = passage{first, next, "", from.Ordinal - first.Ordinal}
					a.proof.recruit(h, b.members[pos], a.run.offset)
				} else if id != "" {
					return fmt.Errorf("unexpected seed owner")
				}
				b.seed(from, "", -1)
				from.Ordinal++
			}
			switch kind {
			case "germination":
				bill("seed/stem")
			case "expiry":
				bill("seed/litter")
				counter.LostViability += n
				loss = true
			case "excavation":
				bill("seed/excavation")
				loss = true
			}
		case "harvest":
			y := slices.IndexFunc(p.Yields, func(y c.PlantYield) bool { return y.ItemType == item })
			inv := a.inventory[s.Tick]
			if h == nil || y < 0 || inv[item] != n || x != (amount{p.Yields[y].MassCost * n, p.Yields[y].NutrientCost * n}) {
				return fmt.Errorf("invalid inventory debit")
			}
			delete(inv, item)
			if len(inv) == 0 {
				delete(a.inventory, s.Tick)
			}
			a.proof.harvest[item] += n
			bill("crop/harvest")
		case "blocked":
			if h == nil || n != 1 || x != (amount{}) || b.blocked[id] {
				return fmt.Errorf("invalid denial")
			}
			b.blocked[id] = true
			counter.DeniedExpansions++
		case "annual", "clear", "age", "starvation", "flood", "drought", "waterlogged", "cold", "heat", "shade", "nutrients":
			if h == nil || h.dead != 0 || n != 1 {
				return fmt.Errorf("invalid loss")
			}
			h.dead, h.death = s.Tick, kind
			if b.trace != nil && b.trace.owner == id {
				b.trace.record(s.Tick, "withered", nil)
				b.trace.record(s.Tick, kind, nil)
			}
			loss = true
		default:
			return fmt.Errorf("saturation or unknown cause %s", kind)
		}
		b.regions(pos, sp, func(key populationKey) {
			pop := b.population(key)
			switch {
			case kind == "germination":
				pop.Births++
				if key.region != "global" && h.parent != "" && !slices.Contains(b.members[b.owners[h.parent].pos], key.region) {
					b.immigrants[key]++
				}
				b.living[key]++
			case kind == "harvest":
				i := slices.IndexFunc(pop.Harvest, func(x c.LabHarvest) bool { return x.ItemType == item })
				if i < 0 {
					i = len(pop.Harvest)
					pop.Harvest = append(pop.Harvest, c.LabHarvest{ItemType: item})
				}
				pop.Harvest[i].Quantity += n
			case loss:
				if !seed {
					b.living[key]--
				}
				i := slices.IndexFunc(pop.Losses, func(x c.LabPlantLoss) bool { return x.Cause == kind })
				if i < 0 {
					i = len(pop.Losses)
					pop.Losses = append(pop.Losses, c.LabPlantLoss{Cause: kind})
				}
				l := &pop.Losses[i]
				l.Count += n
				l.Biomass += x.m
				l.Nutrients += x.n
			}
		})
	}
	if merge.n != 0 || remap.n != 0 {
		return fmt.Errorf("missing final seed transition")
	}
	for _, k := range []string{"crop/seed", "seed/stem", "seed/litter", "seed/excavation", "seed/off_map", "crop/harvest"} {
		if byAccount[k] != b.gross[k] {
			return fmt.Errorf("unattributed %s", k)
		}
	}
	if counter.LostViability != s.Budget.LostViability || counter.DeniedExpansions != s.Budget.DeniedExpansions || counter.OffMapSeeds != s.Budget.OffMapSeeds || counter.SurplusSeeds != s.Budget.SurplusSeeds {
		return fmt.Errorf("denial or seed losses")
	}
	return nil
}

// A nonzero draw can stop in the launch column only at the first crossing.
// Require both a real obstruction at fruit height and the original support.
// Probe the most recent restored terrain. Solid edits have their own pins.
func validLanding(p c.SpeciesProfile, from, to c.BlockPos, terrain func(world.Cell) (inside, solid bool)) bool {
	dx, dz, r := to.X-from.X, to.Z-from.Z, p.DispersalRadius
	if dx < -r || dx > r || dz < -r || dz > r || dx*dx+dz*dz > r*r {
		return false
	}
	if dx != 0 || dz != 0 {
		return true
	}
	if to != from || terrain == nil {
		return false
	}
	start := cellAt(from)
	if _, solid := terrain(start); !solid {
		return false
	}
	for _, stage := range p.Stages {
		if stage.Stage != "fruiting" {
			continue
		}
		for range stage.Height {
			next := start
			next.Y++
			if in, solid := terrain(next); !in || solid {
				break
			}
			start = next
		}
		break
	}
	if start.Y == int(from.Y) {
		return false
	}
	for x := -1; x <= 1; x++ {
		for z := -1; z <= 1; z++ {
			if x == 0 && z == 0 || int64(x*x+z*z) > r*r {
				continue
			}
			if _, solid := terrain(world.Cell{X: start.X + x, Y: start.Y, Z: start.Z + z}); solid {
				return true
			}
		}
	}
	return false
}
