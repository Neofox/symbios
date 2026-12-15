package world

import (
	"fmt"
	"math/bits"
)

type plantAccount int

const (
	stemPool plantAccount = iota
	cropPool
	seedPool
	litterPool
	production
	respiration
	harvest
	excavation
	offMapSeed
	inventorySeed
)

// Derived from owners, prepaid products, viable lots and litter. Copied
// by value on Clone and reconstructed from the records at restore.
type plantPools [litterPool + 1]plantStock

type plantFlows struct {
	// Explicit entity removals are external to ecological harvest and excavation.
	RemovedMass           int64 `json:"removedMass"`
	RemovedNutrients      int64 `json:"removedNutrients"`
	OnSiteSeedMass        int64 `json:"onSiteSeedMass"`
	OnSiteSeedNutrients   int64 `json:"onSiteSeedNutrients"`
	ProducedMass          int64 `json:"producedMass"`
	RespiredMass          int64 `json:"respiredMass"`
	DecomposedMass        int64 `json:"decomposedMass"`
	HarvestedMass         int64 `json:"harvestedMass"`
	HarvestedNutrients    int64 `json:"harvestedNutrients"`
	ExcavatedMass         int64 `json:"excavatedMass"`
	ExcavatedNutrients    int64 `json:"excavatedNutrients"`
	ExportedSeedMass      int64 `json:"exportedSeedMass"`
	ExportedSeedNutrients int64 `json:"exportedSeedNutrients"`
}

type plantBalance struct {
	soil                           int64
	exports                        plantStock
	nutrientResidual, massResidual int64
}

// A record includes both free and prepaid stores. Split these even when a
// whole entity enters or leaves the world outside the scheduled plant pass.
func (p *plantPools) record(sp *speciesProfile, r plantRecord, sign int64) error {
	var total plantStock
	if err := total.addRecord(sp, r); err != nil {
		return err
	}
	if err := p[stemPool].adjust(sign*r.Biomass, sign*r.NutrientReserve); err != nil {
		return err
	}
	return p[cropPool].adjust(sign*(total.mass-r.Biomass), sign*(total.nutrients-r.NutrientReserve))
}

func (p *plantStock) adjust(m, n int64) error {
	if m < -p.mass || m > fieldLimit-p.mass || n < -p.nutrients || n > fieldLimit-p.nutrients {
		return fmt.Errorf("world: invalid plant transfer (%d, %d) against %v", m, n, *p)
	}
	p.mass += m
	p.nutrients += n
	return nil
}

// Journal a staged mutation before applying its matching record edits. The
// source is debited once and no counter changes on a rejected transfer.
func (s *State) transferPlant(from, to plantAccount, amount plantStock) error {
	p := s.plants
	stocks, flows := p.pools, p.plantFlows
	exports := plantStock{p.ExportedMass, p.ExportedNutrients}
	m, n := amount.mass, amount.nutrients
	if m < 0 || n < 0 || m > fieldLimit || n > fieldLimit || from == to || from < stemPool || from > production || to < stemPool || to > offMapSeed || to == production {
		return fmt.Errorf("world: invalid plant transfer %d to %d: %v", from, to, amount)
	}
	if from == production {
		if to != stemPool || n != 0 || m > fieldLimit-flows.ProducedMass || m > s.plantRoom().mass {
			return fmt.Errorf("world: invalid production")
		}
		flows.ProducedMass += m
	} else if err := stocks[from].adjust(-m, -n); err != nil {
		return err
	}
	// Surplus and expired seed stock stays on the support. A seed that
	// never entered the bank passes through seedPool in this same batch.
	if from == seedPool && to == litterPool {
		if m > fieldLimit-flows.OnSiteSeedMass || n > fieldLimit-flows.OnSiteSeedNutrients {
			return fmt.Errorf("world: seed litter counter overflow")
		}
		flows.OnSiteSeedMass += m
		flows.OnSiteSeedNutrients += n
	}
	switch to {
	case stemPool, cropPool, seedPool, litterPool:
		if err := stocks[to].adjust(m, n); err != nil {
			return err
		}
	case respiration:
		if from != stemPool || n != 0 || m > fieldLimit-flows.RespiredMass {
			return fmt.Errorf("world: invalid respiration")
		}
		flows.RespiredMass += m
	case harvest, excavation, offMapSeed:
		if err := exports.adjust(m, n); err != nil {
			return err
		}
		// Each cause is a subset of the checked cumulative exports.
		switch to {
		case harvest:
			flows.HarvestedMass += m
			flows.HarvestedNutrients += n
		case excavation:
			flows.ExcavatedMass += m
			flows.ExcavatedNutrients += n
		case offMapSeed:
			flows.ExportedSeedMass += m
			flows.ExportedSeedNutrients += n
		}
	}
	p.pools, p.plantFlows = stocks, flows
	p.ExportedMass, p.ExportedNutrients = exports.mass, exports.nutrients
	if p.receipts != nil && (m|n) != 0 {
		p.receipts = append(p.receipts, labPlantDebit{from, to, amount})
	}
	return nil
}

// plantBudget closes both identities in constant time. Each term fits
// 53 bits, leaving ample headroom for signed differences.
func (s *State) plantBudget() (plantBalance, error) {
	p, f := s.plants, s.fields
	var b plantBalance
	for _, v := range [...]int64{
		p.OpeningMass, p.OpeningNutrients, p.AddedMass, p.AddedNutrients, p.ExportedMass, p.ExportedNutrients,
		p.ProducedMass, p.RespiredMass, p.DecomposedMass, p.HarvestedMass, p.HarvestedNutrients,
		p.ExcavatedMass, p.ExcavatedNutrients, p.ExportedSeedMass, p.ExportedSeedNutrients,
		p.OnSiteSeedMass, p.OnSiteSeedNutrients, p.RemovedMass, p.RemovedNutrients,
	} {
		if v < 0 || v > fieldLimit {
			return b, fmt.Errorf("world: invalid plant counter")
		}
	}
	if p.HarvestedMass+p.ExcavatedMass+p.ExportedSeedMass+p.RemovedMass != p.ExportedMass ||
		p.HarvestedNutrients+p.ExcavatedNutrients+p.ExportedSeedNutrients+p.RemovedNutrients != p.ExportedNutrients {
		return b, fmt.Errorf("world: invalid plant export totals")
	}
	var total plantStock
	for _, v := range p.pools {
		if err := total.add(v.mass, v.nutrients, 1); err != nil {
			return b, err
		}
	}
	b.soil = f.soilStock() - f.ExcavatedNutrients
	if b.soil < 0 || f.soilStock() > fieldLimit {
		return b, fmt.Errorf("world: invalid soil stock")
	}
	b.exports = plantStock{p.ExportedMass, p.ExportedNutrients + f.ExcavatedNutrients}
	b.nutrientResidual = b.soil + total.nutrients + b.exports.nutrients - f.OpeningNutrients - f.CompostNutrients - p.OpeningNutrients - p.AddedNutrients
	b.massResidual = total.mass + b.exports.mass + p.RespiredMass + p.DecomposedMass - p.OpeningMass - p.AddedMass - p.ProducedMass
	return b, nil
}

func (s *State) checkPlantJournal() error {
	b, err := s.plantBudget()
	if err != nil {
		return err
	}
	if b.massResidual != 0 || b.nutrientResidual != 0 {
		return fmt.Errorf("world: plant stock mismatch: mass %d nutrients %d", b.massResidual, b.nutrientResidual)
	}
	return nil
}

// Independent audit for tests and sample boundaries, never the tick path.
func (s *State) countPlantPools() (plantPools, error) {
	var pools plantPools
	for _, r := range s.plants.Records {
		if err := pools.record(s.bundle.species[r.Species], r, 1); err != nil {
			return pools, err
		}
	}
	for _, lot := range s.plants.Lots {
		sp := s.bundle.species[lot.Species]
		if err := pools[seedPool].add(sp.SeedMass, sp.SeedNutrients, lot.Count); err != nil {
			return pools, err
		}
	}
	for _, l := range s.plants.Litter {
		if err := pools[litterPool].add(l.Mass, l.Nutrients, 1); err != nil {
			return pools, err
		}
	}
	return pools, nil
}

func (s *State) checkPlantBalance() error {
	pools, err := s.countPlantPools()
	if err != nil {
		return err
	}
	if pools != s.plants.pools || s.WaterBudget().NutrientResidual != 0 {
		return fmt.Errorf("world: plant or soil journal differs from stock")
	}
	return s.checkPlantJournal()
}

// Linear release with the original rate, even after earlier whole quanta
// have left. remaining * duration - carry = original * (duration - age).
// The products can exceed 64 bits. The quotient never exceeds fieldLimit.
func decayQuantum(total, held, carry, age, duration, dt int64) (int64, int64, error) {
	if held < 0 || held > total || total > fieldLimit || age < 0 || age > duration || carry < 0 || carry >= duration || dt < 0 {
		return 0, 0, fmt.Errorf("world: invalid litter decay")
	}
	remaining := total - held
	if age == duration {
		if remaining != 0 || carry != 0 {
			return 0, 0, fmt.Errorf("world: unfinished litter decay")
		}
		return 0, 0, nil
	}
	hi, lo := bits.Mul64(uint64(remaining), uint64(duration))
	lo, borrow := bits.Sub64(lo, uint64(carry), 0)
	hi, _ = bits.Sub64(hi, 0, borrow)
	left := uint64(duration - age)
	if hi >= left {
		return 0, 0, fmt.Errorf("world: invalid decay carry")
	}
	rate, r := bits.Div64(hi, lo, left)
	// The original stock must also cover all mineralized units still held here.
	if r != 0 || rate < uint64(total) || rate > uint64(fieldLimit) {
		return 0, 0, fmt.Errorf("world: invalid decay rate")
	}
	hi, lo = bits.Mul64(rate, min(left, uint64(dt)))
	lo, c := bits.Add64(lo, uint64(carry), 0)
	hi += c
	q, r := bits.Div64(hi, lo, uint64(duration))
	return int64(q), int64(r), nil
}

func (l *plantLitter) advance(duration, dt int64) (int64, error) {
	m, mr, err := decayQuantum(l.Mass, 0, l.MassRemainder, l.AgeMS, duration, dt)
	if err != nil {
		return 0, err
	}
	n, nr, err := decayQuantum(l.Nutrients, l.Held, l.NutrientRemainder, l.AgeMS, duration, dt)
	if err != nil {
		return 0, err
	}
	l.Mass -= m
	l.Held += n
	l.MassRemainder, l.NutrientRemainder = mr, nr
	l.AgeMS += min(dt, duration-l.AgeMS)
	return m, nil
}

// A buried support can keep decaying. Hold its mineralized nutrients
// there until the same face belongs to an accessible soil zone again.
func (s *State) decayLitter(dtMS int64) error {
	if dtMS < 0 {
		return fmt.Errorf("world: negative decay interval")
	}
	p, f := s.plants, s.fields
	if len(p.Litter) == 0 || dtMS == 0 {
		return nil
	}
	type credit struct {
		patch int
		bed   Cell
		units int64
	}
	var credits []credit
	next := make([]plantLitter, 0, len(p.Litter))
	var moved plantStock
	for _, l := range p.Litter {
		p.visits++
		sp := s.bundle.species[l.Species]
		if !s.cohortBed(l.Support, sp) {
			return fmt.Errorf("world: missing litter bed %v", l.Support)
		}
		m, err := l.advance(sp.DecayMs, dtMS)
		if err != nil {
			return err
		}
		var n int64
		if l.Held > 0 {
			bed := cellOf(l.Support)
			if i, ok := f.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z)); ok && f.Patches[i].zoneAt(bed) != nil {
				n = l.Held
				credits = append(credits, credit{i, bed, n})
				l.Nutrients -= n
				l.Held = 0
			}
		}
		if err := moved.add(m, n, 1); err != nil {
			return err
		}
		if l.Mass == 0 && l.Nutrients == 0 {
			continue
		}
		// Consecutive cohorts can reach the decay cap together under cover.
		if len(next) > 0 && l.AgeMS == sp.DecayMs {
			prev := &next[len(next)-1]
			if prev.Support == l.Support && prev.Species == l.Species && prev.AgeMS == l.AgeMS {
				if l.Held > fieldLimit-prev.Held {
					return fmt.Errorf("world: held litter overflow")
				}
				prev.Held += l.Held
				prev.Nutrients += l.Held
				continue
			}
		}
		next = append(next, l)
	}
	if moved.mass > fieldLimit-p.DecomposedMass || moved.nutrients > fieldLimit-f.ReturnedNutrients || moved.nutrients > fieldLimit-f.soilStock() {
		return fmt.Errorf("world: litter return overflow")
	}
	if err := p.pools[litterPool].adjust(-moved.mass, -moved.nutrients); err != nil {
		return err
	}
	p.Litter = next
	p.DecomposedMass += moved.mass
	f.ReturnedNutrients += moved.nutrients
	for _, c := range credits {
		f.editPatch(c.patch).zoneAt(c.bed).Nutrients += c.units
	}
	return nil
}

// Imported seeds have no parent crop. Check cumulative additions and
// current stocks separately, just as for a named plant entering the world.
func (s *State) fitsSeedStock(sp *speciesProfile) bool {
	p := s.plants
	room := s.plantRoom()
	pool := p.pools[seedPool]
	return sp.SeedMass <= room.mass && sp.SeedNutrients <= room.nutrients &&
		sp.SeedMass <= fieldLimit-p.AddedMass && sp.SeedNutrients <= fieldLimit-p.AddedNutrients &&
		sp.SeedMass <= fieldLimit-pool.mass && sp.SeedNutrients <= fieldLimit-pool.nutrients
}

func (p *plantState) importSeed(cost plantStock) {
	p.AddedMass += cost.mass
	p.AddedNutrients += cost.nutrients
	p.pools[seedPool].mass += cost.mass
	p.pools[seedPool].nutrients += cost.nutrients
	if p.receipts != nil {
		p.receipts = append(p.receipts, labPlantDebit{inventorySeed, seedPool, cost})
	}
}
