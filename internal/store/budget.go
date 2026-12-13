package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"symbios/generated/go/contracts"
	"symbios/internal/budget"
)

// BudgetStore implements budget.Store on PostgreSQL. Reservations in one
// period are serialized by locking the usage_periods row, so the
// check-then-insert in Reserve is atomic across processes.
type BudgetStore struct {
	pool *pgxpool.Pool
}

var _ budget.Store = (*BudgetStore)(nil)

// NewBudgetStore wraps a migrated pool.
func NewBudgetStore(pool *pgxpool.Pool) *BudgetStore { return &BudgetStore{pool: pool} }

const totalsSQL = `
SELECT
  COALESCE(SUM(charged_microdollars) FILTER (WHERE state IN ('settled','expired')), 0),
  COALESCE(SUM(charged_microdollars) FILTER (WHERE state = 'reserved'), 0),
  COALESCE(SUM(charged_microdollars) FILTER (WHERE created_at <  $2), 0),
  COALESCE(SUM(charged_microdollars) FILTER (WHERE created_at >= $2), 0),
  COALESCE(SUM(charged_microdollars) FILTER (WHERE created_at >= $2 AND state IN ('settled','expired')), 0)
FROM usage_reservations WHERE period_start = $1`

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func totals(ctx context.Context, q querier, periodStart, dayStart time.Time) (budget.Totals, error) {
	var t budget.Totals
	err := q.QueryRow(ctx, totalsSQL, periodStart, dayStart).Scan(&t.PeriodSettled, &t.PeriodReserved, &t.BeforeToday, &t.Today, &t.TodaySettled)
	return t, err
}

func (s *BudgetStore) Reserve(ctx context.Context, r budget.Reservation, dayStart time.Time, check func(budget.Totals) error) (budget.Totals, error) {
	var t budget.Totals
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO usage_periods (period_start) VALUES ($1) ON CONFLICT DO NOTHING`, r.PeriodStart); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM usage_periods WHERE period_start = $1 FOR UPDATE`, r.PeriodStart); err != nil {
			return err
		}
		var err error
		if t, err = totals(ctx, tx, r.PeriodStart, dayStart); err != nil {
			return err
		}
		if err := check(t); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO usage_reservations
			(reservation_id, period_start, created_at, expires_at, request_id, creature_id, mode, model,
			 max_attempts, max_input_tokens, max_output_tokens, reserved_microdollars, state, charged_microdollars)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'reserved',$12)`,
			r.ID, r.PeriodStart, r.CreatedAt, r.ExpiresAt, r.RequestID, r.CreatureID, string(r.Mode), r.Model,
			r.MaxAttempts, r.MaxInputTokens, r.MaxOutputTokens, r.Reserved)
		return err
	})
	return t, err
}

const selectReservation = `SELECT reservation_id, period_start, created_at, expires_at, request_id, creature_id, mode, model,
  max_attempts, max_input_tokens, max_output_tokens, reserved_microdollars, state, charged_microdollars,
  COALESCE(settled_at, 'epoch'::timestamptz), input_tokens, cached_input_tokens, cache_write_input_tokens,
  output_tokens, reasoning_tokens, unreported_attempts
FROM usage_reservations WHERE reservation_id = $1`

func scanReservation(row pgx.Row) (budget.Reservation, error) {
	var r budget.Reservation
	var mode, state string
	err := row.Scan(&r.ID, &r.PeriodStart, &r.CreatedAt, &r.ExpiresAt, &r.RequestID, &r.CreatureID, &mode, &r.Model,
		&r.MaxAttempts, &r.MaxInputTokens, &r.MaxOutputTokens, &r.Reserved, &state, &r.Charged, &r.SettledAt,
		&r.Usage.InputTokens, &r.Usage.CachedInputTokens, &r.Usage.CacheWriteInputTokens, &r.Usage.OutputTokens,
		&r.Usage.ReasoningTokens, &r.Usage.UnreportedAttempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, budget.ErrUnknownID
	}
	r.Mode, r.State = contracts.CognitionMode(mode), budget.State(state)
	return r, err
}

func (s *BudgetStore) Get(ctx context.Context, id string) (budget.Reservation, error) {
	return scanReservation(s.pool.QueryRow(ctx, selectReservation, id))
}

func (s *BudgetStore) Settle(ctx context.Context, id string, amount int64, u budget.Usage, at time.Time) (budget.Reservation, bool, error) {
	var out budget.Reservation
	changed := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		r, err := scanReservation(tx.QueryRow(ctx, selectReservation+" FOR UPDATE", id))
		if err != nil {
			return err
		}
		switch r.State {
		case budget.StateSettled:
			out = r
			return nil
		case budget.StateReleased:
			out = r
			return budget.ErrReleasedSettle
		}
		if _, err := tx.Exec(ctx, `UPDATE usage_reservations SET state = 'settled', charged_microdollars = $2, settled_at = $3,
			input_tokens = $4, cached_input_tokens = $5, cache_write_input_tokens = $6, output_tokens = $7,
			reasoning_tokens = $8, unreported_attempts = $9 WHERE reservation_id = $1`,
			id, amount, at, u.InputTokens, u.CachedInputTokens, u.CacheWriteInputTokens, u.OutputTokens, u.ReasoningTokens, u.UnreportedAttempts); err != nil {
			return err
		}
		r.State, r.Charged, r.SettledAt, r.Usage = budget.StateSettled, amount, at, u
		out, changed = r, true
		return nil
	})
	return out, changed, err
}

func (s *BudgetStore) Release(ctx context.Context, id string, at time.Time) (budget.Reservation, bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE usage_reservations SET state = 'released', charged_microdollars = 0, settled_at = $2
		WHERE reservation_id = $1 AND state IN ('reserved', 'expired')`, id, at)
	if err != nil {
		return budget.Reservation{}, false, err
	}
	r, err := s.Get(ctx, id)
	return r, tag.RowsAffected() == 1, err
}

func (s *BudgetStore) ExpireOpen(ctx context.Context, now time.Time) (int, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE usage_reservations SET state = 'expired' WHERE state = 'reserved' AND expires_at <= $1`, now)
	return int(tag.RowsAffected()), err
}

func (s *BudgetStore) Totals(ctx context.Context, periodStart, dayStart time.Time) (budget.Totals, error) {
	return totals(ctx, s.pool, periodStart, dayStart)
}

func (s *BudgetStore) ByModel(ctx context.Context, periodStart time.Time) ([]contracts.ModelSpend, error) {
	rows, err := s.pool.Query(ctx, `SELECT model, mode, COUNT(*), SUM(charged_microdollars) FROM usage_reservations
		WHERE period_start = $1 AND state IN ('settled','expired') GROUP BY model, mode ORDER BY model, mode`, periodStart)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (contracts.ModelSpend, error) {
		var m contracts.ModelSpend
		var model, mode string
		var n, sum int64
		err := row.Scan(&model, &mode, &n, &sum)
		m.Model, m.Mode, m.Requests, m.SettledMicrodollars = contracts.ModelID(model), contracts.CognitionMode(mode), n, contracts.Microdollars(sum)
		return m, err
	})
}
