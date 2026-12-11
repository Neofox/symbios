package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// view runs only the isolated weather experiment. There are no runtime,
// operator store, credential or command-file inputs on this path.
func view(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("view", flag.ContinueOnError)
	f.SetOutput(progress)
	port := f.Int("port", 8091, "loopback port for the lab WebSocket")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *port < 1 || *port > 65535 {
		return errors.New("usage: worldlab view [-port 8091]")
	}
	data, err := weatherWorld("worlds/island", "assets/runtime")
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: viewHandler(data), ReadHeaderTimeout: 5 * time.Second}
	fmt.Fprintf(progress, "World Lab · ws://%s/v1/lab/weather · seed %d\n", srv.Addr, data.Manifest.Seed)
	return srv.ListenAndServe()
}

func viewHandler(data runtime.WorldData) http.Handler {
	mux := http.NewServeMux()
	slots := make(chan struct{}, 4)
	mux.HandleFunc("GET /v1/lab/weather", func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		c.SetReadLimit(64)
		if err := watchWeather(r.Context(), c, data); errors.Is(err, errTarget) {
			c.Close(websocket.StatusPolicyViolation, "expected an absolute tick 1 to 3000 steps ahead")
		} else if err != nil && websocket.CloseStatus(err) == -1 {
			c.Close(websocket.StatusInternalError, "weather experiment stopped")
		}
	})
	return mux
}

var errTarget = errors.New("invalid lab target tick")

// A lab socket owns one RunLab call. Each request is the generated Tick scalar,
// never a command. Yield every intervening event before the target snapshot.
// Waiting here is the pause mechanism and bounds unconsumed work to one batch.
func watchWeather(ctx context.Context, c *websocket.Conn, data runtime.WorldData) error {
	epoch := runtime.NewEpoch()
	write := func(m contracts.StreamMessage) error {
		raw, err := contracts.Encode(m)
		if err != nil {
			return err
		}
		deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return c.Write(deadline, websocket.MessageText, raw)
	}
	hello := contracts.HelloMessage{ProtocolVersion: contracts.CurrentProtocolVersion, WorldID: data.Manifest.WorldID,
		Epoch: epoch, StepMillis: data.Manifest.Clock.StepMillis, HeartbeatIntervalMillis: 2000, Resume: contracts.ResumeModeSnapshot}
	if err := write(contracts.StreamMessage{HelloMessage: &hello}); err != nil {
		return err
	}
	var target contracts.Tick
	limit := contracts.Tick((1<<53 - 1) / hello.StepMillis)
	_, err := runtime.RunLab(data, limit, func() time.Time { return time.Unix(0, 0) }, func(s *world.State, events []contracts.WorldEvent) error {
		// The initial snapshot includes the start event. Its internal reproducible
		// lab epoch stays private. Each observer connection gets a distinct epoch.
		if s.Tick != 0 {
			for _, e := range events {
				if err := write(contracts.StreamMessage{EventMessage: &contracts.EventMessage{Event: e}}); err != nil {
					return err
				}
			}
		}
		if s.Tick != target {
			return nil
		}
		snap := contracts.WorldSnapshot{ProtocolVersion: contracts.CurrentProtocolVersion, WorldID: s.WorldID, Epoch: epoch,
			Revision: contracts.Revision(s.Tick) + 1, Tick: s.Tick, SimMillis: s.SimMillis(), EventCursor: s.DurableCursor(),
			Blocks: s.BlockSummary(), Entities: s.Entities(), Environment: s.WorldEnvironment(),
			Status: contracts.RuntimeStatus{Simulation: contracts.SimulationStatePaused, Cognition: contracts.CognitionStateDisabled, Telemetry: contracts.TelemetryStateSyntheticOnly}}
		if err := write(contracts.StreamMessage{SnapshotMessage: &contracts.SnapshotMessage{Snapshot: snap}}); err != nil {
			return err
		}
		if s.Tick == limit {
			return nil
		}
		kind, raw, err := c.Read(ctx)
		if err != nil {
			return err
		}
		if kind != websocket.MessageText || contracts.Validate("Tick", raw) != nil || json.Unmarshal(raw, &target) != nil || target <= s.Tick || target > limit || target-s.Tick > 3000 {
			return errTarget
		}
		return nil
	})
	return err
}
