package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

// Open a previously verified workshop trial. The index binds the installed
// island and every command. Only a requested checkpoint is decompressed,
// and RunLabWithInputs authenticates its state before the first projection.
func workshopView(dir string) (fieldView, runtime.WorldData, error) { return tripView("workshop", dir) }

func tripView(trip, dir string) (fieldView, runtime.WorldData, error) {
	if dir == "" {
		return fieldView{}, runtime.WorldData{}, fmt.Errorf("%s view requires -results DIR", trip)
	}
	r, err := readTrip(trip, dir)
	if err != nil {
		return fieldView{}, runtime.WorldData{}, err
	}
	start, err := runtime.LoadLabStart(r.data, labPath(layoutAssets))
	if err != nil {
		return fieldView{}, runtime.WorldData{}, err
	}
	start.Experiment = c.LabExperiment{CaseID: trip, Arm: "single"}
	start.InputDigest = &r.input
	start.RunDigest = &r.in.RunDigest
	for _, w := range r.windows {
		name := checkpointName(w.tick)
		raw, err := workshopFile(filepath.Join(dir, name))
		if err != nil {
			return fieldView{}, runtime.WorldData{}, err
		}
		start.Checkpoints = append(start.Checkpoints, c.LabVegetationCheckpointRef{
			Tick: w.tick, EventCursor: w.cursor, Hash: w.hash, File: name, FileDigest: digest(raw),
			InputDigest: r.input, RunDigest: r.in.RunDigest,
		})
	}
	v := newFieldView(start, r.in)
	v.workshop = r
	return v, r.data, nil
}

// Hash and decode the very same bytes, even if a file changes during a session.
func (r *workshopRun) viewCheckpoint(i int, ref c.LabVegetationCheckpointRef) (*runtime.LabCheckpoint, error) {
	raw, err := workshopFile(filepath.Join(r.dir, checkpointName(r.windows[i].tick)))
	if err != nil {
		return nil, err
	}
	if digest(raw) != ref.FileDigest {
		return nil, errors.New("workshop checkpoint file changed")
	}
	cp, audit, err := r.decodeCheckpoint(i, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	_, err = r.restoreAudit(audit)
	return cp, err
}

func workshopFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, checkpointLimit+1))
	if err != nil || len(raw) == 0 || len(raw) > checkpointLimit {
		return nil, errors.New("invalid workshop checkpoint file")
	}
	return raw, nil
}
