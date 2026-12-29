// Package taskservice makes every change to a task and writes the events that
// record it. Transports and workers call it instead of writing tasks to the
// store themselves: it opens the transaction, applies the domain rules, writes
// the rows and events, and publishes the notifications after commit.
package taskservice

import (
	"cmp"
	"context"
	"errors"
	"log/slog"

	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/store"
	"github.com/jackc/pgx/v5"
	"go.uber.org/fx"
)

// ErrNotFound reports that the task, or what the change names on it, does
// not exist.
var ErrNotFound = errors.New("not found")

// ErrPermissionDenied reports that the actor's scopes do not allow the change.
var ErrPermissionDenied = errors.New("permission denied")

// ErrInvalidTransition reports that the task's state does not allow the change.
var ErrInvalidTransition = errors.New("invalid transition")

// ErrInvalidLink reports that a link's kind or URL is not one the task's agent
// accepts.
var ErrInvalidLink = errors.New("invalid link")

// ErrAgentDeleted reports that the task's agent is deleted.
var ErrAgentDeleted = errors.New("agent deleted")

// LinkTypes looks up the link types a link kind may name.
type LinkTypes interface {
	// LinkType returns the registered link type name, and false if there is
	// none.
	LinkType(name string) (model.LinkTypeDef, bool)
}

// Params configures a Service.
type Params struct {
	fx.In

	Log       *slog.Logger `optional:"true"`
	Store     *store.Store
	Publisher pubsub.Publisher
	LinkTypes LinkTypes
}

// Service makes every change to a task and the events that record it.
type Service struct {
	log       *slog.Logger
	store     *store.Store
	publisher pubsub.Publisher
	linkTypes LinkTypes
	hooks     []Hook
}

// New returns a Service. Store, Publisher and LinkTypes are required.
func New(params Params) *Service {
	if params.Store == nil || params.Publisher == nil || params.LinkTypes == nil {
		panic("taskservice: New requires a Store, a Publisher and LinkTypes")
	}
	return &Service{
		log:       cmp.Or(params.Log, slog.Default()),
		store:     params.Store,
		publisher: params.Publisher,
		linkTypes: params.LinkTypes,
	}
}

// AddHook adds h to the hooks told of task changes, after those added
// before it. It is for construction only and takes no lock: it must be
// called before the Service is used.
func (s *Service) AddHook(h Hook) {
	s.hooks = append(s.hooks, h)
}

// InTx runs f in one transaction, commits it if f returns nil, then publishes
// the notifications queued in it.
func (s *Service) InTx(ctx context.Context, f func(tx *Tx) error) error {
	t := &Tx{s: s}
	err := s.store.WithTx(ctx, nil, func(sqlTx pgx.Tx) error {
		t.sql = sqlTx
		if err := f(t); err != nil {
			return err
		}
		return sqlTx.Commit(ctx)
	})
	if err != nil {
		return err
	}
	for _, n := range t.notifications {
		s.publish(n)
	}
	return nil
}

// InTxValue is InTx for a function that returns a value, which it returns once
// the transaction has committed.
func (s *Service) InTxValue[T any](ctx context.Context, f func(tx *Tx) (T, error)) (T, error) {
	var v T
	err := s.InTx(ctx, func(tx *Tx) error {
		var err error
		v, err = f(tx)
		return err
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return v, nil
}

func (s *Service) publish(n model.Notification) {
	if n.Ignore {
		return
	}
	if err := s.publisher.Publish(context.Background(), n); err != nil {
		s.log.Warn("failed to publish notification", "err", err, "type", n.Type, "resources", n.Resources)
	}
}

// Tx is a transaction in which tasks are changed.
type Tx struct {
	s             *Service
	sql           pgx.Tx
	notifications []model.Notification
}

// SQL returns the underlying transaction, for the caller's own writes and locks
// beside its task changes.
func (tx *Tx) SQL() pgx.Tx { return tx.sql }

// Notify queues a notification of the caller's own, published with the
// changes' after commit.
func (tx *Tx) Notify(n model.Notification) {
	tx.notifications = append(tx.notifications, n)
}

// Actor is who makes a change.
type Actor struct {
	// Actor is recorded on the lifecycle events the change writes.
	Actor model.Actor
	// UserID and ClientID are stamped on the change's notification.
	UserID   string
	ClientID string
	// Scopes, when set, must allow the change on the task.
	Scopes *authscope.Scopes
}

// Caller returns the Actor for an authenticated caller: the task for a task
// token, a user otherwise.
func Caller(u *apiauth.UserInfo) Actor {
	actor := model.UserActor(u.AuditName())
	if u.TaskID != 0 {
		actor = model.TaskActor
	}
	return Actor{
		Actor:    actor,
		UserID:   u.ID,
		ClientID: u.ClientID,
		Scopes:   &u.Scopes,
	}
}

// RouterActor and ArchiverActor are the server-internal actors of the event
// router and of the archiver. The archiver
// is a server worker, not a user, so it records itself as the runner.
var (
	RouterActor   = Actor{Actor: model.RouterActor}
	ArchiverActor = Actor{Actor: model.RunnerActor}
)

// Ref names a task within an org.
type Ref struct {
	ID    int64
	OrgID int64
}
