package protoconv

import (
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var a2aTaskStates = map[model.A2ATaskState]gritzv1.A2ATaskState{
	model.A2ATaskStateWorking:       gritzv1.A2ATaskState_A2A_TASK_STATE_WORKING,
	model.A2ATaskStateInputRequired: gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED,
	model.A2ATaskStateCompleted:     gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED,
	model.A2ATaskStateFailed:        gritzv1.A2ATaskState_A2A_TASK_STATE_FAILED,
	model.A2ATaskStateCanceled:      gritzv1.A2ATaskState_A2A_TASK_STATE_CANCELED,
	model.A2ATaskStateRejected:      gritzv1.A2ATaskState_A2A_TASK_STATE_REJECTED,
}

// A2ATaskStateToProto converts an a2atask state. It panics on a state that
// isn't one.
func A2ATaskStateToProto(s model.A2ATaskState) gritzv1.A2ATaskState {
	pb, ok := a2aTaskStates[s]
	if !ok {
		panic(fmt.Sprintf("protoconv: unknown a2a task state %q", s))
	}
	return pb
}

// A2ATaskStateFromProto returns the a2atask state pb names. It returns false
// for unspecified, and for waiting, which isn't an a2atask state.
func A2ATaskStateFromProto(pb gritzv1.A2ATaskState) (model.A2ATaskState, bool) {
	for s, p := range a2aTaskStates {
		if p == pb {
			return s, true
		}
	}
	return "", false
}

// A2ATaskToProto converts an a2atask, which is waiting when its responsible
// task is at version taskVersion (see model.A2ATask.Waiting).
func A2ATaskToProto(t *model.A2ATask, taskVersion int64) *gritzv1.A2ATask {
	return &gritzv1.A2ATask{
		Id:            t.ID.String(),
		AgentId:       t.AgentID,
		ContextId:     t.ContextID,
		TaskId:        t.TaskID,
		CallerTaskId:  t.CallerTaskID,
		CallerAgentId: t.CallerAgentID,
		FirstMessage:  t.FirstMessage,
		State:         A2ATaskStateToProto(t.State),
		StatusMessage: t.StatusMessage,
		Waiting:       t.Waiting(taskVersion),
		StopChecks:    int32(t.StopChecks),
		CreatedAt:     timestamppb.New(t.CreatedAt),
		UpdatedAt:     timestamppb.New(t.UpdatedAt),
	}
}
