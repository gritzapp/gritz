// Package gritzrpc runs a gritzrpc agent: one process per run, speaking
// newline-delimited JSON-RPC 2.0 over its stdio (see Run). It knows neither
// the gritz.v1 protos nor any protocol version; the run/start params arrive
// encoded, in the format of a gritzrpcvN package.
//
// The driver writes one run/start request to the agent's stdin and may later
// send a run/cancel notification. The agent writes notifications and its
// run/start response to stdout, one compact JSON object per line.
package gritzrpc

import (
	"encoding/json"
	"fmt"
)

// Method names.
const (
	// MethodRunStart starts the run; its response ends it.
	MethodRunStart = "run/start"
	// MethodRunCancel asks the agent to stop gracefully.
	MethodRunCancel = "run/cancel"
)

// Error codes.
const (
	// CodeUnsupportedVersion is returned by an agent that cannot speak the protocolVersion of run/start.
	CodeUnsupportedVersion = -32000
	// CodeMethodNotFound is returned by gritz for any request from the agent.
	CodeMethodNotFound = -32601
)

// Message is one JSON-RPC 2.0 request, notification or response.
type Message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error is a JSON-RPC error object.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Error formats the error as "<message> (code <code>)".
func (e *Error) Error() string {
	return fmt.Sprintf("%s (code %d)", e.Message, e.Code)
}
