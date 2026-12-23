// Package live connects a mind to its creature and keeps its life on disk: it
// is all of the program that is not the mind itself.
package live

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/mind/journal"
	"symbios/internal/mind/link"
)

// Life is one mind, its journal and its door.
type Life struct {
	Mind    *mind.Mind
	Journal *journal.Journal
	URL     string
	Key     string
	Log     *slog.Logger

	// The tests of a crash end the program at a chosen point, and do not wait
	// long for the world to come back.
	halt  func(point string) bool
	pause time.Duration // before the first new try, one second if zero
}

var errHalted = errors.New("halted")

// Run lives until ctx ends or the world refuses the mind. A lost connection
// is tried again.
func (l *Life) Run(ctx context.Context) error {
	first := l.pause
	if first == 0 {
		first = time.Second
	}
	for wait := first; ; {
		began := time.Now()
		err := l.visit(ctx)
		if ctx.Err() != nil {
			return nil
		}
		var broken *brokenLife
		if errors.Is(err, link.ErrRefused) || errors.As(err, &broken) {
			return err
		}
		if time.Since(began) > time.Minute {
			wait = first
		}
		l.Log.Info("mind: away from its body", "err", err, "retryIn", wait.String())
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		wait = min(2*wait, 15*first)
	}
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

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	replies := make(chan contracts.MindReply, 2) // one look and one action at most
	want, err := l.take(mind.Input{Reply: &contracts.MindReply{MindWelcome: &welcome}})
	for err == nil {
		l.ask(ctx, door, want, replies)
		var reply contracts.MindReply
		select {
		case <-ctx.Done():
			err = ctx.Err()
			continue
		case reply = <-replies:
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

// Begin opens the life in dir, and lets chance give a new one its seed.
func Begin(dir string, birth mind.Birth) (*mind.Mind, *journal.Journal, error) {
	j, m, err := journal.Open(dir)
	if err != nil {
		return nil, nil, err
	}
	if m.Version == 0 {
		in := mind.Input{Birth: &birth}
		if err = j.Append(in); err == nil {
			_, err = m.Take(in)
		}
	} else if m.Birth.WorldID != birth.WorldID || m.Birth.CreatureID != birth.CreatureID {
		err = fmt.Errorf("mind: the life in %s is %s's of %s", dir, m.Birth.CreatureID, m.Birth.WorldID)
	}
	if err != nil {
		return nil, nil, errors.Join(err, j.Close())
	}
	return m, j, nil
}
