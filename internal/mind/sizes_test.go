package mind

import (
	"math"
	"os"
	"testing"

	"symbios/generated/go/contracts"
)

// It feels how big a thing is when it carries one. What it feels is how big the
// thing is.
func TestItKnowsHowBigThingsAre(t *testing.T) {
	read := func(path string) []byte {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	m, err := contracts.Decode[contracts.WorldManifest](read("../../worlds/island/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	all, err := contracts.Decode[contracts.AssetManifest](read("../../assets/runtime/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	assets := map[contracts.Slug]contracts.AssetDefinition{}
	for _, a := range all.Assets {
		assets[a.AssetID] = a
	}
	for _, o := range m.Workshop.Objects {
		a := assets[o.AssetID]
		want := [3]int64{a.Footprint.Width, a.Footprint.Depth, int64(math.Ceil(a.BoundsMeters.Max.Y/m.Blocks.Volume.BlockMeters - 1e-9))}
		got, ok := sizes[string(o.ItemType)]
		if !ok {
			got = [3]int64{1, 1, 2}
		}
		if got != want && !(want[2] < got[2] && got[0] == want[0] && got[1] == want[1]) {
			t.Errorf("%s: it takes it for %v, and it is %v", o.ItemType, got, want)
		}
	}
}
