// Package protoconv converts between the domain and the API: models to and
// from proto messages, and service errors to Connect errors. Transports call
// it so that each conversion is written once.
package protoconv

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/server/taskservice"
)

// TaskChangeError maps an error from a taskservice change of task id to its
// Connect error. invalid is the code of a rejected transition.
func TaskChangeError(err error, id int64, invalid connect.Code) error {
	switch {
	case errors.Is(err, taskservice.ErrNotFound):
		return connect.NewError(connect.CodeNotFound, fmt.Errorf("task %d not found", id))
	case errors.Is(err, taskservice.ErrPermissionDenied):
		return connect.NewError(connect.CodePermissionDenied, errors.New("cannot write task"))
	case errors.Is(err, taskservice.ErrInvalidTransition):
		return connect.NewError(invalid, err)
	case errors.Is(err, taskservice.ErrAgentDeleted):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	default:
		return connect.NewError(connect.CodeInternal, err)
	}
}
