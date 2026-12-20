package main

import (
	"slices"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// Per socket, for just one paused visit. Across pages share the four
// regional readings and the full stem index, independent of probe distance.
type pausedLayers struct {
	owners  map[c.BlockPos]c.PlantKey
	weather map[c.WeatherRegion]*c.Environment
}

func (v *fieldView) layerPage(s *world.State, epoch c.Epoch, req c.LabRequest, cache *pausedLayers) (c.LabLayerPage, error) {
	q := *req.Layer
	// The contract bounds each dimension separately. Also bound the product
	// and require the final tile to fit in the wire coordinate range.
	if !slices.Contains(v.start.Capabilities, c.LabCapabilityLayers) || v.start.RunDigest == nil || q.RunDigest != *v.start.RunDigest ||
		req.Support != nil || req.TargetTick != s.Tick || q.Tick != s.Tick || q.Epoch != epoch || q.EventCursor != s.DurableCursor() ||
		q.Width*q.Depth > 256 || q.X+q.Width-1 > 65535 || q.Z+q.Depth-1 > 65535 {
		return c.LabLayerPage{}, errTarget
	}
	if cache.owners == nil {
		cache.owners = make(map[c.BlockPos]c.PlantKey)
		s.LabPlants(func(p c.LabPlant, _ int64) { cache.owners[p.Support] = p.OwnerID })
		cache.weather = make(map[c.WeatherRegion]*c.Environment)
	}
	page := c.LabLayerPage{Type: "lab_layer", Request: q, Tiles: make([]c.LabLayerTile, 0, q.Width*q.Depth)}
	for z := q.Z; z < q.Z+q.Depth; z++ {
		for x := q.X; x < q.X+q.Width; x++ {
			bed := world.Cell{X: int(x), Y: int(v.start.Blocks.Volume.Size.Y) - 1, Z: int(z)}
			if q.Y != nil {
				bed.Y = int(*q.Y)
			}
			g := s.LabGroundAt(bed)
			for q.Y == nil && g.Status == "unknown" && bed.Y > 0 {
				bed.Y--
				g = s.LabGroundAt(bed)
			}
			tile := c.LabLayerTile{X: x, Z: z, Status: c.LabTileStatus(g.Status)}
			if g.Status == "ok" {
				tile.Sample = new(surfaceAt(bed, g))
				if cache.weather[g.Region] == nil {
					cache.weather[g.Region] = new(v.probeWeather(s, g.Region))
				}
				tile.Weather = cache.weather[g.Region]
				if owner, ok := cache.owners[tile.Sample.Support]; ok {
					tile.OwnerID = &owner
				}
			}
			page.Tiles = append(page.Tiles, tile)
		}
	}
	return page, nil
}
