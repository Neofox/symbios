package main

import (
	"fmt"
	"io"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// The home trip (plan 6, gate 4). From spawn the creature sleeps in its
// bed, salvages cut stone from a ruin wall north of home, fells a pine and
// gathers reeds on the slope beside that wall for planks and rope, and makes
// twenty-four ladders. Three of them climb the cliff onto the watchtower's
// plateau, which no walk reaches, and fourteen climb the tower's outer face
// to its top. Back home it repairs a wall of the cottage, lifts the table
// to relay the floor under it, and replaces an eave from a line of six
// ladders on the front wall. Every place below is a block cell of the
// installed island; the scout steps the production kernel exactly as the
// workshop scout does.
type homeScout struct {
	workshopScout
	spec c.BlockVolumeSpec
}

// The opening objects and places the trip uses (worlds/island/entities.json
// and assets/source/terrain/templates).
const (
	homeBed   c.EntityID = "ent_000036"
	homeTable c.EntityID = "ent_000037"
	// homeSleepMillis is the nap in the bed: one hour, the sleep action's
	// own default, at dawn on the first day.
	homeSleepMillis = 3600000
)

func surveyHome(data runtime.WorldData, seed uint64, out io.Writer) error {
	return surveyHomeRoute(data, seed, out, (*homeScout).tower)
}

// surveyHomeRoute scouts the trip with the given watchtower leg. Tests use
// it to drive negative controls along other routes the kernel accepts.
func surveyHomeRoute(data runtime.WorldData, seed uint64, out io.Writer, tower func(*homeScout)) error {
	if seed != workshopSeed || data.Manifest.Seed != int64(seed) || data.Manifest.Clock.StepMillis != 100 {
		return fmt.Errorf("unexpected home seed or clock")
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		return err
	}
	k, err := world.NewKernel(s, append(runtime.ProductionSystems(), world.ActionSystem{}))
	if err != nil {
		return err
	}
	r := &homeScout{workshopScout: workshopScout{s: s, kernel: k, out: out}, spec: data.Manifest.Blocks.Volume}
	r.o, r.err = world.Observe(s, islandWalker)
	if r.err != nil {
		return r.err
	}
	r.sleepInBed()
	r.salvage()
	r.materials()
	r.ladders()
	tower(r)
	r.wall()
	r.table()
	r.eave()
	r.wait(10)
	if r.err != nil {
		return fmt.Errorf("survey command %d tick %d at %v, %d slots %v: %w", len(r.inputs.Commands), s.Tick, r.o.Blocks.Cell, len(r.o.Self.Inventory.Items), r.o.Self.Inventory.Items, r.err)
	}
	return nil
}

// stand walks to stand on cell (x, y, z): the column's centre at the cell's
// floor. A ladder cell is an exact goal, so this also climbs.
func (r *homeScout) stand(x, y, z int) {
	b := r.spec.BlockMeters
	r.do(walkTo(r.spec.Origin.X+b*(float64(x)+0.5), r.spec.Origin.Y+b*float64(y), r.spec.Origin.Z+b*(float64(z)+0.5)))
}

// ladder places one ladder in cell (x, y, z), its back to the block behind
// it at quarter turn turn.
func (r *homeScout) ladder(x, y, z int, turn c.QuarterTurns) {
	r.do(c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: "furniture.ladder", Cell: bed(x, y, z), Rotation: turn}})
}

// The bed stands at (237, 30, 278), a half turn, so its floor runs x
// 237–238 and z 278–280. Lie down from the floor cell beside it.
func (r *homeScout) sleepInBed() {
	r.stand(236, 30, 279)
	r.do(c.ActionParams{SleepParams: &c.SleepParams{TargetEntityID: new(homeBed), MaxDurationMillis: new(int64(homeSleepMillis))}})
}

// The ruin wall on the slope north of home (x 224–229, z 158) stands on a
// cut-stone footing between cut-stone end posts. Take the top block of the
// east post, which carries nothing.
func (r *homeScout) salvage() {
	r.stand(229, 31, 157)
	r.dig(bed(229, 33, 158))
}

// Six reed shrubs on the slope west of that wall each hold three reeds, and
// a mature pine beside it yields four logs: six ropes and sixteen planks.
func (r *homeScout) materials() {
	r.near(238, 30, 162)
	r.clear("scn_000480")
	for range 4 {
		r.craft("plank")
	}
	for _, shrub := range []struct {
		id      c.SceneryID
		x, y, z int
	}{{"scn_000442", 238, 30, 155}, {"scn_000402", 215, 30, 146}, {"scn_000441", 194, 32, 154}, {"scn_000421", 190, 32, 151}, {"scn_000400", 190, 32, 146}, {"scn_000399", 186, 33, 146}} {
		r.near(shrub.x, shrub.y, shrub.z)
		for range 3 {
			r.do(c.ActionParams{GatherParams: &c.GatherParams{SceneryID: new(shrub.id), ItemType: new(c.Slug("material.reed"))}})
		}
	}
	for range 6 {
		r.craft("reed_rope")
	}
}

// near walks within 1.5 m of a plant on the support cell (x, y, z).
func (r *homeScout) near(x, y, z int) {
	b := r.spec.BlockMeters
	r.walk(r.spec.Origin.X+b*(float64(x)+0.5), r.spec.Origin.Y+b*float64(y+1), r.spec.Origin.Z+b*(float64(z)+0.5), 1.5)
}

// Twenty-four ladders: three for the plateau, fourteen for the tower and
// six for the cottage, with one spare.
func (r *homeScout) ladders() {
	for range 6 {
		r.craft("ladder")
	}
}

// The watchtower stands on a plateau (ground top y 43) that no walk
// reaches: its edges are cliffs of three blocks or more. From the terrace
// east of it (ground top y 40) three ladders at x 160, z 116, a quarter
// turn, climb its east face onto the plateau.
//
// The tower's ring stands on x 149–156, z 115–122, its floor layer at
// y 44. The top is the north-west corner and its neighbour (149–150, 115),
// whose highest blocks are at y 57. A line of fourteen ladders on the outer
// face of (150, 115), at x 150, z 114 and a half turn, climbs from the
// ground to the top rung at y 57, one step below the top. The creature
// places the rungs it can reach, climbs to the highest, and repeats, then
// steps onto the top.
func (r *homeScout) tower() {
	r.stand(161, 41, 116)
	for y := 41; y <= 43; y++ {
		r.ladder(160, y, 116, 1)
	}
	r.stand(150, 44, 113)
	for y := 44; y <= 47; y++ {
		r.ladder(150, y, 114, 2)
	}
	for _, top := range []int{47, 50, 53, 56} {
		r.stand(150, top, 114)
		for y := top + 1; y <= min(top+3, 57); y++ {
			r.ladder(150, y, 114, 2)
		}
	}
	r.stand(150, 58, 115)
	r.wait(50)
}

// The cottage stands at x 232–239, z 272–281 with its floor at y 29 and its
// door in the front wall (z 272). Take out a wattle panel of the front wall
// and put it back.
func (r *homeScout) wall() {
	r.stand(238, 29, 270)
	r.dig(bed(238, 31, 272))
	r.build("block.wattle_wall", 238, 31, 272)
}

// The table stands at (233, 30, 275), its 3 × 3 floor on x 233–235 and
// z 275–277. Lift it, relay the plank under its middle and set it back.
func (r *homeScout) table() {
	r.stand(236, 30, 276)
	r.do(c.ActionParams{PickUpParams: &c.PickUpParams{TargetEntityID: homeTable}})
	r.dig(bed(234, 29, 276))
	r.build("block.plank", 234, 29, 276)
	r.do(c.ActionParams{PlaceParams: &c.PlaceParams{ItemType: "furniture.table", Cell: bed(233, 30, 275), Rotation: 0}})
}

// Six ladders on the front wall at x 233, z 271 and a half turn, from the
// plinth course (y 29) to y 34, the highest cell with four clear body cells
// under the eave (233, 38, 271). From the top rung take the eave tile out
// and put it back.
func (r *homeScout) eave() {
	r.stand(233, 29, 270)
	for y := 29; y <= 32; y++ {
		r.ladder(233, y, 271, 2)
	}
	r.stand(233, 32, 271)
	r.ladder(233, 33, 271, 2)
	r.ladder(233, 34, 271, 2)
	r.stand(233, 34, 271)
	r.dig(bed(233, 38, 271))
	r.build("block.clay_tile", 233, 38, 271)
	r.stand(233, 29, 270)
}
