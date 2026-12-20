package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW7CompactGroups(t *testing.T) {
	// A seasons or island pair shares a native verifier. Forest repeats compare
	// primary W7 recordings and can release the base tables earlier.
	for _, tc := range []struct {
		dir   string
		count int
	}{
		{"vegetation/seasons/20261207/single", 0},
		{"vegetation/seasons/20261207-repeat/single", 2},
		{"vegetation/island/20261207-repeat/single", 2},
		{"vegetation/island/20261219/single", 1},
		{"vegetation/forest-island/20261208-repeat/single", 1},
		{"vegetation/forest-basins/20261208/single", 1},
		{"vegetation/geometry/20261208/bare", 7},
		{"vegetation/geometry/20261208/base", 0},
		{"weather/island", 0},
	} {
		row := c.LabSuiteRow{Directory: tc.dir, Judgment: "failed"}
		for _, item := range fullChecks() {
			if item.dir == tc.dir {
				row.Key = item.key
			}
		}
		if row.Key.Family == "" {
			t.Fatal(tc.dir)
		}
		got := nativeArchiveCases(&row)
		if len(got) != tc.count {
			t.Fatalf("%s: got %d arms, want %d", tc.dir, len(got), tc.count)
		}
		if len(got) > 0 {
			row.Judgment = "unjudged"
			if len(nativeArchiveCases(&row)) != 0 {
				t.Fatal("released unjudged evidence")
			}
			row.Judgment = "passed"
			row.Directory = "../" + tc.dir
			if len(nativeArchiveCases(&row)) != 0 {
				t.Fatal("accepted path outside catalogue")
			}
		}
	}
}

func TestW7CompactTable(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	name := "samples.jsonl"
	data := bytes.Repeat([]byte("{\"tick\":0}\n"), 10000)
	var compressed []byte
	for range 2 {
		if err := root.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := compactTable(root, name, digest(nil)); err == nil {
			t.Fatal("accepted a mismatched digest")
		}
		if !bytes.Equal(evidence(t, dir, name), data) {
			t.Fatal("removed source after bad digest")
		}
		if err := compactTable(root, name, digest(data)); err != nil {
			t.Fatal(err)
		}
		if _, err := root.Stat(name); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("original still present", err)
		}
		raw := evidence(t, dir, name+".gz")
		if len(raw) >= len(data) || compressed != nil && !bytes.Equal(raw, compressed) {
			t.Fatal("unexpected compression or non-repeatable output")
		}
		compressed = raw
		gz, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(gz)
		if err != nil || gz.Close() != nil || !bytes.Equal(got, data) {
			t.Fatal("restore failed", err)
		}
		if err := root.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := compactTable(root, name, digest(data)); !errors.Is(err, os.ErrExist) {
			t.Fatal("accepted existing destination", err)
		}
		if !bytes.Equal(evidence(t, dir, name+".gz"), raw) || !bytes.Equal(evidence(t, dir, name), data) {
			t.Fatal("modified evidence on collision")
		}
		if err := root.Remove(name + ".gz"); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, name), filepath.Join(dir, "owners.csv")); err != nil {
		t.Fatal(err)
	}
	if err := compactTable(root, "owners.csv", digest(data)); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestW7CompactNativeReport(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var product suiteCase
	for _, item := range fullChecks() {
		if item.key.CaseID == "products" {
			product = item
			break
		}
	}
	arm := product.key.Arm
	base := filepath.Join(dir, filepath.Dir(product.dir))
	if err := os.MkdirAll(filepath.Dir(base), 0700); err != nil {
		t.Fatal(err)
	}
	if err := runVegetation([]string{"-case", "products", "-arm", arm, "-seed", "20261208", "-out", base}, io.Discard); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, arm)
	original := evidence(t, path, "report.json")
	if err := compactArm(root, product); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, evidence(t, path, "report.json")) {
		t.Fatal("changed native report")
	}
	for _, name := range []string{"samples.jsonl", "budgets.csv", "causes.csv", "occupancy.csv", "owners.csv", "population.csv", "transfers.csv"} {
		if _, err := os.Stat(filepath.Join(path, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("retained raw table", name, err)
		}
		if _, err := os.Stat(filepath.Join(path, name+".gz")); err != nil {
			t.Fatal(err)
		}
	}
}
