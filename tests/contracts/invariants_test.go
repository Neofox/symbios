package contracts_test

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

func strs[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

func sameSet(t *testing.T, label string, a, b []string) {
	t.Helper()
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	if !slices.Equal(x, y) {
		t.Errorf("%s drifted:\n  %v\n  %v", label, x, y)
	}
}

// The strict model-output schema mirrors canonical enums by value because it
// must be self-contained. These checks keep the mirrors honest.
func TestStrictDraftMirrorsCanonicalEnums(t *testing.T) {
	sameSet(t, "DraftActionKind vs ActionKind", strs(contracts.DraftActionKindValues), strs(contracts.ActionKindValues))
	sameSet(t, "DraftMemoryType vs MemoryType", strs(contracts.DraftMemoryTypeValues), strs(contracts.MemoryTypeValues))
	sameSet(t, "DraftGoalStatus vs GoalStatus", strs(contracts.DraftGoalStatusValues), strs(contracts.GoalStatusValues))
	sameSet(t, "DraftEpistemic vs ProposedEpistemicStatus", strs(contracts.DraftEpistemicValues), strs(contracts.ProposedEpistemicStatusValues))
}

func TestActionParamsCoverEveryActionKind(t *testing.T) {
	var kinds []string
	for _, k := range contracts.ActionKindValues {
		raw := []byte(`{"kind":"` + string(k) + `"}`)
		var p contracts.ActionParams
		// Decoding selects the variant; a missing variant reports "unknown kind".
		err := json.Unmarshal(raw, &p)
		if err != nil && bytes.Contains([]byte(err.Error()), []byte("unknown kind")) {
			t.Errorf("ActionParams has no variant for %s", k)
			continue
		}
		kinds = append(kinds, p.Kind())
	}
	sameSet(t, "ActionParams variants vs ActionKind", kinds, strs(contracts.ActionKindValues))
}

func TestIslandWorldData(t *testing.T) {
	raw, err := os.ReadFile("../../worlds/island/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := contracts.Decode[contracts.WorldManifest](raw)
	if err != nil {
		t.Fatalf("worlds/island/manifest.json: %v", err)
	}
	if m.ProtocolVersion != contracts.CurrentProtocolVersion {
		t.Errorf("manifest protocolVersion %s, contracts are %s", m.ProtocolVersion, contracts.CurrentProtocolVersion)
	}
	var declared []string
	for _, a := range m.Actions {
		declared = append(declared, string(a.Kind))
		// paramsContract must name the ActionParams variant selected by kind.
		var p contracts.ActionParams
		_ = json.Unmarshal([]byte(`{"kind":"`+string(a.Kind)+`"}`), &p)
		if got := setVariant(p); got != a.ParamsContract {
			t.Errorf("action %s: paramsContract %s, union variant is %s", a.Kind, a.ParamsContract, got)
		}
	}
	sameSet(t, "manifest actions vs ActionKind", declared, strs(contracts.ActionKindValues))
	cell, voxel := m.Blocks.Volume.BlockMeters, m.Blocks.VoxelMeters
	if r := cell / voxel; r < 1 || r != float64(int(r)) {
		t.Errorf("blockMeters (%v) must be an integer multiple of voxelMeters (%v)", cell, voxel)
	}
	lo, hi, sz := m.Placement.Min, m.Placement.Max, m.Blocks.Volume.Size
	if lo.X < 0 || lo.Y < 0 || lo.Z < 0 || lo.X > hi.X || lo.Y > hi.Y || lo.Z > hi.Z || hi.X >= sz.X || hi.Y >= sz.Y || hi.Z >= sz.Z {
		t.Error("placement outside volume", m.Placement)
	}
	if m.Clock.BioStepMillis%m.Clock.StepMillis != 0 {
		t.Errorf("bioStepMillis must be a multiple of stepMillis")
	}

	raw, err = os.ReadFile("../../worlds/island/entities.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Entities []jsontext.Value `json:"entities"`
	}
	if err := json.Unmarshal(raw, &doc, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i, e := range doc.Entities {
		ent, err := contracts.Decode[contracts.Entity](e)
		if err != nil {
			t.Errorf("entities[%d]: %v", i, err)
			continue
		}
		if seen[string(ent.ID)] {
			t.Errorf("duplicate entity id %s", ent.ID)
		}
		seen[string(ent.ID)] = true
	}
}

// setVariant returns the type name of the single non-nil union field.
func setVariant(u any) string {
	v := reflect.ValueOf(u)
	for i := range v.NumField() {
		if !v.Field(i).IsNil() {
			return v.Type().Field(i).Name
		}
	}
	return ""
}

type streamExpectation struct {
	Result           string `json:"result"`
	Line             int    `json:"line"`
	Reason           string `json:"reason"`
	FinalRevision    int64  `json:"finalRevision"`
	FinalEventCursor int64  `json:"finalEventCursor"`
	Note             string `json:"note"`
}

// TestStreamFixtures validates every recorded message and checks producer-side
// continuity rules on the "ok" recordings: one epoch, deltas chained by
// baseRevision, gapless event sequence, heartbeats consistent with state.
// Consumer behaviour on bad streams is tested in packages/contracts.
func TestStreamFixtures(t *testing.T) {
	dir := "../../contracts/v1/fixtures/streams"
	raw, err := os.ReadFile(filepath.Join(dir, "expectations.json"))
	if err != nil {
		t.Fatal(err)
	}
	var exp map[string]streamExpectation
	if err := json.Unmarshal(raw, &exp); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if len(files) != len(exp) {
		t.Fatalf("%d stream fixtures but %d expectations", len(files), len(exp))
	}
	for _, path := range files {
		name := filepath.Base(path[:len(path)-len(".jsonl")])
		e, ok := exp[name]
		if !ok {
			t.Errorf("%s has no expectation", name)
			continue
		}
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			var msgs []contracts.StreamMessage
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 1<<20), 1<<20)
			for line := 1; sc.Scan(); line++ {
				m, err := contracts.Decode[contracts.StreamMessage](sc.Bytes())
				if err != nil {
					t.Fatalf("line %d: %v", line, err)
				}
				msgs = append(msgs, m)
			}
			if len(msgs) == 0 || msgs[0].HelloMessage == nil {
				t.Fatal("streams must start with hello")
			}
			if e.Result != "ok" {
				return
			}
			epoch := msgs[0].HelloMessage.Epoch
			var rev, cursor int64 = -1, 0
			for i, m := range msgs[1:] {
				switch {
				case m.SnapshotMessage != nil:
					s := m.SnapshotMessage.Snapshot
					if s.Epoch != epoch {
						t.Fatalf("message %d: snapshot epoch differs from hello", i+2)
					}
					rev, cursor = int64(s.Revision), int64(s.EventCursor)
				case m.DeltaMessage != nil:
					d := m.DeltaMessage.Delta
					if d.Epoch != epoch || int64(d.BaseRevision) != rev || d.Revision <= d.BaseRevision {
						t.Fatalf("message %d: delta %d/%d does not chain from revision %d", i+2, d.BaseRevision, d.Revision, rev)
					}
					rev = int64(d.Revision)
				case m.EventMessage != nil:
					if seq := int64(m.EventMessage.Event.Seq); seq != cursor+1 {
						t.Fatalf("message %d: event seq %d after cursor %d (gap)", i+2, seq, cursor)
					} else {
						cursor = seq
					}
				case m.HeartbeatMessage != nil:
					h := m.HeartbeatMessage
					if h.Epoch != epoch || int64(h.Revision) != rev || int64(h.EventCursor) != cursor {
						t.Fatalf("message %d: heartbeat (%d, %d) disagrees with state (%d, %d)", i+2, h.Revision, h.EventCursor, rev, cursor)
					}
				}
			}
			if rev != e.FinalRevision || cursor != e.FinalEventCursor {
				t.Fatalf("final revision/cursor %d/%d, want %d/%d", rev, cursor, e.FinalRevision, e.FinalEventCursor)
			}
		})
	}
}
