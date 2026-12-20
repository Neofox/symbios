package main

import (
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	c "symbios/generated/go/contracts"
)

const (
	historyFile     = "history.jsonl.gz"
	historyPageRows = 256
)

// Each gzip member is one seekable page. Ordinary gunzip still returns the
// original canonical JSONL stream. Bound memory by a single input row and
// the encoder's window, independent of the number or size of earlier pages.
type historyWriter struct {
	out    io.Writer
	member *gzip.Writer
	rows   int
}

func (w *historyWriter) append(row []byte) error {
	if w.member == nil {
		w.member = gzip.NewWriter(w.out)
	} else if w.rows == historyPageRows {
		if err := w.member.Close(); err != nil {
			return err
		}
		w.member.Reset(w.out)
		w.rows = 0
	}
	w.rows++
	_, err := w.member.Write(append(row, '\n'))
	return err
}

func (w *historyWriter) close() error {
	if w.member == nil {
		return errors.New("missing opening history sample")
	}
	return w.member.Close()
}

type historyStream struct {
	*gzip.Reader
	file *os.File
}

func (h historyStream) Close() error { return errors.Join(h.Reader.Close(), h.file.Close()) }

func openHistory(dir string) (io.ReadCloser, error) {
	f, err := os.Open(filepath.Join(dir, historyFile))
	if err != nil {
		return nil, err
	}
	reader, err := gzip.NewReader(f)
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return historyStream{reader, f}, nil
}

// Publication and replay require the same page boundaries as the viewer.
// A valid concatenated stream can still contain split rows or extra members.
func walkHistoryPages(dir string, count int64, visit func(c.LabHistorySample) error) error {
	f, err := os.Open(filepath.Join(dir, historyFile))
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	for remaining := count; remaining > 0; remaining -= historyPageRows {
		err := scanHistoryMember(reader, min(remaining, historyPageRows), func(_ int64, line []byte) error {
			row, err := c.Decode[c.LabHistorySample](line)
			if err != nil {
				return err
			}
			return visit(row)
		})
		if err != nil {
			return fmt.Errorf("history at sample %d: %w", count-remaining, err)
		}
	}
	if _, err := reader.Peek(1); err != io.EOF {
		return errors.New("unexpected data after last history page")
	}
	return nil
}
