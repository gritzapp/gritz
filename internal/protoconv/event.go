package protoconv

import (
	"fmt"

	"github.com/gritzapp/gritz/internal/domain"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// EventToProto converts an Event to its protobuf representation. It panics on
// a payload type it doesn't handle.
func EventToProto(e *domain.Event) *gritzv1.Event {
	pb := &gritzv1.Event{
		Id:        e.ID,
		TaskId:    e.TaskID,
		Wake:      e.Wake,
		CreatedAt: timestamppb.New(e.CreatedAt),
	}
	switch p := e.Payload.(type) {
	case *domain.InstructionPayload:
		pb.Payload = &gritzv1.Event_Instruction{Instruction: &gritzv1.InstructionPayload{
			Text: p.Text,
			Url:  p.URL,
		}}
	case *domain.ExternalPayload:
		pb.Payload = &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Description: p.Description,
			Url:         p.URL,
			Data:        p.Data,
			Details:     p.Details,
			Source:      p.Source,
			Type:        p.EventType,
		}}
	case *domain.ReportPayload:
		pb.Payload = &gritzv1.Event_Report{Report: &gritzv1.ReportPayload{
			Content: p.Content,
		}}
	case *domain.LinkPayload:
		pb.Payload = &gritzv1.Event_Link{Link: &gritzv1.LinkPayload{
			LinkId:    p.LinkID,
			Relevance: p.Relevance,
			Url:       p.URL,
			Title:     p.Title,
			Kind:      p.Kind,
			Claim:     p.Claim,
		}}
	case *domain.CommandPayload:
		pb.Payload = &gritzv1.Event_Command{Command: &gritzv1.CommandPayload{
			Command:   gritzv1.TaskCommand(p.Command),
			Version:   p.Version,
			Runner:    p.Runner,
			Workspace: p.Workspace,
		}}
	case *domain.LifecyclePayload:
		pb.Payload = &gritzv1.Event_Lifecycle{Lifecycle: &gritzv1.LifecyclePayload{
			Kind:       gritzv1.LifecycleKind(p.Kind),
			Actor:      actorToProto(p.Actor),
			FromStatus: p.FromStatus,
			ToStatus:   p.ToStatus,
			Message:    p.Message,
			Fields:     p.Fields,
		}}
	default:
		panic(fmt.Sprintf("protoconv: unhandled event payload type %T", e.Payload))
	}
	return pb
}

// EventFromProto converts a protobuf Event to a domain Event, delegating the arm
// mapping to EventPayloadFromProto.
func EventFromProto(pb *gritzv1.Event) *domain.Event {
	e := &domain.Event{
		ID:      pb.Id,
		TaskID:  pb.TaskId,
		Wake:    pb.Wake,
		Payload: EventPayloadFromProto(pb),
	}
	if pb.CreatedAt != nil {
		e.CreatedAt = pb.CreatedAt.AsTime()
	}
	return e
}

// EventPayloadFromProto maps the set oneof arm of pb to its typed payload. It
// is the only proto→domain arm switch; it returns nil when no arm is set.
func EventPayloadFromProto(pb *gritzv1.Event) domain.EventPayload {
	switch arm := pb.Payload.(type) {
	case *gritzv1.Event_Instruction:
		return &domain.InstructionPayload{
			Text: arm.Instruction.Text,
			URL:  arm.Instruction.Url,
		}
	case *gritzv1.Event_External:
		return &domain.ExternalPayload{
			Description: arm.External.Description,
			URL:         arm.External.Url,
			Data:        arm.External.Data,
			Details:     arm.External.Details,
			Source:      arm.External.Source,
			EventType:   arm.External.Type,
		}
	case *gritzv1.Event_Report:
		return &domain.ReportPayload{
			Content: arm.Report.Content,
		}
	case *gritzv1.Event_Lifecycle:
		return &domain.LifecyclePayload{
			Kind:       domain.LifecycleKind(arm.Lifecycle.Kind),
			Actor:      actorFromProto(arm.Lifecycle.Actor),
			FromStatus: arm.Lifecycle.FromStatus,
			ToStatus:   arm.Lifecycle.ToStatus,
			Message:    arm.Lifecycle.Message,
			Fields:     arm.Lifecycle.Fields,
		}
	case *gritzv1.Event_Link:
		return &domain.LinkPayload{
			LinkID:    arm.Link.LinkId,
			Relevance: arm.Link.Relevance,
			URL:       arm.Link.Url,
			Title:     arm.Link.Title,
			Kind:      arm.Link.Kind,
			Claim:     arm.Link.Claim,
		}
	case *gritzv1.Event_Command:
		return &domain.CommandPayload{
			Command:   domain.TaskCommand(arm.Command.Command),
			Version:   arm.Command.Version,
			Runner:    arm.Command.Runner,
			Workspace: arm.Command.Workspace,
		}
	default:
		return nil
	}
}

// actorToProto converts an Actor to its protobuf representation.
func actorToProto(a domain.Actor) *gritzv1.Actor {
	return &gritzv1.Actor{Kind: a.Kind, Name: a.Name}
}

func actorFromProto(pb *gritzv1.Actor) domain.Actor {
	if pb == nil {
		return domain.Actor{}
	}
	return domain.Actor{Kind: pb.Kind, Name: pb.Name}
}
