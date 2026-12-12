package world

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

// oakWalkDigest pins the island oak walk as it ran before the action machine:
// every draft, in order, and the creature's final transform. Only the system's
// name may change in this test.
const oakWalkDigest = "36190e8cd1ad6166790599553d30ec51108673be2cffad985f4643f810850a00"

// TestOakWalkEventsArePinned runs the walk under the action system alone
// and with liquids before actions (plan 5,
// W9): the island's water is at rest, so the liquids change nothing.
func TestOakWalkEventsArePinned(t *testing.T) {
	for _, systems := range [][]System{{ActionSystem{}}, {LiquidSystem{}, ActionSystem{}}} {
		t.Run(fmt.Sprint(len(systems), " systems"), func(t *testing.T) { oakWalkDigestOf(t, systems) })
	}
}

func oakWalkDigestOf(t *testing.T, systems []System) {
	s := islandState(t)
	cmd := readWorldJSON[[]contracts.ActionCommand](t, "../../scripts/examples/walk-to-oak.json")[0]
	digest := sha256.New()
	write := func(drafts []EventDraft) {
		for _, d := range drafts {
			b, err := json.Marshal(d, json.Deterministic(true))
			if err != nil {
				t.Fatal(err)
			}
			digest.Write(b)
		}
	}
	var out StepOutput
	if o := s.SubmitAction(cmd, &out); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("admission: %+v", o)
	}
	write(out.Events)
	step := scheduledSteps(t, s, systems...)
	for tick := 1; ; tick++ {
		if tick > 6000 {
			t.Fatal("oak walk did not end in 6,000 ticks")
		}
		write(step().Events)
		if o, _ := s.Commands.Outcome(cmd.CommandID); Terminal(o.Status) {
			break
		}
	}
	b, err := json.Marshal(s.Entity(cmd.CreatureID).Transform, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	digest.Write(b)
	// Drafts carry no ticks, so pin the walk's timing beside the digest.
	if o, _ := s.Commands.Outcome(cmd.CommandID); o.Status != contracts.ActionStatusCompleted ||
		o.StartedTick == nil || *o.StartedTick != 1 || o.EndedTick == nil || *o.EndedTick != 109 {
		t.Fatalf("oak walk outcome %+v; want completed, started 1, ended 109", o)
	}
	if got := hex.EncodeToString(digest.Sum(nil)); got != oakWalkDigest {
		t.Fatalf("oak walk digest %s, pinned %s", got, oakWalkDigest)
	}
}

func oakWalk(t testing.TB) contracts.ActionCommand {
	t.Helper()
	return readWorldJSON[[]contracts.ActionCommand](t, "../../scripts/examples/walk-to-oak.json")[0]
}

// midOakWalk returns the island ten ticks into the oak walk.
func midOakWalk(t testing.TB) (*State, contracts.ActionCommand) {
	t.Helper()
	s := islandState(t)
	walk := oakWalk(t)
	if o := s.SubmitAction(walk, &StepOutput{}); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("admission: %+v", o)
	}
	for range 10 {
		stepActions(t, s)
	}
	return s, walk
}

// checkpointFields splits a checkpoint into raw members, so a test can remove
// or graft one without decoding numbers.
func checkpointFields(t testing.TB, s *State) map[string]jsontext.Value {
	t.Helper()
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(raw, s.bundle); err != nil {
		t.Fatalf("unedited checkpoint: %v", err)
	}
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func restoreFields(t testing.TB, fields map[string]jsontext.Value, bundle *Bundle) error {
	t.Helper()
	raw, err := json.Marshal(fields, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	_, err = RestoreCheckpoint(raw, bundle)
	return err
}

func TestRestoreRejectsVersion5Checkpoint(t *testing.T) {
	s, _ := midOakWalk(t)
	for _, tc := range []struct {
		name string
		edit func(map[string]jsontext.Value)
	}{
		{"version patched", func(cp map[string]jsontext.Value) { cp["version"] = jsontext.Value("5") }},
		{"format 5 members", func(cp map[string]jsontext.Value) {
			cp["version"], cp["moves"] = jsontext.Value("5"), cp["actions"]
			delete(cp, "actions")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cp := checkpointFields(t, s)
			tc.edit(cp)
			if err := restoreFields(t, cp, s.bundle); err == nil || !strings.Contains(err.Error(), "version 5") {
				t.Fatalf("version 5 checkpoint: %v", err)
			}
		})
	}
}

func TestRestoreRequiresOneCursorPerPendingCommand(t *testing.T) {
	s, walk := midOakWalk(t)
	mid := checkpointFields(t, s)
	cursors, ok := mid["actions"]
	if !ok {
		t.Fatal("mid-walk checkpoint carries no action cursors")
	}
	delete(mid, "actions")
	if err := restoreFields(t, mid, s.bundle); err == nil || !strings.Contains(err.Error(), "has no action cursor") {
		t.Fatalf("pending walk without its cursor: %v", err)
	}
	for o, _ := s.Commands.Outcome(walk.CommandID); !Terminal(o.Status); o, _ = s.Commands.Outcome(walk.CommandID) {
		stepActions(t, s)
	}
	done := checkpointFields(t, s)
	if _, ok := done["actions"]; ok {
		t.Fatal("finished walk left a cursor")
	}
	done["actions"] = cursors
	if err := restoreFields(t, done, s.bundle); err == nil || !strings.Contains(err.Error(), "has an action cursor") {
		t.Fatalf("cursor for a completed walk: %v", err)
	}
}

func TestUnimplementedKindsAreNotPermitted(t *testing.T) {
	s := islandState(t)
	for _, tc := range []struct {
		id     contracts.CommandID
		action contracts.ActionParams
	}{
		{"cmd_eat00001", contracts.ActionParams{EatParams: &contracts.EatParams{ItemType: ptr(contracts.Slug("food.apple"))}}},
		{"cmd_wait0001", contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 1000}}},
		{"cmd_place001", contracts.ActionParams{PlaceParams: &contracts.PlaceParams{ItemType: "block.plank", Cell: contracts.BlockPos{X: 257, Y: 20, Z: 261}}}},
	} {
		kind := contracts.ActionKind(tc.action.Kind())
		t.Run(string(kind), func(t *testing.T) {
			defined := false
			for _, def := range s.bundle.manifest.Actions {
				defined = defined || def.Kind == kind
			}
			if !defined {
				t.Fatalf("the island defines no %s action", kind)
			}
			c := cmd(string(tc.id), 0, 10)
			c.Action = tc.action
			if _, err := contracts.Encode(c); err != nil {
				t.Fatal(err)
			}
			var out StepOutput
			requireOutcome(t, s.SubmitAction(c, &out), contracts.ActionStatusRejected, contracts.ActionReasonCodeNotPermitted)
			if got := statuses(out); len(got) != 1 || got[0] != contracts.ActionStatusRejected || s.Entity(c.CreatureID).Activity != nil {
				t.Fatalf("rejection drafts %v", got)
			}
		})
	}
}

// Runtime.change stages a tick on a clone, so a clone must own the walk cursor.
func TestCloneOwnsActiveWalk(t *testing.T) {
	s, _ := midOakWalk(t)
	before := hash(t, s)
	copy := s.Clone()
	for range 5 {
		stepActions(t, copy)
	}
	if hash(t, s) != before {
		t.Fatal("stepping a clone moved the original's walk")
	}
	stepActions(t, s)
	if hash(t, s) == before {
		t.Fatal("the original's walk did not advance")
	}
}
