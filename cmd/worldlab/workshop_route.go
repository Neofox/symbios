package main

import (
	"fmt"
	"io"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// A scout has no clock controls or inventory controls. Even between visits
// to the garden it takes ordinary actions, stepping the production kernel
// until each one finishes. The frozen trial starts again from tick zero.
type workshopScout struct {
	s      *world.State
	kernel *world.Kernel
	o      c.Observation
	inputs runtime.LabInputs
	out    io.Writer
	err    error
}

func surveyWorkshop(data runtime.WorldData, seed uint64, out io.Writer) error {
	if seed != workshopSeed || data.Manifest.Seed != int64(seed) || data.Manifest.Clock.StepMillis != 100 {
		return fmt.Errorf("unexpected workshop seed or clock")
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		return err
	}
	k, err := world.NewKernel(s, append(runtime.ProductionSystems(), world.ActionSystem{}))
	if err != nil {
		return err
	}
	r := &workshopScout{s: s, kernel: k, out: out}
	r.o, r.err = world.Observe(s, islandWalker)
	if r.err != nil {
		return r.err
	}
	r.garden()
	r.materials()
	r.stations()
	r.masonry()
	r.harvest()
	r.iron()
	r.shelter()
	r.night()
	r.wait(10)
	if r.err != nil {
		return fmt.Errorf("survey command %d tick %d at %v, %d slots %v: %w", len(r.inputs.Commands), s.Tick, r.o.Blocks.Cell, len(r.o.Self.Inventory.Items), r.o.Self.Inventory.Items, r.err)
	}
	return nil
}

func (r *workshopScout) fail(format string, args ...any) {
	if r.err == nil {
		r.err = fmt.Errorf(format, args...)
	}
}

func (r *workshopScout) do(p c.ActionParams) {
	if r.err != nil {
		return
	}
	actorCommandAt(&r.inputs, r.s.WorldID, islandWalker, r.o.Tick+1, p)
	entry := &r.inputs.Commands[len(r.inputs.Commands)-1]
	entry.Command.ObservedTick = entry.SubmitTick - 1
	b, err := c.Encode(*entry)
	if err != nil {
		r.err = err
		return
	}
	if !offeredWorkshop(r.o, p) {
		r.fail("not offered %s", b)
		return
	}
	if _, err = r.kernel.Step(r.s); err != nil {
		r.err = err
		return
	}
	result := r.s.SubmitAction(entry.Command, &world.StepOutput{})
	for result.Status == "accepted" || result.Status == "running" {
		tick, err := r.kernel.Step(r.s)
		if err != nil {
			r.err = err
			return
		}
		if len(tick.Events) > 0 {
			var found bool
			result, found = r.s.Commands.Outcome(entry.Command.CommandID)
			if !found {
				r.fail("lost pending command %s", b)
				return
			}
		}
	}
	if result.Status != "completed" {
		why := c.ActionReasonCode("")
		if result.ReasonCode != nil {
			why = *result.ReasonCode
		}
		r.fail("%s %s %s", result.Status, why, b)
		return
	}
	if n, err := r.out.Write(append(b, '\n')); err != nil {
		r.err = err
		return
	} else if n != len(b)+1 {
		r.err = io.ErrShortWrite
		return
	}
	o, err := world.Observe(r.s, islandWalker)
	if err != nil {
		r.err = err
		return
	}
	r.o = o
}

func (r *workshopScout) walk(x, y, z, radius float64) {
	r.do(c.ActionParams{MoveToParams: &c.MoveToParams{Position: &c.Vec3{X: x, Y: y, Z: z}, ArriveWithinMeters: &radius}})
}

func (r *workshopScout) craft(recipe c.Slug) {
	if r.err != nil {
		return
	}
	for _, offer := range r.o.Workshop.Recipes {
		if offer.RecipeID != "recipe."+recipe {
			continue
		}
		p := c.CraftParams{RecipeID: offer.RecipeID, ToolItemType: offer.ToolItemType}
		if len(offer.StationEntityIDs) > 0 {
			p.StationEntityID = &offer.StationEntityIDs[0]
		}
		r.do(c.ActionParams{CraftParams: &p})
		return
	}
	r.fail("no visible offer for %s", recipe)
}

func (r *workshopScout) collect(recipe c.Slug) {
	if r.err != nil {
		return
	}
	for _, pick := range r.o.Workshop.Pickups {
		if pick.RecipeID == "recipe."+recipe {
			r.do(c.ActionParams{CraftParams: &c.CraftParams{RecipeID: pick.RecipeID, CollectLoadID: &pick.LoadCommandID, StationEntityID: &pick.StationEntityID}})
			return
		}
	}
	r.fail("no visible pickup for %s", recipe)
}

func (r *workshopScout) wild(item c.Slug, qty int64) {
	if r.err != nil {
		return
	}
	for _, p := range r.o.Scenery {
		if !offersCrop(p, item) {
			continue
		}
		r.do(c.ActionParams{GatherParams: &c.GatherParams{SceneryID: &p.ID, ItemType: &item, MaxQuantity: &qty}})
		if item == "seed.flax" {
			r.clear(p.ID)
		}
		return
	}
	r.fail("no wild %s", item)
}

func (r *workshopScout) clear(id c.SceneryID) {
	r.do(c.ActionParams{ClearParams: &c.ClearParams{SceneryID: id}})
}

func (r *workshopScout) draw(n int) {
	r.walk(13.75, 3, 5.25, 0)
	for range n {
		if r.err != nil {
			return
		}
		var source *c.WaterSource
		for _, water := range r.o.Water {
			if water.BodyID == "wb_pond" {
				source = water.Source
			}
		}
		if source == nil {
			r.fail("pond out of reach")
			return
		}
		r.do(c.ActionParams{GatherParams: &c.GatherParams{Source: source}})
	}
}

func (r *workshopScout) sow(seed c.Slug, x, y, z int) {
	r.do(c.ActionParams{PlantParams: &c.PlantParams{ItemType: seed, Cell: bed(x, y+1, z)}})
	r.water(bed(x, y, z))
}

func (r *workshopScout) water(at c.BlockPos) {
	r.do(c.ActionParams{WaterParams: &c.WaterParams{Cell: &at}})
}

func (r *workshopScout) wait(ticks int64) {
	r.do(c.ActionParams{WaitParams: &c.WaitParams{DurationMillis: ticks * 100}})
}

func (r *workshopScout) sleep(ticks c.Tick) {
	r.do(c.ActionParams{SleepParams: &c.SleepParams{MaxDurationMillis: new(int64(ticks) * 100)}})
}

// Take the four wild ingredients on one loop north of home while their
// fruit is full: the mushroom ring on the north slope, the flax and wheat
// patches on the way back, and the herb beside the kitchen garden. Then draw
// from the pond and sow the kitchen's tilled bed (x 3..5, z 11) from its
// south side, outside the three footprints.
func (r *workshopScout) garden() {
	r.walk(13.5, 8, -53, 1.5)
	r.wild("material.mushroom", 1)
	r.walk(17.5, 6, -26.5, 1.5)
	r.wild("seed.flax", 2)
	r.craft("flax_rope")
	r.walk(19.5, 6, -20.5, 1.5)
	r.wild("seed.wheat", 1)
	r.walk(6.5, 5, 8.5, 1.5)
	r.wild("material.herb", 1)
	r.craft("dye")
	r.draw(11)
	r.craft("juice")
	r.walk(4.25, 5, 12, 0)
	r.sow("seed.flax", 262, 26, 278)
	r.sow("seed.flax", 264, 26, 278)
	r.sow("seed.wheat", 266, 26, 278)
}

// The quarry, its ore vein and two young pines lie on the north-west
// ridge. The east beach keeps its driftwood, sand and reed shrubs. A third
// young pine stands south of home, on the way to the south shore's clay.
func (r *workshopScout) materials() {
	r.do(walkTo(0.5, 6.5, 2.5))
	r.do(c.ActionParams{MoveToParams: &c.MoveToParams{TargetEntityID: new(c.EntityID("ent_000011")), ArriveWithinMeters: new(1.5)}})
	r.do(harvestEntity("ent_000011", "material.twig", 15))
	r.do(walkTo(-8.75, 6.5, -77.25))
	r.gather("scn_000038", "block.stone", 9)
	r.craft("knife")
	r.do(walkTo(-14.25, 7, -82.25))
	r.gather("scn_000034", "block.ore", 1)
	r.do(walkTo(-13.25, 6.5, -61.25))
	r.clear("scn_000322")
	r.walk(-17.5, 7, -60.6875, 1.5)
	r.clear("scn_000321")
	r.walk(111.5, 0.5, -28.5, 1.5)
	r.clear("scn_000049")
	r.walk(112.5, 0.5, 5.5, 1.5)
	r.clear("scn_000050")
	r.dig(bed(477, 16, 264))
	r.dig(bed(477, 16, 265))
	r.dig(bed(477, 16, 263))
	r.walk(112.375, 1, 10.4375, 0.6)
	r.reeds()
	r.walk(107.375, 1, 15.5, 0.6)
	r.reeds()
	r.walk(110.3125, 1, 18.3125, 0.6)
	r.reeds()
	r.walk(-2.3125, 5, 29.5, 1.5)
	r.clear("scn_001002")
	r.do(walkTo(-27.75, 2, 82.25))
	r.gather("scn_000043", "block.clay", 8)
	r.dig(bed(199, 19, 421))
	r.dig(bed(199, 19, 422))
	r.do(walkTo(0.5, 6.5, 2.5))
}

// Start after dawn. The still will be fermenting through all the firings.
// During the first charring, cross the path to make the loom and mill.
func (r *workshopScout) stations() {
	r.sleep(62000)
	for range 4 {
		r.craft("plank")
	}
	r.craft("workbench")
	r.place("station.workbench", 254, 259, 1)
	r.craft("stool")
	r.place("furniture.stool", 255, 258, 0)
	var seat c.EntityID
	for _, object := range r.o.VisibleEntities {
		if object.Label == "furniture.stool" {
			seat = object.EntityID
			break
		}
	}
	if seat == "" {
		r.fail("placed bench stool not visible")
		return
	}
	r.do(c.ActionParams{RestParams: &c.RestParams{TargetEntityID: &seat, DurationMillis: 1000}})
	r.craft("still")
	r.do(walkTo(0.75, 6.5, 1.75))
	r.place("station.still", 257, 257, 0)
	r.craft("fermented_drink")
	r.do(walkTo(0.5, 6.5, 2.5))
	r.craft("kiln")
	r.do(walkTo(1.25, 6.5, 2.25))
	r.place("station.kiln", 259, 260, 0)
	r.craft("charcoal_twig")
	r.do(walkTo(0.25, 6.5, 3.25))
	r.craft("loom")
	r.place("station.loom", 254, 263, 0)
	r.craft("mill")
	r.do(walkTo(1.25, 6.5, 3.25))
	r.place("station.mill", 259, 262, 0)
	r.craft("reed_rope")
	r.craft("reed_rope")
	r.craft("sort_ore")
	r.craft("plank")
	r.craft("plank")
	r.wait(460)
	r.do(walkTo(1.25, 6.5, 2.25))
	r.collect("charcoal_twig")
}

// Build the window pier in stages, spending the recovered wall before
// making another with a different binding.
func (r *workshopScout) masonry() {
	r.craft("iron_ingot_charcoal")
	r.do(walkTo(0.25, 6.5, 2.25))
	r.craft("dyed_plank")
	r.craft("mortar")
	r.craft("mortar")
	r.craft("cobble")
	r.craft("cobble")
	r.craft("stone_wall")
	r.do(walkTo(-5.25, 6.5, 4.75))
	r.build("block.stone_wall", 244, 29, 266)
	r.dig(bed(244, 29, 266))
	r.build("block.stone_wall", 244, 29, 266)
	r.build("block.dyed_plank", 244, 30, 266)
	r.do(walkTo(1.25, 6.5, 2.25))
	r.wait(820)
	r.collect("iron_ingot_charcoal")
	r.craft("pick")
	r.craft("charcoal_twig")
	for range 4 {
		r.craft("wet_clay")
	}
	r.wait(560)
	r.collect("charcoal_twig")
	r.craft("glass_charcoal")
	r.wait(1200)
	r.collect("glass_charcoal")
	for _, recipe := range []c.Slug{"fire_brick", "fire_brick", "brick_plank", "brick_plank"} {
		r.craft(recipe)
		r.wait(600)
		r.collect(recipe)
	}
	r.craft("brick_wall")
	r.do(walkTo(-5.25, 6.5, 4.75))
	r.build("block.brick_wall", 244, 31, 266)
	r.do(walkTo(0.25, 6.5, 2.25))
	r.craft("window")
	r.do(walkTo(-5.25, 6.5, 4.75))
	r.place("furniture.window", 245, 267, 0)
}

func (r *workshopScout) harvest() {
	r.do(walkTo(0.75, 6.5, 1.75))
	r.sleep(gardenDay)
	r.collect("fermented_drink")
	r.do(c.ActionParams{DrinkParams: &c.DrinkParams{ItemType: new(c.Slug("food.fermented_drink"))}})
	r.do(walkTo(4.25, 5, 12))
	// Check the shoots daily, from outside the three footprints. On the
	// four-season clock they ripen about two weeks after sowing.
	for range 24 {
		if r.err != nil {
			return
		}
		if r.readyCrop("flora.flax", 3.25, 11.25) != "" && r.readyCrop("flora.flax", 4.25, 11.25) != "" && r.readyCrop("flora.wheat", 5.25, 11.25) != "" {
			break
		}
		r.sleep(gardenDay)
	}
	r.reap("flora.flax", 3.25, 11.25)
	r.reap("flora.flax", 4.25, 11.25)
	r.reap("flora.wheat", 5.25, 11.25)
	r.do(walkTo(0.25, 6.5, 3.25))
	for range 3 {
		r.craft("thread")
	}
	for range 3 {
		r.craft("cloth")
	}
	r.craft("bag")
	r.craft("thatch")
	r.craft("cobble")
	r.craft("dyed_cloth")
	r.do(walkTo(-6.25, 6.5, 4.75))
	r.place("material.dyed_cloth", 241, 265, 0)
	r.do(walkTo(1.25, 6.5, 3.25))
	r.craft("flour")
	r.craft("bread_twig")
	for range 3 {
		r.craft("thatch")
	}
	r.craft("thatch_roof")
	r.craft("cobble")
	r.wait(540)
	r.collect("bread_twig")
	r.do(c.ActionParams{EatParams: &c.EatParams{ItemType: new(c.Slug("food.bread"))}})
}

// Revisit the W5 prospecting stops with the pick made from sorted ore:
// the coal on the tor and the iron seam in the west hills.
func (r *workshopScout) iron() {
	r.do(walkTo(-20.25, 7, -30.75))
	r.mine("coal")
	r.do(walkTo(-102.75, 10, -63.75))
	r.mine("iron_ore")
	r.do(walkTo(1.25, 6.5, 2.25))
	r.craft("iron_ingot_coal")
	r.wait(1200)
	r.collect("iron_ingot_coal")
	r.craft("axe")
	r.walk(-27.5, 7.5, 3.75, 1.5)
	r.do(c.ActionParams{ClearParams: &c.ClearParams{SceneryID: "scn_000836", ToolItemType: new(c.Slug("tool.axe"))}})
}

// A single raised block has its own 25 L zone. Allow a whole uninterrupted
// interval for the 25 draws from the pack and the dig before soil updates.
func (r *workshopScout) shelter() {
	r.draw(25)
	r.do(walkTo(-3.75, 6.5, 6.25))
	r.dig(bed(249, 28, 269))
	if r.o.Tick%3000 >= 2250 {
		r.wait(800)
	}
	r.build("block.dirt", 249, 29, 268)
	for range 25 {
		r.water(bed(249, 29, 268))
	}
	r.dig(bed(249, 29, 268))
	r.craft("daub")
	r.craft("wattle_wall")
	r.do(walkTo(-5.25, 6.5, 4.75))
	r.build("block.wattle_wall", 244, 32, 266)
	r.craft("plank")
	r.do(walkTo(-4.75, 6.5, 5.25))
	r.build("block.plank", 244, 33, 266)
	r.build("block.thatch_roof", 245, 33, 266)
	r.do(walkTo(-5.25, 6.5, 5.25))
	r.wait(40) // observe the daylight through the pane from beneath the roof
}

func (r *workshopScout) night() {
	r.do(walkTo(0.5, 6.5, 2.5))
	r.do(c.ActionParams{MoveToParams: &c.MoveToParams{TargetEntityID: new(c.EntityID("ent_000011")), ArriveWithinMeters: new(1.5)}})
	r.tapOak()
	r.do(walkTo(1.25, 6.5, 2.25))
	r.craft("torch")
	r.place("material.torch", 258, 261, 0)
	if r.o.Environment.Daylight > 0 {
		r.sleep(gardenDay / 2)
	}
	r.craft("glue_plank")
	r.wait(600)
	r.collect("glue_plank")
	r.craft("glued_stone_wall")
	r.do(walkTo(-6.25, 6.5, 4.75))
	r.build("block.stone_wall", 243, 29, 266)
	r.do(walkTo(0.75, 6.5, 2.75))
}

func (r *workshopScout) gather(id c.SceneryID, item c.Slug, n int) {
	for range n {
		r.do(c.ActionParams{GatherParams: &c.GatherParams{SceneryID: &id, ItemType: &item}})
	}
}

func (r *workshopScout) reeds() {
	if r.err != nil {
		return
	}
	for _, p := range r.o.Scenery {
		if p.Kind != "scenery.shrub" || !p.Gatherable || !p.Clearable {
			continue
		}
		r.do(c.ActionParams{GatherParams: &c.GatherParams{SceneryID: &p.ID, ItemType: new(c.Slug("material.reed")), MaxQuantity: new(int64(3)), ToolItemType: new(c.Slug("tool.knife"))}})
		r.clear(p.ID)
		return
	}
	r.fail("no reeds")
}

func (r *workshopScout) dig(at c.BlockPos) {
	r.do(c.ActionParams{DigParams: &c.DigParams{Cell: at}})
}
func (r *workshopScout) place(item c.Slug, x, z int, turn c.QuarterTurns) {
	r.do(c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: item, Cell: bed(x, 29, z), Rotation: turn}})
}
func (r *workshopScout) build(item c.Slug, x, y, z int) {
	r.do(c.ActionParams{BuildBlockParams: &c.BuildBlockParams{ItemType: item, Cell: bed(x, y, z)}})
}

func (r *workshopScout) readyCrop(species c.Slug, x, z float64) c.SceneryID {
	for _, p := range r.o.Scenery {
		if p.Kind == species && p.Position.X == x && p.Position.Z == z && p.Clearable && p.Stage != nil && (*p.Stage == "mature" || *p.Stage == "fruiting") {
			return p.ID
		}
	}
	return ""
}

func (r *workshopScout) reap(species c.Slug, x, z float64) {
	id := r.readyCrop(species, x, z)
	if id == "" {
		r.fail("%s not ready at %v %v", species, x, z)
		return
	}
	r.clear(id)
}

func (r *workshopScout) mine(item c.BlockMaterialSlug) {
	if r.err != nil {
		return
	}
	for _, b := range r.o.Blocks.Nearby {
		if b.Material == item {
			r.do(c.ActionParams{DigParams: &c.DigParams{Cell: b.B, ToolItemType: new(c.Slug("tool.pick"))}})
			return
		}
	}
	r.fail("no visible %s", item)
}

func (r *workshopScout) tapOak() {
	p := harvestEntity("ent_000011", "material.sap", 2)
	p.GatherParams.ToolItemType = new(c.Slug("tool.knife"))
	for range 12 {
		if r.err != nil {
			return
		}
		if offeredWorkshop(r.o, p) {
			r.do(p)
			for _, v := range r.o.Self.Inventory.Items {
				if v.ItemType == "material.sap" && v.Quantity >= 2 {
					return
				}
			}
		}
		r.sleep(gardenDay)
	}
	r.fail("no pair of paid sap at the oak")
}
