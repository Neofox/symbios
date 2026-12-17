package world

import (
	"bytes"
	"encoding/binary"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world/ckpttest"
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
	parts := ckpttest.Read(t, b)
	raw, err := json.Marshal(value, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	parts[member] = raw
	return parts.Frame(t)
}

// Typed mutations keep the two binary sections intact.
func fixtureCheckpoint(t *testing.T, raw []byte) checkpoint {
	t.Helper()
	h, sections, err := decodeEnvelope(raw)
	if err != nil {
		t.Fatal(err)
	}
	cp := checkpoint{checkpointHeader: h}
	for _, part := range cp.jsonSections() {
		if err := json.Unmarshal(sections[part.tag], part.value); err != nil {
			t.Fatal(err)
		}
	}
	return cp
}

func frameCheckpoint(t *testing.T, raw []byte, cp *checkpoint) []byte {
	t.Helper()
	parts := ckpttest.Read(t, raw)
	h, err := json.Marshal(cp.checkpointHeader)
	if err != nil {
		t.Fatal(err)
	}
	var header ckpttest.Parts
	if err := json.Unmarshal(h, &header); err != nil {
		t.Fatal(err)
	}
	for key, value := range header {
		parts[key] = value
	}
	for _, part := range cp.jsonSections() {
		body, err := json.Marshal(part.value)
		if err != nil {
			t.Fatal(err)
		}
		parts[sectionNames[part.tag]] = body
	}
	return parts.Frame(t)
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
	head, _, err := decodeEnvelope(b)
	if err != nil {
		t.Fatal(err)
	}
	var schedule []map[string]any
	if err := json.Unmarshal(ckpttest.Read(t, b)["schedule"], &schedule); err != nil {
		t.Fatal(err)
	}
	if head.Version != CheckpointVersion || CheckpointVersion != 18 || head.Protocol != contracts.CurrentProtocolVersion || head.EventCursor != 42 {
		t.Fatalf("version %d (const %d), protocol %q, eventCursor %d", head.Version, CheckpointVersion, head.Protocol, head.EventCursor)
	}
	wantJSON := []map[string]any{
		{"name": "liquids", "version": 9.0, "cadence": 5.0, "phase": 0.0},
		{"name": "actions", "version": 8.0, "cadence": 1.0, "phase": 0.0},
	}
	if !reflect.DeepEqual(schedule, wantJSON) {
		t.Fatalf("saved schedule %v, want %v", schedule, wantJSON)
	}
	r, err := RestoreCheckpoint(b, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := r.schedule, []ScheduleEntry{{"liquids", 9, 5, 0}, {"actions", 8, 1, 0}}; !reflect.DeepEqual(got, want) {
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
		"nextEntity", "entities", "commands", "actions", "scenery", "resourceCarries", "liquids", "weather", "plants", "fields",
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
	for _, old := range []int{8, 9, 10, 11, 12, 13, 14, 15, 16, 17} {
		_, err = RestoreCheckpoint(patchCheckpoint(t, b, "version", old), s.bundle)
		if err == nil {
			t.Fatalf("a version %d checkpoint restored", old)
		}
		for _, w := range []string{"version " + strconv.Itoa(old), "version 18"} {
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
		{"open water all winter", liquidsAs{version: 8}, "version 8"},
		{"phase", liquidsAs{version: 9, phase: 1}, "phase 1"},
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
			if want := []ScheduleEntry{{"liquids", 9, 5, 0}, {"actions", 8, 1, 0}}; !reflect.DeepEqual(r.schedule, want) {
				t.Errorf("a refused kernel rewrote the schedule: %v", r.schedule)
			}
		})
	}
	for i, version := range []uint32{3, 5} {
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
		if _, err := RestoreCheckpoint(raw, s.bundle); err == nil || !strings.Contains(err.Error(), "invalid gather duration for ") {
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
			reject(t, s, "wrong duration after stock or owner loss")
		})
	}
}

// The reference hashes include the format 3 world fingerprint (the island's
// state is otherwise unchanged by it: with the fingerprint left out they match
// the previous pins) and the format 18 water ledgers and snow
// members, even when all carried counters and snow are zero. With those
// members left out, rain law 3 gave the format 17 hashes exactly. Check
// the persisted values separately, ignoring ownership tokens, derived
// geometry and transient work.
func TestCheckpoint18Island(t *testing.T) {
	s := islandState(t)
	k, err := NewKernel(s, productionTestSystems())
	if err != nil {
		t.Fatal(err)
	}
	var q testSeq
	for _, tc := range []struct {
		tick contracts.Tick
		hash string
	}{
		{0, "7155992318f1e2eb82ec74ae44f532c3f042a7a2dfd62688fa7dae996b13f0bc"},
		{3001, "3984f86e58ba8908453fea2b4c803e13561c32e4e03a5fadfe3cfe62324e25b0"},
		{12000, "05232b3b66af82532e43b896f1f03fc2621725f1f956bc778de04dc9ffefa116"},
		// The largest checkpoint of the first simulated day under format 16.
		{51000, "c9c416a0acab516f6aabbffdd7933b4bf649dce005ab3d121df4a7109838b4c6"},
	} {
		for s.Tick < tc.tick {
			out, err := k.Step(s)
			if err != nil {
				t.Fatal(err)
			}
			q.commit(t, s, out)
			s.SetDurableCursor(contracts.EventCursor(q.last))
		}
		if got := mustHash(t, s); got != tc.hash {
			t.Fatalf("tick %d: hash %s, want %s", tc.tick, got, tc.hash)
		}
		b, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		// The timing gate runs on the target Mac, without race instrumentation
		// or competition from parallel CI suites.
		if os.Getenv("SYMBIOS_CHECKPOINT_TIMING") == "1" {
			var times [5]time.Duration
			for i := range times {
				start := time.Now()
				raw, err := s.MarshalCheckpoint()
				times[i] = time.Since(start)
				if err != nil || !bytes.Equal(raw, b) {
					t.Fatalf("unstable checkpoint: %v", err)
				}
			}
			slices.Sort(times[:])
			t.Logf("tick %d: marshal median %v", s.Tick, times[2])
			if times[2] > 10*time.Millisecond {
				t.Errorf("tick %d: marshal median exceeds 10ms", s.Tick)
			}
		}
		h, sections, err := decodeEnvelopeForBundle(b, s.bundle)
		if err != nil || h.Version != 18 {
			t.Fatalf("expected format 18: %v", err)
		}
		header, err := json.Marshal(h)
		if err != nil {
			t.Fatal(err)
		}
		raw := len(envelopeMagic) + len(binary.AppendUvarint(nil, uint64(h.Version))) + len(binary.AppendUvarint(nil, uint64(len(header)))) + len(header) + crc32.Size
		for _, body := range sections {
			raw += 1 + len(binary.AppendUvarint(nil, uint64(len(body)))) + len(body)
		}
		t.Logf("tick %d: hash %s, raw %d, stored %d", s.Tick, tc.hash, raw, len(b))
		if raw > 1_000_000 || len(b) > 150_000 {
			t.Errorf("tick %d: checkpoint exceeds size ceiling", s.Tick)
		}
		r, err := RestoreCheckpoint(b, s.bundle)
		if err != nil {
			t.Fatal(err)
		}
		if mustHash(t, r) != tc.hash || !reflect.DeepEqual(persisted(t, s.savedFields()), persisted(t, r.savedFields())) ||
			!reflect.DeepEqual(persisted(t, s.plants), persisted(t, r.plants)) {
			t.Fatalf("tick %d: restored state differs", s.Tick)
		}
	}
}

// Project through the independent JSON shape that defines the hash. Preserve
// integer precision even for the 64-bit counters and PCG streams.
func persisted[T any](t *testing.T, value *T) *T {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var record T
	if err := json.Unmarshal(b, &record); err != nil {
		t.Fatal(err)
	}
	return &record
}

func TestCheckpoint18PartialActive(t *testing.T) {
	s := boundWorld(t)
	if len(s.fields.Patches) < 10 {
		t.Fatal("need patches on both sides of a byte boundary")
	}
	s.fields.Active = nil
	for _, i := range []int{0, 7, 9} {
		s.fields.setActive(s.fields.Patches[i].Key, true)
	}
	r := requireRestores(t, s, "partial active set")
	if !slices.Equal(r.fields.Active, s.fields.Active) {
		t.Fatalf("restored active keys %v, want %v", r.fields.Active, s.fields.Active)
	}
}

// Replace the first numeric value in a one-owner fixture without going
// through the writer, including values that cannot be emitted canonically.
func replacePlantColumn(t *testing.T, raw []byte, column int, replacement []byte) []byte {
	t.Helper()
	parts := ckpttest.Read(t, raw)
	body := parts["plants"]
	cursor := new(bytes.Reader)
	cursor.Reset(body)
	next := func() uint64 {
		n, err := binary.ReadUvarint(cursor)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	text := func() {
		n := next()
		if n > uint64(cursor.Len()) {
			t.Fatal("truncated string")
		}
		cursor.Seek(int64(n), 1)
	}
	if next() != 1 {
		t.Fatal("expected one stem")
	}
	for range 5 {
		text()
	}
	for range next() {
		text()
		next()
	}
	for range column {
		next()
	}
	start := len(body) - cursor.Len()
	if next() != 0 {
		t.Fatal("expected a zero column")
	}
	parts["plants"] = slices.Replace(body, start, len(body)-cursor.Len(), replacement...)
	return parts.Frame(t)
}

// Fifteen one-bed patches after a real removal. The surviving inactive
// patches force a two-byte mask with a padding bit.
func TestCheckpoint18Corruption(t *testing.T) {
	m, cat := fieldTestInputs(t)
	m.Soil.GroundwaterInitialFillPermille = 0
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if x%4 == 0 && y == 1 && z%4 == 0 {
			return bt.Stone
		}
		return air
	}, nil)
	s.fields.setActive(s.fields.Patches[0].Key, true)
	s.fields.setActive(s.fields.Patches[9].Key, true)
	removed, survivor := s.fields.Patches[0].Key, s.fields.Patches[9].Key
	stampTerrain(t, s, cellWrite{C: Cell{0, 1, 0}, M: air})
	if len(s.fields.Patches) != 15 {
		t.Fatalf("expected 15 survivors, got %d", len(s.fields.Patches))
	}
	// The edit wakes adjacent patches as well as deleting one key.
	want := slices.Clone(s.fields.Active)
	if slices.Contains(want, removed) || !slices.Contains(want, survivor) || len(want) >= len(s.fields.Patches) {
		t.Fatalf("expected a sparse surviving active set, got %v", want)
	}
	r := requireRestores(t, s, "active set after patch deletion")
	if !slices.Equal(s.fields.Active, want) || !slices.Equal(r.fields.Active, want) {
		t.Fatalf("post-edit active keys %v, restored %v, want %v", s.fields.Active, r.fields.Active, want)
	}
	parts := checkpointFields(t, s)
	body := parts["fields"]
	// Count, one zone count per patch, geometry digest, partial marker,
	// mask size and mask.
	const digest = 1 + 15
	_, size := binary.Uvarint(body[digest:])
	mask := digest + size + 2
	beds := mask + 2
	firstColumn := beds + 3*15 // no balances, dry flats or evaporation
	if size <= 0 || body[0] != 15 || body[mask-2] != 0 || body[mask-1] != 2 || !bytes.Equal(body[beds:firstColumn+2], make([]byte, 3*15+2)) {
		t.Fatalf("unexpected fixture prefix: %x", body[:firstColumn+2])
	}
	for _, tc := range []struct {
		name     string
		at, drop int
		insert   []byte
		want     string
	}{
		{"patch count", 0, 1, []byte{17}, "patch count"},
		{"zone count", 1, 1, []byte{1}, "zone count"},
		{"active size", mask - 1, 1, []byte{1}, "active bitset"},
		{"active padding", mask + 1, 1, []byte{0x80}, "padding"},
		{"all requires marker", mask, 2, []byte{255, 127}, "all-active"},
		{"geometry digest", digest, size, binary.AppendUvarint(nil, 1), "field geometry"},
		{"bed count", beds, 1, []byte{2}, "bed count"},
		{"evaporation too long", beds + 2, 1, []byte{1, 2, 0}, "evaporation run"},
		{"zero evaporation run", beds + 2, 1, []byte{1, 0, 0}, "evaporation run"},
		{"overlong", firstColumn, 1, []byte{128, 0}, "varint"},
		{"trailing", len(body), 0, []byte{0}, "trailing bytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parts["fields"] = slices.Replace(slices.Clone(body), tc.at, tc.at+tc.drop, tc.insert...)
			if err := restoreFields(t, parts, s.bundle); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
	// One bed in the first patch. Its terrain has a single cell, so an
	// index delta of two runs past it. Each run is a length and a value.
	for _, tc := range []struct {
		name string
		runs []byte
		want string
	}{
		{"bed out of range", []byte{1, 4, 1, 0, 1, 0, 0}, "bed index 1 out of range"},
		{"zero run", []byte{0, 2, 1, 0, 1, 0, 0}, "invalid run"},
		{"routing flag", []byte{1, 2, 1, 4, 1, 0, 0}, "invalid bed 0"},
		{"repeated run", []byte{1, 2, 1, 0, 1, 0, 0, 0}, "invalid run"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := slices.Clone(body)
			b[beds] = 1
			parts["fields"] = slices.Insert(b, firstColumn, tc.runs...)
			if err := restoreFields(t, parts, s.bundle); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
	// The snow block follows the zone columns: a run of 15 zero counts and
	// four runs of 15 zero applied depths. One snow bed on the first patch
	// adds an index delta run, a melt remainder run and a zigzag amount.
	empty := []byte{15, 0, 15, 0, 15, 0, 15, 0, 15, 0}
	snowAt := bytes.LastIndex(body, empty)
	if snowAt < firstColumn || bytes.Count(body, empty) != 1 {
		t.Fatalf("snow block at %d, %d matches", snowAt, bytes.Count(body, empty))
	}
	oneBed := func(tail ...byte) []byte {
		return append([]byte{1, 2, 14, 0, 15, 0, 15, 0, 15, 0, 15, 0}, tail...)
	}
	for _, tc := range []struct {
		name  string
		block []byte
		want  string
	}{
		{"snow count above terrain", []byte{1, 4, 14, 0, 15, 0, 15, 0, 15, 0, 15, 0}, "invalid snow bed count 2"},
		{"snow index out of range", oneBed(1, 4, 1, 0, 2), "snow index 1 out of range"},
		{"zero snow", oneBed(1, 2, 1, 0, 0), "invalid field snow 0 in patch 0"},
		{"negative melt remainder", oneBed(1, 2, 1, 1, 2), "invalid field snow 0 in patch 0"},
		{"applied snow above depth", []byte{15, 0, 15, 2, 15, 0, 15, 0, 15, 0}, "invalid field snow offset in patch 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parts["fields"] = slices.Replace(slices.Clone(body), snowAt, snowAt+len(empty), tc.block...)
			if err := restoreFields(t, parts, s.bundle); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
	parts["fields"] = body
	plant := parts["plants"]
	for _, tc := range []struct {
		index int
		want  string
	}{{0, "plant count"}, {1, "seed cohort count"}, {2, "litter count"}} {
		parts["plants"] = slices.Replace(slices.Clone(plant), tc.index, tc.index+1, binary.AppendUvarint(nil, math.MaxUint64)...)
		if err := restoreFields(t, parts, s.bundle); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("got %v, want %q", err, tc.want)
		}
	}
}

func TestCheckpoint18CompleteColumns(t *testing.T) {
	m, cat := fieldTestInputs(t)
	s := liquidTestState(t, m, cat, func(x, y, z int) uint16 {
		if x == 1 && y == 1 && z == 1 {
			return bt.Dirt
		}
		return air
	}, nil)
	parts := checkpointFields(t, s)
	body := parts["fields"]
	// One patch, one zone, the geometry digest, all active, no per-bed
	// work. Advance past thirteen patch and five zone columns to the
	// infiltration remainder.
	_, size := binary.Uvarint(body[2:])
	if size <= 0 || !bytes.HasPrefix(body, []byte{1, 1}) || !bytes.Equal(body[2+size:6+size], []byte{1, 0, 0, 0}) {
		t.Fatalf("unexpected fixture: %x", body)
	}
	at := 6 + size
	for range 13 + 5 {
		_, n := binary.Uvarint(body[at:])
		if n <= 0 {
			t.Fatal("invalid fixture column")
		}
		at += n
	}
	if body[at] != 0 {
		t.Fatal("expected zero infiltration remainder")
	}
	for _, replacement := range [][]byte{nil, {128, 0}} {
		parts["fields"] = slices.Replace(slices.Clone(body), at, at+1, replacement...)
		if err := restoreFields(t, parts, s.bundle); err == nil || !strings.Contains(err.Error(), "fields") {
			t.Fatalf("omitted or overlong zero remainder: %v", err)
		}
	}
}

// A count that would fit the island still needs the bytes for each entry.
// These small fixtures must not reserve storage for the claimed population.
func TestCheckpoint18ShortRecords(t *testing.T) {
	s := rootWorld(t, 500, 0, rootID)
	for _, tc := range []struct {
		data []byte
		want string
	}{
		{binary.AppendUvarint(nil, 1024), "plant count"},
		{binary.AppendUvarint([]byte{0}, 1024), "seed cohort count"},
		{binary.AppendUvarint([]byte{0, 0}, 1024), "litter count"},
		{append([]byte{1, 165, 1}, make([]byte, 165)...), "string byte count"},
		{append([]byte{1, 0, 0, 0, 0, 0, 9}, make([]byte, 32)...), "product count"},
	} {
		if _, err := decodePlants(tc.data, s); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("got %v, want %s", err, tc.want)
		}
	}
	data, err := encodePlants(s.plants, s)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(data); i++ {
		if _, err := decodePlants(data[:i], s); err == nil {
			t.Fatalf("accepted plants truncated at byte %d", i)
		}
	}
	if _, err := decodePlants(append(data, 0), s); err == nil {
		t.Fatal("accepted trailing plants byte")
	}
}

// Lists are bounded while reading, before semantic validation. A contract
// object must also validate in its original shape, even in a nested list.
func TestCheckpoint18JSONSections(t *testing.T) {
	s := boundWorld(t)
	parts := checkpointFields(t, s)
	for _, tc := range []struct{ section, value, want string }{
		{"entities", `[{}]`, "validation"},
		{"entities", `[{"label":"` + strings.Repeat("a", 64<<10) + `"}]`, "contract exceeds"},
		{"liquids", `[{"dirty":null}]`, "expected checkpoint list"},
		{"liquids", `[{"splits":[{"groups":[{"visited":[[0]]}]}]}]`, "invalid checkpoint visited range"},
		{"commands", `[{"command":{}}]`, "validation"},
		{"commands", `[{}]`, "inconsistent"},
		{"liquids", `[{},{}]`, "list count"},
		{"scenery", `[{}]`, "list count"},
		{"liquids", `[{"dirty":[` + strings.Repeat("0,", 4096) + `0]}]`, "list count"},
	} {
		saved := parts[tc.section]
		parts[tc.section] = []byte(tc.value)
		if err := restoreFields(t, parts, s.bundle); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("corrupt %s: got %v, want %q", tc.section, err, tc.want)
		}
		parts[tc.section] = saved
	}
}

// Reframe malformed nested lists with a valid checksum. The count check
// must fire before the contract validator materializes the JSON tree.
func TestCheckpoint18NestedContractLimits(t *testing.T) {
	s := boundWorld(t)
	parts := checkpointFields(t, s)
	for _, tc := range []struct {
		name, section, format string
		limit                 int
	}{
		{"items", "entities", `[{"inventory":{"items":[%s]}}]`, 64},
		{"affordances", "entities", `[{"affordances":[%s]}]`, 12},
		{"eventSeqs", "commands", `[{"outcome":{"eventSeqs":[%s]}}]`, 16},
		{"falls", "blocks", `{"water":[{"falls":[%s]}]}`, 256},
		{"pending", "blocks", `{"water":[{"pending":[%s]}]}`, 64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved := parts[tc.section]
			defer func() { parts[tc.section] = saved }()
			parts[tc.section] = []byte(fmt.Sprintf(tc.format, strings.Repeat("{},", tc.limit)+"{}"))
			if err := restoreFields(t, parts, s.bundle); err == nil || !strings.Contains(err.Error(), "list count") || !strings.Contains(err.Error(), tc.name) {
				t.Fatalf("want early %s count rejection, got %.240v", tc.name, err)
			}
		})
	}
}

func TestCheckpoint18RequiresMoveFields(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	cmd := walkCommand("cmd_movefields", 2.5, 2.5)
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), contracts.ActionStatusAccepted, "")
	step := scheduledSteps(t, s, ActionSystem{})
	requireRestores(t, s, "accepted move with zero distances and empty route")
	step()
	outcome, _ := s.Commands.Outcome(cmd.CommandID)
	requireOutcome(t, outcome, contracts.ActionStatusRunning, "")
	parts := checkpointFields(t, s)
	original := parts["actions"]
	for _, path := range []string{
		"target", "waypoints", "travelled", "total",
		"target.position", "target.minX", "target.maxX", "target.minZ", "target.maxZ",
		"target.position.x", "target.position.y", "target.position.z",
	} {
		for _, damage := range []string{"missing", "null"} {
			t.Run(path+"/"+damage, func(t *testing.T) {
				var actions []map[string]any
				if err := json.Unmarshal(original, &actions); err != nil {
					t.Fatal(err)
				}
				record := actions[0]["move"].(map[string]any)
				keys := strings.Split(path, ".")
				for _, key := range keys[:len(keys)-1] {
					record = record[key].(map[string]any)
				}
				field := keys[len(keys)-1]
				if damage == "missing" {
					delete(record, field)
				} else {
					record[field] = nil
				}
				raw, err := json.Marshal(actions)
				if err != nil {
					t.Fatal(err)
				}
				parts["actions"] = raw
				if err := restoreFields(t, parts, s.bundle); err == nil || !strings.Contains(err.Error(), "actions") {
					t.Fatalf("expected rejection in the actions section, got %v", err)
				}
			})
		}
	}
}

func TestCheckpoint18WaypointContracts(t *testing.T) {
	s := walkingWorld(t, 10000, true)
	s.SubmitAction(walkCommand("cmd_damaged0", 2.5, 2.5), &StepOutput{})
	stepActions(t, s)
	parts := checkpointFields(t, s)
	var actions []map[string]jsontext.Value
	if err := json.Unmarshal(parts["actions"], &actions); err != nil {
		t.Fatal(err)
	}
	var move map[string]jsontext.Value
	if err := json.Unmarshal(actions[0]["move"], &move); err != nil {
		t.Fatal(err)
	}
	for _, point := range []string{`{}`, `{"x":0,"z":0}`, `{"x":null,"y":1,"z":0}`} {
		move["waypoints"] = []byte("[" + point + "]")
		var err error
		actions[0]["move"], err = json.Marshal(move)
		if err != nil {
			t.Fatal(err)
		}
		parts["actions"], err = json.Marshal(actions)
		if err != nil {
			t.Fatal(err)
		}
		if err := restoreFields(t, parts, s.bundle); err == nil || !strings.Contains(err.Error(), "waypoints") || !strings.Contains(err.Error(), "validation") {
			t.Errorf("waypoint %s bypassed contract validation: %v", point, err)
		}
	}
}

func TestCheckpoint18JSONBudget(t *testing.T) {
	s := boundWorld(t)
	// Small limits exercise the exact boundary without a 256 MiB fixture.
	// Both paths fit separately. The second section must share their cost.
	actions, err := json.Marshal([]activeAction{
		{Move: &activeMove{Waypoints: make([]contracts.Vec3, 2)}},
		{Move: &activeMove{Waypoints: make([]contracts.Vec3, 1)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	liquids := []byte(`[{"dirty":[1,2]}]`)
	total := 2*reflect.TypeFor[activeAction]().Size() + 3*reflect.TypeFor[contracts.Vec3]().Size() +
		reflect.TypeFor[savedLiquid]().Size() + 2*reflect.TypeFor[int64]().Size()
	for _, short := range []int{0, 1} {
		budget := newCheckpointJSONBudget(s.bundle)
		budget.left = int(total) - short
		if err := budget.check(tagActions, actions); err != nil {
			t.Fatal(err)
		}
		err := budget.check(tagLiquids, liquids)
		if short == 0 {
			if err != nil || budget.left != 0 {
				t.Fatalf("exact budget has %d left, err %v", budget.left, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "dirty exceeds shared list budget") {
			t.Fatalf("wanted shared budget rejection, got %v", err)
		}
	}

	// The writer must not emit an oversized nested list the reader refuses.
	s.actions = []activeAction{{Move: &activeMove{Waypoints: make([]contracts.Vec3, checkpointCells(s.bundle.start)+3)}}}
	if _, err := s.MarshalCheckpoint(); err == nil || !strings.Contains(err.Error(), "waypoints list count") {
		t.Fatalf("expected writer waypoint limit, got %v", err)
	}
}

// Activity is owned by a running command. An orphaned animation would
// block all later admissions as busy with no action left to clear it.
func TestW6WorkshopActivityOwner(t *testing.T) {
	s := stationCraftWorld(t)
	cmd := stationCommand(s, "cmd_fireload1", "ent_000001", "ent_kiln", "r.fire", "")
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	jobClockStep(t, s)()
	original := s.Entity(cmd.CreatureID)
	if original.Activity == nil {
		t.Fatal("no running load")
	}
	if _, err := NewState(s.bundle, s.Entities()); err == nil || !strings.Contains(err.Error(), "activity") {
		t.Errorf("cold start with an active load: %v", err)
	}
	another := copyEntity(*original)
	another.ID = "ent_third"
	fresh := stationCraftWorld(t)
	if err := fresh.Insert(another); err == nil || !strings.Contains(err.Error(), "activity") || fresh.Entity(another.ID) != nil {
		t.Errorf("inserted an active load: %v", err)
	}
	s = roundTrip(t, s)
	// Borrow another creature's valid running command and attachment.
	s.Entity("ent_000002").Activity = copyEntity(*s.Entity(cmd.CreatureID)).Activity
	rejectTimedSave(t, s)
}

func TestW6WorkshopReservations(t *testing.T) {
	s := stationCraftWorld(t)
	putWorkshopObject(t, s, "ent_another", "test.bench", Cell{11, 3, 15}, 0)
	a := stationCommand(s, "cmd_savedone", "ent_000001", "ent_bench", "recipe.station_test", "")
	b := stationCommand(s, "cmd_savedtwo", "ent_000002", "ent_another", "recipe.station_test", "")
	requireOutcome(t, s.SubmitAction(a, &StepOutput{}), "accepted", "")
	requireOutcome(t, s.SubmitAction(b, &StepOutput{}), "accepted", "")
	jobClockStep(t, s)()
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(raw, s.bundle); err != nil {
		t.Fatal(err)
	}
	cp := fixtureCheckpoint(t, raw)
	cp.Actions[0].DoneAt++
	if _, err := RestoreCheckpoint(frameCheckpoint(t, raw, &cp), s.bundle); err == nil || !strings.Contains(err.Error(), "invalid craft duration") {
		t.Fatal("cursor", err)
	}
	// Both running activities still agree with their commands. Only the
	// cross-actor reservation check should catch this mutation.
	cp = fixtureCheckpoint(t, raw)
	cp.Commands[1].Command.Action.CraftParams.StationEntityID = a.Action.CraftParams.StationEntityID
	cp.Entities[1].Activity.TargetEntityID = a.Action.CraftParams.StationEntityID
	if _, err := RestoreCheckpoint(frameCheckpoint(t, raw, &cp), s.bundle); err == nil || !strings.Contains(err.Error(), "duplicate reservation") {
		t.Fatal("station", err)
	}
}
