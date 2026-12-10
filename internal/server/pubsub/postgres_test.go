package pubsub

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/store/teststore"
	"go.uber.org/fx/fxtest"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/poll"
)

func TestPostgresPubSub_CrossInstance(t *testing.T) {
	t.Parallel()
	// Arrange - two instances on the same database
	pool := teststore.Pool(t)
	lc := fxtest.NewLifecycle(t)
	publisher := NewPostgresPubSub(Params{Lifecycle: lc, Pool: pool})
	subscriber := NewPostgresPubSub(Params{Lifecycle: lc, Pool: pool})
	lc.RequireStart()
	t.Cleanup(func() { lc.RequireStop() })
	orgID := rand.Int64()
	ch, cancel, err := subscriber.Subscribe(t.Context(), orgID)
	assert.NilError(t, err)
	defer cancel()

	// Act
	want := model.Notification{
		Type:      "change",
		Resources: []model.NotificationResource{{Action: "updated", Type: "task", ID: 42}},
		Time:      time.Date(2026, 12, 10, 17, 44, 0, 0, time.UTC),
		OrgID:     orgID,
		Runner:    "default",
	}
	err = publisher.Publish(t.Context(), want)
	assert.NilError(t, err)

	// Assert
	select {
	case got := <-ch:
		assert.DeepEqual(t, got, want)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for notification")
	}
}

func TestPostgresPubSub_ListenerTerminated(t *testing.T) {
	t.Parallel()
	// Arrange
	pool := teststore.Pool(t)
	lc := fxtest.NewLifecycle(t)
	ps := NewPostgresPubSub(Params{Lifecycle: lc, Pool: pool})
	lc.RequireStart()
	t.Cleanup(func() { lc.RequireStop() })
	orgID := rand.Int64()
	ch, cancel, err := ps.Subscribe(t.Context(), orgID)
	assert.NilError(t, err)
	defer cancel()
	ps.mu.RLock()
	pid := ps.listenPID
	ps.mu.RUnlock()

	// Act - kill the listener's backend
	_, err = pool.Exec(t.Context(), "SELECT pg_terminate_backend($1)", pid)
	assert.NilError(t, err)

	// Assert - the subscription is closed
	select {
	case n, ok := <-ch:
		assert.Assert(t, !ok, "expected channel to be closed, got %+v", n)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for subscription to close")
	}

	// Assert - once the listener is back, a new subscription receives
	// notifications
	var ch2 <-chan model.Notification
	poll.WaitOn(t, func(poll.LogT) poll.Result {
		var cancel2 func()
		ch2, cancel2, err = ps.Subscribe(t.Context(), orgID)
		if errors.Is(err, ErrNotListening) {
			return poll.Continue("listener is down")
		}
		t.Cleanup(cancel2)
		return poll.Success()
	}, poll.WithTimeout(10*time.Second))
	assert.NilError(t, err)
	want := model.Notification{
		Type:      "change",
		Resources: []model.NotificationResource{{Action: "created", Type: "task", ID: 7}},
		Time:      time.Date(2026, 12, 10, 17, 44, 0, 0, time.UTC),
		OrgID:     orgID,
	}
	err = ps.Publish(t.Context(), want)
	assert.NilError(t, err)
	select {
	case got := <-ch2:
		assert.DeepEqual(t, got, want)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for notification")
	}
}

func TestPostgresPubSub_CloseAll(t *testing.T) {
	t.Parallel()
	// Arrange
	pool := teststore.Pool(t)
	lc := fxtest.NewLifecycle(t)
	ps := NewPostgresPubSub(Params{Lifecycle: lc, Pool: pool})
	lc.RequireStart()
	t.Cleanup(func() { lc.RequireStop() })
	orgID := rand.Int64()
	ch, cancel, err := ps.Subscribe(t.Context(), orgID)
	assert.NilError(t, err)
	defer cancel()
	ps.mu.RLock()
	pid := ps.listenPID
	ps.mu.RUnlock()

	// Act
	ps.CloseAll()

	// Assert - the subscription is closed, later ones are rejected, and
	// publishing still works
	select {
	case n, ok := <-ch:
		assert.Assert(t, !ok, "expected channel to be closed, got %+v", n)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for subscription to close")
	}
	_, _, err = ps.Subscribe(t.Context(), orgID)
	assert.ErrorIs(t, err, ErrClosed)
	err = ps.Publish(t.Context(), model.Notification{Type: "change", OrgID: orgID})
	assert.NilError(t, err)

	// Act - kill the listener's backend, and wait for it to reconnect
	_, err = pool.Exec(t.Context(), "SELECT pg_terminate_backend($1)", pid)
	assert.NilError(t, err)
	poll.WaitOn(t, func(poll.LogT) poll.Result {
		ps.mu.RLock()
		defer ps.mu.RUnlock()
		if ps.listenPID == 0 || ps.listenPID == pid {
			return poll.Continue("listener has not reconnected")
		}
		return poll.Success()
	}, poll.WithTimeout(10*time.Second))

	// Assert - the reconnect doesn't admit subscriptions
	_, _, err = ps.Subscribe(t.Context(), orgID)
	assert.ErrorIs(t, err, ErrClosed)
}

func TestPostgresPubSub_Publish_Truncated(t *testing.T) {
	t.Parallel()
	// Arrange
	pool := teststore.Pool(t)
	lc := fxtest.NewLifecycle(t)
	ps := NewPostgresPubSub(Params{Lifecycle: lc, Pool: pool})
	lc.RequireStart()
	t.Cleanup(func() { lc.RequireStop() })
	orgID := rand.Int64()
	ch, cancel, err := ps.Subscribe(t.Context(), orgID)
	assert.NilError(t, err)
	defer cancel()

	// Act - publish a notification whose message is over the payload limit
	sent := model.Notification{
		Type:           "change",
		Resources:      []model.NotificationResource{{Action: "created", Type: "task", ID: 9}},
		Time:           time.Date(2026, 12, 10, 17, 44, 0, 0, time.UTC),
		OrgID:          orgID,
		ChannelMessage: strings.Repeat("x", 10000),
	}
	err = ps.Publish(t.Context(), sent)
	assert.NilError(t, err)

	// Assert - delivered with the message cut to fit
	var got model.Notification
	select {
	case got = <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for notification")
	}
	assert.DeepEqual(t, got, sent, cmpopts.IgnoreFields(model.Notification{}, "ChannelMessage"))
	b, err := json.Marshal(got)
	assert.NilError(t, err)
	assert.Assert(t, len(b) <= maxPayload, "payload is %d bytes", len(b))
	assert.Assert(t, len(b) > maxPayload-len(ellipsis), "payload is %d bytes, truncated more than needed", len(b))
	assert.Equal(t, got.ChannelMessage, strings.Repeat("x", len(got.ChannelMessage)-len(ellipsis))+ellipsis)
}
