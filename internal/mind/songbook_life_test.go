package mind_test

import (
	"reflect"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

func TestSongbookAtTheCottage(t *testing.T) {
	t.Parallel()
	const path = "songs/first.json"
	s := script(t, []contracts.ItemStack{stack("tool.flute", 1)}, playFixture(),
		steps(mind.Wish{Do: mind.DoDesk, Count: 20}),
		func(q mind.Question) mind.Answer {
			if len(q.Scene.Songs) != 1 || !strings.Contains(q.Scene.Songs[0], path) {
				t.Error("it lost the location of its music")
			}
			return steps(mind.Wish{Do: mind.DoPlay, What: "song1"})(q)
		}, goOn)
	s.l.where = placed(installed, inTheCottage, nil)
	think := s.l.Think
	strokes := 0
	s.l.Think = func(q mind.Question) (mind.Answer, contracts.Tick) {
		if q.About != mind.Typing {
			return think(q)
		}
		strokes++
		if len(q.Screen.Songs) != 1 || !strings.Contains(q.Screen.Songs[0], "song1") {
			t.Fatal("its first performance is missing at the desk")
		}
		switch strokes {
		case 1:
			return mind.Answer{Stroke: &mind.Stroke{Do: "write", Path: path, Text: "@song1"}}, 60
		case 2:
			return mind.Answer{Stroke: &mind.Stroke{Do: "read", Path: path}}, 60
		}
		return leave(), 60
	}
	var file string
	s.l.Type = func(r contracts.DeskRequest) (contracts.DeskReply, contracts.Tick) {
		out := contracts.DeskReply{Exit: new(int64(0))}
		if r.Path == nil || string(*r.Path) != path {
			t.Fatal("unexpected path")
		}
		switch r.Do {
		case contracts.DeskTaskWrite:
			file = *r.Text
		case contracts.DeskTaskRead:
			out.Shown = file
		default:
			t.Fatal("unexpected request")
		}
		out.Files = []contracts.DeskFile{{Path: path, Bytes: int64(len(file))}}
		return out, 20
	}
	s.l.over = func() bool { return s.l.came["play completed"] == 2 }
	s.l.run(t, 18000)
	var played []contracts.ActionCommand
	for _, cmd := range s.l.commands {
		if cmd.Action.PlayParams != nil {
			played = append(played, cmd)
		}
	}
	if len(played) != 2 || strokes != 3 || s.l.came["play completed"] != 2 {
		t.Fatalf("strokes %d, actions %v", strokes, s.l.came)
	}
	raw, err := contracts.Encode(played[0])
	if err != nil || string(raw) != file || !reflect.DeepEqual(played[0].Action, played[1].Action) || played[0].CommandID == played[1].CommandID {
		t.Error("the file or the encore differs from the original performance")
	}
	twin := mind.New()
	for _, input := range s.l.inputs {
		if _, err := twin.Take(input); err != nil {
			t.Fatal(err)
		}
	}
	if save(t, twin) != save(t, s.l.mind) {
		t.Error("replay changed the mind")
	}
}
