package runtime_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
	"symbios/internal/world/ckpttest"
)

func TestW6WorkshopReplay(t *testing.T) {
	data := runtime.WorkshopTestWorld(t)
	control := runtime.NewMemoryEventLog()
	whole := fireBricks(t, data, func() runtime.EventLog { return control }, nil, false)
	for _, backend := range []string{"file", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			for _, path := range []string{"ownership", "pruned"} {
				t.Run(path, func(t *testing.T) {
					resumed := fireBricks(t, data, workshopOpener(t, backend), control, path == "pruned")
					compareFields(t, whole, resumed)
					runtime.CheckStormTick(t, 1290, whole, resumed)
				})
			}
		})
	}
}

// The same commands run uninterrupted, with repeated restarts, and with
// short retention followed by one restart while a second batch is ready.
func fireBricks(t *testing.T, data runtime.WorldData, open func() runtime.EventLog, control runtime.EventLog, prune bool) *runtime.Runtime {
	t.Helper()
	ctx := t.Context()
	cfg := runtime.StagedConfig()
	cfg.Logger = slog.New(slog.DiscardHandler)
	cfg.CheckpointEveryTicks = 30
	if prune {
		cfg.CheckpointEveryTicks = 335 // retain the first pickup, with its load already pruned
	}
	log := open()
	r := runtime.WorkshopRuntime(t, cfg, data, log, prune)
	var tick c.Tick
	advance := func(end c.Tick) {
		t.Helper()
		for ; tick < end; tick++ {
			if err := r.Tick(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	submit := func(id c.CommandID, p c.ActionParams, refuse c.ActionReasonCode) c.ActionCommand {
		t.Helper()
		cmd := c.ActionCommand{CommandID: id, WorldID: parityWorld, CreatureID: "ent_000001", Issuer: "test_script",
			IssuedAtUnixMillis: c.UnixMillis(cfg.Now().UnixMilli()), ObservedTick: tick, ExpiresAtTick: tick + 1, Action: p}
		o, err := r.SubmitAction(ctx, cmd)
		valid := o.Status == "accepted"
		if refuse != "" {
			valid = o.Status == "rejected" && o.ReasonCode != nil && *o.ReasonCode == refuse
		}
		if err != nil || o.Replayed || !valid {
			t.Fatalf("tick %d, %s: %+v, %v", tick, id, o, err)
		}
		return cmd
	}
	gather := func(id c.CommandID, node c.EntityID) {
		t.Helper()
		submit(id, c.ActionParams{GatherParams: &c.GatherParams{TargetEntityID: &node, MaxQuantity: new(int64(100))}}, "")
		advance(tick + 10)
		if o, ok := r.Outcome(id); !ok || o.Status != "completed" {
			t.Fatal(id, o)
		}
	}
	craft := func(load *c.CommandID) c.ActionParams {
		return c.ActionParams{CraftParams: &c.CraftParams{RecipeID: "recipe.fire_brick", StationEntityID: new(c.EntityID("ent_kiln")), CollectLoadID: load}}
	}
	var markers []c.EventSeq
	var ready *c.StationJob
	restart := func(name string, cpTick c.Tick, nextPeriod int) {
		t.Helper()
		if control == nil || prune != (name == "pruned") {
			return
		}
		before := r.Snapshot()
		committedHash := runtime.StateHash(t, r)
		log = open()
		cp := latestOf(t, log)
		if cp.Tick != cpTick || cp.Format != 22 || before.Tick != tick || cp.EventCursor > before.EventCursor ||
			cpTick < tick && cp.EventCursor == before.EventCursor {
			t.Fatalf("%s: tick %d, cursor %d, checkpoint %d/%d", name, before.Tick, before.EventCursor, cp.Tick, cp.EventCursor)
		}
		if name == "firing" || name == "ready" || name == "collecting" || name == "collected" {
			badWorkshopRestore(t, data, log, cp, name)
		}
		if name == "firing" || name == "collected" {
			corruptPaidStock(t, data, log, cp, ready)
		}
		var probe *stormLogProbe
		if name == "due-1" {
			probe = &stormLogProbe{EventLog: log}
			log = probe
		}
		cfg.CheckpointEveryTicks = nextPeriod
		var err error
		r, err = runtime.Restore(ctx, cfg, data, runtime.ProductionSystems(), log)
		if err != nil {
			t.Fatal(name, err)
		}
		after := r.Snapshot()
		if after.Revision != 0 || after.Epoch == before.Epoch || after.Tick != tick || after.EventCursor != before.EventCursor ||
			runtime.StateHash(t, r) != committedHash || log.Cursor(parityWorld) != before.EventCursor || !reflect.DeepEqual(before.Entities, after.Entities) {
			t.Fatalf("%s changed while restoring at tick %d", name, tick)
		}
		if err := r.Start(ctx); err != nil {
			t.Fatal(err)
		}
		events := allEvents(t, log)
		marker := events[len(events)-1]
		p := marker.Payload.WorldStartedEvent
		if len(events) != int(before.EventCursor)+1 || marker.Seq != c.EventSeq(before.EventCursor)+1 || marker.Tick != tick ||
			p == nil || p.Mode != "restored" || p.RestoredFromTick == nil || *p.RestoredFromTick != tick || p.Epoch != after.Epoch ||
			!reflect.DeepEqual(cp, latestOf(t, log)) {
			t.Fatal(name, "invalid restored start", marker)
		}
		markers = append(markers, marker.Seq)
		if probe != nil {
			failedWorkshopAppend(t, r, probe)
		}
		t.Logf("%s at %d, checkpoint %d, replayed %d events", name, tick, cp.Tick, before.EventCursor-cp.EventCursor)
	}
	job := func(load c.CommandID, state c.StationJobState, due c.Tick) {
		t.Helper()
		j := runtime.StormState(r).Entity("ent_kiln").Job
		if load == "" && j != nil || load != "" && (j == nil || j.LoadCommandID != load || j.State != state || j.DueTick != due || j.LoadedTick != due-600 || j.RecipeID != "recipe.fire_brick") {
			t.Fatalf("tick %d, expected %s %s due %d, got %+v", tick, load, state, due, j)
		}
	}

	gather("cmd_fireclay", "ent_clay")
	gather("cmd_firefuel", "ent_fuel")
	load := submit("cmd_firefirst", craft(nil), "")
	advance(30)
	restart("loading", 30, 300)
	job("", "", 0)
	advance(40)
	job(load.CommandID, "running", 640)
	for i := range 4 {
		gather(c.CommandID(fmt.Sprintf("cmd_fillpack%d", i)), "ent_apples")
	}
	advance(600)
	restart("firing", 600, 213)
	job(load.CommandID, "running", 640)
	// The water draw fills the last slot, on the very tick the job
	// becomes ready. A failed append must undo both changes.
	advance(620)
	submit("cmd_firewater", c.ActionParams{GatherParams: &c.GatherParams{Source: &c.WaterSource{BodyID: "wb_test", Cell: c.BlockPos{X: 10, Y: 2, Z: 10}}}}, "")
	advance(639)
	restart("due-1", 639, 213)
	restart("after failed append", 639, 213)
	job(load.CommandID, "running", 640)
	advance(640)
	restart("ready", 639, 213)
	job(load.CommandID, "ready", 640)
	submit("cmd_firefull", craft(&load.CommandID), "inventory_full")
	restart("blocked", 639, 133)
	job(load.CommandID, "ready", 640)
	submit("cmd_fireeat1", c.ActionParams{EatParams: &c.EatParams{ItemType: new(c.Slug("food.apple"))}}, "")
	advance(660)
	pickup := submit("cmd_firepickup", craft(&load.CommandID), "")
	advance(665)
	restart("collecting", 665, 335)
	job(load.CommandID, "ready", 640)
	ready = runtime.StormState(r).Entity("ent_kiln").Job
	advance(670)
	if prune {
		// A newer collection can outlive its load. Read the real tick-670
		// checkpoint without switching the live run to default retention.
		cp := latestOf(t, log)
		resumed, err := runtime.Restore(ctx, cfg, data, runtime.ProductionSystems(), log)
		if err != nil || cp.Tick != 670 || runtime.StateHash(t, resumed) != runtime.StateHash(t, r) {
			t.Fatal("pruned load", cp.Tick, err)
		}
		_, loaded := resumed.Outcome(load.CommandID)
		got, retained := resumed.Outcome(pickup.CommandID)
		if loaded || !retained || got.Status != "completed" {
			t.Fatal("expected only the pickup", loaded, got)
		}
		corruptPaidStock(t, data, log, cp, ready)
	}
	restart("collected", 670, 600)
	job("", "", 0)
	next := submit("cmd_firesecond", craft(nil), "")
	// Restart on the checkpoint tick itself. A replayed tail would keep
	// records that the live run's short book has already dropped.
	advance(1005)
	restart("pruned", 1005, 600)
	advance(1290)
	restart("second ready", 1200, 600)
	job(next.CommandID, "ready", 1290)
	if prune {
		retryFiring(t, r, log, load, pickup)
	}
	submit("cmd_firestale", craft(&load.CommandID), "unknown_target")
	job(next.CommandID, "ready", 1290)
	if control != nil {
		compareFiring(t, control, log, markers)
	}
	return r
}

func retryFiring(t *testing.T, r *runtime.Runtime, log runtime.EventLog, cmds ...c.ActionCommand) {
	t.Helper()
	ctx := t.Context()
	committedHash := runtime.StateHash(t, r)
	before, rows := r.Snapshot(), admissionsOf(t, log)
	for _, cmd := range cmds {
		if _, ok := r.Outcome(cmd.CommandID); ok {
			t.Fatalf("%s still in memory", cmd.CommandID)
		}
		row, ok, err := log.Command(ctx, cmd.CommandID)
		if err != nil || !ok || row.Outcome.Status != "completed" || len(row.Outcome.EventSeqs) != 3 {
			t.Fatal(row, err)
		}
		retry, err := r.SubmitAction(ctx, cmd)
		want := row.Outcome
		want.Replayed = true
		if err != nil || !reflect.DeepEqual(retry, want) {
			t.Fatal(retry, want, err)
		}
		var clay, fuel, credits int64
		for _, event := range allEvents(t, log) {
			v := event.Payload.InventoryChangedEvent
			if v == nil || event.CorrelationID == nil {
				continue
			}
			switch *event.CorrelationID {
			case "cmd_firefirst":
				if v.ItemType == "material.wet_clay" {
					clay -= v.Delta
				}
				if v.ItemType == "material.twig" {
					fuel -= v.Delta
				}
			case "cmd_firepickup":
				if v.ItemType == "block.brick" {
					credits += v.Delta
				}
			}
		}
		if clay != 1 || fuel != 2 {
			t.Fatal("first load debits", clay, fuel)
		}
		t.Logf("retried %s from durable row at %v, clay %d, twigs %d, bricks %d", cmd.CommandID, retry.EventSeqs, clay, fuel, credits)
		restoredHash := runtime.StateHash(t, r)
		if restoredHash != committedHash || !retry.Replayed || credits != 1 {
			t.Fatal(restoredHash, retry, credits)
		}
	}
	if !reflect.DeepEqual(before, r.Snapshot()) || !reflect.DeepEqual(rows, admissionsOf(t, log)) {
		t.Fatal("durable retry changed state or command rows")
	}
}

func compareFiring(t *testing.T, control, log runtime.EventLog, markers []c.EventSeq) {
	t.Helper()
	// Map each original event to its new position, not just the terminal
	// event. An admission and its completion can straddle several markers.
	got, want := withoutEpochs(allEvents(t, log)), withoutEpochs(allEvents(t, control))
	if len(got) != len(want)+len(markers) {
		t.Fatal("different event counts")
	}
	shift := func(seq c.EventSeq) c.EventSeq {
		for _, marker := range markers {
			if seq >= marker {
				seq++
			}
		}
		return seq
	}
	for _, e := range want {
		e.Seq = shift(e.Seq)
		sameJSON(t, "workshop event", []c.WorldEvent{got[e.Seq-1]}, []c.WorldEvent{e})
	}
	actual, expected := admissionsOf(t, log), admissionsOf(t, control)
	if len(actual) != len(expected) {
		t.Fatal("different command counts")
	}
	for i, row := range expected {
		o := row.Outcome
		o.EventSeqs = slices.Clone(o.EventSeqs)
		for j, seq := range o.EventSeqs {
			o.EventSeqs[j] = shift(seq)
		}
		if actual[i].FirstSeq != shift(row.FirstSeq) {
			t.Fatal("wrong admission cursor", row.Command.CommandID)
		}
		sameJSON(t, "workshop command", []c.ActionCommand{actual[i].Command}, []c.ActionCommand{row.Command})
		sameJSON(t, "workshop outcome", []c.ActionOutcome{actual[i].Outcome}, []c.ActionOutcome{o})
	}
}

// Change one record on the way out of the store. Even rejected restores
// go through the actual log interface, with the original history intact.
type workshopFault struct {
	runtime.EventLog
	cp         runtime.Checkpoint
	falseReady bool
}

func (l workshopFault) LatestCheckpoint(context.Context, c.WorldID) (runtime.Checkpoint, bool, error) {
	return l.cp, true, nil
}

func (l workshopFault) After(ctx context.Context, id c.WorldID, cursor c.EventCursor, limit int) ([]c.WorldEvent, bool, error) {
	page, more, err := l.EventLog.After(ctx, id, cursor, limit)
	if l.falseReady {
		for i, e := range page {
			if job := e.Payload.StationJobChangedEvent; job != nil && job.Transition == "ready" {
				bad := *job
				bad.LoadCommandID = "cmd_notthisjob"
				page[i].Payload.StationJobChangedEvent = &bad
			}
		}
	}
	return page, more, err
}

// Drop an outstanding paid batch at 600 or put the exact ready batch from
// tick 665 back after its output was credited at 670. Both keep a valid CRC.
func corruptPaidStock(t *testing.T, data runtime.WorldData, log runtime.EventLog, cp runtime.Checkpoint, replacement *c.StationJob) {
	t.Helper()
	parts := ckpttest.Read(t, cp.State)
	var entities []c.Entity
	if err := json.Unmarshal(parts["entities"], &entities); err != nil {
		t.Fatal(err)
	}
	kiln := &entities[len(entities)-1]
	if kiln.ID != "ent_kiln" || (kiln.Job == nil) == (replacement == nil) {
		t.Fatal("unexpected stock", kiln)
	}
	kiln.Job = replacement
	var err error
	parts["entities"], err = json.Marshal(entities)
	if err != nil {
		t.Fatal(err)
	}
	bad := cp
	bad.State = parts.Frame(t)
	logWithFault := workshopFault{EventLog: log, cp: bad}
	if _, err := runtime.Restore(t.Context(), runtime.StagedConfig(), data, runtime.ProductionSystems(), logWithFault); err == nil || !strings.Contains(err.Error(), "batch") {
		t.Errorf("tick %d accepted inconsistent paid stock or wrong rejection: %v", cp.Tick, err)
	}
}

func badWorkshopRestore(t *testing.T, data runtime.WorldData, log runtime.EventLog, cp runtime.Checkpoint, stage string) {
	t.Helper()
	ctx := t.Context()
	restore := func(bad runtime.Checkpoint, systems []world.System, falseReady bool) error {
		_, err := runtime.Restore(ctx, runtime.StagedConfig(), data, systems, workshopFault{log, bad, falseReady})
		return err
	}
	before, rows := allEvents(t, log), admissionsOf(t, log)
	switch stage {
	case "ready":
		i := slices.IndexFunc(before, func(e c.WorldEvent) bool {
			j := e.Payload.StationJobChangedEvent
			return j != nil && j.Transition == "ready"
		})
		if i < 0 {
			t.Fatal("no readiness event in tail")
		}
		if err := restore(cp, runtime.ProductionSystems(), true); !errors.Is(err, runtime.ErrReplayDiverged) || !strings.Contains(err.Error(), fmt.Sprintf("seq %d:", before[i].Seq)) {
			t.Fatal("false ready transition", err)
		}
	case "collecting", "collected":
		parts := ckpttest.Read(t, cp.State)
		var commands []world.CommandRecordState
		if err := json.Unmarshal(parts["commands"], &commands); err != nil {
			t.Fatal(err)
		}
		pickup := &commands[len(commands)-1]
		if pickup.Command.CommandID != "cmd_firepickup" {
			t.Fatal(pickup.Command.CommandID)
		}
		reject := func(reason string) {
			t.Helper()
			var err error
			parts["commands"], err = json.Marshal(commands)
			if err != nil {
				t.Fatal(err)
			}
			cpBad := cp
			cpBad.State = parts.Frame(t)
			if err := restore(cpBad, runtime.ProductionSystems(), false); err == nil || !strings.Contains(err.Error(), reason) {
				t.Errorf("expected %s refusal, got %v", reason, err)
			}
		}
		load := pickup.Command.Action.CraftParams.CollectLoadID
		original := *load
		*load = "cmd_firestale"
		if stage == "collecting" {
			reject("invalid craft duration")
		} else {
			reject("invalid batch collection")
			*load = original
			*pickup.Outcome.StartedTick++
			reject("invalid batch timing")
		}
	case "firing":
		systems := slices.DeleteFunc(runtime.ProductionSystems(), func(s world.System) bool { return s.Name() == "workshop" })
		if err := restore(cp, systems, false); !errors.Is(err, world.ErrScheduleChanged) {
			t.Fatal("no workshop", err)
		}
		for _, tc := range []struct {
			name, reason string
			edit         func(*runtime.Checkpoint, ckpttest.Parts, []c.Entity)
		}{
			{"old format", "row format 15", func(cp *runtime.Checkpoint, _ ckpttest.Parts, _ []c.Entity) { cp.Format = 15 }},
			{"cursor", "row cursor", func(cp *runtime.Checkpoint, _ ckpttest.Parts, _ []c.Entity) { cp.EventCursor++ }},
			{"protocol", "protocol", func(_ *runtime.Checkpoint, p ckpttest.Parts, _ []c.Entity) {
				p["protocol"] = []byte(`"` + string(c.CurrentProtocolVersion) + `-other"`)
			}},
			{"bundle", "bundle", func(_ *runtime.Checkpoint, p ckpttest.Parts, _ []c.Entity) {
				p["bundle"] = []byte(`"` + strings.Repeat("0", 64) + `"`)
			}},
			{"due tick", "invalid or duplicate job", func(_ *runtime.Checkpoint, _ ckpttest.Parts, e []c.Entity) { e[len(e)-1].Job.DueTick++ }},
			{"early readiness", "invalid job readiness", func(_ *runtime.Checkpoint, _ ckpttest.Parts, e []c.Entity) { e[len(e)-1].Job.State = "ready" }},
			{"capacity", "inventory capacity", func(_ *runtime.Checkpoint, _ ckpttest.Parts, e []c.Entity) { e[0].Inventory.Capacity++ }},
			{"asleep", "asleep", func(_ *runtime.Checkpoint, _ ckpttest.Parts, e []c.Entity) { e[0].Creature.Asleep = true }},
			{"orphan activity", "activity", func(_ *runtime.Checkpoint, _ ckpttest.Parts, e []c.Entity) {
				e[0].Activity = &c.Activity{CommandID: "cmd_firefirst", Kind: "craft", StartedTick: 21, Phase: "perform", Progress: .5}
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				bad := cp
				parts := ckpttest.Read(t, cp.State)
				var entities []c.Entity
				if err := json.Unmarshal(parts["entities"], &entities); err != nil {
					t.Fatal(err)
				}
				if entities[len(entities)-1].ID != "ent_kiln" {
					t.Fatal("missing kiln")
				}
				tc.edit(&bad, parts, entities)
				var err error
				parts["entities"], err = json.Marshal(entities)
				if err != nil {
					t.Fatal(err)
				}
				bad.State = parts.Frame(t)
				if err := restore(bad, runtime.ProductionSystems(), false); err == nil || !strings.Contains(err.Error(), tc.reason) {
					t.Fatalf("expected %s refusal, got %v", tc.name, err)
				}
			})
		}
	}
	if !reflect.DeepEqual(cp, latestOf(t, log)) || !reflect.DeepEqual(before, allEvents(t, log)) || !reflect.DeepEqual(rows, admissionsOf(t, log)) {
		t.Fatal("failed restore changed durable history")
	}
}

func failedWorkshopAppend(t *testing.T, r *runtime.Runtime, probe *stormLogProbe) {
	t.Helper()
	before, rows := allEvents(t, probe), admissionsOf(t, probe)
	snapshot := r.Snapshot()
	opening := runtime.StormState(r).WaterBudget()
	probe.checkRollback(t, r, opening)
	if !reflect.DeepEqual(before, allEvents(t, probe)) || !reflect.DeepEqual(rows, admissionsOf(t, probe)) || !reflect.DeepEqual(snapshot, r.Snapshot()) {
		t.Fatal("failed append leaked into state or log")
	}
	// The deadline index is derived and not hashed. Step a copy of the
	// stopped runtime (not a decoded checkpoint) to verify its next entry.
	s := runtime.StormState(r)
	kernel, err := world.NewKernel(s, append(runtime.ProductionSystems(), world.ActionSystem{}))
	if err != nil {
		t.Fatal(err)
	}
	out, err := kernel.Step(s)
	if err != nil {
		t.Fatal(err)
	}
	var ready, draw int
	for _, event := range out.Events {
		if j := event.Payload.StationJobChangedEvent; j != nil && j.Transition == "ready" && j.LoadCommandID == "cmd_firefirst" {
			ready++
		}
		if w := event.Payload.WaterTransferredEvent; w != nil && w.AmountMl == 1000 {
			draw++
		}
	}
	if ready != 1 || draw != 1 || s.WaterBudget().DrawnML-opening.DrawnML != 1000 || s.CheckFieldBalances() != nil {
		t.Fatalf("lost work after failed append: ready=%d draws=%d", ready, draw)
	}
}
