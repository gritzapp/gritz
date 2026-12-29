package a2aserver

import (
	"encoding/json"
	"fmt"
)

// Request is a JSON-RPC 2.0 request.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response is a JSON-RPC 2.0 response: Result or Error.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Error is a JSON-RPC error. An A2A error carries an ErrorInfo in Data.
type Error struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    []ErrorInfo `json:"data,omitempty"`
}

// Error implements error, so a method can return one through a transaction.
func (e *Error) Error() string {
	return fmt.Sprintf("a2a error %d: %s", e.Code, e.Message)
}

// ErrorInfo is a google.rpc.ErrorInfo in its ProtoJSON Any form.
type ErrorInfo struct {
	Type   string `json:"@type"`
	Reason string `json:"reason"`
	Domain string `json:"domain"`
}

// JSON-RPC error codes, the standard ones and A2A's.
const (
	CodeParseError                   = -32700
	CodeInvalidRequest               = -32600
	CodeMethodNotFound               = -32601
	CodeInvalidParams                = -32602
	CodeInternalError                = -32603
	CodeTaskNotFound                 = -32001
	CodeTaskNotCancelable            = -32002
	CodePushNotificationNotSupported = -32003
	CodeUnsupportedOperation         = -32004
	CodeContentTypeNotSupported      = -32005
	CodeExtendedAgentCardNotConfig   = -32007
	CodeVersionNotSupported          = -32009
)

// jsonrpcError returns a standard JSON-RPC error, which has no ErrorInfo.
func jsonrpcError(code int, message string) *Error {
	return &Error{Code: code, Message: message}
}

// a2aError returns an A2A error with its ErrorInfo reason.
func a2aError(code int, reason, message string) *Error {
	return &Error{Code: code, Message: message, Data: []ErrorInfo{{
		Type:   "type.googleapis.com/google.rpc.ErrorInfo",
		Reason: reason,
		Domain: "a2a-protocol.org",
	}}}
}

func errTaskNotFound() *Error {
	return a2aError(CodeTaskNotFound, "TASK_NOT_FOUND", "Task not found")
}

func errTaskNotCancelable() *Error {
	return a2aError(CodeTaskNotCancelable, "TASK_NOT_CANCELABLE", "Task is in a terminal state and cannot be canceled")
}

func errUnsupportedOperation(message string) *Error {
	return a2aError(CodeUnsupportedOperation, "UNSUPPORTED_OPERATION", message)
}
