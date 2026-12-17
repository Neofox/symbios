package runtime

import (
	"slices"
	"strings"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// TestSnowCoverEventsStampTheSummary (W2.1): the world fingerprint hashes the
// snow cover, so a committed snow_cover_changed event moves the block
// summary's revision to its seq. Otherwise a summary (E, R, F) would not hold
// F at every cursor in [R, E] (ADR 0012), and a download taken just before a
// snow event would fail against a later summary. The event changes no cell,
// so no chunk revision moves. A seq that does not move the summary forward
// fails and stamps nothing.
func TestSnowCoverEventsStampTheSummary(t *testing.T) {
	data, err := LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	s := coldState(t, data)
	revisions := func() []contracts.EventCursor {
		chunks, err := s.BlockChunks(nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []contracts.EventCursor
		for _, ch := range chunks {
			out = append(out, contracts.EventCursor(ch.Revision))
		}
		return out
	}
	opening := revisions()
	snow := func(level int64) []world.EventDraft {
		return []world.EventDraft{{Payload: contracts.WorldEventPayload{SnowCoverChangedEvent: &contracts.SnowCoverChangedEvent{
			Type: "snow_cover_changed", Patches: []contracts.SnowPatch{{X: 0, Z: 0, Level: level}}}}}}
	}
	now := func() time.Time { return time.UnixMilli(stagedWallMilli) }

	events, _, err := stampEvents(s, 7, snow(1), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Seq != 8 || events[0].Payload.SnowCoverChangedEvent == nil {
		t.Fatalf("committed %+v, want one snow_cover_changed at seq 8", events)
	}
	if got := s.BlockSummary().Revision; got != 8 {
		t.Fatalf("block summary revision %d after snow event 8, want 8", got)
	}
	if !slices.Equal(revisions(), opening) {
		t.Fatal("a snow event moved a chunk revision")
	}

	h := stateHash(t, s)
	if _, _, err := stampEvents(s, 6, snow(2), now); err == nil || !strings.Contains(err.Error(), "not above the block revision") {
		t.Fatalf("snow event 7 under block revision 8: %v", err)
	}
	if stateHash(t, s) != h || s.BlockSummary().Revision != 8 || s.DurableCursor() != 8 {
		t.Fatal("a failed snow stamp changed the state")
	}
}
