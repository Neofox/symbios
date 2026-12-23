package budget_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/mind/budget"
	"symbios/internal/mind/budget/budgettest"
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
	// Made up: $1.00 in, $0.10 cached, $1.25 cache write, $8.00 out per 1M.
	p := budget.Price{InputPerMTok: 1_000_000, CachedInputPerMTok: 100_000, CacheWriteInputPerMTok: 1_250_000, OutputPerMTok: 8_000_000}
	u := budget.Usage{Input: 4210, Cached: 2048, CacheWrite: 100, Output: 312, Reasoning: 128}
	// 2062*1.0 + 2048*0.1 + 100*1.25 + 312*8 = 4887.8
	if got := p.Cost(u); got != 4888 {
		t.Fatalf("cost = %d", got)
	}
	if ub := p.UpperBound(4210, 312); ub < p.Cost(u) {
		t.Fatalf("upper bound %d below actual %d", ub, p.Cost(u))
	}
	if p.Cost(budget.Usage{Input: 1}) != 1 {
		t.Fatal("a non-zero fraction must round up to 1 microdollar")
	}
}

// Without a ledger that lasts, or prices a person has confirmed, nothing is
// paid for.
func TestNothingIsPaidForWithoutTheConditions(t *testing.T) {
	q := budget.Request{ID: "req_first00001", CreatureID: "ent_000001", Mode: contracts.CognitionModeJudgement, Model: "made-up-quick", MaxInput: 100}
	unverified := budgettest.Prices()
	unverified.Verified = false
	for name, c := range map[string]struct {
		store  budget.Store
		prices budget.PriceTable
		want   error
	}{
		"in memory":        {budget.NewMemoryStore(), budgettest.Prices(), budget.ErrNotLasting},
		"unverified":       {budgettest.Lasting(), unverified, budget.ErrPricingUnverified},
		"no prices at all": {budgettest.Lasting(), budget.PriceTable{}, budget.ErrPricingUnverified},
		"as it should be":  {budgettest.Lasting(), budgettest.Prices(), nil},
	} {
		l, err := budget.NewLedger(c.store, c.prices, budget.DefaultPolicy(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.Reserve(t.Context(), q); !errors.Is(err, c.want) || !errors.Is(l.Ready(), c.want) {
			t.Errorf("%s: %v, ready %v", name, err, l.Ready())
		}
	}
}

// A trial has its own limit, and the month's holds on top of it.
func TestATrialKeepsToBothLimits(t *testing.T) {
	p := budget.DefaultPolicy()
	p.Trial = budget.Trial{Name: "first-day", Limit: 3_000_000}
	for name, c := range map[string]struct {
		t    budget.Totals
		n    int64
		want error
	}{
		"to the cent":             {budget.Totals{Trial: 2_000_000}, 1_000_000, nil},
		"a cent too much":         {budget.Totals{Trial: 2_000_000}, 1_000_001, budget.ErrTrialSpent},
		"not held by the day":     {budget.Totals{Today: 5_000_000, PeriodSettled: 5_000_000}, 3_000_000, nil},
		"held by the month":       {budget.Totals{PeriodSettled: 89_000_000}, 1_000_001, budget.ErrPeriodExhausted},
		"open requests count too": {budget.Totals{PeriodSettled: 80_000_000, PeriodReserved: 9_500_000}, 600_000, budget.ErrPeriodExhausted},
	} {
		if err := p.Check(c.t, c.n, 30); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, bad := range []budget.Trial{{Name: "x"}, {Limit: 5}, {Name: "x", Limit: -1}} {
		p.Trial = bad
		if p.Validate() == nil {
			t.Errorf("took a trial %+v", bad)
		}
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

// Open requests count against the month as if they cost all they could.
func TestTheMonthStopsWithRequestsStillOpen(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC) // the last day has all that is left
	l, err := budget.NewLedger(budgettest.Lasting(), budgettest.Prices(), budget.DefaultPolicy(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	granted := 0
	for ; granted < 200; granted++ { // 0.25 + 0.64 dollars each
		err = l.Reserve(t.Context(), budget.Request{ID: fmt.Sprintf("req_month%05d", granted), CreatureID: "ent_000001", Mode: contracts.CognitionModeDeepThought,
			Model: "made-up-deep", MaxInput: budget.MaxInputTokens, MaxOutput: budget.MaxOutputTokens})
		if err != nil {
			break
		}
	}
	st, serr := l.Status(t.Context())
	if !errors.Is(err, budget.ErrPeriodExhausted) || serr != nil || granted != 101 || st.ReservedMicrodollars != 101*890_000 {
		t.Fatalf("granted %d, then %v; %+v, %v", granted, err, st, serr)
	}
}

// The committed example can never pay for anything.
func TestExamplePricingLoadsButIsUnverified(t *testing.T) {
	table, err := budget.LoadPriceTable("../../../config/pricing.example.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"example-quick-model", "example-small-model", "example-deep-model"} {
		if _, ok := table.Lookup(m); !ok {
			t.Errorf("no example price for %s", m)
		}
	}
	l, err := budget.NewLedger(budgettest.Lasting(), table, budget.DefaultPolicy(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if table.Verified || !errors.Is(l.Ready(), budget.ErrPricingUnverified) {
		t.Fatalf("the committed example must never be marked verified: %v", l.Ready())
	}
}

func TestUpperBoundCoversCachedInput(t *testing.T) {
	p := budget.Price{InputPerMTok: 10, CachedInputPerMTok: 20, CacheWriteInputPerMTok: 15}
	if got := p.UpperBound(200_000, 16); got < p.Cost(budget.Usage{Input: 200_000, Cached: 200_000}) {
		t.Fatalf("bound %d below a fully cached request", got)
	}
}

// A price that is not there is no price of nothing. A person leaves one out
// easily, and then no limit would hold.
func TestAMissingPriceIsRefused(t *testing.T) {
	const whole = `{"model":"m","inputPerMTok":1,"cachedInputPerMTok":1,"cacheWriteInputPerMTok":1,"outputPerMTok":0}`
	file := filepath.Join(t.TempDir(), "pricing.json")
	for name, c := range map[string]struct {
		models string
		ok     bool
	}{
		"whole, and output free": {whole, true},
		"no output price":        {strings.Replace(whole, `,"outputPerMTok":0`, "", 1), false},
		"no cache write price":   {strings.Replace(whole, `"cacheWriteInputPerMTok":1,`, "", 1), false},
		"only a name":            {`{"model":"m"}`, false},
		"twice":                  {whole + "," + whole, false},
	} {
		raw := `{"verified":true,"verifiedBy":"","verifiedAt":"","source":"","notes":"","models":[` + c.models + `]}`
		if err := os.WriteFile(file, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := budget.LoadPriceTable(file); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Numbers beyond anything a request can use leave the whole charge in place.
func TestAbsurdUsageIsNotBelieved(t *testing.T) {
	prices := budgettest.Prices()
	prices.Models[0].OutputPerMTok = 10_000_000
	l, err := budget.NewLedger(budgettest.Lasting(), prices, budget.DefaultPolicy(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range []int64{20_000_000, 1_000_000_000_000, 1 << 62} {
		q := budget.Request{ID: fmt.Sprintf("req_absurd%04d", i), CreatureID: "ent_000001", Mode: contracts.CognitionModeJudgement, Model: "made-up-quick", MaxInput: 1000, MaxOutput: 10}
		if err := l.Reserve(t.Context(), q); err != nil {
			t.Fatal(err)
		}
		if r, err := l.Settle(t.Context(), q, budget.Usage{Input: 1000, Output: n}, 0); err == nil {
			t.Errorf("%d tokens out were believed: %+v", n, r)
		}
	}
	if st, err := l.Status(t.Context()); err != nil || st.ReservedMicrodollars != 3*1350 || st.SettledMicrodollars != 0 {
		t.Errorf("%+v, %v", st, err)
	}
}
