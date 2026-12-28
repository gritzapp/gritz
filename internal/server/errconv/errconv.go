// Package errconv maps service errors to Connect errors. Transports call
// it so that each mapping is written once.
package errconv

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/server/agentservice"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

// TaskChange maps an error from a taskservice change to its Connect error. A
// rejected transition is the caller's error, so it maps to FailedPrecondition.
func TaskChange(err error) error {
	switch {
	case errors.Is(err, taskservice.ErrNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, taskservice.ErrInvalidLink):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, taskservice.ErrPermissionDenied):
		return connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	case errors.Is(err, taskservice.ErrInvalidTransition), errors.Is(err, taskservice.ErrAgentDeleted):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	default:
		return connect.NewError(connect.CodeInternal, err)
	}
}

// AgentChange maps an error from an agentservice change to agent id to its
// Connect error.
func AgentChange(err error, id int64) error {
	if invalid, ok := errors.AsType[*agentservice.InvalidError](err); ok {
		return connect.NewError(connect.CodeInvalidArgument, invalid.Err)
	}
	switch {
	case errors.Is(err, agentservice.ErrNotFound):
		return connect.NewError(connect.CodeNotFound, fmt.Errorf("agent %d not found", id))
	case errors.Is(err, agentservice.ErrInUse):
		return connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("agent %d has unarchived tasks: archive them first", id))
	default:
		return connect.NewError(connect.CodeInternal, err)
	}
}
