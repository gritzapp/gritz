package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"

	"github.com/amacneil/dbmate/v2/pkg/dbmate"
	_ "github.com/amacneil/dbmate/v2/pkg/driver/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// RiverSchema is the Postgres schema holding River's tables. They stay out of
// public so that dumping public (schema.sql, and with it sqlc) leaves them
// out.
const RiverSchema = "river"

// migrateLockKey is the advisory lock that serializes Migrate across
// replicas starting at once. Neither dbmate nor River's migrator locks: two
// concurrent runs would both apply the first pending migration and one would
// fail.
const migrateLockKey int64 = 0x6772_6974_7a6d_6967 // "gritzmig"

// Migrate applies gritz's dbmate migrations, then River's migration line
// main up to the latest version the linked River knows, in RiverSchema.
// Concurrent calls run one after the other; a call with nothing left to
// apply changes nothing.
func Migrate(ctx context.Context, databaseURL string) error {
	u, err := url.Parse(databaseURL)
	if err != nil {
		// The parse error quotes the URL (or a fragment of it), which may
		// include the password.
		return errors.New("invalid database URL")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// A session-level lock, held on one connection while dbmate and River
	// run on others. Closing the pool ends the session and releases it, as
	// does the process dying.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrateLockKey); err != nil {
		return fmt.Errorf("lock migrations: %w", err)
	}

	db := dbmate.New(u)
	db.FS = migrations
	db.MigrationsDir = []string{"sql/migrations"}
	db.AutoDumpSchema = false
	if err := db.Migrate(); err != nil {
		return err
	}

	if _, err := pool.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+RiverSchema); err != nil {
		return fmt.Errorf("create river schema: %w", err)
	}
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{
		Line:   "main",
		Schema: RiverSchema,
		Logger: slog.Default(),
	})
	if err != nil {
		return err
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("river migrations: %w", err)
	}
	return nil
}
