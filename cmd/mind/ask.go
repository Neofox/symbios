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
			fmt.Fprintf(out, "    %s\n", a.Thought)
			for _, g := range a.Guesses {
				fmt.Fprintf(out, "    - %s\n", strings.TrimSpace(strings.Join([]string{string(g.Says), g.Kind, strings.Join(g.Items, " + ")}, " ")))
			}
		}
	}
	fmt.Fprintf(out, "in all %.5f dollars\n", float64(total)/1e6)
	return nil
}
