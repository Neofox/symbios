package main

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func TestW5ScarcityEvidence(t *testing.T) {
	for _, name := range []string{"gather", "scarcity"} {
		t.Run(name, func(t *testing.T) {
			r, w := io.Pipe()
			r.Close()
			err := runGeology([]string{"-case", name, "-seed", "20261207"}, w)
			if !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("lost evidence write error: %v", err)
			}
		})
	}
}

func TestW5ScarcityRejectsUnrelatedDebit(t *testing.T) {
	l, err := fieldLayout("hollow")
	if err != nil {
		t.Fatal(err)
	}
	l.manifest.ResourceSupplies = []c.ResourceSupply{{ItemType: "block.log", DurationMillis: 1000}}
	actor := l.seed[0]
	actor.Transform.Position = l.feet(15, 4, 8)
	node := func(id c.EntityID, x int, q int64) c.Entity {
		return c.Entity{ID: id, Kind: "resource_node", AssetID: "prop.driftwood", Transform: c.Transform{Position: l.feet(x, 4, 8)}, Affordances: []c.ActionKind{"gather"},
			Resource: &c.ResourceNode{ResourceType: "block.log", Quantity: q, MaxQuantity: 2}}
	}
	l.entities = []c.Entity{actor, node("ent_driftwood", 18, 0), node("ent_finite", 12, 1)}
	d, err := l.build()
	if err != nil {
		t.Fatal(err)
	}
	trip := trip{data: d, actor: actor.ID}
	trip.add(1, harvestEntity("ent_finite", "block.log", 1), stock{"block.log": 1})
	for _, wrong := range []bool{false, true} {
		a := audit{trip: &trip, log: io.Discard}
		_, err := runtime.RunLabWithInputs(d, 11, vegetationNow, trip.inputs, func(s *world.State, ev []c.WorldEvent) error {
			if wrong {
				for i, e := range ev {
					if e.Payload.ResourceChangedEvent != nil {
						ev[i].CorrelationID = new(c.CorrelationID("cmd_other"))
					}
				}
			}
			return a.visit(s, ev)
		})
		if (err != nil) != wrong {
			t.Fatalf("wrong correlation=%t err=%v", wrong, err)
		}
	}
}

func TestW5Scarcity(t *testing.T) {
	tr, err := scarcityTrip(20261207)
	if err != nil {
		t.Fatal(err)
	}
	if tr.end != 51840000 || !tr.inputs.MeasureTransfers || len(tr.inputs.Rain) != 0 || len(tr.inputs.Commands) != 128 {
		t.Fatal("incomplete two-year schedule")
	}
	var samples int
	for _, entry := range tr.inputs.Commands {
		if g := entry.Command.Action.GatherParams; g != nil {
			if *g.TargetEntityID != "ent_000011" || *g.ItemType != "material.twig" || entry.SubmitTick != 1501+432000*c.Tick(samples) {
				t.Fatal("wrong target or irregular sample", entry)
			}
			samples++
		}
	}
	if samples != 120 {
		t.Fatal(samples)
	}
	a := audit{trip: tr, log: io.Discard}
	second := tr.inputs.Commands[5].SubmitTick
	_, err = runtime.RunLabWithInputs(tr.data, second, vegetationNow, tr.inputs, func(s *world.State, ev []c.WorldEvent) error {
		if s.Tick == second {
			// A fresh request for an empty crop must fail at admission.
			// A rejection for a different reason is not evidence of scarcity.
			for i, e := range ev {
				if status := e.Payload.ActionStatusChangedEvent; status != nil && status.Status == "rejected" {
					bad := append([]c.WorldEvent(nil), ev...)
					wrong := *status
					wrong.ReasonCode = new(c.ActionReasonCodeDepleted)
					bad[i].Payload.ActionStatusChangedEvent = &wrong
					probe, ledger := a, *a.scarcity
					probe.scarcity = &ledger
					if err := probe.visit(s, bad); err == nil {
						t.Fatal("accepted an incorrect refusal")
					}
				}
			}
		}
		if err := a.visit(s, ev); err != nil {
			return err
		}
		if s.Tick == 1600 {
			items := carried(s.Entity(islandWalker))
			if items["block.iron_ore"] != 2 || items["material.twig"] != 20 || s.Entity("ent_000011").Resource.Quantity != 0 {
				t.Fatal("opening stocks not drained", items)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.scarcity.attempts != 2 || a.scarcity.shortages != 1 || a.balance[twig] != 20 {
		t.Fatalf("attempts=%d shortages=%d held=%d", a.scarcity.attempts, a.scarcity.shortages, a.balance[twig])
	}
}

// Two separated, two-cell veins. At the turn of the year only the east
// pair should remain, even if total ore could hide a refilled west cell.
func TestW5ScarcitySeams(t *testing.T) {
	tr, err := scarcityTrip(20261207)
	if err != nil {
		t.Fatal(err)
	}
	for _, fault := range []string{"", "synthetic refill", "no second source"} {
		d := deposits{cells: map[c.BlockPos]c.BlockMaterialSlug{bed(25, 12, 20): "iron_ore", bed(26, 12, 20): "iron_ore"}}
		if fault == "synthetic refill" {
			d.cells[bed(5, 12, 20)] = "iron_ore"
		}
		if fault == "no second source" {
			clear(d.cells)
		}
		if err := verifySeams(d, tr.digs, 2); (err != nil) != (fault != "") {
			t.Errorf("%q: %v", fault, err)
		}
	}
}

// Independent synthetic input: mature opening twigs are removed, a
// shortage is observed, then fruiting pays for a full crop in year two.
func TestW5ScarcityHarvest(t *testing.T) {
	for _, fault := range []string{"", "synthetic refill", "carried crop", "short payment", "all plants lost", "no shortage", "stored inventory", "no year two harvest", "no debit", "immature", "full", "hidden", "out of reach"} {
		t.Run(fault, func(t *testing.T) {
			l := scarcityLedger{year: 100, twigs: 20, crop: amount{40, 20}, full: amount{76, 34}, stage: "mature"}
			take := c.LabVegetationTransfer{Source: "crop", Destination: "harvest", Mass: 40, Nutrients: 20}
			pay := c.LabVegetationTransfer{Source: "stem", Destination: "crop", Mass: 76, Nutrients: 34}
			exercise := func() error {
				if err := l.flow(10, "mature", 0, amount{}, []c.LabVegetationTransfer{take}, 20); err != nil {
					return err
				}
				stage := c.GrowthStage("mature")
				if fault == "immature" {
					stage = "young"
				}
				if fault != "no shortage" {
					if err := l.refusal(stage, fault != "full", fault != "hidden", fault != "out of reach"); err != nil {
						return err
					}
				}
				if fault == "short payment" {
					pay.Nutrients--
				}
				debits := []c.LabVegetationTransfer{pay}
				if fault == "synthetic refill" {
					debits = nil
				}
				paidAt := c.Tick(105)
				if fault == "carried crop" {
					paidAt = 95
				}
				if err := l.flow(paidAt, "fruiting", 20, amount{76, 34}, debits, 0); err != nil {
					return err
				}
				if fault != "no year two harvest" {
					got := int64(20)
					if fault == "stored inventory" {
						got = 0
					}
					if fault == "no debit" {
						take.Nutrients = 0
					}
					if err := l.flow(110, "fruiting", 0, amount{36, 14}, []c.LabVegetationTransfer{take}, got); err != nil {
						return err
					}
				}
				return l.verify(fault != "all plants lost")
			}
			err := exercise()
			if (err != nil) != (fault != "") {
				t.Errorf("%q: %v", fault, err)
			}
			unmet := fault == "carried crop" || fault == "all plants lost" || fault == "no shortage" || fault == "no year two harvest"
			if hasJudgment(err) != unmet {
				t.Errorf("want scientific failure=%t, got %v", unmet, err)
			}
		})
	}
}

func TestW7ScarcityLedgerMismatchOverridesMortality(t *testing.T) {
	l := scarcityLedger{harvest: 20, newTwigs: 20, shortages: 1}
	if err := l.verify(false); err == nil || hasJudgment(err) {
		t.Fatalf("unaccounted twigs must invalidate the evidence: %v", err)
	}
}

func TestW7ScarcityRecordsFailedHarvest(t *testing.T) {
	// One day per year leaves time to mine each seam and make both
	// requests, but not to grow a replacement for the opening crop.
	plot, err := scarcityPlot(20261207)
	if err != nil {
		t.Fatal(err)
	}
	plot.manifest.Clock.DayLengthMillis = 200000
	plot.manifest.Climate.YearLengthDays = 1
	tr, err := planScarcity(plot)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var proof bytes.Buffer
	p := runPlan{key: c.LabRunKey{Family: "geology", CaseID: "scarcity", Arm: "single", Seed: 20261207},
		data: tr.data, in: tr.inputs, now: vegetationNow, end: tr.end, period: 3000, trip: tr}
	p.log, p.nativeDir = &proof, filepath.Join(dir, "native")
	index, err := recordRun(p, filepath.Join(dir, "run"))
	if err != nil {
		t.Fatal(err)
	}
	if !index.Complete || index.Checkpoints[len(index.Checkpoints)-1].Tick != 4000 || !bytes.Contains(proof.Bytes(), []byte("verified end=4000")) {
		t.Fatal("missing closing checkpoint or native replay", proof.String())
	}
	if !hasJudgment(tr.judgment) {
		t.Fatal("missing year-two harvest was not reported", tr.judgment)
	}
	if err := tr.prove(io.Discard); !hasJudgment(err) {
		t.Fatalf("standalone geology must still fail: %v", err)
	}
	if err := tr.prove(failDigest{}); !errors.Is(err, io.ErrClosedPipe) || hasJudgment(err) {
		t.Fatalf("missing final proof must invalidate the evidence: %v", err)
	}
}

func TestW5ScarcityRejectsSubsidy(t *testing.T) {
	tr, err := scarcityTrip(20261207)
	if err != nil {
		t.Fatal(err)
	}
	a := audit{trip: tr, log: io.Discard}
	_, err = runtime.RunLabWithInputs(tr.data, 10, vegetationNow, tr.inputs, func(s *world.State, ev []c.WorldEvent) error {
		if s.Tick == 10 {
			ev = append(ev, c.WorldEvent{Payload: c.WorldEventPayload{ResourceChangedEvent: &c.ResourceChangedEvent{EntityID: "ent_driftwood", ResourceType: "block.log", Delta: 1, QuantityAfter: 1}}})
		}
		return a.visit(s, ev)
	})
	if err == nil {
		t.Fatal("accepted injected subsidy")
	}
}

type failDigest struct{}

func (failDigest) Write(p []byte) (int, error) {
	if bytes.HasPrefix(p, []byte("verified ")) {
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestW5ScarcityFailedDigest(t *testing.T) {
	d, err := loadLayout("fieldlab")
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the shared proof writer with a short, command-free replay.
	tiny := trip{data: d, actor: d.Entities[0].ID, checkpoint: 1, end: 2}
	if err := tiny.prove(failDigest{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("missing final write failure: %v", err)
	}
}

func TestW5ScarcityMissingOwner(t *testing.T) {
	tr, err := scarcityTrip(20261207)
	if err != nil {
		t.Fatal(err)
	}
	s, err := world.NewState(tr.data.Bundle, tr.data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	a := audit{trip: tr, log: &log}
	if err := a.visit(s, nil); err != nil {
		t.Fatal(err)
	}
	if !s.Remove("ent_000011") {
		t.Fatal("remove oak")
	}
	// Admission preparation used to dereference an absent target.
	s.Tick = 1500
	a.next = 4
	if err := a.visit(s, nil); err != nil {
		t.Fatal(err)
	}
	if !a.scarcity.lost || !bytes.Contains(log.Bytes(), []byte("ent_000011 no longer live")) {
		t.Fatal("missing mortality evidence")
	}
}
