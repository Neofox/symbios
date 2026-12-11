package world

import (
	"math"

	"symbios/generated/go/contracts"
)

// In weather law v1, midnight at the start of day zero is the northward
// equinox and a new moon. The moon repeats every 28 simulated days,
// independently of the year. Tick zero includes the manifest's clock offset.
const moonPeriodDays = 28

// CelestialSample is derived from the calendar. Phases are in [0,1).
// Climate consumes integer forcing, rounded to the nearest thousandth
// (ties away from zero), so no trigonometric result enters a checkpoint.
type CelestialSample struct {
	DayFraction              float64
	YearFraction             float64
	MoonPhase                float64
	SunElevationMilliDegrees int // [-90000,90000], zero at the horizon
	ClearDaylightPermille    int // [0,1000], incoming light on a horizontal surface
	SeasonalPermille         int // [-1000,1000], hour-independent term of sin(elevation)
}

// calendarDayAt returns the whole day and fractional local day. Divide the
// elapsed integer milliseconds first so late ticks retain sub-day precision.
func (s *State) calendarDayAt(tick contracts.Tick) (int64, float64) {
	elapsed := int64(tick) * s.StepMillis
	length := s.Clock.DayLengthMillis
	day := elapsed / length
	remainder := elapsed % length
	// FMA keeps the sign of the distance from midnight even when adding
	// the two normalized fractions would round to exactly one.
	fromMidnight := math.FMA(s.Clock.StartTimeOfDay, float64(length), float64(remainder-length))
	if fromMidnight >= 0 {
		return day + 1, fromMidnight / float64(length)
	}
	fraction := float64(remainder)/float64(length) + s.Clock.StartTimeOfDay
	return day, min(fraction, math.Nextafter(1, 0))
}

func cyclePhase(day int64, fraction float64, periodDays int64) float64 {
	phase := (float64(day%periodDays) + fraction) / float64(periodDays)
	// A fractional clock offset can leave less than one float64 ulp
	// before midnight. Only the next whole day wraps this cycle.
	return min(phase, math.Nextafter(1, 0))
}

// CelestialAt samples the given world tick without advancing the state. A
// manifest without climate selects the legacy environment and returns false.
func (s *State) CelestialAt(tick contracts.Tick) (CelestialSample, bool) {
	c := s.bundle.manifest.Climate
	if c == nil {
		return CelestialSample{}, false
	}
	day, dayFraction := s.calendarDayAt(tick)
	yearFraction := cyclePhase(day, dayFraction, c.YearLengthDays)
	moonPhase := cyclePhase(day, dayFraction, moonPeriodDays)

	const radiansPerDegree = math.Pi / 180
	sinLat, cosLat := math.Sincos(c.LatitudeDegrees * radiansPerDegree)
	sinDeclination := math.Sin(c.AxialTiltDegrees*radiansPerDegree) * math.Sin(2*math.Pi*yearFraction)
	cosDeclination := math.Sqrt((1 - sinDeclination) * (1 + sinDeclination))
	seasonal := sinLat * sinDeclination
	hourAngle := 2 * math.Pi * (dayFraction - 0.5) // zero at local noon
	sinElevation := min(1, max(-1, seasonal+cosLat*cosDeclination*math.Cos(hourAngle)))
	return CelestialSample{
		DayFraction: dayFraction, YearFraction: yearFraction, MoonPhase: moonPhase,
		SunElevationMilliDegrees: int(math.Round(1000 * math.Asin(sinElevation) / radiansPerDegree)),
		ClearDaylightPermille:    int(math.Round(1000 * max(0, sinElevation))),
		SeasonalPermille:         int(math.Round(1000 * seasonal)),
	}, true
}
