package mind

import (
	"slices"

	"symbios/generated/go/contracts"
)

// paintingSurface picks what to put a picture on when the creature hasn't
// named anything and no blank surface stands nearby. The invitation reflects
// what it has or has learnt. Without either, it can still wish for an easel.
func (m *Mind) paintingSurface(o contracts.Observation) (item, invitation string) {
	switch {
	case held(o, easel) > 0:
		return easel, "you carry an empty easel, and nothing painted on it"
	case held(o, flag) > 0:
		return flag, "you carry a blank flag. What might you paint on it?"
	}
	for _, kind := range []string{easel, flag} {
		if m.recipeHere(o, kind) != nil {
			return kind, "you could make " + pictureSurfaceName(kind) + " here. What would you paint on it?"
		}
	}
	for _, kind := range []string{easel, flag} {
		k := m.Known.maker(kind)
		if k == nil || k.Worked == 0 || k.Row >= 3 || m.Known.Avoid[k.Recipe] > m.Tick {
			continue
		}
		if slices.ContainsFunc(k.Needs, func(n Need) bool { return held(o, n.Item) > 0 }) {
			return kind, "you have some of what you once used to make " + pictureSurfaceName(kind) + " to paint on"
		}
	}
	return easel, ""
}

func pictureSurfaceName(kind string) string {
	if kind == flag {
		return "a flag"
	}
	return "an easel"
}

// An experiment with colour can occur to it before it has seen a recipe.
// No combination or expected result is given away.
func (m *Mind) paintingIdea(o contracts.Observation, seen []thing) string {
	for _, t := range seen {
		if t.entity != nil && t.entity.WorkTitle == nil && m.Known.Avoid[t.id] <= m.Tick && slices.Contains(t.entity.Bears, contracts.WorkKindPicture) {
			return "here stands " + pictureSurfaceName(t.kind) + " with nothing painted on it"
		}
	}
	if _, idea := m.paintingSurface(o); idea != "" {
		return idea
	}
	switch {
	case held(o, "material.dye") > 0:
		return "you have dye. What could you make to paint on?"
	case m.recipeHere(o, "material.dye") != nil:
		return "you could make dye here. What might you paint with it?"
	case held(o, "material.berry") > 0 || held(o, "material.herb") > 0 || held(o, "material.mushroom") > 0:
		return "could anything you have gathered leave a colour for a picture?"
	}
	return ""
}
