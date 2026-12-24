package world

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	c "symbios/generated/go/contracts"
)

// Works are what a creature makes of its own mind (ADR 0029): words on a sign,
// a picture on an easel, a shape carved from a stone, and a tune played on an
// instrument. The world checks their form and keeps them. What they mean it
// neither knows nor judges.

const (
	inscribeMillis    = 2000 // to begin, then for each letter, cell painted and cell carved
	letterMillis      = 40
	paintMillis       = 30
	carveMillis       = 40
	maxInscribeMillis = 90_000
	maxTuneMillis     = 60_000
	maxPages          = 12
)

// Readable reports whether a text can stand in the world: letters, signs and
// spaces, and line breaks. Control characters say nothing to anybody, and some
// stores refuse them.
func Readable(texts ...*string) bool {
	for _, t := range texts {
		if t != nil && strings.ContainsFunc(*t, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
			return false
		}
	}
	return true
}

// readable is that for all of a work.
func readable(w c.Work) bool {
	for i := range w.Pages {
		if !Readable(&w.Pages[i]) {
			return false
		}
	}
	return Readable(w.Title, w.Words)
}

// ReadableAction is Readable for all that a creature says with an action.
func ReadableAction(p c.ActionParams) bool {
	switch {
	case p.InscribeParams != nil:
		return readable(p.InscribeParams.Work)
	case p.PlayParams != nil:
		return Readable(p.PlayParams.Tune.Title)
	case p.PostLetterParams != nil:
		return Readable(&p.PostLetterParams.Words)
	}
	return true
}

// bears is what can be put on a placed object. It is nil for most.
func (s *State) bears(e *c.Entity) []c.WorkKind {
	if e == nil || e.PlacedItemType == nil {
		return nil
	}
	return s.bundle.workshop.objects[*e.PlacedItemType].Bears
}

// workMillis is how long it takes to make a work, or zero when its form is
// wrong: it needs something to show, a picture with equally long rows, and a
// shape with equally large layers.
func workMillis(w c.Work) int64 {
	ms, some := int64(0), false
	if !readable(w) {
		return 0
	}
	if w.Words != nil {
		if strings.TrimSpace(*w.Words) == "" {
			return 0
		}
		ms, some = letterMillis*int64(utf8.RuneCountInString(*w.Words)), true
	}
	for _, page := range w.Pages {
		if strings.TrimSpace(page) == "" {
			return 0
		}
		ms, some = ms+letterMillis*int64(utf8.RuneCountInString(page)), true
	}
	if w.Picture != nil {
		n, ok := painted(w.Picture, len(w.Picture[0]))
		if !ok || n == 0 {
			return 0
		}
		ms, some = ms+paintMillis*n, true
	}
	if w.Shape != nil {
		all := int64(0)
		for _, layer := range w.Shape {
			n, ok := painted(layer, len(w.Shape[0][0]))
			if !ok || len(layer) != len(w.Shape[0]) || len(w.Shape[0][0]) > 16 {
				return 0
			}
			all += n
		}
		if all == 0 {
			return 0
		}
		ms, some = ms+carveMillis*all, true
	}
	if !some {
		return 0
	}
	return min(inscribeMillis+ms, maxInscribeMillis)
}

// painted counts the cells that are not bare, in rows that are all width long.
func painted(rows []c.PaintRow, width int) (n int64, ok bool) {
	for _, row := range rows {
		if len(row) != width {
			return 0, false
		}
		n += int64(len(row) - strings.Count(string(row), "."))
	}
	return n, true
}

// fits reports whether an object that bears these kinds can hold the work.
func fits(bears []c.WorkKind, w c.Work) bool {
	return (w.Words == nil || slices.Contains(bears, c.WorkKindWords)) &&
		(w.Pages == nil || slices.Contains(bears, c.WorkKindPages)) &&
		(w.Picture == nil || slices.Contains(bears, c.WorkKindPicture)) &&
		(w.Shape == nil || slices.Contains(bears, c.WorkKindShape))
}

// workTitle is what one sees of a work from afar.
func workTitle(w *c.Work) *string {
	if w == nil {
		return nil
	}
	title := "without a title"
	if w.Title != nil {
		title = *w.Title
	} else if w.Words != nil {
		title = *w.Words
	} else if len(w.Pages) > 0 {
		title = w.Pages[0]
	}
	return new(cutRunes(title, maxLabelRunes))
}

func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// objectInReach is a placed object that the actor sees and reaches.
func (s *State) objectInReach(actor *c.Entity, id c.EntityID, kind c.ActionKind) (*c.Entity, c.ActionReasonCode) {
	if !slices.ContainsFunc(s.visibleEntities(*actor), func(v c.ObservedEntity) bool { return v.EntityID == id }) {
		return nil, c.ActionReasonCodeUnknownTarget
	}
	e := s.Entity(id)
	if box, err := s.bundle.entityBox(*e); err != nil || !s.inHarvestReach(actor.Transform.Position, kind, box) {
		return nil, c.ActionReasonCodeTargetOutOfRange
	}
	return e, ""
}

func (s *State) planInscribe(actor *c.Entity, p *c.InscribeParams) (*c.Entity, c.ActionReasonCode) {
	e, why := s.objectInReach(actor, p.TargetEntityID, c.ActionKindInscribe)
	if why != "" {
		return nil, why
	}
	if bears := s.bears(e); len(bears) == 0 || !fits(bears, p.Work) {
		return nil, c.ActionReasonCodeNotASurface
	}
	if len(p.Work.Pages) > 0 && e.Work != nil && len(e.Work.Pages)+len(p.Work.Pages) > maxPages {
		return nil, c.ActionReasonCodePreconditionFailed // the book is full
	}
	return e, ""
}

func admitInscribe(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	p := cmd.Action.InscribeParams
	ms := workMillis(p.Work)
	if ms == 0 {
		return 0, c.ActionReasonCodeInvalidParams
	}
	if _, why := s.planInscribe(actor, p); why != "" {
		return 0, why
	}
	return ms, ""
}

func inscribeTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	return s.entityPivot(cmd.Action.InscribeParams.TargetEntityID)
}

// entityPivot is where an object stands, while it does.
func (s *State) entityPivot(id c.EntityID) *c.Vec3 {
	if e := s.Entity(id); e != nil {
		return new(e.Transform.Position)
	}
	return nil
}

func completeInscribe(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	p := cmd.Action.InscribeParams
	e, why := s.planInscribe(actor, p)
	if why != "" {
		return why
	}
	work := copyWork(&p.Work)
	if was := e.Work; was != nil && len(work.Pages) > 0 { // a book grows, page by page
		work.Pages = append(slices.Clone(was.Pages), work.Pages...)
		if work.Title == nil {
			work.Title = copyPtr(was.Title)
		}
	}
	e.Work = work
	correlation := c.CorrelationID(cmd.CommandID)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{actor.ID, e.ID}, CorrelationID: &correlation,
		Payload: c.WorldEventPayload{WorkChangedEvent: &c.WorkChangedEvent{EntityID: e.ID, Work: *copyWork(work)}}})
	return ""
}

// tuneMillis is how long a tune lasts, or zero when that is too long or it
// has no note at all.
func tuneMillis(t c.Tune) int64 {
	eighths, notes := int64(0), 0
	for _, n := range t.Notes {
		eighths += n.Eighths
		if n.Pitch != nil {
			notes++
		}
	}
	if ms := eighths * t.EighthMillis; notes > 0 && ms <= maxTuneMillis && Readable(t.Title) {
		return ms
	}
	return 0
}

func (b *Bundle) instrument(item c.Slug) bool {
	rule, ok := b.itemRule(item)
	return ok && rule.Instrument != nil && *rule.Instrument
}

func admitPlay(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	p := cmd.Action.PlayParams
	switch ms := tuneMillis(p.Tune); {
	case itemCount(actor.Inventory, p.ItemType) == 0:
		return 0, c.ActionReasonCodeInsufficientResources
	case !s.bundle.instrument(p.ItemType):
		return 0, c.ActionReasonCodeNotAnInstrument
	case ms == 0:
		return 0, c.ActionReasonCodeInvalidParams
	default:
		return ms, ""
	}
}

// A tune changes nothing. Whoever is near has heard it.
func completePlay(*State, *c.Entity, c.ActionCommand, *StepOutput) c.ActionReasonCode { return "" }

// checkWork verifies the work on a restored or inserted entity.
func (s *State) checkWork(e *c.Entity) bool {
	return e.Work == nil || e.PlacedItemType != nil && workMillis(*e.Work) > 0 && fits(s.bears(e), *e.Work)
}
