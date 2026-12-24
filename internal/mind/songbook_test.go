package mind

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

// A single test tone between silences. No player or external service runs here.
func atSongbook() *Mind {
	m := New()
	m.born(Birth{WorldID: "wld_island", CreatureID: "ent_000001", Seed: 9})
	m.Tick = 900
	m.Desk = &Desk{Lines: []Line{}, Files: []File{}}
	return m
}

func perform(m *Mind, name, instrument string, status c.ActionStatus) c.ActionCommand {
	m.Tick += 100
	t := c.Tune{Title: &name, EighthMillis: 222, Notes: []c.Note{{Eighths: 1}, {Pitch: new(int64(60)), Eighths: 1}, {Eighths: 4}}}
	m.do(Idea{Verb: Play, Kind: instrument}, c.ActionParams{PlayParams: &c.PlayParams{ItemType: c.Slug(instrument), Tune: t}}, c.Observation{Tick: m.Tick})
	cmd := m.Doing.Command
	m.finish(status, nil)
	return cmd
}

func TestSongbookPerformanceAndRecall(t *testing.T) {
	m := atSongbook()
	for _, st := range []c.ActionStatus{c.ActionStatusCancelled, c.ActionStatusRejected, c.ActionStatusFailed} {
		perform(m, "No", flute, st)
	}
	if len(m.Inner.Songs) > 0 {
		t.Fatal("kept a performance that never finished")
	}
	old := perform(m, "Still", drum, c.ActionStatusCompleted)
	perform(m, "Still", drum, c.ActionStatusCompleted)
	if len(m.Inner.Songs) != 1 {
		t.Fatal("an encore crowded out an original")
	}
	saved, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	twin, err := Load(saved)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []*Mind{m, twin} {
		perform(m, "Still", drum, c.ActionStatusCompleted)
		if len(m.Inner.Songs) != 1 {
			t.Fatal("duplicate after restart")
		}
		m.moves()
		m.arrives(50)
		o := c.Observation{Tick: m.Tick}
		scene, _, names := m.scene(o, &pending{About: Musing})
		if len(scene.Songs) != 1 || !strings.Contains(scene.Songs[0], "song1") || !slices.Contains(names, "song1") {
			t.Fatal("it cannot recall its piece")
		}
		a := Answer{Inwards: Inwards{Steps: []Wish{{Do: DoPlay, What: "song1"}}}}
		m.thought(Asking{Layer: SmallThought}, a)
		if len(m.Inner.Steps) != 0 {
			t.Fatal("accepted a reference outside its question")
		}
		m.thought(Asking{Layer: SmallThought, Names: names}, a)
		if len(m.Inner.Steps) != 1 {
			t.Fatal("lost its piece")
		}
		s := &m.Inner.Steps[0]
		if s.Kind != drum || !reflect.DeepEqual(s.Tune, &old.Action.PlayParams.Tune) {
			t.Fatal("lost its instrument, rests or tempo")
		}
		o.Self.Inventory = &c.Inventory{Capacity: 16, Items: []c.ItemStack{{ItemType: drum, Quantity: 1}}}
		m.plays(o, nil, s, "", "")
		if m.Doing == nil || m.Doing.Command.CommandID == old.CommandID || !reflect.DeepEqual(m.Doing.Command.Action, old.Action) {
			t.Fatal("expected the same score in a new action")
		}
	}
	a, _ := m.Save()
	b, _ := twin.Save()
	if !bytes.Equal(a, b) {
		t.Fatal("another memory after a restart")
	}
}

func atKeys(m *Mind, w Stroke) *c.DeskRequest {
	m.Inner.Steps = []Step{{Do: DoDesk, Since: m.Tick, Count: 10}}
	m.typed(Answer{Stroke: &w})
	r := m.stroke
	m.stroke = nil
	return r
}

func TestSongbookDeskRoundTrip(t *testing.T) {
	m := atSongbook()
	orig := perform(m, "Pond", flute, c.ActionStatusCompleted)
	if m.stroke != nil {
		t.Fatal("playing typed at the desk")
	}
	path := "songs/pond.json"
	write := Stroke{Do: "write", Path: path, Text: "@song1"}
	m.typed(Answer{Stroke: &write})
	if m.stroke != nil {
		t.Fatal("wrote to an unattended desk")
	}
	r := atKeys(m, write)
	if r == nil || r.Do != c.DeskTaskWrite || r.Text == nil || string(*r.Path) != path {
		t.Fatal("nothing was written")
	}
	wanted, err := c.Encode(orig)
	if err != nil || string(wanted) != *r.Text {
		t.Fatal("the file is not the performed score")
	}
	if len(m.screen().Songs) != 1 {
		t.Fatal("missing on the screen")
	}
	zero := int64(0)
	m.showed(c.DeskReply{ID: r.ID, Exit: &zero, Files: []c.DeskFile{{Path: path, Bytes: int64(len(*r.Text))}}})
	if m.song("song1").SavedAs != path {
		t.Fatal("forgot a successful write")
	}
	plain := atKeys(m, Stroke{Do: "write", Path: path, Text: "song1"})
	m.showed(c.DeskReply{ID: plain.ID, Exit: &zero})
	if m.song("song1").SavedAs != "" {
		t.Fatal("treated a plain text file as an archived score")
	}
	for i := range roomSongs {
		perform(m, fmt.Sprint(i), drum, c.ActionStatusCompleted)
	}
	if len(m.Inner.Songs) != roomSongs || m.song("song1") != nil {
		t.Fatal("unbounded memory or recycled marks")
	}
	if atKeys(m, write) != nil {
		t.Fatal("overwrote a file with a forgotten mark")
	}
	read := atKeys(m, Stroke{Do: "read", Path: path})
	m.showed(c.DeskReply{ID: read.ID, Exit: &zero, Shown: *r.Text})
	restored := m.Inner.Songs[len(m.Inner.Songs)-1]
	got, err := c.Encode(restored.Command)
	if err != nil || !bytes.Equal(wanted, got) || m.Doing != nil {
		t.Fatal("a read should recall the work without acting")
	}
}

func TestSongbookRefusesBadFiles(t *testing.T) {
	m := atSongbook()
	other := atSongbook()
	orig := perform(other, "Pond", flute, c.ActionStatusCompleted)
	path := "songs/new.json"
	req := atKeys(m, Stroke{Do: "write", Path: "plain.txt", Text: "@song1"})
	if req == nil || *req.Text != "@song1" {
		t.Fatal("ordinary text changed")
	}
	m.showed(c.DeskReply{ID: req.ID, Exit: new(int64(0))})
	for _, bad := range []string{"truncated", "failed", "refused", "foreign", "other action", "unplayable", "too long", "private", "wrong instrument", "invalid", "wrong id", "other path"} {
		raw, _ := c.Encode(orig)
		cmd, _ := c.Decode[c.ActionCommand](raw)
		f := path
		reply := c.DeskReply{Exit: new(int64(0))}
		switch bad {
		case "truncated":
			reply.Cut = new(true)
		case "failed":
			reply.Exit = new(int64(1))
		case "refused":
			reply.Refused = new(c.DeskRefusalOff)
		case "foreign":
			cmd.CreatureID = "ent_000002"
		case "other action":
			cmd.Action = c.ActionParams{WaitParams: &c.WaitParams{DurationMillis: 1000}}
		case "unplayable":
			cmd.Action.PlayParams.Tune.Notes[1].Pitch = nil
		case "too long":
			cmd.Action.PlayParams.Tune.Notes = slices.Repeat(cmd.Action.PlayParams.Tune.Notes, 20)
			cmd.Action.PlayParams.Tune.EighthMillis = 600
		case "private":
			cmd.Action.PlayParams.Tune.Title = new("My character")
		case "wrong instrument":
			cmd.Action.PlayParams.ItemType = "tool.rod"
		case "other path":
			f = "notes/private.json"
		}
		r := atKeys(m, Stroke{Do: "read", Path: f})
		raw, err := c.Encode(cmd)
		if err != nil {
			t.Fatal(bad, err)
		}
		reply.ID, reply.Shown = r.ID, string(raw)
		if bad == "invalid" {
			reply.Shown += " !"
		}
		if bad == "wrong id" {
			reply.ID = "desk_unknown"
		}
		m.showed(reply)
		if len(m.Inner.Songs) > 0 || m.Doing != nil {
			t.Fatal(bad)
		}
	}
}

func TestSongbookInvitation(t *testing.T) {
	m := atSongbook()
	first := perform(m, "Pond", flute, c.ActionStatusCompleted)
	invite := func(mark string, knows bool) string {
		q := Asking{Layer: SmallThought}
		if knows {
			q.Names = []string{"song1"}
		}
		m.thought(q, Answer{Inwards: Inwards{Steps: []Wish{{Do: DoSend, What: mark}}, Letter: strings.Repeat("빛", 600)}})
		if len(m.Inner.Steps) == 0 {
			return ""
		}
		return m.Inner.Steps[0].Words
	}
	if got := invite("", false); got != strings.Repeat("빛", 600) {
		t.Fatal("changed a plain letter")
	}
	if got := invite("song1", false); got != "" {
		t.Fatal("a delayed thought shared an unknown piece")
	}
	if got := invite("song1", true); len([]rune(got)) != 600 || !strings.HasSuffix(got, "\n\n?song="+string(first.CommandID)) {
		t.Fatal("missing link or broken letter limit")
	}
	m.moves()
	m.arrives(200)
	if got := invite("song1", true); got != "" {
		t.Fatal("linked to the old island")
	}
	raw, err := c.Encode(first)
	if err != nil {
		t.Fatal(err)
	}
	m.readScore("songs/pond.json", string(raw))
	if got := invite("song1", true); got != "" {
		t.Fatal("a private copy claimed a place in the archive")
	}
	again := perform(m, "Pond", flute, c.ActionStatusCompleted)
	if got := invite("song1", true); !strings.HasSuffix(got, "\n\n?song="+string(again.CommandID)) {
		t.Fatal("an encore is missing on this island")
	}
}
