package store

import (
	"context"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/store/sqlc"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateLink(ctx context.Context, tx pgx.Tx, link *model.Link) error {
	id, err := s.q(tx).CreateLink(ctx, sqlc.CreateLinkParams{
		TaskID:    link.TaskID,
		Relevance: link.Relevance,
		Url:       link.URL,
		Title:     link.Title,
		Kind:      link.Kind,
		Claim:     link.Claim,
		CreatedAt: link.CreatedAt,
	})
	if err != nil {
		return err
	}
	link.ID = id
	return nil
}

func (s *Store) ListLinksByTask(ctx context.Context, tx pgx.Tx, taskID int64, orgID int64) ([]*model.Link, error) {
	rows, err := s.q(tx).ListLinksByTask(ctx, sqlc.ListLinksByTaskParams{
		TaskID: taskID,
		OrgID:  orgID,
	})
	if err != nil {
		return nil, err
	}
	links := make([]*model.Link, len(rows))
	for i, row := range rows {
		links[i] = toModelLink(row)
	}
	return links, nil
}

// DisableLink disables link id of task taskID and returns it. It returns
// pgx.ErrNoRows when the task has no enabled link with that id.
func (s *Store) DisableLink(ctx context.Context, tx pgx.Tx, taskID, id int64) (*model.Link, error) {
	row, err := s.q(tx).DisableLink(ctx, sqlc.DisableLinkParams{ID: id, TaskID: taskID})
	if err != nil {
		return nil, err
	}
	return toModelLink(row), nil
}

// SubscribedLink is a link with a kind, with its task's org and agent.
type SubscribedLink struct {
	Link    *model.Link
	OrgID   int64
	AgentID int64
}

// FindSubscribedLinks returns the enabled links with a kind on url of the
// unarchived tasks in orgIDs, ordered by org, task and link.
func (s *Store) FindSubscribedLinks(ctx context.Context, tx pgx.Tx, url string, orgIDs []int64) ([]SubscribedLink, error) {
	rows, err := s.q(tx).FindSubscribedLinks(ctx, sqlc.FindSubscribedLinksParams{
		Url:    url,
		OrgIds: orgIDs,
	})
	if err != nil {
		return nil, err
	}
	var links []SubscribedLink
	for _, row := range rows {
		links = append(links, SubscribedLink{
			Link: toModelLink(sqlc.TaskLink{
				ID:        row.ID,
				TaskID:    row.TaskID,
				Relevance: row.Relevance,
				Url:       row.Url,
				Title:     row.Title,
				CreatedAt: row.CreatedAt,
				Kind:      row.Kind,
				Claim:     row.Claim,
			}),
			OrgID:   row.OrgID,
			AgentID: row.AgentID,
		})
	}
	return links, nil
}

// LockResource takes the transaction-scoped advisory lock of url in orgID,
// held until tx ends. Routing takes it before planning an event on url, so
// events on one resource in one org are routed one at a time.
func (s *Store) LockResource(ctx context.Context, tx pgx.Tx, orgID int64, url string) error {
	if tx == nil {
		panic("store: LockResource outside a transaction")
	}
	return s.q(tx).LockResource(ctx, sqlc.LockResourceParams{OrgID: orgID, Url: url})
}

func toModelLink(row sqlc.TaskLink) *model.Link {
	return &model.Link{
		ID:         row.ID,
		TaskID:     row.TaskID,
		Relevance:  row.Relevance,
		URL:        row.Url,
		Title:      row.Title,
		CreatedAt:  row.CreatedAt,
		Kind:       row.Kind,
		Claim:      row.Claim,
		DisabledAt: timePtr(row.DisabledAt),
	}
}
