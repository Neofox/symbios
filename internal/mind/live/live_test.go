package live

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/api"
	"symbios/internal/mind"
	"symbios/internal/mind/db"
	"symbios/internal/mind/journal"
	"symbios/internal/runtime"
	"symbios/internal/store/storetest"
)

const key = "a-test-key-of-thirty-characters"

// place is a live world that can crash and start again on the same log. Its
// time runs as fast as it can.
type place struct {
	t    *testing.T
	data runtime.WorldData
	log  *runtime.MemoryEventLog
	addr string

	mu    sync.Mutex // held while the world stops or starts
	rt    *runtime.Runtime
	srv   *httptest.Server
	wires *wires
	dead  *atomic.Bool
	done  chan struct{}
	step  time.Duration // between two ticks, when the mind is to keep up
}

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

// disk stops saving when its process dies.
type disk struct {
	runtime.EventLog
	dead *atomic.Bool
}

func (d disk) Commit(ctx context.Context, c runtime.Commit) error {
	if d.dead.Load() {
		return errors.New("the process is dead")
	}
	return d.EventLog.Commit(ctx, c)
}

func newPlace(t *testing.T) *place {
	t.Helper()
	data, err := runtime.LoadWorld("../../../worlds/island", "../../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	p := &place{t: t, data: data, log: runtime.NewMemoryEventLog(), addr: "127.0.0.1:0"}
	p.start()
	t.Cleanup(p.crash)
	return p
}

func (p *place) start() {
	p.t.Helper()
	p.dead, p.done = &atomic.Bool{}, make(chan struct{})
	quiet := slog.New(slog.DiscardHandler)
	// It saves seldom, so that a crash takes something with it.
	cfg, log := runtime.Config{Door: true, Logger: quiet, CheckpointEveryTicks: 600}, disk{p.log, p.dead}
	var err error
	if p.log.Cursor("wld_island") == 0 {
		p.rt, err = runtime.New(cfg, p.data, runtime.ProductionSystems(), log)
	} else {
		p.rt, err = runtime.Restore(context.Background(), cfg, p.data, runtime.ProductionSystems(), log)
	}
	if err == nil {
		err = p.rt.Start(context.Background())
	}
	if err != nil {
		p.t.Error(err)
		return
	}
	l, err := net.Listen("tcp", p.addr)
	if err != nil {
		p.t.Error(err)
		return
	}
	p.addr = l.Addr().String()
	p.srv = httptest.NewUnstartedServer((&api.Server{Runtime: p.rt, Events: log, CreatureKey: key, Logger: quiet}).Handler())
	_ = p.srv.Listener.Close()
	p.wires = &wires{Listener: l}
	p.srv.Listener = p.wires
	p.srv.Start()
	go func(rt *runtime.Runtime, dead *atomic.Bool, done chan struct{}) {
		defer close(done)
		for !dead.Load() {
			if rt.Tick(context.Background()) != nil {
				return
			}
			time.Sleep(max(p.step, 200*time.Microsecond))
		}
	}(p.rt, p.dead, p.done)
}

// crash ends the world without a word.
func (p *place) crash() {
	p.dead.Store(true)
	p.wires.mu.Lock()
	for _, c := range p.wires.conns {
		_ = c.Close()
	}
	p.wires.mu.Unlock()
	<-p.done
	p.srv.Close()
}

// verdicts is how each command of the creature ended, by the world's log, and
// how often the world took it on.
func (p *place) verdicts() (ended map[contracts.CommandID]contracts.ActionStatus, admitted map[contracts.CommandID]int) {
	ended, admitted = map[contracts.CommandID]contracts.ActionStatus{}, map[contracts.CommandID]int{}
	events, _, err := p.log.After(p.t.Context(), "wld_island", 0, 1<<30)
	if err != nil {
		p.t.Fatal(err)
	}
	for _, e := range events {
		a := e.Payload.ActionStatusChangedEvent
		if a == nil {
			continue
		}
		switch a.Status {
		case contracts.ActionStatusAccepted:
			admitted[a.CommandID]++
		case contracts.ActionStatusRunning:
		default:
			if a.Status == contracts.ActionStatusRejected {
				admitted[a.CommandID]++
			}
			ended[a.CommandID] = a.Status
		}
	}
	return ended, admitted
}

// Proof 3: the mind is killed again and again, between deciding, writing and
// asking, and so is the world. Counted in the world, no action was done twice
// and none was lost without the mind's knowing. It remembers nothing that did
// not happen. And its life, lived again from the record, is the same.
func TestDyingLosesNothing(t *testing.T) {
	dir := t.TempDir()
	dyingLosesNothing(t, func(b mind.Birth) (*mind.Mind, Journal, error) { return Begin(dir, b) },
		func(take func(mind.Input) error) error { return journal.Relive(dir, take) })
}

// The same with a life in the mind's own database.
func TestDyingLosesNothingInADatabase(t *testing.T) {
	d, err := db.Open(t.Context(), storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	dyingLosesNothing(t, func(b mind.Birth) (*mind.Mind, Journal, error) {
		l, m, err := d.OpenLife(t.Context(), "test")
		if err != nil {
			return nil, nil, err
		}
		return m, l, Born(m, l, b)
	}, func(take func(mind.Input) error) error { return d.Relive(t.Context(), "test", take) })
}

// models are made up: they take their time, and every third fails. No question
// may reach them twice, for each would be paid for twice.
type models struct {
	t        *testing.T
	mu       sync.Mutex
	asked    map[string]bool
	answered int
}

func (f *models) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asked)
}

func (f *models) think(ctx context.Context, q mind.Question) mind.Answer {
	f.mu.Lock()
	if f.asked[q.ID] {
		f.t.Errorf("%s was asked twice", q.ID)
	}
	f.asked[q.ID] = true
	n := len(f.asked)
	f.mu.Unlock()
	select {
	case <-ctx.Done():
		return mind.Answer{ID: q.ID, Failed: "late"}
	case <-time.After(time.Duration(n%5) * 60 * time.Millisecond):
	}
	if n%3 == 0 {
		return mind.Answer{ID: q.ID, Failed: "no_money"}
	}
	f.mu.Lock()
	f.answered++
	f.mu.Unlock()
	a := mind.Answer{ID: q.ID, Micros: 500, Judged: map[string]mind.Judged{"worth": {Permille: 600, Option: "small"}}}
	for i, kind := range q.Of {
		a.Judged["food "+kind] = mind.Judged{Permille: 450 * (i % 3)}
		a.Guesses = append(a.Guesses, mind.Guess{Says: mind.Food, Kind: kind})
	}
	return a
}

func dyingLosesNothing(t *testing.T, begin func(mind.Birth) (*mind.Mind, Journal, error), relive func(func(mind.Input) error) error) {
	p := newPlace(t)
	rng := rand.New(rand.NewPCG(1, 2))
	made := &models{t: t, asked: map[string]bool{}}
	first := mind.Birth{WorldID: "wld_island", CreatureID: "ent_000001", Seed: 21}
	deaths := map[string]int{}
	worlds := 0
	// Until enough has happened, within what a slow machine needs.
	for end, begun := time.Now().Add(120*time.Second), int64(0); begun < 60 || len(deaths) < 3 || worlds < 7 || made.count() < 5; {
		if time.Now().After(end) {
			t.Fatalf("after 120 s: %d actions, deaths %v, %d of the world, %d questions", begun, deaths, worlds, made.count())
		}
		m, j, err := begin(first)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		after := 1 + rng.IntN(60) // takes until it dies
		l := &Life{Mind: m, Journal: j, URL: "http://" + p.addr, Key: key, Log: slog.New(slog.DiscardHandler), pause: 20 * time.Millisecond, Think: made.think}
		l.halt = func(point string) bool {
			if after--; after <= 0 {
				deaths[point]++
				return true
			}
			return false
		}
		if rng.IntN(3) == 0 {
			// The world dies first this time, and comes back.
			worlds++
			died := make(chan struct{})
			// Late enough that the mind has come in and looked around.
			wait := time.Duration(400+rng.IntN(500)) * time.Millisecond
			go func() {
				defer close(died)
				time.Sleep(wait)
				p.crash()
				p.start()
			}()
			after += 60
			err = l.Run(ctx)
			<-died
		} else {
			err = l.Run(ctx)
		}
		cancel()
		if !errors.Is(err, errHalted) && err != nil {
			t.Fatal(err)
		}
		begun = m.Commands
		if err := j.Close(); err != nil {
			t.Fatal(err)
		}
	}
	// One last visit, undisturbed, until what it began is settled.
	m, j, err := begin(first)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	l := &Life{Mind: m, Journal: j, URL: "http://" + p.addr, Key: key, Log: slog.New(slog.DiscardHandler), pause: 20 * time.Millisecond, Think: made.think}
	left := 100
	l.halt = func(point string) bool {
		left--
		return point == "before asking" && left <= 0 && m.Doing == nil
	}
	_ = l.Run(ctx)
	final, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}

	// Live it again, and note what the mind thought became of each command.
	again := mind.New()
	thought := map[contracts.CommandID]contracts.ActionCommand{}
	believed := map[contracts.CommandID]bool{} // ended, by the mind
	var asked contracts.CommandID
	restarts, lost := 0, 0
	looked := map[contracts.Tick]bool{} // the ticks it looked at since the world last went on
	var run, last []contracts.Tick      // the looks of this run of the world, and of those before
	var epoch contracts.Epoch
	answers, failed := 0, 0
	err = relive(func(in mind.Input) error {
		if a := in.Answer; a != nil {
			if answers++; a.Failed != "" {
				failed++
			}
		}
		before := again.Doing
		if _, err := again.Take(in); err != nil {
			return err
		}
		if before != nil && (again.Doing == nil || again.Doing.Command.CommandID != before.Command.CommandID) {
			believed[before.Command.CommandID] = true
		}
		if d := again.Doing; d != nil && d.Command.CommandID != asked {
			asked = d.Command.CommandID
			if _, twice := thought[asked]; twice {
				t.Errorf("two ideas under the name %s", asked)
			}
			thought[asked] = d.Command
		}
		r := in.Reply
		if r == nil {
			return nil
		}
		if r.MindWelcome != nil && r.MindWelcome.Epoch != epoch {
			restarts++
			epoch = r.MindWelcome.Epoch
			last, run = append(last, run...), nil
			clear(looked)
		}
		if r.MindSeen != nil {
			run = append(run, r.MindSeen.Observation.Tick)
			looked[r.MindSeen.Observation.Tick] = true
		}
		if r.MindHeard == nil {
			return nil
		}
		for _, e := range r.MindHeard.Events {
			w := e.Payload.WorldStartedEvent
			if w == nil || w.RestoredFromTick == nil {
				continue
			}
			never := map[contracts.Tick]bool{}
			for _, tick := range last {
				if tick > *w.RestoredFromTick && !looked[tick] {
					never[tick] = true
				}
			}
			last = nil
			lost += len(never)
			for name, tick := range again.Known.Been {
				if never[tick] {
					t.Errorf("it remembers %s at tick %d; the world went on from %d", name, tick, *w.RestoredFromTick)
				}
			}
			for name, place := range again.Known.Places {
				if never[place.Seen] {
					t.Errorf("it remembers %s as it was at tick %d; the world went on from %d", name, place.Seen, *w.RestoredFromTick)
				}
			}
			for name, kind := range again.Known.Kinds {
				if never[kind.Last] || never[kind.First] {
					t.Errorf("it remembers a %s at tick %d; the world went on from %d", name, kind.Last, *w.RestoredFromTick)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if relived, err := again.Save(); err != nil || string(relived) != string(final) {
		t.Fatalf("lived again, it was another life: %v", err)
	}
	ended, admitted := p.verdicts()
	for id, n := range admitted {
		if _, ok := thought[id]; !ok || n != 1 {
			t.Errorf("the world took %s on %d times, thought of: %v", id, n, ok)
		}
	}
	// What the world did under a name is what the mind meant by it.
	rows, err := p.log.Admissions(t.Context(), "wld_island", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		meant, done := thought[row.Command.CommandID], row.Command
		if meant.ObservedTick != done.ObservedTick || meant.Action.Kind() != done.Action.Kind() {
			t.Errorf("%s: it meant to %s at tick %d, and did %s of tick %d", done.CommandID, meant.Action.Kind(), meant.ObservedTick, done.Action.Kind(), done.ObservedTick)
		}
	}
	for id := range thought {
		if _, ok := ended[id]; ok != believed[id] && id != asked {
			t.Errorf("%s ended in the world: %v; the mind thinks so: %v", id, ok, believed[id])
		}
		if admitted[id] == 0 && id != asked {
			t.Errorf("%s never reached the world, and the mind let it go", id)
		}
	}
	if len(made.asked) < 5 || answers == 0 || failed == 0 || failed == answers || len(made.asked) == answers {
		t.Errorf("%d questions, %d answers, %d of them no: it was not put to the test", len(made.asked), answers, failed)
	}
	t.Logf("%d questions, of which %d got an answer to the mind, %d of them a no", len(made.asked), answers, failed)
	t.Logf("%d actions, the mind died %v, the world %d times, %d runs of it seen, %d looks that never were, %d inputs", len(thought), deaths, worlds, restarts, lost, again.Inputs)
}

// A mind that leaves in good order says so, and comes back to the same life.
func TestLeavingAndComingBack(t *testing.T) {
	p := newPlace(t)
	dir := t.TempDir()
	birth := mind.Birth{WorldID: "wld_island", CreatureID: "ent_000001", Seed: 3}
	var character mind.Character
	inputs := int64(0)
	for range 3 {
		birth.Seed++ // chance would give another seed each time
		m, j, err := Begin(dir, birth)
		if err != nil {
			t.Fatal(err)
		}
		if inputs > 0 && (m.Inputs < inputs || m.Character != character) {
			t.Fatal("another creature woke up")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 700*time.Millisecond)
		if err := (&Life{Mind: m, Journal: j, URL: "http://" + p.addr, Key: key, Log: slog.New(slog.DiscardHandler)}).Run(ctx); err != nil {
			t.Fatal(err)
		}
		cancel()
		if m.Connected || m.Inputs == inputs {
			t.Fatalf("it lived nothing, or thinks it is still there: %+v", m.Inputs)
		}
		inputs, character = m.Inputs, m.Character
		_ = j.Close()
		// It wrote itself down whole, so nothing is left to relive.
		if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("mind-%d.json", inputs))); err != nil {
			t.Fatalf("after %d inputs: %v", inputs, err)
		}
		if rest, err := os.Stat(filepath.Join(dir, fmt.Sprintf("life-%d.jsonl", inputs))); err != nil || rest.Size() != 0 {
			t.Fatalf("there is something left to relive: %v, %v", rest, err)
		}
	}
	if _, _, err := Begin(dir, mind.Birth{WorldID: "wld_island", CreatureID: "ent_000002"}); err == nil {
		t.Fatal("one creature woke in another's life")
	}
	m, j, err := Begin(dir, birth)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = j.Close() }()
	if err := (&Life{Mind: m, Journal: j, URL: "http://" + p.addr, Key: "a-wrong-key-of-thirty-characters", Log: slog.New(slog.DiscardHandler)}).Run(t.Context()); err == nil {
		t.Fatal("a wrong key was tried for ever")
	}
}
