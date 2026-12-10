package harness

import (
	"context"
	"sync"
	"time"

	"github.com/gritzapp/gritz/internal/gritzclient"
	"github.com/gritzapp/gritz/internal/model"
)

// Notifications is a subscription to an org's notifications on the server's
// /events stream, as the web UI and `gritz notify` hold one.
type Notifications struct {
	ch     chan model.Notification
	server *Server
}

// syncType is the type of the marker Subscribe publishes.
const syncType = "e2e.sync"

// Subscribe subscribes to the org's notifications as its owner, and returns
// once the subscription is live: every notification published after it returns
// is delivered, and none published before it was called.
//
// A notification reaches subscribers through Postgres after Publish returns,
// so one published just before the subscription can still arrive on it.
// Subscribe publishes a marker once the stream is ready and drops everything
// up to it: Postgres delivers notifications in the order they were committed.
func (o *Org) Subscribe() *Notifications {
	s := o.server
	s.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	n := &Notifications{ch: make(chan model.Notification, 64), server: s}
	ready := make(chan struct{})
	synced := make(chan struct{})
	var once sync.Once
	// Only the client's goroutine reads and writes it.
	isSynced := false
	client := gritzclient.NewNotificationClient(gritzclient.NotificationClientOptions{
		BaseURL:     s.URL,
		TokenSource: gritzclient.StaticToken(s.userToken(o.Owner.UserID, o.ID)),
		Handler: func(msg model.Notification) {
			if msg.Type == "ready" {
				once.Do(func() { close(ready) })
				return
			}
			if !isSynced {
				if msg.Type == syncType {
					isSynced = true
					close(synced)
				}
				return
			}
			select {
			case n.ch <- msg:
			case <-ctx.Done():
			}
		},
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = client.Run(ctx)
	}()
	s.t.Cleanup(func() {
		cancel()
		<-done
	})
	select {
	case <-ready:
	case <-time.After(s.timeout):
		s.t.Fatalf("Subscribe: subscription not live after %s", s.timeout)
	}
	err := s.pubsub.Publish(s.t.Context(), model.Notification{Type: syncType, OrgID: o.ID, Time: time.Now()})
	if err != nil {
		s.t.Fatalf("Subscribe: publish sync marker: %v", err)
	}
	select {
	case <-synced:
	case <-time.After(s.timeout):
		s.t.Fatalf("Subscribe: sync marker not delivered after %s", s.timeout)
	}
	return n
}

// Next waits for the next notification and returns it.
func (n *Notifications) Next() model.Notification {
	t := n.server.t
	t.Helper()
	select {
	case msg := <-n.ch:
		return msg
	case <-time.After(n.server.timeout):
		t.Fatalf("Next: no notification after %s", n.server.timeout)
		return model.Notification{}
	}
}
