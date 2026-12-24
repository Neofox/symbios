// Package mind is a creature's mind (ADR 0028). It knows its creature through
// the door alone.
//
// The core is this package: a Mind takes one Input after the other and
// answers with what it wants from the world. It uses no clock, no network and
// no chance of its own, so the same inputs always give the same life. That is
// how it is saved, too: the program writes down each input before it acts on
// it (package journal), and after a crash the mind lives its last moments
// again and wants the same things, under the same names.
package mind

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"symbios/generated/go/contracts"
)

// Version is the format of a saved mind. Another version is refused.
const Version = 8

// Input is one thing that reached the mind. Exactly one field is set.
type Input struct {
	Birth *Birth               `json:"birth,omitzero"` // the first input, and only that
	Reply *contracts.MindReply `json:"reply,omitzero"` // what the world said
	Lost  bool                 `json:"lost,omitzero"`  // the connection ended
	// Answer is what a model said, or that it said nothing.
	Answer *Answer `json:"answer,omitzero"`
	// Screen is what its machine showed (desk.go).
	Screen *contracts.DeskReply `json:"screen,omitzero"`
	// Move says that its world is no more, and that it goes on in another one.
	Move bool `json:"move,omitzero"`
}

// Birth is all that chance and Jérôme give a mind. Everything else it lives.
type Birth struct {
	WorldID    contracts.WorldID  `json:"worldId"`
	CreatureID contracts.EntityID `json:"creatureId"`
	// Seed decides its character and every whim of its life.
	Seed uint64 `json:"seed"`
	// Character replaces the drawn one, for a comparison in the lab.
	Character *Character `json:"character,omitzero"`
}

// Want is what the mind asks for next: a look or an action of the world, and
// now and then an answer of a model.
type Want struct {
	Look bool
	Act  *contracts.ActionCommand
	Ask  *Question
	Type *contracts.DeskRequest // on its machine
}

// Mind is one creature's mind. Its exported fields are what is saved.
type Mind struct {
	Version   int       `json:"version"`
	Birth     Birth     `json:"birth"`
	Character Character `json:"character"`
	Whim      []byte    `json:"whim"` // the state of its random stream
	Inputs    int64     `json:"inputs"`

	// The world it belongs to, and how far it has heard of it.
	Beginning *contracts.Epoch      `json:"beginning,omitzero"`
	Epoch     contracts.Epoch       `json:"epoch"`
	Cursor    contracts.EventCursor `json:"cursor"`
	Tick      contracts.Tick        `json:"tick"`
	SavedTick contracts.Tick        `json:"savedTick"`
	StepMS    int64                 `json:"stepMs"`
	Connected bool                  `json:"connected"`
	// Ahead is how far its own clock is ahead of the world's (move.go), and Moving
	// that it is between two worlds.
	Ahead  contracts.Tick `json:"ahead,omitzero"`
	Moving bool           `json:"moving,omitzero"`

	// What it is about.
	Commands int64  `json:"commands"` // how many it has thought of, for their names
	Doing    *Doing `json:"doing,omitzero"`
	// Leaves is the action it has let go of while its body is still at it. The
	// next one takes its place.
	Leaves *contracts.CommandID `json:"leaves,omitzero"`
	// Twice is one that it could not take the place of. If the world refuses the
	// next try as well, the refusal is about what it wanted.
	Twice    contracts.CommandID `json:"twice,omitzero"`
	Lately   []Did               `json:"lately"`  // what it did last, for the panel
	Looking  bool                `json:"looking"` // a look is under way
	LookedAt contracts.Tick      `json:"lookedAt"`
	// Still is until when it does nothing, not even look: what it wanted came to
	// nothing, or nothing comes to mind.
	Still contracts.Tick `json:"still"`
	// Rush counts what came to nothing within one tick, at RushAt. After some of
	// that it takes a breath, or it would ask for one thing after the other for ever.
	Rush   int                    `json:"rush,omitzero"`
	RushAt contracts.Tick         `json:"rushAt,omitzero"`
	View   *contracts.Observation `json:"view,omitzero"` // the last look

	Known    Known    `json:"known"`
	Thinking Thinking `json:"thinking"`
	Inner    Inner    `json:"inner"`
	Desk     *Desk    `json:"desk,omitzero"` // since it first sat down at its machine

	whim *rand.PCG
	// question goes out with the next Want. A crash before that loses it, and
	// then it waits for an answer in vain, as for any that never comes.
	question *Question
	stroke   *contracts.DeskRequest // and so does this
}

// Doing is the action it is about, from the moment it wants it.
type Doing struct {
	Command contracts.ActionCommand `json:"command"`
	Idea    Idea                    `json:"idea"`
	// Asked is false again after a lost connection: it is not sure that the
	// world heard, so it asks once more under the same name.
	Asked bool `json:"asked"`
	// At is where it was when it had the idea, and Got how its pack changed.
	At  contracts.Vec3 `json:"at"`
	Got []Stack        `json:"got,omitzero"`
	// Near is how close it has come so far to something that moves, in
	// centimetres, and NearAt when.
	Near   int            `json:"near,omitzero"`
	NearAt contracts.Tick `json:"nearAt,omitzero"`
	// Step says that it is an action of the first of its steps (hands.go), and
	// Spot is the ground that it is about.
	Step bool            `json:"step,omitzero"`
	Spot *contracts.Vec3 `json:"spot,omitzero"`
}

var errOrder = errors.New("mind: a life begins with one birth")

// New starts a mind that is not born yet. Its first input must be a birth.
func New() *Mind { return &Mind{} }

// Hello is how it introduces itself at the door.
func (m *Mind) Hello() contracts.MindHello {
	return contracts.MindHello{ProtocolVersion: contracts.CurrentProtocolVersion, Beginning: m.Beginning, After: m.Cursor}
}

// Take lives through one input and returns what the mind wants after it.
func (m *Mind) Take(in Input) (Want, error) {
	if (in.Birth != nil) != (m.Version == 0) {
		return Want{}, errOrder
	}
	m.Inputs++
	switch {
	case in.Birth != nil:
		m.born(*in.Birth)
	case in.Lost:
		m.Connected, m.Looking = false, false
		if m.Doing != nil {
			m.Doing.Asked = false
		}
	case in.Move:
		m.moves()
	case in.Reply != nil:
		if err := m.reply(m.hither(*in.Reply)); err != nil {
			return Want{}, err
		}
	case in.Answer != nil:
		m.answered(*in.Answer)
	case in.Screen != nil:
		m.showed(*in.Screen)
	default:
		return Want{}, errors.New("mind: an empty input")
	}
	return m.want(), nil
}

func (m *Mind) born(b Birth) {
	m.Version, m.Birth = Version, b
	m.whim = rand.NewPCG(b.Seed, 0x6d696e64)
	m.Character = drawCharacter(m)
	if b.Character != nil {
		m.Character = *b.Character
	}
	m.Known = newKnown()
	m.Thinking.Notes = []Note{}
	m.Inner = Inner{Steps: []Step{}, Past: []Past{}, Memos: []Memo{}, News: []string{"You opened your eyes for the first time."}}
	m.Lately = []Did{}
	m.StepMS = 100
}

func (m *Mind) reply(r contracts.MindReply) error {
	switch {
	case r.MindWelcome != nil:
		w := r.MindWelcome
		if m.Moving {
			world := w.Tick - m.Ahead
			m.arrives(world)
			moved := *w
			moved.Tick, moved.SavedTick = world+m.Ahead, w.SavedTick-w.Tick+world+m.Ahead
			w = &moved
		}
		if m.Beginning != nil && *m.Beginning != w.Beginning {
			return errors.New("mind: welcomed to another world")
		}
		if m.Epoch != w.Epoch {
			// The world stopped and went on, perhaps long ago. It will hear
			// from which tick. Until then it doubts what it saw last.
			m.Known.doubt()
			m.View = nil
		}
		m.Beginning, m.Epoch, m.StepMS = &w.Beginning, w.Epoch, w.StepMillis
		m.Tick, m.SavedTick, m.LookedAt = w.Tick, w.SavedTick, 0
		m.Connected, m.Looking = true, false
		m.Known.keepSaved(m.SavedTick)
	case r.MindSeen != nil:
		m.Looking = false
		m.saved(r.MindSeen.SavedTick)
		m.see(r.MindSeen.Observation)
	case r.MindOutcome != nil:
		o := r.MindOutcome.Outcome
		if m.Doing != nil && m.Doing.Command.CommandID == o.CommandID && over(o.Status) {
			m.finish(o.Status, o.ReasonCode)
		}
	case r.MindHeard != nil:
		h := r.MindHeard
		m.Cursor, m.Tick = h.Cursor, max(m.Tick, h.Tick)
		for _, e := range h.Events {
			m.hear(e)
		}
		m.saved(h.SavedTick)
	case r.MindRefusal != nil:
		// The door did not take the action. That is a fault of the mind's own
		// making, so it lets go of the idea.
		if m.Doing != nil {
			m.finish(contracts.ActionStatusRejected, nil)
		}
	default:
		return errors.New("mind: an empty reply")
	}
	return nil
}

// saved keeps what it saw up to tick for good.
func (m *Mind) saved(tick contracts.Tick) {
	if tick > m.SavedTick {
		m.SavedTick = tick
		m.Known.keepSaved(tick)
	}
}

func (m *Mind) see(o contracts.Observation) {
	m.Tick, m.LookedAt, m.View = max(m.Tick, o.Tick), o.Tick, &o
	m.Known.glimpse(o, m.SavedTick)
	m.Inner.Feels = feels(o)
	m.feelsBody(o)
	if m.outrun(o) {
		left := m.Doing.Command.CommandID
		m.finish(contracts.ActionStatusCancelled, new(contracts.ActionReasonCode(GotAway)))
		m.Leaves, m.View, m.LookedAt = &left, &o, o.Tick
	}
	m.bell(o)
	m.looksUp(o)
	if m.Doing == nil {
		m.compare(o)
		m.wonder(o)
		m.decide(o)
	} else if m.Doing.Idea.Verb == Type && m.atDesk() {
		m.wonder(o)
	}
}

// hear takes in one event of its own body. They are saved before they are
// told, so what it learns from them is for good.
func (m *Mind) hear(e contracts.WorldEvent) {
	switch p := e.Payload; {
	case p.ActionStatusChangedEvent != nil:
		a := p.ActionStatusChangedEvent
		if m.Leaves != nil && *m.Leaves == a.CommandID && over(a.Status) {
			m.Leaves = nil // what it let go of has ended by itself
		}
		if m.Doing != nil && m.Doing.Command.CommandID == a.CommandID && over(a.Status) {
			m.finish(a.Status, a.ReasonCode)
		}
	case p.WorldStartedEvent != nil && p.WorldStartedEvent.RestoredFromTick != nil:
		m.Known.settle(*p.WorldStartedEvent.RestoredFromTick)
	case p.InventoryChangedEvent != nil:
		if c := p.InventoryChangedEvent; m.Doing != nil && e.CorrelationID != nil && string(*e.CorrelationID) == string(m.Doing.Command.CommandID) {
			m.Doing.Got = append(m.Doing.Got, Stack{string(c.ItemType), c.Delta})
		}
	case p.InspectedEvent != nil:
		m.readMail(p.InspectedEvent.Letters)
		m.reads(*p.InspectedEvent)
	case p.FishedEvent != nil:
		m.fished(*p.FishedEvent)
	case p.AnimalDeedEvent != nil:
		m.sensed(*p.AnimalDeedEvent)
	case p.TradedEvent != nil:
		m.traded(*p.TradedEvent)
	case p.RestorationEvent != nil:
		m.brought(*p.RestorationEvent)
	case p.ToolWornOutEvent != nil:
		m.wornOut(string(p.ToolWornOutEvent.ItemType))
	case p.FoodSpoiledEvent != nil:
		m.spoiled(p.FoodSpoiledEvent.Spoiled)
	case p.DozeChangedEvent != nil && !p.DozeChangedEvent.Dozing:
		m.Known.Dozed += e.Tick - p.DozeChangedEvent.Since
	}
}

func over(s contracts.ActionStatus) bool {
	switch s {
	case contracts.ActionStatusCompleted, contracts.ActionStatusFailed, contracts.ActionStatusCancelled, contracts.ActionStatusRejected:
		return true
	}
	return false
}

// finish ends what it was doing, with what came of it.
func (m *Mind) finish(status contracts.ActionStatus, reason *contracts.ActionReasonCode) {
	came := Good
	if status != contracts.ActionStatusCompleted {
		came = Result("refused")
		if reason != nil {
			came = Result(*reason)
		}
		// Either what it wanted to leave off was over already, which says nothing
		// about what it wants, or that itself cannot be. The world gives one reason
		// for both. So it wants it once more, a moment later.
		if left := m.Doing.Command.SupersedesCommandID; left != nil && came == Result(contracts.ActionReasonCodePreconditionFailed) && (m.Leaves == nil || m.Twice != *left) {
			m.Twice = *left
			m.Doing, m.View, m.LookedAt, m.Still = nil, nil, 0, m.Tick+m.ticks(1000)
			return
		}
	}
	d := m.Doing
	idea := d.Idea
	if status != contracts.ActionStatusRejected {
		// Whatever its body was at before is over now. If the world refused this
		// one, it is not, and stays until its end is heard.
		m.Leaves = nil
	}
	switch idea.Verb {
	case Build:
		if came == Good {
			m.Known.own(idea.Thing)
		}
	case PickUp:
		if p := m.Known.Places[idea.Thing]; came == Good && (idea.Kind == treasure || idea.Kind == seaChest) && (p == nil || !p.Own) && len(m.Known.Charts) > 0 {
			m.Known.Charts = slices.Clone(m.Known.Charts[1:]) // one of its maps led here, and it cannot know which
		}
	case Rise, Sink:
		m.Known.piled(idea, came)
	case Inscribe, Play, Post:
		if came == Good {
			m.expressed(d)
			if idea.Verb == Play && m.ownScore(d.Command) {
				m.keepSong(d.Command, true)
			}
		}
	case Dig:
		if came == Good {
			delete(m.Known.Built, idea.Thing)
			m.Inner.Project.lost(idea.Thing)
		}
	}
	if d.Step && len(m.Inner.Steps) > 0 {
		s := &m.Inner.Steps[0]
		s.Last, s.Came, s.Spot = idea.Verb, came, idea.Thing
	}
	m.tell(d, came)
	if idea.Verb == Gather && came == Good {
		m.gathered(idea.Kind, d.Got)
	}
	m.Lately = append(m.Lately, Did{d.Command.ObservedTick + m.Ahead, idea, came})
	m.Lately = m.Lately[max(0, len(m.Lately)-roomLately):]
	m.Known.learn(idea, came, d.Got, m.Tick, m.ticks(m.patience()))
	if idea.Verb == Eat && idea.Kind != "" && (came == Good || came == Result(contracts.ActionReasonCodeNotFood)) {
		m.tasted(idea.Kind, came == Good)
	}
	if j := m.Known.Jobs[idea.Thing]; idea.Verb == Collect && came == Good && j != nil {
		// Only now has it made something: what went in is in the job.
		delete(m.Known.Jobs, idea.Thing)
		if p := m.Known.Places[idea.Thing]; p != nil {
			m.Known.made(j.Recipe, p.Kind, "", append(slices.Clone(j.Needs), d.Got...), square(d.At), m.Tick)
		}
	}
	if at := d.Spot; idea.Verb == Plant && came == Good && at != nil {
		m.Known.Places["bed "+idea.Thing] = &Place{Kind: idea.Kind, At: *at, Seen: m.Tick, Went: m.Tick, Is: "bed", Own: true}
	}
	if idea.Verb == Make && came == Good {
		var station, tool string
		if c := d.Command.Action.CraftParams; c != nil {
			if c.StationEntityID != nil && m.Known.Places[string(*c.StationEntityID)] != nil {
				station = m.Known.Places[string(*c.StationEntityID)].Kind
			}
			if c.ToolItemType != nil {
				tool = string(*c.ToolItemType)
			}
			if c.StationEntityID != nil && !slices.ContainsFunc(d.Got, func(g Stack) bool { return g.Count > 0 }) {
				m.Known.Jobs[string(*c.StationEntityID)] = &Job{Recipe: idea.Recipe, Out: idea.Kind, Needs: d.Got, Since: m.Tick}
			}
		}
		m.Known.made(idea.Recipe, station, tool, d.Got, square(d.At), m.Tick)
		m.combined(d.Got)
		if p := m.Known.Plan; p != nil && (p.Skill == idea.Recipe || p.Together != "" && m.Known.Hunches[p.Together] == nil) {
			m.Known.Plan = nil
		}
	}
	if idea.Verb == Sleep && came == Good {
		m.Known.dream(m.Tick, m.StepMS)
	}
	m.Doing, m.View, m.LookedAt = nil, nil, 0
	if !lived(idea.Verb, came) {
		m.Still = m.Tick + m.ticks(1000)
	}
	if m.RushAt != m.Tick {
		m.Rush, m.RushAt = 0, m.Tick
	}
	if came != Good {
		if m.Rush++; m.Rush >= 20 {
			m.Rush, m.Still = 0, m.Tick+m.ticks(1000)
		}
	}
}

// tell notes for its next thought what came of an action. Steps tell of
// themselves when they are over.
func (m *Mind) tell(d *Doing, came Result) {
	for _, g := range d.Got {
		if g.Count > 0 {
			m.heard("You got %d %s.", g.Count, g.Item)
		}
	}
	if d.Step || !lived(d.Idea.Verb, came) {
		return
	}
	if c := d.Command.Action.CraftParams; c != nil && c.CollectLoadID == nil && c.StationEntityID != nil && came == Good && !slices.ContainsFunc(d.Got, func(g Stack) bool { return g.Count > 0 }) {
		return // it is only at work there
	}
	switch d.Idea.Verb {
	case Eat, Drink, Gather, Make, SetDown, Inspect, Follow, GoTo, Return, Collect, PickUp:
		m.heard("You %s", d.Idea.told(came))
	}
}

// want is what it needs next: to ask for its action, or to look around.
func (m *Mind) want() Want {
	w := Want{Ask: m.question, Type: m.stroke}
	m.question, m.stroke = nil, nil
	if !m.Connected {
		return w
	}
	if d := m.Doing; d != nil && !d.Asked {
		d.Asked = true
		cmd := d.Command
		w.Act = &cmd
	}
	if !m.Looking && w.Act == nil && m.Tick >= m.nextLook() {
		m.Looking, w.Look = true, true
	}
	return w
}

// nextLook is when it looks around again.
func (m *Mind) nextLook() contracts.Tick {
	if m.Doing == nil {
		return m.Still
	}
	switch contracts.ActionKind(m.Doing.Command.Action.Kind()) {
	case contracts.ActionKindSleep:
		return 1<<53 - 1 // its eyes are closed
	case contracts.ActionKindMoveTo:
		return m.LookedAt + m.ticks(3000)
	}
	return m.LookedAt + m.ticks(10_000)
}

func (m *Mind) ticks(millis int64) contracts.Tick {
	return contracts.Tick(max(1, millis/m.StepMS))
}

// mark tells its commands and questions from those of any other mind. They are
// seen in the world's log and at a provider, and the seed they come from would
// give away its character. So it is a digest, which leads back to nothing.
func (m *Mind) mark() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "a mind's mark %d", m.Birth.Seed))
	return hex.EncodeToString(sum[:8])
}

// do turns an idea into a command of its own name.
func (m *Mind) do(idea Idea, action contracts.ActionParams, o contracts.Observation) {
	m.Commands++
	if idea.Verb == Inspect && (idea.Kind == bottle || idea.Kind == chart) {
		m.Known.Avoid["read "+idea.Thing] = m.Tick + m.ticks(10*60_000) // only now does it open it
	}
	m.Doing = &Doing{Idea: idea, At: o.Self.Transform.Position, Command: contracts.ActionCommand{
		CommandID: contracts.CommandID(fmt.Sprintf("cmd_%s%010x", m.mark(), m.Commands)), WorldID: m.Birth.WorldID, CreatureID: m.Birth.CreatureID,
		Issuer: contracts.CommandIssuerMind, ObservedTick: m.yonder(o.Tick), ExpiresAtTick: m.yonder(o.Tick) + m.ticks(30_000),
		// The mind has no clock but the world's.
		IssuedAtUnixMillis: contracts.UnixMillis(o.SimMillis), Action: action, SupersedesCommandID: m.Leaves,
	}}
}

// How long it runs after something without coming nearer, in milliseconds, and
// how much nearer counts, in centimetres.
const (
	chaseMillis = 10_000
	chaseGain   = 100
)

// outrun says that it runs after something alive and does not come any nearer,
// or does not see it any more.
func (m *Mind) outrun(o contracts.Observation) bool {
	d := m.Doing
	if d == nil || !d.Asked || d.Idea.Verb != GoTo && d.Idea.Verb != Follow {
		return false
	}
	place := m.Known.Places[d.Idea.Thing]
	if place == nil || !place.Moves {
		return false
	}
	for _, t := range things(o) {
		if t.id == d.Idea.Thing && (d.NearAt == 0 || t.cm <= d.Near-chaseGain) {
			d.Near, d.NearAt = t.cm, o.Tick
			return false
		}
	}
	if d.NearAt == 0 {
		d.Near, d.NearAt = 1<<30, o.Tick
	}
	return o.Tick-d.NearAt > m.ticks(chaseMillis)
}

// chance draws a number in [0, n) from its own stream.
func (m *Mind) chance(n int) int { return rand.New(m.whim).IntN(n) }

// Save returns the whole mind. Load of it goes on as if nothing happened.
func (m *Mind) Save() ([]byte, error) {
	if m.whim == nil {
		return nil, errOrder
	}
	var err error
	if m.Whim, err = m.whim.MarshalBinary(); err != nil {
		return nil, err
	}
	return json.Marshal(m, json.Deterministic(true))
}

// Load restores a saved mind.
func Load(raw []byte) (*Mind, error) {
	m := New()
	if err := json.Unmarshal(raw, m, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("mind: a damaged save: %w", err)
	}
	if m.Version != Version {
		return nil, fmt.Errorf("mind: a save of version %d; this mind reads version %d", m.Version, Version)
	}
	if len(m.Inner.Songs) > roomSongs {
		return nil, errors.New("mind: too many songs")
	}
	for i, s := range m.Inner.Songs {
		if _, err := contracts.Encode(s.Command); err != nil || !m.ownScore(s.Command) || !validSongPath(s.SavedAs) || s.Number <= 0 || i > 0 && s.Number <= m.Inner.Songs[i-1].Number {
			return nil, errors.New("mind: damaged songbook")
		}
	}
	m.whim = &rand.PCG{}
	if err := m.whim.UnmarshalBinary(m.Whim); err != nil {
		return nil, fmt.Errorf("mind: a damaged save: %w", err)
	}
	return m, nil
}
