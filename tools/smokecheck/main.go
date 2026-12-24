// Command smokecheck follows the runtime's WebSocket world stream. With
// --workshop it checks the workshop script's events, and with --mind that a
// creature's mind came in, woke its body and did something of its own.
// Used by scripts/smoke.sh; not part of the runtime binary.
package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"

	"symbios/generated/go/contracts"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "smokecheck:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "--workshop" {
		return checkWorkshop(os.Getenv("SMOKE_RUNTIME_URL") + "/v1/worlds/wld_island")
	}
	if len(os.Args) == 2 && os.Args[1] == "--mind" {
		return checkMind(os.Getenv("SMOKE_RUNTIME_URL") + "/v1/worlds/wld_island")
	}
	return checkStream(os.Getenv("SMOKE_RUNTIME_URL"))
}

// checkStream reads hello, a snapshot, at least three continuous deltas and a
// heartbeat whose block fingerprint equals the one /blocks serves. Every
// message must validate as a StreamMessage.
func checkStream(base string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(base, "http")+"/v1/worlds/wld_island/stream", nil)
	if err != nil {
		return fmt.Errorf("stream: %w", err)
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(8 << 20)
	read := func() (contracts.StreamMessage, error) {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return contracts.StreamMessage{}, fmt.Errorf("stream: %w", err)
		}
		m, err := contracts.Decode[contracts.StreamMessage](data)
		if err != nil {
			return m, fmt.Errorf("stream message violates its contract: %w", err)
		}
		return m, nil
	}

	m, err := read()
	if err != nil {
		return err
	}
	hello := m.HelloMessage
	if hello == nil || hello.ProtocolVersion != contracts.CurrentProtocolVersion || hello.Resume != contracts.ResumeModeSnapshot {
		return fmt.Errorf("stream: first message is not a %s hello offering a snapshot: %s", contracts.CurrentProtocolVersion, m.Type())
	}
	if m, err = read(); err != nil {
		return err
	}
	if m.SnapshotMessage == nil || m.SnapshotMessage.Snapshot.Epoch != hello.Epoch {
		return fmt.Errorf("stream: expected a snapshot of epoch %s after hello, got %s", hello.Epoch, m.Type())
	}
	revision := m.SnapshotMessage.Snapshot.Revision
	fmt.Printf("  ok  stream opens with hello and a snapshot (epoch %s, revision %d)\n", hello.Epoch, revision)

	fingerprint, err := blockFingerprint(ctx, base)
	if err != nil {
		return err
	}
	deltas := 0
	for {
		if m, err = read(); err != nil {
			return err
		}
		switch {
		case m.DeltaMessage != nil:
			d := m.DeltaMessage.Delta
			if d.Epoch != hello.Epoch || d.BaseRevision != revision || d.Revision <= revision {
				return fmt.Errorf("stream: delta %d -> %d does not continue revision %d", d.BaseRevision, d.Revision, revision)
			}
			revision = d.Revision
			deltas++
		case m.HeartbeatMessage != nil:
			hb := m.HeartbeatMessage
			if hb.Epoch != hello.Epoch || hb.Revision > revision {
				return fmt.Errorf("stream: heartbeat at revision %d outruns the last delta (%d)", hb.Revision, revision)
			}
			if hb.Blocks.Fingerprint != fingerprint {
				return fmt.Errorf("stream: heartbeat block fingerprint %s, /blocks serves %s", hb.Blocks.Fingerprint, fingerprint)
			}
			if deltas >= 3 {
				fmt.Printf("  ok  stream delivers %d continuous deltas and a heartbeat matching /blocks (%s)\n", deltas, fingerprint)
				return nil
			}
		case m.ErrorMessage != nil:
			return fmt.Errorf("stream: error %s: %s", m.ErrorMessage.Error.Code, m.ErrorMessage.Error.Message)
		}
	}
}

func blockFingerprint(ctx context.Context, base string) (string, error) {
	var w contracts.BlockWorld
	err := getContract(ctx, base+"/v1/worlds/wld_island/blocks?chunks=0", &w)
	return w.Fingerprint, err
}

func getContract(ctx context.Context, url string, dest contracts.Contract) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: status %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return contracts.DecodeInto(body, dest)
}

// The command IDs are the keys in workshop.json. Check the exact transfers
// on their own commands so the hand-made twig stool cannot satisfy this run.
func checkWorkshop(base string) error {
	const actor = "ent_000001"
	type stock map[contracts.Slug]int64
	steps := []struct {
		id      contracts.CommandID
		kind    contracts.ActionKind
		delta   stock
		created contracts.EntityID
	}{
		{"cmd_worktooak", "move_to", nil, ""},
		{"cmd_worktwigs", "gather", stock{"material.twig": 3}, ""},
		{"cmd_workquarry", "move_to", nil, ""},
		{"cmd_workstone", "gather", stock{"block.stone": 1}, ""},
		{"cmd_workeasta", "move_to", nil, ""},
		{"cmd_workloga", "clear", stock{"block.log": 1}, ""},
		{"cmd_workeastb", "move_to", nil, ""},
		{"cmd_worklogb", "clear", stock{"block.log": 1}, ""},
		{"cmd_workhome", "move_to", nil, ""},
		{"cmd_workknife", "craft", stock{"block.stone": -1, "material.twig": -1, "tool.knife": 1}, ""},
		{"cmd_workplanka", "craft", stock{"block.log": -1, "block.plank": 4}, ""},
		{"cmd_workplankb", "craft", stock{"block.log": -1, "block.plank": 4}, ""},
		{"cmd_workbench", "craft", stock{"block.plank": -4, "station.workbench": 1}, ""},
		{"cmd_worksetbench", "place", stock{"station.workbench": -1}, "ent_000002"},
		{"cmd_workstool", "craft", stock{"block.plank": -4, "material.twig": -2, "furniture.stool": 1}, ""},
		{"cmd_worksetstool", "place", stock{"furniture.stool": -1}, "ent_000003"},
		{"cmd_workrest", "rest", nil, ""},
	}
	status := []contracts.ActionStatus{"accepted", "running", "completed"}
	balance := stock{"food.berry": 3, "seed.carrot": 2}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	var cursor contracts.EventCursor
	var created contracts.EntityID
	var phase int
	got := stock{}
	for len(steps) > 0 {
		var page contracts.EventPage
		if err := getContract(ctx, fmt.Sprintf("%s/events?after=%d", base, cursor), &page); err != nil {
			return fmt.Errorf("workshop waiting for %s: %w", steps[0].id, err)
		}
		for _, e := range page.Events {
			cursor++
			if contracts.EventCursor(e.Seq) != cursor {
				return fmt.Errorf("workshop event gap at %d", cursor)
			}
			p := e.Payload
			if p.ActionStatusChangedEvent == nil && p.InventoryChangedEvent == nil && p.EntityCreatedEvent == nil {
				continue
			}
			if c := p.EntityCreatedEvent; c != nil && strings.HasPrefix(string(c.EntityID), "ent_find") {
				continue // something washed ashore meanwhile
			}
			if len(steps) == 0 || e.ActorID == nil || *e.ActorID != actor || e.CorrelationID == nil || *e.CorrelationID != contracts.CorrelationID(steps[0].id) {
				return fmt.Errorf("unexpected workshop event at seq %d", cursor)
			}
			step := steps[0]
			switch {
			case p.ActionStatusChangedEvent != nil:
				v := p.ActionStatusChangedEvent
				if v.CommandID != step.id || v.Kind != step.kind || v.Status != status[phase] {
					return fmt.Errorf("workshop expected %s %s, got %+v", step.id, status[phase], v)
				}
				phase++
				if phase == len(status) {
					if !maps.Equal(got, step.delta) || created != step.created {
						return fmt.Errorf("workshop %s: inventory delta %v, created %q", step.id, got, created)
					}
					if len(steps) == 1 {
						fmt.Printf("  ok  workshop: made a knife, placed the bench, crafted and placed a stool and rested at tick %d\n", e.Tick)
					}
					steps, phase, got, created = steps[1:], 0, stock{}, ""
				}
			case p.InventoryChangedEvent != nil:
				v := p.InventoryChangedEvent
				if phase != 2 || v.EntityID != actor || got[v.ItemType] != 0 || v.QuantityAfter != balance[v.ItemType]+v.Delta {
					return fmt.Errorf("workshop %s: invalid inventory event %+v", step.id, v)
				}
				got[v.ItemType] = v.Delta
				balance[v.ItemType] = v.QuantityAfter
				if v.QuantityAfter == 0 {
					delete(balance, v.ItemType)
				}
			case p.EntityCreatedEvent != nil:
				v := p.EntityCreatedEvent
				if phase != 2 || created != "" || step.delta[v.AssetID] != -1 {
					return fmt.Errorf("workshop %s: unexpected creation %+v", step.id, v)
				}
				created = v.EntityID
			}
		}
		if !page.HasMore && len(steps) > 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	var snap contracts.WorldSnapshot
	if err := getContract(ctx, base+"/snapshot", &snap); err != nil {
		return err
	}
	for _, e := range snap.Entities {
		if e.ID != actor || e.Inventory == nil || e.Activity != nil {
			continue
		}
		actual := stock{}
		for _, stack := range e.Inventory.Items {
			actual[stack.ItemType] += stack.Quantity
		}
		if !maps.Equal(actual, balance) || actual["tool.knife"] != 1 || actual["furniture.stool"] != 0 {
			return fmt.Errorf("workshop: closing inventory %v, events give %v", actual, balance)
		}
		fmt.Println("  ok  workshop: final inventory matches the event log and retains the knife")
		return nil
	}
	return fmt.Errorf("workshop: missing idle creature or inventory")
}

// checkMind waits until the mind is in its creature and an action of its own
// has gone well.
func checkMind(world string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	connected := false
	for after := contracts.EventCursor(0); ctx.Err() == nil; {
		var page contracts.EventPage
		if err := getContract(ctx, fmt.Sprintf("%s/events?after=%d", world, after), &page); err != nil {
			return err
		}
		for _, e := range page.Events {
			if p := e.Payload.MindPresenceChangedEvent; p != nil && p.Presence == contracts.MindPresenceConnected {
				connected = true
			}
			if p := e.Payload.ActionStatusChangedEvent; p != nil && connected && p.Status == contracts.ActionStatusCompleted {
				fmt.Printf("  ok  a mind is in its creature, and its first %s went well at tick %d\n", p.Kind, e.Tick)
				return nil
			}
		}
		if after = page.Cursor; !page.HasMore {
			time.Sleep(200 * time.Millisecond)
		}
	}
	return fmt.Errorf("no action of a mind went well within a minute (connected: %v)", connected)
}
