package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	c "symbios/generated/go/contracts"
)

// A failed scientific condition is different from evidence we cannot verify.
var errUnmet = errors.New("experiment criterion failed")

func runExperiment(args []string, log io.Writer) error {
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	f.SetOutput(log)
	out := f.String("out", "", "new output directory")
	parse := func(required ...*string) error {
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		for _, v := range append(required, out) {
			if *v == "" || f.NArg() != 0 {
				f.Usage()
				return errors.New("missing path or unexpected argument")
			}
		}
		return nil
	}
	switch args[0] {
	case "record":
		family := f.String("family", "", "hydrology, weather, vegetation, workshop, geology or retention")
		name := f.String("case", "", "case name in the selected family")
		arm := f.String("arm", "single", "arm of a paired or matrix experiment")
		seed := f.Int64("seed", 0, "scenario seed (defaults to the fixed seed for installed layouts)")
		if err := parse(family, name, arm); err != nil {
			return err
		}
		p, err := buildRun(c.LabRunKey{Family: c.LabFamily(*family), CaseID: *name, Arm: *arm, Seed: *seed})
		if err != nil {
			return err
		}
		r, err := recordRun(p, *out)
		if err == nil {
			_, err = fmt.Fprintf(log, "Recorded %s/%s/%s seed=%d tick=%d run=%s\n", *family, *name, *arm, r.Key.Seed, r.DurationTicks, r.RunDigest)
		}
		return err
	case "fork":
		parent := f.String("run", "", "complete parent recording")
		cut := f.Int64("at", -1, "last tick to preserve, including admissions")
		cmd := f.String("commands", "", "replacement future commands, one LabCommand per line")
		rain := f.String("rain", "", "replacement future rain, one LabRainInterval per line")
		drop := f.String("drop-command", "", "omit one command submitted strictly after -at")
		if err := parse(parent); err != nil {
			return err
		}
		if *cut < 0 {
			return errors.New("fork requires -at T")
		}
		cmds, err := readSuffix[c.LabCommand](*cmd)
		if err != nil {
			return err
		}
		intervals, err := readSuffix[c.LabRainInterval](*rain)
		if err != nil {
			return err
		}
		if err = forkRun(*parent, c.Tick(*cut), forkEdits{commands: cmds, rain: intervals, drop: c.CommandID(*drop)}, *out); err != nil {
			return err
		}
		_, err = fmt.Fprintf(log, "Forked %s after tick %d into %s\n", *parent, *cut, *out)
		return err
	case "replay":
		dir := f.String("run", "", "recording to verify cold and from checkpoint")
		check := f.String("check", "", "optional irrigation treatment diagnostic: channel_cut")
		if err := parse(dir); err != nil {
			return err
		}
		if *check != "" {
			if *check != "channel_cut" {
				return errors.New("unknown diagnostic")
			}
			failure, err := channelReplay(*dir, *out)
			if err != nil {
				return err
			}
			if failure != nil {
				return fmt.Errorf("%w: %s at tick %d", errUnmet, failure.Rule, failure.Tick)
			}
		} else if err := replayRun(*dir, *out); err != nil {
			return err
		}
		_, err := fmt.Fprintf(log, "Verified cold and checkpoint replay of %s\n", *dir)
		return err
	case "compare":
		a := f.String("left", "", "first recording")
		b := f.String("right", "", "second recording")
		exact := f.Bool("exact", false, "require equal physical inputs, events and state")
		if err := parse(a, b); err != nil {
			return err
		}
		d, err := writeComparison(*a, *b, *out, *exact)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(log, "equal=%t changed inputs=%v first difference=%v\n", d.Equal, d.Differences, d.FirstDifference); err != nil {
			return err
		}
		if *exact && !d.Equal {
			return fmt.Errorf("%w: runs differ", errUnmet)
		}
		return nil
	}
	return errors.New("unknown experiment command")
}

func channelReplay(dir, out string) (*c.LabFailure, error) {
	_, index, err := loadRun(dir)
	if err != nil {
		return nil, err
	}
	if index.Key.Family != "hydrology" || index.Key.CaseID != "irrigation" || index.Key.Arm != "treatment" {
		return nil, errors.New("channel_cut requires irrigation treatment")
	}
	var a *trial
	if err = replayPhysical(dir, out, &a); err != nil {
		return nil, err
	}
	if a == nil {
		return nil, errors.New("missing irrigation audit")
	}
	if v := a.report.FirstViolation; v != nil {
		flow := "no flow"
		if tick, ok := a.first["section_inundated"]; ok {
			flow = fmt.Sprintf("first flow tick %d", tick)
		}
		f := c.LabFailure{Rule: v.Invariant, Tick: v.Tick, Observed: fmt.Sprintf("%d completed actions, %s", len(a.actions), flow), Limit: v.Detail}
		raw, err := c.Encode(f)
		if err != nil {
			return nil, err
		}
		return &f, writeEvidence(filepath.Join(out, "failure.json"), append(raw, '\n'))
	}
	return nil, nil
}
