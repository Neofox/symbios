package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/coder/websocket"
	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func (a *fieldClient) writeRequest(req c.LabRequest) {
	a.t.Helper()
	raw, err := c.Encode(req)
	if err != nil {
		a.t.Fatal(err)
	}
	if err := a.c.Write(a.ctx, websocket.MessageText, raw); err != nil {
		a.t.Fatal(err)
	}
}

func (a *fieldClient) rejected(req c.LabRequest) {
	a.t.Helper()
	a.writeRequest(req)
	if _, _, err := a.c.Read(a.ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		a.t.Fatalf("accepted invalid request %+v: %v", req, err)
	}
}

func TestW7LayerRequiresCapability(t *testing.T) {
	server, start := fieldServer(t, "pulse", "")
	a := openFields(t, server, start)
	a.batch(0)
	a.rejected(c.LabRequest{Layer: &c.LabLayerRequest{
		RunDigest: c.LabDigest(strings.Repeat("0", 64)), Epoch: a.epoch, EventCursor: a.cursor,
		Layer: "moisture", Width: 1, Depth: 1,
	}})
}

func (a *fieldClient) restore(tick c.Tick) c.LabFrame {
	a.t.Helper()
	a.writeRequest(c.LabRequest{TargetTick: tick, CheckpointTick: &tick})
	b, err := c.Decode[c.BlockWorld](a.read())
	if err != nil || b.Epoch == nil || *b.Epoch != a.epoch {
		a.t.Fatalf("wrong restored export: %v", err)
	}
	a.cursor = b.EventCursor
	frame, snap, events := a.batch(tick)
	if len(events) != 0 || snap.Blocks.Fingerprint != b.Fingerprint {
		a.t.Fatal("checkpoint and initial snapshot disagree")
	}
	return frame
}

func (a *fieldClient) layer(q c.LabLayerRequest) []c.LabLayerTile {
	a.t.Helper()
	q.RunDigest, q.Epoch, q.Tick, q.EventCursor = *a.start.RunDigest, a.epoch, a.tick, a.cursor
	a.writeRequest(c.LabRequest{TargetTick: a.tick, Layer: &q})
	page, err := c.Decode[c.LabLayerPage](a.read())
	if err != nil || !reflect.DeepEqual(page.Request, q) || int64(len(page.Tiles)) != q.Width*q.Depth {
		a.t.Fatalf("wrong layer response: %+v, %v", page.Request, err)
	}
	for i, tile := range page.Tiles {
		if tile.X != q.X+int64(i)%q.Width || tile.Z != q.Z+int64(i)/q.Width {
			a.t.Fatalf("tile %d has wrong column %+v", i, tile)
		}
	}
	return page.Tiles
}

func TestW7LayerPage(t *testing.T) {
	// Eighty nearer owners exhaust the local probe. Place the remote stem
	// under a plank on the boundary between two rain overrides.
	l, err := newTerrain("orchard", 96, 48, c.Vec3{X: -12, Y: -2, Z: 7})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 80 {
		x, z := 2+i%16*2, 2+i/16*2
		l.column(x, 2, z, "loam")
		l.plant(c.EntityID(fmt.Sprintf("ent_crop%03d", i)), x, 2, z)
	}
	l.column(48, 2, 7, "loam")
	l.plant("ent_remote", 48, 2, 7)
	l.set(48, 7, 7, "plank")
	l.column(47, 2, 7, "loam")
	data, err := l.build()
	if err != nil {
		t.Fatal(err)
	}
	start, err := runtime.LoadLabStart(data, labPath(layoutAssets), bed(2, 2, 2))
	if err != nil {
		t.Fatal(err)
	}
	in := runtime.LabInputs{RunDigest: digest([]byte("orchard")), Rain: []c.LabRainInterval{
		{Region: "northwest", EndTick: 5, MmPerHour: 75}, {Region: "northeast", EndTick: 5, MmPerHour: 0},
	}}
	store := runCheckpoints(runPlan{data: data, in: in}, t.TempDir(), c.LabRun{RunDigest: in.RunDigest, InputDigest: digest(nil)})
	in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{0: {}}
	_, err = runtime.RunLabWithInputs(data, 0, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		return store.checkpoint(s, in.Checkpoints[0])
	})
	if err != nil {
		t.Fatal(err)
	}
	in.Checkpoints = nil
	start.RunDigest = &in.RunDigest
	start.Checkpoints = store.report.Vegetation.CheckpointIndex.Checkpoints
	start.InputDigest = &store.report.Vegetation.InputDigest
	start.Capabilities = []c.LabCapability{"layers"}
	v := newFieldView(start, in)
	v.vegetation = &vegetationView{run: store}
	h, err := v.handler(data)
	if err != nil {
		t.Fatal(err)
	}
	server, start := serveFields(t, h)
	a := openFields(t, server, start)
	initial := a.restore(0)
	if len(initial.Plants) != 64 {
		t.Fatal("expected a full local frame")
	}
	for _, plant := range initial.Plants {
		if plant.OwnerID == "ent_remote" {
			t.Fatal("remote owner already present in frame")
		}
	}
	q := c.LabLayerRequest{Layer: "depth", Generation: 4, X: 47, Z: 7, Width: 16, Depth: 16}
	top := a.layer(q)
	deck := top[1]
	if deck.Status != "ok" || deck.Sample == nil || deck.Sample.Support != bed(48, 7, 7) || deck.Sample.DepthMm != 0 || deck.Sample.Soil != nil || deck.OwnerID != nil {
		t.Fatalf("expected dry plank, got %+v", deck)
	}
	for i, want := range []float64{75, 0} {
		weather := top[i].Weather
		if weather == nil {
			t.Fatal("missing regional weather")
		}
		rain := -1.0
		for _, v := range weather.Variables {
			if v.Variable == "precipitation_rate" {
				rain = v.Value
			}
		}
		if rain != want {
			t.Errorf("rain at x=%d = %g, want %g", top[i].X, rain, want)
		}
	}
	q.Layer, q.Generation, q.Y = "vegetation", 5, new(int64(2))
	floor := a.layer(q)[1]
	if floor.Status != "ok" || floor.Sample == nil || floor.Sample.Support != bed(48, 2, 7) || floor.Sample.Soil == nil || floor.OwnerID == nil || *floor.OwnerID != "ent_remote" {
		t.Fatalf("missing remote stem: %+v", floor)
	}
	q.X, q.Width, q.Depth, q.Y = -1, 2, 1, new(int64(10))
	for i, tile := range a.layer(q) {
		if tile.Status != []c.LabTileStatus{"outside", "unknown"}[i] || tile.Sample != nil || tile.Weather != nil || tile.OwnerID != nil {
			t.Fatalf("unavailable support has readings: %+v", tile)
		}
	}
	if !reflect.DeepEqual(initial, a.refresh(start.DefaultSupport)) {
		t.Fatal("paused layer requests changed the frame")
	}
}
