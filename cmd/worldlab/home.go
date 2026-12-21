package main

import (
	"io"
	"slices"

	c "symbios/generated/go/contracts"
)

// The home trip (plan 6, gate 4) is the second case of the workshop family.
// It shares the workshop's recorder, checkpoints and verifier, with its own
// scout (home_route.go) and audit (home_audit.go):
//
//	worldlab home -survey -seed 20261207 -out NEW
//	worldlab home -seed 20261207 -commands FILE -out NEW
//	worldlab verify-home -out DIR [-window N]

// homeEnd is the frozen trip's last tick: its last command's submit tick
// plus 10. The suite's row runs exactly this long.
const homeEnd c.Tick = 40987

func runHome(args []string, log io.Writer) error { return runTrip("home", args, log) }

// homeBoundaries cuts a window at the opening, the end and each day, in the
// middle of the sleep, in the middle of each climb that follows a ladder
// placement, and between the table's pick-up and its return.
func homeBoundaries(commands []c.LabCommand, end c.Tick) []c.Tick {
	cuts := []c.Tick{0, end}
	for t := c.Tick(gardenDay); t < end && len(cuts) < 128; t += gardenDay {
		cuts = append(cuts, t)
	}
	for i, entry := range commands {
		a, t := entry.Command.Action, entry.SubmitTick
		switch {
		case a.SleepParams != nil:
			cuts = append(cuts, t+1)
		case a.MoveToParams != nil && i > 0 && commands[i-1].Command.Action.PlaceParams != nil && commands[i-1].Command.Action.PlaceParams.ItemType == "furniture.ladder":
			cuts = append(cuts, t+5)
		case a.PickUpParams != nil:
			cuts = append(cuts, t+31)
		}
	}
	slices.Sort(cuts)
	return slices.DeleteFunc(slices.Compact(cuts), func(t c.Tick) bool { return t > end })
}
