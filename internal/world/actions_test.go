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
	"symbios/internal/world/ckpttest"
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
func checkpointFields(t testing.TB, s *State) ckpttest.Parts {
	t.Helper()
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(raw, s.bundle); err != nil {
		t.Fatalf("unedited checkpoint: %v", err)
	}
	return ckpttest.Read(t, raw)
}

func restoreFields(t testing.TB, fields ckpttest.Parts, bundle *Bundle) error {
	t.Helper()
	_, err := RestoreCheckpoint(fields.Frame(t), bundle)
	return err
}

func TestRestoreRejectsVersion5Checkpoint(t *testing.T) {
	s, _ := midOakWalk(t)
	for _, tc := range []struct {
		name string
		edit func(map[string]jsontext.Value)
	}{
		{"version patched", func(cp map[string]jsontext.Value) { cp["version"] = jsontext.Value("5") }},
		{"version before missing actions", func(cp map[string]jsontext.Value) {
			cp["version"] = jsontext.Value("5")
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
	mid["actions"] = jsontext.Value("[]")
	if err := restoreFields(t, mid, s.bundle); err == nil || !strings.Contains(err.Error(), "has no action cursor") {
		t.Fatalf("pending walk without its cursor: %v", err)
	}
	for o, _ := s.Commands.Outcome(walk.CommandID); !Terminal(o.Status); o, _ = s.Commands.Outcome(walk.CommandID) {
		stepActions(t, s)
	}
	done := checkpointFields(t, s)
	if string(done["actions"]) != "[]" {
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

func TestW6TimingRestore(t *testing.T) {
	s := workWorldWith(t, toolCatalog)
	bindTestKernel(t, s, ActionSystem{})
	cmd := workCommand(s, "cmd_savetools", gatherAction("scn_000002"))
	cmd.Action.GatherParams.ToolItemType = new(contracts.Slug("tool.knife"))
	setItems(t, s, cmd.CreatureID, stack("tool.knife", 1))
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	fields := checkpointFields(t, s)
	original := string(fields["actions"])
	for _, tc := range []struct{ name, from, to string }{
		{"missing admission tick", `"acceptedAt":0,`, ""},
		{"null admission tick", `"acceptedAt":0`, `"acceptedAt":null`},
		{"null non-dig pin", `"acceptedAt":0`, `"acceptedAt":0,"digMaterial":null`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := strings.Replace(original, tc.from, tc.to, 1)
			if changed == original {
				t.Fatal("fixture lacks", tc.from)
			}
			fields["actions"] = jsontext.Value(changed)
			if err := restoreFields(t, fields, s.bundle); err == nil {
				t.Fatal("accepted invalid action shape")
			}
		})
	}
	stepActions(t, s)
	before := hash(t, s)
	for _, tc := range []struct {
		name   string
		change func(*State)
	}{
		{"missing harvest", func(r *State) { r.actions[0].Harvest = nil }},
		{"impossible product", func(r *State) { r.actions[0].Harvest.Target = "material.sap" }},
		{"forged same-tick cost", func(r *State) { r.actions[0].Harvest.BaseMillis++ }},
		{"substituted tool", func(r *State) { *r.Commands.mut(cmd.CommandID).Command.Action.GatherParams.ToolItemType = "tool.axe" }},
		{"wrong attachment", func(r *State) { *r.Entity(cmd.CreatureID).Creature.HeldItem = "tool.axe" }},
		{"shifted activity", func(r *State) { r.Entity(cmd.CreatureID).Activity.StartedTick++ }},
		{"forged progress", func(r *State) {
			r.Entity(cmd.CreatureID).Activity.Progress = 0.5
			r.Commands.mut(cmd.CommandID).Outcome.Progress = 0.5
		}},
		{"premature end", func(r *State) { r.Commands.mut(cmd.CommandID).Outcome.EndedTick = new(r.Tick) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := s.Clone()
			tc.change(r)
			if hash(t, s) != before || hash(t, r) == before {
				t.Fatal("state alias or unhashed pin")
			}
			rejectTimedSave(t, r)
		})
	}
}
