package world

import (
	"encoding/binary"
	"hash/fnv"

	c "symbios/generated/go/contracts"
)

// Phenomena (ADR 0034) are what the sky shows that is worth looking up at. They
// follow from the weather, the sun and the seed whenever somebody looks. The
// world stores nothing of them, and they change nothing.
const (
	stormyRain   = 10  // mm/h
	stormyAir    = 60  // tenths of a degree
	foggyDamp    = 780 // permille
	stillWind    = 30  // decimetres a second
	rainbowRain  = 12  // mm/h; behind more than that there is no sun
	rainbowCloud = 850 // permille
	clearSky     = 350 // permille
	deepNight    = -12_000
	auroraAir    = 0
)

// nightly is a number from 0 to 999 that belongs to one night, for something
// that does not happen every night. A night has the number of the day on which
// it begins.
func (s *State) nightly(what string) int {
	day, fraction := s.calendarDayAt(s.Tick)
	if fraction < 0.5 {
		day--
	}
	h := fnv.New64a()
	h.Write([]byte(what))
	h.Write(binary.LittleEndian.AppendUint64(nil, s.Seed))
	h.Write(binary.LittleEndian.AppendUint64(nil, uint64(day)))
	return int(h.Sum64() % 1000)
}

func (s *State) phenomena(r regionalWeather, sky CelestialSample) []c.Phenomenon {
	var out []c.Phenomenon
	sun, rain := sky.SunElevationMilliDegrees, r.rainMmPerHour()
	if rain >= stormyRain && r.TemperatureDeciC >= stormyAir {
		out = append(out, c.PhenomenonThunder)
	}
	if rain == 0 && r.HumidityPermille >= foggyDamp && r.WindDeciMPS <= stillWind && sun >= -8_000 && sun <= 14_000 {
		out = append(out, c.PhenomenonFog)
	}
	if wet := max(rain, r.PreviousRainMmPerHour); wet > 0 && wet <= rainbowRain && r.TemperatureDeciC > 0 && r.CloudPermille <= rainbowCloud && sun >= 2_000 && sun <= 40_000 {
		out = append(out, c.PhenomenonRainbow)
	}
	if sun <= deepNight && r.CloudPermille <= clearSky && rain == 0 {
		if s.nightly("shooting stars") < 300 {
			out = append(out, c.PhenomenonShootingStars)
		}
		if r.TemperatureDeciC <= auroraAir && s.nightly("northern lights") < 500 {
			out = append(out, c.PhenomenonNorthernLights)
		}
	}
	return out
}
