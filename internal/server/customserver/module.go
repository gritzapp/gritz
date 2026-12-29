package customserver

import "go.uber.org/fx"

// Module provides the custom event webhook server.
var Module = fx.Module("customserver", fx.Provide(New))
