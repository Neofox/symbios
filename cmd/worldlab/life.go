package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"time"

	c "symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/mind/journal"
	"symbios/internal/mind/lab"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

// A life in the lab: a mind in the creature of a cold world, with no network
// and no waiting. Its record is the same as that of a live one.

// labLife is a mind that lives here, and writes its life down if it has a
// journal. No model answers it.
type labLife struct {
	lab.Life
	journal *journal.Journal
	verbs   map[mind.Verb]int
}

func (l *labLife) Take(r c.MindReply) (runtime.LabWant, error) {
	w, err := l.Life.Take(r)
	if err == nil && w.Act != nil {
		l.verbs[l.Mind.Doing.Idea.Verb]++
	}
	if err == nil && l.journal != nil && l.journal.Full() {
		err = l.journal.Save(l.Mind)
	}
	return runtime.LabWant{Look: w.Look, Act: w.Act}, err
}

// run lives ticks from birth and returns a digest of every event of the world
// and of the mind at the end.
func (l *labLife) run(data runtime.WorldData, birth mind.Birth, ticks c.Tick) (string, error) {
	if _, err := l.Input(mind.Input{Birth: &birth}); err != nil {
		return "", err
	}
	sum := sha256.New()
	err := runtime.RunLabLife(data, ticks, func() time.Time { return time.Unix(0, 0) }, birth.CreatureID, l, func(_ *world.State, events []c.WorldEvent) error {
		for _, e := range events {
			raw, err := c.Marshal(e)
			if err != nil {
				return err
			}
			sum.Write(raw)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	raw, err := l.Mind.Save()
	if err != nil {
		return "", err
	}
	sum.Write(raw)
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func newLabLife() *labLife {
	return &labLife{Life: lab.Life{Mind: mind.New()}, verbs: map[mind.Verb]int{}}
}

// lifeCommand lives one life and records it, or checks a recorded one.
func lifeCommand(args []string, out io.Writer, verify bool) error {
	flags := flag.NewFlagSet("life", flag.ContinueOnError)
	seed := flags.Uint64("seed", 1, "what chance gives the mind at birth")
	hours := flags.Float64("hours", 1, "how long to live, in the world's hours; its day has 12")
	dir := flags.String("out", "", "the directory of the life: new to record, existing to verify")
	worldDir := flags.String("world", "worlds/island", "the world to live in")
	assets := flags.String("assets", "assets/runtime", "its assets")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *dir == "" || flags.NArg() > 0 || *hours <= 0 || *hours > 24*365 {
		return errors.New("life: -out and a sensible -hours are required")
	}
	data, err := runtime.LoadWorld(*worldDir, *assets)
	if err != nil {
		return err
	}
	if verify {
		return verifyLife(*dir, data, out)
	}
	if entries, err := os.ReadDir(*dir); err == nil && len(entries) > 0 {
		return fmt.Errorf("life: %s is not empty", *dir)
	}
	j, _, err := journal.Open(*dir)
	if err != nil {
		return err
	}
	defer func() { _ = j.Close() }()
	l := newLabLife()
	l.journal, l.Write = j, j.Append
	ticks := c.Tick(*hours * 3_600_000 / float64(data.Manifest.Clock.StepMillis))
	digest, err := l.run(data, mind.Birth{WorldID: data.Manifest.WorldID, CreatureID: "ent_000001", Seed: *seed}, ticks)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*dir+"/digest", []byte(fmt.Sprintf("%d %s\n", ticks, digest)), 0o600); err != nil {
		return err
	}
	return tellLife(out, l, digest)
}

func tellLife(out io.Writer, l *labLife, digest string) error {
	k := l.Mind.Known
	fmt.Fprintf(out, "lived to tick %d in %d inputs: %d squares of ground, %d kinds of things, %d actions\n", l.Mind.Tick, l.Mind.Inputs, len(k.Been), len(k.Kinds), l.Mind.Commands)
	for _, v := range slices.Sorted(maps.Keys(l.verbs)) {
		fmt.Fprintf(out, "  %-8s %d\n", v, l.verbs[v])
	}
	var food []string
	for _, name := range slices.Sorted(maps.Keys(k.Kinds)) {
		if k.Kinds[name].Tried[mind.Eat] == mind.Good {
			food = append(food, name)
		}
	}
	fmt.Fprintf(out, "found good to eat: %v\ndigest %s\n", food, digest)
	return nil
}

// verifyLife lives the record again, and then the whole life anew in a fresh
// world. Both must end as the recorded one did.
func verifyLife(dir string, data runtime.WorldData, out io.Writer) error {
	raw, err := os.ReadFile(dir + "/digest")
	if err != nil {
		return err
	}
	var ticks c.Tick
	var want string
	if _, err := fmt.Sscanf(string(raw), "%d %s", &ticks, &want); err != nil {
		return fmt.Errorf("life: a damaged digest: %w", err)
	}
	again := mind.New()
	if err := journal.Relive(dir, func(in mind.Input) error { _, err := again.Take(in); return err }); err != nil {
		return err
	}
	fresh := newLabLife()
	digest, err := fresh.run(data, again.Birth, ticks)
	if err != nil {
		return err
	}
	a, err := again.Save()
	if err != nil {
		return err
	}
	b, err := fresh.Mind.Save()
	if err != nil {
		return err
	}
	if digest != want || string(a) != string(b) {
		return errors.New("life: lived again, it was another life")
	}
	fmt.Fprintf(out, "the same life: %d ticks, %d inputs, digest %s\n", ticks, again.Inputs, digest)
	return nil
}

// questionsCommand lives a life whose models are made up, and writes down some
// of its questions of each layer, spread over the life. cmd/mind can put them
// to the real models, to measure what a thought costs. This command asks none.
func questionsCommand(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("questions", flag.ContinueOnError)
	seed := flags.Uint64("seed", 1, "what chance gives the mind at birth")
	hours := flags.Float64("hours", 24, "how long to live, in the world's hours; its day has 12")
	file := flags.String("out", "", "the new file for the questions")
	counts := map[mind.Layer]*int{mind.Judgement: flags.Int("judgements", 6, "how many of them"), mind.SmallThought: flags.Int("small", 3, "how many small thoughts"), mind.DeepThought: flags.Int("deep", 2, "how many deep thoughts")}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *file == "" || flags.NArg() > 0 || *hours <= 0 || *hours > 24*30 {
		return errors.New("questions: -out and sensible -hours are required")
	}
	data, err := runtime.LoadWorld("worlds/island", "assets/runtime")
	if err != nil {
		return err
	}
	asked := map[mind.Layer][]mind.Question{}
	l := newLabLife()
	l.Think = lab.Eager(func(q mind.Question) { asked[q.Layer] = append(asked[q.Layer], q) })
	ticks := c.Tick(*hours * 3_600_000 / float64(data.Manifest.Clock.StepMillis))
	if _, err := l.run(data, mind.Birth{WorldID: data.Manifest.WorldID, CreatureID: "ent_000001", Seed: *seed}, ticks); err != nil {
		return err
	}
	var chosen []mind.Question
	for layer := mind.Judgement; layer <= mind.DeepThought; layer++ {
		all, n := asked[layer], *counts[layer]
		for i := range min(n, len(all)) {
			chosen = append(chosen, all[i*len(all)/min(n, len(all))])
		}
		fmt.Fprintf(out, "layer %d: %d asked, %d kept\n", layer, len(all), min(n, len(all)))
	}
	raw, err := json.Marshal(chosen, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	f, err := os.OpenFile(*file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(raw, '\n'))
	return errors.Join(err, f.Close())
}
