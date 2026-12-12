package budget_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/budget"
	"symbios/internal/budget/budgettest"
)

func TestMemoryStoreConformance(t *testing.T) {
	budgettest.Run(t, func(*testing.T) budget.Store { return budget.NewMemoryStore() })
}

func TestPeriodBoundaries(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	cases := []struct {
		name       string
		day, hour  int
		loc        *time.Location
		now        time.Time
		start, end time.Time
	}{
		{"first of month UTC", 1, 0, time.UTC, time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC),
			time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"exactly at reset belongs to new period", 1, 0, time.UTC, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)},
		{"one nanosecond before reset", 1, 0, time.UTC, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).Add(-1),
			time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
		{"day 31 clamps in February", 31, 0, time.UTC, time.Date(2027, 2, 15, 0, 0, 0, 0, time.UTC),
			time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC), time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC)},
		{"mid-month reset, before anchor", 15, 9, paris, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 11, 15, 9, 0, 0, 0, paris), time.Date(2026, 12, 15, 9, 0, 0, 0, paris)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := budget.DefaultPolicy()
			p.ResetDay, p.ResetHour, p.Location = tc.day, tc.hour, tc.loc
			s, e := p.Period(tc.now)
			if !s.Equal(tc.start) || !e.Equal(tc.end) {
				t.Fatalf("got [%v, %v), want [%v, %v)", s, e, tc.start, tc.end)
			}
		})
	}
}

func TestDailyPaceIsAboutThreeDollarsForThirtyDays(t *testing.T) {
	p := budget.DefaultPolicy()
	_, days := p.Day(time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC))
	if days != 30 {
		t.Fatalf("days remaining in November from the 1st = %d", days)
	}
	// $90 over 30 days with nothing spent: $3.00/day.
	if err := p.Check(budget.Totals{}, 3_000_000, days); err != nil {
		t.Fatalf("$3.00 should fit the first day's pace: %v", err)
	}
	if err := p.Check(budget.Totals{}, 3_000_001, days); !errors.Is(err, budget.ErrDailyPace) {
		t.Fatalf("over pace must be refused: %v", err)
	}
	// Unspent days roll forward: day 30 with $87 unspent allows $87 today.
	_, last := p.Day(time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC))
	if err := p.Check(budget.Totals{BeforeToday: 3_000_000, PeriodSettled: 3_000_000}, 87_000_000, last); err != nil {
		t.Fatalf("last day should allow the unspent remainder: %v", err)
	}
	if err := p.Check(budget.Totals{PeriodSettled: 89_999_000}, 1_001, last); !errors.Is(err, budget.ErrPeriodExhausted) {
		t.Fatalf("threshold must be hard: %v", err)
	}
}

func TestPricingRoundsUpAndBoundsCover(t *testing.T) {
	// Synthetic prices (not real provider prices): $1.00 in, $0.10 cached, $1.25 cache write, $8.00 out per 1M.
	p := budget.Price{InputPerMTok: 1_000_000, CachedInputPerMTok: 100_000, CacheWriteInputPerMTok: 1_250_000, OutputPerMTok: 8_000_000}
	u := contracts.UsageAttempt{InputTokens: 4210, CachedInputTokens: 2048, CacheWriteInputTokens: 100, OutputTokens: 312, ReasoningTokens: 128, UsageReported: true}
	// uncached 2062*1.0 + 2048*0.1 + 100*1.25 + 312*8 = 2062 + 204.8 + 125 + 2496 = 4887.8 -> 4888
	if got := p.Cost(u); got != 4888 {
		t.Fatalf("cost = %d", got)
	}
	if ub := p.AttemptUpperBound(4210, 312); ub < p.Cost(u) {
		t.Fatalf("upper bound %d below actual %d", ub, p.Cost(u))
	}
	if p.Cost(contracts.UsageAttempt{InputTokens: 1, UsageReported: true}) != 1 {
		t.Fatal("a non-zero fraction must round up to 1 microdollar")
	}
}

func newLedger(t *testing.T, verified bool, now *time.Time) (*budget.Ledger, budget.Store) {
	t.Helper()
	store := budget.NewMemoryStore()
	prices := budget.PriceTable{Verified: verified, Models: []budget.ModelPrice{{Model: "example-model",
		Price: budget.Price{InputPerMTok: 1_000_000, CachedInputPerMTok: 100_000, CacheWriteInputPerMTok: 1_000_000, OutputPerMTok: 8_000_000}}}}
	l, err := budget.NewLedger(store, prices, budget.DefaultPolicy(), func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	return l, store
}

func grantReq() budget.GrantRequest {
	return budget.GrantRequest{RequestID: "req_aaaaaaaa01", CreatureID: "ent_000001", Mode: contracts.CognitionModeDeliberation,
		Model: "example-model", MaxAttempts: 2, MaxInputTokens: 6000, MaxOutputTokens: 800}
}

func TestLedgerRefusesUnverifiedPricingAndUnknownModels(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	l, _ := newLedger(t, false, &now)
	if _, err := l.Reserve(context.Background(), grantReq()); !errors.Is(err, budget.ErrPricingUnverified) {
		t.Fatalf("unverified pricing: %v", err)
	}
	l, _ = newLedger(t, true, &now)
	g := grantReq()
	g.Model = "other-model"
	if _, err := l.Reserve(context.Background(), g); !errors.Is(err, budget.ErrUnknownModel) {
		t.Fatalf("unknown model: %v", err)
	}
}

func TestLedgerReserveSettleAndTimeoutCharging(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	l, store := newLedger(t, true, &now)
	g, err := l.Reserve(ctx, grantReq())
	if err != nil {
		t.Fatal(err)
	}
	// Upper bound per attempt: 6000*$1/M + 800*$8/M = 6000 + 6400 = 12400; two attempts.
	if g.ReservedMicrodollars != 24800 || g.MaxAttempts != 2 {
		t.Fatalf("grant %+v", g)
	}
	report := contracts.UsageReport{Attempts: []contracts.UsageAttempt{
		{Attempt: 1, Model: "example-model", Status: contracts.AttemptStatusTimeout, UsageReported: false},
		{Attempt: 2, Model: "example-model", Status: contracts.AttemptStatusCompleted, UsageReported: true, InputTokens: 1000, OutputTokens: 100},
	}}
	r, err := l.Settle(ctx, g.ReservationID, report)
	if err != nil {
		t.Fatal(err)
	}
	// Timed-out attempt at its upper bound (12400) + reported 1000 + 800 = 14200.
	if r.Charged != 14200 || r.Usage.UnreportedAttempts != 1 {
		t.Fatalf("settled %+v", r)
	}
	again, err := l.Settle(ctx, g.ReservationID, contracts.UsageReport{Attempts: report.Attempts[1:]})
	if err != nil || again.Charged != 14200 {
		t.Fatalf("second settle must be a no-op: %+v %v", again, err)
	}
	st, err := l.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.SettledMicrodollars != 14200 || st.ReservedMicrodollars != 0 || st.Exhausted || !st.PricingVerified {
		t.Fatalf("status %+v", st)
	}
	if err := contracts.Validate("BudgetStatus", must(contracts.Encode(st))); err != nil {
		t.Fatal(err)
	}
	_ = store
}

func TestLedgerStopsAtThresholdWithOutstandingReservations(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC) // last day: pace allows everything left
	l, _ := newLedger(t, true, &now)
	g := grantReq()
	g.MaxAttempts, g.MaxInputTokens, g.MaxOutputTokens = 3, 200_000, 64_000 // 3*(0.2+0.512)=2.136 $ per grant
	granted := 0
	for range 100 {
		if _, err := l.Reserve(ctx, g); err != nil {
			if !errors.Is(err, budget.ErrPeriodExhausted) {
				t.Fatal(err)
			}
			break
		}
		granted++
	}
	st, _ := l.Status(ctx)
	if int64(st.ReservedMicrodollars) > 90_000_000 || granted != 42 || !st.Exhausted && st.RemainingMicrodollars >= 2_136_000 {
		t.Fatalf("granted %d, status %+v", granted, st)
	}
}

func TestExpiredReservationsAreChargedInFull(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	l, _ := newLedger(t, true, &now)
	g, _ := l.Reserve(ctx, grantReq())
	now = now.Add(3 * time.Minute)
	if n, _ := l.ExpireOpen(ctx); n != 1 {
		t.Fatalf("expired %d", n)
	}
	st, _ := l.Status(ctx)
	if st.SettledMicrodollars != g.ReservedMicrodollars || st.ReservedMicrodollars != 0 {
		t.Fatalf("status %+v", st)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestExamplePricingLoadsButIsUnverified(t *testing.T) {
	table, err := budget.LoadPriceTable("../../config/pricing.example.json")
	if err != nil {
		t.Fatal(err)
	}
	if table.Verified {
		t.Fatal("the committed example must never be marked verified")
	}
	if _, ok := table.Lookup("example-deliberation-model"); !ok {
		t.Fatal("example model missing")
	}
	l, err := budget.NewLedger(budget.NewMemoryStore(), table, budget.DefaultPolicy(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = l.Reserve(t.Context(), budget.GrantRequest{RequestID: "req_0000000001", CreatureID: "ent_000001", Mode: "deliberation",
		Model: "example-deliberation-model", MaxAttempts: 1, MaxInputTokens: 1000, MaxOutputTokens: 100})
	if !errors.Is(err, budget.ErrPricingUnverified) {
		t.Fatalf("unverified example pricing must refuse grants, got %v", err)
	}
}

func TestAttemptUpperBoundCoversCachedInput(t *testing.T) {
	p := budget.Price{InputPerMTok: 10, CachedInputPerMTok: 20, CacheWriteInputPerMTok: 15}
	u := contracts.UsageAttempt{InputTokens: 200_000, CachedInputTokens: 200_000, UsageReported: true}
	if got := p.AttemptUpperBound(200_000, 16); got < p.Cost(u) {
		t.Fatalf("bound %d below fully cached cost %d", got, p.Cost(u))
	}
}

func TestLedgerRejectsUnsafePrices(t *testing.T) {
	for _, rate := range []int64{-1, 1 << 62} {
		prices := budget.PriceTable{Verified: true, Models: []budget.ModelPrice{{
			Model: "example-model", Price: budget.Price{OutputPerMTok: rate},
		}}}
		if _, err := budget.NewLedger(budget.NewMemoryStore(), prices, budget.DefaultPolicy(), nil); err == nil {
			t.Errorf("accepted unsafe rate %d", rate)
		}
	}
}

func TestDailyPaceAcrossSkippedMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	p := budget.DefaultPolicy()
	p.Location = loc
	for _, day := range []int{5, 6} {
		start, remaining := p.Day(time.Date(2026, time.September, day, 12, 0, 0, 0, loc))
		if start.Day() != day || start.Add(-time.Nanosecond).Day() == day || remaining != 31-day {
			t.Fatalf("day %d started at %s with %d days remaining", day, start, remaining)
		}
	}
}
