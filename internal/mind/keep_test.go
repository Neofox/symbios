package mind_test

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/runtime"
)

// It sets its chest down, puts things in, knows what is in it from afar, and
// takes them out again.
func TestItKeepsThingsInAChest(t *testing.T) {
	t.Parallel()
	near, far, last := "", "", mind.Question{}
	s := script(t, []contracts.ItemStack{stack("furniture.chest", 1), stack("block.gemstone", 9), stack("block.sandstone", 5)},
		steps(mind.Wish{Do: mind.DoPutIn, Items: []string{"block.gemstone", "sandstones"}, Count: 4}, mind.Wish{Do: mind.DoExplore, Count: 1}),
		func(q mind.Question) mind.Answer {
			near = strings.Join(append(q.Scene.Sees, q.Scene.Remembers...), "\n")
			return steps(mind.Wish{Do: mind.DoExplore, What: "north", Count: 2}, mind.Wish{Do: mind.DoExplore, What: "north", Count: 1})(q)
		},
		func(q mind.Question) mind.Answer {
			far = strings.Join(q.Scene.Remembers, "\n")
			return steps(mind.Wish{Do: mind.DoTakeOut, What: "chest", Items: []string{"block.gemstone"}}, mind.Wish{Do: mind.DoExplore, Count: 1})(q)
		},
		func(q mind.Question) mind.Answer { last = q; return goOn(q) })
	s.l.over = func() bool { return s.n >= 4 }
	s.l.run(t, 20_000)
	if s.l.came["put_in completed"] != 2 || s.l.came["take_out completed"] != 1 {
		t.Fatalf("%s: %v", verbs(s.l), s.l.came)
	}
	if !strings.Contains(near+far, "chest") || !strings.Contains(far, "4 block.sandstone") && !strings.Contains(far, "4 block.gemstone") {
		t.Errorf("from close by it was told\n%s\nand from afar\n%s", near, far)
	}
	if carries(last.Scene, "block.gemstone") != 9 || carries(last.Scene, "block.sandstone") != 1 {
		t.Errorf("in its pack is %v", last.Scene.Holds)
	}
}

// What is in its chest its hands find when they need it.
func TestItsHandsLookIntoTheChest(t *testing.T) {
	t.Parallel()
	s := script(t, []contracts.ItemStack{stack("furniture.chest", 1), stack("block.gemstone", 7)},
		steps(mind.Wish{Do: mind.DoPutIn, What: "gemstone"}, mind.Wish{Do: mind.DoExplore, What: "south", Count: 2}),
		steps(mind.Wish{Do: mind.DoGet, What: "block.gemstone", Count: 3}, mind.Wish{Do: mind.DoExplore, Count: 1}))
	s.l.over = func() bool { return s.n >= 3 }
	s.l.run(t, 20_000)
	if s.l.came["put_in completed"] != 1 || s.l.came["take_out completed"] != 1 || has(s.l, "block.gemstone") != 3 {
		t.Errorf("%s: %v, and it holds %d", verbs(s.l), s.l.came, has(s.l, "block.gemstone"))
	}
}

// Food goes in and comes out like anything else, and nothing says that it is food.
func TestFoodInAChest(t *testing.T) {
	t.Parallel()
	sees := ""
	s := script(t, []contracts.ItemStack{stack("furniture.chest", 1), stack("food.jam", 6)},
		steps(mind.Wish{Do: mind.DoPutIn, Items: []string{"jam"}, Count: 4}, mind.Wish{Do: mind.DoWatch, What: "chest", Count: 1}),
		func(q mind.Question) mind.Answer {
			sees = strings.Join(q.Scene.Sees, "\n")
			return steps(mind.Wish{Do: mind.DoTakeOut, Items: []string{"material.jam"}}, mind.Wish{Do: mind.DoExplore, Count: 1})(q)
		}, goOn)
	s.l.over = func() bool { return s.n >= 3 }
	s.l.run(t, 9000)
	if s.l.came["put_in completed"] != 1 || s.l.came["take_out completed"] != 1 || !strings.Contains(sees, "4 material.jam") || strings.Contains(sees, "food") {
		t.Errorf("%s: %v\n%s", verbs(s.l), s.l.came, sees)
	}
}

// Without a chest and without knowing how to make one it says so, and a full
// pack is something it is told of.
func TestAFullPack(t *testing.T) {
	t.Parallel()
	var all []contracts.ItemStack
	for _, i := range []string{"block.sand", "block.dirt", "block.loam", "block.peat", "block.gravel", "block.granite", "block.sandstone", "block.salt", "block.coal", "block.sulfur", "block.gemstone", "block.red_clay", "block.grey_clay", "material.bark", "food.nut"} {
		all = append(all, stack(i, 1))
	}
	itch, news := "", ""
	s := script(t, all, func(q mind.Question) mind.Answer {
		itch = strings.Join(q.Scene.Itches, "\n")
		return steps(mind.Wish{Do: mind.DoPutIn, Items: []string{"block.sand"}}, mind.Wish{Do: mind.DoTakeOut, Items: []string{"block.sand"}}, mind.Wish{Do: mind.DoPutIn})(q)
	}, func(q mind.Question) mind.Answer { news = strings.Join(q.Scene.News, "\n"); return goOn(q) })
	s.l.over = func() bool { return news != "" }
	s.l.run(t, 6000)
	if !strings.Contains(itch, "of 16 places taken") || !strings.Contains(itch, "nothing to keep things in") {
		t.Errorf("its fingers itch: %s", itch)
	}
	if !strings.Contains(news, "it has no chest, and does not know yet how to make one") || !strings.Contains(news, "you did not say what") {
		t.Errorf("it heard: %s", news)
	}
}

// strewn is the island on which something new turns up every minute.
var strewn = sync.OnceValues(func() (runtime.WorldData, error) {
	return relaid(func(m *contracts.WorldManifest) {
		f := *m.Finds
		f.EveryMillis, f.Most = 60_000, 60
		f.Kinds = slices.Clone(f.Kinds)
		for i := range f.Kinds { // anywhere on the ground, and a bottle oftener
			f.Kinds[i].ByTheSea = nil
			f.Kinds[i].Where = []contracts.BlockMaterialSlug{"grass", "meadow_grass", "forest_floor", "autumn_floor", "sand", "dune_sand", "path", "glade_moss"}
			if f.Kinds[i].ItemType == "curio.bottle" {
				f.Kinds[i].Weight = 60
			}
		}
		m.Finds = &f
	})
})

// relaid is the island with something changed in its rules.
func relaid(change func(*contracts.WorldManifest)) (runtime.WorldData, error) {
	data, err := installed()
	if err != nil {
		return data, err
	}
	r, err := runtime.New(runtime.Config{Now: func() time.Time { return time.Unix(0, 0) }}, data, runtime.ProductionSystems(), runtime.NewMemoryEventLog())
	if err != nil {
		return data, err
	}
	start, err := r.BlockWorld(nil)
	if err != nil {
		return data, err
	}
	start.Epoch, start.EventCursor = nil, 0
	change(&data.Manifest)
	return runtime.NewLabWorld(data.Manifest, data.Entities, start, "../../assets/runtime")
}

// By itself it takes along what lies about, and reads the letter in a bottle
// before it does.
func TestItFindsWhatLiesAbout(t *testing.T) {
	t.Parallel()
	found, letters := 0, 0
	for _, seed := range []uint64{3, 5, 8} {
		l := newLife(t, mind.Birth{Seed: seed}, true, nil)
		l.where = strewn
		l.run(t, 60_000)
		for _, m := range l.mind.Known.Moments {
			if m.Verb == "bottle" {
				letters++
			}
		}
		found += l.came["pick_up completed"]
		if n := l.came["pick_up completed"]; n > 40 {
			t.Errorf("creature %d picks up all day: %d times", seed, n)
		}
	}
	t.Logf("three creatures picked up %d things in an hour and a half each, and read %d letters", found, letters)
	if found < 6 || letters == 0 {
		t.Errorf("they found %d things and %d letters", found, letters)
	}
}

// It writes a book page by page, and is told where it was.
func TestItWritesABook(t *testing.T) {
	t.Parallel()
	page := func(title, words string) func(mind.Question) mind.Answer {
		return func(q mind.Question) mind.Answer {
			return mind.Answer{Inwards: mind.Inwards{Steps: []mind.Wish{{Do: mind.DoWrite, What: "book"}, {Do: mind.DoExplore, Count: 1}}, Work: &mind.Piece{Title: title, Words: words}}}
		}
	}
	news, works := "", ""
	s := script(t, []contracts.ItemStack{stack("furniture.book", 1), stack("furniture.sign", 1)}, page("Smoke", "It began with a curl of smoke."), page("", "Then it rained."),
		steps(mind.Wish{Do: mind.DoLook, What: "book"}, mind.Wish{Do: mind.DoExplore, Count: 1}),
		func(q mind.Question) mind.Answer {
			news, works = strings.Join(q.Scene.News, "\n"), strings.Join(q.Scene.Works, "\n")
			return goOn(q)
		})
	s.l.over = func() bool { return s.n >= 4 }
	s.l.run(t, 20_000)
	if s.l.came["inscribe completed"] != 2 || !strings.Contains(news, `Page 1 of 2 in the book: "It began with a curl of smoke."`) || !strings.Contains(news, `Page 2 of 2`) || !strings.Contains(works, "wrote a page in a book") {
		t.Errorf("%s: %v\nit heard: %s\nits works: %s", verbs(s.l), s.l.came, news, works)
	}
}

// It plays the drum when it has one, and paints a flag as it does an easel.
func TestItDrumsAndPaintsAFlag(t *testing.T) {
	t.Parallel()
	s := script(t, []contracts.ItemStack{stack("tool.drum", 1), stack("furniture.flag", 1)}, func(q mind.Question) mind.Answer {
		return mind.Answer{Inwards: mind.Inwards{Steps: []mind.Wish{{Do: mind.DoPlay}, {Do: mind.DoPaint, What: "flag"}, {Do: mind.DoExplore, Count: 1}}, Tune: &mind.Melody{Beat: 100, Notes: []string{"C4:2", "C4:2", "G4:4"}},
			Work: &mind.Piece{Title: "The sun", Words: "A sun.", Picture: []string{"..y..", ".yyy.", "..y.."}}}}
	}, goOn)
	s.draws = func(mind.Question) mind.Answer {
		return mind.Answer{Inwards: mind.Inwards{Work: &mind.Piece{Picture: []string{"..y..", ".yyy.", "..y.."}}}}
	}
	s.l.over = func() bool { return s.n >= 2 }
	s.l.run(t, 9000)
	if s.l.came["play completed"] != 1 || s.l.came["inscribe completed"] != 1 {
		t.Errorf("%s: %v", verbs(s.l), s.l.came)
	}
}

// It makes a chest with a pack in which nothing has room any more: it lays a
// block aside for the rope, and it brings enough planks together to find out
// what a chest is made of. Then it sets the chest down.
func TestItMakesAChestWithAFullPack(t *testing.T) {
	t.Parallel()
	all := []contracts.ItemStack{stack("block.log", 5), stack("material.reed", 9), stack("block.sand", 1), stack("block.gravel", 2), stack("block.dirt", 1), stack("block.loam", 1)}
	for _, i := range []string{"block.peat", "block.granite", "block.sandstone", "block.salt", "block.coal", "block.sulfur", "block.gemstone", "block.red_clay", "block.grey_clay", "material.bark"} {
		all = append(all, stack(i, 9))
	}
	var news []string
	s := script(t, all,
		steps(mind.Wish{Do: mind.DoTry, Items: []string{"block.log"}}, mind.Wish{Do: mind.DoTry, Items: []string{"material.reed"}}),
		steps(mind.Wish{Do: mind.DoTry, Items: []string{"block.plank", "material.rope"}}, mind.Wish{Do: mind.DoTry, Items: []string{"material.rope", "block.plank"}}, mind.Wish{Do: mind.DoPutIn, Items: []string{"block.gemstone"}}, mind.Wish{Do: mind.DoExplore, Count: 1}),
		func(q mind.Question) mind.Answer { news = append(news, q.Scene.News...); return goOn(q) })
	s.l.over = func() bool { return s.n >= 4 }
	s.l.run(t, 20_000)
	if s.l.came["put_in completed"] != 1 || has(s.l, "block.gemstone") != 0 {
		t.Errorf("%s: %v\n%s", verbs(s.l), s.l.came, strings.Join(news, "\n"))
	}
}

// With a full pack its own will does not ask for the same thing over and over:
// neither for more of what it has a full pile of, nor for practice.
func TestAFullPackDoesNotSetItSpinning(t *testing.T) {
	t.Parallel()
	piles := []contracts.ItemStack{stack("block.log", 5), stack("block.plank", 32)}
	for _, i := range []string{"material.bark", "material.charcoal", "material.cloth", "material.daub", "material.dye", "material.dye_black", "material.dye_blue", "material.dye_green", "material.dye_red", "material.dye_white", "material.dye_yellow", "material.flax_fibre", "material.flour", "material.glass"} {
		piles = append(piles, stack(i, 9))
	}
	tools := []contracts.ItemStack{stack("tool.knife", 1), stack("tool.rod", 1)}
	for _, i := range []string{"material.bark", "material.charcoal", "material.flour", "material.glass", "material.glue", "material.herb", "material.iron_ingot", "material.mortar", "material.reed", "material.rope", "material.sap", "material.thread", "material.wheat", "material.wool"} {
		tools = append(tools, stack(i, 9))
	}
	for _, carries := range [][]contracts.ItemStack{piles, tools} {
		slices.SortFunc(carries, func(a, b contracts.ItemStack) int { return strings.Compare(string(a.ItemType), string(b.ItemType)) })
		for _, seed := range []uint64{3, 5} {
			l := newLife(t, mind.Birth{Seed: seed}, true, nil)
			l.carries = carries
			l.mind.Known.Skills["recipe.thatch"] = &mind.Skill{Recipe: "recipe.thatch", Makes: "block.thatch", Needs: []mind.Need{{Item: "material.reed", Count: 2}}, Worked: 2, Last: -100_000}
			l.run(t, 6000)
			if n := l.came["craft rejected inventory_full"]; n > 12 {
				t.Errorf("in ten minutes it asked %d times for something that has no room: %v", n, l.came)
			}
		}
	}
}

// To dig a block of dirt it does not lay down its gemstones, which it would
// never dig up again.
func TestItKeepsWhatIsRare(t *testing.T) {
	t.Parallel()
	all := []contracts.ItemStack{stack("block.gemstone", 1), stack("block.coal", 2), stack("block.loam", 3)}
	for _, i := range []string{"material.sap", "block.peat", "block.gravel", "block.granite", "block.sandstone", "block.salt", "block.sulfur", "block.red_clay", "block.grey_clay", "material.bark", "food.nut", "material.wool", "material.reed"} {
		all = append(all, stack(i, 9))
	}
	s := script(t, all, steps(mind.Wish{Do: mind.DoDig, What: "meadow_grass", Count: 1}, mind.Wish{Do: mind.DoDig, What: "grass", Count: 1}, mind.Wish{Do: mind.DoExplore, Count: 1}))
	s.l.over = func() bool { return s.n >= 2 }
	s.l.run(t, 9000)
	if has(s.l, "block.gemstone") != 1 || has(s.l, "block.coal") != 2 || s.l.came["dig completed"] == 0 {
		t.Errorf("%s: %v, and %d gemstones and %d coal are left", verbs(s.l), s.l.came, has(s.l, "block.gemstone"), has(s.l, "block.coal"))
	}
}
