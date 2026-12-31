package store

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/store/sqlc"
	"github.com/gritzapp/gritz/internal/x/pagination"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateTask(ctx context.Context, tx pgx.Tx, task *model.Task) error {
	now := time.Now().UTC()
	// json/v2 encodes a nil map as {}: tasks.variables holds an object even
	// when the task has none.
	variables, err := json.Marshal(task.Variables)
	if err != nil {
		return err
	}
	features, err := json.Marshal(task.Features)
	if err != nil {
		return err
	}
	row, err := s.q(tx).CreateTask(ctx, sqlc.CreateTaskParams{
		Name:         task.Name,
		Runner:       task.Runner,
		Workspace:    task.Workspace,
		Status:       int32(task.Status),
		Command:      int32(task.Command),
		Version:      task.Version,
		OrgID:        task.OrgID,
		CreatedAt:    now,
		UpdatedAt:    now,
		Archived:     task.Archived,
		AutoArchive:  task.AutoArchive.Microseconds(),
		ShellSession: task.ShellSession,
		AgentID:      task.AgentID,
		Variables:    variables,
		Features:     features,
	})
	if err != nil {
		return err
	}
	task.ID = row.ID
	task.ContextID = row.ContextID
	task.CreatedAt = now
	task.UpdatedAt = now
	return nil
}

func (s *Store) GetTask(ctx context.Context, tx pgx.Tx, id int64, orgID int64) (*model.Task, error) {
	row, err := s.q(tx).GetTask(ctx, sqlc.GetTaskParams{
		ID:    id,
		OrgID: orgID,
	})
	if err != nil {
		return nil, err
	}
	return toModelTask(row)
}

func (s *Store) GetTaskForUpdate(ctx context.Context, tx pgx.Tx, id int64, orgID int64) (*model.Task, error) {
	row, err := s.q(tx).GetTaskForUpdate(ctx, sqlc.GetTaskForUpdateParams{
		ID:    id,
		OrgID: orgID,
	})
	if err != nil {
		return nil, err
	}
	return toModelTask(row)
}

// GetTaskByContextID returns the org's task with the A2A context ID,
// archived or not, read without a lock: the context ID of a task never
// changes, so a caller that needs the row locked locks it by the returned
// task's ID and reads it again. It returns pgx.ErrNoRows when the org has no
// such task. contextID must be a UUID.
func (s *Store) GetTaskByContextID(ctx context.Context, tx pgx.Tx, orgID int64, contextID string) (*model.Task, error) {
	row, err := s.q(tx).GetTaskByContextID(ctx, sqlc.GetTaskByContextIDParams{
		ContextID: contextID,
		OrgID:     orgID,
	})
	if err != nil {
		return nil, err
	}
	return toModelTask(row)
}

func (s *Store) ListTasks(ctx context.Context, tx pgx.Tx, orgID int64) ([]*model.Task, error) {
	rows, err := s.q(tx).ListTasks(ctx, orgID)
	if err != nil {
		return nil, err
	}
	return toModelTasks(rows)
}

// HasUnarchivedTasks reports whether the org has any unarchived task.
func (s *Store) HasUnarchivedTasks(ctx context.Context, tx pgx.Tx, orgID int64) (bool, error) {
	return s.q(tx).HasUnarchivedTasks(ctx, orgID)
}

// taskCursor is the keyset a task page token encodes. created_at is not
// unique, so id is the tiebreaker. Archived and AgentID bind the token to the
// filters it was minted under so a cursor can't be silently replayed across
// filters; the omitempty tags keep the unfiltered token byte-compatible with
// tokens minted before the filters existed.
type taskCursor struct {
	CreatedAt time.Time `json:"c"`
	ID        int64     `json:"i"`
	Archived  bool      `json:"a,omitempty"`
	AgentIDs  []int64   `json:"g,omitempty"`
}

// ListTasksPageParams mirrors the RPC's pagination fields as plain values so
// the handler can pass them through untouched.
type ListTasksPageParams struct {
	OrgID     int64
	PageSize  int32   // 0 means the default (50); max 100
	PageToken string  // opaque token from a previous page; empty for the first page
	Archived  bool    // include archived tasks alongside active ones
	AgentIDs  []int64 // only tasks of these agents; empty for every agent
}

// taskSource implements pagination.CursorSource for the tasks table, walking
// it newest first.
type taskSource struct {
	store  *Store
	tx     pgx.Tx
	params ListTasksPageParams
}

func (src taskSource) Query(ctx context.Context, after *taskCursor, limit int) ([]*model.Task, error) {
	// The token binds the filters it was minted under: a cursor whose Archived
	// or AgentIDs stamp disagrees with this request is a cross-filter replay,
	// rejected as a bad request (→ CodeInvalidArgument) rather than silently
	// resumed.
	if after != nil && after.Archived != src.params.Archived {
		return nil, fmt.Errorf("%w: page token does not match archived filter", pagination.ErrInvalidRequest)
	}
	if after != nil && !slices.Equal(after.AgentIDs, src.params.AgentIDs) {
		return nil, fmt.Errorf("%w: page token does not match agent filter", pagination.ErrInvalidRequest)
	}
	args := sqlc.ListTasksPageParams{
		OrgID:     src.params.OrgID,
		Archived:  src.params.Archived,
		AgentIds:  append([]int64{}, src.params.AgentIDs...), // nil would encode as SQL NULL, which the cardinality(...) = 0 guard does not match
		UseCursor: after != nil,
		PageLimit: int32(limit), // int32 only at the sqlc boundary
	}
	if after != nil {
		args.CursorCreatedAt = after.CreatedAt
		args.CursorID = after.ID
	}
	rows, err := src.store.q(src.tx).ListTasksPage(ctx, args)
	if err != nil {
		return nil, err
	}
	return toModelTasks(rows)
}

func (src taskSource) Cursor(t *model.Task) taskCursor {
	return taskCursor{CreatedAt: t.CreatedAt, ID: t.ID, Archived: src.params.Archived, AgentIDs: src.params.AgentIDs}
}

// ListTasksPage returns a keyset-paginated page of tasks for the org, newest
// first, plus the token for the next page (empty after the last). By default
// only active tasks are returned; p.Archived includes archived tasks
// interleaved by the same created_at DESC, id DESC ordering; a non-empty
// p.AgentIDs keeps only those agents' tasks. It owns everything
// pagination-related: the cursor keyset (created_at, id), the page-size bounds,
// and the opaque token format. A bad PageSize, an undecodable PageToken, or a
// token whose filters disagree with the request surfaces as a wrapped
// pagination.ErrInvalidRequest; query failures surface as-is.
func (s *Store) ListTasksPage(ctx context.Context, tx pgx.Tx, p ListTasksPageParams) (*pagination.ListPage[*model.Task], error) {
	return pagination.List(ctx, taskSource{store: s, tx: tx, params: p}, pagination.Options{
		DefaultPageSize: 50,
		MaxPageSize:     100,
		PageSize:        int(p.PageSize),
		PageToken:       p.PageToken,
	})
}

func (s *Store) UpdateTask(ctx context.Context, tx pgx.Tx, task *model.Task) error {
	task.UpdatedAt = time.Now().UTC()
	return s.q(tx).UpdateTask(ctx, sqlc.UpdateTaskParams{
		Name:         task.Name,
		Runner:       task.Runner,
		Workspace:    task.Workspace,
		Status:       int32(task.Status),
		Command:      int32(task.Command),
		Version:      task.Version,
		UpdatedAt:    task.UpdatedAt,
		Archived:     task.Archived,
		AutoArchive:  task.AutoArchive.Microseconds(),
		ShellSession: task.ShellSession,
		ID:           task.ID,
		OrgID:        task.OrgID,
	})
}

// TaskDueForArchive identifies a task whose auto_archive deadline has
// elapsed. The version is for an optimistic concurrency check; org_id lets
// the caller follow up with GetTaskForUpdate / UpdateTask without an extra
// resolve step.
type TaskDueForArchive struct {
	ID      int64
	Version int64
	OrgID   int64
}

func (s *Store) ListTasksDueForArchive(ctx context.Context, tx pgx.Tx, limit int) ([]TaskDueForArchive, error) {
	rows, err := s.q(tx).ListTasksDueForArchive(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	out := make([]TaskDueForArchive, len(rows))
	for i, row := range rows {
		out[i] = TaskDueForArchive{ID: row.ID, Version: row.Version, OrgID: row.OrgID}
	}
	return out, nil
}

func (s *Store) DeleteTask(ctx context.Context, tx pgx.Tx, id int64, orgID int64) error {
	return s.q(tx).DeleteTask(ctx, sqlc.DeleteTaskParams{
		ID:    id,
		OrgID: orgID,
	})
}

// ClearShellSession resets shell_session to empty for the task in orgID that
// currently holds session. Called when a debug-shell rendezvous tears down so a
// later restart of that task is a normal agent run, not another shell. A no-op
// if no task holds the session.
func (s *Store) ClearShellSession(ctx context.Context, tx pgx.Tx, session string, orgID int64) error {
	return s.q(tx).ClearShellSession(ctx, sqlc.ClearShellSessionParams{
		ShellSession: session,
		OrgID:        orgID,
	})
}

func toModelTask(row sqlc.Task) (*model.Task, error) {
	var variables map[string]string
	if err := json.Unmarshal(row.Variables, &variables); err != nil {
		return nil, fmt.Errorf("decode task %d variables: %w", row.ID, err)
	}
	if len(variables) == 0 {
		variables = nil
	}
	var features []string
	if err := json.Unmarshal(row.Features, &features); err != nil {
		return nil, fmt.Errorf("decode task %d features: %w", row.ID, err)
	}
	if len(features) == 0 {
		features = nil
	}
	return &model.Task{
		ID:           row.ID,
		Name:         row.Name,
		Runner:       row.Runner,
		Workspace:    row.Workspace,
		Status:       model.TaskStatus(row.Status),
		Command:      model.TaskCommand(row.Command),
		Version:      row.Version,
		OrgID:        row.OrgID,
		Archived:     row.Archived,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
		AutoArchive:  time.Duration(row.AutoArchive) * time.Microsecond,
		ShellSession: row.ShellSession,
		AgentID:      row.AgentID,
		ContextID:    row.ContextID,
		Variables:    variables,
		Features:     features,
	}, nil
}

func toModelTasks(rows []sqlc.Task) ([]*model.Task, error) {
	tasks := make([]*model.Task, len(rows))
	for i, row := range rows {
		task, err := toModelTask(row)
		if err != nil {
			return nil, err
		}
		tasks[i] = task
	}
	return tasks, nil
}
