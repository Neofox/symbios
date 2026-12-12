package store

import "context"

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
func DropWriterConnection(l *WriterLock) error {
	return l.conn.Close(context.Background())
}
