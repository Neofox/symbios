// Command mind is a creature's mind (ADR 0028). For now it is a trial: it
// connects, wakes its creature and lets it stroll. It learns nothing and
// remembers nothing. Step 4 of the plan puts a real mind here.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	mathrand "math/rand/v2"
	"os"
	"os/signal"
	"syscall"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/mind/link"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	key := os.Getenv("SYMBIOS_CREATURE_KEY")
	if len(key) < 24 {
		log.Error("mind: SYMBIOS_CREATURE_KEY must be set, at least 24 characters, as for the runtime")
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	o := link.Options{URL: env("SYMBIOS_RUNTIME_URL", "http://127.0.0.1:8080"), WorldID: contracts.WorldID(env("SYMBIOS_WORLD_ID", "wld_island")),
		CreatureID: contracts.EntityID(env("SYMBIOS_CREATURE_ID", "ent_000001")), Key: key}
	for wait := time.Second; ctx.Err() == nil; {
		began := time.Now()
		err := visit(ctx, log, &o)
		if errors.Is(err, link.ErrRefused) {
			log.Error("mind: the world refuses this mind", "err", err)
			os.Exit(1)
		}
		if time.Since(began) > time.Minute {
			wait = time.Second
		}
		log.Info("mind: away", "err", err, "retryIn", wait.String())
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(2*wait, 15*time.Second)
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// visit strolls until the link ends or ctx does.
func visit(ctx context.Context, log *slog.Logger, o *link.Options) error {
	l, welcome, err := link.Dial(ctx, *o)
	if err != nil {
		return err
	}
	defer l.Close()
	o.Beginning = &welcome.Beginning
	log.Info("mind: connected", "creature", welcome.CreatureID, "tick", welcome.Tick, "epoch", welcome.Epoch)

	// The walk that is on, and when to think of the next one.
	var walking contracts.CommandID
	next := time.NewTimer(0)
	defer next.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case h, ok := <-l.Heard():
			if !ok {
				return l.Err()
			}
			o.After = h.Cursor
			for _, e := range h.Events {
				if a := e.Payload.ActionStatusChangedEvent; a != nil && a.CommandID == walking && ended(a.Status) {
					walking = ""
					next.Reset(time.Second + time.Duration(mathrand.IntN(3000))*time.Millisecond)
				}
			}
		case <-next.C:
			if walking != "" {
				continue
			}
			seen, err := l.Look(ctx)
			if err != nil {
				return err
			}
			walking = ""
			if cmd, ok := stroll(seen.Observation); ok {
				o, err := l.Act(ctx, cmd)
				if err != nil {
					return err
				}
				if o.Status == contracts.ActionStatusAccepted {
					walking = cmd.CommandID
					continue
				}
			}
			next.Reset(500 * time.Millisecond)
		}
	}
}

func ended(s contracts.ActionStatus) bool {
	return s == contracts.ActionStatusCompleted || s == contracts.ActionStatusFailed || s == contracts.ActionStatusCancelled
}

// ground lists the blocks in reach that it could step onto, away from where
// it stands.
func ground(blocks contracts.ObservedBlocks) []contracts.BlockPos {
	top := map[[2]int64]int64{}
	for _, b := range blocks.Nearby {
		at := [2]int64{b.B.X, b.B.Z}
		if y, ok := top[at]; !ok || b.B.Y > y {
			top[at] = b.B.Y
		}
	}
	var out []contracts.BlockPos
	for _, b := range blocks.Nearby {
		dx, dz := b.B.X-blocks.Cell.X, b.B.Z-blocks.Cell.Z
		if top[[2]int64{b.B.X, b.B.Z}] == b.B.Y && b.B.Y == blocks.Cell.Y-1 && dx*dx+dz*dz >= 4 {
			out = append(out, b.B)
		}
	}
	return out
}

// stroll walks to something in sight, or onto a block nearby.
func stroll(o contracts.Observation) (contracts.ActionCommand, bool) {
	var id [13]byte
	_, _ = rand.Read(id[:])
	cmd := contracts.ActionCommand{CommandID: contracts.CommandID("cmd_" + hex.EncodeToString(id[:])), WorldID: o.WorldID, CreatureID: o.CreatureID,
		Issuer: contracts.CommandIssuerMind, ObservedTick: o.Tick, ExpiresAtTick: o.Tick + 50, IssuedAtUnixMillis: contracts.UnixMillis(time.Now().UnixMilli())}
	to := &contracts.MoveToParams{}
	if n := len(o.VisibleEntities); n > 0 && mathrand.IntN(3) == 0 {
		to.TargetEntityID = &o.VisibleEntities[mathrand.IntN(n)].EntityID
	} else if ground := ground(o.Blocks); len(ground) > 0 {
		b, size := ground[mathrand.IntN(len(ground))], o.Blocks.BlockMeters
		at := o.Blocks.Origin
		to.Position = &contracts.Vec3{X: at.X + (float64(b.X)+0.5)*size, Y: at.Y + float64(b.Y+1)*size, Z: at.Z + (float64(b.Z)+0.5)*size}
	} else {
		return cmd, false
	}
	cmd.Action = contracts.ActionParams{MoveToParams: to}
	return cmd, true
}
