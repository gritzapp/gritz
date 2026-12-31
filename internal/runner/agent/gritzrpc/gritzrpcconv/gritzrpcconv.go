// Package gritzrpcconv maps gritz.v1 messages to gritzrpc wire types. It is
// the only package that imports both, and sets every wire field by name, so a
// change to the protos changes the protocol only when the mapping changes.
package gritzrpcconv

import (
	"fmt"
	"maps"

	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv2"
)

// StartParams builds v2 run/start params, with every slice and map non-nil,
// except Links, which is nil when resume is true.
func StartParams(resume bool, cwd string, task *gritzv1.Task, events []*gritzv1.Event,
	links []*gritzv1.TaskLink, servers map[string]gritzrpcv2.McpServer,
) gritzrpcv2.StartParams {
	p := gritzrpcv2.StartParams{
		ProtocolVersion: gritzrpcv2.ProtocolVersion,
		Resume:          resume,
		Cwd:             cwd,
		Task:            Task(task),
		Events:          []gritzrpcv2.Event{},
		McpServers:      make(map[string]gritzrpcv2.McpServer, len(servers)),
	}
	for _, e := range events {
		p.Events = append(p.Events, Event(e))
	}
	if !resume {
		p.Links = Links(links)
	}
	maps.Copy(p.McpServers, servers)
	return p
}

// Task maps a task.
func Task(t *gritzv1.Task) gritzrpcv2.Task {
	vars := make(map[string]string, len(t.GetVariables()))
	maps.Copy(vars, t.GetVariables())
	return gritzrpcv2.Task{
		ID:        t.GetId(),
		Name:      t.GetName(),
		URL:       t.GetUrl(),
		Variables: vars,
	}
}

// Event maps an inbound message or an external event, and panics on any other
// payload: the driver hands an agent only the events model.ToAgent accepts.
func Event(e *gritzv1.Event) gritzrpcv2.Event {
	out := gritzrpcv2.Event{
		ID:        e.GetId(),
		CreatedAt: e.GetCreatedAt().AsTime(),
	}
	switch p := e.GetPayload().(type) {
	case *gritzv1.Event_Message:
		out.Type = gritzrpcv2.EventTypeMessage
		out.Message = message(e.GetId(), p.Message)
	case *gritzv1.Event_External:
		out.Type = gritzrpcv2.EventTypeExternal
		out.External = external(p.External)
	default:
		panic(fmt.Sprintf("gritzrpcconv: event %d has payload %T, which never reaches an agent", e.GetId(), p))
	}
	return out
}

func message(id int64, m *gritzv1.MessagePayload) *gritzrpcv2.Message {
	if m.GetActor().GetKind() == model.ActorKindTask {
		panic(fmt.Sprintf("gritzrpcconv: event %d is an outbound message, which never reaches an agent", id))
	}
	out := &gritzrpcv2.Message{
		Text:    m.GetText(),
		Details: m.GetDetails(),
	}
	if a := m.GetActor(); a.GetKind() != "" {
		out.From = &gritzrpcv2.From{
			Kind:    a.GetKind(),
			Name:    a.GetName(),
			TaskID:  a.GetTaskId(),
			AgentID: a.GetAgentId(),
		}
	}
	return out
}

func external(x *gritzv1.ExternalPayload) *gritzrpcv2.External {
	return &gritzrpcv2.External{
		Source:      x.GetSource(),
		Type:        x.GetType(),
		Description: x.GetDescription(),
		URL:         x.GetUrl(),
		Details:     x.GetDetails(),
		Data:        x.GetData(),
	}
}

// Links maps the enabled links and drops the disabled ones. The result is
// never nil.
func Links(links []*gritzv1.TaskLink) []gritzrpcv2.Link {
	out := []gritzrpcv2.Link{}
	for _, l := range links {
		if l.GetDisabledAt() != nil {
			continue
		}
		out = append(out, gritzrpcv2.Link{
			ID:        l.GetId(),
			Kind:      l.GetKind(),
			URL:       l.GetUrl(),
			Title:     l.GetTitle(),
			Relevance: l.GetRelevance(),
		})
	}
	return out
}
