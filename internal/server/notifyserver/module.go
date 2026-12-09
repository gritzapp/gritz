package notifyserver

import "go.uber.org/fx"

// Module provides the notification server.
var Module = fx.Module("notifyserver", fx.Provide(New))
