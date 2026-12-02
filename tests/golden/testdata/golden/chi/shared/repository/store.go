package repository

import (
	"context"
	"fmt"

	"sandbox/shared/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store is the sqlc repository. It embeds *db.Queries, so every generated
// query is available directly: store.EmailCreate(ctx, params), ...
// One per process.
type Store struct {
	*db.Queries
	Pool *pgxpool.Pool
}

// NewStore opens a pool and returns a Store.
func NewStore(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	return &Store{Queries: db.New(pool), Pool: pool}, nil
}

// Close releases the underlying connection pool.
func (s *Store) Close() {
	if s.Pool != nil {
		s.Pool.Close()
	}
}

// InTx runs fn inside a transaction. fn receives a *db.Queries bound to the
// transaction. Commits on nil error; rolls back on any error. The rollback
// error (if any) is discarded in favour of the caller's error, which is
// almost always what you want.
func (s *Store) InTx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
	}()
	if err := fn(s.Queries.WithTx(tx)); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
