package mind_test

import (
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// On its first whole day with real models it sat by the fire for 210 of 223
// minutes: every thought ended in a rest. However often a thought wants one, it is
// up and about for most of the day now, and is told why.
func TestItDoesNotSitAboutAllDay(t *testing.T) {
	t.Parallel()
	told := 0
	l := newLife(t, mind.Birth{Seed: 3}, true, func(q mind.Question) (mind.Answer, contracts.Tick) {
		if q.Layer == mind.Judgement {
			return mind.Answer{Failed: "off"}, 10
		}
		if q.Scene != nil && strings.Contains(strings.Join(q.Scene.News, " "), "Your legs want to do something first") {
			told++
		}
		return mind.Answer{Thought: "The fire.", Inwards: mind.Inwards{Steps: []mind.Wish{{Do: mind.DoExplore, Count: 1}, {Do: mind.DoRest, Count: 10}}}}, 50
	})
	resting, all := 0, 0
	l.over = func() bool {
		if l.mind.Tick > 12_000 && l.mind.View != nil {
			all++
			if s := l.mind.Inner.Steps; len(s) > 0 && s[0].Do == mind.DoRest && s[0].Began > 0 {
				resting++
			}
		}
		return false
	}
	l.run(t, 150_000)
	t.Logf("it sat for %d %% of four hours, and was told %d times to get going", 100*resting/max(1, all), told)
	if 100*resting > 45*all || 100*resting < 10*all || told == 0 {
		t.Errorf("it sat for %d of %d ticks, and was told %d times", resting, all, told)
	}
}

// Without a project it thinks one up with all its might, once in a while and not
// when it has one.
func TestItThinksUpAProject(t *testing.T) {
	t.Parallel()
	for _, takes := range []bool{false, true} {
		var asked []contracts.Tick
		started := false
		l := newLife(t, mind.Birth{Seed: 3}, true, nil)
		l.Think = func(q mind.Question) (mind.Answer, contracts.Tick) {
			if q.Layer == mind.Judgement {
				return mind.Answer{Failed: "off"}, 10
			}
			a := mind.Answer{Thought: "Hm.", Inwards: mind.Inwards{Steps: []mind.Wish{{Do: mind.DoExplore, Count: 2}}}}
			if q.About == mind.Dreaming {
				asked = append(asked, l.mind.Tick)
				if q.Layer != mind.DeepThought || !strings.Contains(q.Scene.Ask, "no project") {
					t.Errorf("it asked %+v", q)
				}
				if takes {
					a.Inwards.Project = &mind.Change{Do: "start", Title: "A ring of stones that hums", Why: "It would like to hear the wind in it."}
				}
			}
			return a, 50
		}
		l.over = func() bool { started = started || l.mind.Inner.Project != nil; return false }
		l.run(t, 200_000)
		want := 4 // twenty-five minutes after it woke, and every hour and a half
		if takes {
			want = 1
		}
		if len(asked) != want || asked[0] < 15_000 || asked[0] > 24_000 || started != takes {
			t.Errorf("takes %v: asked at %v, project %v", takes, asked, started)
		}
	}
}
