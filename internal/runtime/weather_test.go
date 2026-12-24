package runtime

import (
	"reflect"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world"
)

func TestWeatherSnapshotObservationAndDelta(t *testing.T) {
	data, err := LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	data = withCreatureAt(t, data, stagedFeet) // northeast, across the spawn's north/south edge
	r, err := New(Config{CheckpointEveryTicks: 600}, data, ProductionSystems(), NewMemoryEventLog())
	if err != nil {
		t.Fatal(err)
	}
	for range 2999 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	sub := r.Subscribe(4)
	defer sub.Close()
	initial := <-sub.Frames()
	if _, err := initial.JSON(); err != nil {
		t.Fatal(err)
	}
	old := initial.Message.SnapshotMessage.Snapshot.Environment
	if err := r.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	// A flow on the weather boundary arrives before its delta. The
	// projection's cursor must include that exact committed event.
	if n := len(sub.Frames()); n != 2 {
		t.Fatalf("expected a coincident flow and delta, got %d frames", n)
	}
	flow := <-sub.Frames()
	if _, err := flow.JSON(); err != nil {
		t.Fatal(err)
	}
	ev := flow.Message.EventMessage
	if ev == nil || ev.Event.Tick != 3000 || ev.Event.Payload.BlocksChangedEvent == nil ||
		ev.Event.Payload.BlocksChangedEvent.Cause != contracts.BlockChangeCauseFlow {
		t.Fatalf("missing coincident flow: %s", flow.Message.Type())
	}
	frame := <-sub.Frames()
	snap := r.Snapshot()
	if frame.State == nil || frame.State.EventCursor != contracts.EventCursor(ev.Event.Seq) || *frame.State != *stateOf(snap) ||
		frame.State.Blocks.Revision != frame.State.EventCursor {
		t.Fatalf("projection at seq %d: %+v", ev.Event.Seq, frame.State)
	}
	delta := frame.Message.DeltaMessage
	if delta == nil || delta.Delta.Environment == nil {
		t.Fatal(frame.Message.Type())
	}
	if _, err := frame.JSON(); err != nil {
		t.Fatal(err)
	}
	w := snap.Environment
	if w.Region == nil || *w.Region != contracts.WeatherRegionSoutheast || !reflect.DeepEqual(*delta.Delta.Environment, w) || old.Variables[1].UpdatedTick != 0 || w.Variables[1].UpdatedTick != 3000 {
		t.Fatal(old, w)
	}
	o, err := r.Observe("ent_000001")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := contracts.Encode(o); err != nil {
		t.Fatal(err)
	}
	if o.Environment.Region == nil || *o.Environment.Region != contracts.WeatherRegionNortheast {
		t.Fatal(o.Environment)
	}
	ne, _ := r.state.EnvironmentForRegion(contracts.WeatherRegionNortheast)
	// The island is too small for two weathers (ADR 0032).
	if !reflect.DeepEqual(o.Environment, ne) || !reflect.DeepEqual(ne.Variables, w.Variables) {
		t.Fatal(ne, w)
	}
}

// CheckStormTick compares the committed physical state of two synchronously
// stepped runtimes. Restart inserts an event, so later revisions can differ.
func CheckStormTick(t *testing.T, tick contracts.Tick, reference, recovered *Runtime) {
	t.Helper()
	want, got := reference.state, recovered.state
	if want.Tick != tick || got.Tick != tick {
		t.Fatalf("at %d: uninterrupted tick %d, recovered tick %d", tick, want.Tick, got.Tick)
	}
	for _, region := range contracts.WeatherRegionValues {
		a, okA := want.EnvironmentForRegion(region)
		b, okB := got.EnvironmentForRegion(region)
		if !okA || !okB || !reflect.DeepEqual(a, b) {
			t.Fatalf("tick %d, %s: uninterrupted %+v, recovered %+v", tick, region, a, b)
		}
	}
	if a, b := want.LiquidLedger("water"), got.LiquidLedger("water"); a != b {
		t.Fatalf("tick %d: uninterrupted ledger %+v, recovered %+v", tick, a, b)
	}
	// An explicit empty chunk list projects the bodies without decoding terrain.
	a, err := want.BlockWorld([]int{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := got.BlockWorld([]int{})
	if err != nil {
		t.Fatal(err)
	}
	if a.Fingerprint != b.Fingerprint || !reflect.DeepEqual(a.Water, b.Water) {
		t.Fatalf("tick %d: uninterrupted bodies %+v, recovered %+v", tick, a.Water, b.Water)
	}
}

// StormWorld uses W6's climate (bt.W6Climate), the installed materials and actor on a compact
// plateau. Soil runs every 429 ticks, water every 5. A submerged bed must
// retain its withdrawal request across a checkpoint between those steps.
func StormWorld(t *testing.T) WorldData {
	t.Helper()
	// A climate in which it rains from the first hour on.
	return plateauWorldWith(t, 700, 1400, func(m *contracts.WorldManifest) { m.Seed = 87 })
}

// The same single-chunk terrain at the island tick rate lets recovery
// tests take and compare complete checkpoints at every action tick.
func editWorld(t *testing.T) WorldData {
	t.Helper()
	return plateauWorld(t, 100, 1000)
}

func editCommands() []contracts.ActionCommand {
	cmds := stagedCommands()
	cmds[0].Action.DigParams.Cell = contracts.BlockPos{X: 6, Y: 2, Z: 4}
	cmds[1].Action.BuildBlockParams.Cell = contracts.BlockPos{X: 5, Y: 3, Z: 4}
	return cmds
}

func plateauWorld(t *testing.T, step, bio int64) WorldData {
	t.Helper()
	return plateauWorldWith(t, step, bio, nil)
}

// plateauWorldWith is plateauWorld with edit applied to its manifest before
// the bundle is built.
func plateauWorldWith(t *testing.T, step, bio int64, edit func(*contracts.WorldManifest)) WorldData {
	t.Helper()
	m, _, err := readContract[contracts.WorldManifest]("../../worlds/island/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, assets, err := readContract[contracts.AssetManifest]("../../assets/runtime/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	entities, err := readEntities("../../worlds/island/entities.json")
	if err != nil {
		t.Fatal(err)
	}
	m.Geology = nil
	m.Blocks = bt.Rules(16, 16, 16)
	m.Clock.StepMillis, m.Clock.BioStepMillis = step, bio
	m.Placement = contracts.PlacementBounds{Min: contracts.BlockPos{X: 1, Y: 1, Z: 1}, Max: contracts.BlockPos{X: 14, Y: 14, Z: 14}}
	bt.W6Climate(t, &m) // W6 weather, winter off: the storm and edit scenarios assume its rain
	if edit != nil {
		edit(&m)
	}
	fill := func(x, y, z int) uint16 {
		switch {
		case y == 0:
			return bt.Bedrock
		case y == 2 && x >= 10 && x < 12 && z >= 10 && z < 12:
			return bt.Water
		case y == 2 && x == 6 && z == 4:
			return bt.Stone
		case y <= 2:
			return bt.Grass
		default:
			return bt.Air
		}
	}
	export := bt.World(m.Blocks, fill, bt.ContactWet(m.Blocks, fill), []contracts.WaterBody{{
		ID: "wb_test", Kind: contracts.WaterBodyKindPool, Anchor: contracts.BlockPos{X: 10, Y: 2, Z: 10},
		LevelMm: 1375, VolumeLiters: new(int64(375)), Falls: []contracts.WaterFall{},
	}})
	entities[0].Transform.Position = contracts.Vec3{X: 2.25, Y: 1.5, Z: 2.25}
	entities[1].Transform.Position = contracts.Vec3{X: 4.25, Y: 1.5, Z: 4.25}
	m.Vegetation.Founders = m.Vegetation.Founders[:1]
	m.Vegetation.Founders[0].Support = contracts.BlockPos{X: 8, Y: 2, Z: 8}
	m.Vegetation.SeedLots = []contracts.SeedLot{} // the island's seed bank lies outside the plateau
	export.Plants, err = world.OpeningNamedPlants(m.Vegetation, entities[:2])
	if err != nil {
		t.Fatal(err)
	}
	bt.Reseal(&export)
	manifest, err := contracts.Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := contracts.Encode(export)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := world.NewBundle(m, catalog, export, bundleID(world.NavigationRulesVersion, manifest, blocks, assets))
	if err != nil {
		t.Fatal(err)
	}
	return WorldData{Manifest: m, Entities: entities[:2], Bundle: bundle}
}

// StormState is a test-only snapshot of a synchronously stepped runtime.
func StormState(r *Runtime) *world.State { return r.state.Clone() }
