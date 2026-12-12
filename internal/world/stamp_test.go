package world

import (
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

// testSeq is a world-only test's event log: it numbers drafts 1, 2, … in
// commit order and stamps every blocks_changed with its number, as the
// runtime stamps the seq the log assigned (E2). It links nothing into the
// command book.
type testSeq struct{ last contracts.EventSeq }

// commit numbers out's drafts, stamps each blocks_changed and returns the
// seqs in draft order.
func (q *testSeq) commit(t testing.TB, s *State, out StepOutput) []contracts.EventSeq {
	t.Helper()
	seqs := make([]contracts.EventSeq, 0, len(out.Events))
	for _, d := range out.Events {
		q.last++
		seqs = append(seqs, q.last)
		if b := d.Payload.BlocksChangedEvent; b != nil {
			if err := s.StampBlocks(q.last, b); err != nil {
				t.Fatalf("stamp seq %d: %v", q.last, err)
			}
		}
	}
	return seqs
}

// blocksChangedIn is out's one blocks_changed draft of cause. A tick may hold
// an edit's draft and the liquid step's flow draft (Task 6), so it selects by
// cause.
func blocksChangedIn(t testing.TB, out StepOutput, cause contracts.BlockChangeCause) *contracts.BlocksChangedEvent {
	t.Helper()
	var found *contracts.BlocksChangedEvent
	for _, d := range out.Events {
		if b := d.Payload.BlocksChangedEvent; b != nil && b.Cause == cause {
			if found != nil {
				t.Fatalf("two %s blocks_changed drafts in one step", cause)
			}
			found = b
		}
	}
	if found == nil {
		t.Fatalf("no %s blocks_changed in %+v", cause, out.Events)
	}
	return found
}

// revisions are the summary revision and chunk c's revision, as served.
func revisions(t testing.TB, s *State, c int) (summary, chunk contracts.EventCursor) {
	t.Helper()
	chunks, err := s.BlockChunks([]int{c})
	if err != nil {
		t.Fatal(err)
	}
	return s.BlockSummary().Revision, chunks[0].Revision
}

func TestStampBlocks(t *testing.T) {
	s := workWorld(t)
	_, out := finishWork(t, s, workCommand(s, "cmd_dig000001", digAction(9, 2, 7)))
	dig := blocksChangedIn(t, out, contracts.BlockChangeCauseDig)
	c := s.volume.ChunkOf(9, 2, 7)
	if len(dig.Chunks) != 1 || dig.Chunks[0].C != int64(c) {
		t.Fatalf("dig chunks %+v, want [%d]", dig.Chunks, c)
	}
	if summary, chunk := revisions(t, s, c); summary != 0 || chunk != 0 {
		t.Fatalf("unstamped revisions %d, %d", summary, chunk)
	}

	staged := s.Clone()
	unstamped := stateHash(t, s)
	if err := staged.StampBlocks(7, dig); err != nil {
		t.Fatal(err)
	}
	if summary, chunk := revisions(t, staged, c); summary != 7 || chunk != 7 {
		t.Fatalf("after the dig's stamp: summary %d, chunk %d; want 7, 7", summary, chunk)
	}
	// The runtime stamps a staged clone; the state it was cloned from keeps
	// its revisions.
	if summary, chunk := revisions(t, s, c); summary != 0 || chunk != 0 || stateHash(t, s) != unstamped {
		t.Fatalf("stamping a clone moved the original to %d, %d", summary, chunk)
	}
	if stateHash(t, staged) == unstamped {
		t.Fatal("the hash ignores stamped revisions")
	}
	s = staged

	// Review focus 4: a gather changes no chunk, but the summary moves.
	_, out = finishWork(t, s, workCommand(s, "cmd_gather0001", gatherAction("scn_000002")))
	gather := blocksChangedIn(t, out, contracts.BlockChangeCauseGather)
	if len(gather.Chunks) != 0 || len(gather.Scenery) != 1 {
		t.Fatalf("gather event %+v", gather)
	}
	if err := s.StampBlocks(9, gather); err != nil {
		t.Fatal(err)
	}
	if summary, chunk := revisions(t, s, c); summary != 9 || chunk != 7 {
		t.Fatalf("after the gather's stamp: summary %d, chunk %d; want 9, 7", summary, chunk)
	}

	stamped := stateHash(t, s)
	refuse := func(name string, seq contracts.EventSeq, e *contracts.BlocksChangedEvent) {
		t.Helper()
		if err := s.StampBlocks(seq, e); err == nil {
			t.Fatalf("%s: stamped", name)
		}
		if summary, chunk := revisions(t, s, c); summary != 9 || chunk != 7 || stateHash(t, s) != stamped {
			t.Fatalf("%s: a refused stamp left summary %d, chunk %d", name, summary, chunk)
		}
	}
	refuse("the same seq again", 9, gather)
	refuse("an older seq", 8, dig)
	beyond := *dig
	beyond.Chunks = []contracts.BlockChunkStamp{dig.Chunks[0], {C: int64(s.volume.ChunkCount()), Fingerprint: dig.Chunks[0].Fingerprint}}
	refuse("a chunk past the volume, after a valid one", 10, &beyond)
	negative := *dig
	negative.Chunks = []contracts.BlockChunkStamp{{C: -1, Fingerprint: dig.Chunks[0].Fingerprint}}
	refuse("a negative chunk", 10, &negative)
	refuse("no event", 10, nil)

	t.Run("testSeq numbers drafts and stamps every blocks_changed", func(t *testing.T) {
		s := workWorld(t)
		var q testSeq
		var seqs []contracts.EventSeq
		var digSeq, gatherSeq contracts.EventSeq
		run := func(c contracts.ActionCommand) {
			t.Helper()
			var admitted StepOutput
			requireOutcome(t, s.SubmitAction(c, &admitted), contracts.ActionStatusAccepted, "")
			seqs = append(seqs, q.commit(t, s, admitted)...)
			for range 100 {
				out := stepActions(t, s)
				got := q.commit(t, s, out)
				seqs = append(seqs, got...)
				for i, d := range out.Events {
					if b := d.Payload.BlocksChangedEvent; b != nil && b.Cause == contracts.BlockChangeCauseDig {
						digSeq = got[i]
					} else if b != nil && b.Cause == contracts.BlockChangeCauseGather {
						gatherSeq = got[i]
					}
				}
				if o, _ := s.Commands.Outcome(c.CommandID); Terminal(o.Status) {
					return
				}
			}
			t.Fatalf("%s did not finish", c.CommandID)
		}
		run(workCommand(s, "cmd_dig000001", digAction(9, 2, 7)))
		run(workCommand(s, "cmd_gather0001", gatherAction("scn_000002")))
		want := make([]contracts.EventSeq, len(seqs))
		for i := range want {
			want[i] = contracts.EventSeq(i + 1)
		}
		if !slices.Equal(seqs, want) || digSeq == 0 || gatherSeq <= digSeq {
			t.Fatalf("seqs %v, dig %d, gather %d", seqs, digSeq, gatherSeq)
		}
		if summary, chunk := revisions(t, s, c); summary != contracts.EventCursor(gatherSeq) || chunk != contracts.EventCursor(digSeq) {
			t.Fatalf("summary %d, chunk %d; want %d, %d", summary, chunk, gatherSeq, digSeq)
		}
		if len(outcomeOf(t, s, "cmd_dig000001").EventSeqs) != 0 {
			t.Fatal("testSeq linked events into the command book")
		}
	})
}

func stateHash(t testing.TB, s *State) string {
	t.Helper()
	h, err := s.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}
