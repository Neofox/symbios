package runtime

import "symbios/generated/go/contracts"

// Progress is how far the world is, for a creature's mind (ADR 0028).
type Progress struct {
	Tick contracts.Tick
	// SavedTick is the last tick a restart comes back to: the later of the
	// last event's and the last checkpoint's. Everything up to it will have
	// happened again, exactly so, after a crash. What follows it may never
	// have been.
	SavedTick contracts.Tick
	Cursor    contracts.EventCursor
}

// Progress reports the committed progress, and a channel that closes at the
// next commit that writes an event or a checkpoint.
func (r *Runtime) Progress() (Progress, <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Progress{Tick: r.state.Tick, SavedTick: r.savedTick, Cursor: r.events.Cursor(r.manifest.WorldID)}, r.saved
}

// Beginning is the epoch in which this world first started. It names the
// world for its whole life, over every restart.
func (r *Runtime) Beginning() contracts.Epoch { return r.beginning }

// markSaved records that the store holds everything up to tick, and wakes
// whoever waits for it. Callers hold mu.
func (r *Runtime) markSaved(tick contracts.Tick) {
	r.savedTick = tick
	close(r.saved)
	r.saved = make(chan struct{})
}
