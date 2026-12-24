package mind

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"symbios/generated/go/contracts"
)

// What the creature makes of its own mind (C17): words on a sign, pictures,
// carved shapes, tunes, and letters to the visitors. A thought says what. The
// hands find or make the thing that bears it.

const (
	DoWrite Deed = "write"
	DoPaint Deed = "paint"
	DoCarve Deed = "carve"
	DoPlay  Deed = "play"
	DoSend  Deed = "send_letter"
	DoRead  Deed = "read_letters"

	Inscribe Verb = "inscribe"
	Play     Verb = "play"
	Post     Verb = "post"

	letterBox = "furniture.letter_box"
	flute     = "tool.flute"
	drum      = "tool.drum"
	book      = "furniture.book"
	easel     = "furniture.easel"
	flag      = "furniture.flag"
)

// surfaces are the things that take words, a picture or a shape.
var surfaces = map[Deed]struct {
	item  string
	bears contracts.WorkKind
}{
	DoWrite: {"furniture.sign", contracts.WorkKindWords},
	DoPaint: {easel, contracts.WorkKindPicture},
	DoCarve: {"furniture.carving", contracts.WorkKindShape},
}

// Opus is a work of its own, as it remembers it.
type Opus struct {
	Tick contracts.Tick `json:"tick"`
	Text string         `json:"text"`
}

// Mail is a letter it read or wrote.
type Mail struct {
	Tick  contracts.Tick `json:"tick"`
	Mine  bool           `json:"mine,omitzero"`
	From  string         `json:"from,omitzero"`
	Words string         `json:"words"`
}

const (
	roomWorks = 12
	roomMail  = 12
	// mostUnanswered is how many letters it sends before one comes back. After an
	// island day without an answer it may try once more.
	mostUnanswered = 2
)

// bring gives a step what its thought wants to say with it, or says why not.
func (m *Mind) bring(s *Step, w Inwards, by Layer) string {
	switch s.Do {
	case DoWrite, DoPaint, DoCarve:
		if w.Work == nil {
			return "you did not say what"
		}
		made := contracts.Work{}
		if title := short(m.unsaid(w.Work.Title), 60); title != "" {
			made.Title = &title
		}
		switch s.Do {
		case DoWrite:
			words := short(m.unsaid(w.Work.Words), 280)
			if words == "" {
				return "there are no words"
			}
			if s.Kind == book {
				made.Pages = []string{words}
			} else {
				made.Words = &words
			}
		default:
			sketch := *w.Work
			sketch.Title, sketch.Words = short(m.unsaid(w.Work.Title), 60), short(m.unsaid(w.Work.Words), 300)
			if sketch.Title == "" && sketch.Words == "" && sketch.drawn(s.Do) == nil {
				return "you did not say what is to be seen"
			}
			s.Sketch = &sketch
			// Even a deep thought may have only the idea. It can draw the
			// picture or shape when it stands before the thing that takes it.
			if by == DeepThought {
				s.Work = sketch.drawn(s.Do)
			}
			return ""
		}
		s.Work = &made
	case DoPlay:
		if w.Tune == nil {
			return "you did not say what tune"
		}
		if s.Tune = w.Tune.Tune(); s.Tune == nil {
			return "there is no note in it that one can play"
		}
		if title := short(m.unsaid(w.Tune.Title), 60); title != "" {
			s.Tune.Title = &title
		}
	case DoSend:
		// means may already have attached an ASCII link to a performance.
		words := short(m.unsaid(w.Letter), 600-len(s.Words))
		if words == "" {
			return "the letter is empty"
		}
		s.Words = words + s.Words
	}
	return ""
}

// drawn is the finished work of a sketch, or nil when there is nothing on it.
func (p Piece) drawn(do Deed) *contracts.Work {
	w := contracts.Work{}
	if p.Title != "" {
		w.Title = &p.Title
	}
	if do == DoPaint {
		w.Picture = evenly(p.Picture, 24, 24)
	} else {
		w.Shape = solidly(p.Shape)
	}
	if w.Picture == nil && w.Shape == nil {
		return nil
	}
	return &w
}

// sketches says what its next step needs a drawing for, if it does: a picture, a
// carving or a building that it has thought of and not yet drawn.
func (m *Mind) sketches() string {
	in := &m.Inner
	if len(in.Steps) == 0 || in.Steps[0].Drawn != 0 {
		return ""
	}
	s := in.Steps[0]
	switch {
	case s.Sketch != nil && s.Work == nil && s.Ready:
		what := s.Sketch.Words
		if s.Sketch.Title != "" {
			what = strings.TrimSpace(strconv.Quote(s.Sketch.Title) + ". " + what)
		}
		if s.Do == DoPaint {
			return "Paint the picture for your " + plain(s.Kind) + ": " + what
		}
		return "Carve the shape out of your stone: " + what
	case s.Do == DoBuild && in.Project != nil && in.Project.Building == nil:
		return "Draw the building for your project: " + strconv.Quote(in.Project.Title) + ". " + in.Project.Why
	}
	return ""
}

// mayDraw says whether a drawing for this step is on its way or can be asked for.
func (m *Mind) mayDraw(s *Step) bool {
	a := m.Thinking.Asking
	return a != nil && a.About == Drawing || s.Drawn == 0 && (m.maySketch() || a != nil && m.Thinking.Sketched < perDayDrawings)
}

// drew takes over a drawing. Whatever else the answer says it leaves aside.
func (m *Mind) drew(q Asking, a Answer) {
	in, w := &m.Inner, a.Inwards
	n := Note{Tick: m.Tick, Layer: q.Layer, About: q.About, Thought: m.unsaid(a.Thought), Said: m.unsaid(w.Said)}
	if n.Thought != "" || n.Said != "" {
		m.Thinking.Notes = append(m.Thinking.Notes, n)
		m.Thinking.Notes = m.Thinking.Notes[max(0, len(m.Thinking.Notes)-roomNotes):]
	}
	if len(in.Steps) == 0 {
		return
	}
	switch s := &in.Steps[0]; {
	case s.Sketch != nil && s.Work == nil && w.Work != nil:
		piece := *w.Work
		if piece.Title = short(m.unsaid(piece.Title), 60); s.Sketch.Title != "" {
			piece.Title = s.Sketch.Title
		}
		s.Work = piece.drawn(s.Do)
	case s.Do == DoBuild && in.Project != nil && in.Project.Building == nil && w.Project != nil && len(w.Project.Drawing) > 0:
		b, why := m.draws(*w.Project, q)
		if why != "" {
			m.heard("You drew a building, but %s.", why)
			return
		}
		in.Project.Building = b
	}
}

// forArt leaves of the moment only what a picture or a carving may grow out of.
func (s Scene) forArt() Scene {
	none := []string{}
	return Scene{Nature: s.Nature, Name: s.Name, Memos: s.Memos, Works: s.Works, Thoughts: s.Thoughts, Time: s.Time, Ask: s.Ask, Silent: s.Silent,
		Makes: none, From: none, Eaten: none, NotFood: none, Holds: none, Offers: none, Sees: none, Ground: none, Remembers: none, Next: none, News: none}
}

// evenly makes a clean picture of what a model drew: rows of one length, only
// pigments that there are, at most so many. It is nil when all of it is bare.
func evenly(rows []string, across, down int) []contracts.PaintRow {
	const pigments = "kwsntroygdcbvp"
	rows, wide, some := first(rows, down), 0, false
	for _, row := range rows {
		wide = max(wide, min(across, len([]rune(row))))
	}
	var out []contracts.PaintRow
	for _, row := range rows {
		line := []byte(strings.Repeat(empty, wide))
		for i, r := range []rune(row) {
			if i < wide && r < 128 && strings.ContainsRune(pigments, r) {
				line[i], some = byte(r), true
			}
		}
		out = append(out, contracts.PaintRow(line))
	}
	if !some {
		return nil
	}
	return out
}

// solidly does the same for a shape: equally large layers, 16 cells a side.
func solidly(layers [][]string) [][]contracts.PaintRow {
	const most = 16
	layers = first(layers, most)
	wide, deep := 0, 0
	for _, layer := range layers {
		deep = max(deep, min(most, len(layer)))
		for _, row := range layer {
			wide = max(wide, min(most, len([]rune(row))))
		}
	}
	var out [][]contracts.PaintRow
	some := false
	for _, layer := range layers {
		rows := evenly(layer, most, most)
		some = some || rows != nil
		full := make([]contracts.PaintRow, deep)
		for i := range full {
			row := ""
			if i < len(rows) {
				row = string(rows[i])
			}
			full[i] = contracts.PaintRow(row + strings.Repeat(empty, wide-len(row)))
		}
		out = append(out, full)
	}
	if !some {
		return nil
	}
	return out
}

// Melody is a tune as a thought says it: quarter notes a minute, and notes
// such as C4:2, F#5:1 or -:2 for a rest, with their length in eighths.
type Melody struct {
	Title string   `json:"title,omitzero"`
	Beat  int64    `json:"beat"`
	Notes []string `json:"notes"`
}

// Tune works out what to play. It leaves out what is no note, and stops after
// a minute.
func (a Melody) Tune() *contracts.Tune {
	out := contracts.Tune{EighthMillis: min(600, max(100, 30_000/max(1, min(400, a.Beat))))}
	left, some := 60_000/out.EighthMillis, false
	for _, text := range first(a.Notes, 96) {
		name, long, _ := strings.Cut(strings.TrimSpace(text), ":")
		n := contracts.Note{Eighths: 2}
		if l, err := strconv.Atoi(strings.TrimSpace(long)); err == nil {
			n.Eighths = int64(min(16, max(1, l)))
		}
		if name = strings.TrimSpace(name); name != "-" && !strings.EqualFold(name, "rest") {
			pitch, ok := pitchOf(name)
			if !ok {
				continue
			}
			n.Pitch, some = &pitch, true
		}
		if left -= n.Eighths; left < 0 {
			break
		}
		out.Notes = append(out.Notes, n)
	}
	if !some {
		return nil
	}
	return &out
}

// pitchOf reads a note such as F#4 or Bb5. What a flute cannot play it takes
// from the next octave that it can.
func pitchOf(name string) (int64, bool) {
	if name == "" {
		return 0, false
	}
	step := strings.IndexByte("C D EF G A B", name[0]&^0x20)
	if step < 0 || name[0] == ' ' {
		return 0, false
	}
	name = name[1:]
	if up, ok := strings.CutPrefix(name, "#"); ok {
		step, name = step+1, up
	} else if down, ok := strings.CutPrefix(name, "b"); ok {
		step, name = step-1, down
	}
	octave, err := strconv.Atoi(name)
	if err != nil {
		if name != "" {
			return 0, false
		}
		octave = 5
	}
	pitch := 12*(max(-1, min(9, octave))+1) + step
	for pitch < 48 {
		pitch += 12
	}
	for pitch > 96 {
		pitch -= 12
	}
	return int64(pitch), true
}

// express writes, paints or carves: on the thing it named, on an empty one that
// it sees, or on a new one that it sets down first.
func (m *Mind) express(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if last == Inscribe && came == Good {
		return done, ""
	}
	want := surfaces[s.Do]
	paged := s.Work != nil && s.Work.Pages != nil
	if paged {
		if want.item, want.bears = book, contracts.WorkKindPages; last == Inscribe && came == Result(contracts.ActionReasonCodePreconditionFailed) {
			return stuck, "book_full"
		}
	} else if s.Do == DoPaint && s.Kind == flag {
		want.item = flag
	}
	bears := func(t *thing) bool { return t.entity != nil && slices.Contains(t.entity.Bears, want.bears) }
	var on *thing
	for i := range seen {
		t := &seen[i]
		if !bears(t) || m.Known.Avoid[t.id] > m.Tick {
			continue
		}
		if s.Do == DoPaint && (s.Kind == flag || s.Kind == easel) && t.kind != s.Kind {
			continue
		}
		if t.id == s.Thing {
			on = t
			break
		}
		if t.kind != bottle && (t.entity.WorkTitle == nil || paged) && (on == nil || t.cm < on.cm) {
			on = t
		}
	}
	if on == nil {
		if s.Thing != "" && last == "" && m.Known.Places[s.Thing] != nil && m.Known.Places[s.Thing].Kind == want.item {
			_, how, why := m.reach(o, seen, s, last, came) // it remembers where that stands
			return how, why
		}
		s.Thing = ""
		if s.Do == DoPaint && s.Kind != flag && s.Kind != easel {
			want.item, _ = m.paintingSurface(o)
			s.Kind = want.item
		}
		if held(o, want.item) > 0 {
			return m.setDown(o, seen, s, want.item)
		}
		if how, _ := m.obtain(o, seen, s, want.item, 1, 1); how == acting {
			return how, ""
		}
		return stuck, Result("needs:" + want.item)
	}
	s.Thing, s.Kind = on.id, on.kind
	t, how, why := m.reach(o, seen, s, last, came)
	if t == nil {
		return how, why
	}
	if s.Work == nil {
		s.Ready = true
		if m.mayDraw(s) {
			return m.act(s, Idea{Verb: Think, Why: "It stands before the " + plain(t.kind) + " and thinks about what it should look like."}, contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 3000}}, o), ""
		}
		if s.Work = s.Sketch.drawn(s.Do); s.Work == nil { // its own quick sketch has to do
			if m.Thinking.Sketched >= perDayDrawings {
				return stuck, "drawn_out"
			}
			return stuck, "no_picture"
		}
	}
	return m.act(s, Idea{Verb: Inscribe, Thing: t.id, Kind: t.kind}, contracts.ActionParams{InscribeParams: &contracts.InscribeParams{TargetEntityID: contracts.EntityID(t.id), Work: *s.Work}}, o), ""
}

// plays plays its tune on the flute that it has, or makes itself one.
func (m *Mind) plays(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	if last == Play && came == Good {
		return done, ""
	}
	if s.Kind != drum && (s.Kind == flute || held(o, flute) > 0 || held(o, drum) == 0) {
		s.Kind = flute
	} else {
		s.Kind = drum
	}
	if held(o, s.Kind) == 0 {
		if how, _ := m.obtain(o, seen, s, s.Kind, 1, 1); how == acting {
			return how, ""
		}
		return stuck, Result("needs:" + s.Kind)
	}
	return m.act(s, Idea{Verb: Play, Kind: s.Kind}, contracts.ActionParams{PlayParams: &contracts.PlayParams{ItemType: contracts.Slug(s.Kind), Tune: *s.Tune}}, o), ""
}

// mail goes to the letter box, to post a letter or to read what lies in it.
func (m *Mind) mail(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	in := &m.Inner
	switch {
	case s.Do == DoSend && last == Post && came == Good:
		return done, ""
	case s.Do == DoRead && last == Inspect && came == Good:
		if s.Got == 0 {
			return done, "no_letters"
		}
		return done, ""
	case s.Do == DoSend && s.Acts == 0 && m.sentInVain() >= mostUnanswered && m.Tick-in.Mail[len(in.Mail)-1].Tick < m.ticks(dayMillis):
		return stuck, "no_answer_yet"
	}
	if p := m.Known.Places[s.Thing]; p == nil || p.Kind != letterBox {
		s.Thing = "" // whatever it named, letters are in the letter box
	}
	s.Kind = letterBox
	t, how, why := m.reach(o, seen, s, last, came)
	if t == nil {
		if how == stuck && why == "nowhere_to_find" {
			why = "no_letter_box"
		}
		return how, why
	}
	if t.entity == nil {
		return stuck, Gone
	}
	if s.Do == DoRead {
		return m.act(s, Idea{Verb: Inspect, Thing: t.id, Kind: t.kind, Why: "It looks whether there is a letter."}, contracts.ActionParams{InspectParams: &contracts.InspectParams{TargetEntityID: t.entity.EntityID}}, o), ""
	}
	return m.act(s, Idea{Verb: Post, Thing: t.id, Kind: t.kind}, contracts.ActionParams{PostLetterParams: &contracts.PostLetterParams{TargetEntityID: t.entity.EntityID, Words: s.Words}}, o), ""
}

// sentInVain counts its letters since the last one that it read.
func (m *Mind) sentInVain() int {
	n := 0
	for i := len(m.Inner.Mail) - 1; i >= 0 && m.Inner.Mail[i].Mine; i-- {
		n++
	}
	return n
}

// keepMail remembers a letter. The oldest one goes.
func (m *Mind) keepMail(l Mail) {
	in := &m.Inner
	in.Mail = append(slices.Clone(in.Mail), l)
	in.Mail = in.Mail[max(0, len(in.Mail)-roomMail):]
}

// readMail takes in the letters that it took out of the box. What a visitor
// says is news and never an order: it goes into the next thought as it stands.
func (m *Mind) readMail(letters []contracts.Letter) {
	for _, l := range letters {
		from := "a visitor"
		if l.Name != nil {
			from = short(strings.Join(strings.Fields(*l.Name), " "), 40)
		}
		m.keepMail(Mail{Tick: m.Tick, From: from, Words: strings.Join(strings.Fields(l.Words), " ")})
		m.heard("You read a letter from %s.", from)
		m.Known.remember(Moment{Tick: m.Tick, Verb: "letter", Kind: from, Came: Good, Weight: 800})
	}
	if len(letters) > 0 {
		m.Inner.Urged = true
		if len(m.Inner.Steps) > 0 && m.Inner.Steps[0].Do == DoRead {
			m.Inner.Steps[0].Got += int64(len(letters))
		}
	}
}

// expressed remembers a work of its own, once it is done.
func (m *Mind) expressed(d *Doing) {
	a, text := d.Command.Action, ""
	named := func(what string, title *string) string {
		if title == nil {
			return what
		}
		return what + ", " + strconv.Quote(*title)
	}
	switch {
	case a.InscribeParams != nil:
		switch w := a.InscribeParams.Work; {
		case w.Words != nil:
			text = "wrote on a sign: " + strconv.Quote(*w.Words)
		case w.Pages != nil:
			text = named("wrote a page in a book", w.Title) + ": " + strconv.Quote(w.Pages[0])
		case w.Picture != nil:
			text = named("painted a picture", w.Title)
		default:
			text = named("carved a stone", w.Title)
		}
	case a.PlayParams != nil:
		text = named("played a tune on "+the(string(a.PlayParams.ItemType)), a.PlayParams.Tune.Title)
	case a.PostLetterParams != nil:
		m.keepMail(Mail{Tick: m.Tick, Mine: true, Words: a.PostLetterParams.Words})
		return
	default:
		return
	}
	in := &m.Inner
	in.Works = append(slices.Clone(in.Works), Opus{m.Tick, text})
	in.Works = in.Works[max(0, len(in.Works)-roomWorks):]
}

// bell hears the letter box ring. It rings all over the island while a
// visitor's letter waits in it.
func (m *Mind) bell(o contracts.Observation) {
	in, rings := &m.Inner, o.LetterBell != nil && *o.LetterBell
	if rings && !in.Bell {
		m.heard("The bell of the letter box rings: somebody has written to you.")
		in.Urged = true
		m.calls()
	}
	in.Bell = rings
}

// answersBell sends it to the letter box when no thought does.
func (m *Mind) answersBell(o contracts.Observation) {
	const name = "the bell"
	in := &m.Inner
	if !in.Bell || len(in.Steps) > 0 || m.led() || m.Known.Avoid[name] > m.Tick || !slices.ContainsFunc(things(o), func(t thing) bool { return t.kind == letterBox }) && !m.Known.knowsA(letterBox) {
		return
	}
	m.Known.Avoid[name] = m.Tick + m.ticks(10*60_000)
	in.Steps = []Step{{Do: DoRead, Count: 1, By: BuiltIn}}
}

func (k *Known) knowsA(kind string) bool {
	for _, p := range k.Places { // in any order: one is enough
		if p.Kind == kind {
			return true
		}
	}
	return false
}

// says is the same step with the same thing to say.
func (s Step) says(t Step) bool {
	if s.Sketch != nil || t.Sketch != nil {
		return reflect.DeepEqual(s.Sketch, t.Sketch) // the same idea, drawn already or not
	}
	return s.Words == t.Words && reflect.DeepEqual(s.Work, t.Work) && reflect.DeepEqual(s.Tune, t.Tune)
}

// subject is what a step has to say, in a few words.
func (s Step) subject() string {
	switch {
	case s.Sketch != nil && s.Sketch.Title != "":
		return " " + strconv.Quote(s.Sketch.Title)
	case s.Work != nil && s.Work.Title != nil:
		return " " + strconv.Quote(*s.Work.Title)
	case s.Work != nil && s.Work.Words != nil:
		return " " + strconv.Quote(short(*s.Work.Words, 60))
	case s.Work != nil && s.Work.Pages != nil:
		return " " + strconv.Quote(short(s.Work.Pages[0], 60))
	case s.Tune != nil && s.Tune.Title != nil:
		return " " + strconv.Quote(*s.Tune.Title)
	}
	return ""
}

// letters are the last ones, for a thought.
func (m *Mind) letters() []string {
	var out []string
	for i, l := range m.Inner.Mail {
		line := fmt.Sprintf("%s, %s wrote: %s", m.moment(l.Tick), l.From, strconv.Quote(l.Words))
		if l.Mine {
			line = fmt.Sprintf("%s, you wrote to the visitors: %s", m.moment(l.Tick), strconv.Quote(l.Words))
			if i >= len(m.Inner.Mail)-m.sentInVain() {
				line += " (no answer yet)"
			}
		}
		out = append(out, line)
	}
	return out[max(0, len(out)-6):]
}

// madeOf counts the works of one sort that it made within some time.
func (m *Mind) madeOf(sort string, millis int64) int {
	n := 0
	for _, w := range m.Inner.Works {
		if strings.HasPrefix(w.Text, sort) && m.Tick-w.Tick < m.ticks(millis) {
			n++
		}
	}
	return n
}

// itches are what its hands would like to do with what is at hand. A thought may
// give in to them or not.
func (m *Mind) itches(o contracts.Observation, seen []thing) []string {
	in := &m.Inner
	var out []string
	if n := len(in.Mail); n > 0 && !in.Mail[n-1].Mine {
		out = append(out, in.Mail[n-1].From+" wrote to you and has no answer yet")
	}
	did := map[Deed]string{DoPaint: "painted", DoCarve: "carved", DoWrite: "wrote", DoPlay: "played"}
	for _, do := range []Deed{DoPaint, DoCarve, DoWrite, DoPlay} {
		if n := m.madeOf(did[do], 2*3_600_000); n >= 3 {
			out = append(out, fmt.Sprintf("you have %s %d times in a short while, and your paws would like to do something quite different", did[do], n))
		}
	}
	if m.madeOf("painted", 90*60_000) == 0 {
		if idea := m.paintingIdea(o, seen); idea != "" {
			out = append(out, idea)
		}
	}
	for _, do := range []Deed{DoCarve, DoWrite} {
		want, what := surfaces[do], map[Deed]string{DoCarve: "a stone that nobody has carved yet", DoWrite: "a sign with nothing on it"}[do]
		if m.madeOf(did[do], 90*60_000) > 0 {
			continue // it has just done that, and other things want to be done too
		}
		if held(o, want.item) > 0 {
			out = append(out, "you carry "+what)
		} else if slices.ContainsFunc(seen, func(t thing) bool {
			return t.entity != nil && t.entity.WorkTitle == nil && t.kind != bottle && slices.Contains(t.entity.Bears, want.bears)
		}) {
			out = append(out, "here stands "+what)
		}
	}
	if slices.ContainsFunc(seen, func(t thing) bool { return t.kind == book }) || held(o, book) > 0 {
		out = append(out, "you have a book, and a story could go on from page to page in it")
	}
	if full := m.packed(o); full != "" {
		out = append(out, full)
	}
	out = append(out, m.upkeep(o)...)
	if j := in.Project; j == nil {
		out = append(out, "you have no project of your own just now")
	} else if since := int64(m.Tick-j.Touched) * m.StepMS / 60_000; since >= 60 {
		out = append(out, fmt.Sprintf("your project %q has been waiting for you for %d minutes", j.Title, since))
	}
	if since := int64(m.Tick-m.idleSince()) * m.StepMS / 60_000; since >= 12 {
		out = append(out, fmt.Sprintf("you have been busy for %d minutes without a rest", since))
	}
	if held(o, rod) > 0 && slices.ContainsFunc(seen, func(t thing) bool { return t.water != nil && !t.iced() }) {
		out = append(out, "you have a rod, and there is water")
	}
	if chilly(o) && m.canLight(o, seen) {
		out = append(out, "you are cold, and have all that a fire takes")
	}
	switch d := m.Desk; {
	case d == nil && m.Known.knowsA(machine):
		out = append(out, "there is a machine with a screen and keys, and you have never found out what it does")
	case d != nil && d.Making != "" && m.Tick-d.At > m.ticks(2*3_600_000):
		out = append(out, "on your machine something waits for you: "+short(d.Making, 160))
	}
	if (held(o, flute) > 0 || held(o, drum) > 0) && m.madeOf("played", 90*60_000) == 0 {
		out = append(out, "you have something to make music with, and have not played for a while")
	}
	if o.Self.Inventory != nil && (in.Project == nil || in.Project.Building == nil) {
		most, item := int64(0), ""
		for _, i := range o.Self.Inventory.Items {
			if n := held(o, string(i.ItemType)); strings.HasPrefix(string(i.ItemType), "block.") && n > most {
				most, item = n, string(i.ItemType)
			}
		}
		if most >= 24 {
			out = append(out, fmt.Sprintf("you carry %d %s and have drawn nothing to build with them", most, item))
		}
	}
	switch n := len(in.Works); {
	case n == 0:
		out = append(out, "you have never yet made a sign, a picture, a carving or a tune")
	case m.Tick-in.Works[n-1].Tick > m.ticks(3*3_600_000):
		out = append(out, "it is long ago that you wrote, painted, carved or played something")
	}
	return out
}
