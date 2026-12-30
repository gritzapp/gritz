package apiserver

import (
	"context"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// GetRunSpecInputs returns the task token, the capabilities it was minted
// with, and the task's variables and features, for a run's spec. The token is
// minted as by CreateTaskToken, which also checks that the task belongs to
// the caller's org.
func (s *Server) GetRunSpecInputs(ctx context.Context, req *gritzv1.GetRunSpecInputsRequest) (*gritzv1.GetRunSpecInputsResponse, error) {
	token, task, capabilities, err := s.mintTaskToken(ctx, req.TaskId, req.Capabilities)
	if err != nil {
		return nil, err
	}
	return &gritzv1.GetRunSpecInputsResponse{
		Token:        token,
		Capabilities: capabilities,
		Variables:    task.Variables,
		Features:     task.Features,
	}, nil
}
