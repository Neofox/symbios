// Package link is a mind's side of the world's door (ADR 0028): it connects a
// mind to its creature, looks, acts and hears what happened. It knows the
// contracts and nothing else of the world.
package link

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"symbios/generated/go/contracts"
)

// ErrRefused is wrapped by every refusal that asking again would not change,
// with its message. Among them is that another connection took this one's
// place. A world that stops, or is not up yet, is an ordinary error.
var ErrRefused = errors.New("link: refused by the world")

// ErrOtherWorld is the refusal of a mind whose world is no more: another one
// runs in its place. It wraps ErrRefused.
var ErrOtherWorld = fmt.Errorf("%w: %s", ErrRefused, otherWorld)

// otherWorld is what the door says to it.
const otherWorld = "this mind belongs to another world"

const (
	// maxReply bounds one message from the world. A page of 500 events is the
	// largest.
	maxReply  = 8 << 20
	dialWait  = 10 * time.Second
	writeWait = 5 * time.Second
)

// Options say which creature the mind belongs to, and where it left off.
type Options struct {
	URL        string // of the runtime, e.g. http://127.0.0.1:8080
	WorldID    contracts.WorldID
	CreatureID contracts.EntityID
	Key        string // never logged
	// Beginning names the world the mind belongs to, nil before its first
	// welcome. After is the last event it has taken in.
	Beginning *contracts.Epoch
	After     contracts.EventCursor
}

// Link is one open door.
type Link struct {
	conn  *websocket.Conn
	heard chan contracts.MindHeard

	mu      sync.Mutex
	next    int64
	waiting map[int64]chan contracts.MindReply
	news    []contracts.MindHeard // heard and not yet taken
	wake    chan struct{}         // there is news
	err     error                 // why the link ended
	ended   chan struct{}         // closed once err is set
	closing chan struct{}         // closed by Close
	leave   sync.Once
}

// Dial connects, says hello and returns the world's welcome. From then on the
// creature is awake, until Close or a lost connection.
func Dial(ctx context.Context, o Options) (*Link, contracts.MindWelcome, error) {
	var none contracts.MindWelcome
	ctx, cancel := context.WithTimeout(ctx, dialWait)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, fmt.Sprintf("%s/v1/worlds/%s/creatures/%s/mind", o.URL, o.WorldID, o.CreatureID),
		&websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + o.Key}}})
	if err != nil {
		if resp != nil && resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return nil, none, fmt.Errorf("%w: status %d", ErrRefused, resp.StatusCode)
		}
		return nil, none, fmt.Errorf("link: connect: %w", err)
	}
	conn.SetReadLimit(maxReply)
	l := &Link{conn: conn, heard: make(chan contracts.MindHeard), wake: make(chan struct{}, 1), waiting: map[int64]chan contracts.MindReply{}, ended: make(chan struct{}), closing: make(chan struct{})}
	hello := contracts.MindRequest{MindHello: &contracts.MindHello{ProtocolVersion: contracts.CurrentProtocolVersion, Beginning: o.Beginning, After: o.After}}
	if err := l.write(ctx, hello); err != nil {
		_ = conn.CloseNow()
		return nil, none, err
	}
	first, err := l.read(ctx)
	if err == nil && first.MindRefusal != nil {
		err = refusal(first.MindRefusal)
	}
	if err == nil && (first.MindWelcome == nil || first.MindWelcome.WorldID != o.WorldID || first.MindWelcome.CreatureID != o.CreatureID) {
		err = errors.New("link: the world did not welcome this creature")
	}
	if err != nil {
		_ = conn.CloseNow()
		return nil, none, err
	}
	go l.listen()
	go l.deliver()
	return l, *first.MindWelcome, nil
}

func refusal(r *contracts.MindRefusal) error {
	if r.Error.Code == contracts.ErrorCodeUnavailable {
		return fmt.Errorf("link: %s", r.Error.Message)
	}
	if r.Error.Code == contracts.ErrorCodeConflict && r.Error.Message == otherWorld {
		return ErrOtherWorld
	}
	return fmt.Errorf("%w: %s: %s", ErrRefused, r.Error.Code, r.Error.Message)
}

// Heard delivers what happened to the creature, in order. It closes when the
// link has ended and all is told. A mind deep in thought may leave it unread:
// the news waits, and holds up nothing else. Always Close the link.
func (l *Link) Heard() <-chan contracts.MindHeard { return l.heard }

// Ended closes when the link ends; Err then says why.
func (l *Link) Ended() <-chan struct{} { return l.ended }

// Err is why the link ended, nil while it is open.
func (l *Link) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

// Tell shows the world's server what the mind shows of itself. It gets no
// reply.
func (l *Link) Tell(ctx context.Context, p contracts.MindPanel) error {
	return l.write(ctx, contracts.MindRequest{MindTell: &contracts.MindTell{Panel: p}})
}

// Close leaves the world. The creature dozes some seconds later.
func (l *Link) Close() {
	l.leave.Do(func() { close(l.closing) })
	_ = l.conn.Close(websocket.StatusNormalClosure, "the mind leaves")
	<-l.ended
}

// Look returns what the creature can see now, and up to where the world is
// saved.
func (l *Link) Look(ctx context.Context) (contracts.MindSeen, error) {
	r, err := l.ask(ctx, func(id int64) contracts.MindRequest {
		return contracts.MindRequest{MindLook: &contracts.MindLook{ID: contracts.MindRequestID(id)}}
	})
	if err != nil {
		return contracts.MindSeen{}, err
	}
	if r.MindSeen == nil {
		return contracts.MindSeen{}, errors.New("link: the world answered a look with something else")
	}
	return *r.MindSeen, nil
}

// Act asks for one action and returns what the world made of the request. An
// error does not say whether the world took it: ask again with the same ID.
func (l *Link) Act(ctx context.Context, cmd contracts.ActionCommand) (contracts.ActionOutcome, error) {
	r, err := l.ask(ctx, func(id int64) contracts.MindRequest {
		return contracts.MindRequest{MindAct: &contracts.MindAct{ID: contracts.MindRequestID(id), Command: cmd}}
	})
	if err != nil {
		return contracts.ActionOutcome{}, err
	}
	if r.MindOutcome == nil || r.MindOutcome.Outcome.CommandID != cmd.CommandID {
		return contracts.ActionOutcome{}, errors.New("link: the world answered an action with something else")
	}
	return r.MindOutcome.Outcome, nil
}

func (l *Link) ask(ctx context.Context, request func(int64) contracts.MindRequest) (contracts.MindReply, error) {
	reply := make(chan contracts.MindReply, 1)
	l.mu.Lock()
	if l.err != nil {
		defer l.mu.Unlock()
		return contracts.MindReply{}, l.err
	}
	l.next++
	id := l.next
	l.waiting[id] = reply
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		delete(l.waiting, id)
		l.mu.Unlock()
	}()
	if err := l.write(ctx, request(id)); err != nil {
		return contracts.MindReply{}, err
	}
	select {
	case r := <-reply:
		if r.MindRefusal != nil {
			return r, refusal(r.MindRefusal)
		}
		return r, nil
	case <-l.ended:
		return contracts.MindReply{}, l.Err()
	case <-ctx.Done():
		return contracts.MindReply{}, ctx.Err()
	}
}

// listen hands each reply to who waits for it until the connection ends.
func (l *Link) listen() {
	var err error
	for err == nil {
		var m contracts.MindReply
		if m, err = l.read(context.Background()); err != nil {
			break
		}
		var id int64
		switch {
		case m.MindHeard != nil:
			l.keep(*m.MindHeard)
			continue
		case m.MindSeen != nil:
			id = int64(m.MindSeen.ID)
		case m.MindOutcome != nil:
			id = int64(m.MindOutcome.ID)
		case m.MindRefusal != nil && m.MindRefusal.ID != nil:
			id = int64(*m.MindRefusal.ID)
		case m.MindRefusal != nil:
			err = refusal(m.MindRefusal)
			continue
		}
		l.mu.Lock()
		reply := l.waiting[id]
		delete(l.waiting, id)
		l.mu.Unlock()
		if reply != nil {
			reply <- m
		}
	}
	_ = l.conn.CloseNow()
	l.mu.Lock()
	l.err = fmt.Errorf("link: ended: %w", err)
	l.mu.Unlock()
	close(l.ended)
}

// keep queues news. A message without events only moves the marks of the one
// before it, so a long silence costs no memory.
func (l *Link) keep(h contracts.MindHeard) {
	l.mu.Lock()
	if n := len(l.news); n > 0 && len(h.Events) == 0 {
		last := &l.news[n-1]
		last.Cursor, last.Tick, last.SavedTick = h.Cursor, h.Tick, h.SavedTick
	} else {
		l.news = append(l.news, h)
	}
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// deliver hands the news to whoever reads Heard, until Close, or until the
// link has ended and nothing is left.
func (l *Link) deliver() {
	defer close(l.heard)
	for {
		l.mu.Lock()
		var h contracts.MindHeard
		n := len(l.news)
		if n > 0 {
			h, l.news = l.news[0], l.news[1:]
		}
		over := l.err != nil
		l.mu.Unlock()
		switch {
		case n > 0:
			select {
			case l.heard <- h:
			case <-l.closing:
				return
			}
		case over:
			return
		default:
			select {
			case <-l.wake:
			case <-l.ended:
			case <-l.closing:
				return
			}
		}
	}
}

func (l *Link) read(ctx context.Context) (contracts.MindReply, error) {
	_, data, err := l.conn.Read(ctx)
	if err != nil {
		return contracts.MindReply{}, err
	}
	return contracts.Decode[contracts.MindReply](data)
}

func (l *Link) write(ctx context.Context, m contracts.MindRequest) error {
	data, err := contracts.Encode(m)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return l.conn.Write(ctx, websocket.MessageText, data)
}
