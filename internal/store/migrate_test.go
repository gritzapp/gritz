package store_test

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/gritzapp/gritz/internal/store/teststore"
	"github.com/jackc/pgx/v5"
	"gotest.tools/v3/assert"
)

// storedEvent is the part of an events row a data migration rewrites.
type storedEvent struct {
	Type    string
	Wake    bool
	Payload map[string]any
}

// readEvents returns the rows of events in id order, with their payloads
// decoded.
func readEvents(t *testing.T, tx pgx.Tx) []storedEvent {
	t.Helper()
	rows, err := tx.Query(t.Context(), `SELECT type, wake, payload FROM events ORDER BY id`)
	assert.NilError(t, err)
	var events []storedEvent
	for rows.Next() {
		var e storedEvent
		var payload []byte
		assert.NilError(t, rows.Scan(&e.Type, &e.Wake, &payload))
		assert.NilError(t, json.Unmarshal(payload, &e.Payload))
		events = append(events, e)
	}
	assert.NilError(t, rows.Err())
	return events
}

func TestMigrateInstructionsAndReportsToMessages(t *testing.T) {
	t.Parallel()
	// Arrange - split the migration into its up and down halves, and shadow
	// events with a temporary table, so the migration only sees the seeded
	// rows and the transaction's rollback drops them.
	data, err := os.ReadFile("sql/migrations/20261212000001_events_instructions_reports_to_messages.sql")
	assert.NilError(t, err)
	up, down, ok := strings.Cut(string(data), "-- migrate:down")
	assert.Assert(t, ok)
	s := teststore.New(t)
	errRollback := errors.New("rollback")
	err = s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `
			CREATE TEMP TABLE events (LIKE public.events INCLUDING DEFAULTS) ON COMMIT DROP;
			INSERT INTO events (id, org_id, task_id, type, wake, payload) VALUES
				(1, 1, 1, 'instruction', true, '{"text": "go", "url": "https://example.com/1"}'),
				(2, 1, 1, 'report', false, '{"content": "done"}'),
				(3, 1, 1, 'lifecycle', false, '{"kind": 2, "actor": {"kind": "user", "name": "alice"}, "fields": ["name", "instructions"]}'),
				(4, 1, 1, 'lifecycle', false, '{"kind": 2, "actor": {"kind": "user", "name": "alice"}, "fields": ["name"]}'),
				(5, 1, 1, 'external', true, '{"description": "pushed", "url": "https://example.com/2", "data": ""}');
		`)
		assert.NilError(t, err)
		old := readEvents(t, tx)
		unchanged := old[3:]

		// Act - migrate up.
		_, err = tx.Exec(t.Context(), up)
		assert.NilError(t, err)

		// Assert - the instruction is a message with an unspecified actor and
		// no URL, the report a message from the task, and the changed fields
		// read messages. wake is untouched.
		assert.DeepEqual(t, readEvents(t, tx), append([]storedEvent{
			{Type: "message", Wake: true, Payload: map[string]any{"text": "go", "actor": map[string]any{"kind": ""}}},
			{Type: "message", Payload: map[string]any{"text": "done", "actor": map[string]any{"kind": "task"}}},
			{Type: "lifecycle", Payload: map[string]any{
				"kind":   float64(2),
				"actor":  map[string]any{"kind": "user", "name": "alice"},
				"fields": []any{"name", "messages"},
			}},
		}, unchanged...))

		// Act - migrate down.
		_, err = tx.Exec(t.Context(), down)
		assert.NilError(t, err)

		// Assert - back to the old rows, but for the instruction's URL.
		assert.DeepEqual(t, readEvents(t, tx), append([]storedEvent{
			{Type: "instruction", Wake: true, Payload: map[string]any{"text": "go"}},
			old[1],
			old[2],
		}, unchanged...))
		return errRollback
	})
	assert.ErrorIs(t, err, errRollback)
}
