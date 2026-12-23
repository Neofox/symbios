package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

// The door for a creature's mind (ADR 0028):
// GET /v1/worlds/{worldId}/creatures/{creatureId}/mind, a WebSocket.
//
// While it is open the mind is connected. The mind says hello, and is told
// what happened to its creature since the event it names. Then it looks and
// acts, one request after the other. It is told of new events as they are
// saved, and at least once a second how far the world is saved.
//
// The world never waits for a mind. Requests are taken at doorRequestsPerSecond
// at most: a mind that asks faster waits, before anything reaches the world.
// Each creature has one mind. A second connection with the key takes the
// place of the first, which is then most likely the dead half of a lost one.
const (
	doorRequestsPerSecond = 20
	doorBurst             = 5
	doorHelloCost         = 5 // a connection writes events, so it costs more than a look
	maxMindRequest        = 64 << 10
	doorHelloWait         = 10 * time.Second
	doorWriteWait         = 5 * time.Second
	doorPing              = 2 * time.Second
	doorPageLimit         = 500
	doorNews              = time.Second // the longest silence about the saved tick
)

// The reasons to end a visit from this side. The mind is told each of them.
var (
	errMindReplaced = &doorRefusal{Code: contracts.ErrorCodeConflict, Message: "another connection of this mind took its place"}
	errWorldStops   = &doorRefusal{Code: contracts.ErrorCodeUnavailable, Message: "the world stops"}
)

// doorway keeps which connection is each creature's mind, and how fast each
// mind may ask, over all its connections. Its lock also orders the presence
// the world is told.
type doorway struct {
	mu     sync.Mutex
	minds  map[contracts.EntityID]*visit
	shut   bool
	visits sync.WaitGroup

	paceMu sync.Mutex
	due    map[contracts.EntityID]time.Time
}

// visit is one connection. end takes the first reason to end it.
type visit struct{ end chan *doorRefusal }

func newVisit() *visit { return &visit{end: make(chan *doorRefusal, 1)} }

func (v *visit) finish(why *doorRefusal) {
	select {
	case v.end <- why:
	default:
	}
}

// turn books cost requests for the creature's mind and returns how long it
// has to wait for them. An idle mind saves up doorBurst requests.
func (d *doorway) turn(id contracts.EntityID, cost int) time.Duration {
	const each = time.Second / doorRequestsPerSecond
	d.paceMu.Lock()
	defer d.paceMu.Unlock()
	if d.due == nil {
		d.due = map[contracts.EntityID]time.Time{}
	}
	now := time.Now()
	due := d.due[id]
	if saved := now.Add(-doorBurst * each); due.Before(saved) {
		due = saved
	}
	due = due.Add(time.Duration(cost) * each)
	d.due[id] = due
	return due.Sub(now)
}

// enter makes v the creature's mind, in place of any other.
func (d *doorway) enter(ctx context.Context, rt *runtime.Runtime, id contracts.EntityID, v *visit) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.shut {
		return errWorldStops
	}
	if err := rt.SetMindPresence(ctx, id, contracts.MindPresenceConnected); err != nil {
		return err
	}
	if old := d.minds[id]; old != nil {
		old.finish(errMindReplaced)
	}
	if d.minds == nil {
		d.minds = map[contracts.EntityID]*visit{}
	}
	d.minds[id] = v
	d.visits.Add(1)
	return nil
}

// exit tells the world that the mind left, unless another has its place.
func (d *doorway) exit(rt *runtime.Runtime, id contracts.EntityID, v *visit) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	defer d.visits.Done()
	if d.minds[id] != v {
		return nil
	}
	delete(d.minds, id)
	// However long the store takes: a leaving that is not recorded would keep
	// the body awake. The commit has a time limit of its own.
	return rt.SetMindPresence(context.Background(), id, contracts.MindPresenceAway)
}

// CloseDoors sends every mind away and waits until the world has recorded it.
// Nothing comes in after it. Call it before the event log closes:
// http.Server.Shutdown does not wait for WebSockets.
func (s *Server) CloseDoors() {
	s.doors.mu.Lock()
	s.doors.shut = true
	for _, v := range s.doors.minds {
		v.finish(errWorldStops)
	}
	s.doors.mu.Unlock()
	s.doors.visits.Wait()
}

// noticed reports whether e is something creature id's own body notices. A
// mind must learn everything else by looking: a kiln that is done far away, a
// tree's exact crop, the blocks of a landslide.
func noticed(e contracts.WorldEvent, id contracts.EntityID) bool {
	switch p := e.Payload; {
	case p.ActionStatusChangedEvent != nil, p.InspectedEvent != nil, p.WaterTransferredEvent != nil:
		// Its own doing. Another's action may name it as a target.
		return e.ActorID != nil && *e.ActorID == id
	case p.MindPresenceChangedEvent != nil:
		return p.MindPresenceChangedEvent.CreatureID == id
	case p.DozeChangedEvent != nil:
		return p.DozeChangedEvent.CreatureID == id
	case p.InventoryChangedEvent != nil:
		return p.InventoryChangedEvent.EntityID == id
	}
	return false
}

// creatureKey requires "Authorization: Bearer <SYMBIOS_CREATURE_KEY>".
func (s *Server) creatureKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.CreatureKey == "" {
			s.fail(w, http.StatusForbidden, contracts.ErrorCodeForbidden, "no mind can connect (SYMBIOS_CREATURE_KEY unset)")
			return
		}
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		want, have := sha256.Sum256([]byte(s.CreatureKey)), sha256.Sum256([]byte(got))
		if !ok || subtle.ConstantTimeCompare(want[:], have[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="symbios-creature"`)
			s.fail(w, http.StatusUnauthorized, contracts.ErrorCodeUnauthorized, "missing or invalid creature key")
			return
		}
		next(w, r)
	}
}

func (s *Server) mind(w http.ResponseWriter, r *http.Request) {
	if !s.world(w, r) {
		return
	}
	id := contracts.EntityID(r.PathValue("creatureId"))
	if !s.Runtime.HasMind(id) {
		s.fail(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "no such creature, or its world is driven by a script")
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.logger().Warn("api: mind handshake refused", "err", err)
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(maxMindRequest)

	d := &doorVisit{s: s, conn: conn, id: id}
	err = d.serve(r.Context(), newVisit())
	code, reason := websocket.StatusInternalError, "the door closed"
	var refused *doorRefusal
	switch {
	case websocket.CloseStatus(err) == websocket.StatusNormalClosure, websocket.CloseStatus(err) == websocket.StatusGoingAway:
		return
	case errors.As(err, &refused):
		code, reason = websocket.StatusPolicyViolation, refused.Message
	case errors.Is(err, errContractFrame):
		s.logger().Error("api: mind reply violates contract", "err", err)
	}
	s.logger().Info("api: mind connection ended", "creature", id, "reason", reason)
	_ = conn.Close(code, reason)
}

// doorRefusal ends a connection with an error the mind is told.
type doorRefusal contracts.APIError

func (e *doorRefusal) Error() string { return e.Message }

type doorVisit struct {
	s     *Server
	conn  *websocket.Conn
	id    contracts.EntityID
	alive atomic.Int64 // when the last message came in, in Unix nanoseconds
}

// refuse tells the mind why its connection ends. It must come before the
// connection's reads are cancelled, because that cuts the socket.
func (d *doorVisit) refuse(why *doorRefusal) error {
	_ = d.write(context.Background(), contracts.MindReply{MindRefusal: &contracts.MindRefusal{Error: contracts.APIError(*why)}})
	return why
}

func (d *doorVisit) serve(ctx context.Context, v *visit) error {
	rt := d.s.Runtime
	hello, err := d.hello(ctx)
	if err == nil {
		select {
		case <-time.After(d.s.doors.turn(d.id, doorHelloCost)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	var refused *doorRefusal
	if errors.As(err, &refused) {
		return d.refuse(refused)
	} else if err != nil {
		return err
	}
	if err := d.s.doors.enter(ctx, rt, d.id, v); errors.As(err, &refused) {
		return d.refuse(refused)
	} else if err != nil {
		return err
	}
	defer func() {
		if err := d.s.doors.exit(rt, d.id, v); err != nil && !errors.Is(err, runtime.ErrRuntimeFailed) {
			d.s.logger().Error("api: a mind's leaving was not recorded", "creature", d.id, "err", err)
		}
	}()
	now, _ := rt.Progress()
	welcome := &contracts.MindWelcome{ProtocolVersion: contracts.CurrentProtocolVersion, WorldID: rt.WorldID(), CreatureID: d.id,
		Beginning: rt.Beginning(), Epoch: rt.Epoch(), StepMillis: rt.Manifest().Clock.StepMillis, Tick: now.Tick, SavedTick: now.SavedTick}
	if err := d.write(ctx, contracts.MindReply{MindWelcome: welcome}); err != nil {
		return err
	}

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	ended := make(chan error, 3)
	for _, part := range []func(context.Context) error{d.answer, func(ctx context.Context) error { return d.tell(ctx, hello.After) }, d.ping} {
		go func() { ended <- part(ctx) }()
	}
	left := 3
	select {
	case why := <-v.end:
		err = why
	case err = <-ended:
		left--
	}
	if errors.As(err, &refused) {
		err = d.refuse(refused)
	}
	stop()
	for range left {
		<-ended
	}
	return err
}

// hello reads the first message and refuses a mind that does not belong here.
func (d *doorVisit) hello(ctx context.Context) (*contracts.MindHello, error) {
	ctx, cancel := context.WithTimeout(ctx, doorHelloWait)
	defer cancel()
	_, data, err := d.conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	d.alive.Store(time.Now().UnixNano())
	m, err := contracts.Decode[contracts.MindRequest](data)
	if err != nil || m.MindHello == nil {
		return nil, &doorRefusal{Code: contracts.ErrorCodeInvalidContract, Message: "the first message must be a hello"}
	}
	h := m.MindHello
	rt := d.s.Runtime
	switch now, _ := rt.Progress(); {
	case h.ProtocolVersion != contracts.CurrentProtocolVersion:
		return nil, &doorRefusal{Code: contracts.ErrorCodeIncompatibleVersion, Message: "this world speaks protocol " + string(contracts.CurrentProtocolVersion)}
	case h.Beginning != nil && *h.Beginning != rt.Beginning():
		return nil, &doorRefusal{Code: contracts.ErrorCodeConflict, Message: "this mind belongs to another world"}
	case h.Beginning == nil && h.After != 0:
		return nil, &doorRefusal{Code: contracts.ErrorCodeBadRequest, Message: "a mind that has heard of events must name its world"}
	case h.After > now.Cursor:
		return nil, &doorRefusal{Code: contracts.ErrorCodeConflict, Message: "this mind has heard of events that this world never saved"}
	}
	return h, nil
}

// answer takes the mind's requests one by one, never faster than the limit.
func (d *doorVisit) answer(ctx context.Context) error {
	for {
		_, data, err := d.conn.Read(ctx)
		if err != nil {
			return err
		}
		d.alive.Store(time.Now().UnixNano())
		select {
		case <-time.After(d.s.doors.turn(d.id, 1)):
		case <-ctx.Done():
			return ctx.Err()
		}
		m, err := contracts.Decode[contracts.MindRequest](data)
		if err != nil || m.MindHello != nil {
			return &doorRefusal{Code: contracts.ErrorCodeInvalidContract, Message: "not a look or an action"}
		}
		reply, err := d.reply(ctx, m)
		if err != nil {
			return err
		}
		if err := d.write(ctx, reply); err != nil {
			return err
		}
	}
}

func (d *doorVisit) reply(ctx context.Context, m contracts.MindRequest) (contracts.MindReply, error) {
	rt := d.s.Runtime
	if look := m.MindLook; look != nil {
		seen, err := rt.See(d.id)
		if err != nil {
			return contracts.MindReply{}, err
		}
		now, _ := rt.Progress()
		return contracts.MindReply{MindSeen: &contracts.MindSeen{ID: look.ID, SavedTick: now.SavedTick, Observation: seen}}, nil
	}
	act := m.MindAct
	if c := act.Command; c.CreatureID != d.id || c.WorldID != rt.WorldID() || c.Issuer != contracts.CommandIssuerMind {
		return contracts.MindReply{MindRefusal: &contracts.MindRefusal{ID: &act.ID,
			Error: contracts.APIError{Code: contracts.ErrorCodeForbidden, Message: "a mind acts for its own creature, in its own name"}}}, nil
	}
	cmd, known := rt.Mean(act.Command)
	if !known {
		return contracts.MindReply{MindRefusal: &contracts.MindRefusal{ID: &act.ID,
			Error: contracts.APIError{Code: contracts.ErrorCodeBadRequest, Message: "there is no item of that name"}}}, nil
	}
	// Once the world takes the command it finishes, even if the mind is gone.
	o, err := rt.SubmitAction(context.WithoutCancel(ctx), cmd)
	if err != nil {
		return contracts.MindReply{}, err
	}
	return contracts.MindReply{MindOutcome: &contracts.MindOutcome{ID: act.ID, Outcome: o}}, nil
}

// tell sends the creature's events after cursor, then each new one once it is
// saved, and the saved tick at least every doorNews.
func (d *doorVisit) tell(ctx context.Context, cursor contracts.EventCursor) error {
	rt, log := d.s.Runtime, d.s.Events
	told := contracts.Tick(-1)
	last := time.Now()
	for {
		now, saved := rt.Progress()
		events := []contracts.WorldEvent{}
		more := cursor < now.Cursor
		for more && len(events) == 0 {
			var page []contracts.WorldEvent
			var err error
			page, more, err = log.After(ctx, rt.WorldID(), cursor, doorPageLimit)
			if err != nil {
				return err
			}
			for _, e := range page {
				cursor = contracts.EventCursor(e.Seq)
				if noticed(e, d.id) {
					events = append(events, rt.Hear(e))
				}
			}
		}
		if len(events) > 0 || now.SavedTick > told && time.Since(last) >= doorNews || told < 0 {
			// Events read after now are saved at their own ticks.
			tick, savedTick := now.Tick, now.SavedTick
			if n := len(events); n > 0 {
				tick, savedTick = max(tick, events[n-1].Tick), max(savedTick, events[n-1].Tick)
			}
			heard := &contracts.MindHeard{Events: events, Cursor: cursor, Tick: tick, SavedTick: savedTick}
			if err := d.write(ctx, contracts.MindReply{MindHeard: heard}); err != nil {
				return err
			}
			told, last = savedTick, time.Now()
		}
		if more {
			continue
		}
		// A paused world saves nothing more, and its mind still learns that
		// the last ticks are safe.
		var due <-chan time.Time
		if now.SavedTick > told {
			due = time.After(doorNews - time.Since(last))
		}
		select {
		case <-saved:
		case <-due:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// ping finds a mind that vanished without a word. A mind whose requests still
// come in is alive, though its pong may wait behind them.
func (d *doorVisit) ping(ctx context.Context) error {
	t := time.NewTicker(doorPing)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			wait, cancel := context.WithTimeout(ctx, doorPing)
			err := d.conn.Ping(wait)
			cancel()
			if err != nil && time.Since(time.Unix(0, d.alive.Load())) > doorPing {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (d *doorVisit) write(ctx context.Context, m contracts.MindReply) error {
	data, err := contracts.Encode(m)
	if err != nil {
		return errors.Join(errContractFrame, err)
	}
	ctx, cancel := context.WithTimeout(ctx, doorWriteWait)
	defer cancel()
	return d.conn.Write(ctx, websocket.MessageText, data)
}
