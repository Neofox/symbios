package world

import (
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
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
	s := islandState(t)
	step := animalKernel(t, s)
	creature := s.Entity("ent_000001").Transform.Position
	was := map[c.EntityID]c.Vec3{}
	did := map[c.Slug]map[c.AnimalMode]int{}
	for range 432000 {
		if out := step(); len(out.Events) != 0 {
			t.Fatalf("tick %d: an animal drafted %v", s.Tick, out.Events[0].Payload.Type())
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
				if q := s.entities[other.ID].Transform.Position; e.Animal.Mode == c.AnimalModeWalk && other.ID != e.ID && dist2(p, q) < 1.1*1.1 && dist2(p, q) < dist2(was[e.ID], was[other.ID])-1e-9 {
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
		if mustHash(t, withoutAnimals(full)) != mustHash(t, bare) {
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
			if i == 20 && len(s.actions) == 1 {
				requireRestores(t, s, "halfway through a cut")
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

// TestAnimalLosesItsGround: a dug, walled or flooded sheep finds the nearest
// place to stand, and nothing can be built into one.
func TestAnimalLosesItsGround(t *testing.T) {
	s := islandState(t)
	step := animalKernel(t, s)
	sheep := animalsOf(s, "animal.sheep")[0]
	feet, _ := cellAt(s.volume, sheep.Transform.Position)
	if !s.placementBlocked(c.BlockPos{X: int64(feet.X), Y: int64(feet.Y), Z: int64(feet.Z)}) {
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
	if err := s.Insert(good); err != nil || len(s.animals) != 12 || s.animals[11].ID != good.ID {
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
