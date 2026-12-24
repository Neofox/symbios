// Package live connects a mind to its creature and keeps its life on disk: it
// is all of the program that is not the mind itself.
package live

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/mind/journal"
	"symbios/internal/mind/link"
)

// Journal keeps a life: a directory (journal.Journal) or a database (db.Life).
type Journal interface {
	// Append stores an input. Only then may the mind take it.
	Append(mind.Input) error
	Full() bool
	Save(*mind.Mind) error
	Close() error
}

// Life is one mind, its journal and its door.
type Life struct {
	Mind    *mind.Mind
	Journal Journal
	URL     string
	Key     string
	Log     *slog.Logger
	// Think asks a model. Nil is a mind without models.
	Think func(context.Context, mind.Question) mind.Answer
	// Desk speaks to the creature's own computer (ADR 0031). Nil is a machine
	// that stays dark.
	Desk func(context.Context, contracts.DeskRequest) contracts.DeskReply
	// Models says for the panel whether it can ask one, and Spending what that
	// cost. Spending may be nil.
	Models   contracts.PanelModels
	Spending func(context.Context) (contracts.BudgetStatus, error)
	// Move lets it go on in another world, once, when its own is no more. A
	// person says so. Without it, it is refused there and stays away.
	Move bool

	spent atomic.Pointer[contracts.BudgetStatus] // the last that Spending said

	// answers wait here for the mind. A thought goes on when the connection
	// ends, for it is paid for.
	answers chan mind.Answer
	screens chan contracts.DeskReply // and so does what its machine shows

	// The tests of a crash end the program at a chosen point, and do not wait
	// long for the world to come back.
	halt  func(point string) bool
	pause time.Duration // before the first new try, one second if zero
}

var errHalted = errors.New("halted")

// Run lives until ctx ends or the world refuses the mind. A lost connection
// is tried again.
func (l *Life) Run(ctx context.Context) error {
	l.answers = make(chan mind.Answer, 4) // it asks one thing at a time
	l.screens = make(chan contracts.DeskReply, 4)
	if l.Spending != nil {
		go l.count(ctx)
	}
	first := l.pause
	if first == 0 {
		first = time.Second
	}
	for wait := first; ; {
		began := time.Now()
		err := l.visit(ctx)
		if ctx.Err() != nil {
			return l.leave()
		}
		var broken *brokenLife
		if l.Move && errors.Is(err, link.ErrOtherWorld) {
			l.Move = false
			l.Log.Info("mind: its world is no more, so it moves to the one that runs now")
			if _, err := l.take(mind.Input{Move: true}); err != nil {
				return err
			}
			continue
		}
		if errors.Is(err, link.ErrRefused) || errors.As(err, &broken) {
			return err
		}
		if time.Since(began) > time.Minute {
			wait = first
		}
		l.Log.Info("mind: away from its body", "err", err, "retryIn", wait.String())
		select {
		case <-ctx.Done():
			return l.leave()
		case <-time.After(wait):
		}
		wait = min(2*wait, 15*first)
	}
}

// leave writes the whole mind down when it is told to stop. Otherwise the next
// program relives what came since the last save, and one with other rules would
// live that in another way: it would come back with thoughts it never had.
func (l *Life) leave() error {
	if err := l.Journal.Save(l.Mind); err != nil {
		return &brokenLife{err}
	}
	return nil
}

// brokenLife is a fault of the mind or its journal. Going on could do an
// action twice, so the program stops.
type brokenLife struct{ err error }

func (e *brokenLife) Error() string { return "mind: its life is broken: " + e.err.Error() }
func (e *brokenLife) Unwrap() error { return e.err }

// visit is one connection, from the welcome to its end.
func (l *Life) visit(ctx context.Context) error {
	if l.Mind.Connected {
		// The last program ended without a word.
		if _, err := l.take(mind.Input{Lost: true}); err != nil {
			return err
		}
	}
	hello := l.Mind.Hello()
	door, welcome, err := link.Dial(ctx, link.Options{URL: l.URL, WorldID: l.Mind.Birth.WorldID, CreatureID: l.Mind.Birth.CreatureID,
		Key: l.Key, Beginning: hello.Beginning, After: hello.After})
	if err != nil {
		return err
	}
	defer door.Close()
	l.Log.Info("mind: in its body", "creature", welcome.CreatureID, "tick", welcome.Tick, "epoch", welcome.Epoch)

	life := ctx
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	replies := make(chan contracts.MindReply, 2) // one look and one action at most
	want, err := l.take(mind.Input{Reply: &contracts.MindReply{MindWelcome: &welcome}})
	var told time.Time
	for err == nil {
		// The world tells the time each second, so this comes round as often.
		if time.Since(told) >= tellEvery {
			told = time.Now()
			p := l.Mind.Panel()
			p.Models, p.Spending = l.Models, l.spent.Load()
			if err := door.Tell(ctx, p); err != nil {
				l.Log.Warn("mind: its panel was not told", "err", err)
			}
		}
		l.ask(ctx, door, want, replies)
		if want.Ask != nil {
			l.think(life, *want.Ask)
		}
		if want.Type != nil {
			l.types(life, *want.Type)
		}
		var reply contracts.MindReply
		select {
		case <-ctx.Done():
			err = ctx.Err()
			continue
		case reply = <-replies:
		case a := <-l.answers:
			want, err = l.take(mind.Input{Answer: &a})
			continue
		case s := <-l.screens:
			want, err = l.take(mind.Input{Screen: &s})
			continue
		case h, ok := <-door.Heard():
			if !ok {
				err = door.Err()
				continue
			}
			reply = contracts.MindReply{MindHeard: &h}
		}
		want, err = l.take(mind.Input{Reply: &reply})
	}
	var broken *brokenLife
	if errors.As(err, &broken) {
		return err
	}
	if _, lost := l.take(mind.Input{Lost: true}); lost != nil {
		return lost
	}
	return err
}

// take writes an input down and then lives through it.
func (l *Life) take(in mind.Input) (mind.Want, error) {
	halted := func(point string) bool { return l.halt != nil && l.halt(point) }
	if halted("before writing") {
		return mind.Want{}, &brokenLife{errHalted}
	}
	if err := l.Journal.Append(in); err != nil {
		return mind.Want{}, &brokenLife{err}
	}
	if halted("before living") {
		return mind.Want{}, &brokenLife{errHalted}
	}
	want, err := l.Mind.Take(in)
	if err == nil && l.Journal.Full() {
		err = l.Journal.Save(l.Mind)
	}
	if err == nil && halted("before asking") {
		err = errHalted
	}
	if err != nil {
		return mind.Want{}, &brokenLife{err}
	}
	return want, nil
}

// ask sends what the mind wants, without holding it up. What gets no answer
// ends with the connection.
func (l *Life) ask(ctx context.Context, door *link.Link, want mind.Want, replies chan<- contracts.MindReply) {
	send := func(r contracts.MindReply) {
		select {
		case replies <- r:
		case <-ctx.Done():
		}
	}
	if want.Look {
		go func() {
			if seen, err := door.Look(ctx); err == nil {
				send(contracts.MindReply{MindSeen: &seen})
			}
		}()
	}
	if want.Act != nil {
		go func() {
			o, err := door.Act(ctx, *want.Act)
			switch {
			case err == nil:
				send(contracts.MindReply{MindOutcome: &contracts.MindOutcome{ID: 1, Outcome: o}})
			case errors.Is(err, link.ErrRefused) && door.Err() == nil:
				l.Log.Warn("mind: the door did not take an action", "kind", want.Act.Action.Kind(), "err", err)
				send(contracts.MindReply{MindRefusal: &contracts.MindRefusal{Error: contracts.APIError{Code: contracts.ErrorCodeBadRequest, Message: "the door did not take it"}}})
			}
		}()
	}
}

// tellEvery is how often it tells its panel at most, and countEvery how often
// it adds up what it spent. A thought is counted at once.
const (
	tellEvery  = time.Second
	countEvery = time.Minute
)

func (l *Life) count(ctx context.Context) {
	for {
		l.addUp(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(countEvery):
		}
	}
}

func (l *Life) addUp(ctx context.Context) {
	if l.Spending == nil {
		return
	}
	if s, err := l.Spending(ctx); err == nil {
		l.spent.Store(&s)
	} else if ctx.Err() == nil {
		l.Log.Warn("mind: what it spent could not be added up", "err", err)
	}
}

// think asks a model, without holding anything up. A question that a crash
// cut off is not asked again: it may have been paid for. The mind stops
// waiting for it by itself.
func (l *Life) think(ctx context.Context, q mind.Question) {
	go func() {
		a := mind.Answer{ID: q.ID, Failed: "off"}
		if l.Think != nil {
			a = l.Think(ctx, q)
			l.addUp(ctx)
		}
		select {
		case l.answers <- a:
		case <-ctx.Done():
		}
	}()
}

// types does something on the creature's machine, without holding anything up.
// What a crash cut off is not done again. The mind stops waiting by itself.
func (l *Life) types(ctx context.Context, r contracts.DeskRequest) {
	go func() {
		s := contracts.DeskReply{ID: r.ID, Files: []contracts.DeskFile{}, Refused: new(contracts.DeskRefusalOff)}
		if l.Desk != nil {
			s = l.Desk(ctx, r)
		}
		select {
		case l.screens <- s:
		case <-ctx.Done():
		}
	}()
}

// Begin opens the life in dir, and lets chance give a new one its seed.
func Begin(dir string, birth mind.Birth) (*mind.Mind, Journal, error) {
	j, m, err := journal.Open(dir)
	if err != nil {
		return nil, nil, err
	}
	if err := Born(m, j, birth); err != nil {
		return nil, nil, errors.Join(err, j.Close())
	}
	return m, j, nil
}

// Born gives a life that has not begun its birth, and checks that one that has
// is the right creature's.
func Born(m *mind.Mind, j Journal, birth mind.Birth) error {
	if m.Version == 0 {
		in := mind.Input{Birth: &birth}
		if err := j.Append(in); err != nil {
			return err
		}
		_, err := m.Take(in)
		return err
	}
	if m.Birth.WorldID != birth.WorldID || m.Birth.CreatureID != birth.CreatureID {
		return fmt.Errorf("mind: this life is %s's of %s", m.Birth.CreatureID, m.Birth.WorldID)
	}
	return nil
}
