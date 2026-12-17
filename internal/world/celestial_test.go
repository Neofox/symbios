package world

import (
	"math"
	"testing"

	"symbios/generated/go/contracts"
)

// A 60-second day with 100 ms steps gives exactly 600 samples per day.
const celestialDayTicks contracts.Tick = 600

func celestialWorld(t *testing.T, yearDays int64, latitude, tilt, start float64) *State {
	t.Helper()
	b := *navFloor(t, 16).bundle
	b.manifest.Clock.DayLengthMillis = 60_000
	b.manifest.Clock.StartTimeOfDay = start
	b.manifest.Climate = law1Climate(yearDays, latitude, tilt)
	s, err := NewState(&b, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func celestialSampleAt(t *testing.T, s *State, tick contracts.Tick) CelestialSample {
	t.Helper()
	return s.CelestialAt(tick)
}

func TestCelestialEquinoxMidnightAndNoon(t *testing.T) {
	// The northward equinox is at midnight. A 61-day year places the
	// southward equinox at exactly noon, half a year later.
	s := celestialWorld(t, 61, 40, 25, 0)
	midnight := celestialSampleAt(t, s, 0)
	if midnight.DayFraction != 0 || midnight.YearFraction != 0 || midnight.MoonPhase != 0 ||
		midnight.SunElevationMilliDegrees != -50_000 || midnight.ClearDaylightPermille != 0 || midnight.SeasonalPermille != 0 {
		t.Fatal(midnight)
	}
	noon := celestialSampleAt(t, s, 61*celestialDayTicks/2)
	if noon.DayFraction != 0.5 || noon.YearFraction != 0.5 ||
		noon.SunElevationMilliDegrees != 50_000 || noon.ClearDaylightPermille != 766 || noon.SeasonalPermille != 0 {
		t.Fatal(noon)
	}
}

func TestCelestialSummerAndWinter(t *testing.T) {
	s := celestialWorld(t, 60, 40, 25, 0)
	litTicks := func(day contracts.Tick) int {
		lit := 0
		for offset := range celestialDayTicks {
			v := celestialSampleAt(t, s, day*celestialDayTicks+offset)
			if v.ClearDaylightPermille > 0 {
				lit++
			}
		}
		return lit
	}
	summer, winter := litTicks(15), litTicks(45)
	if summer <= int(celestialDayTicks/2) || winter >= int(celestialDayTicks/2) {
		t.Fatalf("daylight occupied %d ticks in summer and %d in winter, per %d-tick day", summer, winter, celestialDayTicks)
	}
	for _, tc := range []struct {
		day      contracts.Tick
		seasonal int
	}{{15, 272}, {45, -272}} {
		if got := celestialSampleAt(t, s, tc.day*celestialDayTicks).SeasonalPermille; got != tc.seasonal {
			t.Fatalf("day %d seasonal forcing %d, want %d", tc.day, got, tc.seasonal)
		}
	}
}

func TestCelestialCalendarSeamsAndMoonPeriod(t *testing.T) {
	s := celestialWorld(t, 60, 40, 25, 0.75)
	yearStart := 60*celestialDayTicks - 3*celestialDayTicks/4
	before := celestialSampleAt(t, s, yearStart-1)
	at := celestialSampleAt(t, s, yearStart)
	after := celestialSampleAt(t, s, yearStart+1)
	if at.DayFraction != 0 || at.YearFraction != 0 || at.MoonPhase != 4.0/28 ||
		before.DayFraction < 0.99 || before.YearFraction < 0.99 || after.DayFraction <= 0 || after.YearFraction <= 0 {
		t.Fatalf("year seam %+v → %+v → %+v", before, at, after)
	}
	if before.MoonPhase >= at.MoonPhase || after.MoonPhase <= at.MoonPhase ||
		math.Abs(after.YearFraction-(1-before.YearFraction)) > 1e-14 ||
		math.Abs(float64(after.SunElevationMilliDegrees-before.SunElevationMilliDegrees)) > 20 {
		t.Fatalf("discontinuous through year seam %+v → %+v → %+v", before, at, after)
	}
	for _, tick := range []contracts.Tick{0, 149, 150, 151, yearStart - 1, yearStart, yearStart + 1, 90_071_992_547_409} {
		s.Tick = tick
		v := celestialSampleAt(t, s, tick)
		if v.DayFraction != s.TimeOfDay() || v.MoonPhase != celestialSampleAt(t, s, tick+28*celestialDayTicks).MoonPhase {
			t.Fatalf("tick %d: sample %+v, clock %v", tick, v, s.TimeOfDay())
		}
	}
}

func TestCelestialZeroTiltAndPolarLatitude(t *testing.T) {
	flat := celestialWorld(t, 60, 0, 0, 0)
	for _, day := range []contracts.Tick{0, 15, 30, 45} {
		noon := celestialSampleAt(t, flat, (2*day+1)*celestialDayTicks/2)
		if noon.SunElevationMilliDegrees != 90_000 || noon.ClearDaylightPermille != 1_000 || noon.SeasonalPermille != 0 {
			t.Fatalf("equatorial noon on day %d: %+v", day, noon)
		}
	}
	for _, latitude := range []float64{-90, 90} {
		tilted := celestialWorld(t, 60, latitude, 90, 0)
		for _, tick := range []contracts.Tick{15 * celestialDayTicks, 45 * celestialDayTicks} {
			day := (latitude > 0) == (tick == 15*celestialDayTicks)
			v := celestialSampleAt(t, tilted, tick)
			if day && (v.ClearDaylightPermille != 1_000 || v.SunElevationMilliDegrees != 90_000) ||
				!day && (v.ClearDaylightPermille != 0 || v.SunElevationMilliDegrees != -90_000) {
				t.Fatalf("polar solstice at latitude %g, tick %d: %+v", latitude, tick, v)
			}
		}
	}
}

func TestCelestialPhasesStayBelowOne(t *testing.T) {
	s := celestialWorld(t, 28, 40, 25, math.Nextafter(1, 0))
	tick := 27 * celestialDayTicks
	before, after := celestialSampleAt(t, s, tick), celestialSampleAt(t, s, tick+1)
	if before.DayFraction >= 1 || before.YearFraction >= 1 || before.MoonPhase >= 1 ||
		before.YearFraction < 0.999 || before.MoonPhase < 0.999 || after.YearFraction > 0.001 || after.MoonPhase > 0.001 {
		t.Fatalf("year and moon at their last sub-tick: %+v → %+v", before, after)
	}
}

func TestCelestialMidnightCarryUsesUnroundedOffset(t *testing.T) {
	last := math.Nextafter(1, 0)
	later := math.Nextafter(0.25, 1)
	for _, tc := range []struct {
		name                               string
		start, wantDay, wantYear, wantMoon float64
	}{
		{"before", math.Nextafter(0.25, 0), last, last, last},
		{"at", 0.25, 0, 0, 0},
		{"after", later, later - 0.25, (later - 0.25) / 60, (later - 0.25) / 28},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := celestialWorld(t, 60, 40, 25, tc.start)
			// At either boundary exactly three quarters of the last day
			// have elapsed before the authored clock offset is added.
			s.Tick = 35_850
			year := celestialSampleAt(t, s, s.Tick)
			if s.TimeOfDay() != tc.wantDay || year.DayFraction != tc.wantDay || year.YearFraction != tc.wantYear {
				t.Errorf("year boundary at tick %d: clock %.18g sample %+v, want day %.18g year %.18g", s.Tick, s.TimeOfDay(), year, tc.wantDay, tc.wantYear)
			}
			s.Tick = 16_650
			moon := celestialSampleAt(t, s, s.Tick)
			if moon.DayFraction != tc.wantDay || moon.MoonPhase != tc.wantMoon {
				t.Errorf("moon boundary at tick %d: sample %+v, want day %.18g moon %.18g", s.Tick, moon, tc.wantDay, tc.wantMoon)
			}
		})
	}
}

func TestCelestialCheckpointAndArbitraryTick(t *testing.T) {
	s := celestialWorld(t, 60, 40, 25, 0.25)
	s.Tick = 43*celestialDayTicks + 17
	initial := hash(t, s)
	cp, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(cp, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	for _, tick := range []contracts.Tick{s.Tick, s.Tick + 1, 0, 76 * celestialDayTicks} {
		if got, want := celestialSampleAt(t, r, tick), celestialSampleAt(t, s, tick); got != want {
			t.Fatalf("tick %d: restored %+v, original %+v", tick, got, want)
		}
	}
	if hash(t, s) != initial || hash(t, r) != initial {
		t.Fatal("sampling changed the authoritative state")
	}
}

func TestDayLength(t *testing.T) {
	s := celestialWorld(t, 60, 40, 25, 0)
	for _, tc := range []struct {
		day       contracts.Tick
		want, tol int
		shorten   bool
		check     bool
	}{
		{0, 500, 2, false, false}, {15, 628, 3, false, false}, {45, 372, 3, false, false},
		{20, 0, 0, true, true}, {50, 0, 0, false, true},
	} {
		sky := s.CelestialAt(tc.day * celestialDayTicks)
		if tc.check {
			if sky.DaysShortening() != tc.shorten {
				t.Errorf("day %d: DaysShortening %t, want %t", tc.day, sky.DaysShortening(), tc.shorten)
			}
			continue
		}
		if d := sky.DayLengthPermille - tc.want; d < -tc.tol || d > tc.tol {
			t.Errorf("day %d: day length %d, want %d±%d", tc.day, sky.DayLengthPermille, tc.want, tc.tol)
		}
	}
	sky := s.CelestialAt(15 * celestialDayTicks) // y = 0.25
	if sky.YearHarmonicPermille != [2][2]int{{1000, 0}, {0, -1000}} {
		t.Errorf("harmonics at a quarter year: %v", sky.YearHarmonicPermille)
	}
}
