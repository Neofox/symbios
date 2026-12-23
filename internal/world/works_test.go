package world

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

// again saves and restores the world, which must be the same afterwards.
func again(t *testing.T, s *State) *State {
	t.Helper()
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	r, err := RestoreCheckpoint(b, s.bundle)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := hashOf(t, s), hashOf(t, r); a != b {
		t.Fatalf("the restored world differs: %s and %s", a, b)
	}
	return r
}

func hashOf(t *testing.T, s *State) string {
	t.Helper()
	h, err := s.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func inscribe(id c.EntityID, w c.Work) c.ActionParams {
	return c.ActionParams{InscribeParams: &c.InscribeParams{TargetEntityID: id, Work: w}}
}

func rows(r ...c.PaintRow) []c.PaintRow { return r }

// refused submits an action that must be rejected with this reason.
func refused(t *testing.T, s *State, id string, p c.ActionParams, why c.ActionReasonCode) {
	t.Helper()
	before := worldHash(t, s)
	var out StepOutput
	o := s.SubmitAction(workCommand(s, id, p), &out)
	if o.Status != c.ActionStatusRejected || *o.ReasonCode != why || worldHash(t, s) != before {
		t.Errorf("%s: %+v, want %s", id, o, why)
	}
}

// A creature climbs as high as it has blocks, and comes down again.
func TestABlockUnderItsFeetLiftsIt(t *testing.T) {
	s := workWorld(t)
	actor := s.Entity("ent_000001")
	setItems(t, s, actor.ID, stack("block.stone", 4))
	start, held := actor.Transform.Position, slices.Clone(items(s, actor.ID))
	for i := range int64(4) {
		o, _ := finishWork(t, s, workCommand(s, fmt.Sprintf("cmd_lift%04d", i), buildAction("block.stone", 8, 3+i, 8)))
		requireOutcome(t, o, c.ActionStatusCompleted, "")
		s = again(t, s)
		actor = s.Entity(actor.ID)
		if got := actor.Transform.Position; got.X != start.X || got.Z != start.Z || got.Y != start.Y+0.5*float64(i+1) {
			t.Fatalf("after %d blocks it stands at %v, not %v", i+1, got, start)
		}
	}
	// From up there it digs the block it stands on, and is lowered with it.
	for i := range int64(4) {
		o, _ := finishWork(t, s, workCommand(s, fmt.Sprintf("cmd_lower%03d", i), digAction(8, 6-i, 8)))
		requireOutcome(t, o, c.ActionStatusCompleted, "")
		s = again(t, s)
		actor = s.Entity(actor.ID)
	}
	if actor.Transform.Position != start || !slices.Equal(items(s, actor.ID), held) {
		t.Errorf("back down it stands at %v with %v, not at %v with %v", actor.Transform.Position, items(s, actor.ID), start, held)
	}
}

func TestWorks(t *testing.T) {
	s := islandState(t)
	sign := placeAtFree(t, s, "cmd_sign0001", "furniture.sign")
	easel := placeAtFree(t, s, "cmd_easel001", "furniture.easel")
	stool := placeAtFree(t, s, "cmd_stool001", "furniture.stool")
	carving := placeAtFree(t, s, "cmd_stone001", "furniture.carving")
	works := []struct {
		on     *c.Entity
		work   c.Work
		millis int64
		title  string
	}{
		{sign, c.Work{Words: new("Pip was here.")}, 2000 + 13*40, "Pip was here."},
		{easel, c.Work{Title: new("The sea"), Picture: rows("bb.", "yyy")}, 2000 + 5*30, "The sea"},
		{carving, c.Work{Shape: [][]c.PaintRow{rows("ss", "ss"), rows("s.", "..")}}, 2000 + 5*40, "without a title"},
	}
	for i, w := range works {
		cmd := workCommand(s, fmt.Sprintf("cmd_work%04d", i), inscribe(w.on.ID, w.work))
		accepted := s.Tick
		o, out := finishWork(t, s, cmd)
		requireOutcome(t, o, c.ActionStatusCompleted, "")
		if got := *o.EndedTick - accepted; got != s.ticksFor(w.millis) {
			t.Errorf("work %d took %d ticks, not %d", i, got, s.ticksFor(w.millis))
		}
		heard := slices.ContainsFunc(out.Events, func(d EventDraft) bool {
			wireDraft(t, s, d)
			e := d.Payload.WorkChangedEvent
			return e != nil && e.EntityID == w.on.ID && *d.ActorID == pickUpActor && jsonOf(t, e.Work) == jsonOf(t, w.work)
		})
		s = again(t, s)
		if e := s.Entity(w.on.ID); !heard || e.Work == nil || jsonOf(t, *e.Work) != jsonOf(t, w.work) {
			t.Errorf("work %d: heard %t, and it holds %+v", i, heard, e.Work)
		}
		for _, v := range s.visibleEntities(*s.Entity(pickUpActor)) {
			if v.EntityID == w.on.ID && (v.WorkTitle == nil || *v.WorkTitle != w.title || len(v.Bears) != 1) {
				t.Errorf("work %d looks like %+v", i, v)
			}
		}
	}
	// Whoever looks closely sees it all.
	_, out := finishWork(t, s, workCommand(s, "cmd_look0001", c.ActionParams{InspectParams: &c.InspectParams{TargetEntityID: easel.ID}}))
	if !slices.ContainsFunc(out.Events, func(d EventDraft) bool {
		e := d.Payload.InspectedEvent
		return e != nil && e.Work != nil && *e.Work.Title == "The sea" && e.Letters == nil
	}) {
		t.Errorf("a look at the easel showed %+v", out.Events)
	}

	far := workMillis(c.Work{Shape: slices.Repeat([][]c.PaintRow{slices.Repeat(rows("ssssssssssssssss"), 16)}, 16)})
	if far != maxInscribeMillis {
		t.Errorf("a whole block of 16 takes %d ms", far)
	}
	for name, w := range map[string]c.Work{
		"nothing": {}, "only a title": {Title: new("Hm")}, "blank words": {Words: new("  ")}, "a bare picture": {Picture: rows("..", "..")},
		"uneven rows": {Picture: rows("bb", "b")}, "uneven layers": {Shape: [][]c.PaintRow{rows("ss", "ss"), rows("ss")}},
		"uneven depth": {Shape: [][]c.PaintRow{rows("ss", "s")}}, "too wide": {Shape: [][]c.PaintRow{rows("sssssssssssssssss")}},
	} {
		if ms := workMillis(w); ms != 0 {
			t.Errorf("%s takes %d ms", name, ms)
		}
	}
	zero := "a\x00b"
	for name, p := range map[string]c.ActionParams{"words": inscribe(sign.ID, c.Work{Words: &zero}), "title": inscribe(easel.ID, c.Work{Title: &zero, Picture: rows("b")})} {
		refused(t, s, "cmd_zero"+name, p, c.ActionReasonCodeInvalidParams)
		if ReadableAction(p) {
			t.Errorf("a zero byte in the %s counts as readable", name)
		}
	}
	refused(t, s, "cmd_uneven01", inscribe(easel.ID, c.Work{Picture: rows("bb", "b")}), c.ActionReasonCodeInvalidParams)
	refused(t, s, "cmd_wrong001", inscribe(sign.ID, c.Work{Picture: rows("bb")}), c.ActionReasonCodeNotASurface)
	refused(t, s, "cmd_both0001", inscribe(sign.ID, c.Work{Words: new("Hi"), Picture: rows("bb")}), c.ActionReasonCodeNotASurface)
	refused(t, s, "cmd_stool002", inscribe(stool.ID, c.Work{Words: new("Hi")}), c.ActionReasonCodeNotASurface)
	refused(t, s, "cmd_nobody01", inscribe("ent_nothing", c.Work{Words: new("Hi")}), c.ActionReasonCodeUnknownTarget)

	// Taking it away loses the work: the sign in the pack is like any other.
	o, _ := finishWork(t, s, workCommand(s, "cmd_away0001", pickUpAction(sign.ID)))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	if s.Entity(sign.ID) != nil {
		t.Error("the sign still stands")
	}

	// A save cannot hold a work that its object does not bear.
	s.Entity(stool.ID).Work = &c.Work{Words: new("Hi")}
	b, err := s.MarshalCheckpoint()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreCheckpoint(b, s.bundle); err == nil || !strings.Contains(err.Error(), "bear") {
		t.Errorf("a stool with words was restored: %v", err)
	}
}

// placeAtFree places an item wherever there is room beside the actor.
func placeAtFree(t *testing.T, s *State, id string, item c.Slug) *c.Entity {
	t.Helper()
	giveItem(t, s, pickUpActor, item, 1)
	return submitPlace(t, s, id, findPlacement(t, s, item, nil))
}

func TestATune(t *testing.T) {
	s := islandState(t)
	tune := c.Tune{EighthMillis: 200, Notes: []c.Note{{Pitch: new(int64(60)), Eighths: 2}, {Eighths: 1}, {Pitch: new(int64(64)), Eighths: 4}}}
	play := func(item c.Slug, tune c.Tune) c.ActionParams {
		return c.ActionParams{PlayParams: &c.PlayParams{ItemType: item, Tune: tune}}
	}
	refused(t, s, "cmd_noflute1", play("tool.flute", tune), c.ActionReasonCodeInsufficientResources)
	giveItem(t, s, pickUpActor, "tool.flute", 1)
	giveItem(t, s, pickUpActor, "furniture.stool", 1)
	refused(t, s, "cmd_astool01", play("furniture.stool", tune), c.ActionReasonCodeNotAnInstrument)
	refused(t, s, "cmd_silence1", play("tool.flute", c.Tune{EighthMillis: 200, Notes: []c.Note{{Eighths: 3}}}), c.ActionReasonCodeInvalidParams)
	refused(t, s, "cmd_forever1", play("tool.flute", c.Tune{EighthMillis: 600, Notes: slices.Repeat([]c.Note{{Pitch: new(int64(60)), Eighths: 16}}, 7)}), c.ActionReasonCodeInvalidParams)

	held := slices.Clone(items(s, pickUpActor))
	cmd := workCommand(s, "cmd_playing1", play("tool.flute", tune))
	if o := s.SubmitAction(cmd, &StepOutput{}); o.Status != c.ActionStatusAccepted {
		t.Fatalf("%+v", o)
	}
	began := s.Tick
	for range 5 {
		stepActions(t, s)
	}
	// While it plays, everybody can see and hear what.
	s = again(t, s)
	body := s.Entity(pickUpActor)
	if a := body.Activity; a == nil || a.Tune == nil || jsonOf(t, *a.Tune) != jsonOf(t, tune) || body.Creature.HeldItem == nil || *body.Creature.HeldItem != "tool.flute" {
		t.Fatalf("while it plays: %+v, holding %v", body.Activity, body.Creature.HeldItem)
	}
	for range 100 {
		stepActions(t, s)
		if o, _ := s.Commands.Outcome(cmd.CommandID); Terminal(o.Status) {
			requireOutcome(t, o, c.ActionStatusCompleted, "")
			if got := *o.EndedTick - began; got != s.ticksFor(1400) {
				t.Errorf("it played for %d ticks", got)
			}
			break
		}
	}
	if body := s.Entity(pickUpActor); body.Activity != nil || body.Creature.HeldItem != nil || !slices.Equal(items(s, pickUpActor), held) {
		t.Errorf("afterwards: %+v", body)
	}
}

func TestLetters(t *testing.T) {
	s := islandState(t)
	box := s.Entity("ent_letterbox")
	if box == nil || !s.letterBox(box) || s.letters.Next != 1 {
		t.Fatalf("the island opens with %+v and letters %+v", box, s.letters)
	}
	stepActions(t, s)
	s = again(t, s) // an empty box comes back empty
	at := *box.Construction
	placeCreature(t, s, pickUpActor, Cell{int(at.Anchor.X) + 1, int(at.Anchor.Y), int(at.Anchor.Z) - 1})

	var out StepOutput
	deliver := func(words string) (c.Letter, error) {
		return s.DeliverLetter(c.NewLetter{Name: new("Jo"), Words: words}, &out)
	}
	if _, err := deliver(" \n"); !errors.Is(err, ErrNoLetter) {
		t.Errorf("an empty letter: %v", err)
	}
	for i := range maxUnread {
		l, err := deliver(fmt.Sprintf("Letter %d", i))
		if err != nil || l.ID != int64(i+1) {
			t.Fatalf("letter %d: %+v, %v", i, l, err)
		}
	}
	if _, err := deliver("One more"); !errors.Is(err, ErrLetterBoxFull) || len(out.Events) != maxUnread {
		t.Errorf("into the full box: %v, with %d events", err, len(out.Events))
	}
	for _, d := range out.Events {
		wireDraft(t, s, d)
	}
	s = again(t, s)

	// It sees that there are letters, and reads the oldest ones when it looks.
	look := c.ActionParams{InspectParams: &c.InspectParams{TargetEntityID: box.ID}}
	for i := range 6 {
		waiting := int64(-1)
		for _, v := range s.visibleEntities(*s.Entity(pickUpActor)) {
			if v.EntityID == box.ID {
				waiting = *v.UnreadLetters
			}
		}
		if want := int64(max(0, maxUnread-4*i)); waiting != want {
			t.Errorf("before look %d it sees %d letters, not %d", i, waiting, want)
		}
		_, out := finishWork(t, s, workCommand(s, fmt.Sprintf("cmd_look%04d", i), look))
		var got []c.Letter
		var ids []int64
		for _, d := range out.Events {
			wireDraft(t, s, d)
			if e := d.Payload.InspectedEvent; e != nil {
				got = e.Letters
			}
			if e := d.Payload.LettersReadEvent; e != nil {
				ids = e.LetterIDs
			}
		}
		if i == 5 {
			if got != nil || ids != nil {
				t.Errorf("the empty box still held %v", ids)
			}
		} else if len(got) != 4 || got[0].Words != fmt.Sprintf("Letter %d", 4*i) || *got[0].ReadTick != s.Tick || !slices.Equal(ids, []int64{int64(4*i + 1), int64(4*i + 2), int64(4*i + 3), int64(4*i + 4)}) {
			t.Errorf("look %d read %+v, ids %v", i, got, ids)
		}
	}

	post := func(id c.EntityID, words string) c.ActionParams {
		return c.ActionParams{PostLetterParams: &c.PostLetterParams{TargetEntityID: id, Words: words}}
	}
	refused(t, s, "cmd_blank001", post(box.ID, " "), c.ActionReasonCodeInvalidParams)
	stool := placeAtFree(t, s, "cmd_stool001", "furniture.stool")
	refused(t, s, "cmd_stool002", post(stool.ID, "Hello"), c.ActionReasonCodeNotALetterBox)
	o, _ := finishWork(t, s, workCommand(s, "cmd_post0001", post(box.ID, "I would like a drum.")))
	requireOutcome(t, o, c.ActionStatusCompleted, "")
	l := s.Letters()
	if last := l[len(l)-1]; last.ID != maxUnread+1 || last.From != c.LetterFromCreature || *last.CreatureID != pickUpActor || last.Words != "I would like a drum." || last.WrittenTick != s.Tick {
		t.Errorf("it posted %+v", last)
	}

	// The box keeps the last letters, and never drops one that waits.
	waitingID := s.letters.Next
	if _, err := deliver("Do not lose me"); err != nil {
		t.Fatal(err)
	}
	for range maxLetters + 10 {
		s.putLetter(c.Letter{From: c.LetterFromCreature, CreatureID: new(pickUpActor), Words: "Again"}, new(pickUpActor), nil, &StepOutput{})
	}
	s = again(t, s)
	if l := s.Letters(); len(l) != maxLetters || l[0].ID != waitingID {
		t.Errorf("it kept %d letters, the first is number %d, not %d", len(l), l[0].ID, waitingID)
	}

	// Nobody carries off the last box. With a second one, either can go.
	refused(t, s, "cmd_carryoff", pickUpAction(box.ID), c.ActionReasonCodeNotPickable)
	second := placeAtFree(t, s, "cmd_second01", "furniture.letter_box")
	o, _ = finishWork(t, s, workCommand(s, "cmd_carryof2", pickUpAction(box.ID)))
	requireOutcome(t, o, c.ActionStatusCompleted, "")

	// Without a box nothing arrives.
	s.Remove(second.ID)
	if _, err := deliver("Hello?"); !errors.Is(err, ErrNoLetterBox) {
		t.Errorf("without a box: %v", err)
	}
}
