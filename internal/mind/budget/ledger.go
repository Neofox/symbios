package budget

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"symbios/generated/go/contracts"
)

// State of a reservation.
type State string

const (
	StateReserved State = "reserved" // under way, or never heard of again; charged in full
	StateSettled  State = "settled"  // charged at what it cost
	StateReleased State = "released" // it never reached the provider; charged nothing
)

// Reservation is one request to a provider, as the ledger keeps it.
type Reservation struct {
	ID          string // the question's own name, so that it is paid for once
	CreatureID  string
	PeriodStart time.Time
	CreatedAt   time.Time
	Trial       string // empty outside a trial
	Mode        contracts.CognitionMode
	Model       string
	MaxInput    int64 // tokens
	MaxOutput   int64
	Reserved    int64 // microdollars
	State       State
	Charged     int64 // microdollars that count now
	Usage       Usage // zero when it was never reported
	Latency     time.Duration
}

// Store keeps the reservations. Reserve must be atomic: whoever comes second
// sees what the first reserved.
type Store interface {
	// Lasting says whether a restart remembers what was spent.
	Lasting() bool
	// Reserve sums up the charges, calls check with them, and keeps r only if
	// check has no objection. A name that is taken is refused.
	Reserve(ctx context.Context, r Reservation, dayStart time.Time, check func(Totals) error) error
	// Close ends an open reservation in the given state and charge.
	Close(ctx context.Context, id string, state State, charged int64, usage Usage, latency time.Duration) (Reservation, error)
	Totals(ctx context.Context, periodStart, dayStart time.Time, trial string) (Totals, error)
	ByModel(ctx context.Context, periodStart time.Time) ([]contracts.ModelSpend, error)
}

// Ledger applies prices and policy on top of a Store.
type Ledger struct {
	store  Store
	prices PriceTable
	policy Policy
	now    func() time.Time
}

// NewLedger checks the policy and the prices and returns a ledger.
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

// Request is what a call to a provider may use at most.
type Request struct {
	ID         string
	CreatureID contracts.EntityID
	Mode       contracts.CognitionMode
	Model      string
	MaxInput   int64
	MaxOutput  int64
}

// Ready says why nothing could be paid for at all, whatever the amount.
func (l *Ledger) Ready() error {
	switch {
	case !l.store.Lasting():
		return ErrNotLasting
	case !l.prices.Verified:
		return ErrPricingUnverified
	}
	return nil
}

// Reserve sets aside the most that the request can cost. The request may
// start only if this returns no error.
func (l *Ledger) Reserve(ctx context.Context, q Request) error {
	if err := l.Ready(); err != nil {
		return err
	}
	price, ok := l.prices.Lookup(q.Model)
	switch {
	case !ok:
		return fmt.Errorf("%w: %s", ErrUnknownModel, q.Model)
	case q.ID == "" || !q.Mode.Valid():
		return fmt.Errorf("budget: a request needs a name and a mode, not %q and %q", q.ID, q.Mode)
	case q.MaxInput < 1 || q.MaxInput > MaxInputTokens || q.MaxOutput < 0 || q.MaxOutput > MaxOutputTokens:
		return fmt.Errorf("budget: a request of %d and %d tokens", q.MaxInput, q.MaxOutput)
	}
	amount := price.UpperBound(q.MaxInput, q.MaxOutput)
	now := l.now()
	start, _ := l.policy.Period(now)
	dayStart, days := l.policy.Day(now)
	return l.store.Reserve(ctx, Reservation{ID: q.ID, CreatureID: string(q.CreatureID), PeriodStart: start, CreatedAt: now, Trial: l.policy.Trial.Name,
		Mode: q.Mode, Model: q.Model, MaxInput: q.MaxInput, MaxOutput: q.MaxOutput, Reserved: amount, State: StateReserved, Charged: amount},
		dayStart, func(t Totals) error { return l.policy.Check(t, amount, days) })
}

// Most is what a request can cost at most.
func (l *Ledger) Most(q Request) int64 {
	price, _ := l.prices.Lookup(q.Model)
	return price.UpperBound(q.MaxInput, q.MaxOutput)
}

// Settle charges what the request cost. Numbers that cannot be true leave the
// whole charge in place. A cost above the reserved amount is charged as it is,
// because it was spent, and reported as ErrOverrun: the limits rest on that
// never happening.
func (l *Ledger) Settle(ctx context.Context, q Request, u Usage, latency time.Duration) (Reservation, error) {
	price, ok := l.prices.Lookup(q.Model)
	if !ok {
		return Reservation{}, fmt.Errorf("%w: %s", ErrUnknownModel, q.Model)
	}
	if !u.sane() {
		return Reservation{}, errors.New("budget: the reported usage cannot be true; the request stays charged in full")
	}
	cost := price.Cost(u)
	r, err := l.store.Close(ctx, q.ID, StateSettled, cost, u, latency)
	if err == nil && cost > r.Reserved {
		err = fmt.Errorf("%w: %d for %d microdollars", ErrOverrun, cost, r.Reserved)
	}
	return r, err
}

// Release gives back what was reserved for a request that certainly never
// reached the provider.
func (l *Ledger) Release(ctx context.Context, id string) error {
	_, err := l.store.Close(ctx, id, StateReleased, 0, Usage{}, 0)
	return err
}

// Status is the period as the viewer shows it.
func (l *Ledger) Status(ctx context.Context) (contracts.BudgetStatus, error) {
	now := l.now()
	start, end := l.policy.Period(now)
	dayStart, days := l.policy.Day(now)
	t, err := l.store.Totals(ctx, start, dayStart, l.policy.Trial.Name)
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
	projected := used
	if elapsed := now.Sub(start); elapsed > time.Hour {
		projected = int64(float64(used) * float64(end.Sub(start)) / float64(elapsed))
	}
	s := contracts.BudgetStatus{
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
		Lasting:                      l.store.Lasting(),
		ByModel:                      byModel,
	}
	if l.policy.Trial.Name != "" {
		s.Trial = &contracts.TrialSpend{Name: l.policy.Trial.Name, LimitMicrodollars: contracts.Microdollars(l.policy.Trial.Limit), ChargedMicrodollars: contracts.Microdollars(t.Trial)}
	}
	return s, nil
}
