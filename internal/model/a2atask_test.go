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

// TestA2ATaskNotifyTask asserts a cancel, by anyone, leaves the responsible
// task owed the cancel event, and no other state does.
func TestA2ATaskNotifyTask(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(t *model.A2ATask)
		want   bool
	}{
		{"canceled by someone else", func(t *model.A2ATask) { t.SetState(model.A2ATaskStateCanceled, "") }, true},
		{"canceled by the caller", func(t *model.A2ATask) { t.CancelByCaller() }, true},
		{"completed", func(t *model.A2ATask) { t.SetState(model.A2ATaskStateCompleted, "Done.") }, false},
		{"failed", func(t *model.A2ATask) { t.SetState(model.A2ATaskStateFailed, "Gone.") }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			a2atask := &model.A2ATask{State: model.A2ATaskStateWorking, CallerTaskID: 7}

			// Act
			tt.change(a2atask)

			// Assert
			assert.Equal(t, a2atask.NotifyTask, tt.want)
		})
	}
}

// TestA2ATaskNotifyCaller asserts which changes leave a caller task owed a
// notice: every state anyone but the caller sets, until a message from the
// caller or a wait makes it moot, and none without a caller.
func TestA2ATaskNotifyCaller(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		caller int64
		change func(t *model.A2ATask)
		want   bool
	}{
		{"input required", 7, func(t *model.A2ATask) { t.SetState(model.A2ATaskStateInputRequired, "Which?") }, true},
		{"completed", 7, func(t *model.A2ATask) { t.SetState(model.A2ATaskStateCompleted, "Done.") }, true},
		{"canceled by someone else", 7, func(t *model.A2ATask) { t.SetState(model.A2ATaskStateCanceled, "") }, true},
		{"canceled by the caller", 7, func(t *model.A2ATask) { t.CancelByCaller() }, false},
		{"answered before the notice", 7, func(t *model.A2ATask) {
			t.SetState(model.A2ATaskStateInputRequired, "Which?")
			t.Resume()
		}, false},
		{"waiting after a question", 7, func(t *model.A2ATask) {
			t.SetState(model.A2ATaskStateInputRequired, "Which?")
			t.Wait(3, "Never mind, waiting for CI.")
		}, false},
		{"notified", 7, func(t *model.A2ATask) {
			t.SetState(model.A2ATaskStateCompleted, "Done.")
			t.CallerNotified()
		}, false},
		{"no caller", 0, func(t *model.A2ATask) { t.SetState(model.A2ATaskStateCompleted, "Done.") }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Arrange
			a2atask := &model.A2ATask{State: model.A2ATaskStateWorking, CallerTaskID: tt.caller}

			// Act
			tt.change(a2atask)

			// Assert
			assert.Equal(t, a2atask.NotifyCaller, tt.want)
		})
	}
}

func TestA2ATaskReport(t *testing.T) {
	t.Parallel()
	// Arrange - a working a2atask of a caller.
	a := &model.A2ATask{TaskID: 7, CallerTaskID: 5, State: model.A2ATaskStateWorking}

	// Act - the agent asks a question, and the server then fails the
	// a2atask.
	a.Report(model.A2ATaskStateInputRequired, "Which branch?")
	reported := *a
	a.SetState(model.A2ATaskStateFailed, "the gritz task working on this failed")

	// Assert - only the agent's own words are marked as its report, and the
	// caller is owed a notice of both.
	assert.DeepEqual(t, &reported, &model.A2ATask{
		TaskID:        7,
		CallerTaskID:  5,
		State:         model.A2ATaskStateInputRequired,
		StatusMessage: "Which branch?",
		Reported:      true,
		NotifyCaller:  true,
	}, cmpopts.IgnoreFields(model.A2ATask{}, "StatusMessageID"))
	assert.DeepEqual(t, a, &model.A2ATask{
		TaskID:        7,
		CallerTaskID:  5,
		State:         model.A2ATaskStateFailed,
		StatusMessage: "the gritz task working on this failed",
		NotifyCaller:  true,
	}, cmpopts.IgnoreFields(model.A2ATask{}, "StatusMessageID"))
}

func TestA2ATaskResume_ClearsReported(t *testing.T) {
	t.Parallel()
	// Arrange - the agent asked a question.
	a := &model.A2ATask{TaskID: 7, CallerTaskID: 5, State: model.A2ATaskStateWorking}
	a.Report(model.A2ATaskStateInputRequired, "Which branch?")

	// Act - the caller answers.
	a.Resume()

	// Assert
	assert.DeepEqual(t, a, &model.A2ATask{TaskID: 7, CallerTaskID: 5, State: model.A2ATaskStateWorking})
}
