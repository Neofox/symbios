package main

import (
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	c "symbios/generated/go/contracts"
)

// Only the final arm can release a matrix's tables. Seasons and island
// compare the native tables of both runs before either can be archived.
// Derive all file paths from the catalogue, never from a submitted path.
func nativeArchiveCases(row *c.LabSuiteRow) []suiteCase {
	if row.Key.Family != "vegetation" || row.Error != nil || (row.Judgment != "passed" && row.Judgment != "failed") {
		return nil
	}
	group := filepath.Dir(row.Directory)
	base := group
	paired := row.Key.CaseID == "seasons" || row.Key.CaseID == "island"
	if paired {
		base = strings.TrimSuffix(group, "-repeat")
	}
	var arms []suiteCase
	for _, item := range fullChecks() {
		if item.key.Family != "vegetation" {
			continue
		}
		armGroup := filepath.Dir(item.dir)
		if paired && armGroup == group+"-repeat" {
			return nil
		}
		if armGroup == group || armGroup == base {
			arms = append(arms, item)
		}
	}
	if len(arms) == 0 || arms[len(arms)-1].key != row.Key || arms[len(arms)-1].dir != row.Directory {
		return nil
	}
	return arms
}

func (s *suiteRunner) compactNative(row *c.LabSuiteRow) error {
	arms := nativeArchiveCases(row)
	if len(arms) == 0 {
		return errors.New("no verified native matrix to compact")
	}
	suite, err := os.OpenRoot(s.root)
	if err != nil {
		return err
	}
	defer suite.Close()
	root, err := suite.OpenRoot("native")
	if err != nil {
		return err
	}
	defer root.Close()
	for _, arm := range arms {
		if err := compactArm(root, arm); err != nil {
			return fmt.Errorf("compact %s: %w", arm.dir, err)
		}
	}
	return nil
}

func compactArm(root *os.Root, arm suiteCase) error {
	dir, err := root.OpenRoot(arm.dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	raw, err := dir.ReadFile("report.json")
	if err != nil {
		return err
	}
	r, err := c.Decode[c.LabReport](raw)
	if err != nil {
		return err
	}
	if r.Vegetation == nil || !r.Vegetation.Complete || r.Experiment.CaseID != arm.key.CaseID ||
		r.Experiment.Arm != arm.key.Arm || r.Seed != arm.key.Seed || r.DurationTicks != arm.ticks {
		return errors.New("unexpected native report")
	}
	hashes := map[string]c.LabDigest{}
	for _, f := range r.Vegetation.Files {
		hashes[f.File] = f.Digest
	}
	for _, name := range []string{"samples.jsonl", "budgets.csv", "causes.csv", "occupancy.csv", "owners.csv", "population.csv", "transfers.csv"} {
		if err := compactTable(dir, name, hashes[name]); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// The report continues to name the uncompressed bytes. Read the new stream
// back through EOF and check its original digest before unlinking the source.
func compactTable(dir *os.Root, name string, want c.LabDigest) (err error) {
	before, err := dir.Lstat(name)
	if err != nil {
		return err
	}
	if !before.Mode().IsRegular() {
		return fmt.Errorf("expected regular file: %s", name)
	}
	in, err := dir.Open(name)
	if err != nil {
		return err
	}
	defer in.Close()
	dst := name + ".gz"
	out, err := dir.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, dir.Remove(dst))
		}
	}()
	gz, err := gzip.NewWriterLevel(out, gzip.BestSpeed)
	if err != nil {
		return errors.Join(err, out.Close())
	}
	_, err = io.Copy(gz, in)
	if err = errors.Join(err, gz.Close(), out.Sync(), out.Close()); err != nil {
		return err
	}
	f, err := dir.Open(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	stream, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(h, stream)
	if err = errors.Join(err, stream.Close()); err != nil {
		return err
	}
	after, err := dir.Lstat(name)
	if err != nil {
		return err
	}
	if hashDigest(h) != want || n != before.Size() || !os.SameFile(before, after) || after.Size() != n || !after.ModTime().Equal(before.ModTime()) {
		return errors.New("changed native table or bad compressed copy")
	}
	return dir.Remove(name)
}
