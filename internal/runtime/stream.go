package runtime

import (
	"math"
	"reflect"
	"slices"
	"sync"

	"symbios/generated/go/contracts"
)

// Stream publication (ADR 0005). Every change that bumps the revision calls
// publish while it still holds mu, so frames reach each subscriber's queue in
// commit order: a change's durable events, then a delta (or snapshot when
// too large). A snapshot for a new or resyncing subscriber
// is taken and queued under the same lock, so it falls between two revisions
// like any other frame. Under mu the runtime only diffs the projection and
// makes non-blocking sends; encoding and socket writes belong to the reader of
// the queue. A subscriber whose queue is full is dropped, never waited for.

// maxSpeedMetersPerSecond is PoseUpdate's schema bound.
const maxSpeedMetersPerSecond = 20

// Frame is one stream message, shared by every subscriber it is sent to. It is
// immutable once queued.
type Frame struct {
	Message contracts.StreamMessage
	// State is the stream position once Message is applied: set on snapshot and
	// delta frames, nil on event frames. A heartbeat may report it only after
	// the frame itself was written.
	State *StreamState

	once sync.Once
	data []byte
	err  error
}

// JSON encodes and validates the message once, outside the runtime lock.
func (f *Frame) JSON() ([]byte, error) {
	f.once.Do(func() { f.data, f.err = contracts.Encode(f.Message) })
	return f.data, f.err
}

// StreamState holds the cursors a heartbeat carries besides epoch and time.
type StreamState struct {
	Tick        contracts.Tick
	Revision    contracts.Revision
	EventCursor contracts.EventCursor
	Blocks      contracts.BlockSummary
}

type subscriber struct {
	frames  chan *Frame
	dropped chan struct{}
	gone    bool // dropped or closed; guarded by Runtime.mu
}

// Subscription is one observer's ordered, bounded frame queue.
type Subscription struct {
	r *Runtime
	s *subscriber
}

// Subscribe registers an observer whose queue holds up to queue frames. The
// first frame is a snapshot of the current revision.
func (r *Runtime) Subscribe(queue int) *Subscription {
	s := &subscriber{frames: make(chan *Frame, max(queue, 1)), dropped: make(chan struct{})}
	r.mu.Lock()
	defer r.mu.Unlock()
	snap := r.snapshot()
	if r.published == nil {
		r.published = project(snap, nil, false, r.manifest.Clock.StepMillis)
	}
	r.subs = append(r.subs, s)
	s.frames <- snapshotFrame(snap)
	return &Subscription{r: r, s: s}
}

// Subscribers counts the observers currently subscribed.
func (r *Runtime) Subscribers() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.subs)
}

// Frames is the queue, in publication order.
func (s *Subscription) Frames() <-chan *Frame { return s.s.frames }

// Dropped is closed when the runtime dropped the subscriber because its queue
// was full. Frames still queued are stale: close the connection.
func (s *Subscription) Dropped() <-chan struct{} { return s.s.dropped }

// Resync queues a fresh snapshot behind the frames already queued. It does
// nothing once the subscription was dropped or closed.
func (s *Subscription) Resync() {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	if !s.s.gone {
		s.r.send(s.s, snapshotFrame(s.r.snapshot()))
	}
}

// Close unsubscribes. It is idempotent.
func (s *Subscription) Close() {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	s.r.remove(s.s)
}

func (r *Runtime) remove(s *subscriber) {
	if s.gone {
		return
	}
	s.gone = true
	r.subs = slices.DeleteFunc(r.subs, func(x *subscriber) bool { return x == s })
	if len(r.subs) == 0 {
		r.published = nil
	}
}

// send queues f without blocking. A full queue drops the subscriber.
func (r *Runtime) send(s *subscriber, f *Frame) {
	select {
	case s.frames <- f:
	default:
		r.remove(s)
		close(s.dropped)
	}
}

// publish is the only place the revision changes. Callers hold mu and call it
// after events committed and the state they describe is installed. bump is
// false for commits that change nothing observers see (Start, a replay).
func (r *Runtime) publish(events []contracts.WorldEvent, bump bool) {
	if bump {
		r.revision++
	}
	if len(r.subs) == 0 {
		r.published = nil
		return
	}
	frames := make([]*Frame, 0, len(events)+1)
	for _, e := range events {
		frames = append(frames, &Frame{Message: contracts.StreamMessage{EventMessage: &contracts.EventMessage{Event: e}}})
	}
	if bump {
		snap := r.snapshot()
		next := project(snap, r.published, r.paused, r.manifest.Clock.StepMillis)
		delta := diff(r.published, next)
		// EntityDelta bounds each list separately. Never expose a partial
		// revision. WorldSnapshot fits the kernel's 4,096-entity limit.
		const maxDeltaItems = 1024
		if max(len(delta.Upserts), len(delta.Poses), len(delta.Removals)) > maxDeltaItems {
			frames = append(frames, snapshotFrame(snap))
			clear(next.speeds) // a snapshot starts the observer at rest
		} else {
			delta.WorldID, delta.Epoch, delta.SimMillis = snap.WorldID, snap.Epoch, snap.SimMillis
			frames = append(frames, &Frame{Message: contracts.StreamMessage{DeltaMessage: &contracts.DeltaMessage{Delta: delta}}, State: stateOf(snap)})
		}
		r.published = next
	}
	for _, s := range slices.Clone(r.subs) {
		// Reserve the entire commit, including its projection, before sending
		// any part. All writers hold mu. Readers can only free more slots.
		if cap(s.frames)-len(s.frames) < len(frames) {
			r.remove(s)
			close(s.dropped)
			continue
		}
		for _, f := range frames {
			s.frames <- f
		}
	}
}

func snapshotFrame(snap contracts.WorldSnapshot) *Frame {
	return &Frame{Message: contracts.StreamMessage{SnapshotMessage: &contracts.SnapshotMessage{Snapshot: snap}}, State: stateOf(snap)}
}

func stateOf(snap contracts.WorldSnapshot) *StreamState {
	return &StreamState{Tick: snap.Tick, Revision: snap.Revision, EventCursor: snap.EventCursor, Blocks: snap.Blocks}
}

// projection is the observer view the last delta (or snapshot) described,
// plus each entity's speed, which only PoseUpdate carries. Its values are
// never mutated: frames share them.
type projection struct {
	revision contracts.Revision
	tick     contracts.Tick
	order    []contracts.EntityID // ascending
	entities map[contracts.EntityID]contracts.Entity
	speeds   map[contracts.EntityID]float64
	env      contracts.Environment
	status   contracts.RuntimeStatus
}

// project builds the projection of snap. Speed is the distance an entity moved
// since prev over the simulated time between them, clamped to the schema's
// [0, 20] m/s. A paused world reports 0. A change that does not advance the
// tick keeps the previous speed.
func project(snap contracts.WorldSnapshot, prev *projection, paused bool, stepMillis int64) *projection {
	p := &projection{revision: snap.Revision, tick: snap.Tick, env: snap.Environment, status: snap.Status,
		order:    make([]contracts.EntityID, 0, len(snap.Entities)),
		entities: make(map[contracts.EntityID]contracts.Entity, len(snap.Entities)),
		speeds:   make(map[contracts.EntityID]float64, len(snap.Entities))}
	for _, e := range snap.Entities {
		p.order = append(p.order, e.ID)
		p.entities[e.ID] = e
		if prev == nil || paused {
			continue
		}
		old, ok := prev.entities[e.ID]
		switch {
		case !ok:
		case snap.Tick > prev.tick:
			a, b := old.Transform.Position, e.Transform.Position
			seconds := float64(snap.Tick-prev.tick) * float64(stepMillis) / 1000
			if v := math.Sqrt((b.X-a.X)*(b.X-a.X)+(b.Y-a.Y)*(b.Y-a.Y)+(b.Z-a.Z)*(b.Z-a.Z)) / seconds; v > 0 {
				p.speeds[e.ID] = min(v, maxSpeedMetersPerSecond)
			}
		default:
			p.speeds[e.ID] = prev.speeds[e.ID]
		}
	}
	return p
}

// diff describes next relative to prev: new or otherwise changed entities as
// upserts, transform, speed or activity changes as poses, missing entities as
// removals, and environment or status when they changed.
func diff(prev, next *projection) contracts.EntityDelta {
	d := contracts.EntityDelta{Revision: next.revision, BaseRevision: prev.revision, Tick: next.tick}
	for _, id := range next.order {
		cur := next.entities[id]
		old, ok := prev.entities[id]
		if !ok {
			d.Upserts = append(d.Upserts, cur)
			continue
		}
		if !reflect.DeepEqual(body(old), body(cur)) {
			d.Upserts = append(d.Upserts, cur)
		}
		if old.Transform != cur.Transform || !reflect.DeepEqual(old.Activity, cur.Activity) || prev.speeds[id] != next.speeds[id] {
			d.Poses = append(d.Poses, contracts.PoseUpdate{EntityID: id, Transform: cur.Transform,
				SpeedMetersPerSecond: next.speeds[id], Activity: cur.Activity})
		}
	}
	for _, id := range prev.order {
		if _, ok := next.entities[id]; !ok {
			d.Removals = append(d.Removals, id)
		}
	}
	if !reflect.DeepEqual(prev.env, next.env) {
		env := next.env
		d.Environment = &env
	}
	if prev.status != next.status {
		status := next.status
		d.Status = &status
	}
	return d
}

// body is an entity without the fields a PoseUpdate replaces.
func body(e contracts.Entity) contracts.Entity {
	e.Transform, e.Activity = contracts.Transform{}, nil
	return e
}
