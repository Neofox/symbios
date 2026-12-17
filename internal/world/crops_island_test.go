package world

import (
	"math"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestIslandCrops(t *testing.T) {
	s := islandState(t)
	m := s.bundle.manifest
	for i, slug := range []c.Slug{"flora.carrot", "flora.berry", "flora.oak", "flora.shrub", "flora.pine", "flora.birch", "flora.round", "flora.maple", "flora.apple"} {
		if i >= len(m.Vegetation.Species) || m.Vegetation.Species[i].Slug != slug {
			t.Fatalf("lost %s at species index %d", slug, i)
		}
	}
	nav := blockNav(t, s)
	spawn, ok := s.feetOf(s.Entity("ent_000001"))
	if !ok {
		t.Fatal("missing spawn")
	}
	var mushrooms []c.PlantKey
	for _, crop := range []struct {
		name          string
		gather, clear c.Slug
		props         int
	}{
		{"flax", "seed.flax", "material.flax_fibre", 12},
		{"wheat", "seed.wheat", "material.wheat", 12},
		{"herb", "material.herb", "", 12},
		{"mushroom", "material.mushroom", "", 11},
	} {
		t.Run(crop.name, func(t *testing.T) {
			slug := c.Slug("flora." + crop.name)
			sp := s.bundle.species[slug]
			if sp == nil || !slices.Equal(sp.AllowedSoils, m.Vegetation.Species[0].AllowedSoils) || len(sp.AllowedSoils) != 14 {
				t.Fatalf("missing %s with the island soil list", slug)
			}
			var patch []c.StaticProp
			for i, prop := range s.bundle.props {
				kind := s.bundle.sceneryKind(i)
				if kind.Kind != c.Slug("scenery."+crop.name) {
					continue
				}
				p, ok := s.plant(c.PlantKey(prop.ID))
				if !ok || p.Species != slug || p.Stage != "fruiting" || p.quantity(crop.gather) == 0 || crop.clear != "" && p.quantity(crop.clear) == 0 {
					t.Fatalf("missing fruiting stock for %s", prop.ID)
				}
				b := cellOf(p.Support)
				if nav.Route(spawn, Cell{b.X, b.Y + 1, b.Z}) == nil {
					t.Fatalf("%s at %v unreachable from spawn", p.ID, b)
				}
				switch crop.name {
				case "flax", "wheat", "herb":
					// The plots are loam knolls.
					if s.material(b).Slug != "loam" {
						t.Errorf("%s needs a plot", prop.ID)
					}
				case "mushroom":
					mushrooms = append(mushrooms, p.ID)
				}
				patch = append(patch, prop)
			}
			// Each plot or glade holds a patch: every plant has a neighbour of
			// its kind within six metres.
			if len(patch) != crop.props {
				t.Fatalf("%d %s props, want %d", len(patch), slug, crop.props)
			}
			for _, prop := range patch {
				if !slices.ContainsFunc(patch, func(o c.StaticProp) bool {
					return o.ID != prop.ID && math.Hypot(o.X-prop.X, o.Z-prop.Z) <= 6
				}) {
					t.Fatal("a lone opening plant", prop)
				}
			}
			// Stand on one corner, build on another so the refusal cannot
			// come from the creature's own body. Harvest without moving.
			trial := s.Clone()
			id := patch[0].ID
			_, box := propOf(t, trial, id)
			placeCreature(t, trial, "ent_000001", box.min)
			carrying(stack("block.cobble", 1))(t, trial)
			seen := observedScenery(t, mustObserve(t, trial, "ent_000001"), id)
			if !seen.Gatherable || seen.Clearable != (crop.clear != "") {
				t.Fatalf("wrong harvest options inside patch: %+v", seen)
			}
			build := buildAction("block.cobble", int64(box.max.X), int64(box.min.Y), int64(box.max.Z))
			requireOutcome(t, trial.SubmitAction(workCommand(trial, "cmd_cropbuild", build), &StepOutput{}), "rejected", "placement_blocked")
			requireOutcome(t, runAction(t, trial, workCommand(trial, "cmd_croppick", pickProduct(id, crop.gather))), "completed", "")
			if crop.clear != "" {
				requireOutcome(t, runAction(t, trial, workCommand(trial, "cmd_cropclear", clearAction(id))), "completed", "")
				requireOutcome(t, trial.SubmitAction(workCommand(trial, "cmd_croprebuild", build), &StepOutput{}), "accepted", "")
			}
		})
	}
	if len(mushrooms) > 0 {
		checkMushroomNoon(t, s, mushrooms)
	}
}

// checkMushroomNoon: each mushroom stands under at least one mature crown at
// the first noon. The island's fungi need no light (lightIndependent), so the
// light under the crowns is logged, not bounded.
func checkMushroomNoon(t *testing.T, s *State, mushrooms []c.PlantKey) {
	if !s.bundle.species["flora.mushroom"].LightIndependent {
		t.Fatal("the island's mushroom needs light")
	}
	step := scheduledSteps(t, s, productionTestSystems()...)
	for s.Tick < 108000 {
		step()
	}
	if s.TimeOfDay() != 0.5 {
		t.Fatalf("first noon moved: %v", s.TimeOfDay())
	}
	for _, id := range mushrooms {
		p, ok := s.plant(id)
		if !ok || p.Stage != "fruiting" {
			t.Fatalf("lost %s before noon", id)
		}
		b := cellOf(p.Support)
		h := int(s.bundle.species[p.Species].stages[p.Stage].Height)
		// LabCrowns deduplicates species, but two trees of one species
		// can both intercept the same light.
		var crowns []c.PlantKey
		for _, tree := range s.plants.Records {
			st := s.bundle.species[tree.Species].stages[tree.Stage]
			at := cellOf(tree.Support)
			dx, dz, r := at.X-b.X, at.Z-b.Z, int(st.CanopyRadius)
			if tree.Stage == "withered" || st.ShadePermille == 0 || at.Y+int(st.Height) <= b.Y+h || dx*dx+dz*dz > r*r {
				continue
			}
			_, col := s.fieldColumn(at.X, at.Z)
			if len(col) > 0 && col[len(col)-1].bed == at {
				crowns = append(crowns, tree.ID)
				if tree.Stage != "mature" && tree.Stage != "fruiting" {
					t.Errorf("immature shade over %s from %s", id, tree.ID)
				}
			}
		}
		light := s.plantLight(b, h, id)
		t.Logf("%s on %v: crowns %v, noon light %d", id, b, crowns, light)
		if len(crowns) == 0 {
			t.Errorf("no crown over the mushroom at %v", b)
		}
	}
}
