package db

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"symbios/internal/mind"
	"symbios/internal/mind/journal"
)

// Life is an open life. It keeps the promises of journal.Journal: an input is
// stored before the mind takes it, and after a crash OpenLife brings back a
// mind that knows all it had acted on.
type Life struct {
	name string
	conn *pgx.Conn
	from int64 // the inputs before the last save
	n    int64 // all inputs
	err  error // a failed write: only a new OpenLife knows what is stored
}

// OpenLife brings back the life of that name, or begins an empty one.
func (d *DB) OpenLife(ctx context.Context, name string) (_ *Life, _ *mind.Mind, err error) {
	conn, err := d.lock(ctx, name)
	if err != nil {
		return nil, nil, err
	}
	l := &Life{name: name, conn: conn}
	defer func() {
		if err != nil {
			_ = l.Close()
		}
	}()
	if _, err := conn.Exec(ctx, `INSERT INTO lives (life) VALUES ($1) ON CONFLICT DO NOTHING`, name); err != nil {
		return nil, nil, err
	}
	m := mind.New()
	var raw []byte
	switch err := conn.QueryRow(ctx, `SELECT n, mind FROM life_saves WHERE life = $1 ORDER BY n DESC LIMIT 1`, name).Scan(&l.from, &raw); {
	case err == nil:
		if m, err = mind.Load(raw); err != nil {
			return nil, nil, err
		}
		if m.Inputs != l.from {
			return nil, nil, fmt.Errorf("db: the mind after %d inputs says it took %d", l.from, m.Inputs)
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, nil, err
	}
	var until int64
	if err := conn.QueryRow(ctx, `SELECT coalesce(max(until), 0) FROM life_chapters WHERE life = $1`, name).Scan(&until); err != nil {
		return nil, nil, err
	}
	if until != l.from {
		return nil, nil, fmt.Errorf("db: a life of %d inputs with a mind of %d", until, l.from)
	}
	lines, err := l.lines(ctx)
	if err != nil {
		return nil, nil, err
	}
	l.n = l.from
	if _, err := journal.Read(bytes.NewReader(lines), l.from, func(in mind.Input) error {
		l.n++
		_, err := m.Take(in)
		return err
	}); err != nil {
		return nil, nil, err
	}
	return l, m, nil
}

// lines are the inputs since the last save.
func (l *Life) lines(ctx context.Context) ([]byte, error) {
	rows, err := l.conn.Query(ctx, `SELECT line FROM life_inputs WHERE life = $1 ORDER BY n`, l.name)
	if err != nil {
		return nil, err
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	return bytes.Join(lines, nil), err
}

func (l *Life) broken(err error) error {
	if err != nil {
		l.err = fmt.Errorf("db: %w", err)
	}
	return l.err
}

// Append stores one input. Only then may the mind take it.
func (l *Life) Append(in mind.Input) error {
	if l.err != nil {
		return l.err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	raw, err := journal.Line(l.n+1, in)
	if err == nil {
		_, err = l.conn.Exec(ctx, `INSERT INTO life_inputs (life, n, line) VALUES ($1, $2, $3)`, l.name, l.n+1, raw)
	}
	if err != nil {
		return l.broken(err)
	}
	l.n++
	return nil
}

// Full says that a save is due.
func (l *Life) Full() bool { return l.n-l.from >= journal.Segment }

// Save keeps the whole mind, which has taken every input so far, and packs
// those inputs into a chapter, all or nothing.
func (l *Life) Save(m *mind.Mind) error {
	switch {
	case l.err != nil:
		return l.err
	case m.Inputs != l.n:
		return fmt.Errorf("db: a mind of %d inputs in a life of %d", m.Inputs, l.n)
	case l.n == l.from:
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	raw, err := m.Save()
	if err != nil {
		return l.broken(err)
	}
	err = pgx.BeginFunc(ctx, l.conn, func(tx pgx.Tx) error {
		lines, err := l.lines(ctx)
		if err != nil {
			return err
		}
		packed, err := journal.Pack(lines)
		if err != nil {
			return err
		}
		for _, step := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO life_chapters (life, after, until, packed) VALUES ($1, $2, $3, $4)`, []any{l.name, l.from, l.n, packed}},
			{`INSERT INTO life_saves (life, n, mind) VALUES ($1, $2, $3)`, []any{l.name, l.n, raw}},
			{`DELETE FROM life_inputs WHERE life = $1`, []any{l.name}},
			{`DELETE FROM life_saves WHERE life = $1 AND n < $2`, []any{l.name, l.from}},
		} {
			if _, err := tx.Exec(ctx, step.sql, step.args...); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		l.from = l.n
	}
	return l.broken(err)
}

// Close lets go of the life.
func (l *Life) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return l.conn.Close(ctx) // the lock ends with its session
}

// Relive reads a whole life from its birth, for the record and for checks.
func (d *DB) Relive(ctx context.Context, name string, take func(mind.Input) error) error {
	n := int64(0)
	count := func(in mind.Input) error {
		n++
		return take(in)
	}
	return pgx.BeginTxFunc(ctx, d.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT after FROM life_chapters WHERE life = $1 ORDER BY after`, name)
		if err != nil {
			return err
		}
		chapters, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		for _, after := range chapters {
			if after != n {
				return fmt.Errorf("db: the life after input %d is missing", n)
			}
			var packed []byte
			if err := tx.QueryRow(ctx, `SELECT packed FROM life_chapters WHERE life = $1 AND after = $2`, name, after).Scan(&packed); err != nil {
				return err
			}
			z, err := gzip.NewReader(bytes.NewReader(packed))
			if err != nil {
				return err
			}
			if _, err := journal.Read(z, n, count); err != nil {
				return err
			}
		}
		rows, err = tx.Query(ctx, `SELECT line FROM life_inputs WHERE life = $1 ORDER BY n`, name)
		if err != nil {
			return err
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
		if err != nil {
			return err
		}
		_, err = journal.Read(bytes.NewReader(bytes.Join(lines, nil)), n, count)
		return err
	})
}
