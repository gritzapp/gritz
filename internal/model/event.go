package model

import (
	"fmt"
	"slices"
	"strings"
	"time"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// Event type discriminators. These are the values of the events.type column —
// a storage detail used to pick the concrete payload on read. They are not a
// field on the Event value; the type is Payload.Type().
const (
	EventTypeExternal  = "external"
	EventTypeLifecycle = "lifecycle"
	EventTypeLink      = "link"
	EventTypeCommand   = "command"
	EventTypeMessage   = "message"
)

// EventPayload is the sealed set of event bodies — one per arm of the
// gritzv1.Event.payload oneof. Each arm reports its discriminator via Type().
// The set is closed: implementations must live in this package because the
// interface is sealed with the unexported isEventPayload marker.
type EventPayload interface {
	// Type returns the discriminator stored in the events.type column.
	Type() string
	isEventPayload()
}

// ExternalPayload is the body of an external event — a self-contained webhook
// trigger.
type ExternalPayload struct {
	Description string            `json:"description"`
	URL         string            `json:"url"`
	Data        string            `json:"data"`
	Details     map[string]string `json:"details,omitempty"`
	// Source is the coarse origin (e.g. "github", "jira") and EventType the
	// fine-grained event type (e.g. "issue_comment", "pull_request_review"),
	// both copied from the router's InputEvent. Persisting them lets consumers
	// pick an accurate icon/label instead of guessing from the URL. EventType is
	// named to avoid colliding with the Type() discriminator method; it maps to
	// the proto/json `type` field.
	Source    string `json:"source,omitempty"`
	EventType string `json:"type,omitempty"`
}

func (*ExternalPayload) Type() string    { return EventTypeExternal }
func (*ExternalPayload) isEventPayload() {}

// MessagePayload is the body of a message event: text written to the task.
// Its actor decides its direction (see Inbound).
type MessagePayload struct {
	Text  string `json:"text"`
	Actor Actor  `json:"actor"`
	// To is who a message from the task is addressed to: the other side of
	// the A2A task it is about. Zero for a plain reply, and for every inbound
	// message.
	To Actor `json:"to,omitzero"`
	// Details is extra context set by whoever wrote the message, such as the
	// a2atask a report is about. Nothing in the core interprets its keys.
	Details map[string]string `json:"details,omitempty"`
}

func (*MessagePayload) Type() string    { return EventTypeMessage }
func (*MessagePayload) isEventPayload() {}

// Inbound reports whether the message is written to the task's agent rather
// than by it: every actor but the task's own, the unspecified one included.
func (p *MessagePayload) Inbound() bool { return p.Actor.Kind != ActorKindTask }

// ToAgent reports whether an event belongs in the agent's brief: an external
// event or an inbound message.
func ToAgent(p EventPayload) bool {
	switch p := p.(type) {
	case *ExternalPayload:
		return true
	case *MessagePayload:
		return p.Inbound()
	default:
		return false
	}
}

// LinkPayload is the body of a link event — an about-task record of a link the
// task created. It is the timeline source of truth; the task_links row it
// mirrors is the subscription/list projection. LinkID is the task_links row id.
type LinkPayload struct {
	LinkID    int64  `json:"link_id"`
	Relevance string `json:"relevance"`
	URL       string `json:"url"`
	Title     string `json:"title,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Claim     string `json:"claim,omitempty"`
	// Disabled marks the event that disabled the link.
	Disabled bool `json:"disabled,omitempty"`
}

func (*LinkPayload) Type() string    { return EventTypeLink }
func (*LinkPayload) isEventPayload() {}

// CommandPayload is the body of a command event: Task.Command, or the version
// it applies to, changed. Every site that changes either writes one (see
// Task.CommandEvent), so the stream carries every command a runner acts on —
// including a withdrawn start, the clear when a runner event consumes the
// command, and a pending start moving to the next run. Command events are not
// history: views that show history skip them.
type CommandPayload struct {
	Command   TaskCommand `json:"command"`
	Version   int64       `json:"version"`
	Runner    string      `json:"runner"`
	Workspace string      `json:"workspace"`
}

func (*CommandPayload) Type() string    { return EventTypeCommand }
func (*CommandPayload) isEventPayload() {}

// Actor identifies who wrote a message or caused a lifecycle event, or who a
// message is addressed to. Kind is one of the ActorKind* constants, or empty
// for the unspecified actor of messages whose author was never recorded.
// Name is the human-readable name of a user actor. An a2a actor is the other
// side of an A2A task: a gritz task, with its AgentID and its TaskID, or an
// outside A2A client, with neither.
type Actor struct {
	Kind    string `json:"kind"`
	Name    string `json:"name,omitempty"`
	AgentID int64  `json:"agent_id,omitempty"`
	TaskID  int64  `json:"task_id,omitempty"`
}

// Actor kinds. user actions carry a Name, and an a2a actor that is a gritz
// task an AgentID and a TaskID; the server-internal runner/router actors, the
// task actor and an outside A2A client carry none of them.
const (
	ActorKindUser   = "user"
	ActorKindRunner = "runner"
	ActorKindRouter = "router"
	ActorKindTask   = "task"
	ActorKindA2A    = "a2a"
)

// UserActor returns a user Actor with the given display name.
func UserActor(name string) Actor { return Actor{Kind: ActorKindUser, Name: name} }

// RunnerActor and RouterActor are the server-internal actors for container
// lifecycle transitions and trigger-created tasks respectively.
var (
	RunnerActor = Actor{Kind: ActorKindRunner}
	RouterActor = Actor{Kind: ActorKindRouter}
)

// TaskActor is the actor of the task's own coding agent.
var TaskActor = Actor{Kind: ActorKindTask}

// A2AActor is the actor of an outside A2A client.
var A2AActor = Actor{Kind: ActorKindA2A}

// A2ATaskActor returns the actor of the gritz task taskID of the agent
// agentID, as the other side of an A2A task.
func A2ATaskActor(agentID, taskID int64) Actor {
	return Actor{Kind: ActorKindA2A, AgentID: agentID, TaskID: taskID}
}

// Label names the actor for a timeline or prompt line, such as a user's name,
// "trigger" or "agent #7 (task #42)"; empty for the unspecified actor
// and for the runner, which isn't named.
func (a Actor) Label() string {
	switch a.Kind {
	case ActorKindUser:
		return a.Name
	case ActorKindRouter:
		return "trigger"
	case ActorKindTask:
		return "task"
	case ActorKindA2A:
		if a.TaskID != 0 {
			return fmt.Sprintf("agent #%d (task #%d)", a.AgentID, a.TaskID)
		}
		return "A2A client"
	default:
		return ""
	}
}

// LifecycleKind is the closed set of lifecycle transitions, mapped 1:1 onto the
// gritzv1.LifecycleKind enum (the TaskChange set, minus Woken). Importing the
// generated proto package for enum values is the one accepted exception to
// model not depending on it.
type LifecycleKind int32

const (
	LifecycleKindUnspecified    = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_UNSPECIFIED)
	LifecycleKindCreated        = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_CREATED)
	LifecycleKindUpdated        = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_UPDATED)
	LifecycleKindCancelled      = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_CANCELLED)
	LifecycleKindRestarted      = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_RESTARTED)
	LifecycleKindArchived       = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_ARCHIVED)
	LifecycleKindUnarchived     = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_UNARCHIVED)
	LifecycleKindAutoArchived   = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_AUTO_ARCHIVED)
	LifecycleKindSandboxStarted = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_STARTED)
	LifecycleKindSandboxExited  = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_EXITED)
	LifecycleKindSandboxFailed  = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_FAILED)
	LifecycleKindResetRequested = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_RESET_REQUESTED)
	LifecycleKindSandboxReset   = LifecycleKind(gritzv1.LifecycleKind_LIFECYCLE_KIND_SANDBOX_RESET)
)

// LifecyclePayload is the body of a lifecycle event — an about-task record of a
// transition (created, cancelled, sandbox exited, …). It is the stream
// replacement for the old logs rows with type='audit'/'info' and the
// type='error' container-failure rows. Lifecycle events sit beside the existing
// status mutation in the same transaction; status stays a materialized
// projection. Message carries the failure detail for SANDBOX_FAILED and the
// reason for a SANDBOX_RESET the runner did on its own, and is empty for kinds
// that don't need it.
type LifecyclePayload struct {
	Kind       LifecycleKind `json:"kind"`
	Actor      Actor         `json:"actor"`
	FromStatus string        `json:"from_status,omitempty"`
	ToStatus   string        `json:"to_status,omitempty"`
	Message    string        `json:"message,omitempty"`
	// Fields lists the task fields that changed for LifecycleKindUpdated (e.g.
	// "name", "status") and is empty for other kinds.
	Fields []string `json:"fields,omitempty"`
}

func (*LifecyclePayload) Type() string    { return EventTypeLifecycle }
func (*LifecyclePayload) isEventPayload() {}

// Summary renders a lifecycle event as a human-readable timeline line — e.g.
// "Created by icholy", "Created by trigger", "Cancelled", "Sandbox exited
// (Running -> Completed)", "Sandbox failed: <message>". It is the Go-side
// renderer (used by the agent prompt); the web UI timeline has a
// parallel renderer in TypeScript.
func (p *LifecyclePayload) Summary() string {
	var s string
	switch p.Kind {
	case LifecycleKindCreated:
		s = "Created"
	case LifecycleKindUpdated:
		s = "Updated"
		if len(p.Fields) > 0 {
			s += " " + strings.Join(p.Fields, ", ")
		}
	case LifecycleKindCancelled:
		s = "Cancelled"
	case LifecycleKindRestarted:
		s = "Restarted"
	case LifecycleKindArchived:
		s = "Archived"
	case LifecycleKindUnarchived:
		s = "Unarchived"
	case LifecycleKindAutoArchived:
		s = "Auto-archived"
	case LifecycleKindSandboxStarted:
		s = "Sandbox started"
	case LifecycleKindSandboxExited:
		s = "Sandbox exited"
		if p.FromStatus != "" && p.ToStatus != "" {
			s += fmt.Sprintf(" (%s -> %s)", p.FromStatus, p.ToStatus)
		}
	case LifecycleKindSandboxFailed:
		s = "Sandbox failed"
		if p.Message != "" {
			s += ": " + p.Message
		}
	case LifecycleKindResetRequested:
		s = "Sandbox reset requested"
	case LifecycleKindSandboxReset:
		s = "Sandbox reset"
		if p.Message != "" {
			s += ": " + p.Message
		}
	default:
		s = "Lifecycle event"
	}
	if l := p.Actor.Label(); l != "" {
		s += " by " + l
	}
	return s
}

// Event is one row of a task's event stream. Its body is a typed, sealed
// payload; the events.type column is materialized from Payload.Type() purely as
// a storage discriminator and is not carried on the value.
type Event struct {
	ID        int64        `json:"id"`
	TaskID    int64        `json:"task_id"`
	OrgID     int64        `json:"org_id"`
	Wake      bool         `json:"wake"`
	Payload   EventPayload `json:"payload"`
	CreatedAt time.Time    `json:"created_at"`
	// XID is the id of the transaction that inserted the row (events.xid),
	// set by the store. It stays on the server: the proto does not carry it.
	XID uint64 `json:"-"`
}

// FilterPayloads returns the payloads of the given events whose discriminator
// (Payload.Type()) is in types, in order. Events whose type is not in types are
// skipped.
func FilterPayloads(events []*Event, types ...string) []EventPayload {
	var payloads []EventPayload
	for _, e := range events {
		if slices.Contains(types, e.Payload.Type()) {
			payloads = append(payloads, e.Payload)
		}
	}
	return payloads
}
