package runtime

import (
	"fmt"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// LabMind is a mind that lives in the lab: it hears what a door would tell
// it, and answers with what it would ask. The lab has no network and no
// pauses, so its answers come within the same tick.
type LabMind interface {
	Take(contracts.MindReply) (LabWant, error)
}

// LabWant is what a mind asks for at one moment.
type LabWant struct {
	Look bool
	Act  *contracts.ActionCommand
}

// LabVisitor is a mind that comes with a visitor who writes to it. Letters are
// the ones that arrive in this tick.
type LabVisitor interface {
	Letters(contracts.Tick) []contracts.NewLetter
}

// labNewsTicks is how often a silent world tells its mind the time, as the
// door does about once a second.
const labNewsTicks = 10

// RunLabLife runs a cold world with a door, and mind in creature's body from
// the first tick, through the given number of ticks. visit sees the committed
// state and its new events after each tick, as in RunLabWithInputs.
func RunLabLife(data WorldData, ticks contracts.Tick, now func() time.Time, creature contracts.EntityID, mind LabMind,
	visit func(*world.State, []contracts.WorldEvent) error) error {
	cfg, err := prepare(Config{Now: now}, data)
	if err != nil {
		return err
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		return err
	}
	if err := s.OpenDoor(); err != nil {
		return err
	}
	if !s.HasMind(creature) {
		return fmt.Errorf("runtime: %w: %s", world.ErrNoDoor, creature)
	}
	names, err := newSenses(data.Manifest)
	if err != nil {
		return err
	}
	kernel, err := newKernel(s, ProductionSystems())
	if err != nil {
		return err
	}
	const epoch = "ep_00000000000000000000"
	l := &labLife{s: s, creature: creature, mind: mind, names: names, now: cfg.Now}
	if err := l.stamp(startDrafts(epoch, nil)); err != nil {
		return err
	}
	var out world.StepOutput
	if err := s.SetMindPresence(creature, contracts.MindPresenceConnected, &out); err != nil {
		return err
	}
	if err := l.stamp(out.Events); err != nil {
		return err
	}
	if err := l.tell(contracts.MindReply{MindWelcome: &contracts.MindWelcome{ProtocolVersion: contracts.CurrentProtocolVersion, WorldID: s.WorldID,
		CreatureID: creature, Beginning: epoch, Epoch: epoch, StepMillis: s.StepMillis}}); err != nil {
		return err
	}
	for {
		if err := l.news(); err != nil {
			return err
		}
		if err := visit(s, l.events); err != nil {
			return err
		}
		if s.Tick == ticks {
			return nil
		}
		l.events, l.told, l.asked = nil, 0, 0
		out, err := kernel.Step(s)
		if err != nil {
			return fmt.Errorf("runtime: %w", err)
		}
		if v, ok := mind.(LabVisitor); ok {
			for _, letter := range v.Letters(s.Tick) {
				if _, err := s.DeliverLetter(letter, &out); err != nil {
					return fmt.Errorf("runtime: %w", err)
				}
			}
		}
		if err := l.stamp(out.Events); err != nil {
			return err
		}
	}
}

type labLife struct {
	s        *world.State
	creature contracts.EntityID
	mind     LabMind
	names    senses
	now      func() time.Time
	events   []contracts.WorldEvent // of this tick
	told     int                    // how many of them the mind has been told
	asked    int                    // how often it asked for something in this tick
}

// labAsks is how often a mind may ask within one tick. The live door slows a
// mind down. Here time stands still for it, so one that never tires would
// never end.
const labAsks = 200

func (l *labLife) stamp(drafts []world.EventDraft) error {
	events, _, err := stampEvents(l.s, l.s.DurableCursor(), drafts, l.now)
	l.events = append(l.events, events...)
	return err
}

// news tells the mind of this tick's events and, now and then, the time. Each
// answer can cause events of its own, so it goes on until nothing is new.
func (l *labLife) news() error {
	timely := l.s.Tick%labNewsTicks == 0
	for timely || l.told < len(l.events) {
		heard := &contracts.MindHeard{Events: []contracts.WorldEvent{}, Cursor: l.s.DurableCursor(), Tick: l.s.Tick, SavedTick: l.s.Tick}
		for _, e := range l.events[l.told:] {
			if noticed(e, l.creature) {
				heard.Events = append(heard.Events, l.names.hear(e))
			}
		}
		l.told = len(l.events)
		if !timely && len(heard.Events) == 0 {
			return nil
		}
		timely = false
		if err := l.tell(contracts.MindReply{MindHeard: heard}); err != nil {
			return err
		}
	}
	return nil
}

// tell gives the mind one message and does what it then wants.
func (l *labLife) tell(r contracts.MindReply) error {
	for queue := []contracts.MindReply{r}; len(queue) > 0; queue = queue[1:] {
		want, err := l.mind.Take(queue[0])
		if err != nil {
			return err
		}
		if want.Look || want.Act != nil {
			if l.asked++; l.asked > labAsks {
				return fmt.Errorf("runtime: at tick %d the mind asks without end", l.s.Tick)
			}
		}
		if want.Look {
			o, err := world.Observe(l.s, l.creature)
			if err != nil {
				return err
			}
			queue = append(queue, contracts.MindReply{MindSeen: &contracts.MindSeen{ID: 1, SavedTick: l.s.Tick, Observation: l.names.see(o)}})
		}
		if want.Act != nil {
			if _, err := contracts.Encode(*want.Act); err != nil {
				return fmt.Errorf("runtime: a mind's command: %w", err)
			}
			cmd, known := l.names.mean(*want.Act)
			if !known || cmd.CreatureID != l.creature || cmd.WorldID != l.s.WorldID || cmd.Issuer != contracts.CommandIssuerMind {
				return fmt.Errorf("runtime: the door would not take %s", cmd.CommandID)
			}
			var out world.StepOutput
			o := l.s.SubmitAction(cmd, &out)
			if !o.Replayed {
				if err := l.stamp(out.Events); err != nil {
					return err
				}
			}
			queue = append(queue, contracts.MindReply{MindOutcome: &contracts.MindOutcome{ID: 1, Outcome: o}})
		}
	}
	return nil
}

// noticed reports whether e is something creature id's own body notices. A
// mind must learn everything else by looking: a kiln that is done far away, a
// tree's exact crop, the blocks of a landslide.
func noticed(e contracts.WorldEvent, id contracts.EntityID) bool {
	switch p := e.Payload; {
	case p.ActionStatusChangedEvent != nil, p.InspectedEvent != nil, p.WaterTransferredEvent != nil, p.FishedEvent != nil:
		// Its own doing. Another's action may name it as a target.
		return e.ActorID != nil && *e.ActorID == id
	case p.WorldStartedEvent != nil:
		// The world stopped and went on. Its mind must know from which tick,
		// because what it saw after that one never was.
		return true
	case p.MindPresenceChangedEvent != nil:
		return p.MindPresenceChangedEvent.CreatureID == id
	case p.DozeChangedEvent != nil:
		return p.DozeChangedEvent.CreatureID == id
	case p.InventoryChangedEvent != nil:
		return p.InventoryChangedEvent.EntityID == id
	case p.ToolWornOutEvent != nil:
		return p.ToolWornOutEvent.CreatureID == id
	case p.FoodSpoiledEvent != nil:
		// What went off in a chest it finds out when it looks into it.
		return p.FoodSpoiledEvent.HolderID == id
	case p.TradedEvent != nil:
		return p.TradedEvent.CreatureID == id
	case p.RestorationEvent != nil:
		return e.ActorID != nil && *e.ActorID == id
	case p.AnimalDeedEvent != nil:
		// A bark carries over the whole island. What else an animal does, only the
		// one notices with whom it does it.
		d := p.AnimalDeedEvent
		return d.Deed == contracts.AnimalDeedBarked || d.CreatureID != nil && *d.CreatureID == id
	}
	return false
}
