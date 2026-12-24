package world

import (
	"cmp"
	"math"
	"slices"

	"symbios/generated/go/contracts"
)

// maxObservedWater is the schema cap of Observation.water.
const maxObservedWater = 8

// observedWater lists the water bodies with a surface cell within vision of
// from (O1, I18, I32): nearest first, then by ID, at most 8. It reads the
// top-liquid columns of the (2r+1)² block columns around the feet cell, never
// the cells under them. A body's nearest cell is the top water cell of its
// closest column, ties to the lower volume index; cellsInRange counts its top
// cells in sight with positive depth. It reports how many columns it read.
func (s *State) observedWater(from contracts.Vec3, feet Cell) ([]contracts.ObservedWater, int) {
	x := s.liquids.index
	vision := s.bundle.manifest.Perception.VisionRangeMeters
	spec := s.volume.Spec()
	water, ok := s.waterMaterial()
	if !ok {
		return []contracts.ObservedWater{}, 0
	}
	eye := s.eyePosition(from)
	r := int(math.Ceil(vision / spec.BlockMeters))
	type best struct {
		cell  Cell
		dist  float64
		index int
		count int64
	}
	found := map[bodySlot]*best{}
	columns := 0
	for cz := max(feet.Z-r, 0); cz <= min(feet.Z+r, x.sz-1); cz++ {
		for cx := max(feet.X-r, 0); cx <= min(feet.X+r, x.sx-1); cx++ {
			columns++
			y, b := x.top(cx, cz)
			if b == 0 || x.liquidOf(b) != water || x.levelOf(b) <= x.bottom(y) {
				continue
			}
			c := Cell{cx, y, cz}
			d := dist2(from, blockCentreOf(spec, contracts.BlockPos{X: int64(cx), Y: int64(y), Z: int64(cz)}))
			if d > float64(vision*vision) || !s.lineOfSight(eye, c) {
				continue
			}
			index := s.volumeIndex(c)
			bst := found[b]
			if bst == nil {
				bst = &best{cell: c, dist: d, index: index}
				found[b] = bst
			}
			bst.count++
			if d < bst.dist || d == bst.dist && index < bst.index {
				bst.cell, bst.dist, bst.index = c, d, index
			}
		}
	}
	type ranked struct {
		water contracts.ObservedWater
		dist  float64
	}
	list := make([]ranked, 0, len(found))
	var bodies []contracts.WaterBody // the body list, copied once, ascending by ID
	if len(found) > 0 {
		bodies = s.volume.Water()
	}
	for b, bst := range found {
		id := x.idOf(b)
		flowing := x.kindOf(b) == contracts.WaterBodyKindSpring
		if k, ok := slices.BinarySearchFunc(bodies, id, func(w contracts.WaterBody, id contracts.WaterBodyID) int { return cmp.Compare(w.ID, id) }); ok {
			flowing = flowing || len(bodies[k].Falls) > 0
		}
		list = append(list, ranked{contracts.ObservedWater{BodyID: id, Kind: x.kindOf(b), LevelMm: x.levelOf(b), Flowing: flowing,
			Nearest:        contracts.BlockPos{X: int64(bst.cell.X), Y: int64(bst.cell.Y), Z: int64(bst.cell.Z)},
			DistanceMeters: math.Round(math.Sqrt(bst.dist)*100) / 100, CellsInRange: bst.count, Frozen: s.frozenFlag(id)}, bst.dist})
	}
	slices.SortFunc(list, func(a, b ranked) int {
		return cmp.Or(cmp.Compare(a.dist, b.dist), cmp.Compare(a.water.BodyID, b.water.BodyID))
	})
	out := make([]contracts.ObservedWater, 0, min(len(list), maxObservedWater))
	for _, r := range list[:min(len(list), maxObservedWater)] {
		out = append(out, r.water)
	}
	return out, columns
}

// waterMaterial is the volume index of the fluid whose slug is water (I32).
func (s *State) waterMaterial() (uint16, bool) {
	for m, mat := range s.bundle.manifest.Blocks.Materials {
		if mat.Slug == "water" && mat.Category == contracts.BlockCategoryFluid {
			return uint16(m), true
		}
	}
	return 0, false
}

// A direct drink takes no space in the pack. Check both actions against
// the unrounded nearest visible cell and report the usable drinking banks.
func (s *State) projectWaterSources(actor *contracts.Entity, visible []contracts.ObservedWater) []contracts.WaterBodyID {
	if len(visible) == 0 {
		return nil
	}
	gather, _ := s.actionDefinition(contracts.ActionKindGather)
	drink, canDrink := s.actionDefinition(contracts.ActionKindDrink)
	canGather := gather.Target == contracts.ActionTargetKindEntitySceneryOrSource
	if canGather {
		_, _, why := s.planWaterCredit(actor)
		canGather = why == ""
	}
	var banks []contracts.WaterBodyID
	for i, w := range visible {
		source := contracts.WaterSource{BodyID: w.BodyID, Cell: w.Nearest}
		if w.Frozen != nil {
			if visible[i].Hole = s.nearestHole(actor, w.BodyID); visible[i].Hole != nil {
				source.Cell = *visible[i].Hole
			}
		}
		if canDrink {
			if _, why := s.checkVisibleDraw(actor, source, contracts.ActionKindDrink); why == "" {
				banks = append(banks, w.BodyID)
				if drink.Target == contracts.ActionTargetKindEntityItemOrSource {
					visible[i].Source = &source
				}
			}
		}
		if canGather && visible[i].Source == nil {
			if _, why := s.checkVisibleDraw(actor, source, contracts.ActionKindGather); why == "" {
				visible[i].Source = &source
			}
		}
	}
	return banks
}
