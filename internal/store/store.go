package store

import (
	"context"
	"embed"

	"github.com/exaring/otelpgx"
	"github.com/gritzapp/gritz/internal/store/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed sql/migrations/*.sql
var migrations embed.FS

// Store provides access to all database operations.
type Store struct {
	db *pgxpool.Pool
}

// New creates a new Store with the given connection pool.
func New(db *pgxpool.Pool) *Store {
	return &Store{db: db}
}

func (s *Store) q(tx pgx.Tx) *sqlc.Queries {
	if tx != nil {
		return sqlc.New(tx)
	}
	return sqlc.New(s.db)
}

// Ping checks that the database is reachable.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.Ping(ctx)
}

// WithTx runs f within a transaction.
func (s *Store) WithTx(ctx context.Context, tx pgx.Tx, f func(tx pgx.Tx) error) error {
	if tx != nil {
		return f(tx)
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	// After a commit, Rollback is a no-op that returns ErrTxClosed.
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	return f(tx)
}

// Open runs the migrations when migrate is set and returns a connection
// pool for dsn, traced with OpenTelemetry. The pool connects lazily.
func Open(ctx context.Context, dsn string, migrate bool) (*pgxpool.Pool, error) {
	if migrate {
		if err := Migrate(ctx, dsn); err != nil {
			return nil, err
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	// A pool.acquire span on every query doubles the span count for little
	// insight.
	cfg.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithDisableAcquireTracer())
	return pgxpool.NewWithConfig(ctx, cfg)
}
