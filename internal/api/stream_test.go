package api_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"symbios/generated/go/contracts"
	"symbios/internal/api"
	"symbios/internal/runtime"
)

// smallSendBuffers gives accepted connections a 4 KiB send buffer, so a
// client that pauses reading blocks the server's writer quickly.
type smallSendBuffers struct{ net.Listener }

func (l smallSendBuffers) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetWriteBuffer(4096)
	}
	return c, err
}

// streamServer serves a fresh island with the given heartbeat interval over
// small send buffers.
func streamServer(t *testing.T, heartbeat time.Duration) (*httptest.Server, *runtime.Runtime) {
	t.Helper()
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	log := runtime.NewMemoryEventLog()
	rt, err := runtime.New(runtime.Config{}, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer((&api.Server{Runtime: rt, Events: log, StreamHeartbeat: heartbeat}).Handler())
	srv.Listener = smallSendBuffers{srv.Listener}
	srv.Start()
	t.Cleanup(srv.Close)
	return srv, rt
}

// wsURL turns the test server's http URL into the stream URL for a world.
func wsURL(base, world, query string) string {
	u := "ws" + strings.TrimPrefix(base, "http") + "/v1/worlds/" + world + "/stream"
	if query != "" {
		u += "?" + query
	}
	return u
}

func dialStream(t *testing.T, base, query string) *websocket.Conn {
	t.Helper()
	return dialWith(t, base, query, nil)
}

func dialWith(t *testing.T, base, query string, opts *websocket.DialOptions) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c, resp, err := websocket.Dial(ctx, wsURL(base, "wld_island", query), opts)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial stream: status %d: %v", status, err)
	}
	c.SetReadLimit(8 << 20)
	t.Cleanup(func() { _ = c.CloseNow() })
	return c
}

// next reads one message and requires it to validate as a StreamMessage.
func next(t *testing.T, c *websocket.Conn) contracts.StreamMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	typ, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read stream: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("stream frame type %v, want text", typ)
	}
	msg, err := contracts.Decode[contracts.StreamMessage](data)
	if err != nil {
		t.Fatalf("stream message violates its contract: %v\n%s", err, data)
	}
	return msg
}

func TestStreamSendsHelloSnapshotThenOneDeltaPerTick(t *testing.T) {
	srv, rt := setup(t, "")
	c := dialStream(t, srv.URL, "")

	hello := next(t, c).HelloMessage
	if hello == nil {
		t.Fatal("first message is not hello")
	}
	if hello.ProtocolVersion != contracts.CurrentProtocolVersion || hello.WorldID != "wld_island" || hello.Epoch != rt.Epoch() ||
		hello.StepMillis != 100 || hello.HeartbeatIntervalMillis != 2000 || hello.Resume != contracts.ResumeModeSnapshot {
		t.Fatalf("hello: %+v", *hello)
	}
	snap := next(t, c).SnapshotMessage
	if snap == nil {
		t.Fatal("second message is not a snapshot")
	}
	if snap.Snapshot.Epoch != rt.Epoch() || snap.Snapshot.Revision != rt.Snapshot().Revision {
		t.Fatalf("snapshot cursors: %+v", snap.Snapshot)
	}

	revision := snap.Snapshot.Revision
	for i := range 5 {
		if err := rt.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		d := next(t, c).DeltaMessage
		if d == nil {
			t.Fatalf("tick %d: expected a delta", i)
		}
		if d.Delta.BaseRevision != revision || d.Delta.Revision != revision+1 || d.Delta.Epoch != rt.Epoch() {
			t.Fatalf("tick %d: delta %d -> %d after revision %d", i, d.Delta.BaseRevision, d.Delta.Revision, revision)
		}
		revision = d.Delta.Revision
	}
}

func tick(t *testing.T, rt *runtime.Runtime, n int) {
	t.Helper()
	for range n {
		if err := rt.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

func send(t *testing.T, c *websocket.Conn, typ websocket.MessageType, body string) {
	t.Helper()
	if err := c.Write(t.Context(), typ, []byte(body)); err != nil {
		t.Fatal(err)
	}
}

// open reads hello and the first snapshot.
func open(t *testing.T, c *websocket.Conn) contracts.WorldSnapshot {
	t.Helper()
	if next(t, c).HelloMessage == nil {
		t.Fatal("first message is not hello")
	}
	snap := next(t, c).SnapshotMessage
	if snap == nil {
		t.Fatal("second message is not a snapshot")
	}
	return snap.Snapshot
}

func TestStreamSendsCommittedEventsInOrderBeforeTheirDelta(t *testing.T) {
	srv, rt := setup(t, "")
	c := dialStream(t, srv.URL, "")
	snap := open(t, c)

	oak, within := contracts.EntityID("ent_000011"), 1.5
	cmd := contracts.ActionCommand{CommandID: "cmd_walk0001", WorldID: "wld_island", CreatureID: "ent_000001",
		Issuer: contracts.CommandIssuerTestScript, ExpiresAtTick: 100, IssuedAtUnixMillis: 1796637600000,
		Action: contracts.ActionParams{MoveToParams: &contracts.MoveToParams{TargetEntityID: &oak, ArriveWithinMeters: &within}}}
	if _, err := rt.SubmitAction(t.Context(), cmd); err != nil {
		t.Fatal(err)
	}
	tick(t, rt, 200)
	want := rt.Snapshot()

	cursor, revision := snap.EventCursor, snap.Revision
	writtenTick, writtenCursor := snap.Tick, snap.EventCursor
	var pending []contracts.WorldEvent // events not yet followed by their delta
	statuses := map[contracts.ActionStatus]bool{}
	for revision < want.Revision {
		m := next(t, c)
		switch {
		case m.EventMessage != nil:
			e := m.EventMessage.Event
			if contracts.EventCursor(e.Seq) != cursor+1 {
				t.Fatalf("event seq %d after %d", e.Seq, cursor)
			}
			cursor = contracts.EventCursor(e.Seq)
			// Broadcast only after commit: the event is already in the log.
			code, body := get(t, fmt.Sprintf("%s/v1/worlds/wld_island/events?after=%d&limit=1", srv.URL, e.Seq-1), "")
			page := mustContract[contracts.EventPage](t, code, 200, body)
			if len(page.Events) != 1 || page.Events[0].Seq != e.Seq || page.Events[0].Tick != e.Tick {
				t.Fatalf("streamed event %d is not the committed one: %+v", e.Seq, page.Events)
			}
			if a := e.Payload.ActionStatusChangedEvent; a != nil {
				statuses[a.Status] = true
			}
			pending = append(pending, e)
		case m.DeltaMessage != nil:
			d := m.DeltaMessage.Delta
			if d.BaseRevision != revision {
				t.Fatalf("delta base %d after revision %d", d.BaseRevision, revision)
			}
			// The change that committed these events published this delta.
			for _, e := range pending {
				if e.Tick != d.Tick {
					t.Fatalf("event %d of tick %d was followed by the delta of tick %d", e.Seq, e.Tick, d.Tick)
				}
			}
			pending, revision = nil, d.Revision
			writtenTick, writtenCursor = d.Tick, cursor
		case m.HeartbeatMessage != nil:
			// A wall-clock heartbeat may arrive between an event and its
			// delta. Only the last snapshot or delta advances its position.
			h := m.HeartbeatMessage
			if h.Epoch != snap.Epoch || h.Revision != revision || h.Tick != writtenTick || h.EventCursor != writtenCursor {
				t.Fatalf("heartbeat %+v after revision %d tick %d cursor %d", *h, revision, writtenTick, writtenCursor)
			}
		default:
			t.Fatalf("unexpected %s", m.Type())
		}
	}
	if len(pending) != 0 || cursor != want.EventCursor {
		t.Fatalf("stream ended at cursor %d with %d events pending, log at %d", cursor, len(pending), want.EventCursor)
	}
	if !statuses[contracts.ActionStatusAccepted] || !statuses[contracts.ActionStatusRunning] || !statuses[contracts.ActionStatusCompleted] {
		t.Fatalf("walk statuses streamed: %v", statuses)
	}
}

func TestStreamHeartbeatsNeverOutrunTheLastDelta(t *testing.T) {
	const interval = 100 * time.Millisecond
	srv, rt := streamServer(t, interval)
	c := dialWith(t, srv.URL, "", smallWindow())
	if h := next(t, c).HelloMessage; h == nil || h.HeartbeatIntervalMillis != 100 {
		t.Fatal("hello does not advertise the heartbeat interval")
	}
	snap := next(t, c).SnapshotMessage.Snapshot
	revision, tickAt, cursor := snap.Revision, snap.Tick, snap.EventCursor

	// read consumes one message; a heartbeat must report exactly the last
	// delta (or snapshot) read before it.
	read := func() *contracts.HeartbeatMessage {
		t.Helper()
		m := next(t, c)
		switch {
		case m.DeltaMessage != nil:
			revision, tickAt = m.DeltaMessage.Delta.Revision, m.DeltaMessage.Delta.Tick
		case m.EventMessage != nil:
			cursor = contracts.EventCursor(m.EventMessage.Event.Seq)
		case m.HeartbeatMessage != nil:
			hb := m.HeartbeatMessage
			if hb.Epoch != rt.Epoch() || hb.Revision != revision || hb.Tick != tickAt || hb.EventCursor != cursor || hb.Blocks != snap.Blocks {
				t.Fatalf("heartbeat %+v after delta r%d t%d, cursor %d", *hb, revision, tickAt, cursor)
			}
			return hb
		default:
			t.Fatalf("unexpected %s", m.Type())
		}
		return nil
	}

	// Each round queues 200 deltas (under the 256-frame queue) while the
	// client does not read, so the writer blocks on full buffers with deltas
	// still queued when heartbeats fall due. Catching up must then show a
	// heartbeat between deltas, behind the runtime's revision.
	behind := 0
	for range 5 {
		tick(t, rt, 200)
		time.Sleep(3 * interval)
		for want := rt.Snapshot().Revision; revision < want; {
			if hb := read(); hb != nil && hb.Revision < want {
				behind++
			}
		}
	}
	if behind == 0 {
		t.Fatal("no heartbeat arrived while deltas were queued; the test did not exercise the rule")
	}

	// Idle and caught up: the next heartbeat reports the runtime's own
	// cursors and the block fingerprint /blocks serves.
	want := rt.Snapshot()
	hb := read()
	for hb == nil {
		hb = read()
	}
	if hb.Revision != want.Revision || hb.Tick != want.Tick || hb.EventCursor != want.EventCursor || hb.Blocks != want.Blocks {
		t.Fatalf("idle heartbeat %+v, runtime %+v", *hb, want)
	}
	blocks := download(t, srv.URL+"/v1/worlds/wld_island/blocks?chunks=0")
	if hb.Blocks.Fingerprint != blocks.Fingerprint {
		t.Fatalf("heartbeat fingerprint %s, /blocks %s", hb.Blocks.Fingerprint, blocks.Fingerprint)
	}
}

func TestStreamAnswersResyncAndIgnoresOtherMessages(t *testing.T) {
	srv, rt := setup(t, "")
	c := dialStream(t, srv.URL, "")
	open(t, c)
	tick(t, rt, 3)
	for range 3 {
		if next(t, c).DeltaMessage == nil {
			t.Fatal("expected a delta")
		}
	}

	for _, bad := range []struct {
		typ  websocket.MessageType
		body string
	}{
		{websocket.MessageText, `{"type":"subscribe"}`},
		{websocket.MessageText, `{"type":"resync","reason":"because"}`},
		{websocket.MessageText, `not json`},
		{websocket.MessageBinary, `{"type":"resync","reason":"manual"}`},
	} {
		send(t, c, bad.typ, bad.body)
		e := next(t, c).ErrorMessage
		if e == nil || e.Fatal || e.Error.Code != contracts.ErrorCodeInvalidContract {
			t.Fatalf("%q: expected a non-fatal invalid_contract error, got %+v", bad.body, e)
		}
	}

	send(t, c, websocket.MessageText, `{"type":"resync","reason":"manual"}`)
	snap := next(t, c).SnapshotMessage
	if snap == nil || snap.Snapshot.Revision != rt.Snapshot().Revision {
		t.Fatalf("resync did not answer with a current snapshot: %+v", snap)
	}
	tick(t, rt, 1)
	d := next(t, c).DeltaMessage
	if d == nil || d.Delta.BaseRevision != snap.Snapshot.Revision {
		t.Fatal("deltas do not continue from the resync snapshot")
	}
}

func TestStreamAnswersAnyResumeWithASnapshot(t *testing.T) {
	srv, rt := setup(t, "")
	tick(t, rt, 2)
	for _, query := range []string{"epoch=ep_00000000000000000000&revision=7", "epoch=" + string(rt.Epoch()) + "&revision=1"} {
		c := dialStream(t, srv.URL, query)
		h := next(t, c).HelloMessage
		if h == nil || h.Epoch != rt.Epoch() || h.Resume != contracts.ResumeModeSnapshot {
			t.Fatalf("%s: hello %+v", query, h)
		}
		if s := next(t, c).SnapshotMessage; s == nil || s.Snapshot.Revision != 2 {
			t.Fatalf("%s: no snapshot after hello", query)
		}
	}
}

func TestStreamRejectsUnknownWorldsAndForeignOrigins(t *testing.T) {
	srv, _ := setup(t, "")
	ctx := t.Context()

	_, resp, err := websocket.Dial(ctx, wsURL(srv.URL, "wld_nope", ""), nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown world: %v %v", resp, err)
	}
	var body [512]byte
	n, _ := resp.Body.Read(body[:])
	mustContract[contracts.APIError](t, resp.StatusCode, http.StatusNotFound, body[:n])

	code, _ := get(t, srv.URL+"/v1/worlds/wld_island/stream", "")
	if code != http.StatusUpgradeRequired {
		t.Fatalf("plain GET: status %d, want 426", code)
	}

	foreign := &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"http://127.0.0.1:5173"}}}
	if _, resp, err := websocket.Dial(ctx, wsURL(srv.URL, "wld_island", ""), foreign); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin accepted: %v %v", resp, err)
	}
	same := &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {srv.URL}}}
	open(t, dialWith(t, srv.URL, "", same))
}

// smallWindow dials with a 4 KiB receive buffer so a client that stops
// reading backs the server up after a few hundred messages.
func smallWindow() *websocket.DialOptions {
	d := &net.Dialer{Control: func(_, _ string, c syscall.RawConn) error {
		var err error
		if cerr := c.Control(func(fd uintptr) { err = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4096) }); cerr != nil {
			return cerr
		}
		return err
	}}
	return &websocket.DialOptions{HTTPClient: &http.Client{Transport: &http.Transport{DialContext: d.DialContext}}}
}

func TestStreamClosesAStalledClientWithoutDelayingOthers(t *testing.T) {
	srv, rt := setup(t, "")
	stalled := dialWith(t, srv.URL, "", smallWindow())
	healthy := dialStream(t, srv.URL, "")
	base := open(t, healthy).Revision

	// The healthy client reads everything, checks continuity and reports each
	// revision. Ticks wait for it, never for the stalled client, so only a
	// socket that stopped draining can fill a queue.
	seen := make(chan contracts.Revision, 1024)
	readErr := make(chan error, 1)
	go func() {
		revision := base
		for {
			_, data, err := healthy.Read(context.Background())
			if err != nil {
				readErr <- err
				return
			}
			m, err := contracts.Decode[contracts.StreamMessage](data)
			if err != nil {
				readErr <- err
				return
			}
			if d := m.DeltaMessage; d != nil {
				if d.Delta.BaseRevision != revision {
					readErr <- fmt.Errorf("healthy client: delta base %d after revision %d", d.Delta.BaseRevision, revision)
					return
				}
				revision = d.Delta.Revision
				seen <- revision
			}
		}
	}()
	step := func() {
		t.Helper()
		tick(t, rt, 1)
		want := rt.Snapshot().Revision
		for {
			select {
			case r := <-seen:
				if r == want {
					return
				}
			case err := <-readErr:
				t.Fatal(err)
			case <-time.After(5 * time.Second):
				t.Fatalf("healthy client never reached revision %d", want)
			}
		}
	}

	ticks := 0
	for rt.Subscribers() == 2 {
		if ticks == 100_000 {
			t.Fatal("stalled client still subscribed after 100000 ticks")
		}
		step()
		ticks++
	}
	t.Logf("stalled client dropped after %d ticks", ticks)
	if ticks < 256 {
		t.Fatalf("dropped after %d ticks, before its 256-frame queue could fill", ticks)
	}

	// The stalled client finds its stream closed once it reads again: with
	// 1008 if the close frame got through, abnormally otherwise.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var err error
	for err == nil {
		_, _, err = stalled.Read(ctx)
	}
	if status := websocket.CloseStatus(err); errors.Is(err, context.DeadlineExceeded) || status != websocket.StatusPolicyViolation && status != -1 {
		t.Fatalf("stalled client closed with %v", err)
	}

	// The healthy client keeps receiving every revision.
	for range 3 {
		step()
	}
	if rt.Subscribers() != 1 {
		t.Fatalf("subscribers %d", rt.Subscribers())
	}
}
