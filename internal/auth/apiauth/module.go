package apiauth

import "go.uber.org/fx"

// Module provides the Auth from the supplied Config.
var Module = fx.Module("apiauth", fx.Provide(New))
