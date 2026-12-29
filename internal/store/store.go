package store

import (
	"context"
	"embed"

	"github.com/exaring/otelpgx"
	"github.com/gritzapp/gritz/internal/store/sqlc"
	"github.com/gritzapp/gritz/internal/x/otelx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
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

// Params are OpenPool's dependencies.
type Params struct {
	fx.In

	// Context bounds the migrations and the pool's setup.
	Context context.Context
	// Lifecycle closes the pool on stop.
	Lifecycle fx.Lifecycle
	Config    Config
	// Telemetry is taken so that OpenTelemetry is set up before, and shut down
	// after, the pool: the pool's tracer is otelpgx.
	Telemetry *otelx.Provider
}

// Config is the database's settings.
type Config struct {
	// DSN is the PostgreSQL connection string.
	DSN string
}

// OpenPool migrates the database and returns a pool on it, as Open does, and
// appends the pool's Close to the Lifecycle.
func OpenPool(params Params) (*pgxpool.Pool, error) {
	db, err := Open(params.Context, params.Config.DSN, true)
	if err != nil {
		return nil, err
	}
	params.Lifecycle.Append(fx.StopHook(db.Close))
	return db, nil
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
