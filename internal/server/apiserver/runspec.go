package apiserver

import (
	"context"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// GetRunSpecInputs returns the task token, the task's variables and features,
// and whether its agent has A2A on, for a run's spec. The token is minted as
// by CreateTaskToken, which also checks that the task belongs to the
// caller's org.
func (s *Server) GetRunSpecInputs(ctx context.Context, req *gritzv1.GetRunSpecInputsRequest) (*gritzv1.GetRunSpecInputsResponse, error) {
	token, task, a2a, err := s.mintTaskToken(ctx, req.TaskId, req.Capabilities)
	if err != nil {
		return nil, err
	}
	return &gritzv1.GetRunSpecInputsResponse{
		Token:     token,
		Variables: task.Variables,
		Features:  task.Features,
		A2A:       a2a,
	}, nil
}
