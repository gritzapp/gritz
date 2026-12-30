package a2aservice

import (
	"github.com/gritzapp/gritz/internal/server/jobqueue"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"go.uber.org/fx"
)

// Module provides the a2a service, and registers it as a hook on the task
// service.
var Module = fx.Module("a2aservice",
	fx.Provide(New),
	fx.Invoke(func(tasks *taskservice.Service, s *Service) { tasks.AddHook(s) }),
)

// WorkerModule registers the service's notice worker with the job queue's
// client. The e2e harness, whose client is shared by the test process,
// registers the worker itself.
var WorkerModule = fx.Module("a2aservice_worker",
	fx.Invoke(func(c *jobqueue.Client, s *Service) { c.AddWorker(s.Worker()) }),
)
