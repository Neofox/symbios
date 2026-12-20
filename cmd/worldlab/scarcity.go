package main

import (
	"fmt"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const (
	oak  c.EntityID = "ent_000011"
	twig c.Slug     = "material.twig"
)

// A mature island founder on a single patch of peat. Only the two
// pairs of granite caps can host the depth-zero iron veins.
func scarcityPlot(seed int64) (*terrain, error) {
	m, entities, err := runtime.LoadLabSeed(labPath("worlds/island"))
	if err != nil {
		return nil, err
	}
	m.Seed = seed
	m.Placement.Min = bed(1, 1, 1)
	m.Vegetation.Founders = slices.DeleteFunc(m.Vegetation.Founders, func(f c.PlantFounder) bool { return f.OwnerID != c.PlantKey(oak) })
	m.Geology = &c.GeologyConfig{Seed: m.Geology.Seed, Protected: []c.GeologyBox{},
		FixedSurfaces: []c.BlockMaterialSlug{}, OutcropSurfaces: []c.BlockMaterialSlug{"granite"},
		Regions:  []c.GeologyRegion{{ID: "caps", Surfaces: []c.BlockMaterialSlug{"granite"}, MinY: 12, MaxY: 12, Layers: []c.GeologyLayer{{Material: "granite", MinThickness: 1, MaxThickness: 1}}, Base: "stone"}},
		Deposits: []c.GeologyDeposit{{ID: "iron_seams", Material: "iron_ore", Hosts: []c.BlockMaterialSlug{"granite"}, Count: 2, MinSize: 2, MaxSize: 2, ExposedCount: 2, Attempts: 64}}}
	l, err := plotFromSeed(m, entities, "scarcity", 32, 32, 32, c.Vec3{X: -8, Y: -2, Z: -8})
	if err != nil {
		return nil, err
	}
	// Leave a low apron for rainfall to drain from the ridge.
	for z := 12; z <= 21; z++ {
		for x := 4; x <= 27; x++ {
			l.column(x, 11, z, "stone")
			if x >= 12 && x <= 15 && z >= 12 && z <= 15 {
				l.set(x, 12, z, "peat")
			}
		}
	}
	for _, x := range []int{5, 6, 25, 26} {
		l.set(x, 12, 20, "granite")
	}
	i := slices.IndexFunc(entities, func(e c.Entity) bool { return e.ID == islandWalker })
	if i < 0 {
		return nil, fmt.Errorf("missing island walker")
	}
	actor := entities[i]
	actor.Transform.Position = l.feet(10, 12, 14)
	l.entities = []c.Entity{actor}
	l.plant(oak, 14, 12, 14)
	return l, l.err
}

func scarcityTrip(seed int64) (*trip, error) {
	l, err := scarcityPlot(seed)
	if err != nil {
		return nil, err
	}
	return planScarcity(l)
}

func planScarcity(l *terrain) (*trip, error) {
	d, err := l.build()
	if err != nil {
		return nil, err
	}
	m := d.Manifest
	if m.Clock.DayLengthMillis%m.Clock.StepMillis != 0 {
		return nil, fmt.Errorf("incomplete ticks per day")
	}
	day := c.Tick(m.Clock.DayLengthMillis / m.Clock.StepMillis)
	year := day * c.Tick(m.Climate.YearLengthDays)
	t := &trip{data: d, actor: islandWalker, checkpoint: year + 505, end: 2 * year}
	t.inputs.MeasureTransfers = true
	for i := range 2 * m.Climate.YearLengthDays {
		start := c.Tick(i) * day
		if start == 0 || start == year {
			x := 5
			if start == year {
				x = 25
			}
			t.add(start+1, c.ActionParams{MoveToParams: &c.MoveToParams{Position: new(l.feet(x, 12, 18)), ArriveWithinMeters: new(float64)}}, nil)
			for j := range 2 {
				t.dig(start+501+100*c.Tick(j), c.ObservedBlock{B: bed(x+j, 12, 20), Material: "iron_ore"})
			}
			t.add(start+801, c.ActionParams{MoveToParams: &c.MoveToParams{Position: new(l.feet(10, 12, 14)), ArriveWithinMeters: new(float64)}}, nil)
		}
		t.add(start+1501, harvestEntity(oak, twig, 20), nil)
	}
	return t, nil
}

// Compare actual cells at opening, at the year boundary, and on return.
// The script must mine both distinct pairs, never just four units of iron.
func verifySeams(d deposits, picks []c.ObservedBlock, removed int) error {
	if len(picks) != 4 || len(d.cells) != 4-removed || len(d.uses) != 0 {
		return fmt.Errorf("unexpected mineral or surface stock: %v", d)
	}
	for i, x := range []int{5, 6, 25, 26} {
		pos := bed(x, 12, 20)
		if picks[i].B != pos || picks[i].Material != "iron_ore" || (i >= removed && d.cells[pos] != "iron_ore") {
			return fmt.Errorf("missing or misplaced vein at %v", pos)
		}
	}
	return nil
}

type scarcityLedger struct {
	day, year, lastProduction              c.Tick
	twigs, newTwigs, harvest, year2Harvest int64
	attempts, shortages                    int64
	crop, full, paid                       amount
	stage                                  c.GrowthStage
	lost                                   bool
	reach                                  float64
}

func (a *audit) openScarcity(s *world.State, d deposits) error {
	if err := verifySeams(d, a.digs, 0); err != nil {
		return err
	}
	if !a.inputs.MeasureTransfers || len(a.inputs.Rain) != 0 || len(a.data.Entities) != 2 {
		return fmt.Errorf("requires an isolated plot with transfer measurements")
	}
	m := a.data.Manifest
	day := c.Tick(m.Clock.DayLengthMillis / m.Clock.StepMillis)
	l := &scarcityLedger{day: day, year: day * c.Tick(m.Climate.YearLengthDays)}
	if a.end != 2*l.year {
		return fmt.Errorf("incomplete two-year trial")
	}
	for _, action := range m.Actions {
		if action.Kind == "gather" {
			l.reach = action.RangeMeters
		}
	}
	for _, sp := range m.Vegetation.Species {
		if sp.Slug != "flora.oak" {
			continue
		}
		for _, y := range sp.Yields {
			if slices.Contains(y.Stages, "fruiting") {
				l.full = l.full.add(amount{y.MassCost * y.Quantity, y.NutrientCost * y.Quantity})
			}
			if y.ItemType == twig && (y.ClearReserve != nil || y.Mode != "gather" || y.Quantity != 20 || y.MassCost != 2 || y.NutrientCost != 1 ||
				!slices.Contains(y.Stages, "mature") || !slices.Contains(y.Stages, "fruiting")) {
				return fmt.Errorf("incompatible twig yield")
			}
		}
	}
	l.crop.m, l.crop.n = s.LabCropStock()
	l.twigs, l.stage = 20, "mature"
	if l.crop != (amount{40, 20}) || a.balance[twig] != 0 {
		return fmt.Errorf("unexpected initial crop or inventory")
	}
	a.scarcity = l
	fmt.Fprintf(a.log, "opening=%s day=%d year=%d minerals=%v inventory=%v\n", s.BlocksFingerprint(), l.day, l.year, d.cells, a.balance)
	clear(d.cells)
	return nil
}

// Read every tick's gross journal, including ticks between commands. A
// single oak owns this whole pool. On entry to fruiting the cost of
// every yield, including non-twigs, must be covered exactly after credits
// for retained products. No harvest is scheduled on a vegetation tick.
func (l *scarcityLedger) flow(tick c.Tick, stage c.GrowthStage, q int64, crop amount, debits []c.LabVegetationTransfer, got int64) error {
	var paid, taken, out amount
	for _, r := range debits {
		n := amount{r.Mass, r.Nutrients}
		if r.Destination == "crop" {
			if r.Source != "stem" {
				return fmt.Errorf("subsidized crop")
			}
			paid = paid.add(n)
		}
		if r.Source == "crop" {
			out = out.add(n)
		}
		if r.Destination == "harvest" {
			if r.Source != "crop" {
				return fmt.Errorf("non-crop harvest")
			}
			taken = taken.add(n)
		}
	}
	if l.crop.add(paid).sub(out) != crop || taken != (amount{2 * got, got}) {
		return fmt.Errorf("crop or harvest imbalance at %d", tick)
	}
	switch {
	case q > l.twigs || paid != (amount{}):
		if l.stage != "mature" || stage != "fruiting" || q != 20 || l.twigs != 0 || got != 0 || paid != l.full.sub(l.crop) || paid.m < 40 || paid.n < 20 {
			return fmt.Errorf("unpaid or ambiguous production at %d", tick)
		}
		l.newTwigs += q
		l.lastProduction = tick
		l.paid = l.paid.add(paid)
	case got != 0 || q != l.twigs:
		if got != 20 || l.twigs != got || q != 0 {
			return fmt.Errorf("twig debit and correlated inventory disagree at %d", tick)
		}
		l.harvest += got
		if l.lastProduction > l.year && l.shortages > 0 {
			l.year2Harvest += got
		}
	}
	l.crop, l.stage, l.twigs = crop, stage, q
	return nil
}

func (l *scarcityLedger) refusal(stage c.GrowthStage, room, visible, reach bool) error {
	if (stage != "mature" && stage != "fruiting") || !room || !visible || !reach || l.twigs != 0 || l.harvest == 0 {
		return fmt.Errorf("not a confirmed shortage")
	}
	l.shortages++
	return nil
}

func (l *scarcityLedger) verify(live bool) error {
	if l.harvest+l.twigs != 20+l.newTwigs {
		return fmt.Errorf("twig balance mismatch: harvest=%d remaining=%d new=%d", l.harvest, l.twigs, l.newTwigs)
	}
	if !live || l.year2Harvest == 0 || l.shortages == 0 {
		return judgeError("scarcity", fmt.Errorf("scarcity not demonstrated: live=%t shortages=%d new=%d year2Harvest=%d", live, l.shortages, l.newTwigs, l.year2Harvest))
	}
	return nil
}

func (a *audit) measureScarcity(s *world.State, events []c.WorldEvent) error {
	l := a.scarcity
	var got int64
	for _, e := range events {
		if e.Payload.ResourceChangedEvent != nil {
			return fmt.Errorf("unexpected external supply")
		}
		if v := e.Payload.InventoryChangedEvent; v != nil {
			if a.next >= len(a.inputs.Commands) {
				return fmt.Errorf("transfer after last command")
			}
			if v.ItemType == twig {
				got += v.Delta
			}
		}
		if b := e.Payload.BlocksChangedEvent; b != nil {
			for _, change := range b.Changes {
				if a.material(change.B) != "" && (b.Cause != "dig" || change.From != "iron_ore" || change.To != "air") {
					return fmt.Errorf("unexpected change to seam at %v", change.B)
				}
			}
		}
	}
	rows := s.LabDebits()
	m, n := s.LabCropStock()
	e := s.Entity(oak)
	if e == nil || e.Growth == nil || e.Growth.Stage == "withered" {
		if !l.lost {
			s.LabPlantLosses(func(r c.LabVegetationTransfer) { fmt.Fprintf(a.log, "loss tick=%d cause=%s\n", s.Tick, r.Cause) })
			fmt.Fprintf(a.log, "tick=%d owner=%s no longer live\n", s.Tick, oak)
			l.lost = true
		}
		l.twigs = 0
	} else {
		if e.Resource == nil || e.Resource.ResourceType != twig || e.Resource.RegenPerHour != 0 {
			return fmt.Errorf("wrong primary product or external supply")
		}
		q, stage := e.Resource.Quantity, e.Growth.Stage
		if q != l.twigs || stage != l.stage || got != 0 || len(rows) != 0 || l.crop != (amount{m, n}) {
			if q > l.twigs {
				var owners int
				s.LabPlants(func(c.LabPlant, int64) { owners++ })
				if owners != 1 {
					return fmt.Errorf("ambiguous crop ownership")
				}
				fmt.Fprintf(a.log, "production tick=%d owner=%s item=%s %d->%d paid=%v\n", s.Tick, oak, twig, l.twigs, q, amount{m, n}.sub(l.crop))
			}
			if err := l.flow(s.Tick, stage, q, amount{m, n}, rows, got); err != nil {
				return err
			}
		}
	}
	if s.Tick == l.year || s.Tick == l.year+800 || s.Tick == 800 {
		removed := 2
		if s.Tick > l.year {
			removed = 4
		}
		d, err := depositCensus(s, a.data.Manifest, a.digs[:removed])
		if err != nil {
			return err
		}
		fmt.Fprintf(a.log, "tick=%d air=%d iron=%d minerals=%v\n", s.Tick, removed, a.balance["block.iron_ore"], d.cells)
		if err := verifySeams(d, a.digs, removed); err != nil {
			return err
		}
	}
	if s.Tick%l.year == 0 {
		mass, nutrients, seeds, err := s.LabHarvestBalance()
		if err != nil {
			return err
		}
		sample := s.VegetationSample()
		b := sample.Budget
		live := 0
		s.LabPlants(func(p c.LabPlant, _ int64) {
			if p.Stage != "withered" {
				live++
			}
		})
		fmt.Fprintf(a.log, "boundary tick=%d live=%d seeds=%d twigs=%d crop={%d %d} paid=%v harvest=%d year2Harvest=%d shortages=%d budget=%+v soil=%+v\n", s.Tick, live, seeds, l.twigs, m, n, l.paid, l.harvest, l.year2Harvest, l.shortages, b, sample.Nutrients)
		if mass != 2*l.harvest || nutrients != l.harvest || mass != b.HarvestedMass || nutrients != b.HarvestedNutrients ||
			b.MassResidual != 0 || b.NutrientResidual != 0 || sample.Nutrients.Compost != 0 || sample.Nutrients.Residual != 0 {
			return fmt.Errorf("harvest or plant balance mismatch")
		}
		if s.Tick == a.end {
			if l.attempts != 2*a.data.Manifest.Climate.YearLengthDays {
				return fmt.Errorf("missing attempts")
			}
			err := l.verify(live == 1 && !l.lost)
			if !hasJudgment(err) {
				return err
			}
			a.verdict = err
		}
	}
	return nil
}

func (a *audit) attempt(s *world.State, entry c.LabCommand, reason *c.ActionReasonCode) error {
	l := a.scarcity
	g := entry.Command.Action.GatherParams
	if entry.SubmitTick != 1501+c.Tick(l.attempts)*l.day || g.TargetEntityID == nil || *g.TargetEntityID != oak ||
		g.ItemType == nil || *g.ItemType != twig || g.MaxQuantity == nil || *g.MaxQuantity != 20 {
		return fmt.Errorf("off-schedule or wrong harvest target")
	}
	l.attempts++
	p, ok := s.LabPlantAt(oak)
	obs, err := world.Observe(s, a.actor)
	if err != nil {
		return err
	}
	inv := obs.Self.Inventory
	// Conservative lower bound. A free slot fits the entire 20-unit offer.
	room := inv != nil && int64(len(inv.Items)) < inv.Capacity && a.data.Manifest.Inventory.MaxStack >= 20
	visible, reach := false, false
	for _, v := range obs.VisibleEntities {
		if v.EntityID == oak {
			visible = true
			reach = v.DistanceMeters <= l.reach
		}
	}
	result := "completed"
	if reason != nil {
		result = string(*reason)
	}
	fmt.Fprintf(a.log, "attempt=%d submit=%d tick=%d result=%s stage=%s visible=%t reach=%t room=%t before=%d after=%d held=%d\n", l.attempts, entry.SubmitTick, s.Tick, result, p.Stage, visible, reach, room, a.before, l.twigs, a.balance[twig])
	if l.lost {
		return nil
	}
	if !ok || p.Species != "flora.oak" || p.OwnerID != c.PlantKey(oak) {
		return fmt.Errorf("missing living oak")
	}
	if reason != nil {
		return l.refusal(p.Stage, room, visible, reach)
	}
	return nil
}
