package apiserver

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/protoconv"
	"github.com/gritzapp/gritz/internal/server/agentservice"
	"github.com/gritzapp/gritz/internal/server/gritzevents"
	"github.com/gritzapp/gritz/internal/x/slicex"
	"github.com/jackc/pgx/v5"
)

// Agents are org configuration: reading one needs OpOrgRead and changing one
// OpOrgWrite.

func (s *Server) CreateAgent(ctx context.Context, req *gritzv1.CreateAgentRequest) (*gritzv1.CreateAgentResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write org"))
	}
	agent := protoconv.AgentFromProto(caller.OrgID, req.GetAgent())
	if err := s.agents.Create(ctx, agentActor(caller), agent); err != nil {
		return nil, agentChangeError(err, agent.ID)
	}
	return &gritzv1.CreateAgentResponse{Agent: protoconv.AgentToProto(agent)}, nil
}

func (s *Server) GetAgent(ctx context.Context, req *gritzv1.GetAgentRequest) (*gritzv1.GetAgentResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read org"))
	}
	agent, err := s.store.GetAgent(ctx, nil, caller.OrgID, req.Id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("agent %d not found", req.Id))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.GetAgentResponse{Agent: protoconv.AgentToProto(agent)}, nil
}

func (s *Server) ListAgents(ctx context.Context, req *gritzv1.ListAgentsRequest) (*gritzv1.ListAgentsResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgRead) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot read org"))
	}
	agents, err := s.store.ListAgents(ctx, nil, caller.OrgID)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return &gritzv1.ListAgentsResponse{Agents: slicex.Map(agents, protoconv.AgentToProto)}, nil
}

// UpdateAgent replaces the agent wholesale: the request carries its full
// desired state, validated as on create.
func (s *Server) UpdateAgent(ctx context.Context, req *gritzv1.UpdateAgentRequest) (*gritzv1.UpdateAgentResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write org"))
	}
	agent := protoconv.AgentFromProto(caller.OrgID, req.GetAgent())
	if err := s.agents.Update(ctx, agentActor(caller), agent); err != nil {
		return nil, agentChangeError(err, agent.ID)
	}
	return &gritzv1.UpdateAgentResponse{Agent: protoconv.AgentToProto(agent)}, nil
}

func (s *Server) DeleteAgent(ctx context.Context, req *gritzv1.DeleteAgentRequest) (*gritzv1.DeleteAgentResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write org"))
	}
	if err := s.agents.Delete(ctx, agentActor(caller), caller.OrgID, req.Id); err != nil {
		return nil, agentChangeError(err, req.Id)
	}
	return &gritzv1.DeleteAgentResponse{}, nil
}

// agentActor returns the agentservice actor for an authenticated caller.
func agentActor(caller *apiauth.UserInfo) agentservice.Actor {
	return agentservice.Actor{UserID: caller.ID, ClientID: caller.ClientID}
}

// agentChangeError maps an error from an agentservice change to agent id to
// its Connect error.
func agentChangeError(err error, id int64) error {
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

// FireSchedule routes one schedule.fired event of the caller's schedule, as an
// occurrence would, without touching its run state.
func (s *Server) FireSchedule(ctx context.Context, req *gritzv1.FireScheduleRequest) (*gritzv1.FireScheduleResponse, error) {
	caller := apiauth.MustCaller(ctx)
	if !caller.Scopes.Allow(authscope.OpOrgWrite) {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("cannot write org"))
	}
	sched, err := s.store.GetSchedule(ctx, nil, caller.OrgID, req.ScheduleId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("schedule %d not found", req.ScheduleId))
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	outcome, err := s.routing.Route(ctx, caller.OrgID, gritzevents.ScheduleEvent(sched, time.Time{}))
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	var taskIDs []int64
	for _, d := range outcome.Deliveries {
		if d.EventID != 0 {
			taskIDs = append(taskIDs, d.TaskID)
		}
	}
	for _, m := range outcome.Triggers {
		if m.TaskID != 0 {
			taskIDs = append(taskIDs, m.TaskID)
		}
	}
	return &gritzv1.FireScheduleResponse{TaskIds: taskIDs}, nil
}
