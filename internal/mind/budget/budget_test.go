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
		l, err := budget.NewLedger(c.store, c.prices, budget.Trial{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.Reserve(t.Context(), q); !errors.Is(err, c.want) || !errors.Is(l.Ready(), c.want) {
			t.Errorf("%s: %v, ready %v", name, err, l.Ready())
		}
	}
}

func TestLedgerRejectsUnsafePrices(t *testing.T) {
	for _, rate := range []int64{-1, 1 << 62} {
		prices := budget.PriceTable{Verified: true, Models: []budget.ModelPrice{{
			Model: "example-model", Price: budget.Price{OutputPerMTok: rate},
		}}}
		if _, err := budget.NewLedger(budget.NewMemoryStore(), prices, budget.Trial{}, nil); err == nil {
			t.Errorf("accepted unsafe rate %d", rate)
		}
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
	l, err := budget.NewLedger(budgettest.Lasting(), table, budget.Trial{}, nil)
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
	l, err := budget.NewLedger(budgettest.Lasting(), prices, budget.Trial{}, nil)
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

func TestATrialKeepsToItsLimit(t *testing.T) {
	trial := budget.Trial{Name: "first-day", Limit: 3_000_000}
	if err := trial.Check(2_000_000, 1_000_000); err != nil {
		t.Errorf("to the cent: %v", err)
	}
	if err := trial.Check(2_000_000, 1_000_001); !errors.Is(err, budget.ErrTrialSpent) {
		t.Errorf("a millionth too much: %v", err)
	}
	// Without a trial the limit is the operator's, at the provider.
	if err := (budget.Trial{}).Check(1<<40, 1<<40); err != nil {
		t.Errorf("no trial: %v", err)
	}
	for _, bad := range []budget.Trial{{Name: "x"}, {Limit: 5}, {Name: "x", Limit: -1}} {
		if bad.Validate() == nil {
			t.Errorf("took a trial %+v", bad)
		}
	}
}

func TestMonths(t *testing.T) {
	west := time.FixedZone("west", -8*3600)
	for _, c := range []struct{ now, start, end time.Time }{
		{time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
		{time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)},
		{time.Date(2026, 12, 31, 20, 0, 0, 0, west), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)},
	} {
		if start, end := budget.Month(c.now); !start.Equal(c.start) || !end.Equal(c.end) {
			t.Errorf("%s: from %s to %s", c.now, start, end)
		}
	}
}
