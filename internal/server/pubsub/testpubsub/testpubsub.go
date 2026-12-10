// Package testpubsub provides a PostgresPubSub for tests.
package testpubsub

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/fx"

	"github.com/gritzapp/gritz/internal/server/pubsub"
	"github.com/gritzapp/gritz/internal/store/teststore"
)

// init sets this test process's channel apart: test processes share the
// database, and a process must not receive another process's notifications.
func init() {
	if !testing.Testing() {
		panic("testpubsub: linked outside a test binary")
	}
	pubsub.Channel += "-test-" + uuid.NewString()
}

var (
	startOnce sync.Once
	ps        *pubsub.PostgresPubSub
	startErr  error
)

// New returns the test process's PostgresPubSub, started by the first call
// and never stopped: its listen connection goes away with the process. One
// listener per process rather than per test keeps parallel tests from running
// the database out of connections. It is on the teststore pool, which every
// test of the process shares. New skips the test if TEST_DATABASE_URL is not
// set.
func New(t *testing.T) *pubsub.PostgresPubSub {
	t.Helper()
	pool := teststore.Pool(t)
	// Not a sync.OnceValues: the pubsub needs the pool, which only
	// teststore.Pool(t) hands out.
	startOnce.Do(func() {
		var lc hooks
		ps = pubsub.NewPostgresPubSub(pubsub.Params{Lifecycle: &lc, Pool: pool})
		for _, h := range lc {
			if startErr = h.OnStart(context.Background()); startErr != nil {
				return
			}
		}
	})
	if startErr != nil {
		t.Fatal(startErr)
	}
	return ps
}

// hooks is an fx.Lifecycle that collects the hooks appended to it, so that
// New can run their OnStart by hand.
type hooks []fx.Hook

func (l *hooks) Append(h fx.Hook) { *l = append(*l, h) }
