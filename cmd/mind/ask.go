package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"symbios/internal/mind"
	"symbios/internal/mind/budget"
	"symbios/internal/mind/models"
)

// ask puts the questions of a file to the real models and prints what each
// used, cost and answered. It is how the size of a thought is measured. The
// ledger holds it to its limits, like the mind itself. Nothing is asked twice,
// and the first question without an answer ends it.
func ask(ctx context.Context, th *models.Thinker, file string, out io.Writer) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var questions []mind.Question
	if err := json.Unmarshal(raw, &questions, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	var last budget.Reservation
	th.Settled = func(r budget.Reservation) { last = r }
	names := map[mind.Layer]string{mind.Judgement: "judgement", mind.SmallThought: "small", mind.DeepThought: "deep"}
	total := int64(0)
	run := time.Now().UnixMilli()
	fmt.Fprintf(out, "%-9s %-8s %7s %7s %7s %7s %9s %8s\n", "layer", "about", "in", "cached", "out", "thought", "dollars", "seconds")
	for i, q := range questions {
		q.ID = fmt.Sprintf("req_ask%d%03d", run, i)
		last = budget.Reservation{}
		a := th.Think(ctx, q)
		total += a.Micros
		u := last.Usage
		fmt.Fprintf(out, "%-9s %-8s %7d %7d %7d %7d %9.5f %8.1f\n", names[q.Layer], q.About, u.Input, u.Cached, u.Output, u.Reasoning, float64(a.Micros)/1e6, last.Latency.Seconds())
		switch {
		case a.Failed != "":
			fmt.Fprintf(out, "in all %.5f dollars\n", float64(total)/1e6)
			return errors.New("no answer: " + a.Failed)
		case q.Layer == mind.Judgement:
			for _, j := range q.Judge {
				if got, ok := a.Judged[j.Name]; ok {
					fmt.Fprintf(out, "    %-34s %.2f %s\n", j.Name, float64(got.Permille)/1000, got.Option)
				}
			}
		default:
			tell(out, a)
			for _, g := range a.Guesses {
				fmt.Fprintf(out, "    - %s\n", strings.TrimSpace(strings.Join([]string{string(g.Says), g.Kind, strings.Join(g.Items, " + ")}, " ")))
			}
		}
	}
	fmt.Fprintf(out, "in all %.5f dollars\n", float64(total)/1e6)
	return nil
}

// tell prints a thought with all that comes with it.
func tell(out io.Writer, a mind.Answer) {
	in := a.Inwards
	fmt.Fprintf(out, "    %s\n", a.Thought)
	for _, part := range [][2]string{{"says", in.Said}, {"feels", in.Mood}, {"takes the name", in.Name}, {"remembers", in.Remember}, {"wants to think about", in.Ponder}, {"keeps in mind", strings.Join(in.Memos, " / ")}} {
		if part[1] != "" {
			fmt.Fprintf(out, "    %s: %s\n", part[0], part[1])
		}
	}
	for _, s := range in.Steps {
		fmt.Fprintf(out, "    > %s %s %s %d\n", s.Do, s.What, strings.Join(s.Items, " + "), s.Count)
	}
	if p := in.Project; p != nil {
		fmt.Fprintf(out, "    project %s: %s (%s) %v\n", p.Do, p.Title, p.Why, p.Steps)
		for _, layer := range p.Drawing {
			fmt.Fprintf(out, "      %s\n", strings.Join(layer, "  "))
		}
	}
	if w := in.Work; w != nil {
		fmt.Fprintf(out, "    a work: %s %s\n", w.Title, w.Words)
		for _, row := range w.Picture {
			fmt.Fprintf(out, "      %s\n", row)
		}
		for _, layer := range w.Shape {
			fmt.Fprintf(out, "      %s\n", strings.Join(layer, "  "))
		}
	}
	if t := in.Tune; t != nil {
		fmt.Fprintf(out, "    a tune: %s, %d a minute: %s\n", t.Title, t.Beat, strings.Join(t.Notes, " "))
	}
	if s := a.Stroke; s != nil {
		fmt.Fprintf(out, "    types: %s %s (making: %s)\n%s%s\n", s.Do, s.Path, s.Making, s.Command, s.Text)
	}
	if in.Letter != "" {
		fmt.Fprintf(out, "    a letter: %s\n", in.Letter)
	}
}
