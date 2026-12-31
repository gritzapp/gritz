package gritzrpcconv

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gritzapp/gritz/internal/model"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv1"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// StartParamsV1 builds v1 run/start params. Events is never nil; Links is nil
// when resume is true, and the encoding leaves it out when empty, as v5.10.0
// did.
func StartParamsV1(resume bool, cwd string, task *gritzv1.Task, events []*gritzv1.Event,
	links []*gritzv1.TaskLink, servers map[string]gritzrpcv1.McpServer,
) gritzrpcv1.StartParams {
	p := gritzrpcv1.StartParams{
		ProtocolVersion: gritzrpcv1.ProtocolVersion,
		Resume:          resume,
		Cwd:             cwd,
		Task:            TaskV1(task),
		Events:          []gritzrpcv1.Event{},
		McpServers:      servers,
	}
	for _, e := range events {
		p.Events = append(p.Events, EventV1(e))
	}
	if !resume {
		p.Links = LinksV1(links)
	}
	return p
}

// TaskV1 maps a task.
func TaskV1(t *gritzv1.Task) gritzrpcv1.Task {
	out := gritzrpcv1.Task{
		ID:           t.GetId(),
		Name:         t.GetName(),
		Workspace:    t.GetWorkspace(),
		Runner:       t.GetRunner(),
		Status:       taskStatusV1(t.GetStatus()),
		CreatedAt:    timestampV1(t.GetCreatedAt()),
		UpdatedAt:    timestampV1(t.GetUpdatedAt()),
		Command:      taskCommandV1(t.GetCommand()),
		Version:      t.GetVersion(),
		Archived:     t.GetArchived(),
		URL:          t.GetUrl(),
		AutoArchive:  durationV1(t.GetAutoArchive()),
		ShellSession: t.GetShellSession(),
		BadgeURL:     t.GetBadgeUrl(),
		Variables:    t.GetVariables(),
		AgentID:      t.GetAgentId(),
		Features:     t.GetFeatures(),
	}
	if a := t.GetActions(); a != nil {
		out.Actions = &gritzrpcv1.Actions{
			Archive:   a.GetArchive(),
			Cancel:    a.GetCancel(),
			Restart:   a.GetRestart(),
			Start:     a.GetStart(),
			Unarchive: a.GetUnarchive(),
			Reset:     a.GetReset_(),
		}
	}
	return out
}

// EventV1 maps an inbound message to an instruction with its text, and an
// external event as it is. It panics on any other payload: the driver hands an
// agent only the events model.ToAgent accepts.
func EventV1(e *gritzv1.Event) gritzrpcv1.Event {
	out := gritzrpcv1.Event{
		ID:        e.GetId(),
		TaskID:    e.GetTaskId(),
		Wake:      e.GetWake(),
		CreatedAt: timestampV1(e.GetCreatedAt()),
	}
	switch p := e.GetPayload().(type) {
	case *gritzv1.Event_Message:
		if p.Message.GetActor().GetKind() == model.ActorKindTask {
			panic(fmt.Sprintf("gritzrpcconv: event %d is an outbound message, which never reaches an agent", e.GetId()))
		}
		out.Instruction = &gritzrpcv1.Instruction{Text: p.Message.GetText()}
	case *gritzv1.Event_External:
		x := p.External
		out.External = &gritzrpcv1.External{
			Description: x.GetDescription(),
			URL:         x.GetUrl(),
			Data:        x.GetData(),
			Details:     x.GetDetails(),
			Source:      x.GetSource(),
			Type:        x.GetType(),
		}
	default:
		panic(fmt.Sprintf("gritzrpcconv: event %d has payload %T, which never reaches an agent", e.GetId(), p))
	}
	return out
}

// LinksV1 maps the enabled links and drops the disabled ones: a v1 agent
// doesn't know a link can be disabled.
func LinksV1(links []*gritzv1.TaskLink) []gritzrpcv1.Link {
	var out []gritzrpcv1.Link
	for _, l := range links {
		if l.GetDisabledAt() != nil {
			continue
		}
		out = append(out, gritzrpcv1.Link{
			ID:        l.GetId(),
			TaskID:    l.GetTaskId(),
			Relevance: l.GetRelevance(),
			URL:       l.GetUrl(),
			Title:     l.GetTitle(),
			CreatedAt: timestampV1(l.GetCreatedAt()),
			Kind:      l.GetKind(),
			Claim:     l.GetClaim(),
		})
	}
	return out
}

// taskStatusV1 names a status as v5.10.0 did, empty for UNSPECIFIED. A status
// added since is a broken invariant until it is given a v1 name here.
func taskStatusV1(s gritzv1.TaskStatus) string {
	switch s {
	case gritzv1.TaskStatus_UNSPECIFIED:
		return ""
	case gritzv1.TaskStatus_PENDING:
		return "PENDING"
	case gritzv1.TaskStatus_RUNNING:
		return "RUNNING"
	case gritzv1.TaskStatus_RESTARTING:
		return "RESTARTING"
	case gritzv1.TaskStatus_CANCELLING:
		return "CANCELLING"
	case gritzv1.TaskStatus_COMPLETED:
		return "COMPLETED"
	case gritzv1.TaskStatus_FAILED:
		return "FAILED"
	case gritzv1.TaskStatus_CANCELLED:
		return "CANCELLED"
	case gritzv1.TaskStatus_DRAFT:
		return "DRAFT"
	}
	panic(fmt.Sprintf("gritzrpcconv: task status %d has no gritzrpc v1 name", s))
}

// taskCommandV1 names a command as v5.10.0 did, empty for NONE. A command
// added since is a broken invariant until it is given a v1 name here.
func taskCommandV1(c gritzv1.TaskCommand) string {
	switch c {
	case gritzv1.TaskCommand_NONE:
		return ""
	case gritzv1.TaskCommand_RESTART:
		return "RESTART"
	case gritzv1.TaskCommand_STOP:
		return "STOP"
	case gritzv1.TaskCommand_START:
		return "START"
	case gritzv1.TaskCommand_RESET:
		return "RESET"
	}
	panic(fmt.Sprintf("gritzrpcconv: task command %d has no gritzrpc v1 name", c))
}

// timestampV1 formats a timestamp as protojson does: RFC 3339 in UTC with 0,
// 3, 6 or 9 fractional digits. Empty when unset.
func timestampV1(ts *timestamppb.Timestamp) string {
	if ts == nil {
		return ""
	}
	s := ts.AsTime().Format("2006-01-02T15:04:05.000000000")
	s = strings.TrimSuffix(s, "000")
	s = strings.TrimSuffix(s, "000")
	s = strings.TrimSuffix(s, ".000")
	return s + "Z"
}

// durationV1 formats a duration as protojson does: seconds with 0, 3, 6 or 9
// fractional digits and an "s" suffix. Empty when unset.
func durationV1(d *durationpb.Duration) string {
	if d == nil {
		return ""
	}
	secs, nanos := d.GetSeconds(), int64(d.GetNanos())
	sign := ""
	if secs < 0 || nanos < 0 {
		sign, secs, nanos = "-", -secs, -nanos
	}
	s := sign + strconv.FormatInt(secs, 10)
	if nanos != 0 {
		frac := fmt.Sprintf("%09d", nanos)
		frac = strings.TrimSuffix(frac, "000")
		frac = strings.TrimSuffix(frac, "000")
		s += "." + frac
	}
	return s + "s"
}
