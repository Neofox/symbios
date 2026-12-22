package world

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"hash/crc32"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

func envelopeFixture() (checkpointHeader, []section) {
	h := checkpointHeader{
		Version: 20, Protocol: contracts.CurrentProtocolVersion, Bundle: testBundleID,
		Tick: 3001, EventCursor: 42, Schedule: []ScheduleEntry{{"liquids", 8, 5, 0}},
	}
	var sections []section
	for _, tag := range envelopeTags {
		sections = append(sections, section{tag, []byte{tag, 0, 255}})
	}
	return h, sections
}

func TestEnvelopeRoundTrip(t *testing.T) {
	h, sections := envelopeFixture()
	sections[len(sections)-1].body = bytes.Repeat([]byte{0, 255, 0, 1}, 1<<16)
	b, err := encodeEnvelope(h, sections)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("SYMB\x14")) || !bytes.Contains(b, []byte(`"tick":3001`)) || len(b) >= 16<<10 {
		t.Fatalf("expected format 20, a readable header and a compressed body (%d bytes)", len(b))
	}
	// Lower the byte ceiling to test both sides without a 256 MiB fixture.
	if _, _, err := readEnvelope(b, nil, len(b)-1); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("accepted stored size over limit: %v", err)
	}
	if _, _, err := readEnvelope(b, nil, len(b)); err == nil || !strings.Contains(err.Error(), "length") {
		t.Fatalf("accepted expansion over limit: %v", err)
	}
	again, err := encodeEnvelope(h, sections)
	if err != nil || !bytes.Equal(b, again) {
		t.Fatalf("unstable encoding: %v", err)
	}
	got, decoded, err := decodeEnvelope(b)
	if err != nil || !reflect.DeepEqual(got, h) || len(decoded) != len(sections) {
		t.Fatalf("got %+v, %d sections: %v", got, len(decoded), err)
	}
	for _, s := range sections {
		if !bytes.Equal(s.body, decoded[s.tag]) {
			t.Fatalf("changed section %d", s.tag)
		}
	}

	// A state saved before binding a kernel has a nil schedule. It must
	// still carry an explicit empty array and explicit zero counters.
	h.Schedule, h.Tick, h.EventCursor = nil, 0, 0
	b, err = encodeEnvelope(h, sections)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err = decodeEnvelope(b)
	if err != nil || got.Schedule == nil || len(got.Schedule) != 0 || got.Tick != 0 || got.EventCursor != 0 {
		t.Fatalf("empty schedule: %+v, %v", got, err)
	}
}

// Build intentional corruptions with a correct checksum. Otherwise none
// of the tests below the checksum boundary exercise their target checks.
func frameEnvelope(t testing.TB, header, compressed []byte) []byte {
	t.Helper()
	b := binary.AppendUvarint([]byte("SYMB"), 20)
	b = binary.AppendUvarint(b, uint64(len(header)))
	b = append(b, header...)
	b = append(b, compressed...)
	return binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b))
}

func deflateTestBody(t testing.TB, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.NoCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEnvelopeRejects(t *testing.T) {
	h, sections := envelopeFixture()
	header, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	for _, s := range sections {
		raw = binary.AppendUvarint(append(raw, s.tag), uint64(len(s.body)))
		raw = append(raw, s.body...)
	}
	compressed := deflateTestBody(t, raw)
	valid := frameEnvelope(t, header, compressed)
	if _, _, err := decodeEnvelope(valid); err != nil {
		t.Fatal(err)
	}
	reject := func(name string, b []byte, want string) {
		t.Helper()
		if _, _, err := decodeEnvelope(b); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want error containing %q", name, err, want)
		}
	}
	for i := range valid {
		if _, _, err := decodeEnvelope(valid[:i]); err == nil {
			t.Fatalf("accepted truncation at byte %d", i)
		}
	}
	for i := range valid {
		valid[i] ^= 1
		if _, _, err := decodeEnvelope(valid); err == nil {
			t.Fatalf("accepted flipped bit at byte %d", i)
		}
		valid[i] ^= 1
	}
	reject("magic", []byte("bad!"), "magic")
	reject("previous version", []byte("SYMB\x0f"), "version 15")
	reject("overlong version", []byte("SYMB\x90\x00"), "version")
	reject("padded file", append(bytes.Clone(valid), 0), "checksum")
	reject("padded stream", frameEnvelope(t, header, append(bytes.Clone(compressed), 0)), "trailing")
	reject("second stream", frameEnvelope(t, header, append(bytes.Clone(compressed), compressed...)), "trailing")
	reject("truncated stream", frameEnvelope(t, header, compressed[:len(compressed)-1]), "checkpoint")
	reject("oversize header", frameEnvelope(t, bytes.Repeat([]byte{' '}, 65537), compressed), "header")

	for _, tc := range []struct{ field, replacement, want string }{
		{`"version":20`, `"version":19`, "version 19"},
		{string(contracts.CurrentProtocolVersion), "2.9.0", "protocol"},
		{testBundleID, "short", "bundle"},
		{`"tick":3001,`, "", "header"},
		{`"tick":3001`, `"tick":null`, "header"},
		{`"tick":3001`, `"tick":-1`, "tick"},
		{`"eventCursor":42,`, "", "header"},
		{`"eventCursor":42`, `"eventCursor":null`, "header"},
		{`"eventCursor":42`, `"eventCursor":9007199254740992`, "cursor"},
		{`"schedule":[{"name":"liquids","version":8,"cadence":5,"phase":0}]`, `"schedule":null`, "header"},
		{`"phase":0`, `"phase":null`, "header"},
		{`"tick":3001`, `"tick":3001,"tick":0`, "header"},
		{`"tick":3001`, `"tick":3001,"extra":0`, "header"},
	} {
		bad := bytes.Replace(header, []byte(tc.field), []byte(tc.replacement), 1)
		reject(tc.field, frameEnvelope(t, bad, nil), tc.want)
	}
	// No DEFLATE stream: a bundle mismatch must still be named first.
	other := &Bundle{bundleID: strings.Repeat("a", 64)}
	if _, _, err := decodeEnvelopeForBundle(frameEnvelope(t, header, nil), other); err == nil || !strings.Contains(err.Error(), "original bundle") {
		t.Fatalf("wrong bundle: %v", err)
	}

	rejectRaw := func(name string, body []byte, want string) {
		t.Helper()
		reject(name, frameEnvelope(t, header, deflateTestBody(t, body)), want)
	}
	last := len(raw) - 5
	rejectRaw("unknown", []byte{255, 0}, "section")
	rejectRaw("duplicate", append(bytes.Clone(raw[:5]), raw...), "section")
	rejectRaw("missing", raw[:last], "section")
	rejectRaw("reordered", raw[5:], "section")
	rejectRaw("extra", append(bytes.Clone(raw), 0), "trailing")
	rejectRaw("past end", raw[:len(raw)-1], "length")
	rejectRaw("large declaration, no data", binary.AppendUvarint([]byte{raw[0]}, maxEnvelopeBytes-10), "length")
	rejectRaw("oversize", binary.AppendUvarint(raw[:last+1:last+1], ^uint64(0)), "length")
	rejectRaw("overlong length", []byte{raw[0], 0x83, 0}, "length")
	rejectRaw("overflow", append([]byte{raw[0]}, bytes.Repeat([]byte{0xff}, 10)...), "length")

	if _, err := encodeEnvelope(h, sections[1:]); err == nil {
		t.Error("wrote incomplete envelope")
	}
	sections[1].tag = sections[0].tag
	if _, err := encodeEnvelope(h, sections); err == nil {
		t.Error("wrote duplicate section")
	}
}

func TestEnvelopeBundleBounds(t *testing.T) {
	// Both fixtures deliberately use testBundleID. Only the volume changes.
	small, large := navFloor(t, 16).bundle, navFloor(t, 32).bundle
	h, sections := envelopeFixture()
	// Supply the entire output behind a valid checksum. A forged length
	// without a payload would only test the early-EOF check.
	body := bytes.Repeat([]byte{0}, 5<<20)
	sections[tagFields-1].body = body
	b, err := encodeEnvelope(h, sections)
	if err != nil || len(b) > 64<<10 {
		t.Fatalf("expected a compact test stream, got %d bytes: %v", len(b), err)
	}
	if _, _, err := decodeEnvelopeForBundle(b, small); err == nil || !strings.Contains(err.Error(), "section 16 length") {
		t.Fatalf("field expansion beyond the installed geometry: %v", err)
	}
	if n := bytesPerOp(3, func() { _, _, _ = decodeEnvelopeForBundle(b, small) }); n >= 1<<20 {
		t.Fatalf("read an oversized section before rejection: %d bytes allocated", n)
	}
	if _, err := encodeEnvelopeForBundle(h, sections, small); err == nil || !strings.Contains(err.Error(), "section 16 length") {
		t.Fatalf("writer accepted out-of-bounds field expansion: %v", err)
	}
	if saved, err := encodeEnvelopeForBundle(h, sections, large); err != nil || !bytes.Equal(saved, b) {
		t.Fatalf("larger volume changed the encoding: %v", err)
	}
	if _, got, err := decodeEnvelopeForBundle(b, large); err != nil || !bytes.Equal(got[tagFields], body) {
		t.Fatalf("larger volume lost the same section: %v", err)
	}

	// History depends on admissions, even for the smallest terrain.
	sections[tagFields-1].body, sections[tagCommands-1].body = []byte{1}, body
	b, err = encodeEnvelopeForBundle(h, sections, small)
	if err != nil {
		t.Fatal(err)
	}
	if _, got, err := decodeEnvelopeForBundle(b, small); err != nil || !bytes.Equal(got[tagCommands], body) {
		t.Fatalf("command history limited by terrain: %v", err)
	}
}

func FuzzDecodeEnvelope(f *testing.F) {
	h, sections := envelopeFixture()
	bundle := navFloor(f, 16).bundle
	limits := h.sectionLimits(bundle)
	valid, err := encodeEnvelope(h, sections)
	if err != nil {
		f.Fatal(err)
	}
	var raw []byte
	for _, s := range sections {
		raw = binary.AppendUvarint(append(raw, s.tag), uint64(len(s.body)))
		raw = append(raw, s.body...)
	}
	f.Add(raw)
	f.Add(valid)
	f.Add([]byte("SYMB\x0f"))
	f.Add([]byte("SYMB\x14\xff"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _ = decodeEnvelope(data)
		// Exercise section framing independently of DEFLATE.
		_, _ = decodeSections(bufio.NewReader(bytes.NewReader(data)), maxEnvelopeBytes, limits)
		// Exercise the header and inflater behind the checksum too.
		if len(data) >= 4 {
			b := bytes.Clone(data)
			n := len(b) - 4
			binary.LittleEndian.PutUint32(b[n:], crc32.ChecksumIEEE(b[:n]))
			_, _, _ = decodeEnvelopeForBundle(b, bundle)
		}
	})
}

func TestEnvelopeShortSectionRetainsCause(t *testing.T) {
	h, _ := envelopeFixture()
	header, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	// Cut a stored DEFLATE block during the first section's payload. Leave
	// enough bytes to read the complete tag and length without hitting EOF.
	stream := deflateTestBody(t, append([]byte{tagWorldID, 40}, make([]byte, 40)...))
	_, _, err = decodeEnvelope(frameEnvelope(t, header, stream[:24]))
	if !errors.Is(err, io.ErrUnexpectedEOF) || !strings.Contains(err.Error(), "section 1 length 40") {
		t.Fatalf("want short section and decompression cause, got %v", err)
	}
}

func TestW6Envelope(t *testing.T) {
	if CheckpointVersion != 20 {
		t.Fatal(CheckpointVersion)
	}
	s := workWorld(t)
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, []byte("SYMB\x14")) || len(envelopeTags) != 18 {
		t.Fatalf("checkpoint prefix %x, tags %d", raw[:5], len(envelopeTags))
	}
	// The version must win even with no header or compressed body to read.
	if _, err := RestoreCheckpoint([]byte("SYMB\x0f"), s.bundle); err == nil || !strings.Contains(err.Error(), "version 15") || !strings.Contains(err.Error(), "version 20") {
		t.Fatalf("expected rejection before inflation: %v", err)
	}
	// A job and a water source each have a fixed shape. Neither may
	// introduce a list before the generated contract validator runs.
	for _, tc := range []struct {
		tag    byte
		record string
	}{
		{tagEntities, `[{"job":{"outputs":[]}}]`},
		{tagCommands, `[{"command":{"action":{"source":{"cell":[]}}}}]`},
	} {
		if err := newCheckpointJSONBudget(s.bundle).check(tc.tag, []byte(tc.record)); err == nil || !strings.Contains(err.Error(), "unexpected checkpoint list") {
			t.Errorf("unexpected list in %s: %v", sectionNames[tc.tag], err)
		}
	}
}

// Recompute the job's own deadline as well. Only the retained admission
// and outcome expose a firing shifted by one tick inside a valid envelope.
func TestW6WorkshopEnvelope(t *testing.T) {
	s := stationCraftWorld(t)
	cmd := stationCommand(s, "cmd_keepfire", "ent_000001", "ent_kiln", "r.fire", "")
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	step := jobClockStep(t, s)
	for range 21 {
		step()
	}
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(raw, s.bundle); err != nil {
		t.Fatal(err)
	}
	job := s.Entity("ent_kiln").Job
	job.LoadedTick++
	job.DueTick++
	bad := patchCheckpoint(t, raw, "entities", s.Entities())
	if _, _, err := decodeEnvelope(bad); err != nil {
		t.Fatal("invalid envelope", err)
	}
	if _, err := RestoreCheckpoint(bad, s.bundle); err == nil || !strings.Contains(err.Error(), "differs from load") {
		t.Fatal("shifted firing", err)
	}
}

// Column deltas wrap, so extreme neighbours still round-trip exactly.
func TestRecordColumnsWrap(t *testing.T) {
	values := []int64{math.MaxInt64, math.MinInt64, 0, -1, math.MaxInt64, 1, math.MinInt64}
	rows := make([]*int64, len(values))
	for i := range values {
		rows[i] = &values[i]
	}
	w := &recordCodec{room: maxEnvelopeBytes}
	recordColumns(w, rows, func(v *int64) *int64 { return v })
	if w.err != nil {
		t.Fatal(w.err)
	}
	got := make([]int64, len(values))
	out := make([]*int64, len(got))
	for i := range got {
		out[i] = &got[i]
	}
	r := &recordCodec{data: w.data, reading: true, room: maxEnvelopeBytes}
	recordColumns(r, out, func(v *int64) *int64 { return v })
	if r.finish() != nil || !slices.Equal(got, values) {
		t.Fatalf("got %v, want %v (%v)", got, values, r.err)
	}
}

// A cell column decodes only indices inside the volume, and the writer
// refuses a cell it could not represent.
func TestCellColumnBounds(t *testing.T) {
	for _, tc := range []struct {
		delta int64
		ok    bool
	}{{-1, false}, {8, false}, {7, true}, {0, true}} {
		var got Cell
		r := &recordCodec{data: binary.AppendVarint(nil, tc.delta), reading: true, room: maxEnvelopeBytes, width: 2, height: 2, depth: 2}
		r.cellColumn(1, func(int) *Cell { return &got })
		if (r.finish() == nil) != tc.ok {
			t.Fatalf("delta %d: %v", tc.delta, r.err)
		}
		if tc.delta == 7 && got != (Cell{1, 1, 1}) {
			t.Fatalf("index 7 decoded as %v", got)
		}
	}
	for _, c := range []Cell{{-1, 0, 0}, {2, 0, 0}, {0, 2, 0}, {0, 0, -1}} {
		w := &recordCodec{room: maxEnvelopeBytes, width: 2, height: 2, depth: 2}
		w.cellColumn(1, func(int) *Cell { return &c })
		if w.err == nil || !strings.Contains(w.err.Error(), "cell outside volume") {
			t.Fatalf("wrote %v: %v", c, w.err)
		}
	}
}
