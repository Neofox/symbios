package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const islandWalker c.EntityID = "ent_000001"

// Keep the first failed write, including a short write on the final digest.
type geologyLog struct {
	out io.Writer
	err error
}

func (l *geologyLog) Write(p []byte) (int, error) {
	if l.err != nil {
		return 0, l.err
	}
	n, err := l.out.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	l.err = err
	return n, err
}

func runGeology(args []string, log io.Writer) error {
	f := flag.NewFlagSet("geology", flag.ContinueOnError)
	f.SetOutput(log)
	name := f.String("case", "", "prospect, gather, crops, scarcity or ecology")
	out := f.String("out", "", "ecology evidence directory (default a new temporary directory)")
	ticks := f.Int64("ticks", int64(groundEnd), "ecology pilot length (default three years)")
	seed := f.Int64("seed", -1, "world seed (20261207 for the installed island)")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() == 0 && *seed >= 0 && *seed <= 1<<53-1 && *name == "ecology" {
		return runGround(uint64(*seed), c.Tick(*ticks), *out, log)
	}
	if f.NArg() != 0 || *seed < 0 || *seed > 1<<53-1 || *out != "" || *ticks != int64(groundEnd) || (*name != "prospect" && *name != "gather" && *name != "crops" && *name != "scarcity") {
		return fmt.Errorf("geology requires -case prospect|gather|crops|scarcity|ecology -seed N")
	}
	if *name == "scarcity" {
		t, err := scarcityTrip(*seed)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(log, "case=scarcity seed=%d bundle=%s end=%d\n", *seed, t.data.Bundle.ID(), t.end); err != nil {
			return err
		}
		return t.prove(log)
	}
	d, err := geologyIsland(*seed, *name, log)
	if err != nil {
		return err
	}
	if *name == "gather" {
		return gatherTrip(d, log)
	}
	season := c.Tick(d.Manifest.Clock.DayLengthMillis * d.Manifest.Climate.YearLengthDays / (4 * d.Manifest.Clock.StepMillis))
	if *name == "crops" {
		return cropTrip(d, season, log)
	}
	return prospect(d, season, log)
}

func geologyIsland(seed int64, name string, log io.Writer) (runtime.WorldData, error) {
	d, err := loadLayout("island")
	if err != nil {
		return runtime.WorldData{}, err
	}
	start, err := runtime.LoadLabStart(d, labPath(layoutAssets))
	if err != nil {
		return runtime.WorldData{}, err
	}
	installed := d.Manifest.Seed == seed
	if !installed {
		d.Manifest.Seed = seed
		d, err = runtime.NewLabWorld(d.Manifest, d.Entities, start.Blocks, labPath(layoutAssets))
		if err != nil {
			return runtime.WorldData{}, err
		}
	}
	if _, err := fmt.Fprintf(log, "case=%s seed=%d installed=%t bundle=%s opening=%s\n", name, seed, installed, d.Bundle.ID(), start.Blocks.Fingerprint); err != nil {
		return runtime.WorldData{}, err
	}
	return d, nil
}

// Only the route and recipes are authored. Choose each mineral from
// reachable observations on a walk with no edits. The verification walk
// will require a second, fresh sighting before every dig.
func prospect(d runtime.WorldData, season c.Tick, log io.Writer) error {
	t, err := prospectTrip(d, season, log)
	if err != nil {
		return err
	}
	return t.prove(log)
}

func prospectTrip(d runtime.WorldData, season c.Tick, log io.Writer) (*trip, error) {
	// The tor's coal, then a whole three-cell iron seam in the west hills
	// (W2.2 island).
	coal := walkTo(-20.25, 7, -30.75)
	iron := walkTo(-102.75, 10, -63.75)
	var scout runtime.LabInputs
	actorCommandAt(&scout, d.Manifest.WorldID, islandWalker, 1, coal)
	actorCommandAt(&scout, d.Manifest.WorldID, islandWalker, 1100, iron)
	var pick []c.ObservedBlock
	_, err := runtime.RunLabWithInputs(d, 3600, vegetationNow, scout, func(s *world.State, _ []c.WorldEvent) error {
		if s.Tick != 1000 && s.Tick != 3600 {
			return nil
		}
		mat, n := c.BlockMaterialSlug("coal"), 1
		if s.Tick == 3600 {
			mat, n = "iron_ore", 3
		}
		obs, err := world.Observe(s, islandWalker)
		if err != nil {
			return err
		}
		for _, b := range obs.Blocks.Nearby {
			if b.Material == mat {
				if _, err := fmt.Fprintf(log, "survey tick=%d feet=%v %s %v\n", s.Tick, obs.Blocks.Cell, b.Material, b.B); err != nil {
					return err
				}
				pick = append(pick, b)
				n--
				if n == 0 {
					return nil
				}
			}
		}
		return fmt.Errorf("survey short by %d visible %s", n, mat)
	})
	if err != nil {
		return nil, err
	}
	t := trip{data: d, actor: islandWalker, checkpoint: 3740, end: 11000 + season}
	t.add(1, coal, nil)
	t.dig(1001, pick[0])
	t.add(1100, iron, nil)
	for i, b := range pick[1:] {
		t.dig(3601+100*c.Tick(i), b)
	}
	t.add(3901, walkTo(-14.25, 7, -82.25), nil)
	ore := c.ActionParams{GatherParams: &c.GatherParams{SceneryID: new(c.SceneryID("scn_000034")), ItemType: new(c.Slug("block.ore"))}}
	for i := range 6 {
		t.add(6501+c.Tick(i)*100, ore, stock{"block.ore": 1})
	}
	t.add(7101, ore, nil) // a seventh claim must be refused
	t.add(7201, craftItem("recipe.sort_ore"), stock{"block.ore": -1, "block.iron_ore": 1})
	t.add(7301, walkTo(-8.75, 6.5, -77.25), nil)
	for i := range 2 {
		t.add(7601+c.Tick(i)*100, c.ActionParams{GatherParams: &c.GatherParams{SceneryID: new(c.SceneryID("scn_000038")), ItemType: new(c.Slug("block.stone"))}}, stock{"block.stone": 1})
	}
	t.add(7801, craftItem("recipe.cut_stone"), stock{"block.stone": -2, "block.cut_stone": 1})
	t.add(7901, craftItem("recipe.iron_mosaic"), stock{"block.cut_stone": -1, "block.iron_ore": -1, "block.iron_mosaic": 1})
	at := bed(236, 29, 101)
	t.add(8001, c.ActionParams{BuildBlockParams: &c.BuildBlockParams{Cell: at, ItemType: "block.iron_mosaic"}}, stock{"block.iron_mosaic": -1})
	t.dig(8101, c.ObservedBlock{B: at, Material: "iron_mosaic"})
	t.add(8301+season, iron, nil)
	return &t, nil
}

func gatherTrip(d runtime.WorldData, log io.Writer) error {
	if err := islandGather(d).prove(log); err != nil {
		return err
	}
	nodes, err := nodeGather(d.Manifest.Seed)
	if err != nil {
		return err
	}
	return nodes.prove(log)
}

func islandGather(d runtime.WorldData) *trip {
	t := trip{data: d, actor: islandWalker, checkpoint: 1020, end: 2000}
	t.add(1, walkTo(12.25, 3.5, 14.75), nil)
	t.add(301, harvestEntity("ent_000010", "food.berry", 1), stock{"food.berry": 1})
	t.add(401, walkTo(-10.25, 5.5, -11.25), nil)
	t.add(1001, harvestEntity("ent_000011", "material.twig", 6), stock{"material.twig": 6})
	t.add(1031, craftItem("recipe.twig_stool"), stock{"material.twig": -6, "furniture.stool": 1})
	return &t
}

// Leave the island entirely before introducing an external supply.
func nodeGather(seed int64) (*trip, error) {
	l, err := fieldLayout("hollow")
	if err != nil {
		return nil, err
	}
	l.manifest.Seed = seed
	l.manifest.ResourceSupplies = []c.ResourceSupply{{ItemType: "block.log", DurationMillis: 1000, Renewable: true}}
	actor := l.seed[0]
	actor.Transform.Position = l.feet(15, 4, 8)
	node := func(id c.EntityID, x int, q int64, rate float64) c.Entity {
		return c.Entity{
			ID: id, Kind: c.EntityKindResourceNode, AssetID: "prop.driftwood",
			Transform: c.Transform{Position: l.feet(x, 4, 8)}, Affordances: []c.ActionKind{"gather"},
			Resource: &c.ResourceNode{ResourceType: "block.log", Quantity: q, MaxQuantity: 2, RegenPerHour: rate},
		}
	}
	l.entities = []c.Entity{actor, node("ent_driftwood", 18, 0, 0.5), node("ent_finite", 12, 1, 0)}
	lab, err := l.build()
	if err != nil {
		return nil, err
	}
	nodes := trip{data: lab, actor: actor.ID, checkpoint: 36000, end: 288020}
	finite := harvestEntity("ent_finite", "block.log", 1)
	nodes.add(1, finite, stock{"block.log": 1})
	nodes.add(216000, harvestEntity("ent_driftwood", "block.log", 2), stock{"block.log": 2})
	nodes.add(288011, finite, nil)
	return &nodes, nil
}

func walkTo(x, y, z float64) c.ActionParams {
	return c.ActionParams{MoveToParams: &c.MoveToParams{Position: &c.Vec3{X: x, Y: y, Z: z}, ArriveWithinMeters: new(float64)}}
}
func craftItem(recipe c.Slug) c.ActionParams {
	return c.ActionParams{CraftParams: &c.CraftParams{RecipeID: recipe}}
}
func harvestEntity(id c.EntityID, item c.Slug, n int64) c.ActionParams {
	return c.ActionParams{GatherParams: &c.GatherParams{TargetEntityID: &id, ItemType: &item, MaxQuantity: &n}}
}

type stock map[c.Slug]int64
type trip struct {
	data            runtime.WorldData
	actor           c.EntityID
	checkpoint, end c.Tick
	inputs          runtime.LabInputs
	changes         []stock // nil for walks and deliberate depleted gathers
	digs            []c.ObservedBlock
	crops           map[c.CommandID]c.Slug // expected product for each plant gather or clear
	judgment        error                  // scientific result of a completed native proof
}

func (t *trip) add(tick c.Tick, p c.ActionParams, delta stock) {
	actorCommandAt(&t.inputs, t.data.Manifest.WorldID, t.actor, tick, p)
	t.changes = append(t.changes, delta)
}
func (t *trip) dig(tick c.Tick, b c.ObservedBlock) {
	t.digs = append(t.digs, b)
	t.add(tick, c.ActionParams{DigParams: &c.DigParams{Cell: b.B}}, stock{c.Slug("block." + b.Material): 1})
	// Bind the earlier sighting to the admitted command and checkpoint.
	t.inputs.Commands[len(t.inputs.Commands)-1].Command.ObservedTick = tick - 1
}

func (t *trip) material(pos c.BlockPos) c.BlockMaterialSlug {
	for _, b := range t.digs {
		if b.B == pos {
			return b.Material
		}
	}
	return ""
}

// The checkpoint is taken with an iron dig running, or partway
// through a harvest or fractional credit. Replay uses the same complete
// schedule. Hash events as they arrive, including their original seqs.
func (t *trip) prove(out io.Writer) error {
	if err := t.proveWith(out, runtime.RunLabWithInputs); err != nil {
		return err
	}
	return t.judgment
}

// Leave the scientific judgment for the caller. The suite also needs the
// recorder's final visit, publication and independent replay before reporting it.
func (t *trip) proveWith(out io.Writer, execute labExecutor) error {
	t.judgment = nil
	log := &geologyLog{out: out}
	var cp runtime.LabCheckpoint
	in := t.inputs
	in.Checkpoints = map[c.Tick]*runtime.LabCheckpoint{t.checkpoint: &cp}
	a := audit{trip: t, log: log}
	type result struct {
		hash, suffix string
		cursor       c.EventCursor
		held         stock
		ground       deposits
	}
	run := func(resume bool) (out result, err error) {
		h := sha256.New()
		all := sha256.New()
		_, err = execute(t.data, t.end, vegetationNow, in, func(s *world.State, events []c.WorldEvent) error {
			if log.err != nil {
				return log.err
			}
			if s.Tick > 0 && s.Tick%1000000 == 0 {
				fmt.Fprintf(log, "resume=%t tick=%d cursor=%d\n", resume, s.Tick, s.DurableCursor())
			}
			if s.Tick == t.checkpoint {
				fmt.Fprintf(log, "resume=%t checkpoint=%d cursor=%d\n", resume, s.Tick, s.DurableCursor())
			}
			if s.Tick > t.checkpoint {
				for _, e := range events {
					if err := digestEvent(h, e); err != nil {
						return err
					}
				}
			}
			if !resume {
				if t.crops != nil || t.data.Manifest.WorldID == "wld_scarcity" {
					for _, e := range events {
						if err := digestEvent(all, e); err != nil {
							return err
						}
					}
					if s.Tick == t.end {
						fmt.Fprintf(log, "events=%x\n", all.Sum(nil))
					}
				}
				if err := a.visit(s, events); err != nil {
					return fmt.Errorf("tick %d: %w", s.Tick, err)
				}
			}
			if s.Tick != t.end {
				return nil
			}
			out.cursor = s.DurableCursor()
			out.suffix = fmt.Sprintf("%x", h.Sum(nil))
			out.held = carried(s.Entity(t.actor))
			if t.digs != nil {
				ground, err := depositCensus(s, t.data.Manifest, t.digs)
				if err != nil {
					return err
				}
				out.ground = ground
				fmt.Fprintf(log, "resume=%t air=%d final minerals=%v surface=%v fingerprint=%s\n", resume, len(t.digs), ground.totals(), ground.uses, s.BlocksFingerprint())
				if !reflect.DeepEqual(ground, a.expected) {
					return fmt.Errorf("surviving deposits differ from the opening volume minus recorded extractions")
				}
			}
			var err error
			out.hash, err = s.Hash()
			return err
		})
		return
	}
	full, err := run(false)
	if err != nil {
		return err
	}
	if a.next != len(in.Commands) || !maps.Equal(full.held, a.balance) {
		return fmt.Errorf("unfinished trip at command %d or inventory drift", a.next)
	}
	in.Resume = &cp
	in.Checkpoints = nil
	resumed, err := run(true)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(full, resumed) {
		return fmt.Errorf("replay diverged after tick %d", t.checkpoint)
	}
	fmt.Fprintf(log, "verified end=%d cursor=%d hash=%s suffix=%s inventory=%v\n", t.end, full.cursor, full.hash, full.suffix, full.held)
	if log.err != nil {
		return log.err
	}
	t.judgment = a.verdict
	return nil
}

func carried(e *c.Entity) stock {
	items := stock{}
	for _, item := range e.Inventory.Items {
		items[item.ItemType] += item.Quantity
	}
	return items
}

type audit struct {
	*trip
	log      io.Writer
	next     int
	pending  []c.LabCommand
	checked  c.CommandID // lab command IDs are unique within a trip
	expected deposits
	balance  stock
	before   int64
	scarcity *scarcityLedger
	verdict  error
	crop     cropReading
}

// Commands in a trip never overlap. Check the actual correlated transfers
// against a separate ledger, then against inventory and the source itself.
func (a *audit) visit(s *world.State, events []c.WorldEvent) error {
	if s.Tick == 0 {
		a.pending = a.inputs.Commands
		a.balance = carried(s.Entity(a.actor))
		if a.digs != nil || a.data.Manifest.WorldID == "wld_scarcity" {
			ground, err := depositCensus(s, a.data.Manifest, nil)
			if err != nil {
				return err
			}
			if a.data.Manifest.WorldID == "wld_scarcity" {
				if err := a.openScarcity(s, ground); err != nil {
					return err
				}
			} else if err := ground.subtractCut(a.digs, a.log); err != nil {
				return err
			}
			a.expected = ground
		}
	}
	if a.scarcity != nil {
		if err := a.measureScarcity(s, events); err != nil {
			return err
		}
	}
	if a.data.Manifest.WorldID == "wld_hollow" {
		var active c.CommandID
		if a.next < len(a.inputs.Commands) {
			active = a.inputs.Commands[a.next].Command.CommandID
		}
		if err := checkNodes(s, events, a.log, active); err != nil {
			return err
		}
	}
	if a.crops != nil {
		if err := checkCropTransfers(s, events); err != nil {
			return err
		}
	}
	if a.next == len(a.inputs.Commands) {
		return nil
	}
	entry := a.inputs.Commands[a.next]
	cmd := entry.Command
	action := cmd.Action
	g := action.GatherParams
	entityGather := g != nil && g.TargetEntityID != nil
	if s.Tick+1 == entry.SubmitTick {
		if d := action.DigParams; d != nil {
			obs, err := world.Observe(s, a.actor)
			if err != nil {
				return err
			}
			mat := a.material(d.Cell)
			if !slices.ContainsFunc(obs.Blocks.Nearby, func(b c.ObservedBlock) bool { return b.B == d.Cell && b.Material == mat }) {
				return fmt.Errorf("no pre-command sighting for %s %v", mat, d.Cell)
			}
			fmt.Fprintf(a.log, "sighting tick=%d feet=%v %s %v\n", obs.Tick, obs.Blocks.Cell, mat, d.Cell)
			a.checked = cmd.CommandID
		}
		if item := a.crops[cmd.CommandID]; item != "" {
			if err := a.observeCrop(s, cmd, item); err != nil {
				return err
			}
			a.checked = cmd.CommandID
		}
		if entityGather {
			if a.scarcity != nil {
				a.before = a.scarcity.twigs
			} else {
				a.before = s.Entity(*g.TargetEntityID).Resource.Quantity
			}
			a.checked = cmd.CommandID
		}
	}
	// Admission can coincide with the preceding walk's terminal event.
	// Check every submission even when next still points to that walk.
	for len(a.pending) > 0 && a.pending[0].SubmitTick == s.Tick {
		due := a.pending[0]
		gather := due.Command.Action.GatherParams
		needsSighting := due.Command.Action.DigParams != nil || gather != nil && gather.TargetEntityID != nil ||
			a.crops[due.Command.CommandID] != ""
		if needsSighting && a.checked != due.Command.CommandID {
			return fmt.Errorf("no pre-command sighting for %s", due.Command.CommandID)
		}
		raw, err := c.Encode(due)
		if err != nil {
			return err
		}
		fmt.Fprintln(a.log, string(raw))
		a.pending = a.pending[1:]
	}
	if len(events) == 0 {
		return nil
	}
	delta := a.changes[a.next]
	if a.scarcity != nil && g != nil && a.before > 0 {
		delta = stock{twig: a.before}
	}
	got := stock{}
	var edit *c.BlocksChangedEvent
	var terminal *c.ActionStatusChangedEvent
	for _, e := range events {
		if e.CorrelationID == nil || *e.CorrelationID != c.CorrelationID(cmd.CommandID) {
			if e.Payload.InventoryChangedEvent != nil {
				return fmt.Errorf("uncorrelated inventory event %d", e.Seq)
			}
			continue
		}
		if b := e.Payload.BlocksChangedEvent; b != nil {
			if edit != nil {
				return fmt.Errorf("duplicate edit")
			}
			edit = b
		}
		if v := e.Payload.InventoryChangedEvent; v != nil {
			if v.EntityID != a.actor || got[v.ItemType] != 0 || v.QuantityAfter != a.balance[v.ItemType]+v.Delta {
				return fmt.Errorf("bad inventory transfer %+v", v)
			}
			got[v.ItemType] = v.Delta
			a.balance[v.ItemType] = v.QuantityAfter
			if v.QuantityAfter == 0 {
				delete(a.balance, v.ItemType)
			}
			fmt.Fprintf(a.log, "tick=%d %s %+d = %d\n", s.Tick, v.ItemType, v.Delta, v.QuantityAfter)
		}
		if v := e.Payload.ActionStatusChangedEvent; v != nil && world.Terminal(v.Status) {
			terminal = v
		}
	}
	if terminal == nil {
		if edit != nil || len(got) > 0 {
			return fmt.Errorf("premature transfer")
		}
		return nil
	}
	depleted := g != nil && delta == nil
	ok := terminal.Status == "completed"
	if depleted {
		want := c.ActionReasonCodeDepleted
		if a.scarcity != nil && !a.scarcity.lost {
			// A fresh explicit request can only select a visible product.
			// An empty oak no longer offers twigs. attempt independently
			// checks stock, prior harvest, stage, visibility, reach and room.
			want = c.ActionReasonCodeNotGatherable
			if s.Tick != entry.SubmitTick || a.before != 0 {
				return fmt.Errorf("unexpected scarcity refusal after admission or with stock")
			}
		}
		ok = terminal.Status == "rejected" && terminal.ReasonCode != nil && *terminal.ReasonCode == want
	}
	if a.scarcity != nil && g != nil {
		if a.scarcity.lost && terminal.Status == "rejected" && terminal.ReasonCode != nil {
			ok = true // Record every subsequent attempt, then fail the survival check.
		}
		if err := a.attempt(s, entry, terminal.ReasonCode); err != nil {
			return err
		}
	}
	if terminal.CommandID != cmd.CommandID || terminal.Kind != c.ActionKind(action.Kind()) || !ok {
		var reason c.ActionReasonCode
		if terminal.ReasonCode != nil {
			reason = *terminal.ReasonCode
		}
		return fmt.Errorf("unexpected result for %s: %s %s %s reason=%s", cmd.CommandID, terminal.CommandID, terminal.Kind, terminal.Status, reason)
	}
	actor := s.Entity(a.actor)
	if !maps.Equal(got, delta) || !maps.Equal(a.balance, carried(actor)) {
		return fmt.Errorf("inventory mismatch: got %v want %v", got, delta)
	}
	if m := action.MoveToParams; m != nil && actor.Transform.Position != *m.Position {
		return fmt.Errorf("did not reach %v", *m.Position)
	}
	if entityGather && (a.scarcity == nil || !a.scarcity.lost) {
		id := *g.TargetEntityID
		after := s.Entity(id).Resource.Quantity
		if a.before-after != delta[*g.ItemType] {
			return fmt.Errorf("debit mismatch for %s: %d -> %d", id, a.before, after)
		}
		if depleted {
			fmt.Fprintf(a.log, "%s depleted\n", id)
		}
	}
	if item := a.crops[cmd.CommandID]; item != "" {
		if err := a.checkCrop(s, action, edit, item, got[item]); err != nil {
			return err
		}
	} else if err := a.checkEdit(action, edit, depleted); err != nil {
		return err
	}
	fmt.Fprintf(a.log, "tick=%d %s %s at=%v inventory=%v\n", s.Tick, cmd.CommandID, terminal.Status, actor.Transform.Position, a.balance)
	a.next++
	return nil
}

func (a *audit) checkEdit(p c.ActionParams, b *c.BlocksChangedEvent, depleted bool) error {
	if g := p.GatherParams; g != nil && g.SceneryID != nil && !depleted {
		id := *g.SceneryID
		a.expected.uses[id]--
		left := a.expected.uses[id]
		if b == nil || b.Cause != "gather" || len(b.Scenery) != 1 || b.Scenery[0] != (c.SceneryChange{ID: id, GathersLeft: left}) || len(b.Changes) != 0 {
			return fmt.Errorf("missing debit for %s", id)
		}
		fmt.Fprintf(a.log, "%s remaining=%d\n", id, left)
		return nil
	}
	if p.DigParams == nil && p.BuildBlockParams == nil {
		if b != nil && (depleted || p.GatherParams == nil || b.Plants == nil || len(b.Changes) != 0 || len(b.Scenery) != 0) {
			return fmt.Errorf("unexpected terrain change")
		}
		return nil
	}
	cell, from, to, cause := c.BlockPos{}, c.BlockMaterialSlug("air"), c.BlockMaterialSlug("air"), c.BlockChangeCause("dig")
	if d := p.DigParams; d != nil {
		cell, from = d.Cell, a.material(d.Cell)
	} else {
		cell, to, cause = p.BuildBlockParams.Cell, "iron_mosaic", "build"
	}
	if b == nil || b.Cause != cause || len(b.Changes) != 1 || b.Changes[0].B != cell || b.Changes[0].From != from || b.Changes[0].To != to {
		return fmt.Errorf("expected %s -> %s at %v", from, to, cell)
	}
	return nil
}

func checkNodes(s *world.State, events []c.WorldEvent, log io.Writer, active c.CommandID) error {
	// After reaching capacity at four hours, leave the supply full for
	// another two hours. Time spent full cannot fund the next credit.
	var q, finite int64
	if s.Tick < 11 {
		finite = 1
	}
	switch {
	case s.Tick >= 288010:
		q = 1
	case s.Tick >= 216010:
		q = 0
	case s.Tick >= 144000:
		q = 2
	case s.Tick >= 72000:
		q = 1
	}
	if s.Entity("ent_driftwood").Resource.Quantity != q || s.Entity("ent_finite").Resource.Quantity != finite {
		return fmt.Errorf("unexpected node stock")
	}
	var credits, debits int
	for _, e := range events {
		if r := e.Payload.ResourceChangedEvent; r != nil {
			fmt.Fprintf(log, "tick=%d %s %+d = %d\n", s.Tick, r.EntityID, r.Delta, r.QuantityAfter)
			if r.ResourceType != "block.log" {
				return fmt.Errorf("wrong resource event")
			}
			if r.Delta < 0 {
				control := s.Tick == 11 && r.EntityID == "ent_finite" && r.Delta == -1
				renewable := s.Tick == 216010 && r.EntityID == "ent_driftwood" && r.Delta == -2
				if (!control && !renewable) || r.QuantityAfter != 0 || active == "" || e.CorrelationID == nil || *e.CorrelationID != c.CorrelationID(active) {
					return fmt.Errorf("invalid node debit")
				}
				debits++
			} else {
				if r.EntityID != "ent_driftwood" || r.Delta != 1 || r.QuantityAfter != q {
					return fmt.Errorf("invalid credit")
				}
				credits++
			}
		}
	}
	want := 0
	if s.Tick == 72000 || s.Tick == 144000 || s.Tick == 288010 {
		want = 1
	}
	if debits > 1 || (debits == 1) != (s.Tick == 11 || s.Tick == 216010) {
		return fmt.Errorf("unexpected node debit count %d", debits)
	}
	if credits != want {
		return fmt.Errorf("unexpected credit count %d", credits)
	}
	return nil
}

// Decode both downloads independently of navigation, exposure and geology.
// Retain exact cell coordinates, including buried and untouched deposits,
// so relocating one cell cannot be hidden by a matching total.
type deposits struct {
	cells map[c.BlockPos]c.BlockMaterialSlug
	uses  map[c.SceneryID]int64
}

func (d deposits) totals() map[c.BlockMaterialSlug]int {
	counts := map[c.BlockMaterialSlug]int{}
	for _, m := range d.cells {
		counts[m]++
	}
	return counts
}

func depositCensus(s *world.State, m c.WorldManifest, empty []c.ObservedBlock) (deposits, error) {
	d := deposits{map[c.BlockPos]c.BlockMaterialSlug{}, map[c.SceneryID]int64{}}
	w, err := s.BlockWorld(nil)
	if err != nil {
		return d, err
	}
	v, err := blocks.NewVolume(w, m.Blocks)
	if err != nil {
		return d, err
	}
	for _, b := range empty {
		p := b.B
		if v.At(int(p.X), int(p.Y), int(p.Z)) != 0 {
			return d, fmt.Errorf("cut refilled at %v", p)
		}
	}
	for _, kind := range m.Scenery {
		if kind.Gather == nil {
			continue
		}
		for _, p := range w.Props {
			if !slices.Contains(kind.AssetIDs, p.AssetID) {
				continue
			}
			n := kind.Gather.Uses
			if p.GathersLeft != nil {
				n = *p.GathersLeft
			}
			d.uses[p.ID] = n
		}
	}
	width, height, depth := v.Size()
	for y := range height {
		for z := range depth {
			for x := range width {
				switch mat := w.Materials[v.At(x, y, z)]; mat {
				case "coal", "iron_ore", "ore", "sulfur", "gemstone", "salt", "iron_mosaic":
					d.cells[bed(x, y, z)] = mat
				}
			}
		}
	}
	return d, nil
}

func (d deposits) subtractCut(digs []c.ObservedBlock, log io.Writer) error {
	fmt.Fprintf(log, "opening minerals=%v surface=%v\n", d.totals(), d.uses)
	picks := map[c.BlockPos]c.BlockMaterialSlug{}
	var start c.BlockPos
	var iron, coal int
	for _, dig := range digs {
		pos, mat := dig.B, dig.Material
		if _, ok := picks[pos]; ok {
			return fmt.Errorf("duplicate extraction at %v", pos)
		}
		picks[pos] = mat
		if mat == "iron_mosaic" {
			continue
		}
		if d.cells[pos] != mat {
			return fmt.Errorf("opening volume has no %s at %v", mat, pos)
		}
		if mat == "iron_ore" {
			iron++
			start = pos
		} else if mat == "coal" {
			coal++
		}
	}
	if iron != 3 || coal != 1 {
		return fmt.Errorf("incomplete survey")
	}
	// A six-face flood from any of the extracted iron cells must contain
	// every iron dig and no additional (possibly hidden) cell.
	queue := []c.BlockPos{start}
	delete(d.cells, start)
	for i := 0; i < len(queue); i++ {
		p := queue[i]
		for _, v := range []c.BlockPos{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {Z: 1}, {Z: -1}} {
			n := c.BlockPos{X: p.X + v.X, Y: p.Y + v.Y, Z: p.Z + v.Z}
			if d.cells[n] == "iron_ore" {
				if picks[n] != "iron_ore" {
					return fmt.Errorf("unmined seam neighbour %v", n)
				}
				delete(d.cells, n)
				queue = append(queue, n)
			}
		}
	}
	if len(queue) != iron {
		return fmt.Errorf("iron digs span disconnected seams")
	}
	for p := range picks {
		delete(d.cells, p)
	}
	fmt.Fprintf(log, "connected iron=%d coal=%d surviving mineral cells=%d\n", iron, coal, len(d.cells))
	return nil
}
