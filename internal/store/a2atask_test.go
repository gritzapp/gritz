package store_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestCreateA2ATask(t *testing.T) {
	t.Parallel()
	// Arrange - an a2atask with every field set.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	caller := teststore.CreateTask(t, s, org, nil)
	task := teststore.CreateTask(t, s, org, nil)
	a := &model.A2ATask{
		ID:              uuid.New(),
		OrgID:           org.OrgID,
		AgentID:         task.AgentID,
		ContextID:       "c-123",
		TaskID:          task.ID,
		CallerTaskID:    caller.ID,
		CallerAgentID:   caller.AgentID,
		FirstMessage:    "Fix the bug.",
		State:           model.A2ATaskStateWorking,
		StatusMessage:   "PR #42 is open",
		StatusMessageID: uuid.New(),
		WaitingRun:      3,
		StopChecks:      1,
	}

	// Act
	err := s.CreateA2ATask(t.Context(), nil, a)

	// Assert - it reads back as written, with the row's timestamps.
	assert.NilError(t, err)
	assert.Assert(t, !a.CreatedAt.IsZero())
	got, err := s.GetA2ATask(t.Context(), nil, a.ID, org.OrgID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, a)
}

func TestCreateA2ATask_Nulls(t *testing.T) {
	t.Parallel()
	// Arrange - a new a2atask: no wait and no status message ID.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	task := teststore.CreateTask(t, s, org, nil)
	a := &model.A2ATask{
		ID:        uuid.New(),
		OrgID:     org.OrgID,
		AgentID:   task.AgentID,
		ContextID: "c-123",
		TaskID:    task.ID,
		State:     model.A2ATaskStateWorking,
	}

	// Act
	err := s.CreateA2ATask(t.Context(), nil, a)

	// Assert - the NULLs read back as zero values.
	assert.NilError(t, err)
	got, err := s.GetA2ATask(t.Context(), nil, a.ID, org.OrgID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, a)
}

func TestGetA2ATask_OtherOrg(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	other := teststore.CreateOrg(t, s, nil)
	task := teststore.CreateTask(t, s, org, nil)
	a := &model.A2ATask{
		ID:        uuid.New(),
		OrgID:     org.OrgID,
		AgentID:   task.AgentID,
		ContextID: "c-123",
		TaskID:    task.ID,
		State:     model.A2ATaskStateWorking,
	}
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, a))

	// Act
	_, err := s.GetA2ATask(t.Context(), nil, a.ID, other.OrgID)

	// Assert
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestGetA2ATaskForUpdate(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	agent := teststore.CreateAgent(t, s, org, nil)
	task := teststore.CreateTask(t, s, org, nil)
	a := &model.A2ATask{
		ID:        uuid.New(),
		OrgID:     org.OrgID,
		AgentID:   agent.ID,
		TaskID:    task.ID,
		ContextID: "c-123",
		State:     model.A2ATaskStateWorking,
	}
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, a))

	err := s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		// Act
		got, err := s.GetA2ATaskForUpdate(t.Context(), tx, a.ID, org.OrgID)

		// Assert - it returns the a2atask and holds its row lock against a
		// second transaction.
		assert.NilError(t, err)
		assert.DeepEqual(t, got, a)
		assert.Assert(t, rowLocked(t, s, "a2a_tasks", a.ID.String()))
		return nil
	})
	assert.NilError(t, err)
}

func TestGetA2ATaskForUpdate_OtherOrg(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	other := teststore.CreateOrg(t, s, nil)
	agent := teststore.CreateAgent(t, s, org, nil)
	task := teststore.CreateTask(t, s, org, nil)
	a := &model.A2ATask{
		ID:        uuid.New(),
		OrgID:     org.OrgID,
		AgentID:   agent.ID,
		TaskID:    task.ID,
		ContextID: "c-123",
		State:     model.A2ATaskStateWorking,
	}
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, a))

	err := s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		// Act
		_, err := s.GetA2ATaskForUpdate(t.Context(), tx, a.ID, other.OrgID)

		// Assert
		assert.ErrorIs(t, err, pgx.ErrNoRows)
		return nil
	})
	assert.NilError(t, err)
}

func TestUpdateA2ATask(t *testing.T) {
	t.Parallel()
	// Arrange - a waiting a2atask of one task.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	task := teststore.CreateTask(t, s, org, nil)
	a := &model.A2ATask{
		ID:              uuid.New(),
		OrgID:           org.OrgID,
		AgentID:         task.AgentID,
		ContextID:       "c-123",
		TaskID:          task.ID,
		FirstMessage:    "Fix the bug.",
		State:           model.A2ATaskStateWorking,
		StatusMessage:   "PR #42 is open",
		StatusMessageID: uuid.New(),
		WaitingRun:      3,
		StopChecks:      1,
	}
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, a))
	createdAt := a.CreatedAt
	a.SetState(model.A2ATaskStateInputRequired, "Which branch?")

	// Act
	err := s.UpdateA2ATask(t.Context(), nil, a)

	// Assert - the state and message are written, the wait is NULL again,
	// the first message stays, and only updated_at moves.
	assert.NilError(t, err)
	assert.Assert(t, a.UpdatedAt.After(createdAt))
	got, err := s.GetA2ATask(t.Context(), nil, a.ID, org.OrgID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, a)
	assert.Equal(t, got.CreatedAt, createdAt)
}

func TestUpdateA2ATask_ClearsStatusMessage(t *testing.T) {
	t.Parallel()
	// Arrange - an input-required a2atask that a client message resumes.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	task := teststore.CreateTask(t, s, org, nil)
	a := &model.A2ATask{
		ID:              uuid.New(),
		OrgID:           org.OrgID,
		AgentID:         task.AgentID,
		ContextID:       "c-123",
		TaskID:          task.ID,
		State:           model.A2ATaskStateInputRequired,
		StatusMessage:   "Which branch?",
		StatusMessageID: uuid.New(),
		StopChecks:      2,
	}
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, a))
	a.Resume()

	// Act
	err := s.UpdateA2ATask(t.Context(), nil, a)

	// Assert - the status message ID is NULL again.
	assert.NilError(t, err)
	got, err := s.GetA2ATask(t.Context(), nil, a.ID, org.OrgID)
	assert.NilError(t, err)
	assert.DeepEqual(t, got, &model.A2ATask{
		ID:        a.ID,
		OrgID:     org.OrgID,
		AgentID:   task.AgentID,
		ContextID: "c-123",
		TaskID:    task.ID,
		State:     model.A2ATaskStateWorking,
	}, cmpopts.IgnoreFields(model.A2ATask{}, "CreatedAt", "UpdatedAt"))
}

func TestUpdateA2ATask_Missing(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	a := &model.A2ATask{ID: uuid.New(), State: model.A2ATaskStateWorking}

	// Act
	err := s.UpdateA2ATask(t.Context(), nil, a)

	// Assert
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestListOpenA2ATasksForUpdate(t *testing.T) {
	t.Parallel()
	// Arrange - a2atasks of the task in every state, and one of another task
	// in the same context.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	task := teststore.CreateTask(t, s, org, nil)
	other := teststore.CreateTask(t, s, org, &teststore.TaskOptions{AgentID: task.AgentID})
	var open []*model.A2ATask
	for _, tt := range []struct {
		taskID int64
		state  model.A2ATaskState
	}{
		{task.ID, model.A2ATaskStateWorking},
		{task.ID, model.A2ATaskStateInputRequired},
		{task.ID, model.A2ATaskStateWorking},
		{task.ID, model.A2ATaskStateCompleted},
		{task.ID, model.A2ATaskStateFailed},
		{task.ID, model.A2ATaskStateCanceled},
		{task.ID, model.A2ATaskStateRejected},
		{other.ID, model.A2ATaskStateWorking},
	} {
		a := &model.A2ATask{
			ID:        uuid.New(),
			OrgID:     org.OrgID,
			AgentID:   task.AgentID,
			ContextID: "c-123",
			TaskID:    tt.taskID,
			State:     tt.state,
		}
		assert.NilError(t, s.CreateA2ATask(t.Context(), nil, a))
		if tt.taskID == task.ID && !tt.state.IsTerminal() {
			open = append(open, a)
		}
	}
	slices.SortFunc(open, func(a, b *model.A2ATask) int { return bytes.Compare(a.ID[:], b.ID[:]) })

	err := s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		// Act
		got, err := s.ListOpenA2ATasksForUpdate(t.Context(), tx, task.ID)

		// Assert - the task's working and input-required a2atasks, by ID,
		// each locked.
		assert.NilError(t, err)
		assert.DeepEqual(t, got, open)
		for _, a := range open {
			assert.Assert(t, rowLocked(t, s, "a2a_tasks", a.ID.String()))
		}
		return nil
	})
	assert.NilError(t, err)
}

func TestListOpenA2ATasksAndCallsForUpdate(t *testing.T) {
	t.Parallel()
	// Arrange - a2atasks the task is responsible for and a2atasks it
	// started, open and ended, and one between two other tasks.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	task := teststore.CreateTask(t, s, org, nil)
	other := teststore.CreateTask(t, s, org, &teststore.TaskOptions{AgentID: task.AgentID})
	third := teststore.CreateTask(t, s, org, &teststore.TaskOptions{AgentID: task.AgentID})
	var open []*model.A2ATask
	for _, tt := range []struct {
		taskID, callerTaskID int64
		state                model.A2ATaskState
	}{
		{task.ID, 0, model.A2ATaskStateWorking},
		{task.ID, other.ID, model.A2ATaskStateInputRequired},
		{task.ID, other.ID, model.A2ATaskStateCompleted},
		{other.ID, task.ID, model.A2ATaskStateWorking},
		{other.ID, task.ID, model.A2ATaskStateInputRequired},
		{other.ID, task.ID, model.A2ATaskStateCanceled},
		{other.ID, task.ID, model.A2ATaskStateFailed},
		{other.ID, 0, model.A2ATaskStateWorking},
		{third.ID, other.ID, model.A2ATaskStateWorking},
	} {
		a := &model.A2ATask{
			ID:           uuid.New(),
			OrgID:        org.OrgID,
			AgentID:      task.AgentID,
			ContextID:    "c-123",
			TaskID:       tt.taskID,
			CallerTaskID: tt.callerTaskID,
			State:        tt.state,
		}
		assert.NilError(t, s.CreateA2ATask(t.Context(), nil, a))
		if (tt.taskID == task.ID || tt.callerTaskID == task.ID) && !tt.state.IsTerminal() {
			open = append(open, a)
		}
	}
	slices.SortFunc(open, func(a, b *model.A2ATask) int { return bytes.Compare(a.ID[:], b.ID[:]) })

	err := s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		// Act
		got, err := s.ListOpenA2ATasksAndCallsForUpdate(t.Context(), tx, task.ID)

		// Assert - the open a2atasks the task is responsible for and those
		// it started, by ID, each locked.
		assert.NilError(t, err)
		assert.DeepEqual(t, got, open)
		for _, a := range open {
			assert.Assert(t, rowLocked(t, s, "a2a_tasks", a.ID.String()))
		}
		return nil
	})
	assert.NilError(t, err)
}

func TestListOpenA2ATasksForUpdate_None(t *testing.T) {
	t.Parallel()
	// Arrange
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	task := teststore.CreateTask(t, s, org, nil)

	err := s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		// Act
		got, err := s.ListOpenA2ATasksForUpdate(t.Context(), tx, task.ID)

		// Assert
		assert.NilError(t, err)
		assert.Assert(t, cmp.Len(got, 0))
		return nil
	})
	assert.NilError(t, err)
}

func TestGetA2AContextTaskForUpdate(t *testing.T) {
	t.Parallel()
	// Arrange - the agent's context c-1 had an outside client's a2atask on
	// a task since archived, then one on a second task; another agent's
	// task has an a2atask in a context of the same ID; and a caller task
	// opened a context of the same ID with the first agent, on a third task.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	archived := teststore.CreateTask(t, s, org, nil)
	current := teststore.CreateTask(t, s, org, &teststore.TaskOptions{AgentID: archived.AgentID})
	other := teststore.CreateTask(t, s, org, nil)
	for _, task := range []*model.Task{archived, current, other} {
		assert.NilError(t, s.CreateA2ATask(t.Context(), nil, &model.A2ATask{
			ID:        uuid.New(),
			OrgID:     org.OrgID,
			AgentID:   task.AgentID,
			ContextID: "c-1",
			TaskID:    task.ID,
			State:     model.A2ATaskStateCompleted,
		}))
	}
	caller := teststore.CreateTask(t, s, org, nil)
	called := teststore.CreateTask(t, s, org, &teststore.TaskOptions{AgentID: archived.AgentID})
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, &model.A2ATask{
		ID:           uuid.New(),
		OrgID:        org.OrgID,
		AgentID:      called.AgentID,
		ContextID:    "c-1",
		TaskID:       called.ID,
		CallerTaskID: caller.ID,
		State:        model.A2ATaskStateCompleted,
	}))
	archived.Archived = true
	assert.NilError(t, s.UpdateTask(t.Context(), nil, archived))
	tests := []struct {
		name      string
		agentID   int64
		callerID  int64
		contextID string
		want      int64
	}{
		{"the unarchived task", archived.AgentID, 0, "c-1", current.ID},
		{"another agent's", other.AgentID, 0, "c-1", other.ID},
		{"another context", archived.AgentID, 0, "c-2", 0},
		{"a caller's own", archived.AgentID, caller.ID, "c-1", called.ID},
		{"another caller's", archived.AgentID, called.ID, "c-1", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
				// Act
				got, err := s.GetA2AContextTaskForUpdate(t.Context(), tx, tt.agentID, tt.callerID, tt.contextID)

				// Assert - the task, locked; none for a context with no
				// unarchived task.
				if tt.want == 0 {
					assert.ErrorIs(t, err, pgx.ErrNoRows)
					return nil
				}
				assert.NilError(t, err)
				assert.Equal(t, got, tt.want)
				assert.Assert(t, rowLocked(t, s, "tasks", got))
				return nil
			})
			assert.NilError(t, err)
		})
	}
}

func TestDeleteTask_A2ATask(t *testing.T) {
	t.Parallel()
	// Arrange - a task responsible for a terminal a2atask.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	task := teststore.CreateTask(t, s, org, nil)
	a := &model.A2ATask{
		ID:        uuid.New(),
		OrgID:     org.OrgID,
		AgentID:   task.AgentID,
		ContextID: "c-123",
		TaskID:    task.ID,
		State:     model.A2ATaskStateCompleted,
	}
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, a))

	// Act
	err := s.DeleteTask(t.Context(), nil, task.ID, org.OrgID)

	// Assert - the foreign key refuses, and the task stays.
	var pgErr *pgconn.PgError
	assert.Assert(t, errors.As(err, &pgErr), "err: %v", err)
	assert.Equal(t, pgErr.ConstraintName, "a2a_tasks_task_id_fkey")
	_, err = s.GetTask(t.Context(), nil, task.ID, org.OrgID)
	assert.NilError(t, err)
}

func TestDestroyOrg_A2ATasks(t *testing.T) {
	t.Parallel()
	// Arrange - an org with an a2atask on one of its tasks, started by
	// another.
	s := teststore.New(t)
	org := teststore.CreateOrg(t, s, nil)
	caller := teststore.CreateTask(t, s, org, nil)
	task := teststore.CreateTask(t, s, org, nil)
	a := &model.A2ATask{
		ID:           uuid.New(),
		OrgID:        org.OrgID,
		AgentID:      task.AgentID,
		ContextID:    "c-123",
		TaskID:       task.ID,
		CallerTaskID: caller.ID,
		State:        model.A2ATaskStateWorking,
	}
	assert.NilError(t, s.CreateA2ATask(t.Context(), nil, a))

	// Act
	err := s.DestroyOrg(t.Context(), nil, org.OrgID)

	// Assert - the org's a2atasks go with it, in the same statement as its
	// tasks and agents.
	assert.NilError(t, err)
	_, err = s.GetA2ATask(t.Context(), nil, a.ID, org.OrgID)
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

// rowLocked reports whether another transaction holds the lock of table's
// row id, by trying to take it from a transaction of its own without waiting.
func rowLocked(t *testing.T, s *store.Store, table string, id any) bool {
	t.Helper()
	var pgErr *pgconn.PgError
	err := s.WithTx(t.Context(), nil, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), "SELECT 1 FROM "+table+" WHERE id = $1 FOR UPDATE NOWAIT", id)
		return err
	})
	if err == nil {
		return false
	}
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
		t.Fatalf("lock check: %v", err)
	}
	return true
}
