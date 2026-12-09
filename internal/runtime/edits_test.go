package runtime

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// matchFixture compares v with the committed fixture at path, semantically:
// both decode to the same JSON value. With SYMBIOS_WRITE_FIXTURES=1 it
// rewrites the file instead, as pretty JSON that omits absent fields.
func matchFixture[T contracts.Contract](t testing.TB, path string, v T) {
	t.Helper()
	data, err := contracts.Encode(v)
	if err != nil {
		t.Fatalf("%s: the produced value violates its contract: %v", path, err)
	}
	if os.Getenv("SYMBIOS_WRITE_FIXTURES") == "1" {
		pretty := jsontext.Value(bytes.Clone(data))
		if err := pretty.Indent(jsontext.WithIndent("  ")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(pretty, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", path)
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := contracts.Decode[T](raw)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	again, err := contracts.Encode(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if err := json.Unmarshal(again, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("%s differs from the produced value (rewrite with SYMBIOS_WRITE_FIXTURES=1)\ncommitted: %s\nproduced:  %s", path, again, data)
	}
}

// chunkRevision is the revision BlockChunks serves for chunk i.
func chunkRevision(t testing.TB, s *world.State, i int) contracts.EventCursor {
	t.Helper()
	chunks, err := s.BlockChunks([]int{i})
	if err != nil {
		t.Fatal(err)
	}
	return chunks[0].Revision
}

// requireStamped checks that the summary and chunk revisions are seq and the
// summary fingerprint is the full download's.
func requireStamped(t testing.TB, r *Runtime, seq contracts.EventSeq, chunk int) {
	t.Helper()
	full, err := r.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := contracts.BlockSummary{Revision: contracts.EventCursor(seq), Fingerprint: full.Fingerprint}
	if got := r.Snapshot().Blocks; got != want {
		t.Fatalf("snapshot blocks %+v, want %+v", got, want)
	}
	if got := chunkRevision(t, r.state, chunk); got != contracts.EventCursor(seq) {
		t.Fatalf("chunk %d revision %d, want %d", chunk, got, seq)
	}
	for _, ch := range full.Chunks {
		if ch.I == int64(chunk) && ch.Revision != contracts.EventCursor(seq) {
			t.Fatalf("download chunk %d revision %d, want %d", chunk, ch.Revision, seq)
		}
	}
}

func TestCommittedEditsStampRevisions(t *testing.T) {
	r, log := stagedRuntime(t, stagedIsland(t))
	if got := r.Snapshot().Blocks.Revision; got != 0 {
		t.Fatalf("starting revision %d", got)
	}
	script := NewCommandScript(stagedCommands())
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	var dig, build contracts.EventSeq
	for range 300 {
		if script.Done() {
			break
		}
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		// Read between the commands: the build stamps the same chunk later.
		if o, _ := r.Outcome(stagedDigID); dig == 0 && o.Status == contracts.ActionStatusCompleted {
			dig = blocksChangedOf(t, committed(t, log), stagedDigID).Seq
			requireStamped(t, r, dig, stagedChunk)
		}
		if err := script.Pump(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	if !script.Done() || dig == 0 {
		t.Fatal("the staged script did not finish")
	}
	events := committed(t, log)
	build = blocksChangedOf(t, events, stagedBuildID).Seq
	if build <= dig {
		t.Fatalf("build seq %d not after dig seq %d", build, dig)
	}
	requireStamped(t, r, build, stagedChunk)

	// I13: an outcome links its status events only; correlationId links the
	// effect events.
	for _, id := range []contracts.CommandID{stagedDigID, stagedBuildID} {
		var statuses, effects []contracts.EventSeq
		for _, e := range events {
			if e.CorrelationID == nil || *e.CorrelationID != contracts.CorrelationID(id) {
				continue
			}
			if c := e.Payload.ActionStatusChangedEvent; c != nil && c.CommandID == id {
				statuses = append(statuses, e.Seq)
			} else {
				effects = append(effects, e.Seq)
			}
		}
		o, _ := r.Outcome(id)
		if _, err := contracts.Encode(o); err != nil {
			t.Fatal(err)
		}
		if len(statuses) != 3 || !slices.Equal(o.EventSeqs, statuses) || len(effects) != 2 {
			t.Fatalf("%s: eventSeqs %v, status events %v, effect events %v", id, o.EventSeqs, statuses, effects)
		}
	}
}

func TestStagedEditEventFixtures(t *testing.T) {
	r, log := stagedRuntime(t, stagedIsland(t))
	script := NewCommandScript(stagedCommands())
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	pumpTicks(t, r, script, 300)
	events := committed(t, log)
	const dir = "../../contracts/v1/fixtures/valid/WorldEvent/"
	matchFixture(t, dir+"blocks-changed-dig.json", blocksChangedOf(t, events, stagedDigID))
	matchFixture(t, dir+"blocks-changed-build.json", blocksChangedOf(t, events, stagedBuildID))
}
