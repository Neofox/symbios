package budget

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"time"

	"symbios/generated/go/contracts"
)

// State of a reservation row.
type State string

const (
	StateReserved State = "reserved" // in flight; charged at the reserved amount
	StateSettled  State = "settled"  // charged at priced usage
	StateReleased State = "released" // never reached the provider; charged 0
	StateExpired  State = "expired"  // no report before TTL; charged at the reserved amount
)

// Reservation is one durable ledger row.
type Reservation struct {
	ID              string
	PeriodStart     time.Time
	CreatedAt       time.Time
	ExpiresAt       time.Time
	RequestID       string
	CreatureID      string
	Mode            contracts.CognitionMode
	Model           string
	MaxAttempts     int64
	MaxInputTokens  int64 // per attempt
	MaxOutputTokens int64 // per attempt
	Reserved        int64 // microdollars
	State           State
	Charged         int64 // microdollars currently counted against the budget
	SettledAt       time.Time
	Usage           Usage
}

// Usage sums reported tokens over attempts.
type Usage struct {
	InputTokens, CachedInputTokens, CacheWriteInputTokens, OutputTokens, ReasoningTokens int64
	UnreportedAttempts                                                                   int64
}

// Store persists reservations. Reserve must be atomic: concurrent callers
// for the same period must observe each other's reservations.
type Store interface {
	// Reserve sums charges for r.PeriodStart (and for the pacing day starting
	// at dayStart), calls check, and inserts r only if check returns nil.
	Reserve(ctx context.Context, r Reservation, dayStart time.Time, check func(Totals) error) (Totals, error)
	// Settle charges amount. Settling a settled reservation is a no-op
	// (changed=false); settling an expired one replaces the conservative
	// charge with the reported cost; settling a released one is an error.
	Settle(ctx context.Context, id string, amount int64, usage Usage, at time.Time) (r Reservation, changed bool, err error)
	// Release zeroes an open or expired reservation that never reached the provider.
	Release(ctx context.Context, id string, at time.Time) (r Reservation, changed bool, err error)
	// ExpireOpen marks open reservations with ExpiresAt <= now as expired.
	ExpireOpen(ctx context.Context, now time.Time) (int, error)
	Get(ctx context.Context, id string) (Reservation, error)
	Totals(ctx context.Context, periodStart, dayStart time.Time) (Totals, error)
	ByModel(ctx context.Context, periodStart time.Time) ([]contracts.ModelSpend, error)
}

// Ledger applies pricing and policy on top of a Store.
type Ledger struct {
	store  Store
	prices PriceTable
	policy Policy
	now    func() time.Time
}

// NewLedger validates the policy and returns a ledger.
func NewLedger(store Store, prices PriceTable, policy Policy, now func() time.Time) (*Ledger, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	prices.Models = slices.Clone(prices.Models)
	if err := prices.validate(); err != nil {
		return nil, err
	}
	if now == nil {
		now = time.Now
	}
	return &Ledger{store: store, prices: prices, policy: policy, now: now}, nil
}

// GrantRequest asks for a spending grant for one decision request.
type GrantRequest struct {
	RequestID       contracts.RequestID
	CreatureID      contracts.EntityID
	Mode            contracts.CognitionMode
	Model           string
	ReasoningEffort *contracts.ReasoningEffort
	MaxAttempts     int64
	MaxInputTokens  int64
	MaxOutputTokens int64
}

// Reserve prices the request's upper bound and atomically reserves it.
func (l *Ledger) Reserve(ctx context.Context, g GrantRequest) (contracts.BudgetGrant, error) {
	if !l.prices.Verified {
		return contracts.BudgetGrant{}, ErrPricingUnverified
	}
	price, ok := l.prices.Lookup(g.Model)
	if !ok {
		return contracts.BudgetGrant{}, fmt.Errorf("%w: %s", ErrUnknownModel, g.Model)
	}
	if !g.Mode.Valid() {
		return contracts.BudgetGrant{}, fmt.Errorf("budget: invalid cognition mode %q", g.Mode)
	}
	grant := contracts.BudgetGrant{
		ReservationID: contracts.ReservationID(newReservationID()), Model: contracts.ModelID(g.Model), ReasoningEffort: g.ReasoningEffort,
		MaxAttempts: g.MaxAttempts, MaxInputTokensPerAttempt: g.MaxInputTokens, MaxOutputTokensPerAttempt: g.MaxOutputTokens,
	}
	// Bound token arithmetic before pricing and never persist an unusable grant.
	if _, err := contracts.Encode(grant); err != nil {
		return contracts.BudgetGrant{}, fmt.Errorf("budget: invalid grant: %w", err)
	}
	amount := g.MaxAttempts * price.AttemptUpperBound(g.MaxInputTokens, g.MaxOutputTokens)
	now := l.now()
	start, _ := l.policy.Period(now)
	dayStart, days := l.policy.Day(now)
	r := Reservation{
		ID: string(grant.ReservationID), PeriodStart: start, CreatedAt: now, ExpiresAt: now.Add(l.policy.ReservationTTL),
		RequestID: string(g.RequestID), CreatureID: string(g.CreatureID), Mode: g.Mode, Model: g.Model,
		MaxAttempts: g.MaxAttempts, MaxInputTokens: g.MaxInputTokens, MaxOutputTokens: g.MaxOutputTokens,
		Reserved: amount, State: StateReserved, Charged: amount,
	}
	if _, err := l.store.Reserve(ctx, r, dayStart, func(t Totals) error { return l.policy.Check(t, amount, days) }); err != nil {
		return contracts.BudgetGrant{}, err
	}
	grant.ReservedMicrodollars = contracts.Microdollars(amount)
	return grant, nil
}

// Settle prices a usage report against its reservation. Attempts without
// reported usage are charged at the per-attempt upper bound (timeouts may
// still have been billed). Settling twice is idempotent.
func (l *Ledger) Settle(ctx context.Context, id contracts.ReservationID, report contracts.UsageReport) (Reservation, error) {
	r, err := l.store.Get(ctx, string(id))
	if err != nil {
		return Reservation{}, err
	}
	if r.State == StateSettled {
		return r, nil
	}
	if _, err := contracts.Encode(report); err != nil {
		return Reservation{}, fmt.Errorf("budget: invalid usage: %w", err)
	}
	// A malformed report must leave the full reservation in place. In
	// particular the schema alone cannot check a report against its grant.
	price, known := l.prices.Lookup(r.Model)
	var amount int64
	var u Usage
	for i, a := range report.Attempts {
		if a.Attempt != int64(i+1) || a.Attempt > r.MaxAttempts || string(a.Model) != r.Model ||
			int64(a.InputTokens) > r.MaxInputTokens || int64(a.OutputTokens) > r.MaxOutputTokens ||
			a.CachedInputTokens+a.CacheWriteInputTokens > a.InputTokens || a.ReasoningTokens > a.OutputTokens {
			return Reservation{}, fmt.Errorf("budget: attempt %d inconsistent with reservation", i+1)
		}
		// An unreported call keeps its original bound even after a restart
		// with a different or absent price table.
		bound := r.Reserved / r.MaxAttempts
		if !a.UsageReported {
			amount += bound
			u.UnreportedAttempts++
			continue
		}
		if !l.prices.Verified {
			return Reservation{}, ErrPricingUnverified
		}
		if !known {
			return Reservation{}, ErrUnknownModel
		}
		if price.AttemptUpperBound(r.MaxInputTokens, r.MaxOutputTokens) != bound {
			return Reservation{}, fmt.Errorf("budget: price no longer matches reservation")
		}
		amount += price.Cost(a)
		u.InputTokens += int64(a.InputTokens)
		u.CachedInputTokens += int64(a.CachedInputTokens)
		u.CacheWriteInputTokens += int64(a.CacheWriteInputTokens)
		u.OutputTokens += int64(a.OutputTokens)
		u.ReasoningTokens += int64(a.ReasoningTokens)
	}
	if len(report.Attempts) == 0 {
		r, _, err = l.store.Release(ctx, string(id), l.now())
		return r, err
	}
	r, _, err = l.store.Settle(ctx, string(id), amount, u, l.now())
	return r, err
}

// Release frees a reservation whose request never reached the provider.
func (l *Ledger) Release(ctx context.Context, id contracts.ReservationID) error {
	_, _, err := l.store.Release(ctx, string(id), l.now())
	return err
}

// ExpireOpen charges in full any reservation whose report never arrived
// (crashed mind, lost response). Run periodically and at startup.
func (l *Ledger) ExpireOpen(ctx context.Context) (int, error) {
	return l.store.ExpireOpen(ctx, l.now())
}

// Status reports the current period for the admin view.
func (l *Ledger) Status(ctx context.Context) (contracts.BudgetStatus, error) {
	now := l.now()
	start, end := l.policy.Period(now)
	dayStart, days := l.policy.Day(now)
	t, err := l.store.Totals(ctx, start, dayStart)
	if err != nil {
		return contracts.BudgetStatus{}, err
	}
	byModel, err := l.store.ByModel(ctx, start)
	if err != nil {
		return contracts.BudgetStatus{}, err
	}
	used := t.PeriodSettled + t.PeriodReserved
	remaining := max(l.policy.StopThreshold-used, 0)
	pace := max(l.policy.StopThreshold-t.BeforeToday, 0) / int64(days)
	elapsed := now.Sub(start)
	projected := used
	if elapsed > time.Hour {
		projected = int64(float64(used) * float64(end.Sub(start)) / float64(elapsed))
	}
	return contracts.BudgetStatus{
		PeriodStartUnixMillis:        contracts.UnixMillis(start.UnixMilli()),
		PeriodEndUnixMillis:          contracts.UnixMillis(end.UnixMilli()),
		MonthlyAllowanceMicrodollars: contracts.Microdollars(l.policy.MonthlyAllowance),
		StopThresholdMicrodollars:    contracts.Microdollars(l.policy.StopThreshold),
		SettledMicrodollars:          contracts.Microdollars(t.PeriodSettled),
		ReservedMicrodollars:         contracts.Microdollars(t.PeriodReserved),
		RemainingMicrodollars:        contracts.Microdollars(remaining),
		DailyPaceMicrodollars:        contracts.Microdollars(pace),
		TodaySettledMicrodollars:     contracts.Microdollars(t.TodaySettled),
		ProjectedPeriodMicrodollars:  contracts.Microdollars(projected),
		Exhausted:                    remaining == 0,
		PricingVerified:              l.prices.Verified,
		ByModel:                      byModel,
	}, nil
}

const idAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

func newReservationID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	var s strings.Builder
	s.WriteString("rsv_")
	for _, c := range b {
		s.WriteByte(idAlphabet[int(c)%len(idAlphabet)])
	}
	return s.String()
}
