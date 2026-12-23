package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A life can be recorded and proven, and a changed record is found out.
func TestALifeIsRecordedAndProven(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "life")
	where := []string{"-world", "../../worlds/island", "-assets", "../../assets/runtime"}
	var out bytes.Buffer
	if err := run(append([]string{"life", "-seed", "12", "-hours", "0.3", "-out", dir}, where...), &out); err != nil {
		t.Fatal(err)
	}
	if err := run(append([]string{"verify-life", "-out", dir}, where...), &out); err != nil || !strings.Contains(out.String(), "the same life") {
		t.Fatalf("%v: %s", err, out.String())
	}
	if err := run(append([]string{"life", "-seed", "12", "-out", dir}, where...), &out); err == nil {
		t.Fatal("a second life was written over the first")
	}
	name := filepath.Join(dir, "life-0.jsonl")
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, bytes.Replace(raw, []byte(`"seed":12`), []byte(`"seed":13`), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(append([]string{"verify-life", "-out", dir}, where...), &out); err == nil {
		t.Fatal("another creature's birth passed for this one's")
	}
}
