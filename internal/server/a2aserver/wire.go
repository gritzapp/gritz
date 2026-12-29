package a2aserver

import (
	"encoding/json"
	"time"

	"github.com/gritzapp/gritz/internal/model"
)

// The A2A 1.0 wire types the endpoint uses, hand-written for that subset.
// A2A's JSON-RPC binding is the ProtoJSON form of its a2a.proto, so the
// fields carry its camelCase names and its enums their value names. Fields a
// request may carry that the endpoint ignores are left out: unknown fields
// are ignored when decoding, as the spec asks.

// Role values of Message.Role.
const (
	RoleUser  = "ROLE_USER"
	RoleAgent = "ROLE_AGENT"
)

// Message is one unit of communication between client and server.
type Message struct {
	MessageID string `json:"messageId"`
	ContextID string `json:"contextId,omitempty"`
	TaskID    string `json:"taskId,omitempty"`
	Role      string `json:"role"`
	Parts     []Part `json:"parts"`
}

// Part is one section of a message's content: exactly one of Text, Raw, URL
// and Data. Only text parts are accepted, so the others are kept raw, just to
// tell that they are there.
type Part struct {
	Text *string         `json:"text,omitempty"`
	Raw  json.RawMessage `json:"raw,omitempty"`
	URL  json.RawMessage `json:"url,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

// TaskState values of TaskStatus.State.
const (
	TaskStateWorking       = "TASK_STATE_WORKING"
	TaskStateInputRequired = "TASK_STATE_INPUT_REQUIRED"
	TaskStateCompleted     = "TASK_STATE_COMPLETED"
	TaskStateFailed        = "TASK_STATE_FAILED"
	TaskStateCanceled      = "TASK_STATE_CANCELED"
	TaskStateRejected      = "TASK_STATE_REJECTED"
)

// wireStates maps an a2atask's state to its TaskState.
var wireStates = map[model.A2ATaskState]string{
	model.A2ATaskStateWorking:       TaskStateWorking,
	model.A2ATaskStateInputRequired: TaskStateInputRequired,
	model.A2ATaskStateCompleted:     TaskStateCompleted,
	model.A2ATaskStateFailed:        TaskStateFailed,
	model.A2ATaskStateCanceled:      TaskStateCanceled,
	model.A2ATaskStateRejected:      TaskStateRejected,
}

// Task is an a2atask as a client sees it. Its history and artifacts are
// always empty, and left out.
type Task struct {
	ID        string     `json:"id"`
	ContextID string     `json:"contextId"`
	Status    TaskStatus `json:"status"`
}

// TaskStatus is a task's state, with the message the agent last set.
type TaskStatus struct {
	State     string    `json:"state"`
	Message   *Message  `json:"message,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// toTask returns t as a client sees it: its status message, while it has
// one, as an agent message of its context and task.
func toTask(t *model.A2ATask) Task {
	state, ok := wireStates[t.State]
	if !ok {
		panic("a2aserver: a2atask " + t.ID.String() + " in unknown state " + string(t.State))
	}
	task := Task{
		ID:        t.ID.String(),
		ContextID: t.ContextID,
		Status:    TaskStatus{State: state, Timestamp: t.UpdatedAt.UTC()},
	}
	if t.StatusMessage != "" {
		text := t.StatusMessage
		task.Status.Message = &Message{
			MessageID: t.StatusMessageID.String(),
			ContextID: t.ContextID,
			TaskID:    t.ID.String(),
			Role:      RoleAgent,
			Parts:     []Part{{Text: &text}},
		}
	}
	return task
}

// SendMessageRequest is the params of SendMessage. Its configuration,
// metadata and tenant are ignored.
type SendMessageRequest struct {
	Message *Message `json:"message"`
}

// SendMessageResponse is the result of SendMessage: always a task.
type SendMessageResponse struct {
	Task Task `json:"task"`
}

// GetTaskRequest is the params of GetTask. Its historyLength and tenant are
// ignored.
type GetTaskRequest struct {
	ID string `json:"id"`
}

// CancelTaskRequest is the params of CancelTask. Its metadata and tenant are
// ignored.
type CancelTaskRequest struct {
	ID string `json:"id"`
}

// AgentCard describes an agent to clients.
type AgentCard struct {
	Name                 string                    `json:"name"`
	Description          string                    `json:"description"`
	Version              string                    `json:"version"`
	SupportedInterfaces  []AgentInterface          `json:"supportedInterfaces"`
	Capabilities         AgentCapabilities         `json:"capabilities"`
	DefaultInputModes    []string                  `json:"defaultInputModes"`
	DefaultOutputModes   []string                  `json:"defaultOutputModes"`
	Skills               []AgentSkill              `json:"skills"`
	SecuritySchemes      map[string]SecurityScheme `json:"securitySchemes"`
	SecurityRequirements []SecurityRequirement     `json:"securityRequirements"`
}

// AgentInterface is a URL the agent is served at, with its binding.
type AgentInterface struct {
	URL             string `json:"url"`
	ProtocolBinding string `json:"protocolBinding"`
	ProtocolVersion string `json:"protocolVersion"`
}

// AgentCapabilities are the optional features the agent supports.
type AgentCapabilities struct {
	Streaming         bool `json:"streaming"`
	PushNotifications bool `json:"pushNotifications"`
}

// AgentSkill is something the agent can do.
type AgentSkill struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// SecurityScheme is one way to authenticate: exactly one field is set.
type SecurityScheme struct {
	HTTPAuth *HTTPAuthSecurityScheme `json:"httpAuthSecurityScheme,omitempty"`
	OAuth2   *OAuth2SecurityScheme   `json:"oauth2SecurityScheme,omitempty"`
}

// HTTPAuthSecurityScheme is HTTP authentication with Scheme.
type HTTPAuthSecurityScheme struct {
	Scheme      string `json:"scheme"`
	Description string `json:"description,omitempty"`
}

// OAuth2SecurityScheme is OAuth 2.0 authentication.
type OAuth2SecurityScheme struct {
	OAuth2MetadataURL string     `json:"oauth2MetadataUrl"`
	Flows             OAuthFlows `json:"flows"`
}

// OAuthFlows are the OAuth flows the server supports: authorization code.
type OAuthFlows struct {
	AuthorizationCode *AuthorizationCodeOAuthFlow `json:"authorizationCode"`
}

// AuthorizationCodeOAuthFlow is the OAuth authorization code flow.
type AuthorizationCodeOAuthFlow struct {
	AuthorizationURL string            `json:"authorizationUrl"`
	TokenURL         string            `json:"tokenUrl"`
	Scopes           map[string]string `json:"scopes"`
	PKCERequired     bool              `json:"pkceRequired"`
}

// SecurityRequirement names the schemes a request may authenticate with
// together, each with the scopes it needs.
type SecurityRequirement struct {
	Schemes map[string]StringList `json:"schemes"`
}

// StringList is a list of strings, as A2A wraps one in a map value.
type StringList struct {
	List []string `json:"list,omitempty"`
}
