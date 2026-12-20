package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7ViewHistoryPages(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "run")
	plan := irrigationPlan(t, "treatment")
	plan.period = 100 // enough samples for two full members and a short tail
	r, err := recordRun(plan, dir)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := indexHistory(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	var ticks []c.Tick
	if err := walkHistory(dir, func(row c.LabHistorySample) error { ticks = append(ticks, row.Tick); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(ticks) <= 512 {
		t.Fatal("too few samples")
	}
	check := func(cursor, count int64) {
		t.Helper()
		raw, err := ix.page(cursor, count)
		if err != nil {
			t.Fatal(err)
		}
		page, err := c.Decode[c.LabHistoryPage](raw)
		end := min(cursor+count, r.HistoryCount)
		if err != nil || page.Cursor != cursor || int64(len(page.Samples)) != end-cursor ||
			(end == r.HistoryCount) != (page.NextCursor == nil) || page.NextCursor != nil && *page.NextCursor != end {
			t.Fatalf("bad history page at %d: %v", cursor, err)
		}
		for i, row := range page.Samples {
			if row.Tick != ticks[int(cursor)+i] || ix.ticks[int(cursor)+i] != row.Tick {
				t.Fatalf("bad tick at %d + %d", cursor, i)
			}
		}
	}
	check(255, 256)
	check(511, 256)
	// The gzip modification time is outside the row data and CRC. A direct
	// seek to a later member must still work, a read of the edited member must fail.
	path := filepath.Join(dir, historyFile)
	raw := recordedBytes(t, dir, historyFile)
	raw[4] ^= 1
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	check(512, 1)
	if _, err := ix.page(255, 2); err == nil {
		t.Fatal("served a modified member")
	}
	if _, err := indexHistory(dir, r); err == nil {
		t.Fatal("indexed changed history")
	}
}

func TestW7ViewHistoryLayout(t *testing.T) {
	dir := t.TempDir()
	member := func(lines string) []byte {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		if _, err := w.Write([]byte(lines)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	for name, raw := range map[string][]byte{
		"short middle member": append(member("{}\n"), member("{}\n")...),
		"short final member":  member("{}\n"),
		"long member":         member("{}\n{}\n{}\n"),
		"unterminated":        member("{}\n{}"),
		"empty row":           member("{}\n\n"),
		"extra empty member":  append(member("{}\n{}\n"), member("")...),
		"truncated":           member("{}\n{}\n")[:18],
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, historyFile), raw, 0600); err != nil {
				t.Fatal(err)
			}
			r := c.LabRun{SampleEveryTicks: 1, HistoryCount: 2, HistoryDigest: digest(raw)}
			if _, err := indexHistory(dir, r); err == nil {
				t.Fatal("invalid member layout accepted")
			}
		})
	}
}
