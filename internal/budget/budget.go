// Package budget is the credit-aware usage ledger for model inference
// (docs/adr/0007). The runtime prices tokens and reserves an upper-bound cost
// before any request reaches the provider; the mind only obeys token caps and
// reports raw usage. Nothing starts if its upper bound plus everything already
// settled or reserved would cross the stop threshold.
//
// Ownership: foundation (Wave 0A). The Postgres store lives in internal/store.
package budget

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"os"
	"time"

	"symbios/generated/go/contracts"
)

var (
	ErrPricingUnverified = errors.New("budget: price table not verified by an operator; model inference disabled")
	ErrUnknownModel      = errors.New("budget: model has no price entry")
	ErrPeriodExhausted   = errors.New("budget: period stop threshold reached")
	ErrDailyPace         = errors.New("budget: daily pace allowance reached")
	ErrUnknownID         = errors.New("budget: unknown reservation")
	ErrReleasedSettle    = errors.New("budget: reservation was released and cannot be settled")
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
	if err := t.validate(); err != nil {
		return t, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

func (t PriceTable) validate() error {
	// The most expensive legal BudgetGrant attempt uses 200k input and
	// 64k output tokens. Leave room for the rounding in ceilDiv.
	const maxRate = (math.MaxInt64 - 999_999) / (200_000 + 64_000)
	for _, m := range t.Models {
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

// Cost prices one attempt's reported usage, rounding up to a whole
// microdollar. Breakdown fields are subsets of inputTokens.
func (p Price) Cost(u contracts.UsageAttempt) int64 {
	in, cached, write, out := int64(u.InputTokens), int64(u.CachedInputTokens), int64(u.CacheWriteInputTokens), int64(u.OutputTokens)
	uncached := max(in-cached-write, 0)
	n := uncached*p.InputPerMTok + cached*p.CachedInputPerMTok + write*p.CacheWriteInputPerMTok + out*p.OutputPerMTok
	return ceilDiv(n, 1_000_000)
}

// AttemptUpperBound is the most one attempt can cost within the token caps:
// every input token at the highest applicable input price, every
// output token (reasoning included) at the output price.
func (p Price) AttemptUpperBound(maxIn, maxOut int64) int64 {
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
	ReservationTTL   time.Duration // after this an open reservation is charged in full
	Pacing           bool          // spread the remaining budget over the remaining days
}

// DefaultPolicy returns the documented defaults (UTC, reset on the 1st).
func DefaultPolicy() Policy {
	return Policy{
		MonthlyAllowance: 100_000_000,
		StopThreshold:    90_000_000,
		ResetDay:         1,
		Location:         time.UTC,
		ReservationTTL:   2 * time.Minute,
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
	case p.ReservationTTL <= 0:
		return errors.New("budget: reservation TTL must be positive")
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

// Totals are charges counted against the budget. A charge is the reserved
// amount while open or expired, the settled amount once settled, and zero
// once released.
type Totals struct {
	PeriodSettled  int64 // settled + expired charges in the period
	PeriodReserved int64 // open reservations in the period
	BeforeToday    int64 // all charges created in the period before the pacing day
	Today          int64 // all charges created during the pacing day
	TodaySettled   int64 // settled + expired part of Today
}

// Check decides whether amount may be reserved given totals.
func (p Policy) Check(t Totals, amount int64, daysRemaining int) error {
	if t.PeriodSettled+t.PeriodReserved+amount > p.StopThreshold {
		return ErrPeriodExhausted
	}
	if p.Pacing {
		allowance := (p.StopThreshold - t.BeforeToday) / int64(daysRemaining)
		if t.Today+amount > allowance {
			return ErrDailyPace
		}
	}
	return nil
}
