package world

import (
	"math"
	"slices"

	c "symbios/generated/go/contracts"
)

// Animals that can be won over (ADR 0035). Such an animal remembers one thing
// that no other does: how it was treated. While it is strange it keeps its
// distance and runs when one comes too near. It takes food that is thrown to it
// when nobody stands beside it. Trust grows with food, calm, touch and play, and
// falls when it is chased, though never to nothing again. A friend comes along,
// lies down where the creature rests, and brings it things.
//
// It walks where a creature can walk, but for ladders, and it changes nothing
// but itself and the pack of the one it brings something.

const (
	mostTrust    = 1000
	usedToAt     = 300 // from here on it is used to a creature
	friendAt     = 650
	calmAlone    = 350 // and so far calm alone leads
	trustOfMeal  = 35  // the first in twenty minutes
	trustOfMore  = 6
	trustOfTouch = 20 // the first in ten minutes
	trustOfPlay  = 12 // the first in five minutes
	trustOfCalm  = 2  // a minute
	fearOfChase  = 15 // at most every ten seconds

	callWithin   = 40.0 // metres
	feedWithin   = 12.0
	throwWithin  = 14.0
	touchWithin  = 1.8
	thrownMeters = 7.0
	eatsAlone    = 3.5 // no nearer may one stand while it is strange and eats
	noticesDeed  = 25  // from farther off a creature does not learn what it did

	callMillis   = 1000
	feedMillis   = 1500
	strokeMillis = 3000
	throwMillis  = 1500
	nameMillis   = 1000
)

// errand is what an animal is about to do for or because of a creature.
type errand string

const (
	noErrand  errand = ""
	toMeal    errand = "meal" // to food that lies at Spot
	eating    errand = "eating"
	toStick   errand = "stick" // after what was thrown to Spot
	returning errand = "back"  // to Who, with what was thrown
	bringing  errand = "bring" // to Who, with something it found
	answering errand = "come"  // to Who, who called
	seeking   errand = "seek"  // off to Spot, where it finds Item to bring along
)

// tameMind is what an animal that can be tamed keeps to itself.
type tameMind struct {
	Trust  int64      `json:"trust"`
	Best   int64      `json:"best"` // the most it ever was
	Errand errand     `json:"errand"`
	Who    c.EntityID `json:"who"`
	Item   c.Slug     `json:"item"`
	Spot   c.Vec3     `json:"spot"`
	By     c.Tick     `json:"by"`    // when it gives the errand up
	Path   []c.Vec3   `json:"path"`  // where it goes, point by point
	Along  bool       `json:"along"` // it goes there to be with a creature
	Next   c.Tick     `json:"next"`  // when it may look for a way again
	// When it last ate, was stroked, played, was frightened, barked and brought
	// something, and since when it counts the calm.
	Fed     c.Tick `json:"fed"`
	Stroked c.Tick `json:"stroked"`
	Played  c.Tick `json:"played"`
	Chased  c.Tick `json:"chased"`
	Barked  c.Tick `json:"barked"`
	Brought c.Tick `json:"brought"`
	Calm    c.Tick `json:"calm"`
}

func newTame() *tameMind { return &tameMind{Path: []c.Vec3{}} }

func (t *tameMind) clone() *tameMind {
	if t == nil {
		return nil
	}
	out := *t // the path is only ever cut from the front or replaced
	return &out
}

func (t *tameMind) stage() c.AnimalTrust {
	switch {
	case t.Trust >= friendAt:
		return c.AnimalTrustFriend
	case t.Trust >= usedToAt:
		return c.AnimalTrustUsedToIt
	}
	return c.AnimalTrustStrange
}

func (t *tameMind) valid() bool {
	return t.Path != nil && t.Trust >= 0 && t.Trust <= t.Best && t.Best <= mostTrust && slices.Contains([]errand{noErrand, toMeal, eating, toStick, returning, bringing, answering, seeking}, t.Errand)
}

// keeps are the distances that it likes to keep, in metres: how near it comes by
// itself, and from where on it follows.
func (t *tameMind) keeps() (near, far float64) {
	switch t.stage() {
	case c.AnimalTrustFriend:
		return 1.6, 4.5
	case c.AnimalTrustUsedToIt:
		return 5, 9
	}
	return 11, 17
}

// flees is how near one may come before it runs.
func (t *tameMind) flees(sp c.AnimalSpecies) float64 {
	switch t.stage() {
	case c.AnimalTrustFriend:
		return 0
	case c.AnimalTrustUsedToIt:
		return 1.2
	}
	return sp.FleeMeters
}

func (s *State) deed(out *StepOutput, cause *c.ActionCommand, d c.AnimalDeedEvent) {
	if out == nil {
		return
	}
	e := EventDraft{SubjectIDs: []c.EntityID{d.AnimalID}, Payload: c.WorldEventPayload{AnimalDeedEvent: &d}}
	if d.CreatureID != nil {
		e.SubjectIDs = append(e.SubjectIDs, *d.CreatureID)
	}
	if cause != nil {
		e.ActorID, e.CorrelationID = &cause.CreatureID, new(c.CorrelationID(cause.CommandID))
	}
	out.Emit(e)
}

// trusts changes its trust, and tells when that makes a difference one can see.
func (s *State) trusts(m *animalMind, e *c.Entity, by int64, who c.EntityID, out *StepOutput) {
	t := m.Tame
	was := t.stage()
	low := t.Best / 3 // it does not forget all the good there was
	t.Trust = min(mostTrust, max(low, t.Trust+by))
	t.Best = max(t.Best, t.Trust)
	now := t.stage()
	e.Animal.Trust = &now
	if by > 0 && now != was {
		s.deed(out, nil, c.AnimalDeedEvent{AnimalID: m.ID, Deed: c.AnimalDeedGrewCloser, CreatureID: s.noticedBy(who, e), Trust: &now})
	}
}

// noticedBy is a creature that is near enough to see what an animal does, or
// nobody.
func (s *State) noticedBy(who c.EntityID, e *c.Entity) *c.EntityID {
	if at := s.entities[who]; at == nil || dist2(e.Transform.Position, at.Transform.Position) > noticesDeed*noticesDeed {
		return nil
	}
	return &who
}

// lateBy reports whether at least so many milliseconds have passed since a tick.
// Tick zero stands for never.
func (s *State) lateBy(at c.Tick, millis int64) bool {
	return at == 0 || s.Tick-at >= s.ticksFor(millis)
}

// calm reports whether a creature sits, lies, waits or does nothing.
func calm(e *c.Entity) bool {
	if e.Activity == nil {
		return true
	}
	switch e.Activity.Kind {
	case c.ActionKindRest, c.ActionKindSleep, c.ActionKindWait, c.ActionKindFish, c.ActionKindPlay, c.ActionKindInscribe:
		return true
	}
	return false
}

// walksUpTo reports whether a creature is on its way in the direction of an
// animal. One who walks away frightens nobody.
func walksUpTo(who, e *c.Entity) bool {
	if who.Activity == nil || who.Activity.Kind != c.ActionKindMoveTo {
		return false
	}
	dx, dz := e.Transform.Position.X-who.Transform.Position.X, e.Transform.Position.Z-who.Transform.Position.Z
	return float64(dx*math.Sin(who.Transform.Yaw))+float64(dz*math.Cos(who.Transform.Yaw)) > 0
}

// tame is one tick of an animal that can be won over.
func (h *herd) tame(m *animalMind, e *c.Entity, sp c.AnimalSpecies, out *StepOutput) {
	s, t := h.s, m.Tame
	near, away := h.nearest(e)
	m.Home = e.Transform.Position
	if near == nil {
		h.alone(m, e, sp)
		return
	}
	if s.lateBy(t.Calm, 60_000) {
		if t.Calm != 0 && calm(near) && away < 20 && s.lateBy(t.Chased, 60_000) && e.Animal.Mode != c.AnimalModeSleep {
			by := int64(trustOfCalm)
			if t.Trust >= calmAlone && t.stage() != c.AnimalTrustFriend {
				by = 0
			}
			s.trusts(m, e, by, near.ID, out)
		}
		t.Calm = max(1, s.Tick)
	}
	if e.Animal.Mode == c.AnimalModeFlee {
		if h.walk(m, e, sp) {
			h.stay(m, e, c.AnimalModeWatch, 30+m.draw(30))
		}
		return
	}
	if away < t.flees(sp) && walksUpTo(near, e) {
		if s.lateBy(t.Chased, 10_000) {
			s.trusts(m, e, -fearOfChase, near.ID, out)
		}
		t.Chased, t.Errand, t.Path = max(1, s.Tick), noErrand, []c.Vec3{}
		e.Animal.Carries, e.Animal.After = nil, nil
		h.flee(m, e, sp, near)
		return
	}
	if t.Errand != noErrand {
		h.runsErrand(m, e, sp, near, away, out)
		return
	}
	low, high := t.keeps()
	friend := t.stage() == c.AnimalTrustFriend
	if friend && calm(near) {
		low, high = 1.2, 2.6 // it lies down beside one who rests
	}
	switch {
	case len(t.Path) > 0:
		speed := sp.WalkMetersPerSecond
		if t.Along && (away > high+6 || e.Animal.Mode == c.AnimalModeRun) {
			speed = sp.Tame.RunMetersPerSecond
		}
		if t.Along && away > high && s.Tick >= t.Next { // the creature has gone on
			if h.route(m, e, near.Transform.Position, (low+high)/2) {
				t.Along = true
			}
			t.Next = s.Tick + s.ticksFor(1500)
			if away > 40 {
				t.Next = s.Tick + s.ticksFor(6000) // a long way is dear to look for
			}
		}
		// It stops as soon as it is near enough.
		if t.Along && away <= (low+high)/2 {
			t.Path = []c.Vec3{}
			h.stay(m, e, c.AnimalModeWatch, 10)
			return
		}
		h.goes(m, e, speed)
	case away > high && s.Tick >= t.Next && (friend || !h.dark(sp) || away > 60):
		if !h.route(m, e, near.Transform.Position, (low+high)/2) {
			t.Next = s.Tick + s.ticksFor(10_000) // there is no way just now
			h.stay(m, e, c.AnimalModeWatch, 50)
			return
		}
		t.Along, t.Next = true, s.Tick+s.ticksFor(1500)
	case s.Tick >= m.Until:
		h.idles(m, e, sp, near, away, out)
	}
}

func (h *herd) dark(sp c.AnimalSpecies) bool {
	return float64(h.s.CelestialAt(h.s.Tick).SunElevationMilliDegrees)/1000 < sp.SunFromDegrees
}

// alone is what it does when there is no creature: it lies down and waits.
func (h *herd) alone(m *animalMind, e *c.Entity, sp c.AnimalSpecies) {
	m.Tame.Path, m.Tame.Errand = []c.Vec3{}, noErrand
	if h.s.Tick >= m.Until {
		mode := c.AnimalModeRest
		if h.dark(sp) {
			mode = c.AnimalModeSleep
		}
		h.stay(m, e, mode, 600)
	}
}

// idles is what comes to its mind when nothing is the matter.
func (h *herd) idles(m *animalMind, e *c.Entity, sp c.AnimalSpecies, near *c.Entity, away float64, out *StepOutput) {
	s, t := h.s, m.Tame
	face := func() {
		e.Transform.Yaw = math.Atan2(near.Transform.Position.X-e.Transform.Position.X, near.Transform.Position.Z-e.Transform.Position.Z)
	}
	if h.dark(sp) || near.Creature.Asleep {
		h.stay(m, e, c.AnimalModeSleep, 300+m.draw(300))
		return
	}
	// A rabbit that comes too close is told so.
	if s.lateBy(t.Barked, 120_000) {
		for _, other := range s.animals {
			o := s.entities[other.ID]
			if other.Tame == nil && o.Animal.Species == "animal.rabbit" && dist2(o.Transform.Position, e.Transform.Position) < 64 {
				t.Barked = max(1, s.Tick)
				e.Transform.Yaw = math.Atan2(o.Transform.Position.X-e.Transform.Position.X, o.Transform.Position.Z-e.Transform.Position.Z)
				h.stay(m, e, c.AnimalModeWatch, 30)
				s.deed(out, nil, c.AnimalDeedEvent{AnimalID: m.ID, Deed: c.AnimalDeedBarked})
				return
			}
		}
	}
	friend := t.stage() == c.AnimalTrustFriend
	if friend && !calm(near) && len(sp.Tame.Brings) > 0 && s.lateBy(t.Brought, 90*60_000) && m.draw(4) == 0 {
		if at, ok := h.spotNear(m, e.Transform.Position, 8); ok && h.route(m, e, at, 0.3) {
			t.Errand, t.Who, t.Spot, t.By = seeking, near.ID, at, s.Tick+s.ticksFor(60_000)
			t.Item = sp.Tame.Brings[m.draw(len(sp.Tame.Brings))]
			return
		}
	}
	switch n := m.draw(10); {
	case friend && calm(near) && away < 4:
		h.stay(m, e, c.AnimalModeRest, 200+m.draw(300)) // it lies down with it
	case n < 5:
		face()
		h.stay(m, e, c.AnimalModeSit, 50+m.draw(80))
	case n < 8:
		if at, ok := h.spotNear(m, e.Transform.Position, 4); ok && h.keepsAway(at, near, t) && h.route(m, e, at, 0.3) {
			e.Animal.Mode = c.AnimalModeWalk
			t.Next = s.Tick + s.ticksFor(3000)
			return
		}
		h.stay(m, e, c.AnimalModeWatch, 40)
	default:
		face()
		h.stay(m, e, c.AnimalModeWatch, 30+m.draw(40))
	}
}

// keepsAway says whether a spot is at a distance that it likes.
func (h *herd) keepsAway(at c.Vec3, near *c.Entity, t *tameMind) bool {
	low, high := t.keeps()
	d := math.Sqrt(dist2(at, near.Transform.Position))
	return d >= low-1 && d <= high+1
}

// spotNear draws a place to stand within some metres of another.
func (h *herd) spotNear(m *animalMind, from c.Vec3, meters float64) (c.Vec3, bool) {
	n := h.nav()
	if n == nil {
		return c.Vec3{}, false
	}
	spec := h.s.volume.Spec()
	for range 8 {
		way := animalHeadings[m.draw(16)]
		length := meters * (0.5 + float64(m.draw(6))/10)
		to := c.Vec3{X: from.X + float64(way.X*length), Y: from.Y, Z: from.Z + float64(way.Z*length)}
		if p, ok := h.floor(cellFrom(spec, to)); ok && insideColumn(spec, to) {
			return n.Centre(p), true
		}
	}
	return c.Vec3{}, false
}

// floor is the place to stand in a column that is closest to a height, at most
// three blocks up or down.
func (h *herd) floor(p Cell) (Cell, bool) {
	for d := range 4 {
		for _, y := range [2]int{p.Y + d, p.Y - d} {
			if q := (Cell{p.X, y, p.Z}); h.s.volume.Inside(q.X, q.Y, q.Z) && h.nav().Standable(q) && !h.nav().Ladder(q) && h.s.volume.At(q.X, q.Y, q.Z) == 0 {
				return q, true
			}
		}
	}
	return Cell{}, false
}

// route plans a way to within some metres of a place. It takes no ladders.
func (h *herd) route(m *animalMind, e *c.Entity, to c.Vec3, within float64) bool {
	n := h.nav()
	if n == nil {
		return false
	}
	path, why := planWalk(n, e.Transform.Position, walkTarget{Position: to, MinX: to.X, MaxX: to.X, MinZ: to.Z, MaxZ: to.Z}, within)
	if why != "" || len(path) == 0 || slices.ContainsFunc(path, func(p c.Vec3) bool { q, ok := n.CellAt(p); return !ok || n.Ladder(q) }) {
		return false
	}
	m.Tame.Path, m.Tame.Along = path, false
	return true
}

// goes walks on along its path. It reports whether it is there, or cannot go on.
func (h *herd) goes(m *animalMind, e *c.Entity, metersPerSecond float64) bool {
	n, t := h.nav(), m.Tame
	if n == nil {
		return true
	}
	mode := c.AnimalModeWalk
	if metersPerSecond > 2 {
		mode = c.AnimalModeRun
	}
	e.Animal.Mode = mode
	pos, yaw, rest, _, blocked := advanceWalk(n, e.Transform.Position, e.Transform.Yaw, t.Path, metersPerSecond*float64(h.s.StepMillis)/1000)
	e.Transform.Position, e.Transform.Yaw = pos, yaw
	t.Path = append([]c.Vec3{}, rest...)
	if blocked {
		t.Path = []c.Vec3{}
	}
	if len(t.Path) == 0 {
		h.stay(m, e, c.AnimalModeWatch, 5+m.draw(10))
		return true
	}
	return false
}

// runsErrand goes on with what it is about to do.
func (h *herd) runsErrand(m *animalMind, e *c.Entity, sp c.AnimalSpecies, near *c.Entity, away float64, out *StepOutput) {
	s, t := h.s, m.Tame
	who := s.entities[t.Who]
	end := func() {
		t.Errand, t.Path, t.Item, e.Animal.Carries, e.Animal.After = noErrand, []c.Vec3{}, "", nil, nil
		h.stay(m, e, c.AnimalModeSit, 40+m.draw(40))
	}
	if s.Tick >= t.By || who == nil {
		end()
		return
	}
	switch t.Errand {
	case toMeal:
		// While it is strange it waits until nobody stands by.
		if t.stage() == c.AnimalTrustStrange && math.Sqrt(dist2(near.Transform.Position, t.Spot)) < eatsAlone {
			if e.Animal.Mode != c.AnimalModeWatch {
				h.stay(m, e, c.AnimalModeWatch, 10)
			}
			t.Path = []c.Vec3{}
			return
		}
		if len(t.Path) == 0 && dist2(e.Transform.Position, t.Spot) > 0.8 {
			if s.Tick >= t.Next && !h.route(m, e, t.Spot, 0.4) {
				t.Next = s.Tick + s.ticksFor(5000)
			}
			return
		}
		if len(t.Path) > 0 && !h.goes(m, e, sp.WalkMetersPerSecond*1.6) {
			return
		}
		if dist2(e.Transform.Position, t.Spot) <= 0.8 {
			t.Errand, t.Path = eating, []c.Vec3{}
			h.stay(m, e, c.AnimalModeEat, 40)
		}
	case eating:
		if s.Tick < m.Until {
			return
		}
		by := int64(trustOfMeal)
		if !s.lateBy(t.Fed, 20*60_000) {
			by = trustOfMore
		}
		t.Fed = max(1, s.Tick)
		item, whom := t.Item, t.Who
		s.deed(out, nil, c.AnimalDeedEvent{AnimalID: m.ID, Deed: c.AnimalDeedAte, CreatureID: s.noticedBy(whom, e), ItemType: &item})
		s.trusts(m, e, by, whom, out)
		end()
	case toStick, seeking:
		if len(t.Path) > 0 && !h.goes(m, e, sp.Tame.RunMetersPerSecond) {
			return
		}
		if dist2(e.Transform.Position, t.Spot) > 1 && s.Tick >= t.Next {
			if t.Next = s.Tick + s.ticksFor(2000); !h.route(m, e, t.Spot, 0.4) {
				end()
			}
			return
		}
		if dist2(e.Transform.Position, t.Spot) <= 1 {
			item := t.Item
			e.Animal.Carries, e.Animal.After = &item, nil
			back := returning
			if t.Errand == seeking {
				back, t.Brought = bringing, max(1, s.Tick)
			}
			t.Errand, t.Path, t.By, t.Next = back, []c.Vec3{}, s.Tick+s.ticksFor(90_000), 0
		}
	case returning, bringing, answering:
		d := math.Sqrt(dist2(e.Transform.Position, who.Transform.Position))
		if d <= 1.7 {
			whom := who.ID
			if t.Errand == answering {
				s.deed(out, nil, c.AnimalDeedEvent{AnimalID: m.ID, Deed: c.AnimalDeedCame, CreatureID: &whom})
			} else {
				h.lays(m, who, out)
			}
			end()
			return
		}
		if s.Tick >= t.Next || len(t.Path) == 0 {
			if s.Tick < t.Next {
				return
			}
			t.Next = s.Tick + s.ticksFor(1500)
			if !h.route(m, e, who.Transform.Position, 1.5) {
				t.Path = []c.Vec3{}
				return
			}
		}
		h.goes(m, e, sp.Tame.RunMetersPerSecond)
	}
}

// lays puts what it carries before a creature, which means into its pack. When
// that is full it is lost.
func (h *herd) lays(m *animalMind, who *c.Entity, out *StepOutput) {
	s, t := h.s, m.Tame
	item, whom, deed := t.Item, who.ID, c.AnimalDeedBrought
	if t.Errand == returning {
		deed = c.AnimalDeedFetched
		by := int64(trustOfPlay) / 5
		if s.lateBy(t.Played, 5*60_000) {
			by = trustOfPlay
		}
		t.Played = max(1, s.Tick)
		s.trusts(m, s.entities[m.ID], by, whom, out)
	}
	if pack, changes, why := s.planTransfer(who, nil, []c.ItemStack{{ItemType: item, Quantity: 1}}); why == "" {
		s.commitInventory(who, pack)
		for _, ch := range changes {
			out.Emit(EventDraft{SubjectIDs: []c.EntityID{whom}, Payload: c.WorldEventPayload{InventoryChangedEvent: &ch}})
		}
	}
	s.deed(out, nil, c.AnimalDeedEvent{AnimalID: m.ID, Deed: deed, CreatureID: &whom, ItemType: &item})
}
