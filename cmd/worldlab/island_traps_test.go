package main

import (
	"io"
	"path/filepath"
	"testing"
)

// The installed island drains to its sea: no trapped column and no pool or
// spring without an outlet notch one layer below its banks.
func TestInstalledIslandHasNoTraps(t *testing.T) {
	if err := runTraps([]string{"-world", filepath.Join("..", "..", "worlds", "island")}, io.Discard); err != nil {
		t.Fatal(err)
	}
}
