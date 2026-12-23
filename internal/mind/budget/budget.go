// Package budget is the ledger of what the creature's thoughts cost (ADR 0007).
// Before a request goes to a provider, the ledger reserves the most it can
// cost. Nothing starts if that, with everything already charged or reserved,
// would pass a limit: the month's, the day's share of it, or that of one
// trial. A request whose cost is never heard of keeps its whole charge.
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
	ErrPeriodExhausted   = errors.New("budget: the month's limit is reached")
	ErrDailyPace         = errors.New("budget: the day's share is spent")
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

// Policy holds the budget configuration. Defaults follow the architecture:
// $100 monthly allowance, $90 stop threshold, $10 buffer for other usage.
type Policy struct {
	MonthlyAllowance int64 // microdollars
	StopThreshold    int64 // microdollars; includes outstanding reservations
	ResetDay         int   // 1-31, clamped to the month's last day
	ResetHour        int   // 0-23 in Location
	Location         *time.Location
	Pacing           bool // spread the remaining budget over the remaining days
	Trial            Trial
}

// Trial is one experiment with a limit of its own, for as long as it takes
// and however many days it touches. The month's limit holds as well. The
// day's share does not: the trial's limit takes its place.
type Trial struct {
	Name  string
	Limit int64 // microdollars
}

// DefaultPolicy returns the documented defaults (UTC, reset on the 1st).
func DefaultPolicy() Policy {
	return Policy{
		MonthlyAllowance: 100_000_000,
		StopThreshold:    90_000_000,
		ResetDay:         1,
		Location:         time.UTC,
		Pacing:           true,
	}
}

// Validate checks policy consistency.
func (p Policy) Validate() error {
	switch {
	case p.StopThreshold <= 0 || p.StopThreshold > p.MonthlyAllowance:
		return errors.New("budget: stop threshold must be positive and at most the monthly allowance")
	case p.ResetDay < 1 || p.ResetDay > 31 || p.ResetHour < 0 || p.ResetHour > 23:
		return errors.New("budget: reset day must be 1-31 and hour 0-23")
	case p.Location == nil:
		return errors.New("budget: location required")
	case (p.Trial.Name == "") != (p.Trial.Limit == 0) || p.Trial.Limit < 0:
		return errors.New("budget: a trial has a name and a positive limit")
	}
	return nil
}

func (p Policy) anchor(year int, month time.Month) time.Time {
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
	day := min(p.ResetDay, last.Day())
	if p.ResetHour == 0 {
		return midnight(last.Year(), last.Month(), day, p.Location)
	}
	return time.Date(year, month, day, p.ResetHour, 0, 0, 0, p.Location)
}

// Period returns the credit period [start, end) containing now.
func (p Policy) Period(now time.Time) (start, end time.Time) {
	local := now.In(p.Location)
	start = p.anchor(local.Year(), local.Month())
	if local.Before(start) {
		start = p.anchor(local.Year(), local.Month()-1)
	}
	return start, p.anchor(start.Year(), start.Month()+1)
}

// Midnight can fall in a spring-forward gap. If Date normalizes it into
// yesterday, the end of that zone interval is the first instant today.
func midnight(year int, month time.Month, day int, loc *time.Location) time.Time {
	t := time.Date(year, month, day, 0, 0, 0, 0, loc)
	if t.Day() != day {
		_, end := t.ZoneBounds()
		if !end.IsZero() && end.Day() == day {
			return end
		}
	}
	return t
}

// Day returns the pacing day [start, end) containing now, clipped to the period.
func (p Policy) Day(now time.Time) (start time.Time, daysRemaining int) {
	pStart, pEnd := p.Period(now)
	local := now.In(p.Location)
	start = midnight(local.Year(), local.Month(), local.Day(), p.Location)
	if start.Before(pStart) {
		start = pStart
	}
	// Advance calendar dates independently of local clock changes. Repeatedly
	// constructing tomorrow's missing midnight can return the same instant.
	date := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	for ; midnight(date.Year(), date.Month(), date.Day(), p.Location).Before(pEnd); date = date.AddDate(0, 0, 1) {
		daysRemaining++
	}
	return start, max(daysRemaining, 1)
}

// Totals are what counts against the limits: the reserved amount while a
// request is open, and what it cost once that is known.
type Totals struct {
	PeriodSettled  int64 // known in the period
	PeriodReserved int64 // open in the period
	BeforeToday    int64 // all of the period from before the pacing day
	Today          int64 // all of the pacing day
	TodaySettled   int64 // the known part of Today
	Trial          int64 // all of the trial, in whatever period
}

// Check decides whether amount may be reserved on top of t.
func (p Policy) Check(t Totals, amount int64, daysRemaining int) error {
	switch {
	case t.PeriodSettled+t.PeriodReserved+amount > p.StopThreshold:
		return ErrPeriodExhausted
	case p.Trial.Name != "":
		if t.Trial+amount > p.Trial.Limit {
			return ErrTrialSpent
		}
	case p.Pacing && t.Today+amount > (p.StopThreshold-t.BeforeToday)/int64(daysRemaining):
		return ErrDailyPace
	}
	return nil
}
