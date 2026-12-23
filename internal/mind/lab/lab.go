// Package lab lets a mind live where there is no door and no clock: in tests
// and in World Lab. Its models are made up, or their answers were recorded.
package lab

import (
	"cmp"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
)

// Life is a mind in the lab.
type Life struct {
	Mind *mind.Mind
	// Write keeps an input before the mind takes it. It may be nil.
	Write func(mind.Input) error
	// Think answers a question, that many ticks later. Nil is a mind that no
	// model answers.
	Think func(mind.Question) (mind.Answer, contracts.Tick)
	// Type does something on a made-up machine, and shows it that many ticks
	// later. Nil is a machine that stays dark.
	Type func(contracts.DeskRequest) (contracts.DeskReply, contracts.Tick)

	due []due
}

type due struct {
	at contracts.Tick
	in mind.Input
}

func (l *Life) wait(d due) {
	i, _ := slices.BinarySearchFunc(l.due, d, func(a, b due) int { return cmp.Or(cmp.Compare(a.at, b.at), -1) })
	l.due = slices.Insert(l.due, i, d)
}

// Input lets the mind take one input.
func (l *Life) Input(in mind.Input) (mind.Want, error) {
	if l.Write != nil {
		if err := l.Write(in); err != nil {
			return mind.Want{}, err
		}
	}
	w, err := l.Mind.Take(in)
	if err != nil {
		return w, err
	}
	if w.Type != nil {
		s, after := contracts.DeskReply{Refused: new(contracts.DeskRefusalOff)}, contracts.Tick(0)
		if l.Type != nil {
			s, after = l.Type(*w.Type)
		}
		s.ID = w.Type.ID
		l.wait(due{l.Mind.Tick + after, mind.Input{Screen: &s}})
	}
	if w.Ask != nil {
		a, after := mind.Answer{Failed: "off"}, contracts.Tick(0)
		if l.Think != nil {
			a, after = l.Think(*w.Ask)
		}
		a.ID = w.Ask.ID
		l.wait(due{l.Mind.Tick + after, mind.Input{Answer: &a}})
	}
	return w, nil
}

// Take lets it take what the world says, after what is due by now.
func (l *Life) Take(r contracts.MindReply) (mind.Want, error) {
	var want mind.Want
	for len(l.due) > 0 && l.due[0].at <= l.Mind.Tick {
		in := l.due[0].in
		l.due = l.due[1:]
		w, err := l.Input(in)
		if err != nil {
			return want, err
		}
		want.Look = want.Look || w.Look
	}
	w, err := l.Input(mind.Input{Reply: &r})
	want.Look, want.Act = want.Look || w.Look, w.Act
	return want, err
}

// Eager is a made-up model that is sure of nothing and finds everything worth
// more thought. It serves to collect questions of every layer.
func Eager(keep func(mind.Question)) func(mind.Question) (mind.Answer, contracts.Tick) {
	return func(q mind.Question) (mind.Answer, contracts.Tick) {
		keep(q)
		a := mind.Answer{Thought: "Hm."}
		if q.Layer == mind.Judgement {
			a = mind.Answer{Judged: map[string]mind.Judged{}}
			for _, j := range q.Judge {
				a.Judged[j.Name] = mind.Judged{Permille: 500}
				if n := len(j.Options); n > 0 {
					a.Judged[j.Name] = mind.Judged{Permille: 500, Option: j.Options[n-1]}
				}
			}
		}
		return a, 100
	}
}
