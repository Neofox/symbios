package main

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// Independent of report.Passed. Recover the expected arm set and every
// input from the installed bundle. The report is a local integrity record,
// not a signature that protects against an author rewriting the whole run.
func verifyVegetation(dir string) error { return verifyExperiment(dir, nil) }
func verifyExperiment(dir string, daily *csv.Writer) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("empty experiment")
	}
	arms := map[string]*armProof{}
	var name string
	var seed int64
	var end c.Tick
	for i, entry := range entries {
		if !entry.IsDir() {
			return fmt.Errorf("unexpected %s in experiment", entry.Name())
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(filepath.Join(path, "report.json"))
		if err != nil {
			return err
		}
		report, err := c.Decode[c.LabReport](raw)
		if err != nil {
			return fmt.Errorf("%s: %w", entry.Name(), err)
		}
		if i == 0 {
			name, seed = report.Experiment.CaseID, report.Seed
			var expected []string
			expected, end = vegetationDesign(name)
			if len(expected) != len(entries) {
				return fmt.Errorf("incomplete %s matrix", name)
			}
			for _, a := range expected {
				arms[a] = nil
			}
		}
		arm := entry.Name()
		if _, ok := arms[arm]; !ok || report.Experiment.CaseID != name || report.Experiment.Arm != arm || report.Seed != seed || report.DurationTicks != end || report.SampleEveryTicks != 3000 || report.Vegetation == nil || !report.Passed || !report.Vegetation.Complete || report.FirstViolation != nil {
			return fmt.Errorf("unexpected, partial or failed arm %s/%s", name, arm)
		}
		run, err := prepareVegetation(name, arm, uint64(seed), end, 3000)
		if err != nil {
			return err
		}
		run.dir = path
		proof, err := verifyArm(run, report, daily)
		if err != nil {
			return fmt.Errorf("%s/%s: %w", name, arm, err)
		}
		arms[arm] = proof
	}
	return judgeError(name, verifyMatrix(name, arms))
}

type inspection struct {
	sown                                                      map[c.LabTraceSelection]bool
	terrain                                                   func(world.Cell) world.LabTerrainCell
	openingFraction                                           int64
	daily                                                     *csv.Writer
	exposed                                                   map[c.BlockPos]bool
	crop                                                      amount
	run                                                       *vegetationRun
	report                                                    c.LabReport
	proof                                                     *armProof
	budgets, transfers, population, owners, occupancy, causes *evidenceRows
	previous                                                  c.LabVegetationSample
	water                                                     c.LabWaterBudget
	openingFinite                                             int64
	receipts                                                  receiptBook
	checkpoints                                               []c.LabVegetationCheckpointRef
	extras                                                    map[c.Tick]bool
	inventory                                                 map[c.Tick]map[c.Slug]int64
}

func verifyArm(run *vegetationRun, r c.LabReport, daily *csv.Writer) (*armProof, error) {
	a := &inspection{daily: daily, run: run, report: r, proof: newArmProof(r), checkpoints: r.Vegetation.CheckpointIndex.Checkpoints, extras: map[c.Tick]bool{}, inventory: map[c.Tick]map[c.Slug]int64{}}
	if err := a.checkActions(); err != nil {
		return nil, err
	}
	for _, ref := range a.checkpoints {
		a.extras[ref.Tick] = true
	}
	if err := a.receipts.init(run); err != nil {
		return nil, err
	}
	budget := strings.Fields("tick openingRemainderUl storedRemainderUl storedMl surfaceToSpringMl surfaceToSeaMl plantVisits")
	budget = append(budget, flatRecord(c.LabWaterBudget{}, true, "water_")...)
	budget = append(budget, flatRecord(c.LabNutrientBudget{}, true, "soil_")...)
	budget = append(budget, flatRecord(c.LabVegetationBudget{}, true, "")...)
	sources := []struct {
		dest         **evidenceRows
		name, header string
	}{
		{&a.budgets, "budgets", strings.Join(budget, " ")},
		{&a.transfers, "transfers", "tick source destination cause mass nutrients waterUl count"},
		{&a.population, "population", "tick region species stage count biomass"},
		{&a.owners, "owners", "tick owner species stage x y z ageMs biomass nutrients condition light effectiveLight waterRequestedMl waterUptakeMl competingWaterMl nutrientsRequested nutrientsTaken competingNutrients limitingFactor submergedTicks"},
		{&a.occupancy, "occupancy", "tick region x y z owner species stage biomass canopy treeCanopy crowns seeds litterMass litterNutrients depthMm"},
		{&a.causes, "causes", "tick cause owner species x y z count mass nutrients itemType cohortTick ordinal targetX targetY targetZ targetTick targetOrdinal"},
	}
	for _, src := range sources {
		file, err := os.Open(filepath.Join(run.dir, src.name+".csv"))
		if err != nil {
			return nil, err
		}
		defer file.Close()
		reader := csv.NewReader(bufio.NewReaderSize(file, 65536))
		header, err := reader.Read()
		if err != nil || !slices.Equal(header, strings.Fields(src.header)) {
			return nil, fmt.Errorf("%s columns", src.name)
		}
		q := &evidenceRows{reader: reader, name: src.name}
		q.advance()
		*src.dest = q
	}
	view := vegetationView{run: run, inspect: a.inspect}
	if err := view.verify(r); err != nil {
		return nil, err
	}
	for _, src := range sources {
		q := *src.dest
		if q.err != nil {
			return nil, q.err
		}
		if len(q.fields) > 0 {
			return nil, fmt.Errorf("unexpected %s at %d", src.name, q.tick)
		}
	}
	if len(a.extras) != 0 || len(a.checkpoints) != 0 || len(a.inventory) != 0 || len(a.sown) != 0 || a.previous.Budget != r.Vegetation.Budget || a.previous.Nutrients != r.Nutrients || a.water != r.Water {
		return nil, fmt.Errorf("incomplete comparisons or terminal stocks")
	}
	if err := a.checkTrace(view.trace); err != nil {
		return nil, err
	}
	return a.proof, nil
}

// One row of lookahead per table. Keep parse failures sticky so a bad
// quantity, EOF or tick can never silently turn into a legitimate zero.
type evidenceRows struct {
	reader *csv.Reader
	name   string
	fields []string
	tick   c.Tick
	err    error
}

func (q *evidenceRows) advance() {
	if q.err != nil {
		q.fields = nil
		return
	}
	next, err := q.reader.Read()
	q.fields = next
	if err == io.EOF {
		return
	}
	if err != nil {
		q.err = fmt.Errorf("%s: %w", q.name, err)
		q.fields = nil
		return
	}
	previous := q.tick
	q.tick = c.Tick(q.number(0))
	if q.tick < previous {
		q.err = fmt.Errorf("unordered %s at %d", q.name, q.tick)
	}
}

func (q *evidenceRows) at(t c.Tick) bool { return q.err == nil && len(q.fields) > 0 && q.tick == t }
func (q *evidenceRows) number(i int) int64 {
	raw := q.fields[i]
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 || n > 1<<53-1 || strconv.FormatInt(n, 10) != raw {
		q.err = fmt.Errorf("bad %s column %d at %d", q.name, i, q.tick)
		return 0
	}
	return n
}

func (q *evidenceRows) pos(i int) c.BlockPos {
	return c.BlockPos{X: q.number(i), Y: q.number(i + 1), Z: q.number(i + 2)}
}

func (a *inspection) inspect(s c.LabVegetationSample) error {
	t := s.Tick
	if t%a.run.cadence != 0 && !a.extras[t] {
		return fmt.Errorf("unexpected comparison")
	}
	delete(a.extras, t)
	if err := a.balances(s); err != nil {
		return err
	}
	if err := a.attribute(s); err != nil {
		return err
	}
	if len(a.checkpoints) > 0 && a.checkpoints[0].Tick == t {
		ref := a.checkpoints[0]
		a.checkpoints = a.checkpoints[1:]
		if _, err := a.run.inspectCheckpoint(a.run.dir, ref, func(state *world.State) error {
			a.terrain = state.LabTerrainProbe()
			actual := state.WaterBudget()
			if actual.OpeningRemainderUL != a.openingFraction {
				return fmt.Errorf("restored fractional stock")
			}
			water, n := wireBudgets(actual)
			if a.water != water || s.Nutrients != n {
				return fmt.Errorf("restored soil stock")
			}
			mass, nutrients := state.LabCropStock()
			if t == 0 {
				a.crop = amount{mass, nutrients}
			}
			if a.crop != (amount{mass, nutrients}) {
				return fmt.Errorf("prepaid crop stock mismatch")
			}
			return a.populationRows(s, state)
		}); err != nil {
			return err
		}
	} else if err := a.populationRows(s, nil); err != nil {
		return err
	}
	a.previous = s
	return nil
}

func (a *inspection) checkActions() error {
	f, err := os.Open(filepath.Join(a.run.dir, "actions.jsonl"))
	if err != nil {
		return err
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	// QuantityAfter is the total across every stack of the item. Start with
	// the pinned roster, then account for each committed inventory delta.
	type holding struct {
		entity c.EntityID
		item   c.Slug
	}
	stock := map[holding]int64{}
	for _, entity := range a.run.data.Entities {
		if entity.Inventory != nil {
			for _, stack := range entity.Inventory.Items {
				stock[holding{entity.ID, stack.ItemType}] += stack.Quantity
			}
		}
	}
	commands := map[c.CommandID]c.LabCommand{}
	phases := map[c.CommandID]c.ActionStatus{}
	debits := map[c.CommandID]c.Tick{}
	a.sown = map[c.LabTraceSelection]bool{}
	for _, cmd := range a.run.in.Commands {
		commands[cmd.Command.CommandID] = cmd
	}
	var last c.Tick
	var seq int64
	refs := a.checkpoints
	for scan.Scan() {
		e, err := c.Decode[c.WorldEvent](scan.Bytes())
		if err != nil || e.Tick < last || e.Tick > a.report.DurationTicks || int64(e.Seq) <= seq || e.CorrelationID == nil {
			return fmt.Errorf("invalid action event after %d", last)
		}
		// actions.jsonl omits unrelated events. Its sequence can have gaps
		// but must fit between the enclosing durable checkpoint cursors.
		for len(refs) > 0 && refs[0].Tick < e.Tick {
			if c.EventCursor(e.Seq) <= refs[0].EventCursor {
				return fmt.Errorf("stale action sequence at %d", e.Tick)
			}
			refs = refs[1:]
		}
		if len(refs) == 0 || c.EventCursor(e.Seq) > refs[0].EventCursor || int64(e.SimMillis) != int64(e.Tick)*a.report.Clock.StepMillis {
			return fmt.Errorf("action outside checkpoint or simulation clock at %d", e.Tick)
		}
		last, seq = e.Tick, int64(e.Seq)
		a.extras[last] = true
		id := c.CommandID(*e.CorrelationID)
		cmd, ok := commands[id]
		if !ok || cmd.SubmitTick > last || cmd.Command.WorldID != e.WorldID || e.ActorID == nil || *e.ActorID != cmd.Command.CreatureID {
			return fmt.Errorf("unknown action %s", id)
		}
		if inv := e.Payload.InventoryChangedEvent; inv != nil {
			if inv.EntityID != cmd.Command.CreatureID || phases[id] != "running" {
				return fmt.Errorf("wrong inventory")
			}
			key := holding{inv.EntityID, inv.ItemType}
			stock[key] += inv.Delta
			if inv.Delta == 0 || stock[key] != inv.QuantityAfter {
				return fmt.Errorf("invalid inventory total for %s", id)
			}
			if p := cmd.Command.Action.PlantParams; p != nil {
				if inv.ItemType != p.ItemType || inv.Delta != -1 || debits[id] != 0 {
					return fmt.Errorf("wrong sowing debit for %s", id)
				}
				debits[id] = last
			}
			if cmd.Command.Action.GatherParams != nil || cmd.Command.Action.ClearParams != nil {
				if inv.Delta < 0 {
					return fmt.Errorf("negative harvest for %s", id)
				}
				if a.inventory[last] == nil {
					a.inventory[last] = map[c.Slug]int64{}
				}
				a.inventory[last][inv.ItemType] += inv.Delta
			}
			continue
		}
		status := e.Payload.ActionStatusChangedEvent
		if status == nil || status.CommandID != id || status.Issuer != cmd.Command.Issuer || string(status.Kind) != cmd.Command.Action.Kind() {
			return fmt.Errorf("invalid action transition")
		}
		switch status.Status {
		case "accepted":
			if phases[id] != "" || last != cmd.SubmitTick {
				return fmt.Errorf("wrong action acceptance")
			}
			phases[id] = status.Status
		case "running":
			if phases[id] != "accepted" || last != cmd.SubmitTick+1 {
				return fmt.Errorf("wrong action start")
			}
			phases[id] = status.Status
		case "completed", "rejected":
			wantReject := a.report.Experiment.CaseID == "products" && !strings.HasSuffix(a.report.Experiment.Arm, "-eligible")
			if wantReject {
				reason := c.ActionReasonCodeNotGatherable
				if cmd.Command.Action.ClearParams != nil {
					reason = "not_clearable"
				}
				if strings.HasSuffix(a.report.Experiment.Arm, "-inventory-full") {
					reason = "inventory_full"
				}
				if phases[id] != "" || last != cmd.SubmitTick || status.ReasonCode == nil || *status.ReasonCode != reason {
					return fmt.Errorf("invalid rejection")
				}
			} else if phases[id] != "running" {
				return fmt.Errorf("completion before start")
			}
			if (status.Status == "rejected") != wantReject {
				return fmt.Errorf("unexpected terminal status")
			}
			if a.report.Experiment.CaseID == "grove" && last != cmd.SubmitTick+80 {
				return fmt.Errorf("incorrect clearance timing")
			}
			if p := cmd.Command.Action.PlantParams; p != nil && status.Status == "completed" {
				if debits[id] != last {
					return fmt.Errorf("missing sowing debit for %s", id)
				}
				items := a.run.data.Manifest.Workshop.Items
				i := slices.IndexFunc(items, func(x c.ItemRule) bool { return x.ItemType == p.ItemType })
				if i < 0 || items[i].SeedSpecies == nil {
					return fmt.Errorf("invalid sowing item for %s", id)
				}
				bed := p.Cell
				bed.Y--
				key := c.LabTraceSelection{Support: bed, Species: *items[i].SeedSpecies, CohortTick: last}
				if a.sown[key] {
					return fmt.Errorf("duplicate sowing at %v", bed)
				}
				a.sown[key] = true
			}
			delete(commands, id)
		default:
			return fmt.Errorf("action failed")
		}
	}
	if len(commands) > 0 {
		return fmt.Errorf("missing terminal action")
	}
	return scan.Err()
}
