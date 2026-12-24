package mind

import (
	"math"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// The sky (C22). What is worth looking up at is news once, whenever it begins.
// At night, stars that fall or lights in the sky are worth getting up for.

const (
	Gaze Verb = "gaze" // up at the night sky

	againSky   = 4 * 3600_000 // gone for so long, and it is news again
	gazeMillis = 6 * 60_000
	doorstep   = 12_00 // centimetres: so far off is a door that is its own
)

// skies are how each of them looks in a line about the weather, and as news.
var skies = map[contracts.Phenomenon][2]string{
	contracts.PhenomenonThunder:        {"it thunders", "Thunder rolls over the island."},
	contracts.PhenomenonFog:            {"fog, one cannot see far", "Fog has come in, and the far things are gone."},
	contracts.PhenomenonRainbow:        {"a rainbow stands in the sky", "A rainbow stands in the sky."},
	contracts.PhenomenonShootingStars:  {"stars are falling from the sky", "Stars are falling from the sky, one after the other."},
	contracts.PhenomenonNorthernLights: {"green and red lights move over the sky", "Great curtains of green and red light move over the night sky."},
}

// aloft is what it can see of the sky from where it is, or hear.
func aloft(o contracts.Observation) []contracts.Phenomenon {
	covered := o.Self.Warmth != nil && o.Self.Warmth.Roofed != nil && *o.Self.Warmth.Roofed
	var out []contracts.Phenomenon
	for _, p := range o.Environment.Phenomena {
		if _, known := skies[p]; known && (!covered || p == contracts.PhenomenonThunder) {
			out = append(out, p)
		}
	}
	return out
}

// looksUp notes what begins in the sky.
func (m *Mind) looksUp(o contracts.Observation) {
	in := &m.Inner
	for _, p := range aloft(o) {
		last, before := in.Sky[p]
		if !before || m.Tick-last > m.ticks(againSky) {
			m.heard("%s", skies[p][1])
			weight := 250
			if !before {
				weight = 800
			}
			m.Known.remember(Moment{Tick: m.Tick, Verb: "sky", Kind: string(p), Came: Good, Weight: weight})
			in.Urged = in.Urged || p != contracts.PhenomenonFog && p != contracts.PhenomenonThunder || !before
		}
		if in.Sky == nil {
			in.Sky = map[contracts.Phenomenon]contracts.Tick{}
		}
		in.Sky[p] = m.Tick
	}
}

// sky is what is overhead, as something to look at.
const sky = "sky"

// overhead says whether a word means what one sees when one looks up.
func overhead(what string) bool {
	words := strings.Fields(strings.ToLower(what))
	return len(words) > 0 && len(words) < 5 && slices.Contains([]string{"sky", "stars", "clouds", "moon", "sun", "rain", "snowfall", "rainbow", "lights"}, words[len(words)-1])
}

// gazes keeps it up in the night while there is something to see up there: it
// goes out in front of its door, looks for a while, and then goes back to bed.
// It returns false when it can sleep.
func (m *Mind) gazes(o contracts.Observation) bool {
	in := &m.Inner
	show := slices.ContainsFunc(o.Environment.Phenomena, func(p contracts.Phenomenon) bool {
		return p == contracts.PhenomenonShootingStars || p == contracts.PhenomenonNorthernLights
	})
	if in.Gazed != 0 && m.Tick-in.Gazed > m.ticks(6*3_600_000) {
		in.Gazed = 0 // that was another night
	}
	if show && in.Gazed == 0 && o.Self.Warmth != nil {
		if o.Self.Warmth.Roofed != nil && *o.Self.Warmth.Roofed {
			at, ok := m.outside(o)
			if !ok || m.Known.Avoid["outside"] > m.Tick {
				return m.backToBed(o) // it sees a glimmer through the window, and sleeps on
			}
			m.Known.Avoid["outside"] = m.Tick + m.ticks(3_600_000)
			m.do(Idea{Verb: Wander, Why: "There is a strange light outside, and it gets up to see."}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &at, ArriveWithinMeters: new(1.0)}}, o)
			return true
		}
		in.Gazed = max(1, m.Tick)
	}
	if in.Gazed != 0 && show && m.Tick-in.Gazed < m.ticks(gazeMillis) {
		m.do(Idea{Verb: Gaze, Why: "It stands there and looks up at the sky."}, contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 15_000}}, o)
		return true
	}
	return m.backToBed(o)
}

// backToBed goes in again after it got up for the sky, whatever it saw there.
func (m *Mind) backToBed(o contracts.Observation) bool {
	if in := &m.Inner; m.Known.Avoid["outside"] <= m.Tick && (in.Gazed == 0 || m.Tick-in.Gazed >= m.ticks(gazeMillis+10*60_000)) {
		return false
	}
	bed, far := m.bed(o)
	return bed != "" && far > atHome && m.goHome(o)
}

// outside is a spot before the nearest door that it knows, away from where it is.
func (m *Mind) outside(o contracts.Observation) (contracts.Vec3, bool) {
	from := o.Self.Transform.Position
	_, door := m.nearest(o, func(_ string, p *Place) bool { return p.Kind == "furniture.door" })
	if door == nil || distance(from, door.At) > doorstep {
		return contracts.Vec3{}, false
	}
	dx, dz := door.At.X-from.X, door.At.Z-from.Z
	far := math.Sqrt(float64(dx*dx) + float64(dz*dz)) // the product must not fuse (ADR 0018)
	if far < 0.5 {
		return contracts.Vec3{}, false
	}
	return contracts.Vec3{X: door.At.X + 3*dx/far, Y: door.At.Y, Z: door.At.Z + 3*dz/far}, true
}
