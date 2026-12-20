package main

import (
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/coder/websocket"
	c "symbios/generated/go/contracts"
	"symbios/internal/api"
)

func TestW7ViewSelection(t *testing.T) {
	// Reserve the loopback port so a valid invocation stops at Listen,
	// while any invalid mix of selection flags must fail before that.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	dir := filepath.Join(t.TempDir(), "control")
	if _, err := recordRun(irrigationPlan(t, "control"), dir); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-compare", dir}, {"-run", dir, "-compare", ""}, {"-run", ""},
		{"-run", dir, "-case", "island"}, {"-run", dir, "-arm", ""},
		{"-run", dir, "-results", ""}, {"-run", dir, "-seed", "20261211"},
		{"-run", dir, "-compare", t.TempDir()}, {"-run", dir, "-compare", dir},
	} {
		err := view(append(args, "-port", port), io.Discard)
		if err == nil || errors.Is(err, syscall.EADDRINUSE) {
			t.Errorf("accepted invalid flags %v", args)
		}
	}
	if err := view([]string{"-run", dir, "-port", port}, io.Discard); !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatal("valid recording refused", err)
	}
}

func TestW7ViewPrivateRoutes(t *testing.T) {
	public := (&api.Server{}).Handler()
	for _, route := range []string{"start", "fields", "history", "vegetation"} {
		w := httptest.NewRecorder()
		public.ServeHTTP(w, httptest.NewRequest("GET", "/v1/lab/"+route, nil))
		if w.Code != 404 {
			t.Fatalf("public route %s returned %d", route, w.Code)
		}
	}
}

func TestW7ViewIsolation(t *testing.T) {
	t.Setenv("SYMBIOS_DATABASE_URL", "unusable")
	root := t.TempDir()
	record := func(arm string) c.LabRun {
		r, err := recordRun(irrigationPlan(t, arm), filepath.Join(root, arm))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b := record("treatment"), record("control")
	h, err := recordedHandler(filepath.Join(root, "treatment"), filepath.Join(root, "control"))
	if err != nil {
		t.Fatal(err)
	}
	server, left := serveFields(t, h)
	get := func(path string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest("GET", server.URL+"/v1/lab/"+path, nil)
		resp := httptest.NewRecorder()
		h.ServeHTTP(resp, req)
		if resp.Code != status {
			t.Fatalf("GET %s status %d, want %d", path, resp.Code, status)
		}
		if status == 200 && resp.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable lab response")
		}
		return resp.Body.Bytes()
	}
	right, err := c.Decode[c.LabStart](get("start?runDigest="+string(b.RunDigest), 200))
	if err != nil {
		t.Fatal(err)
	}
	if len(left.Runs) != 2 || left.Runs[0].Key != a.Key || left.Runs[1].Key != b.Key ||
		!slices.Equal(left.Runs[0].Sites, a.Sites) || !reflect.DeepEqual(left.Runs, right.Runs) {
		t.Fatal("missing or reordered run metadata")
	}
	for i, run := range []c.LabRun{a, b} {
		start := []c.LabStart{left, right}[i]
		if start.RunDigest == nil || *start.RunDigest != run.RunDigest || start.InputDigest == nil || *start.InputDigest != run.InputDigest ||
			!slices.Equal(start.Checkpoints, run.Checkpoints) || start.Experiment.Arm != run.Key.Arm ||
			!slices.Equal(start.Capabilities, []c.LabCapability{"history", "layers", "comparison"}) {
			t.Fatalf("wrong start for %s", run.Key.Arm)
		}
		path := "history?runDigest=" + string(run.RunDigest)
		first, err := c.Decode[c.LabHistoryPage](get(path+"&cursor=0&count=3", 200))
		if err != nil || first.NextCursor == nil || *first.NextCursor != 3 || len(first.Samples) != 3 || first.Samples[0].Tick != 0 || first.Samples[2].Tick != 20 {
			t.Fatal("bad first page", err)
		}
		last, err := c.Decode[c.LabHistoryPage](get(path+"&cursor=3&count=256", 200))
		if err != nil || last.RunDigest != run.RunDigest || last.Cursor != 3 || last.NextCursor != nil ||
			int64(len(last.Samples)) != run.HistoryCount-3 || last.Samples[0].Tick != 21 {
			t.Fatal("bad last page", err)
		}
		final := last.Samples[len(last.Samples)-1]
		client := openFields(t, server, start)
		client.restore(20)
		client.send(25, nil)
		_, _, events := client.batch(25)
		if (len(events) > 0) != (i == 0) {
			t.Fatalf("wrong events for %s through first flow", run.Key.Arm)
		}
		client.c.CloseNow()
		client = openFields(t, server, start)
		client.restore(72000)
		tile := client.layer(c.LabLayerRequest{Layer: "moisture", X: 19, Z: 7, Width: 1, Depth: 1, Y: new(int64(3))})[0]
		if final.Tick != 72000 || final.EventCursor != client.cursor || tile.Sample == nil || tile.Sample.Soil == nil ||
			tile.Sample.Soil.WaterMl != []int64{47608, 0}[i] || !reflect.DeepEqual(tile.Sample, final.Sites[1].Sample) {
			t.Fatalf("history and restored layer disagree on %s", run.Key.Arm)
		}
		client.c.CloseNow()
	}
	bad := strings.Repeat("f", 64)
	path := "history?runDigest=" + string(a.RunDigest)
	for _, query := range []string{"&cursor=0&count=257", "&cursor=0&count=0", "&cursor=0&count=1&count=1", "&cursor=0&cursor=1&count=1",
		"&cursor=-1&count=1", "&cursor=999&count=1", "&cursor=0&count=1&file=run.json", "&cursor=0&count=1&runDigest=" + string(b.RunDigest)} {
		get(path+query, 409)
	}
	get("start?runDigest="+bad, 409)
	get(path+"&cursor=0", 200)
	for _, query := range []string{"&tick=0&cursor=0", "&tick=2&tick=3", "&tick=72001", "&tick=-1"} {
		get(path+query, 409)
	}
	for _, target := range []int{0, 21, 23, 68999, 72000} {
		page, err := c.Decode[c.LabHistoryPage](get(path+"&tick="+strconv.Itoa(target)+"&count=4", 200))
		if err != nil || len(page.Samples) != 4 || int(page.Samples[0].Tick) > target || int(page.Samples[3].Tick) < target || target > 0 && int(page.Samples[0].Tick) >= target {
			t.Fatalf("seek to %d returned cursor %d: %v", target, page.Cursor, err)
		}
	}
	get(path+"&cursor=0&path=../control", 409)
	get("start?runDigest="+string(a.RunDigest)+"&runDigest="+string(b.RunDigest), 409)
	get("start?runDigest="+string(b.RunDigest)+"&file=run.json", 409)
	get("history?runDigest="+bad+"&cursor=0&count=1", 409)
	get("history?cursor=0&count=1", 409)
	get("vegetation", 404)
	get("fields?bundleId="+string(a.BundleID)+"&arm=treatment&caseId=irrigation&runDigest="+string(b.RunDigest), 409)
	req := httptest.NewRequest("GET", server.URL+"/v1/lab/"+path+"&cursor=0&count=1", nil)
	req.Header.Set("Origin", "https://not-local.invalid")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal("nonlocal origin", w.Code)
	}
	for _, change := range []func(*c.LabRequest){
		func(q *c.LabRequest) { q.Layer.RunDigest = b.RunDigest },
		func(q *c.LabRequest) { q.Layer.Epoch = "ep_00000000000000000000" },
		func(q *c.LabRequest) { q.Layer.EventCursor++ },
		func(q *c.LabRequest) { q.Layer.Tick++ },
		func(q *c.LabRequest) { q.TargetTick++ },
		func(q *c.LabRequest) { q.Support = &left.DefaultSupport },
		func(q *c.LabRequest) { q.Layer.Width, q.Layer.Depth = 16, 17 },
		func(q *c.LabRequest) { q.Layer.X, q.Layer.Width = 65535, 2 },
	} {
		client := openFields(t, server, left)
		client.restore(20)
		q := c.LabRequest{TargetTick: 20, Layer: &c.LabLayerRequest{RunDigest: a.RunDigest, Epoch: client.epoch, Tick: 20,
			EventCursor: client.cursor, Layer: "film", Width: 1, Depth: 1}}
		change(&q)
		client.rejected(q)
	}
	for _, start := range []c.LabStart{left, right, left, right} {
		openFields(t, server, start)
	}
	fifth := fieldsURL(server, right) + "&runDigest=" + string(b.RunDigest)
	conn, resp, err := websocket.Dial(t.Context(), fifth, nil)
	if conn != nil {
		conn.CloseNow()
	}
	if err == nil || resp == nil || resp.StatusCode != 503 {
		t.Fatal("recordings did not share four slots", err)
	}
	// Replacing a recording in place cannot substitute another run's sample.
	if err := os.WriteFile(filepath.Join(root, "treatment", historyFile), recordedBytes(t, filepath.Join(root, "control"), historyFile), 0600); err != nil {
		t.Fatal(err)
	}
	get(path+"&cursor=2&count=1", 500)
}

func TestW7ViewMatchedRegions(t *testing.T) {
	base := c.BlockPos{X: 9, Y: 4, Z: 9}
	deck := c.BlockPos{X: 9, Y: 8, Z: 9}
	left := []c.LabComparisonRegion{
		{Region: "trial", Supports: []c.BlockPos{base}},
		{Region: "both", Supports: []c.BlockPos{base, deck}},
		{Region: "one", Supports: []c.BlockPos{base}},
	}
	right := []c.LabComparisonRegion{
		{Region: "both", Supports: []c.BlockPos{deck, base}},
		{Region: "trial", Supports: []c.BlockPos{deck}},
		{Region: "one", Supports: []c.BlockPos{base, deck}},
	}
	if got := matchedRegions(left, right); !slices.Equal(got, []c.Slug{"both"}) {
		t.Fatal("matched different heights, counts or names", got)
	}
}
