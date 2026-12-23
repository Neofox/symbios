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

	"symbios/generated/go/contracts"
	"symbios/internal/api"
	"symbios/internal/budget"
	"symbios/internal/runtime"
	"symbios/internal/store"
	"symbios/internal/store/filelog"
)

type config struct {
	addr        string
	worldDir    string
	assetDir    string
	commandFile string
	databaseURL string
	adminToken  string
	creatureKey string
	pricingFile string
	timeScale   float64
	// store is the world's event log (J1): storePostgres, storeFile or
	// storeMemory.
	store           string
	storeDir        string
	checkpointEvery int
}

// The world stores SYMBIOS_STORE selects (J1).
const (
	storePostgres = "postgres"
	storeFile     = "file"
	storeMemory   = "memory"
)

func loadConfig() (config, error) {
	c := config{
		addr:            env("SYMBIOS_ADDR", "127.0.0.1:8080"),
		worldDir:        env("SYMBIOS_WORLD_DIR", "worlds/island"),
		assetDir:        env("SYMBIOS_ASSET_DIR", "assets/runtime"),
		commandFile:     os.Getenv("SYMBIOS_COMMAND_FILE"),
		databaseURL:     os.Getenv("SYMBIOS_DATABASE_URL"),
		adminToken:      os.Getenv("SYMBIOS_ADMIN_TOKEN"),
		creatureKey:     os.Getenv("SYMBIOS_CREATURE_KEY"),
		pricingFile:     os.Getenv("SYMBIOS_PRICING_FILE"),
		timeScale:       1,
		store:           os.Getenv("SYMBIOS_STORE"),
		storeDir:        os.Getenv("SYMBIOS_STORE_DIR"),
		checkpointEvery: runtime.DefaultCheckpointEveryTicks,
	}
	if v := os.Getenv("SYMBIOS_TIME_SCALE"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || !(f > 0 && f <= 1000) {
			return c, fmt.Errorf("SYMBIOS_TIME_SCALE must be in (0, 1000], got %q", v)
		}
		c.timeScale = f
	}
	if c.store == "" {
		c.store = storeMemory
		if c.databaseURL != "" {
			c.store = storePostgres
		}
	}
	switch c.store {
	case storePostgres:
		if c.databaseURL == "" {
			return c, errors.New("SYMBIOS_STORE=postgres needs SYMBIOS_DATABASE_URL")
		}
	case storeFile:
		if c.storeDir == "" {
			return c, errors.New("SYMBIOS_STORE=file needs SYMBIOS_STORE_DIR")
		}
	case storeMemory:
	default:
		return c, fmt.Errorf("SYMBIOS_STORE must be postgres, file or memory, got %q", c.store)
	}
	if v := os.Getenv("SYMBIOS_CHECKPOINT_EVERY_TICKS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 600 {
			return c, fmt.Errorf("SYMBIOS_CHECKPOINT_EVERY_TICKS must be in [1, 600], got %q", v)
		}
		c.checkpointEvery = n
	}
	if c.adminToken != "" && len(c.adminToken) < 24 {
		return c, errors.New("SYMBIOS_ADMIN_TOKEN must be at least 24 characters")
	}
	if c.creatureKey != "" && len(c.creatureKey) < 24 {
		return c, errors.New("SYMBIOS_CREATURE_KEY must be at least 24 characters")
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

	prices := budget.PriceTable{}
	if cfg.pricingFile != "" {
		if prices, err = budget.LoadPriceTable(cfg.pricingFile); err != nil {
			return err
		}
	}
	if !prices.Verified {
		log.Warn("runtime: pricing not verified by an operator; every inference grant will be refused (rule-based cognition only)")
	}

	worldID := data.Manifest.WorldID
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
		// The Postgres world log takes the world's writer lock on its own
		// pool (openLog); another session asking for it here would be refused.
		if cfg.store != storePostgres {
			lock, err := store.AcquireWriter(ctx, pool, string(worldID))
			if err != nil {
				return err
			}
			defer releaseLock(lock)
		}
		budgetStore = store.NewBudgetStore(pool)
	} else {
		log.Warn("runtime: SYMBIOS_DATABASE_URL unset; usage ledger is in memory and resets on restart (development only)")
	}

	events, release, err := openLog(ctx, cfg, worldID)
	if err != nil {
		return err
	}
	defer release()
	if cfg.store == storeMemory {
		log.Warn("runtime: SYMBIOS_STORE=memory; world events and checkpoints are held in memory and do not survive restart (development only)")
	} else {
		log.Info("runtime: world store", "store", cfg.store, "checkpointEveryTicks", cfg.checkpointEvery)
	}

	ledger, err := budget.NewLedger(budgetStore, prices, budget.DefaultPolicy(), nil)
	if err != nil {
		return err
	}

	rt, err := startWorld(ctx, cfg, log, data, events)
	if err != nil {
		return err
	}

	// Each creature's commands run in file order, the next once the last ends.
	script := runtime.NewCommandScript(commands)
	if err := script.Pump(ctx, rt); err != nil {
		return err
	}
	rt.AfterTick(func(ctx context.Context) error { return script.Pump(ctx, rt) })

	server := &api.Server{Runtime: rt, Events: events, Budget: ledger, AdminToken: cfg.adminToken, CreatureKey: cfg.creatureKey, Logger: log}
	srv := api.NewHTTPServer(cfg.addr, server.Handler())
	ran, served := make(chan error, 1), make(chan error, 1)
	go func() { ran <- rt.Run(ctx) }()
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			served <- err
		}
	}()
	log.Info("runtime: listening", "addr", cfg.addr, "world", rt.WorldID(), "epoch", rt.Epoch(), "bundle", data.Bundle.ID(), "admin", cfg.adminToken != "")

	running := true
	select {
	case <-ctx.Done():
	case err = <-ran:
		running = false
	case err = <-served:
	}
	stop()
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if serr := srv.Shutdown(shutdown); serr != nil && err == nil {
		err = serr
	}
	// A mind that leaves is an event, so the doors close before the log does.
	server.CloseDoors()
	// The loop finishes its tick before the deferred release closes the log.
	// The wait is bounded: a tick's commit runs under runtime.Config's
	// CommitTimeout, after which Run returns the failure (the file store's
	// fsync, which ignores contexts, is the one exception). Returning before
	// the loop does would close the log under a running commit.
	if running {
		if rerr := <-ran; rerr != nil && err == nil {
			err = rerr
		}
	}
	return err
}

// openLog opens the world's event log that cfg.store selects (J1) and returns
// a func that releases what it holds.
//   - postgres: a pool of its own (pre-flight M16), Migrate, the world's
//     writer lock (a second writer gets store.ErrWriterActive), then
//     lock.OpenWorldLog. The release unlocks and closes the pool.
//   - file: filelog.Open on cfg.storeDir, whose lock refuses a second writer
//     (filelog.ErrLocked). The release closes the log and its lock.
//   - memory: runtime.NewMemoryEventLog; nothing survives the process.
//
// Errors never carry the database URL.
func openLog(ctx context.Context, cfg config, worldID contracts.WorldID) (runtime.EventLog, func(), error) {
	switch cfg.store {
	case storeFile:
		l, err := filelog.Open(cfg.storeDir, worldID, filelog.Options{})
		if err != nil {
			return nil, nil, fmt.Errorf("runtime: open the file store: %w", err)
		}
		return l, func() { _ = l.Close() }, nil
	case storePostgres:
		pool, err := store.Open(ctx, cfg.databaseURL)
		if err != nil {
			return nil, nil, fmt.Errorf("runtime: open the Postgres store: %w", err)
		}
		if _, err := store.Migrate(ctx, pool); err != nil {
			pool.Close()
			return nil, nil, fmt.Errorf("runtime: open the Postgres store: %w", err)
		}
		lock, err := store.AcquireWriter(ctx, pool, string(worldID))
		if err != nil {
			pool.Close()
			return nil, nil, fmt.Errorf("runtime: open the Postgres store: %w", err)
		}
		release := func() {
			releaseLock(lock)
			pool.Close()
		}
		l, err := lock.OpenWorldLog(ctx)
		if err != nil {
			release()
			return nil, nil, fmt.Errorf("runtime: open the Postgres store: %w", err)
		}
		return l, release, nil
	case storeMemory:
		return runtime.NewMemoryEventLog(), func() {}, nil
	}
	return nil, nil, fmt.Errorf("runtime: unknown store %q", cfg.store)
}

// releaseTimeout bounds the writer lock's unlock at exit, so a stalled
// Postgres cannot hold the process open after a failed commit. Postgres drops
// the lock with the session anyway. The pool's Close that follows is bounded
// by pgxpool itself (15 s per connection); with a frozen postmaster the
// process exited about 20 s after the failed commit (M1 Max).
const releaseTimeout = 5 * time.Second

// releaseLock unlocks lock within releaseTimeout.
func releaseLock(lock *store.WriterLock) {
	ctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
	defer cancel()
	_ = lock.Release(ctx)
}

// startWorld builds the runtime on events and starts it. The log's cursor
// decides (Task 5): an empty log starts cold (New, then Start commits
// world_started{cold_start} with the tick-0 checkpoint); a log that holds
// events is restored (Restore replays its tail into a new epoch, then Start
// commits world_started{restored}). Restore refuses a damaged or diverged log
// and leaves it untouched (D8), so startup fails rather than starting over.
func startWorld(ctx context.Context, cfg config, log *slog.Logger, data runtime.WorldData, events runtime.EventLog) (*runtime.Runtime, error) {
	rcfg := runtime.Config{TimeScale: cfg.timeScale, Logger: log, CheckpointEveryTicks: cfg.checkpointEvery,
		// A command file drives the creatures itself, so no mind can connect.
		Door: cfg.commandFile == ""}
	worldID := data.Manifest.WorldID
	cursor := events.Cursor(worldID)
	if cursor == 0 {
		rt, err := runtime.New(rcfg, data, runtime.ProductionSystems(), events)
		if err != nil {
			return nil, err
		}
		return rt, rt.Start(ctx)
	}
	began := time.Now()
	rt, err := runtime.Restore(ctx, rcfg, data, runtime.ProductionSystems(), events)
	if err != nil {
		return nil, err
	}
	if err := rt.Start(ctx); err != nil {
		return nil, err
	}
	// Restore read the same checkpoint; read it again to report the tail.
	attrs := []any{"world", worldID, "events", cursor, "tick", rt.Snapshot().Tick, "epoch", rt.Epoch(), "elapsed", time.Since(began).String()}
	if cp, ok, err := events.LatestCheckpoint(ctx, worldID); err == nil && ok {
		attrs = append(attrs, "checkpointTick", cp.Tick, "replayedEvents", cursor-cp.EventCursor)
	}
	log.Info("runtime: restored", attrs...)
	return rt, nil
}
