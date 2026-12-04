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
	// Trigger, when set, is the external event that caused the task, written
	// first.
	Trigger *model.ExternalPayload
	// Link, when set, is linked to the task before its instructions. Create
	// sets its task and ID.
	Link *model.Link
	// Instructions seed the task's stream.
	Instructions []model.InstructionPayload
	// ChannelMessage, when set, builds the created task's channel message in
	// place of the default "Task N created on runner/workspace." line.
	ChannelMessage func(task *model.Task) string
}

// Create locks the agent, creates a task of it and seeds its stream: the
// trigger's external event, the created lifecycle event, the start command
// event, the link and its event, then one wake-carrying instruction event per
// instruction. It returns the task and the trigger's event, nil without a
// Trigger.
func (tx *Tx) Create(ctx context.Context, a Actor, p CreateParams) (*model.Task, *model.Event, error) {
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
			return nil, nil, fmt.Errorf("agent %d: %w", task.AgentID, ErrAgentDeleted)
		}
		return nil, nil, err
	}
	if err := st.CreateTask(ctx, tx.sql, task); err != nil {
		return nil, nil, err
	}
	// The trigger's event leads the timeline (ordered by event id), the same
	// way it appears when an event wakes an existing task (see Attach): the
	// event that caused the task precedes the "Created" it triggered.
	var trigger *model.Event
	if p.Trigger != nil {
		trigger = &model.Event{TaskID: task.ID, OrgID: task.OrgID, Payload: p.Trigger}
		if err := st.CreateEvent(ctx, tx.sql, trigger); err != nil {
			return nil, nil, err
		}
	}
	// The created event goes before the link and instruction events, so the
	// timeline reads External -> Created -> Link -> Instruction. A freshly
	// created task has no prior status, so from is unspecified.
	if err := st.CreateEvent(ctx, tx.sql, &model.Event{
		TaskID: task.ID,
		OrgID:  task.OrgID,
		Payload: &model.LifecyclePayload{
			Kind:     model.LifecycleKindCreated,
			Actor:    a.Actor,
			ToStatus: task.Status.Label(),
		},
	}); err != nil {
		return nil, nil, err
	}
	if ev, ok := task.CommandEvent(nil); ok {
		if err := st.CreateEvent(ctx, tx.sql, ev); err != nil {
			return nil, nil, err
		}
	}
	// task_links is the subscription projection and the link event the
	// timeline's record of it; both are written here so they can't drift.
	if p.Link != nil {
		p.Link.TaskID = task.ID
		if err := st.CreateLink(ctx, tx.sql, p.Link); err != nil {
			return nil, nil, err
		}
		if err := st.CreateEvent(ctx, tx.sql, &model.Event{
			TaskID:  task.ID,
			OrgID:   task.OrgID,
			Payload: p.Link.EventPayload(),
		}); err != nil {
			return nil, nil, err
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
			return nil, nil, err
		}
	}
	tx.s.log.InfoContext(ctx, "task created", "id", task.ID, "runner", task.Runner, "workspace", task.Workspace)
	message := fmt.Sprintf("Task %d created on %s/%s.", task.ID, task.Runner, task.Workspace)
	if p.ChannelMessage != nil {
		message = p.ChannelMessage(task)
	}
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
		ChannelMessage: message,
	})
	return task, trigger, nil
}
