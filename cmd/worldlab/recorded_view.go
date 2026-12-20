package main

import (
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

func recordedHandler(dir, compare string) (http.Handler, error) {
	dirs := []string{dir}
	capabilities := []c.LabCapability{"history", "layers"}
	if compare != "" {
		dirs = append(dirs, compare)
		capabilities = append(capabilities, "comparison")
	}
	var runs []c.LabRunInfo
	var views []fieldRoute
	for _, source := range dirs {
		p, r, err := loadRun(source)
		if err != nil {
			return nil, err
		}
		if len(runs) > 0 && runs[0].RunDigest == r.RunDigest {
			return nil, errors.New("view -compare requires distinct run digests")
		}
		var preferred []c.BlockPos
		if r.Trace != nil {
			preferred = append(preferred, r.Trace.Support)
		}
		for _, site := range r.Sites {
			preferred = append(preferred, site.Support)
		}
		for _, region := range r.Regions {
			preferred = append(preferred, region.Supports...)
		}
		start, err := runtime.LoadLabStart(p.data, labPath(layoutAssets), preferred...)
		if err != nil {
			return nil, err
		}
		start.Experiment = c.LabExperiment{CaseID: r.Key.CaseID, Arm: r.Key.Arm, Trace: r.Trace}
		start.InputDigest, start.RunDigest, start.Checkpoints = &r.InputDigest, &r.RunDigest, r.Checkpoints
		start.Capabilities = capabilities
		fields := newFieldView(start, p.in)
		fields.now = p.now
		// All recording families share the native authenticated checkpoint and
		// lineage formats. Only native vegetation results have chart pages.
		fields.vegetation = &vegetationView{run: runCheckpoints(p, source, r)}
		if r.LineageDigest != nil {
			if err := fields.vegetation.readTrace(*r.LineageDigest); err != nil {
				return nil, err
			}
		}
		history, err := indexHistory(source, r)
		if err != nil {
			return nil, err
		}
		runs = append(runs, c.LabRunInfo{Key: r.Key, RunDigest: r.RunDigest, DurationTicks: r.DurationTicks, Sites: r.Sites})
		views = append(views, fieldRoute{fields: &fields, data: p.data, history: history})
	}
	for _, v := range views {
		v.fields.start.Runs = runs
	}
	return serveViews(views)
}

// loadRun validated the order, sites, and cursors. Index only ticks, byte offsets
// and row hashes so a page is bounded and cannot include later file edits.
type historyIndex struct {
	path    string
	run     c.LabDigest
	offsets []int64
	ticks   []c.Tick
	hashes  [][sha256.Size]byte
}

func indexHistory(dir string, r c.LabRun) (*historyIndex, error) {
	ix := &historyIndex{path: filepath.Join(dir, "history.jsonl"), run: r.RunDigest, offsets: []int64{0}}
	f, err := os.Open(ix.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	scanner := historyScanner(io.TeeReader(f, h))
	var end int64
	var tick c.Tick
	named := 0
	for scanner.Scan() {
		ix.ticks = append(ix.ticks, tick)
		tick, named = nextHistoryTick(r, tick, named)
		end += int64(len(scanner.Bytes())) + 1
		ix.offsets = append(ix.offsets, end)
		ix.hashes = append(ix.hashes, sha256.Sum256(scanner.Bytes()))
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if int64(len(ix.hashes)) != r.HistoryCount || hashDigest(h) != r.HistoryDigest {
		return nil, errors.New("history changed while indexing")
	}
	return ix, nil
}

func (ix *historyIndex) servePage(w http.ResponseWriter, q url.Values) {
	key := "cursor"
	if q.Has("tick") {
		key = "tick"
	}
	cursor, err := strconv.ParseUint(q.Get(key), 10, 53)
	count := uint64(256)
	if err == nil && q.Has("count") {
		count, err = strconv.ParseUint(q.Get("count"), 10, 16)
	}
	keys := 2 // runDigest and exactly one of cursor or tick
	if q.Has("count") {
		keys++
	}
	if key == "tick" {
		// A late seek should not have to download every previous page.
		i, _ := slices.BinarySearch(ix.ticks, c.Tick(cursor))
		if i == len(ix.ticks) {
			http.Error(w, "outside recorded history", http.StatusConflict)
			return
		}
		cursor = uint64(max(0, min(i-int(count)/2, len(ix.ticks)-int(count))))
	}
	if err != nil || len(q) != keys || len(q[key]) != 1 || len(q["count"]) > 1 ||
		count < 1 || count > 256 || cursor >= uint64(len(ix.hashes)) {
		http.Error(w, "invalid history cursor or count", http.StatusConflict)
		return
	}
	raw, err := ix.page(int64(cursor), int64(count))
	if err != nil {
		http.Error(w, "recorded history unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Write(raw)
}

func (ix *historyIndex) page(cursor, count int64) ([]byte, error) {
	f, err := os.Open(ix.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	last := min(cursor+count, int64(len(ix.hashes)))
	page := c.LabHistoryPage{RunDigest: ix.run, Cursor: cursor}
	if last < int64(len(ix.hashes)) {
		page.NextCursor = &last
	}
	var buf []byte
	for i := cursor; i < last; i++ {
		size := ix.offsets[i+1] - ix.offsets[i]
		if int64(cap(buf)) < size {
			buf = make([]byte, size)
		}
		line := buf[:size]
		if _, err := f.ReadAt(line, ix.offsets[i]); err != nil || line[size-1] != '\n' || sha256.Sum256(line[:size-1]) != ix.hashes[i] {
			return nil, errors.New("recorded sample changed")
		}
		row, err := c.Decode[c.LabHistorySample](line)
		if err != nil {
			return nil, err
		}
		page.Samples = append(page.Samples, row)
	}
	return c.Encode(page)
}
