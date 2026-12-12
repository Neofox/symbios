package runtime_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

// stallingLog is a store that stops answering: while stall is set, Commit
// blocks until its context is done and returns the context's error. A commit
// context without a deadline is refused at once instead of hanging the test.
// It records the time left before the deadline of every commit it sees.
type stallingLog struct {
	*runtime.MemoryEventLog
	mu    sync.Mutex
	stall bool
	left  []time.Duration
	// stalled, when set, receives once a stalled commit begins to wait.
	stalled chan struct{}
}

var errNoCommitDeadline = errors.New("commit context has no deadline")

func (log *stallingLog) setStall(on bool) {
	log.mu.Lock()
	defer log.mu.Unlock()
	log.stall = on
}

func (log *stallingLog) Commit(ctx context.Context, c runtime.Commit) error {
	deadline, ok := ctx.Deadline()
	log.mu.Lock()
	stall := log.stall
	if ok {
		log.left = append(log.left, time.Until(deadline))
	}
	log.mu.Unlock()
	if !ok {
		return errNoCommitDeadline
	}
	if stall {
		if log.stalled != nil {
			select {
			case log.stalled <- struct{}{}:
			default:
			}
		}
		<-ctx.Done()
		return ctx.Err()
	}
	return log.MemoryEventLog.Commit(ctx, c)
}

func deadlineRuntime(t *testing.T, cfg runtime.Config, log runtime.EventLog) *runtime.Runtime {
	t.Helper()
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	r, err := runtime.New(cfg, data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return r
}

// Every durable commit runs under DefaultCommitTimeout when the config sets
// none.
func TestDurableCommitHasADefaultDeadline(t *testing.T) {
	log := &stallingLog{MemoryEventLog: runtime.NewMemoryEventLog()}
	deadlineRuntime(t, runtime.Config{}, log)
	if len(log.left) != 1 {
		t.Fatalf("Start made %d commits, want 1", len(log.left))
	}
	if left := log.left[0]; left <= runtime.DefaultCommitTimeout-time.Second || left > runtime.DefaultCommitTimeout {
		t.Fatalf("Start's commit had %s left, want about %s", left, runtime.DefaultCommitTimeout)
	}
}

// D3 on a stalled store: a commit that outlives its deadline is an ordinary
// commit failure. The tick returns the deadline error, the runtime stops,
// nothing is published and the snapshot is unchanged.
func TestStalledCommitStopsTheRuntime(t *testing.T) {
	log := &stallingLog{MemoryEventLog: runtime.NewMemoryEventLog()}
	r := deadlineRuntime(t, runtime.Config{CommitTimeout: 50 * time.Millisecond}, log)
	submit(t, r, moveCommand("cmd_move0001"))
	before := r.Snapshot()
	sub := r.Subscribe(16)
	defer sub.Close()
	<-sub.Frames() // the initial snapshot

	log.setStall(true)
	began := time.Now()
	err := r.Tick(t.Context())
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("stalled tick: %v, want the commit's deadline error", err)
	}
	if elapsed := time.Since(began); elapsed > 5*time.Second {
		t.Fatalf("the stalled tick took %s", elapsed)
	}
	log.setStall(false)
	if err := r.Tick(t.Context()); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("tick after a stalled commit: %v", err)
	}
	if _, err := r.SubmitAction(t.Context(), moveCommand("cmd_move0002")); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("submit after a stalled commit: %v", err)
	}
	if err := r.SetPaused(t.Context(), true, "operator"); !errors.Is(err, runtime.ErrRuntimeFailed) {
		t.Fatalf("pause after a stalled commit: %v", err)
	}
	select {
	case f := <-sub.Frames():
		t.Fatalf("the stalled tick published %+v", f.Message)
	default:
	}
	after := r.Snapshot()
	if after.Tick != before.Tick || after.Revision != before.Revision || after.EventCursor != before.EventCursor {
		t.Fatalf("snapshot moved from tick %d, revision %d, cursor %d to tick %d, revision %d, cursor %d",
			before.Tick, before.Revision, before.EventCursor, after.Tick, after.Revision, after.EventCursor)
	}
}

// SIGTERM during a stalled commit: cancelling Run's context does not end the
// commit early (D3), but its deadline does, and Run returns the deadline
// error rather than nil, so the process exits non-zero and a restart replays.
func TestRunReturnsAStalledCommitAfterCancel(t *testing.T) {
	log := &stallingLog{MemoryEventLog: runtime.NewMemoryEventLog(), stalled: make(chan struct{}, 1)}
	r := deadlineRuntime(t, runtime.Config{CommitTimeout: 500 * time.Millisecond}, log)
	submit(t, r, moveCommand("cmd_move0001"))
	log.setStall(true)
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan error, 1)
	go func() { ran <- r.Run(ctx) }()
	// Once the first tick is inside its stalled commit, cancel, as SIGTERM does.
	select {
	case <-log.stalled:
	case err := <-ran:
		t.Fatalf("Run returned %v before its commit stalled", err)
	}
	cancel()
	select {
	case err := <-ran:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Run after a stalled commit and a cancel: %v, want the deadline error", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after its commit's deadline")
	}
}

type stalledLookup struct{ *runtime.MemoryEventLog }

func (log stalledLookup) Command(ctx context.Context, _ contracts.CommandID) (runtime.CommandRow, bool, error) {
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > time.Second {
		return runtime.CommandRow{}, false, errors.New("command lookup has no short deadline")
	}
	<-ctx.Done()
	return runtime.CommandRow{}, false, ctx.Err()
}

func TestStalledLookupLeavesRuntimeRunning(t *testing.T) {
	log := stalledLookup{runtime.NewMemoryEventLog()}
	r := deadlineRuntime(t, runtime.Config{CommitTimeout: 50 * time.Millisecond}, log)
	cmd := moveCommand("cmd_move0001")
	before := log.Cursor(r.WorldID())
	if _, err := r.SubmitAction(context.Background(), cmd); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("command lookup: got %v, want deadline exceeded", err)
	}
	if _, exists := r.Outcome(cmd.CommandID); exists || log.Cursor(r.WorldID()) != before {
		t.Fatal("timed-out lookup admitted a command or advanced the log")
	}
	if err := r.Tick(t.Context()); err != nil {
		t.Fatalf("failed read stopped the world: %v", err)
	}
}
