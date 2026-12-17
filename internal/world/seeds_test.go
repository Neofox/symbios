package world

import (
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func seedWorld(t *testing.T, lots ...c.SeedLot) *State {
	t.Helper()
	s := growthWorld(t, "annual")
	s.bundle.manifest.Vegetation.SeedLots = append([]c.SeedLot{}, lots...)
	for i := range lots {
		s.bundle.manifest.Vegetation.SeedLots[i].Species = s.bundle.manifest.Vegetation.Species[0].Slug
	}
	if err := s.initPlants(); err != nil {
		t.Fatal(err)
	}
	return s
}

func seedInterval(t *testing.T, s *State) {
	t.Helper()
	s.Tick += c.Tick((SoilSystem{}).Cadence(s))
	s.sampleSeedBeds()
	if err := s.vegetationStep(&StepOutput{}); err != nil {
		t.Fatal(err)
	}
	if err := s.checkPlantBalance(); err != nil {
		t.Fatal(err)
	}
}

func TestW4Seeds(t *testing.T) {
	bed := blockPos(8, 1, 8)
	t.Run("viability", func(t *testing.T) {
		s := seedWorld(t, c.SeedLot{Support: bed, Count: 2})
		l := &s.plants.Lots[0]
		sp := s.bundle.species[l.Species]
		sp.ViabilityMs = sp.stages["seed"].DurationMs
		l.AgeMs = sp.ViabilityMs - 300000
		l.SuitableMS = l.AgeMs
		seedInterval(t, s)
		if len(s.plants.Records) != 1 || len(s.plants.Lots) != 0 || s.plants.OnSiteSeedMass != sp.SeedMass {
			t.Fatal("exact maturity, then expiry", s.plants)
		}
		requireRestores(t, s, "viability")
	})
	t.Run("shuffled", func(t *testing.T) {
		lots := []c.SeedLot{{Support: bed, Count: 2}, {Support: bed, Count: 3, AgeMs: 300000}, {Support: blockPos(10, 1, 8), Count: 1}}
		a, b := seedWorld(t, lots...), seedWorld(t, lots...)
		for _, s := range []*State{a, b} {
			s.plants.NextOrdinal = 999999
			for i := range s.plants.Lots {
				l := &s.plants.Lots[i]
				l.SuitableMS = s.bundle.species[l.Species].stages["seed"].DurationMs - 300000
				l.AgeMs += l.SuitableMS
			}
		}
		slices.Reverse(b.plants.Lots)
		seedInterval(t, a)
		seedInterval(t, b)
		if len(a.plants.Records) != 2 || a.plants.Records[0].ID != "scn_999999" || a.plants.Records[1].ID != "scn_1000000" || len(a.plants.Lots) != 2 || a.plants.pools[seedPool].mass != 8 || mustHash(t, a) != mustHash(t, b) {
			t.Fatal("unstable winners or lost seeds", a.plants, b.plants)
		}
		requireRestores(t, a, "winners")
	})
	t.Run("paid generations", func(t *testing.T) {
		bed := blockPos(2, 1, 2)
		a := seedWorld(t, c.SeedLot{Support: bed, Count: 1})
		control := seedWorld(t)
		var b *State
		bind := func(s *State) *Kernel {
			k, err := NewKernel(s, []System{SoilSystem{}, VegetationSystem{}})
			if err != nil {
				t.Fatal(err)
			}
			return k
		}
		ka, kc := bind(a), bind(control)
		var kb *Kernel
		var parent c.PlantKey
		var released bool
		for range 60 * 144 {
			for range (SoilSystem{}).Cadence(a) {
				oa, err := ka.Step(a)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := kc.Step(control); err != nil {
					t.Fatal(err)
				}
				if !released {
					continue
				}
				ob, err := kb.Step(b)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(oa, ob) {
					t.Fatal("event mismatch", a.Tick)
				}
			}
			if err := a.checkPlantBalance(); err != nil {
				t.Fatal(err)
			}
			if len(control.plants.Records)+len(control.plants.Lots) != 0 {
				t.Fatal("empty control produced plants")
			}
			if released {
				if !slices.Equal(a.plants.changes, b.plants.changes) || !slices.Equal(a.seedTransitions(), b.seedTransitions()) {
					t.Fatal("restart demographics")
				}
				for _, p := range a.plants.Records {
					if p.ID != parent && p.Support != bed && p.quantity("seed.carrot") == 4 {
						if mustHash(t, a) != mustHash(t, b) {
							t.Fatal("replay drift")
						}
						if _, ok := a.plant(parent); ok {
							t.Fatal("parent not retired")
						}
						return
					}
				}
				continue
			}
			if len(a.plants.Records) == 0 {
				continue
			}
			p := a.plants.Records[0]
			parent = p.ID
			if p.Stage != "withered" {
				continue
			}
			totals := a.plants
			banked, lost, exported := totals.pools[seedPool].mass/2, totals.OnSiteSeedMass/2, totals.ExportedSeedMass/2
			sameStepBirths := len(totals.Records) - 1
			if banked+lost+exported != 4 || sameStepBirths != 0 {
				t.Fatal(totals)
			}
			if banked == 0 || len(p.Products) > 0 {
				t.Fatal("missing viable release")
			}
			for _, l := range totals.Lots {
				if l.Support == bed || l.AgeMs != 0 || l.SuitableMS != 0 {
					t.Fatal("no viable seed reached an unoccupied bed", l)
				}
			}
			released = true
			b = requireRestores(t, a, "release")
			kb = bind(b)
		}
		t.Fatal("no fertile second generation")
	})
}

func TestW4SeedsTrajectory(t *testing.T) {
	s := growthWorld(t, "annual")
	writeCell(s, Cell{4, 3, 2}, bt.Plank)
	bed, off := s.seedLanding(Cell{2, 3, 2}, 4, 0)
	if off || bed != blockPos(3, 1, 2) {
		t.Fatal("passed through roof edge", bed)
	}
	writeCell(s, Cell{4, 2, 2}, bt.Dirt)
	bed, off = s.seedLanding(Cell{2, 4, 2}, 2, 0)
	if off || bed != blockPos(4, 3, 2) {
		t.Fatal("passed through roof", bed)
	}
}

// Transfer four paid seed units into a ripe parent's crop for targeted
// release tests. The full kernel trial exercises actual crop production.
func seedParent(t *testing.T, s *State, bed c.BlockPos) *plantRecord {
	t.Helper()
	pop := s.plants
	i := slices.IndexFunc(pop.Lots, func(l seedCohort) bool { return l.Support == bed })
	sp := s.bundle.species[pop.Lots[i].Species]
	if err := s.transferPlant(seedPool, cropPool, plantStock{4 * sp.SeedMass, 4 * sp.SeedNutrients}); err != nil {
		t.Fatal(err)
	}
	pop.Lots = slices.Delete(pop.Lots, i, i+1)
	id, err := s.nextPlantID()
	if err != nil {
		t.Fatal(err)
	}
	p := plantRecord{ID: c.PlantKey(id), Support: bed, Species: sp.Slug, Stage: "fruiting", AssetID: sp.stages["fruiting"].Assets[0], Products: []c.ItemStack{{ItemType: "seed.carrot", Quantity: 4}}}
	p.ProgressPermille = 1000
	p.LimitingFactor = "none"
	pop.Records = append(pop.Records, p)
	return &pop.Records[len(pop.Records)-1]
}

func TestW4SeedsDestinations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		coord  int64
		radius int64
		cause  c.Slug
	}{
		{"off map", 0, 16, "off_map"}, {"full", 8, 1, "capacity"}, {"no reach", 8, 0, "placement"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bed := blockPos(tc.coord, 1, tc.coord)
			lots := []c.SeedLot{{Support: bed, Count: 4}}
			if tc.name == "full" {
				for _, delta := range [][2]int64{{0, 1}, {0, -1}, {1, 0}, {-1, 0}} {
					lots = append(lots, c.SeedLot{Support: blockPos(8+delta[0], 1, 8+delta[1]), Count: 64})
				}
			}
			s := seedWorld(t, lots...)
			p := seedParent(t, s, bed)
			s.bundle.species[p.Species].DispersalRadius = tc.radius
			seedInterval(t, s)
			var count int64
			for _, tr := range s.seedTransitions() {
				if tr.cause == tc.cause {
					count += tr.count
				}
			}
			if count == 0 || tc.radius <= 1 && count != 4 {
				t.Fatal("unaccounted loss", s.seedTransitions())
			}
			if tc.radius == 16 && s.plants.ExportedSeedMass != count*2 || tc.radius <= 1 && s.plants.OnSiteSeedMass != 8 {
				t.Fatal("wrong account")
			}
			requireRestores(t, s, "loss")
		})
	}
}

func TestW4SeedsPaidOnce(t *testing.T) {
	bed := blockPos(8, 1, 8)
	s := seedWorld(t, c.SeedLot{Support: bed, Count: 4}, c.SeedLot{Support: blockPos(4, 1, 4), Count: 4})
	seedParent(t, s, bed)
	seedParent(t, s, blockPos(4, 1, 4))
	p := &s.plants.Records[0]
	if err := s.disperse(p, 4); err != nil {
		t.Fatal(err)
	}
	if p.quantity("seed.carrot") != 0 || s.disperse(p, 4) == nil {
		t.Fatal("parent spent sibling's stock")
	}
}

func TestW4SeedsMergedSiblings(t *testing.T) {
	bed := blockPos(8, 1, 8)
	s := seedWorld(t, c.SeedLot{Support: bed, Count: 4})
	p := seedParent(t, s, bed)
	sp := s.bundle.species[p.Species]
	sp.DispersalRadius = 1
	// This test requires establishment one block from a standing parent.
	for i := range sp.Stages {
		sp.Stages[i].Width, sp.Stages[i].Depth = 1, 1
	}
	// Pick a deterministic stream with four sibling landings together and
	// a winner from the middle of the merged range.
	for seed := uint64(1); seed < 10000; seed++ {
		rng := NewRand(seed)
		first := seedFlight(rng, 1, 0)
		if seedFlight(rng, 1, 0) == first && seedFlight(rng, 1, 0) == first && seedFlight(rng, 1, 0) == first && rng.IntN(4) == 2 {
			s.plants.RNG = NewRand(seed)
			break
		}
	}
	seedInterval(t, s)
	if len(s.plants.Lots) != 1 || s.plants.Lots[0].Count != 4 {
		t.Fatal("not merged", s.plants.Lots)
	}
	var ordinal, merges int64
	for _, tr := range s.seedTransitions() {
		if tr.parent != p.ID || tr.target.Support != s.plants.Lots[0].Support || tr.target.CohortTick != s.Tick {
			t.Fatal(tr)
		}
		switch tr.cause {
		case "release":
			if tr.source.Ordinal != ordinal || tr.target.Ordinal != ordinal {
				t.Fatal(tr)
			}
			ordinal += tr.count
		case "merge":
			merges += tr.count
		}
	}
	if ordinal != 4 || merges != 3 || len(s.seedTransitions()) != 2 {
		t.Fatal(s.seedTransitions())
	}
	restored := requireRestores(t, s, "merged siblings")
	if len(restored.seedTransitions()) != 0 {
		t.Fatal("checkpoint retained interval receipts")
	}
	for _, x := range []*State{s, restored} {
		l := &x.plants.Lots[0]
		l.AgeMs = sp.stages["seed"].DurationMs - 300000
		l.SuitableMS = l.AgeMs
		seedInterval(t, x)
	}
	tr := s.seedTransitions()
	if !slices.Equal(tr, restored.seedTransitions()) || mustHash(t, s) != mustHash(t, restored) || len(tr) != 2 ||
		tr[0].cause != "germination" || tr[0].source.Ordinal != 2 || tr[0].owner != s.plants.Records[1].ID ||
		tr[1].cause != "remap" || tr[1].source.Ordinal != 0 || tr[1].target.Ordinal != 1 || tr[1].count != 2 {
		t.Fatal("ordinal continuity", tr)
	}
	requireRestores(t, s, "split")
}

func TestW4SeedsWind(t *testing.T) {
	farther := false
	for seed := range uint64(100) {
		calm := seedFlight(NewRand(seed), 16, 0)
		windy := seedFlight(NewRand(seed), 16, 1000)
		if calm.squared() < 1 || windy.squared() > 256 || windy.squared() < calm.squared() {
			t.Fatal(calm, windy)
		}
		farther = farther || windy.squared() > calm.squared()
	}
	if !farther {
		t.Fatal("no wind bias")
	}
}

func TestW4SeedsIndependentLimits(t *testing.T) {
	for _, limit := range []string{"cohorts", "patch"} {
		t.Run(limit, func(t *testing.T) {
			parent, bed := blockPos(4, 1, 5), blockPos(5, 1, 5)
			lots := []c.SeedLot{{Support: parent, Count: 4}}
			for i := range int64(16) {
				l := c.SeedLot{Support: bed, Count: 1, AgeMs: i}
				if limit == "patch" {
					l.Support = blockPos(5+i%4, 1, 5+i/4)
					l.Count = 64
					if i == 0 {
						l.Support.Y = 5
					}
				}
				lots = append(lots, l)
			}
			s := seedWorld(t)
			if limit == "patch" {
				writeCell(s, Cell{5, 5, 5}, bt.Dirt)
			}
			for i := range lots {
				lots[i].Species = s.bundle.manifest.Vegetation.Species[0].Slug
			}
			s.bundle.manifest.Vegetation.SeedLots = lots
			if err := s.initPlants(); err != nil {
				t.Fatal(err)
			}
			p := seedParent(t, s, parent)
			s.bundle.species[p.Species].DispersalRadius = 1
			for seed := uint64(1); ; seed++ {
				if seedFlight(NewRand(seed), 1, 0) == (seedOffset{x: 1}) {
					s.plants.RNG = NewRand(seed)
					break
				}
			}
			if err := s.disperse(p, 1); err != nil {
				t.Fatal(err)
			}
			if err := s.bankArrivals(); err != nil {
				t.Fatal(err)
			}
			tr := s.seedTransitions()
			if len(tr) != 1 || tr[0].cause != "capacity" || tr[0].target.Support != bed || len(s.plants.Lots) != 16 || s.plants.OnSiteSeedMass != 2 {
				t.Fatal(tr)
			}
			if err := s.checkPlantBalance(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestW4SeedsPopulationStall(t *testing.T) {
	s := seedWorld(t, c.SeedLot{Support: blockPos(5, 1, 5), Count: 2})
	pop := s.plants
	l := &pop.Lots[0]
	l.AgeMs = s.bundle.species[l.Species].stages["seed"].DurationMs
	l.SuitableMS = l.AgeMs
	s.sampleSeedBeds()
	// Only the global population count matters here. All occupied stems
	// are away from the target.
	pop.Records = make([]plantRecord, 32768)
	for i := range pop.Records {
		pop.Records[i] = plantRecord{Species: l.Species, Stage: "sprout", Support: blockPos(1, 1, 1)}
	}
	s.invalidateProjection()
	before, stock := pop.NextOrdinal, pop.pools
	s.Tick = l.Released + c.Tick(300000/s.StepMillis) // one whole interval after release
	if err := s.settleGrowth(300000, nil); err != nil {
		t.Fatal(err)
	}
	if len(pop.transitions) != 1 || pop.transitions[0].cause != "population_capacity" || len(pop.Lots) != 1 || pop.Lots[0].Count != 2 || pop.Lots[0].FirstOrdinal != 0 || pop.Lots[0].AgeMs != l.SuitableMS+300000 || pop.pools != stock || pop.NextOrdinal != before {
		t.Fatal("stalled recruitment spent stock or identity", pop.transitions)
	}
}

func TestW4LabSeedReachClippedFlight(t *testing.T) {
	m, cat := fieldTestInputs(t)
	cat.Assets = append(cat.Assets, c.AssetDefinition{AssetID: "flora.test", Footprint: c.GridFootprint{Width: 1, Depth: 1}})
	e := c.Entity{ID: "ent_test", Kind: c.EntityKindFlora, AssetID: "flora.test", Transform: c.Transform{Position: c.Vec3{X: -6.75, Y: 1, Z: 1.25}}, Growth: &c.Growth{Stage: "mature", Progress: .25}}
	seedTestPlants(t, &m, []c.Entity{e})
	sp := &m.Vegetation.Species[0]
	for i := range sp.Stages {
		sp.Stages[i].Width = 1
		sp.Stages[i].Depth = 1
	}
	// The direct diagonal hits a corner. Only a longer flight can
	// reach the neighbour and clip against the second wall.
	for _, radius := range []int64{2, 3} {
		sp.DispersalRadius = radius
		s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if y == 3 && z == 2 && (x == 3 || x == 5) {
				return bt.Stone
			}
			return fieldTestFill(x, y, z)
		}, nil, e)
		face := blockPos(4, 1, 2)
		if actual, ok := s.LabHabitat(4, 2, sp.Slug); !ok || actual != face {
			t.Fatal("bad habitat", actual, ok)
		}
		if got := s.LabSeedReach("ent_test", []c.BlockPos{face}); got != (radius == 3) {
			t.Errorf("radius %d: reach %v = %t", radius, face, got)
		}
	}
}

// A seed lot on frozen ground banks no suitable time and cannot germinate,
// even with a seed stage that admits 0 °C (vegetation law 4, settleGrowth).
// The lot is growthWorld's carrot on its dirt bed, moist and lit, with the
// seed stage's minimum lowered to 0 °C and its suitable time one interval
// short of the stage's duration, or already whole.
func TestFrozenBedHoldsSeeds(t *testing.T) {
	bed := Cell{2, 1, 2}
	for _, tc := range []struct {
		name       string
		winter     bool
		deciC      int64
		banked     bool // the lot already holds the stage's whole duration
		germinates bool
	}{
		{"frozen at 0 °C", true, 0, false, false},
		{"thawed at 1 °C", true, 10, false, true},
		{"0 °C without winter", false, 0, false, true},
		{"frozen with the duration banked", true, 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := growthWorldWith(t, "annual", func(m *c.WorldManifest) {
				m.Climate.Winter.Enabled = tc.winter
				m.Blocks.Volume.Origin = winterOrigin
				st := &m.Vegetation.Species[0].Stages[0]
				if st.Stage != "seed" {
					t.Fatal("expected the seed stage first")
				}
				st.MinTemperatureDeciC = 0
			})
			l := &s.plants.Lots[0]
			start := s.bundle.species[l.Species].stages["seed"].DurationMs
			if !tc.banked {
				start -= dormancyStep(s)
			}
			l.SuitableMS = start
			z := &terrainPatch(t, s, bed).Zones[0]
			for i := range 3 {
				z.TempDeciC = tc.deciC
				seedInterval(t, s)
				if f, _ := s.FieldAt(bed); f.TempDeciC != tc.deciC || f.Frozen != (tc.winter && tc.deciC <= 0) || f.LightPermille < 180 {
					t.Fatalf("interval %d: %d deci-°C, frozen %t, light %d", i, f.TempDeciC, f.Frozen, f.LightPermille)
				}
			}
			if got := len(s.plants.Records) == 1; got != tc.germinates {
				t.Fatalf("germinated %t, lots %+v", got, s.plants.Lots)
			}
			if tc.germinates {
				return
			}
			if !tc.banked && s.plants.Lots[0].SuitableMS != start {
				t.Fatalf("frozen lot banked %d of %d ms", s.plants.Lots[0].SuitableMS, start)
			}
			// Banking is capped at the stage's duration, so a banked lot
			// shows nothing there. It sprouts on the first thawed
			// interval instead: only the frozen ground held it.
			if tc.banked {
				z.TempDeciC = 10
				seedInterval(t, s)
				if len(s.plants.Records) != 1 {
					t.Fatalf("the banked lot did not sprout on thawed ground: %+v", s.plants.Lots)
				}
			}
		})
	}
}

// TestSnowHoldsSeedsThroughTheSoilStep drives the frozen-seed rule through the
// kernel's soil and vegetation steps: the soil step melts, insulates and
// relaxes each zone before it samples the seed beds, and the vegetation step
// gates the frozen ones. Both worlds start with the lot's zone frozen at
// 0 °C, which the seed stage's lowered minimum admits, under clear, cold air
// (−2 °C), and the lot one interval short of sprouting. In the control the
// sun warms the bare zone above 0 °C and the seed sprouts. Under 30 mm of
// snow, which does not melt in that air, the snowpack holds the zone at
// 0 °C: only the frozen gate keeps the lot from sprouting, so it banks
// nothing and nothing germinates.
func TestSnowHoldsSeedsThroughTheSoilStep(t *testing.T) {
	bed := Cell{2, 1, 2}
	run := func(snow bool) (*State, bool) {
		s := growthWorldWith(t, "annual", func(m *c.WorldManifest) {
			m.Climate.Winter.Enabled = true
			m.Blocks.Volume.Origin = winterOrigin
			m.Vegetation.Species[0].Stages[0].MinTemperatureDeciC = 0
		})
		holdAir(s, -20)
		terrainPatch(t, s, bed).Zones[0].TempDeciC = 0
		l := &s.plants.Lots[0]
		start := s.bundle.species[l.Species].stages["seed"].DurationMs - dormancyStep(s)
		l.SuitableMS = start
		if snow {
			i, _ := s.fields.patchIndex(s.bundle.fields.patchKey(bed.X, bed.Z))
			restSnow(s, []int{i}, 30*columnMLPerMM)
		}
		step := scheduledSteps(t, s, SoilSystem{}, VegetationSystem{})
		thawed := false
		for i := 0; i < 72 && len(s.plants.Records) == 0; i++ {
			for range (SoilSystem{}).Cadence(s) {
				step()
			}
			if err := s.CheckFieldBalances(); err != nil {
				t.Fatal(err)
			}
			f, _ := s.FieldAt(bed)
			thawed = thawed || !f.Frozen
			if snow && (!f.Frozen || f.TempDeciC != 0 || snowOn(s, bed) != 30*columnMLPerMM) {
				t.Fatalf("interval %d under snow: %d deci-°C, frozen %t, snow %d mL", i, f.TempDeciC, f.Frozen, snowOn(s, bed))
			}
		}
		if snow && (len(s.plants.Lots) != 1 || s.plants.Lots[0].SuitableMS != start) {
			t.Fatalf("the lot under snow banked time: %+v", s.plants.Lots)
		}
		return s, thawed
	}
	if s, _ := run(true); len(s.plants.Records) != 0 {
		t.Fatalf("%d plants germinated under snow", len(s.plants.Records))
	}
	if s, thawed := run(false); !thawed || len(s.plants.Records) != 1 {
		t.Fatalf("control: thawed %t, plants %d", thawed, len(s.plants.Records))
	}
}
