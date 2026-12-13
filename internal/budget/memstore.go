package budget

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"symbios/generated/go/contracts"
)

// MemoryStore is a process-local Store for tests and SYMBIOS_STORE=memory.
// It is not durable: a restart forgets reservations.
type MemoryStore struct {
	mu   sync.Mutex
	rows map[string]*Reservation
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore { return &MemoryStore{rows: map[string]*Reservation{}} }

func (m *MemoryStore) totals(periodStart, dayStart time.Time) Totals {
	var t Totals
	for _, r := range m.rows {
		if !r.PeriodStart.Equal(periodStart) {
			continue
		}
		switch r.State {
		case StateReserved:
			t.PeriodReserved += r.Charged
		case StateSettled, StateExpired:
			t.PeriodSettled += r.Charged
		}
		if r.CreatedAt.Before(dayStart) {
			t.BeforeToday += r.Charged
		} else {
			t.Today += r.Charged
			if r.State == StateSettled || r.State == StateExpired {
				t.TodaySettled += r.Charged
			}
		}
	}
	return t
}

func (m *MemoryStore) Reserve(_ context.Context, r Reservation, dayStart time.Time, check func(Totals) error) (Totals, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.totals(r.PeriodStart, dayStart)
	if err := check(t); err != nil {
		return t, err
	}
	c := r
	m.rows[r.ID] = &c
	return t, nil
}

func (m *MemoryStore) Settle(_ context.Context, id string, amount int64, u Usage, at time.Time) (Reservation, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok {
		return Reservation{}, false, ErrUnknownID
	}
	switch r.State {
	case StateSettled:
		return *r, false, nil
	case StateReleased:
		return *r, false, ErrReleasedSettle
	}
	r.State, r.Charged, r.Usage, r.SettledAt = StateSettled, amount, u, at
	return *r, true, nil
}

func (m *MemoryStore) Release(_ context.Context, id string, at time.Time) (Reservation, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok {
		return Reservation{}, false, ErrUnknownID
	}
	if r.State != StateReserved && r.State != StateExpired {
		return *r, false, nil
	}
	r.State, r.Charged, r.SettledAt = StateReleased, 0, at
	return *r, true, nil
}

func (m *MemoryStore) ExpireOpen(_ context.Context, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, r := range m.rows {
		if r.State == StateReserved && !r.ExpiresAt.After(now) {
			r.State = StateExpired
			n++
		}
	}
	return n, nil
}

func (m *MemoryStore) Get(_ context.Context, id string) (Reservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok {
		return Reservation{}, ErrUnknownID
	}
	return *r, nil
}

func (m *MemoryStore) Totals(_ context.Context, periodStart, dayStart time.Time) (Totals, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.totals(periodStart, dayStart), nil
}

func (m *MemoryStore) ByModel(_ context.Context, periodStart time.Time) ([]contracts.ModelSpend, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	agg := map[string]*contracts.ModelSpend{}
	for _, r := range m.rows {
		if !r.PeriodStart.Equal(periodStart) || (r.State != StateSettled && r.State != StateExpired) {
			continue
		}
		key := r.Model + "\x00" + string(r.Mode)
		s, ok := agg[key]
		if !ok {
			s = &contracts.ModelSpend{Model: contracts.ModelID(r.Model), Mode: r.Mode}
			agg[key] = s
		}
		s.Requests++
		s.SettledMicrodollars += contracts.Microdollars(r.Charged)
	}
	out := make([]contracts.ModelSpend, 0, len(agg))
	for _, s := range agg {
		out = append(out, *s)
	}
	slices.SortFunc(out, func(a, b contracts.ModelSpend) int {
		return strings.Compare(string(a.Model)+string(a.Mode), string(b.Model)+string(b.Mode))
	})
	return out, nil
}
