package mind_test

import (
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// It is told of a rainbow once, and does not see one through its roof.
func TestItLooksUp(t *testing.T) {
	t.Parallel()
	yes := true
	for _, roof := range []*bool{nil, &yes} {
		told, now := 0, ""
		s := script(t, nil, func(q mind.Question) mind.Answer {
			now = q.Scene.Time
			for _, n := range q.Scene.News {
				if strings.Contains(n, "rainbow") {
					told++
				}
			}
			return steps(mind.Wish{Do: mind.DoExplore, Count: 1})(q)
		})
		s.l.alters = func(o *contracts.Observation) {
			o.Self.Warmth = &contracts.FeltWarmth{FeltCelsius: 12, Roofed: roof}
			o.Environment.Phenomena = []contracts.Phenomenon{contracts.PhenomenonRainbow}
		}
		s.l.over = func() bool { return s.n >= 4 }
		s.l.run(t, 9000)
		if want := map[bool]int{true: 1, false: 0}[roof == nil]; told != want || strings.Contains(now, "rainbow") != (roof == nil) {
			t.Errorf("under a roof %v: told %d times, and now it is %q", roof != nil, told, now)
		}
	}
}

// For lights in the night sky it gets up, goes out, looks for some minutes, has
// a thought about it, and goes back to bed.
func TestItGetsUpForTheNightSky(t *testing.T) {
	t.Parallel()
	var asked []string
	l := newLife(t, mind.Birth{Seed: 3}, true, func(q mind.Question) (mind.Answer, contracts.Tick) {
		if q.About == mind.Gazing {
			asked = append(asked, strings.Join(q.Scene.News, " "))
			return mind.Answer{Thought: "Who lit that?", Inwards: mind.Inwards{Said: "Oh.", Steps: []mind.Wish{{Do: mind.DoExplore}}}}, 50
		}
		return mind.Answer{Failed: "off"}, 50
	})
	from, to := contracts.Tick(330_000), contracts.Tick(350_000)
	l.alters = func(o *contracts.Observation) {
		if o.Tick > from && o.Tick < to {
			o.Environment.Phenomena = []contracts.Phenomenon{contracts.PhenomenonNorthernLights}
		} else {
			o.Environment.Phenomena = nil
		}
	}
	l.run(t, 372_000)
	gazed, slept, home := 0, false, false
	for i, d := range l.ideas {
		switch {
		case d.Verb == mind.Gaze:
			gazed++
		case gazed > 0 && d.Verb == mind.Home:
			home = true
		case gazed > 0 && d.Verb == mind.Sleep:
			slept = true
		}
		if d.Verb == mind.Gaze && (l.since[i] < from || l.since[i] > to+600) {
			t.Errorf("it gazes at an empty sky at %d", l.since[i])
		}
	}
	bed := false
	for _, p := range l.mind.Known.Places {
		bed = bed || p.Bed && p.Went > 0
	}
	t.Logf("it gazed %d times, went home %v, has a bed %v, slept %v, and was asked %q", gazed, home, bed, slept, asked)
	if gazed < 5 || gazed > 40 || !slept || len(asked) != 1 || !strings.Contains(asked[0], "curtains of green") {
		t.Errorf("it gazed %d times, slept after it %v, and was asked %d times", gazed, slept, len(asked))
	}
}
