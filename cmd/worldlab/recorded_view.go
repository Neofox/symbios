package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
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

// Names such as "trial" are reused across layouts. A regional difference
// is meaningful only when both recordings count exactly the same faces.
func matchedRegions(left, right []c.LabComparisonRegion) []c.Slug {
	var names []c.Slug
	for _, a := range left {
		for _, b := range right {
			if a.Region != b.Region || len(a.Supports) != len(b.Supports) {
				continue
			}
			faces := make(map[c.BlockPos]struct{}, len(a.Supports))
			for _, pos := range a.Supports {
				faces[pos] = struct{}{}
			}
			for _, pos := range b.Supports {
				delete(faces, pos)
			}
			if len(faces) == 0 {
				names = append(names, a.Region)
			}
		}
	}
	return names
}

func recordedHandler(dir, compare string) (http.Handler, error) {
	dirs := []string{dir}
	capabilities := []c.LabCapability{"history", "layers"}
	if compare != "" {
		dirs = append(dirs, compare)
		capabilities = append(capabilities, "comparison")
	}
	var runs []c.LabRunInfo
	var first []c.LabComparisonRegion
	var shared []c.Slug
	var views []fieldRoute
	for _, source := range dirs {
		p, r, err := loadRun(source)
		if err != nil {
			return nil, err
		}
		if len(runs) > 0 && runs[0].RunDigest == r.RunDigest {
			return nil, errors.New("view -compare requires distinct run digests")
		}
		if len(runs) == 0 {
			first = r.Regions
		} else {
			shared = matchedRegions(first, r.Regions)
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
		v.fields.start.MatchedRegions = shared
	}
	return serveViews(views)
}

// Read exactly one gzip member, including the checksum. Multistream(false)
// leaves the next header in r even if the decoder read ahead. A row may
// never straddle members or omit its terminator.
func scanHistoryMember(r *bufio.Reader, expectedRows int64, visit func(int64, []byte) error) error {
	z, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer z.Close()
	z.Multistream(false)
	scanner := historyScanner(z)
	scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			if i == 0 || data[i-1] == '\r' {
				return 0, nil, errors.New("invalid history line")
			}
			return i + 1, data[:i], nil
		}
		if atEOF && len(data) > 0 {
			return 0, nil, errors.New("unterminated history line")
		}
		return 0, nil, nil
	})
	var rows int64
	for scanner.Scan() {
		if rows >= expectedRows || rows >= historyPageRows {
			return errors.New("oversized history page")
		}
		if visit != nil {
			if err := visit(rows, scanner.Bytes()); err != nil {
				return err
			}
		}
		rows++
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if rows == 0 || rows != expectedRows {
		return errors.New("incomplete history page")
	}
	return nil
}

// loadRun already verified the samples. Track only member boundaries,
// compressed hashes and sample ticks. An arbitrary 256-row window intersects
// at most two gzip members, including when seeking near the end of a run.
type historyIndex struct {
	path    string
	run     c.LabDigest
	ticks   []c.Tick
	members []historyMember
}

type historyMember struct {
	start, size int64
	digest      c.LabDigest
}

func indexHistory(dir string, r c.LabRun) (*historyIndex, error) {
	ix := &historyIndex{path: filepath.Join(dir, historyFile), run: r.RunDigest}
	f, err := os.Open(ix.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	all := sha256.New()
	var start int64
	var tick c.Tick
	named := 0
	for remaining := r.HistoryCount; remaining > 0; remaining -= historyPageRows {
		n := min(remaining, historyPageRows)
		if err := scanHistoryMember(reader, n, nil); err != nil {
			return nil, err
		}
		pos, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, err
		}
		end := pos - int64(reader.Buffered())
		// ReadAt via SectionReader leaves the scanner position unchanged.
		// Hash exactly the compressed bytes which a later seek will read.
		h := sha256.New()
		if _, err := io.CopyN(io.MultiWriter(all, h), io.NewSectionReader(f, start, end-start), end-start); err != nil {
			return nil, err
		}
		ix.members = append(ix.members, historyMember{start, end - start, hashDigest(h)})
		start = end
		for range n {
			ix.ticks = append(ix.ticks, tick)
			tick, named = nextHistoryTick(r, tick, named)
		}
	}
	if _, err := reader.Peek(1); err != io.EOF || len(ix.members) == 0 || hashDigest(all) != r.HistoryDigest {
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
	count := uint64(historyPageRows)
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
		count < 1 || count > historyPageRows || cursor >= uint64(len(ix.ticks)) {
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
	last := min(cursor+count, int64(len(ix.ticks)))
	page := c.LabHistoryPage{RunDigest: ix.run, Cursor: cursor}
	if last < int64(len(ix.ticks)) {
		page.NextCursor = &last
	}
	for member := cursor / historyPageRows; member*historyPageRows < last; member++ {
		m := ix.members[member]
		h := sha256.New()
		reader := bufio.NewReader(io.TeeReader(io.NewSectionReader(f, m.start, m.size), h))
		base := member * historyPageRows
		rows := min(int64(len(ix.ticks))-base, historyPageRows)
		err := scanHistoryMember(reader, rows, func(i int64, line []byte) error {
			if base+i < cursor || base+i >= last {
				return nil
			}
			row, err := c.Decode[c.LabHistorySample](line)
			if err != nil {
				return err
			}
			page.Samples = append(page.Samples, row)
			return nil
		})
		if err != nil {
			return nil, err
		}
		if hashDigest(h) != m.digest {
			return nil, errors.New("recorded history page changed")
		}
	}
	return c.Encode(page)
}
