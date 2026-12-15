package world

import (
	"testing"

	c "symbios/generated/go/contracts"
)

func costWorld(t testing.TB) *State {
	s := workWorldWith(t, catalogExample)
	placeCreature(t, s, "ent_000001", Cell{14, 3, 17})
	putWorkshopObject(t, s, "ent_kiln", "test.kiln", Cell{15, 3, 19}, 0)
	setItems(t, s, "ent_000001", stack("block.clay", 1), stack("block.coal", 1))
	bindTestKernel(t, s, productionTestSystems()...)
	return s
}

func TestW6Idle(t *testing.T) {
	s := costWorld(t)
	step := scheduledSteps(t, s, productionTestSystems()...)
	idle := func() {
		t.Helper()
		before, err := c.Encode(*s.Entity("ent_kiln"))
		if err != nil {
			t.Fatal(err)
		}
		out := step()
		after, err := c.Encode(*s.Entity("ent_kiln"))
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Events) != 0 || string(before) != string(after) {
			t.Fatal(out.Events)
		}
	}
	idle()
	load := jobLoad(s, "ent_kiln", "r.fire")
	requireOutcome(t, s.SubmitAction(load, &StepOutput{}), "accepted", "")
	for range 20 {
		step()
	}
	job := s.Entity("ent_kiln").Job
	if job == nil || job.State != "running" {
		t.Fatal(job)
	}
	for s.Tick+1 < job.DueTick {
		idle()
	}
	if out := step(); len(out.Events) != 1 || job.State != "ready" {
		t.Fatal(job, out.Events)
	}
	idle()
}

// Measure the deadline check and the two actual mutations in isolation.
// Reset only the changed fields, keeping clone, save and scheduling costs
// out of the timed loop. Pickup includes the final recheck and transfer.
func BenchmarkW6Workshop(b *testing.B) {
	for _, name := range []string{"idle", "processing", "due", "pickup"} {
		b.Run(name, func(b *testing.B) {
			s := costWorld(b)
			kiln := s.Entity("ent_kiln")
			actor := s.Entity("ent_000001")
			step := scheduledSteps(b, s, productionTestSystems()...)
			load := jobLoad(s, kiln.ID, "r.fire")
			if name != "idle" {
				if o := s.SubmitAction(load, &StepOutput{}); o.Status != "accepted" {
					b.Fatal(o)
				}
				for range 20 {
					step()
				}
				if kiln.Job == nil {
					b.Fatal("no paid batch")
				}
			}
			if name == "due" || name == "pickup" {
				for s.Tick+1 < kiln.Job.DueTick {
					step()
				}
				if name == "pickup" {
					step()
				}
			}
			raw, err := s.MarshalCheckpoint()
			if err != nil {
				b.Fatal(err)
			}
			pickup := stationCommand(s, "cmd_collect1", actor.ID, kiln.ID, "r.fire", load.CommandID)
			job, queue, inventory := kiln.Job, s.dueJobs, *actor.Inventory
			var out StepOutput
			if name == "due" {
				s.Tick++
			}
			for b.Loop() {
				out = StepOutput{}
				(WorkshopSystem{}).Step(s, &out)
				switch name {
				case "due":
					job.State = c.StationJobStateRunning
					s.dueJobs = queue
				case "pickup":
					if _, why := admitCraft(s, actor, pickup); why != "" {
						b.Fatal(why)
					}
					if why := completeCraft(s, actor, pickup, &out); why != "" {
						b.Fatal(why)
					}
					kiln.Job = job
					*actor.Inventory = inventory
				}
			}
			if out.Err != nil || len(out.Events) != map[string]int{"due": 1, "pickup": 2}[name] {
				b.Fatal(out)
			}
			b.ReportMetric(float64(len(raw)), "checkpoint-B")
			b.ReportMetric(float64(len(out.Events)), "drafts/op")
		})
	}
}
