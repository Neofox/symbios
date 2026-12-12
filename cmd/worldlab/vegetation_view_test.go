package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/coder/websocket"
	c "symbios/generated/go/contracts"
	"symbios/internal/api"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestW4FieldView(t *testing.T) {
	l, err := newPlot("geometry", 32, 32, 32, c.Vec3{X: -8, Y: -2, Z: -8})
	if err != nil {
		t.Fatal(err)
	}
	l.manifest.Seed = 20261211
	for x := range 32 {
		for z := range 32 {
			l.column(x, 4, z, "stone")
		}
	}
	var in runtime.LabInputs
	l.geometry("deck", &in)
	floor, deck := bed(9, 4, 9), bed(9, 8, 9)
	original := l.founder("flora.carrot", "fruiting", 9, 4, 9, 999)
	l.soilProfile("grass").Nutrients = 500
	for day := range 8 {
		t0 := c.Tick(day) * gardenDay
		forceRain(&in, t0, t0+gardenDay/3, 1)
		forceRain(&in, t0+gardenDay/3, t0+gardenDay, 0)
	}
	data, err := l.build()
	if err != nil {
		t.Fatal(err)
	}
	start, err := runtime.LoadLabStart(data, labPath(layoutAssets))
	if err != nil {
		t.Fatal(err)
	}
	v := newFieldView(start, in)
	var stages []string
	_, err = runtime.RunLabWithInputs(data, 8*gardenDay, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
		if s.Tick%3000 != 0 {
			return nil
		}
		for _, p := range []c.BlockPos{floor, deck} {
			f := v.sampleFrame(s, "ep_00000000000000000001", cellAt(p))
			if f.Vegetation == nil || f.Vegetation.Support != p {
				t.Fatalf("missing selected bed %+v", p)
			}
			if p == deck {
				if f.Vegetation.OwnerID != nil || (s.Tick == 0 && len(f.Vegetation.Cohorts) != 1) {
					t.Fatal("floor leaked onto deck")
				}
				continue
			}
			state := "empty"
			if id := f.Vegetation.OwnerID; id != nil {
				if len(f.Plants) == 0 || f.Plants[0].OwnerID != *id || f.Plants[0].Support != p {
					t.Fatal("selected owner not first")
				}
				state = string(f.Plants[0].Stage)
				if *id != c.PlantKey(original) {
					state = "replacement"
				}
			}
			if len(stages) == 0 || stages[len(stages)-1] != state {
				stages = append(stages, state)
			}
		}
		return nil
	})
	if err != nil || !slices.Equal(stages, []string{"fruiting", "withered", "empty", "replacement"}) {
		t.Fatalf("stages %v, %v", stages, err)
	}
}

func TestW4FieldViewLive(t *testing.T) {
	w := httptest.NewRecorder()
	(&api.Server{}).Handler().ServeHTTP(w, httptest.NewRequest("GET", "/v1/lab/vegetation", nil))
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestW4FieldViewResults(t *testing.T) {
	a, err := prepareVegetation("lineage", "seeded", 20261211, 510000, 3000)
	if err != nil {
		t.Fatal(err)
	}
	a.dir = filepath.Join(t.TempDir(), "seeded")
	if err = a.record(); err != nil {
		t.Fatal(err)
	}
	load := func(arm string) (http.Handler, error) { return vegetationHandler("lineage", arm, 20261211, a.dir) }
	if _, err = load("dry"); err == nil {
		t.Fatal("accepted another arm")
	}
	h, err := load("seeded")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h)
	defer server.Close()
	get := func(path string, status int) []byte {
		resp, e := http.Get(server.URL + path)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		raw, e := io.ReadAll(resp.Body)
		if e != nil || resp.StatusCode != status {
			t.Fatalf("%s: %d %v", path, resp.StatusCode, e)
		}
		return raw
	}
	start, err := c.Decode[c.LabStart](get("/v1/lab/start", 200))
	if err != nil {
		t.Fatal(err)
	}
	path := "/v1/lab/vegetation?runDigest=" + string(a.in.RunDigest) + "&cursor="
	get(path+"0&file=report.json", 409)
	get(path+"1", 409)
	get("/v1/lab/vegetation?runDigest=other&cursor=0", 409)
	page, err := c.Decode[c.LabVegetationPage](get(path+"0", 200))
	if err != nil || page.NextCursor == nil || *page.NextCursor != 64 {
		t.Fatal(err)
	}
	second, err := c.Decode[c.LabVegetationPage](get(path+"64", 200))
	if err != nil || second.Cursor != 64 || second.Samples[0].Tick != 64*3000 {
		t.Fatal(err)
	}
	url := fieldsURL(server, start) + "&runDigest=" + string(a.in.RunDigest)
	open := func(tick c.Tick) *fieldClient {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		t.Cleanup(cancel)
		conn, _, e := websocket.Dial(ctx, url, nil)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { conn.CloseNow() })
		conn.SetReadLimit(16 << 20)
		client := &fieldClient{t: t, ctx: ctx, c: conn, start: start}
		hello, e := c.Decode[c.StreamMessage](client.read())
		if e != nil {
			t.Fatal(e)
		}
		client.epoch = hello.HelloMessage.Epoch
		raw, e := c.Encode(c.LabRequest{CheckpointTick: &tick, TargetTick: tick})
		if e != nil {
			t.Fatal(e)
		}
		if e = conn.Write(ctx, websocket.MessageText, raw); e != nil {
			t.Fatal(e)
		}
		return client
	}
	ref := start.Checkpoints[len(start.Checkpoints)-2]
	client := open(ref.Tick)
	blocks, err := c.Decode[c.BlockWorld](client.read())
	if err != nil || blocks.Epoch == nil || *blocks.Epoch != client.epoch || blocks.EventCursor != ref.EventCursor {
		t.Fatalf("wrong baseline: %v", err)
	}
	client.cursor = ref.EventCursor
	frame, snap, _ := client.batch(ref.Tick)
	if snap.Blocks.Fingerprint != blocks.Fingerprint || len(frame.Lineage) < 2 || frame.Vegetation.OwnerID == nil {
		t.Fatal("bad restored projection")
	}
	client.send(ref.Tick+3000, nil)
	client.batch(ref.Tick + 3000)
	client.send(ref.Tick+6001, nil)
	last := start.Checkpoints[len(start.Checkpoints)-1]
	final := open(last.Tick)
	if _, err := c.Decode[c.BlockWorld](final.read()); err != nil {
		t.Fatal(err)
	}
	final.cursor = last.EventCursor
	final.batch(last.Tick)
	final.send(last.Tick+1, nil)
	for _, bad := range []*fieldClient{client, final, open(510001), open(1)} {
		if _, _, e := bad.c.Read(bad.ctx); websocket.CloseStatus(e) != websocket.StatusPolicyViolation {
			t.Fatal(e)
		}
	}
	file := filepath.Join(a.dir, "samples.jsonl")
	raw := evidence(t, a.dir, "samples.jsonl")
	lines := bytes.Split(raw, []byte("\n"))
	lines[0], lines[1] = lines[1], lines[0]
	reordered := bytes.Join(lines, []byte("\n"))
	if err = os.WriteFile(file, reordered, 0600); err != nil {
		t.Fatal(err)
	}
	if err = (&vegetationView{run: a}).readSamples(digest(reordered), nil); err == nil {
		t.Fatal("accepted misordered samples")
	}
	if _, err = load("seeded"); err == nil {
		t.Fatal("accepted changed sample file")
	}
}

func TestW4FieldViewWithoutResults(t *testing.T) {
	h, err := vegetationHandler("products", "seed.carrot-eligible", 20261211, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h)
	defer server.Close()
	res, err := http.Get(server.URL + "/v1/lab/start")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	start, err := c.Decode[c.LabStart](raw)
	if err != nil || start.RunDigest != nil || len(start.Checkpoints) != 0 {
		t.Fatalf("unrecorded lab start: %v", err)
	}
	_, end := vegetationDesign("products")
	for _, advance := range []c.Tick{1, labBatchTicks} {
		t.Run(fmt.Sprintf("advance%d", advance), func(t *testing.T) {
			client := openFields(t, server, start)
			client.batch(0)
			client.send(end, nil)
			client.batch(end)
			client.send(end+advance, nil)
			frame, _, _ := client.batch(end + advance)
			if frame.Vegetation == nil || frame.Vegetation.Support != start.DefaultSupport {
				t.Fatal("lost selected bed after trial duration")
			}
		})
	}
}

func TestLineageWindowKeepsOnlyTheDisplayedTail(t *testing.T) {
	rows := make([]c.LabLineageEntry, 700)
	for i := range rows {
		rows[i].Tick = c.Tick(i)
	}
	var history []c.LabLineageEntry
	// A resumed trace, a single live transition, and a batch larger than a frame.
	for _, span := range [][2]int{{0, 400}, {400, 401}, {401, 700}} {
		history = appendLineage(history, rows[span[0]:span[1]])
		if len(history) != 256 || &history[0] == &rows[span[1]-256] {
			t.Fatalf("expected an independent window, got length %d capacity %d", len(history), cap(history))
		}
		for i, row := range history {
			if int(row.Tick) != span[1]-256+i {
				t.Fatalf("history out of order at %d: tick %d", i, row.Tick)
			}
		}
	}
}
