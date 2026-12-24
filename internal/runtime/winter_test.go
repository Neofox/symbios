package runtime

import (
	"bytes"
	"maps"
	"testing"

	"symbios/generated/go/contracts"
)

// winterPlateau is plateauWorld with winter on, at 1 s steps over four-hour
// days that start at dusk, so each run of 14,400 ticks is one night and one
// day. The air swings from about −5 °C at night to about +20 °C at noon, and
// humid air snows on the cold nights. wb_test freezes after half an hour at
// or below −2 °C and thaws after a quarter of an hour above +1 °C.
func winterPlateau(t *testing.T) WorldData {
	t.Helper()
	return plateauWorldWith(t, 1000, 1000, func(m *contracts.WorldManifest) {
		m.Seed = 41 // a climate with snow on both nights and sun between them
		m.Clock.DayLengthMillis, m.Clock.StartTimeOfDay = 14_400_000, 0.75
		c := &m.Climate
		c.LatitudeDegrees, c.AxialTiltDegrees = 0, 0
		c.Temperature = contracts.ClimateCurve{Mean: -50, Daylight: 250, Harmonics: []contracts.ClimateHarmonic{}}
		c.Humidity = contracts.ClimateCurve{Mean: 800, Harmonics: []contracts.ClimateHarmonic{}}
		w := &c.Winter
		w.Enabled = true
		w.IceFreezeAfterMs, w.IceThawAfterMs = 1_800_000, 900_000
	})
}

// winterLedger is what a run's events say about winter: each ice event's
// change of wb_test, the snow patches sent to each level, and the seq of
// the last event that moves the block summary.
type winterLedger struct {
	freezes, thaws int
	levels         [3]int
	revision       contracts.EventCursor
}

func (l *winterLedger) add(e contracts.WorldEvent) {
	switch p := e.Payload; {
	case p.BlocksChangedEvent != nil:
		b := p.BlocksChangedEvent
		if b.Plants != nil && b.Plants.Part+1 != b.Plants.Parts {
			return // only a plant batch's final part moves the summary
		}
		l.revision = contracts.EventCursor(e.Seq)
		if b.Cause != contracts.BlockChangeCauseIce {
			return
		}
		for _, body := range b.Water.Bodies {
			if body.Frozen != nil && *body.Frozen {
				l.freezes++
			} else {
				l.thaws++
			}
		}
	case p.SnowCoverChangedEvent != nil:
		l.revision = contracts.EventCursor(e.Seq)
		for _, patch := range p.SnowCoverChangedEvent.Patches {
			l.levels[patch.Level]++
		}
	}
}

func winterLedgerOf(events []contracts.WorldEvent) winterLedger {
	var l winterLedger
	for _, e := range events {
		l.add(e)
	}
	return l
}

// winterView is a viewer's copy of a download's frozen flags and snow
// cover, kept current from the stream's events.
type winterView struct {
	frozen map[contracts.WaterBodyID]bool
	snow   map[[2]int64]int64
}

func newWinterView(w contracts.BlockWorld) winterView {
	v := winterView{frozen: map[contracts.WaterBodyID]bool{}, snow: map[[2]int64]int64{}}
	for _, b := range w.Water {
		v.frozen[b.ID] = b.Frozen != nil && *b.Frozen
	}
	for _, s := range w.Snow {
		v.snow[[2]int64{s.X, s.Z}] = s.Level
	}
	return v
}

func (v winterView) apply(e contracts.WorldEvent) {
	switch p := e.Payload; {
	case p.BlocksChangedEvent != nil:
		for _, id := range p.BlocksChangedEvent.Water.Removed {
			delete(v.frozen, id)
		}
		for _, b := range p.BlocksChangedEvent.Water.Bodies {
			v.frozen[b.ID] = b.Frozen != nil && *b.Frozen
		}
	case p.SnowCoverChangedEvent != nil:
		for _, s := range p.SnowCoverChangedEvent.Patches {
			if s.Level == 0 {
				delete(v.snow, [2]int64{s.X, s.Z})
			} else {
				v.snow[[2]int64{s.X, s.Z}] = s.Level
			}
		}
	}
}

// TestWinterThroughTheRuntime (W2.1, cleanup A7): ice and snow events through
// the runtime's stamping, replay and stream. On winterPlateau the first night
// snows on the plateau and freezes wb_test, and the next day thaws it and
// melts the cover. The second night snows and freezes again, and the run
// stops there, mid-winter, and is restored from its log: from the tick-18,000
// checkpoint, replaying a tail that holds that freeze and snow events. In
// step with an
// uninterrupted control it continues through the second thaw and melt: the
// same state and the same events. A viewer of the restored runtime's stream,
// applying its events to the download taken at the restart, ends with the
// final download's frozen flags and snow cover, and every stream position
// names the seq of the last blocks_changed or snow_cover_changed as the
// block summary's revision.
func TestWinterThroughTheRuntime(t *testing.T) {
	const (
		day         = 14_400
		restartTick = day + 6_600   // the second night, frozen under snow
		endTick     = 2*day + 1_200 // past the second day's thaw and melt
	)
	ctx := t.Context()
	data := winterPlateau(t)
	cfg := stagedConfig()
	cfg.CheckpointEveryTicks = 6_000
	start := func(log EventLog) *Runtime {
		t.Helper()
		r, err := New(cfg, data, ProductionSystems(), log)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Start(ctx); err != nil {
			t.Fatal(err)
		}
		return r
	}
	advance := func(r *Runtime, log *MemoryEventLog, to contracts.Tick) {
		t.Helper()
		for r.Snapshot().Tick < to {
			if err := r.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			if r.Snapshot().Tick%600 == 0 {
				if got, want := r.Snapshot().Blocks.Revision, winterLedgerOf(committed(t, log)).revision; got != want {
					t.Fatalf("tick %d: block summary revision %d, last block or snow event %d", r.Snapshot().Tick, got, want)
				}
			}
		}
	}

	log := NewMemoryEventLog()
	first := start(log)
	advance(first, log, restartTick)
	before := winterLedgerOf(committed(t, log))
	if before.freezes != 2 || before.thaws != 1 || before.levels[0] == 0 || before.levels[1] == 0 || before.levels[2] == 0 {
		t.Fatalf("before the restart: %d freezes, %d thaws, patch levels %v", before.freezes, before.thaws, before.levels)
	}
	summary := first.Snapshot().Blocks
	if summary.Revision != before.revision {
		t.Fatalf("block summary revision %d, last block or snow event %d", summary.Revision, before.revision)
	}
	// The restore replays every event after the last checkpoint: the second
	// freeze and some snow events must be among them.
	cps := MemoryCheckpoints(log, data.Manifest.WorldID)
	cp := cps[len(cps)-1]
	all := committed(t, log)
	tail := winterLedgerOf(all[cp.EventCursor:])
	if cp.Tick != 3*6_000 || tail.freezes != 1 || tail.levels[1]+tail.levels[2] == 0 {
		t.Fatalf("checkpoint at tick %d, cursor %d of %d: the tail holds %d freezes, patch levels %v", cp.Tick, cp.EventCursor, len(all), tail.freezes, tail.levels)
	}

	recovered, err := Restore(ctx, cfg, data, ProductionSystems(), log)
	if err != nil {
		t.Fatal(err)
	}
	controlLog := NewMemoryEventLog()
	control := start(controlLog)
	advance(control, controlLog, recovered.Snapshot().Tick)
	if StateHash(t, recovered) != StateHash(t, control) {
		t.Fatalf("restored at tick %d: the state differs from the control", recovered.Snapshot().Tick)
	}
	if err := recovered.Start(ctx); err != nil {
		t.Fatal(err)
	}
	opening, err := recovered.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	view := newWinterView(opening)
	if !view.frozen["wb_test"] || !slicesContainsLevel(opening.Snow, 2) || opening.Fingerprint != summary.Fingerprint {
		t.Fatalf("the restored download: frozen %v, snow %v, fingerprint %s (summary %s)", view.frozen, opening.Snow, opening.Fingerprint, summary.Fingerprint)
	}
	sub := recovered.Subscribe(1 << 16)
	defer sub.Close()
	revision := before.revision
	frames := 0
	drain := func() {
		t.Helper()
		for {
			select {
			case <-sub.Dropped():
				t.Fatal("the stream dropped the viewer")
			case f := <-sub.Frames():
				frames++
				if m := f.Message.EventMessage; m != nil {
					view.apply(m.Event)
					var l winterLedger
					l.revision = revision
					l.add(m.Event)
					revision = l.revision
				}
				if f.State != nil && f.State.Blocks.Revision != revision {
					t.Fatalf("stream position at tick %d: block summary revision %d, last block or snow event %d", f.State.Tick, f.State.Blocks.Revision, revision)
				}
			default:
				return
			}
		}
	}
	drain()
	// The restored start takes a seq, so from here the two runs stamp their
	// revisions one apart and their state hashes differ. Compare the world.
	same := func() {
		t.Helper()
		tick := recovered.Snapshot().Tick
		CheckStormTick(t, tick, control, recovered)
		if a, b := control.state.WaterBudget(), recovered.state.WaterBudget(); a != b {
			t.Fatalf("tick %d: uninterrupted budget %+v, recovered %+v", tick, a, b)
		}
	}
	for recovered.Snapshot().Tick < endTick {
		if err := control.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		if err := recovered.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		drain()
		if recovered.Snapshot().Tick%600 == 0 {
			same()
		}
	}
	same()

	// The log holds the control's events and one more, the restored start;
	// the events after it are the control's, one seq later.
	history, baseline := committed(t, log), committed(t, controlLog)
	cut := -1
	for i, e := range history {
		if ws := e.Payload.WorldStartedEvent; ws != nil && ws.Mode == contracts.WorldStartModeRestored {
			cut = i
		}
	}
	if cut < 0 || len(history) != len(baseline)+1 {
		t.Fatalf("history %d events, control %d, restored start at %d", len(history), len(baseline), cut)
	}
	for i := range baseline {
		want, got := baseline[i], history[i]
		if i >= cut {
			got = history[i+1]
			got.Seq--
		}
		if want.Payload.WorldStartedEvent != nil {
			continue // each run's own start
		}
		a, err := contracts.Encode(got)
		if err != nil {
			t.Fatal(err)
		}
		b, err := contracts.Encode(want)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("event %d differs:\n%s\n%s", i, a, b)
		}
	}
	after := winterLedgerOf(history[cut+1:])
	if after.thaws != 1 || after.levels[0] == 0 {
		t.Fatalf("after the restart: %d thaws, patch levels %v", after.thaws, after.levels)
	}

	final, err := recovered.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	end := newWinterView(final)
	if !maps.Equal(view.frozen, end.frozen) || !maps.Equal(view.snow, end.snow) {
		t.Fatalf("the stream's view: frozen %v, snow %v; the download: frozen %v, snow %v", view.frozen, view.snow, end.frozen, end.snow)
	}
	if s := recovered.Snapshot().Blocks; s.Revision != revision || s.Fingerprint != final.Fingerprint {
		t.Fatalf("final summary %+v, stream revision %d, download fingerprint %s", s, revision, final.Fingerprint)
	}
	t.Logf("restored start at event %d, tick %d, replaying %d events from tick %d (%+v); %d frames to tick %d; before: %+v; after: %+v",
		cut+1, history[cut].Tick, cut-int(cp.EventCursor), cp.Tick, tail, frames, endTick, before, after)
}

func slicesContainsLevel(snow []contracts.SnowColumn, level int64) bool {
	for _, s := range snow {
		if s.Level == level {
			return true
		}
	}
	return false
}
