package a2aservice

import "go.uber.org/fx"

// Module provides the a2a service.
var Module = fx.Module("a2aservice", fx.Provide(New))
