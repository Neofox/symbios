package world

import (
	"fmt"
	"reflect"
	"testing"

	c "symbios/generated/go/contracts"
)

// keptCommands fills s's book with n rejected (terminal) commands, as a long
// run keeps them for DefaultCommandRetentionTicks.
func keptCommands(s *State, n int) {
	for i := range n {
		cmd := c.ActionCommand{CommandID: c.CommandID(fmt.Sprintf("cmd_kept%06d", i)), WorldID: "wld_other", CreatureID: "ent_000001",
			Issuer: c.CommandIssuerTestScript, Action: c.ActionParams{WaitParams: &c.WaitParams{}}}
		s.Commands.Submit(cmd, s.WorldID, s.Tick, nil)
		s.Commands.RecordEvent(cmd.CommandID, c.EventSeq(i+1))
	}
}

// Task 4 fix round 1 (review Important 1): a clone shares the command book,
// so cloning a state that keeps 10,000 commands stays cheap.
func TestCloneSharesTheCommandBook(t *testing.T) {
	s := islandState(t)
	keptCommands(s, 10_000)
	if n := bytesPerOp(20, func() { cloneSink = s.Clone() }); n >= 256<<10 {
		t.Fatalf("cloning a state with 10,000 kept commands allocates %d B/op", n)
	}
}

// A write to either side of a clone's command book never reaches the other:
// submit, transition, progress, event links and pruning.
func TestCommandBookCloneIsIndependent(t *testing.T) {
	s, _ := midOakWalk(t)
	keptCommands(s, 300)
	walk := s.actions[0].CommandID
	records := func(s *State) []CommandRecordState { return s.Commands.Records() }
	mutate := func(s *State) {
		stepActions(t, s)
		s.Commands.RecordEvent(walk, 9_999)
		s.Commands.RecordEvent("cmd_kept000007", 9_998)
		keptCommands(s, 302) // two new commands, the rest replayed
		s.Commands.Prune(s.Tick + DefaultCommandRetentionTicks + 1)
		if _, err := s.Commands.Transition(walk, c.ActionStatusCancelled, s.Tick, ptr(c.ActionReasonCodeSuperseded), 0.5); err != nil {
			t.Fatal(err)
		}
	}
	for _, side := range []string{"clone", "original"} {
		t.Run(side, func(t *testing.T) {
			s := s.Clone() // a fresh pair for each side
			before, hashBefore := records(s), hash(t, s)
			other := s.Clone()
			if side == "clone" {
				mutate(other)
			} else {
				mutate(s)
				s, other = other, s
			}
			// s is the side left alone, other the side written.
			if got := records(s); !reflect.DeepEqual(got, before) || hash(t, s) != hashBefore {
				t.Fatalf("writing the %s changed the other side's book", side)
			}
			if got := records(other); len(got) != 1 || got[0].Command.CommandID != walk || got[0].Outcome.Status != c.ActionStatusCancelled {
				t.Fatalf("the written %s kept %d records, want the cancelled walk alone", side, len(got))
			}
		})
	}
}
