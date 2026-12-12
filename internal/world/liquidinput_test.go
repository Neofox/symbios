package world

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"math"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func TestLiquidInputRateBounds(t *testing.T) {
	s := rainBasin(t)
	// At eight columns the offer is twice the rate in litres. This
	// offer fills the largest exact mL ledger in whole litres.
	in := LiquidInput{ID: "a", Material: "water", Area: ColumnArea{16, 14, 19, 15}, MmPerStep: 4_503_599_627_370}
	if err := s.SetLiquidInputs([]LiquidInput{in}); err != nil {
		t.Fatal(err)
	}
	before := hash(t, s)
	cp := checkpointFields(t, s)
	for _, rate := range []int64{in.MmPerStep + 1, math.MaxInt64} {
		bad := in
		bad.ID, bad.MmPerStep = "b", rate
		list := []LiquidInput{in, bad}
		if err := s.SetLiquidInputs(list); err == nil || hash(t, s) != before {
			t.Errorf("rate %d was not refused atomically", rate)
		}
		raw, err := json.Marshal(list)
		if err != nil {
			t.Fatal(err)
		}
		cp["inputs"] = raw
		if err := restoreFields(t, cp, s.bundle); err == nil {
			t.Errorf("restored unsafe rate %d", rate)
		}
	}
}

func TestLiquidInputBodyLevelLimit(t *testing.T) {
	// One sealed column with a 1,000 mm floor starts at 100 L. Both
	// sources offer 4,000 L. Only 7,650 L fit before the 32 m ceiling.
	s := liquidWorld(t, basinCells(map[Cell]uint16{{2, 2, 2}: bt.Water, {2, 3, 2}: bt.Stone}),
		[]contracts.WaterBody{pool("wb_pool", Cell{2, 2, 2}, nil, []int32{0, 0, 1}, 1400)})
	in := LiquidInput{ID: "a", Material: "water", Area: ColumnArea{2, 2, 2, 2}, MmPerStep: 16_000}
	second := in
	second.ID = "b"
	if err := s.SetLiquidInputs([]LiquidInput{second, in}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		stepToWater(t, s)
		if got := s.LiquidLedger("water").InputIn; got != 7650 {
			t.Fatalf("credited %d L at the level ceiling", got)
		}
		requirePool(t, s, "wb_pool", 7750, 32000, map[int]int32{2: 1})
		s = requireRestores(t, s, "sealed column")
	}
}

func TestLiquidInputBodyVolumeLimit(t *testing.T) {
	// Exercise admission in isolation with a layer wide enough to hit
	// the volume bound before the level bound, without allocating its cells.
	s := workWorld(t)
	in := LiquidInput{ID: "a", Material: "water", Area: ColumnArea{8, 10, 8, 10}, MmPerStep: 12}
	if err := s.SetLiquidInputs([]LiquidInput{in}); err != nil {
		t.Fatal(err)
	}
	b := mustSlot(t, s, "wb_test")
	s.liquids.index.ownedBody(b).layers[2] = 150_000_000
	tick := s.newLiquidTick(liquidLimits{})
	tick.load()
	tick.liters[b-1] = 1<<40 - 1
	tick.addInputs(s.bundle.liquidSpecs[0], &s.liquids.runs[0])
	if tick.liters[b-1] != 1<<40 || s.LiquidLedger("water").InputIn != 1 {
		t.Fatalf("volume %d, ledger %+v", tick.liters[b-1], s.LiquidLedger("water"))
	}
}

func TestLiquidInputLedgerLimit(t *testing.T) {
	s := slurryWorld(t)
	const limit = 9_007_199_254_740 // largest whole litres reportable in mL
	for i := range s.liquids.runs {
		s.liquids.runs[i].ledger = liquidLedger{InputIn: limit - 3, SeaIn: limit - 3}
	}
	if err := s.SetLiquidInputs([]LiquidInput{
		{ID: "a", Material: "water", Area: ColumnArea{8, 4, 8, 4}, MmPerStep: 8},
		{ID: "b", Material: "water", Area: ColumnArea{8, 4, 8, 4}, MmPerStep: 8},
		{ID: "c", Material: "test_slurry", Area: ColumnArea{4, 8, 4, 8}, MmPerStep: 20},
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		for range 10 {
			stepLiquids(t, s)
		}
		for slug, want := range map[contracts.BlockMaterialSlug]int64{"water": 1003, "test_slurry": 2203} {
			if got := s.FiniteLiquidLiters(slug); got != want || s.LiquidLedger(slug).InputIn != limit {
				t.Errorf("%s holds %d L, ledger %+v", slug, got, s.LiquidLedger(slug))
			}
		}
		s = requireRestores(t, s, "full input ledgers")
	}
}

func TestLiquidInputSlurryLedgerDamage(t *testing.T) {
	s := slurryWorld(t)
	// One reported litre with no corresponding body change is also invalid.
	for _, bad := range []int64{-1, 1, 9_007_199_254_741} {
		s.liquids.runs[1].ledger = liquidLedger{InputIn: bad}
		if err := s.CheckFieldBalances(); err == nil {
			t.Errorf("accepted slurry ledger with %d L", bad)
		}
		raw, err := s.MarshalCheckpoint()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RestoreCheckpoint(raw, s.bundle); err == nil {
			t.Errorf("restored slurry ledger with %d L", bad)
		}
	}
}

func TestLiquidInputCompleteCheckpoint(t *testing.T) {
	s := rainBasin(t)
	cp := checkpointFields(t, s)
	if string(cp["inputs"]) != "[]" {
		t.Fatal("expected an explicit empty list")
	}
	zero := LiquidInput{ID: "zero", Material: "water"}
	if err := s.SetLiquidInputs([]LiquidInput{zero}); err != nil {
		t.Fatal(err)
	}
	if got := roundTrip(t, s).LiquidInputs(); !slices.Equal(got, []LiquidInput{zero}) {
		t.Fatalf("lost explicit zero input: %+v", got)
	}
	for _, bad := range []string{"", "null"} {
		if bad == "" {
			delete(cp, "inputs")
		} else {
			cp["inputs"] = jsontext.Value(bad)
		}
		if err := restoreFields(t, cp, s.bundle); err == nil {
			t.Errorf("restored inputs list %q", bad)
		}
		for _, key := range []string{"mmPerStep", "area", "x0", "x1", "z0", "z1"} {
			area := map[string]any{"x0": 0, "z0": 0, "x1": 0, "z1": 0}
			src := map[string]any{"id": "zero", "material": "water", "area": area, "mmPerStep": 0}
			target := src
			if _, ok := area[key]; ok {
				target = area
			}
			if bad == "" {
				delete(target, key)
			} else {
				target[key] = nil
			}
			raw, err := json.Marshal([]any{src})
			if err != nil {
				t.Fatal(err)
			}
			cp["inputs"] = raw
			if err := restoreFields(t, cp, s.bundle); err == nil {
				t.Errorf("restored %s with value %q", key, bad)
			}
		}
	}
}
