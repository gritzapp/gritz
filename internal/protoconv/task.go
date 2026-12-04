package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TaskToProto converts a Task to its protobuf representation.
func TaskToProto(t *domain.Task, baseURL string) *gritzv1.Task {
	return &gritzv1.Task{
		Id:           t.ID,
		Name:         t.Name,
		Runner:       t.Runner,
		Workspace:    t.Workspace,
		Status:       gritzv1.TaskStatus(t.Status),
		Command:      gritzv1.TaskCommand(t.Command),
		Version:      t.Version,
		Archived:     t.Archived,
		Url:          domain.TaskURL(baseURL, t.ID, t.OrgID),
		BadgeUrl:     domain.TaskBadgeURL(baseURL, t.ID),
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
