package world

import (
	"cmp"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
)

// Animals law 3. An animal belongs to a species of the manifest and lives by
// the sun: it is awake while the sun stands between the species' two
// elevations, sleeps below them and rests above. Awake, it grazes and walks
// in straight lines to places near where it opened. It watches a creature
// that walks near it and flees one that comes too near.
//
// But for its eggs it changes nothing but itself. No plant, water, block or creature gives way
// to it, and it draws every choice from a stream of its own, so a world with
// animals has the same weather, soil and plants as one without. Law 2 adds
// animals that can be won over (tame.go), and law 3 some that lay eggs.

const (
	animalLegMeters   = 6.0 // the longest walk in one line
	animalSpaceMeters = 1.2 // between two animals, but for one that flees
	animalSettleCells = 16  // how far one looks for ground after losing its own
)

// animalMind is what an animal keeps to itself, one per animal in ID order.
type animalMind struct {
	ID    c.EntityID `json:"id"`
	Home  c.Vec3     `json:"home"`  // where it opened
	Goal  c.Vec3     `json:"goal"`  // where its walk or flight ends
	Until c.Tick     `json:"until"` // when it next chooses what to do
	Lost  c.Tick     `json:"lost"`  // when it looks for ground again, after finding none
	RNG   *Rand      `json:"rng"`
	Tame  *tameMind  `json:"tame,omitzero"` // of one that can be won over
	// Lays is when it next lays an egg, and Laid how many it ever laid.
	Lays c.Tick `json:"lays,omitzero"`
	Laid int64  `json:"laid,omitzero"`
}

func (m *animalMind) UnmarshalJSON(data []byte) error {
	type wire animalMind
	return decodeCompleteRecord(data, (*wire)(m), "animal")
}

// draw returns a number in [0, n). The stream is copied first, because a
// cloned state shares it.
func (m *animalMind) draw(n int) int {
	m.RNG = m.RNG.clone()
	return m.RNG.IntN(n)
}

func (b *Bundle) compileAnimals() error {
	b.animals = make(map[c.Slug]c.AnimalSpecies, len(b.manifest.Animals))
	for _, sp := range b.manifest.Animals {
		if _, err := c.Encode(sp); err != nil {
			return fmt.Errorf("world: animal species: %w", err)
		}
		asset, ok := b.assets[sp.AssetID]
		if _, dup := b.animals[sp.Slug]; dup || !ok || asset.blocks || asset.size != (c.GridFootprint{Width: 1, Depth: 1}) {
			return fmt.Errorf("world: animal species %s needs its own name and a model that blocks nothing on one block", sp.Slug)
		}
		if sp.FleeMeters > sp.WatchMeters || sp.SunFromDegrees > sp.SunToDegrees {
			return fmt.Errorf("world: animal species %s has its distances or sun elevations reversed", sp.Slug)
		}
		b.animals[sp.Slug] = sp
	}
	return nil
}

// checkTame looks up what animals like, fetch and bring, once the items are known.
func (b *Bundle) checkTame() error {
	for _, sp := range b.manifest.Animals {
		if t := sp.Tame; t != nil {
			for _, item := range slices.Concat(t.Likes, t.Fetches, t.Brings) {
				if _, ok := b.itemRule(item); !ok || item == waterItem {
					return fmt.Errorf("world: animal species %s is after the unknown item %s", sp.Slug, item)
				}
			}
		}
		if l := sp.Lays; l != nil {
			obj, ok := b.workshop.objects[l.ItemType]
			if !ok || obj.Slots != nil || b.assets[obj.AssetID].blocks || b.assets[obj.AssetID].size != (c.GridFootprint{Width: 1, Depth: 1}) {
				return fmt.Errorf("world: animal species %s cannot lay %s", sp.Slug, l.ItemType)
			}
		}
	}
	return nil
}

// checkAnimal refuses an animal of an unknown species, and one with anything
// that belongs to creatures, plants or objects.
func (b *Bundle) checkAnimal(e *c.Entity) error {
	if (e.Kind == c.EntityKindAnimal) != (e.Animal != nil) {
		return errors.New("an animal and only an animal has a species")
	}
	if e.Animal == nil {
		return nil
	}
	sp, ok := b.animals[e.Animal.Species]
	if !ok || e.AssetID != sp.AssetID || e.Creature != nil || e.Inventory != nil || e.Growth != nil || e.Construction != nil ||
		e.WaterBodyID != nil || e.PlacedItemType != nil || e.Job != nil || e.Activity != nil {
		return fmt.Errorf("invalid animal of species %s", e.Animal.Species)
	}
	if e.Animal.Name != nil && !nameable(*e.Animal.Name) || (sp.Tame != nil) != (e.Animal.Trust != nil) || sp.Tame == nil && (e.Animal.Carries != nil || e.Animal.After != nil) {
		return fmt.Errorf("invalid name, trust or load of an animal of species %s", e.Animal.Species)
	}
	return nil
}

func (s *State) animalIndex(id c.EntityID) (int, bool) {
	return slices.BinarySearchFunc(s.animals, id, func(m animalMind, id c.EntityID) int { return cmp.Compare(m.ID, id) })
}

// addAnimal gives animal e a mind of its own. Its stream depends on the
// world's seed and its ID alone, so one animal more changes no other.
func (s *State) addAnimal(e *c.Entity) {
	h := fnv.New64a()
	h.Write([]byte("animals.v1/" + string(e.ID)))
	at := e.Transform.Position
	i, _ := s.animalIndex(e.ID)
	m := animalMind{ID: e.ID, Home: at, Goal: at, RNG: NewRand(s.Seed ^ h.Sum64())}
	if s.bundle.animals[e.Animal.Species].Tame != nil {
		m.Tame = newTame()
	}
	s.animals = slices.Insert(s.animals, i, m)
}

func (s *State) restoreAnimals(saved []animalMind) error {
	i := 0
	for _, id := range s.order {
		if s.entities[id].Kind != c.EntityKindAnimal {
			continue
		}
		if i >= len(saved) || saved[i].ID != id || saved[i].RNG == nil || saved[i].Until < 0 || saved[i].Lost < 0 || saved[i].Lays < 0 || saved[i].Laid < 0 || s.bundle.animals[s.entities[id].Animal.Species].Lays == nil && (saved[i].Lays != 0 || saved[i].Laid != 0) {
			return fmt.Errorf("world: checkpoint requires the state of animal %s", id)
		}
		body, t := s.entities[id].Animal, saved[i].Tame
		if (t != nil) != (s.bundle.animals[body.Species].Tame != nil) || t != nil && (!t.valid() || body.Trust == nil || *body.Trust != t.stage()) {
			return fmt.Errorf("world: checkpoint has an invalid state of animal %s", id)
		}
		i++
	}
	if saved == nil || i != len(saved) {
		return errors.New("world: checkpoint has the state of an animal it lacks")
	}
	s.animals = saved
	return nil
}

// AnimalSystem lets every animal live one tick, before the actions.
type AnimalSystem struct{}

func (AnimalSystem) Name() string       { return "animals" }
func (AnimalSystem) Cadence(*State) int { return 1 }
func (AnimalSystem) Dirty(*State) []int { return nil }
func (AnimalSystem) Spec() SystemSpec {
	return SystemSpec{Version: 3, After: []string{"liquids", "vegetation", "resources", "workshop"},
		Reads:  []Facet{FacetEntities, FacetActions, FacetCommands, FacetBlocks, FacetLiquids, FacetScenery, FacetFields, FacetVegetation},
		Writes: []Facet{FacetEntities}, Emits: []string{"animal_deed", "inventory_changed", "entity_created"}}
}

func (AnimalSystem) Step(s *State, out *StepOutput) {
	if len(s.animals) == 0 {
		return
	}
	h := herd{s: s}
	for _, id := range s.order {
		if e := s.entities[id]; e.Creature != nil {
			h.creatures = append(h.creatures, e)
		}
	}
	for i := range s.animals {
		h.live(&s.animals[i], out)
	}
	if h.err != nil {
		out.Err = fmt.Errorf("world: animals: %w", h.err)
	}
}

// herd is one tick of all animals.
type herd struct {
	s         *State
	creatures []*c.Entity
	ground    *Navigation // the creature's own rule for ground, built when first asked for
	err       error
}

func (h *herd) nav() *Navigation {
	if h.ground == nil && h.err == nil {
		h.ground, h.err = h.s.Navigation()
	}
	return h.ground
}

func (h *herd) live(m *animalMind, out *StepOutput) {
	e := h.s.entities[m.ID]
	sp := h.s.bundle.animals[e.Animal.Species]
	if !h.supported(e) {
		h.settle(m, e)
		return
	}
	if m.Tame != nil {
		h.tame(m, e, sp, out)
		return
	}
	near, away := h.nearest(e)
	if e.Animal.Mode == c.AnimalModeSleep {
		away *= 2 // asleep, it notices at half the distance
	}
	moving := e.Animal.Mode == c.AnimalModeWalk || e.Animal.Mode == c.AnimalModeFlee
	switch {
	case h.shorn(m.ID):
		if moving {
			h.stay(m, e, c.AnimalModeWatch, 10)
		}
	case away < sp.FleeMeters && e.Animal.Mode != c.AnimalModeFlee:
		h.flee(m, e, sp, near)
	case away < sp.WatchMeters && near.Activity != nil && near.Activity.Kind == c.ActionKindMoveTo && e.Animal.Mode != c.AnimalModeFlee:
		h.stay(m, e, c.AnimalModeWatch, 20)
		e.Transform.Yaw = math.Atan2(near.Transform.Position.X-e.Transform.Position.X, near.Transform.Position.Z-e.Transform.Position.Z)
	case moving:
		if !h.walk(m, e, sp) {
			return
		}
		if e.Animal.Mode == c.AnimalModeFlee {
			h.stay(m, e, c.AnimalModeWatch, 20+m.draw(20))
		} else {
			h.stay(m, e, c.AnimalModeGraze, 60+m.draw(140))
		}
	case h.s.Tick >= m.Until:
		h.choose(m, e, sp, away < sp.WatchMeters)
	}
	if sp.Lays != nil && e.Animal.Mode == c.AnimalModeGraze {
		h.lay(m, e, *sp.Lays, out)
	}
}

// lay lets it leave an egg where it stands, once in a while, unless enough of
// them lie about.
func (h *herd) lay(m *animalMind, e *c.Entity, l c.LayRules, out *StepOutput) {
	s, every := h.s, int(h.s.ticksFor(l.EveryMillis))
	if m.Lays == 0 {
		m.Lays = s.Tick + c.Tick(1+every/2+m.draw(every))
	}
	if s.Tick < m.Lays {
		return
	}
	m.Lays = s.Tick + s.ticksFor(60_000) // if there is no place it looks again soon
	lying := int64(0)
	for _, id := range s.order {
		if o := s.entities[id]; o.PlacedItemType != nil && *o.PlacedItemType == l.ItemType {
			lying++
		}
	}
	at, ok := cellAt(s.volume, e.Transform.Position)
	if lying >= l.Most || !ok {
		return
	}
	p := c.PlaceParams{ItemType: l.ItemType, Cell: posOf(at)}
	egg, box, why := s.bundle.placementShape(p)
	if why != "" || s.placementSpace(p, box, "") != "" {
		return
	}
	egg.ID = c.EntityID(fmt.Sprintf("ent_egg%s%05d", strings.TrimPrefix(string(m.ID), "ent_"), m.Laid+1))
	if s.Insert(egg) != nil {
		return
	}
	m.Laid, m.Lays = m.Laid+1, s.Tick+c.Tick(1+every/2+m.draw(every))
	out.Emit(EventDraft{SubjectIDs: []c.EntityID{egg.ID, m.ID}, Payload: c.WorldEventPayload{EntityCreatedEvent: &c.EntityCreatedEvent{EntityID: egg.ID, Kind: egg.Kind, AssetID: egg.AssetID, Transform: egg.Transform}}})
}

// supported is what an animal checks of its ground on every tick: that it can
// stand there, and dry, but for one that wades after a creature. The rest of Navigation.Standable, the boxes of
// objects, cannot change under it.
func (h *herd) supported(e *c.Entity) bool {
	p, ok := cellAt(h.s.volume, e.Transform.Position)
	if !ok {
		return false
	}
	i := h.s.volume.ChunkOf(p.X, p.Y, p.Z)
	page := h.s.index[i]
	return page != nil && page.feet.has(localCell(p)) && !h.s.plantMask().feet[i].has(localCell(p)) && (e.Animal.Trust != nil || h.s.volume.At(p.X, p.Y, p.Z) == 0)
}

// nearest is the closest creature and its distance.
func (h *herd) nearest(e *c.Entity) (*c.Entity, float64) {
	var near *c.Entity
	best := math.Inf(1)
	for _, other := range h.creatures {
		if d := dist2(e.Transform.Position, other.Transform.Position); d < best {
			near, best = other, d
		}
	}
	return near, math.Sqrt(best)
}

// shorn reports whether a creature is gathering from animal id. It stands
// still meanwhile.
func (h *herd) shorn(id c.EntityID) bool {
	return slices.ContainsFunc(h.s.actions, func(a activeAction) bool {
		if a.Kind != c.ActionKindGather {
			return false
		}
		target := h.s.Commands.record(a.CommandID).Command.Action.GatherParams.TargetEntityID
		return target != nil && *target == id
	})
}

func (h *herd) stay(m *animalMind, e *c.Entity, mode c.AnimalMode, ticks int) {
	e.Animal.Mode, m.Goal, m.Until = mode, e.Transform.Position, h.s.Tick+c.Tick(ticks)
}

// choose is what an animal does next when nothing disturbs it. With a
// creature close by it stays where it is, so one that comes for its wool
// does not have to follow it.
func (h *herd) choose(m *animalMind, e *c.Entity, sp c.AnimalSpecies, company bool) {
	sun := float64(h.s.CelestialAt(h.s.Tick).SunElevationMilliDegrees) / 1000
	switch {
	case sun < sp.SunFromDegrees:
		h.stay(m, e, c.AnimalModeSleep, 400+m.draw(400))
	case sun > sp.SunToDegrees:
		h.stay(m, e, c.AnimalModeRest, 400+m.draw(400))
	case !company && m.draw(2) == 0 && h.stroll(m, e, sp):
	default:
		h.stay(m, e, c.AnimalModeGraze, 60+m.draw(140))
	}
}

// stroll starts a walk to one of six places drawn around its home, the
// nearest six metres of the way there.
func (h *herd) stroll(m *animalMind, e *c.Entity, sp c.AnimalSpecies) bool {
	n := h.nav()
	if n == nil {
		return false
	}
	at := e.Transform.Position
	span := int(2*sp.HomeRadiusMeters) + 1
	for range 6 {
		dx, dz := float64(m.draw(span))-sp.HomeRadiusMeters, float64(m.draw(span))-sp.HomeRadiusMeters
		if float64(dx*dx)+float64(dz*dz) > sp.HomeRadiusMeters*sp.HomeRadiusMeters {
			continue
		}
		to := c.Vec3{X: m.Home.X + dx, Z: m.Home.Z + dz}
		if length := math.Hypot(to.X-at.X, to.Z-at.Z); length > animalLegMeters {
			to.X, to.Z = walkLerp(at.X, to.X, animalLegMeters/length), walkLerp(at.Z, to.Z, animalLegMeters/length)
		}
		if h.leg(m, e, to, true) && !h.nearCreature(m.Goal, sp.FleeMeters+1) {
			e.Animal.Mode = c.AnimalModeWalk
			return true
		}
	}
	m.Goal = at
	return false
}

func (h *herd) nearCreature(p c.Vec3, meters float64) bool {
	return slices.ContainsFunc(h.creatures, func(e *c.Entity) bool { return dist2(p, e.Transform.Position) < meters*meters })
}

// Sixteen directions, an eighth of a right angle and a half apart.
var animalHeadings = func() (out [16]c.Vec3) {
	const a, b, d = 0.3826834323650898, 0.7071067811865476, 0.9238795325112867
	for i, v := range [4][2]float64{{0, 1}, {a, d}, {b, b}, {d, a}} {
		x, z := v[0], v[1]
		for quarter := range 4 {
			out[4*quarter+i] = c.Vec3{X: x, Z: z}
			x, z = z, -x
		}
	}
	return out
}()

// flee runs from creature near along the clearest way that leads away from
// it, or past it when none does. A cornered animal stops and watches.
func (h *herd) flee(m *animalMind, e *c.Entity, sp c.AnimalSpecies, near *c.Entity) {
	n := h.nav()
	if n == nil {
		return
	}
	at, from := e.Transform.Position, near.Transform.Position
	away := func(v c.Vec3) float64 { return float64(v.X*(at.X-from.X)) + float64(v.Z*(at.Z-from.Z)) }
	ways := slices.Clone(animalHeadings[:])
	slices.SortStableFunc(ways, func(a, b c.Vec3) int { return cmp.Compare(away(b), away(a)) })
	// One of the two best ways, so it does not run the same line each time.
	if m.draw(2) == 1 {
		ways[0], ways[1] = ways[1], ways[0]
	}
	reach := min(animalLegMeters, max(1, sp.FleeMeters))
	for _, way := range ways {
		for _, length := range [2]float64{reach, reach / 2} {
			to := c.Vec3{X: at.X + float64(way.X*length), Z: at.Z + float64(way.Z*length)}
			if math.Hypot(to.X-m.Home.X, to.Z-m.Home.Z) < 3*sp.HomeRadiusMeters && h.leg(m, e, to, false) {
				e.Animal.Mode = c.AnimalModeFlee
				return
			}
		}
	}
	h.stay(m, e, c.AnimalModeWatch, 10)
}

// leg sets m's goal to the block under to when a straight line leads there
// over good ground and no other animal is or goes there. A roomy goal has
// no wall, drop or water beside it.
func (h *herd) leg(m *animalMind, e *c.Entity, to c.Vec3, roomy bool) bool {
	n := h.nav()
	spec := h.s.volume.Spec()
	at := e.Transform.Position
	cell, ok := n.CellAt(at)
	if !ok || !insideColumn(spec, to) {
		return false
	}
	column := cellFrom(spec, to)
	goal := n.Centre(Cell{column.X, cell.Y, column.Z})
	steps := int(math.Ceil(4 * math.Hypot(goal.X-at.X, goal.Z-at.Z)))
	if steps < 4 {
		return false
	}
	for i := 1; i <= steps; i++ {
		f := float64(i) / float64(steps)
		next := cellFrom(spec, c.Vec3{X: walkLerp(at.X, goal.X, f), Y: at.Y, Z: walkLerp(at.Z, goal.Z, f)})
		if cell, ok = h.into(cell, next.X, next.Z); !ok {
			return false
		}
	}
	if !h.fair(cell) {
		return false
	}
	if roomy {
		for _, dir := range cardinal {
			if p, ok := n.neighbour(cell, dir); !ok || !h.fair(p) {
				return false
			}
		}
	}
	goal.Y = n.ContactHeight(cell)
	for _, other := range h.s.animals {
		if other.ID == m.ID {
			continue
		}
		if apart2(goal, h.s.entities[other.ID].Transform.Position) < animalSpaceMeters*animalSpaceMeters || apart2(goal, other.Goal) < animalSpaceMeters*animalSpaceMeters {
			return false
		}
	}
	m.Goal = goal
	return true
}

// into is the cell an animal in cell a comes to in column x, z, the same one
// or one of the eight around it. It walks by the creature's step rule, never
// into water, and from fair ground only onto fair ground.
func (h *herd) into(a Cell, x, z int) (Cell, bool) {
	dx, dz := x-a.X, z-a.Z
	switch {
	case dx == 0 && dz == 0:
		return a, true
	case absInt(dx) > 1 || absInt(dz) > 1:
		return a, false
	case dx != 0 && dz != 0:
		side, ok := h.into(a, x, a.Z)
		if !ok {
			return a, false
		}
		return h.into(side, x, z)
	}
	b, ok := h.nav().neighbour(a, Cell{X: dx, Z: dz})
	return b, ok && h.s.volume.At(b.X, b.Y, b.Z) == 0 && (h.fair(b) || !h.fair(a))
}

// fair ground is dry, solid and under the open sky.
func (h *herd) fair(p Cell) bool {
	v := h.s.volume
	top, ok := h.s.rainSurface(p.X, p.Z)
	// Ice is a fluid's material too, so nothing walks onto a frozen pond.
	return ok && top.Y == p.Y-1 && v.At(p.X, p.Y, p.Z) == 0 && !h.nav().Ladder(p) &&
		v.Category(v.At(top.X, top.Y, top.Z)) != c.BlockCategoryFluid
}

// apart2 is the square of the distance between two animals on the map. On a
// slope they need as much room as on the flat.
func apart2(a, b c.Vec3) float64 { return float64((a.X-b.X)*(a.X-b.X)) + float64((a.Z-b.Z)*(a.Z-b.Z)) }

// crowded reports whether a step from at to next brings animal id too close
// to another one. Two that are too close already may part.
func (h *herd) crowded(id c.EntityID, at, next c.Vec3) bool {
	return slices.ContainsFunc(h.s.animals, func(m animalMind) bool {
		other := h.s.entities[m.ID].Transform.Position
		d := apart2(next, other)
		return m.ID != id && d < animalSpaceMeters*animalSpaceMeters && d < apart2(at, other)
	})
}

// walk moves an animal one tick toward its goal and reports whether its walk
// is over: it arrived, or the ground ahead changed, or another animal is there.
func (h *herd) walk(m *animalMind, e *c.Entity, sp c.AnimalSpecies) bool {
	speed := sp.WalkMetersPerSecond
	if e.Animal.Mode == c.AnimalModeFlee {
		speed = sp.FleeMetersPerSecond
	}
	at := e.Transform.Position
	dx, dz := m.Goal.X-at.X, m.Goal.Z-at.Z
	length := math.Hypot(dx, dz)
	travel := speed * float64(h.s.StepMillis) / 1000
	if length == 0 {
		return true
	}
	next := c.Vec3{X: m.Goal.X, Y: at.Y, Z: m.Goal.Z}
	if travel < length {
		next.X, next.Z = walkLerp(at.X, m.Goal.X, travel/length), walkLerp(at.Z, m.Goal.Z, travel/length)
	}
	if e.Animal.Mode == c.AnimalModeWalk && h.crowded(m.ID, at, next) {
		return true
	}
	from, _ := cellAt(h.s.volume, at)
	if to := cellFrom(h.s.volume.Spec(), next); to.X != from.X || to.Z != from.Z {
		if h.nav() == nil {
			return false
		}
		cell, ok := h.into(from, to.X, to.Z)
		if !ok || h.taken(m.ID, cell) {
			return true
		}
		next.Y = h.ground.ContactHeight(cell)
	}
	e.Transform.Position, e.Transform.Yaw = next, math.Atan2(dx, dz)
	return travel >= length
}

func (h *herd) taken(id c.EntityID, p Cell) bool {
	return slices.ContainsFunc(h.s.animals, func(m animalMind) bool {
		at, ok := cellAt(h.s.volume, h.s.entities[m.ID].Transform.Position)
		return m.ID != id && ok && at == p
	})
}

// settle puts an animal whose ground was dug away, flooded, frozen or
// overgrown on the nearest place to stand under the open sky. Without one it
// waits a second and looks again.
func (h *herd) settle(m *animalMind, e *c.Entity) {
	if h.s.Tick < m.Lost {
		return
	}
	n := h.nav()
	if n == nil {
		return
	}
	at := cellFrom(h.s.volume.Spec(), e.Transform.Position)
	var best Cell
	nearest := math.MaxInt
	for dz := -animalSettleCells; dz <= animalSettleCells; dz++ {
		for dx := -animalSettleCells; dx <= animalSettleCells; dx++ {
			x, z := at.X+dx, at.Z+dz
			if !h.s.volume.Inside(x, 0, z) {
				continue
			}
			top, ok := h.s.rainSurface(x, z)
			p := Cell{x, top.Y + 1, z}
			// A block down counts like a block aside.
			if d := dx*dx + dz*dz + (p.Y-at.Y)*(p.Y-at.Y); ok && d < nearest && n.Standable(p) && h.fair(p) && !h.taken(m.ID, p) {
				best, nearest = p, d
			}
		}
	}
	if nearest == math.MaxInt {
		m.Lost = h.s.Tick + 10
		h.stay(m, e, c.AnimalModeWatch, 10)
		return
	}
	e.Transform.Position = n.Centre(best)
	h.stay(m, e, c.AnimalModeWatch, 10)
}
