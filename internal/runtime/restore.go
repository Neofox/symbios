package runtime

import (
	"context"
	"errors"
	"fmt"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// ErrReplayDiverged refuses a restart whose replay did not regenerate the
// logged events exactly (D1, D8). The error names the first seq that differs.
var ErrReplayDiverged = errors.New("runtime: replay diverged from the log")

// replayPage is how many logged events Restore reads per After call.
const replayPage = 4096

// Restore rebuilds a runtime from log (D1). It restores the latest checkpoint
// against data's bundle and the protocol, binds a kernel built from systems
// (as New orders them) to the restored state, so a changed schedule is
// refused with world.ErrScheduleChanged, and replays the log's tail after the
// checkpoint's cursor:
//   - world_started marks every mind as away, and is not drafted again;
//   - mind_presence_changed sets that mind's presence again, which drafts it;
//   - letter_posted by a visitor delivers that letter again, which drafts it;
//   - simulation_state_changed sets the paused flag;
//   - the first event of an admission (Admissions' FirstSeq) re-submits the
//     command through the world path (the paused path when paused);
//   - every other event is drafted again by the kernel's steps.
//
// Those five are the only inputs replay knows: world_started,
// simulation_state_changed, mind_presence_changed, a visitor's letter_posted
// and admissions. A future event that enters the
// log as an input (one no system drafts, such as an operator edit) is not
// regenerated, so replay refuses it as a divergence and the restart stops
// until replay learns to apply it.
//
// Before each logged event the world steps to its tick. Every event replay
// drafts goes through the commit path (seqs, command links, block stamps)
// into a sink that compares it with the logged one, wall time aside, and
// writes nothing; replay writes no checkpoint. A difference fails with
// ErrReplayDiverged naming the seq. The runtime resumes at the last durable
// tick, the later of the last logged event's and the checkpoint's, in a new
// epoch, paused if the log left it paused. It publishes nothing until Start
// commits world_started{restored}.
//
// Restore refuses, leaving log untouched: an empty log (start cold instead),
// a log with events and no checkpoint (D4), a checkpoint whose state and row
// disagree on the cursor, another bundle, schedule or protocol, and a
// diverged replay (D8).
func Restore(ctx context.Context, cfg Config, data WorldData, systems []world.System, log EventLog) (*Runtime, error) {
	cfg, err := prepare(cfg, data)
	if err != nil {
		return nil, err
	}
	worldID := data.Manifest.WorldID
	cp, ok, err := log.LatestCheckpoint(ctx, worldID)
	if err != nil {
		return nil, fmt.Errorf("runtime: restore %s: latest checkpoint: %w", worldID, err)
	}
	if !ok {
		if c := log.Cursor(worldID); c > 0 {
			return nil, fmt.Errorf("runtime: restore %s: the log holds %d events and no checkpoint, so it is damaged", worldID, c)
		}
		return nil, fmt.Errorf("runtime: restore %s: the log is empty; start cold", worldID)
	}
	if cp.Format != world.CheckpointVersion {
		return nil, fmt.Errorf("runtime: tick-%d checkpoint row format %d unsupported; this runtime restores format %d", cp.Tick, cp.Format, world.CheckpointVersion)
	}
	s, err := world.RestoreCheckpoint(cp.State, data.Bundle)
	if err != nil {
		return nil, fmt.Errorf("runtime: restore the tick-%d checkpoint: %w", cp.Tick, err)
	}
	if s.Tick != cp.Tick || s.DurableCursor() != cp.EventCursor {
		return nil, fmt.Errorf("runtime: restore the tick-%d checkpoint: its state holds tick %d and event cursor %d, its row cursor %d",
			cp.Tick, s.Tick, s.DurableCursor(), cp.EventCursor)
	}
	if s.HasDoor() != cfg.Door {
		return nil, fmt.Errorf("runtime: restore %s: this world began %s; run it that way or start a fresh store", worldID,
			map[bool]string{true: "with a door for minds, not for a script", false: "for a script, without a door for minds"}[s.HasDoor()])
	}
	r, err := build(cfg, data, systems, log, s)
	if err != nil {
		return nil, fmt.Errorf("runtime: restore the tick-%d checkpoint: %w", cp.Tick, err)
	}
	// Replay checks every event after the cursor, but cannot detect a
	// prefix stranded at the cursor when the log ends there.
	if cp.EventCursor > 0 {
		page, _, err := log.After(ctx, worldID, cp.EventCursor-1, 1)
		if err != nil {
			return nil, fmt.Errorf("runtime: read checkpoint boundary: %w", err)
		}
		if len(page) != 1 || contracts.EventCursor(page[0].Seq) != cp.EventCursor {
			return nil, fmt.Errorf("%w: missing event at checkpoint cursor %d", ErrReplayDiverged, cp.EventCursor)
		}
		if e := page[0].Payload.BlocksChangedEvent; e != nil && e.Cause == contracts.BlockChangeCauseVegetation && (e.Plants == nil || e.Plants.Part+1 != e.Plants.Parts) {
			return nil, fmt.Errorf("%w: checkpoint cursor %d splits a plant batch", ErrReplayDiverged, cp.EventCursor)
		}
	}
	admissions, err := log.Admissions(ctx, worldID, cp.EventCursor)
	if err != nil {
		return nil, fmt.Errorf("runtime: restore %s: admissions: %w", worldID, err)
	}
	tail, err := readTail(ctx, log, worldID, cp.EventCursor)
	if err != nil {
		return nil, err
	}
	sink := &replaySink{EventLog: log, cursor: cp.EventCursor, tail: tail}
	r.events = sink
	err = r.replay(ctx, sink, admissions)
	r.events = log
	if err != nil {
		return nil, err
	}
	if c := log.Cursor(worldID); c != sink.cursor {
		return nil, fmt.Errorf("runtime: restore %s: the log's cursor moved from %d to %d during replay", worldID, sink.cursor, c)
	}
	r.state.SetDurableCursor(sink.cursor)
	from := r.state.Tick
	r.restoredFrom = &from
	r.savedTick = from
	first, _, err := log.After(ctx, worldID, 0, 1)
	if err != nil {
		return nil, fmt.Errorf("runtime: restore %s: read its first event: %w", worldID, err)
	}
	if len(first) == 1 && first[0].Payload.WorldStartedEvent != nil {
		r.beginning = first[0].Payload.WorldStartedEvent.Epoch
	} else {
		return nil, fmt.Errorf("runtime: restore %s: the log does not begin with world_started", worldID)
	}
	return r, nil
}

// readTail reads every logged event after cursor, checking that the seqs
// follow it without a gap.
func readTail(ctx context.Context, log EventLog, worldID contracts.WorldID, cursor contracts.EventCursor) ([]contracts.WorldEvent, error) {
	var tail []contracts.WorldEvent
	for after := cursor; ; {
		page, more, err := log.After(ctx, worldID, after, replayPage)
		if err != nil {
			return nil, fmt.Errorf("runtime: restore %s: read the log after %d: %w", worldID, after, err)
		}
		for _, e := range page {
			if e.Seq != contracts.EventSeq(after)+1 {
				return nil, fmt.Errorf("runtime: restore %s: the log holds seq %d after %d", worldID, e.Seq, after)
			}
			after = contracts.EventCursor(e.Seq)
		}
		tail = append(tail, page...)
		if !more || len(page) == 0 {
			return tail, nil
		}
	}
}

// replay re-steps r's restored state through sink's tail (see Restore). It
// works on r.state in place: a failure discards the runtime. The world is
// running at every checkpoint, because a paused world takes no step and a
// checkpoint is only taken by a step or the cold start.
func (r *Runtime) replay(ctx context.Context, sink *replaySink, admissions []CommandRow) error {
	next := 0 // the next admission to re-submit
	for sink.next < len(sink.tail) {
		if err := ctx.Err(); err != nil {
			return err
		}
		at := sink.next
		e := sink.tail[at]
		if err := r.replayTo(ctx, e); err != nil {
			return err
		}
		if sink.next > at {
			continue // the steps drafted e
		}
		switch p := e.Payload; {
		case p.WorldStartedEvent != nil:
			sink.skip()
			r.state.MindsAway()
		case p.SimulationStateChangedEvent != nil:
			sink.skip()
			r.paused = p.SimulationStateChangedEvent.State == contracts.SimulationStatePaused
		case p.MindPresenceChangedEvent != nil:
			var out world.StepOutput
			if err := r.state.SetMindPresence(p.MindPresenceChangedEvent.CreatureID, p.MindPresenceChangedEvent.Presence, &out); err != nil {
				return fmt.Errorf("%w: seq %d: %w", ErrReplayDiverged, e.Seq, err)
			}
			if _, err := r.commit(ctx, r.state, out.Events, "", false); err != nil {
				return err
			}
		case p.LetterPostedEvent != nil && p.LetterPostedEvent.Letter.From == contracts.LetterFromVisitor:
			l := p.LetterPostedEvent.Letter
			var out world.StepOutput
			if _, err := r.state.DeliverLetter(contracts.NewLetter{Name: l.Name, Words: l.Words}, &out); err != nil {
				return fmt.Errorf("%w: seq %d: %w", ErrReplayDiverged, e.Seq, err)
			}
			if _, err := r.commit(ctx, r.state, out.Events, "", false); err != nil {
				return err
			}
		case next < len(admissions) && admissions[next].FirstSeq == e.Seq:
			cmd := admissions[next].Command
			next++
			var out world.StepOutput
			var o contracts.ActionOutcome
			if r.paused {
				o = r.state.SubmitActionWhilePaused(cmd, &out)
			} else {
				o = r.state.SubmitAction(cmd, &out)
			}
			if o.Replayed {
				return fmt.Errorf("%w: seq %d: command %s is already in the restored book", ErrReplayDiverged, e.Seq, cmd.CommandID)
			}
			if _, err := r.commit(ctx, r.state, out.Events, cmd.CommandID, false); err != nil {
				return err
			}
		}
		if sink.next == at {
			return fmt.Errorf("%w: seq %d (tick %d, %s) was not regenerated", ErrReplayDiverged, e.Seq, e.Tick, e.Payload.Type())
		}
	}
	if next < len(admissions) {
		return fmt.Errorf("%w: seq %d: the admission of %s was not replayed", ErrReplayDiverged, admissions[next].FirstSeq, admissions[next].Command.CommandID)
	}
	return nil
}

// replayTo steps r's state to e's tick. Each step's drafts must be the next
// logged events.
func (r *Runtime) replayTo(ctx context.Context, e contracts.WorldEvent) error {
	if e.Tick < r.state.Tick {
		return fmt.Errorf("%w: seq %d is at tick %d, behind the replayed tick %d", ErrReplayDiverged, e.Seq, e.Tick, r.state.Tick)
	}
	for r.state.Tick < e.Tick {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.paused {
			return fmt.Errorf("%w: seq %d is at tick %d, but the world is paused at tick %d", ErrReplayDiverged, e.Seq, e.Tick, r.state.Tick)
		}
		out, err := r.kernel.Step(r.state)
		if err != nil {
			return fmt.Errorf("runtime: replay: %w", err)
		}
		if _, err := r.commit(ctx, r.state, out.Events, "", false); err != nil {
			return err
		}
	}
	return nil
}

// replaySink stands in for the log during replay (pre-flight M12): Cursor
// assigns the logged seqs, and Commit compares each drafted event with the
// next logged one instead of writing it.
type replaySink struct {
	EventLog
	cursor contracts.EventCursor // the last logged seq replayed or skipped
	tail   []contracts.WorldEvent
	next   int // tail[next] is the next logged event
}

func (k *replaySink) Cursor(contracts.WorldID) contracts.EventCursor { return k.cursor }

func (k *replaySink) Commit(_ context.Context, c Commit) error {
	if c.Checkpoint != nil {
		return errors.New("runtime: replay writes no checkpoint")
	}
	for _, e := range c.Events {
		if k.next >= len(k.tail) {
			return fmt.Errorf("%w: seq %d (tick %d, %s) is past the log's last seq %d", ErrReplayDiverged, e.Seq, e.Tick, e.Payload.Type(), k.cursor)
		}
		if err := sameEvent(e, k.tail[k.next]); err != nil {
			return fmt.Errorf("%w: seq %d: %w", ErrReplayDiverged, k.tail[k.next].Seq, err)
		}
		k.skip()
	}
	return nil
}

// skip consumes the next logged event.
func (k *replaySink) skip() {
	k.cursor = contracts.EventCursor(k.tail[k.next].Seq)
	k.next++
}

// sameEvent compares a drafted event with a logged one as contract JSON, the
// form the stores keep, with wall time left out (D1).
func sameEvent(drafted, logged contracts.WorldEvent) error {
	drafted.WallUnixMillis, logged.WallUnixMillis = 0, 0
	a, err := contracts.Marshal(drafted)
	if err != nil {
		return err
	}
	b, err := contracts.Marshal(logged)
	if err != nil {
		return err
	}
	if string(a) != string(b) {
		return fmt.Errorf("replay drafted %s, the log holds %s", clip(a), clip(b))
	}
	return nil
}

// clip shortens an event's JSON for an error message.
func clip(b []byte) string {
	const most = 400
	if len(b) <= most {
		return string(b)
	}
	return string(b[:most]) + "…"
}
