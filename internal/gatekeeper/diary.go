package gatekeeper

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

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

// Past is what a gatekeeper that was started again has to know of before: its
// last replies, and how much it did on the last day.
type Past struct {
	Replies []contracts.DeskReply
	Day     string
	Count   map[contracts.DeskTask]int
}

// OpenDiary goes on with the diary in dir. It returns what is in it of before,
// so that nothing is done twice and no day has more than its measure.
func OpenDiary(dir string) (*Diary, Past, error) {
	d := &Diary{dir: dir, most: diaryBytes}
	past := Past{Count: map[contracts.DeskTask]int{}}
	for _, n := range []int{1, 0} {
		f, err := os.Open(filepath.Join(dir, diaryName(n)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, past, err
		}
		lines := bufio.NewScanner(f)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			var e entry
			if json.Unmarshal(lines.Bytes(), &e) == nil && e.Reply.ID != "" { // a crash can leave half a line
				past.Replies = append(past.Replies, e.Reply)
				past.Replies = past.Replies[max(0, len(past.Replies)-remembers):]
				if day := e.At.Format(time.DateOnly); day != past.Day {
					past.Day, past.Count = day, map[contracts.DeskTask]int{}
				}
				past.Count[e.Request.Do]++
			}
		}
		err = errors.Join(lines.Err(), f.Close())
		if err != nil {
			return nil, past, err
		}
	}
	return d, past, d.open()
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
