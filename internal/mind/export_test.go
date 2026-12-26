package mind

import "symbios/generated/go/contracts"

// WatersOf shows the tests what a word for water means to one who goes there.
func WatersOf(k *Known, word string) string { return k.waters(word, DoGo) }

// FamilyOf includes the distinction between bare and bearing kinds.
func FamilyOf(k *Known, name string) string { return k.sort(name) }

// QuestionAfterMaking gives a copy of a mind the result of one craft.
// It is free to ask again, with no competing task or guess from a model.
func QuestionAfterMaking(m *Mind, r contracts.Recipe) *Question {
	item := r.Outputs[0]
	m.Tick += m.ticks(int64(r.DurationMillis))
	m.Known.learn(Idea{Verb: Make, Kind: string(item.ItemType), Recipe: string(r.RecipeID)},
		Good, []Stack{{string(item.ItemType), item.Quantity}}, m.Tick, m.ticks(m.patience()))
	m.Thinking, m.Inner = Thinking{}, Inner{At: m.Tick}
	clear(m.Known.Hunches)
	m.wonder(contracts.Observation{
		Tick: m.Tick, Environment: contracts.Environment{Daylight: 1, TimeOfDay: 0.5},
		Self: contracts.SelfState{Inventory: &contracts.Inventory{Capacity: 16, Items: r.Outputs}},
	})
	return m.question
}
