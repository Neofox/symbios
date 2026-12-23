// Package budget is the ledger of what the creature's thoughts cost (ADR 0007).
// Before a request goes to a provider, the ledger reserves the most it can
// cost, and afterwards charges what it did cost. One trial can have a limit
// that nothing passes. The month's limit is the provider's, on the operator's
// key. A request whose cost is never heard of keeps its whole charge.
package budget

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"os"
	"time"
)

var (
	ErrNotLasting        = errors.New("budget: this ledger does not last; without a lasting one nothing is paid for")
	ErrPricingUnverified = errors.New("budget: price table not verified by an operator; nothing is paid for")
	ErrUnknownModel      = errors.New("budget: model has no price entry")
	ErrTrialSpent        = errors.New("budget: the trial's limit is reached")
	ErrNotOpen           = errors.New("budget: no open reservation of that name")
	ErrOverrun           = errors.New("budget: a request cost more than the most it could cost")
)

// Price is in microdollars per one million tokens.
type Price struct {
	InputPerMTok           int64 `json:"inputPerMTok"`
	CachedInputPerMTok     int64 `json:"cachedInputPerMTok"`
	CacheWriteInputPerMTok int64 `json:"cacheWriteInputPerMTok"`
	OutputPerMTok          int64 `json:"outputPerMTok"`
}

// ModelPrice binds a configured model ID to its price.
type ModelPrice struct {
	Model string `json:"model"`
	Price
}

// PriceTable is operator configuration (config/pricing.json). Prices change;
// Verified must be set by a human after checking the provider's current
// pricing page, otherwise Reserve refuses every request.
type PriceTable struct {
	Verified   bool         `json:"verified"`
	VerifiedBy string       `json:"verifiedBy"`
	VerifiedAt string       `json:"verifiedAt"`
	Source     string       `json:"source"`
	Notes      string       `json:"notes"`
	Models     []ModelPrice `json:"models"`
}

// LoadPriceTable reads and sanity-checks a price table file.
func LoadPriceTable(path string) (PriceTable, error) {
	var t PriceTable
	raw, err := os.ReadFile(path)
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(raw, &t, json.RejectUnknownMembers(true)); err != nil {
		return t, fmt.Errorf("budget: %s: %w", path, err)
	}
	// A price that was left out would read as nothing, and no limit would hold.
	var there struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(raw, &there); err != nil {
		return t, fmt.Errorf("budget: %s: %w", path, err)
	}
	for i, m := range there.Models {
		for _, price := range []string{"inputPerMTok", "cachedInputPerMTok", "cacheWriteInputPerMTok", "outputPerMTok"} {
			if m[price] == nil {
				return PriceTable{}, fmt.Errorf("budget: %s: %q has no %s; write 0 if it is free", path, t.Models[i].Model, price)
			}
		}
	}
	if err := t.validate(); err != nil {
		return t, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

func (t PriceTable) validate() error {
	// Leave room for the largest request and for the rounding in ceilDiv.
	const maxRate = (math.MaxInt64 - 999_999) / (2 * mostTokens)
	seen := map[string]bool{}
	for _, m := range t.Models {
		if seen[m.Model] {
			return fmt.Errorf("budget: two prices for %q", m.Model)
		}
		seen[m.Model] = true
		if m.Model == "" || min(m.InputPerMTok, m.CachedInputPerMTok, m.CacheWriteInputPerMTok, m.OutputPerMTok) < 0 ||
			max(m.InputPerMTok, m.CachedInputPerMTok, m.CacheWriteInputPerMTok, m.OutputPerMTok) > maxRate {
			return fmt.Errorf("budget: invalid price entry for %q", m.Model)
		}
	}
	return nil
}

// Lookup returns the price of a model.
func (t PriceTable) Lookup(model string) (Price, bool) {
	for _, m := range t.Models {
		if m.Model == model {
			return m.Price, true
		}
	}
	return Price{}, false
}

func ceilDiv(n, d int64) int64 { return (n + d - 1) / d }

// The largest request the ledger takes.
const (
	MaxInputTokens  = 200_000
	MaxOutputTokens = 64_000
	// mostTokens is more than any request can use. Below it no cost overflows,
	// by validate's limit on the rates.
	mostTokens = 10_000_000
)

// Usage is what the provider says a request used.
type Usage struct {
	Input      int64 `json:"input"`
	Cached     int64 `json:"cached"`     // of Input, read from the prompt cache
	CacheWrite int64 `json:"cacheWrite"` // of Input, written to it
	Output     int64 `json:"output"`     // with the reasoning
	Reasoning  int64 `json:"reasoning"`  // of Output
}

// sane says whether the numbers can be true. A request can turn out larger
// than was thought, but its parts cannot be larger than the whole.
func (u Usage) sane() bool {
	return min(u.Input, u.Cached, u.CacheWrite, u.Output, u.Reasoning) >= 0 && u.Input > 0 &&
		u.Cached+u.CacheWrite <= u.Input && u.Reasoning <= u.Output && max(u.Input, u.Output) <= mostTokens
}

// Cost prices what was used, rounded up to a whole microdollar.
func (p Price) Cost(u Usage) int64 {
	n := (u.Input-u.Cached-u.CacheWrite)*p.InputPerMTok + u.Cached*p.CachedInputPerMTok + u.CacheWrite*p.CacheWriteInputPerMTok + u.Output*p.OutputPerMTok
	return ceilDiv(n, 1_000_000)
}

// UpperBound is the most a request can cost within its token limits: all of
// its input at the highest input price, and all of its output.
func (p Price) UpperBound(maxIn, maxOut int64) int64 {
	return ceilDiv(maxIn*max(p.InputPerMTok, p.CachedInputPerMTok, p.CacheWriteInputPerMTok)+maxOut*p.OutputPerMTok, 1_000_000)
}

// Trial is one experiment with a limit of its own, for as long as it takes
// and however many months it touches. Without a name there is no limit here:
// the one that the operator set for the key at the provider stops the requests.
type Trial struct {
	Name  string
	Limit int64 // microdollars
}

// Validate checks that a trial is whole.
func (t Trial) Validate() error {
	if (t.Name == "") != (t.Limit == 0) || t.Limit < 0 {
		return errors.New("budget: a trial has a name and a positive limit")
	}
	return nil
}

// Check decides whether amount may be reserved on top of what the trial holds.
func (t Trial) Check(held, amount int64) error {
	if t.Name != "" && held+amount > t.Limit {
		return ErrTrialSpent
	}
	return nil
}

// Month returns the calendar month, in UTC, that spending is reported by.
func Month(now time.Time) (start, end time.Time) {
	now = now.UTC()
	start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

// Totals are what was charged: the reserved amount while a request is open, and
// what it cost once that is known.
type Totals struct {
	Settled  int64 // known, of the month
	Reserved int64 // open, of the month
	Today    int64 // both, of the day
	Trial    int64 // all of the trial, in whatever month
}
