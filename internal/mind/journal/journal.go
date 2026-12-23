// Package journal keeps a creature's life on disk: every input its mind took,
// in order, and now and then the whole mind. An input is on disk before the
// mind acts on it, so whatever moment the program dies, Open brings back a
// mind that knows all it had acted on.
//
// A life is a directory of its own:
//
//   - lock is held while the life is open. A creature has one mind.
//   - mind-<n>.json is the mind after n inputs. The newest two are kept.
//   - life-<n>.jsonl holds the inputs after the first n, one line each. A full
//     one is packed as life-<n>.jsonl.gz and kept for good: it is the record of
//     the life, and the mind itself has no way to read it.
package journal

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"symbios/internal/mind"
)

// ErrLocked refuses a life that another program is living.
var ErrLocked = errors.New("journal: another program lives this life")

// Segment is how many inputs one file holds, some hours of a life.
const Segment = 5000

// Journal is an open life.
type Journal struct {
	dir  string
	lock *os.File
	file *os.File
	from int64 // the inputs before the open file
	n    int64 // all inputs
	err  error // a failed write: only a new Open knows what is on disk
}

// line is one input and its number, from 1.
type line struct {
	N  int64      `json:"n"`
	In mind.Input `json:"in"`
}

// Open brings back the life in dir, or begins an empty one. A mind that was
// never born has Version 0.
func Open(dir string) (_ *Journal, _ *mind.Mind, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	j := &Journal{dir: dir}
	if j.lock, err = os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600); err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			_ = j.Close()
		}
	}()
	if err := syscall.Flock(int(j.lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, nil, fmt.Errorf("%w: %s", ErrLocked, dir)
	}
	saves, err := numbered(dir, "mind-", ".json")
	if err != nil {
		return nil, nil, err
	}
	m := mind.New()
	if n := len(saves); n > 0 {
		j.from = saves[n-1]
		raw, err := os.ReadFile(j.path("mind-%d.json", j.from))
		if err != nil {
			return nil, nil, err
		}
		if m, err = mind.Load(raw); err != nil {
			return nil, nil, err
		}
		if m.Inputs != j.from {
			return nil, nil, fmt.Errorf("journal: the mind after %d inputs says it took %d", j.from, m.Inputs)
		}
	} else if lives, err := numbered(dir, "life-", ".jsonl.gz"); err != nil || len(lives) > 0 {
		return nil, nil, errors.Join(errors.New("journal: a life without its mind"), err)
	}
	j.n = j.from
	name := j.path("life-%d.jsonl", j.from)
	if j.file, err = os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600); err != nil {
		return nil, nil, err
	}
	whole, err := Read(j.file, j.n, func(in mind.Input) error {
		_, err := m.Take(in)
		j.n++
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	// A line cut short by a crash was never acted on.
	if err := j.file.Truncate(whole); err != nil {
		return nil, nil, err
	}
	if _, err := j.file.Seek(whole, io.SeekStart); err != nil {
		return nil, nil, err
	}
	return j, m, syncDir(dir)
}

func (j *Journal) path(format string, n int64) string {
	return filepath.Join(j.dir, fmt.Sprintf(format, n))
}

// Line is one input as a life keeps it: its number, from 1, and what it was.
func Line(n int64, in mind.Input) ([]byte, error) {
	raw, err := json.Marshal(line{n, in}, json.Deterministic(true))
	return append(raw, '\n'), err
}

// Read hands on the inputs of r, which must follow the first n, and returns
// the length of its whole lines.
func Read(r io.Reader, n int64, take func(mind.Input) error) (int64, error) {
	in := bufio.NewReaderSize(r, 1<<20)
	whole := int64(0)
	for {
		raw, err := in.ReadBytes('\n')
		if err == io.EOF {
			return whole, nil
		} else if err != nil {
			return whole, err
		}
		var l line
		if err := json.Unmarshal(raw, &l, json.RejectUnknownMembers(true)); err != nil {
			return whole, fmt.Errorf("journal: input %d is damaged: %w", n+1, err)
		}
		if n++; l.N != n {
			return whole, fmt.Errorf("journal: input %d where %d belongs", l.N, n)
		}
		if err := take(l.In); err != nil {
			return whole, fmt.Errorf("journal: input %d: %w", n, err)
		}
		whole += int64(len(raw))
	}
}

// Pack compresses a finished stretch of a life. Its looks are much alike.
func Pack(raw []byte) ([]byte, error) {
	var packed bytes.Buffer
	z := gzip.NewWriter(&packed)
	if _, err := z.Write(raw); err != nil {
		return nil, err
	}
	err := z.Close()
	return packed.Bytes(), err
}

// Append writes one input down. Only then may the mind take it.
func (j *Journal) Append(in mind.Input) error {
	if j.err != nil {
		return j.err
	}
	raw, err := Line(j.n+1, in)
	if err == nil {
		_, err = j.file.Write(raw)
	}
	if err == nil {
		err = j.file.Sync()
	}
	if err != nil {
		j.err = fmt.Errorf("journal: %w", err)
		return j.err
	}
	j.n++
	return nil
}

// Full says that the open file has had its share, and Save is due.
func (j *Journal) Full() bool { return j.n-j.from >= Segment }

// Save keeps the whole mind, which has taken every input so far, and starts a
// new file. A crash at any point leaves the old or the new state whole.
func (j *Journal) Save(m *mind.Mind) error {
	if j.err != nil {
		return j.err
	}
	if m.Inputs != j.n {
		return fmt.Errorf("journal: a mind of %d inputs in a life of %d", m.Inputs, j.n)
	}
	if j.n == j.from {
		return nil
	}
	err := j.save(m)
	if err != nil {
		j.err = fmt.Errorf("journal: %w", err)
	}
	return j.err
}

func (j *Journal) save(m *mind.Mind) error {
	raw, err := m.Save()
	if err != nil {
		return err
	}
	if err := writeWhole(j.path("mind-%d.json", j.n), raw); err != nil {
		return err
	}
	old := j.from
	next, err := os.OpenFile(j.path("life-%d.jsonl", j.n), os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	done := j.file
	j.file, j.from = next, j.n
	if err := errors.Join(done.Close(), syncDir(j.dir)); err != nil {
		return err
	}
	if err := j.pack(old); err != nil {
		return err
	}
	saves, err := numbered(j.dir, "mind-", ".json")
	if err != nil {
		return err
	}
	for _, n := range saves[:max(0, len(saves)-2)] {
		if err := os.Remove(j.path("mind-%d.json", n)); err != nil {
			return err
		}
	}
	return nil
}

// pack compresses a finished file.
func (j *Journal) pack(from int64) error {
	name := j.path("life-%d.jsonl", from)
	raw, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	packed, err := Pack(raw)
	if err != nil {
		return err
	}
	if err := writeWhole(name+".gz", packed); err != nil {
		return err
	}
	return os.Remove(name)
}

// Close lets go of the life.
func (j *Journal) Close() error {
	var err error
	if j.file != nil {
		err = j.file.Close()
	}
	return errors.Join(err, j.lock.Close())
}

// Relive reads a whole life from its birth, for the record and for checks. It
// needs no lock: what is written is never changed.
func Relive(dir string, take func(mind.Input) error) error {
	packed, err := numbered(dir, "life-", ".jsonl.gz")
	if err != nil {
		return err
	}
	open, err := numbered(dir, "life-", ".jsonl")
	if err != nil {
		return err
	}
	j := &Journal{dir: dir}
	count := func(in mind.Input) error {
		j.n++
		return take(in)
	}
	read := func(name string, unpack bool) error {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		var r io.Reader = f
		if unpack {
			if r, err = gzip.NewReader(f); err != nil {
				return err
			}
		}
		_, err = Read(r, j.n, count)
		return err
	}
	for _, from := range packed {
		if from != j.n {
			return fmt.Errorf("journal: the life after input %d is missing", j.n)
		}
		if err := read(j.path("life-%d.jsonl.gz", from), true); err != nil {
			return err
		}
	}
	for _, from := range open {
		if slices.Contains(packed, from) {
			continue // packed, and a crash kept the original
		}
		if from != j.n {
			return fmt.Errorf("journal: the life after input %d is missing", j.n)
		}
		if err := read(j.path("life-%d.jsonl", from), false); err != nil {
			return err
		}
	}
	return nil
}

// numbered lists the numbers of the files named prefix<n>suffix, ascending.
func numbered(dir, prefix, suffix string) ([]int64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []int64
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), prefix)
		if !ok {
			continue
		}
		if rest, ok = strings.CutSuffix(rest, suffix); !ok {
			continue
		}
		if n, err := strconv.ParseInt(rest, 10, 64); err == nil && n >= 0 {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out, nil
}

// writeWhole writes a file that is either there whole or not at all.
func writeWhole(name string, raw []byte) error {
	tmp := name + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp, name); err != nil {
		return err
	}
	return syncDir(filepath.Dir(name))
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
