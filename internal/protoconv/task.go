package protoconv

import (
	"time"

	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TaskToProto converts a Task to its protobuf representation.
func TaskToProto(t *model.Task, baseURL string) *gritzv1.Task {
	return &gritzv1.Task{
		Id:           t.ID,
		Name:         t.Name,
		Runner:       t.Runner,
		Workspace:    t.Workspace,
		Status:       gritzv1.TaskStatus(t.Status),
		Command:      gritzv1.TaskCommand(t.Command),
		Version:      t.Version,
		Archived:     t.Archived,
		Url:          model.TaskURL(baseURL, t.ID, t.OrgID),
		BadgeUrl:     model.TaskBadgeURL(baseURL, t.ID),
		CreatedAt:    timestamppb.New(t.CreatedAt),
		UpdatedAt:    timestamppb.New(t.UpdatedAt),
		AutoArchive:  durationpb.New(t.AutoArchive),
		ShellSession: t.ShellSession,
		AgentId:      t.AgentID,
		Variables:    t.Variables,
		Features:     t.Features,
		Actions: &gritzv1.TaskActions{
			Archive:   t.CanArchive(),
			Unarchive: t.CanUnarchive(),
			Cancel:    t.CanCancel(),
			Restart:   t.CanRestart(),
			Start:     t.CanStart(),
			Reset_:    t.CanReset(),
		},
	}
}

// TaskFromProto converts a protobuf Task to a model Task.
func TaskFromProto(pb *gritzv1.Task) *model.Task {
	var createdAt, updatedAt time.Time
	if pb.CreatedAt != nil {
		createdAt = pb.CreatedAt.AsTime()
	}
	if pb.UpdatedAt != nil {
		updatedAt = pb.UpdatedAt.AsTime()
	}
	return &model.Task{
		ID:           pb.Id,
		Name:         pb.Name,
		Runner:       pb.Runner,
		Workspace:    pb.Workspace,
		Status:       model.TaskStatus(pb.Status),
		Command:      model.TaskCommand(pb.Command),
		Version:      pb.Version,
		Archived:     pb.Archived,
		CreatedAt:    createdAt,
		UpdatedAt:    updatedAt,
		AutoArchive:  pb.AutoArchive.AsDuration(),
		ShellSession: pb.ShellSession,
		AgentID:      pb.AgentId,
		Variables:    pb.Variables,
		Features:     pb.Features,
	}
}
