// Package a2aserver serves gritz agents to A2A clients. A2A messages and
// cancels arrive as external events of source a2a, about the context they
// belong to, and reach tasks through the agents' triggers and link kinds.
package a2aserver

// Source is the event source of A2A messages and cancels.
const Source = "a2a"

// LinkTypeContext is the link type of an A2A context's URN.
const LinkTypeContext = "a2a.context"

// Event types set on model.InputEvent.Type.
const (
	EventTypeMessage = "message"
	EventTypeCancel  = "cancel"
)
