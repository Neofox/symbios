package mind

// Character is the mind's few leanings, each from 0 to 1000. They are drawn
// once and never change (C7). They only tip the scales between ideas: tastes,
// habits and interests come from what it lives.
type Character struct {
	// Curious: how much something unfamiliar draws it.
	Curious int `json:"curious"`
	// Careful: how long it watches something unfamiliar before it goes near,
	// and how little it likes to go far or into the dark.
	Careful int `json:"careful"`
	// Patient: how long it stays with what it went to see, and how soon it tries again
	// what did not work.
	Patient int `json:"patient"`
	// Playful: how much it does for no use at all.
	Playful int `json:"playful"`
}

// drawCharacter keeps every draw livable: none is so little curious that it
// sits still for life, and none knows a leaning only at its extremes.
func drawCharacter(m *Mind) Character {
	between := func(lo, hi int) int { return lo + m.chance(hi-lo+1) }
	return Character{Curious: between(400, 950), Careful: between(100, 900), Patient: between(100, 900), Playful: between(100, 900)}
}

// patience is how long, in milliseconds, it leaves alone what did not work:
// ten minutes for the least patient, two for the most.
func (m *Mind) patience() int64 { return 600_000 - 480*int64(m.Character.Patient) }
