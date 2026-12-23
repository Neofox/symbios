// Package budgettest is what every budget.Store must do. internal/mind/budget
// runs it against the store in memory, internal/mind/db against Postgres.
package budgettest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/mind/budget"
)

// Lasting lets a store in memory pass for one that lasts, for tests whose
// providers are made up.
func Lasting() budget.Store { return lasting{budget.NewMemoryStore()} }

type lasting struct{ *budget.MemoryStore }

func (lasting) Lasting() bool { return true }

// Prices are made up: a dollar for a million tokens in, ten for as many out.
func Prices() budget.PriceTable {
	price := budget.Price{InputPerMTok: 1_000_000, CachedInputPerMTok: 100_000, CacheWriteInputPerMTok: 1_250_000, OutputPerMTok: 10_000_000}
	return budget.PriceTable{Verified: true, Models: []budget.ModelPrice{{Model: "made-up-quick", Price: price}, {Model: "made-up-small", Price: price}, {Model: "made-up-deep", Price: price}}}
}

var (
	periodA = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	periodB = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	dayA    = time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
)

func row(id string, period, created time.Time, amount int64, trial string) budget.Reservation {
	return budget.Reservation{ID: id, PeriodStart: period, CreatedAt: created, Trial: trial, CreatureID: "ent_000001", Mode: contracts.CognitionModeSmallThought,
		Model: "made-up-small", MaxInput: 1000, MaxOutput: 100, Reserved: amount, State: budget.StateReserved, Charged: amount}
}

func free(budget.Totals) error { return nil }

// Run runs the checks. newStore returns an empty store of its own each time.
func Run(t *testing.T, newStore func(t *testing.T) budget.Store) {
	ctx := context.Background()
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	totals := func(t *testing.T, s budget.Store, period, day time.Time, trial string) budget.Totals {
		t.Helper()
		got, err := s.Totals(ctx, period, day, trial)
		must(t, err)
		return got
	}

	t.Run("many at once never pass the limit", func(t *testing.T) {
		s := newStore(t)
		const amount, allowed, workers = 1000, 10, 40
		var mu sync.Mutex
		var all sync.WaitGroup
		granted, refused := 0, 0
		for i := range workers {
			all.Go(func() {
				// Half of them in another month: one trial has one limit.
				period, at := periodA, dayA
				if i%2 == 1 {
					period, at = periodB, periodB
				}
				err := s.Reserve(ctx, row(fmt.Sprintf("req_many%04d", i), period, at, amount, "race"), at, func(t budget.Totals) error {
					if t.Trial+amount > amount*allowed {
						return budget.ErrTrialSpent
					}
					return nil
				})
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					granted++
				case errors.Is(err, budget.ErrTrialSpent):
					refused++
				default:
					t.Errorf("reserve: %v", err)
				}
			})
		}
		all.Wait()
		if granted != allowed || refused != workers-allowed {
			t.Fatalf("granted %d of %d, refused %d", granted, allowed, refused)
		}
		if got := totals(t, s, periodA, dayA, "race"); got.Trial != amount*allowed {
			t.Fatalf("the trial holds %+v", got)
		}
	})

	t.Run("a request is charged once", func(t *testing.T) {
		s := newStore(t)
		must(t, s.Reserve(ctx, row("req_once00001", periodA, dayA, 500, ""), dayA, free))
		if err := s.Reserve(ctx, row("req_once00001", periodA, dayA, 500, ""), dayA, free); err == nil {
			t.Fatal("reserved the same request twice")
		}
		u := budget.Usage{Input: 100, Cached: 40, CacheWrite: 10, Output: 7, Reasoning: 3}
		r, err := s.Close(ctx, "req_once00001", budget.StateSettled, 120, u, 1500*time.Millisecond)
		must(t, err)
		if r.Charged != 120 || r.Reserved != 500 || r.Usage != u || r.Latency != 1500*time.Millisecond || r.Mode != contracts.CognitionModeSmallThought || r.Model != "made-up-small" {
			t.Fatalf("settled %+v", r)
		}
		for _, id := range []string{"req_once00001", "req_never0001"} {
			if _, err := s.Close(ctx, id, budget.StateSettled, 1, u, 0); !errors.Is(err, budget.ErrNotOpen) {
				t.Errorf("closing %s again: %v", id, err)
			}
		}
		if got := totals(t, s, periodA, dayA, ""); got != (budget.Totals{PeriodSettled: 120, Today: 120, TodaySettled: 120}) {
			t.Fatalf("totals %+v", got)
		}
	})

	t.Run("one that is never heard of again counts in full", func(t *testing.T) {
		s := newStore(t)
		must(t, s.Reserve(ctx, row("req_silent001", periodA, dayA, 700, ""), dayA, free))
		must(t, s.Reserve(ctx, row("req_nevergone", periodA, dayA, 300, ""), dayA, free))
		_, err := s.Close(ctx, "req_nevergone", budget.StateReleased, 0, budget.Usage{}, 0)
		must(t, err)
		if got := totals(t, s, periodA, dayA, ""); got != (budget.Totals{PeriodReserved: 700, Today: 700}) {
			t.Fatalf("totals %+v", got)
		}
	})

	t.Run("days and months are kept apart", func(t *testing.T) {
		s := newStore(t)
		for _, r := range []budget.Reservation{row("req_yesterday", periodA, dayA.Add(-time.Second), 250, "a"), row("req_today0001", periodA, dayA, 150, "a"),
			row("req_nextmonth", periodB, periodB, 90, "a"), row("req_othertrial", periodB, periodB, 5, "b"), row("req_notrial01", periodB, periodB, 6, "")} {
			must(t, s.Reserve(ctx, r, dayA, free))
		}
		if got := totals(t, s, periodA, dayA, "a"); got != (budget.Totals{PeriodReserved: 400, BeforeToday: 250, Today: 150, Trial: 490}) {
			t.Errorf("the first month %+v", got)
		}
		if got := totals(t, s, periodB, periodB, ""); got != (budget.Totals{PeriodReserved: 101, Today: 101}) {
			t.Errorf("the second month %+v", got)
		}
	})

	t.Run("spending is told by model and kind", func(t *testing.T) {
		s := newStore(t)
		deep := row("req_model0003", periodA, dayA, 100, "")
		deep.Mode, deep.Model = contracts.CognitionModeDeepThought, "made-up-deep"
		for _, r := range []budget.Reservation{row("req_model0001", periodA, dayA, 100, ""), row("req_model0002", periodA, dayA, 100, ""), deep, row("req_model0004", periodA, dayA, 100, "")} {
			must(t, s.Reserve(ctx, r, dayA, free))
		}
		_, err := s.Close(ctx, "req_model0001", budget.StateSettled, 40, budget.Usage{Input: 1}, 0)
		must(t, err)
		_, err = s.Close(ctx, "req_model0004", budget.StateReleased, 0, budget.Usage{}, 0)
		must(t, err)
		got, err := s.ByModel(ctx, periodA)
		must(t, err)
		want := []contracts.ModelSpend{{Model: "made-up-deep", Mode: contracts.CognitionModeDeepThought, Requests: 1, ChargedMicrodollars: 100},
			{Model: "made-up-small", Mode: contracts.CognitionModeSmallThought, Requests: 2, ChargedMicrodollars: 140}}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("by model %+v", got)
		}
	})

	t.Run("the ledger on top of it", func(t *testing.T) { ledger(t, newStore(t)) })
}

// ledger checks a budget.Ledger on a store that lasts.
func ledger(t *testing.T, s budget.Store) {
	if !s.Lasting() {
		s = pretend{s}
	}
	ctx := context.Background()
	now := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC) // the last day: the day's share is all that is left
	policy := budget.DefaultPolicy()
	policy.Trial = budget.Trial{Name: "first-day", Limit: 25_000}
	open := func() *budget.Ledger {
		l, err := budget.NewLedger(s, Prices(), policy, func() time.Time { return now })
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := open()
	q := budget.Request{ID: "req_ledger0001", CreatureID: "ent_000001", Mode: contracts.CognitionModeSmallThought, Model: "made-up-small", MaxInput: 4000, MaxOutput: 500}
	next := func(n int) budget.Request {
		r := q
		r.ID = fmt.Sprintf("req_ledger%04d", n)
		return r
	}
	for name, bad := range map[string]func(*budget.Request){
		"too much in": func(r *budget.Request) { r.MaxInput = budget.MaxInputTokens + 1 }, "too much out": func(r *budget.Request) { r.MaxOutput = budget.MaxOutputTokens + 1 },
		"nothing in": func(r *budget.Request) { r.MaxInput = 0 }, "no name": func(r *budget.Request) { r.ID = "" }, "no kind": func(r *budget.Request) { r.Mode = "daydream" },
		"no price": func(r *budget.Request) { r.Model = "unheard-of" },
	} {
		r := q
		bad(&r)
		if err := l.Reserve(ctx, r); err == nil {
			t.Errorf("%s: reserved", name)
		}
	}
	// The most it can cost: 4000 tokens at the price of a cache write, 500 out.
	if err := l.Reserve(ctx, q); err != nil {
		t.Fatal(err)
	}
	st, err := l.Status(ctx)
	if err != nil || st.ReservedMicrodollars != 10_000 || st.Trial.ChargedMicrodollars != 10_000 {
		t.Fatalf("reserved %+v, %v", st, err)
	}
	for name, u := range map[string]budget.Usage{"negative": {Input: 10, Output: -1}, "empty": {}, "more cached than there is": {Input: 10, Cached: 6, CacheWrite: 5}, "more reasoning than output": {Input: 10, Output: 5, Reasoning: 6}, "absurd": {Input: 1 << 50}} {
		if _, err := l.Settle(ctx, q, u, 0); err == nil {
			t.Errorf("%s: settled", name)
		}
	}
	r, err := l.Settle(ctx, q, budget.Usage{Input: 1000, Cached: 400, CacheWrite: 100, Output: 100, Reasoning: 60}, time.Second)
	// 500 at $1, 400 at $0.10, 100 at $1.25 and 100 out at $10, per million.
	if err != nil || r.Charged != 500+40+125+1000 {
		t.Fatalf("settled %+v, %v", r, err)
	}
	// More than the most it could cost was spent all the same.
	if err := l.Reserve(ctx, next(2)); err != nil {
		t.Fatal(err)
	}
	if r, err := l.Settle(ctx, next(2), budget.Usage{Input: 4000, Output: 1000}, 0); !errors.Is(err, budget.ErrOverrun) || r.Charged != 14_000 {
		t.Fatalf("an overrun: %+v, %v", r, err)
	}
	// 15,665 of 25,000 are gone, so 10,000 more do not fit. In the new month,
	// on another program's first request, they still do not.
	if err := l.Reserve(ctx, next(3)); !errors.Is(err, budget.ErrTrialSpent) {
		t.Fatalf("past the trial's limit: %v", err)
	}
	now = now.Add(2 * time.Hour)
	if err := open().Reserve(ctx, next(4)); !errors.Is(err, budget.ErrTrialSpent) {
		t.Fatalf("the trial forgot what it spent last month: %v", err)
	}
	small := next(5)
	small.MaxInput, small.MaxOutput = 100, 10
	if err := l.Reserve(ctx, small); err != nil {
		t.Fatal(err)
	}
	if err := l.Release(ctx, small.ID); err != nil {
		t.Fatal(err)
	}
	st, err = l.Status(ctx)
	if err != nil || st.SettledMicrodollars != 0 || st.ReservedMicrodollars != 0 || st.Trial.ChargedMicrodollars != 15_665 {
		t.Fatalf("the new month %+v, %v", st, err)
	}
	if _, err := contracts.Encode(st); err != nil {
		t.Fatal(err)
	}
}

type pretend struct{ budget.Store }

func (pretend) Lasting() bool { return true }
