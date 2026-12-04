package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// RunnerEventToProto converts a RunnerEvent to its protobuf representation.
func RunnerEventToProto(r *domain.RunnerEvent) *gritzv1.RunnerEvent {
	return &gritzv1.RunnerEvent{
		TaskId:    r.TaskID,
		Event:     string(r.Event),
		Version:   r.Version,
		Reconcile: r.Reconcile,
		Reason:    r.Reason,
	}
}

// RunnerEventFromProto converts a protobuf RunnerEvent to a domain RunnerEvent.
func RunnerEventFromProto(pb *gritzv1.RunnerEvent) domain.RunnerEvent {
	return domain.RunnerEvent{
		TaskID:    pb.TaskId,
		Event:     domain.RunnerEventType(pb.Event),
		Version:   pb.Version,
		Reconcile: pb.Reconcile,
		Reason:    pb.Reason,
	}
}
