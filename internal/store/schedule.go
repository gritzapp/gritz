package store

import (
	"context"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/store/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// DisableSchedules disables all of the org's schedules.
func (s *Store) DisableSchedules(ctx context.Context, tx pgx.Tx, orgID int64) error {
	return s.q(tx).DisableSchedules(ctx, orgID)
}

// ClaimDueSchedules locks and returns up to limit due, enabled schedules,
// skipping rows another server instance already holds (FOR UPDATE SKIP LOCKED).
// The locks are held until tx commits, so a caller must pass a real transaction:
// two schedulers ticking at once partition the due set instead of both firing the
// same schedule.
func (s *Store) ClaimDueSchedules(ctx context.Context, tx pgx.Tx, limit int) ([]*model.Schedule, error) {
	rows, err := s.q(tx).ClaimDueSchedules(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	return toModelSchedules(rows), nil
}

// GetSchedule returns the org's schedule id, or pgx.ErrNoRows.
func (s *Store) GetSchedule(ctx context.Context, tx pgx.Tx, orgID, id int64) (*model.Schedule, error) {
	row, err := s.q(tx).GetSchedule(ctx, sqlc.GetScheduleParams{ID: id, OrgID: orgID})
	if err != nil {
		return nil, err
	}
	return toModelSchedule(row), nil
}

// ScheduleAdvance carries the bookkeeping a fire writes back to a schedule: the
// recomputed next occurrence and the instant it just fired. Grouping the two
// *time.Time in named fields keeps callers from transposing them.
type ScheduleAdvance struct {
	NextRunAt *time.Time
	LastRunAt *time.Time
}

// AdvanceSchedule records a fire: it sets next_run_at to the next occurrence
// and last_run_at to the fire, and clears last_task_id until the fire's event
// is routed (see SetScheduleLastTask). A nil NextRunAt disables the schedule.
// Called in the transaction that enqueues the fire's event, so the advance and
// the event commit together (exactly-once).
func (s *Store) AdvanceSchedule(ctx context.Context, tx pgx.Tx, id int64, orgID int64, adv ScheduleAdvance) error {
	return s.q(tx).AdvanceSchedule(ctx, sqlc.AdvanceScheduleParams{
		Enabled:   adv.NextRunAt != nil,
		NextRunAt: nullTime(adv.NextRunAt),
		LastRunAt: nullTime(adv.LastRunAt),
		ID:        id,
		OrgID:     orgID,
	})
}

// SetScheduleLastTask records taskID as the task of the schedule's fire at
// firedAt. It writes nothing when the schedule has fired again since, so an
// occurrence routed late doesn't overwrite a later one's.
func (s *Store) SetScheduleLastTask(ctx context.Context, tx pgx.Tx, orgID, id int64, firedAt time.Time, taskID int64) error {
	return s.q(tx).SetScheduleLastTask(ctx, sqlc.SetScheduleLastTaskParams{
		LastTaskID: nullInt64(&taskID),
		ID:         id,
		OrgID:      orgID,
		LastRunAt:  nullTime(&firedAt),
	})
}

func toModelSchedule(row sqlc.Schedule) *model.Schedule {
	return &model.Schedule{
		ID:         row.ID,
		OrgID:      row.OrgID,
		Name:       row.Name,
		AgentID:    row.AgentID,
		CronExpr:   row.CronExpr,
		Timezone:   row.Timezone,
		Enabled:    row.Enabled,
		NextRunAt:  timePtr(row.NextRunAt),
		LastRunAt:  timePtr(row.LastRunAt),
		LastTaskID: int64Ptr(row.LastTaskID),
	}
}

func toModelSchedules(rows []sqlc.Schedule) []*model.Schedule {
	schedules := make([]*model.Schedule, len(rows))
	for i, row := range rows {
		schedules[i] = toModelSchedule(row)
	}
	return schedules
}

// nullTime maps an optional UTC instant to a nullable timestamp column.
func nullTime(t *time.Time) pgtype.Timestamp {
	if t == nil {
		return pgtype.Timestamp{}
	}
	return pgtype.Timestamp{Time: *t, Valid: true}
}

// timePtr maps a nullable timestamp column back to an optional instant.
func timePtr(t pgtype.Timestamp) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

// nullInt64 maps an optional id to a nullable bigint column.
func nullInt64(v *int64) pgtype.Int8 {
	if v == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *v, Valid: true}
}

// nullInt32 maps an optional value to a nullable integer column.
func nullInt32(v *int32) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *v, Valid: true}
}

// int32Ptr maps a nullable integer column back to an optional value.
func int32Ptr(v pgtype.Int4) *int32 {
	if !v.Valid {
		return nil
	}
	return &v.Int32
}

// int64Ptr maps a nullable bigint column back to an optional id.
func int64Ptr(v pgtype.Int8) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}
