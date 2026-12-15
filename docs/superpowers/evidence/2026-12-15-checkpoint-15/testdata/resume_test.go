// Run as a Go test overlay in cmd/worldlab. See ../stores.md.
package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Replay the full frozen command lists up to the CLI's save points. Even
// commands scheduled later contribute to the Lab checkpoint identity.
func TestWalkResumeDigests(t *testing.T) {
	data, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		walk   string
		count  int
		tick   c.Tick
		cursor c.EventCursor
	}{
		{"crops", 10, 610, 6},
		{"prospect", 23, 3740, 28},
	} {
		t.Run(test.walk, func(t *testing.T) {
			lines, err := os.ReadFile(filepath.Join(os.Getenv("WALK_LOGS"), test.walk+".log"))
			if err != nil {
				t.Fatal(err)
			}
			var cp runtime.LabCheckpoint
			in := runtime.LabInputs{MeasureTransfers: test.walk == "crops", Checkpoints: map[c.Tick]*runtime.LabCheckpoint{test.tick: &cp}}
			for line := range bytes.SplitSeq(lines, []byte("\n")) {
				if len(line) == 0 || line[0] != '{' {
					continue
				}
				cmd, err := c.Decode[c.LabCommand](line)
				if err != nil {
					t.Fatal(err)
				}
				in.Commands = append(in.Commands, cmd)
			}
			if len(in.Commands) != test.count {
				t.Fatalf("got %d commands, want %d", len(in.Commands), test.count)
			}
			run := func() string {
				var hash string
				_, err := runtime.RunLabWithInputs(data, test.tick, vegetationNow, in, func(s *world.State, _ []c.WorldEvent) error {
					if s.Tick == test.tick {
						if s.DurableCursor() != test.cursor {
							t.Fatalf("got cursor %d, want %d", s.DurableCursor(), test.cursor)
						}
						value, err := s.Hash()
						hash = value
						return err
					}
					return nil
				})
				if err != nil || hash == "" {
					t.Fatalf("missing checkpoint hash, err %v", err)
				}
				return hash
			}
			want := run()
			in.Checkpoints, in.Resume = nil, &cp
			if got := run(); got != want {
				t.Fatalf("resumed hash %s differs from %s", got, want)
			}
			t.Logf("%s format=%d tick=%d cursor=%d state=%s bytes=%d payload=%x lab=%x",
				test.walk, world.CheckpointVersion, test.tick, test.cursor, want, len(cp.State), sha256.Sum256(cp.State), cp.Digest)
		})
	}
}
