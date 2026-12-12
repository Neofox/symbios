package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

// The observer stream, GET /v1/worlds/{worldId}/stream (ADR 0005).
//
// Each connection writes hello, then drains its runtime subscription: a
// snapshot first, then the durable events and the one delta of every
// revision, in commit order. The runtime never waits for a connection. When
// a connection's queue of streamQueue frames is full the runtime drops it,
// and the connection closes with StatusPolicyViolation (1008), or abnormally
// when the close frame cannot be delivered. Reconnects are always answered
// with a snapshot (hello.resume "snapshot"); the ?epoch=&revision= resume
// parameters are accepted and not needed. Heartbeats report the position of
// the last snapshot or delta this connection wrote, so they never announce a
// revision the client has not been sent. The only client message is resync;
// anything else is answered with a non-fatal invalid_contract error.
const (
	// Leave the ordinary 256-frame headroom alongside a complete
	// replacement of 32,768 owners by 32,768 others (ADR 0015).
	streamQueue            = 256 + 1024
	defaultStreamHeartbeat = 2 * time.Second
	maxClientMessage       = 4 << 10
	clientErrorReplies     = 4
	// closeGrace bounds how long a closing stream waits for its close frame to
	// be written and answered. A client that does not read is cut off then.
	closeGrace = time.Second
)

var (
	errSlowConsumer  = errors.New("stream queue overflowed")
	errContractFrame = errors.New("stream message failed contract validation")
)

func (s *Server) heartbeatInterval() time.Duration {
	if s.StreamHeartbeat <= 0 {
		return defaultStreamHeartbeat
	}
	return s.StreamHeartbeat
}

// clientInbox carries what the reader goroutine received to the writer, which
// owns every write. resync coalesces; surplus error replies are dropped.
type clientInbox struct {
	resync chan struct{}
	errs   chan string
}

func (in *clientInbox) reject(msg string) {
	select {
	case in.errs <- msg:
	default:
	}
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	if !s.world(w, r) {
		return
	}
	// nil options keep coder/websocket's same-origin check: a browser Origin
	// must name the request's Host.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.logger().Warn("api: stream handshake refused", "err", err)
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(maxClientMessage)
	sub := s.Runtime.Subscribe(streamQueue)
	defer sub.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	in := &clientInbox{resync: make(chan struct{}, 1), errs: make(chan string, clientErrorReplies)}
	readErr := make(chan error, 1)
	go func() { readErr <- readClient(ctx, conn, in) }()

	// A dropped subscriber's writer is most likely blocked on a full socket.
	// If it is still blocked after closeGrace, cancelling its writes aborts
	// that write and closes the connection without a close frame.
	writeCtx, stopWrites := context.WithCancel(ctx)
	defer stopWrites()
	go func() {
		select {
		case <-sub.Dropped():
			time.AfterFunc(closeGrace, stopWrites)
		case <-writeCtx.Done():
		}
	}()

	err = s.serveStream(writeCtx, conn, sub, in, readErr)
	// The close handshake needs the read side, which the reader goroutine
	// holds until the client answers; cancelling ctx releases it.
	closeStream := func(code websocket.StatusCode, reason string) {
		t := time.AfterFunc(closeGrace, cancel)
		defer t.Stop()
		_ = conn.Close(code, reason)
	}
	switch {
	case errors.Is(err, errSlowConsumer):
		s.logger().Info("api: stream client too slow; closing", "queue", streamQueue)
		closeStream(websocket.StatusPolicyViolation, "client too slow: stream queue overflowed")
	case errors.Is(err, errContractFrame):
		s.logger().Error("api: stream message violates contract", "err", err)
		closeStream(websocket.StatusInternalError, "stream message failed contract validation")
	case websocket.CloseStatus(err) == websocket.StatusNormalClosure || websocket.CloseStatus(err) == websocket.StatusGoingAway:
	default:
		s.logger().Info("api: stream closed", "err", err)
	}
}

// serveStream writes until the client leaves, the runtime drops it or a
// write fails.
func (s *Server) serveStream(ctx context.Context, conn *websocket.Conn, sub *runtime.Subscription, in *clientInbox, readErr <-chan error) error {
	rt := s.Runtime
	interval := s.heartbeatInterval()
	hello := &contracts.HelloMessage{ProtocolVersion: contracts.CurrentProtocolVersion, WorldID: rt.WorldID(), Epoch: rt.Epoch(),
		ServerUnixMillis: nowMillis(), StepMillis: rt.Manifest().Clock.StepMillis,
		HeartbeatIntervalMillis: interval.Milliseconds(), Resume: contracts.ResumeModeSnapshot}
	if err := writeMessage(ctx, conn, contracts.StreamMessage{HelloMessage: hello}); err != nil {
		return err
	}
	heartbeat := time.NewTicker(interval)
	defer heartbeat.Stop()
	var written *runtime.StreamState // position of the last snapshot or delta written
	snapshotQueued := true           // Subscribe queued the first one
	for {
		// A drop outranks the frames still queued: they are stale.
		select {
		case <-sub.Dropped():
			return errSlowConsumer
		default:
		}
		select {
		case <-sub.Dropped():
			return errSlowConsumer
		case err := <-readErr:
			return err
		case f := <-sub.Frames():
			data, err := f.JSON()
			if err != nil {
				return errors.Join(errContractFrame, err)
			}
			if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
				return dropped(sub, err)
			}
			if f.State != nil {
				written = f.State
			}
			if f.Message.SnapshotMessage != nil {
				snapshotQueued = false
			}
		case <-in.resync:
			if !snapshotQueued {
				snapshotQueued = true
				sub.Resync()
			}
		case msg := <-in.errs:
			e := &contracts.ErrorMessage{Error: contracts.APIError{Code: contracts.ErrorCodeInvalidContract, Message: msg}, Fatal: false}
			if err := writeMessage(ctx, conn, contracts.StreamMessage{ErrorMessage: e}); err != nil {
				return dropped(sub, err)
			}
		case <-heartbeat.C:
			if written == nil {
				continue
			}
			hb := &contracts.HeartbeatMessage{ServerUnixMillis: nowMillis(), Epoch: rt.Epoch(), Tick: written.Tick,
				Revision: written.Revision, EventCursor: written.EventCursor, Blocks: written.Blocks}
			if err := writeMessage(ctx, conn, contracts.StreamMessage{HeartbeatMessage: hb}); err != nil {
				return dropped(sub, err)
			}
		}
	}
}

// dropped reports a write aborted by the runtime dropping the subscriber as
// the slow consumer it is.
func dropped(sub *runtime.Subscription, err error) error {
	select {
	case <-sub.Dropped():
		return errSlowConsumer
	default:
		return err
	}
}

func writeMessage(ctx context.Context, conn *websocket.Conn, m contracts.StreamMessage) error {
	data, err := contracts.Encode(m)
	if err != nil {
		return errors.Join(errContractFrame, err)
	}
	return conn.Write(ctx, websocket.MessageText, data)
}

// readClient reads client messages until the connection ends. Only resync is
// a request; any other message gets a non-fatal error and is ignored.
func readClient(ctx context.Context, conn *websocket.Conn, in *clientInbox) error {
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		if typ != websocket.MessageText {
			in.reject("binary messages are not accepted; send a JSON ClientMessage")
			continue
		}
		if m, err := contracts.Decode[contracts.ClientMessage](data); err != nil || m.ResyncRequest == nil {
			in.reject(`not a valid ClientMessage; the only request is {"type":"resync","reason":...}`)
			continue
		}
		select {
		case in.resync <- struct{}{}:
		default:
		}
	}
}

func nowMillis() contracts.UnixMillis { return contracts.UnixMillis(time.Now().UnixMilli()) }
