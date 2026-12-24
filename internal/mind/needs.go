package mind

import (
	"strings"

	"symbios/generated/go/contracts"
)

// Its body (C23, ADR 0032). It gets hungry, thirsty and tired, and nothing worse.
// It is told so in words when that changes, and then only now and then. When its
// thoughts are elsewhere its hands see to the simplest of it in passing: they eat
// what it carries and knows to be good, and drink where it has drunk before.

// Wants are how much its body misses each of the three: 0 nothing, 1 some, 2 a lot.
type Wants struct {
	Food   int `json:"food,omitzero"`
	Water  int `json:"water,omitzero"`
	Energy int `json:"energy,omitzero"`
	// Told is when it last heard of them, and Later until when its hands leave
	// it alone after they saw to something.
	Told  contracts.Tick `json:"told,omitzero"`
	Later contracts.Tick `json:"later,omitzero"`
}

const (
	needLow    = 0.30 // from here down it feels it
	needEmpty  = 0.10 // and from here down badly
	needFine   = 0.45 // from here up it has forgotten about it
	needEnough = 0.80 // so far its hands go on eating or drinking

	againMillis = 40 * 60_000 // between two reminders
	tendMillis  = 15 * 60_000 // between two times that its hands see to something
	mostBites   = 6
)

func misses(had int, need contracts.UnitInterval) int {
	switch {
	case need < needEmpty:
		return 2
	case need < needLow || had > 0 && need < needFine:
		return 1
	}
	return 0
}

var wantWords = map[string][3]string{
	"food":   {"You are not hungry any more.", "You are getting hungry.", "You are very hungry."},
	"water":  {"You are not thirsty any more.", "You are getting thirsty.", "You are very thirsty."},
	"energy": {"You are rested.", "You are getting tired.", "You are very tired."},
}

// feelsBody takes in what its body says at a look.
func (m *Mind) feelsBody(o contracts.Observation) {
	w, n := &m.Inner.Wants, o.Self.Body.Needs
	for _, x := range []struct {
		name string
		had  *int
		now  int
	}{{"food", &w.Food, misses(w.Food, n.Satiety)}, {"water", &w.Water, misses(w.Water, n.Hydration)}, {"energy", &w.Energy, misses(w.Energy, n.Energy)}} {
		if x.now != *x.had {
			// From very hungry to hungry is no news.
			if x.now == 0 || x.now > *x.had {
				m.heard("%s", wantWords[x.name][x.now])
				w.Told = m.Tick
			}
			*x.had = x.now
		}
	}
}

// bodySays is what its body has to say in a thought, now and then.
func (m *Mind) bodySays() string {
	w := m.Inner.Wants
	if m.Tick-w.Told < m.ticks(againMillis) {
		return ""
	}
	var all []string
	for _, x := range []struct {
		n     int
		words [3]string
	}{{w.Food, [3]string{"", "hungry", "very hungry"}}, {w.Water, [3]string{"", "thirsty", "very thirsty"}}, {w.Energy, [3]string{"", "tired", "very tired"}}} {
		if x.n > 0 {
			all = append(all, x.words[x.n])
		}
	}
	if len(all) == 0 {
		return ""
	}
	return "you are " + and(all)
}

// enough says that it need not go on eating or drinking.
func enough(o contracts.Observation, do Deed) bool {
	n := o.Self.Body.Needs
	return do == DoEat && n.Satiety >= needEnough || do == DoDrink && n.Hydration >= needEnough
}

// tends puts a meal or a drink before its next step when its body misses one.
// Its thoughts have no say in that, as in its breaks.
func (m *Mind) tends(o contracts.Observation, seen []thing) {
	in := &m.Inner
	w := &in.Wants
	// From a rest it gets up, and goes on with it after.
	between := len(in.Steps) == 0 || in.Steps[0].Began == 0 || in.Steps[0].Do == DoRest || in.Steps[0].Do == DoBuild && len(m.Known.Scaffold) == 0
	if w.Food == 0 && w.Water == 0 || !between || m.Tick < w.Later {
		return
	}
	var care []Step
	if w.Water > 0 {
		if id, kind := m.drinkingPlace(o, seen); id != "" {
			care = append(care, Step{Do: DoDrink, Thing: id, Kind: kind, Count: 4, By: BuiltIn, Care: true})
		}
	}
	if w.Food > 0 {
		if item := m.meal(o); item != "" {
			care = append(care, Step{Do: DoEat, Kind: item, Count: mostBites, By: BuiltIn, Care: true})
		} else if item := m.larder(o); item != "" {
			care = append(care, Step{Do: DoGet, Kind: item, Count: 4, By: BuiltIn, Care: true}, Step{Do: DoEat, Kind: item, Count: 4, By: BuiltIn, Care: true})
		}
	}
	if len(care) == 0 {
		return
	}
	w.Later = m.Tick + m.ticks(tendMillis)
	in.Steps = append(care, in.Steps...)
}

// tendedInVain leaves a place alone that gave it nothing, and lets its hands
// look for another one soon.
func (m *Mind) tendedInVain(thing string) {
	if thing != "" {
		m.Known.Avoid[thing] = m.Tick + m.ticks(20*60_000)
	}
	m.Inner.Wants.Later = m.Tick + m.ticks(60_000)
}

// meal is the food in its pack that it knows to be good: the most of one kind.
func (m *Mind) meal(o contracts.Observation) string {
	best, most := "", int64(0)
	if o.Self.Inventory == nil {
		return ""
	}
	for _, i := range o.Self.Inventory.Items {
		if n := held(o, string(i.ItemType)); m.Known.good(string(i.ItemType), Eat) && (n > most || n == most && string(i.ItemType) < best) {
			best, most = string(i.ItemType), n
		}
	}
	return best
}

// larder is a food that it knows where to find: what it saw last to be taken.
func (m *Mind) larder(o contracts.Observation) string {
	best, near := "", 12_000
	for id, p := range m.Known.Places { // in any order: the nearest is the nearest
		for _, item := range p.Had {
			if cm := distance(o.Self.Transform.Position, p.At); !p.Bared && m.Known.Avoid[id] <= m.Tick && m.Known.good(item, Eat) && (cm < near || cm == near && item < best) {
				best, near = item, cm
			}
		}
	}
	return best
}

// drinkingPlace is the nearest water of a kind that it has drunk from.
func (m *Mind) drinkingPlace(o contracts.Observation, seen []thing) (string, string) {
	best, kind, near := "", "", 15_000
	near += icedFar
	weigh := func(id, of string, cm int, ice bool) {
		if cm > 15_000 {
			return
		}
		if ice { // open water farther off is less work
			cm += icedFar
		}
		if m.Known.good(of, Drink) && m.Known.Avoid[id] <= m.Tick && (cm < near || cm == near && id < best) {
			best, kind, near = id, of, cm
		}
	}
	sight := map[string]bool{}
	for _, t := range seen {
		if t.water != nil {
			sight[t.id] = true
			weigh(t.id, t.kind, t.cm, t.iced())
		}
	}
	for id, p := range m.Known.Places { // in any order
		if strings.HasPrefix(p.Kind, "water.") && !sight[id] {
			weigh(id, p.Kind, distance(o.Self.Transform.Position, p.At), m.icedOver(p))
		}
	}
	return best, kind
}

// good says whether it has tried a kind and found it good.
func (k *Known) good(kind string, v Verb) bool {
	have := k.Kinds[kind]
	return have != nil && have.Tried[v] == Good
}

// tired says that it takes things easier.
func (m *Mind) tired() bool { return m.Inner.Wants.Energy > 0 }

// dusky is when the light begins to go: early enough for bed when it is tired.
func dusky(o contracts.Observation) bool {
	return o.Environment.TimeOfDay > 0.6 && o.Environment.Daylight < 0.3
}
