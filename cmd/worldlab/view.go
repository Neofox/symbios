package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const (
	labBatchTicks = 3000
	// A script can emit several ordered events in one tick. Bound the
	// client-side batch even if a future experiment becomes event-heavy.
	labBatchEvents = 8192
)

// The CLI selects the entire experiment. HTTP clients can only select a
// target tick and inspect a supporting cell in their own cold run.
func view(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("view", flag.ContinueOnError)
	f.SetOutput(progress)
	port := f.Int("port", 8091, "loopback port for the lab viewer")
	name := f.String("case", "island", "hydrology case")
	arm := f.String("arm", "", "control (default) or treatment for a paired case")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *port < 1 || *port > 65535 {
		return errors.New("usage: worldlab view [-case NAME] [-arm control|treatment] [-port 8091]")
	}
	handler, err := loadViewHandler(*name, *arm)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	fmt.Fprintf(progress, "World Lab · http://%s/v1/lab/start · %s\n", srv.Addr, *name)
	return srv.ListenAndServe()
}

// The same advertised start owns both the upgrade check and every projection.
type fieldView struct {
	start    contracts.LabStart
	inputs   runtime.LabInputs
	plantsAt map[world.Cell][]contracts.EntityID
	plants   []contracts.EntityID
}

func loadViewHandler(name, arm string) (http.Handler, error) {
	d, err := hydrologyCase(name)
	if err != nil {
		return nil, err
	}
	if d.paired && arm == "" {
		arm = "control"
	}
	data, inputs, err := experimentFor(name, arm)
	if err != nil {
		return nil, err
	}
	var preferred []contracts.BlockPos
	for _, p := range d.sitesForArm(arm) {
		preferred = append(preferred, p.at)
	}
	start, err := runtime.LoadLabStart(data, labPath(layoutAssets), preferred...)
	if err != nil {
		return nil, err
	}
	start.Experiment = contracts.LabExperiment{CaseID: name, Arm: wireArm(arm)}
	raw, err := contracts.Encode(start)
	if err != nil {
		return nil, err
	}
	fields := newFieldView(start, inputs, data.Entities)
	// The legacy scalar endpoint always runs the installed, unforced world.
	weather := sync.OnceValues(func() (runtime.WorldData, error) {
		if name == "island" {
			return data, nil
		}
		return weatherWorld(labPath("worlds/island"), labPath(layoutAssets))
	})

	slots := make(chan struct{}, 4)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/lab/start", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.Write(raw)
	})
	mux.HandleFunc("GET /v1/lab/fields", func(w http.ResponseWriter, r *http.Request) {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(q) != 3 || len(q["bundleId"]) != 1 || len(q["caseId"]) != 1 || len(q["arm"]) != 1 ||
			q.Get("bundleId") != string(start.BundleID) || q.Get("caseId") != name || q.Get("arm") != start.Experiment.Arm {
			http.Error(w, "lab start changed", http.StatusConflict)
			return
		}
		// Validate the generated object after bounding its wire bytes. The
		// envelope accommodates all legal values plus formatting whitespace.
		serveLabSocket(w, r, slots, 4<<10, func(ctx context.Context, c *websocket.Conn) error {
			return fields.watchFields(ctx, c, data, inputs)
		})
	})
	mux.HandleFunc("GET /v1/lab/weather", func(w http.ResponseWriter, r *http.Request) {
		serveLabSocket(w, r, slots, 64, func(ctx context.Context, c *websocket.Conn) error {
			data, err := weather()
			if err != nil {
				return err
			}
			return watchWeather(ctx, c, data)
		})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localLabOrigin(r) {
			http.Error(w, "loopback origin required", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	}), nil
}

// A same-origin development proxy preserves Host. Check it even on clients
// without Origin, so a nonlocal DNS name cannot address the loopback server.
func localLabOrigin(r *http.Request) bool {
	scheme, defaultPort := "http", "80"
	if r.TLS != nil {
		scheme, defaultPort = "https", "443"
	}
	host, err := url.Parse(scheme + "://" + r.Host)
	if err != nil || host.User != nil || host.Path != "" || host.RawQuery != "" || host.Fragment != "" {
		return false
	}
	name := strings.ToLower(host.Hostname())
	if name != "localhost" {
		addr, err := netip.ParseAddr(name)
		if err != nil || !addr.Unmap().IsLoopback() {
			return false
		}
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	if len(origins) != 1 {
		return false
	}
	origin, err := url.Parse(origins[0])
	if err != nil || origin.Scheme != scheme || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		return false
	}
	port := func(p string) string {
		if p != "" {
			return p
		}
		return defaultPort
	}
	return strings.EqualFold(origin.Hostname(), host.Hostname()) && port(origin.Port()) == port(host.Port())
}

func serveLabSocket(w http.ResponseWriter, r *http.Request, slots chan struct{}, limit int64, run func(context.Context, *websocket.Conn) error) {
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	// localLabOrigin has already checked the Host and normalized Origin on
	// both upgrade paths, including the request's effective port.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(limit)
	if err := run(r.Context(), c); errors.Is(err, errTarget) {
		c.Close(websocket.StatusPolicyViolation, "invalid lab request or target tick")
	} else if err != nil && websocket.CloseStatus(err) == -1 {
		c.Close(websocket.StatusInternalError, "lab experiment stopped")
	}
}

var errTarget = errors.New("invalid lab target tick")

func writeLab(ctx context.Context, c *websocket.Conn, msg contracts.Contract) error {
	raw, err := contracts.Encode(msg)
	if err != nil {
		return err
	}
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.Write(deadline, websocket.MessageText, raw)
}

func labHello(data runtime.WorldData, epoch contracts.Epoch) contracts.StreamMessage {
	hello := contracts.HelloMessage{ProtocolVersion: contracts.CurrentProtocolVersion, WorldID: data.Manifest.WorldID, Epoch: epoch,
		StepMillis: data.Manifest.Clock.StepMillis, HeartbeatIntervalMillis: 2000, Resume: contracts.ResumeModeSnapshot}
	return contracts.StreamMessage{HelloMessage: &hello}
}

func labSnapshot(s *world.State, epoch contracts.Epoch) contracts.StreamMessage {
	snap := contracts.WorldSnapshot{ProtocolVersion: contracts.CurrentProtocolVersion, WorldID: s.WorldID, Epoch: epoch,
		Revision: contracts.Revision(s.Tick) + 1, Tick: s.Tick, SimMillis: s.SimMillis(), EventCursor: s.DurableCursor(),
		Blocks: s.BlockSummary(), Entities: s.Entities(), Environment: s.WorldEnvironment(),
		Status: contracts.RuntimeStatus{Simulation: contracts.SimulationStatePaused, Cognition: contracts.CognitionStateDisabled, Telemetry: contracts.TelemetryStateSyntheticOnly}}
	return contracts.StreamMessage{SnapshotMessage: &contracts.SnapshotMessage{Snapshot: snap}}
}

// Tick zero's snapshot includes world_started. After that, yield every
// stamped event before publishing its target frame/snapshot.
func writeLabEvents(ctx context.Context, c *websocket.Conn, tick contracts.Tick, events []contracts.WorldEvent) error {
	if tick == 0 {
		return nil
	}
	for _, e := range events {
		if err := writeLab(ctx, c, contracts.StreamMessage{EventMessage: &contracts.EventMessage{Event: e}}); err != nil {
			return err
		}
	}
	return nil
}

func watchWeather(ctx context.Context, c *websocket.Conn, data runtime.WorldData) error {
	epoch := runtime.NewEpoch()
	if err := writeLab(ctx, c, labHello(data, epoch)); err != nil {
		return err
	}
	var target contracts.Tick
	limit := contracts.Tick((1<<53 - 1) / data.Manifest.Clock.StepMillis)
	_, err := runtime.RunLab(data, limit, func() time.Time { return time.Unix(0, 0) }, func(s *world.State, events []contracts.WorldEvent) error {
		if err := writeLabEvents(ctx, c, s.Tick, events); err != nil {
			return err
		}
		if s.Tick != target {
			return nil
		}
		if err := writeLab(ctx, c, labSnapshot(s, epoch)); err != nil || s.Tick == limit {
			return err
		}
		kind, raw, err := c.Read(ctx)
		if err != nil {
			return err
		}
		if kind != websocket.MessageText || contracts.Validate("Tick", raw) != nil || json.Unmarshal(raw, &target) != nil || target <= s.Tick || target > limit || target-s.Tick > labBatchTicks {
			return errTarget
		}
		return nil
	})
	return err
}

func (v *fieldView) watchFields(ctx context.Context, c *websocket.Conn, data runtime.WorldData, inputs runtime.LabInputs) error {
	epoch := runtime.NewEpoch()
	if err := writeLab(ctx, c, labHello(data, epoch)); err != nil {
		return err
	}
	var target contracts.Tick
	var previousCursor contracts.EventCursor
	bed := cellAt(v.start.DefaultSupport)
	limit := contracts.Tick((1<<53 - 1) / data.Manifest.Clock.StepMillis)
	_, err := runtime.RunLabWithInputs(data, limit, func() time.Time { return time.Unix(1800000000, 0) }, inputs, func(s *world.State, events []contracts.WorldEvent) error {
		if s.DurableCursor()-previousCursor > labBatchEvents {
			return errors.New("lab batch event limit reached")
		}
		if err := writeLabEvents(ctx, c, s.Tick, events); err != nil {
			return err
		}
		if s.Tick != target {
			return nil
		}
		if err := writeLab(ctx, c, v.sampleFrame(s, epoch, bed)); err != nil {
			return err
		}
		if err := writeLab(ctx, c, labSnapshot(s, epoch)); err != nil {
			return err
		}
		previousCursor = s.DurableCursor()
		for {
			kind, raw, err := c.Read(ctx)
			if err != nil {
				return err
			}
			req, err := contracts.Decode[contracts.LabRequest](raw)
			if kind != websocket.MessageText || err != nil || req.TargetTick < s.Tick || req.TargetTick > limit || req.TargetTick-s.Tick > labBatchTicks {
				return errTarget
			}
			if req.Support != nil {
				bed = cellAt(*req.Support)
			}
			target = req.TargetTick
			if target != s.Tick {
				return nil
			}
			// Paused reads stay inside this visit. A refresh neither steps the
			// kernel nor publishes a duplicate observer revision.
			if err := writeLab(ctx, c, v.sampleFrame(s, epoch, bed)); err != nil {
				return err
			}
		}
	})
	return err
}
