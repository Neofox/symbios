package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestLabViewerRemovedWeatherEndpoint(t *testing.T) {
	server, _ := fieldServer(t, "pulse", "")
	path := "ws" + strings.TrimPrefix(server.URL, "http") + "/v1/lab/weather"
	c, response, err := websocket.Dial(t.Context(), path, nil)
	if c != nil {
		c.CloseNow()
	}
	if err == nil || response == nil || response.StatusCode != http.StatusNotFound {
		t.Fatalf("retired weather endpoint: want HTTP 404, got %v, %v", response, err)
	}
}

func fieldServer(t *testing.T, name, arm string) (*httptest.Server, contracts.LabStart) {
	t.Helper()
	h, err := loadViewHandler(name, arm)
	if err != nil {
		t.Fatal(err)
	}
	return serveFields(t, h)
}

func serveFields(t *testing.T, h http.Handler) (*httptest.Server, contracts.LabStart) {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	resp, err := http.Get(server.URL + "/v1/lab/start")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/lab/start: %s", resp.Status)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	start, err := contracts.Decode[contracts.LabStart](raw)
	if err != nil || start.ProtocolVersion != contracts.CurrentProtocolVersion {
		t.Fatalf("lab start protocol %q: %v", start.ProtocolVersion, err)
	}
	return server, start
}

func fieldsURL(server *httptest.Server, start contracts.LabStart) string {
	q := url.Values{"bundleId": {string(start.BundleID)}, "caseId": {start.Experiment.CaseID}, "arm": {start.Experiment.Arm}}
	return "ws" + strings.TrimPrefix(server.URL, "http") + "/v1/lab/fields?" + q.Encode()
}

type fieldClient struct {
	t      *testing.T
	ctx    context.Context
	c      *websocket.Conn
	start  contracts.LabStart
	epoch  contracts.Epoch
	tick   contracts.Tick
	cursor contracts.EventCursor
}

func openFields(t *testing.T, server *httptest.Server, start contracts.LabStart) *fieldClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	t.Cleanup(cancel)
	url := fieldsURL(server, start)
	if start.RunDigest != nil {
		url += "&runDigest=" + string(*start.RunDigest)
	}
	c, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {server.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	c.SetReadLimit(16 << 20)
	t.Cleanup(func() { c.CloseNow() })
	client := &fieldClient{t: t, ctx: ctx, c: c, start: start, cursor: 1}
	msg, err := contracts.Decode[contracts.StreamMessage](client.read())
	hello := msg.HelloMessage
	if err != nil || hello == nil || hello.WorldID != start.Manifest.WorldID || hello.ProtocolVersion != start.ProtocolVersion ||
		hello.StepMillis != start.Manifest.Clock.StepMillis || hello.Resume != contracts.ResumeModeSnapshot {
		t.Fatalf("expected hello for %s, got %+v: %v", start.Manifest.WorldID, msg, err)
	}
	client.epoch = hello.Epoch
	return client
}

func (a *fieldClient) read() []byte {
	a.t.Helper()
	kind, msg, err := a.c.Read(a.ctx)
	if err != nil || kind != websocket.MessageText {
		a.t.Fatalf("read: %v, %v", kind, err)
	}
	return msg
}
func (a *fieldClient) send(tick contracts.Tick, p *contracts.BlockPos) {
	a.t.Helper()
	b, err := contracts.Encode(contracts.LabRequest{TargetTick: tick, Support: p})
	if err != nil {
		a.t.Fatal(err)
	}
	if err := a.c.Write(a.ctx, websocket.MessageText, b); err != nil {
		a.t.Fatal(err)
	}
}

func (a *fieldClient) batch(target contracts.Tick) (contracts.LabFrame, contracts.WorldSnapshot, []contracts.WorldEvent) {
	a.t.Helper()
	var events []contracts.WorldEvent
	for {
		raw := a.read()
		var tag struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &tag); err != nil {
			a.t.Fatal(err)
		}
		if tag.Type == "lab_fields" {
			frame, err := contracts.Decode[contracts.LabFrame](raw)
			if err != nil {
				a.t.Fatal(err)
			}
			msg, err := contracts.Decode[contracts.StreamMessage](a.read())
			if err != nil || msg.SnapshotMessage == nil {
				a.t.Fatalf("expected snapshot after frame: %v", err)
			}
			s := msg.SnapshotMessage.Snapshot
			if frame.Tick != s.Tick || frame.EventCursor != s.EventCursor || frame.Epoch != s.Epoch || frame.BundleID != a.start.BundleID || s.ProtocolVersion != a.start.ProtocolVersion ||
				s.Epoch != a.epoch || s.Tick != target || s.Revision != contracts.Revision(target)+1 || s.EventCursor != a.cursor ||
				s.WorldID != a.start.Manifest.WorldID || s.SimMillis != contracts.SimMillis(target)*contracts.SimMillis(a.start.Manifest.Clock.StepMillis) {
				a.t.Fatalf("unmatched frame/snapshot at %d: %d/%d, cursor %d/%d, epoch %s/%s", target, frame.Tick, s.Tick, frame.EventCursor, s.EventCursor, frame.Epoch, s.Epoch)
			}
			a.tick = target
			return frame, s, events
		}
		msg, err := contracts.Decode[contracts.StreamMessage](raw)
		if err != nil || msg.EventMessage == nil {
			a.t.Fatalf("expected ordered event or frame: %s %v", tag.Type, err)
		}
		e := msg.EventMessage.Event
		if contracts.EventCursor(e.Seq) != a.cursor+1 || e.WorldID != a.start.Manifest.WorldID || e.Tick <= a.tick || e.Tick > target || len(events) > 0 && e.Tick < events[len(events)-1].Tick {
			a.t.Fatalf("unexpected event %d at %d, previous cursor %d", e.Seq, e.Tick, a.cursor)
		}
		a.cursor++
		events = append(events, e)
	}
}

func (a *fieldClient) refresh(p contracts.BlockPos) contracts.LabFrame {
	a.t.Helper()
	a.send(a.tick, &p)
	frame, err := contracts.Decode[contracts.LabFrame](a.read())
	if err != nil || frame.Epoch != a.epoch || frame.BundleID != a.start.BundleID || frame.Tick != a.tick || frame.EventCursor != a.cursor {
		a.t.Fatalf("refresh at %d: %v", a.tick, err)
	}
	return frame
}

func TestW3FieldSocket(t *testing.T) {
	server, start := fieldServer(t, "pulse", "")
	if start.Experiment != (contracts.LabExperiment{CaseID: "pulse", Arm: "single"}) || start.DefaultSupport != (contracts.BlockPos{X: 16, Y: 3, Z: 8}) {
		t.Fatalf("incorrect pulse start %+v %+v", start.Experiment, start.DefaultSupport)
	}
	a := openFields(t, server, start)
	f, s, _ := a.batch(0)
	if f.Probe.LabProbeReading == nil || f.Probe.LabProbeReading.Sample.Support != start.DefaultSupport || s.Blocks.Fingerprint != start.Blocks.Fingerprint || len(f.Tiles) == 0 || len(f.Tiles) > 256 {
		t.Fatal("incorrect initial export, tile or default probe")
	}
	known := f.Probe.LabProbeReading
	if known.Weather.Region == nil || *known.Weather.Region != "southeast" {
		t.Fatal("wrong probe region")
	}
	var rain float64 = -1
	for _, v := range known.Weather.Variables {
		if v.Variable == "precipitation_rate" {
			rain = v.Value
		}
	}
	if rain != 40 {
		t.Fatalf("pulse forced rain = %v", rain)
	}
	for _, p := range []contracts.BlockPos{{X: 16, Y: 14, Z: 8}, {X: 2000, Y: 14, Z: 8}} {
		probe := a.refresh(p).Probe
		if p.X == 16 && (probe.LabProbeUnknown == nil || probe.LabProbeUnknown.Support != p) || p.X == 2000 && (probe.LabProbeOutside == nil || probe.LabProbeOutside.Support != p) {
			t.Fatalf("probe at %+v: %+v", p, probe)
		}
	}
	a.refresh(start.DefaultSupport)
	for target := contracts.Tick(3000); target <= 36000; target += 3000 {
		a.send(target, nil)
		frame, _, _ := a.batch(target)
		r := frame.Probe.LabProbeReading
		if r == nil || r.Sample.Support != start.DefaultSupport {
			t.Fatal("lost requested support")
		}
		if target == 33000 || target == 36000 {
			depth, body := int64(128), contracts.WaterBodyID("wb_f000019")
			if target == 36000 {
				depth, body = 147, "wb_f000001"
			}
			if !r.Sample.Wet || r.Sample.DepthMm != depth || r.Sample.BodyID == nil || *r.Sample.BodyID != body || r.Sample.Soil != nil {
				t.Fatalf("pulse at %d: %+v", target, r.Sample)
			}
		}
	}
}

func TestW3FieldSocketReplay(t *testing.T) {
	server, start := fieldServer(t, "irrigation", "treatment")
	a := openFields(t, server, start)
	a.batch(0)
	plant := contracts.BlockPos{X: 19, Y: 3, Z: 7}
	a.refresh(plant)
	a.send(25, nil)
	f, withProbe, events := a.batch(25)
	if len(events) < 3 || f.Probe.LabProbeReading == nil || f.Probe.LabProbeReading.Sample.DepthMm == 0 {
		t.Fatal("missing irrigation dig, fill or rooted bed")
	}
	// Compare the full ordered payloads and timestamps with the CLI kernel,
	// which performs no projections or WebSocket reads.
	data, inputs, err := experimentFor("irrigation", "treatment")
	if err != nil {
		t.Fatal(err)
	}
	var headless []contracts.WorldEvent
	_, err = runtime.RunLabWithInputs(data, 25, func() time.Time { return time.Unix(1800000000, 0) }, inputs, func(s *world.State, batch []contracts.WorldEvent) error {
		if s.Tick > 0 {
			headless = append(headless, batch...)
		}
		if s.Tick == 25 && (s.BlockSummary() != withProbe.Blocks || s.DurableCursor() != withProbe.EventCursor) {
			t.Fatal("headless world diverged from socket")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Generated const fields are filled on encoding on the kernel side.
	want, err := json.Marshal(headless)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(events)
	if err != nil || !bytes.Equal(want, got) {
		t.Fatal("headless events differ from socket", err)
	}
	for _, probe := range []bool{false, true} {
		b := openFields(t, server, start)
		if b.epoch == a.epoch {
			t.Fatal("reused socket epoch")
		}
		b.batch(0)
		if probe {
			b.refresh(plant)
		}
		var ordered []contracts.WorldEvent
		var snap contracts.WorldSnapshot
		for _, tick := range []contracts.Tick{1, 21, 25} {
			b.send(tick, nil)
			_, s, e := b.batch(tick)
			ordered = append(ordered, e...)
			snap = s
		}
		snap.Epoch = withProbe.Epoch
		if !reflect.DeepEqual(snap, withProbe) || !reflect.DeepEqual(ordered, events) {
			t.Fatal("replayed snapshot or ordered event history changed")
		}
		g := b.refresh(plant)
		g.Epoch = f.Epoch
		if !reflect.DeepEqual(g, f) {
			t.Fatal("paused readings differ after replay")
		}
		b.c.CloseNow()
	}
	other, otherStart := fieldServer(t, "flood", "")
	b := openFields(t, other, otherStart)
	b.batch(0)
	b.send(25, nil)
	g, _, _ := b.batch(25)
	if f.Tick != g.Tick || f.BundleID == g.BundleID || f.Epoch == g.Epoch {
		t.Fatal("stale terrain identity")
	}
}

func TestW3FieldSocketRejections(t *testing.T) {
	server, start := fieldServer(t, "irrigation", "")
	if start.Experiment.Arm != "control" {
		t.Fatalf("default paired arm = %s", start.Experiment.Arm)
	}
	reject := func(path, origin string, want int) {
		t.Helper()
		options := &websocket.DialOptions{HTTPHeader: http.Header{}}
		if origin != "" {
			options.HTTPHeader.Set("Origin", origin)
		}
		c, r, err := websocket.Dial(t.Context(), path, options)
		if c != nil {
			c.CloseNow()
		}
		if err == nil || r == nil || r.StatusCode != want {
			t.Fatalf("upgrade %s with origin %s: %v, response %v", path, origin, err, r)
		}
	}
	path := fieldsURL(server, start)
	reject(strings.Split(path, "?")[0], "", http.StatusConflict)
	reject(strings.Replace(path, string(start.BundleID), strings.Repeat("0", 64), 1), "", http.StatusConflict)
	reject(strings.Replace(path, "arm=control", "arm=treatment", 1), "", http.StatusConflict)
	reject(strings.Replace(path, "caseId=irrigation", "caseId=materials", 1), "", http.StatusConflict)
	reject(path+"&arm=control", "", http.StatusConflict)
	reject(path, "https://unrelated.invalid", http.StatusForbidden)
	reject(path, "http://127.0.0.1:9", http.StatusForbidden)
	tests := []struct {
		name, payload string
		kind          websocket.MessageType
		want          websocket.StatusCode
	}{
		{"backward", `{"targetTick":1}`, websocket.MessageText, websocket.StatusPolicyViolation},
		{"too far", `{"targetTick":3003}`, websocket.MessageText, websocket.StatusPolicyViolation},
		{"missing target", `{}`, websocket.MessageText, websocket.StatusPolicyViolation},
		{"scalar", `3`, websocket.MessageText, websocket.StatusPolicyViolation},
		{"wire coordinate", `{"targetTick":2,"support":{"x":4096,"y":0,"z":0}}`, websocket.MessageText, websocket.StatusPolicyViolation},
		{"script", `{"targetTick":2,"commands":[]}`, websocket.MessageText, websocket.StatusPolicyViolation},
		{"binary", `{"targetTick":3}`, websocket.MessageBinary, websocket.StatusPolicyViolation},
		{"oversize", strings.Repeat(" ", 4096) + `{"targetTick":3}`, websocket.MessageText, websocket.StatusMessageTooBig},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := openFields(t, server, start)
			a.batch(0)
			// Formatting whitespace is allowed within the LabRequest wire limit.
			err := a.c.Write(a.ctx, websocket.MessageText, []byte(strings.Repeat(" ", 70)+`{"targetTick":2,"support":{"x":15,"y":4,"z":7}}`))
			if err != nil {
				t.Fatal(err)
			}
			a.batch(2)
			if err := a.c.Write(a.ctx, tc.kind, []byte(tc.payload)); err != nil {
				t.Fatal(err)
			}
			if _, _, err := a.c.Read(a.ctx); websocket.CloseStatus(err) != tc.want {
				t.Fatalf("expected close %d, got %v", tc.want, err)
			}
		})
	}
}

func TestW3FieldSocketFourIsolatedRuns(t *testing.T) {
	server, start := fieldServer(t, "pulse", "")
	var clients [4]*fieldClient
	epochs := make(map[contracts.Epoch]bool)
	for i := range clients {
		a := openFields(t, server, start)
		frame, snap, _ := a.batch(0)
		if epochs[a.epoch] || snap.Blocks.Fingerprint != start.Blocks.Fingerprint ||
			frame.Probe.LabProbeReading == nil || frame.Probe.LabProbeReading.Sample.Support != start.DefaultSupport {
			t.Fatalf("wrong initial identity for run %d: epoch %s, blocks %+v, probe %+v", i+1, a.epoch, snap.Blocks, frame.Probe)
		}
		epochs[a.epoch] = true
		clients[i] = a
	}
	extra, response, err := websocket.Dial(t.Context(), fieldsURL(server, start), nil)
	if extra != nil {
		extra.CloseNow()
	}
	if err == nil || response == nil || response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("fifth run: %v, %v", response, err)
	}
	resp, err := http.Get(server.URL + "/v1/lab/start")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatal("metadata consumed a simulation slot", resp.Status)
	}
	// Each client can advance to a tick earlier than the previous client's.
	for i, a := range clients {
		target := contracts.Tick(len(clients) - i)
		a.send(target, nil)
		a.batch(target)
	}
}

func TestW3FieldSocketDampBank(t *testing.T) {
	server, start := fieldServer(t, "flood", "")
	a := openFields(t, server, start)
	initial, _, _ := a.batch(0)
	bank := contracts.BlockPos{X: 9, Y: 3, Z: 7}
	bankReading := a.refresh(bank)
	for _, loc := range []struct {
		frame     contracts.LabFrame
		region    contracts.WeatherRegion
		mmPerHour float64
	}{{initial, "northwest", 75}, {bankReading, "northeast", 0}} {
		r := loc.frame.Probe.LabProbeReading
		if r == nil || r.Weather.Region == nil || *r.Weather.Region != loc.region {
			t.Fatalf("probe weather for %s: %+v", loc.region, r)
		}
		found := false
		for _, v := range r.Weather.Variables {
			if v.Variable == contracts.EnvironmentVariablePrecipitationRate && v.Value == loc.mmPerHour {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected %v mm/h for %s, got %+v", loc.mmPerHour, loc.region, r.Weather)
		}
	}
	for tick := contracts.Tick(3000); tick <= 81000; tick += 3000 {
		a.send(tick, nil)
		f, _, _ := a.batch(tick)
		if tick != 15000 && tick != 81000 {
			continue
		}
		r := f.Probe.LabProbeReading
		if r == nil || r.Sample.Support != bank {
			t.Fatalf("missing bank at %d", tick)
		}
		g := r.Sample
		if tick == 15000 {
			if !g.Wet || g.BodyID == nil || *g.BodyID != "wb_f000001" || g.DepthMm != 48 {
				t.Fatalf("flooded bank: %+v", g)
			}
			continue
		}
		// Under vegetation law 5 the bed holds 27 mL less by then: the one
		// law change since the previous pin is transpiration.
		if g.Wet || g.DepthMm != 0 || g.BodyID != nil || g.Soil == nil || g.Soil.WaterMl != 84123 || g.Soil.TemperatureDeciC != 221 || g.LightPermille != 458 {
			t.Fatalf("receded bank: %+v soil %+v", g, g.Soil)
		}
		found := false
		for _, p := range f.Plants {
			if p.OwnerID == "ent_bank" && p.Support == bank && p.ConditionPermille == 692 && p.WaterUptakeMl == 17 {
				found = true
			}
		}
		if !found {
			t.Fatalf("bank plant: %+v", f.Plants)
		}
	}
}

func TestW3FieldSocketTranslatedProbe(t *testing.T) {
	_, control := fieldServer(t, "seams", "control")
	_, treatment := fieldServer(t, "seams", "treatment")
	if control.DefaultSupport != (contracts.BlockPos{X: 9, Y: 3, Z: 7}) || treatment.DefaultSupport != (contracts.BlockPos{X: 17, Y: 3, Z: 7}) || control.BundleID == treatment.BundleID {
		t.Fatalf("seam defaults %+v / %+v", control.DefaultSupport, treatment.DefaultSupport)
	}
}

func TestW3FieldSocketLocalOrigin(t *testing.T) {
	h, err := loadViewHandler("pulse", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		host, origin string
		want         int
	}{
		{"LOCALHOST:80", "http://localhost", 200},
		{"[::1]:5174", "http://[::1]:5174", 200},
		{"127.0.0.1:5174", "", 200},
		{"unrelated.invalid:5174", "", 403},
		{"unrelated.invalid:5174", "http://unrelated.invalid:5174", 403},
		{"localhost:5174", "null", 403},
		{"localhost:5174", "http://localhost:5175", 403},
		{"localhost:5174", "https://localhost:5174", 403},
	} {
		r := httptest.NewRequest(http.MethodGet, "/v1/lab/start", nil)
		r.Host = tt.host
		if tt.origin != "" {
			r.Header.Set("Origin", tt.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tt.want {
			t.Fatalf("start for host %q with origin %q: %d, want %d", tt.host, tt.origin, w.Code, tt.want)
		}
	}
}

func TestW3FieldSocketInstalledNatural(t *testing.T) {
	t.Setenv("SYMBIOS_DATABASE_URL", "unusable")
	server, start := fieldServer(t, "island", "")
	if start.Experiment != (contracts.LabExperiment{CaseID: "island", Arm: "single"}) || start.Blocks.Fingerprint != "0a934a588af3a329" {
		t.Fatal("wrong installed lab start", start.Experiment, start.Blocks.Fingerprint)
	}
	a := openFields(t, server, start)
	f, s, _ := a.batch(0)
	if f.Probe.LabProbeReading == nil || f.Probe.LabProbeReading.Sample.Support != start.DefaultSupport || len(s.Entities) != 12 {
		t.Fatal("missing installed probe or seed entities", start.DefaultSupport, len(s.Entities))
	}
	for _, e := range s.Entities {
		if e.Kind == contracts.EntityKindCreature {
			t.Fatal("lab contains a creature")
		}
	}
	data, err := weatherWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	trace := newWeatherTrace(t, data)
	// Compare every intervening flow and sample with the direct kernel trace.
	const finalTick = 54250 // the first southeast pulse over the pond
	flows := 0
	for tick := contracts.Tick(1); ; tick = min(finalTick, tick+labBatchTicks) {
		want := trace.advance(t, tick)
		a.send(tick, nil)
		_, snap, got := a.batch(tick)
		if len(got) != len(want) {
			t.Fatalf("flow count at %d: got %d, want %d", tick, len(got), len(want))
		}
		flows += len(got)
		for i, expected := range want {
			e := got[i]
			if e.Seq != expected.Seq || e.Tick != expected.Tick {
				t.Fatalf("flow at %d: got %d at %d, want %d at %d", tick, e.Seq, e.Tick, expected.Seq, expected.Tick)
			}
			payload, err := contracts.Encode(expected.Payload)
			if err != nil {
				t.Fatal(err)
			}
			received, err := contracts.Encode(e.Payload)
			if err != nil || !bytes.Equal(payload, received) {
				t.Fatalf("flow %d differs from kernel: %v", e.Seq, err)
			}
		}
		if snap.EventCursor != trace.state.DurableCursor() || snap.Blocks != trace.state.BlockSummary() ||
			!reflect.DeepEqual(snap.Environment, trace.state.WorldEnvironment()) {
			t.Fatalf("snapshot at %d differs from kernel: cursor %d, blocks %+v", tick, snap.EventCursor, snap.Blocks)
		}
		if tick == finalTick {
			break
		}
	}
	if flows == 0 {
		t.Fatal("natural weather trace observed no flow")
	}
}

// Viewers left open and idle give their slots back after the idle bound,
// while a viewer that keeps asking for frames outlives it.
func TestW3FieldSocketIdleViewersFreeSlots(t *testing.T) {
	const idleRead = 2 * time.Second
	fields, data, err := loadFieldView("pulse", "")
	if err != nil {
		t.Fatal(err)
	}
	fields.idleRead = idleRead
	h, err := fields.handler(data)
	if err != nil {
		t.Fatal(err)
	}
	server, start := serveFields(t, h)

	var idle [3]*fieldClient
	for i := range idle {
		idle[i] = openFields(t, server, start)
		idle[i].batch(0)
	}
	// Opened last, so its first wait starts with the refresh loop.
	active := openFields(t, server, start)
	active.batch(0)
	for begin := time.Now(); time.Since(begin) < 3*idleRead; {
		time.Sleep(100 * time.Millisecond)
		active.refresh(start.DefaultSupport)
	}
	for i, a := range idle {
		if _, _, err := a.c.Read(a.ctx); err == nil {
			t.Fatalf("idle viewer %d is still open", i+1)
		}
	}
	// The idle viewers' slots come free once their handlers return; the
	// active viewer still holds its own.
	options := &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {server.URL}}}
	for accepted, deadline := 0, time.Now().Add(10*time.Second); accepted < 3; {
		c, response, err := websocket.Dial(t.Context(), fieldsURL(server, start), options)
		if err == nil {
			t.Cleanup(func() { c.CloseNow() })
			accepted++
			continue
		}
		if response == nil || response.StatusCode != http.StatusServiceUnavailable || time.Now().After(deadline) {
			t.Fatalf("after %d new viewers: %v, %v", accepted, response, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if c, response, err := websocket.Dial(t.Context(), fieldsURL(server, start), options); err == nil || response == nil || response.StatusCode != http.StatusServiceUnavailable {
		if c != nil {
			c.CloseNow()
		}
		t.Fatalf("a fifth viewer beside the active one: %v, %v", response, err)
	}
	active.send(1, nil)
	active.batch(1)
}

// Compare a checkpoint exactly at readiness with the same entity in a
// cold production replay, including the original load ID and deadline.
func TestW6WorkshopView(t *testing.T) {
	const due = 72160
	dir := t.TempDir()
	path := filepath.Join(dir, "prefix.jsonl")
	out := filepath.Join(dir, "trip")
	var prefix bytes.Buffer
	for _, cmd := range frozenRoute(t) {
		raw, err := contracts.Encode(cmd)
		if err != nil {
			t.Fatal(err)
		}
		prefix.Write(raw)
		prefix.WriteByte('\n')
		if cmd.Command.CommandID == "cmd_trial0113" {
			break
		}
	}
	if err := os.WriteFile(path, prefix.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"workshop", "-commands", path, "-seed", "20261207", "-out", out}, io.Discard); err != nil {
		t.Fatal(err)
	}
	fields, data, err := workshopView(out)
	if err != nil {
		t.Fatal(err)
	}
	h, err := fields.handler(data)
	if err != nil {
		t.Fatal(err)
	}
	server, start := serveFields(t, h)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/v1/lab/vegetation", nil))
	if w.Code != http.StatusNotFound {
		t.Fatal(w.Code)
	}
	open := func(tick contracts.Tick) *fieldClient {
		client := openFields(t, server, start)
		req, err := contracts.Encode(contracts.LabRequest{TargetTick: tick, CheckpointTick: &tick})
		if err != nil {
			t.Fatal(err)
		}
		if err := client.c.Write(client.ctx, websocket.MessageText, req); err != nil {
			t.Fatal(err)
		}
		return client
	}
	client := open(due)
	baseline, err := contracts.Decode[contracts.BlockWorld](client.read())
	if err != nil {
		t.Fatal(err)
	}
	client.cursor = baseline.EventCursor
	_, snap, events := client.batch(due)
	if len(events) > 0 || snap.Blocks.Fingerprint != baseline.Fingerprint {
		t.Fatal("wrong restored baseline")
	}
	_, err = runtime.RunLabWithInputs(data, due, vegetationNow, fields.inputs, func(s *world.State, _ []contracts.WorldEvent) error {
		if s.Tick == due {
			job := s.Entity("ent_000005").Job
			if job == nil || job.State != "ready" || job.LoadCommandID != "cmd_trial0099" || s.DurableCursor() != snap.EventCursor || !reflect.DeepEqual(s.Entities(), snap.Entities) {
				t.Fatal("restored snapshot diverged from cold readiness", job)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Changing gzip's MTIME leaves the decompressed payload valid. A
	// viewer must still refuse a file that differs from the advertised hash.
	file := filepath.Join(out, checkpointName(due))
	dataGZ, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	dataGZ[4] ^= 1
	if err := os.WriteFile(file, dataGZ, 0600); err != nil {
		t.Fatal(err)
	}
	corrupt := open(due)
	if _, _, err := corrupt.c.Read(corrupt.ctx); websocket.CloseStatus(err) != websocket.StatusInternalError {
		t.Fatal("served corrupt checkpoint", err)
	}
}
