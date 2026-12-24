package mind

import (
	"fmt"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// The machine (C22, ADR 0031). In its cottage stands a desk with a screen and
// keys. To the world it is a thing to rest at. While it sits there its thoughts
// are about the screen alone: each one types something, and what comes back is
// one more thing that reached it. The computer behind it is walled off from
// everything, and only the program around the mind can speak to it.

const (
	DoDesk Deed = "use_machine"
	Type   Verb = "type"

	// Typing is a thought at the machine.
	Typing Occasion = "typing"

	machine = "furniture.terminal"

	mostDesk     = 30        // minutes at a stretch
	deskPiece    = 30_000    // it sits for so long at a time
	typeMillis   = 35_000    // between two thoughts there
	screenMillis = 110_000   // then it no longer waits for the machine
	perDayDesk   = 240       // things it types in one island day
	deskAgain    = 3_600_000 // so long it leaves a dark machine alone
	roomLines    = 8         // what it remembers of the screen
	roomShown    = 3000      // letters of the last answer that a thought reads
	roomOlder    = 700       // and of those before
)

// Desk is what it knows of its machine.
type Desk struct {
	Making  string         `json:"making,omitzero"` // in its own words
	Strokes int64          `json:"strokes"`         // so far, for their names
	Day     int64          `json:"day"`
	Today   int            `json:"today"`
	At      contracts.Tick `json:"at,omitzero"` // its last thought there
	Lines   []Line         `json:"lines"`
	Files   []File         `json:"files"`
	Waits   *Line          `json:"waits,omitzero"` // typed, and nothing came back yet
	Up      bool           `json:"up,omitzero"`    // it has had enough
	// Can is what else its machine lets it do: open pages, publish.
	Can   []contracts.DeskTask `json:"can,omitzero"`
	Dark  bool                 `json:"dark,omitzero"`  // there was no answer from the machine
	Later contracts.Tick       `json:"later,omitzero"` // so long it leaves the dark machine alone
}

// Line is one thing it did there, and what the screen showed then.
type Line struct {
	ID      string                `json:"id"`
	Tick    contracts.Tick        `json:"tick"`
	Do      contracts.DeskTask    `json:"do"`
	Path    string                `json:"path,omitzero"`
	Typed   string                `json:"typed,omitzero"` // a command, what it wrote into a file, a page or a note
	Shown   string                `json:"shown,omitzero"`
	Exit    *int64                `json:"exit,omitzero"`
	Refused contracts.DeskRefusal `json:"refused,omitzero"`
}

// File is a file of its own.
type File struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

// Stroke is what a thought wants of the machine.
type Stroke struct {
	Do      string `json:"do"` // run, write, read, open, publish or leave
	Command string `json:"command,omitzero"`
	Path    string `json:"path,omitzero"`
	Text    string `json:"text,omitzero"`
	Page    string `json:"page,omitzero"`
	Note    string `json:"note,omitzero"`
	Making  string `json:"making,omitzero"`
}

// Screen is the moment before the machine as it is told to a model.
type Screen struct {
	Nature   []string `json:"yourNature"`
	Name     string   `json:"yourName,omitzero"`
	Memos    []string `json:"youKeepInMind"`
	Project  string   `json:"yourProjectOutside,omitzero"`
	Thoughts []string `json:"yourLastThoughts"`
	Time     string   `json:"now"`
	Left     int64    `json:"minutesLeftHere"`
	New      bool     `json:"youHaveNeverUsedIt,omitzero"`
	Making   string   `json:"youAreMakingHere,omitzero"`
	Files    []string `json:"yourFilesHere"`
	Songs    []string `json:"yourSongbook,omitzero"`
	Can      []string `json:"youCanAlso,omitzero"`
	Lines    []Shown  `json:"onTheScreen"`
}

// Shown is one line of the screen for a model.
type Shown struct {
	Did   string `json:"youDid"`
	Typed string `json:"youTyped,omitzero"`
	Shows string `json:"itShowed"`
}

// Shorten drops what it needs least. It says whether there was anything.
func (s *Screen) Shorten() bool {
	switch {
	case len(s.Lines) > 1:
		s.Lines = s.Lines[1:]
	case len(s.Memos) > 0:
		s.Memos = s.Memos[1:]
	case len(s.Files) > 0:
		s.Files = s.Files[:len(s.Files)-1]
	case len(s.Songs) > 0:
		s.Songs = s.Songs[1:]
	case len(s.Thoughts) > 0:
		s.Thoughts = s.Thoughts[1:]
	default:
		return false
	}
	return true
}

// atDesk says that it has sat down at its machine and is still at it.
func (m *Mind) atDesk() bool {
	in := &m.Inner
	return len(in.Steps) > 0 && in.Steps[0].Do == DoDesk && in.Steps[0].Since != 0
}

// sits goes to the machine and stays there until the time is over, until it
// has had enough, or until the machine stays dark.
func (m *Mind) sits(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	d := m.Desk
	if d == nil {
		d = &Desk{Lines: []Line{}, Files: []File{}}
		m.Desk = d
	}
	if s.Since == 0 {
		d.Up, d.Dark = false, false
	}
	switch {
	case d.Dark:
		d.Dark, d.Later = false, m.Tick+m.ticks(deskAgain)
		return stuck, "it_stayed_dark"
	case d.Up, s.Since != 0 && m.left(s) < 1000:
		d.Up = false
		return done, "sat_at_it"
	case last == Type && came != Good:
		return stuck, came
	}
	t, how, why := m.reach(o, seen, s, last, came)
	if t == nil {
		return how, why
	}
	if t.entity == nil || !slices.Contains(t.entity.Affordances, contracts.ActionKindRest) {
		return stuck, "cannot"
	}
	left := m.left(s)
	return m.act(s, Idea{Verb: Type, Thing: t.id, Kind: t.kind, Why: m.deskWhy()},
		contracts.ActionParams{RestParams: &contracts.RestParams{DurationMillis: min(left, deskPiece), TargetEntityID: &t.entity.EntityID}}, o), ""
}

func (m *Mind) deskWhy() string {
	if m.Desk.Making != "" {
		return "It is making something there: " + short(m.Desk.Making, 160)
	}
	return "It wants to see what comes of it."
}

// types says whether it is time for the next thought at the machine.
func (m *Mind) types() bool {
	d := m.Desk
	if day := int64(m.Tick) * m.StepMS / dayMillis; day != d.Day {
		d.Day, d.Today = day, 0
	}
	if d.Waits != nil && m.Tick-d.Waits.Tick > m.ticks(screenMillis) {
		m.showed(contracts.DeskReply{ID: contracts.DeskRequestID(d.Waits.ID), Refused: new(contracts.DeskRefusalOff)})
	}
	if d.Waits != nil || d.Up || d.Dark {
		return false
	}
	if d.Today >= perDayDesk || m.Thinking.Fails[SmallThought] >= 2 {
		d.Up = true
		return false
	}
	return d.At == 0 || m.Tick-d.At >= m.ticks(typeMillis)
}

// screen tells the moment before the machine.
func (m *Mind) screen() Screen {
	d, in := m.Desk, &m.Inner
	s := Screen{Nature: m.Character.words(), Name: in.Name, Memos: []string{}, Thoughts: []string{}, Time: m.moment(m.Tick), New: d.Strokes == 0, Making: d.Making, Files: []string{}, Lines: []Shown{},
		Songs: m.repertoire(), Left: max(0, m.left(&in.Steps[0])/60_000)}
	for _, n := range in.Memos[max(0, len(in.Memos)-8):] {
		s.Memos = append(s.Memos, n.Text)
	}
	if j := in.Project; j != nil {
		s.Project = j.Title + ": " + j.Why
	}
	for _, n := range m.Thinking.Notes[max(0, len(m.Thinking.Notes)-4):] {
		s.Thoughts = append(s.Thoughts, n.Thought)
	}
	for _, f := range d.Files {
		s.Files = append(s.Files, fmt.Sprintf("%s, %d bytes", f.Path, f.Bytes))
	}
	for _, c := range d.Can {
		s.Can = append(s.Can, string(c))
	}
	for i, l := range d.Lines {
		most := roomOlder
		if i == len(d.Lines)-1 {
			most = roomShown
		}
		shows := ends(l.Shown, most)
		switch {
		case l.Refused == contracts.DeskRefusalNotAllowed:
			shows = "(it was not done) " + shows
		case l.Refused == contracts.DeskRefusalLate:
			shows += "\n(it took longer than the machine allows and was stopped)"
		case l.Refused != "":
			shows += "\n(nothing was done: that is not possible here)"
		case l.Exit != nil && *l.Exit != 0:
			shows += fmt.Sprintf("\n(it ended with error %d)", *l.Exit)
		case strings.TrimSpace(shows) == "":
			shows = "(nothing)"
		}
		s.Lines = append(s.Lines, Shown{Did: l.did(), Typed: ends(l.Typed, most), Shows: shows})
	}
	return s
}

func (l Line) did() string {
	switch l.Do {
	case contracts.DeskTaskWrite:
		return "wrote the file " + l.Path
	case contracts.DeskTaskRead:
		return "read the file " + l.Path
	case contracts.DeskTaskOpen:
		return "opened a page that strangers wrote"
	case contracts.DeskTaskPublish:
		return "published your folder public"
	}
	return "ran a command"
}

// ends leaves out the middle of a text that is too long.
func ends(s string, most int) string {
	all := []rune(s)
	if len(all) <= most {
		return s
	}
	return string(all[:most*2/3]) + "\n[…]\n" + string(all[len(all)-most/3:])
}

// typed takes over a thought at the machine, and types what it wants.
func (m *Mind) typed(a Answer) {
	d, w := m.Desk, a.Stroke
	m.Inner.At = m.Tick // it still leads itself
	d.At = m.Tick
	n := Note{Tick: m.Tick, Layer: SmallThought, About: Typing, Thought: m.unsaid(a.Thought), Said: m.unsaid(a.Inwards.Said)}
	if n.Thought != "" || n.Said != "" {
		m.Thinking.Notes = append(m.Thinking.Notes, n)
		m.Thinking.Notes = m.Thinking.Notes[max(0, len(m.Thinking.Notes)-roomNotes):]
	}
	if !m.atDesk() || w == nil {
		return // it has got up in the meantime
	}
	if making := m.unsaid(w.Making); making != "" {
		d.Making = short(making, 300)
	}
	r := contracts.DeskRequest{Do: contracts.DeskTask(w.Do)}
	l := Line{Tick: m.Tick, Do: r.Do}
	valid := true
	switch r.Do {
	case contracts.DeskTaskRun:
		l.Typed, r.Command = w.Command, &w.Command
	case contracts.DeskTaskWrite:
		var text string
		text, valid = m.scoreText(w.Path, w.Text)
		l.Path, l.Typed, r.Path, r.Text = w.Path, w.Text, new(contracts.DeskPath(w.Path)), &text
	case contracts.DeskTaskRead:
		l.Path, r.Path = w.Path, new(contracts.DeskPath(w.Path))
	case contracts.DeskTaskOpen:
		l.Typed, r.Page = w.Page, &w.Page
	case contracts.DeskTaskPublish:
		note := short(m.unsaid(w.Note), 200)
		if note == "" {
			note = "Something new"
		}
		l.Typed, r.Note = note, &note
	default:
		d.Up = true
		return
	}
	d.Strokes++
	d.Today++
	l.ID = fmt.Sprintf("desk_%s%06x", m.mark(), d.Strokes)
	r.ID = contracts.DeskRequestID(l.ID)
	d.Waits = &l
	if d.Strokes == 1 {
		m.Known.remember(Moment{Tick: m.Tick, Verb: Type, Kind: machine, Came: Good, Weight: 900})
	}
	if _, err := contracts.Encode(r); !valid || err != nil {
		// A name that is no name for a file, or nothing to type.
		m.showed(contracts.DeskReply{ID: r.ID, Refused: new(contracts.DeskRefusalUnusable), Files: d.files(), Can: d.Can})
		return
	}
	m.stroke = &r
}

func (d *Desk) files() []contracts.DeskFile {
	out := []contracts.DeskFile{}
	for _, f := range d.Files {
		out = append(out, contracts.DeskFile{Path: f.Path, Bytes: f.Bytes})
	}
	return out
}

// showed takes in what the machine shows.
func (m *Mind) showed(r contracts.DeskReply) {
	d := m.Desk
	if d == nil || d.Waits == nil || d.Waits.ID != string(r.ID) {
		return // it had given up on that one
	}
	l := *d.Waits
	d.Waits = nil
	l.Shown, l.Exit = ends(r.Shown, 2*roomShown), r.Exit
	if r.Refused != nil {
		l.Refused = *r.Refused
	}
	switch l.Refused {
	case contracts.DeskRefusalOff:
		d.Dark = true
		return
	case contracts.DeskRefusalLimit:
		d.Up = true
		return
	}
	if d.Can = r.Can; l.Refused != contracts.DeskRefusalNotAllowed {
		d.Files = []File{}
		for _, f := range r.Files {
			d.Files = append(d.Files, File{f.Path, f.Bytes})
		}
	}
	if songFile(l.Path) && r.Refused == nil && r.Exit != nil && *r.Exit == 0 {
		switch l.Do {
		case contracts.DeskTaskWrite:
			mark := ""
			if text := strings.TrimSpace(l.Typed); strings.HasPrefix(text, "@song") {
				mark = text[1:]
			}
			m.filed(l.Path, mark)
		case contracts.DeskTaskRead:
			m.filed(l.Path, "")
			if r.Cut != nil && *r.Cut {
				l.Shown = "That score was cut short."
			} else {
				l.Shown = m.readScore(l.Path, r.Shown)
			}
		}
	}
	d.Lines = append(d.Lines, l)
	d.Lines = d.Lines[max(0, len(d.Lines)-roomLines):]
}

// desk is what the panel shows of its machine. What a line says of its
// character stays sealed, as everywhere (C10).
func (m *Mind) desk() *contracts.PanelDesk {
	d := m.Desk
	if d == nil || d.Strokes == 0 {
		return nil
	}
	p := &contracts.PanelDesk{There: m.atDesk(), Lines: []contracts.PanelDeskLine{}, Files: d.files(), Strokes: d.Strokes}
	if d.Making != "" {
		p.Making = new(text(d.Making))
	}
	open := func(s string, most int) string {
		lines := strings.Split(s, "\n")
		for i, line := range lines {
			if names(line) || m.repeats(line) {
				lines[i] = "(sealed)"
			}
		}
		return short(ends(strings.Join(lines, "\n"), most-8), most)
	}
	for i, f := range p.Files {
		if names(f.Path) || m.repeats(strings.NewReplacer("_", " ", "-", " ", "/", " ", ".", " ").Replace(f.Path)) {
			p.Files[i].Path = "(sealed)"
		}
	}
	for _, l := range slices.Backward(d.Lines) {
		typed := l.Typed
		if l.Path != "" {
			typed = strings.TrimSpace(l.Path + "\n" + l.Typed)
		}
		line := contracts.PanelDeskLine{Tick: m.yonder(l.Tick), Do: l.Do, Typed: open(typed, 600), Shown: open(l.Shown, 1200), Exit: l.Exit}
		if l.Refused != "" {
			line.Refused = &l.Refused
		}
		p.Lines = append(p.Lines, line)
	}
	return p
}
