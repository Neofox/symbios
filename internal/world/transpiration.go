package world

import "symbios/generated/go/contracts"

// Transpiration (vegetation law 5, drawn in the soil step's root allocation
// beside growth uptake). An active plant draws water beyond its growth
// demand through its canopy. The draw grows with the canopy's area, the
// light reaching the plant and the air's warmth, and comes from the plant's
// root zone after every growth grant there. The water leaves the world.
//
// Task 3c of the island redesign calibrates these constants.
const (
	// transpirationRate is one canopy cell's draw in mL per day in full light
	// and full warmth.
	transpirationRate = 1000
	// transpirationWarmDeciC is the air temperature of full warmth. The
	// warmth factor rises linearly from none at 0 °C.
	transpirationWarmDeciC = 250
	// transpirationStopPermille is the lowest zone fill at or below which
	// stomata close: transpiration draws only the water above it, so it
	// alone never dries a zone toward the 200‰ drying limit. A zone's stop
	// rises to the highest moisture minimum of the plants rooted in it
	// (stopPermille), so it alone never makes a neighbour drought-limited.
	transpirationStopPermille = 400
)

// canopyCells is the number of cells under a stage's crown: the disc of
// canopyRadius around the support that shadedLight uses, its centre cell
// alone at radius 0.
func canopyCells(st *contracts.StageProfile) int64 {
	r := st.CanopyRadius
	var n int64
	for dz := -r; dz <= r; dz++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dz*dz <= r*r {
				n++
			}
		}
	}
	return n
}

// transpirationActivity is the permille of a full draw: light times warmth.
func transpirationActivity(airDeciC, light int64) int64 {
	warmth := max(0, min(1000, airDeciC*1000/transpirationWarmDeciC))
	return warmth * max(0, min(1000, light)) / 1000
}

// transpires reports whether a plant draws transpiration water from its
// opening soil: it is active, so not dormant (a bare deciduous crown is
// always dormant); it has leaves, so it is not a light-independent fungus;
// and its zone is not frozen, as roots draw no water from frozen ground.
func transpires(p *plantRecord, sp *speciesProfile, soil FieldSample) bool {
	return !p.Dormant && !sp.LightIndependent && !soil.Frozen
}

// stopPermille is the fill a zone keeps from transpiration with a plant of
// sp rooted in it: the stomatal threshold, or the species' highest moisture
// minimum over its growing stages if that is higher. limit reads that
// minimum as drought, so transpiration alone never takes a zone below it.
func stopPermille(sp *speciesProfile) int64 {
	stop := int64(transpirationStopPermille)
	for _, st := range sp.Stages {
		if st.Stage != "seed" && st.Stage != "withered" {
			stop = max(stop, st.MinMoisturePermille)
		}
	}
	return stop
}

// aboveStopML is the whole millilitres a zone may lose to transpiration:
// what it holds above stop permille after growth has taken grantedML.
func (z *fieldZone) aboveStopML(grantedML, stop int64) int64 {
	held := (z.WaterML-grantedML)*1000 + z.WaterRemainderUL
	return max(0, (held-z.capacityML*stop)/1000)
}
