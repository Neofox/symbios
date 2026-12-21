package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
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

// labIdleRead bounds each wait for a viewer's next request. Four sockets
// share the server, each holding a restored world, so a tab left open would
// otherwise keep its slot until it closes. The viewer sends nothing while it
// is paused and has no heartbeat, so the bound is a long inspection of one
// frame, not a network timeout. An expired wait closes the socket (no close
// frame), and the viewer shows that the lab disconnected.
const labIdleRead = 5 * time.Minute

// The CLI selects every experiment. Browsers may only inspect those runs.
func view(args []string, progress io.Writer) error {
	f := flag.NewFlagSet("view", flag.ContinueOnError)
	f.SetOutput(progress)
	port := f.Int("port", 8091, "loopback port for the lab viewer")
	name := f.String("case", "island", "experiment name")
	arm := f.String("arm", "", "experiment arm")
	seed := f.Uint64("seed", ^uint64(0), "vegetation seed")
	dir := f.String("results", "", "recorded vegetation arm or workshop trial directory")
	run := f.String("run", "", "complete World Lab recording")
	compare := f.String("compare", "", "second recording to inspect alongside -run")
	if err := f.Parse(args); err != nil {
		return err
	}
	set := map[string]bool{}
	f.Visit(func(opt *flag.Flag) { set[opt.Name] = true })
	legacy := set["case"] || set["arm"] || set["seed"] || set["results"]
	if f.NArg() != 0 || *port < 1 || *port > 65535 ||
		set["run"] && (legacy || *run == "") || set["compare"] && (*run == "" || *compare == "") {
		return errors.New("usage: worldlab view [-run DIR [-compare DIR] | -case NAME [-arm ARM] [-seed N] [-results DIR]] [-port 8091]")
	}
	var handler http.Handler
	var err error
	label := *name
	if *run != "" {
		label = "recording"
		if *compare != "" {
			label = "comparison"
		}
		handler, err = recordedHandler(*run, *compare)
	} else if *name == "workshop" || *name == "home" {
		if *arm != "" || *seed != ^uint64(0) {
			return fmt.Errorf("%s view takes its arm and seed from -results", *name)
		}
		fields, data, loadErr := tripView(*name, *dir)
		if loadErr != nil {
			return loadErr
		}
		handler, err = fields.handler(data)
	} else if viewsVegetation(*name, *dir, *seed) {
		handler, err = vegetationHandler(*name, *arm, *seed, *dir)
	} else {
		handler, err = loadViewHandler(*name, *arm)
	}
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	fmt.Fprintf(progress, "World Lab · http://%s/v1/lab/start · %s\n", srv.Addr, label)
	return srv.ListenAndServe()
}

// viewsVegetation reports whether view serves a vegetation run: a
// vegetation case, or a -results or -seed. The island case shares its name
// with the default layout view of the installed island, so it needs
// -results or -seed.
func viewsVegetation(name, dir string, seed uint64) bool {
	if dir != "" || seed != ^uint64(0) {
		return true
	}
	names, _ := vegetationDesign(name)
	return len(names) > 0 && name != "island"
}

// The same advertised start owns both the upgrade check and every projection.
type fieldView struct {
	start      contracts.LabStart
	inputs     runtime.LabInputs
	now        func() time.Time
	vegetation *vegetationView
	workshop   *workshopRun
	idleRead   time.Duration // 0 means labIdleRead; tests shorten it
}

// read reads a viewer's next request within the idle bound.
func (v *fieldView) read(ctx context.Context, c *websocket.Conn) (websocket.MessageType, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(v.idleRead, labIdleRead))
	defer cancel()
	return c.Read(ctx)
}

func loadViewHandler(name, arm string) (http.Handler, error) {
	fields, data, err := loadFieldView(name, arm)
	if err != nil {
		return nil, err
	}
	return fields.handler(data)
}

func loadFieldView(name, arm string) (fieldView, runtime.WorldData, error) {
	d, err := hydrologyCase(name)
	if err != nil {
		return fieldView{}, runtime.WorldData{}, err
	}
	if d.paired && arm == "" {
		arm = "control"
	}
	data, inputs, err := experimentFor(name, arm)
	if err != nil {
		return fieldView{}, runtime.WorldData{}, err
	}
	var preferred []contracts.BlockPos
	for _, p := range d.sitesForArm(arm) {
		preferred = append(preferred, p.at)
	}
	start, err := runtime.LoadLabStart(data, labPath(layoutAssets), preferred...)
	if err != nil {
		return fieldView{}, runtime.WorldData{}, err
	}
	start.Experiment = contracts.LabExperiment{CaseID: name, Arm: wireArm(arm)}
	return newFieldView(start, inputs), data, nil
}

func (fields *fieldView) handler(data runtime.WorldData) (http.Handler, error) {
	return serveViews([]fieldRoute{{fields: fields, data: data}})
}

type fieldRoute struct {
	fields  *fieldView
	data    runtime.WorldData
	history *historyIndex
	raw     []byte
}

// One origin policy and one four-socket limit cover both sides of a comparison.
func serveViews(views []fieldRoute) (http.Handler, error) {
	slots := make(chan struct{}, 4)
	mux := http.NewServeMux()
	for i := range views {
		v := &views[i]
		if veg := v.fields.vegetation; veg != nil && veg.pages != nil {
			v.fields.start.Capabilities = []contracts.LabCapability{"vegetation"}
			mux.HandleFunc("GET /v1/lab/vegetation", veg.servePage)
		}
		raw, err := contracts.Encode(v.fields.start)
		if err != nil {
			return nil, err
		}
		v.raw = raw
	}
	selectView := func(q url.Values) *fieldRoute {
		for i := range views {
			id := views[i].fields.start.RunDigest
			if id == nil && !q.Has("runDigest") || id != nil && len(q["runDigest"]) == 1 && q.Get("runDigest") == string(*id) {
				return &views[i]
			}
		}
		return nil
	}
	if views[0].history != nil {
		mux.HandleFunc("GET /v1/lab/history", func(w http.ResponseWriter, r *http.Request) {
			q, err := url.ParseQuery(r.URL.RawQuery)
			v := selectView(q)
			if err != nil || v == nil {
				http.Error(w, "wrong recording", http.StatusConflict)
				return
			}
			v.history.servePage(w, q)
		})
	}
	mux.HandleFunc("GET /v1/lab/start", func(w http.ResponseWriter, r *http.Request) {
		v := &views[0]
		if r.URL.RawQuery != "" {
			q, err := url.ParseQuery(r.URL.RawQuery)
			v = selectView(q)
			if err != nil || len(q) != 1 || !q.Has("runDigest") || v == nil {
				http.Error(w, "wrong recording", http.StatusConflict)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.Write(v.raw)
	})
	mux.HandleFunc("GET /v1/lab/fields", func(w http.ResponseWriter, r *http.Request) {
		q, err := url.ParseQuery(r.URL.RawQuery)
		v := selectView(q)
		if err != nil || v == nil {
			http.Error(w, "lab start changed", http.StatusConflict)
			return
		}
		start := v.fields.start
		q.Del("runDigest")
		if len(q) != 3 || len(q["bundleId"]) != 1 || len(q["caseId"]) != 1 || len(q["arm"]) != 1 ||
			q.Get("bundleId") != string(start.BundleID) || q.Get("caseId") != start.Experiment.CaseID || q.Get("arm") != start.Experiment.Arm {
			http.Error(w, "lab start changed", http.StatusConflict)
			return
		}
		v.fields.serveSocket(w, r, slots, v.data)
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

func (v *fieldView) serveSocket(w http.ResponseWriter, r *http.Request, slots chan struct{}, data runtime.WorldData) {
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	// localLabOrigin has already checked Host and Origin, including the
	// request's effective port.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer c.CloseNow()
	// Bound the bytes before decoding, with room for formatting whitespace.
	c.SetReadLimit(4 << 10)
	if err := v.watchFields(r.Context(), c, data); errors.Is(err, errTarget) {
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

// A LabFrame exposes the most recent 256 transitions. Keep that window per
// connection for both recorded and live rows, leaving the full trace alone.
func appendLineage(history, rows []contracts.LabLineageEntry) []contracts.LabLineageEntry {
	const limit = 256
	rows = rows[max(0, len(rows)-limit):]
	if excess := len(history) + len(rows) - limit; excess > 0 {
		history = slices.Delete(history, 0, excess)
	}
	return append(history, rows...)
}

func (v *fieldView) watchFields(ctx context.Context, c *websocket.Conn, data runtime.WorldData) error {
	epoch := runtime.NewEpoch()
	if err := writeLab(ctx, c, labHello(data, epoch)); err != nil {
		return err
	}
	var target contracts.Tick
	var previousCursor contracts.EventCursor
	bed := cellAt(v.start.DefaultSupport)
	limit := labTickLimit(data.Manifest.Clock)
	inputs := v.inputs
	var lineage []contracts.LabLineageEntry
	var restored contracts.LabVegetationCheckpointRef
	if v.start.RunDigest != nil {
		limit = v.start.Checkpoints[len(v.start.Checkpoints)-1].Tick
		// Only the opening request can select an authenticated checkpoint.
		kind, raw, err := v.read(ctx, c)
		if err != nil {
			return err
		}
		req, err := contracts.Decode[contracts.LabRequest](raw)
		if kind != websocket.MessageText || err != nil || req.Layer != nil || req.CheckpointTick == nil || *req.CheckpointTick != req.TargetTick {
			return errTarget
		}
		target = req.TargetTick
		if req.Support != nil {
			bed = cellAt(*req.Support)
		}
		i := slices.IndexFunc(v.start.Checkpoints, func(r contracts.LabVegetationCheckpointRef) bool { return r.Tick == target })
		if i < 0 {
			return errTarget
		}
		restored = v.start.Checkpoints[i]
		if r := v.workshop; r != nil {
			inputs.Resume, err = r.viewCheckpoint(i, restored)
		} else {
			inputs.Resume, err = v.vegetation.run.loadCheckpoint(v.vegetation.run.dir, restored)
		}
		if err != nil {
			return err
		}
		previousCursor = restored.EventCursor
		if veg := v.vegetation; veg != nil {
			end := 0
			for end < len(veg.trace) && veg.trace[end].Tick <= target {
				end++
			}
			lineage = appendLineage(lineage, veg.trace[:end])
		}
	}
	if v.vegetation != nil {
		inputs.OnLineage = func(rows []contracts.LabLineageEntry) error {
			lineage = appendLineage(lineage, rows)
			return nil
		}
	}
	frame := func(s *world.State) contracts.LabFrame {
		f := v.sampleFrame(s, epoch, bed)
		f.Lineage = lineage
		return f
	}
	_, err := runtime.RunLabWithInputs(data, limit, v.now, inputs, func(s *world.State, events []contracts.WorldEvent) error {
		if inputs.Resume != nil {
			if v.workshop != nil {
				h, err := s.Hash()
				if err != nil || len(events) != 0 || s.Tick != restored.Tick || s.DurableCursor() != restored.EventCursor || contracts.LabDigest(h) != restored.Hash {
					return errors.New("wrong workshop resume state")
				}
			}
			blocks, err := s.BlockWorld(nil)
			if err != nil {
				return err
			}
			blocks.Epoch = &epoch
			blocks.EventCursor = s.DurableCursor()
			if err = writeLab(ctx, c, blocks); err != nil {
				return err
			}
			inputs.Resume = nil
		}
		if s.DurableCursor()-previousCursor > labBatchEvents {
			return errors.New("lab batch event limit reached")
		}
		if err := writeLabEvents(ctx, c, s.Tick, events); err != nil {
			return err
		}
		if s.Tick != target {
			return nil
		}
		if err := writeLab(ctx, c, frame(s)); err != nil {
			return err
		}
		if err := writeLab(ctx, c, labSnapshot(s, epoch)); err != nil {
			return err
		}
		previousCursor = s.DurableCursor()
		var layers pausedLayers
		for {
			kind, raw, err := v.read(ctx, c)
			if err != nil {
				return err
			}
			req, err := contracts.Decode[contracts.LabRequest](raw)
			if kind != websocket.MessageText || err != nil || req.CheckpointTick != nil || req.TargetTick < s.Tick || req.TargetTick > limit || req.TargetTick-s.Tick > labBatchTicks {
				return errTarget
			}
			if req.Layer != nil {
				page, err := v.layerPage(s, epoch, req, &layers)
				if err != nil {
					return err
				}
				if err := writeLab(ctx, c, page); err != nil {
					return err
				}
				continue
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
			if err := writeLab(ctx, c, frame(s)); err != nil {
				return err
			}
		}
	})
	return err
}
