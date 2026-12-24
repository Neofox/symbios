package world

import (
	"math"
	"slices"
	"strings"
	"unicode"

	c "symbios/generated/go/contracts"
)

// handling is a creature's planned dealing with an animal.
type handling struct {
	e      *c.Entity
	m      *animalMind
	sp     c.AnimalSpecies
	away   float64
	millis int64
	pack   []c.ItemStack // after feeding or throwing
	spent  []c.InventoryChangedEvent
}

// planHandling checks what a creature wants to do with an animal. Any animal can
// be stroked, if it stands still for it, and named. The rest only one that can
// be tamed understands.
func (s *State) planHandling(actor *c.Entity, p *c.HandleAnimalParams) (handling, c.ActionReasonCode) {
	h := handling{e: s.entities[p.TargetEntityID]}
	i, ok := s.animalIndex(p.TargetEntityID)
	if !ok || h.e == nil || h.e.Animal == nil {
		return h, c.ActionReasonCodeUnknownTarget
	}
	gives := p.How == c.AnimalHandlingFeed || p.How == c.AnimalHandlingThrow
	if gives != (p.ItemType != nil) || (p.How == c.AnimalHandlingName) != (p.Name != nil) || p.Name != nil && !nameable(*p.Name) {
		return h, c.ActionReasonCodeInvalidParams
	}
	h.m, h.sp = &s.animals[i], s.bundle.animals[h.e.Animal.Species]
	h.away = math.Sqrt(dist2(actor.Transform.Position, h.e.Transform.Position))
	within := 0.0
	switch p.How {
	case c.AnimalHandlingCall:
		within, h.millis = callWithin, callMillis
	case c.AnimalHandlingFeed:
		within, h.millis = feedWithin, feedMillis
	case c.AnimalHandlingStroke:
		within, h.millis = touchWithin, strokeMillis
	case c.AnimalHandlingThrow:
		within, h.millis = throwWithin, throwMillis
	case c.AnimalHandlingName:
		within, h.millis = feedWithin, nameMillis
	default:
		return h, c.ActionReasonCodeInvalidParams
	}
	switch strange := h.m.Tame != nil && h.m.Tame.stage() == c.AnimalTrustStrange; {
	case h.m.Tame == nil && p.How != c.AnimalHandlingStroke && p.How != c.AnimalHandlingName:
		return h, c.ActionReasonCodeNotTame
	case h.away > within:
		return h, c.ActionReasonCodeTargetOutOfRange
	case strange && (p.How == c.AnimalHandlingStroke || p.How == c.AnimalHandlingThrow):
		return h, c.ActionReasonCodeShy
	case gives && itemCount(actor.Inventory, *p.ItemType) == 0:
		return h, c.ActionReasonCodeInsufficientResources
	case p.How == c.AnimalHandlingFeed && !slices.Contains(h.sp.Tame.Likes, *p.ItemType):
		return h, c.ActionReasonCodeNotFood
	case p.How == c.AnimalHandlingThrow && !slices.Contains(h.sp.Tame.Fetches, *p.ItemType):
		return h, c.ActionReasonCodePreconditionFailed
	case gives && h.m.Tame.Errand != noErrand:
		return h, c.ActionReasonCodeInUse // it is at it still
	}
	if gives {
		var why c.ActionReasonCode
		if h.pack, h.spent, why = s.planTransfer(actor, []c.ItemStack{{ItemType: *p.ItemType, Quantity: 1}}, nil); why != "" {
			return h, why
		}
	}
	return h, ""
}

// nameable is a name that one can say: letters, spaces, and what stands in names.
func nameable(name string) bool {
	return strings.TrimSpace(name) == name && name != "" && !strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !strings.ContainsRune(" -'.", r) })
}

func admitHandling(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	h, why := s.planHandling(actor, cmd.Action.HandleAnimalParams)
	return h.millis, why
}

func handlingTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	return s.entityPivot(cmd.Action.HandleAnimalParams.TargetEntityID)
}

func completeHandling(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	p := cmd.Action.HandleAnimalParams
	h, why := s.planHandling(actor, p)
	if why != "" {
		return why
	}
	e, m, t := h.e, h.m, h.m.Tame
	pack := herd{s: s, creatures: []*c.Entity{actor}}
	id, whom := m.ID, actor.ID
	deed := func(d c.AnimalDeed) {
		s.deed(out, &cmd, c.AnimalDeedEvent{AnimalID: id, Deed: d, CreatureID: &whom, ItemType: p.ItemType, Name: p.Name})
	}
	face := func() {
		e.Transform.Yaw = math.Atan2(actor.Transform.Position.X-e.Transform.Position.X, actor.Transform.Position.Z-e.Transform.Position.Z)
	}
	switch p.How {
	case c.AnimalHandlingName:
		e.Animal.Name = copyPtr(p.Name)
		deed(c.AnimalDeedNamed)
	case c.AnimalHandlingStroke:
		if t != nil {
			by := int64(trustOfMore) / 2
			if s.lateBy(t.Stroked, 10*60_000) {
				by = trustOfTouch
			}
			t.Stroked = max(1, s.Tick)
			face()
			if t.Errand == noErrand {
				t.Path = []c.Vec3{}
				pack.stay(m, e, c.AnimalModeSit, 60)
			}
			defer s.trusts(m, e, by, whom, out)
		}
		deed(c.AnimalDeedEnjoyed)
	case c.AnimalHandlingCall:
		face()
		pack.stay(m, e, c.AnimalModeWatch, 30) // whoever it is, it looks up
		comes := t.stage() == c.AnimalTrustFriend || t.stage() == c.AnimalTrustUsedToIt && m.draw(100) < 60
		if comes && (t.Errand == noErrand || t.Errand == seeking) {
			t.Errand, t.Who, t.By, t.Path, t.Next = answering, whom, s.Tick+s.ticksFor(60_000), []c.Vec3{}, 0
			e.Animal.Carries, e.Animal.After = nil, nil
		}
	case c.AnimalHandlingFeed, c.AnimalHandlingThrow:
		at, ok := pack.landing(m, e, actor, p.How)
		if !ok {
			return c.ActionReasonCodePathNotFound
		}
		s.commitInventory(actor, h.pack)
		s.emitInventory(out, cmd, h.spent)
		t.Errand, t.Who, t.Item, t.Spot, t.Path, t.Next = toMeal, whom, *p.ItemType, at, []c.Vec3{}, 0
		t.By = s.Tick + s.ticksFor(10*60_000)
		if p.How == c.AnimalHandlingThrow {
			t.Errand, t.By = toStick, s.Tick+s.ticksFor(90_000)
		}
		e.Animal.After = &c.AnimalPrey{ItemType: t.Item, Position: at}
		pack.stay(m, e, c.AnimalModeWatch, 5)
	}
	if pack.err != nil {
		return c.ActionReasonCodeInternalError
	}
	return ""
}

// landing is where something lands that a creature throws to an animal or for
// it: food on its way to the creature, as near as it dares to come, and a stick
// some metres off. The animal must be able to get there.
func (h *herd) landing(m *animalMind, e, actor *c.Entity, how c.AnimalHandling) (c.Vec3, bool) {
	n := h.nav()
	if n == nil {
		return c.Vec3{}, false
	}
	from, to := e.Transform.Position, actor.Transform.Position
	if how == c.AnimalHandlingThrow {
		for range 6 {
			if at, ok := h.spotNear(m, to, thrownMeters); ok && h.route(m, e, at, 0.4) {
				return at, true
			}
		}
		return c.Vec3{}, false
	}
	near := map[c.AnimalTrust]float64{c.AnimalTrustStrange: eatsAlone + 1.5, c.AnimalTrustUsedToIt: 2.5, c.AnimalTrustFriend: 1.2}[m.Tame.stage()]
	if math.Sqrt(dist2(from, to)) <= near {
		return from, true
	}
	if !h.route(m, e, to, near) {
		return c.Vec3{}, false
	}
	return m.Tame.Path[len(m.Tame.Path)-1], true
}
