package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// frozenHome reads the committed home commands.
func frozenHome(t *testing.T) []c.LabCommand {
	t.Helper()
	f, err := os.Open(labPath(tripCommands["home"]))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	commands, err := workshopCommands(f)
	if err != nil {
		t.Fatal(err)
	}
	return commands
}

// auditHome runs the home audit cold over commands from the installed
// island, without writing a trial. Each watch sees the audit after a tick.
func auditHome(t *testing.T, commands []c.LabCommand, watch ...func(*homeAudit, *world.State)) (*homeAudit, error) {
	t.Helper()
	r, err := prepareTripCommands("home", commands, "")
	if err != nil {
		t.Fatal(err)
	}
	audit, err := r.newAudit(nil)
	if err != nil {
		t.Fatal(err)
	}
	a := audit.(*homeAudit)
	visit := func(s *world.State, events []c.WorldEvent) error {
		if err := a.visit(s, events); err != nil {
			return err
		}
		for _, see := range watch {
			see(a, s)
		}
		return nil
	}
	if _, err = runtime.RunLabWithInputs(r.data, r.end, vegetationNow, r.in, visit); err != nil {
		return a, err
	}
	return a, a.finish()
}

// surveyHomeVariant scouts the trip with another watchtower leg and
// returns its commands, each completed by the kernel.
func surveyHomeVariant(t *testing.T, tower func(*homeScout)) []c.LabCommand {
	t.Helper()
	d, err := loadLayout("island")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := surveyHomeRoute(d, workshopSeed, &out, tower); err != nil {
		t.Fatal(err)
	}
	commands, err := workshopCommands(&out)
	if err != nil {
		t.Fatal(err)
	}
	return commands
}

// homeIndex is the index of the first command that match accepts.
func homeIndex(t *testing.T, commands []c.LabCommand, match func(c.ActionParams) bool) int {
	t.Helper()
	i := slices.IndexFunc(commands, func(e c.LabCommand) bool { return match(e.Command.Action) })
	if i < 0 {
		t.Fatal("no such command in the home trip")
	}
	return i
}

func TestHomeTrip(t *testing.T) {
	path := labPath(tripCommands["home"])
	commands := frozenHome(t)
	dir := filepath.Join(t.TempDir(), "trip")
	if err := run([]string{"home", "-seed", "20261207", "-commands", path, "-out", dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if err := run([]string{"verify-home", "-out", dir}, &log); err != nil || !strings.Contains(log.String(), fmt.Sprintf("verified %d home milestones from spawn", len(homeMilestones))) {
		t.Fatal(err, log.String())
	}
	if err := run([]string{"verify-workshop", "-out", dir}, io.Discard); err == nil {
		t.Fatal("the workshop verifier accepted a home trial")
	}
	if homeEnd != commands[len(commands)-1].SubmitTick+10 {
		t.Fatal("suite row end differs from the frozen commands", homeEnd)
	}

	a, err := auditHome(t, commands)
	if err != nil {
		t.Fatal(err)
	}
	// Every milestone holds, each completed after the one before.
	if len(a.Reached) != len(homeMilestones) {
		t.Fatal("milestones", a.Reached)
	}
	for i := 1; i < len(a.Reached); i++ {
		if a.Reached[i] <= a.Reached[i-1] {
			t.Fatal("milestones out of order", a.Reached)
		}
	}
	// The end state equals the opening cottage blocks, plus the ladders left
	// in place on the watchtower and on the cottage.
	end := a.Closing
	tower, cottage := 0, 0
	for _, l := range a.Ladders {
		switch l.On {
		case "tower":
			tower++
		case "cottage":
			cottage++
		}
	}
	if end.Tick != a.run.end || end.Cells == 0 || len(end.Diff) != 0 || end.Ladders != len(a.Ladders) || tower == 0 || cottage == 0 || end.Table == "" {
		t.Fatalf("closing %+v, %d tower and %d cottage ladders", end, tower, cottage)
	}
	t.Logf("milestones at %v; %d cottage cells equal the opening; %d tower and %d cottage ladders stand; table %s", a.Reached, end.Cells, tower, cottage, end.Table)
}

// Each negative control keeps the kernel's log valid up to the point it
// changes, and must fail the audit there, naming its milestone.
func TestHomeAuditRejects(t *testing.T) {
	commands := frozenHome(t)
	sleep := homeIndex(t, commands, func(p c.ActionParams) bool { return p.SleepParams != nil })
	wall := homeIndex(t, commands, func(p c.ActionParams) bool {
		return p.BuildBlockParams != nil && p.BuildBlockParams.ItemType == "block.wattle_wall"
	})
	table := homeIndex(t, commands, func(p c.ActionParams) bool {
		return p.PlaceParams != nil && p.PlaceParams.ItemType == "furniture.table"
	})
	// The arrival on the tower top is the trip's highest walk.
	top := 0
	for i, e := range commands {
		if m := e.Command.Action.MoveToParams; m != nil && m.Position != nil && m.Position.Y > commands[top].Command.Action.MoveToParams.Position.Y {
			top = i
		}
	}
	for _, tc := range []struct {
		name, milestone string
		edit            func([]c.LabCommand) []c.LabCommand
		climbed         int64 // the highest rung with another below it, if checked
	}{
		{"sleep removed", homeMilestones[0], func(cmds []c.LabCommand) []c.LabCommand { return slices.Delete(cmds, sleep, sleep+1) }, 0},
		{"wall rebuilt in another material", homeMilestones[5], func(cmds []c.LabCommand) []c.LabCommand {
			p := *cmds[wall].Command.Action.BuildBlockParams
			p.ItemType = "block.plank"
			cmds[wall].Command.Action.BuildBlockParams = &p
			return cmds
		}, 0},
		{"table not put back", homeMilestones[6], func(cmds []c.LabCommand) []c.LabCommand { return slices.Delete(cmds, table, table+1) }, 0},
		{"climb stops below the tower top", homeMilestones[4], func(cmds []c.LabCommand) []c.LabCommand {
			// Stop on the ladder's top rung, the cell beside the top and
			// one block below it.
			p := *cmds[top].Command.Action.MoveToParams
			goal := *p.Position
			goal.Y -= 0.5
			goal.Z -= 0.5
			p.Position = &goal
			cmds[top].Command.Action.MoveToParams = &p
			return cmds
		}, 57},
		{"short tower ladders, top reached on the walls", homeMilestones[4], func([]c.LabCommand) []c.LabCommand {
			// A route the kernel accepts: two tower ladders up the rubble
			// onto the broken south wall, then a walk up the stepped wall
			// tops to the top course. The trip's ladders stop eleven rungs
			// below it.
			return surveyHomeVariant(t, func(r *homeScout) {
				r.stand(161, 41, 116)
				for y := 41; y <= 43; y++ {
					r.ladder(160, y, 116, 1)
				}
				r.stand(155, 45, 123)
				r.ladder(155, 45, 123, 0)
				r.ladder(155, 46, 123, 0)
				r.stand(149, 58, 115)
				r.wait(50)
			})
		}, 46},
		{"two ladders in a notch under the top, reached on the walls", homeMilestones[4], func([]c.LabCommand) []c.LabCommand {
			// The same walk, then a notch dug into the wall one block below
			// the top. The two ladders in it reach the top course, but they
			// stand on the tower's own masonry, twelve blocks up.
			return surveyHomeVariant(t, func(r *homeScout) {
				r.stand(161, 41, 116)
				for y := 41; y <= 43; y++ {
					r.ladder(160, y, 116, 1)
				}
				r.stand(155, 45, 123)
				r.ladder(155, 45, 123, 0)
				r.ladder(155, 46, 123, 0)
				r.stand(152, 56, 115)
				r.dig(bed(151, 56, 115))
				r.ladder(151, 56, 115, 1)
				r.ladder(151, 57, 115, 1)
				r.stand(151, 57, 115)
				r.stand(150, 58, 115)
				r.wait(50)
			})
		}, 57},
	} {
		t.Run(tc.name, func(t *testing.T) {
			climbed := int64(0)
			_, err := auditHome(t, tc.edit(slices.Clone(commands)), func(a *homeAudit, s *world.State) {
				if feet := a.opening.cellOf(s.Entity(islandWalker).Transform.Position); a.up(feet, "tower") {
					climbed = max(climbed, feet.Y)
				}
			})
			if err == nil || !hasJudgment(err) || !strings.Contains(err.Error(), tc.milestone) {
				t.Fatalf("want a judgment on %q, got %v", tc.milestone, err)
			}
			if tc.climbed != 0 && climbed != tc.climbed {
				t.Fatalf("climbed tower ladders to y %d, want %d", climbed, tc.climbed)
			}
			t.Log(err)
		})
	}
}

// The closing check names an opening object that is gone and one the trip
// left behind: here the lantern, carried out and set down in the yard.
func TestHomeClosingRejectsStrays(t *testing.T) {
	const lantern c.EntityID = "ent_000038"
	commands := surveyHomeVariant(t, func(r *homeScout) {
		r.tower()
		r.stand(235, 30, 279)
		r.do(c.ActionParams{PickUpParams: &c.PickUpParams{TargetEntityID: lantern}})
		r.stand(238, 29, 269)
		r.do(c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: "furniture.lantern", Cell: bed(240, 29, 268), Rotation: 0}})
	})
	a, err := auditHome(t, commands)
	if err == nil || !hasJudgment(err) || len(a.Reached) != len(homeMilestones) {
		t.Fatalf("want a judgment on the closing state after every milestone, got %v, %d milestones", err, len(a.Reached))
	}
	want := []string{"object ent_000038 (furniture.lantern) moved or missing", "stray ent_000039 (furniture.lantern)"}
	if !slices.Equal(a.Closing.Diff, want) {
		t.Fatalf("closing differences %q, want %q", a.Closing.Diff, want)
	}
}

// An object that disappears without a command is noticed: here one of the
// kernel's own events is turned into a removal nobody ordered.
func TestAuditNoticesRemovalWithoutCommand(t *testing.T) {
	r, err := prepareTripCommands("home", frozenHome(t), "")
	if err != nil {
		t.Fatal(err)
	}
	audit, err := r.newAudit(nil)
	if err != nil {
		t.Fatal(err)
	}
	turned := false
	_, err = runtime.RunLabWithInputs(r.data, r.end, vegetationNow, r.in, func(s *world.State, events []c.WorldEvent) error {
		i := slices.IndexFunc(events, func(e c.WorldEvent) bool { return e.CorrelationID == nil && e.ActorID == nil })
		if !turned && i >= 0 {
			turned = true
			events = slices.Clone(events)
			events[i].Payload = c.WorldEventPayload{EntityRemovedEvent: &c.EntityRemovedEvent{EntityID: homeTable, Reason: c.EntityRemovalReasonPickedUp}}
		}
		return audit.visit(s, events)
	})
	if !turned || err == nil || !strings.Contains(err.Error(), "uncorrelated action") {
		t.Fatalf("removal injected %t: want an uncorrelated action, got %v", turned, err)
	}
}

// A cold run and a run resumed from a mid checkpoint reach the same
// cursor, ordered events and closing state. The checkpoints fall mid-climb
// on the tower's ladder run, across the y 48 chunk boundary, and between
// the table's pick-up and its re-placement.
func TestHomeReplay(t *testing.T) {
	commands := frozenHome(t)
	r, err := prepareTripCommands("home", commands, "")
	if err != nil {
		t.Fatal(err)
	}
	spec := r.data.Manifest.Blocks.Volume
	var climb, lifted c.Tick
	for i, e := range commands {
		p := e.Command.Action
		if m := p.MoveToParams; climb == 0 && m != nil && m.Position != nil && i > 0 {
			before := commands[i-1].Command.Action.PlaceParams
			if before != nil && before.ItemType == "furniture.ladder" && (m.Position.Y-spec.Origin.Y)/spec.BlockMeters >= 48 {
				climb = e.SubmitTick + 5
			}
		}
		if p.PickUpParams != nil {
			lifted = e.SubmitTick + 31
		}
	}
	if climb == 0 || lifted == 0 {
		t.Fatal("no climb or pick-up in the home trip")
	}
	type final struct {
		cursor c.EventCursor
		hash   string
		events [2]string
	}
	mids := []c.Tick{climb, lifted}
	replay := func(resume *runtime.LabCheckpoint, checkpoints map[c.Tick]*runtime.LabCheckpoint) final {
		in := r.in
		in.Resume, in.Checkpoints = resume, checkpoints
		hashers := [2]hash.Hash{sha256.New(), sha256.New()}
		var f final
		_, err := runtime.RunLabWithInputs(r.data, r.end, vegetationNow, in, func(s *world.State, events []c.WorldEvent) error {
			if s.Tick == climb {
				walker := s.Entity(islandWalker)
				y := (walker.Transform.Position.Y - spec.Origin.Y) / spec.BlockMeters
				// Past the chunk boundary, short of the rung it climbs to.
				if y <= 48 || y >= 50 || y == float64(int(y)) {
					return fmt.Errorf("not mid-climb past y 48 at %d: y %v", s.Tick, y)
				}
			}
			for i, mid := range mids {
				if s.Tick <= mid {
					continue
				}
				for _, e := range events {
					if err := digestEvent(hashers[i], e); err != nil {
						return err
					}
				}
			}
			if s.Tick == r.end {
				h, err := s.Hash()
				f.hash, f.cursor = h, s.DurableCursor()
				return err
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		for i := range mids {
			f.events[i] = fmt.Sprintf("%x", hashers[i].Sum(nil))
		}
		return f
	}
	saved := map[c.Tick]*runtime.LabCheckpoint{climb: new(runtime.LabCheckpoint), lifted: new(runtime.LabCheckpoint)}
	cold := replay(nil, saved)
	for i, mid := range mids {
		resumed := replay(saved[mid], nil)
		if resumed.cursor != cold.cursor || resumed.hash != cold.hash || resumed.events[i] != cold.events[i] {
			t.Fatalf("resume from %d: %+v, cold %+v", mid, resumed, cold)
		}
	}
	t.Logf("climb %d, lifted %d: cursor %d hash %s", climb, lifted, cold.cursor, cold.hash)
}
