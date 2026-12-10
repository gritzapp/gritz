package harness

import "github.com/gritzapp/gritz/internal/server/jobqueue/testjobqueue"

// drainEvents waits until every route job enqueued in the org is finished,
// so that what a webhook delivery routes can be asserted on.
func (o *Org) drainEvents() {
	o.server.t.Helper()
	testjobqueue.WaitRoutes(o.server.t, o.server.jobs, o.ID, o.server.timeout)
}
