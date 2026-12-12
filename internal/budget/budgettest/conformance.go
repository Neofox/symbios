// Package budgettest is a conformance suite every budget.Store must pass.
// internal/budget runs it against MemoryStore; internal/store runs it against
// Postgres.
package budgettest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/budget"
)

var (
	periodA = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	periodB = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	dayA    = time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
)

func row(id string, period, created time.Time, amount int64) budget.Reservation {
	return budget.Reservation{
		ID: id, PeriodStart: period, CreatedAt: created, ExpiresAt: created.Add(time.Minute),
		RequestID: "req_" + id[4:], CreatureID: "ent_000001", Mode: contracts.CognitionModeDeliberation, Model: "example-model",
		MaxAttempts: 1, MaxInputTokens: 1000, MaxOutputTokens: 100, Reserved: amount, State: budget.StateReserved, Charged: amount,
	}
}

func capCheck(limit int64) func(budget.Totals) error {
	return func(t budget.Totals) error {
		if t.PeriodSettled+t.PeriodReserved > limit {
			return budget.ErrPeriodExhausted
		}
		return nil
	}
}

// Run executes the suite. newStore must return an empty, isolated store.
func Run(t *testing.T, newStore func(t *testing.T) budget.Store) {
	ctx := context.Background()

	t.Run("grants and reports respect the reservation", func(t *testing.T) {
		checkLedger(t, newStore(t))
	})

	t.Run("concurrent reservations never exceed the cap", func(t *testing.T) {
		s := newStore(t)
		const amount, allowed, workers = 1000, 10, 40
		var wg sync.WaitGroup
		var mu sync.Mutex
		ok, exhausted := 0, 0
		for i := range workers {
			wg.Go(func() {
				r := row(fmt.Sprintf("rsv_conc%04d", i), periodA, dayA.Add(time.Duration(i)*time.Second), amount)
				_, err := s.Reserve(ctx, r, dayA, func(tt budget.Totals) error {
					if tt.PeriodSettled+tt.PeriodReserved+amount > amount*allowed {
						return budget.ErrPeriodExhausted
					}
					return nil
				})
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					ok++
				case errors.Is(err, budget.ErrPeriodExhausted):
					exhausted++
				default:
					t.Errorf("reserve: %v", err)
				}
			})
		}
		wg.Wait()
		if ok != allowed || exhausted != workers-allowed {
			t.Fatalf("granted %d (want %d), refused %d", ok, allowed, exhausted)
		}
		tot, err := s.Totals(ctx, periodA, dayA)
		if err != nil {
			t.Fatal(err)
		}
		if tot.PeriodReserved != amount*allowed {
			t.Fatalf("reserved total %d, want %d", tot.PeriodReserved, amount*allowed)
		}
	})

	t.Run("settle is idempotent", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.Reserve(ctx, row("rsv_settle0001", periodA, dayA, 500), dayA, capCheck(1e9)); err != nil {
			t.Fatal(err)
		}
		r, changed, err := s.Settle(ctx, "rsv_settle0001", 120, budget.Usage{InputTokens: 10}, dayA.Add(time.Second))
		if err != nil || !changed || r.State != budget.StateSettled || r.Charged != 120 {
			t.Fatalf("first settle: %+v changed=%v err=%v", r, changed, err)
		}
		r, changed, err = s.Settle(ctx, "rsv_settle0001", 999, budget.Usage{}, dayA.Add(2*time.Second))
		if err != nil || changed || r.Charged != 120 {
			t.Fatalf("second settle must not change the charge: %+v changed=%v err=%v", r, changed, err)
		}
		tot, _ := s.Totals(ctx, periodA, dayA)
		if tot.PeriodSettled != 120 || tot.PeriodReserved != 0 {
			t.Fatalf("totals %+v", tot)
		}
	})

	t.Run("expired reservations count at the full reserved amount until reconciled", func(t *testing.T) {
		s := newStore(t)
		_, _ = s.Reserve(ctx, row("rsv_expire0001", periodA, dayA, 700), dayA, capCheck(1e9))
		_, _ = s.Reserve(ctx, row("rsv_expire0002", periodA, dayA.Add(time.Hour), 300), dayA, capCheck(1e9))
		n, err := s.ExpireOpen(ctx, dayA.Add(2*time.Minute))
		if err != nil || n != 1 {
			t.Fatalf("expired %d (want 1): %v", n, err)
		}
		tot, _ := s.Totals(ctx, periodA, dayA)
		if tot.PeriodSettled != 700 || tot.PeriodReserved != 300 {
			t.Fatalf("totals after expiry %+v", tot)
		}
		r, changed, err := s.Settle(ctx, "rsv_expire0001", 90, budget.Usage{OutputTokens: 5}, dayA.Add(3*time.Minute))
		if err != nil || !changed || r.Charged != 90 || r.State != budget.StateSettled {
			t.Fatalf("late report must reconcile the conservative charge: %+v %v", r, err)
		}
	})

	t.Run("release zeroes and blocks later settlement", func(t *testing.T) {
		s := newStore(t)
		_, _ = s.Reserve(ctx, row("rsv_release001", periodA, dayA, 400), dayA, capCheck(1e9))
		r, changed, err := s.Release(ctx, "rsv_release001", dayA.Add(time.Second))
		if err != nil || !changed || r.Charged != 0 {
			t.Fatalf("release: %+v %v", r, err)
		}
		if _, _, err := s.Settle(ctx, "rsv_release001", 10, budget.Usage{}, dayA); !errors.Is(err, budget.ErrReleasedSettle) {
			t.Fatalf("settle after release: %v", err)
		}
		if _, _, err := s.Settle(ctx, "rsv_missing001", 10, budget.Usage{}, dayA); !errors.Is(err, budget.ErrUnknownID) {
			t.Fatalf("settle unknown: %v", err)
		}
	})

	t.Run("periods roll over independently", func(t *testing.T) {
		s := newStore(t)
		_, _ = s.Reserve(ctx, row("rsv_rollover01", periodA, periodB.Add(-time.Second), 800), periodB.Add(-time.Hour*24), capCheck(1e9))
		// A late settlement after rollover stays in the period it was reserved in.
		_, _, _ = s.Settle(ctx, "rsv_rollover01", 600, budget.Usage{}, periodB.Add(time.Minute))
		if _, err := s.Reserve(ctx, row("rsv_rollover02", periodB, periodB.Add(time.Minute), 1000), periodB, capCheck(1000)); err != nil {
			t.Fatalf("new period must start empty: %v", err)
		}
		a, _ := s.Totals(ctx, periodA, periodB.Add(-24*time.Hour))
		b, _ := s.Totals(ctx, periodB, periodB)
		if a.PeriodSettled != 600 || b.PeriodReserved != 1000 || b.PeriodSettled != 0 {
			t.Fatalf("period A %+v, period B %+v", a, b)
		}
	})

	t.Run("pacing totals split at the day boundary", func(t *testing.T) {
		s := newStore(t)
		_, _ = s.Reserve(ctx, row("rsv_pacing0001", periodA, dayA.Add(-time.Hour), 250), dayA, capCheck(1e9))
		_, _ = s.Reserve(ctx, row("rsv_pacing0002", periodA, dayA.Add(time.Hour), 150), dayA, capCheck(1e9))
		tot, _ := s.Totals(ctx, periodA, dayA)
		if tot.BeforeToday != 250 || tot.Today != 150 {
			t.Fatalf("day split %+v", tot)
		}
	})

	t.Run("by-model aggregates settled spend", func(t *testing.T) {
		s := newStore(t)
		_, _ = s.Reserve(ctx, row("rsv_bymodel001", periodA, dayA, 100), dayA, capCheck(1e9))
		_, _ = s.Reserve(ctx, row("rsv_bymodel002", periodA, dayA, 100), dayA, capCheck(1e9))
		_, _, _ = s.Settle(ctx, "rsv_bymodel001", 40, budget.Usage{}, dayA)
		_, _, _ = s.Settle(ctx, "rsv_bymodel002", 2, budget.Usage{}, dayA)
		spend, err := s.ByModel(ctx, periodA)
		if err != nil || len(spend) != 1 || spend[0].Requests != 2 || spend[0].SettledMicrodollars != 42 {
			t.Fatalf("by model: %+v %v", spend, err)
		}
	})
}
