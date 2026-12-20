package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json/v2"
	"fmt"
	"io"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// Estimate only the files whose cadence we know, using the measured opening
// row and compressed checkpoint. Future populations and file sizes vary.
type openingEstimate struct{ history, checkpoints int64 }

func preflightRun(item suiteCase) (out openingEstimate, err error) {
	p, err := buildRun(item.key)
	if err != nil {
		return out, err
	}
	if item.dir == "irrigation/no-dig" {
		p, err = editedPlan(p, 0, forkEdits{drop: "cmd_trial0000"})
		if err != nil {
			return out, err
		}
	}
	if p.key != item.key || p.end != item.ticks {
		return out, fmt.Errorf("builder returned %v at %d, want %v at %d", p.key, p.end, item.key, item.ticks)
	}
	_, err = freezeRun(&p)
	if err != nil {
		return out, err
	}
	cp := &runtime.LabCheckpoint{}
	p.in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{0: cp}
	_, err = runtime.RunLabWithInputs(p.data, 0, p.now, p.in, func(s *world.State, _ []c.WorldEvent) error {
		h, e := sampleHistory(s, &p)
		if e != nil {
			return e
		}
		b, e := c.Encode(h)
		if e != nil {
			return e
		}
		count := int64(p.end/p.period) + 1
		for _, t := range p.samples {
			if t%p.period != 0 {
				count++
			}
		}
		out.history = count * int64(len(b)+1)
		return nil
	})
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(cp, json.Deterministic(true))
	if err != nil {
		return out, err
	}
	var compressed bytes.Buffer
	w := gzip.NewWriter(&compressed)
	if _, err = w.Write(raw); err != nil {
		return out, err
	}
	if err = w.Close(); err != nil {
		return out, err
	}
	out.checkpoints = int64(len(p.checkpoints)) * int64(compressed.Len())
	if slices.Contains(item.checks, "repeat") {
		out.history *= 2
		out.checkpoints *= 2
	}
	return out, nil
}

func preflightSuite(items []suiteCase, log io.Writer) error {
	var total openingEstimate
	for i, item := range items {
		e, err := preflightRun(item)
		if err != nil {
			return fmt.Errorf("preflight %s: %w", item.dir, err)
		}
		total.history += e.history
		total.checkpoints += e.checkpoints
		if _, err = fmt.Fprintf(log, "[%d/%d] %s: raw-history=%d checkpoints=%d bytes\n", i+1, len(items), item.dir, e.history, e.checkpoints); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(log, "%d trajectories at opening sizes: %.2f GiB history before page compression, %.2f GiB compressed checkpoints. Excludes native reports, native checkpoints, CSV and later growth. No phase judgments.\n", len(items), float64(total.history)/(1<<30), float64(total.checkpoints)/(1<<30))
	return err
}
