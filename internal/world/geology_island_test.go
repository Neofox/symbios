package world

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	bt "symbios/internal/blocks/blockstest"
)

func TestW5IslandMaterials(t *testing.T) {
	m, w := bt.Island(t)
	want := []c.BlockMaterialSlug{
		"air", "bedrock", "water", "grass", "meadow_grass", "forest_floor", "autumn_floor",
		"glade_moss", "marsh", "dirt", "sand", "dune_sand", "clay", "stone", "rock", "ore",
		"path", "tilled_soil", "pond_bed", "plank", "log",
		"cobble", "cut_stone", "brick", "clay_tile", "thatch",
		"loam", "gravel", "peat", "grey_clay", "red_clay", "limestone", "granite", "sandstone",
		"salt", "sulfur", "coal", "iron_ore", "gemstone", "iron_mosaic",
		"brick_wall", "stone_wall", "thatch_roof", "wattle_wall", "dyed_plank", "yellow_tile",
		"felt", "dyed_felt",
		"red_plank", "red_felt", "red_tile", "blue_plank", "blue_felt", "blue_tile", "yellow_plank", "yellow_felt",
		"green_plank", "green_felt", "green_tile", "black_plank", "black_felt", "black_tile", "white_plank", "white_felt", "white_tile",
		"compost",
	}
	if !slices.Equal(w.Materials, want) {
		t.Fatalf("wrong opening material indices: %v", w.Materials)
	}
	for _, sp := range m.Vegetation.Species {
		for extra, parent := range map[c.BlockMaterialSlug]c.BlockMaterialSlug{"loam": "dirt", "peat": "dirt", "gravel": "sand", "grey_clay": "clay", "red_clay": "clay", "compost": "loam"} {
			if slices.Contains(sp.AllowedSoils, parent) != slices.Contains(sp.AllowedSoils, extra) {
				t.Fatalf("%s: %s should follow %s", sp.Slug, extra, parent)
			}
		}
	}
	// Exercise actual island yields and recipes on an exposed, reachable bed.
	cat := readWorldJSON[c.AssetManifest](t, "../../assets/runtime/manifest.json")
	m.Geology = nil
	m.Blocks = bt.Rules(16, 16, 16)
	m.Placement = c.PlacementBounds{Min: blockPos(1, 1, 1), Max: blockPos(14, 14, 14)}
	m.Vegetation.Founders = []c.PlantFounder{}
	m.Vegetation.SeedLots = []c.SeedLot{}
	makeState := func(t *testing.T, material int, held ...c.ItemStack) *State {
		actor := creatureAt("ent_000001", Cell{8, 3, 8}, held...)
		actor.AssetID, actor.Creature.Species = "creature.prototype", "creature.prototype"
		return liquidTestState(t, m, cat, func(x, y, z int) uint16 {
			if y == 0 {
				return bt.Bedrock
			}
			if x == 8 && z == 6 && y == 2 {
				return uint16(material)
			}
			if y <= 2 {
				return bt.Stone
			}
			return bt.Air
		}, nil, actor)
	}
	for i, slug := range want[26:] {
		t.Run(string(slug), func(t *testing.T) {
			idx := 26 + i
			place := slug != "iron_ore" && slug != "salt" && slug != "sulfur" && slug != "coal"
			if m.Blocks.Materials[idx].Placeable != place {
				t.Fatal("wrong placement policy")
			}
			j := slices.IndexFunc(m.Soil.Profiles, func(p c.SoilProfile) bool { return p.Material == slug })
			if j < 0 {
				t.Fatal("missing profile")
			}
			p := &m.Soil.Profiles[j]
			if p.MudEligible || p.CompostDose != 0 || (p.CapacityMm > 0) != (i < 5 || slug == "compost") {
				t.Fatalf("invalid field profile: %+v", p)
			}
			item := c.Slug("block." + slug)
			fills := []int64{0}
			if p.CapacityMm > 0 {
				fills = append(fills, 1000)
			}
			for _, fill := range fills {
				p.InitialFillPermille = fill
				s := makeState(t, idx)
				if p.CapacityMm > 0 {
					bed, ok := s.FieldAt(Cell{8, 2, 6})
					if !ok || !bed.HasSoil || bed.WaterML != p.CapacityMm*250*fill/1000 {
						t.Fatalf("expected %d permille saturation, got %+v", fill, bed)
					}
				}
				soilAction(t, s, digAction(8, 2, 6), stack(item, 1))
				if place {
					for range 2 {
						soilAction(t, s, buildAction(item, 8, 2, 6))
						if s.volume.At(8, 2, 6) != uint16(idx) {
							t.Fatal("placed wrong material")
						}
						soilAction(t, s, digAction(8, 2, 6), stack(item, 1))
					}
				}
			}
		})
	}
	s := makeState(t, int(bt.Stone), stack("block.cut_stone", 1), stack("block.ore", 1))
	soilAction(t, s, craftAction("recipe.sort_ore"), stack("block.cut_stone", 1), stack("block.iron_ore", 1))
	soilAction(t, s, craftAction("recipe.iron_mosaic"), stack("block.iron_mosaic", 1))
	soilAction(t, s, buildAction("block.iron_mosaic", 8, 3, 6))
	soilAction(t, s, digAction(8, 3, 6), stack("block.iron_mosaic", 1))
}

func TestW5IslandSeams(t *testing.T) {
	s := islandState(t)
	v := s.volume
	w, h, d := v.Size()
	counts := map[c.BlockMaterialSlug]int{}
	open := map[c.BlockMaterialSlug]int{}
	seen := map[Cell]bool{}
	thickness := map[int]bool{}
	for z := range d {
		for x := range w {
			for y := h - 1; y > 0; y-- {
				p := Cell{x, y, z}
				slug := s.material(p).Slug
				if slug == "loam" && s.material(Cell{x, y + 1, z}).Slug != "loam" {
					n := 1
					for s.material(Cell{x, y - n, z}).Slug == "loam" {
						n++
					}
					if s.material(Cell{x, y - n, z}).Slug == "gravel" {
						thickness[n] = true
					}
				}
				switch slug {
				case "salt", "sulfur", "iron_ore", "gemstone", "coal":
				default:
					continue
				}
				if seen[p] {
					continue
				}
				queue := []Cell{p}
				seen[p] = true
				exposed := false
				for i := 0; i < len(queue); i++ {
					a := queue[i]
					for _, f := range faces {
						b := Cell{a.X + f.X, a.Y + f.Y, a.Z + f.Z}
						if !v.Inside(b.X, b.Y, b.Z) {
							continue
						}
						neighbor := s.material(b).Slug
						if neighbor == "air" || neighbor == "water" {
							exposed = true
						}
						if neighbor == slug && !seen[b] {
							queue = append(queue, b)
							seen[b] = true
						}
					}
				}
				counts[slug] += len(queue)
				if exposed {
					open[slug]++
				}
			}
		}
	}
	t.Logf("mineral cells %v, exposed veins %v, loam thicknesses %v", counts, open, thickness)
	if len(thickness) < 2 {
		t.Error("loam thickness does not vary")
	}
	if open["iron_ore"] < 2 || open["coal"] < 2 {
		t.Error("need two separate exposed seams each of iron and coal")
	}
	if n := counts["gemstone"]; n == 0 || n >= min(counts["iron_ore"], counts["coal"], counts["salt"], counts["sulfur"]) {
		t.Error("gemstone must be present and rarer than every other mineral")
	}
}

// The digest comes from convertIsland before applyGeology. In z,x order,
// each column starts with the number of cells up through its highest liquid
// (zero if dry), then material and wet bytes from that liquid to bedrock.
// island-blocks.test.ts also compares every such cell to the live template.
func TestGeologyKeepsWaterBeds(t *testing.T) {
	m, opening := bt.Island(t)
	v, err := blocks.NewVolume(opening, m.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	w, h, d := v.Size()
	if h > 255 || len(opening.Materials) > 256 {
		t.Fatal("island exceeds one-byte column height or material index")
	}
	sum := sha256.New()
	column := make([]byte, 1+2*h)
	for z := range d {
		for x := range w {
			y := h - 1
			for y >= 0 && v.Category(v.At(x, y, z)) != c.BlockCategoryFluid {
				y--
			}
			column[0] = byte(y + 1)
			data := column[:1]
			for ; y >= 0; y-- {
				wet := byte(0)
				if v.Wet(x, y, z) {
					wet = 1
				}
				data = append(data, byte(v.At(x, y, z)), wet)
			}
			sum.Write(data)
		}
	}
	const template = "32c7bcf23a93ab7a4b15a0d81a391fab903f1cd04b11068b58a97c64b8a51e50"
	if got := fmt.Sprintf("%x", sum.Sum(nil)); got != template {
		t.Fatalf("liquid or bed changed: got %s, want template %s", got, template)
	}
}
