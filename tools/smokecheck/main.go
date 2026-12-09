// Command smokecheck calls the live mind through the runtime's Go MindClient
// (request and result validated against the contracts on the Go side), then
// follows the runtime's WebSocket world stream.
// Used by scripts/smoke.sh; not part of the runtime binary.
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "smokecheck:", err)
		os.Exit(1)
	}
}

func run() error {
	raw, err := os.ReadFile("contracts/v1/fixtures/valid/DecisionRequest/rule-based-no-budget.json")
	if err != nil {
		return err
	}
	req, err := contracts.Decode[contracts.DecisionRequest](raw)
	if err != nil {
		return err
	}
	req.DeadlineUnixMillis = contracts.UnixMillis(time.Now().Add(10 * time.Second).UnixMilli())
	c := &runtime.MindClient{BaseURL: os.Getenv("SMOKE_MIND_URL"), Token: os.Getenv("SMOKE_MIND_TOKEN")}
	res, err := c.Decide(context.Background(), req)
	if err != nil {
		return err
	}
	if res.DecisionProposal == nil || len(res.DecisionProposal.Actions) == 0 {
		return fmt.Errorf("expected a proposal with actions, got %+v", res)
	}
	fmt.Printf("  ok  Go MindClient round-trip validates (%d actions, provider %s)\n", len(res.DecisionProposal.Actions), res.DecisionProposal.Provider)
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/worlds/wld_island/blocks?chunks=0", nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("/blocks: status %d", resp.StatusCode)
	}
	w, err := contracts.Decode[contracts.BlockWorld](body)
	if err != nil {
		return "", fmt.Errorf("/blocks: %w", err)
	}
	return w.Fingerprint, nil
}
