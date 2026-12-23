package world

import (
	"math"
	"slices"

	c "symbios/generated/go/contracts"
)

// Felt warmth (ADR 0030) is what the air feels like to one body. The world
// works it out when the creature looks around. Nothing of it is stored, and it
// does the body neither good nor harm.
//
// All temperatures here are tenths of a degree Celsius.
const (
	sunWarms     = 40  // full sun on the fur
	rainChills   = 20  // on a body without a roof
	houseIsLike  = 160 // what thick walls pull the air towards
	bedWarms     = 70
	fireWarms    = 170 // right beside it
	fireNear     = 1.5 // metres; from here on it gets less, down to nothing at fireFar
	fireFar      = 5.0
	wallsWithin  = 12 // blocks
	wallsAround  = 8  // directions it looks for a wall in
	indoorsWalls = 5  // of them
)

// burns reports whether a fire is alight in a station.
func (s *State) burns(e *c.Entity) bool {
	if e.Job == nil || e.Job.State != c.StationJobStateRunning {
		return false
	}
	r, ok := s.bundle.recipeByID(e.Job.RecipeID)
	return ok && r.HeatRequired != nil && *r.HeatRequired > 0
}

// roofed reports whether something solid covers a cell.
func (s *State) roofed(at Cell) bool {
	_, col := s.fieldColumn(at.X, at.Z)
	return len(col) > 0 && col[len(col)-1].bed.Y >= at.Y
}

// walls counts the directions in which a wall or a window pane stands near a
// body, at the height of its head.
func (s *State) walls(feet Cell) int64 {
	var panes []blockBox
	for _, id := range s.order {
		e := s.entities[id]
		if e.PlacedItemType == nil || s.bundle.workshop.objects[*e.PlacedItemType].TransmissionPermille == nil {
			continue
		}
		if box, err := s.bundle.entityBox(*e); err == nil {
			panes = append(panes, box)
		}
	}
	n := int64(0)
	for _, d := range [wallsAround][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}} {
		for i := 1; i <= wallsWithin; i++ {
			at := Cell{feet.X + i*d[0], feet.Y + 3, feet.Z + i*d[1]}
			if !s.volume.Inside(at.X, at.Y, at.Z) {
				break
			}
			if s.solid(s.volume.At(at.X, at.Y, at.Z)) || slices.ContainsFunc(panes, func(b blockBox) bool { return b.intersects(blockBox{min: at, max: at}) }) {
				n++
				break
			}
		}
	}
	return n
}

// inBed reports whether a body lies in something made for sleeping.
func (s *State) inBed(actor *c.Entity) bool {
	a := actor.Activity
	if a == nil || a.TargetEntityID == nil || a.Kind != c.ActionKindSleep && a.Kind != c.ActionKindRest {
		return false
	}
	e := s.Entity(*a.TargetEntityID)
	return e != nil && slices.Contains(e.Affordances, c.ActionKindSleep)
}

// fireWarmth is what the best fire in sight gives to a body.
func (s *State) fireWarmth(actor *c.Entity) int64 {
	from, best := actor.Transform.Position, int64(0)
	eye := s.eyePosition(from)
	for _, id := range s.order {
		e := s.entities[id]
		if !s.burns(e) {
			continue
		}
		if d := math.Sqrt(dist2(from, e.Transform.Position)); d < fireFar && s.visiblePivot(eye, e.Transform.Position) {
			best = max(best, int64(fireWarms*min(1, (fireFar-d)/(fireFar-fireNear))))
		}
	}
	return best
}

func (s *State) feltWarmth(actor *c.Entity) *c.FeltWarmth {
	feet, ok := s.feetOf(actor)
	if !ok {
		return nil
	}
	region := s.weather.Regions[slices.Index(weatherRegions[:], s.weatherRegionAt(feet.X, feet.Z))]
	felt, walls := int64(region.TemperatureDeciC), s.walls(feet)
	out := &c.FeltWarmth{}
	yes := true
	// Walls keep the wind off, and a roof with them keeps a room mild.
	felt -= int64(region.WindDeciMPS) * max(0, 200-felt) / 400 * (wallsAround - walls) / wallsAround
	if s.roofed(feet) {
		felt += (houseIsLike - felt) * walls / wallsAround * 6 / 10
		if walls >= indoorsWalls {
			out.Indoors = &yes
		}
	} else {
		felt += int64(region.transmittedLight(s.CelestialAt(s.Tick))) / 4000 * sunWarms / 1000
		if region.rainMmPerHour() > 0 {
			felt -= rainChills
		}
	}
	if s.inBed(actor) {
		felt += bedWarms
		out.InBed = &yes
	}
	if fire := s.fireWarmth(actor); fire > 0 {
		felt += fire
		out.ByFire = &yes
	}
	out.FeltCelsius = float64(min(1000, max(-1000, felt))) / 10
	return out
}
