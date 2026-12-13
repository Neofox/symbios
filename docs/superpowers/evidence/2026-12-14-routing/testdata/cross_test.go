package world

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestCrossResume(t *testing.T) {
	s := wideRunoff(t)
	dir, other := os.Getenv("OUT"), os.Getenv("OTHER")
	for i, budget := range []int{1, 31, 72, 255, 1830, 6003, 1, 37, 4500, 1, 2048, 8192, 8192} {
		n := s.routeSurface(budget)
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		name := strconv.Itoa(i)
		if other != "" {
			prev, err := os.ReadFile(filepath.Join(other, name))
			if err != nil || !bytes.Equal(prev, raw) {
				t.Fatal("different checkpoint", i, err)
			}
			restored, err := RestoreCheckpoint(prev, s.bundle)
			if err != nil {
				t.Fatal(i, err)
			}
			if mustHash(t, s) != mustHash(t, restored) {
				t.Fatal(i, "restore hash")
			}
			s = restored
		}
		if dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
		t.Log(i, n, len(raw))
	}
	if s.fields.Surface.Walk != nil || s.WaterBudget().ResidualML != 0 {
		t.Fatal("flat still active")
	}
}
