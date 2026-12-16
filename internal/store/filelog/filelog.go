// Package filelog is a durable runtime.EventLog kept in files: one journal
// line per commit, checkpoint files beside it, and a lock held for the Log's
// life (W1, Task 6). It serves development, World Lab and the smoke test;
// Postgres's WorldLog serves the long run. Both pass logtest.
//
// Layout of <dir>/<worldId>/:
//
//   - lock: held with flock(LOCK_EX|LOCK_NB) while the Log is open.
//   - checkpoints/<tick>.ckpt: a binary checkpoint, written to a temp file,
//     fsynced, renamed, then the directory is fsynced.
//   - journal.jsonl: one line per Commit (events, command rows and the
//     checkpoint's tick, cursor, format and file), appended and fsynced
//     before Commit returns.
//
// A checkpoint file becomes part of the log only when a durable journal line
// names it. Open refuses old JSON checkpoints before recovery. It
// replays the journal into memory, truncates a torn last line
// (one with no newline, or one that is not valid JSON), and deletes
// checkpoint files no kept line names. Any other damage, including a whole
// last line of valid JSON that does not decode, or more than one checkpoint
// file above the journal's latest (a crash leaves at most one, so lines were
// lost), refuses to open and changes nothing (D8: refuse, never repair).
//
// The whole journal is held in memory (every event and command row) and
// replayed on each Open, so memory use and open time grow with the world's
// history. That suits a development store; the long run uses Postgres (J1).
package filelog

import (
	"bufio"
	"cmp"
	"context"
	jsonv1 "encoding/json"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

var (
	// ErrLocked refuses an Open while another Log, in this process or
	// another, holds the world's lock.
	ErrLocked = errors.New("filelog: the world's store is locked by another open log")
	// ErrClosed refuses a Commit on a closed Log.
	ErrClosed = errors.New("filelog: the log is closed")
	// ErrFailed refuses every Commit after one failed past its first disk
	// write: the disk may hold more than memory, so only a reopen (the
	// runtime's restart, D3) knows the log's state.
	ErrFailed = errors.New("filelog: an earlier commit failed; reopen the log")
)

// DefaultCheckpointsKept is how many checkpoint files a log keeps (D4).
const DefaultCheckpointsKept = 3

const (
	journalName      = "journal.jsonl"
	lockName         = "lock"
	checkpointsName  = "checkpoints"
	checkpointSuffix = ".ckpt"
	tmpSuffix        = ".tmp"
)

// syncFile makes a file's or a directory's writes durable. os.File.Sync is
// F_FULLFSYNC on darwin. The commit benchmark swaps it to measure its cost.
var syncFile = (*os.File).Sync

// worldIDPattern is the contract's WorldID pattern (common.schema.json). It
// keeps the world's directory inside dir.
var worldIDPattern = regexp.MustCompile(`^wld_[0-9a-z]{3,40}$`)

// Options configure Open. The hooks are test-only fault injection: each
// runs at its point in Commit, and an error it returns fails the commit as a
// crash at that point would.
type Options struct {
	// CheckpointsKept is how many of the newest checkpoint files are kept;
	// 0 means DefaultCheckpointsKept.
	CheckpointsKept int
	// AfterCheckpointFile runs once a commit's checkpoint file is renamed
	// into place, before the journal line is written.
	AfterCheckpointFile func() error
	// AfterJournalWrite runs once a commit's journal line is fsynced,
	// before memory takes the commit: the commit is durable but reported
	// failed (D3's lost acknowledgement).
	AfterJournalWrite func() error
}

// Log is one world's file store. Its methods are safe for concurrent use.
type Log struct {
	world  contracts.WorldID
	dir    string // <dir>/<worldId>
	kept   int
	hooks  Options
	mu     sync.Mutex
	lock   *os.File
	jrnl   *os.File // opened for append
	closed bool
	failed error

	events      []contracts.WorldEvent
	rows        map[contracts.CommandID]runtime.CommandRow
	checkpoints []lineCheckpoint // the newest kept, oldest first
}

// line is one journal line: one Commit.
type line struct {
	WorldID    contracts.WorldID      `json:"worldId"`
	Tick       *contracts.Tick        `json:"tick"`
	Events     []contracts.WorldEvent `json:"events"`
	Commands   []lineRow              `json:"commands"`
	Checkpoint *lineCheckpoint        `json:"checkpoint,omitzero"`
}

type lineRow struct {
	Command  contracts.ActionCommand `json:"command"`
	Outcome  contracts.ActionOutcome `json:"outcome"`
	FirstSeq contracts.EventSeq      `json:"firstSeq"`
}

// lineCheckpoint names a checkpoint file; the file holds Checkpoint.State.
type lineCheckpoint struct {
	Tick        contracts.Tick        `json:"tick"`
	EventCursor contracts.EventCursor `json:"eventCursor"`
	Format      int                   `json:"format"`
	File        string                `json:"file"`
}

// Open opens worldID's store under dir, creating it if absent, and holds its
// lock until Close. It returns ErrLocked if another Log holds it.
func Open(dir string, worldID contracts.WorldID, opts Options) (*Log, error) {
	if !worldIDPattern.MatchString(string(worldID)) {
		return nil, fmt.Errorf("filelog: world ID %q does not match %s", worldID, worldIDPattern)
	}
	kept := opts.CheckpointsKept
	if kept < 0 {
		return nil, fmt.Errorf("filelog: CheckpointsKept %d is negative", kept)
	}
	if kept == 0 {
		kept = DefaultCheckpointsKept
	}
	l := &Log{world: worldID, dir: filepath.Join(dir, string(worldID)), kept: kept, hooks: opts,
		rows: map[contracts.CommandID]runtime.CommandRow{}}
	if err := os.MkdirAll(filepath.Join(l.dir, checkpointsName), 0o755); err != nil {
		return nil, fmt.Errorf("filelog: %w", err)
	}
	// The world directory's own entry is durable before anything in it is.
	if err := l.syncDir(dir); err != nil {
		return nil, err
	}
	// The lock comes first: nothing is read, truncated or deleted under
	// another writer.
	lock, err := os.OpenFile(filepath.Join(l.dir, lockName), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("filelog: %w", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w: %s", ErrLocked, l.dir)
		}
		return nil, fmt.Errorf("filelog: lock %s: %w", l.dir, err)
	}
	l.lock = lock
	if err := l.load(); err != nil {
		if l.jrnl != nil {
			l.jrnl.Close()
		}
		l.release()
		return nil, err
	}
	return l, nil
}

// load replays the journal, truncates a torn tail, checks the newest
// checkpoint file and sweeps the files no kept line names.
func (l *Log) load() error {
	// An old save can look just like a crashed first commit. Check every
	// file under the writer lock before creating or repairing the journal.
	files, err := os.ReadDir(filepath.Join(l.dir, checkpointsName))
	if err != nil {
		return fmt.Errorf("filelog: %w", err)
	}
	for _, file := range files {
		if strings.HasSuffix(strings.TrimSuffix(file.Name(), tmpSuffix), ".json") {
			return fmt.Errorf("filelog: unsupported JSON checkpoint %q. Start a fresh store", file.Name())
		}
	}

	path := filepath.Join(l.dir, journalName)
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, os.ErrNotExist) {
		// The journal is durable before the first commit can write a
		// checkpoint. Recreating a lost journal would sweep every backup.
		if len(files) != 0 {
			return fmt.Errorf("filelog: checkpoints exist without their journal: %w", err)
		}
		f, err = os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	}
	if err != nil {
		return fmt.Errorf("filelog: %w", err)
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var good int64 // the end of the last applied line
	torn := false
	for n := 1; ; n++ {
		b, err := r.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			torn = len(b) > 0 // a last line with no newline never returned
			break
		}
		if err != nil {
			return fmt.Errorf("filelog: read %s: %w", path, err)
		}
		if !jsonv1.Valid(b[:len(b)-1]) {
			if _, peek := r.Peek(1); errors.Is(peek, io.EOF) {
				torn = true // the last line, not valid JSON: a crash mid-write
				break
			}
			return fmt.Errorf("filelog: %s line %d is not valid JSON, and only a torn last line is dropped", path, n)
		}
		// A whole, newline-terminated line of valid JSON is a finished write,
		// a committed tick: if it does not decode, refuse (D8).
		var ln line
		if err := json.Unmarshal(b[:len(b)-1], &ln, json.RejectUnknownMembers(true)); err != nil {
			return fmt.Errorf("filelog: %s line %d does not decode: %w", path, n, err)
		}
		// The writer always emits both arrays, including on checkpoint-only ticks.
		if ln.Events == nil || ln.Commands == nil {
			return fmt.Errorf("filelog: %s line %d: missing events or commands", path, n)
		}
		if err := l.check(ln); err != nil {
			return fmt.Errorf("filelog: %s line %d: %w", path, n, err)
		}
		l.apply(ln)
		good += int64(len(b))
	}

	// Check the checkpoint files before changing anything. Commit writes a
	// checkpoint file before the journal line that names it, and a failure
	// past that write fails the log until Open sweeps the file: a crash
	// leaves at most one file above the newest named checkpoint. Files below
	// it are past retention. Two or more above it mean durable journal lines
	// were lost (an older journal restored over newer checkpoints): refuse
	// before truncating the journal or sweeping them.
	newest := contracts.Tick(-1)
	if len(l.checkpoints) > 0 {
		cp := l.checkpoints[len(l.checkpoints)-1]
		file, _, err := l.openCheckpoint(cp)
		if err != nil {
			return fmt.Errorf("filelog: the journal's latest checkpoint (tick %d) is unreadable: %w", cp.Tick, err)
		}
		file.Close()
		newest = cp.Tick
	}
	var above []string
	for _, file := range files {
		if tick, temp, ok := checkpointFile(file); ok && !temp && tick > newest {
			above = append(above, file.Name())
		}
	}
	if len(above) > 1 {
		return fmt.Errorf("filelog: multiple checkpoints %v exist above the journal's latest (tick %d), and a crash leaves at most one: committed journal lines were lost", above, newest)
	}
	if torn {
		if err := f.Truncate(good); err != nil {
			return fmt.Errorf("filelog: truncate the torn tail of %s: %w", path, err)
		}
		if err := syncFile(f); err != nil {
			return fmt.Errorf("filelog: sync %s: %w", path, err)
		}
	}
	if err := l.sweep(); err != nil {
		return err
	}
	if l.jrnl, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0); err != nil {
		return fmt.Errorf("filelog: %w", err)
	}
	// The journal's and checkpoints' directory entries are durable before
	// the first commit names them.
	return l.syncDir(l.dir)
}

// Orphan detection and cleanup recognize only the writer's canonical
// <tick>.ckpt and <tick>.ckpt.tmp files. A temp file has yet to be renamed.
func checkpointFile(e os.DirEntry) (tick contracts.Tick, temp, ok bool) {
	name, temp := strings.CutSuffix(e.Name(), tmpSuffix)
	number, ok := strings.CutSuffix(name, checkpointSuffix)
	if !ok || !e.Type().IsRegular() {
		return 0, false, false
	}
	n, err := strconv.ParseInt(number, 10, 64)
	tick = contracts.Tick(n)
	return tick, temp, err == nil && tick >= 0 && fileName(tick) == name
}

// sweep deletes every checkpoint file no kept line names: orphans written
// before a crash, temp files, and files past retention.
func (l *Log) sweep() error {
	dir := filepath.Join(l.dir, checkpointsName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("filelog: %w", err)
	}
	removed := false
	for _, e := range entries {
		if _, _, ok := checkpointFile(e); !ok {
			continue
		}
		if slices.ContainsFunc(l.checkpoints, func(c lineCheckpoint) bool { return c.File == e.Name() }) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return fmt.Errorf("filelog: remove an unnamed checkpoint file: %w", err)
		}
		removed = true
	}
	if removed {
		return l.syncDir(dir)
	}
	return nil
}

// check refuses a line that does not continue the log: another world, a seq
// that is not the next, or a checkpoint tick not above the latest (its file
// would replace one an earlier line names).
func (l *Log) check(ln line) error {
	if ln.Tick == nil || *ln.Tick < 0 {
		return errors.New("filelog: missing or invalid commit tick")
	}
	if ln.WorldID != l.world {
		return fmt.Errorf("filelog: a commit for world %s in %s's log", ln.WorldID, l.world)
	}
	c := runtime.Commit{WorldID: ln.WorldID, Tick: *ln.Tick, Events: ln.Events}
	if cp := ln.Checkpoint; cp != nil {
		c.Checkpoint = &runtime.Checkpoint{Tick: cp.Tick, EventCursor: cp.EventCursor}
		if n := len(l.checkpoints); n > 0 && cp.Tick <= l.checkpoints[n-1].Tick {
			return fmt.Errorf("filelog: checkpoint at tick %d is not above the latest, at tick %d", cp.Tick, l.checkpoints[n-1].Tick)
		}
		// A durable world never changes format. Refuse an older one while
		// loading, before the torn tail is truncated or a file swept.
		if cp.Format != world.CheckpointVersion {
			return fmt.Errorf("filelog: checkpoint at tick %d has format %d, want %d. Start a fresh store", cp.Tick, cp.Format, world.CheckpointVersion)
		}
		if cp.File != fileName(cp.Tick) {
			return fmt.Errorf("filelog: checkpoint at tick %d names file %q, want %q. Start a fresh store", cp.Tick, cp.File, fileName(cp.Tick))
		}
	}
	return c.ValidatePosition(contracts.EventCursor(len(l.events)))
}

// apply takes a checked line into memory.
func (l *Log) apply(ln line) {
	l.events = append(l.events, ln.Events...)
	for _, r := range ln.Commands {
		row := copyRow(runtime.CommandRow{Command: r.Command, Outcome: r.Outcome, FirstSeq: r.FirstSeq})
		if stored, ok := l.rows[row.Command.CommandID]; ok {
			// An update keeps the stored command and FirstSeq.
			stored.Outcome = row.Outcome
			l.rows[row.Command.CommandID] = stored
			continue
		}
		l.rows[row.Command.CommandID] = row
	}
	if cp := ln.Checkpoint; cp != nil {
		l.checkpoints = append(l.checkpoints, *cp)
		l.checkpoints = l.checkpoints[max(0, len(l.checkpoints)-l.kept):]
	}
}

// Commit writes c atomically: its checkpoint file (if any), then its journal
// line, fsynced before Commit returns. A commit refused by its checks writes
// nothing and leaves the log usable; a failure after the first write fails
// the log (ErrFailed) until it is reopened.
func (l *Log) Commit(_ context.Context, c runtime.Commit) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.closed:
		return ErrClosed
	case l.failed != nil:
		return fmt.Errorf("%w: %w", ErrFailed, l.failed)
	}
	ln := line{WorldID: c.WorldID, Tick: &c.Tick, Events: c.Events, Commands: make([]lineRow, len(c.Commands))}
	for i, r := range c.Commands {
		ln.Commands[i] = lineRow{Command: r.Command, Outcome: r.Outcome, FirstSeq: r.FirstSeq}
	}
	if cp := c.Checkpoint; cp != nil {
		ln.Checkpoint = &lineCheckpoint{Tick: cp.Tick, EventCursor: cp.EventCursor, Format: cp.Format, File: fileName(cp.Tick)}
	}
	if err := l.check(ln); err != nil {
		return err
	}
	b, err := json.Marshal(ln)
	if err != nil {
		return fmt.Errorf("filelog: encode the tick-%d commit: %w", c.Tick, err)
	}
	b = append(b, '\n')

	// Past this point a failure may leave bytes on disk.
	if c.Checkpoint != nil {
		if err := l.writeCheckpoint(ln.Checkpoint.File, c.Checkpoint.State); err != nil {
			return l.fail(fmt.Errorf("filelog: checkpoint at tick %d: %w", c.Checkpoint.Tick, err))
		}
		if h := l.hooks.AfterCheckpointFile; h != nil {
			if err := h(); err != nil {
				return l.fail(err)
			}
		}
	}
	if _, err := l.jrnl.Write(b); err != nil {
		return l.fail(fmt.Errorf("filelog: append the tick-%d commit: %w", c.Tick, err))
	}
	if err := syncFile(l.jrnl); err != nil {
		return l.fail(fmt.Errorf("filelog: sync the tick-%d commit: %w", c.Tick, err))
	}
	if h := l.hooks.AfterJournalWrite; h != nil {
		if err := h(); err != nil {
			return l.fail(err)
		}
	}
	l.apply(ln)
	if c.Checkpoint != nil {
		// Best effort: the commit is durable, and Open sweeps any file
		// left past retention.
		_ = l.sweep()
	}
	return nil
}

// fail records a failure past the first disk write and returns it.
func (l *Log) fail(err error) error {
	l.failed = err
	return err
}

// writeCheckpoint writes state to checkpoints/name through a fsynced temp
// file, renames it into place and fsyncs the directory.
func (l *Log) writeCheckpoint(name string, state []byte) error {
	dir := filepath.Join(l.dir, checkpointsName)
	tmp := filepath.Join(dir, name+tmpSuffix)
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(state); err != nil {
		f.Close()
		return err
	}
	if err := syncFile(f); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		return err
	}
	return l.syncDir(dir)
}

func (l *Log) syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("filelog: %w", err)
	}
	defer d.Close()
	if err := syncFile(d); err != nil {
		return fmt.Errorf("filelog: sync %s: %w", path, err)
	}
	return nil
}

// Close releases the lock. It is safe to call more than once.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	var err error
	if l.jrnl != nil {
		err = l.jrnl.Close()
	}
	return errors.Join(err, l.release())
}

// release unlocks and closes the lock file.
func (l *Log) release() error {
	return errors.Join(syscall.Flock(int(l.lock.Fd()), syscall.LOCK_UN), l.lock.Close())
}

func (l *Log) After(_ context.Context, worldID contracts.WorldID, after contracts.EventCursor, limit int) ([]contracts.WorldEvent, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if worldID != l.world {
		return nil, false, nil
	}
	start := min(max(int(after), 0), len(l.events))
	end := start + min(max(limit, 0), len(l.events)-start)
	return append([]contracts.WorldEvent(nil), l.events[start:end]...), end < len(l.events), nil
}

func (l *Log) Cursor(worldID contracts.WorldID) contracts.EventCursor {
	l.mu.Lock()
	defer l.mu.Unlock()
	if worldID != l.world {
		return 0
	}
	return contracts.EventCursor(len(l.events))
}

// Check the opened file before journal repair and again on the handle we
// read from. The path can be replaced between Open and LatestCheckpoint.
func (l *Log) openCheckpoint(cp lineCheckpoint) (*os.File, int64, error) {
	f, err := os.Open(filepath.Join(l.dir, checkpointsName, cp.File))
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, 0, fmt.Errorf("%s is not a regular file", cp.File)
	}
	if info.Size() > world.MaxCheckpointBytes {
		f.Close()
		return nil, 0, fmt.Errorf("format %d checkpoint too large (%d bytes, limit %d)", cp.Format, info.Size(), world.MaxCheckpointBytes)
	}
	return f, info.Size(), nil
}

// LatestCheckpoint reads the newest checkpoint's file.
func (l *Log) LatestCheckpoint(_ context.Context, worldID contracts.WorldID) (runtime.Checkpoint, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if worldID != l.world || len(l.checkpoints) == 0 {
		return runtime.Checkpoint{}, false, nil
	}
	cp := l.checkpoints[len(l.checkpoints)-1]
	f, size, err := l.openCheckpoint(cp)
	if err != nil {
		return runtime.Checkpoint{}, false, fmt.Errorf("filelog: checkpoint at tick %d: %w", cp.Tick, err)
	}
	defer f.Close()
	// Read exactly the checked size. Probe one extra byte so growth cannot
	// turn a damaged file into a valid prefix.
	state := make([]byte, size)
	if _, err := io.ReadFull(f, state); err != nil {
		return runtime.Checkpoint{}, false, fmt.Errorf("filelog: checkpoint at tick %d: %w", cp.Tick, err)
	}
	var extra [1]byte
	if _, err := f.Read(extra[:]); err != io.EOF {
		if err == nil {
			err = errors.New("checkpoint grew during read")
		}
		return runtime.Checkpoint{}, false, fmt.Errorf("filelog: checkpoint at tick %d: %w", cp.Tick, err)
	}
	return runtime.Checkpoint{Tick: cp.Tick, EventCursor: cp.EventCursor, Format: cp.Format, State: state}, true, nil
}

func (l *Log) Admissions(_ context.Context, worldID contracts.WorldID, after contracts.EventCursor) ([]runtime.CommandRow, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if worldID != l.world {
		return nil, nil
	}
	var rows []runtime.CommandRow
	for _, r := range l.rows {
		if contracts.EventCursor(r.FirstSeq) > after {
			rows = append(rows, copyRow(r))
		}
	}
	slices.SortFunc(rows, func(a, b runtime.CommandRow) int {
		return cmp.Or(cmp.Compare(a.FirstSeq, b.FirstSeq), strings.Compare(string(a.Command.CommandID), string(b.Command.CommandID)))
	})
	return rows, nil
}

// Command looks id up among this world's rows. A Log holds one world, so a
// command another world's log stored is not found here.
func (l *Log) Command(_ context.Context, id contracts.CommandID) (runtime.CommandRow, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, ok := l.rows[id]
	if !ok {
		return runtime.CommandRow{}, false, nil
	}
	return copyRow(r), true, nil
}

// fileName is the checkpoint file for tick.
func fileName(tick contracts.Tick) string {
	return strconv.FormatInt(int64(tick), 10) + checkpointSuffix
}

// copyRow detaches a row's outcome seqs from the caller's.
func copyRow(r runtime.CommandRow) runtime.CommandRow {
	r.Outcome.EventSeqs = slices.Clone(r.Outcome.EventSeqs)
	return r
}

var _ runtime.EventLog = (*Log)(nil)
