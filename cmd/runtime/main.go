// Command runtime is the Symbios composition root: it loads one world, runs
// the fixed-step loop and serves the observer API.
//
// Configuration is environment-only (see .env.example). Secrets are read from
// the environment and never logged.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"symbios/internal/api"
	"symbios/internal/budget"
	"symbios/internal/runtime"
	"symbios/internal/store"
	"symbios/internal/world"
)

type config struct {
	addr        string
	worldDir    string
	assetDir    string
	commandFile string
	databaseURL string
	adminToken  string
	pricingFile string
	timeScale   float64
}

func loadConfig() (config, error) {
	c := config{
		addr:        env("SYMBIOS_ADDR", "127.0.0.1:8080"),
		worldDir:    env("SYMBIOS_WORLD_DIR", "worlds/island"),
		assetDir:    env("SYMBIOS_ASSET_DIR", "assets/runtime"),
		commandFile: os.Getenv("SYMBIOS_COMMAND_FILE"),
		databaseURL: os.Getenv("SYMBIOS_DATABASE_URL"),
		adminToken:  os.Getenv("SYMBIOS_ADMIN_TOKEN"),
		pricingFile: os.Getenv("SYMBIOS_PRICING_FILE"),
		timeScale:   1,
	}
	if v := os.Getenv("SYMBIOS_TIME_SCALE"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 || f > 1000 {
			return c, fmt.Errorf("SYMBIOS_TIME_SCALE must be in (0, 1000], got %q", v)
		}
		c.timeScale = f
	}
	if c.adminToken != "" && len(c.adminToken) < 24 {
		return c, errors.New("SYMBIOS_ADMIN_TOKEN must be at least 24 characters")
	}
	return c, api.CheckBind(c.addr, c.adminToken)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("runtime: exiting", "err", err)
		os.Exit(1)
	}
}

// productionSystems are the world systems the runtime steps before the
// actions (plan 5, W9): the liquids, so a dig is answered at the next water
// step.
func productionSystems() []world.System {
	return []world.System{world.LiquidSystem{}}
}

func run(log *slog.Logger) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	commands, err := loadCommands(cfg.commandFile)
	if err != nil {
		return err
	}
	data, err := runtime.LoadWorld(cfg.worldDir, cfg.assetDir)
	if err != nil {
		return err
	}

	events := runtime.NewMemoryEventLog()
	rt, err := runtime.New(runtime.Config{TimeScale: cfg.timeScale, Logger: log}, data, productionSystems(), events)
	if err != nil {
		return err
	}

	prices := budget.PriceTable{}
	if cfg.pricingFile != "" {
		if prices, err = budget.LoadPriceTable(cfg.pricingFile); err != nil {
			return err
		}
	}
	if !prices.Verified {
		log.Warn("runtime: pricing not verified by an operator; every inference grant will be refused (rule-based cognition only)")
	}

	var budgetStore budget.Store = budget.NewMemoryStore()
	if cfg.databaseURL != "" {
		pool, err := store.Open(ctx, cfg.databaseURL)
		if err != nil {
			return err
		}
		defer pool.Close()
		applied, err := store.Migrate(ctx, pool)
		if err != nil {
			return err
		}
		log.Info("runtime: migrations", "applied", applied)
		lock, err := store.AcquireWriter(ctx, pool, string(rt.WorldID()))
		if err != nil {
			return err
		}
		defer func() { _ = lock.Release(context.Background()) }()
		budgetStore = store.NewBudgetStore(pool)
	} else {
		log.Warn("runtime: SYMBIOS_DATABASE_URL unset; usage ledger is in memory and resets on restart (development only)")
	}
	// Wave 0A: the durable event log and checkpoints land in Wave 1B.
	log.Warn("runtime: world events are held in memory in Wave 0A and do not survive restart")

	ledger, err := budget.NewLedger(budgetStore, prices, budget.DefaultPolicy(), nil)
	if err != nil {
		return err
	}

	if err := rt.Start(ctx); err != nil {
		return err
	}

	// Each creature's commands run in file order, the next once the last ends.
	script := runtime.NewCommandScript(commands)
	if err := script.Pump(ctx, rt); err != nil {
		return err
	}
	rt.AfterTick(func(ctx context.Context) error { return script.Pump(ctx, rt) })

	srv := api.NewHTTPServer(cfg.addr, (&api.Server{Runtime: rt, Events: events, Budget: ledger, AdminToken: cfg.adminToken, Logger: log}).Handler())
	errc := make(chan error, 2)
	go func() { errc <- rt.Run(ctx) }()
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()
	log.Info("runtime: listening", "addr", cfg.addr, "world", rt.WorldID(), "epoch", rt.Epoch(), "bundle", data.Bundle.ID(), "admin", cfg.adminToken != "")

	select {
	case <-ctx.Done():
	case err = <-errc:
	}
	stop()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if serr := srv.Shutdown(shutdown); serr != nil && err == nil {
		err = serr
	}
	return err
}
