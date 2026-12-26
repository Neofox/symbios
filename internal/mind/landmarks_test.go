package mind_test

import (
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

func replayVisit(t *testing.T, l *life) {
	t.Helper()
	twin := mind.New()
	for _, input := range l.inputs {
		if _, err := twin.Take(input); err != nil {
			t.Fatal(err)
		}
	}
	if save(t, twin) != save(t, l.mind) {
		t.Error("replaying the visit changed the mind")
	}
}

// A full pack need not cost it the comb or the tree. It makes room for
// what it can see, and then finds another piece by what it has learned.
// The runtime tells it food.honeycomb is material.honeycomb, as it has
// to find out for itself what it can eat.
func TestHoneyFromTheHive(t *testing.T) {
	t.Parallel()
	var full []contracts.ItemStack
	for _, item := range []string{"block.dirt", "material.bark", "material.charcoal", "material.daub", "material.dye", "material.dye_black", "material.dye_blue", "material.dye_green", "material.dye_red", "material.dye_white", "material.dye_yellow", "material.flax_fibre", "material.flour", "material.glass", "material.scraps", "tool.axe"} {
		full = append(full, stack(item, 1))
	}
	s := script(t, full, func(q mind.Question) mind.Answer {
		id := mark(q.Scene.Sees, "beehive tree", "material.honeycomb")
		if id == "" {
			t.Fatal("could not see the honeycomb")
		}
		return steps(mind.Wish{Do: mind.DoGet, What: id, Items: []string{"material.honeycomb"}}, mind.Wish{Do: mind.DoGet, What: "material.honeycomb"})(q)
	}, goOn)
	s.l.where = placed(installed, &contracts.Vec3{X: 78.25, Y: 4.5, Z: 42.25}, nil)
	s.l.over = func() bool { return s.n >= 2 }
	s.l.run(t, 8000)
	if n := has(s.l, "material.honeycomb"); n != 2 || did(s.l, mind.Gather, "scenery.beehive_tree") != 2 || s.l.came["clear completed"] != 0 || s.l.came["build_block completed"] != 1 {
		t.Fatalf("took %d pieces, actions %v", n, s.l.came)
	}
	replayVisit(t, s.l)
}

func TestSalvageTheWreck(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		from contracts.Vec3
		walk bool
	}{
		{"by its bow", contracts.Vec3{X: -0.75, Y: 1.5, Z: 92.25}, false},
		{"up the beach", contracts.Vec3{X: 1.75, Y: 0.5, Z: 92.25}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := script(t, nil, func(q mind.Question) mind.Answer {
				markAt := mark(q.Scene.Sees, "shipwreck")
				if markAt == "" {
					t.Fatal("could not see the wreck")
				}
				if carries(q.Scene, "curio.sea_chest") == 1 && !tc.walk {
					// Sometimes its own curiosity gets there before the first thought.
					return steps(mind.Wish{Do: mind.DoLook, What: markAt})(q)
				}
				if sees := mark(q.Scene.Sees, "shipwreck", "curio.sea_chest") != ""; sees == tc.walk {
					t.Errorf("can see the chest before walking: %v", sees)
				}
				return steps(mind.Wish{Do: mind.DoGet, What: markAt})(q)
			}, func(q mind.Question) mind.Answer {
				id := mark(q.Scene.Sees, "shipwreck", "dismantled")
				if id == "" || mark(q.Scene.Sees, "shipwreck", "curio.sea_chest") != "" || carries(q.Scene, "curio.sea_chest") != 1 {
					t.Fatal("did not empty the wreck before taking it apart")
				}
				return steps(mind.Wish{Do: mind.DoFell, What: id})(q)
			}, func(q mind.Question) mind.Answer {
				if mark(q.Scene.Sees, "shipwreck") != "" || !strings.Contains(strings.Join(q.Scene.From, " "), "shipwreck (dismantled)") {
					t.Error("did not remember how it got the planks")
				}
				return goOn(q)
			})
			s.l.where = placed(installed, &tc.from, nil)
			s.l.over = func() bool { return s.n >= 3 }
			s.l.run(t, 12000)
			if has(s.l, "block.plank") != 6 || has(s.l, "material.rope") != 2 || has(s.l, "material.iron_ingot") != 1 || did(s.l, mind.Dismantle, "scenery.shipwreck") != 1 {
				t.Fatalf("missing wreck salvage, actions %v", s.l.came)
			}
			if (s.l.came["move_to completed"] > 0) != tc.walk || s.l.came["move_to failed path_not_found"] != 0 {
				t.Errorf("wrong approach to wreck, actions %v", s.l.came)
			}
			replayVisit(t, s.l)
		})
	}
}

// A deliberate salvage can return several types of item at once. Until
// the world refuses for lack of space it cannot know how much room it needs.
func TestSalvageNeedsSeveralPlaces(t *testing.T) {
	t.Parallel()
	// Twelve things worth keeping and up to three loose blocks.
	// Taking the chest leaves zero to three slots. The wreck needs three.
	var pack []contracts.ItemStack
	for _, item := range []string{"block.dirt", "block.sand", "block.gravel", "material.daub", "material.dye", "material.dye_black", "material.dye_blue", "material.dye_green", "material.dye_red", "material.dye_white", "material.dye_yellow", "material.flax_fibre", "material.glass", "material.scraps", "block.gemstone"} {
		pack = append(pack, stack(item, 1))
	}
	for free, name := range []string{"full", "one place free", "two places free", "enough room"} {
		t.Run(name, func(t *testing.T) {
			s := script(t, slices.Clone(pack[free:]), func(q mind.Question) mind.Answer {
				id := mark(q.Scene.Sees, "shipwreck")
				if id == "" {
					t.Fatal("could not find the wreck")
				}
				if carries(q.Scene, "curio.sea_chest") == 0 {
					return steps(mind.Wish{Do: mind.DoGet, What: id}, mind.Wish{Do: mind.DoFell, What: id})(q)
				}
				return steps(mind.Wish{Do: mind.DoFell, What: id})(q)
			}, goOn)
			s.l.where = placed(installed, &contracts.Vec3{X: -0.75, Y: 1.5, Z: 92.25}, nil)
			s.l.over = func() bool { return s.n >= 2 }
			s.l.run(t, 8000)
			if s.l.came["clear completed"] != 1 || s.l.came["build_block completed"] != 3-free || s.l.came["clear rejected inventory_full"] != min(1, 3-free) || has(s.l, "block.gemstone") != 1 || has(s.l, "curio.sea_chest") != 1 || has(s.l, "block.plank") != 6 {
				t.Fatalf("did not make room for salvage, actions %v", s.l.came)
			}
			replayVisit(t, s.l)
		})
	}
}
