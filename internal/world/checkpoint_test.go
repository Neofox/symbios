package world

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"symbios/generated/go/contracts"
)

// The checkpoint pins the kernel's schedule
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

// Use a small world to exercise checkpoint metadata independently of terrain.
func boundWorld(t *testing.T) *State {
	t.Helper()
	s := navFloor(t, 16)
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

func TestCheckpointCarriesScheduleProtocolAndCursor(t *testing.T) {
	s := boundWorld(t)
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
	if head.Version != CheckpointVersion || CheckpointVersion != 14 || head.Protocol != string(contracts.CurrentProtocolVersion) || head.EventCursor != 42 {
		t.Fatalf("version %d (const %d), protocol %q, eventCursor %d", head.Version, CheckpointVersion, head.Protocol, head.EventCursor)
	}
	wantJSON := []map[string]any{
		{"name": "liquids", "version": 8.0, "cadence": 5.0, "phase": 0.0},
		{"name": "actions", "version": 5.0, "cadence": 1.0, "phase": 0.0},
	}
	if !reflect.DeepEqual(head.Schedule, wantJSON) {
		t.Fatalf("saved schedule %v, want %v", head.Schedule, wantJSON)
	}
	r, err := RestoreCheckpoint(b, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := r.schedule, []ScheduleEntry{{"liquids", 8, 5, 0}, {"actions", 5, 1, 0}}; !reflect.DeepEqual(got, want) {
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

// Concurrent lab viewers may resume the very first checkpoint on one bundle.
// Run with -race to catch writes to state shared across those sessions.
func TestCheckpointRestoreSharesImmutableBundle(t *testing.T) {
	s := boundWorld(t)
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	var viewers sync.WaitGroup
	for range 2 {
		viewers.Go(func() {
			if _, err := RestoreCheckpoint(b, s.bundle); err != nil {
				t.Error(err)
			}
		})
	}
	viewers.Wait()
}

func TestCheckpointRequiresEnvelope(t *testing.T) {
	// This initial state deliberately has zero-valued counters and empty
	// lists. Losing any of them must not silently restore as a valid zero.
	s := boundWorld(t)
	cp := checkpointFields(t, s)
	for _, key := range []string{
		"version", "protocol", "bundle", "blocks", "worldId", "seed", "tick", "clock", "rng",
		"nextEntity", "entities", "commands", "liquids", "weather", "plants", "fields",
		"inputs", "nextBody", "schedule", "eventCursor",
	} {
		saved := cp[key]
		delete(cp, key)
		if err := restoreFields(t, cp, s.bundle); err == nil {
			t.Errorf("restored without %s", key)
		}
		cp[key] = jsontext.Value("null")
		if err := restoreFields(t, cp, s.bundle); err == nil {
			t.Errorf("restored with null %s", key)
		}
		cp[key] = saved
	}
	var clock map[string]jsontext.Value
	if err := json.Unmarshal(cp["clock"], &clock); err != nil {
		t.Fatal(err)
	}
	delete(clock, "startTimeOfDay")
	raw, err := json.Marshal(clock)
	if err != nil {
		t.Fatal(err)
	}
	cp["clock"] = raw
	if err := restoreFields(t, cp, s.bundle); err == nil {
		t.Error("restored without clock.startTimeOfDay")
	}
}

func TestCheckpointTickFitsSimMillis(t *testing.T) {
	s := boundWorld(t)
	cp := checkpointFields(t, s)
	last := (1<<53 - 1) / s.StepMillis
	cp["tick"] = jsontext.Value(strconv.FormatInt(last, 10))
	if err := restoreFields(t, cp, s.bundle); err != nil {
		t.Fatalf("last representable simulated time: %v", err)
	}
	for _, tick := range []int64{-1, last + 1, 1<<63 - 1} {
		cp["tick"] = jsontext.Value(strconv.FormatInt(tick, 10))
		if err := restoreFields(t, cp, s.bundle); err == nil {
			t.Errorf("restored invalid tick %d", tick)
		}
	}
}

func TestRestoreRejectsPreviousCheckpoints(t *testing.T) {
	s := boundWorld(t)
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for _, old := range []int{8, 9, 10, 11, 12, 13} {
		_, err = RestoreCheckpoint(patchCheckpoint(t, b, "version", old), s.bundle)
		if err == nil {
			t.Fatalf("a version %d checkpoint restored", old)
		}
		for _, w := range []string{"version " + strconv.Itoa(old), "version 14"} {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("error %q does not name %s", err, w)
			}
		}
	}
}

func TestRestoreRejectsOtherProtocol(t *testing.T) {
	s := boundWorld(t)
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
	saved := boundWorld(t)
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
		{"rounded depth", liquidsAs{version: 4}, "version 4"},
		{"buried bed routing", liquidsAs{version: 5}, "version 5"},
		{"separate spill allowances", liquidsAs{version: 6}, "version 6"},
		{"merged spill counts internal transfers", liquidsAs{version: 7}, "version 7"},
		{"phase", liquidsAs{version: 8, phase: 1}, "phase 1"},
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
			if want := []ScheduleEntry{{"liquids", 8, 5, 0}, {"actions", 5, 1, 0}}; !reflect.DeepEqual(r.schedule, want) {
				t.Errorf("a refused kernel rewrote the schedule: %v", r.schedule)
			}
		})
	}
	for i, version := range []uint32{3, 4} {
		prior := slices.Clone(saved.schedule)
		prior[i].Version = version
		name := prior[i].Name
		t.Run("prior "+name+" law", func(t *testing.T) {
			r := restore(patchCheckpoint(t, b, "schedule", prior))
			_, err := NewKernel(r, []System{LiquidSystem{}, ActionSystem{}})
			if !errors.Is(err, ErrScheduleChanged) || !strings.Contains(err.Error(), name) || !reflect.DeepEqual(r.schedule, prior) {
				t.Fatalf("prior %s schedule %v, error %v", name, r.schedule, err)
			}
		})
	}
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
		unbound, err := navFloor(t, 16).MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		r := restore(unbound)
		if len(r.schedule) != 0 {
			t.Fatalf("an unbound state saved schedule %v", r.schedule)
		}
		if _, err := NewKernel(r, []System{LiquidSystem{}, ActionSystem{}}); !errors.Is(err, ErrScheduleChanged) {
			t.Fatalf("bound a different kernel over an empty saved schedule: %v", err)
		}
		if _, err := NewKernel(r, nil); err != nil {
			t.Fatal(err)
		}
	})
}

func TestW5DigCheckpoint(t *testing.T) {
	s := workWorld(t)
	bindTestKernel(t, s, ActionSystem{})
	dig := workCommand(s, "cmd_dig000005", digAction(9, 2, 7))
	build := workCommand(s, "cmd_build0005", buildAction("block.stone", 13, 3, 7))
	build.CreatureID = "ent_000002"
	setItems(t, s, build.CreatureID, stack("block.stone", 1))
	for _, cmd := range []contracts.ActionCommand{dig, build} {
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), contracts.ActionStatusAccepted, "")
	}
	fields := checkpointFields(t, s)
	original := fields["actions"]
	for _, tc := range []struct {
		name       string
		cursor     int
		key, value string
	}{
		{"missing", 0, "digMaterial", ""},
		{"null", 0, "digMaterial", "null"},
		{"non-diggable", 0, "digMaterial", "1"},
		{"out of range", 0, "digMaterial", "65535"},
		{"wrong cost", 0, "digMaterial", "9"},
		{"shortened", 0, "doneAt", "59"},
		{"non-dig", 1, "digMaterial", "13"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cursors []map[string]jsontext.Value
			if err := json.Unmarshal(original, &cursors); err != nil {
				t.Fatal(err)
			}
			cur := cursors[tc.cursor]
			if tc.value == "" {
				delete(cur, tc.key)
			} else {
				cur[tc.key] = jsontext.Value(tc.value)
			}
			raw, err := json.Marshal(cursors)
			if err != nil {
				t.Fatal(err)
			}
			fields["actions"] = raw
			if err := restoreFields(t, fields, s.bundle); err == nil {
				t.Fatal("restored corrupt dig cursor")
			}
		})
	}
	// Changing just the pin on a fork changes its hash. The old target
	// need not still match, but even an equal-cost replacement fails.
	before := hash(t, s)
	fork := s.Clone()
	if pin := fork.actions[0].DigMaterial; pin == nil || *pin != 13 {
		t.Fatalf("stone dig has no correct pin: %s", original)
	}
	*fork.actions[0].DigMaterial = 14 // rock and stone both take 60 ticks
	if hash(t, s) != before || hash(t, fork) == before {
		t.Fatal("dig pin shared or missing from state hash")
	}
	stale := requireRestores(t, fork, "stale target before start")
	stepActions(t, stale)
	requireOutcome(t, outcomeOf(t, stale, dig.CommandID), contracts.ActionStatusFailed, contracts.ActionReasonCodePreconditionFailed)
}

func TestRestoreGatherDuration(t *testing.T) {
	const plant = "scn_000001"
	const entity = "ent_000030"
	reject := func(t *testing.T, s *State, what string) {
		t.Helper()
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(raw, s.bundle); err == nil || !strings.Contains(err.Error(), "gather") {
			t.Errorf("%s: expected gather refusal, got %v", what, err)
		}
	}

	node := logNode(entity, 0)
	node.Resource.Quantity = 1
	nodes := nodeWorld(t, 100, node, workCreature("ent_000001", 8, 8))
	for _, tc := range []struct {
		name       string
		s          *State
		action     contracts.ActionParams
		wrongTicks contracts.Tick
		wrongItem  *contracts.Slug
	}{
		{"named plant", gatherTree(t), gatherEntity(entity, "food.nut", 1), 7, nil},                                 // sap time, then ambiguous selection
		{"adopted plant", harvestWorld(t), pickProduct(plant, "material.sap"), 6, new(contracts.Slug("block.log"))}, // clear only
		{"static prop", workWorld(t), gatherAction("scn_000002"), 4, new(contracts.Slug("food.nut"))},
		{"resource node", nodes, gatherEntity(entity, "", 0), 7, new(contracts.Slug("block.ore"))}, // other supply
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.s
			stepActions(t, s) // nonzero admission tick
			cmd := workCommand(s, "cmd_gathercost", tc.action)
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
			stepActions(t, s)
			r := requireRestores(t, s, "running gather")
			r.actions[0].DoneAt = r.actions[0].AcceptedAt + tc.wrongTicks
			reject(t, r, "wrong duration")
			s.Commands.mut(cmd.CommandID).Command.Action.GatherParams.ItemType = tc.wrongItem
			reject(t, s, "impossible selection")
		})
	}

	for _, tc := range []struct {
		name   string
		stage  contracts.GrowthStage
		reason contracts.ActionReasonCode
	}{
		{"expired fruit", "mature", "depleted"},
		{"withered", "withered", "depleted"},
		{"cleared", "", "already_cleared"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := harvestWorld(t)
			bindTestKernel(t, s, ActionSystem{})
			cmd := workCommand(s, "cmd_stalefruit", pickProduct(plant, "food.nut"))
			requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
			if tc.stage == "" {
				requireSoilStep(t, s.clearPlant(plant))
			} else {
				p := &s.plants.Records[0]
				if tc.stage == "withered" {
					p.AgeMS = s.bundle.species[p.Species].MaxAgeMs - 1
				} else {
					p.ProgressPermille = 1000
				}
				requireSoilStep(t, s.vegetationStep(&StepOutput{}))
				if got := s.plants.Records[0].Stage; got != tc.stage {
					t.Fatalf("crop stage %s, want %s", got, tc.stage)
				}
			}
			r := requireRestores(t, s, tc.name)
			stepActions(t, r)
			requireOutcome(t, outcomeOf(t, r, cmd.CommandID), "failed", tc.reason)
			if len(items(r, cmd.CreatureID)) != 0 || r.plants.pools != s.plants.pools || r.plants.plantFlows != s.plants.plantFlows {
				t.Fatal("stale gather moved stock")
			}
			s.actions[0].DoneAt++
			if tc.stage == "" {
				requireRestores(t, s, "unresolved owner within the action maximum")
			} else {
				reject(t, s, "wrong duration after stock loss")
			}
		})
	}
}
