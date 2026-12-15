package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// checkpointsKept is how many checkpoint rows a world keeps (D4).
const checkpointsKept = 3

// WorldLog is one world's durable runtime.EventLog in Postgres (W1, Task 7):
// its events in world_events, its command rows in commands and its newest
// checkpoints in checkpoints. Each Commit is one transaction (ADR 0008). The
// runtime opens it through WriterLock.OpenWorldLog after Migrate.
//
// The cursor is read once at open and kept in memory; it advances only after
// a COMMIT succeeds. Each Commit also checks it against the table's max(seq),
// so a commit that landed but whose acknowledgement was lost (D3) refuses
// every later commit on this instance: only a reopened log, which reads the
// landed commit, writes again.
//
// The reads (After, LatestCheckpoint, Admissions) serve the log's own world
// and return nothing for another, as Cursor does. Command looks the ID up
// across worlds: command IDs are global (pre-flight M11), and the commands
// table is keyed on the ID alone.
//
// Its methods are safe for concurrent use.
type WorldLog struct {
	pool  *pgxpool.Pool
	begin func(context.Context) (pgx.Tx, error)
	world contracts.WorldID

	mu     sync.Mutex
	cursor contracts.EventCursor
	// Test-only fault injection (export_test.go): beforeCommit runs inside
	// the transaction just before COMMIT, afterCommit once COMMIT succeeded
	// and before the cursor advances.
	beforeCommit, afterCommit func() error
}

// OpenWorldLog binds every transaction to the session holding the writer
// lock. If that session dies, the old runtime must fail its next commit,
// even when a replacement writer has not yet advanced the event cursor.
func (w *WriterLock) OpenWorldLog(ctx context.Context) (*WorldLog, error) {
	log, err := OpenWorldLog(ctx, w.pool, contracts.WorldID(w.worldID))
	if err != nil {
		return nil, err
	}
	log.begin = w.conn.Begin
	return log, nil
}

// OpenWorldLog opens a log without a writer lock for isolated test schemas.
// The running server must use WriterLock.OpenWorldLog instead.
func OpenWorldLog(ctx context.Context, pool *pgxpool.Pool, worldID contracts.WorldID) (*WorldLog, error) {
	var cursor int64
	if err := pool.QueryRow(ctx, `SELECT coalesce(max(seq), 0) FROM world_events WHERE world_id = $1`, worldID).Scan(&cursor); err != nil {
		return nil, fmt.Errorf("store: read the cursor of world %s: %w", worldID, err)
	}
	return &WorldLog{pool: pool, begin: pool.Begin, world: worldID, cursor: contracts.EventCursor(cursor)}, nil
}

// encodedRow is a command row's JSON, encoded before the transaction begins.
type encodedRow struct {
	row              runtime.CommandRow
	command, outcome []byte
}

// Commit writes c in one transaction:
//  1. check the cursor against the table's max(seq), and the checkpoint's
//     tick against the latest;
//  2. insert the events, with their type and correlation;
//  3. upsert the command rows: an admission (or an update for a command the
//     log does not hold) is inserted under c.WorldID, with c.Tick as its
//     submitted and updated tick and its FirstSeq (NULL when 0); a later row
//     updates status, updated_tick and outcome only;
//  4. insert the checkpoint with its Format;
//  5. delete this world's checkpoints older than the newest 3.
//
// A commit whose seqs do not continue the cursor is refused with
// runtime.ErrNotNextSeq before the transaction. Any refusal or failure stores
// nothing, unless COMMIT itself landed and only its acknowledgement failed.
func (l *WorldLog) Commit(ctx context.Context, c runtime.Commit) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c.WorldID != l.world {
		return fmt.Errorf("store: a commit for world %s in %s's log", c.WorldID, l.world)
	}
	if err := c.ValidatePosition(l.cursor); err != nil {
		return err
	}
	// Encode everything first: an encoding failure writes nothing.
	events := make([][]byte, len(c.Events))
	for i, e := range c.Events {
		b, err := contracts.Marshal(e)
		if err != nil {
			return fmt.Errorf("store: encode event %d: %w", e.Seq, err)
		}
		events[i] = b
	}
	rows := make([]encodedRow, len(c.Commands))
	for i, r := range c.Commands {
		cmd, err := contracts.Marshal(r.Command)
		if err != nil {
			return fmt.Errorf("store: encode command %s: %w", r.Command.CommandID, err)
		}
		out, err := contracts.Marshal(r.Outcome)
		if err != nil {
			return fmt.Errorf("store: encode the outcome of %s: %w", r.Command.CommandID, err)
		}
		rows[i] = encodedRow{row: r, command: cmd, outcome: out}
	}

	tx, err := l.begin(ctx)
	if err != nil {
		return fmt.Errorf("store: begin the tick-%d commit: %w", c.Tick, err)
	}
	// A no-op once the transaction committed.
	defer tx.Rollback(ctx)

	var stored int64
	var latest *int64
	if err := tx.QueryRow(ctx, `SELECT
			(SELECT coalesce(max(seq), 0) FROM world_events WHERE world_id = $1),
			(SELECT max(tick) FROM checkpoints WHERE world_id = $1)`, l.world).Scan(&stored, &latest); err != nil {
		return fmt.Errorf("store: read the cursor for the tick-%d commit: %w", c.Tick, err)
	}
	if contracts.EventCursor(stored) != l.cursor {
		return fmt.Errorf("%w: world %s holds seqs up to %d, but this log's cursor is %d (a commit landed unacknowledged, or another writer); reopen the log",
			runtime.ErrNotNextSeq, l.world, stored, l.cursor)
	}
	if cp := c.Checkpoint; cp != nil && latest != nil && int64(cp.Tick) <= *latest {
		return fmt.Errorf("store: checkpoint at tick %d is not above the latest, at tick %d", cp.Tick, *latest)
	}

	batch := &pgx.Batch{}
	for i, e := range c.Events {
		var corr *string
		if e.CorrelationID != nil {
			s := string(*e.CorrelationID)
			corr = &s
		}
		batch.Queue(`INSERT INTO world_events (world_id, seq, tick, sim_millis, wall_time, event_type, correlation_id, event)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			l.world, int64(e.Seq), int64(e.Tick), int64(e.SimMillis), time.UnixMilli(int64(e.WallUnixMillis)), e.Payload.Type(), corr, events[i])
	}
	for _, r := range rows {
		var first *int64
		if r.row.FirstSeq != 0 {
			v := int64(r.row.FirstSeq)
			first = &v
		}
		id := r.row.Command.CommandID
		batch.Queue(`INSERT INTO commands (command_id, world_id, creature_id, status, submitted_tick, updated_tick, command, outcome, first_seq)
			VALUES ($1, $2, $3, $4, $5, $5, $6, $7, $8)
			ON CONFLICT (command_id) DO UPDATE SET status = EXCLUDED.status, updated_tick = EXCLUDED.updated_tick, outcome = EXCLUDED.outcome
			WHERE commands.world_id = EXCLUDED.world_id`,
			string(id), l.world, string(r.row.Command.CreatureID), string(r.row.Outcome.Status), int64(c.Tick), r.command, r.outcome, first).
			Exec(func(tag pgconn.CommandTag) error {
				if tag.RowsAffected() != 1 {
					return fmt.Errorf("store: command %s is stored under another world", id)
				}
				return nil
			})
	}
	if cp := c.Checkpoint; cp != nil {
		batch.Queue(`INSERT INTO checkpoints (world_id, tick, event_cursor, format_version, state) VALUES ($1, $2, $3, $4, $5)`,
			l.world, int64(cp.Tick), int64(cp.EventCursor), cp.Format, cp.State)
		batch.Queue(`DELETE FROM checkpoints WHERE world_id = $1 AND tick < (
			SELECT tick FROM checkpoints WHERE world_id = $1 ORDER BY tick DESC OFFSET $2 LIMIT 1)`, l.world, checkpointsKept-1)
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("store: write the tick-%d commit: %w", c.Tick, err)
	}
	if h := l.beforeCommit; h != nil {
		if err := h(); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("store: commit tick %d: %w", c.Tick, err)
	}
	if h := l.afterCommit; h != nil {
		if err := h(); err != nil {
			return err
		}
	}
	l.cursor += contracts.EventCursor(len(c.Events))
	return nil
}

// After returns up to limit of the world's events after seq after, in seq
// order, and whether more follow.
func (l *WorldLog) After(ctx context.Context, worldID contracts.WorldID, after contracts.EventCursor, limit int) ([]contracts.WorldEvent, bool, error) {
	if worldID != l.world {
		return nil, false, nil
	}
	limit = min(max(limit, 0), math.MaxInt32)
	rows, err := l.pool.Query(ctx, `SELECT event FROM world_events WHERE world_id = $1 AND seq > $2 ORDER BY seq LIMIT $3`,
		l.world, int64(after), int64(limit)+1)
	if err != nil {
		return nil, false, fmt.Errorf("store: read events after %d: %w", after, err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (contracts.WorldEvent, error) {
		var b []byte
		if err := row.Scan(&b); err != nil {
			return contracts.WorldEvent{}, err
		}
		return contracts.Decode[contracts.WorldEvent](b)
	})
	if err != nil {
		return nil, false, fmt.Errorf("store: read events after %d: %w", after, err)
	}
	if len(out) > limit {
		return out[:limit], true, nil
	}
	return out, false, nil
}

// Cursor is the last committed seq of the log's world, and 0 for another.
func (l *WorldLog) Cursor(worldID contracts.WorldID) contracts.EventCursor {
	l.mu.Lock()
	defer l.mu.Unlock()
	if worldID != l.world {
		return 0
	}
	return l.cursor
}

// LatestCheckpoint returns the world's newest checkpoint.
func (l *WorldLog) LatestCheckpoint(ctx context.Context, worldID contracts.WorldID) (runtime.Checkpoint, bool, error) {
	if worldID != l.world {
		return runtime.Checkpoint{}, false, nil
	}
	return l.latestCheckpoint(ctx, world.MaxCheckpointBytes)
}

func (l *WorldLog) latestCheckpoint(ctx context.Context, limit int) (runtime.Checkpoint, bool, error) {
	var tick, cursor int64
	var size int
	var cp runtime.Checkpoint
	// Keep the latest row even if it is too large. Only return its bytes
	// across the connection when they fit in the codec's limit.
	err := l.pool.QueryRow(ctx, `SELECT tick, event_cursor, format_version, octet_length(state),
			CASE WHEN octet_length(state) <= $2 THEN state END
		FROM checkpoints WHERE world_id = $1 ORDER BY tick DESC LIMIT 1`, l.world, limit).
		Scan(&tick, &cursor, &cp.Format, &size, &cp.State)
	if errors.Is(err, pgx.ErrNoRows) {
		return runtime.Checkpoint{}, false, nil
	}
	if err != nil {
		return runtime.Checkpoint{}, false, fmt.Errorf("store: read the latest checkpoint: %w", err)
	}
	if size > limit {
		return runtime.Checkpoint{}, false, fmt.Errorf("store: tick %d format %d checkpoint too large (%d bytes, limit %d)", tick, cp.Format, size, limit)
	}
	cp.Tick, cp.EventCursor = contracts.Tick(tick), contracts.EventCursor(cursor)
	return cp, true, nil
}

// Admissions are the world's command rows whose first seq is above after, in
// ascending first seq.
func (l *WorldLog) Admissions(ctx context.Context, worldID contracts.WorldID, after contracts.EventCursor) ([]runtime.CommandRow, error) {
	if worldID != l.world {
		return nil, nil
	}
	rows, err := l.pool.Query(ctx, `SELECT command, outcome, first_seq FROM commands
		WHERE world_id = $1 AND first_seq > $2 ORDER BY first_seq, command_id COLLATE "C"`, l.world, int64(after))
	if err != nil {
		return nil, fmt.Errorf("store: read admissions after %d: %w", after, err)
	}
	out, err := pgx.CollectRows(rows, scanRow)
	if err != nil {
		return nil, fmt.Errorf("store: read admissions after %d: %w", after, err)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// Command returns id's row, whichever world stored it (command IDs are
// global).
func (l *WorldLog) Command(ctx context.Context, id contracts.CommandID) (runtime.CommandRow, bool, error) {
	rows, err := l.pool.Query(ctx, `SELECT command, outcome, first_seq FROM commands WHERE command_id = $1`, string(id))
	if err != nil {
		return runtime.CommandRow{}, false, fmt.Errorf("store: look up command %s: %w", id, err)
	}
	out, err := pgx.CollectRows(rows, scanRow)
	if err != nil {
		return runtime.CommandRow{}, false, fmt.Errorf("store: look up command %s: %w", id, err)
	}
	if len(out) == 0 {
		return runtime.CommandRow{}, false, nil
	}
	return out[0], true, nil
}

// scanRow decodes a (command, outcome, first_seq) row.
func scanRow(row pgx.CollectableRow) (runtime.CommandRow, error) {
	var cmd, out []byte
	var first *int64
	if err := row.Scan(&cmd, &out, &first); err != nil {
		return runtime.CommandRow{}, err
	}
	var r runtime.CommandRow
	var err error
	if r.Command, err = contracts.Decode[contracts.ActionCommand](cmd); err != nil {
		return runtime.CommandRow{}, err
	}
	if r.Outcome, err = contracts.Decode[contracts.ActionOutcome](out); err != nil {
		return runtime.CommandRow{}, err
	}
	if first != nil {
		r.FirstSeq = contracts.EventSeq(*first)
	}
	return r, nil
}

var _ runtime.EventLog = (*WorldLog)(nil)
