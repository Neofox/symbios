package runtime

import (
	"slices"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// The staged island scenario (plan 4, Task 6). ent_000001 stands at the centre
// of stagedFeet with its seed inventory. It can dig the exposed stone at
// stagedDig, then build the block.stone that yields at stagedBuild, without
// moving. No gatherable scenery is within 2.5 m. All three cells lie in chunk
// stagedChunk. The cells come from a one-off search over the island export:
// the standable feet cell nearest the spawn cell (257, 29, 261), by distance
// and then volume index, where those three conditions hold, the stone also
// ranks within the first 64 exposed solids in reach, nearest first, as
// Observation.blocks.nearby lists them, the build cell is the feet's north
// neighbour, and the observation offers the pond marker ent_000014 as a
// move_to target and no drink. Re-scouted for the redesigned island (W2.2).
var (
	stagedFeet  = contracts.BlockPos{X: 288, Y: 25, Z: 241}
	stagedDig   = contracts.BlockPos{X: 290, Y: 25, Z: 241}
	stagedBuild = contracts.BlockPos{X: 288, Y: 25, Z: 240}
)

const (
	stagedChunk     = 1522
	stagedDigID     = contracts.CommandID("cmd_stageddig01")
	stagedBuildID   = contracts.CommandID("cmd_stagedbuild01")
	stagedWallMilli = 1_796_637_600_000
)

// stagedIsland is the installed island with ent_000001 moved to the centre of
// stagedFeet. Its inventory is the seed's.
func stagedIsland(t testing.TB) WorldData {
	t.Helper()
	return waterIsland(t, stagedFeet)
}

// waterIsland is the installed island with ent_000001 moved to the centre of
// feet (plan 5, Task 8). Its inventory is the seed's.
func waterIsland(t testing.TB, feet contracts.BlockPos) WorldData {
	t.Helper()
	data, err := LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	return withCreatureAt(t, data, feet)
}

func withCreatureAt(t testing.TB, data WorldData, feet contracts.BlockPos) WorldData {
	t.Helper()
	data.Entities = slices.Clone(data.Entities)
	i := slices.IndexFunc(data.Entities, func(e contracts.Entity) bool { return e.ID == "ent_000001" })
	if i < 0 {
		t.Fatal("the island has no ent_000001")
	}
	v := data.Manifest.Blocks.Volume
	data.Entities[i].Transform.Position = contracts.Vec3{
		X: v.Origin.X + (float64(feet.X)+0.5)*v.BlockMeters,
		Y: v.Origin.Y + float64(feet.Y)*v.BlockMeters,
		Z: v.Origin.Z + (float64(feet.Z)+0.5)*v.BlockMeters,
	}
	return data
}

// stagedCommands are the staged dig and build as command file entries:
// observed at tick 0 and expiring at once, so a CommandScript restamps them.
func stagedCommands() []contracts.ActionCommand {
	cmd := func(id contracts.CommandID, action contracts.ActionParams) contracts.ActionCommand {
		return contracts.ActionCommand{CommandID: id, WorldID: "wld_island", CreatureID: "ent_000001",
			Issuer: contracts.CommandIssuerTestScript, IssuedAtUnixMillis: stagedWallMilli, Action: action}
	}
	return []contracts.ActionCommand{
		cmd(stagedDigID, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: stagedDig}}),
		cmd(stagedBuildID, contracts.ActionParams{BuildBlockParams: &contracts.BuildBlockParams{ItemType: "block.stone", Cell: stagedBuild}}),
	}
}

// stagedConfig fixes the wall clock, so committed events are reproducible.
func stagedConfig() Config {
	return Config{Now: func() time.Time { return time.UnixMilli(stagedWallMilli) }}
}

// stagedRuntime starts a runtime on data with an in-memory log.
func stagedRuntime(t testing.TB, data WorldData) (*Runtime, *MemoryEventLog) {
	t.Helper()
	log := NewMemoryEventLog()
	r, err := New(stagedConfig(), data, nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return r, log
}

// committed is every event in log, in seq order.
func committed(t testing.TB, log *MemoryEventLog) []contracts.WorldEvent {
	t.Helper()
	all, more, err := log.After(t.Context(), "wld_island", 0, 1_000_000)
	if err != nil || more {
		t.Fatal(more, err)
	}
	return all
}

// blocksChangedOf is the one blocks_changed that command id caused.
func blocksChangedOf(t testing.TB, events []contracts.WorldEvent, id contracts.CommandID) contracts.WorldEvent {
	t.Helper()
	var found []contracts.WorldEvent
	for _, e := range events {
		if e.Payload.BlocksChangedEvent != nil && e.CorrelationID != nil && *e.CorrelationID == contracts.CorrelationID(id) {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s caused %d blocks_changed events", id, len(found))
	}
	return found[0]
}

func TestStagedScenarioIsAdmissible(t *testing.T) {
	data := stagedIsland(t)
	r, log := stagedRuntime(t, data)
	nav, err := r.state.Navigation()
	if err != nil {
		t.Fatal(err)
	}
	actor := r.state.Entity("ent_000001")
	if feet, ok := nav.CellAt(actor.Transform.Position); !ok || feet != (world.Cell{X: int(stagedFeet.X), Y: int(stagedFeet.Y), Z: int(stagedFeet.Z)}) || !nav.Standable(feet) {
		t.Fatalf("ent_000001 stands in %v (standable %v), want %v", feet, nav.Standable(feet), stagedFeet)
	}
	start := slices.Clone(actor.Inventory.Items)

	cmds := stagedCommands()
	script := NewCommandScript(cmds)
	if err := script.Pump(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if o, _ := r.Outcome(stagedDigID); o.Status != contracts.ActionStatusAccepted {
		t.Fatalf("staged dig: %+v", o)
	}
	pumpTicks(t, r, script, 300)
	for _, c := range cmds {
		if o, _ := r.Outcome(c.CommandID); o.Status != contracts.ActionStatusCompleted {
			t.Fatalf("%s: %+v", c.CommandID, o)
		}
	}
	events := committed(t, log)
	dig := blocksChangedOf(t, events, stagedDigID).Payload.BlocksChangedEvent
	build := blocksChangedOf(t, events, stagedBuildID).Payload.BlocksChangedEvent
	if len(dig.Changes) != 1 || dig.Changes[0] != (contracts.BlockCellChange{B: stagedDig, From: "stone", To: "air"}) ||
		len(build.Changes) != 1 || build.Changes[0] != (contracts.BlockCellChange{B: stagedBuild, From: "air", To: "stone"}) {
		t.Fatalf("dig %+v, build %+v", dig.Changes, build.Changes)
	}
	for _, e := range []*contracts.BlocksChangedEvent{dig, build} {
		if len(e.Chunks) != 1 || e.Chunks[0].C != stagedChunk {
			t.Fatalf("edit chunks %+v, want [%d]", e.Chunks, stagedChunk)
		}
	}
	if got := r.state.Entity("ent_000001").Inventory.Items; !slices.Equal(got, start) {
		t.Fatalf("inventory %v after dig and build, want the seed's %v", got, start)
	}
}
