package protoconv

import (
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// A2ATaskStateFromProto returns the a2atask state an agent reports. It
// returns false for unspecified, and for waiting, which isn't an a2atask
// state.
func A2ATaskStateFromProto(pb gritzv1.A2ATaskState) (model.A2ATaskState, bool) {
	switch pb {
	case gritzv1.A2ATaskState_A2A_TASK_STATE_COMPLETED:
		return model.A2ATaskStateCompleted, true
	case gritzv1.A2ATaskState_A2A_TASK_STATE_FAILED:
		return model.A2ATaskStateFailed, true
	case gritzv1.A2ATaskState_A2A_TASK_STATE_INPUT_REQUIRED:
		return model.A2ATaskStateInputRequired, true
	case gritzv1.A2ATaskState_A2A_TASK_STATE_REJECTED:
		return model.A2ATaskStateRejected, true
	default:
		return "", false
	}
}
