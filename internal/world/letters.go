package world

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	c "symbios/generated/go/contracts"
)

// Letters go between the creatures and their visitors through a letter box
// (ADR 0029). A creature walks to it to post one, and to read what came. A
// visitor's letter is an input from outside, like a mind that connects: it
// changes nothing but the box, and commands nobody.

const (
	maxLetters    = 200 // the world keeps the last ones; the event log keeps all
	maxUnread     = 20  // a visitor's letters that wait to be read
	lettersAtOnce = 4   // that a creature takes out and reads in one go
	postMillis    = 2000
	maxPostMillis = 25_000
)

var (
	// ErrNoLetterBox: nowhere in this world could a letter arrive.
	ErrNoLetterBox = errors.New("world: there is no letter box")
	// ErrLetterBoxFull: the creatures have not read the last ones yet.
	ErrLetterBoxFull = errors.New("world: the letter box is full")
	// ErrNoLetter: it says nothing, or nothing that one could read.
	ErrNoLetter = errors.New("world: there is nothing to read in the letter")
)

// savedLetters is the box of the whole world: every letter box opens on it.
type savedLetters struct {
	Next    int64      `json:"next"` // the number of the next letter
	Letters []c.Letter `json:"letters"`
}

func (l *savedLetters) UnmarshalJSON(data []byte) error {
	type wire savedLetters
	return decodeCompleteRecord(data, (*wire)(l), "letters")
}

func (s *State) letterBox(e *c.Entity) bool {
	if e == nil || e.PlacedItemType == nil {
		return false
	}
	box := s.bundle.workshop.objects[*e.PlacedItemType].LetterBox
	return box != nil && *box
}

func (s *State) hasLetterBox() bool {
	return slices.ContainsFunc(s.order, func(id c.EntityID) bool { return s.letterBox(s.entities[id]) })
}

// lastLetterBox reports whether e is the only letter box there is. Nobody can
// carry that one off: the visitors would have no way left to the creatures.
func (s *State) lastLetterBox(e *c.Entity) bool {
	return s.letterBox(e) && !slices.ContainsFunc(s.order, func(id c.EntityID) bool { return id != e.ID && s.letterBox(s.entities[id]) })
}

func waits(l c.Letter) bool { return l.From == c.LetterFromVisitor && l.ReadTick == nil }

func (s *State) unread() int {
	n := 0
	for _, l := range s.letters.Letters {
		if waits(l) {
			n++
		}
	}
	return n
}

// Letters returns the kept letters, oldest first.
func (s *State) Letters() []c.Letter { return slices.Clone(s.letters.Letters) }

// putLetter numbers a letter and keeps it. When there are too many, the oldest
// one goes that nobody waits to read.
func (s *State) putLetter(l c.Letter, actor *c.EntityID, correlation *c.CorrelationID, out *StepOutput) c.Letter {
	l.ID, l.WrittenTick = s.letters.Next, s.Tick
	s.letters.Next++
	s.letters.Letters = append(slices.Clone(s.letters.Letters), l)
	if len(s.letters.Letters) > maxLetters {
		i := slices.IndexFunc(s.letters.Letters, func(l c.Letter) bool { return !waits(l) })
		s.letters.Letters = slices.Delete(s.letters.Letters, i, i+1)
	}
	d := EventDraft{ActorID: actor, SubjectIDs: []c.EntityID{}, CorrelationID: correlation,
		Payload: c.WorldEventPayload{LetterPostedEvent: &c.LetterPostedEvent{Letter: l}}}
	if actor != nil {
		d.SubjectIDs = append(d.SubjectIDs, *actor)
	}
	out.Emit(d)
	return l
}

// RefuseLetter says why a visitor's letter cannot be delivered now, if so.
func (s *State) RefuseLetter(n c.NewLetter) error {
	switch {
	case strings.TrimSpace(n.Words) == "" || !Readable(n.Name, &n.Words):
		return ErrNoLetter
	case !s.hasLetterBox():
		return ErrNoLetterBox
	case s.unread() >= maxUnread:
		return ErrLetterBoxFull
	}
	return nil
}

// DeliverLetter puts a visitor's letter into the box, now.
func (s *State) DeliverLetter(n c.NewLetter, out *StepOutput) (c.Letter, error) {
	if err := s.RefuseLetter(n); err != nil {
		return c.Letter{}, err
	}
	return s.putLetter(c.Letter{From: c.LetterFromVisitor, Name: copyPtr(n.Name), Words: n.Words}, nil, nil, out), nil
}

func letterPostMillis(words string) int64 {
	if strings.TrimSpace(words) == "" || !Readable(&words) {
		return 0
	}
	return min(postMillis+letterMillis*int64(utf8.RuneCountInString(words)), maxPostMillis)
}

func (s *State) planPost(actor *c.Entity, id c.EntityID) c.ActionReasonCode {
	e, why := s.objectInReach(actor, id, c.ActionKindPostLetter)
	if why == "" && !s.letterBox(e) {
		return c.ActionReasonCodeNotALetterBox
	}
	return why
}

func admitPost(s *State, actor *c.Entity, cmd c.ActionCommand) (int64, c.ActionReasonCode) {
	p := cmd.Action.PostLetterParams
	ms := letterPostMillis(p.Words)
	if ms == 0 {
		return 0, c.ActionReasonCodeInvalidParams
	}
	if why := s.planPost(actor, p.TargetEntityID); why != "" {
		return 0, why
	}
	return ms, ""
}

func postTarget(s *State, cmd c.ActionCommand) *c.Vec3 {
	return s.entityPivot(cmd.Action.PostLetterParams.TargetEntityID)
}

func completePost(s *State, actor *c.Entity, cmd c.ActionCommand, out *StepOutput) c.ActionReasonCode {
	p := cmd.Action.PostLetterParams
	if why := s.planPost(actor, p.TargetEntityID); why != "" {
		return why
	}
	correlation := c.CorrelationID(cmd.CommandID)
	s.putLetter(c.Letter{From: c.LetterFromCreature, CreatureID: copyPtr(&actor.ID), Words: p.Words}, &actor.ID, &correlation, out)
	return ""
}

// readLetters takes the oldest letters that wait out of the box, for a
// creature that looks into it.
func (s *State) readLetters(actor *c.Entity, cmd c.ActionCommand, out *StepOutput) []c.Letter {
	var read []c.Letter
	var ids []int64
	letters := slices.Clone(s.letters.Letters)
	for i := range letters {
		if waits(letters[i]) && len(read) < lettersAtOnce {
			letters[i].ReadTick = new(s.Tick)
			read, ids = append(read, letters[i]), append(ids, letters[i].ID)
		}
	}
	if len(read) == 0 {
		return nil
	}
	s.letters.Letters = letters
	correlation := c.CorrelationID(cmd.CommandID)
	out.Emit(EventDraft{ActorID: &cmd.CreatureID, SubjectIDs: []c.EntityID{actor.ID}, CorrelationID: &correlation,
		Payload: c.WorldEventPayload{LettersReadEvent: &c.LettersReadEvent{CreatureID: actor.ID, LetterIDs: ids}}})
	return read
}

// restoreLetters checks the saved letters: numbered in order, below the next
// number, written and read in the past.
func (s *State) restoreLetters(saved savedLetters) error {
	last := int64(0)
	for _, l := range saved.Letters {
		if _, err := c.Encode(l); err != nil {
			return fmt.Errorf("world: checkpoint letter: %w", err)
		}
		byCreature := l.From == c.LetterFromCreature
		if l.ID <= last || l.WrittenTick < 0 || l.WrittenTick > s.Tick || byCreature != (l.CreatureID != nil) || byCreature && l.ReadTick != nil ||
			l.ReadTick != nil && (*l.ReadTick < l.WrittenTick || *l.ReadTick > s.Tick) || strings.TrimSpace(l.Words) == "" || !Readable(l.Name, &l.Words) {
			return fmt.Errorf("world: checkpoint letter %d is inconsistent", l.ID)
		}
		last = l.ID
	}
	if saved.Next <= last || len(saved.Letters) > maxLetters {
		return errors.New("world: checkpoint letters are inconsistent")
	}
	s.letters = savedLetters{Next: saved.Next, Letters: slices.Clone(saved.Letters)}
	if waiting := s.unread(); waiting > maxUnread {
		return fmt.Errorf("world: checkpoint has %d unread letters", waiting)
	}
	return nil
}
