package mind

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"symbios/generated/go/contracts"
)

// A song in memory keeps the exact performance, rests and instrument included.
// Its number belongs to this life. Recalling a song never resubmits its command.
type Song struct {
	OnIsland bool                    `json:"onIsland,omitzero"`
	SavedAs  string                  `json:"savedAs,omitzero"`
	Number   int64                   `json:"number"`
	Command  contracts.ActionCommand `json:"command"`
}

const roomSongs = 8

func (s Song) mark() string { return "song" + strconv.FormatInt(s.Number, 10) }

func (m *Mind) song(mark string) *Song {
	for i, s := range m.Inner.Songs {
		if s.mark() == mark {
			return &m.Inner.Songs[i]
		}
	}
	return nil
}

// keepSong remembers a finished performance, or a score the creature has
// explicitly read at its desk. Playing the same piece twice takes one slot.
func (m *Mind) keepSong(cmd contracts.ActionCommand, performed bool) string {
	songs := m.Inner.Songs
	var number int64 = 1
	for i, s := range songs {
		// The generated discriminator is populated on decode, so only compare
		// what the performer chose.
		a, b := s.Command.Action.PlayParams, cmd.Action.PlayParams
		if a.ItemType == b.ItemType && reflect.DeepEqual(a.Tune, b.Tune) {
			if performed && !s.OnIsland {
				// Only an actual performance here can give a file or a
				// memory from another island a link visitors can open.
				songs[i].Command, songs[i].OnIsland = cmd, true
			}
			return s.mark()
		}
		number = s.Number + 1
	}
	song := Song{Number: number, Command: cmd, OnIsland: performed}
	songs = append(slices.Clone(songs), song)
	m.Inner.Songs = songs[max(0, len(songs)-roomSongs):]
	return song.mark()
}

// Thoughts get short, stable names. A delayed answer cannot select another
// piece just because a newer performance pushed the oldest out of memory.
func (m *Mind) repertoire() []string {
	var out []string
	for _, s := range m.Inner.Songs {
		p := s.Command.Action.PlayParams
		title := "untitled"
		if p.Tune.Title != nil {
			title = strconv.Quote(*p.Tune.Title)
		}
		ms, _ := songLength(p.Tune)
		line := fmt.Sprintf("%s %s on %s (%d ms)", s.mark(), title, plain(string(p.ItemType)), ms)
		if s.OnIsland {
			line += " played here"
		}
		if s.SavedAs != "" {
			line += " saved in " + s.SavedAs
		}
		out = append(out, line)
	}
	return out
}

// An invitation only when a visit is possible. A score is never filed
// in the background, nor is it copied into the publishing folder.
func (m *Mind) toKeep() string {
	if len(m.Inner.Songs) == 0 || !m.Known.knowsA(machine) {
		return ""
	}
	if d := m.Desk; d != nil && (d.Later > m.Tick || m.Tick-d.At < m.ticks(2*3_600_000)) {
		return ""
	}
	song := m.Inner.Songs[len(m.Inner.Songs)-1]
	if song.SavedAs != "" {
		return ""
	}
	return song.mark()
}

func songFile(path string) bool {
	return strings.HasPrefix(path, "songs/") && strings.HasSuffix(path, ".json")
}

func validSongPath(path string) bool {
	if path == "" {
		return true
	}
	_, err := contracts.Encode(contracts.DeskRequest{ID: "desk_verify", Do: contracts.DeskTaskRead, Path: new(contracts.DeskPath(path))})
	return err == nil && songFile(path)
}

// A private song file is the same validated document as a viewer download.
// Ordinary typing, including anything in public/, goes through unchanged.
func (m *Mind) scoreText(path, text string) (string, bool) {
	mark := strings.TrimSpace(text)
	if !songFile(path) || !strings.HasPrefix(mark, "@song") {
		return text, true
	}
	s := m.song(mark[1:])
	if s == nil {
		return "", false
	}
	raw, err := contracts.Encode(s.Command)
	return string(raw), err == nil
}

// Remember a location only once the guest has answered successfully.
// There can be several versions of a work, even at the same path.
func (m *Mind) filed(path, mark string) {
	for i := range m.Inner.Songs {
		s := &m.Inner.Songs[i]
		if s.mark() == mark {
			s.SavedAs = path
		} else if s.SavedAs == path {
			s.SavedAs = ""
		}
	}
}

func (m *Mind) readScore(path, raw string) string {
	const bad = "This file is not a playable score of yours."
	cmd, err := contracts.Decode[contracts.ActionCommand]([]byte(raw))
	if err != nil || !m.ownScore(cmd) {
		return bad
	}
	mark := m.keepSong(cmd, false)
	m.filed(path, mark)
	// The screen is data. The only result is a memory the next thought may
	// choose. The command id, times and any supersession never direct the body.
	return "You remember this score as " + mark + "."
}

func (m *Mind) ownScore(cmd contracts.ActionCommand) bool {
	p := cmd.Action.PlayParams
	if p == nil || cmd.WorldID != m.Birth.WorldID || cmd.CreatureID != m.Birth.CreatureID || cmd.Issuer != contracts.CommandIssuerMind || !strings.HasPrefix(string(cmd.CommandID), "cmd_"+m.mark()) || (p.ItemType != flute && p.ItemType != drum) {
		return false
	}
	t := p.Tune
	if t.Title != nil && (names(*t.Title) || m.repeats(*t.Title) || strings.ContainsFunc(*t.Title, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' })) {
		return false
	}
	ms, sounded := songLength(t)
	return sounded && ms <= 60_000
}

func songLength(t contracts.Tune) (ms int64, sounded bool) {
	for _, n := range t.Notes {
		ms += t.EighthMillis * n.Eighths
		sounded = sounded || n.Pitch != nil
	}
	return ms, sounded
}
