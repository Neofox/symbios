package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Compare complete law 7 event streams under the fixed lab clock. To
// reproduce without saved states, omit PINS to run the skipped prefixes.
func TestRouteReplay(t *testing.T) {
	data, in, err := vegetationCase("forest-island", "single", 20261208)
	if err != nil {
		t.Fatal(err)
	}
	day, err := strconv.Atoi(os.Getenv("DAY"))
	if err != nil || day < 0 || day >= 60 {
		t.Fatalf("invalid DAY %v", day)
	}
	if dir := os.Getenv("PINS"); day != 0 && dir != "" {
		f, err := os.Open(filepath.Join(dir, fmt.Sprintf("day-%04d.gz", day)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		defer gz.Close()
		in.Resume = &runtime.LabCheckpoint{}
		if err := json.NewDecoder(gz).Decode(in.Resume); err != nil {
			t.Fatal(err)
		}
	}
	start := c.Tick(day) * gardenDay
	end := start + gardenDay
	cp := &runtime.LabCheckpoint{}
	in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{end: cp}
	digest := sha256.New()
	var events, visits, inspections int64
	var cursor c.EventCursor
	var state string
	var began time.Time
	_, err = runtime.RunLabWithInputs(data, end, vegetationNow, in, func(s *world.State, ev []c.WorldEvent) error {
		if s.Tick <= start {
			if s.Tick == start {
				began = time.Now()
			}
			return nil
		}
		for _, e := range ev {
			raw, err := c.Encode(e)
			if err != nil {
				return err
			}
			digest.Write(raw)
			digest.Write([]byte{'\n'})
			events++
		}
		if s.Tick%5 == 0 {
			w := s.FieldWork()
			visits += int64(w.RouteVisits)
			inspections += int64(w.ColumnInspections)
		}
		if s.Tick == end {
			if err := s.CheckFieldBalances(); err != nil {
				return err
			}
			cursor = s.DurableCursor()
			h, err := s.Hash()
			if err != nil {
				return err
			}
			state = h
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if began.IsZero() || len(cp.State) == 0 || state == "" {
		t.Fatal("incomplete day")
	}
	fmt.Printf("result,%d,%d,%d,%d,%d,%s,%x,%x,%x,%d\n", day+1, events, cursor, visits, inspections, state, digest.Sum(nil), sha256.Sum256(cp.State), cp.Digest, time.Since(began).Milliseconds())
}
