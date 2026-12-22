package main

import (
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

const seasonalTicks contracts.Tick = 51840000
const day47 contracts.Tick = 19883743
const wetlandDryEnd contracts.Tick = 216000

// Choose one canonical source for shared products. This is a trial roster,
// not a second yield table. Each trial binds the ordinary Field Lab profile.
var harvestSources = []struct {
	species contracts.Slug
	stage   contracts.GrowthStage
	items   []contracts.Slug
}{
	{"flora.carrot", "fruiting", []contracts.Slug{"seed.carrot"}},
	{"flora.wheat", "fruiting", []contracts.Slug{"seed.wheat"}},
	{"flora.wheat", "mature", []contracts.Slug{"material.wheat"}},
	{"flora.flax", "fruiting", []contracts.Slug{"seed.flax"}},
	{"flora.flax", "mature", []contracts.Slug{"material.flax_fibre"}},
	{"flora.shrub", "mature", []contracts.Slug{"material.reed"}},
	{"flora.berry", "fruiting", []contracts.Slug{"seed.berry", "food.berry"}},
	{"flora.herb", "fruiting", []contracts.Slug{"material.herb"}},
	{"flora.mushroom", "fruiting", []contracts.Slug{"material.mushroom"}},
	{"flora.oak", "fruiting", []contracts.Slug{"seed.oak", "food.nut", "material.sap", "material.twig"}},
	{"flora.oak", "mature", []contracts.Slug{"block.log", "material.bark"}},
	{"flora.apple", "fruiting", []contracts.Slug{"seed.apple", "food.apple"}},
	{"flora.plum", "fruiting", []contracts.Slug{"food.plum"}},
	{"flora.pine", "mature", []contracts.Slug{"material.resin"}},
	{"flora.pine", "young", []contracts.Slug{"material.sapling"}},
}

type probe struct {
	name  string
	at    contracts.BlockPos
	plant contracts.EntityID
}

func site(name string, x, y, z int64, plant contracts.EntityID) probe {
	return probe{name, contracts.BlockPos{X: x, Y: y, Z: z}, plant}
}

type design struct {
	name     string
	paired   bool
	duration contracts.Tick
	compare  []contracts.Tick
	sites    []probe
}

// The translated seam layout uses the same landmarks in local coordinates.
func (d design) sitesForArm(arm string) []probe {
	if d.name != "seams" || arm != "treatment" {
		return d.sites
	}
	sites := slices.Clone(d.sites)
	for i := range sites {
		sites[i].at.X += 8
	}
	return sites
}

func hydrologyCase(name string) (design, error) {
	d := design{name: name}
	channel := site("plant", 19, 3, 7, "ent_channel")
	section := site("section", 16, 3, 7, "")
	garden := site("garden", 18, 4, 10, "ent_garden")
	switch name {
	case "pulse":
		d.duration = 16632000
		d.compare = []contracts.Tick{3000, 18000, 33000, 36000, 72000, 15138000, 15552000}
		d.sites = []probe{site("hollow", 16, 3, 8, ""), site("slope", 11, 4, 8, "")}
	case "irrigation":
		d.paired = true
		d.duration = 72000
		d.compare = []contracts.Tick{1, 21, 25, 100, 3000, 36000}
		d.sites = []probe{section, channel, site("bank", 15, 4, 7, "")}
	case "materials":
		d.paired = true
		d.duration = 216000
		d.compare = []contracts.Tick{241, 3000, 36000, 147000}
		d.sites = []probe{garden, site("loam", 13, 4, 10, ""), site("peat", 14, 4, 10, ""), site("gravel", 15, 4, 10, "")}
	case "cover", "heat":
		d.paired = true
		d.duration = 144000
		if name == "heat" {
			d.duration = 864000
		}
		d.compare = []contracts.Tick{41, 61, 3000, 6000, 18000, 36000, 36021, 39000, 72000}
		d.sites = []probe{garden, site("roof", 18, 7, 10, ""), section, site("deck", 16, 6, 7, ""), site("wet", 14, 4, 10, ""), site("dry", 13, 4, 10, "")}
		if name == "cover" {
			d.compare = append(d.compare, 42001, 42021, 45000)
			d.sites = append(d.sites, site("entity", 24, 4, 24, ""))
		}
	case "sites":
		d.paired = true
		d.duration = 72000
		d.compare = []contracts.Tick{21, 41, 61, 81, 3000, 36000}
		d.sites = []probe{site("west", 6, 3, 21, "ent_plotone"), site("middle", 10, 3, 21, "ent_plottwo"), site("east", 14, 3, 21, "ent_plotthree")}
	case "building":
		d.duration = 4320000
		d.compare = []contracts.Tick{41, 3000, 6000, 9000, 18000, 36000, 72000}
		d.sites = []probe{site("low", 13, 3, 12, ""), site("raised", 17, 4, 12, "")}
	case "flood":
		d.duration = 8640000
		d.compare = []contracts.Tick{3000, 6000, 15000, 18000, 36000, 72000, 81000, 87000, 216000}
		d.sites = []probe{site("upper", 6, 3, 7, ""), site("saddle", 8, 4, 7, ""), site("bank", 9, 3, 7, "ent_bank"), site("stone", 8, 4, 7, ""), site("seep", 11, 1, 4, "")}
	case "wetland":
		d.paired = true
		d.duration = 252000
		d.compare = []contracts.Tick{15000, 36000, 108000, wetlandDryEnd, 219000}
		d.sites = []probe{site("pond", 6, 3, 7, "")}
	case "seams":
		d.paired = true
		d.duration = 72000
		d.compare = []contracts.Tick{3000, 18000, 18021, 18025, 36000}
		d.sites = []probe{site("section", 9, 3, 7, ""), site("bank", 8, 4, 7, "")}
	case "island", "basins":
		d.duration = seasonalTicks
		d.compare = []contracts.Tick{day47, 25920000}
		if name == "basins" {
			d.sites = []probe{site("fen", 15, 3, 14, ""), site("shingle", 35, 3, 14, ""), site("west", 14, 4, 19, "ent_west"), site("east", 34, 4, 19, "ent_east")}
		}
	default:
		return d, fmt.Errorf("unknown hydrology case %q", name)
	}
	return d, nil
}

func commandAt(inputs *runtime.LabInputs, id contracts.WorldID, tick contracts.Tick, p contracts.ActionParams) {
	actorCommandAt(inputs, id, "ent_gardener", tick, p)
}

func actorCommandAt(inputs *runtime.LabInputs, id contracts.WorldID, actor contracts.EntityID, tick contracts.Tick, p contracts.ActionParams) {
	cmd := contracts.ActionCommand{
		WorldID: id, CreatureID: actor,
		CommandID: contracts.CommandID(fmt.Sprintf("cmd_trial%04d", len(inputs.Commands))),
		Issuer:    contracts.CommandIssuerTestScript, ObservedTick: tick, ExpiresAtTick: tick + 100,
		IssuedAtUnixMillis: 1796637600000, Action: p,
	}
	inputs.Commands = append(inputs.Commands, contracts.LabCommand{SubmitTick: tick, Command: cmd})
}
func forceRain(in *runtime.LabInputs, from, to contracts.Tick, rate int64) {
	for _, r := range contracts.WeatherRegionValues {
		in.Rain = append(in.Rain, contracts.LabRainInterval{Region: r, StartTick: from, EndTick: to, MmPerHour: rate})
	}
}

func experimentFor(name, arm string) (data runtime.WorldData, in runtime.LabInputs, err error) {
	d, err := hydrologyCase(name)
	if err != nil {
		return
	}
	if d.paired && (arm != "control" && arm != "treatment") || !d.paired && arm != "" {
		err = fmt.Errorf("invalid arm %q for %s", arm, name)
		return
	}
	if name == "island" {
		data, err = weatherWorld(labPath("worlds/island"), labPath(layoutAssets))
		return
	}
	var l *terrain
	switch name {
	case "pulse":
		l, err = fieldLayout("hollow")
	case "basins":
		l, err = fieldLayout("basins")
	case "wetland", "flood":
		l, err = basinTrial(name, arm)
	case "seams":
		l, err = seamTrial(arm)
	default:
		l, err = fieldLayout("fieldlab")
	}
	if err != nil {
		return
	}
	if name == "basins" {
		island, _, e := runtime.LoadLabSeed(labPath("worlds/island"))
		if e != nil {
			err = e
			return
		}
		l.manifest.Clock = island.Clock
		l.manifest.Seed = island.Seed
		data, err = l.build()
		return
	}
	var forcedUntil contracts.Tick
	storm := func(start, end contracts.Tick, rate int64) {
		if start > forcedUntil {
			forceRain(&in, forcedUntil, start, 0)
		}
		forceRain(&in, start, end, rate)
		forcedUntil = end
	}
	treated := arm == "treatment"
	command := func(t contracts.Tick, p contracts.ActionParams) { commandAt(&in, l.manifest.WorldID, t, p) }
	dig := func(t contracts.Tick, x, y, z int64) {
		command(t, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: contracts.BlockPos{X: x, Y: y, Z: z}}})
	}
	build := func(t contracts.Tick, x, y, z int64, item contracts.Slug) {
		command(t, contracts.ActionParams{BuildBlockParams: &contracts.BuildBlockParams{Cell: contracts.BlockPos{X: x, Y: y, Z: z}, ItemType: item}})
	}
	switch name {
	case "pulse":
		storm(0, 36000, 40)
	case "irrigation":
		if treated {
			dig(1, 15, 4, 7)
		}
	case "materials":
		// Both arms start with a depleted bed and a nutrient-limited
		// carrot. The usual garden reserve masks the shortage until
		// waterlogging becomes the limiting factor in both plots.
		for i, f := range l.manifest.Vegetation.Founders {
			if f.OwnerID == l.gardenFounder.OwnerID {
				l.manifest.Vegetation.Founders[i].NutrientReserve = 0
			}
		}
		tick := contracts.Tick(1)
		for i, item := range []contracts.Slug{"block.loam", "block.peat", "block.gravel", "block.dirt"} {
			x, z := int64(13+i), int64(10)
			if i == 3 {
				z = 11
			}
			dig(tick, x, 4, z)
			tick += 20
			if i == 3 {
				command(tick, contracts.ActionParams{CraftParams: &contracts.CraftParams{RecipeID: "recipe.pack_mud"}})
				tick += 20
			}
			build(tick, x, 4, z, item)
			tick += 20
		}
		// Acquire ordinary loam from a second dig in both arms. This
		// keeps the difference at the comparison plot to one placed material.
		l.set(15, 4, 11, "loam")
		dig(tick, 15, 4, 11)
		tick += 20
		command(tick, contracts.ActionParams{GatherParams: &contracts.GatherParams{SceneryID: new(contracts.SceneryID("scn_000001"))}})
		tick += 20
		fill := contracts.Slug("block.loam")
		if treated {
			fill = "block.compost"
		}
		build(tick, 17, 4, 10, fill)
		storm(3000, 147000, 20)
	case "cover", "heat":
		if name == "cover" {
			// The subject of entity_cover: an entity standing on the ground
			// that probe reads. Only blocks may keep the rain off it.
			l.entities = append(l.entities, contracts.Entity{Kind: contracts.EntityKindStructure, ID: "ent_shelter", AssetID: "furniture.table", Transform: contracts.Transform{Position: l.feet(24, 5, 24)}})
			dig(1, 15, 4, 7)
			build(21, 16, 6, 7, "block.plank")
			storm(6000, 36000, 36)
		}
		if treated {
			build(41, 18, 7, 10, "block.plank")
			dig(36001, 18, 7, 10)
		}
		if name == "cover" {
			dig(42001, 16, 6, 7)
		}
		if name == "heat" {
			l.manifest.Soil.GroundwaterInitialFillPermille = 850
			l.manifest.Climate.LatitudeDegrees = -45
			l.manifest.Climate.YearLengthDays = 4
			for i, p := range l.manifest.Soil.Profiles {
				if p.Material == "dirt" {
					l.manifest.Soil.Profiles[i].Nutrients = 500
					l.manifest.Soil.Profiles[i].DrainageMmPerHour = 1
				}
				if p.Material == "peat" {
					l.manifest.Soil.Profiles[i].InitialFillPermille = 900
					l.manifest.Soil.Profiles[i].CapacityMm = 100
					l.manifest.Soil.Profiles[i].DrainageMmPerHour = 8
				}
			}
			l.set(13, 4, 10, "loam")
			l.set(14, 4, 10, "peat")
		}
	case "sites":
		l.entities[0].Transform.Position = l.feet(8, 5, 21)
		for z := 19; z <= 23; z++ {
			for y := 5; y <= 7; y++ {
				l.set(7, y, z, "plank")
			}
		}
		for i, y := range []int64{7, 6, 5, 4} {
			dig(1+contracts.Tick(20*i), 7, y, 21)
		}
		if treated {
			for _, dx := range []int{0, 1} {
				for _, dz := range []int{0, 1} {
					l.set(6-dx, 3, 21-dz, "grass")
					l.set(10-dx, 3, 21-dz, "loam")
				}
			}
		}
	case "building":
		// A tight court concentrates the storm on the low approach. The gravel
		// beside it takes up standing water after the pulse ends.
		for z := 10; z <= 14; z++ {
			for x := 11; x <= 15; x++ {
				if x == 13 && z == 12 {
					continue
				}
				if x == 13 && z == 13 {
					l.set(x, 4, z, "air")
					l.set(x, 3, z, "gravel")
					continue
				}
				l.column(x, 5, z, "gravel")
			}
		}
		l.set(12, 5, 12, "air")
		l.set(12, 4, 12, "gravel")
		// The gardener sees both recesses from the east rim. Walk back
		// before flooding so the gardener displaces no water on the rim.
		spawn := l.entities[0].Transform.Position
		l.entities[0].Transform.Position = l.feet(14, 6, 12)
		build(1, 13, 3, 12, "block.plank")
		build(21, 17, 4, 12, "block.plank")
		command(41, walkTo(spawn.X, spawn.Y, spawn.Z))
		storm(0, 3000, 300)
		storm(3000, 7800, 1000)
	case "wetland":
		storm(wetlandDryEnd, d.duration, 120)
	case "flood": // Rain only on the upper catchment. Dry downstream probes can only be flooded by a transfer.
		for _, r := range contracts.WeatherRegionValues {
			rate := int64(0)
			if r == contracts.WeatherRegionNorthwest {
				rate = 75
			}
			in.Rain = append(in.Rain, contracts.LabRainInterval{Region: r, EndTick: 18000, MmPerHour: rate})
		}
		forcedUntil = 18000
	case "seams":
		x := int64(8)
		if treated {
			x += 8
		}
		dig(18001, x, 4, 7)
	}
	if forcedUntil < d.duration {
		forceRain(&in, forcedUntil, d.duration, 0)
	}
	data, err = l.build()
	return
}

func basinTrial(name, arm string) (*terrain, error) {
	l, e := newTerrain(name, 16, 16, contracts.Vec3{X: -4, Y: -2, Z: -4})
	if e != nil {
		return nil, e
	}
	for z := range 16 {
		for x := range 16 {
			l.column(x, 7, z, "stone")
		}
	}
	cut := func(x, y, z int, slug contracts.BlockMaterialSlug) {
		for h := y + 1; h <= 7; h++ {
			l.set(x, h, z, "air")
		}
		l.set(x, y, z, slug)
	}
	if name == "wetland" {
		for z := 6; z < 8; z++ {
			for x := 5; x < 7; x++ {
				cut(x, 3, z, "gravel")
			}
		}
		for i, p := range l.manifest.Soil.Profiles {
			if p.Material == "gravel" {
				l.manifest.Soil.Profiles[i].InitialFillPermille = 1000
			}
		}
		if arm == "treatment" {
			l.manifest.Soil.GroundwaterInitialFillPermille = 1000
		}
		l.water("wb_trial", "pool", 5, 4, 6, 2, 2, 8)
	} else {
		// Only the northwest quadrant gets rain. Recess its stone rim one
		// block so it drains into the clay pool. The only route to the
		// downstream gravel crosses the saddle in the dry quadrant.
		for z := range 8 {
			for x := range 8 {
				l.set(x, 7, z, "air")
			}
		}
		for z := 6; z < 8; z++ {
			for x := 6; x < 8; x++ {
				cut(x, 3, z, "clay")
			}
		}
		cut(8, 4, 7, "stone")
		for z := 6; z < 8; z++ {
			for x := 9; x <= 11; x++ {
				cut(x, 3, z, "gravel")
			}
		}
		for i, p := range l.manifest.Soil.Profiles {
			if p.Material == "gravel" {
				l.manifest.Soil.Profiles[i].InitialFillPermille = 0
				l.manifest.Soil.Profiles[i].CapacityMm = 90
				l.manifest.Soil.Profiles[i].Nutrients = 100
			}
		}
		for x := 10; x <= 12; x++ {
			for z := 3; z <= 5; z++ {
				l.column(x, 9, z, "stone")
			}
		}
		cut(11, 1, 4, "gravel")
		l.set(11, 8, 4, "air")
		l.set(11, 9, 4, "air")
		l.manifest.Soil.GroundwaterCapacityMm = 150
		l.water("wb_upper", "pool", 6, 4, 6, 2, 2, 490)
		l.plant("ent_bank", 9, 3, 7)
	}
	return l, nil
}

// Identical enclosed catchment, on either side of a chunk-boundary shift.
// Extra land has no atmospheric input during the equivalence window.
func seamTrial(arm string) (*terrain, error) {
	width, shift := 32, 0
	if arm == "treatment" {
		width, shift = 48, 8
	}
	l, e := newTerrain("seams", width, 16, contracts.Vec3{X: float64(-8 - shift/2), Y: -2, Z: -4})
	if e != nil {
		return nil, e
	}
	for z := range 16 {
		for x := range width {
			l.column(x, 5, z, "stone")
		}
	}
	for x := 5 + shift; x <= 11+shift; x++ {
		l.set(x, 5, 7, "air")
		l.set(x, 4, 7, "air")
		l.set(x, 3, 7, "loam")
	}
	l.set(8+shift, 4, 7, "loam")
	l.water("wb_head", "pool", 5+shift, 4, 7, 3, 1, 350)
	l.entities = []contracts.Entity{l.seed[0]}
	l.entities[0].Transform.Position = l.feet(8+shift, 6, 8)
	return l, nil
}

func arms(d design) []string {
	if d.paired {
		return []string{"control", "treatment"}
	}
	return []string{""}
}
func wireArm(s string) string {
	if s == "" {
		return "single"
	}
	return s
}
func ticksFor(d design, end contracts.Tick) []contracts.Tick {
	v := append(slices.Clone(d.compare), 0, d.duration, end)
	slices.Sort(v)
	return slices.Compact(v)
}
