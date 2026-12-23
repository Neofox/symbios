package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"symbios/generated/go/contracts"
	"symbios/internal/mind/budget"
)

// Spending keeps the ledger of a budget.Ledger.
type Spending struct{ db *DB }

var _ budget.Store = Spending{}

// Spending returns the ledger's store.
func (d *DB) Spending() Spending { return Spending{d} }

func (Spending) Lasting() bool { return true }

// spendingLock lets one reservation in at a time, whatever period and trial
// it belongs to. So each sees all that the ones before it reserved.
const spendingLock = 0x5350454e44 // "SPEND"

func (s Spending) Reserve(ctx context.Context, r budget.Reservation, dayStart time.Time, check func(budget.Totals) error) error {
	return pgx.BeginFunc(ctx, s.db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(spendingLock)); err != nil {
			return err
		}
		t, err := totals(ctx, tx, r.PeriodStart, dayStart, r.Trial)
		if err != nil {
			return err
		}
		if err := check(t); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO spending
			(request_id, creature_id, period_start, created_at, trial, mode, model, max_input, max_output, reserved, state, charged)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'reserved', $10)`,
			r.ID, r.CreatureID, r.PeriodStart, r.CreatedAt, r.Trial, string(r.Mode), r.Model, r.MaxInput, r.MaxOutput, r.Reserved)
		if taken := (*pgconn.PgError)(nil); errors.As(err, &taken) && taken.Code == "23505" {
			return fmt.Errorf("budget: %s was reserved before", r.ID)
		}
		return err
	})
}

func (s Spending) Close(ctx context.Context, id string, state budget.State, charged int64, u budget.Usage, latency time.Duration) (budget.Reservation, error) {
	r := budget.Reservation{ID: id, State: state, Charged: charged, Usage: u, Latency: latency}
	var mode string
	err := s.db.pool.QueryRow(ctx, `UPDATE spending SET state = $2, charged = $3, input = $4, cached = $5, cache_write = $6, output = $7, reasoning = $8, latency_ms = $9
		WHERE request_id = $1 AND state = 'reserved'
		RETURNING creature_id, period_start, created_at, trial, mode, model, max_input, max_output, reserved`,
		id, string(state), charged, u.Input, u.Cached, u.CacheWrite, u.Output, u.Reasoning, latency.Milliseconds()).
		Scan(&r.CreatureID, &r.PeriodStart, &r.CreatedAt, &r.Trial, &mode, &r.Model, &r.MaxInput, &r.MaxOutput, &r.Reserved)
	if errors.Is(err, pgx.ErrNoRows) {
		return budget.Reservation{}, fmt.Errorf("%w: %s", budget.ErrNotOpen, id)
	}
	r.Mode = contracts.CognitionMode(mode)
	return r, err
}

func totals(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, periodStart, dayStart time.Time, trial string) (budget.Totals, error) {
	var t budget.Totals
	err := q.QueryRow(ctx, `SELECT
		coalesce(sum(charged) FILTER (WHERE period_start = $1 AND state <> 'reserved'), 0)::bigint,
		coalesce(sum(charged) FILTER (WHERE period_start = $1 AND state = 'reserved'), 0)::bigint,
		coalesce(sum(charged) FILTER (WHERE period_start = $1 AND created_at < $2), 0)::bigint,
		coalesce(sum(charged) FILTER (WHERE period_start = $1 AND created_at >= $2), 0)::bigint,
		coalesce(sum(charged) FILTER (WHERE period_start = $1 AND created_at >= $2 AND state <> 'reserved'), 0)::bigint,
		coalesce(sum(charged) FILTER (WHERE trial = $3 AND trial <> ''), 0)::bigint
		FROM spending WHERE period_start = $1 OR (trial = $3 AND trial <> '')`, periodStart, dayStart, trial).
		Scan(&t.PeriodSettled, &t.PeriodReserved, &t.BeforeToday, &t.Today, &t.TodaySettled, &t.Trial)
	return t, err
}

func (s Spending) Totals(ctx context.Context, periodStart, dayStart time.Time, trial string) (budget.Totals, error) {
	return totals(ctx, s.db.pool, periodStart, dayStart, trial)
}

func (s Spending) ByModel(ctx context.Context, periodStart time.Time) ([]contracts.ModelSpend, error) {
	rows, err := s.db.pool.Query(ctx, `SELECT model, mode, count(*), sum(charged)::bigint FROM spending
		WHERE period_start = $1 AND state <> 'released' GROUP BY model, mode ORDER BY model COLLATE "C", mode COLLATE "C"`, periodStart)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (contracts.ModelSpend, error) {
		var model, mode string
		var n, sum int64
		err := row.Scan(&model, &mode, &n, &sum)
		return contracts.ModelSpend{Model: contracts.ModelID(model), Mode: contracts.CognitionMode(mode), Requests: n, ChargedMicrodollars: contracts.Microdollars(sum)}, err
	})
}
