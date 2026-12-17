package contracts_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

func readFixture(t *testing.T, kind, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fixtureRoot, kind, name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestPlan5Surface pins the 3.0.0 contract surface for flowing water.
func TestPlan5Surface(t *testing.T) {
	t.Run("holds_back_water is gone", func(t *testing.T) {
		if slices.Contains(strs(contracts.ActionReasonCodeValues), "holds_back_water") {
			t.Error("ActionReasonCodeValues still has holds_back_water")
		}
	})
	t.Run("flow event keeps body", func(t *testing.T) {
		ev, err := contracts.Decode[contracts.WorldEvent](readFixture(t, "valid", "WorldEvent/blocks-changed-flow.json"))
		if err != nil {
			t.Fatal(err)
		}
		bc := ev.Payload.BlocksChangedEvent
		if bc == nil || len(bc.Changes) == 0 {
			t.Fatal("no blocks_changed changes")
		}
		withBody := 0
		for _, c := range bc.Changes {
			if c.Body != nil {
				withBody++
			}
		}
		if withBody == 0 {
			t.Error("no change kept its body")
		}
		if len(bc.Water.Bodies) == 0 || len(bc.Water.Bodies[0].Pending) == 0 {
			t.Error("the body replacement lost its pending list")
		}
	})
	t.Run("malformed body id rejected", func(t *testing.T) {
		if _, err := contracts.Decode[contracts.WorldEvent](readFixture(t, "invalid", "WorldEvent/blocks-changed-bad-body.json")); err == nil {
			t.Error("accepted")
		}
	})
	t.Run("65 pending rejected, 64 accepted", func(t *testing.T) {
		mk := func(n int) []byte {
			p := make([]string, n)
			for i := range p {
				p[i] = `{"x":1,"y":2,"z":3}`
			}
			return []byte(`{"id":"wb_a","kind":"pool","anchor":{"x":0,"y":0,"z":0},"levelMm":0,"volumeLiters":1,"falls":[],"pending":[` + strings.Join(p, ",") + `]}`)
		}
		if _, err := contracts.Decode[contracts.WaterBody](mk(64)); err != nil {
			t.Errorf("64 pending: %v", err)
		}
		if _, err := contracts.Decode[contracts.WaterBody](mk(65)); err == nil {
			t.Error("65 pending accepted")
		}
		if _, err := contracts.Decode[contracts.WaterBody](readFixture(t, "invalid", "BlockWorld/pending-empty.json")); err == nil {
			t.Error("empty pending accepted")
		}
	})
	t.Run("observation water", func(t *testing.T) {
		raw := readFixture(t, "valid", "Observation/"+firstFixture(t, "valid", "Observation"))
		if _, err := contracts.Decode[contracts.Observation](raw); err != nil {
			t.Fatal(err)
		}
		// The fixture's list may be empty or hold bodies: drop it whole.
		without := regexp.MustCompile(`(?s)"water":\s*\[.*?\],`).ReplaceAllString(string(raw), "")
		if without == string(raw) {
			t.Fatal("fixture has no water list")
		}
		if _, err := contracts.Decode[contracts.Observation]([]byte(without)); err == nil {
			t.Error("Observation without water accepted")
		}
		if _, err := contracts.Decode[contracts.Observation](readFixture(t, "invalid", "Observation/too-many-water.json")); err == nil {
			t.Error("9 water entries accepted")
		}
	})
	t.Run("island liquid", func(t *testing.T) {
		m := readIslandManifest(t)
		var found bool
		for _, mat := range m.Blocks.Materials {
			if mat.Category != contracts.BlockCategoryFluid {
				if mat.Liquid != nil {
					t.Errorf("%s has liquid", mat.Slug)
				}
				continue
			}
			found = true
			want := contracts.LiquidRules{MinDepthMm: 125, SpillHeadMm: 125, LipLitersPerTick: 125, StepTicks: 5, Wets: true}
			if mat.Liquid == nil || *mat.Liquid != want {
				t.Errorf("%s liquid = %+v, want %+v", mat.Slug, mat.Liquid, want)
			}
		}
		if !found {
			t.Error("no fluid material")
		}
		if _, err := contracts.Decode[contracts.WorldManifest](readFixture(t, "invalid", "WorldManifest/liquid-step-zero.json")); err == nil {
			t.Error("stepTicks 0 accepted")
		}
	})
}

func firstFixture(t *testing.T, kind, dir string) string {
	t.Helper()
	es, err := os.ReadDir(filepath.Join(fixtureRoot, kind, dir))
	if err != nil || len(es) == 0 {
		t.Fatal(err)
	}
	return es[0].Name()
}
