package a2aservice

import (
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"go.uber.org/fx"
)

// Module provides the a2a service, and registers it as a hook on the task
// service.
var Module = fx.Module("a2aservice",
	fx.Provide(New),
	fx.Invoke(func(tasks *taskservice.Service, s *Service) { tasks.AddHook(s) }),
)
