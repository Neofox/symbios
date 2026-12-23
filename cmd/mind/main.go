// Command mind is a creature's mind (ADR 0028). It connects to a running
// world with the creature's key, lives there, and keeps its life in a
// directory of its own.
package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"symbios/generated/go/contracts"
	"symbios/internal/mind"
	"symbios/internal/mind/live"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("mind: exiting", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) (err error) {
	key, dir := os.Getenv("SYMBIOS_CREATURE_KEY"), os.Getenv("SYMBIOS_MIND_DIR")
	if len(key) < 24 {
		return errors.New("SYMBIOS_CREATURE_KEY must be set, at least 24 characters, as for the runtime")
	}
	if dir == "" {
		return errors.New("SYMBIOS_MIND_DIR must name the directory that keeps this creature's life")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Chance decides who a newborn is. Nobody is told.
	var seed [8]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return err
	}
	m, j, err := live.Begin(dir, mind.Birth{WorldID: contracts.WorldID(env("SYMBIOS_WORLD_ID", "wld_island")),
		CreatureID: contracts.EntityID(env("SYMBIOS_CREATURE_ID", "ent_000001")), Seed: binary.LittleEndian.Uint64(seed[:])})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, j.Close()) }()
	log.Info("mind: awake", "inputs", m.Inputs, "tick", m.Tick)
	l := live.Life{Mind: m, Journal: j, URL: env("SYMBIOS_RUNTIME_URL", "http://127.0.0.1:8080"), Key: key, Log: log}
	return l.Run(ctx)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
