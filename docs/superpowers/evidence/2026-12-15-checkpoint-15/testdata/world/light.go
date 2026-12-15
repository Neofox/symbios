package world

// Diagnostic overlay only. Evaluate the current canopy for an upright,
// two-layer mushroom at the original support, including after it withers.
func (s *State) TrialLightAt(c Cell) (int64, int64) {
	field, ok := s.FieldAt(c)
	if !ok {
		return -1, -1
	}
	return field.LightPermille, s.plantLight(c, 2, "")
}
