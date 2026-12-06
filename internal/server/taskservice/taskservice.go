// Package taskservice makes every change to a task and writes the events that
// record it. Transports and workers call it instead of writing tasks to the
// store themselves: it opens the transaction, applies the domain rules, writes
// the rows and events, and publishes the notifications after commit.
package taskservice

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/gritzapp/gritz/internal/auth/apiauth"
	"github.com/gritzapp/gritz/internal/auth/authscope"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/store"
)

// ErrNotFound reports that the task does not exist in the org.
var ErrNotFound = errors.New("task not found")

// ErrPermissionDenied reports that the actor's scopes do not allow the change.
var ErrPermissionDenied = errors.New("permission denied")

// ErrInvalidTransition reports that the task's state does not allow the change.
var ErrInvalidTransition = errors.New("invalid transition")

// ErrAgentDeleted reports that the task's agent is deleted.
var ErrAgentDeleted = errors.New("agent deleted")

// Options configures a Service.
type Options struct {
	Log       *slog.Logger
	Store     *store.Store
	Publisher pubsub.Publisher
}

// Service makes every change to a task and the events that record it.
type Service struct {
	log       *slog.Logger
	store     *store.Store
	publisher pubsub.Publisher
}

// New returns a Service. Store and Publisher are required.
func New(opts Options) *Service {
	if opts.Store == nil || opts.Publisher == nil {
		panic("taskservice: New requires a Store and a Publisher")
	}
	return &Service{
		log:       cmp.Or(opts.Log, slog.Default()),
		store:     opts.Store,
		publisher: opts.Publisher,
	}
}

// InTx runs f in one transaction, commits it if f returns nil, then publishes
// the notifications queued in it.
func (s *Service) InTx(ctx context.Context, f func(tx *Tx) error) error {
	t := &Tx{s: s}
	err := s.store.WithTx(ctx, nil, func(sqlTx *sql.Tx) error {
		t.sql = sqlTx
		if err := f(t); err != nil {
			return err
		}
		return sqlTx.Commit()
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
	sql           *sql.Tx
	notifications []model.Notification
}

// SQL returns the underlying transaction, for the caller's own writes and locks
// beside its task changes.
func (tx *Tx) SQL() *sql.Tx { return tx.sql }

// Notify queues a notification of the caller's own, published with the
// changes' after commit.
func (tx *Tx) Notify(n model.Notification) {
	tx.notifications = append(tx.notifications, n)
}

// Savepoint runs f under a savepoint of tx and releases it when f succeeds.
// When f fails, it rolls tx back to the savepoint, dropping f's writes and the
// notifications f queued, and returns f's error: tx stays usable, so one
// failed change doesn't abort the caller's other changes in it. Savepoints
// nest.
func (tx *Tx) Savepoint(ctx context.Context, f func() error) error {
	// One name serves every savepoint: each is released or rolled back to
	// before its enclosing one, and a nested savepoint of the same name
	// shadows the outer until then.
	if _, err := tx.sql.ExecContext(ctx, "SAVEPOINT taskservice"); err != nil {
		return err
	}
	queued := len(tx.notifications)
	if err := f(); err != nil {
		tx.notifications = tx.notifications[:queued]
		if _, rbErr := tx.sql.ExecContext(ctx, "ROLLBACK TO SAVEPOINT taskservice"); rbErr != nil {
			return errors.Join(err, rbErr)
		}
		return err
	}
	_, err := tx.sql.ExecContext(ctx, "RELEASE SAVEPOINT taskservice")
	return err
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

// User returns the Actor for an authenticated caller.
func User(u *apiauth.UserInfo) Actor {
	return Actor{
		Actor:    model.UserActor(u.AuditName()),
		UserID:   u.ID,
		ClientID: u.ClientID,
		Scopes:   &u.Scopes,
	}
}

// RouterActor, ScheduleActor and ArchiverActor are the server-internal actors
// of the event router, of a schedule's fire and of the archiver. The archiver
// is a server worker, not a user, so it records itself as the runner.
var (
	RouterActor   = Actor{Actor: model.RouterActor}
	ScheduleActor = Actor{Actor: model.ScheduleActor}
	ArchiverActor = Actor{Actor: model.RunnerActor}
)

// Ref names a task within an org.
type Ref struct {
	ID    int64
	OrgID int64
}
