package filelog

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/runtime/logtest"
	"symbios/internal/world"
)

const testWorld = logtest.WorldID

func TestFileLogConforms(t *testing.T) {
	logtest.Run(t, func(t *testing.T) func() runtime.EventLog {
		dir := t.TempDir()
		var cur *Log
		t.Cleanup(func() {
			if cur != nil {
				cur.Close()
			}
		})
		// Reopen closes the previous Log, which releases its lock, and opens
		// the same directory again.
		return func() runtime.EventLog {
			if cur != nil {
				if err := cur.Close(); err != nil {
					t.Fatalf("close: %v", err)
				}
			}
			cur = open(t, dir, Options{})
			return cur
		}
	})
}

// Pre-flight ruling I3: the file store keeps the newest 3 checkpoint files.
func TestFileLogKeepsThreeCheckpoints(t *testing.T) {
	dir := t.TempDir()
	log := open(t, dir, Options{})
	for i := range 5 {
		tick := contracts.Tick(10 * i)
		seq := contracts.EventSeq(i + 1)
		mustCommit(t, log, runtime.Commit{Tick: tick, Events: events(seq, seq, tick), Checkpoint: checkpoint(tick, contracts.EventCursor(seq))})
	}
	want := []string{"20.ckpt", "30.ckpt", "40.ckpt"}
	if got := checkpointFiles(t, dir); !slices.Equal(got, want) {
		t.Fatalf("checkpoint files %v, want %v", got, want)
	}
	log.Close()
	log = open(t, dir, Options{})
	if got := checkpointFiles(t, dir); !slices.Equal(got, want) {
		t.Fatalf("checkpoint files after reopen %v, want %v", got, want)
	}
	if cp := latest(t, log); cp.Tick != 40 || !bytes.Equal(cp.State, checkpoint(40, 5).State) {
		t.Fatalf("latest checkpoint after reopen %+v", cp)
	}
	log.Close()

	// A smaller retention at open prunes the files past it.
	log = open(t, dir, Options{CheckpointsKept: 1})
	if got := checkpointFiles(t, dir); !slices.Equal(got, []string{"40.ckpt"}) {
		t.Fatalf("checkpoint files with CheckpointsKept 1: %v", got)
	}
	log.Close()
}

func TestFileLogRejectsOversizedCheckpoint(t *testing.T) {
	dir := t.TempDir()
	log := open(t, dir, Options{})
	mustCommit(t, log, runtime.Commit{Tick: 0, Checkpoint: checkpoint(0, 0)})
	mustCommit(t, log, runtime.Commit{Tick: 10, Checkpoint: checkpoint(10, 0)})
	log.Close()

	w := filepath.Join(dir, string(testWorld))
	path := filepath.Join(w, checkpointsName, "10.ckpt")
	enlarge := func() {
		t.Helper()
		// Sparse file, one byte past the format 15 stored limit.
		if err := os.Truncate(path, (256<<20)+1); err != nil {
			t.Fatal(err)
		}
	}
	enlarge()
	journal := filepath.Join(w, journalName)
	appendFile(t, journal, "{")
	before := readFile(t, journal)
	tmp := filepath.Join(w, checkpointsName, "20.ckpt.tmp")
	writeFile(t, tmp, "unfinished")
	if l, err := Open(dir, testWorld, Options{}); err == nil {
		l.Close()
		t.Fatal("opened a log with an oversized latest checkpoint")
	} else if !strings.Contains(err.Error(), "tick 10") || !strings.Contains(err.Error(), "checkpoint too large") {
		t.Fatalf("expected a named size error at open, got %v", err)
	}
	if !bytes.Equal(before, readFile(t, journal)) || string(readFile(t, tmp)) != "unfinished" {
		t.Fatal("repaired the journal or swept files despite refusing recovery")
	}

	// The file may change between open and the runtime's restore.
	writeFile(t, path, "short")
	log = open(t, dir, Options{})
	enlarge()
	if cp, ok, err := log.LatestCheckpoint(t.Context(), testWorld); ok || cp.State != nil || err == nil ||
		!strings.Contains(err.Error(), "tick 10") || !strings.Contains(err.Error(), "checkpoint too large") {
		t.Fatalf("read oversized checkpoint, tick %d, found %t, error %v", cp.Tick, ok, err)
	}
}

func TestFileLogSweepsOnlyCheckpointFiles(t *testing.T) {
	dir := t.TempDir()
	log := open(t, dir, Options{})
	cpDir := filepath.Join(dir, string(testWorld), checkpointsName)
	keep := []string{"10.json.bak", "note.txt", "saved.ckpt", "x.ckpt.tmp", "01.ckpt.tmp", "-1.ckpt.tmp"}
	for _, name := range keep {
		writeFile(t, filepath.Join(cpDir, name), "preserved")
	}
	mustCommit(t, log, runtime.Commit{Tick: 10, Checkpoint: checkpoint(10, 0)})
	log.Close()
	// A manual backup cannot consume the single orphan allowed after a
	// crash between the checkpoint rename and the journal append.
	writeFile(t, filepath.Join(cpDir, "20.ckpt"), string(checkpoint(20, 0).State))
	writeFile(t, filepath.Join(cpDir, "30.ckpt.tmp"), "unfinished")
	log = open(t, dir, Options{})
	for _, name := range keep {
		if data, err := os.ReadFile(filepath.Join(cpDir, name)); err != nil || string(data) != "preserved" {
			t.Errorf("lost unrelated file %q: %v", name, err)
		}
	}
	for _, name := range []string{"20.ckpt", "30.ckpt.tmp"} {
		if _, err := os.Stat(filepath.Join(cpDir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected recovery to remove %q, got %v", name, err)
		}
	}
	if cp := latest(t, log); cp.Tick != 10 {
		t.Fatalf("latest checkpoint at tick %d, want tick 10", cp.Tick)
	}
	log.Close()
}

// Old saves must be identified before recovery can truncate the journal,
// prune retained checkpoints or sweep even one unreferenced file.
func TestFileStoreRefusesOldCheckpoints(t *testing.T) {
	for _, tc := range []struct{ name, oldFile string }{
		{"missing journal", "0.json"},
		{"empty journal", "0.json"},
		{"torn journal", "0.json"},
		{"mixed files", "0.json"},
		{"old temporary file", "0.json.tmp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			log := open(t, dir, Options{})
			if tc.name == "mixed files" {
				mustCommit(t, log, runtime.Commit{Tick: 10, Events: events(1, 1, 10), Checkpoint: checkpoint(10, 1)})
			}
			log.Close()
			w := filepath.Join(dir, string(testWorld))
			journal := filepath.Join(w, journalName)
			old := filepath.Join(w, checkpointsName, tc.oldFile)
			writeFile(t, old, `{"version":14}`)
			switch tc.name {
			case "missing journal":
				if err := os.Remove(journal); err != nil {
					t.Fatal(err)
				}
			case "torn journal", "mixed files":
				appendFile(t, journal, "{")
				writeFile(t, filepath.Join(w, checkpointsName, "20.ckpt.tmp"), "unfinished")
			}

			files := checkpointFiles(t, dir)
			before, err := os.ReadFile(journal)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if log, err := Open(dir, testWorld, Options{}); err == nil {
				log.Close()
				t.Fatal("opened a store with an obsolete checkpoint")
			} else if !strings.Contains(err.Error(), tc.oldFile) || !strings.Contains(err.Error(), "fresh store") {
				t.Fatalf("want the incompatible file and fresh store instructions, got %v", err)
			}
			if tc.name == "missing journal" {
				if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("recreated the journal")
				}
			} else if !bytes.Equal(readFile(t, journal), before) {
				t.Fatal("changed the journal")
			}
			if got := checkpointFiles(t, dir); !slices.Equal(got, files) {
				t.Fatalf("changed checkpoints from %v to %v", files, got)
			}
			if string(readFile(t, old)) != `{"version":14}` {
				t.Fatal("rewrote the old checkpoint")
			}
		})
	}
}

// A journal written by an older checkpoint format is refused before the
// torn tail is truncated or any temporary file is swept.
func TestFileStoreRefusesOldFormatJournal(t *testing.T) {
	dir := t.TempDir()
	log := open(t, dir, Options{})
	mustCommit(t, log, runtime.Commit{Tick: 10, Events: events(1, 1, 10), Checkpoint: checkpoint(10, 1)})
	log.Close()
	w := filepath.Join(dir, string(testWorld))
	journal := filepath.Join(w, journalName)
	current := fmt.Sprintf(`"format":%d`, world.CheckpointVersion)
	old := bytes.Replace(readFile(t, journal), []byte(current), []byte(`"format":15`), 1)
	if bytes.Equal(old, readFile(t, journal)) {
		t.Fatal("no format in the journal line")
	}
	writeFile(t, journal, string(old))
	appendFile(t, journal, "{")
	writeFile(t, filepath.Join(w, checkpointsName, "20.ckpt.tmp"), "unfinished")
	files := checkpointFiles(t, dir)
	before := readFile(t, journal)
	if log, err := Open(dir, testWorld, Options{}); err == nil {
		log.Close()
		t.Fatal("opened a store written by checkpoint format 15")
	} else if !strings.Contains(err.Error(), "format 15") || !strings.Contains(err.Error(), "fresh store") {
		t.Fatalf("want the old format and fresh store instructions, got %v", err)
	}
	if !bytes.Equal(readFile(t, journal), before) {
		t.Fatal("changed the journal")
	}
	if got := checkpointFiles(t, dir); !slices.Equal(got, files) {
		t.Fatalf("changed checkpoints from %v to %v", files, got)
	}
}

// Review focus 2: a torn last journal line is truncated at open, never
// half-applied, and the next commit lands at the old cursor + 1.
func TestTornJournalTailIsTruncated(t *testing.T) {
	for _, tail := range []struct{ name, bytes string }{
		{"incomplete line", `{"worldId":"wld_logtest","tick":3,"events":[{"seq":3,`},
		{"complete line that parses with no newline", ""}, // filled below
		{"line that does not parse", "{\"worldId\":\"wld_logt\x00\x00\x00\n"},
		{"zeros", "\x00\x00\x00\x00\x00\x00\x00\x00"},
	} {
		t.Run(tail.name, func(t *testing.T) {
			dir := t.TempDir()
			log := open(t, dir, Options{})
			mustCommit(t, log, runtime.Commit{Tick: 0, Events: events(1, 1, 0), Checkpoint: checkpoint(0, 1)})
			mustCommit(t, log, runtime.Commit{Tick: 1, Events: events(2, 2, 1), Commands: []runtime.CommandRow{row(t, "cmd_filelog0001", 2)}})
			journal := filepath.Join(dir, string(testWorld), "journal.jsonl")
			before := readFile(t, journal)
			log.Close()

			torn := tail.bytes
			if torn == "" {
				// A whole commit written but its newline lost: it never
				// returned, so it is dropped too.
				lines := bytes.Split(bytes.TrimSuffix(before, []byte("\n")), []byte("\n"))
				torn = string(bytes.Replace(lines[len(lines)-1], []byte(`"seq":2`), []byte(`"seq":3`), 1))
			}
			appendFile(t, journal, torn)

			log = open(t, dir, Options{})
			if got := readFile(t, journal); !bytes.Equal(got, before) {
				t.Fatalf("journal after open is %d bytes, want the %d bytes before the torn tail", len(got), len(before))
			}
			if c := log.Cursor(testWorld); c != 2 {
				t.Fatalf("cursor %d after a torn tail, want 2", c)
			}
			if seqs := eventSeqs(t, log); !slices.Equal(seqs, []contracts.EventSeq{1, 2}) {
				t.Fatalf("events %v after a torn tail", seqs)
			}
			if _, ok, _ := log.Command(t.Context(), "cmd_filelog0001"); !ok {
				t.Fatal("the commit before the torn tail lost its row")
			}
			mustCommit(t, log, runtime.Commit{Tick: 3, Events: events(3, 3, 3)})
			log.Close()

			// The truncation was physical: the commit after it reads back.
			log = open(t, dir, Options{})
			if seqs := eventSeqs(t, log); !slices.Equal(seqs, []contracts.EventSeq{1, 2, 3}) {
				t.Fatalf("events %v after a commit on a truncated journal", seqs)
			}
			log.Close()
		})
	}
}

// Review focus 2: a checkpoint file no journal line names (the process died
// between the rename and the journal append) is neither listed nor kept.
func TestOrphanCheckpointIsIgnored(t *testing.T) {
	dir := t.TempDir()
	log := open(t, dir, Options{})
	mustCommit(t, log, runtime.Commit{Tick: 0, Events: events(1, 1, 0), Checkpoint: checkpoint(0, 1)})
	log.Close()

	hookErr := errors.New("injected: killed after the checkpoint file")
	log = open(t, dir, Options{AfterCheckpointFile: func() error { return hookErr }})
	err := log.Commit(t.Context(), runtime.Commit{WorldID: testWorld, Tick: 10, Events: events(2, 2, 10), Checkpoint: checkpoint(10, 2)})
	if !errors.Is(err, hookErr) {
		t.Fatalf("commit with a failing AfterCheckpointFile: %v", err)
	}
	if got := checkpointFiles(t, dir); !slices.Equal(got, []string{"0.ckpt", "10.ckpt"}) {
		t.Fatalf("checkpoint files after the hook %v, want the orphan 10.ckpt beside 0.ckpt", got)
	}
	// The failed log refuses further commits; a restart recovers.
	if err := log.Commit(t.Context(), runtime.Commit{WorldID: testWorld, Tick: 11, Events: events(2, 2, 11)}); err == nil {
		t.Fatal("a log whose commit failed accepted another commit")
	}
	log.Close()
	// A temp file left by a write that died before its rename goes too.
	writeFile(t, filepath.Join(dir, string(testWorld), "checkpoints", "20.ckpt.tmp"), "{")

	log = open(t, dir, Options{})
	if got := checkpointFiles(t, dir); !slices.Equal(got, []string{"0.ckpt"}) {
		t.Fatalf("checkpoint files after reopen %v, want 0.ckpt alone", got)
	}
	if cp := latest(t, log); cp.Tick != 0 || cp.EventCursor != 1 {
		t.Fatalf("latest checkpoint %+v, want the tick-0 one", cp)
	}
	if c := log.Cursor(testWorld); c != 1 {
		t.Fatalf("cursor %d, want 1", c)
	}
	mustCommit(t, log, runtime.Commit{Tick: 10, Events: events(2, 2, 10), Checkpoint: checkpoint(10, 2)})
	if cp := latest(t, log); cp.Tick != 10 {
		t.Fatalf("latest checkpoint %+v after recommitting tick 10", cp)
	}
	log.Close()
}

// Review focus 1 (D3): the journal line is durable but Commit reports a
// failure. The log refuses further commits, and a reopened log holds the
// commit, so the restart replays it.
func TestAckLostAfterJournalWriteIsRecovered(t *testing.T) {
	dir := t.TempDir()
	hookErr := errors.New("injected: acknowledgement lost")
	log := open(t, dir, Options{AfterJournalWrite: func() error { return hookErr }})
	err := log.Commit(t.Context(), runtime.Commit{WorldID: testWorld, Tick: 0, Events: events(1, 2, 0),
		Commands: []runtime.CommandRow{row(t, "cmd_filelog0001", 1)}, Checkpoint: checkpoint(0, 2)})
	if !errors.Is(err, hookErr) {
		t.Fatalf("commit with a failing AfterJournalWrite: %v", err)
	}
	for _, retry := range []runtime.Commit{
		{WorldID: testWorld, Tick: 0, Events: events(1, 2, 0)}, // the same seqs again
		{WorldID: testWorld, Tick: 1, Events: events(3, 3, 1)}, // the next seqs
	} {
		if err := log.Commit(t.Context(), retry); err == nil {
			t.Fatalf("a log whose commit failed accepted seq %d", retry.Events[0].Seq)
		}
	}
	log.Close()

	log = open(t, dir, Options{})
	if c := log.Cursor(testWorld); c != 2 {
		t.Fatalf("reopened cursor %d, want 2", c)
	}
	if seqs := eventSeqs(t, log); !slices.Equal(seqs, []contracts.EventSeq{1, 2}) {
		t.Fatalf("reopened events %v", seqs)
	}
	if r, ok, _ := log.Command(t.Context(), "cmd_filelog0001"); !ok || r.FirstSeq != 1 {
		t.Fatalf("reopened row %+v (%v)", r, ok)
	}
	if cp := latest(t, log); cp.Tick != 0 || cp.EventCursor != 2 {
		t.Fatalf("reopened checkpoint %+v", cp)
	}
	mustCommit(t, log, runtime.Commit{Tick: 1, Events: events(3, 3, 1)})
	log.Close()
}

// The checkpoint file and its directory are fsynced before the journal line
// is written, and the journal before Commit returns.
func TestCommitFsyncsBeforeItsHooks(t *testing.T) {
	dir := t.TempDir()
	var synced []string
	saved := syncFile
	syncFile = func(f *os.File) error {
		synced = append(synced, f.Name())
		return saved(f)
	}
	t.Cleanup(func() { syncFile = saved })
	w := filepath.Join(dir, string(testWorld))
	var atCheckpoint, atJournal []string
	log := open(t, dir, Options{
		AfterCheckpointFile: func() error { atCheckpoint = slices.Clone(synced); return nil },
		AfterJournalWrite:   func() error { atJournal = slices.Clone(synced); return nil },
	})
	// Open makes the new world directory's entry durable in its parent,
	// then the journal's entry in the world directory.
	if !slices.Equal(synced, []string{dir, w}) {
		t.Fatalf("Open synced %v, want the parent directory then the world directory", synced)
	}
	synced = nil
	mustCommit(t, log, runtime.Commit{Tick: 10, Events: events(1, 1, 10), Checkpoint: checkpoint(10, 1)})
	tmp, cpDir, journal := filepath.Join(w, "checkpoints", "10.ckpt.tmp"), filepath.Join(w, "checkpoints"), filepath.Join(w, "journal.jsonl")
	if !slices.Equal(atCheckpoint, []string{tmp, cpDir}) {
		t.Fatalf("synced by AfterCheckpointFile: %v, want the temp file then its directory", atCheckpoint)
	}
	if !slices.Equal(atJournal, []string{tmp, cpDir, journal}) {
		t.Fatalf("synced by AfterJournalWrite: %v, want the journal after the checkpoint", atJournal)
	}
	synced = nil
	mustCommit(t, log, runtime.Commit{Tick: 11, Events: events(2, 2, 11)})
	if !slices.Equal(synced, []string{journal}) {
		t.Fatalf("an event commit synced %v, want the journal", synced)
	}
}

// Review focus 1: the journal's fsync fails after its write. Commit fails,
// the log refuses later commits, and a reopened log holds the line.
func TestJournalFsyncFailureFailsTheLog(t *testing.T) {
	dir := t.TempDir()
	syncErr := errors.New("injected: fsync failed")
	saved := syncFile
	syncFile = func(f *os.File) error {
		if filepath.Base(f.Name()) == "journal.jsonl" {
			return syncErr
		}
		return saved(f)
	}
	t.Cleanup(func() { syncFile = saved })
	log := open(t, dir, Options{})
	err := log.Commit(t.Context(), runtime.Commit{WorldID: testWorld, Tick: 0, Events: events(1, 1, 0), Checkpoint: checkpoint(0, 1)})
	if !errors.Is(err, syncErr) {
		t.Fatalf("commit whose journal fsync fails: %v", err)
	}
	if err := log.Commit(t.Context(), runtime.Commit{WorldID: testWorld, Tick: 1, Events: events(1, 1, 1)}); !errors.Is(err, ErrFailed) {
		t.Fatalf("commit after a failed fsync: %v, want ErrFailed", err)
	}
	log.Close()
	syncFile = saved

	log = open(t, dir, Options{})
	if c := log.Cursor(testWorld); c != 1 {
		t.Fatalf("reopened cursor %d, want the written line's 1", c)
	}
	if cp := latest(t, log); cp.Tick != 0 {
		t.Fatalf("reopened checkpoint %+v", cp)
	}
	log.Close()
}

func TestSecondOpenIsRefused(t *testing.T) {
	dir := t.TempDir()
	log := open(t, dir, Options{})
	mustCommit(t, log, runtime.Commit{Tick: 0, Events: events(1, 1, 0), Checkpoint: checkpoint(0, 1)})
	if second, err := Open(dir, testWorld, Options{}); !errors.Is(err, ErrLocked) {
		if second != nil {
			second.Close()
		}
		t.Fatalf("second Open of %s: %v, want ErrLocked", testWorld, err)
	}
	other := open(t, dir, Options{}, "wld_another")
	if c := other.Cursor("wld_another"); c != 0 {
		t.Fatalf("another world's cursor %d", c)
	}
	other.Close()
	// The refused Open left the holder's log intact.
	mustCommit(t, log, runtime.Commit{Tick: 1, Events: events(2, 2, 1)})
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatalf("a second Close: %v", err)
	}
	if err := log.Commit(t.Context(), runtime.Commit{WorldID: testWorld, Tick: 2, Events: events(3, 3, 2)}); !errors.Is(err, ErrClosed) {
		t.Fatalf("commit on a closed log: %v, want ErrClosed", err)
	}
	// Close released the lock.
	log = open(t, dir, Options{})
	if c := log.Cursor(testWorld); c != 2 {
		t.Fatalf("cursor %d after reopen, want 2", c)
	}
	log.Close()
}

// Only a torn last line is repaired. Any other damage refuses to open, names
// the journal line, and leaves the store untouched (D8).
func TestCorruptJournalRefusesToOpen(t *testing.T) {
	for _, c := range []struct {
		name  string
		edit  func(t *testing.T, worldDir string, lines [][]byte)
		error string
	}{
		{"a line before the last does not parse", func(t *testing.T, w string, lines [][]byte) {
			lines[1] = []byte(`{"worldId":"wld_logtest","tick":1,"ev`)
			writeLines(t, w, lines)
		}, "line 2"},
		{"the last line repeats a seq", func(t *testing.T, w string, lines [][]byte) {
			writeLines(t, w, append(lines, lines[0]))
		}, "line 4"},
		{"a whole last line that is valid JSON but does not decode", func(t *testing.T, w string, lines [][]byte) {
			// A finished, newline-terminated write is a committed tick (D8):
			// an unknown member refuses rather than truncates.
			lines[2] = append([]byte(`{"extra":1,`), lines[2][1:]...)
			writeLines(t, w, lines)
		}, "line 3"},
		{"a complete line omits its event list", func(t *testing.T, w string, lines [][]byte) {
			lines[2] = []byte(`{"worldId":"wld_logtest","tick":10,"commands":[]}`)
			writeLines(t, w, lines)
		}, "line 3"},
		{"a complete line contains neither events nor checkpoint", func(t *testing.T, w string, lines [][]byte) {
			lines[2] = []byte(`{"worldId":"wld_logtest","tick":10,"events":[],"commands":[]}`)
			writeLines(t, w, lines)
		}, "line 3"},
		{"a checkpoint cursor disagrees with its journal", func(t *testing.T, w string, lines [][]byte) {
			lines[2] = bytes.Replace(lines[2], []byte(`"eventCursor":4`), []byte(`"eventCursor":3`), 1)
			writeLines(t, w, lines)
		}, "line 3"},
		{"a line names another world", func(t *testing.T, w string, lines [][]byte) {
			lines[2] = bytes.Replace(lines[2], []byte(`"worldId":"wld_logtest"`), []byte(`"worldId":"wld_another"`), 1)
			writeLines(t, w, lines)
		}, "line 3"},
		{"a journal entry names an old checkpoint", func(t *testing.T, w string, lines [][]byte) {
			lines[0] = bytes.Replace(lines[0], []byte("0.ckpt"), []byte("0.json"), 1)
			writeLines(t, w, lines)
		}, "fresh store"},
		{"the latest checkpoint file is missing", func(t *testing.T, w string, _ [][]byte) {
			if err := os.Remove(filepath.Join(w, "checkpoints", "10.ckpt")); err != nil {
				t.Fatal(err)
			}
		}, "10.ckpt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			log := open(t, dir, Options{})
			mustCommit(t, log, runtime.Commit{Tick: 0, Events: events(1, 1, 0), Checkpoint: checkpoint(0, 1)})
			mustCommit(t, log, runtime.Commit{Tick: 1, Events: events(2, 3, 1)})
			mustCommit(t, log, runtime.Commit{Tick: 10, Events: events(4, 4, 10), Checkpoint: checkpoint(10, 4)})
			log.Close()
			w := filepath.Join(dir, string(testWorld))
			journal := filepath.Join(w, "journal.jsonl")
			c.edit(t, w, bytes.Split(bytes.TrimSuffix(readFile(t, journal), []byte("\n")), []byte("\n")))
			damaged := readFile(t, journal)
			files := checkpointFiles(t, dir)

			for range 2 { // the second attempt shows the refusal released the lock
				log, err := Open(dir, testWorld, Options{})
				if err == nil {
					log.Close()
					t.Fatal("a damaged store opened")
				}
				if errors.Is(err, ErrLocked) || !bytes.Contains([]byte(err.Error()), []byte(c.error)) {
					t.Fatalf("open error %q, want one naming %q", err, c.error)
				}
			}
			if got := readFile(t, journal); !bytes.Equal(got, damaged) {
				t.Fatal("a refused open changed the journal")
			}
			if got := checkpointFiles(t, dir); !slices.Equal(got, files) {
				t.Fatalf("a refused open changed the checkpoint files: %v, was %v", got, files)
			}
		})
	}
}

// Commits refused before anything is written leave the log usable and the
// files untouched.
func TestRefusedCommitWritesNothing(t *testing.T) {
	dir := t.TempDir()
	log := open(t, dir, Options{})
	mustCommit(t, log, runtime.Commit{Tick: 10, Events: events(1, 1, 10), Checkpoint: checkpoint(10, 1)})
	journal := filepath.Join(dir, string(testWorld), "journal.jsonl")
	before := readFile(t, journal)
	cp10 := readFile(t, filepath.Join(dir, string(testWorld), "checkpoints", "10.ckpt"))

	again := checkpoint(10, 2)
	again.State = []byte(`{"overwritten":true}`)
	for _, c := range []struct {
		name   string
		commit runtime.Commit
	}{
		{"another world", runtime.Commit{WorldID: "wld_another", Tick: 11, Events: events(2, 2, 11)}},
		{"an event naming another world", runtime.Commit{WorldID: testWorld, Tick: 11, Events: func() []contracts.WorldEvent {
			e := events(2, 2, 11)
			e[0].WorldID = "wld_another"
			return e
		}()}},
		{"a checkpoint at an already named tick", runtime.Commit{WorldID: testWorld, Tick: 10, Events: events(2, 2, 10), Checkpoint: again}},
		{"a checkpoint below the latest", runtime.Commit{WorldID: testWorld, Tick: 5, Events: events(2, 2, 5), Checkpoint: checkpoint(5, 2)}},
		{"a seq gap", runtime.Commit{WorldID: testWorld, Tick: 11, Events: events(3, 3, 11), Checkpoint: checkpoint(20, 3)}},
	} {
		if err := log.Commit(t.Context(), c.commit); err == nil {
			t.Fatalf("%s: commit accepted", c.name)
		}
		if got := readFile(t, journal); !bytes.Equal(got, before) {
			t.Fatalf("%s: the refused commit changed the journal", c.name)
		}
		if got := checkpointFiles(t, dir); !slices.Equal(got, []string{"10.ckpt"}) {
			t.Fatalf("%s: checkpoint files %v", c.name, got)
		}
	}
	if got := readFile(t, filepath.Join(dir, string(testWorld), "checkpoints", "10.ckpt")); !bytes.Equal(got, cp10) {
		t.Fatal("a refused commit rewrote 10.ckpt")
	}
	mustCommit(t, log, runtime.Commit{Tick: 11, Events: events(2, 2, 11)})
	log.Close()
}

func TestOpenRefusesBadOptions(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		world contracts.WorldID
		opts  Options
	}{
		{testWorld, Options{CheckpointsKept: -1}},
		{"", Options{}},
		{"../wld_up", Options{}},
		{"wld_a/b", Options{}},
	} {
		if log, err := Open(dir, c.world, c.opts); err == nil {
			log.Close()
			t.Fatalf("Open(%q, %+v) succeeded", c.world, c.opts)
		}
	}
}

// BenchmarkCommit measures one commit's latency: an event tick, and a
// checkpoint tick with a 1 MiB state (two more fsyncs: the file and the
// directory). "nosync" swaps the fsync for a no-op to show its share.
func BenchmarkCommit(b *testing.B) {
	state := bytes.Repeat([]byte("x"), 1<<20)
	state[0], state[len(state)-1] = '"', '"'
	for _, sync := range []bool{true, false} {
		for _, shape := range []string{"events", "checkpoint"} {
			name := shape + "/fsync"
			if !sync {
				name = shape + "/nosync"
			}
			b.Run(name, func(b *testing.B) {
				if !sync {
					saved := syncFile
					syncFile = func(*os.File) error { return nil }
					b.Cleanup(func() { syncFile = saved })
				}
				log, err := Open(b.TempDir(), testWorld, Options{})
				if err != nil {
					b.Fatal(err)
				}
				defer log.Close()
				seq := contracts.EventSeq(1)
				tick := contracts.Tick(0)
				b.ResetTimer()
				for b.Loop() {
					c := runtime.Commit{WorldID: testWorld, Tick: tick, Events: events(seq, seq+2, tick)}
					if shape == "checkpoint" {
						c.Checkpoint = &runtime.Checkpoint{Tick: tick, EventCursor: contracts.EventCursor(seq + 2), Format: world.CheckpointVersion, State: state}
					}
					if err := log.Commit(b.Context(), c); err != nil {
						b.Fatal(err)
					}
					seq += 3
					tick++
				}
			})
		}
	}
}

func open(t *testing.T, dir string, opts Options, worldID ...contracts.WorldID) *Log {
	t.Helper()
	w := testWorld
	if len(worldID) > 0 {
		w = worldID[0]
	}
	log, err := Open(dir, w, opts)
	if err != nil {
		t.Fatalf("Open(%s): %v", w, err)
	}
	t.Cleanup(func() { log.Close() })
	return log
}

func mustCommit(t *testing.T, log *Log, c runtime.Commit) {
	t.Helper()
	c.WorldID = testWorld
	if err := log.Commit(t.Context(), c); err != nil {
		t.Fatalf("commit at tick %d: %v", c.Tick, err)
	}
}

func events(from, to contracts.EventSeq, tick contracts.Tick) []contracts.WorldEvent {
	var out []contracts.WorldEvent
	for seq := from; seq <= to; seq++ {
		out = append(out, contracts.WorldEvent{Seq: seq, WorldID: testWorld, Tick: tick, SimMillis: contracts.SimMillis(tick) * 100,
			WallUnixMillis: 1_796_637_600_000, SubjectIDs: []contracts.EntityID{}, Payload: contracts.WorldEventPayload{
				SimulationStateChangedEvent: &contracts.SimulationStateChangedEvent{State: contracts.SimulationStateRunning, Reason: fmt.Sprintf("filelog %d", seq)}}})
	}
	return out
}

func row(t *testing.T, id contracts.CommandID, firstSeq contracts.EventSeq) runtime.CommandRow {
	t.Helper()
	cmd := contracts.ActionCommand{CommandID: id, WorldID: testWorld, CreatureID: "ent_000001", Issuer: contracts.CommandIssuerTestScript,
		ExpiresAtTick: 10, IssuedAtUnixMillis: 1_796_637_600_000, Action: contracts.ActionParams{DigParams: &contracts.DigParams{Cell: contracts.BlockPos{X: 1, Y: 2, Z: 3}}}}
	out := contracts.ActionOutcome{CommandID: id, WorldID: testWorld, CreatureID: "ent_000001", Kind: contracts.ActionKindDig,
		Status: contracts.ActionStatusAccepted, AppliedTick: 0, EventSeqs: []contracts.EventSeq{firstSeq}}
	return runtime.CommandRow{Command: cmd, Outcome: out, FirstSeq: firstSeq}
}

func checkpoint(tick contracts.Tick, cursor contracts.EventCursor) *runtime.Checkpoint {
	return &runtime.Checkpoint{Tick: tick, EventCursor: cursor, Format: world.CheckpointVersion, State: fmt.Appendf(nil, "binary\x00\xff%d", tick)}
}

func latest(t *testing.T, log *Log) runtime.Checkpoint {
	t.Helper()
	cp, ok, err := log.LatestCheckpoint(t.Context(), testWorld)
	if err != nil || !ok {
		t.Fatalf("LatestCheckpoint: %v (%v)", err, ok)
	}
	return cp
}

func eventSeqs(t *testing.T, log *Log) []contracts.EventSeq {
	t.Helper()
	got, _, err := log.After(t.Context(), testWorld, 0, 1_000)
	if err != nil {
		t.Fatal(err)
	}
	var seqs []contracts.EventSeq
	for _, e := range got {
		seqs = append(seqs, e.Seq)
	}
	return seqs
}

// checkpointFiles lists the world's checkpoints directory, sorted by tick.
func checkpointFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, string(testWorld), "checkpoints"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	// Tick names sort by length first: 0.ckpt, 10.ckpt, 20.ckpt.
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b)) })
	return names
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func appendFile(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func writeLines(t *testing.T, worldDir string, lines [][]byte) {
	t.Helper()
	writeFile(t, filepath.Join(worldDir, "journal.jsonl"), string(append(bytes.Join(lines, []byte("\n")), '\n')))
}

func TestMissingJournalPreservesCheckpoints(t *testing.T) {
	dir := t.TempDir()
	log := open(t, dir, Options{})
	mustCommit(t, log, runtime.Commit{Tick: 0, Events: events(1, 1, 0), Checkpoint: checkpoint(0, 1)})
	log.Close()
	w := filepath.Join(dir, string(testWorld))
	journal := filepath.Join(w, "journal.jsonl")
	state := filepath.Join(w, "checkpoints", "0.ckpt")
	before := readFile(t, state)
	if err := os.Remove(journal); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		log, err := Open(dir, testWorld, Options{})
		if err == nil {
			log.Close()
			t.Fatal("opened empty log despite retained checkpoint")
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected missing journal: %v", err)
		}
		if _, err := os.Stat(journal); !errors.Is(err, os.ErrNotExist) || !bytes.Equal(readFile(t, state), before) {
			t.Fatal("open recreated journal or changed checkpoint")
		}
	}
}

func TestEmptyOrTornJournalPreservesCheckpoints(t *testing.T) {
	for _, tc := range []struct{ name, tail string }{{"empty", ""}, {"unterminated", "{"}, {"malformed", "{\n"}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			log := open(t, dir, Options{})
			mustCommit(t, log, runtime.Commit{Tick: 0, Events: events(1, 1, 0), Checkpoint: checkpoint(0, 1)})
			mustCommit(t, log, runtime.Commit{Tick: 10, Checkpoint: checkpoint(10, 1)})
			log.Close()

			w := filepath.Join(dir, string(testWorld))
			journal := filepath.Join(w, journalName)
			writeFile(t, journal, tc.tail)
			for range 2 {
				log, err := Open(dir, testWorld, Options{})
				if err == nil {
					log.Close()
					t.Fatal("opened empty log despite multiple retained checkpoints")
				}
				if !strings.Contains(err.Error(), "multiple checkpoints") {
					t.Fatal(err)
				}
				if string(readFile(t, journal)) != tc.tail {
					t.Fatal("open changed journal")
				}
				for _, tick := range []contracts.Tick{0, 10} {
					state := readFile(t, filepath.Join(w, checkpointsName, fileName(tick)))
					if !bytes.Equal(state, checkpoint(tick, 1).State) {
						t.Fatalf("open changed checkpoint at tick %d", tick)
					}
				}
			}
		})
	}
}

func TestFirstCommitOrphanIsIgnored(t *testing.T) {
	for _, tail := range []string{"", "{"} {
		dir := t.TempDir()
		hookErr := errors.New("injected: killed after the first checkpoint file")
		log := open(t, dir, Options{AfterCheckpointFile: func() error { return hookErr }})
		first := runtime.Commit{WorldID: testWorld, Tick: 0, Events: events(1, 1, 0), Checkpoint: checkpoint(0, 1)}
		if err := log.Commit(t.Context(), first); !errors.Is(err, hookErr) {
			t.Fatalf("first commit: %v", err)
		}
		log.Close()
		journal := filepath.Join(dir, string(testWorld), journalName)
		appendFile(t, journal, tail)
		log = open(t, dir, Options{})
		if len(checkpointFiles(t, dir)) != 0 || len(readFile(t, journal)) != 0 {
			t.Fatalf("orphan or torn first line survived recovery with tail %q", tail)
		}
		mustCommit(t, log, first)
		log.Close()
	}
}

// fiveCheckpoints commits checkpoints at ticks 0, 10, 20, 30 and 40, one
// event each, and closes the log: the files left are 20, 30 and 40.
func fiveCheckpoints(t *testing.T, dir string) {
	t.Helper()
	log := open(t, dir, Options{})
	for i := range 5 {
		tick := contracts.Tick(10 * i)
		seq := contracts.EventSeq(i + 1)
		mustCommit(t, log, runtime.Commit{Tick: tick, Events: events(seq, seq, tick), Checkpoint: checkpoint(tick, contracts.EventCursor(seq))})
	}
	log.Close()
}

// A crash leaves at most one checkpoint file above the journal's newest: the
// commit in flight, which failed the log, and Open sweeps it before the next
// commit. Two or more mean durable journal lines were lost (an older journal
// restored over newer checkpoints): Open refuses and deletes nothing.
func TestJournalRollbackRefusesToOpen(t *testing.T) {
	for _, tail := range []struct{ name, bytes string }{
		{"at a line boundary", ""},
		{"inside a line", `{"worldId":"wld_logtest","tick":30,"ev`},
	} {
		t.Run(tail.name, func(t *testing.T) {
			dir := t.TempDir()
			fiveCheckpoints(t, dir)
			w := filepath.Join(dir, string(testWorld))
			journal := filepath.Join(w, journalName)
			lines := bytes.SplitAfter(readFile(t, journal), []byte("\n"))
			// Keep the lines for ticks 0, 10 and 20: two acknowledged commits,
			// whose checkpoints 30 and 40 are still on disk, are gone.
			writeFile(t, journal, string(bytes.Join(lines[:3], nil))+tail.bytes)
			damaged := readFile(t, journal)
			files := checkpointFiles(t, dir)

			for range 2 { // the second attempt shows the refusal released the lock
				log, err := Open(dir, testWorld, Options{})
				if err == nil {
					log.Close()
					t.Fatalf("a rolled-back journal opened at cursor %d", log.Cursor(testWorld))
				}
				if errors.Is(err, ErrLocked) || !strings.Contains(err.Error(), "multiple checkpoints") {
					t.Fatalf("open error %q, want a refusal naming multiple checkpoints", err)
				}
			}
			if got := readFile(t, journal); !bytes.Equal(got, damaged) {
				t.Fatal("a refused open changed the journal")
			}
			if got := checkpointFiles(t, dir); !slices.Equal(got, files) {
				t.Fatalf("a refused open changed the checkpoint files: %v, was %v", got, files)
			}
		})
	}
}

// The refusal above must not catch a plain crash: one orphan above a full
// retention window, beside a file past retention that a failed best-effort
// sweep left and a temp file, opens and is swept.
func TestCrashOrphanAboveRetentionIsSwept(t *testing.T) {
	for _, tail := range []struct{ name, bytes string }{
		{"before the journal write", ""},
		{"during the journal write", `{"worldId":"wld_logtest","tick":50,"ev`},
	} {
		t.Run(tail.name, func(t *testing.T) {
			dir := t.TempDir()
			fiveCheckpoints(t, dir)
			hookErr := errors.New("injected: killed after the checkpoint file")
			log := open(t, dir, Options{AfterCheckpointFile: func() error { return hookErr }})
			next := runtime.Commit{WorldID: testWorld, Tick: 50, Events: events(6, 6, 50), Checkpoint: checkpoint(50, 6)}
			if err := log.Commit(t.Context(), next); !errors.Is(err, hookErr) {
				t.Fatalf("commit with a failing AfterCheckpointFile: %v", err)
			}
			log.Close()
			w := filepath.Join(dir, string(testWorld))
			appendFile(t, filepath.Join(w, journalName), tail.bytes)
			writeFile(t, filepath.Join(w, checkpointsName, "10.ckpt"), `{"filelog":10}`)
			writeFile(t, filepath.Join(w, checkpointsName, "60.ckpt.tmp"), "{")

			log = open(t, dir, Options{})
			if got, want := checkpointFiles(t, dir), []string{"20.ckpt", "30.ckpt", "40.ckpt"}; !slices.Equal(got, want) {
				t.Fatalf("checkpoint files after reopen %v, want %v", got, want)
			}
			if cp := latest(t, log); cp.Tick != 40 || log.Cursor(testWorld) != 5 {
				t.Fatalf("latest checkpoint %+v at cursor %d, want tick 40 at 5", cp, log.Cursor(testWorld))
			}
			mustCommit(t, log, next)
			log.Close()
		})
	}
}
