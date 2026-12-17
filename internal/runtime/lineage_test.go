package runtime

import (
	"crypto/sha256"
	"encoding/json/v2"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
	"symbios/internal/world"
)

// Two annuals stand two blocks apart. The second sibling on the east bed
// sprouts. Its first release flies west into the first parent's eastern
// seed, and both expire under the still standing stems.
func lineageTrial(t *testing.T) (WorldData, c.LabTraceSelection) {
	t.Helper()
	m, entities, err := LoadLabSeed("../../worlds/island")
	if err != nil {
		t.Fatal(err)
	}
	m.Geology = nil
	m.Blocks = bt.Rules(32, 16, 32)
	m.Placement = c.PlacementBounds{Min: c.BlockPos{X: 1, Y: 1, Z: 1}, Max: c.BlockPos{X: 30, Y: 14, Z: 30}}
	m.Seed, m.Clock.StepMillis, m.Clock.StartTimeOfDay = 9, 1000, 0.5
	bt.W6Climate(t, &m)
	m.Climate.LatitudeDegrees, m.Climate.AxialTiltDegrees = 0, 0
	entities[0].Transform.Position = c.Vec3{X: 2.25, Y: 1.5, Z: 2.25}
	sp := &m.Vegetation.Species[0]
	sp.DispersalRadius, sp.ViabilityMs, sp.ProductionPerDay = 1, 600000, 5000
	for i := range sp.Stages[:5] {
		sp.Stages[i].DurationMs = 1
		if i > 0 {
			sp.Stages[i].NutrientsPerDay = 500
		}
	}
	m.Vegetation.Founders = []c.PlantFounder{}
	east := c.BlockPos{X: 12, Y: 2, Z: 10}
	m.Vegetation.SeedLots = []c.SeedLot{
		{Species: sp.Slug, Support: c.BlockPos{X: 10, Y: 2, Z: 10}, Count: 1},
		{Species: sp.Slug, Support: east, Count: 1},
		{Species: sp.Slug, Support: east, Count: 1},
		{Species: sp.Slug, Support: c.BlockPos{X: 6, Y: 2, Z: 4}, Count: 1},
	}
	w := bt.World(m.Blocks, func(_, y, _ int) uint16 {
		if y <= 2 {
			return bt.Grass
		}
		return bt.Air
	}, nil, nil)
	data, err := NewLabWorld(m, entities[:1], w, "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	return data, c.LabTraceSelection{Support: east, Species: sp.Slug, Ordinal: 1}
}

func TestW4Lineage(t *testing.T) {
	data, selection := lineageTrial(t)
	const merge, until c.Tick = 1500, 2400
	var cp LabCheckpoint
	var entries []c.LabLineageEntry
	type result struct {
		hash   string
		cursor c.EventCursor
		next   uint64
		events [32]byte
	}
	run := func(in LabInputs) (result, []string) {
		t.Helper()
		var out result
		var trace []string
		in.OnLineage = func(batch []c.LabLineageEntry) error {
			for _, e := range batch {
				raw, err := c.Encode(e)
				if err != nil {
					return err
				}
				trace = append(trace, string(raw))
				entries = append(entries, e)
			}
			return nil
		}
		events := sha256.New()
		_, err := RunLabWithInputs(data, until, stagedConfig().Now, in, func(s *world.State, b []c.WorldEvent) error {
			if len(b) > 0 {
				raw, err := json.Marshal(b, json.Deterministic(true))
				if err != nil {
					return err
				}
				events.Write(raw)
			}
			if s.Tick == until {
				var err error
				out.hash, err = s.Hash()
				if err != nil {
					return err
				}
				out.cursor = s.DurableCursor()
				raw, err := s.MarshalCheckpoint()
				if err != nil {
					return err
				}
				saved, err := world.RestoreCheckpoint(raw, data.Bundle)
				if err != nil {
					return err
				}
				_, rng, err := saved.LabPlantEvidence()
				if err != nil {
					return err
				}
				var stream world.Rand
				if err := json.Unmarshal(rng, &stream); err != nil {
					return err
				}
				out.next = stream.Uint64()
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		copy(out.events[:], events.Sum(nil))
		return out, trace
	}
	on, trace := run(LabInputs{Trace: &selection, Checkpoints: map[c.Tick]*LabCheckpoint{merge: &cp}})
	if len(entries) == 0 {
		t.Fatal("missing trace")
	}
	var transitions []c.Slug
	for _, e := range entries {
		transitions = append(transitions, e.Transition)
	}
	if !slices.Equal(transitions, []c.Slug{"seed", "germination", "sprout", "young", "mature", "fruiting", "withered", "annual", "release", "merge", "expiry"}) {
		t.Fatal(trace)
	}
	child := c.LabTraceSelection{Support: c.BlockPos{X: 11, Y: 2, Z: 10}, Species: selection.Species, CohortTick: merge, Ordinal: 1}
	if entries[1].Source != selection || *entries[1].OwnerID != "scn_000003" || *entries[8].Offspring != child || entries[10].Source != child || entries[10].Tick != 2100 || *entries[10].ParentID != *entries[1].OwnerID {
		t.Fatal(trace)
	}
	off, empty := run(LabInputs{})
	resumed, tail := run(LabInputs{Trace: &selection, Resume: &cp})
	if on != off || len(empty) != 0 || resumed.hash != on.hash || resumed.next != on.next || resumed.cursor != on.cursor || !slices.Equal(trace[10:], tail) {
		t.Fatal("observer effect", on, off, resumed, tail)
	}
	reject := func(in LabInputs) {
		t.Helper()
		if _, err := RunLabWithInputs(data, until, stagedConfig().Now, in, func(*world.State, []c.WorldEvent) error { t.Fatal("visited invalid run"); return nil }); err == nil {
			t.Fatal("invalid trace accepted")
		}
	}
	other := selection
	other.Ordinal = 0
	reject(LabInputs{Trace: &other, Resume: &cp})
	reject(LabInputs{Resume: &cp})
	other.Ordinal = 2
	reject(LabInputs{Trace: &other})
	cp.Trace.Source.Ordinal = 0
	reject(LabInputs{Trace: &selection, Resume: &cp})
}

func TestW4LineageDig(t *testing.T) {
	data, selection := lineageTrial(t)
	cmd := stagedCommands()[0]
	cmd.ObservedTick, cmd.ExpiresAtTick = 1, 100
	selection.Support, selection.Ordinal = c.BlockPos{X: 6, Y: 2, Z: 4}, 0
	cmd.Action.DigParams.Cell = selection.Support
	var trace []c.LabLineageEntry
	in := LabInputs{Trace: &selection, Commands: []c.LabCommand{{SubmitTick: 1, Command: cmd}}, OnLineage: func(b []c.LabLineageEntry) error { trace = append(trace, b...); return nil }}
	_, err := RunLabWithInputs(data, 400, stagedConfig().Now, in, func(*world.State, []c.WorldEvent) error { return nil })
	if err != nil || len(trace) != 2 || trace[1].Transition != "excavation" || trace[1].Tick >= 300 {
		t.Fatal(err, trace)
	}
}

func TestW4LineageSplitAndLimit(t *testing.T) {
	data, selection := lineageTrial(t)
	// Follow the non-winning sibling in parallel with a generation 32
	// cursor observing the winner. Both see the same production receipts.
	last := lineage{Source: selection, Generation: 32}
	selection.Ordinal = 0
	var cp LabCheckpoint
	checkpoints := map[c.Tick]*LabCheckpoint{}
	var rows, limit []c.LabLineageEntry
	in := LabInputs{Trace: &selection, Checkpoints: checkpoints, OnLineage: func(batch []c.LabLineageEntry) error {
		rows = append(rows, batch...)
		if batch[0].Transition == "remap" {
			checkpoints[batch[0].Tick] = &cp
			// Observer-owned pointers must not reach the continuation.
			*batch[0].Offspring = c.LabTraceSelection{}
		}
		return nil
	}}
	_, err := RunLabWithInputs(data, 1800, stagedConfig().Now, in, func(s *world.State, _ []c.WorldEvent) error {
		limit = append(limit, last.advance(s)...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[1].Transition != "remap" || rows[1].Source != selection || rows[2].Transition != "expiry" || rows[2].Source.Ordinal != 1 || rows[2].Tick != 600 {
		t.Fatal(rows)
	}
	if !last.Done || len(limit) != 9 || limit[8].Transition != "generation_limit" || limit[8].Tick != 1500 {
		t.Fatal(limit)
	}
	raw, err := json.Marshal(cp, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	var saved LabCheckpoint
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	rows = nil
	in.Resume = &saved
	_, err = RunLabWithInputs(data, 1800, stagedConfig().Now, in, func(*world.State, []c.WorldEvent) error { return nil })
	if err != nil || len(rows) != 1 || rows[0].Transition != "expiry" || rows[0].Source.Ordinal != 1 {
		t.Fatal(rows, err)
	}
}
