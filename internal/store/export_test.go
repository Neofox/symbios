package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// LatestCheckpointWithLimit exercises the reader with a small fixture.
var LatestCheckpointWithLimit = (*WorldLog).latestCheckpoint

// SetCommitHooks injects faults into l's Commit (test only): beforeCommit runs
// inside the transaction just before COMMIT, afterCommit once COMMIT has
// returned success and before the cursor advances (D3's lost
// acknowledgement). An error either returns fails the commit.
func SetCommitHooks(l *WorldLog, beforeCommit, afterCommit func() error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.beforeCommit, l.afterCommit = beforeCommit, afterCommit
}

// DropWriterConnection simulates loss of the session that owns the advisory lock.
func DropWriterConnection(l *WriterLock) (pid uint32, err error) {
	pid = l.conn.PgConn().PID()
	return pid, l.conn.Close(context.Background())
}

// WaitSessionGone waits for PostgreSQL to finish closing the writer session.
// The client can return from Close while the server still holds the lock.
func WaitSessionGone(ctx context.Context, pool *pgxpool.Pool, pid uint32) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for {
		var gone bool
		err := pool.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM pg_stat_activity WHERE pid = $1)`, pid).Scan(&gone)
		if err != nil || gone {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}
