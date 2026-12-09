package taskservice

import "go.uber.org/fx"

// Module provides the task service.
var Module = fx.Module("taskservice", fx.Provide(New))
