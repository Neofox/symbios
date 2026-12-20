package main

import (
	"cmp"
	"errors"
	"io"
	"runtime"
	"slices"
	"sync"

	c "symbios/generated/go/contracts"
)

// Every paired control, vegetation matrix and repeat occupies consecutive
// rows of the same family, case and seed. A worker owns the entire interval.
type suiteBatch struct {
	start, end int
	ticks      c.Tick
}

func suiteBatches(rows []c.LabSuiteRow) []suiteBatch {
	var batches []suiteBatch
	for i := 0; i < len(rows); {
		key := rows[i].Key
		b := suiteBatch{start: i}
		for i < len(rows) {
			next := rows[i].Key
			if next.Family != key.Family || next.CaseID != key.CaseID || next.Seed != key.Seed {
				break
			}
			b.ticks += rows[i].DurationTicks
			i++
		}
		b.end = i
		batches = append(batches, b)
	}
	return batches
}

// Progress may be an unsynchronized buffer. Keep complete writes together.
type suiteLog struct {
	mu  sync.Mutex
	dst io.Writer
}

func (w *suiteLog) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.dst.Write(p)
}

func (s *suiteRunner) full(workers int) error {
	offset := len(quickChecks())
	rows := s.result.Rows[offset:]
	batches := suiteBatches(rows)
	if len(batches) == 0 {
		return nil
	}
	workers = min(workers, len(batches))
	if workers > 1 {
		// Schedule long jobs early without changing report or within-case order.
		slices.SortStableFunc(batches, func(a, b suiteBatch) int { return cmp.Compare(b.ticks, a.ticks) })
	}
	log := &suiteLog{dst: s.log}
	days := max(1, runtime.GOMAXPROCS(0)/workers)
	var mu sync.Mutex
	var wg sync.WaitGroup
	errs := make([]error, len(rows))
	for range workers {
		wg.Go(func() {
			local := *s
			local.log = log
			local.maxDayWorkers = days
			for {
				mu.Lock()
				if len(batches) == 0 {
					mu.Unlock()
					return
				}
				b := batches[0]
				batches = batches[1:]
				mu.Unlock()
				local.result.Rows = rows[b.start:b.end:b.end]
				if err := local.runBatch(offset+b.start, len(s.result.Rows)); err != nil {
					// Stop assigning work on invalid evidence. Drain active
					// batches before publishing the partial report.
					errs[b.start] = err
					mu.Lock()
					batches = nil
					mu.Unlock()
					return
				}
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}
