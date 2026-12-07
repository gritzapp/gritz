package store_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"gotest.tools/v3/assert"

	"github.com/gritzapp/gritz/internal/store"
)

// freshDatabase creates an empty database next to the test database and
// returns its URL. The database is dropped on cleanup.
func freshDatabase(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	conn, err := pgx.Connect(t.Context(), dsn)
	assert.NilError(t, err)
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	name := fmt.Sprintf("gritz_migrate_%d", time.Now().UnixNano())
	_, err = conn.Exec(t.Context(), "CREATE DATABASE "+name)
	assert.NilError(t, err)
	t.Cleanup(func() {
		_, err := conn.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		assert.NilError(t, err)
	})
	u, err := url.Parse(dsn)
	assert.NilError(t, err)
	u.Path = "/" + name
	return u.String()
}

func TestMigrate_Concurrent(t *testing.T) {
	t.Parallel()
	// Arrange
	dsn := freshDatabase(t)

	// Act - two replicas start at once, then one restarts
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { errs[i] = store.Migrate(t.Context(), dsn) })
	}
	wg.Wait()
	for _, err := range errs {
		assert.NilError(t, err)
	}
	assert.NilError(t, store.Migrate(t.Context(), dsn))

	// Assert - one river_migration row per version River knows, all in the
	// river schema, and none of River's tables in public
	conn, err := pgx.Connect(t.Context(), dsn)
	assert.NilError(t, err)
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	migrator, err := rivermigrate.New(riverpgxv5.New(nil), nil)
	assert.NilError(t, err)
	var want []int
	for _, m := range migrator.AllVersions() {
		want = append(want, m.Version)
	}
	rows, err := conn.Query(t.Context(), "SELECT version FROM river.river_migration WHERE line = 'main' ORDER BY version")
	assert.NilError(t, err)
	got, err := pgx.CollectRows(rows, pgx.RowTo[int])
	assert.NilError(t, err)
	assert.DeepEqual(t, got, want)

	var inPublic int
	err = conn.QueryRow(t.Context(), `SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename LIKE 'river\_%'`).Scan(&inPublic)
	assert.NilError(t, err)
	assert.Equal(t, inPublic, 0)
}
