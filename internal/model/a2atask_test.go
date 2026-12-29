package model_test

import (
	"testing"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/google/uuid"
	"github.com/gritzapp/gritz/internal/model"
	"gotest.tools/v3/assert"
)

func TestA2ATaskStateIsTerminal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		state model.A2ATaskState
		want  bool
	}{
		{model.A2ATaskStateWorking, false},
		{model.A2ATaskStateInputRequired, false},
		{model.A2ATaskStateCompleted, true},
		{model.A2ATaskStateFailed, true},
		{model.A2ATaskStateCanceled, true},
		{model.A2ATaskStateRejected, true},
	}
	for _, tt := range tests {
		t.Run(string(tt.state), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.state.IsTerminal(), tt.want)
		})
	}
}

func TestA2ATaskContextURL(t *testing.T) {
	t.Parallel()
	// Arrange
	a := &model.A2ATask{ContextID: "c-123"}

	// Act
	url := a.ContextURL()

	// Assert
	assert.Equal(t, url, "urn:gritz:a2a:context:c-123")
}

func TestA2ATaskSetState(t *testing.T) {
	t.Parallel()
	// Arrange - a working a2atask waiting for run 3, checked once.
	oldMessageID := uuid.New()
	a := &model.A2ATask{
		TaskID:          7,
		State:           model.A2ATaskStateWorking,
		StatusMessage:   "PR #42 is open",
		StatusMessageID: oldMessageID,
		WaitingRun:      3,
		StopChecks:      1,
	}

	// Act
	a.SetState(model.A2ATaskStateInputRequired, "Which branch?")

	// Assert - the wait and the count are cleared, and the message is new.
	assert.DeepEqual(t, a, &model.A2ATask{
		TaskID:        7,
		State:         model.A2ATaskStateInputRequired,
		StatusMessage: "Which branch?",
	}, cmpopts.IgnoreFields(model.A2ATask{}, "StatusMessageID"))
	assert.Assert(t, a.StatusMessageID != uuid.Nil)
	assert.Assert(t, a.StatusMessageID != oldMessageID)
}

func TestA2ATaskWait(t *testing.T) {
	t.Parallel()
	// Arrange - an input-required a2atask, checked once.
	a := &model.A2ATask{
		TaskID:          7,
		State:           model.A2ATaskStateInputRequired,
		StatusMessage:   "Which branch?",
		StatusMessageID: uuid.New(),
		StopChecks:      1,
	}

	// Act
	a.Wait(4, "PR #42 is open, waiting for it to merge")

	// Assert - it is working, marked for run 4, with the reason as a new
	// message and the count reset.
	assert.DeepEqual(t, a, &model.A2ATask{
		TaskID:        7,
		State:         model.A2ATaskStateWorking,
		StatusMessage: "PR #42 is open, waiting for it to merge",
		WaitingRun:    4,
	}, cmpopts.IgnoreFields(model.A2ATask{}, "StatusMessageID"))
	assert.Assert(t, a.StatusMessageID != uuid.Nil)
}

func TestA2ATaskResume(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		task *model.A2ATask
	}{
		{"input required", &model.A2ATask{
			TaskID:          7,
			State:           model.A2ATaskStateInputRequired,
			StatusMessage:   "Which branch?",
			StatusMessageID: uuid.New(),
			StopChecks:      1,
		}},
		{"waiting", &model.A2ATask{
			TaskID:          7,
			State:           model.A2ATaskStateWorking,
			StatusMessage:   "PR #42 is open",
			StatusMessageID: uuid.New(),
			WaitingRun:      3,
			StopChecks:      2,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Act
			tt.task.Resume()

			// Assert - working, with no message, wait or count.
			assert.DeepEqual(t, tt.task, &model.A2ATask{
				TaskID: 7,
				State:  model.A2ATaskStateWorking,
			})
		})
	}
}

func TestA2ATaskSetTask(t *testing.T) {
	t.Parallel()
	// Arrange - a2atask waiting for run 3 of task 7.
	a := &model.A2ATask{
		TaskID:        7,
		State:         model.A2ATaskStateWorking,
		StatusMessage: "PR #42 is open",
		WaitingRun:    3,
		StopChecks:    1,
	}

	// Act - task 7 stays responsible.
	a.SetTask(7)

	// Assert - the wait still counts.
	assert.DeepEqual(t, a, &model.A2ATask{
		TaskID:        7,
		State:         model.A2ATaskStateWorking,
		StatusMessage: "PR #42 is open",
		WaitingRun:    3,
		StopChecks:    1,
	})
}

func TestA2ATaskSetTask_Change(t *testing.T) {
	t.Parallel()
	// Arrange - a2atask waiting for run 3 of task 7.
	a := &model.A2ATask{
		TaskID:        7,
		State:         model.A2ATaskStateWorking,
		StatusMessage: "PR #42 is open",
		WaitingRun:    3,
		StopChecks:    1,
	}

	// Act - task 8 takes it over.
	a.SetTask(8)

	// Assert - task 7's wait is cleared; the message and count stay.
	assert.DeepEqual(t, a, &model.A2ATask{
		TaskID:        8,
		State:         model.A2ATaskStateWorking,
		StatusMessage: "PR #42 is open",
		StopChecks:    1,
	})
}

func TestA2ATaskUnreported(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		task model.A2ATask
		run  int64
		want bool
	}{
		{"working, no wait", model.A2ATask{State: model.A2ATaskStateWorking}, 3, true},
		{"waiting in the run", model.A2ATask{State: model.A2ATaskStateWorking, WaitingRun: 3}, 3, false},
		{"waiting in an earlier run", model.A2ATask{State: model.A2ATaskStateWorking, WaitingRun: 2}, 3, true},
		{"input required", model.A2ATask{State: model.A2ATaskStateInputRequired}, 3, false},
		{"completed", model.A2ATask{State: model.A2ATaskStateCompleted}, 3, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.task.Unreported(tt.run), tt.want)
		})
	}
}
