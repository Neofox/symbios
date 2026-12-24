package world

import (
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// animalSystems is the part of the schedule an animal depends on.
func animalKernel(t testing.TB, s *State) func() StepOutput {
	t.Helper()
	k, err := NewKernel(s, []System{ResourceSystem{}, AnimalSystem{}, ActionSystem{}})
	if err != nil {
		t.Fatal(err)
	}
	return func() StepOutput {
		out, err := k.Step(s)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
}

func animalsOf(s *State, species c.Slug) (out []*c.Entity) {
	s.Each(func(e *c.Entity) {
		if e.Animal != nil && e.Animal.Species == species {
			out = append(out, e)
		}
	})
	return out
}

// at sets the tick to the given hour of the first day, when nothing else runs.
func at(s *State, hour float64) {
	s.Tick = c.Tick(math.Mod(hour/24-s.Clock.StartTimeOfDay+1, 1) * float64(s.Clock.DayLengthMillis) / float64(s.StepMillis))
}

// TestAnimalsKeepToGoodGround: over a whole day every animal stands on dry,
// open ground, moves no faster than its species, keeps near its home, shares
// its block with no other animal, and does each thing it can do.
func TestAnimalsKeepToGoodGround(t *testing.T) {
	for life := range uint64(4) {
		t.Run(strconv.FormatUint(life, 10), func(t *testing.T) {
			t.Parallel()
			s := islandState(t)
			// The installed streams, then three other lives.
			for i := range s.animals {
				if life > 0 {
					s.animals[i].RNG = NewRand(life<<32 + uint64(i))
				}
			}
			keepToGoodGround(t, s)
		})
	}
}

func keepToGoodGround(t *testing.T, s *State) {
	t.Helper()
	step := animalKernel(t, s)
	creature := s.Entity("ent_000001").Transform.Position
	was := map[c.EntityID]c.Vec3{}
	did, eggs := map[c.Slug]map[c.AnimalMode]int{}, 0
	for range 432000 {
		if out := step(); len(out.Events) != 0 {
			if p := out.Events[0].Payload.EntityCreatedEvent; p != nil && p.AssetID == "curio.egg" {
				eggs++
			} else {
				t.Fatalf("tick %d: an animal drafted %v", s.Tick, out.Events[0].Payload.Type())
			}
		}
		taken := map[Cell]c.EntityID{}
		for _, m := range s.animals {
			e := s.entities[m.ID]
			sp := s.bundle.animals[e.Animal.Species]
			p := e.Transform.Position
			if did[sp.Slug] == nil {
				did[sp.Slug] = map[c.AnimalMode]int{}
			}
			did[sp.Slug][e.Animal.Mode]++
			cell, ok := cellAt(s.volume, p)
			if other, dup := taken[cell]; dup {
				t.Fatalf("tick %d: %s and %s share %v", s.Tick, e.ID, other, cell)
			}
			taken[cell] = e.ID
			for _, other := range s.animals {
				if q := s.entities[other.ID].Transform.Position; e.Animal.Mode == c.AnimalModeWalk && other.ID != e.ID && apart2(p, q) < 1.1*1.1 && apart2(p, q) < apart2(was[e.ID], was[other.ID])-1e-9 {
					t.Fatalf("tick %d: %s walks into %s", s.Tick, e.ID, other.ID)
				}
			}
			if old, seen := was[e.ID]; seen && old != p {
				speed := sp.WalkMetersPerSecond
				if e.Animal.Mode == c.AnimalModeFlee || e.Animal.Mode == c.AnimalModeWatch {
					speed = sp.FleeMetersPerSecond
				}
				if d := math.Hypot(p.X-old.X, p.Z-old.Z); d > speed/10+1e-9 {
					t.Fatalf("tick %d: %s moved %.3f m in a tick, %v", s.Tick, e.ID, d, e.Animal.Mode)
				}
				if h := (herd{s: s}); !ok || !h.nav().Standable(cell) || !h.fair(cell) {
					t.Fatalf("tick %d: %s stands badly at %v", s.Tick, e.ID, cell)
				}
			}
			was[e.ID] = p
			if away := math.Hypot(p.X-m.Home.X, p.Z-m.Home.Z); away > 3*sp.HomeRadiusMeters {
				t.Fatalf("tick %d: %s is %.1f m from home", s.Tick, e.ID, away)
			}
		}
	}
	for species, modes := range did {
		t.Logf("%s: %v", species, modes)
		for _, mode := range []c.AnimalMode{c.AnimalModeGraze, c.AnimalModeWalk, c.AnimalModeSleep} {
			if modes[mode] == 0 {
				t.Errorf("%s never %ss", species, mode)
			}
		}
	}
	// Nobody picks the eggs up, so the hens stop when enough of them lie about.
	if eggs < 2 || eggs > 6 {
		t.Errorf("%d eggs in a day", eggs)
	}
	// Sheep are out all day; rabbits lie down for the middle of it.
	if did["animal.sheep"][c.AnimalModeRest] != 0 || did["animal.rabbit"][c.AnimalModeRest] == 0 {
		t.Error("wrong animals rest by day")
	}
	if s.Entity("ent_000001").Transform.Position != creature {
		t.Error("an animal moved the creature")
	}
}

// TestAnimalsChangeNothingElse: the island with animals and the one without
// them have the same weather, water, soil, plants and creature. Six hours by
// default. SYMBIOS_ANIMAL_DAYS=10 makes it ten days.
func TestAnimalsChangeNothingElse(t *testing.T) {
	days := 0.25
	if v := os.Getenv("SYMBIOS_ANIMAL_DAYS"); v != "" {
		var err error
		if days, err = strconv.ParseFloat(v, 64); err != nil {
			t.Fatal(err)
		}
	}
	full := islandState(t)
	bare := withoutAnimals(full)
	kernels := [2]*Kernel{}
	for i, s := range []*State{full, bare} {
		k, err := NewKernel(s, productionTestSystems())
		if err != nil {
			t.Fatal(err)
		}
		kernels[i] = k
	}
	quarter := int(full.Clock.DayLengthMillis / full.StepMillis / 4)
	for n := 1; n <= int(4*days); n++ {
		var group [2]error
		done := make(chan struct{})
		for i, s := range []*State{full, bare} {
			go func() {
				for range quarter {
					if _, group[i] = kernels[i].Step(s); group[i] != nil {
						break
					}
				}
				done <- struct{}{}
			}()
		}
		<-done
		<-done
		if group[0] != nil || group[1] != nil {
			t.Fatal(group)
		}
		// The dog comes ashore on both.
		if mustHash(t, withoutAnimals(full)) != mustHash(t, withoutAnimals(bare)) {
			t.Fatalf("animals changed the island by quarter day %d", n)
		}
	}
	t.Logf("%d ticks, %d animals: the rest of the world is the same", full.Tick, len(full.animals))
}

// TestAnimalsRepeatAndRestore: the same world gives the same day, a clone
// leaves its original alone, and a restored checkpoint goes on alike.
func TestAnimalsRepeatAndRestore(t *testing.T) {
	a, b := islandState(t), islandState(t)
	stepA, stepB := animalKernel(t, a), animalKernel(t, b)
	for range 3000 {
		stepA()
	}
	before := mustHash(t, a)
	clone := a.Clone()
	stepClone := animalKernel(t, clone)
	for range 500 {
		stepClone()
	}
	if mustHash(t, a) != before {
		t.Fatal("stepping a clone changed its original")
	}
	raw, err := a.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(raw, a.bundle)
	if err != nil {
		t.Fatal(err)
	}
	stepR := animalKernel(t, r)
	for range 500 {
		stepR()
	}
	for range 3500 {
		stepB()
	}
	if want := mustHash(t, b); mustHash(t, clone) != want || mustHash(t, r) != want {
		t.Fatal("a clone or a restored world lived another day")
	}
	for _, broken := range [][]animalMind{nil, a.animals[1:], append(slices.Clone(a.animals), a.animals[0])} {
		if err := r.restoreAnimals(broken); err == nil {
			t.Errorf("restored %d minds for %d animals", len(broken), len(a.animals))
		}
	}
}

// TestAnimalStreamsAreTheirOwn: one animal less changes no other's day, as
// long as they do not meet.
func TestAnimalStreamsAreTheirOwn(t *testing.T) {
	a, b := islandState(t), islandState(t)
	for _, e := range animalsOf(b, "animal.rabbit") {
		b.Remove(e.ID)
	}
	stepA, stepB := animalKernel(t, a), animalKernel(t, b)
	for range 6000 {
		stepA()
		stepB()
	}
	for _, e := range animalsOf(b, "animal.sheep") {
		if a.Entity(e.ID).Transform != e.Transform {
			t.Fatalf("%s took another way", e.ID)
		}
	}
}

// approach puts the creature `meters` south of animal e and lets it walk.
func approach(s *State, e *c.Entity, meters float64) *c.Entity {
	creature := s.Entity("ent_000001")
	creature.Transform.Position = c.Vec3{X: e.Transform.Position.X, Y: e.Transform.Position.Y, Z: e.Transform.Position.Z + meters}
	return creature
}

func TestRabbitsFleeAndSheepDoNot(t *testing.T) {
	distance := func(a, b *c.Entity) float64 { return math.Sqrt(dist2(a.Transform.Position, b.Transform.Position)) }
	s := islandState(t)
	rabbit, sheep := animalsOf(s, "animal.rabbit")[0], animalsOf(s, "animal.sheep")[0]
	step := animalKernel(t, s)
	creature := approach(s, rabbit, 4)
	step()
	if rabbit.Animal.Mode != c.AnimalModeFlee {
		t.Fatalf("a rabbit 4 m away does %s", rabbit.Animal.Mode)
	}
	for range 60 {
		step()
	}
	if d := distance(creature, rabbit); d < 6 {
		t.Errorf("after six seconds the rabbit is %.1f m away", d)
	}

	creature = approach(s, sheep, 1.5)
	opened := sheep.Transform.Position
	for range 1200 {
		step()
	}
	if sheep.Transform.Position != opened {
		t.Error("a sheep left with the creature 1.5 m away")
	}
	approach(s, sheep, 0.5)
	for range 40 {
		step()
	}
	if d := distance(creature, sheep); d < 0.9 {
		t.Errorf("the sheep did not step aside: %.2f m", d)
	}
}

// TestSheepWatchesAWalker: a creature that walks past turns its head, and
// one that walks by a sleeping sheep farther off does not wake it.
func TestSheepWatchesAWalker(t *testing.T) {
	s := islandState(t)
	sheep := animalsOf(s, "animal.sheep")[0]
	step := animalKernel(t, s)
	creature := approach(s, sheep, 3)
	step()
	if sheep.Animal.Mode == c.AnimalModeWatch {
		t.Fatal("a sheep watches a creature that stands")
	}
	creature.Activity = &c.Activity{CommandID: "cmd_walk0001", Kind: c.ActionKindMoveTo, Phase: c.ActionPhaseApproach}
	step()
	if sheep.Animal.Mode != c.AnimalModeWatch || math.Abs(sheep.Transform.Yaw) > 1e-9 {
		t.Fatalf("a sheep passed at 3 m does %s, yaw %.2f", sheep.Animal.Mode, sheep.Transform.Yaw)
	}
	sheep.Animal.Mode = c.AnimalModeSleep
	i, _ := s.animalIndex(sheep.ID)
	s.animals[i].Until = s.Tick + 100
	step()
	if sheep.Animal.Mode != c.AnimalModeSleep {
		t.Fatalf("a sheep passed at 3 m in its sleep does %s", sheep.Animal.Mode)
	}
}

// TestShearing: gather takes wool with a knife and only with one, one at a
// time, the sheep stands still for it, and the wool grows back.
func TestShearing(t *testing.T) {
	s := islandState(t)
	step := animalKernel(t, s)
	sheep := animalsOf(s, "animal.sheep")[0]
	creature := approach(s, sheep, 1.5)
	var knife *c.Slug
	shear := func(id c.CommandID) *c.ActionOutcome {
		cmd := commandFor(s, string(id), creature.ID, c.ActionParams{GatherParams: &c.GatherParams{TargetEntityID: &sheep.ID, ToolItemType: knife, MaxQuantity: new(int64(1))}})
		s.SubmitAction(cmd, &StepOutput{})
		for i := range 80 {
			step()
			if i == 0 && len(s.actions) == 1 {
				approach(s, sheep, 0.6) // near enough to be fled from
			}
			if i == 20 && len(s.actions) == 1 {
				requireRestores(t, s, "halfway through a cut")
			}
			if i == 35 {
				approach(s, sheep, 1.5)
			}
			if sheep.Animal.Mode == c.AnimalModeWalk || sheep.Animal.Mode == c.AnimalModeFlee {
				t.Fatal("the sheep walked off")
			}
		}
		return &s.Commands.record(id).Outcome
	}
	if got := shear("cmd_shear0001"); got.Status != c.ActionStatusRejected || *got.ReasonCode != c.ActionReasonCodeNotGatherable {
		t.Fatalf("shorn without a knife: %s %v", got.Status, got.ReasonCode)
	}
	knife = new(c.Slug("tool.knife"))
	creature.Inventory.Items = append(creature.Inventory.Items, stack(*knife, 1))
	seen := mustObserve(t, s, creature.ID).VisibleEntities[0]
	if seen.EntityID != sheep.ID || seen.Gatherable == nil || !*seen.Gatherable || seen.Animal == nil || seen.Animal.Species != "animal.sheep" || seen.Resource.ResourceType != "material.wool" {
		t.Fatalf("the creature sees %+v", seen)
	}
	for i, id := range []c.CommandID{"cmd_shear0002", "cmd_shear0003", "cmd_shear0004"} {
		if got := shear(id); got.Status != c.ActionStatusCompleted {
			t.Fatalf("%s: %s %v", id, got.Status, *got.ReasonCode)
		}
		if n := sheep.Resource.Quantity; n != int64(2-i) || itemCount(creature.Inventory, "material.wool") != int64(i+1) {
			t.Fatalf("after %d cuts the sheep has %d wool", i+1, n)
		}
	}
	if got := shear("cmd_shear0005"); got.Status == c.ActionStatusCompleted {
		t.Fatal("sheared a bare sheep")
	}
	// 0.063 an hour: one piece in just under 16 hours, 571,429 ticks.
	r, _ := s.resourceIndex(sheep.ID)
	s.resources[r].Carry = resourceUnit - 1
	if step(); sheep.Resource.Quantity != 1 {
		t.Fatalf("%d wool grown", sheep.Resource.Quantity)
	}
}

// TestAnimalLosesItsGround: a dug, walled, flooded or overgrown sheep finds
// the nearest place to stand at once, whatever it was doing, and nothing can
// be built into one.
func TestAnimalLosesItsGround(t *testing.T) {
	for name, lose := range map[string]func(*State, Cell){
		"flooded": func(s *State, p Cell) { s.volume.Set(p.X, p.Y, p.Z, bt.Water) },
		"walled":  func(s *State, p Cell) { writeCell(s, Cell{p.X, p.Y + 1, p.Z}, bt.Stone) },
		"overgrown": func(s *State, p Cell) {
			s.plants.mask = nil
			mask := *s.plantMask()
			mask.feet = maps.Clone(mask.feet)
			page := new(cellBits)
			page.mark(localCell(p))
			mask.feet[s.volume.ChunkOf(p.X, p.Y, p.Z)] = page
			s.plants.mask = &mask
		},
		"dug below a roof": func(s *State, p Cell) {
			writeCell(s, Cell{p.X, p.Y - 1, p.Z}, bt.Air)
			writeCell(s, Cell{p.X, p.Y + 6, p.Z}, bt.Stone)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := islandState(t)
			step := animalKernel(t, s)
			sheep := animalsOf(s, "animal.sheep")
			// Watching, as after a creature passed. Another sheep stands beside it.
			i, _ := s.animalIndex(sheep[0].ID)
			sheep[0].Animal.Mode, s.animals[i].Until = c.AnimalModeWatch, s.Tick+100
			feet, _ := cellAt(s.volume, sheep[0].Transform.Position)
			sheep[1].Transform.Position = blockNav(t, s).Centre(Cell{feet.X - 1, feet.Y, feet.Z})
			lose(s, feet)
			step()
			h := herd{s: s}
			now, _ := cellAt(s.volume, sheep[0].Transform.Position)
			if now == feet || !h.nav().Standable(now) || !h.fair(now) || h.taken(sheep[0].ID, now) || absInt(now.X-feet.X)+absInt(now.Z-feet.Z) > 2 {
				t.Errorf("went from %v to %v", feet, now)
			}
		})
	}
	// With nowhere to go it waits, and does not seem to run on.
	s := islandState(t)
	sheep := animalsOf(s, "animal.sheep")[0]
	feet, _ := cellAt(s.volume, sheep.Transform.Position)
	for dz := -animalSettleCells; dz <= animalSettleCells; dz++ {
		for dx := -animalSettleCells; dx <= animalSettleCells; dx++ {
			if top, ok := s.rainSurface(feet.X+dx, feet.Z+dz); ok {
				s.volume.Set(top.X, top.Y+1, top.Z, bt.Water)
			}
		}
	}
	i, _ := s.animalIndex(sheep.ID)
	sheep.Animal.Mode = c.AnimalModeFlee
	h := herd{s: s}
	h.live(&s.animals[i], nil)
	if sheep.Animal.Mode != c.AnimalModeWatch || s.animals[i].Lost != s.Tick+10 {
		t.Errorf("without ground a sheep does %s and looks again at %d", sheep.Animal.Mode, s.animals[i].Lost)
	}

	s = islandState(t)
	step := animalKernel(t, s)
	sheep = animalsOf(s, "animal.sheep")[0]
	feet, _ = cellAt(s.volume, sheep.Transform.Position)
	support := c.BlockPos{X: int64(feet.X), Y: int64(feet.Y - 1), Z: int64(feet.Z)}
	if s.wouldUnsupport(support, "") {
		t.Error("a sheep keeps the block under it from being dug")
	}
	if _, ok := s.sowingLot("seed.berry", support); !ok {
		t.Error("a sheep keeps a bed from being sown")
	}
	if s.checkObstacles(blockBox{min: feet, max: feet}, "", false, false) == "" {
		t.Error("a workbench can be put into a sheep")
	}
	if !s.reserveGrowth([]growthIntent{{owner: "scn_000005", box: blockBox{min: feet, max: feet}}})[0].allowed {
		t.Error("a sheep keeps a plant from growing")
	}
	if !s.placementBlocked(c.BlockPos{X: int64(feet.X), Y: int64(feet.Y), Z: int64(feet.Z)}, "") {
		t.Error("a block can be built into a sheep")
	}
	for depth := 1; depth <= 3; depth++ {
		writeCell(s, Cell{feet.X, feet.Y - depth, feet.Z}, 0)
	}
	step()
	now, _ := cellAt(s.volume, sheep.Transform.Position)
	if now == feet || !blockNav(t, s).Standable(now) || absInt(now.X-feet.X)+absInt(now.Z-feet.Z) > 1 {
		t.Errorf("a sheep over a hole went from %v to %v", feet, now)
	}
}

// TestFairGround: each thing an animal keeps off, alone.
func TestFairGround(t *testing.T) {
	for name, spoil := range map[string]func(*State, Cell){
		"":         func(*State, Cell) {},
		"a roof":   func(s *State, p Cell) { writeCell(s, Cell{p.X, p.Y + 6, p.Z}, bt.Stone) },
		"a puddle": func(s *State, p Cell) { s.volume.Set(p.X, p.Y, p.Z, bt.Water) },
		"a pond":   func(s *State, p Cell) { s.volume.Set(p.X, p.Y-1, p.Z, bt.Water) },
		"a ladder": func(s *State, p Cell) {
			for y := p.Y; y < p.Y+5; y++ {
				writeCell(s, Cell{p.X, y, p.Z - 1}, bt.Stone)
			}
			putWorkshopObject(t, s, s.NewEntityID(), ladderItem, p, 0)
		},
	} {
		s := islandState(t)
		feet, _ := cellAt(s.volume, animalsOf(s, "animal.sheep")[0].Transform.Position)
		p := Cell{feet.X - 2, feet.Y, feet.Z}
		spoil(s, p)
		if h := (herd{s: s}); h.fair(p) != (name == "") {
			t.Errorf("ground with %q: fair %t", name, h.fair(p))
		} else if _, ok := h.into(Cell{p.X + 1, p.Y, p.Z}, p.X, p.Z); ok != (name == "") {
			t.Errorf("ground with %q: walked onto %t", name, ok)
		}
	}
}

// TestAnimalStopsAtAnother: not even one that flees runs through another.
func TestAnimalStopsAtAnother(t *testing.T) {
	s := islandState(t)
	sheep := animalsOf(s, "animal.sheep")
	feet, _ := cellAt(s.volume, sheep[0].Transform.Position)
	n := blockNav(t, s)
	sheep[1].Transform.Position = n.Centre(Cell{feet.X - 2, feet.Y, feet.Z})
	i, _ := s.animalIndex(sheep[0].ID)
	sheep[0].Animal.Mode, s.animals[i].Goal = c.AnimalModeFlee, n.Centre(Cell{feet.X - 6, feet.Y, feet.Z})
	h := herd{s: s}
	for range 60 {
		over := h.walk(&s.animals[i], sheep[0], s.bundle.animals["animal.sheep"])
		if at, _ := cellAt(s.volume, sheep[0].Transform.Position); at.X <= feet.X-2 {
			t.Fatalf("ran into another sheep at %v", at)
		} else if over {
			return
		}
	}
	t.Fatal("still running")
}

// TestAnimalUnderARoof: from a place it should not be in, it walks out over any
// ground but water.
func TestAnimalUnderARoof(t *testing.T) {
	s := islandState(t)
	feet, _ := cellAt(s.volume, animalsOf(s, "animal.sheep")[0].Transform.Position)
	for x := feet.X - 2; x <= feet.X; x++ {
		writeCell(s, Cell{x, feet.Y + 6, feet.Z}, bt.Stone)
	}
	h := herd{s: s}
	if _, ok := h.into(feet, feet.X-1, feet.Z); !ok {
		t.Error("it stays under its roof")
	}
	s.volume.Set(feet.X-1, feet.Y, feet.Z, bt.Water)
	if _, ok := h.into(feet, feet.X-1, feet.Z); ok {
		t.Error("it walks into a puddle")
	}
}

// TestRabbitsKeepTheirDistance: chased for ten minutes, none goes farther than
// three times its range from home, none is cornered in the open, and none
// strolls to a creature that stands still.
func TestRabbitsKeepTheirDistance(t *testing.T) {
	for i := range 6 {
		s := islandState(t)
		step := animalKernel(t, s)
		rabbit := animalsOf(s, "animal.rabbit")[i]
		at, _ := s.animalIndex(rabbit.ID)
		creature := approach(s, rabbit, 5)
		held := 0
		for range 6000 {
			step()
			p, q := &creature.Transform.Position, rabbit.Transform.Position
			away := math.Sqrt(dist2(*p, q))
			if away > 1 { // it walks at 1.4 m/s, over anything
				p.X, p.Y, p.Z = p.X+(q.X-p.X)/away*0.14, q.Y, p.Z+(q.Z-p.Z)/away*0.14
			}
			if home := s.animals[at].Home; math.Hypot(q.X-home.X, q.Z-home.Z) > 24.8 {
				t.Fatalf("%s fled %.1f m from home", rabbit.ID, math.Hypot(q.X-home.X, q.Z-home.Z))
			}
			if held++; rabbit.Animal.Mode == c.AnimalModeFlee || away > 6 {
				held = 0
			}
			if held > 10 {
				t.Fatalf("%s stands still with the creature %.1f m away", rabbit.ID, away)
			}
		}
	}
	s := islandState(t)
	step := animalKernel(t, s)
	rabbit := animalsOf(s, "animal.rabbit")[0]
	creature := approach(s, rabbit, 9.5)
	for range 36000 {
		step()
		if i, _ := s.animalIndex(rabbit.ID); rabbit.Animal.Mode == c.AnimalModeWalk && dist2(s.animals[i].Goal, creature.Transform.Position) < 7*7 {
			t.Fatal("a rabbit strolls to the creature")
		}
	}
}

func TestAnimalsAreChecked(t *testing.T) {
	s := islandState(t)
	good := copyEntity(*animalsOf(s, "animal.rabbit")[0])
	for name, edit := range map[string]func(*c.Entity){
		"unknown species": func(e *c.Entity) { e.Animal.Species = "animal.wolf" },
		"another model":   func(e *c.Entity) { e.AssetID = "animal.sheep" },
		"no species":      func(e *c.Entity) { e.Animal = nil },
		"a pack":          func(e *c.Entity) { e.Inventory = &c.Inventory{Capacity: 1} },
		"another kind":    func(e *c.Entity) { e.Kind = c.EntityKindProp },
		"wool it can keep": func(e *c.Entity) {
			e.Resource = &c.ResourceNode{ResourceType: "material.wool", Quantity: 1, MaxQuantity: 1}
		},
	} {
		e := copyEntity(good)
		e.ID = "ent_000900"
		edit(&e)
		if err := s.Insert(e); err == nil {
			t.Errorf("%s: inserted", name)
		}
	}
	good.ID = "ent_000900"
	if err := s.Insert(good); err != nil || len(s.animals) != 16 || s.animals[15].ID != good.ID {
		t.Fatalf("a good rabbit: %v, %d animals", err, len(s.animals))
	}
	for name, edit := range map[string]func(*c.WorldManifest){
		"twice the same": func(m *c.WorldManifest) { m.Animals = append(m.Animals, m.Animals[0]) },
		"unknown model":  func(m *c.WorldManifest) { m.Animals[0].AssetID = "animal.wolf" },
		"a wide model":   func(m *c.WorldManifest) { m.Animals[0].AssetID = "creature.prototype" },
		"flees unseen":   func(m *c.WorldManifest) { m.Animals[0].FleeMeters = m.Animals[0].WatchMeters + 1 },
		"never awake":    func(m *c.WorldManifest) { m.Animals[0].SunFromDegrees = m.Animals[0].SunToDegrees + 1 },
	} {
		b := *s.bundle
		b.manifest.Animals = slices.Clone(s.bundle.manifest.Animals)
		edit(&b.manifest)
		if err := b.compileAnimals(); err == nil || !strings.Contains(err.Error(), "animal") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func BenchmarkAnimals(b *testing.B) {
	s := islandState(b)
	at(s, 9)
	var out StepOutput
	b.ReportAllocs()
	for b.Loop() {
		s.Tick++
		AnimalSystem{}.Step(s, &out)
	}
}
