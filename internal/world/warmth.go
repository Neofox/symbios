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
	houseIsLike  = 190 // what a house that is shut all round is like
	houseHolds   = 90  // percent of the way there, whatever the weather
	bedWarms     = 70
	fireWarms    = 170 // right beside it
	cosy         = 260 // no bed and no fire makes it warmer than that
	fireNear     = 1.5 // metres; from here on it gets less, down to nothing at fireFar
	fireFar      = 5.0
	wallsWithin  = 12 // blocks
	wallsAround  = 8  // directions it looks for a wall in
	indoorsWalls = 5  // of them
	bodyHigh     = 4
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

// shut are the things that close a hole in a wall: window panes, and doors with
// nobody in them. A door is what a body can walk through and that is as high as
// a body. The kernel keeps no open or closed door (ADR 0025), so one stands
// open for as long as a creature is in it.
func (s *State) shut() []blockBox {
	var out, bodies []blockBox
	for _, id := range s.order {
		if body, ok := s.bodyOf(s.entities[id]); ok {
			bodies = append(bodies, body)
		}
	}
	for _, id := range s.order {
		e := s.entities[id]
		if e.PlacedItemType == nil {
			continue
		}
		box, err := s.bundle.entityBox(*e)
		if err != nil {
			continue
		}
		pane := s.bundle.workshop.objects[*e.PlacedItemType].TransmissionPermille != nil
		door := !box.blocking && box.max.Y-box.min.Y+1 >= bodyHigh
		if pane || door && !slices.ContainsFunc(bodies, box.intersects) {
			out = append(out, box)
		}
	}
	return out
}

// walls counts the directions in which a wall, a window pane or a shut door
// stands near a body, at the height of its head.
func (s *State) walls(feet Cell, shut []blockBox) int64 {
	n := int64(0)
	for _, d := range [wallsAround][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}} {
		for i := 1; i <= wallsWithin; i++ {
			at := Cell{feet.X + i*d[0], feet.Y + 3, feet.Z + i*d[1]}
			if !s.volume.Inside(at.X, at.Y, at.Z) {
				break
			}
			if s.solid(s.volume.At(at.X, at.Y, at.Z)) || within(shut, at) {
				n++
				break
			}
		}
	}
	return n
}

func within(boxes []blockBox, at Cell) bool {
	return slices.ContainsFunc(boxes, func(b blockBox) bool { return b.contains(at) })
}

// warmer adds the warmth of a bed or a fire, up to where it is cosy: a body
// that is warm enough moves away a little.
func warmer(felt, by int64) int64 { return max(felt, min(felt+by, cosy)) }

// inBed reports whether a body lies in something made for sleeping.
func (s *State) inBed(actor *c.Entity) bool {
	a := actor.Activity
	if a == nil || a.TargetEntityID == nil || a.Kind != c.ActionKindSleep && a.Kind != c.ActionKindRest {
		return false
	}
	e := s.Entity(*a.TargetEntityID)
	return e != nil && slices.Contains(e.Affordances, c.ActionKindSleep)
}

// fireWarmth is what the best fire in sight gives to a body. Neither a wall nor
// a shut door or window lets it through.
func (s *State) fireWarmth(actor *c.Entity, shut []blockBox) int64 {
	from, best := actor.Transform.Position, int64(0)
	eye := s.eyePosition(from)
	for _, id := range s.order {
		e := s.entities[id]
		if !s.burns(e) {
			continue
		}
		if d := math.Sqrt(dist2(from, e.Transform.Position)); d < fireFar && s.warmsThrough(eye, e.Transform.Position, shut) {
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
	shut := s.shut()
	felt, walls := int64(region.TemperatureDeciC), s.walls(feet, shut)
	out := &c.FeltWarmth{}
	yes := true
	// Walls keep the wind off, and a roof with them keeps a room mild.
	felt -= int64(region.WindDeciMPS) * max(0, 200-felt) / 400 * (wallsAround - walls) / wallsAround
	if s.roofed(feet) {
		out.Roofed, out.OpenSides = &yes, new(wallsAround-walls)
		felt += (houseIsLike - felt) * walls / wallsAround * houseHolds / 100
		if walls >= indoorsWalls {
			out.Indoors = &yes
		}
	} else {
		felt += int64(region.transmittedLight(s.CelestialAt(s.Tick))) / 4000 * sunWarms / 1000
		if region.rainMmPerHour() > 0 {
			felt -= rainChills
			out.RainedOn = &yes
		}
	}
	if s.inBed(actor) {
		felt = warmer(felt, bedWarms)
		out.InBed = &yes
	}
	if fire := s.fireWarmth(actor, shut); fire > 0 {
		felt = warmer(felt, fire)
		out.ByFire = &yes
	}
	out.FeltCelsius = float64(min(1000, max(-1000, felt))) / 10
	return out
}
