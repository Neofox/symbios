package runtime_test

import (
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

// oakWalk walks the creature to the old oak, far enough to span many ticks.
func oakWalk(id contracts.CommandID) contracts.ActionCommand {
	cmd := moveCommand(id)
	oak, within := contracts.EntityID("ent_000011"), 1.5
	cmd.Action.MoveToParams = &contracts.MoveToParams{TargetEntityID: &oak, ArriveWithinMeters: &within}
	return cmd
}

// drain takes every queued frame without blocking and requires each to encode
// as a valid StreamMessage.
func drain(t *testing.T, sub *runtime.Subscription) []*runtime.Frame {
	t.Helper()
	var out []*runtime.Frame
	for {
		select {
		case f := <-sub.Frames():
			if _, err := f.JSON(); err != nil {
				t.Fatalf("frame %s violates its contract: %v", f.Message.Type(), err)
			}
			out = append(out, f)
		default:
			return out
		}
	}
}

// observer applies frames the way StreamTracker and WorldStore do (ADR 0005
// rule 2) and fails on any gap, so a test can compare its projection with a
// later snapshot.
type observer struct {
	t      *testing.T
	snap   contracts.WorldSnapshot
	ready  bool
	cursor contracts.EventCursor
	deltas int
	events []contracts.WorldEvent
}

func (o *observer) apply(frames []*runtime.Frame) {
	o.t.Helper()
	for _, f := range frames {
		m := f.Message
		switch {
		case m.SnapshotMessage != nil:
			o.snap, o.ready, o.cursor = m.SnapshotMessage.Snapshot, true, m.SnapshotMessage.Snapshot.EventCursor
			o.checkState(f)
		case m.EventMessage != nil:
			e := m.EventMessage.Event
			if !o.ready || contracts.EventCursor(e.Seq) != o.cursor+1 {
				o.t.Fatalf("event seq %d after cursor %d", e.Seq, o.cursor)
			}
			o.cursor = contracts.EventCursor(e.Seq)
			o.events = append(o.events, e)
			if f.State != nil {
				o.t.Fatal("event frames carry no heartbeat state")
			}
		case m.DeltaMessage != nil:
			d := m.DeltaMessage.Delta
			if !o.ready || d.Epoch != o.snap.Epoch || d.BaseRevision != o.snap.Revision || d.Revision != d.BaseRevision+1 {
				o.t.Fatalf("delta %d -> %d on revision %d", d.BaseRevision, d.Revision, o.snap.Revision)
			}
			applyDelta(o.t, &o.snap, d)
			o.snap.EventCursor = o.cursor
			o.deltas++
			// Rule 3-4: the delta's state counts every event committed with
			// it, and checkState requires all of them to have arrived first.
			o.checkState(f)
		default:
			o.t.Fatalf("unexpected frame %s", m.Type())
		}
	}
}

func (o *observer) checkState(f *runtime.Frame) {
	o.t.Helper()
	s := f.State
	if s == nil || s.Revision != o.snap.Revision || s.Tick != o.snap.Tick || s.EventCursor != o.cursor {
		o.t.Fatalf("frame state %+v does not match revision %d tick %d cursor %d", s, o.snap.Revision, o.snap.Tick, o.cursor)
	}
}

func applyDelta(t *testing.T, s *contracts.WorldSnapshot, d contracts.EntityDelta) {
	t.Helper()
	byID := map[contracts.EntityID]contracts.Entity{}
	for _, e := range s.Entities {
		byID[e.ID] = e
	}
	for _, e := range d.Upserts {
		byID[e.ID] = e
	}
	for _, p := range d.Poses {
		e, ok := byID[p.EntityID]
		if !ok {
			t.Fatalf("pose for unknown entity %s", p.EntityID)
		}
		if p.SpeedMetersPerSecond < 0 || p.SpeedMetersPerSecond > 20 {
			t.Fatalf("pose speed %v out of range", p.SpeedMetersPerSecond)
		}
		e.Transform, e.Activity = p.Transform, p.Activity
		byID[p.EntityID] = e
	}
	for _, id := range d.Removals {
		delete(byID, id)
	}
	s.Entities = s.Entities[:0:0]
	for _, id := range slices.Sorted(func(yield func(contracts.EntityID) bool) {
		for id := range byID {
			if !yield(id) {
				return
			}
		}
	}) {
		s.Entities = append(s.Entities, byID[id])
	}
	if d.Environment != nil {
		s.Environment = *d.Environment
	}
	if d.Status != nil {
		s.Status = *d.Status
	}
	s.Revision, s.Tick, s.SimMillis = d.Revision, d.Tick, d.SimMillis
}

func sameProjection(t *testing.T, got, want contracts.WorldSnapshot) {
	t.Helper()
	got.WallUnixMillis, want.WallUnixMillis = 0, 0
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("deltas drifted from the snapshot\n got: %+v\nwant: %+v", got, want)
	}
}

func TestSubscriptionStartsWithASnapshotAndChainsDeltas(t *testing.T) {
	r := newRuntime(t)
	for range 3 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	sub := r.Subscribe(256)
	defer sub.Close()
	if r.Subscribers() != 1 {
		t.Fatalf("subscribers %d", r.Subscribers())
	}
	frames := drain(t, sub)
	if len(frames) != 1 || frames[0].Message.SnapshotMessage == nil || frames[0].Message.SnapshotMessage.Snapshot.Revision != 3 {
		t.Fatalf("first frames: %d", len(frames))
	}
	o := &observer{t: t}
	o.apply(frames)
	for range 4 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	o.apply(drain(t, sub))
	if o.deltas != 4 {
		t.Fatalf("%d deltas for 4 ticks", o.deltas)
	}
	sameProjection(t, o.snap, r.Snapshot())
	sub.Close()
	if r.Subscribers() != 0 {
		t.Fatal("close did not unsubscribe")
	}
}

func TestDeltasAndEventsReproduceTheSnapshot(t *testing.T) {
	r := movingRuntime(t, runtime.NewMemoryEventLog())
	sub := r.Subscribe(256)
	defer sub.Close()
	o := &observer{t: t}
	o.apply(drain(t, sub))

	submit(t, r, oakWalk("cmd_walk0001"))
	moving := false
	for range 30 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		frames := drain(t, sub)
		for _, f := range frames {
			if d := f.Message.DeltaMessage; d != nil {
				for _, p := range d.Delta.Poses {
					moving = moving || p.SpeedMetersPerSecond > 0
				}
			}
		}
		o.apply(frames)
	}
	if !moving {
		t.Fatal("a walking creature never reported a speed")
	}
	if err := r.SetPaused(t.Context(), true, "test"); err != nil {
		t.Fatal(err)
	}
	paused := drain(t, sub)
	o.apply(paused)
	last := paused[len(paused)-1].Message.DeltaMessage
	if last == nil || last.Delta.Status == nil || last.Delta.Status.Simulation != contracts.SimulationStatePaused {
		t.Fatal("pause did not publish a status delta")
	}
	for _, p := range last.Delta.Poses {
		if p.SpeedMetersPerSecond != 0 {
			t.Fatalf("paused pose still moves at %v", p.SpeedMetersPerSecond)
		}
	}
	if err := r.SetPaused(t.Context(), false, "test"); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	o.apply(drain(t, sub))
	sameProjection(t, o.snap, r.Snapshot())
	kinds := map[contracts.ActionStatus]bool{}
	for _, e := range o.events {
		if c := e.Payload.ActionStatusChangedEvent; c != nil {
			kinds[c.Status] = true
		}
	}
	if !kinds[contracts.ActionStatusAccepted] || !kinds[contracts.ActionStatusRunning] || !kinds[contracts.ActionStatusCompleted] {
		t.Fatalf("walk events streamed: %v", kinds)
	}
	if o.snap.EventCursor != r.Snapshot().EventCursor {
		t.Fatalf("event cursor %d, log %d", o.snap.EventCursor, r.Snapshot().EventCursor)
	}
}

func TestStalledSubscriberIsDroppedWithoutBlockingTicks(t *testing.T) {
	r := newRuntime(t)
	stalled := r.Subscribe(256)
	defer stalled.Close()
	healthy := r.Subscribe(256)
	defer healthy.Close()
	o := &observer{t: t}
	droppedAt := 0
	for i := range 300 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		o.apply(drain(t, healthy))
		select {
		case <-stalled.Dropped():
			if droppedAt == 0 {
				droppedAt = i + 1
			}
		default:
		}
	}
	// The queue holds the snapshot and 255 deltas; the 256th delta overflows it.
	if droppedAt != 256 {
		t.Fatalf("stalled subscriber dropped at tick %d, want 256", droppedAt)
	}
	select {
	case <-healthy.Dropped():
		t.Fatal("the healthy subscriber was dropped")
	default:
	}
	if r.Subscribers() != 1 || o.deltas != 300 {
		t.Fatalf("subscribers %d, healthy deltas %d", r.Subscribers(), o.deltas)
	}
	stalled.Resync() // after a drop: a no-op, never a panic or a block
}

func TestResyncQueuesAFreshSnapshotInOrder(t *testing.T) {
	r := newRuntime(t)
	sub := r.Subscribe(256)
	defer sub.Close()
	o := &observer{t: t}
	o.apply(drain(t, sub))
	for range 2 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	sub.Resync()
	if err := r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	frames := drain(t, sub)
	if len(frames) != 4 || frames[2].Message.SnapshotMessage == nil || frames[2].Message.SnapshotMessage.Snapshot.Revision != 2 {
		t.Fatalf("resync frames: %d", len(frames))
	}
	o.apply(frames)
	sameProjection(t, o.snap, r.Snapshot())
}

func TestStartPublishesItsEventWithoutARevision(t *testing.T) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	r, err := runtime.New(runtime.Config{}, data, nil, runtime.NewMemoryEventLog())
	if err != nil {
		t.Fatal(err)
	}
	sub := r.Subscribe(256)
	defer sub.Close()
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	o := &observer{t: t}
	o.apply(drain(t, sub))
	if len(o.events) != 1 || o.events[0].Payload.WorldStartedEvent == nil || o.deltas != 0 {
		t.Fatalf("start frames: %d events, %d deltas", len(o.events), o.deltas)
	}
}

// E3 and ADR 0005 rule 4: the tick that completes the staged dig publishes the
// dig's blocks_changed, its inventory_changed and its completed status, in
// that order, then the one delta. The delta frame's state is what the API
// copies into the next heartbeat, so that heartbeat carries the stamped
// summary revision.
func TestEditTickPublishesEventsBeforeDelta(t *testing.T) {
	r, err := runtime.New(runtime.StagedConfig(), runtime.StagedIsland(t), nil, runtime.NewMemoryEventLog())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	sub := r.Subscribe(1024)
	defer sub.Close()
	o := &observer{t: t}
	o.apply(drain(t, sub))
	script := runtime.NewCommandScript(runtime.StagedCommands())
	pump := func() {
		t.Helper()
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		o.apply(drain(t, sub))
	}
	pump()
	dig := runtime.StagedDigID()
	for range 300 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		frames := drain(t, sub)
		o.apply(frames)
		if out, _ := r.Outcome(dig); out.Status != contracts.ActionStatusCompleted {
			pump()
			continue
		}
		if len(frames) != 4 || frames[0].Message.EventMessage == nil || frames[1].Message.EventMessage == nil ||
			frames[2].Message.EventMessage == nil || frames[3].Message.DeltaMessage == nil {
			kinds := make([]string, len(frames))
			for i, f := range frames {
				kinds[i] = f.Message.Type()
			}
			t.Fatalf("the dig's completing tick published %v, want three events then a delta", kinds)
		}
		edit, inventory, done := frames[0].Message.EventMessage.Event, frames[1].Message.EventMessage.Event, frames[2].Message.EventMessage.Event
		n := edit.Seq
		if b := edit.Payload.BlocksChangedEvent; b == nil || b.Cause != contracts.BlockChangeCauseDig {
			t.Fatalf("first event %+v, want the dig's blocks_changed", edit.Payload)
		}
		if i := inventory.Payload.InventoryChangedEvent; inventory.Seq != n+1 || i == nil || i.ItemType != "block.stone" || i.Delta != 1 {
			t.Fatalf("second event %d %+v, want block.stone +1 at %d", inventory.Seq, inventory.Payload, n+1)
		}
		if s := done.Payload.ActionStatusChangedEvent; done.Seq != n+2 || s == nil || s.CommandID != dig || s.Status != contracts.ActionStatusCompleted {
			t.Fatalf("third event %d %+v, want the dig completed at %d", done.Seq, done.Payload, n+2)
		}
		for _, e := range []contracts.WorldEvent{edit, inventory, done} {
			if e.CorrelationID == nil || *e.CorrelationID != contracts.CorrelationID(dig) {
				t.Fatalf("event %d correlation %v, want %s", e.Seq, e.CorrelationID, dig)
			}
		}
		if s := frames[3].State; s.Blocks.Revision != contracts.EventCursor(n) || s.EventCursor != contracts.EventCursor(n+2) || s.Blocks != r.Snapshot().Blocks {
			t.Fatalf("delta state %+v, want blocks revision %d at cursor %d", *s, n, n+2)
		}
		return
	}
	t.Fatal("the staged dig never completed")
}
