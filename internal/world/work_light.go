package world

import (
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Work uses the same feet-to-pivot distance and eye-to-base ray as
// perception. Light sources do not extend vision or affect plant light.
func (s *State) workLight(actor *c.Entity) int64 {
	light, _ := s.workLightParts(actor, "")
	return light
}

// LabWindowLight returns the daylight that one placed pane passes to the
// creature. It is zero under open sky or with the pane out of view.
func (s *State) LabWindowLight(id, pane c.EntityID) int64 {
	e := s.Entity(id)
	if e == nil {
		return 0
	}
	_, light := s.workLightParts(e, pane)
	return light
}

// workLightParts returns the work light and the part that panes pass,
// counting only the given pane when one is named.
func (s *State) workLightParts(actor *c.Entity, only c.EntityID) (int64, int64) {
	feet, ok := s.feetOf(actor)
	if !ok {
		return 0, 0
	}
	sky := s.CelestialAt(s.Tick)
	best, open := s.workDaylight(feet, sky)
	var pane int64
	from := actor.Transform.Position
	eye := s.eyePosition(from)
	for _, id := range s.order {
		e := s.entities[id]
		if e.PlacedItemType == nil || e.Construction == nil || e.Construction.State != c.ConstructionStateComplete {
			continue
		}
		rule := s.bundle.workshop.objects[*e.PlacedItemType]
		if rule.AssetID != e.AssetID || rule.LightPermille == nil && (open || rule.TransmissionPermille == nil) {
			continue
		}
		d := dist2(from, e.Transform.Position)
		if d > 3*3 || !s.visiblePivot(eye, e.Transform.Position) {
			continue
		}
		if _, station := s.bundle.workshop.stations[*e.PlacedItemType]; rule.LightPermille != nil && (!station || s.burns(e)) {
			radius := float64(*rule.LightRadiusMm) / 1000
			if d <= float64(radius*radius) {
				best = max(best, *rule.LightPermille)
			}
		}
		if !open && rule.TransmissionPermille != nil && (only == "" || only == e.ID) {
			if outside, ok := s.outsidePane(from, e); ok {
				daylight, _ := s.workDaylight(outside, sky)
				transmission := *rule.TransmissionPermille
				pane = max(pane, daylight*transmission/1000)
			}
		}
	}
	return min(1000, max(0, best, pane)), min(1000, max(0, pane))
}

// Use the highest solid already indexed for rain. An opaque stem also
// screens the column, but its crown does not change the regional sample.
func (s *State) workDaylight(at Cell, sky CelestialSample) (int64, bool) {
	if !s.volume.Inside(at.X, at.Y, at.Z) {
		return 0, false
	}
	_, col := s.fieldColumn(at.X, at.Z)
	if len(col) > 0 && col[len(col)-1].bed.Y >= at.Y {
		return 0, false
	}
	ix := s.plantSpace()
	_, height, _ := s.volume.Size()
	column := blockBox{min: at, max: Cell{at.X, height - 1, at.Z}}
	for y := at.Y - at.Y%blocks.ChunkSize; y < height; y += blocks.ChunkSize {
		for _, i := range ix.stems[s.volume.ChunkOf(at.X, y, at.Z)] {
			if box := ix.boxes[i]; box.blocking && box.intersects(column) {
				return 0, false
			}
		}
	}
	region := slices.Index(weatherRegions[:], s.weatherRegionAt(at.X, at.Z))
	return int64(s.weather.Regions[region].transmittedLight(sky)) / 4000, true
}

// The authored front (+Z at zero yaw) faces out. Sample the column just
// beyond that face, aligned with the same pivot cell used by the ray.
func (s *State) outsidePane(from c.Vec3, e *c.Entity) (Cell, bool) {
	pivot := e.Transform.Position
	box, err := s.bundle.entityBox(*e)
	outside, ok := cellAt(s.volume, pivot)
	if err != nil || !ok {
		return Cell{}, false
	}
	switch e.Construction.Rotation {
	case 0:
		outside.Z = box.max.Z + 1
		return outside, from.Z < pivot.Z
	case 1:
		outside.X = box.max.X + 1
		return outside, from.X < pivot.X
	case 2:
		outside.Z = box.min.Z - 1
		return outside, from.Z > pivot.Z
	case 3:
		outside.X = box.min.X - 1
		return outside, from.X > pivot.X
	}
	return Cell{}, false
}
