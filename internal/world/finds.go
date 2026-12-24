package world

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
)

// Finds law 1 (ADR 0034): about once in a while something small turns up where
// no creature is near: a shell on the beach, a feather in the meadow. It lies
// there as if somebody had put it down, so it is picked up as any object is.
// What nobody takes is gone after some days, when nobody is near.
//
// Law 2 (ADR 0036): a map is found once, and with it something appears where
// it leads. What is buried stays until somebody takes it. And some things come
// ashore only while a restored light burns.
//
// Law 3 (ADR 0037): a trading boat visits the beach.
// Every choice is drawn from a stream of its own.

const (
	findsUnseen = 24.0 // metres to the nearest creature, at least
	findTries   = 240  // places it looks at before it waits a minute
	seaIsClose  = 12   // blocks
)

// findState is what the system keeps. A world without rules for finds has none.
type findState struct {
	Next  c.Tick      `json:"next"`
	RNG   *Rand       `json:"rng"`
	Lying []lyingFind `json:"lying"` // in the order in which they came
	Count uint64      `json:"count"` // all that ever came
	// Strays are the animals that come ashore by themselves, by when each may.
	Strays []dueStray `json:"strays,omitzero"`
	// Maps are the maps that were found, by their place in the rules, ascending.
	Maps []int `json:"maps,omitzero"`
	// Boat is where the boat is, and what it wants (trade.go).
	Boat *boatState `json:"boat,omitzero"`
}

type dueStray struct {
	Species c.Slug `json:"species"`
	At      c.Tick `json:"at"`
	Came    bool   `json:"came"`
}

type lyingFind struct {
	ID    c.EntityID `json:"id"`
	Until c.Tick     `json:"until"`
}

// savedFinds holds one state, or none in a world without rules for finds.
type savedFinds struct {
	Finds []*findState `json:"finds"`
}

func (s *State) savedFinds() savedFinds {
	if s.finds == nil {
		return savedFinds{Finds: []*findState{}}
	}
	return savedFinds{Finds: []*findState{s.finds}}
}

func (f *findState) UnmarshalJSON(data []byte) error {
	type wire findState
	return decodeCompleteRecord(data, (*wire)(f), "finds")
}

func (b *Bundle) compileFinds() error {
	rules := b.manifest.Finds
	if rules == nil {
		return nil
	}
	for i, stray := range rules.Strays {
		if sp, ok := b.animals[stray.Species]; !ok || sp.Tame == nil || slices.ContainsFunc(rules.Strays[:i], func(o c.Stray) bool { return o.Species == stray.Species }) {
			return fmt.Errorf("world: the stray %s needs a species of its own that can be tamed", stray.Species)
		}
	}
	for _, h := range rules.Buried {
		obj, ok := b.workshop.objects[h.ItemType]
		if !ok || obj.Slots != nil || b.assets[obj.AssetID].blocks || b.assets[obj.AssetID].size != (c.GridFootprint{Width: 1, Depth: 1}) || workMillis(c.Work{Words: &h.Words}) == 0 {
			return fmt.Errorf("world: %s cannot be buried", h.ItemType)
		}
	}
	for _, k := range rules.Kinds {
		obj, ok := b.workshop.objects[k.ItemType]
		if !ok || obj.Slots != nil || b.assets[obj.AssetID].blocks || b.assets[obj.AssetID].size != (c.GridFootprint{Width: 1, Depth: 1}) {
			return fmt.Errorf("world: a find of %s needs a small object that blocks nothing and holds nothing", k.ItemType)
		}
		maps := k.Maps != nil && *k.Maps
		if (len(k.Words) > 0 || maps) && !slices.Contains(obj.Bears, c.WorkKindWords) {
			return fmt.Errorf("world: %s cannot bear words", k.ItemType)
		}
		if maps && (len(k.Words) > 0 || len(rules.Buried) == 0) {
			return fmt.Errorf("world: a map on %s needs something buried, and no other words", k.ItemType)
		}
		for _, w := range k.Words {
			if workMillis(c.Work{Words: &w}) == 0 {
				return fmt.Errorf("world: words on %s that cannot be read", k.ItemType)
			}
		}
		for _, ground := range k.Where {
			if !slices.ContainsFunc(b.manifest.Blocks.Materials, func(m c.BlockMaterial) bool { return m.Slug == ground }) {
				return fmt.Errorf("world: a find of %s lies on the unknown ground %s", k.ItemType, ground)
			}
		}
	}
	return b.compileTrade(rules)
}

func (s *State) initFinds() {
	if s.bundle.manifest.Finds == nil {
		return
	}
	h := fnv.New64a()
	h.Write([]byte("finds.v1"))
	s.finds = &findState{RNG: NewRand(s.Seed ^ h.Sum64()), Lying: []lyingFind{}}
}

func (s *State) restoreFinds(all savedFinds) error {
	if want := s.bundle.manifest.Finds != nil; all.Finds == nil || want != (len(all.Finds) == 1) || len(all.Finds) > 1 {
		return errors.New("world: checkpoint and manifest disagree on finds")
	} else if !want {
		return nil
	}
	saved := all.Finds[0]
	if saved == nil || saved.RNG == nil || saved.Lying == nil || saved.Next < 0 || int64(len(saved.Lying)) > s.bundle.manifest.Finds.Most {
		return errors.New("world: invalid finds in the checkpoint")
	}
	seen := map[c.EntityID]bool{}
	for _, l := range saved.Lying {
		if seen[l.ID] || l.Until <= 0 || saved.Boat != nil && l.ID == saved.Boat.ID {
			return fmt.Errorf("world: invalid find %s in the checkpoint", l.ID)
		}
		seen[l.ID] = true
	}
	for i, n := range saved.Maps {
		if n < 0 || n >= len(s.bundle.manifest.Finds.Buried) || i > 0 && saved.Maps[i-1] >= n {
			return errors.New("world: invalid maps in the checkpoint")
		}
	}
	if err := s.checkBoat(saved.Boat); err != nil {
		return err
	}
	s.finds = saved
	return nil
}

func (f *findState) clone() *findState {
	if f == nil {
		return nil
	}
	return &findState{Next: f.Next, RNG: f.RNG.clone(), Lying: slices.Clone(f.Lying), Count: f.Count, Strays: slices.Clone(f.Strays), Maps: slices.Clone(f.Maps), Boat: f.Boat.clone()}
}

// FindSystem lets things turn up and disappear, once a minute.
type FindSystem struct{}

func (FindSystem) Name() string         { return "finds" }
func (FindSystem) Cadence(s *State) int { return int(s.ticksFor(60_000)) }
func (FindSystem) Dirty(*State) []int   { return nil }
func (FindSystem) Spec() SystemSpec {
	return SystemSpec{Version: 3, After: []string{"liquids", "vegetation", "needs"},
		Reads:  []Facet{FacetEntities, FacetBlocks, FacetLiquids, FacetScenery, FacetFields, FacetVegetation},
		Writes: []Facet{FacetEntities}, Emits: []string{"entity_created", "entity_removed", "work_changed", "animal_deed"}}
}

func (f FindSystem) Step(s *State, out *StepOutput) {
	rules := s.bundle.manifest.Finds
	if rules == nil || int64(s.Tick)%int64(f.Cadence(s)) != 0 {
		return
	}
	s.finds = s.finds.clone()
	s.washAway(out)
	for _, stray := range rules.Strays {
		s.comesAshore(stray, out)
	}
	if rules.Trade != nil {
		s.trades(rules.Trade, out)
	}
	if s.Tick < s.finds.Next {
		return
	}
	s.finds.Next = s.Tick + s.ticksFor(60_000)
	if int64(len(s.finds.Lying)) >= rules.Most || !s.washAshore(rules, out) {
		return
	}
	every := int(s.ticksFor(rules.EveryMillis))
	s.finds.Next = s.Tick + c.Tick(every/2+s.finds.RNG.IntN(every+1)) // on average every
}

func (s *State) creatureWithin(p c.Vec3, meters float64) bool {
	return slices.ContainsFunc(s.order, func(id c.EntityID) bool {
		e := s.entities[id]
		return e.Creature != nil && dist2(p, e.Transform.Position) < meters*meters
	})
}

// washAway forgets what was taken, and removes what has lain there long enough.
func (s *State) washAway(out *StepOutput) {
	s.finds.Lying = slices.DeleteFunc(s.finds.Lying, func(l lyingFind) bool {
		e := s.entities[l.ID]
		if e == nil {
			return true
		}
		if s.Tick < l.Until || s.creatureWithin(e.Transform.Position, findsUnseen) || !s.Remove(l.ID) {
			return false
		}
		out.Emit(EventDraft{SubjectIDs: []c.EntityID{l.ID}, Payload: c.WorldEventPayload{EntityRemovedEvent: &c.EntityRemovedEvent{EntityID: l.ID, Reason: c.EntityRemovalReasonWashedAway}}})
		return true
	})
}

// findID is the next number of a find. They have numbers of their own: a script
// or a recording names what it places by the next free number of the world.
func (s *State) findID() c.EntityID {
	return c.EntityID(fmt.Sprintf("ent_find%06d", s.finds.Count+1))
}

// washAshore puts one new thing somewhere, or finds no place for it.
func (s *State) washAshore(rules *c.FindRules, out *StepOutput) bool {
	rng, all, lit := s.finds.RNG, 0, s.lit()
	kinds := slices.DeleteFunc(slices.Clone(rules.Kinds), func(k c.FindKind) bool {
		return k.ByLight != nil && *k.ByLight && !lit || k.Maps != nil && *k.Maps && len(s.finds.Maps) == len(rules.Buried)
	})
	if len(kinds) == 0 {
		return false
	}
	for _, k := range kinds {
		all += int(k.Weight)
	}
	n, kind := rng.IntN(all), kinds[0]
	for _, k := range kinds {
		if n -= int(k.Weight); n < 0 {
			kind = k
			break
		}
	}
	sx, _, sz := s.volume.Size()
	materials := s.volume.Materials()
	var hidden *c.Entity // what the map leads to
	leads := -1
	if kind.Maps != nil && *kind.Maps {
		if leads, hidden = s.hides(rules.Buried); hidden == nil {
			return false
		}
	}
	for range findTries {
		x, z, turn := rng.IntN(sx), rng.IntN(sz), rng.IntN(4)
		_, col := s.fieldColumn(x, z)
		if len(col) == 0 {
			continue
		}
		bed := col[len(col)-1].bed
		if !slices.Contains(kind.Where, materials[s.volume.At(bed.X, bed.Y, bed.Z)]) || kind.ByTheSea != nil && *kind.ByTheSea && !s.nearSea(bed) {
			continue
		}
		p := c.PlaceParams{ItemType: kind.ItemType, Cell: posOf(Cell{bed.X, bed.Y + 1, bed.Z}), Rotation: c.QuarterTurns(turn)}
		e, box, why := s.bundle.placementShape(p)
		if why != "" || s.creatureWithin(e.Transform.Position, findsUnseen) || s.placementSpace(p, box, "") != "" {
			continue
		}
		id := s.findID()
		e.ID = id
		if len(kind.Words) > 0 {
			e.Work = &c.Work{Words: new(kind.Words[rng.IntN(len(kind.Words))])}
		}
		if hidden != nil {
			e.Work = &c.Work{Words: new(rules.Buried[leads].Words)}
		}
		if s.Insert(e) != nil {
			continue
		}
		s.finds.Count++
		s.finds.Lying = append(s.finds.Lying, lyingFind{ID: id, Until: s.Tick + s.ticksFor(rules.StaysMillis)})
		out.Emit(EventDraft{SubjectIDs: []c.EntityID{id}, Payload: c.WorldEventPayload{EntityCreatedEvent: &c.EntityCreatedEvent{
			EntityID: id, Kind: e.Kind, AssetID: e.AssetID, Transform: e.Transform}}})
		if e.Work != nil {
			out.Emit(EventDraft{SubjectIDs: []c.EntityID{id}, Payload: c.WorldEventPayload{WorkChangedEvent: &c.WorkChangedEvent{EntityID: id, Work: *copyWork(e.Work)}}})
		}
		if hidden != nil {
			i, _ := slices.BinarySearch(s.finds.Maps, leads)
			s.finds.Maps = slices.Insert(s.finds.Maps, i, leads)
			if hidden.ID = s.findID(); s.Insert(*hidden) == nil {
				s.finds.Count++
				out.Emit(EventDraft{SubjectIDs: []c.EntityID{hidden.ID}, Payload: c.WorldEventPayload{EntityCreatedEvent: &c.EntityCreatedEvent{
					EntityID: hidden.ID, Kind: hidden.Kind, AssetID: hidden.AssetID, Transform: hidden.Transform}}})
			}
		}
		return true
	}
	return false
}

// hides picks a map that nobody has found, and a place on dry ground where
// what it leads to can lie, out of sight of any creature.
func (s *State) hides(buried []c.BuriedThing) (int, *c.Entity) {
	rng := s.finds.RNG
	open := []int{}
	for i := range buried {
		if !slices.Contains(s.finds.Maps, i) {
			open = append(open, i)
		}
	}
	n := open[rng.IntN(len(open))]
	h, spec := buried[n], s.volume.Spec()
	sx, _, sz := s.volume.Size()
	reach := h.WithinMeters / spec.BlockMeters
	cx, cz := (h.X-spec.Origin.X)/spec.BlockMeters, (h.Z-spec.Origin.Z)/spec.BlockMeters
	for range findTries {
		dx, dz, turn := (2*rng.Float64()-1)*reach, (2*rng.Float64()-1)*reach, rng.IntN(4)
		x, z := int(math.Floor(cx+dx)), int(math.Floor(cz+dz))
		if float64(dx*dx)+float64(dz*dz) > reach*reach || x < 0 || z < 0 || x >= sx || z >= sz {
			continue
		}
		_, col := s.fieldColumn(x, z)
		if len(col) == 0 {
			continue
		}
		bed := col[len(col)-1].bed
		p := c.PlaceParams{ItemType: h.ItemType, Cell: posOf(Cell{bed.X, bed.Y + 1, bed.Z}), Rotation: c.QuarterTurns(turn)}
		e, box, why := s.bundle.placementShape(p)
		if why != "" || s.volume.At(bed.X, bed.Y+1, bed.Z) != 0 || s.creatureWithin(e.Transform.Position, findsUnseen) || s.placementSpace(p, box, "") != "" {
			continue
		}
		return n, &e
	}
	return n, nil
}

// comesAshore lets an animal arrive, once, on a morning.
func (s *State) comesAshore(stray c.Stray, out *StepOutput) {
	f := s.finds
	i := slices.IndexFunc(f.Strays, func(d dueStray) bool { return d.Species == stray.Species })
	if i < 0 {
		f.Strays = append(f.Strays, dueStray{Species: stray.Species, At: s.Tick + s.ticksFor(stray.AfterMillis)})
		return
	}
	sky := s.CelestialAt(s.Tick)
	if d := f.Strays[i]; d.Came || s.Tick < d.At || sky.DayFraction > 0.4 || sky.SunElevationMilliDegrees < 2_000 {
		return
	}
	n, err := s.Navigation()
	if err != nil {
		out.Err = err
		return
	}
	sx, _, sz := s.volume.Size()
	materials := s.volume.Materials()
	sp := s.bundle.animals[stray.Species]
	for range findTries {
		x, z, turn := f.RNG.IntN(sx), f.RNG.IntN(sz), f.RNG.IntN(16)
		_, col := s.fieldColumn(x, z)
		if len(col) == 0 {
			continue
		}
		bed := col[len(col)-1].bed
		at := Cell{bed.X, bed.Y + 1, bed.Z}
		if !slices.Contains(stray.Where, materials[s.volume.At(bed.X, bed.Y, bed.Z)]) || stray.ByTheSea != nil && *stray.ByTheSea && !s.nearSea(bed) ||
			!n.Standable(at) || s.volume.At(at.X, at.Y, at.Z) != 0 || s.creatureWithin(n.Centre(at), findsUnseen) {
			continue
		}
		id := s.findID()
		way := animalHeadings[turn]
		strange := c.AnimalTrustStrange
		_, name, _ := strings.Cut(string(sp.Slug), ".")
		e := c.Entity{ID: id, Kind: c.EntityKindAnimal, AssetID: sp.AssetID, Label: &name, Transform: c.Transform{Position: n.Centre(at), Yaw: math.Atan2(way.X, way.Z)},
			Affordances: []c.ActionKind{c.ActionKindInspect, c.ActionKindHandleAnimal}, Animal: &c.AnimalBody{Species: sp.Slug, Mode: c.AnimalModeWatch, Trust: &strange}}
		if s.Insert(e) != nil {
			continue
		}
		f.Count, f.Strays[i].Came = f.Count+1, true
		out.Emit(EventDraft{SubjectIDs: []c.EntityID{id}, Payload: c.WorldEventPayload{EntityCreatedEvent: &c.EntityCreatedEvent{EntityID: id, Kind: e.Kind, AssetID: e.AssetID, Transform: e.Transform}}})
		s.deed(out, nil, c.AnimalDeedEvent{AnimalID: id, Deed: c.AnimalDeedCameAshore})
		return
	}
}

// nearSea reports whether the sea is close to a bed on the ground.
func (s *State) nearSea(at Cell) bool {
	x := s.liquids.index
	for d := 1; d <= seaIsClose; d++ {
		for _, w := range [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			if cx, cz := at.X+d*w[0], at.Z+d*w[1]; cx >= 0 && cz >= 0 && cx < x.sx && cz < x.sz {
				if _, b := x.top(cx, cz); b != 0 && x.kindOf(b) == c.WaterBodyKindSea {
					return true
				}
			}
		}
	}
	return false
}
