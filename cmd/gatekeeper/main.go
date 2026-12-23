// Command gatekeeper runs the creature's own computer behind its fence, and
// lets the creature's mind use it, one thing at a time (ADR 0031).
//
//	gatekeeper          starts the machine, tries every way out of it, and serves
//	gatekeeper -check   starts it, tries the ways out, says so and ends
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"symbios/internal/gatekeeper"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("gatekeeper: exiting", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) (err error) {
	check := flag.Bool("check", false, "start the machine, try every way out of it, and end")
	flag.Parse()
	key, dir, addr := os.Getenv("SYMBIOS_DESK_KEY"), os.Getenv("SYMBIOS_DESK_DIR"), os.Getenv("SYMBIOS_DESK_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8095"
	}
	if host, _, err := net.SplitHostPort(addr); err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("SYMBIOS_DESK_ADDR must be an address of this computer alone, such as 127.0.0.1:8095")
	}
	if dir == "" {
		return errors.New("SYMBIOS_DESK_DIR must say where the machine is kept")
	}
	if !*check && len(key) < 24 {
		return errors.New("SYMBIOS_DESK_KEY must be set, at least 24 characters, as for the mind")
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	m := &gatekeeper.Lima{Dir: dir, Log: log}
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		err = errors.Join(err, m.Stop(end))
	}()
	if err := m.Start(ctx); err != nil {
		return err
	}
	if *check {
		return nil
	}
	diary, err := os.OpenFile(filepath.Join(dir, "diary.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer diary.Close()
	k := &gatekeeper.Keeper{Machine: m, Key: key, Diary: diary, Log: log, Now: time.Now}
	if os.Getenv("SYMBIOS_DESK_READING") == "1" {
		k.Library = gatekeeper.NewLibrary()
	}
	if at := os.Getenv("SYMBIOS_DESK_REPOSITORY"); at != "" {
		name := os.Getenv("SYMBIOS_DESK_AUTHOR")
		r := &gatekeeper.Repository{Dir: filepath.Join(dir, "repository"), URL: at, Key: os.Getenv("SYMBIOS_DESK_REPOSITORY_KEY"), Name: name, Mail: name + "@users.noreply.github.com"}
		if name == "" {
			return errors.New("SYMBIOS_DESK_AUTHOR must be the name of the account that the repository belongs to")
		}
		if err := r.Ready(); err != nil {
			return err
		}
		k.Repository = r
	}
	log.Info("gatekeeper: beside typing", "reading", k.Library != nil, "repository", k.Repository != nil)
	srv := &http.Server{Addr: addr, Handler: k, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 80 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8 << 10}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("gatekeeper: serving", "addr", addr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	end, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(end)
}
