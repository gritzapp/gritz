package oauthflow

import "go.uber.org/fx"

// Module provides the MCP OAuth flow from the supplied Config.
var Module = fx.Module("oauthflow", fx.Provide(New))
