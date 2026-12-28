package agentservice

import "go.uber.org/fx"

// Module provides the agent service.
var Module = fx.Module("agentservice", fx.Provide(New))
