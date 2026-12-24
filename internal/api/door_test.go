package api_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"symbios/generated/go/contracts"
	"symbios/internal/api"
	"symbios/internal/mind/link"
	"symbios/internal/runtime"
)

const creatureKey = "a-test-key-of-thirty-characters"

// island is a world with a door, on a log that outlives its runtimes.
type island struct {
	t     *testing.T
	data  runtime.WorldData
	log   *runtime.MemoryEventLog
	disk  *disk
	wires *wires
	rt    *runtime.Runtime
	srv   *httptest.Server
	api   *api.Server
}

// disk is a process's hold on the log. Once cut, nothing more is saved.
type disk struct {
	runtime.EventLog
	cut   atomic.Bool
	stall atomic.Int64 // nanoseconds the next commit takes
}

func (d *disk) Commit(ctx context.Context, c runtime.Commit) error {
	if d.cut.Load() {
		return errors.New("the process is dead")
	}
	time.Sleep(time.Duration(d.stall.Swap(0)))
	return d.EventLog.Commit(ctx, c)
}

// wires keeps a server's connections, so that a crash can cut them all. The
// test server forgets those that became a WebSocket.
type wires struct {
	net.Listener
	mu    sync.Mutex
	conns []net.Conn
}

func (l *wires) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil {
		l.mu.Lock()
		l.conns = append(l.conns, c)
		l.mu.Unlock()
	}
	return c, err
}

// crash ends the process without a word: whatever it does now is not saved.
func (w *island) crash() {
	w.disk.cut.Store(true)
	w.wires.mu.Lock()
	defer w.wires.mu.Unlock()
	for _, c := range w.wires.conns {
		_ = c.Close()
	}
}

// installed is the island, loaded once: a world never changes its data.
var installed = sync.OnceValues(func() (runtime.WorldData, error) {
	return runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
})

func newIsland(t *testing.T) *island {
	t.Helper()
	data, err := installed()
	if err != nil {
		t.Fatal(err)
	}
	w := &island{t: t, data: data, log: runtime.NewMemoryEventLog()}
	w.start()
	return w
}

// start opens the world, or opens it again after a crash.
func (w *island) start() {
	w.t.Helper()
	cfg := runtime.Config{Door: true, Logger: slog.New(slog.DiscardHandler)}
	w.disk = &disk{EventLog: w.log}
	var err error
	if w.log.Cursor("wld_island") == 0 {
		w.rt, err = runtime.New(cfg, w.data, runtime.ProductionSystems(), w.disk)
	} else {
		w.rt, err = runtime.Restore(w.t.Context(), cfg, w.data, runtime.ProductionSystems(), w.disk)
	}
	if err != nil {
		w.t.Fatal(err)
	}
	if err := w.rt.Start(w.t.Context()); err != nil {
		w.t.Fatal(err)
	}
	w.api = &api.Server{Runtime: w.rt, Events: w.disk, CreatureKey: creatureKey, Logger: slog.New(slog.DiscardHandler)}
	w.srv = httptest.NewUnstartedServer(w.api.Handler())
	w.wires = &wires{Listener: w.srv.Listener}
	w.srv.Listener = w.wires
	w.srv.Start()
	w.t.Cleanup(w.srv.Close)
}

func (w *island) ticks(n int) {
	w.t.Helper()
	for range n {
		if err := w.rt.Tick(w.t.Context()); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *island) options() link.Options {
	return link.Options{URL: w.srv.URL, WorldID: "wld_island", CreatureID: "ent_000001", Key: creatureKey}
}

func (w *island) dial(o link.Options) (*link.Link, contracts.MindWelcome) {
	w.t.Helper()
	l, welcome, err := link.Dial(w.t.Context(), o)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(l.Close)
	return l, welcome
}

// body is the creature as every observer sees it.
func (w *island) body() contracts.Entity {
	for _, e := range w.rt.Snapshot().Entities {
		if e.ID == "ent_000001" {
			return e
		}
	}
	w.t.Fatal("no creature")
	return contracts.Entity{}
}

// eventually waits for what another goroutine does.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("never: %s", what)
		}
	}
}

// presences lists the log's comings and goings.
func (w *island) presences() (out []contracts.MindPresence) {
	events, _, err := w.log.After(w.t.Context(), "wld_island", 0, 10000)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, e := range events {
		if p := e.Payload.MindPresenceChangedEvent; p != nil {
			out = append(out, p.Presence)
		}
	}
	return out
}

// listen gathers all a link hears until until says so.
func listen(t *testing.T, l *link.Link, until func([]contracts.WorldEvent, contracts.MindHeard) bool) ([]contracts.WorldEvent, contracts.MindHeard) {
	t.Helper()
	var events []contracts.WorldEvent
	for {
		select {
		case h, ok := <-l.Heard():
			if !ok {
				t.Fatalf("the link ended: %v", l.Err())
			}
			events = append(events, h.Events...)
			if until(events, h) {
				return events, h
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("heard no more than %+v", events)
		}
	}
}

func walkFrom(seen contracts.MindSeen, id contracts.CommandID, dx float64) contracts.ActionCommand {
	to := seen.Observation.Self.Transform.Position
	to.X += dx
	return contracts.ActionCommand{CommandID: id, WorldID: "wld_island", CreatureID: "ent_000001", Issuer: contracts.CommandIssuerMind,
		ObservedTick: seen.Observation.Tick, ExpiresAtTick: seen.Observation.Tick + 100, Action: contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &to}}}
}

// Proof 2: without the right key a program can neither see through the
// creature nor move it, and the world hears nothing of it.
func TestOnlyTheKeyOpensTheDoor(t *testing.T) {
	w := newIsland(t)
	before := w.log.Cursor("wld_island")
	path := w.srv.URL + "/v1/worlds/wld_island/creatures/ent_000001/mind"
	for _, auth := range []string{"", "Bearer ", "Bearer wrong", "Bearer " + creatureKey + "x", creatureKey, "Basic " + creatureKey} {
		if code, body := get(t, path, auth); code != http.StatusUnauthorized || strings.Contains(string(body), creatureKey) {
			t.Errorf("%q: %d %s", auth, code, body)
		}
	}
	o := w.options()
	o.Key = "another-key-of-thirty-characters"
	if _, _, err := link.Dial(t.Context(), o); !errors.Is(err, link.ErrRefused) {
		t.Errorf("a wrong key connected: %v", err)
	}
	for _, id := range []contracts.EntityID{"ent_999999", "ent_000011"} {
		o := w.options()
		o.CreatureID = id
		if _, _, err := link.Dial(t.Context(), o); !errors.Is(err, link.ErrRefused) {
			t.Errorf("%s got a mind: %v", id, err)
		}
	}
	shut := httptest.NewServer((&api.Server{Runtime: w.rt, Events: w.log}).Handler())
	defer shut.Close()
	if code, _ := get(t, shut.URL+"/v1/worlds/wld_island/creatures/ent_000001/mind", "Bearer "); code != http.StatusForbidden {
		t.Errorf("a door without a key answered %d", code)
	}
	if w.log.Cursor("wld_island") != before {
		t.Error("a refused mind left a trace in the world")
	}
}

// The door opens only for its own creature, too: a command for another one,
// or in another name, is refused, and the connection goes on.
func TestAMindActsForItsOwnCreatureOnly(t *testing.T) {
	w := newIsland(t)
	l, _ := w.dial(w.options())
	seen, err := l.Look(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*contracts.ActionCommand){
		"another creature": func(c *contracts.ActionCommand) { c.CreatureID = "ent_000002" },
		"another world":    func(c *contracts.ActionCommand) { c.WorldID = "wld_other" },
		"another name":     func(c *contracts.ActionCommand) { c.Issuer = contracts.CommandIssuerAdmin },
	} {
		cmd := walkFrom(seen, "cmd_doorother01", 1)
		edit(&cmd)
		if _, err := l.Act(t.Context(), cmd); !errors.Is(err, link.ErrRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// What no store can keep does not even get as far as a refusal by the world.
	zero := walkFrom(seen, "cmd_doorzero001", 1)
	zero.Action = contracts.ActionParams{PostLetterParams: &contracts.PostLetterParams{TargetEntityID: "ent_letterbox", Words: "a\x00b"}}
	if _, err := l.Act(t.Context(), zero); !errors.Is(err, link.ErrRefused) {
		t.Errorf("a zero byte: %v", err)
	}
	if o, err := l.Act(t.Context(), walkFrom(seen, "cmd_doorown0001", 1)); err != nil || o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("its own action: %+v, %v", o, err)
	}
}

// See, act and hear back, through sleep and waking.
func TestAMindLivesThroughItsDoor(t *testing.T) {
	w := newIsland(t)
	w.ticks(60)
	if since := w.body().Creature.DozingSince; since == nil || *since != 50 {
		t.Fatalf("no mind, dozing since %v", since)
	}
	l, welcome := w.dial(w.options())
	if welcome.Beginning != w.rt.Epoch() || welcome.Epoch != w.rt.Epoch() || welcome.Tick != 60 || welcome.SavedTick != 60 {
		t.Fatalf("welcome %+v", welcome)
	}
	if w.body().Creature.DozingSince != nil {
		t.Fatal("it sleeps on though its mind is here")
	}
	events, _ := listen(t, l, func(e []contracts.WorldEvent, _ contracts.MindHeard) bool { return len(e) >= 4 })
	if d := events[1].Payload.DozeChangedEvent; events[0].Payload.WorldStartedEvent == nil || d == nil || !d.Dozing || events[2].Payload.MindPresenceChangedEvent == nil ||
		events[3].Payload.DozeChangedEvent == nil || events[3].Payload.DozeChangedEvent.Since != 50 {
		t.Fatalf("a new mind hears its body's whole story: %+v", events)
	}
	w.ticks(3)
	seen, err := l.Look(t.Context())
	if err != nil || seen.Observation.Tick != 63 || seen.SavedTick != 60 {
		t.Fatalf("looked at tick %d, saved to %d: %v", seen.Observation.Tick, seen.SavedTick, err)
	}
	cmd := walkFrom(seen, "cmd_doorwalk001", 1)
	o, err := l.Act(t.Context(), cmd)
	if err != nil || o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("%+v, %v", o, err)
	}
	if again, err := l.Act(t.Context(), cmd); err != nil || !again.Replayed || again.Status != contracts.ActionStatusAccepted {
		t.Fatalf("asked twice, done %+v, %v", again, err)
	}
	w.ticks(40)
	var statuses []contracts.ActionStatus
	_, heard := listen(t, l, func(e []contracts.WorldEvent, _ contracts.MindHeard) bool {
		statuses = nil
		for _, e := range e {
			if a := e.Payload.ActionStatusChangedEvent; a != nil && a.CommandID == cmd.CommandID {
				statuses = append(statuses, a.Status)
			}
		}
		return len(statuses) == 3
	})
	if statuses[0] != contracts.ActionStatusAccepted || statuses[1] != contracts.ActionStatusRunning || statuses[2] != contracts.ActionStatusCompleted {
		t.Fatalf("heard %v", statuses)
	}
	l.Close()
	eventually(t, "the world learns that the mind left", func() bool { return len(w.presences()) == 2 })
	w.ticks(60)
	if w.body().Creature.DozingSince == nil {
		t.Fatal("its mind left and it does not doze")
	}

	// It comes back and hears only what came after the last it took in.
	back := w.options()
	back.Beginning, back.After = &welcome.Beginning, heard.Cursor
	l, _ = w.dial(back)
	events, _ = listen(t, l, func(e []contracts.WorldEvent, _ contracts.MindHeard) bool { return len(e) >= 4 })
	for _, e := range events {
		if contracts.EventCursor(e.Seq) <= heard.Cursor {
			t.Fatalf("told event %d again after %d", e.Seq, heard.Cursor)
		}
	}
	if p := events[0].Payload.MindPresenceChangedEvent; p == nil || p.Presence != contracts.MindPresenceAway {
		t.Fatalf("missed its own leaving: %+v", events[0])
	}
}

// Another connection of the same mind takes the place of the first. The body
// never notices.
func TestANewConnectionTakesThePlaceOfTheOld(t *testing.T) {
	w := newIsland(t)
	first, _ := w.dial(w.options())
	second, _ := w.dial(w.options())
	select {
	case <-first.Ended():
	case <-time.After(5 * time.Second):
		t.Fatal("two minds in one body")
	}
	// It is told why, so that it does not come back and take the place again.
	if err := first.Err(); !errors.Is(err, link.ErrRefused) || !strings.Contains(err.Error(), "took its place") {
		t.Fatalf("the first mind learned only %v", err)
	}
	if _, err := second.Look(t.Context()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := w.presences(); len(got) != 1 || got[0] != contracts.MindPresenceConnected {
		t.Fatalf("the world saw %v", got)
	}
}

// A world that stops takes its unsaved ticks with it. A look says how far the
// world is saved, and a restarted world names its new run and its beginning.
func TestAWorldThatRestartsIsTheSameWorld(t *testing.T) {
	w := newIsland(t)
	l, welcome := w.dial(w.options())
	w.ticks(17)
	seen, err := l.Look(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if seen.Observation.Tick != 17 || seen.SavedTick != 10 {
		t.Fatalf("saw tick %d of a world saved to %d", seen.Observation.Tick, seen.SavedTick)
	}
	w.crash()
	select {
	case <-l.Ended():
	case <-time.After(5 * time.Second):
		t.Fatal("the mind did not notice that its world is gone")
	}
	w.start()
	back := w.options()
	back.Beginning, back.After = &welcome.Beginning, 0
	l, again := w.dial(back)
	if again.Beginning != welcome.Beginning || again.Epoch == welcome.Epoch || again.Tick != 10 || again.SavedTick != 10 {
		t.Fatalf("first %+v, then %+v", welcome, again)
	}
	if again.Tick >= seen.Observation.Tick || again.SavedTick < seen.SavedTick {
		t.Fatal("the saved tick promised more than the world kept")
	}
	// A plan made on a moment that never was is refused, for good.
	if o, err := l.Act(t.Context(), walkFrom(seen, "cmd_doorlost001", 1)); err != nil || o.Status != contracts.ActionStatusRejected || *o.ReasonCode != contracts.ActionReasonCodeStaleObservation {
		t.Fatalf("%+v, %v", o, err)
	}
}

func TestAMindOfAnotherWorldIsTurnedAway(t *testing.T) {
	w := newIsland(t)
	other := contracts.Epoch("ep_00000000000000000000")
	before := w.log.Cursor("wld_island")
	for name, o := range map[string]struct {
		beginning *contracts.Epoch
		after     contracts.EventCursor
	}{"another beginning": {&other, 0}, "a cursor and no world": {nil, 1}, "a cursor ahead of the log": {new(w.rt.Beginning()), before + 1}} {
		opts := w.options()
		opts.Beginning, opts.After = o.beginning, o.after
		if _, _, err := link.Dial(t.Context(), opts); !errors.Is(err, link.ErrRefused) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if w.log.Cursor("wld_island") != before {
		t.Error("a mind of another world woke the creature")
	}
}

// A mind hears what its body notices and nothing else, however much happens.
func TestAMindHearsOnlyItsOwnBody(t *testing.T) {
	w := newIsland(t)
	l, _ := w.dial(w.options())
	go func() {
		for range 6100 { // past the first steps of soil, water and plants
			if w.rt.Tick(context.Background()) != nil {
				return
			}
		}
	}()
	events, _ := listen(t, l, func(_ []contracts.WorldEvent, h contracts.MindHeard) bool { return h.SavedTick >= 6100 })
	all, _, err := w.log.After(t.Context(), "wld_island", 0, 10000)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < len(events)+3 || len(events) != 2 || events[0].Payload.WorldStartedEvent == nil || events[1].Payload.MindPresenceChangedEvent == nil {
		t.Fatalf("of %d events it heard %d: %+v", len(all), len(events), events)
	}
}

// A greedy mind waits. The world keeps its pace, and nothing is lost.
func TestAGreedyMindIsSlowedDown(t *testing.T) {
	w := newIsland(t)
	l, _ := w.dial(w.options())
	go func() {
		for range l.Heard() {
		}
	}()
	var answered atomic.Int64
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	done := make(chan struct{})
	for range 50 {
		go func() {
			for ctx.Err() == nil {
				if _, err := l.Look(ctx); err == nil {
					answered.Add(1)
				}
			}
			done <- struct{}{}
		}()
	}
	slowest := time.Duration(0)
	for ctx.Err() == nil {
		at := time.Now()
		w.ticks(1)
		slowest = max(slowest, time.Since(at))
		time.Sleep(5 * time.Millisecond)
	}
	for range 50 {
		<-done
	}
	if n := answered.Load(); n < 15 || n > 27 {
		t.Fatalf("%d looks in a second", n)
	}
	t.Logf("%d looks, slowest tick %v", answered.Load(), slowest)
}

// Nonsense ends the connection with a reason, and the world goes on.
func TestNonsenseClosesTheDoor(t *testing.T) {
	w := newIsland(t)
	say := func(messages ...string) contracts.MindReply {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		conn, _, err := websocket.Dial(ctx, w.srv.URL+"/v1/worlds/wld_island/creatures/ent_000001/mind",
			&websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + creatureKey}}})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.CloseNow() }()
		conn.SetReadLimit(1 << 20)
		for _, m := range messages {
			if err := conn.Write(ctx, websocket.MessageText, []byte(m)); err != nil {
				t.Fatal(err)
			}
		}
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				t.Fatalf("closed without a word: %v", err)
			}
			if m, err := contracts.Decode[contracts.MindReply](data); err != nil {
				t.Fatal(err)
			} else if m.MindRefusal != nil {
				return m
			}
		}
	}
	hello := `{"type":"hello","protocolVersion":"` + string(contracts.CurrentProtocolVersion) + `","after":0}`
	for name, m := range map[string]contracts.MindReply{
		"no hello":     say(`{"type":"look","id":1}`),
		"old protocol": say(`{"type":"hello","protocolVersion":"1.0.0","after":0}`),
		"not JSON":     say(hello, `look!`),
		"two hellos":   say(hello, hello),
	} {
		if m.MindRefusal.ID != nil || m.MindRefusal.Error.Message == "" {
			t.Errorf("%s: %+v", name, m.MindRefusal)
		}
	}
	w.ticks(1)
}

// A mind finds out what is food by trying, through the door as in life.
func TestAMindLearnsFoodByTasting(t *testing.T) {
	w := newIsland(t)
	l, _ := w.dial(w.options())
	try := func(id contracts.CommandID, item contracts.Slug) contracts.ActionStatusChangedEvent {
		t.Helper()
		seen, err := l.Look(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		cmd := walkFrom(seen, id, 0)
		cmd.Action = contracts.ActionParams{EatParams: &contracts.EatParams{ItemType: &item}}
		if o, err := l.Act(t.Context(), cmd); err != nil || o.Status != contracts.ActionStatusAccepted {
			t.Fatalf("%s: %+v, %v", item, o, err)
		}
		w.ticks(21)
		events, _ := listen(t, l, func(e []contracts.WorldEvent, _ contracts.MindHeard) bool {
			a := e[max(0, len(e)-1):]
			return len(a) == 1 && a[0].Payload.ActionStatusChangedEvent != nil && a[0].Payload.ActionStatusChangedEvent.CommandID == id &&
				a[0].Payload.ActionStatusChangedEvent.Status != contracts.ActionStatusAccepted && a[0].Payload.ActionStatusChangedEvent.Status != contracts.ActionStatusRunning
		})
		return *events[len(events)-1].Payload.ActionStatusChangedEvent
	}
	pack := func() map[contracts.Slug]int64 {
		t.Helper()
		seen, err := l.Look(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		out := map[contracts.Slug]int64{}
		for _, i := range seen.Observation.Self.Inventory.Items {
			out[i.ItemType] += i.Quantity
		}
		return out
	}
	if p := pack(); p["material.berry"] != 3 || p["seed.carrot"] != 2 || len(p) != 2 {
		t.Fatalf("it opens with %v", p)
	}
	if a := try("cmd_tasteberry01", "material.berry"); a.Status != contracts.ActionStatusCompleted {
		t.Fatalf("a berry: %+v", a)
	}
	if a := try("cmd_tasteseed001", "seed.carrot"); a.Status != contracts.ActionStatusFailed || a.ReasonCode == nil || *a.ReasonCode != contracts.ActionReasonCodeNotFood {
		t.Fatalf("a seed: %+v", a)
	}
	if p := pack(); p["material.berry"] != 2 || p["seed.carrot"] != 2 {
		t.Fatalf("after tasting both it holds %v", p)
	}
	seen, err := l.Look(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	cmd := walkFrom(seen, "cmd_tasteguess01", 0)
	cmd.Action = contracts.ActionParams{EatParams: &contracts.EatParams{ItemType: new(contracts.Slug("food.berry"))}}
	if _, err := l.Act(t.Context(), cmd); !errors.Is(err, link.ErrRefused) {
		t.Fatalf("a name it was never told: %v", err)
	}
}

// A mind deep in thought leaves its news unread. Its looks still work, and
// nothing it missed is lost.
func TestAMindMayLeaveItsNewsUnread(t *testing.T) {
	t.Parallel()
	w := newIsland(t)
	l, _ := w.dial(w.options())
	seen, err := l.Look(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	const asked = 90 // each refusal is an event, and a message of its own
	for i := range asked {
		cmd := walkFrom(seen, contracts.CommandID(fmt.Sprintf("cmd_unread%04d", i)), 0)
		cmd.Action = contracts.ActionParams{EatParams: &contracts.EatParams{ItemType: new(contracts.Slug("block.stone"))}}
		if o, err := l.Act(ctx, cmd); err != nil || o.Status != contracts.ActionStatusRejected {
			t.Fatalf("%d: %+v, %v", i, o, err)
		}
	}
	if _, err := l.Look(ctx); err != nil {
		t.Fatalf("its own news blocks its eyes: %v", err)
	}
	events, _ := listen(t, l, func(e []contracts.WorldEvent, _ contracts.MindHeard) bool { return len(e) >= asked+2 })
	for i := 1; i < len(events); i++ {
		if events[i].Seq <= events[i-1].Seq {
			t.Fatalf("event %d after %d", events[i].Seq, events[i-1].Seq)
		}
	}
}

// A store that stalls while the mind leaves must not leave the body awake.
func TestALeavingIsRecordedHoweverSlowTheStore(t *testing.T) {
	t.Parallel()
	w := newIsland(t)
	l, _ := w.dial(w.options())
	w.ticks(9)
	w.disk.stall.Store(int64(5500 * time.Millisecond))
	ticked := make(chan error, 1)
	go func() { ticked <- w.rt.Tick(context.Background()) }() // tick 10 saves, slowly
	eventually(t, "the store stalls", func() bool { return w.disk.stall.Load() == 0 })
	l.Close()
	if err := <-ticked; err != nil {
		t.Fatal(err)
	}
	eventually(t, "the leaving is recorded", func() bool { return len(w.presences()) == 2 })
	w.ticks(55)
	if w.body().Creature.DozingSince == nil {
		t.Fatal("the body waits for a mind that left")
	}
}

// Coming and going does not buy a mind more requests.
func TestReconnectingBuysNoMoreLooks(t *testing.T) {
	t.Parallel()
	w := newIsland(t)
	looks := 0
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		l, _, err := link.Dial(t.Context(), w.options())
		if err != nil {
			t.Fatal(err)
		}
		for range 5 {
			if _, err := l.Look(t.Context()); err != nil {
				t.Fatal(err)
			}
			looks++
		}
		l.Close()
	}
	if looks > 35 {
		t.Fatalf("%d looks in two seconds", looks)
	}
}

// A mind that asks for a great deal at once waits for it. It is not taken for
// dead because its pong waits behind its own requests.
func TestAFloodOfRequestsIsAnswered(t *testing.T) {
	t.Parallel()
	w := newIsland(t)
	l, _ := w.dial(w.options())
	const flood = 120
	errs := make(chan error, flood)
	for range flood {
		go func() {
			_, err := l.Look(t.Context())
			errs <- err
		}()
	}
	for i := range flood {
		if err := <-errs; err != nil {
			t.Fatalf("answered %d of %d: %v", i, flood, err)
		}
	}
	if got := w.presences(); len(got) != 1 {
		t.Fatalf("the world saw %v", got)
	}
}

// Before the log closes, every mind is sent away and its leaving recorded.
func TestAWorldThatStopsSendsItsMindAway(t *testing.T) {
	w := newIsland(t)
	l, _ := w.dial(w.options())
	w.api.CloseDoors()
	if got := w.presences(); len(got) != 2 || got[1] != contracts.MindPresenceAway {
		t.Fatalf("when the doors had closed the log held %v", got)
	}
	<-l.Ended()
	if err := l.Err(); errors.Is(err, link.ErrRefused) || !strings.Contains(err.Error(), "the world stops") {
		t.Fatalf("the mind should come back later, it was told %v", err)
	}
	if _, _, err := link.Dial(t.Context(), w.options()); err == nil || errors.Is(err, link.ErrRefused) {
		t.Fatalf("a mind came in after the doors closed: %v", err)
	}
	if len(w.presences()) != 2 {
		t.Fatal("an event after the doors closed")
	}
}

// What a mind shows of itself is there for every reader, the last word of it
// also when the mind has gone, and it takes the key to say anything.
func TestAMindShowsItselfToReaders(t *testing.T) {
	w := newIsland(t)
	read := func() contracts.CreaturePanel {
		t.Helper()
		code, body := get(t, w.srv.URL+"/v1/worlds/wld_island/creatures/ent_000001/panel", "")
		return mustContract[contracts.CreaturePanel](t, code, http.StatusOK, body)
	}
	if p := read(); p.Presence != contracts.MindPresenceAway || p.Panel != nil || p.ToldUnixMillis != nil {
		t.Fatalf("before any mind: %+v", p)
	}
	before := w.log.Cursor("wld_island")
	l, _ := w.dial(w.options())
	panel := contracts.MindPanel{Tick: 7, Character: contracts.PanelCharacterSealed, Lately: []contracts.PanelDeed{}, Thoughts: []contracts.PanelThought{}, Supposes: []contracts.PanelGuess{},
		Foods: []contracts.PanelText{"berry"}, Rules: []contracts.PanelRule{}, Makes: []contracts.PanelSkill{}, Remembers: []contracts.PanelMemory{}}
	for tick := range contracts.Tick(3) {
		panel.Tick = 7 + tick
		if err := l.Tell(t.Context(), panel); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, "the last panel", func() bool { p := read(); return p.Panel != nil && p.Panel.Tick == 9 })
	if p := read(); p.Presence != contracts.MindPresenceConnected || len(p.Panel.Foods) != 1 || p.ToldUnixMillis == nil {
		t.Fatalf("while it is there: %+v", p)
	}
	// The world itself knows nothing of it: one event for the coming, and none more.
	if n := w.log.Cursor("wld_island") - before; n > 2 {
		t.Errorf("telling a panel left %d events", n)
	}
	// It still looks and acts after telling.
	if _, err := l.Look(t.Context()); err != nil {
		t.Fatal(err)
	}
	l.Close()
	eventually(t, "it left", func() bool { return read().Presence == contracts.MindPresenceAway })
	if p := read(); p.Panel == nil || p.Panel.Tick != 9 {
		t.Fatalf("after it left: %+v", p)
	}
	for _, path := range []string{"/v1/worlds/wld_island/creatures/ent_000002/panel", "/v1/worlds/wld_other/creatures/ent_000001/panel"} {
		if code, body := get(t, w.srv.URL+path, ""); code != http.StatusNotFound {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
}
