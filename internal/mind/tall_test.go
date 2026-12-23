package mind_test

import (
	"fmt"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

func repeat(n int, layer ...string) [][]string {
	var out [][]string
	for range n {
		out = append(out, layer)
	}
	return out
}

// pack is what a pack holds, in full stacks.
func pack(items ...contracts.ItemStack) []contracts.ItemStack {
	const limit = 32
	var out []contracts.ItemStack
	for _, i := range items {
		for ; i.Quantity > limit; i.Quantity -= limit {
			out = append(out, contracts.ItemStack{ItemType: i.ItemType, Quantity: limit})
		}
		out = append(out, i)
	}
	return out
}

// stands compares the world with its drawing: every block of it is there, and
// nothing stands in its rooms or round it, such as a pile it climbed on.
func (l *life) stands(t *testing.T) {
	t.Helper()
	b := l.mind.Inner.Project.Building
	if b.Site == nil {
		t.Fatal("it found no site")
	}
	want := map[contracts.BlockPos]string{}
	for y, layer := range b.Layers {
		for z, row := range layer {
			for x, mark := range row {
				if item := b.Blocks[string(mark)]; strings.HasPrefix(item, "block.") {
					want[contracts.BlockPos{X: b.Site.X + int64(x), Y: b.Site.Y + int64(y), Z: b.Site.Z + int64(z)}] = item
				}
			}
		}
	}
	missing, extra := 0, 0
	for at, item := range want {
		if l.blocks[at] != item {
			missing++
			t.Logf("missing %d,%d,%d", at.X-b.Site.X, at.Y-b.Site.Y, at.Z-b.Site.Z)
		}
	}
	for at, is := range l.blocks {
		if is != "block.air" && want[at] == "" && at.Y >= b.Site.Y {
			extra++
			t.Logf("%s at %d,%d,%d is not in the drawing", is, at.X-b.Site.X, at.Y-b.Site.Y, at.Z-b.Site.Z)
		}
	}
	if missing > 0 || extra > 0 || len(l.mind.Known.Scaffold) > 0 {
		t.Errorf("%d of %d blocks are missing, %d are too many, and it stands on a pile of %d", missing, len(want), extra, len(l.mind.Known.Scaffold))
	}
}

// It builds as high as it likes, on a pile of blocks that it takes away again,
// and sets doors, windows and lights where it drew them.
func TestItBuildsHigh(t *testing.T) {
	t.Parallel()
	house := [][]string{
		{"PPPDDP", "P....P", "P....P", "PT...P", "PPPPPP"},
		{"PPPDDP", "P....P", "W....P", "WT...P", "PPPPPP"},
		{"PPPDDP", "P....P", "W....P", "WT...P", "PPPPPP"},
		{"PPPDDP", "P....P", "W....P", "W....P", "PPPPPP"},
		{"PPPDDP", "P....P", "P....P", "P....P", "PPPPPP"},
		{"PPPDDP", "P....P", "P....P", "P....P", "PPPPPP"},
		{"PPPPPP", "P....P", "P....P", "P....P", "PPPPPP"},
		{"PPPPPP", "PPPPPP", "PPPPPP", "PPPPPP", "PPPPPP"},
	}
	tower := append(repeat(11, "PPP", "P.P", "PPP"), []string{"PPP", "PPP", "PPP"})
	for name, tc := range map[string]struct {
		blocks  map[string]string
		drawing [][]string
		carries []contracts.ItemStack
		things  map[string]contracts.QuarterTurns
	}{
		"a house": {map[string]string{"P": "block.plank", "D": "furniture.door", "W": "furniture.window", "T": "material.torch"}, house,
			pack(stack("block.plank", 150), stack("furniture.door", 1), stack("furniture.window", 1), stack("material.torch", 1)),
			map[string]contracts.QuarterTurns{"furniture.door": 0, "furniture.window": 1, "material.torch": 0}},
		"a tower": {map[string]string{"P": "block.plank"}, tower, pack(stack("block.plank", 120)), nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			said := ""
			s := script(t, tc.carries,
				func(mind.Question) mind.Answer {
					return mind.Answer{Inwards: mind.Inwards{Project: &mind.Change{Do: "start", Title: name, Why: "It wants one.", Blocks: tc.blocks, Drawing: tc.drawing}, Steps: []mind.Wish{{Do: mind.DoBuild}}}}
				},
				func(q mind.Question) mind.Answer {
					if heard(q, "build") {
						said = strings.Join(q.Scene.News, " ")
					}
					return goOn(q)
				})
			s.l.over = func() bool { return said != "" }
			s.l.run(t, 36000)
			t.Logf("after %.1f minutes, %d actions: %s", float64(s.l.mind.Tick)/600, len(s.l.ideas), said)
			if !strings.Contains(said, "stands as it was drawn") {
				t.Errorf("it heard: %s", said)
			}
			if s.l.mind.Inner.Project == nil || s.l.mind.Inner.Project.Building == nil {
				t.Fatal("there is no drawing")
			}
			s.l.stands(t)
			got := map[string]bool{}
			for _, e := range s.l.created {
				got[string(e.AssetID)] = true
			}
			for item := range tc.things {
				if !got[item] {
					t.Errorf("there is no %s: %v", item, got)
				}
			}
		})
	}
}

func TestADrawingOfThings(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		drawing [][]string
		why     string
	}{
		"a door too narrow":     {repeat(6, "PDP"), "2 by 1"},
		"a door under a lintel": {append(repeat(3, "PDDP"), []string{"PPPP"}), "6 high"},
		"a good one":            {append(repeat(6, "PDDP"), []string{"PPPP"}), ""},
		"turned":                {append(repeat(6, "P", "D", "D", "P"), []string{"P", "P", "P", "P"}), ""},
		"drawn once":            {[][]string{{"PDDP"}, {"P..P"}, {"P..P"}}, ""},
	} {
		news := ""
		s := script(t, pack(stack("block.plank", 40), stack("furniture.door", 1)),
			func(mind.Question) mind.Answer {
				return mind.Answer{Inwards: mind.Inwards{Project: &mind.Change{Do: "start", Title: name, Blocks: map[string]string{"P": "block.plank", "D": "furniture.door"}, Drawing: tc.drawing}}}
			},
			func(q mind.Question) mind.Answer { news = fmt.Sprint(q.Scene.News); return goOn(q) })
		s.l.over = func() bool { return news != "" }
		s.l.run(t, 3000)
		if tc.why == "" && strings.Contains(news, "high") || !strings.Contains(news, tc.why) {
			t.Errorf("%s: %s", name, news)
		}
	}
}
