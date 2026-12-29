package eventrouter

import (
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"go.uber.org/fx"
)

// Module provides the server's one Router: the route worker and the inline
// callers (TestEvent fire, FireSchedule) route through jobqueue's Routing,
// with the outcome hooks; the TestEvent dry run plans on the Router directly.
// It also supplies DefaultSchemaRegistry as the link types the task service
// checks links against.
var Module = fx.Module("eventrouter",
	fx.Provide(New),
	fx.Supply(fx.Annotate(DefaultSchemaRegistry, fx.As(new(taskservice.LinkTypes)))),
)
