package protoconv

import (
	"cmp"

	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"google.golang.org/protobuf/types/known/durationpb"
)

// AgentToProto converts a to its protobuf representation.
func AgentToProto(a *model.Agent) *gritzv1.Agent {
	pb := &gritzv1.Agent{
		Id:           a.ID,
		Name:         a.Name,
		Workspace:    a.Workspace,
		Runner:       a.Runner,
		Prompt:       a.Prompt,
		AutoArchive:  durationpb.New(a.AutoArchive),
		Variables:    a.Variables,
		Features:     a.Features,
		MonogramHue:  a.MonogramHue,
		MonogramText: a.MonogramText,
		A2A:          a.A2A,
		A2AAgents:    a.A2AAgents,
		Description:  a.Description,
	}
	for _, t := range a.Triggers {
		pb.Triggers = append(pb.Triggers, &gritzv1.AgentTrigger{
			Source:     t.Source,
			Type:       t.Type,
			Conditions: slicex.Map(t.Conditions, conditionToProto),
			Public:     t.Public,
			YieldTo:    t.YieldTo,
			Link:       t.Link,
			Prompt:     t.Prompt,
		})
	}
	for _, l := range a.Links {
		link := &gritzv1.AgentLink{
			Type:        l.Type,
			Kind:        l.Kind,
			Claim:       l.Claim,
			Description: l.Description,
			Autolink:    l.Autolink,
		}
		for _, e := range l.Events {
			link.Events = append(link.Events, &gritzv1.AgentLinkEvent{
				Type:       e.Type,
				Conditions: slicex.Map(e.Conditions, conditionToProto),
				Public:     e.Public,
				Wake:       e.Wake,
			})
		}
		pb.Links = append(pb.Links, link)
	}
	for _, sched := range a.Schedules {
		pb.Schedules = append(pb.Schedules, ScheduleToAgentProto(sched))
	}
	return pb
}

// AgentFromProto converts a protobuf Agent of org orgID to the model type.
func AgentFromProto(orgID int64, pb *gritzv1.Agent) *model.Agent {
	a := &model.Agent{
		ID:           pb.GetId(),
		OrgID:        orgID,
		Name:         pb.GetName(),
		Workspace:    pb.GetWorkspace(),
		Runner:       pb.GetRunner(),
		Prompt:       pb.GetPrompt(),
		AutoArchive:  pb.GetAutoArchive().AsDuration(),
		Variables:    pb.GetVariables(),
		Features:     pb.GetFeatures(),
		MonogramHue:  pb.MonogramHue,
		MonogramText: pb.GetMonogramText(),
		A2A:          pb.GetA2A(),
		A2AAgents:    pb.GetA2AAgents(),
		Description:  pb.GetDescription(),
	}
	for _, t := range pb.GetTriggers() {
		a.Triggers = append(a.Triggers, model.AgentTrigger{
			Source:     t.GetSource(),
			Type:       t.GetType(),
			Conditions: conditionsFromProto(t.GetConditions()),
			Public:     t.GetPublic(),
			YieldTo:    t.GetYieldTo(),
			Link:       t.GetLink(),
			Prompt:     t.GetPrompt(),
		})
	}
	for _, l := range pb.GetLinks() {
		link := model.AgentLink{
			Type:        l.GetType(),
			Kind:        l.GetKind(),
			Claim:       l.GetClaim(),
			Description: l.GetDescription(),
			Autolink:    l.GetAutolink(),
		}
		for _, e := range l.GetEvents() {
			link.Events = append(link.Events, model.AgentLinkEvent{
				Type:       e.GetType(),
				Conditions: conditionsFromProto(e.GetConditions()),
				Public:     e.GetPublic(),
				Wake:       e.GetWake(),
			})
		}
		a.Links = append(a.Links, link)
	}
	// The run state is output only: Schedule.Reschedule sets it from the
	// stored schedule.
	for _, sched := range pb.GetSchedules() {
		a.Schedules = append(a.Schedules, &model.Schedule{
			ID:       sched.GetId(),
			OrgID:    orgID,
			AgentID:  a.ID,
			Name:     sched.GetName(),
			CronExpr: sched.GetCronExpr(),
			Timezone: cmp.Or(sched.GetTimezone(), "UTC"),
			Enabled:  sched.GetEnabled(),
			Ref:      sched.GetRef(),
		})
	}
	return a
}
