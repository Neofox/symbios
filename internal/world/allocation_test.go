package world

import (
	"math"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW4Allocation(t *testing.T) {
	for interval := range 2 {
		s := rootWorld(t, 5, 1, "ent_bbb", "ent_aaa")
		s.Tick = c.Tick(interval * (SoilSystem{}).Cadence(s))
		reserve := s.plants.Records[0].NutrientReserve
		if err := s.exchangeSoil(millisPerHour); err != nil {
			t.Fatal(err)
		}
		a, b := s.plants.Records[0], s.plants.Records[1]
		if a.WaterUptakeML != 63-int64(interval) || b.WaterUptakeML != 62+int64(interval) || a.NutrientReserve != reserve+1 || b.NutrientReserve != reserve+1 {
			t.Errorf("interval %d: %+v %+v", interval, a.RootSample, b.RootSample)
		}
		requireRestores(t, s, "shared grants")
	}
}

func TestW4AllocationSplit(t *testing.T) {
	// Removing (15,2,6) severs two arms within a patch. The last owner
	// stands across the seam, isolated from both even before excavation.
	plant := func(id c.EntityID, x, z int) c.Entity {
		return c.Entity{ID: id, Kind: c.EntityKindFlora, AssetID: "flora.carrot", Transform: c.Transform{Position: feetCentre(Cell{x, 3, z})}}
	}
	terrain := map[Cell]c.BlockMaterialSlug{
		{15, 2, 4}: "loam", {15, 2, 5}: "loam", {15, 2, 6}: "loam",
		{13, 2, 6}: "loam", {14, 2, 6}: "loam", {16, 2, 6}: "loam", {17, 2, 6}: "loam",
	}
	plants := []c.Entity{plant("ent_zzz", 13, 6), plant("ent_aaa", 15, 4), plant("ent_mid", 17, 6)}
	s := soilEditWithPlants(t, 1, terrain, false, plants)
	s.bundle.manifest.Vegetation.SeedLots = []c.SeedLot{
		{Species: "flora.carrot", Support: blockPos(15, 2, 6), Count: 3},
		{Species: "flora.carrot", Support: blockPos(14, 2, 6), Count: 2},
		{Species: "flora.carrot", Support: blockPos(16, 2, 6), Count: 1},
	}
	requireSoilStep(t, s.initPlants())
	for i := range s.weather.Regions {
		s.weather.Regions[i].CloudPermille = 0
	}
	// Distinct sub-unit carries expose any owner swap even when demands match.
	offsets := map[c.PlantKey]int64{"ent_aaa": 7, "ent_mid": 19, "ent_zzz": 31}
	for i := range s.plants.Records {
		p := &s.plants.Records[i]
		p.WaterRemainder, p.NutrientRemainder = offsets[p.ID], 2*offsets[p.ID]
	}
	checkCarries := func(w *State, steps int64) {
		t.Helper()
		for _, r := range w.plants.Records {
			start := offsets[r.ID]
			scale := w.Clock.DayLengthMillis * 1000
			if start == 0 || r.WaterRemainder != (start+steps*2400*1000*300000)%scale || r.NutrientRemainder != (2*start+steps*48*1000*300000)%scale {
				t.Fatal(steps, r)
			}
		}
	}
	for _, x := range []int{14, 16} {
		bed := Cell{x, 2, 6}
		terrainPatch(t, s, bed).zoneAt(bed).TempDeciC = 300
	}
	if err := s.allocateRoots(300000); err != nil {
		t.Fatal(err)
	}
	for _, p := range s.plants.Records {
		wantCompeting := int64(16)
		if p.ID == "ent_mid" {
			wantCompeting = 0
		}
		if p.CompetingWaterML != wantCompeting || p.WaterUptakeML != 16 || p.WaterRemainder == 0 || p.NutrientRemainder == 0 {
			t.Fatal(p)
		}
	}
	checkCarries(s, 1)
	s.admitRain(c.WeatherRegionNorthwest, 1)
	soilAction(t, s, digAction(15, 2, 6), stack("block.loam", 1))
	restored := requireRestores(t, s, "split with partial demand")
	for _, w := range []*State{s, restored} {
		checkCarries(w, 1)
		if w.plants.ExcavatedNutrients != 3 || len(w.plants.Lots) != 2 || w.plants.Lots[0].Support != blockPos(14, 2, 6) || w.plants.Lots[1].Support != blockPos(16, 2, 6) {
			t.Fatal(w.plants.Lots, w.plants.plantFlows)
		}
		var stocks []int64
		for _, r := range w.plants.Records {
			_, soil, ok := w.rootBed(&r)
			if !ok || soil.CapacityML != 50000 {
				t.Fatal(soil)
			}
			stocks = append(stocks, soil.WaterML)
		}
		if err := w.allocateRoots(300000); err != nil {
			t.Fatal(err)
		}
		for i, r := range w.plants.Records {
			if r.CompetingWaterML != 0 || r.WaterRequestedML != 17 || r.WaterUptakeML != min(17, stocks[i]) {
				t.Fatal(r, stocks)
			}
		}
		checkCarries(w, 2)
		requireSoilStep(t, w.CheckFieldBalances())
		requireSoilStep(t, w.checkPlantBalance())
		soilAction(t, w, buildAction("block.loam", 15, 2, 6))
		checkCarries(w, 2)
		requireSoilStep(t, w.allocateRoots(300000))
		checkCarries(w, 3)
		for _, r := range w.plants.Records {
			_, soil, ok := w.rootBed(&r)
			capacity, competing := int64(125000), int64(17)
			if r.ID == "ent_mid" {
				capacity, competing = 50000, 0
			}
			if !ok || soil.CapacityML != capacity || r.CompetingWaterML != competing {
				t.Fatal(r, soil)
			}
		}
		requireSoilStep(t, w.CheckFieldBalances())
		requireSoilStep(t, w.checkPlantBalance())
		checkCarries(requireRestores(t, w, "rejoined with partial demand"), 3)
	}
	if mustHash(t, s) != mustHash(t, restored) {
		t.Fatal("restored allocation diverged")
	}
}

func TestW4AllocationShares(t *testing.T) {
	for _, tt := range []struct {
		stock    int64
		demand   []int64
		interval uint64
		want     []int64
	}{
		{5, []int64{1, 2, 3}, 0, []int64{1, 2, 2}},
		{1, []int64{2, 2}, 0, []int64{1, 0}},
		{1, []int64{2, 2}, 1, []int64{0, 1}},
		{1, []int64{0, 2}, 0, []int64{0, 1}},
		{1, []int64{0, 2}, 1, []int64{0, 1}},
		{2, []int64{3, 1, 1, 1}, 2, []int64{1, 0, 0, 1}},
		{math.MaxInt64 - 2, []int64{math.MaxInt64 - 1, 1}, 0, []int64{math.MaxInt64 - 3, 1}},
		{1, []int64{math.MaxInt64, 1}, 0, nil},
		{1, []int64{-1, 2}, 0, nil},
	} {
		if got := apportion(tt.stock, tt.demand, tt.interval); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: got %v", tt, got)
		}
	}
}

func TestW4AllocationBatchOverflow(t *testing.T) {
	s := rootWorld(t, 500, 10, "ent_aaa", "ent_bbb")
	s.fields.UptakeML = fieldLimit - 100
	before := mustHash(t, s)
	if err := s.allocateRoots(millisPerHour); err == nil || mustHash(t, s) != before {
		t.Fatal("partial root transfer at ledger limit", err)
	}
}

func TestW4AllocationReadings(t *testing.T) {
	for interval := range 2 {
		s := rootWorld(t, 0, 0, "ent_aaa", "ent_bbb")
		s.Tick = c.Tick(interval * (SoilSystem{}).Cadence(s))
		z := &terrainPatch(t, s, Cell{1, 1, 1}).Zones[0]
		z.WaterML, z.Nutrients = 1, 1
		s.fields.AdmittedRainML, s.fields.CompostNutrients = 1, 1
		s.plants.Records[1].NutrientRemainder = s.Clock.DayLengthMillis*1000 - 1
		requireSoilStep(t, s.allocateRoots(72000))
		restored := requireRestores(t, s, "independent scarce resources")
		for i, r := range s.plants.Records {
			wantWater := int64(0)
			if i == interval {
				wantWater = 1
			}
			if r.WaterRequestedML != 2 || r.WaterUptakeML != wantWater || r.NutrientsTaken != int64(i) || r.CompetingWaterML != 2 || r.CompetingNutrients != int64(1-i) {
				t.Error(r)
			}
			if r.LightPermille == 0 || r.EffectiveLightPermille != r.LightPermille || r.opening.WaterML != 1 || r.opening.Nutrients != 1 {
				t.Error(r)
			}
			got, ok := restored.RootAt(c.EntityID(r.ID))
			want, _ := s.RootAt(c.EntityID(r.ID))
			if !ok || got != want {
				t.Fatal(got, want)
			}
		}
	}
}
