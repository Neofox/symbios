// Package ckpttest edits known-good format 23 fixtures in tests. It deliberately
// allows missing and malformed members, rebuilding only framing and CRC so
// recovery tests reach the intended decoder. It is not a checkpoint reader.
package ckpttest

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"hash/crc32"
	"io"
	"testing"
)

var tags = [...]string{
	"", "worldId", "seed", "clock", "rng", "nextEntity", "entities", "commands",
	"actions", "scenery", "resourceCarries", "blocks", "liquids", "inputs",
	"nextBody", "weather", "animals", "minds", "letters", "finds", "fields", "plants",
}

var header = [...]string{"version", "protocol", "bundle", "tick", "eventCursor", "schedule"}

// Parts keeps the fields and plants members as opaque binary sections.
// Only the JSON members may be passed to a JSON decoder.
type Parts map[string]jsontext.Value

func Read(t testing.TB, raw []byte) Parts {
	t.Helper()
	if !bytes.HasPrefix(raw, []byte("SYMB\x17")) || len(raw) < 10 {
		t.Fatal("expected a format 23 fixture")
	}
	raw = raw[5 : len(raw)-crc32.Size]
	n, size := binary.Uvarint(raw)
	if size <= 0 || n > uint64(len(raw)-size) {
		t.Fatal("bad fixture header")
	}
	raw = raw[size:]
	var parts Parts
	if err := json.Unmarshal(raw[:n], &parts); err != nil {
		t.Fatal(err)
	}
	z := flate.NewReader(bytes.NewReader(raw[n:]))
	defer z.Close()
	body, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	for tag := 1; tag < len(tags); tag++ {
		if len(body) == 0 || body[0] != byte(tag) {
			t.Fatalf("missing fixture section %s", tags[tag])
		}
		body = body[1:]
		n, size = binary.Uvarint(body)
		if size <= 0 || n > uint64(len(body)-size) {
			t.Fatal("bad fixture section")
		}
		body = body[size:]
		parts[tags[tag]] = body[:n:n]
		body = body[n:]
	}
	if len(body) != 0 {
		t.Fatal("unexpected fixture section")
	}
	return parts
}

func (parts Parts) Frame(t testing.TB) []byte {
	t.Helper()
	h := make(Parts)
	for _, key := range header {
		if b, ok := parts[key]; ok {
			h[key] = b
		}
	}
	data, err := json.Marshal(h, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	buf.WriteString("SYMB\x17")
	buf.Write(binary.AppendUvarint(nil, uint64(len(data))))
	buf.Write(data)
	z, err := flate.NewWriter(&buf, flate.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	for tag, key := range tags {
		if raw, ok := parts[key]; ok {
			if _, err := z.Write(binary.AppendUvarint([]byte{byte(tag)}, uint64(len(raw)))); err != nil {
				t.Fatal(err)
			}
			if _, err := z.Write(raw); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return binary.LittleEndian.AppendUint32(buf.Bytes(), crc32.ChecksumIEEE(buf.Bytes()))
}
