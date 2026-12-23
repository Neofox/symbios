package world

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

// The ladder tests stand on the island spawn's plateau: the actor's feet at
// {257, 29, 261}, the floor at y 28 for every column of x 252–265 and
// z 256–263. ladderWall builds a stone wall at z 258, and a run climbs the
// column x 257, z 259 at quarter turn 0, mounted on the wall.
const (
	ladderItem c.Slug = "furniture.ladder"
	ladderX           = 257
	ladderZ           = 259
)

// rung is the run's ladder cell at layer y.
func rung(y int) Cell { return Cell{ladderX, y, ladderZ} }

// ladderWall writes stone over x 254–260, z 258 from y 29 to top. Every
// cell was air.
func ladderWall(t testing.TB, s *State, top int) {
	t.Helper()
	for y := 29; y <= top; y++ {
		for x := 254; x <= 260; x++ {
			stoneAt(t, s, Cell{x, y, 258})
		}
	}
}

// stoneAt writes stone into an air cell.
func stoneAt(t testing.TB, s *State, p Cell) {
	t.Helper()
	if s.volume.At(p.X, p.Y, p.Z) != air {
		t.Fatalf("%v is not air", p)
	}
	writeCell(s, p, bt.Stone)
}

// putRun inserts the run's ladders from layer from to layer to, bottom
// first, through State.Insert and so through the ladder support rule.
func putRun(t testing.TB, s *State, from, to int) {
	t.Helper()
	for y := from; y <= to; y++ {
		putWorkshopObject(t, s, s.NewEntityID(), ladderItem, rung(y), 0)
	}
}

// ladderAt is the placed ladder in cell p.
func ladderAt(t testing.TB, s *State, p Cell) *c.Entity {
	t.Helper()
	for _, id := range s.order {
		if cell, _, ok := s.bundle.ladderOf(s.entities[id]); ok && cell == p {
			return s.entities[id]
		}
	}
	t.Fatalf("no ladder in %v", p)
	return nil
}

// cellCentre is the column centre of p at its base, as Navigation.Centre.
func cellCentre(s *State, p Cell) c.Vec3 {
	spec := s.volume.Spec()
	return c.Vec3{
		X: blockCoordinate(spec.Origin.X, float64(p.X)+0.5, spec.BlockMeters),
		Y: blockCoordinate(spec.Origin.Y, float64(p.Y), spec.BlockMeters),
		Z: blockCoordinate(spec.Origin.Z, float64(p.Z)+0.5, spec.BlockMeters),
	}
}

func moveToward(pos c.Vec3) c.ActionParams {
	return c.ActionParams{MoveToParams: &c.MoveToParams{Position: &pos}}
}

// walkTo has creature id walk to pos and returns the terminal outcome.
func walkTo(t *testing.T, s *State, cmdID string, id c.EntityID, pos c.Vec3) c.ActionOutcome {
	t.Helper()
	cmd := commandFor(s, cmdID, id, moveToward(pos))
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), c.ActionStatusAccepted, "")
	for range 3000 {
		stepActions(t, s)
		if o := outcomeOf(t, s, cmd.CommandID); Terminal(o.Status) {
			return o
		}
	}
	t.Fatalf("%s did not end", cmdID)
	return c.ActionOutcome{}
}

// climbTo walks the actor to cell p, which must complete with the actor at
// p's centre and base.
func climbTo(t *testing.T, s *State, cmdID string, p Cell) c.ActionOutcome {
	t.Helper()
	o := walkTo(t, s, cmdID, pickUpActor, cellCentre(s, p))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	requireAt(t, s, pickUpActor, p)
	return o
}

// requireAt checks creature id stands at the centre and base of cell p.
func requireAt(t *testing.T, s *State, id c.EntityID, p Cell) {
	t.Helper()
	if got := s.Entity(id).Transform.Position; got != cellCentre(s, p) {
		t.Fatalf("%s at %+v, want the centre of %v %+v", id, got, p, cellCentre(s, p))
	}
}

// walkTicks is the ticks a walk of d metres takes at the actor's speed.
func walkTicks(s *State, d float64) int64 {
	perTick := min(walkSpeedMetersPerSecond, s.Entity(pickUpActor).Creature.MaxSpeedMetersPerSecond) * float64(s.StepMillis) / 1000
	return int64(math.Ceil(d/perTick - 1e-9))
}

func elapsed(o c.ActionOutcome) int64 { return int64(*o.EndedTick - *o.StartedTick + 1) }

// requireRejected submits action for the actor and requires its refusal.
func requireRejected(t *testing.T, s *State, cmdID string, action c.ActionParams, why c.ActionReasonCode) {
	t.Helper()
	requireOutcome(t, s.SubmitAction(workCommand(s, cmdID, action), &StepOutput{}), c.ActionStatusRejected, why)
}

func placeLadder(at Cell, turn c.QuarterTurns) c.ActionParams {
	return c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: ladderItem, Cell: posOf(at), Rotation: turn}}
}

// The quarter turn follows constructionTransform's yaw, which faces +Z at 0
// and +X at π/2: the mount is the cell behind, (−sin, −cos) of the yaw. The
// asset's rails stand against its −Z face at quarter turn 0.
func TestLadderMountFollowsYaw(t *testing.T) {
	b := islandBundle(t)
	if asset := b.assets[ladderItem]; asset.blocks || asset.size != (c.GridFootprint{Width: 1, Depth: 1}) {
		t.Fatalf("ladder asset %+v", asset)
	}
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	i := slices.IndexFunc(cat.Assets, func(a c.AssetDefinition) bool { return a.AssetID == ladderItem })
	if i < 0 || cat.Assets[i].BoundsMeters.Max.Z >= 0 {
		t.Fatal("the ladder's rails are not against its −Z face")
	}
	at := Cell{100, 30, 100}
	for turn := range c.QuarterTurns(4) {
		e, err := b.PlacedObject("ent_000099", c.PlaceParams{ItemType: ladderItem, Cell: posOf(at), Rotation: turn})
		if err != nil {
			t.Fatal(err)
		}
		yaw := e.Transform.Yaw
		want := Cell{at.X - int(math.Round(math.Sin(yaw))), at.Y, at.Z - int(math.Round(math.Cos(yaw)))}
		if got := ladderMount(at, turn); got != want {
			t.Errorf("quarter turn %d (yaw %v): mount %v, want %v", turn, yaw, got, want)
		}
	}
}

// A climbable object must have a walk-through asset of exactly one block.
func TestLadderBundleRule(t *testing.T) {
	for name, edit := range map[string]func(m *c.WorldManifest, cat *c.AssetManifest){
		"blocking": func(m *c.WorldManifest, cat *c.AssetManifest) {
			for i := range m.Workshop.Objects {
				if m.Workshop.Objects[i].ItemType == "furniture.stool" {
					m.Workshop.Objects[i].Climbable = ptr(true)
				}
			}
		},
		"two_blocks_tall": func(m *c.WorldManifest, cat *c.AssetManifest) {
			for i := range cat.Assets {
				if cat.Assets[i].AssetID == ladderItem {
					cat.Assets[i].BoundsMeters.Max.Y = 0.75
				}
			}
		},
		"two_blocks_wide": func(m *c.WorldManifest, cat *c.AssetManifest) {
			for i := range cat.Assets {
				if cat.Assets[i].AssetID == ladderItem {
					cat.Assets[i].Footprint.Width = 2
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, w := bt.Island(t)
			cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
			edit(&m, &cat)
			if _, err := NewBundle(m, cat, w, testBundleID); err == nil {
				t.Fatal("accepted the climbable object")
			}
		})
	}
	m, w := bt.Island(t)
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	if b, err := NewBundle(m, cat, w, testBundleID); err != nil || !b.climbable(ladderItem) || b.climbable("furniture.stool") {
		t.Fatal("the island ladder", err)
	}
}

func TestLadderPlacementSupport(t *testing.T) {
	s := islandState(t)
	ladderWall(t, s, 40)
	giveItem(t, s, pickUpActor, ladderItem, 6)
	// On the ground beside the wall.
	p := c.PlaceParams{ItemType: ladderItem, Cell: posOf(rung(29))}
	first := submitPlace(t, s, "cmd_place0001", p)
	if want, err := s.bundle.PlacedObject(first.ID, p); err != nil || !reflect.DeepEqual(want, *first) {
		t.Fatalf("placed %+v, PlacedObject %+v (%v)", *first, want, err)
	}
	// Open air: nothing behind (256, 29, 260); the floor below is solid.
	requireRejected(t, s, "cmd_place0002", placeLadder(Cell{256, 29, 260}, 0), c.ActionReasonCodeNoSupport)
	// A broken run: the wall behind, but nothing below (257, 31, 259).
	requireRejected(t, s, "cmd_place0003", placeLadder(rung(31), 0), c.ActionReasonCodeNoSupport)
	// A stack of six, each placed by the creature: two from the ground, two
	// from the second rung and the last from the fourth, each new ladder
	// inside the climber's body.
	submitPlace(t, s, "cmd_place0004", *placeLadder(rung(30), 0).PlaceParams)
	submitPlace(t, s, "cmd_place0005", *placeLadder(rung(31), 0).PlaceParams)
	climbTo(t, s, "cmd_climb0001", rung(30))
	submitPlace(t, s, "cmd_place0006", *placeLadder(rung(32), 0).PlaceParams)
	submitPlace(t, s, "cmd_place0007", *placeLadder(rung(33), 0).PlaceParams)
	climbTo(t, s, "cmd_climb0002", rung(32))
	submitPlace(t, s, "cmd_place0008", *placeLadder(rung(34), 0).PlaceParams)
	for y := 29; y <= 34; y++ {
		ladderAt(t, s, rung(y))
	}
	if itemCount(s.Entity(pickUpActor).Inventory, ladderItem) != 0 {
		t.Fatal("ladders left in the pack")
	}
	requireRestores(t, s, "a stack of six")
}

// Each quarter turn mounts the ladder on the block behind it, and only there.
func TestLadderRotations(t *testing.T) {
	base := islandState(t)
	pillar := Cell{262, 29, 260}
	stoneAt(t, base, pillar)
	stoneAt(t, base, Cell{262, 30, 260})
	for turn := range c.QuarterTurns(4) {
		t.Run(fmt.Sprint(turn), func(t *testing.T) {
			s := base.Clone()
			back := ladderBacks[turn]
			at := Cell{pillar.X - back.X, pillar.Y, pillar.Z - back.Z}
			placeCreature(t, s, pickUpActor, Cell{at.X - back.X, at.Y, at.Z - back.Z})
			giveItem(t, s, pickUpActor, ladderItem, 1)
			// The side turns face open air. The opposite turn's mount is the
			// creature's own cell: placement sight looks for the mount's
			// face toward the ladder, which no ray from inside it can see.
			for _, side := range []c.QuarterTurns{(turn + 1) % 4, (turn + 3) % 4} {
				requireRejected(t, s, fmt.Sprintf("cmd_place000%d", side+3), placeLadder(at, side), c.ActionReasonCodeNoSupport)
			}
			requireRejected(t, s, "cmd_place0001", placeLadder(at, (turn+2)%4), c.ActionReasonCodeUnknownTarget)
			e := submitPlace(t, s, "cmd_place0002", *placeLadder(at, turn).PlaceParams)
			if cell, r, ok := s.bundle.ladderOf(e); !ok || cell != at || r != turn || ladderMount(cell, r) != pillar {
				t.Fatalf("ladder %v turn %d, want %v mounted on %v", cell, r, at, pillar)
			}
			requireRestores(t, s, "a turned ladder")
		})
	}
}

// One move_to takes the actor from the ground up to the fourth rung, where it
// stops at the cell's base. A climb takes walking time for its vertical
// distance, and the route enters the run at its bottom rung: the neighbour
// search offers the bottom rung before the step up onto the second.
func TestLadderClimbAndStop(t *testing.T) {
	s := islandState(t)
	ladderWall(t, s, 40)
	putRun(t, s, 29, 34)
	placeCreature(t, s, pickUpActor, Cell{ladderX, 29, 261}) // the spawn cell's centre
	if r := blockNav(t, s).Route(Cell{ladderX, 29, 261}, rung(32)); !slices.Equal(r, []Cell{{ladderX, 29, 261}, {ladderX, 29, 260}, rung(29), rung(30), rung(31), rung(32)}) {
		t.Fatalf("route %v", r)
	}
	// 1.0 m on the ground and 1.5 m up: 20.8 ticks at 0.12 m a tick, so 21.
	o := climbTo(t, s, "cmd_climb0001", rung(32))
	if elapsed(o) != walkTicks(s, 1.0+1.5) || walkTicks(s, 1.0+1.5) != 21 {
		t.Fatalf("reached the fourth rung in %d ticks, want 21", elapsed(o))
	}
	if o.Progress != 1 {
		t.Fatalf("progress %v at the fourth rung", o.Progress)
	}
	s = requireRestores(t, s, "on the fourth rung")
	// An off-centre goal on the sixth rung is the cell: the climb ends at its
	// centre, after 1 m of climbing alone.
	goal := cellCentre(s, rung(34))
	goal.X += 0.2
	goal.Z -= 0.1
	o = walkTo(t, s, "cmd_climb0003", pickUpActor, goal)
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	requireAt(t, s, pickUpActor, rung(34))
	if elapsed(o) != walkTicks(s, 1.0) {
		t.Fatalf("climbed 1 m in %d ticks, want %d", elapsed(o), walkTicks(s, 1.0))
	}
	requireRestores(t, s, "on the sixth rung")
}

// A usual goal beside the run, reached by climbing into a rung and then
// moving across it: the climb runs along Y to the rung's centre first, so no
// tick rises faster than walking speed.
func TestLadderStopBesideATarget(t *testing.T) {
	s := islandState(t)
	ladderWall(t, s, 40)
	putRun(t, s, 29, 34)
	for y := 29; y <= 36; y++ {
		stoneAt(t, s, Cell{ladderX + 1, y, ladderZ}) // a pillar beside the run
	}
	climbTo(t, s, "cmd_climb0001", rung(29))
	// Inside the pillar, 0.5 m from the run's axis and 0.75 m above the
	// second rung's base (1.25 m above the first's): within 0.3 m only the
	// +X side of the second rung and those above it reach it.
	target := cellCentre(s, Cell{ladderX + 1, 31, ladderZ})
	target.Y += 0.25
	cmd := workCommand(s, "cmd_climb0002", c.ActionParams{MoveToParams: &c.MoveToParams{Position: &target, ArriveWithinMeters: ptr(0.3)}})
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), c.ActionStatusAccepted, "")
	last := s.Entity(pickUpActor).Transform.Position
	for range 40 {
		stepActions(t, s)
		p := s.Entity(pickUpActor).Transform.Position
		if math.Abs(p.Y-last.Y) > 0.12+1e-9 {
			t.Fatalf("rose %v m in a tick, from %+v to %+v", p.Y-last.Y, last, p)
		}
		last = p
		if Terminal(outcomeOf(t, s, cmd.CommandID).Status) {
			break
		}
	}
	o := outcomeOf(t, s, cmd.CommandID)
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	centre := cellCentre(s, rung(30))
	across := last.X - centre.X
	if feet, _ := s.feetOf(s.Entity(pickUpActor)); feet != rung(30) || last.Y != centre.Y || last.Z != centre.Z || across < 0.15 || across > 0.25 {
		t.Fatalf("stopped at %+v, want on the second rung's +X side", last)
	}
	if elapsed(o) != walkTicks(s, 0.5+across) {
		t.Fatalf("took %d ticks for 0.5 m up and %v m across", elapsed(o), across)
	}
	requireRestores(t, s, "beside the target")
}

// From the top rung the actor places the next ladder into its own body,
// then climbs onto it.
func TestLadderPlaceAboveItself(t *testing.T) {
	s := islandState(t)
	ladderWall(t, s, 40)
	putRun(t, s, 29, 34)
	climbTo(t, s, "cmd_climb0001", rung(34))
	if feet, _ := s.feetOf(s.Entity(pickUpActor)); !inBody(feet, rung(35), 3) {
		t.Fatal("the next rung is outside the climber's body")
	}
	giveItem(t, s, pickUpActor, ladderItem, 1)
	submitPlace(t, s, "cmd_place0001", *placeLadder(rung(35), 0).PlaceParams)
	o := climbTo(t, s, "cmd_climb0002", rung(35))
	if elapsed(o) != walkTicks(s, 0.5) {
		t.Fatalf("climbed one rung in %d ticks", elapsed(o))
	}
	requireRestores(t, s, "on the placed rung")
}

func TestLadderStepOff(t *testing.T) {
	s := islandState(t)
	ladderWall(t, s, 40)
	putRun(t, s, 29, 40)
	nav := blockNav(t, s)
	top, ground := Cell{ladderX, 41, 258}, Cell{ladderX, 29, 260}
	if r := nav.Route(rung(40), top); !slices.Equal(r, []Cell{rung(40), top}) {
		t.Fatalf("top rung to the wall top: %v", r)
	}
	if r := nav.Route(rung(29), ground); !slices.Equal(r, []Cell{rung(29), ground}) {
		t.Fatalf("bottom rung to the ground: %v", r)
	}
	// Up the whole run and off the top onto the wall.
	climbTo(t, s, "cmd_climb0001", top)
	// Back down the run and off the bottom.
	climbTo(t, s, "cmd_climb0002", Cell{ladderX, 29, 261})
	// From the fifth rung sideways onto a ledge one block up.
	stoneAt(t, s, Cell{258, 33, 259})
	ledge := Cell{258, 34, 259}
	climbTo(t, s, "cmd_climb0003", rung(33))
	if r := blockNav(t, s).Route(rung(33), ledge); !slices.Equal(r, []Cell{rung(33), ledge}) {
		t.Fatalf("fifth rung to the ledge: %v", r)
	}
	if o := climbTo(t, s, "cmd_climb0004", ledge); elapsed(o) != walkTicks(s, 0.5) {
		t.Fatalf("stepped onto the ledge in %d ticks", elapsed(o))
	}
	requireRestores(t, s, "on the ledge")
}

func TestLadderDigAndBuildFrom(t *testing.T) {
	s := islandState(t)
	ladderWall(t, s, 40)
	putRun(t, s, 29, 33)
	// From the ground: the floor under the bottom rung carries the run.
	requireRejected(t, s, "cmd_dig00000", digAction(ladderX, 28, ladderZ), c.ActionReasonCodeWouldUnsupport)
	// From the third of five rungs: dig the wall block in front of the eyes,
	// just above the run's mounts, and build it back, both within 2.5 m. (A
	// hole dug diagonally beside the run would hide its inside from the eyes.)
	climbTo(t, s, "cmd_climb0001", rung(31))
	front := Cell{ladderX, 34, 258}
	if s.mountsLadder(front) || !blockInReach(s.Entity(pickUpActor).Transform.Position, s.volume.Spec(), posOf(front), 2.5) {
		t.Fatal("the wall block setup")
	}
	o, _ := finishWork(t, s, workCommand(s, "cmd_dig00001", digAction(int64(front.X), int64(front.Y), int64(front.Z))))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	if s.volume.At(front.X, front.Y, front.Z) != air || itemCount(s.Entity(pickUpActor).Inventory, "block.stone") != 1 {
		t.Fatal("the dig took nothing")
	}
	o, _ = finishWork(t, s, workCommand(s, "cmd_build0001", buildAction("block.stone", int64(front.X), int64(front.Y), int64(front.Z))))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	if s.volume.At(front.X, front.Y, front.Z) != bt.Stone {
		t.Fatal("the build placed nothing")
	}
	// The block this rung is mounted on carries it; the block above the mount
	// is wall, so only the mount rule refuses.
	mount := ladderMount(rung(31), 0)
	requireRejected(t, s, "cmd_dig00002", digAction(int64(mount.X), int64(mount.Y), int64(mount.Z)), c.ActionReasonCodeWouldUnsupport)
	giveItem(t, s, pickUpActor, "block.stone", 2)
	// From the bottom rung the top one is above the climber's head: only the
	// ladder holds that cell.
	climbTo(t, s, "cmd_climb0002", rung(29))
	if feet, _ := s.feetOf(s.Entity(pickUpActor)); inBody(feet, rung(33), 3) {
		t.Fatal("the top rung is in the climber's body")
	}
	requireRejected(t, s, "cmd_build0002", buildAction("block.stone", ladderX, 33, ladderZ), c.ActionReasonCodePlacementBlocked)
	// From the top rung its head cell holds no ladder: only its body does.
	climbTo(t, s, "cmd_climb0003", rung(33))
	head := Cell{ladderX, 36, ladderZ}
	if s.ladderCells()[head] || !inBody(rung(33), head, 3) {
		t.Fatal("the head cell setup")
	}
	requireRejected(t, s, "cmd_build0003", buildAction("block.stone", int64(head.X), int64(head.Y), int64(head.Z)), c.ActionReasonCodePlacementBlocked)
	requireRestores(t, s, "after digging and building from the run")
}

// A cancelled climb leaves the creature between rungs. A checkpoint keeps it
// there, and the next move_to starts from that height, either along the run
// or by settling onto its rung's base before stepping off sideways.
func TestLadderInterruptedClimb(t *testing.T) {
	s := islandState(t)
	ladderWall(t, s, 40)
	putRun(t, s, 29, 34)
	stoneAt(t, s, Cell{258, 30, 259}) // a ledge beside the second rung
	climbTo(t, s, "cmd_climb0001", rung(29))
	climb := workCommand(s, "cmd_climb0002", moveToward(cellCentre(s, rung(34))))
	requireOutcome(t, s.SubmitAction(climb, &StepOutput{}), c.ActionStatusAccepted, "")
	for range 6 {
		stepActions(t, s)
	}
	// Route length counts the climb: 6 ticks of a 2.5 m climb.
	if p := outcomeOf(t, s, climb.CommandID).Progress; math.Abs(p-6*0.12/2.5) > 1e-9 {
		t.Fatalf("progress %v after 0.72 m of 2.5 m", p)
	}
	wait := workCommand(s, "cmd_wait0001", c.ActionParams{WaitParams: &c.WaitParams{DurationMillis: 1000}})
	wait.SupersedesCommandID = &climb.CommandID
	requireOutcome(t, s.SubmitAction(wait, &StepOutput{}), c.ActionStatusAccepted, "")
	requireOutcome(t, outcomeOf(t, s, climb.CommandID), c.ActionStatusCancelled, c.ActionReasonCodeSuperseded)
	stopped := s.Entity(pickUpActor).Transform.Position
	centre := cellCentre(s, rung(30))
	if stopped.X != centre.X || stopped.Z != centre.Z || stopped.Y <= cellCentre(s, rung(29)).Y+0.5 || stopped.Y >= centre.Y+0.25 || stopped.Y == centre.Y {
		t.Fatalf("stopped at %+v, want between the second and third rungs, nearest the second", stopped)
	}
	if feet, _ := s.feetOf(s.Entity(pickUpActor)); feet != rung(30) {
		t.Fatalf("feet in %v", feet)
	}
	for range 12 {
		stepActions(t, s)
	}
	requireOutcome(t, outcomeOf(t, s, wait.CommandID), c.ActionStatusCompleted, "")
	if s.Entity(pickUpActor).Transform.Position != stopped {
		t.Fatal("the creature moved off its rung while waiting")
	}
	s = requireRestores(t, s, "between rungs")

	// Along the run: up to the sixth rung from where the climb stopped.
	up := s.Clone()
	if o := climbTo(t, up, "cmd_climb0003", rung(34)); elapsed(o) != walkTicks(up, cellCentre(up, rung(34)).Y-stopped.Y) {
		t.Fatalf("resumed the climb in %d ticks, want %d", elapsed(o), walkTicks(up, cellCentre(up, rung(34)).Y-stopped.Y))
	}
	requireRestores(t, up, "after the resumed climb")
	// Down the run to the ground.
	down := s.Clone()
	climbTo(t, down, "cmd_climb0004", Cell{ladderX, 29, 261})
	requireRestores(t, down, "back on the ground")
	// Sideways onto the ledge: first down to the second rung's base, along Y.
	side := s.Clone()
	ledge := Cell{258, 31, 259}
	step := workCommand(side, "cmd_climb0005", moveToward(cellCentre(side, ledge)))
	requireOutcome(t, side.SubmitAction(step, &StepOutput{}), c.ActionStatusAccepted, "")
	stepActions(t, side)
	if p := side.Entity(pickUpActor).Transform.Position; p.X != stopped.X || p.Z != stopped.Z || p.Y >= stopped.Y || p.Y < centre.Y {
		t.Fatalf("first step off from %+v went to %+v, want straight down toward %v", stopped, p, centre.Y)
	}
	for range 40 {
		stepActions(t, side)
	}
	requireOutcome(t, outcomeOf(t, side, step.CommandID), c.ActionStatusCompleted, "")
	requireAt(t, side, pickUpActor, ledge)
	requireRestores(t, side, "on the ledge")
	// The nearest rung as an exact goal: reached only at its base, so the
	// creature climbs down to it along Y rather than finishing in place.
	settle := s.Clone()
	if o := climbTo(t, settle, "cmd_climb0006", rung(30)); elapsed(o) != walkTicks(settle, stopped.Y-centre.Y) {
		t.Fatalf("settled onto the second rung in %d ticks", elapsed(o))
	}
	requireRestores(t, settle, "settled on the second rung")
	// A usual goal already in reach completes where the creature is: Y
	// snaps only off a ladder.
	still := s.Clone()
	id := ladderAt(t, still, rung(31)).ID
	o, _ := finishWork(t, still, workCommand(still, "cmd_climb0007", c.ActionParams{MoveToParams: &c.MoveToParams{TargetEntityID: &id}}))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	if p := still.Entity(pickUpActor).Transform.Position; p != stopped {
		t.Fatalf("finished at %+v, want %+v unsnapped", p, stopped)
	}
	requireRestores(t, still, "still between rungs")
}

// stopClimb starts the actor's climb to p and supersedes it after ticks with
// a short wait, leaving the actor between layers.
func stopClimb(t *testing.T, s *State, p Cell, ticks int) {
	t.Helper()
	climb := workCommand(s, "cmd_stop0001", moveToward(cellCentre(s, p)))
	requireOutcome(t, s.SubmitAction(climb, &StepOutput{}), c.ActionStatusAccepted, "")
	for range ticks {
		stepActions(t, s)
	}
	wait := workCommand(s, "cmd_stop0002", c.ActionParams{WaitParams: &c.WaitParams{DurationMillis: 100}})
	wait.SupersedesCommandID = &climb.CommandID
	requireOutcome(t, s.SubmitAction(wait, &StepOutput{}), c.ActionStatusAccepted, "")
	for !Terminal(outcomeOf(t, s, wait.CommandID).Status) {
		stepActions(t, s)
	}
}

// A creature stopped between layers on a run holds every layer its body
// crosses, floor(Y) to ceil(Y) + 3: one more than its rounded feet cell and
// the three above. Building, placing, plant growth and liquids all keep out
// of it.
func TestLadderBodyBetweenLayers(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ticks  int
		feet   int // the rounded feet cell's layer
		lo, hi int // the body's layers
	}{
		// 0.72 m above the bottom rung's base: Y is layer 30.44, and the head
		// reaches into layer 34, which only this rule protects.
		{"above_its_feet_cell", 6, 30, 30, 34},
		// 0.48 m above it: Y is layer 29.96, rounded up to 30, and the feet
		// still cross layer 29.
		{"below_its_feet_cell", 4, 30, 29, 33},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := islandState(t)
			ladderWall(t, s, 40)
			putRun(t, s, 29, 31)
			climbTo(t, s, "cmd_climb0001", rung(29))
			stopClimb(t, s, rung(31), tc.ticks)
			e := s.Entity(pickUpActor)
			if feet, _ := s.feetOf(e); feet != rung(tc.feet) || e.Transform.Position.Y == cellCentre(s, rung(tc.feet)).Y {
				t.Fatalf("stopped at %+v, feet %v: not between layers", e.Transform.Position, feet)
			}
			// The climber builds into its own head and under its feet.
			giveItem(t, s, pickUpActor, "block.stone", 2)
			requireRejected(t, s, "cmd_build0001", buildAction("block.stone", ladderX, int64(tc.hi), ladderZ), c.ActionReasonCodePlacementBlocked)
			requireRejected(t, s, "cmd_build0002", buildAction("block.stone", ladderX, int64(tc.lo), ladderZ), c.ActionReasonCodePlacementBlocked)
			for y := tc.lo; y <= tc.hi; y++ {
				if !s.placementBlocked(posOf(rung(y)), "") {
					t.Fatalf("layer %d is open to building", y)
				}
			}
			// The liquid check counts creatures alone: it reaches the body's
			// own layers, not a ladder's.
			for y := tc.lo - 1; y <= tc.hi+1; y++ {
				if got, want := s.creatureCell(rung(y)), y >= tc.lo && y <= tc.hi; got != want {
					t.Fatalf("liquids count layer %d as body: %v, want %v", y, got, want)
				}
			}
			// Object placement and plant growth reserve the same box.
			body, ok := s.bodyOf(e)
			if want := (blockBox{min: rung(tc.lo), max: rung(tc.hi)}); !ok || body != want {
				t.Fatalf("body %+v, want %+v", body, want)
			}
			if other, creature, err := s.obstacleBox(e); err != nil || !creature || other != body {
				t.Fatalf("obstacle box %+v (%v), want the body", other, err)
			}
			requireRestores(t, s, "between layers")
		})
	}
}

// A run from y 30 to y 35 crosses the chunk boundary at y 32, and the chunk
// above has no standing page until the overlay allocates one.
func TestLadderAcrossChunkBoundary(t *testing.T) {
	s := islandState(t)
	for y := 29; y <= 50; y++ {
		stoneAt(t, s, Cell{ladderX, y, 258}) // a pillar topping out past y 48
	}
	stoneAt(t, s, rung(29)) // a step under the run
	putRun(t, s, 30, 35)
	lower, upper := s.volume.ChunkOf(ladderX, 31, ladderZ), s.volume.ChunkOf(ladderX, 32, ladderZ)
	if lower == upper || s.index[upper] != nil || s.index[lower] == nil {
		t.Fatal("the run does not cross into a chunk without a page")
	}
	before := *s.index[lower]
	nav := blockNav(t, s)
	for y := 30; y <= 35; y++ {
		if !nav.Standable(rung(y)) || !nav.Ladder(rung(y)) {
			t.Fatalf("rung %d does not stand", y)
		}
	}
	if s.index[upper] != nil || *s.index[lower] != before || nav.index[lower] == s.index[lower] {
		t.Fatal("the overlay wrote the state's pages")
	}
	// Each standing cell of a changed page keeps a distinct slot.
	for _, k := range []int{lower, upper} {
		page, slot := nav.index[k], 0
		for i := range 4096 {
			if page.feet.has(i) {
				if page.rank(i) != slot {
					t.Fatalf("chunk %d cell %d ranks %d, want %d", k, i, page.rank(i), slot)
				}
				slot++
			}
		}
		if slot != page.count {
			t.Fatalf("chunk %d counts %d of %d cells", k, page.count, slot)
		}
	}
	if nav.index[upper].count != 4 {
		t.Fatalf("the upper page stands %d cells, want 4", nav.index[upper].count)
	}
	climbTo(t, s, "cmd_climb0001", rung(35))
	s = requireRestores(t, s, "above the chunk boundary")
	climbTo(t, s, "cmd_climb0002", Cell{ladderX, 29, 261})
	requireRestores(t, s, "back on the ground")
}

// Under an overhang the top rung has no headroom: it is not a standing
// position, and every route stops below it.
func TestLadderCeiling(t *testing.T) {
	s := islandState(t)
	ladderWall(t, s, 40)
	putRun(t, s, 29, 34)
	stoneAt(t, s, Cell{ladderX, 37, ladderZ}) // the overhang, three above the top rung
	nav := blockNav(t, s)
	if nav.Standable(rung(34)) || !nav.Standable(rung(33)) {
		t.Fatal("headroom", nav.Standable(rung(34)), nav.Standable(rung(33)))
	}
	nav.routeToAny(feetAt(t, s, pickUpActor), func(p Cell) bool {
		if p == rung(34) {
			t.Fatal("a route reached the rung under the ceiling")
		}
		return false
	})
	requireRejected(t, s, "cmd_climb0001", moveToward(cellCentre(s, rung(34))), c.ActionReasonCodePathNotFound)
	// The top ladder as an entity target, within the usual metre: the route
	// stops on a rung below it.
	id := ladderAt(t, s, rung(34)).ID
	o, _ := finishWork(t, s, workCommand(s, "cmd_climb0002", c.ActionParams{MoveToParams: &c.MoveToParams{TargetEntityID: &id}}))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	if feet := feetAt(t, s, pickUpActor); feet.X != ladderX || feet.Z != ladderZ || feet.Y >= 34 || feet.Y < 32 {
		t.Fatalf("stopped in %v, want a rung below the ceiling", feet)
	}
	climbTo(t, s, "cmd_climb0003", rung(33))
	requireRestores(t, s, "under the ceiling")
}

func TestLadderPickUp(t *testing.T) {
	setup := func(t *testing.T) (*State, c.EntityID, c.EntityID) {
		s := islandState(t)
		ladderWall(t, s, 40)
		putRun(t, s, 29, 30)
		return s, ladderAt(t, s, rung(29)).ID, ladderAt(t, s, rung(30)).ID
	}
	refuse := func(t *testing.T, s *State, id c.EntityID, why c.ActionReasonCode) {
		t.Helper()
		pickUpReady(t, s, s.Entity(id))
		if targets, _ := actionTargets(mustObserve(t, s, pickUpActor), c.ActionKindPickUp); slices.Contains(targets, id) {
			t.Fatalf("observation offers %s", id)
		}
		requireRejected(t, s, "cmd_pickup001", pickUpAction(id), why)
		requireRestores(t, s, "after a refused pick_up")
	}
	// finish steps until the actor's pick_up ends and requires its refusal at
	// completion: pick_up re-runs its refusals when its three seconds end.
	finish := func(t *testing.T, s *State, pick c.ActionCommand, id c.EntityID, why c.ActionReasonCode) {
		t.Helper()
		for range 40 {
			if Terminal(outcomeOf(t, s, pick.CommandID).Status) {
				break
			}
			stepActions(t, s)
		}
		o := outcomeOf(t, s, pick.CommandID)
		requireOutcome(t, o, c.ActionStatusFailed, why)
		if elapsed(o) != pickUpMillis/s.StepMillis {
			t.Fatalf("refused after %d ticks, want at completion", elapsed(o))
		}
		if s.Entity(id) == nil || itemCount(s.Entity(pickUpActor).Inventory, ladderItem) != 0 {
			t.Fatal("the refused pick_up took the ladder")
		}
		requireRestores(t, s, "after a pick_up refused at completion")
	}
	t.Run("at_completion/creature_climbs_on", func(t *testing.T) {
		s, _, top := setup(t)
		addCreature(t, s, pickUpSecond, Cell{258, 29, 260})
		pick := workCommand(s, "cmd_pickup001", pickUpAction(top))
		requireOutcome(t, s.SubmitAction(pick, &StepOutput{}), c.ActionStatusAccepted, "")
		climb := commandFor(s, "cmd_climb0001", pickUpSecond, moveToward(cellCentre(s, rung(30))))
		requireOutcome(t, s.SubmitAction(climb, &StepOutput{}), c.ActionStatusAccepted, "")
		finish(t, s, pick, top, c.ActionReasonCodeInUse)
		requireOutcome(t, outcomeOf(t, s, climb.CommandID), c.ActionStatusCompleted, "")
		requireAt(t, s, pickUpSecond, rung(30))
	})
	t.Run("at_completion/ladder_placed_above", func(t *testing.T) {
		s, _, top := setup(t)
		addCreature(t, s, pickUpSecond, Cell{258, 29, 260})
		giveItem(t, s, pickUpSecond, ladderItem, 1)
		// Placing takes three seconds too: it starts a tick earlier, so it
		// ends first.
		place := commandFor(s, "cmd_place0001", pickUpSecond, placeLadder(rung(31), 0))
		requireOutcome(t, s.SubmitAction(place, &StepOutput{}), c.ActionStatusAccepted, "")
		stepActions(t, s)
		pick := workCommand(s, "cmd_pickup001", pickUpAction(top))
		requireOutcome(t, s.SubmitAction(pick, &StepOutput{}), c.ActionStatusAccepted, "")
		finish(t, s, pick, top, c.ActionReasonCodeWouldUnsupport)
		requireOutcome(t, outcomeOf(t, s, place.CommandID), c.ActionStatusCompleted, "")
		ladderAt(t, s, rung(31))
	})
	t.Run("would_unsupport/ladder_above", func(t *testing.T) {
		s, bottom, _ := setup(t)
		refuse(t, s, bottom, c.ActionReasonCodeWouldUnsupport)
	})
	t.Run("in_use/actor_on_it", func(t *testing.T) {
		s, _, top := setup(t)
		climbTo(t, s, "cmd_climb0001", rung(30))
		refuse(t, s, top, c.ActionReasonCodeInUse)
	})
	t.Run("in_use/creature_on_it", func(t *testing.T) {
		s, _, top := setup(t)
		addCreature(t, s, pickUpSecond, rung(30))
		refuse(t, s, top, c.ActionReasonCodeInUse)
	})
	// in_use comes before would_unsupport.
	t.Run("in_use/creature_above", func(t *testing.T) {
		s, bottom, _ := setup(t)
		addCreature(t, s, pickUpSecond, rung(30))
		refuse(t, s, bottom, c.ActionReasonCodeInUse)
	})
	t.Run("top_with_nobody_on_the_run", func(t *testing.T) {
		s, bottom, top := setup(t)
		if targets, _ := actionTargets(mustObserve(t, s, pickUpActor), c.ActionKindPickUp); !slices.Contains(targets, top) || slices.Contains(targets, bottom) {
			t.Fatalf("pick_up offers %v", targets)
		}
		o, _ := finishWork(t, s, workCommand(s, "cmd_pickup001", pickUpAction(top)))
		requireOutcome(t, o, c.ActionStatusCompleted, "")
		if s.Entity(top) != nil || s.Entity(bottom) == nil || itemCount(s.Entity(pickUpActor).Inventory, ladderItem) != 1 {
			t.Fatal("the top ladder was not picked up alone")
		}
		s = requireRestores(t, s, "after picking up the top ladder")
		o, _ = finishWork(t, s, workCommand(s, "cmd_pickup002", pickUpAction(bottom)))
		requireOutcome(t, o, c.ActionStatusCompleted, "")
		requireRestores(t, s, "after picking up both")
	})
}

// ladderTrip climbs a run, places the top ladder from it, climbs onto the
// wall and back down to the ground, hashing every tick. With mid set, a
// checkpoint taken mid-climb restores and continues in place of the
// original.
func ladderTrip(t *testing.T, mid bool) []string {
	s := islandState(t)
	ladderWall(t, s, 36)
	putRun(t, s, 29, 35)
	giveItem(t, s, pickUpActor, ladderItem, 1)
	var hashes []string
	run := func(cmd c.ActionCommand) {
		requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), c.ActionStatusAccepted, "")
		for i := 0; ; i++ {
			if mid && cmd.CommandID == "cmd_climb0002" && i == 7 {
				s = requireRestores(t, s, "mid-climb")
			}
			stepActions(t, s)
			hashes = append(hashes, hash(t, s))
			if o := outcomeOf(t, s, cmd.CommandID); Terminal(o.Status) {
				requireOutcome(t, o, c.ActionStatusCompleted, "")
				return
			}
		}
	}
	run(workCommand(s, "cmd_climb0001", moveToward(cellCentre(s, rung(35)))))
	run(workCommand(s, "cmd_place0001", placeLadder(rung(36), 0)))
	run(workCommand(s, "cmd_climb0002", moveToward(cellCentre(s, Cell{ladderX, 37, 258}))))
	run(workCommand(s, "cmd_climb0003", moveToward(cellCentre(s, Cell{ladderX, 29, 261}))))
	return hashes
}

func TestLadderDeterministic(t *testing.T) {
	a, b, restored := ladderTrip(t, false), ladderTrip(t, false), ladderTrip(t, true)
	if len(a) != len(b) || len(a) != len(restored) {
		t.Fatalf("trips of %d, %d and %d ticks", len(a), len(b), len(restored))
	}
	for i := range a {
		if a[i] != b[i] || a[i] != restored[i] {
			t.Fatalf("hashes differ at step %d", i+1)
		}
	}
}

// Recorded on the base commit, before ladders: the spawn-to-oak route of
// BenchmarkRouteSpawnToOak and the oak walk's planned movement cursor. With
// oakWalkDigest they pin that walking without ladders is unchanged.
const (
	oakRouteDigest = "99334fabd50e8a27d29c0ded84f69f9e9bb7a5e992ceb5205d9a68aa44891d7a"
	oakPlanDigest  = "f8371923126ba7eb84e0572c57b6a64dd2757d66ed9618167ea445009202da57"
)

func TestWalkingWithoutLaddersUnchanged(t *testing.T) {
	oakWalkDigestOf(t, []System{ActionSystem{}})
	s := islandState(t)
	n := blockNav(t, s)
	if n.ladders != nil {
		t.Fatal("the island opens with ladders")
	}
	route := n.routeToAny(Cell{257, 29, 261}, func(p Cell) bool { return oakGoal(n, p) })
	if got := jsonDigest(t, route); len(route) != 42 || got != oakRouteDigest {
		t.Fatalf("spawn-to-oak route of %d cells, digest %s; pinned 42 cells, %s", len(route), got, oakRouteDigest)
	}
	cmd := oakWalk(t)
	target, radius, why := s.walkTarget(cmd.Action.MoveToParams)
	var m activeMove
	if why != "" {
		t.Fatal(why)
	}
	if why := m.plan(n, s.Entity(cmd.CreatureID).Transform.Position, target, radius); why != "" {
		t.Fatal(why)
	}
	if got := jsonDigest(t, m); len(m.Waypoints) != 38 || m.Total != 19.048886818829175 || got != oakPlanDigest {
		t.Fatalf("oak plan of %d waypoints, %v m, digest %s; pinned 38, 19.048886818829175 m, %s", len(m.Waypoints), m.Total, got, oakPlanDigest)
	}
}

func jsonDigest(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
