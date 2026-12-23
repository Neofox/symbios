package gatekeeper

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"symbios/generated/go/contracts"
)

// Diary is where the gatekeeper writes down each thing it had done. It fills
// some files one after the other, and the oldest goes.
type Diary struct {
	dir  string
	most int64
	file *os.File
	size int64
}

const (
	diaryBytes = 20 << 20 // of one file
	diaryFiles = 10       // that are kept
)

func diaryName(n int) string {
	if n == 0 {
		return "diary.jsonl"
	}
	return fmt.Sprintf("diary.%d.jsonl", n)
}

// OpenDiary goes on with the diary in dir. It returns the last replies in it, so
// that a gatekeeper that was started again does nothing twice either.
func OpenDiary(dir string) (*Diary, []contracts.DeskReply, error) {
	d := &Diary{dir: dir, most: diaryBytes}
	var last []contracts.DeskReply
	for _, n := range []int{1, 0} {
		f, err := os.Open(filepath.Join(dir, diaryName(n)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, nil, err
		}
		lines := bufio.NewScanner(f)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			var e entry
			if json.Unmarshal(lines.Bytes(), &e) == nil && e.Reply.ID != "" { // a crash can leave half a line
				last = append(last, e.Reply)
				last = last[max(0, len(last)-remembers):]
			}
		}
		err = errors.Join(lines.Err(), f.Close())
		if err != nil {
			return nil, nil, err
		}
	}
	return d, last, d.open()
}

func (d *Diary) open() error {
	f, err := os.OpenFile(filepath.Join(d.dir, diaryName(0)), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	at, err := f.Stat()
	if err != nil {
		return errors.Join(err, f.Close())
	}
	d.file, d.size = f, at.Size()
	return nil
}

// Write takes one line.
func (d *Diary) Write(line []byte) (int, error) {
	if d.size > 0 && d.size+int64(len(line)) > d.most {
		if err := d.file.Close(); err != nil {
			return 0, err
		}
		for n := diaryFiles - 1; n > 0; n-- {
			if err := os.Rename(filepath.Join(d.dir, diaryName(n-1)), filepath.Join(d.dir, diaryName(n))); err != nil && !errors.Is(err, os.ErrNotExist) {
				return 0, err
			}
		}
		if err := d.open(); err != nil {
			return 0, err
		}
	}
	n, err := d.file.Write(line)
	d.size += int64(n)
	return n, err
}

// Close ends it.
func (d *Diary) Close() error { return d.file.Close() }
