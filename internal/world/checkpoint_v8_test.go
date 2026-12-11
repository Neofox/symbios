package world

import (
	"encoding/json/v2"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

// Checkpoint v8 (W1, Task 2, D5): the checkpoint pins the kernel's schedule
// and the protocol, and carries the durable cursor, which it does not hash.

// liquidsAs is the liquid system declaring another law version or phase.
type liquidsAs struct {
	LiquidSystem
	version uint32
	phase   int
}

func (l liquidsAs) Spec() SystemSpec {
	spec := l.LiquidSystem.Spec()
	spec.Version, spec.Phase = l.version, l.phase
	return spec
}

// boundIsland is the island state bound to the Task 1 production kernel.
func boundIsland(t *testing.T) *State {
	t.Helper()
	s := islandState(t)
	if _, err := NewKernel(s, []System{LiquidSystem{}, ActionSystem{}}); err != nil {
		t.Fatal(err)
	}
	return s
}

// patchCheckpoint rewrites one top-level member of a checkpoint.
func patchCheckpoint(t *testing.T, b []byte, member string, value any) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	doc[member] = value
	out, err := json.Marshal(doc, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustHash(t *testing.T, s *State) string {
	t.Helper()
	h, err := s.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestCheckpointV8CarriesScheduleProtocolAndCursor(t *testing.T) {
	s := boundIsland(t)
	before := mustHash(t, s)
	s.SetDurableCursor(42)
	if got := mustHash(t, s); got != before {
		t.Fatalf("SetDurableCursor moved the hash: %s, was %s", got, before)
	}
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	var head struct {
		Version     int                   `json:"version"`
		Protocol    string                `json:"protocol"`
		EventCursor contracts.EventCursor `json:"eventCursor"`
		Schedule    []map[string]any      `json:"schedule"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		t.Fatal(err)
	}
	if head.Version != CheckpointVersion || CheckpointVersion != 10 || head.Protocol != string(contracts.CurrentProtocolVersion) || head.EventCursor != 42 {
		t.Fatalf("version %d (const %d), protocol %q, eventCursor %d", head.Version, CheckpointVersion, head.Protocol, head.EventCursor)
	}
	wantJSON := []map[string]any{
		{"name": "liquids", "version": 3.0, "cadence": 5.0, "phase": 0.0},
		{"name": "actions", "version": 2.0, "cadence": 1.0, "phase": 0.0},
	}
	if !reflect.DeepEqual(head.Schedule, wantJSON) {
		t.Fatalf("saved schedule %v, want %v", head.Schedule, wantJSON)
	}
	r, err := RestoreCheckpoint(b, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := r.schedule, []ScheduleEntry{{"liquids", 3, 5, 0}, {"actions", 2, 1, 0}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("restored schedule %v, want %v", got, want)
	}
	if r.DurableCursor() != 42 {
		t.Fatalf("restored durable cursor %d", r.DurableCursor())
	}
	if got := mustHash(t, r); got != before {
		t.Fatalf("restored hash %s, saved %s", got, before)
	}
	c := r.Clone()
	if c.DurableCursor() != 42 || !reflect.DeepEqual(c.schedule, r.schedule) {
		t.Fatalf("clone: cursor %d, schedule %v", c.DurableCursor(), c.schedule)
	}
	if again, err := c.MarshalCheckpoint(); err != nil || string(again) != string(b) {
		t.Fatalf("the clone's checkpoint differs (err %v)", err)
	}
}

func TestRestoreRejectsVersion8And9Checkpoints(t *testing.T) {
	s := boundIsland(t)
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for _, old := range []int{8, 9} {
		_, err = RestoreCheckpoint(patchCheckpoint(t, b, "version", old), s.bundle)
		if err == nil {
			t.Fatalf("a version %d checkpoint restored", old)
		}
		for _, w := range []string{"version " + strconv.Itoa(old), "version 10"} {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("error %q does not name %s", err, w)
			}
		}
	}
}

func TestRestoreRejectsOtherProtocol(t *testing.T) {
	s := boundIsland(t)
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	_, err = RestoreCheckpoint(patchCheckpoint(t, b, "protocol", "2.9.0"), s.bundle)
	if err == nil {
		t.Fatal("a protocol 2.9.0 checkpoint restored")
	}
	for _, w := range []string{`"2.9.0"`, strconv.Quote(string(contracts.CurrentProtocolVersion))} {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q does not name %s", err, w)
		}
	}
}

func TestKernelRefusesAChangedSchedule(t *testing.T) {
	saved := boundIsland(t)
	b, err := saved.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	restore := func(b []byte) *State {
		t.Helper()
		r, err := RestoreCheckpoint(b, saved.bundle)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, tc := range []struct {
		name    string
		liquids System
		want    string
	}{
		{"law version", liquidsAs{version: 1}, "version 1"},
		{"prior law", liquidsAs{version: 2}, "version 2"},
		{"phase", liquidsAs{version: 3, phase: 1}, "phase 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := restore(b)
			_, err := NewKernel(r, []System{tc.liquids, ActionSystem{}})
			if !errors.Is(err, ErrScheduleChanged) {
				t.Fatalf("error %v, want ErrScheduleChanged", err)
			}
			for _, w := range []string{`"liquids"`, tc.want} {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not name %s", err, w)
				}
			}
			if want := []ScheduleEntry{{"liquids", 3, 5, 0}, {"actions", 2, 1, 0}}; !reflect.DeepEqual(r.schedule, want) {
				t.Errorf("a refused kernel rewrote the schedule: %v", r.schedule)
			}
		})
	}
	t.Run("prior action law", func(t *testing.T) {
		prior := []ScheduleEntry{{"liquids", 3, 5, 0}, {"actions", 1, 1, 0}}
		r := restore(patchCheckpoint(t, b, "schedule", prior))
		_, err := NewKernel(r, []System{LiquidSystem{}, ActionSystem{}})
		if !errors.Is(err, ErrScheduleChanged) || !strings.Contains(err.Error(), "actions") || !reflect.DeepEqual(r.schedule, prior) {
			t.Fatalf("prior action schedule %v, error %v", r.schedule, err)
		}
	})
	t.Run("same schedule", func(t *testing.T) {
		if _, err := NewKernel(restore(b), []System{LiquidSystem{}, ActionSystem{}}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a system added", func(t *testing.T) {
		_, err := NewKernel(restore(b), []System{LiquidSystem{}, ActionSystem{}, probe("probe", SystemSpec{After: []string{"actions"}})})
		if !errors.Is(err, ErrScheduleChanged) || !strings.Contains(err.Error(), `"probe"`) {
			t.Fatalf("error %v, want ErrScheduleChanged naming probe", err)
		}
	})
	t.Run("saved with no kernel", func(t *testing.T) {
		unbound, err := islandState(t).MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		r := restore(unbound)
		if len(r.schedule) != 0 {
			t.Fatalf("an unbound state saved schedule %v", r.schedule)
		}
		if _, err := NewKernel(r, []System{liquidsAs{version: 3}, ActionSystem{}}); err != nil {
			t.Fatal(err)
		}
		if want := []ScheduleEntry{{"liquids", 3, 5, 0}, {"actions", 2, 1, 0}}; !reflect.DeepEqual(r.schedule, want) {
			t.Fatalf("bound schedule %v, want %v", r.schedule, want)
		}
	})
}
