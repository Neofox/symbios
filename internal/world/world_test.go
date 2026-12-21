package world

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"runtime"
	"testing"

	"symbios/generated/go/contracts"
)

func loadIsland(t testing.TB) (contracts.WorldManifest, []contracts.Entity) {
	t.Helper()
	raw, err := os.ReadFile("../../worlds/island/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := contracts.Decode[contracts.WorldManifest](raw)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile("../../worlds/island/entities.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Entities []contracts.Entity `json:"entities"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return m, doc.Entities
}

// jitter exercises seeded movement, entity creation and event emission.
type jitter struct{}

func (jitter) Name() string       { return "test.jitter" }
func (jitter) Cadence(*State) int { return 1 }
func (jitter) Dirty(*State) []int { return nil }
func (jitter) Spec() SystemSpec {
	return SystemSpec{Version: 1, Reads: []Facet{FacetEntities, FacetRand}, Writes: []Facet{FacetEntities, FacetRand}, Emits: []string{"entity_created"}}
}

func (jitter) Step(s *State, out *StepOutput) {
	s.Each(func(e *contracts.Entity) {
		if e.Kind != contracts.EntityKindCreature {
			return
		}
		e.Transform.Position.X += (s.Rand.Float64() - 0.5) * 0.1
		e.Transform.Position.Z += (s.Rand.Float64() - 0.5) * 0.1
	})
	if !s.IsBioTick() {
		return
	}
	if s.Rand.IntN(10) == 0 {
		id := s.NewEntityID()
		_ = s.Insert(contracts.Entity{ID: id, Kind: contracts.EntityKindItem, AssetID: "prop.boulder_small",
			Transform: contracts.Transform{Position: contracts.Vec3{X: float64(s.Rand.IntN(20)), Y: 1, Z: float64(s.Rand.IntN(20))}}})
		out.Emit(EventDraft{SubjectIDs: []contracts.EntityID{id}, Payload: contracts.WorldEventPayload{EntityCreatedEvent: &contracts.EntityCreatedEvent{
			EntityID: id, Kind: contracts.EntityKindItem, AssetID: "prop.boulder_small"}}})
	}
}

type script map[contracts.Tick]contracts.ActionCommand

func run(t testing.TB, seed int64, ticks int, sc script) (*State, []EventDraft) {
	t.Helper()
	_, ents := loadIsland(t)
	b := *islandBundle(t)
	b.manifest.Seed = seed
	s, err := NewState(&b, ents)
	if err != nil {
		t.Fatal(err)
	}
	return continueRun(t, s, ticks, sc)
}

func continueRun(t testing.TB, s *State, ticks int, sc script) (*State, []EventDraft) {
	var events []EventDraft
	step := scheduledSteps(t, s, jitter{})
	for range ticks {
		out := step()
		events = append(events, out.Events...)
		if cmd, ok := sc[s.Tick]; ok {
			s.Commands.Submit(cmd, s.WorldID, s.Tick, nil)
		}
	}
	return s, events
}

func cmd(id string, observed, expires contracts.Tick) contracts.ActionCommand {
	return contracts.ActionCommand{
		CommandID: contracts.CommandID(id), WorldID: "wld_island", CreatureID: "ent_000001", Issuer: contracts.CommandIssuerTestScript,
		ObservedTick: observed, ExpiresAtTick: expires,
		Action: contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 1000}},
	}
}

// cloneSink keeps a measured clone alive, so it is allocated.
var cloneSink *State

// bytesPerOp is the bytes f allocates per call over n calls, after one call
// to warm up: an allocation bound measured over a fixed count, rather than
// testing.Benchmark's second of runs inside a unit test (T3 M10).
func bytesPerOp(n int, f func()) uint64 {
	f()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range n {
		f()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / uint64(n)
}

func hash(t testing.TB, s *State) string {
	t.Helper()
	h, err := s.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func eventsJSON(t testing.TB, ev []EventDraft) string {
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDeterminismSameSeedSameHistory(t *testing.T) {
	sc := script{50: cmd("cmd_aaaaaaaa01", 49, 100), 500: cmd("cmd_aaaaaaaa02", 400, 450)}
	a, evA := run(t, 42, 5000, sc)
	b, evB := run(t, 42, 5000, sc)
	if hash(t, a) != hash(t, b) {
		t.Fatal("same seed and script produced different state")
	}
	if eventsJSON(t, evA) != eventsJSON(t, evB) {
		t.Fatal("same seed and script produced different event history")
	}
	if len(evA) == 0 {
		t.Fatal("harness produced no events; test system is not exercising the RNG")
	}
	c, _ := run(t, 43, 5000, sc)
	if hash(t, a) == hash(t, c) {
		t.Fatal("different seeds produced identical state")
	}
}

func TestCheckpointRestoreContinuesIdentically(t *testing.T) {
	sc := script{700: cmd("cmd_bbbbbbbb01", 690, 900)}
	s, _ := run(t, 7, 600, sc)
	cp, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	straight, evStraight := continueRun(t, s, 600, sc)
	restored, err := RestoreCheckpoint(cp, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	resumed, evResumed := continueRun(t, restored, 600, sc)
	if hash(t, straight) != hash(t, resumed) {
		t.Fatal("restored checkpoint diverged (RNG, entities or commands not fully captured)")
	}
	if eventsJSON(t, evStraight) != eventsJSON(t, evResumed) {
		t.Fatal("restored checkpoint produced different events")
	}
}

func TestEntityIDsAreDeterministicAndOrdered(t *testing.T) {
	_, ents := loadIsland(t)
	s, err := NewState(islandBundle(t), ents)
	if err != nil {
		t.Fatal(err)
	}
	id := s.NewEntityID()
	if id != "ent_000002" {
		t.Fatalf("first generated id = %s", id)
	}
	var prev contracts.EntityID
	s.Each(func(e *contracts.Entity) {
		if e.ID <= prev {
			t.Fatalf("iteration not ascending: %s after %s", e.ID, prev)
		}
		prev = e.ID
	})
	if err := s.Insert(ents[0]); err == nil {
		t.Fatal("duplicate insert accepted")
	}
}

func TestCommandIdempotencyAndLifecycle(t *testing.T) {
	b := NewCommandBook(100)
	c := cmd("cmd_cccccccc01", 10, 20)
	first := b.Submit(c, "wld_island", 12, nil)
	if first.Status != contracts.ActionStatusAccepted || first.Replayed {
		t.Fatalf("first submit: %+v", first)
	}
	if _, err := b.Transition(c.CommandID, contracts.ActionStatusRunning, 13, nil, 0); err != nil {
		t.Fatal(err)
	}
	b.RecordEvent(c.CommandID, 7)
	dup := b.Submit(c, "wld_island", 14, func(contracts.ActionCommand) (contracts.ActionReasonCode, bool) {
		t.Fatal("validator must not run for duplicates")
		return "", false
	})
	if !dup.Replayed || dup.Status != contracts.ActionStatusRunning || len(dup.EventSeqs) != 1 {
		t.Fatalf("duplicate must replay current outcome without side effects: %+v", dup)
	}
	if _, err := b.Transition(c.CommandID, contracts.ActionStatusAccepted, 15, nil, 0); err == nil {
		t.Fatal("running -> accepted must be illegal")
	}
	if _, err := b.Transition(c.CommandID, contracts.ActionStatusFailed, 15, nil, 0.5); err == nil {
		t.Fatal("failed without reason must be refused")
	}
	done, err := b.Transition(c.CommandID, contracts.ActionStatusCompleted, 16, nil, 0.9)
	if err != nil || done.Progress != 1 || done.EndedTick == nil || *done.EndedTick != 16 {
		t.Fatalf("completion: %+v %v", done, err)
	}
	if _, err := b.Transition(c.CommandID, contracts.ActionStatusCancelled, 17, ptr(contracts.ActionReasonCodeInterrupted), 1); err == nil {
		t.Fatal("terminal states must not transition")
	}
	b.Prune(16 + 101)
	if _, ok := b.Outcome(c.CommandID); ok {
		t.Fatal("terminal record past retention should be pruned")
	}
}

func TestCommandRejections(t *testing.T) {
	cases := []struct {
		name   string
		cmd    contracts.ActionCommand
		world  contracts.WorldID
		now    contracts.Tick
		valid  Validator
		reason contracts.ActionReasonCode
	}{
		{"expired", cmd("cmd_dddddddd01", 1, 5), "wld_island", 6, nil, contracts.ActionReasonCodeExpired},
		{"future observation", cmd("cmd_dddddddd02", 9, 50), "wld_island", 8, nil, contracts.ActionReasonCodeStaleObservation},
		{"wrong world", cmd("cmd_dddddddd03", 1, 50), "wld_other", 2, nil, contracts.ActionReasonCodeInvalidParams},
		{"precondition", cmd("cmd_dddddddd04", 1, 50), "wld_island", 2,
			func(contracts.ActionCommand) (contracts.ActionReasonCode, bool) {
				return contracts.ActionReasonCodeBusy, false
			},
			contracts.ActionReasonCodeBusy},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := NewCommandBook(100)
			out := b.Submit(tc.cmd, tc.world, tc.now, tc.valid)
			if out.Status != contracts.ActionStatusRejected || out.ReasonCode == nil || *out.ReasonCode != tc.reason {
				t.Fatalf("got %+v", out)
			}
			again := b.Submit(tc.cmd, tc.world, tc.now+1, nil)
			if !again.Replayed || again.Status != contracts.ActionStatusRejected {
				t.Fatalf("retried rejected command must replay the rejection: %+v", again)
			}
		})
	}
}

func TestLifecycleTable(t *testing.T) {
	all := contracts.ActionStatusValues
	allowed := map[string]bool{
		"requested>accepted": true, "requested>rejected": true,
		"accepted>running": true, "accepted>cancelled": true, "accepted>failed": true,
		"running>completed": true, "running>failed": true, "running>cancelled": true,
	}
	for _, from := range all {
		for _, to := range all {
			key := fmt.Sprintf("%s>%s", from, to)
			if CanTransition(from, to) != allowed[key] {
				t.Errorf("%s: got %v", key, CanTransition(from, to))
			}
		}
	}
}

func ptr[T any](v T) *T { return &v }
