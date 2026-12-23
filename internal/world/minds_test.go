package world

import (
	"errors"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

const wait = c.Tick(dozeAfterMillis / 100) // of a work world's 100 ms steps

// doored is a work world with a door for minds, and its two creatures away.
func doored(t testing.TB) *State {
	t.Helper()
	s := workWorld(t)
	if err := s.OpenDoor(); err != nil {
		t.Fatal(err)
	}
	return s
}

func presence(t testing.TB, s *State, id c.EntityID, p c.MindPresence) []EventDraft {
	t.Helper()
	var out StepOutput
	if err := s.SetMindPresence(id, p, &out); err != nil {
		t.Fatal(err)
	}
	return out.Events
}

// dozes lists the doze events of a step as creature, tick and direction.
func dozes(events []EventDraft) (out []c.DozeChangedEvent) {
	for _, e := range events {
		if d := e.Payload.DozeChangedEvent; d != nil {
			out = append(out, *d)
		}
	}
	return out
}

func mindSteps(t testing.TB, s *State) func() StepOutput {
	return scheduledSteps(t, s, MindSystem{}, ActionSystem{})
}

func TestABodyDozesWhenItsMindHasBeenAwayLongEnough(t *testing.T) {
	s := doored(t)
	step := mindSteps(t, s)
	if e := presence(t, s, "ent_000001", c.MindPresenceConnected); len(e) != 1 || e[0].Payload.MindPresenceChangedEvent.Presence != c.MindPresenceConnected {
		t.Fatalf("connecting drafted %+v", e)
	}
	// The second creature never had a mind: it dozes on the exact tick.
	for s.Tick < wait {
		got := dozes(step().Events)
		if s.Tick < wait && len(got) != 0 {
			t.Fatalf("tick %d: %+v", s.Tick, got)
		}
		if s.Tick == wait && (len(got) != 1 || got[0] != (c.DozeChangedEvent{CreatureID: "ent_000002", Dozing: true, Since: wait})) {
			t.Fatalf("tick %d: %+v", s.Tick, got)
		}
	}
	for range 3 * wait {
		if got := dozes(step().Events); len(got) != 0 {
			t.Fatalf("tick %d: a connected body or one already dozing changed: %+v", s.Tick, got)
		}
	}
	left := s.Tick
	if e := presence(t, s, "ent_000001", c.MindPresenceAway); len(e) != 1 {
		t.Fatalf("leaving drafted %+v", e)
	}
	for s.Tick < left+wait {
		step()
	}
	if since := s.Entity("ent_000001").Creature.DozingSince; since == nil || *since != left+wait {
		t.Fatalf("left at %d, dozing since %v", left, since)
	}
	step()
	woke := presence(t, s, "ent_000001", c.MindPresenceConnected)
	if len(woke) != 2 || woke[0].Payload.MindPresenceChangedEvent == nil ||
		*woke[1].Payload.DozeChangedEvent != (c.DozeChangedEvent{CreatureID: "ent_000001", Dozing: false, Since: left + wait}) {
		t.Fatalf("waking drafted %+v", woke)
	}
	if s.Entity("ent_000001").Creature.DozingSince != nil || s.Entity("ent_000002").Creature.DozingSince == nil {
		t.Fatal("connecting must wake its own body and no other")
	}
	for _, e := range append(woke, presence(t, s, "ent_000001", c.MindPresenceAway)...) {
		if _, err := c.Encode(c.WorldEvent{Seq: 1, WorldID: s.WorldID, SubjectIDs: e.SubjectIDs, Payload: e.Payload}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAShortGapAndARunningActionKeepTheBodyAwake(t *testing.T) {
	s := doored(t)
	step := mindSteps(t, s)
	presence(t, s, "ent_000001", c.MindPresenceConnected)
	for range 3 {
		presence(t, s, "ent_000001", c.MindPresenceAway)
		for range wait - 1 {
			step()
		}
		if e := presence(t, s, "ent_000001", c.MindPresenceConnected); len(e) != 1 || len(dozes(e)) != 0 {
			t.Fatalf("a short gap drafted %+v", e)
		}
	}
	// A mind that leaves mid-walk: the walk ends first.
	var out StepOutput
	walk := workCommand(s, "cmd_mindswalk01", c.ActionParams{MoveToParams: &c.MoveToParams{Position: &c.Vec3{X: 13.25, Y: 1.5, Z: 4.25}}})
	requireOutcome(t, s.SubmitAction(walk, &out), c.ActionStatusAccepted, "")
	presence(t, s, "ent_000001", c.MindPresenceAway)
	left := s.Tick
	var ended c.Tick
	for s.Entity("ent_000001").Creature.DozingSince == nil {
		step()
		if o, _ := s.Commands.Outcome(walk.CommandID); ended == 0 && o.EndedTick != nil {
			requireOutcome(t, o, c.ActionStatusCompleted, "")
			ended = *o.EndedTick
		}
		if s.Tick > 1000 {
			t.Fatal("it never dozed")
		}
	}
	if ended <= left+wait || s.Tick != ended+1 {
		t.Fatalf("left at %d, the walk ended at %d, dozing at %d", left, ended, s.Tick)
	}
}

func TestOnlyAConnectedMindActs(t *testing.T) {
	s := doored(t)
	step := mindSteps(t, s)
	ask := func(id string) c.ActionOutcome {
		var out StepOutput
		return s.SubmitAction(workCommand(s, id, c.ActionParams{MoveToParams: &c.MoveToParams{Position: &c.Vec3{X: 5.25, Y: 1.5, Z: 4.25}}}), &out)
	}
	requireOutcome(t, ask("cmd_mindsaway01"), c.ActionStatusRejected, c.ActionReasonCodePreconditionFailed)
	for s.Tick < wait {
		step()
	}
	requireOutcome(t, ask("cmd_mindsdoze01"), c.ActionStatusRejected, c.ActionReasonCodePreconditionFailed)
	presence(t, s, "ent_000001", c.MindPresenceConnected)
	requireOutcome(t, ask("cmd_mindshere01"), c.ActionStatusAccepted, "")
}

func TestADoorOpensOnceAtTheStart(t *testing.T) {
	s := workWorld(t)
	var out StepOutput
	if err := s.SetMindPresence("ent_000001", c.MindPresenceConnected, &out); !errors.Is(err, ErrNoDoor) || len(out.Events) != 0 {
		t.Fatalf("connecting without a door: %v, %+v", err, out.Events)
	}
	// Without a door nobody dozes, and nothing of it is saved or hashed.
	step := mindSteps(t, s)
	for range 3 * wait {
		if e := step().Events; len(e) != 0 {
			t.Fatalf("tick %d: %+v", s.Tick, e)
		}
	}
	if err := s.OpenDoor(); err == nil {
		t.Fatal("a door opened after the first tick")
	}
	s = doored(t)
	if err := s.OpenDoor(); err == nil {
		t.Fatal("a door opened twice")
	}
	if err := s.SetMindPresence("ent_000030", c.MindPresenceConnected, &out); !errors.Is(err, ErrNoDoor) {
		t.Fatalf("a crate got a mind: %v", err)
	}
	if err := s.Insert(workCreature("ent_000003", 14, 8)); err != nil || !s.mindAbsent("ent_000003") {
		t.Fatalf("a creature that came later has no mind to wait for: %v", err)
	}
	if !s.Remove("ent_000003") || s.HasMind("ent_000003") {
		t.Fatal("a creature that left kept its link")
	}
}

// A state saved at any tick continues as the one that was not, and a start
// of the world finds every mind gone.
func TestMindLinksAreSaved(t *testing.T) {
	run := func(s *State, step func() StepOutput, until c.Tick) {
		for s.Tick < until {
			switch s.Tick {
			case 10, 200:
				presence(t, s, "ent_000001", c.MindPresenceConnected)
			case 60:
				presence(t, s, "ent_000001", c.MindPresenceAway)
			}
			step()
		}
	}
	for _, cut := range []c.Tick{0, 9, 10, 11, 49, 50, 51, 60, 61, 109, 110, 111, 150, 200, 201} {
		whole := doored(t)
		run(whole, mindSteps(t, whole), 230)
		s := doored(t)
		run(s, mindSteps(t, s), cut)
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		again, err := RestoreCheckpoint(raw, s.bundle)
		if err != nil {
			t.Fatalf("cut at %d: %v", cut, err)
		}
		if mustHash(t, again) != mustHash(t, s) {
			t.Fatalf("cut at %d: another state came back", cut)
		}
		run(again, mindSteps(t, again), 230)
		if mustHash(t, again) != mustHash(t, whole) {
			t.Fatalf("cut at %d: another life", cut)
		}
	}
	s := doored(t)
	presence(t, s, "ent_000001", c.MindPresenceConnected)
	clone := s.Clone()
	clone.MindsAway()
	if !clone.mindAbsent("ent_000001") || s.mindAbsent("ent_000001") {
		t.Fatal("a start must mark every mind as gone, in its own state only")
	}
}

// The world is complete without any creature, and still has its door.
func TestAnEmptyWorldHasADoor(t *testing.T) {
	b, err := workBundle(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewState(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.OpenDoor(); err != nil {
		t.Fatal(err)
	}
	mindSteps(t, s)()
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := RestoreCheckpoint(raw, b); err != nil || !again.HasDoor() || mustHash(t, again) != mustHash(t, s) {
		t.Fatalf("the door was not saved: %v", err)
	}
}

func TestDamagedMindLinksAreRefused(t *testing.T) {
	s := doored(t)
	step := mindSteps(t, s)
	presence(t, s, "ent_000001", c.MindPresenceConnected)
	for s.Tick < wait+10 {
		step()
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	early := wait - 1
	for name, edit := range map[string]func(*checkpoint){
		"no link for a creature":     func(cp *checkpoint) { cp.Minds.Links = cp.Minds.Links[:1] },
		"a link too many":            func(cp *checkpoint) { cp.Minds.Links = append(cp.Minds.Links, mindLink{ID: "ent_000003"}) },
		"links out of order":         func(cp *checkpoint) { cp.Minds.Links[0], cp.Minds.Links[1] = cp.Minds.Links[1], cp.Minds.Links[0] },
		"a link from the future":     func(cp *checkpoint) { cp.Minds.Links[0].Since = cp.Tick + 1 },
		"dozing with its mind there": func(cp *checkpoint) { cp.Minds.Links[1].Connected = true },
		"dozing too early":           func(cp *checkpoint) { cp.Entities[1].Creature.DozingSince = &early },
		"dozing without a door":      func(cp *checkpoint) { cp.Minds = savedMinds{Links: []mindLink{}} },
	} {
		cp := fixtureCheckpoint(t, raw)
		edit(&cp)
		if _, err := RestoreCheckpoint(frameCheckpoint(t, raw, &cp), s.bundle); err == nil || !strings.Contains(err.Error(), "mind") && !strings.Contains(err.Error(), "doz") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
