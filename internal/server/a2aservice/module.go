package a2aservice

import (
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"go.uber.org/fx"
)

// Module provides the a2a service, and its Hook as the task service's Hook.
var Module = fx.Module("a2aservice", fx.Provide(
	New,
	fx.Annotate(NewHook, fx.As(new(taskservice.Hook))),
))
