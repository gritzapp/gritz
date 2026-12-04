package taskservice

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/gritzapp/gritz/internal/model"
)

// CreateParams describes a task to create from an agent.
type CreateParams struct {
	Agent *model.Agent
	Name  string
	// Variables, when set, replace the agent's.
	Variables map[string]string
	// Draft creates the task without starting it.
	Draft bool
	// Instructions seed the task's stream.
	Instructions []model.InstructionPayload
}

// Create locks the agent, creates a task of it and seeds its stream: the
// created lifecycle event, the start command event, then one wake-carrying
// instruction event per instruction.
func (tx *Tx) Create(ctx context.Context, a Actor, p CreateParams) (*model.Task, error) {
	st := tx.s.store
	task := p.Agent.Task(p.Name)
	if p.Variables != nil {
		task.Variables = p.Variables
	}
	// A draft has no command and no run — no runner picks it up and nothing is
	// launched. Version 0 is "never provisioned", so its first start is run 1.
	if p.Draft {
		task.Status = model.TaskStatusDraft
		task.Command = model.TaskCommandNone
		task.Version = 0
	}
	// Hold the agent so a concurrent DeleteAgent sees this task.
	if err := st.LockLiveAgent(ctx, tx.sql, task.OrgID, task.AgentID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("agent %d: %w", task.AgentID, ErrAgentDeleted)
		}
		return nil, err
	}
	if err := st.CreateTask(ctx, tx.sql, task); err != nil {
		return nil, err
	}
	// The created event goes before the instruction events, so the timeline
	// (ordered by event id) shows "Created" first. A freshly created task has
	// no prior status, so from is unspecified.
	if err := st.CreateEvent(ctx, tx.sql, &model.Event{
		TaskID: task.ID,
		OrgID:  task.OrgID,
		Payload: &model.LifecyclePayload{
			Kind:     model.LifecycleKindCreated,
			Actor:    a.Actor,
			ToStatus: task.Status.Label(),
		},
	}); err != nil {
		return nil, err
	}
	if ev, ok := task.CommandEvent(nil); ok {
		if err := st.CreateEvent(ctx, tx.sql, ev); err != nil {
			return nil, err
		}
	}
	// Unless this is a draft, the task already starts via its start command;
	// instruction events always wake.
	for _, inst := range p.Instructions {
		if err := st.CreateEvent(ctx, tx.sql, &model.Event{
			TaskID:  task.ID,
			OrgID:   task.OrgID,
			Wake:    true,
			Payload: &inst,
		}); err != nil {
			return nil, err
		}
	}
	tx.s.log.InfoContext(ctx, "task created", "id", task.ID, "runner", task.Runner, "workspace", task.Workspace)
	tx.Notify(model.Notification{
		Type: "change",
		Resources: []model.NotificationResource{
			{Action: "created", Type: "task", ID: task.ID},
			{Action: "appended", Type: "task_events", ID: task.ID},
		},
		OrgID:          task.OrgID,
		Runner:         task.PendingRunner(),
		UserID:         a.UserID,
		ClientID:       a.ClientID,
		Time:           time.Now(),
		ChannelMessage: fmt.Sprintf("Task %d created on %s/%s.", task.ID, task.Runner, task.Workspace),
	})
	return task, nil
}
