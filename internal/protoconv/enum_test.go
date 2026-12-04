package protoconv_test

import (
	"testing"

	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"gotest.tools/v3/assert"
)

// The model enums are converted to and from their proto enums by value, so
// every model constant must equal the proto value of the same name.
func TestEnumValues(t *testing.T) {
	t.Parallel()
	for model, pb := range map[model.TaskStatus]gritzv1.TaskStatus{
		model.TaskStatusUnspecified: gritzv1.TaskStatus_UNSPECIFIED,
		model.TaskStatusPending:     gritzv1.TaskStatus_PENDING,
		model.TaskStatusRunning:     gritzv1.TaskStatus_RUNNING,
		model.TaskStatusRestarting:  gritzv1.TaskStatus_RESTARTING,
		model.TaskStatusCancelling:  gritzv1.TaskStatus_CANCELLING,
		model.TaskStatusCompleted:   gritzv1.TaskStatus_COMPLETED,
		model.TaskStatusFailed:      gritzv1.TaskStatus_FAILED,
		model.TaskStatusCancelled:   gritzv1.TaskStatus_CANCELLED,
		model.TaskStatusDraft:       gritzv1.TaskStatus_DRAFT,
	} {
		assert.Equal(t, int32(model), int32(pb), "TaskStatus %s", pb)
	}
	for model, pb := range map[model.TaskCommand]gritzv1.TaskCommand{
		model.TaskCommandNone:    gritzv1.TaskCommand_NONE,
		model.TaskCommandRestart: gritzv1.TaskCommand_RESTART,
		model.TaskCommandStop:    gritzv1.TaskCommand_STOP,
		model.TaskCommandStart:   gritzv1.TaskCommand_START,
		model.TaskCommandReset:   gritzv1.TaskCommand_RESET,
	} {
		assert.Equal(t, int32(model), int32(pb), "TaskCommand %s", pb)
	}
	for model, pb := range map[model.LifecycleKind]gritzv1.LifecycleKind{
		model.LifecycleKindUnspecified:    gritzv1.LifecycleKind_LIFECYCLE_KIND_UNSPECIFIED,
		model.LifecycleKindCreated:        gritzv1.LifecycleKind_LIFECYCLE_KIND_CREATED,
		model.LifecycleKindUpdated:        gritzv1.LifecycleKind_LIFECYCLE_KIND_UPDATED,
		model.LifecycleKindCancelled:      gritzv1.LifecycleKind_LIFECYCLE_KIND_CANCELLED,
		model.LifecycleKindRestarted:      gritzv1.LifecycleKind_LIFECYCLE_KIND_RESTARTED,
		model.LifecycleKindArchived:       gritzv1.LifecycleKind_LIFECYCLE_KIND_ARCHIVED,
		model.LifecycleKindUnarchived:     gritzv1.LifecycleKind_LIFECYCLE_KIND_UNARCHIVED,
		model.LifecycleKindAutoArchived:   gritzv1.LifecycleKind_LIFECYCLE_KIND_AUTO_ARCHIVED,
		model.LifecycleKindSandboxStarted: gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_STARTED,
		model.LifecycleKindSandboxExited:  gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_EXITED,
		model.LifecycleKindSandboxFailed:  gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_FAILED,
		model.LifecycleKindResetRequested: gritzv1.LifecycleKind_LIFECYCLE_KIND_RESET_REQUESTED,
		model.LifecycleKindSandboxReset:   gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_RESET,
	} {
		assert.Equal(t, int32(model), int32(pb), "LifecycleKind %s", pb)
	}
	// Every proto value has a model constant.
	assert.Equal(t, len(gritzv1.TaskStatus_name), 9)
	assert.Equal(t, len(gritzv1.TaskCommand_name), 5)
	assert.Equal(t, len(gritzv1.LifecycleKind_name), 13)
}
