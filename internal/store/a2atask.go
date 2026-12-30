package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/store/sqlc"
	"github.com/gritzapp/gritz/internal/x/pagination"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// CreateA2ATask inserts t, whose ID the caller chooses, and sets its
// CreatedAt and UpdatedAt to the stored row's.
func (s *Store) CreateA2ATask(ctx context.Context, tx pgx.Tx, t *model.A2ATask) error {
	if t.ID == uuid.Nil || t.TaskID == 0 {
		panic("store: CreateA2ATask without an ID or a gritz task")
	}
	row, err := s.q(tx).CreateA2ATask(ctx, sqlc.CreateA2ATaskParams{
		ID:              t.ID.String(),
		OrgID:           t.OrgID,
		AgentID:         t.AgentID,
		ContextID:       t.ContextID,
		TaskID:          t.TaskID,
		FirstMessage:    t.FirstMessage,
		State:           string(t.State),
		StatusMessage:   t.StatusMessage,
		StatusMessageID: pgtype.UUID{Bytes: t.StatusMessageID, Valid: t.StatusMessageID != uuid.Nil},
		WaitingRun:      pgtype.Int8{Int64: t.WaitingRun, Valid: t.WaitingRun != 0},
		StopChecks:      int16(t.StopChecks),
		CallerTaskID:    pgtype.Int8{Int64: t.CallerTaskID, Valid: t.CallerTaskID != 0},
	})
	if err != nil {
		return err
	}
	t.CreatedAt = row.CreatedAt
	t.UpdatedAt = row.UpdatedAt
	return nil
}

// GetA2ATask returns the org's a2atask by ID. It returns pgx.ErrNoRows when
// the org has no a2atask with that ID.
func (s *Store) GetA2ATask(ctx context.Context, tx pgx.Tx, id uuid.UUID, orgID int64) (*model.A2ATask, error) {
	row, err := s.q(tx).GetA2ATask(ctx, sqlc.GetA2ATaskParams{ID: id.String(), OrgID: orgID})
	if err != nil {
		return nil, err
	}
	return toModelA2ATask(row)
}

// GetA2ATaskForUpdate returns the org's a2atask by ID, locking its row. It
// returns pgx.ErrNoRows when the org has no a2atask with that ID.
func (s *Store) GetA2ATaskForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID, orgID int64) (*model.A2ATask, error) {
	if tx == nil {
		panic("store: GetA2ATaskForUpdate outside a transaction")
	}
	row, err := s.q(tx).GetA2ATaskForUpdate(ctx, sqlc.GetA2ATaskForUpdateParams{ID: id.String(), OrgID: orgID})
	if err != nil {
		return nil, err
	}
	return toModelA2ATask(row)
}

// UpdateA2ATask writes t's state, status message and whether the agent
// reported them, its wait, stop-check count and whether its caller and its
// responsible task are owed a notice, and sets its UpdatedAt to the stored row's. It returns pgx.ErrNoRows when no
// a2atask has t's ID.
func (s *Store) UpdateA2ATask(ctx context.Context, tx pgx.Tx, t *model.A2ATask) error {
	updatedAt, err := s.q(tx).UpdateA2ATask(ctx, sqlc.UpdateA2ATaskParams{
		ID:              t.ID.String(),
		State:           string(t.State),
		StatusMessage:   t.StatusMessage,
		StatusMessageID: pgtype.UUID{Bytes: t.StatusMessageID, Valid: t.StatusMessageID != uuid.Nil},
		WaitingRun:      pgtype.Int8{Int64: t.WaitingRun, Valid: t.WaitingRun != 0},
		StopChecks:      int16(t.StopChecks),
		NotifyCaller:    t.NotifyCaller,
		Reported:        t.Reported,
		NotifyTask:      t.NotifyTask,
	})
	if err != nil {
		return err
	}
	t.UpdatedAt = updatedAt
	return nil
}

// ClearA2ATaskNotifyCaller writes that the caller of the a2atask id is owed
// no notice. Unlike UpdateA2ATask it leaves updated_at: delivering a notice
// doesn't change the a2atask.
func (s *Store) ClearA2ATaskNotifyCaller(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return s.q(tx).ClearA2ATaskNotifyCaller(ctx, id.String())
}

// ClearA2ATaskNotifyTask writes that the responsible task of the a2atask id
// is owed no cancel event, leaving updated_at like ClearA2ATaskNotifyCaller.
func (s *Store) ClearA2ATaskNotifyTask(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return s.q(tx).ClearA2ATaskNotifyTask(ctx, id.String())
}

// ListOpenA2ATasksAndCallsForUpdate returns the non-terminal a2atasks taskID
// is responsible for, and those it started, by ID, locking their rows in that
// order.
func (s *Store) ListOpenA2ATasksAndCallsForUpdate(ctx context.Context, tx pgx.Tx, taskID int64) ([]*model.A2ATask, error) {
	if tx == nil {
		panic("store: ListOpenA2ATasksAndCallsForUpdate outside a transaction")
	}
	rows, err := s.q(tx).ListOpenA2ATasksAndCallsForUpdate(ctx, taskID)
	if err != nil {
		return nil, err
	}
	var tasks []*model.A2ATask
	for _, row := range rows {
		t, err := toModelA2ATask(row)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

// ListOpenA2ATasksForUpdate returns the non-terminal a2atasks taskID is
// responsible for, by ID, locking their rows in that order.
func (s *Store) ListOpenA2ATasksForUpdate(ctx context.Context, tx pgx.Tx, taskID int64) ([]*model.A2ATask, error) {
	if tx == nil {
		panic("store: ListOpenA2ATasksForUpdate outside a transaction")
	}
	rows, err := s.q(tx).ListOpenA2ATasksForUpdate(ctx, taskID)
	if err != nil {
		return nil, err
	}
	var tasks []*model.A2ATask
	for _, row := range rows {
		t, err := toModelA2ATask(row)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

// LockA2AContext takes the lock of the agent's context agentID and
// contextID among outside clients, held until tx ends. Whoever holds it
// decides which gritz task handles the context. A caller task's contexts
// have no lock of their own: its row lock orders its messages.
func (s *Store) LockA2AContext(ctx context.Context, tx pgx.Tx, agentID int64, contextID string) error {
	if tx == nil {
		panic("store: LockA2AContext outside a transaction")
	}
	return s.q(tx).LockA2AContext(ctx, sqlc.LockA2AContextParams{AgentID: agentID, ContextID: contextID})
}

// GetA2AContextTaskForUpdate returns the unarchived gritz task that handles the
// agent's context, the task of its newest a2atask, and locks its row. It
// returns pgx.ErrNoRows when there is none. A context belongs to who opened
// it: callerTaskID's own, or outside clients' for 0, and the same context ID
// from another names another context.
func (s *Store) GetA2AContextTaskForUpdate(ctx context.Context, tx pgx.Tx, agentID, callerTaskID int64, contextID string) (int64, error) {
	if tx == nil {
		panic("store: GetA2AContextTaskForUpdate outside a transaction")
	}
	return s.q(tx).GetA2AContextTaskForUpdate(ctx, sqlc.GetA2AContextTaskForUpdateParams{
		AgentID:      agentID,
		ContextID:    contextID,
		CallerTaskID: pgtype.Int8{Int64: callerTaskID, Valid: callerTaskID != 0},
	})
}

// A2ATaskEntry is an a2atask read with the version of its responsible task,
// which tells whether it is waiting (model.A2ATask.Waiting).
type A2ATaskEntry struct {
	A2ATask *model.A2ATask
	// TaskVersion is the responsible task's version.
	TaskVersion int64
}

// GetA2ATaskEntry returns the org's a2atask by ID with its responsible task's
// version. It returns pgx.ErrNoRows when the org has no a2atask with that ID.
func (s *Store) GetA2ATaskEntry(ctx context.Context, tx pgx.Tx, id uuid.UUID, orgID int64) (*A2ATaskEntry, error) {
	row, err := s.q(tx).GetA2ATaskWithTaskVersion(ctx, sqlc.GetA2ATaskWithTaskVersionParams{ID: id.String(), OrgID: orgID})
	if err != nil {
		return nil, err
	}
	t, err := toModelA2ATask(row.A2aTask)
	if err != nil {
		return nil, err
	}
	return &A2ATaskEntry{A2ATask: t, TaskVersion: row.TaskVersion}, nil
}

// a2aTaskCursor is the keyset an a2atask page token encodes. created_at is
// not unique, so id is the tiebreaker. The filters bind the token to the
// request it was minted for.
type a2aTaskCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
	TaskID    int64     `json:"t,omitempty"`
	CallerID  int64     `json:"r,omitempty"`
	RelatedID int64     `json:"e,omitempty"`
	AgentID   int64     `json:"g,omitempty"`
	ContextID string    `json:"x,omitempty"`
}

// ListA2ATasksPageParams mirrors the RPC's pagination fields and filters.
type ListA2ATasksPageParams struct {
	OrgID     int64
	PageSize  int32  // 0 means the default (50); max 100
	PageToken string // opaque token from a previous page; empty for the first page
	TaskID    int64  // only the a2atasks this task is responsible for; 0 for any
	CallerID  int64  // only the a2atasks this task started; 0 for any
	RelatedID int64  // only the a2atasks this task is responsible for or started; 0 for any
	AgentID   int64  // only the a2atasks of this agent; 0 for any
	ContextID string // only the a2atasks of this context; empty for any
}

// a2aTaskSource implements pagination.CursorSource for the a2a_tasks table,
// walking it newest first.
type a2aTaskSource struct {
	store  *Store
	tx     pgx.Tx
	params ListA2ATasksPageParams
}

func (src a2aTaskSource) Query(ctx context.Context, after *a2aTaskCursor, limit int) ([]*A2ATaskEntry, error) {
	if after != nil && (after.TaskID != src.params.TaskID || after.CallerID != src.params.CallerID || after.RelatedID != src.params.RelatedID || after.AgentID != src.params.AgentID || after.ContextID != src.params.ContextID) {
		return nil, fmt.Errorf("%w: page token does not match the filters", pagination.ErrInvalidRequest)
	}
	args := sqlc.ListA2ATasksPageParams{
		OrgID:         src.params.OrgID,
		TaskID:        src.params.TaskID,
		CallerTaskID:  src.params.CallerID,
		RelatedTaskID: src.params.RelatedID,
		AgentID:       src.params.AgentID,
		ContextID:     src.params.ContextID,
		UseCursor:     after != nil,
		// The query casts the cursor's ID whether or not it uses it.
		CursorID:  uuid.Nil.String(),
		PageLimit: int32(limit),
	}
	if after != nil {
		args.CursorCreatedAt = pgtype.Timestamptz{Time: after.CreatedAt, Valid: true}
		args.CursorID = after.ID.String()
	}
	rows, err := src.store.q(src.tx).ListA2ATasksPage(ctx, args)
	if err != nil {
		return nil, err
	}
	entries := make([]*A2ATaskEntry, len(rows))
	for i, row := range rows {
		t, err := toModelA2ATask(row.A2aTask)
		if err != nil {
			return nil, err
		}
		entries[i] = &A2ATaskEntry{A2ATask: t, TaskVersion: row.TaskVersion}
	}
	return entries, nil
}

func (src a2aTaskSource) Cursor(e *A2ATaskEntry) a2aTaskCursor {
	return a2aTaskCursor{
		CreatedAt: e.A2ATask.CreatedAt,
		ID:        e.A2ATask.ID,
		TaskID:    src.params.TaskID,
		CallerID:  src.params.CallerID,
		RelatedID: src.params.RelatedID,
		AgentID:   src.params.AgentID,
		ContextID: src.params.ContextID,
	}
}

// ListA2ATasksPage returns a keyset-paginated page of the org's a2atasks,
// newest first, with their responsible tasks' versions, plus the token for
// the next page (empty after the last). A bad PageSize, an undecodable
// PageToken, or a token minted for other filters is a wrapped
// pagination.ErrInvalidRequest.
func (s *Store) ListA2ATasksPage(ctx context.Context, tx pgx.Tx, p ListA2ATasksPageParams) (*pagination.ListPage[*A2ATaskEntry], error) {
	return pagination.List(ctx, a2aTaskSource{store: s, tx: tx, params: p}, pagination.Options{
		DefaultPageSize: 50,
		MaxPageSize:     100,
		PageSize:        int(p.PageSize),
		PageToken:       p.PageToken,
	})
}

func toModelA2ATask(row sqlc.A2aTask) (*model.A2ATask, error) {
	id, err := uuid.Parse(row.ID)
	if err != nil {
		return nil, err
	}
	t := &model.A2ATask{
		ID:            id,
		OrgID:         row.OrgID,
		AgentID:       row.AgentID,
		ContextID:     row.ContextID,
		TaskID:        row.TaskID,
		FirstMessage:  row.FirstMessage,
		State:         model.A2ATaskState(row.State),
		StatusMessage: row.StatusMessage,
		CallerTaskID:  row.CallerTaskID.Int64,
		NotifyCaller:  row.NotifyCaller,
		NotifyTask:    row.NotifyTask,
		Reported:      row.Reported,
		WaitingRun:    row.WaitingRun.Int64,
		StopChecks:    int(row.StopChecks),
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
	if row.StatusMessageID.Valid {
		t.StatusMessageID = row.StatusMessageID.Bytes
	}
	return t, nil
}
