package main

import (
	"fmt"

	c "symbios/generated/go/contracts"
	"symbios/internal/runtime"
)

// Native materials and W7 use the very same single-bed catchment. Only the
// copied soil profile changes. No parameter is written to the field layout.
func materialCatchment(slug c.BlockMaterialSlug) (*terrain, error) {
	l, err := newTerrain("materials", 16, 16, c.Vec3{X: -4, Y: -2, Z: -4})
	if err != nil {
		return nil, err
	}
	for z := range 16 {
		for x := range 16 {
			y, mat := 5, c.BlockMaterialSlug("stone")
			if x == 6 && z == 6 {
				y, mat = 3, slug
			}
			l.column(x, y, z, mat)
		}
	}
	for i := range l.manifest.Soil.Profiles {
		l.manifest.Soil.Profiles[i].InitialFillPermille = 0
	}
	return l, nil
}

func retentionPlan(rate, drainage int64) (runPlan, error) {
	if rate != 20 && rate != 40 || drainage != 8 && drainage != 2 {
		return runPlan{}, fmt.Errorf("unknown rain or drainage rate")
	}
	l, err := materialCatchment("loam")
	if err != nil {
		return runPlan{}, err
	}
	profile := "control"
	if drainage == 2 {
		profile = "slow"
	}
	found := false
	for i, p := range l.manifest.Soil.Profiles {
		if p.Material == "loam" && p.DrainageMmPerHour == 8 {
			l.manifest.Soil.Profiles[i].DrainageMmPerHour = drainage
			found = true
		}
	}
	if !found {
		return runPlan{}, fmt.Errorf("expected a loam control with 8 mm/h drainage")
	}
	d, err := l.build()
	if err != nil {
		return runPlan{}, err
	}
	var in runtime.LabInputs
	forceRain(&in, 0, 72000, rate)
	forceRain(&in, 72000, 144000, 0)
	return runPlan{key: c.LabRunKey{Family: "retention", CaseID: "loam", Arm: fmt.Sprintf("%d-%s", rate, profile), Seed: d.Manifest.Seed},
		data: d, in: in, now: vegetationNow, end: 144000, period: 3000, sites: []c.LabSite{{Name: "bed", Support: c.BlockPos{X: 6, Y: 3, Z: 6}}},
		samples: []c.Tick{72000}, checkpoints: []c.Tick{72000}}, nil
}

func buildRetention(k c.LabRunKey) (runPlan, error) {
	var rate, drainage int64
	switch k.Arm {
	case "20-control":
		rate, drainage = 20, 8
	case "20-slow":
		rate, drainage = 20, 2
	case "40-control":
		rate, drainage = 40, 8
	case "40-slow":
		rate, drainage = 40, 2
	default:
		return runPlan{}, fmt.Errorf("unknown retention arm %q", k.Arm)
	}
	p, err := retentionPlan(rate, drainage)
	if err == nil && (k.CaseID != "loam" || k.Seed != 0 && k.Seed != p.key.Seed) {
		return runPlan{}, fmt.Errorf("retention requires loam and the field lab seed")
	}
	return p, err
}
