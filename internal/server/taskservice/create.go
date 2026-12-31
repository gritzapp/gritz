package taskservice

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/jackc/pgx/v5"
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
	// Links are linked to the task before its messages, ahead of the agent's
	// autolinks. Create sets their task and IDs.
	Links []*model.Link
	// Messages seed the task's stream, each written with the creating Actor's
	// actor or its own.
	Messages []Message
	// TaskMessages, when set, returns more messages, written after Messages:
	// those that name what only the created task has, such as its context
	// ID.
	TaskMessages func(task *model.Task) []Message
	// ChannelMessage, when set, builds the created task's channel message in
	// place of the default "Task N created on runner/workspace." line.
	ChannelMessage func(task *model.Task) string
}

// Create locks the agent, creates a task of it and seeds its stream: the
// trigger's external event, the created lifecycle event, the start command
// event, p.Links and then the agent's autolinks, each with its link event,
// then one wake-carrying message event per message.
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
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("agent %d: %w", task.AgentID, ErrAgentDeleted)
		}
		return nil, err
	}
	if err := st.CreateTask(ctx, tx.sql, task); err != nil {
		return nil, err
	}
	// The trigger's event leads the timeline (ordered by event id), the same
	// way it appears when an event wakes an existing task (see Attach): the
	// event that caused the task precedes the "Created" it triggered.
	if p.Trigger != nil {
		if err := st.CreateEvent(ctx, tx.sql, &model.Event{
			TaskID:  task.ID,
			OrgID:   task.OrgID,
			Payload: p.Trigger,
		}); err != nil {
			return nil, err
		}
	}
	// The created event goes before the link and message events, so the
	// timeline reads External -> Created -> Link -> Message. A freshly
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
		return nil, err
	}
	if err := tx.writeCommandEvent(ctx, nil, task); err != nil {
		return nil, err
	}
	// A trigger's link and an autolink to the same URL are both written; the
	// router delivers an event once per task.
	for _, link := range slices.Concat(p.Links, p.Agent.CreateLinks()) {
		if err := tx.writeLink(ctx, task, link); err != nil {
			return nil, err
		}
	}
	// Unless this is a draft, the task already starts via its start command;
	// message events always wake.
	messages := p.Messages
	if p.TaskMessages != nil {
		messages = slices.Concat(messages, p.TaskMessages(task))
	}
	for _, m := range messages {
		if m.To != (model.Actor{}) {
			panic("taskservice: Create writes messages to the task; a Message's To is for Reply")
		}
		if err := st.CreateEvent(ctx, tx.sql, &model.Event{
			TaskID:  task.ID,
			OrgID:   task.OrgID,
			Wake:    true,
			Payload: &model.MessagePayload{Text: m.Text, Actor: cmp.Or(m.Actor, a.Actor), Details: m.Details},
		}); err != nil {
			return nil, err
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
	return task, nil
}
