package budget

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"symbios/generated/go/contracts"
)

// MemoryStore forgets everything when the program ends, so a ledger on it pays
// for nothing. Tests with made-up providers wrap it (budgettest.Lasting).
type MemoryStore struct {
	mu   sync.Mutex
	rows map[string]*Reservation
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore { return &MemoryStore{rows: map[string]*Reservation{}} }

func (m *MemoryStore) Lasting() bool { return false }

func (m *MemoryStore) totals(periodStart, dayStart time.Time, trial string) Totals {
	var t Totals
	for _, r := range m.rows {
		if trial != "" && r.Trial == trial {
			t.Trial += r.Charged
		}
		if !r.PeriodStart.Equal(periodStart) {
			continue
		}
		open := r.State == StateReserved
		if open {
			t.PeriodReserved += r.Charged
		} else {
			t.PeriodSettled += r.Charged
		}
		if r.CreatedAt.Before(dayStart) {
			t.BeforeToday += r.Charged
			continue
		}
		t.Today += r.Charged
		if !open {
			t.TodaySettled += r.Charged
		}
	}
	return t
}

func (m *MemoryStore) Reserve(_ context.Context, r Reservation, dayStart time.Time, check func(Totals) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rows[r.ID] != nil {
		return fmt.Errorf("budget: %s was reserved before", r.ID)
	}
	if err := check(m.totals(r.PeriodStart, dayStart, r.Trial)); err != nil {
		return err
	}
	m.rows[r.ID] = &r
	return nil
}

func (m *MemoryStore) Close(_ context.Context, id string, state State, charged int64, u Usage, latency time.Duration) (Reservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[id]
	if r == nil || r.State != StateReserved {
		return Reservation{}, fmt.Errorf("%w: %s", ErrNotOpen, id)
	}
	r.State, r.Charged, r.Usage, r.Latency = state, charged, u, latency
	return *r, nil
}

func (m *MemoryStore) Totals(_ context.Context, periodStart, dayStart time.Time, trial string) (Totals, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.totals(periodStart, dayStart, trial), nil
}

func (m *MemoryStore) ByModel(_ context.Context, periodStart time.Time) ([]contracts.ModelSpend, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sums := map[string]*contracts.ModelSpend{}
	for _, r := range m.rows {
		if !r.PeriodStart.Equal(periodStart) || r.State == StateReleased {
			continue
		}
		key := r.Model + "\x00" + string(r.Mode)
		if sums[key] == nil {
			sums[key] = &contracts.ModelSpend{Model: contracts.ModelID(r.Model), Mode: r.Mode}
		}
		sums[key].Requests++
		sums[key].ChargedMicrodollars += contracts.Microdollars(r.Charged)
	}
	out := make([]contracts.ModelSpend, 0, len(sums))
	for _, s := range sums {
		out = append(out, *s)
	}
	slices.SortFunc(out, func(a, b contracts.ModelSpend) int {
		return strings.Compare(string(a.Model)+"\x00"+string(a.Mode), string(b.Model)+"\x00"+string(b.Mode))
	})
	return out, nil
}
