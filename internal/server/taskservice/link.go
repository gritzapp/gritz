package taskservice

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/jackc/pgx/v5"
)

// CreateLinkParams are the link CreateLink creates.
type CreateLinkParams struct {
	// Kind must be a link kind of the task's agent.
	Kind string
	// URL must be a resource of the kind's link type; the link stores its
	// canonical URL.
	URL       string
	Title     string
	Relevance string
}

// CreateLink links the task to a resource of p.Kind, a link kind of the
// task's agent, on the canonical URL of the kind's link type for p.URL. The
// link's row and the link event recording it are written together, since the
// event is the timeline source of truth and task_links its projection. An
// empty or unknown kind, or a URL the kind's link type doesn't accept, is
// ErrInvalidLink; the message of an unknown kind lists the agent's kinds,
// which is how a caller discovers them.
func (tx *Tx) CreateLink(ctx context.Context, a Actor, ref Ref, p CreateLinkParams) (*model.Link, error) {
	task, err := tx.load(ctx, a, ref)
	if err != nil {
		return nil, err
	}
	if task.Archived {
		return nil, fmt.Errorf("task %d is archived: %w", task.ID, ErrInvalidTransition)
	}
	agent, err := tx.s.store.GetAgent(ctx, tx.sql, task.OrgID, task.AgentID)
	if err != nil {
		return nil, err
	}
	entry, ok := agent.Link(p.Kind)
	if !ok {
		problem := fmt.Sprintf("unknown link kind %q", p.Kind)
		if p.Kind == "" {
			problem = "kind is required"
		}
		var kinds []string
		for _, l := range agent.Links {
			kinds = append(kinds, strconv.Quote(l.Name()))
		}
		if len(kinds) == 0 {
			return nil, fmt.Errorf("%w: %s: agent %q has no link kinds, so its tasks cannot create links", ErrInvalidLink, problem, agent.Name)
		}
		return nil, fmt.Errorf("%w: %s: agent %q has link kinds %s", ErrInvalidLink, problem, agent.Name, strings.Join(kinds, ", "))
	}
	lt, ok := tx.s.linkTypes.LinkType(entry.Type)
	if !ok {
		panic(fmt.Sprintf("taskservice: agent %d link kind %q names unregistered link type %q", agent.ID, p.Kind, entry.Type))
	}
	canonical, ok := lt.Canonical(p.URL)
	if !ok {
		return nil, fmt.Errorf("%w: url %q is not a %s, the link type of kind %q", ErrInvalidLink, p.URL, lt.Label, p.Kind)
	}
	link := entry.NewLink(canonical, p.Relevance)
	link.Title = p.Title
	if err := tx.writeLink(ctx, task, link); err != nil {
		return nil, err
	}
	tx.Notify(model.Notification{
		Type: "change",
		Resources: []model.NotificationResource{
			{Action: "created", Type: "task_links", ID: task.ID},
			{Action: "created", Type: "link", ID: link.ID},
		},
		OrgID:    task.OrgID,
		UserID:   a.UserID,
		ClientID: a.ClientID,
		Time:     time.Now(),
	})
	return link, nil
}

// DisableLink disables the task's enabled link linkID and writes the link
// event recording it. A link the task doesn't have, or has already disabled,
// is ErrNotFound.
func (tx *Tx) DisableLink(ctx context.Context, a Actor, ref Ref, linkID int64) (*model.Link, error) {
	task, err := tx.load(ctx, a, ref)
	if err != nil {
		return nil, err
	}
	if task.Archived {
		return nil, fmt.Errorf("task %d is archived: %w", task.ID, ErrInvalidTransition)
	}
	link, err := tx.s.store.DisableLink(ctx, tx.sql, task.ID, linkID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("task %d has no enabled link %d: %w", task.ID, linkID, ErrNotFound)
	}
	if err != nil {
		return nil, err
	}
	if err := tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
		TaskID:  task.ID,
		OrgID:   task.OrgID,
		Payload: link.DisableEventPayload(),
	}); err != nil {
		return nil, err
	}
	tx.Notify(model.Notification{
		Type: "change",
		Resources: []model.NotificationResource{
			{Action: "updated", Type: "task_links", ID: task.ID},
			{Action: "updated", Type: "link", ID: link.ID},
		},
		OrgID:    task.OrgID,
		UserID:   a.UserID,
		ClientID: a.ClientID,
		Time:     time.Now(),
	})
	return link, nil
}

// writeLink links task with link, setting its task and ID, and writes its link
// event. task_links is the subscription projection and the link event the
// timeline's record of it; both are written here so they can't drift.
func (tx *Tx) writeLink(ctx context.Context, task *model.Task, link *model.Link) error {
	link.TaskID = task.ID
	if err := tx.s.store.CreateLink(ctx, tx.sql, link); err != nil {
		return err
	}
	return tx.s.store.CreateEvent(ctx, tx.sql, &model.Event{
		TaskID:  task.ID,
		OrgID:   task.OrgID,
		Payload: link.EventPayload(),
	})
}
