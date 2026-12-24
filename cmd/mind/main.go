// Command mind is a creature's mind (ADR 0028). It connects to a running
// world with the creature's key, lives there, and keeps its life in a
// database or a directory of its own. With a database, a key and prices that a
// person has confirmed, it can ask language models.
//
//	mind             lives
//	mind -move       lives, and moves to the world that runs now if its own is no
//	                 more. It keeps itself, and what it built stays behind
//	mind -ask FILE   puts the questions of FILE to the models, and says what
//	                 each cost (worldlab questions writes such a file)
package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/mind/budget"
	"symbios/internal/mind/db"
	"symbios/internal/mind/desk"
	"symbios/internal/mind/live"
	"symbios/internal/mind/models"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("mind: exiting", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) (err error) {
	file := flag.String("ask", "", "put the questions of this file to the models and end")
	move := flag.Bool("move", false, "go on in the world that runs now, if this life belongs to one that is no more")
	flag.Parse()
	key, dir, url := os.Getenv("SYMBIOS_CREATURE_KEY"), os.Getenv("SYMBIOS_MIND_DIR"), os.Getenv("SYMBIOS_MIND_DATABASE_URL")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	creature := contracts.EntityID(env("SYMBIOS_CREATURE_ID", "ent_000001"))
	var d *db.DB
	var spending budget.Store
	if url != "" {
		if d, err = db.Open(ctx, url); err != nil {
			return err
		}
		defer d.Close()
		spending = d.Spending()
	}
	thinker, why, err := models.FromEnv(os.Getenv, spending, creature, log)
	if err != nil {
		return err
	}
	if *file != "" {
		if thinker == nil {
			return errors.New("no model can be asked: " + why)
		}
		return ask(ctx, thinker, *file, os.Stdout)
	}
	if len(key) < 24 {
		return errors.New("SYMBIOS_CREATURE_KEY must be set, at least 24 characters, as for the runtime")
	}
	if (dir == "") == (url == "") {
		return errors.New("either SYMBIOS_MIND_DATABASE_URL or SYMBIOS_MIND_DIR must say where this creature's life is kept")
	}

	// Chance decides who a newborn is. Nobody is told.
	var seed [8]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return err
	}
	birth := mind.Birth{WorldID: contracts.WorldID(env("SYMBIOS_WORLD_ID", "wld_island")), CreatureID: creature, Seed: binary.LittleEndian.Uint64(seed[:])}
	m, j, err := begin(ctx, d, dir, birth)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, j.Close()) }()
	log.Info("mind: awake", "inputs", m.Inputs, "tick", m.Tick)
	l := live.Life{Mind: m, Journal: j, URL: env("SYMBIOS_RUNTIME_URL", "http://127.0.0.1:8080"), Key: key, Log: log, Move: *move}
	if at := os.Getenv("SYMBIOS_DESK_URL"); at != "" {
		machine, err := desk.New(at, os.Getenv("SYMBIOS_DESK_KEY"), log)
		if err != nil {
			return err
		}
		l.Desk = machine.Do
	}
	if thinker != nil {
		l.Think, l.Spending, l.Models = thinker.Think, thinker.Ledger.Status, contracts.PanelModels{On: true}
		log.Info("mind: it can ask models", "judgements", thinker.Quick.ID, "small", thinker.Small.ID, "deep", thinker.Deep.ID)
	} else {
		l.Models = contracts.PanelModels{Why: new(contracts.PanelText("No model is asked: " + why + "."))}
		log.Info("mind: it lives by its own rules alone", "why", why)
	}
	return l.Run(ctx)
}

// begin opens the life where the settings keep it, in d if there is one. One
// database can hold several lives, and one ledger for all of them. So a new life
// takes a new name there, and never a new database, which would forget what was
// spent this month.
func begin(ctx context.Context, d *db.DB, dir string, birth mind.Birth) (*mind.Mind, live.Journal, error) {
	if d == nil {
		return live.Begin(dir, birth)
	}
	j, m, err := d.OpenLife(ctx, env("SYMBIOS_LIFE", string(birth.WorldID)+"/"+string(birth.CreatureID)))
	if err != nil {
		return nil, nil, err
	}
	if err := live.Born(m, j, birth); err != nil {
		return nil, nil, errors.Join(err, j.Close())
	}
	return m, j, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
