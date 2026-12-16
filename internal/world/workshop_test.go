package world

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

func jobClockWorld(t *testing.T) *State {
	t.Helper()
	s := workWorldWith(t, func(m *c.WorldManifest, cat *c.AssetManifest) {
		catalogExample(m, cat)
		m.ResourceSupplies = []c.ResourceSupply{{ItemType: "block.log", Renewable: true, DurationMillis: 1250}}
		// A second processing station has a valid 60 s recipe that must
		// never restore on a kiln, even without a retained load record.
		m.Workshop.Stations[0].Mode = c.StationModeProcessing
		m.Recipes = append(m.Recipes, c.Recipe{RecipeID: "r.other", DurationMillis: 2000,
			StationAssetID: ptr(c.Slug("test.bench")), ProcessMillis: ptr(int64(60000)),
			Inputs: []c.ItemStack{stack("block.clay", 1)}, Outputs: []c.ItemStack{stack("block.brick", 1)}})
		for _, extra := range []struct {
			id c.Slug
			ms int64
		}{{"r.low", 60000}, {"r.day", 43200000}, {"r.odd", 101}} {
			// Clock fixtures, not fuel: heat would fix the time.
			r := m.Recipes[2]
			r.RecipeID, r.ProcessMillis = extra.id, &extra.ms
			r.HeatRequired, r.FuelItemType, r.RestrictedAir = nil, nil, nil
			m.Recipes = append(m.Recipes, r)
		}
	})
	for i := range 5 {
		e, _, why := s.bundle.placementShape(c.PlaceParams{ItemType: "test.kiln", Cell: c.BlockPos{X: 4 + int64(2*i), Y: 3, Z: 16}})
		if why != "" {
			t.Fatal(why)
		}
		e.ID = c.EntityID(fmt.Sprintf("ent_kiln%d", i))
		if err := s.Insert(e); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func jobClockStep(t *testing.T, s *State) func() StepOutput {
	t.Helper()
	return scheduledSteps(t, s, productionTestSystems()...)
}

func jobLoad(s *State, station c.EntityID, recipe c.Slug) c.ActionCommand {
	p := craftAction(recipe)
	p.CraftParams.StationEntityID = &station
	return workCommand(s, "cmd_load"+string(station[4:]), p)
}

func loadClockJob(t *testing.T, s *State, cmd c.ActionCommand) {
	t.Helper()
	p := cmd.Action.CraftParams
	r, _ := s.recipe(p.RecipeID)
	var out StepOutput
	s.startJob(s.Entity(*p.StationEntityID), r, cmd, &out)
	if out.Err != nil || len(out.Events) != 1 {
		t.Fatal(out)
	}
	d := out.Events[0]
	wireDraft(t, s, d)
	e := d.Payload.StationJobChangedEvent
	if e == nil || e.Transition != "loaded" || e.LoadCommandID != cmd.CommandID || e.RecipeID != r.RecipeID ||
		e.StationEntityID != *p.StationEntityID || d.ActorID == nil || *d.ActorID != cmd.CreatureID ||
		d.CorrelationID == nil || *d.CorrelationID != c.CorrelationID(cmd.CommandID) {
		t.Fatal(d)
	}
}

// recordLoad files cmd as a load that completes now, admitted one load
// duration earlier, as the action lifecycle would.
func recordLoad(t *testing.T, s *State, cmd c.ActionCommand) c.ActionCommand {
	t.Helper()
	accepted := s.Tick - s.ticksFor(processingLoadMillis)
	cmd.ObservedTick = accepted
	requireOutcome(t, s.Commands.Submit(cmd, s.WorldID, accepted, nil), "accepted", "")
	if _, err := s.Commands.Transition(cmd.CommandID, "running", accepted+1, nil, 0.05); err != nil {
		t.Fatal(err)
	}
	loadClockJob(t, s, cmd)
	if _, err := s.Commands.Transition(cmd.CommandID, "completed", s.Tick, nil, 1); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func TestW6JobClock(t *testing.T) {
	s := jobClockWorld(t)
	step := jobClockStep(t, s)
	for range 20 {
		step()
	}
	// Model the actor's 2 s load separately from the unattended process.
	cmd := jobLoad(s, "ent_kiln0", "r.low")
	requireOutcome(t, s.Commands.Submit(cmd, s.WorldID, s.Tick, nil), "accepted", "")
	step()
	if _, err := s.Commands.Transition(cmd.CommandID, "running", s.Tick, nil, 0.05); err != nil {
		t.Fatal(err)
	}
	for range 19 {
		step()
	}
	loadClockJob(t, s, cmd)
	terminal, err := s.Commands.Transition(cmd.CommandID, "completed", s.Tick, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	job := s.Entity("ent_kiln0").Job
	if job.LoadedTick != 40 || job.LoadCommandID != cmd.CommandID || job.RecipeID != "r.low" {
		t.Fatal(job)
	}
	if job.DueTick != 640 || job.State != "running" {
		t.Fatal(job)
	}
	for s.Tick < 638 {
		if out := step(); len(out.Events) != 0 {
			t.Fatal("unexpected progress traffic", s.Tick, out)
		}
	}

	var reference StepOutput
	var finalHash string
	for _, restoreAt := range []c.Tick{0, 639, 640} {
		t.Logf("restore at %d (0 runs straight through)", restoreAt)
		w := s.Clone()
		step := jobClockStep(t, w)
		readyCount := 0
		for w.Tick < 641 {
			out := step()
			if w.Tick != 640 && len(out.Events) != 0 {
				t.Fatal(w.Tick, out)
			}
			for _, d := range out.Events {
				wireDraft(t, w, d)
				e := d.Payload.StationJobChangedEvent
				if e == nil || e.Transition != "ready" || e.RecipeID != job.RecipeID || e.LoadCommandID != cmd.CommandID ||
					e.StationEntityID != "ent_kiln0" || d.ActorID != nil || !slices.Equal(d.SubjectIDs, []c.EntityID{"ent_kiln0"}) ||
					d.CorrelationID == nil || *d.CorrelationID != c.CorrelationID(cmd.CommandID) {
					t.Fatal(d)
				}
				readyCount++
			}
			if w.Tick == 640 {
				if restoreAt == 0 {
					reference = out
				} else if !reflect.DeepEqual(out, reference) {
					t.Fatal("readiness changed on replay")
				}
			}
			if w.Tick == restoreAt {
				w = roundTrip(t, w)
				step = jobClockStep(t, w)
			}
		}
		if readyCount != 1 {
			t.Fatal(readyCount)
		}
		if w.Entity("ent_kiln0").Job.State != "ready" || job.State != "running" || !reflect.DeepEqual(outcomeOf(t, w, cmd.CommandID), terminal) {
			t.Fatal("wrong state, aliased clone or changed load outcome")
		}
		if restoreAt == 0 {
			finalHash = mustHash(t, w)
		} else if mustHash(t, w) != finalHash {
			t.Fatal("resumed hash differs")
		}
	}
	t.Run("retained load", func(t *testing.T) {
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		for _, change := range []func(*CommandRecordState){
			func(r *CommandRecordState) { *r.Command.Action.CraftParams.StationEntityID = "ent_kiln1" },
			func(r *CommandRecordState) { r.Command.Action.CraftParams.RecipeID = "r.day" },
			func(r *CommandRecordState) { r.Command.Action.CraftParams.CollectLoadID = &cmd.CommandID },
			func(r *CommandRecordState) { *r.Outcome.EndedTick++ },
			func(r *CommandRecordState) { r.Outcome.Status = "failed" },
		} {
			rec, _ := s.Commands.Record(cmd.CommandID)
			change(&rec)
			if _, err := RestoreCheckpoint(patchCheckpoint(t, raw, "commands", []CommandRecordState{rec}), s.bundle); err == nil {
				t.Fatal("accepted mismatched load", rec)
			}
		}
		// A batch runs at most half the retention window, so a running
		// batch never outlives its load record.
		w := s.Clone()
		w.Commands = NewCommandBook(500)
		w.Commands.restore(s.Commands.Records())
		w.Commands.Prune(w.Tick)
		if _, ok := w.Commands.Outcome(cmd.CommandID); ok {
			t.Fatal("load not pruned")
		}
		lost, err := w.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(lost, s.bundle); err == nil {
			t.Fatal("restored a running batch without its load")
		}
	})
	t.Run("ready past retention", testJobPastRetention)
	t.Run("within tick", testJobTickOrder)
	t.Run("ordered deadlines", testJobOrder)
	t.Run("invalid jobs", testJobRestore)
	t.Run("clock limit", testJobLimit)
}

func testJobTickOrder(t *testing.T) {
	s := jobClockWorld(t)
	step := jobClockStep(t, s)
	for range 40 {
		step()
	}
	// At 60 logs per hour the first renewal and the firing coincide.
	node := logNode("ent_logs", 60)
	node.Transform.Position.X = 11
	if err := s.Insert(node); err != nil {
		t.Fatal(err)
	}
	recordLoad(t, s, jobLoad(s, "ent_kiln0", "r.low"))
	for s.Tick < 639 {
		step()
	}
	cmd := workCommand(s, "cmd_joborder", moveAction(4.75, 1.5, 4.25))
	requireOutcome(t, s.SubmitAction(cmd, &StepOutput{}), "accepted", "")
	w := roundTrip(t, s)
	out, resumed := step(), jobClockStep(t, w)()
	if !reflect.DeepEqual(out, resumed) || mustHash(t, s) != mustHash(t, w) {
		t.Fatal("resumed events or state differ")
	}
	if len(out.Events) != 3 || out.Events[0].Payload.ResourceChangedEvent == nil ||
		out.Events[1].Payload.StationJobChangedEvent == nil || out.Events[2].Payload.ActionStatusChangedEvent == nil {
		t.Fatal("wrong order for renewal, readiness and action", out)
	}
}

func testJobOrder(t *testing.T) {
	s := jobClockWorld(t)
	step := jobClockStep(t, s)
	for range 40 {
		step()
	}
	// Insert the longest first. The two equal deadlines are loaded in
	// reverse order. Only station identity breaks the tie.
	for _, load := range []struct {
		station c.EntityID
		recipe  c.Slug
	}{
		{"ent_kiln2", "r.day"}, {"ent_kiln4", "r.low"}, {"ent_kiln3", "r.fire"},
		{"ent_kiln0", "r.low"}, {"ent_kiln1", "r.odd"},
	} {
		recordLoad(t, s, jobLoad(s, load.station, load.recipe))
	}
	type ready struct {
		tick c.Tick
		id   c.EntityID
	}
	want := []ready{{42, "ent_kiln1"}, {640, "ent_kiln0"}, {640, "ent_kiln4"}, {1240, "ent_kiln3"}, {432040, "ent_kiln2"}}
	// Each load's record stays within retention for the whole run.
	for _, w := range []*State{s.Clone(), roundTrip(t, s)} {
		var got []ready
		k := bindTestKernel(t, w, productionTestSystems()...)
		var seq testSeq
		for w.Tick < 432041 {
			out, err := k.Step(w)
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Events) != 0 {
				seq.commit(t, w, out)
				w.SetDurableCursor(c.EventCursor(seq.last))
			}
			for _, d := range out.Events {
				if p := d.Payload.StationJobChangedEvent; p != nil {
					got = append(got, ready{w.Tick, p.StationEntityID})
					if p.Transition != "ready" || w.Entity(p.StationEntityID).Job.State != "ready" {
						t.Fatal(p)
					}
				}
			}
		}
		if !slices.Equal(got, want) || mustHash(t, w) != mustHash(t, roundTrip(t, w)) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func testJobRestore(t *testing.T) {
	s := jobClockWorld(t)
	step := jobClockStep(t, s)
	for range 40 {
		step()
	}
	cmd := recordLoad(t, s, jobLoad(s, "ent_kiln0", "r.low"))
	raw, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(*c.StationJob)
	}{
		{"future load", func(j *c.StationJob) { j.LoadedTick++; j.DueTick++ }},
		{"prehistory", func(j *c.StationJob) { j.LoadedTick, j.DueTick = 19, 619 }},
		{"wrong due tick", func(j *c.StationJob) { j.DueTick++ }},
		{"premature ready", func(j *c.StationJob) { j.State = "ready" }},
		{"unknown recipe", func(j *c.StationJob) { j.RecipeID = "r.missing" }},
		{"wrong station", func(j *c.StationJob) { j.RecipeID = "r.other" }},
		{"hands on", func(j *c.StationJob) { j.RecipeID = "r.chisel" }},
		{"load ID", func(j *c.StationJob) { j.LoadCommandID = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := s.Clone()
			tc.edit(w.Entity("ent_kiln0").Job)
			if _, err := RestoreCheckpoint(patchCheckpoint(t, raw, "entities", w.Entities()), s.bundle); err == nil {
				t.Fatal("accepted corrupt job")
			}
		})
	}
	t.Run("lost load record", func(t *testing.T) {
		if _, err := RestoreCheckpoint(raw, s.bundle); err != nil {
			t.Fatal(err)
		}
		w := s.Clone()
		w.Commands.restore(slices.DeleteFunc(w.Commands.Records(), func(r CommandRecordState) bool { return r.Command.CommandID == cmd.CommandID }))
		lost, err := w.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(lost, s.bundle); err == nil || !strings.Contains(err.Error(), "within retention") {
			t.Fatal("accepted a job whose load record vanished early", err)
		}
	})
	t.Run("occupied or duplicate load", func(t *testing.T) {
		r, _ := s.recipe("r.low")
		for _, id := range []c.EntityID{"ent_kiln0", "ent_kiln1"} {
			repeat := jobLoad(s, id, r.RecipeID)
			repeat.CommandID = cmd.CommandID
			var out StepOutput
			before := mustHash(t, s)
			s.startJob(s.Entity(id), r, repeat, &out)
			if out.Err == nil || len(out.Events) > 0 || before != mustHash(t, s) || len(s.dueJobs) != 1 {
				t.Fatal("second load changed the station", out)
			}
		}
	})
	t.Run("independent copies", func(t *testing.T) {
		clone := s.Clone()
		clone.dueJobs[0].tick++
		clone.Entity("ent_kiln0").Job.State = "ready"
		projection := s.projectedEntity(s.Entity("ent_kiln0"))
		projection.Job.DueTick++
		if s.dueJobs[0].tick != 640 || s.Entity("ent_kiln0").Job.DueTick != 640 || s.Entity("ent_kiln0").Job.State != "running" {
			t.Fatal("job or index alias")
		}
	})
	second := s.Entity("ent_kiln1")
	second.Job = copyPtr(s.Entity("ent_kiln0").Job)
	if _, err := RestoreCheckpoint(patchCheckpoint(t, raw, "entities", s.Entities()), s.bundle); err == nil {
		t.Fatal("accepted two jobs for the same load")
	}
	preloaded := copyEntity(*second)
	second.Job = nil
	if !s.Remove(second.ID) || s.Insert(preloaded) == nil || s.Entity(second.ID) != nil {
		t.Fatal("inserted a paid batch")
	}
	if _, err := NewState(s.bundle, []c.Entity{preloaded}); err == nil {
		t.Fatal("cold start with a paid batch")
	}
	for s.Tick < 640 {
		step()
	}
	raw, err = s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	s.Entity("ent_kiln0").Job.State = "running"
	if _, err := RestoreCheckpoint(patchCheckpoint(t, raw, "entities", s.Entities()), s.bundle); err == nil {
		t.Fatal("restored an overdue running job")
	}
}

// A ready batch can outlast its load record. Its restore must not need it.
func testJobPastRetention(t *testing.T) {
	s := jobClockWorld(t)
	bindTestKernel(t, s, WorkshopSystem{})
	s.Tick = 40
	cmd := recordLoad(t, s, jobLoad(s, "ent_kiln0", "r.low"))
	job := s.Entity("ent_kiln0").Job
	for s.Tick < job.DueTick {
		s.Tick++
		var out StepOutput
		WorkshopSystem{}.Step(s, &out)
		if out.Err != nil {
			t.Fatal(out.Err)
		}
	}
	if job := s.Entity("ent_kiln0").Job; job.State != "ready" {
		t.Fatal(job)
	}
	s.Tick = job.LoadedTick + DefaultCommandRetentionTicks
	s.Commands.Prune(s.Tick)
	if _, ok := s.Commands.Outcome(cmd.CommandID); !ok {
		t.Fatal("pruned within retention")
	}
	checkpointFields(t, s)
	s.Tick++
	s.Commands.Prune(s.Tick)
	if _, ok := s.Commands.Outcome(cmd.CommandID); ok {
		t.Fatal("kept past retention")
	}
	checkpointFields(t, s)
}

func testJobLimit(t *testing.T) {
	s := jobClockWorld(t)
	last := c.Tick((1<<53 - 1) / s.StepMillis)
	s.Tick = last - 600
	cmd := jobLoad(s, "ent_kiln0", "r.low")
	if !s.processFits(cmd.Action.CraftParams, s.Tick) || s.processFits(cmd.Action.CraftParams, s.Tick+1) {
		t.Fatal("load admission mispriced the remaining process time")
	}
	recordLoad(t, s, cmd)
	if s.Entity("ent_kiln0").Job.DueTick != last {
		t.Fatal("last representable due tick refused")
	}
	s.Tick++
	r, _ := s.recipe("r.low")
	var out StepOutput
	station := s.Entity("ent_kiln1")
	s.startJob(station, r, jobLoad(s, station.ID, r.RecipeID), &out)
	if station.Job != nil || out.Err == nil || len(out.Events) != 0 {
		t.Fatal("created an unreachable deadline")
	}
	// This boundary fixture sets the clock directly. Bind only the job
	// system so no synthetic weather history is needed for the save.
	bindTestKernel(t, s, WorkshopSystem{})
	raw := checkpointFields(t, s).Frame(t)
	job := s.Entity("ent_kiln0").Job
	job.LoadedTick++
	job.DueTick++
	if _, err := RestoreCheckpoint(patchCheckpoint(t, raw, "entities", s.Entities()), s.bundle); err == nil {
		t.Fatal("restored an unreachable deadline")
	}
}
