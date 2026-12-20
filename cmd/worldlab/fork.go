package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// A nil suffix keeps the old schedule. A non-nil empty one removes every future input.
type forkEdits struct {
	drop     c.CommandID
	commands []c.LabCommand
	rain     []c.LabRainInterval
}

func readSuffix[T c.Contract](path string) ([]T, error) {
	if path == "" {
		return nil, nil
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	rows := []T{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		if len(rows) >= 4096 {
			return nil, fmt.Errorf("%s exceeds 4096 rows", path)
		}
		v, e := c.Decode[T](s.Bytes())
		if e != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, len(rows)+1, e)
		}
		rows = append(rows, v)
	}
	return rows, s.Err()
}

func editedPlan(p runPlan, at c.Tick, ed forkEdits) (runPlan, error) {
	if at < 0 || at > p.end {
		return p, fmt.Errorf("fork tick %d outside [0,%d]", at, p.end)
	}
	if ed.drop != "" && ed.commands != nil {
		return p, errors.New("choose either -commands or -drop-command")
	}
	if ed.drop != "" {
		idx := slices.IndexFunc(p.in.Commands, func(v c.LabCommand) bool { return v.Command.CommandID == ed.drop })
		if idx < 0 || p.in.Commands[idx].SubmitTick <= at {
			return p, fmt.Errorf("no future command %s after tick %d", ed.drop, at)
		}
		p.in.Commands = slices.Delete(slices.Clone(p.in.Commands), idx, idx+1)
	}
	if ed.commands != nil {
		n := 0
		for n < len(p.in.Commands) && p.in.Commands[n].SubmitTick <= at {
			n++
		}
		cmds := slices.Clone(p.in.Commands[:n:n])
		seen := map[c.CommandID]bool{}
		for _, x := range cmds {
			seen[x.Command.CommandID] = true
		}
		for _, x := range ed.commands {
			a := x.Command
			if x.SubmitTick <= at || x.SubmitTick > p.end || a.WorldID != p.data.Manifest.WorldID || seen[a.CommandID] || len(cmds) >= 4096 {
				return p, fmt.Errorf("invalid suffix command %s at %d", a.CommandID, x.SubmitTick)
			}
			if len(cmds) > 0 {
				prev := cmds[len(cmds)-1]
				if x.SubmitTick < prev.SubmitTick || x.SubmitTick == prev.SubmitTick && (p.key.Family == "workshop" || a.CommandID <= prev.Command.CommandID) {
					return p, errors.New("out-of-order command suffix")
				}
			}
			if p.key.Family == "workshop" && (a.CreatureID != islandWalker || a.ObservedTick != x.SubmitTick-1) {
				return p, errors.New("invalid workshop actor or observation")
			}
			if p.key.Family == "hydrology" || p.key.Family == "geology" {
				want := x.SubmitTick
				crop := p.key.CaseID == "crops" && (a.Action.GatherParams != nil || a.Action.ClearParams != nil)
				dig := (p.key.CaseID == "prospect" || p.key.CaseID == "scarcity") && a.Action.DigParams != nil
				if p.key.Family == "geology" && (dig || crop) {
					want--
				}
				if a.ObservedTick != want {
					return p, fmt.Errorf("command %s must observe tick %d", a.CommandID, want)
				}
			} else if a.ObservedTick > x.SubmitTick {
				return p, errors.New("command cannot observe a future tick")
			}
			seen[a.CommandID] = true
			cmds = append(cmds, x)
		}
		p.in.Commands = cmds
	}
	if ed.rain != nil {
		// Admissions include tick T. Rain, in contrast, integrates [start,T).
		var rain []c.LabRainInterval
		for _, x := range p.in.Rain {
			if x.StartTick < at {
				x.EndTick = min(at, x.EndTick)
				rain = append(rain, x)
			}
		}
		for _, x := range ed.rain {
			if x.StartTick < at || x.EndTick > p.end {
				return p, fmt.Errorf("rain suffix outside [%d,%d)", at, p.end)
			}
			rain = append(rain, x)
		}
		if _, err := world.NewLabRain(rain); err != nil {
			return p, err
		}
		p.in.Rain = rain
	}
	p.in.Resume = nil
	p.in.Checkpoints = nil
	p.in.RunDigest = ""
	return p, nil
}

func forkRun(parent string, at c.Tick, ed forkEdits, out string) error {
	p, index, err := loadRun(parent)
	if err != nil {
		return err
	}
	child, err := editedPlan(p, at, ed)
	if err != nil {
		return err
	}
	proof, err := verifiedPrefix(p, parent, index, at)
	if err != nil {
		return err
	}
	proof.Edited = ed.drop != "" || ed.commands != nil || ed.rain != nil
	child.recordOptions.parent = proof
	_, err = recordRun(child, out)
	return err
}
