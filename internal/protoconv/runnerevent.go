package protoconv

import (
	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// RunnerEventToProto converts a RunnerEvent to its protobuf representation.
func RunnerEventToProto(r *model.RunnerEvent) *gritzv1.RunnerEvent {
	return &gritzv1.RunnerEvent{
		TaskId:    r.TaskID,
		Event:     string(r.Event),
		Version:   r.Version,
		Reconcile: r.Reconcile,
		Reason:    r.Reason,
	}
}

// RunnerEventFromProto converts a protobuf RunnerEvent to a model RunnerEvent.
func RunnerEventFromProto(pb *gritzv1.RunnerEvent) model.RunnerEvent {
	return model.RunnerEvent{
		TaskID:    pb.TaskId,
		Event:     model.RunnerEventType(pb.Event),
		Version:   pb.Version,
		Reconcile: pb.Reconcile,
		Reason:    pb.Reason,
	}
}
