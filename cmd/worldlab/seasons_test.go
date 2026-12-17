package main

import (
	"path/filepath"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
)

// The seasons layout drains to its sea: no trapped column and no pool or
// spring without an outlet notch one layer below its banks. It holds the
// design's features: a sea, a spring, a still pond, deciduous trees and
// pine, mushrooms, annuals, berries and shrubs.
func TestSeasonsLayoutHasNoTraps(t *testing.T) {
	l, err := seasonsLayout()
	if err != nil {
		t.Fatal(err)
	}
	d, err := l.build()
	if err != nil {
		t.Fatal(err)
	}
	if !d.Manifest.Climate.Winter.Enabled {
		t.Fatal("seasons layout without winter")
	}
	start, err := runtime.LoadLabStart(d, labPath(layoutAssets))
	if err != nil {
		t.Fatal(err)
	}
	v, err := blocks.NewVolume(start.Blocks, d.Manifest.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	if r := findTraps(v, start.Blocks.Water); !r.clean() {
		t.Fatalf("traps: %+v", r)
	}
	kinds := map[c.WaterBodyKind]int{}
	for _, b := range start.Blocks.Water {
		kinds[b.Kind]++
	}
	if kinds[c.WaterBodyKindSea] != 1 || kinds[c.WaterBodyKindSpring] != 1 || kinds[c.WaterBodyKindPool] != 1 {
		t.Fatalf("bodies: %v", kinds)
	}
	species := map[c.Slug]int{}
	for _, f := range d.Manifest.Vegetation.Founders {
		species[f.Species]++
	}
	for _, lot := range d.Manifest.Vegetation.SeedLots {
		species[lot.Species]++
	}
	for _, slug := range []c.Slug{"flora.oak", "flora.maple", "flora.birch", "flora.apple", "flora.round", "flora.plum", "flora.pine",
		"flora.mushroom", "flora.carrot", "flora.wheat", "flora.flax", "flora.herb", "flora.berry", "flora.shrub"} {
		if species[slug] == 0 {
			t.Errorf("no %s", slug)
		}
	}
}

// Two two-day runs of the seasons case give equal hashes at every daily
// checkpoint.
func TestSeasonsCaseRepeats(t *testing.T) {
	dir := t.TempDir()
	record := func(path string) *vegetationRun {
		a, err := prepareVegetation("seasons", "single", 20261207, 2*gardenDay, 24000)
		if err != nil {
			t.Fatal(err)
		}
		a.dir = filepath.Join(dir, path)
		if err = a.record(); err != nil || a.report.FirstViolation != nil {
			t.Fatal(err, a.report.FirstViolation)
		}
		return a
	}
	a, b := record("a"), record("b")
	ra, rb := a.report.Checkpoints, b.report.Checkpoints
	if len(ra) != 3 || ra[0].Tick != 0 || ra[1].Tick != gardenDay || ra[2].Tick != 2*gardenDay {
		t.Fatal(ra)
	}
	if !slices.Equal(ra, rb) || a.report.FinalHash == "" || a.report.FinalHash != b.report.FinalHash {
		t.Fatal(ra, rb)
	}
}

// The installed island takes the seasons lab's climate (W2.2): every region
// has fifteen-day seasons, frost and snow. (Its table is not the lab's day for
// day: the island's clock starts at 06:00, so the weather draws differ.)
func TestClimateTableIsland(t *testing.T) {
	table, err := climateTable(labPath("worlds/island"), 20261207, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(table) != len(c.WeatherRegionValues) {
		t.Fatal(table)
	}
	for _, r := range table {
		if len(r.Years) != 1 {
			t.Fatal(r)
		}
		var below, total, snow int64
		for q, s := range r.Years[0].Seasons {
			if s.Days != 15 {
				t.Fatalf("%s %s: %+v", r.Region, seasonNames[q], s)
			}
			below += int64(s.DaysBelowZero)
			total += s.PrecipitationMM
			snow += s.SnowMM
		}
		if below == 0 || snow == 0 || total == 0 {
			t.Fatalf("%s: %d days below 0 °C, precipitation %d mm, snow %d mm", r.Region, below, total, snow)
		}
	}
}
