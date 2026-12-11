package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestLabViewer(t *testing.T) {
	t.Setenv("SYMBIOS_DATABASE_URL", "unusable")
	data, err := weatherWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	trace := newWeatherTrace(t, data)
	h, err := loadViewHandler("island", "")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	open := func() *websocket.Conn {
		t.Helper()
		c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/lab/weather", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.CloseNow() })
		return c
	}
	read := func(c *websocket.Conn) contracts.StreamMessage {
		t.Helper()
		kind, raw, err := c.Read(ctx)
		if err != nil || kind != websocket.MessageText {
			t.Fatalf("read: %v, %v", kind, err)
		}
		msg, err := contracts.Decode[contracts.StreamMessage](raw)
		if err != nil {
			t.Fatal(err)
		}
		return msg
	}
	send := func(c *websocket.Conn, tick string) {
		t.Helper()
		if err := c.Write(ctx, websocket.MessageText, []byte(tick)); err != nil {
			t.Fatal(err)
		}
	}
	a := open()
	hello := read(a).HelloMessage
	first := read(a).SnapshotMessage.Snapshot
	if hello == nil || hello.Epoch != first.Epoch || first.Tick != 0 || first.EventCursor != 1 || len(first.Entities) != 5 {
		t.Fatal("expected a fresh weather run")
	}
	for _, e := range first.Entities {
		if e.Kind == contracts.EntityKindCreature {
			t.Fatal("lab contains a creature")
		}
	}
	send(a, "1")
	if s := read(a).SnapshotMessage.Snapshot; s.Tick != 1 || s.SimMillis != 100 {
		t.Fatalf("single step at %d", s.Tick)
	}
	b := open()
	if read(b).HelloMessage.Epoch == first.Epoch || read(b).SnapshotMessage.Snapshot.Tick != 0 {
		t.Fatal("two tabs share a run")
	}
	// Intervening flows, cursors and fingerprints follow the direct kernel.
	// The southeast pulse need not be the first (or only) flow.
	for tick := contracts.Tick(3000); ; tick = min(45115, tick+3000) {
		want := trace.advance(t, tick)
		send(a, fmt.Sprint(tick))
		for _, expected := range want {
			msg := read(a)
			ev := msg.EventMessage
			if ev == nil || ev.Event.Seq != expected.Seq || ev.Event.Tick != expected.Tick {
				t.Fatalf("expected flow %d at %d, got %s", expected.Seq, expected.Tick, msg.Type())
			}
			payload, err := contracts.Encode(expected.Payload)
			if err != nil {
				t.Fatal(err)
			}
			received, err := contracts.Encode(ev.Event.Payload)
			if err != nil || !bytes.Equal(payload, received) {
				t.Fatalf("flow %d differs from kernel: %v", expected.Seq, err)
			}
		}
		msg := read(a)
		if msg.SnapshotMessage == nil {
			t.Fatalf("expected snapshot at %d, got %s", tick, msg.Type())
		}
		s := msg.SnapshotMessage.Snapshot
		if s.Tick != tick || s.EventCursor != trace.state.DurableCursor() || s.Blocks != trace.state.BlockSummary() {
			t.Fatalf("step at %d, seq %d, blocks %+v", s.Tick, s.EventCursor, s.Blocks)
		}
		if tick == 45115 {
			break
		}
	}
	send(b, "1")
	if s := read(b).SnapshotMessage.Snapshot; s.Tick != 1 || s.Blocks.Fingerprint != first.Blocks.Fingerprint {
		t.Fatal("second run advanced with first")
	}
	for conn, bad := range map[*websocket.Conn]string{a: "45115", b: "3002"} {
		send(conn, bad)
		if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Fatalf("invalid target %s: %v", bad, err)
		}
	}
}

func fieldServer(t *testing.T, name, arm string) (*httptest.Server, contracts.LabStart) {
	t.Helper()
	h, err := loadViewHandler(name, arm)
	if err != nil {
		t.Fatal(err)
	}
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
	if err != nil {
		t.Fatal(err)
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
	c, _, err := websocket.Dial(ctx, fieldsURL(server, start), &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {server.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	c.SetReadLimit(16 << 20)
	t.Cleanup(func() { c.CloseNow() })
	client := &fieldClient{t: t, ctx: ctx, c: c, start: start, cursor: 1}
	msg, err := contracts.Decode[contracts.StreamMessage](client.read())
	if err != nil || msg.HelloMessage == nil || msg.HelloMessage.WorldID != start.Manifest.WorldID || msg.HelloMessage.ProtocolVersion != start.ProtocolVersion {
		t.Fatalf("expected hello for %s, got %+v: %v", start.Manifest.WorldID, msg, err)
	}
	client.epoch = msg.HelloMessage.Epoch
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
			if frame.Tick != s.Tick || frame.EventCursor != s.EventCursor || frame.Epoch != s.Epoch || frame.BundleID != a.start.BundleID ||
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
			// Valid formatted LabRequest exceeds the old scalar's 64-byte cap.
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

func TestW3FieldSocketFourSharedRuns(t *testing.T) {
	server, start := fieldServer(t, "pulse", "")
	for range 3 {
		a := openFields(t, server, start)
		a.batch(0)
	}
	c, _, err := websocket.Dial(t.Context(), "ws"+strings.TrimPrefix(server.URL, "http")+"/v1/lab/weather", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	_, raw, err := c.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	hello, err := contracts.Decode[contracts.StreamMessage](raw)
	if err != nil || hello.HelloMessage == nil || hello.HelloMessage.WorldID != "wld_island" {
		t.Fatalf("legacy endpoint did not retain island: %v", err)
	}
	for _, path := range []string{fieldsURL(server, start), "ws" + strings.TrimPrefix(server.URL, "http") + "/v1/lab/weather"} {
		extra, response, err := websocket.Dial(t.Context(), path, nil)
		if extra != nil {
			extra.CloseNow()
		}
		if err == nil || response == nil || response.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("fifth run: %v, %v", response, err)
		}
	}
	resp, err := http.Get(server.URL + "/v1/lab/start")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatal("metadata consumed a simulation slot", resp.Status)
	}
}

func TestW3FieldSocketDampBank(t *testing.T) {
	server, start := fieldServer(t, "flood", "")
	a := openFields(t, server, start)
	initial, _, _ := a.batch(0)
	bank := contracts.BlockPos{X: 8, Y: 3, Z: 7}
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
			if !g.Wet || g.BodyID == nil || *g.BodyID != "wb_f000001" || g.DepthMm != 44 {
				t.Fatalf("flooded bank: %+v", g)
			}
			continue
		}
		if g.Wet || g.DepthMm != 0 || g.BodyID != nil || g.Soil == nil || g.Soil.WaterMl != 84150 || g.Soil.TemperatureDeciC != 221 || g.LightPermille != 458 {
			t.Fatalf("receded bank: %+v soil %+v", g, g.Soil)
		}
		found := false
		for _, p := range f.Plants {
			if p.EntityID == "ent_bank" && p.Support == bank && p.ConditionPermille == 692 && p.WaterUptakeMl == 17 {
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
	server, start := fieldServer(t, "island", "")
	if start.Experiment != (contracts.LabExperiment{CaseID: "island", Arm: "single"}) || start.Blocks.Fingerprint != "70252d4ed62a11b0" {
		t.Fatal("wrong installed lab start", start.Experiment, start.Blocks.Fingerprint)
	}
	a := openFields(t, server, start)
	f, s, _ := a.batch(0)
	if f.Probe.LabProbeReading == nil || f.Probe.LabProbeReading.Sample.Support != start.DefaultSupport || len(s.Entities) != 5 {
		t.Fatal("missing installed probe or seed entities", start.DefaultSupport, len(s.Entities))
	}
	a.send(1, nil)
	a.batch(1)
}
