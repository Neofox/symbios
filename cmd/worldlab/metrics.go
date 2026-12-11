package main

import (
	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// Counters cover the just-completed tick. Outstanding work and capacity
// are gauges. Record their peaks without retaining per-tick samples.
func (a *trial) measureWork(t contracts.Tick, w world.FieldWork) {
	peak := func(name string, n int) {
		if n > 0 && int64(n) > a.stats[name] {
			a.stats[name] = int64(n)
		}
	}
	count := func(name string, n int) {
		if n > 0 {
			a.stats[name] += int64(n)
		}
	}
	peak("peakActivePatches", w.ActivePatches)
	peak("peakRoutingSeeds", w.QueuedSeeds)
	peak("peakWaitingPools", w.WaitingPools)
	peak("peakWaterBodies", w.Bodies)
	peak("peakExportedChunks", w.ExportedChunks)
	peak("peakRouteVisitsPerTick", w.RouteVisits)
	peak("peakSoilPatchesPerTick", w.SoilPatches)
	peak("peakColumnInspectionsPerTick", w.ColumnInspections)
	peak("peakLiquidWritesPerTick", w.LiquidWrites)
	peak("peakTouchedChunksPerTick", w.TouchedChunks)
	peak("peakSplitVisitsPerTick", w.SplitVisits)
	count("bodyCapacityDenials", w.BodyCapacityDenials)
	count("columnInspections", w.ColumnInspections)
	count("waterPageProbes", w.WaterPageProbes)
	count("editRegionInspections", w.EditRegionInspections)
	count("soilPatchVisits", w.SoilPatches)
	count("routeVisits", w.RouteVisits)
	if w.RouteVisits > w.RouteLimit || w.Bodies > w.BodyLimit || w.ExportedChunks > w.ExportLimit || w.LiquidWrites > 256 || w.TouchedChunks > 192 || w.SplitVisits > 8192 {
		a.fail(t, "work_limit", "hydrology work exceeded its per-tick limit: %+v", w)
	}
}
