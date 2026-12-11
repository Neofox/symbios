package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"symbios/generated/go/contracts"
)

func TestLabViewer(t *testing.T) {
	t.Setenv("SYMBIOS_DATABASE_URL", "unusable")
	data, err := weatherWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(viewHandler(data))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	open := func() *websocket.Conn {
		t.Helper()
		c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/lab/weather", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.CloseNow() })
		return c
	}
	read := func(c *websocket.Conn) contracts.StreamMessage {
		t.Helper()
		kind, raw, err := c.Read(ctx)
		if err != nil || kind != websocket.MessageText {
			t.Fatalf("read: %v, %v", kind, err)
		}
		msg, err := contracts.Decode[contracts.StreamMessage](raw)
		if err != nil {
			t.Fatal(err)
		}
		return msg
	}
	send := func(c *websocket.Conn, tick string) {
		t.Helper()
		if err := c.Write(ctx, websocket.MessageText, []byte(tick)); err != nil {
			t.Fatal(err)
		}
	}
	a := open()
	hello := read(a).HelloMessage
	first := read(a).SnapshotMessage.Snapshot
	if hello == nil || hello.Epoch != first.Epoch || first.Tick != 0 || first.EventCursor != 1 || len(first.Entities) != 5 {
		t.Fatal("expected a fresh weather run")
	}
	for _, e := range first.Entities {
		if e.Kind == contracts.EntityKindCreature {
			t.Fatal("lab contains a creature")
		}
	}
	send(a, "1")
	if s := read(a).SnapshotMessage.Snapshot; s.Tick != 1 || s.SimMillis != 100 {
		t.Fatalf("single step at %d", s.Tick)
	}
	b := open()
	if read(b).HelloMessage.Epoch == first.Epoch || read(b).SnapshotMessage.Snapshot.Tick != 0 {
		t.Fatal("two tabs share a run")
	}
	// The southeast pond receives its first whole mm at tick 45,115.
	for tick := 3000; tick <= 45000; tick += 3000 {
		send(a, fmt.Sprint(tick))
		if s := read(a).SnapshotMessage.Snapshot; s.Tick != contracts.Tick(tick) || s.EventCursor != 1 {
			t.Fatalf("step at %d, seq %d", s.Tick, s.EventCursor)
		}
	}
	send(a, "45115")
	ev := read(a).EventMessage.Event
	after := read(a).SnapshotMessage.Snapshot
	if ev.Seq != 2 || ev.Payload.BlocksChangedEvent == nil || ev.Tick != 45115 || after.Tick != 45115 || after.EventCursor != 2 || after.Blocks.Fingerprint == first.Blocks.Fingerprint {
		t.Fatal("lost storm edit or wrong final fingerprint")
	}
	send(b, "1")
	if s := read(b).SnapshotMessage.Snapshot; s.Tick != 1 || s.Blocks.Fingerprint != first.Blocks.Fingerprint {
		t.Fatal("second run advanced with first")
	}
	for conn, bad := range map[*websocket.Conn]string{a: "45115", b: "3002"} {
		send(conn, bad)
		if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Fatalf("invalid target %s: %v", bad, err)
		}
	}
}
