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
	old := (<-sub.Frames()).Message.SnapshotMessage.Snapshot.Environment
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
	if o.Environment.Region == nil || *o.Environment.Region != contracts.WeatherRegionNortheast {
		t.Fatal(o.Environment)
	}
	ne, _ := r.state.EnvironmentForRegion(contracts.WeatherRegionNortheast)
	if !reflect.DeepEqual(o.Environment, ne) || reflect.DeepEqual(ne.Variables, w.Variables) {
		t.Fatal(ne, w)
	}
}
