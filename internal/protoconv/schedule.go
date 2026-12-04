package protoconv

import (
	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ScheduleToAgentProto converts s to the AgentSchedule of its agent's protobuf
// representation. A nil next/last-run timestamp (disabled or never fired) maps
// to an unset proto field; a nil LastTaskID maps to 0 ("never run").
func ScheduleToAgentProto(s *domain.Schedule) *gritzv1.AgentSchedule {
	pb := &gritzv1.AgentSchedule{
		Id:       s.ID,
		Name:     s.Name,
		CronExpr: s.CronExpr,
		Timezone: s.Timezone,
		Enabled:  s.Enabled,
		Prompt:   s.Prompt,
	}
	if s.NextRunAt != nil {
		pb.NextRunAt = timestamppb.New(*s.NextRunAt)
	}
	if s.LastRunAt != nil {
		pb.LastRunAt = timestamppb.New(*s.LastRunAt)
	}
	if s.LastTaskID != nil {
		pb.LastTaskId = *s.LastTaskID
	}
	return pb
}
