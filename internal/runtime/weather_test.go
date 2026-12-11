package runtime

import (
	"reflect"
	"testing"

	"symbios/generated/go/contracts"
)

func TestWeatherSnapshotObservationAndDelta(t *testing.T) {
	data := stagedIsland(t) // the staged digger is northeast, across the spawn's north/south edge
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
	frame := <-sub.Frames()
	delta := frame.Message.DeltaMessage
	if delta == nil || delta.Delta.Environment == nil {
		t.Fatal(frame.Message.Type())
	}
	if _, err := frame.JSON(); err != nil {
		t.Fatal(err)
	}
	w := r.Snapshot().Environment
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
	if !reflect.DeepEqual(o.Environment, ne) || reflect.DeepEqual(ne.Variables, w.Variables) {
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
