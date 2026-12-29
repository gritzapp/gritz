package protoconv

import (
	"fmt"

	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// EventToProto converts an Event to its protobuf representation. It panics on
// a payload type it doesn't handle.
func EventToProto(e *model.Event) *gritzv1.Event {
	pb := &gritzv1.Event{
		Id:        e.ID,
		TaskId:    e.TaskID,
		Wake:      e.Wake,
		CreatedAt: timestamppb.New(e.CreatedAt),
	}
	switch p := e.Payload.(type) {
	case *model.ExternalPayload:
		pb.Payload = &gritzv1.Event_External{External: &gritzv1.ExternalPayload{
			Description: p.Description,
			Url:         p.URL,
			Data:        p.Data,
			Details:     p.Details,
			Source:      p.Source,
			Type:        p.EventType,
		}}
	case *model.MessagePayload:
		pb.Payload = &gritzv1.Event_Message{Message: &gritzv1.MessagePayload{
			Text:  p.Text,
			Actor: actorToProto(p.Actor),
		}}
	case *model.LinkPayload:
		pb.Payload = &gritzv1.Event_Link{Link: &gritzv1.LinkPayload{
			LinkId:    p.LinkID,
			Relevance: p.Relevance,
			Url:       p.URL,
			Title:     p.Title,
			Kind:      p.Kind,
			Claim:     p.Claim,
			Disabled:  p.Disabled,
		}}
	case *model.A2ATaskPayload:
		pb.Payload = &gritzv1.Event_A2ATask{A2ATask: &gritzv1.A2ATaskPayload{
			A2ATaskId: p.A2ATaskID,
			ContextId: p.ContextID,
			State:     A2ATaskStateToProto(p.State),
			Waiting:   p.Waiting,
			Message:   p.Message,
			Actor:     actorToProto(p.Actor),
		}}
	case *model.CommandPayload:
		pb.Payload = &gritzv1.Event_Command{Command: &gritzv1.CommandPayload{
			Command:   gritzv1.TaskCommand(p.Command),
			Version:   p.Version,
			Runner:    p.Runner,
			Workspace: p.Workspace,
		}}
	case *model.LifecyclePayload:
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

// EventFromProto converts a protobuf Event to a model Event, delegating the arm
// mapping to EventPayloadFromProto.
func EventFromProto(pb *gritzv1.Event) *model.Event {
	e := &model.Event{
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
// is the only proto→model arm switch; it returns nil when no arm is set.
func EventPayloadFromProto(pb *gritzv1.Event) model.EventPayload {
	switch arm := pb.Payload.(type) {
	case *gritzv1.Event_External:
		return &model.ExternalPayload{
			Description: arm.External.Description,
			URL:         arm.External.Url,
			Data:        arm.External.Data,
			Details:     arm.External.Details,
			Source:      arm.External.Source,
			EventType:   arm.External.Type,
		}
	case *gritzv1.Event_Message:
		return &model.MessagePayload{
			Text:  arm.Message.Text,
			Actor: actorFromProto(arm.Message.Actor),
		}
	case *gritzv1.Event_Lifecycle:
		return &model.LifecyclePayload{
			Kind:       model.LifecycleKind(arm.Lifecycle.Kind),
			Actor:      actorFromProto(arm.Lifecycle.Actor),
			FromStatus: arm.Lifecycle.FromStatus,
			ToStatus:   arm.Lifecycle.ToStatus,
			Message:    arm.Lifecycle.Message,
			Fields:     arm.Lifecycle.Fields,
		}
	case *gritzv1.Event_Link:
		return &model.LinkPayload{
			LinkID:    arm.Link.LinkId,
			Relevance: arm.Link.Relevance,
			URL:       arm.Link.Url,
			Title:     arm.Link.Title,
			Kind:      arm.Link.Kind,
			Claim:     arm.Link.Claim,
			Disabled:  arm.Link.Disabled,
		}
	case *gritzv1.Event_A2ATask:
		state, _ := A2ATaskStateFromProto(arm.A2ATask.State)
		return &model.A2ATaskPayload{
			A2ATaskID: arm.A2ATask.A2ATaskId,
			ContextID: arm.A2ATask.ContextId,
			State:     state,
			Waiting:   arm.A2ATask.Waiting,
			Message:   arm.A2ATask.Message,
			Actor:     actorFromProto(arm.A2ATask.Actor),
		}
	case *gritzv1.Event_Command:
		return &model.CommandPayload{
			Command:   model.TaskCommand(arm.Command.Command),
			Version:   arm.Command.Version,
			Runner:    arm.Command.Runner,
			Workspace: arm.Command.Workspace,
		}
	default:
		return nil
	}
}

// actorToProto converts an Actor to its protobuf representation.
func actorToProto(a model.Actor) *gritzv1.Actor {
	return &gritzv1.Actor{Kind: a.Kind, Name: a.Name}
}

func actorFromProto(pb *gritzv1.Actor) model.Actor {
	if pb == nil {
		return model.Actor{}
	}
	return model.Actor{Kind: pb.Kind, Name: pb.Name}
}
